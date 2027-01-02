package lifecycle

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// A manifest is independent of Item: normal lifespan mutations cannot destroy
// the information needed after a successful move and a failed ledger commit.
type burialManifest struct {
	Version int `json:"version"`
	Burial
	Resurrect   *restoreIntent `json:"resurrect,omitempty"`
	WatchCheck  *WatchSnapshot `json:"watchCheck,omitempty"`
	WatchError  string         `json:"watchError,omitempty"`
	VolumePhase string         `json:"volumePhase,omitempty"`
}

const manifestBytes = 1 << 20

func writeManifest(path string, b Burial) error {
	return writeGraveManifest(path, burialManifest{Version: 1, Burial: b})
}

func writeGraveManifest(path string, m burialManifest) error {
	data, err := json.Marshal(m)
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if len(data) > manifestBytes {
		return fmt.Errorf("too many registered entries in this directory for a burial manifest; spare some entries or bury them separately: %w", ErrUnsafe)
	}
	return writeDurably(path, data)
}

// Only delete metadata and the particular empty directory just verified.
// os.Remove refuses a nonempty directory; no recovery path deletes an object.
func (s *Service) discardEmptyGrave(manifest string, b Burial) error {
	dir := filepath.Dir(b.Grave)
	got, err := s.FS.Identify(dir)
	if err != nil {
		return err
	}
	if !b.GraveID.Matches(got) {
		return fmt.Errorf("grave directory changed: %w", ErrUnsafe)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	if len(entries) != 0 {
		return fmt.Errorf("grave is no longer empty: %w", ErrUnsafe)
	}
	if err := os.Remove(manifest); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return os.Remove(dir)
}

// PendingGrave is the read-only receipt for a manifest needing recovery.
type PendingGrave struct {
	Manifest     string  `json:"manifest"`
	Burial       *Burial `json:"burial,omitempty"`
	Status       string  `json:"status"` // burial or restore phase; unverifiable always retains metadata
	Error        string  `json:"error,omitempty"`
	Path         string  `json:"path,omitempty"` // verified restored location
	restore      *restoreIntent
	restoreValid bool
	id           int64   // filename ID also blocks a claim when JSON cannot be decoded
	root         string  // nonempty when enumeration of this entire root failed
	partial      *Burial // partially decoded content can block work, never authorize it
	cleanup      *RestoreCleanup
}

// Number identifies a pending receipt even when its JSON is unreadable.
// Zero denotes an unnumbered scan error, which cannot advance a cursor.
func (p PendingGrave) Number() int64 {
	if p.id > 0 {
		return p.id
	}
	if p.Burial != nil {
		return p.Burial.ID
	}
	return 0
}

func (s *Service) scanManifests(st State, paths ...string) ([]PendingGrave, error) {
	return s.scanGraveyardRoots(st, s.resolveGraveyardRoots(st, paths...))
}

func (s *Service) scanGraveyardRoots(st State, roots []resolvedGraveyardRoot) ([]PendingGrave, error) {
	var pending []PendingGrave
	var scanErr error
	fail := func(root string, err error) {
		err = fmt.Errorf("scan %s: %w", root, err)
		scanErr = errors.Join(scanErr, err)
		pending = append(pending, PendingGrave{Manifest: root, root: root, Status: "unverifiable", Error: err.Error()})
	}
	for _, resolved := range roots {
		root := resolved.path
		if err := s.checkGraveyardOwner(root, false); err != nil {
			fail(root, err)
			continue
		}
		if err := resolved.err; err != nil {
			if !s.missingOnOnlineVolume(root, err, nil) {
				fail(root, err)
			}
			continue
		}
		names, err := readJSONManifestNames(root)
		if err != nil {
			fail(root, err)
			continue
		}
		for _, name := range names {
			pending = append(pending, s.inspectManifest(root, filepath.Join(root, name), st))
		}
	}
	return s.appendCleanupReceipts(pending, st), scanErr
}

// inspectManifest records every validation or inspection error in this receipt;
// a bad manifest never aborts inspection of the remaining graveyard entries.
func (s *Service) inspectManifest(root, path string, st State) (p PendingGrave) {
	p.Manifest, p.Status = path, "unverifiable"
	name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	id, _, _ := strings.Cut(name, "-")
	p.id, _ = strconv.ParseInt(id, 10, 64)
	if err := s.checkGraveyardOwner(root, false); err != nil {
		return p.failedManifest(err)
	}
	m, err := readBurialManifest(path, &p)
	if err != nil {
		return p.failedManifest(err)
	}
	b := m.Burial
	p.Burial = &b
	identities, err := validateManifestMetadata(m, p.id)
	if err != nil {
		return p.failedManifest(err)
	}
	if err := validateManifestName(name, b); err != nil {
		return p.failedManifest(err)
	}
	if err := s.validateManifestRoot(root, b); err != nil {
		return p.failedManifest(err)
	}
	if err := validateManifestIdentities(b, identities); err != nil {
		return p.failedManifest(err)
	}
	return s.inspectManifestState(p, m, st)
}

func (p PendingGrave) failedManifest(err error) PendingGrave {
	p.Error = err.Error()
	return p
}

func (s *Service) inspectManifestState(p PendingGrave, m burialManifest, st State) PendingGrave {
	b := *p.Burial
	if b.IdentityMismatch != "" {
		p.Status, p.Error = "identity-mismatch", b.IdentityMismatch
		return p
	}
	if m.Resurrect != nil {
		p.restore = m.Resurrect
		return s.inspectRestoreIntent(p, st)
	}
	if idx := st.BurialIndex(b.ID); idx >= 0 {
		if !sameBurial(st.Burials[idx], b) {
			return p.failedManifest(errors.New("manifest conflicts with the recorded burial"))
		}
		p.Status = "recorded"
		return p
	}
	if st.ProposalIndex(b.ID) >= 0 {
		return p.failedManifest(errors.New("manifest ID belongs to a proposal"))
	}
	return s.inspectUnrecordedManifest(p, m)
}

func (s *Service) inspectUnrecordedManifest(p PendingGrave, m burialManifest) PendingGrave {
	b := *p.Burial
	dir := filepath.Dir(b.Grave)
	info, err := os.Lstat(dir)
	if err != nil {
		return p.failedManifest(err)
	}
	if !info.IsDir() || isLink(info) {
		return p.failedManifest(errors.New("grave is not a plain directory"))
	}
	got, err := s.FS.Identify(dir)
	if err != nil {
		return p.failedManifest(err)
	}
	if !b.GraveID.Matches(got) {
		return p.failedManifest(errors.New("grave directory identity does not match the manifest"))
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return p.failedManifest(err)
	}
	if len(entries) == 0 {
		p.Status = "empty"
		return p
	}
	if _, err := s.verifyGrave(b); err != nil {
		return p.failedManifest(err)
	}
	info, err = os.Lstat(b.Grave)
	if err != nil {
		return p.failedManifest(err)
	}
	if info.IsDir() != b.IsDir || isLink(info) {
		return p.failedManifest(errors.New("buried object type does not match the manifest"))
	}
	if m.WatchCheck != nil {
		return p.failedManifest(fmt.Errorf("watch object needs manual attention; content is retained at %s; original location %s; %s", b.Grave, b.Path, m.WatchError))
	}
	p.Status = "pending"
	return p
}

func sameBurial(a, b Burial) bool {
	if a.Kind != b.Kind || a.ID != b.ID || !samePath(a.Grave, b.Grave) || !samePath(a.Path, b.Path) ||
		!a.BuriedAt.Equal(b.BuriedAt) || !a.PurgeAt.Equal(b.PurgeAt) || a.Reason != b.Reason || a.IdentityMismatch != b.IdentityMismatch {
		return false
	}
	if a.Kind == KindDockerVolume {
		return a.Volume != nil && b.Volume != nil && a.Volume.Same(*b.Volume) &&
			a.VolumeArchiveDigest != "" && a.VolumeArchiveDigest == b.VolumeArchiveDigest &&
			a.VolumeHolderID == b.VolumeHolderID && a.VolumeEventStarted.Equal(b.VolumeEventStarted)
	}
	if a.IsExternal() {
		return false
	}
	return a.GraveID != nil && b.GraveID != nil && a.Identity != nil && b.Identity != nil &&
		*a.GraveID == *b.GraveID && *a.Identity == *b.Identity &&
		sameOptionalIdentity(a.WatchRootID, b.WatchRootID) &&
		a.LongNames == b.LongNames && a.IsDir == b.IsDir &&
		slices.Equal(a.Parents, b.Parents) && slices.EqualFunc(a.Children, b.Children, sameBuriedChild)
}

func sameOptionalIdentity(a, b *Identity) bool {
	return a == nil && b == nil || a != nil && b != nil && *a == *b
}

// Contains can shrink during recovery; the original identity snapshots agree.
func sameBuriedChild(a, b BuriedChild) bool {
	return a.ID == b.ID && a.Identity != nil && b.Identity != nil && *a.Identity == *b.Identity
}

// Caller owns graveyard.lock. Only a manifest proven to describe this exact
// recorded burial can be removed before resurrection/purge removes its index.
func (s *Service) cleanRecordedManifest(b Burial, st State) error {
	path := filepath.Dir(b.Grave) + ".json"
	if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	p := s.inspectManifest(s.graveyardRoot(b.Path), path, st)
	if p.restore != nil {
		return fmt.Errorf("pending resurrection intent; obit reap or obit resurrect %d retries it", b.ID)
	}
	if p.Status != "recorded" || !sameBurial(b, *p.Burial) {
		return fmt.Errorf("cannot clean burial manifest %s: %s", path, p.Error)
	}
	if _, _, err := s.confirmRecordedBurial(b); err != nil {
		return err
	}
	return os.Remove(path)
}

// Confirm and audit before retiring the independent manifest. Both recovery
// and direct terminal actions use this step; failed auditing retains evidence.
func (s *Service) confirmRecordedBurial(b Burial) (confirmed Burial, checkErr, err error) {
	snap, checkErr := s.graveInventory(b)
	if checkErr != nil {
		return b, checkErr, checkErr
	}
	defer snap.close()
	err = s.Store.Confirm(func(st *State) error {
		idx := st.BurialIndex(b.ID)
		if idx < 0 || !sameBurial(st.Burials[idx], b) {
			checkErr = fmt.Errorf("burial #%d changed before confirmation; retry", b.ID)
			return checkErr
		}
		inside, err := snap.verified(st, b.ID)
		if err != nil {
			checkErr = err
			return err
		}
		checkErr = reconcileChildren(st, &st.Burials[idx], inside)
		confirmed = st.Burials[idx]
		return checkErr
	})
	if commitFailed(err) {
		return
	}
	err = errors.Join(err, s.Store.RecordCommitted(Event{Time: s.now(), Action: ActionBuried, ID: confirmed.ID, Path: confirmed.Path, Detail: "confirmed after an unconfirmed commit"}))
	return
}

// PendingGraves never creates locks, directories or migrations, so doctor can
// use it even when the ledger or graveyard is inaccessible.
func (s *Service) PendingGraves() ([]PendingGrave, error) {
	s = s.WithContext(s.Store.Context())
	s.readOnlyOwners = true
	st, err := s.Store.Inspect()
	if err != nil {
		return nil, err
	}
	return s.pendingGraves(st)
}

type fastExpectedPathFS interface {
	AtExpectedPath(path string, want Identity) bool
}

type fastExpectedPathBatchFS interface {
	AtExpectedPathBatch(paths []string, wants []Identity) []bool
}

func (s *Service) pendingGraves(st State) ([]PendingGrave, error) {
	roots := s.resolveGraveyardRoots(st)
	all, err := s.scanGraveyardRoots(st, roots)
	pending := make([]PendingGrave, 0, len(all))
	pendingIDs := make(map[int64]bool, len(all))
	for _, p := range all {
		if p.Status != "recorded" {
			pending = append(pending, p)
			if id := p.Number(); id > 0 {
				pendingIDs[id] = true
			}
		}
	}
	pending = s.appendPendingBurials(pending, pendingIDs, all, st.Burials)
	pending = s.appendPendingTrackedItems(pending, all, roots, st)
	return pending, err
}

func (s *Service) appendPendingBurials(pending []PendingGrave, pendingIDs map[int64]bool, all []PendingGrave, burials []Burial) []PendingGrave {
	_ = all
	var checkIdx []int
	for i := range burials {
		b := &burials[i]
		if b.IsExternal() || pendingIDs[b.ID] {
			continue
		}
		if b.IdentityMismatch != "" {
			cp := *b
			pending = append(pending, PendingGrave{Manifest: filepath.Dir(b.Grave), Burial: &cp, id: b.ID, Status: "identity-mismatch", Error: b.IdentityMismatch})
			continue
		}
		if b.PurgeIntent != nil {
			cp := *b
			pending = append(pending, PendingGrave{Manifest: filepath.Dir(b.Grave), Burial: &cp, id: b.ID, Status: "purging", Error: b.LastPurgeError})
			continue
		}
		checkIdx = append(checkIdx, i)
	}
	for _, i := range findMissingGraves(burials, checkIdx) {
		b := burials[i]
		if _, checkErr := s.verifyGrave(b); errors.Is(checkErr, errEmptyGrave) {
			pending = append(pending, PendingGrave{Manifest: filepath.Dir(b.Grave), Burial: &b, id: b.ID, Status: "empty", Error: checkErr.Error()})
		}
	}
	return pending
}

func findMissingGraves(burials []Burial, checkIdx []int) []int {
	if len(checkIdx) < 64 {
		var missing []int
		for _, i := range checkIdx {
			if graveFileMissing(burials[i].Grave) {
				missing = append(missing, i)
			}
		}
		return missing
	}
	flags := make([]bool, len(checkIdx))
	const workers = 4
	var wg sync.WaitGroup
	wg.Add(workers)
	for w := range workers {
		go func(start int) {
			defer wg.Done()
			for k := start; k < len(checkIdx); k += workers {
				flags[k] = graveFileMissing(burials[checkIdx[k]].Grave)
			}
		}(w)
	}
	wg.Wait()
	var missing []int
	for k, isMissing := range flags {
		if isMissing {
			missing = append(missing, checkIdx[k])
		}
	}
	return missing
}

func (s *Service) appendPendingTrackedItems(pending, all []PendingGrave, roots []resolvedGraveyardRoot, st State) []PendingGrave {
	fast, hasFast := s.FS.(fastExpectedPathFS)
	skip := fastSkipItems(fast, hasFast, s, roots, st.Items)
	for i, it := range st.Items {
		if it.IsExternal() || it.Identity == nil || (skip != nil && skip[i]) {
			continue
		}
		path, locateErr := s.FS.Locate(*it.Identity)
		if locateErr == nil && s.insideGraveyard(roots, path) {
			if !manifestCoversItem(all, it.ID) {
				pending = append(pending, PendingGrave{Manifest: path, id: it.ID, Status: "unverifiable", Error: "tracked object is in the graveyard without a matching manifest"})
			}
		}
	}
	return pending
}

func fastSkipCandidates(s *Service, roots []resolvedGraveyardRoot, items []Item) []int {
	// Resolve each unique parent once so junctions, symlinks or 8.3 aliases
	// pointing into a graveyard never bypass Locate.
	type resolvedParent struct {
		real string
		ok   bool
	}
	parents := make(map[string]resolvedParent, 16)
	candidates := make([]int, 0, len(items))
	for i, it := range items {
		if it.IsExternal() || it.Identity == nil || s.insideGraveyard(roots, it.Path) {
			continue
		}
		dir := filepath.Dir(it.Path)
		p, seen := parents[dir]
		if !seen {
			realDir, err := s.FS.RealPath(dir)
			p = resolvedParent{real: realDir, ok: err == nil && !s.insideGraveyard(roots, realDir)}
			parents[dir] = p
		}
		if !p.ok || s.insideGraveyard(roots, filepath.Join(p.real, filepath.Base(it.Path))) {
			continue
		}
		candidates = append(candidates, i)
	}
	return candidates
}

func fastSkipItems(fast fastExpectedPathFS, hasFast bool, s *Service, roots []resolvedGraveyardRoot, items []Item) []bool {
	if !hasFast || len(items) == 0 {
		return nil
	}
	candidates := fastSkipCandidates(s, roots, items)
	skip := make([]bool, len(items))
	if batch, ok := s.FS.(fastExpectedPathBatchFS); ok {
		paths := make([]string, len(candidates))
		wants := make([]Identity, len(candidates))
		for k, idx := range candidates {
			paths[k], wants[k] = items[idx].Path, *items[idx].Identity
		}
		hits := batch.AtExpectedPathBatch(paths, wants)
		for k, idx := range candidates {
			skip[idx] = hits[k]
		}
		return skip
	}
	if len(candidates) < 64 {
		for _, i := range candidates {
			skip[i] = fast.AtExpectedPath(items[i].Path, *items[i].Identity)
		}
		return skip
	}
	const workers = 4
	var wg sync.WaitGroup
	wg.Add(workers)
	for w := range workers {
		go func(start int) {
			defer wg.Done()
			for k := start; k < len(candidates); k += workers {
				idx := candidates[k]
				skip[idx] = fast.AtExpectedPath(items[idx].Path, *items[idx].Identity)
			}
		}(w)
	}
	wg.Wait()
	return skip
}

func manifestCoversItem(all []PendingGrave, id int64) bool {
	for _, p := range all {
		if p.id == id || p.Burial != nil && slices.Contains(p.Burial.Contains, id) {
			return true
		}
	}
	return false
}
