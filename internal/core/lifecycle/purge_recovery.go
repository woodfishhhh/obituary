package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	corefs "github.com/woodfishhhh/obituary/internal/core/fs"
)

const (
	GraveKindInternalHardlink = "internal_hardlink"
	GraveKindExternalHardlink = "external_hardlink"
	GraveKindPurgingStuck     = "purging_stuck"
	GraveKindEmpty            = "empty"
	GraveKindPending          = "pending"
	GraveKindMissing          = "missing"
	GraveKindOther            = "other"

	maxHardlinkScanEntries = 50000
	maxExternalSamples     = 3
)

// GraveDiagnostic summarizes a pending or stuck graveyard record with safe,
// read-only hard-link classification so callers can present clear recovery actions.
type GraveDiagnostic struct {
	ID                int64    `json:"id"`
	Path              string   `json:"path"`
	Grave             string   `json:"grave,omitempty"`
	Manifest          string   `json:"manifest,omitempty"`
	IsDir             bool     `json:"isDir"`
	Size              int64    `json:"size"`
	Status            string   `json:"status"`
	Kind              string   `json:"kind"`
	Error             string   `json:"error,omitempty"`
	HardlinkFiles     int      `json:"hardlinkFiles,omitempty"`
	ExternalLinks     int      `json:"externalLinks,omitempty"`
	ExternalSamples   []string `json:"externalSamples,omitempty"`
	PeerBurialIDs     []int64  `json:"peerBurialIds,omitempty"`
	PeerPaths         []string `json:"peerPaths,omitempty"`
	CanForcePurge     bool     `json:"canForcePurge"`
	CanResurrect      bool     `json:"canResurrect"`
	CanDismissMissing bool     `json:"canDismissMissing"`
	Volume            string   `json:"volume,omitempty"`
	MissingScope      string   `json:"missingScope,omitempty"`
}

type verifiedGraveDir struct {
	burial  Burial
	dir     string
	realDir string
}

type hardlinkAnalysis struct {
	hardlinkFiles   int
	externalLinks   int
	externalSamples []string
	peerIDs         []int64
	peerPaths       []string
	incomplete      bool
	err             error
}

// DiagnosePendingGraves inspects pending or stuck graveyard records read-only
// and distinguishes internal-only graveyard hard links from external hard links.
func (s *Service) DiagnosePendingGraves() ([]GraveDiagnostic, error) {
	ro := s.WithContext(s.Store.Context())
	ro.readOnlyOwners = true
	st, err := ro.Store.Inspect()
	if err != nil {
		return nil, err
	}
	pending, scanErr := ro.pendingGraves(st)
	dirs := ro.verifiedBurialDirs(st)
	out := make([]GraveDiagnostic, 0, len(pending))
	for _, p := range pending {
		out = append(out, ro.diagnosePendingGrave(p, dirs))
	}
	return out, scanErr
}

func (s *Service) diagnosePendingGrave(p PendingGrave, dirs map[int64]verifiedGraveDir) GraveDiagnostic {
	d := GraveDiagnostic{
		ID:       p.Number(),
		Manifest: p.Manifest,
		Status:   p.Status,
		Kind:     defaultDiagnosticKind(p.Status),
		Error:    p.Error,
	}
	if p.Burial == nil {
		d.Path = p.Path
		if d.Path == "" {
			d.Path = p.Manifest
		}
		if p.root != "" && p.Status == "unverifiable" {
			s.applyMissingRootDiagnosis(&d, p.root)
		}
		return d
	}
	b := *p.Burial
	d.Path, d.Grave, d.IsDir, d.Size = b.Path, b.Grave, b.IsDir, b.Size
	if b.IsExternal() {
		return d
	}
	if _, err := s.verifyGrave(b); err == nil {
		d.CanResurrect = p.Status == "purging" || p.Status == "pending"
	}
	if p.Status == "purging" || strings.Contains(strings.ToLower(p.Error), "hard link") {
		s.applyHardlinkDiagnosis(&d, b, dirs)
	}
	if !d.CanResurrect && !d.CanForcePurge && (p.Status == "unverifiable" || p.Status == "purging" || p.Status == "identity-mismatch") {
		s.applyMissingBurialDiagnosis(&d, b)
	}
	return d
}

func defaultDiagnosticKind(status string) string {
	switch status {
	case "purging":
		return GraveKindPurgingStuck
	case "empty":
		return GraveKindEmpty
	case "pending":
		return GraveKindPending
	default:
		return GraveKindOther
	}
}

func (s *Service) applyHardlinkDiagnosis(d *GraveDiagnostic, b Burial, dirs map[int64]verifiedGraveDir) {
	info := s.analyzeBurialHardlinks(b, dirs)
	d.HardlinkFiles = info.hardlinkFiles
	d.ExternalLinks = info.externalLinks
	d.ExternalSamples = info.externalSamples
	d.PeerBurialIDs = info.peerIDs
	d.PeerPaths = info.peerPaths
	switch {
	case info.externalLinks > 0:
		d.Kind = GraveKindExternalHardlink
		d.CanForcePurge = false
	case info.hardlinkFiles > 0 && !info.incomplete && info.err == nil:
		d.Kind = GraveKindInternalHardlink
		d.CanForcePurge = true
	}
}

func (s *Service) verifiedBurialDirs(st State) map[int64]verifiedGraveDir {
	dirs := make(map[int64]verifiedGraveDir)
	for _, b := range st.Burials {
		if b.IsExternal() || b.GraveID == nil || b.Identity == nil || b.IdentityMismatch != "" {
			continue
		}
		dir, err := s.graveDir(b)
		if err != nil {
			continue
		}
		got, err := s.FS.Identify(dir)
		if err != nil || !b.GraveID.Matches(got) {
			continue
		}
		realDir, err := s.FS.RealPath(dir)
		if err != nil {
			continue
		}
		dirs[b.ID] = verifiedGraveDir{burial: b, dir: dir, realDir: filepath.Clean(realDir)}
	}
	return dirs
}

func allowedGraveDirsForVolume(dirs map[int64]verifiedGraveDir, target Burial) []string {
	if target.GraveID == nil {
		return nil
	}
	out := make([]string, 0, len(dirs))
	for _, entry := range dirs {
		if entry.burial.GraveID != nil && (entry.burial.GraveID.SameVolume(*target.GraveID) || target.GraveID.SameVolume(*entry.burial.GraveID)) {
			out = append(out, entry.realDir)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func (s *Service) analyzeBurialHardlinks(b Burial, dirs map[int64]verifiedGraveDir) hardlinkAnalysis {
	var out hardlinkAnalysis
	inspector, ok := s.FS.(corefs.HardlinkInspector)
	if !ok {
		out.incomplete = true
		return out
	}
	if _, ok := dirs[b.ID]; !ok {
		out.incomplete = true
		return out
	}
	ctx := &hardlinkScanCtx{
		svc:       s,
		inspector: inspector,
		burial:    b,
		dirs:      dirs,
		peerSeen:  make(map[int64]bool),
		out:       &out,
	}
	ctx.walk(b.Grave)
	return out
}

type hardlinkScanCtx struct {
	svc       *Service
	inspector corefs.HardlinkInspector
	burial    Burial
	dirs      map[int64]verifiedGraveDir
	peerSeen  map[int64]bool
	visited   int
	out       *hardlinkAnalysis
}

func (c *hardlinkScanCtx) walk(path string) {
	if c.out.incomplete || c.out.err != nil {
		return
	}
	c.visited++
	if c.visited > maxHardlinkScanEntries {
		c.out.incomplete = true
		return
	}
	id, mode, links, err := c.inspector.InspectHardlinks(path)
	if err != nil {
		c.out.err = err
		return
	}
	if !c.burial.GraveID.SameVolume(id) {
		c.out.incomplete = true
		return
	}
	if mode&fs.ModeIrregular != 0 {
		c.out.incomplete = true
		return
	}
	if mode&fs.ModeSymlink != 0 {
		return
	}
	if mode.IsDir() {
		entries, err := os.ReadDir(path)
		if err != nil {
			c.out.err = err
			return
		}
		for _, e := range entries {
			c.walk(filepath.Join(path, e.Name()))
		}
		return
	}
	if links > 1 {
		c.svc.classifyFileHardlinks(c.inspector, path, links, c.burial.ID, c.dirs, c.peerSeen, c.out)
	}
}

func (s *Service) classifyFileHardlinks(
	inspector corefs.HardlinkInspector,
	path string,
	links uint32,
	selfID int64,
	dirs map[int64]verifiedGraveDir,
	peerSeen map[int64]bool,
	out *hardlinkAnalysis,
) {
	out.hardlinkFiles++
	realPath, err := s.FS.RealPath(path)
	if err != nil {
		out.err = err
		return
	}
	names, err := inspector.HardlinkNames(realPath)
	if err != nil {
		out.err = err
		return
	}
	if uint32(len(names)) < links {
		out.incomplete = true
		return
	}
	for _, linkPath := range names {
		canon, err := s.FS.RealPath(linkPath)
		if err != nil {
			out.incomplete = true
			return
		}
		ownerID, matched := s.matchVerifiedGraveDir(filepath.Clean(canon), dirs)
		if !matched {
			out.externalLinks++
			if len(out.externalSamples) < maxExternalSamples {
				out.externalSamples = append(out.externalSamples, canon)
			}
			continue
		}
		if ownerID != selfID && !peerSeen[ownerID] {
			peerSeen[ownerID] = true
			out.peerIDs = append(out.peerIDs, ownerID)
			out.peerPaths = append(out.peerPaths, dirs[ownerID].burial.Path)
		}
	}
}

func (s *Service) matchVerifiedGraveDir(cleanPath string, dirs map[int64]verifiedGraveDir) (int64, bool) {
	for id, entry := range dirs {
		if s.pathWithinDir(cleanPath, entry.realDir) {
			return id, true
		}
	}
	return 0, false
}

func (s *Service) pathWithinDir(cleanPath, cleanRoot string) bool {
	if same, err := s.sameDirectory(cleanPath, cleanRoot); err == nil && same {
		return true
	}
	rel, err := filepath.Rel(cleanRoot, cleanPath)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return false
	}
	prefix := strings.TrimRight(cleanPath[:len(cleanPath)-len(rel)], `\/`)
	if len(prefix) == 2 && prefix[1] == ':' {
		prefix += `\`
	}
	same, err := s.sameDirectory(prefix, cleanRoot)
	return err == nil && same
}

// verifyGraveAllowHardlinks mirrors verifyGrave, allowing a single buried file
// with multiple hard links ONLY when all links reside inside allowedDirs.
func (s *Service) verifyGraveAllowHardlinks(b Burial, allowedDirs []string) (string, error) {
	if b.IdentityMismatch != "" {
		return "", fmt.Errorf("#%d: identity mismatch; never purge: %s: %w", b.ID, b.IdentityMismatch, ErrUnsafe)
	}
	for _, id := range []*Identity{b.Identity, b.GraveID} {
		if id != nil {
			if err := id.RequirePersistent(); err != nil {
				return "", err
			}
		}
	}
	dir, err := s.verifyGrave(b)
	if err == nil || b.IsDir || !errors.Is(err, ErrUnsafe) || len(allowedDirs) == 0 {
		return dir, err
	}
	inspector, ok := s.FS.(corefs.HardlinkInspector)
	if !ok {
		return "", err
	}
	dir, dirErr := s.graveDir(b)
	if dirErr != nil || b.GraveID == nil || b.Identity == nil {
		return "", err
	}
	gotDir, idErr := s.FS.Identify(dir)
	if idErr != nil || gotDir != *b.GraveID {
		return "", err
	}
	entries, readErr := os.ReadDir(dir)
	if readErr != nil || len(entries) != 1 || !strings.EqualFold(entries[0].Name(), filepath.Base(b.Grave)) {
		return "", err
	}
	gotObj, mode, links, inspectErr := inspector.InspectHardlinks(b.Grave)
	if inspectErr != nil || mode.IsDir() || mode&(fs.ModeSymlink|fs.ModeIrregular) != 0 || gotObj != *b.Identity || links <= 1 {
		return "", err
	}
	realGrave, realErr := s.FS.RealPath(b.Grave)
	if realErr != nil {
		return "", err
	}
	names, namesErr := inspector.HardlinkNames(realGrave)
	if namesErr != nil || uint32(len(names)) < links {
		return "", err
	}
	for _, n := range names {
		canon, canonErr := s.FS.RealPath(n)
		if canonErr != nil || !s.withinAnyDir(filepath.Clean(canon), allowedDirs) {
			return "", fmt.Errorf("hard link exists outside graveyard (%s): %w", n, ErrUnsafe)
		}
	}
	return dir, nil
}

func (s *Service) withinAnyDir(cleanPath string, roots []string) bool {
	for _, root := range roots {
		if s.pathWithinDir(cleanPath, root) {
			return true
		}
	}
	return false
}

// PurgeInternalHardlinkedBurial executes an explicitly user-authorized purge of
// a stuck burial after re-verifying in real time that 0 hard links exist outside
// this ledger's verified graveyard and no active tracked item lives inside it.
func (s *Service) PurgeInternalHardlinkedBurial(id int64) (result GraveResult, finalErr error) {
	s = s.WithContext(context.WithoutCancel(s.Store.Context()))
	s, flushAudit := s.auditBatch(false)
	defer func() { finalErr = errors.Join(finalErr, flushAudit()) }()
	result = GraveResult{Ref: fmt.Sprintf("#%d", id)}
	err := s.withGraveyardLock(func() error {
		return s.purgeInternalHardlinkedLocked(id, &result)
	})
	return result, errors.Join(err, finalErr)
}

func (s *Service) purgeInternalHardlinkedLocked(id int64, r *GraveResult) error {
	st, err := s.Store.Read()
	if err != nil {
		return err
	}
	idx := st.BurialIndex(id)
	if idx < 0 {
		r.Error = fmt.Sprintf("grave #%d not found", id)
		return nil
	}
	b := st.Burials[idx]
	r.Burial = &b
	if b.IsExternal() || b.IdentityMismatch != "" {
		r.Error = fmt.Sprintf("#%d: burial cannot use internal-hardlink recovery", id)
		return nil
	}
	if err := s.requirePurgeAuditSpace(b, false); err != nil {
		return err
	}
	dirs := s.verifiedBurialDirs(st)
	allowedDirs := allowedGraveDirsForVolume(dirs, b)
	if _, err := s.verifyGraveAllowHardlinks(b, allowedDirs); err != nil {
		r.Error = "refusing to purge: " + err.Error()
		return nil
	}
	if err := s.verifyNoActiveItemsInHardlinkedGrave(b); err != nil {
		r.Error = fmt.Sprintf("protected grave #%d: %v", b.ID, err)
		return nil
	}
	analysis := s.analyzeBurialHardlinks(b, dirs)
	if analysis.err != nil || analysis.incomplete || analysis.externalLinks > 0 {
		r.Error = formatExternalHardlinkRefusal(b.ID, analysis)
		return nil
	}
	if err := s.cleanRecordedManifest(b, st); err != nil {
		r.Error = err.Error()
		return nil
	}
	if err := s.beginPurge(r.Burial, "explicit internal-hardlink recovery"); err != nil {
		return err
	}
	if err := s.purgeVerifiedWithHardlinks(*r.Burial, allowedDirs); err != nil {
		r.Error = fmt.Sprintf("#%d: %v", b.ID, err)
		_ = s.retryPurge(r.Burial, r.Error)
		return nil
	}
	r.Action = ActionPurged
	r.Detail = "internal-hardlink recovery"
	return s.commitPurge(*r)
}

func formatExternalHardlinkRefusal(id int64, info hardlinkAnalysis) string {
	if info.externalLinks > 0 {
		sample := ""
		if len(info.externalSamples) > 0 {
			sample = " (" + info.externalSamples[0] + ")"
		}
		return fmt.Sprintf("#%d: refusing to purge: %d hard link(s) still exist outside the graveyard%s: %v", id, info.externalLinks, sample, ErrUnsafe)
	}
	if info.err != nil {
		return fmt.Sprintf("#%d: refusing to purge: cannot verify hard links: %v", id, info.err)
	}
	return fmt.Sprintf("#%d: refusing to purge: hard-link verification incomplete: %v", id, ErrUnsafe)
}

func (s *Service) verifyNoActiveItemsInHardlinkedGrave(b Burial) error {
	inspector, ok := s.FS.(corefs.HardlinkInspector)
	if !ok {
		return ErrUnsafe
	}
	found := make(map[string]bool)
	visited := 0
	if err := collectGraveFileIDs(inspector, b.Grave, b.GraveID.Serial, found, &visited); err != nil {
		return err
	}
	return s.Store.ViewItems(func(items []Item) error {
		for _, it := range items {
			if it.IsExternal() {
				continue
			}
			if it.Identity == nil {
				return fmt.Errorf("cannot exclude active item #%d without an identity", it.ID)
			}
			if (it.Identity.SameVolume(*b.GraveID) || b.GraveID.SameVolume(*it.Identity)) && found[it.Identity.FileID] {
				return fmt.Errorf("grave contains protected active item #%d", it.ID)
			}
		}
		return nil
	})
}

func collectGraveFileIDs(inspector corefs.HardlinkInspector, path string, serial uint64, found map[string]bool, visited *int) error {
	*visited++
	if *visited > maxHardlinkScanEntries {
		return fmt.Errorf("directory exceeds hard-link recovery scan limit: %w", ErrUnsafe)
	}
	id, mode, _, err := inspector.InspectHardlinks(path)
	if err != nil {
		return err
	}
	if !corefs.SameVolume(serial, id.Serial) {
		return ErrUnsafe
	}
	found[id.FileID] = true
	if mode&fs.ModeIrregular != 0 {
		return ErrUnsafe
	}
	if mode&fs.ModeSymlink != 0 || !mode.IsDir() {
		return nil
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if err := collectGraveFileIDs(inspector, filepath.Join(path, e.Name()), serial, found, visited); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) purgeVerifiedWithHardlinks(b Burial, allowedDirs []string) error {
	var ids corefs.ProtectedIDs
	guard := s.Store.GuardItems(func(items []Item) error {
		ids = make(corefs.ProtectedIDs)
		for _, it := range items {
			if it.IsExternal() {
				continue
			}
			if it.Identity == nil {
				return fmt.Errorf("cannot exclude active item #%d without an identity", it.ID)
			}
			if it.Identity.SameVolume(*b.GraveID) || b.GraveID.SameVolume(*it.Identity) {
				ids[it.Identity.FileID] = true
			}
		}
		return nil
	})
	stage := ""
	if b.PurgeIntent != nil {
		stage = b.PurgeIntent.Stage
	}
	plan := corefs.PurgePlan{
		Name:             filepath.Base(b.Grave),
		Object:           *b.Identity,
		Stage:            stage,
		AllowHardlinksIn: allowedDirs,
		Guard:            func(check func(corefs.ProtectedIDs) error) error { return guard(func() error { return check(ids) }) },
	}
	if err := s.resumePurgePlan(b, &plan); err != nil {
		return err
	}
	if err := plan.WithObject(b.Identity.FileID, false, nil); err != nil {
		return err
	}
	return s.FS.PurgeGrave(filepath.Dir(b.Grave), *b.GraveID, plan)
}

// ResurrectStuckBurial lets the user explicitly cancel a stuck purge intent and
// resurrect the remaining verified buried object back to its original path
// without overwriting anything at the destination.
func (s *Service) ResurrectStuckBurial(id int64) (result GraveResult, finalErr error) {
	s, notify := s.trackChanges()
	defer notify()
	s, flushAudit := s.auditBatch(false)
	defer func() { finalErr = errors.Join(finalErr, flushAudit()) }()
	result = GraveResult{Ref: fmt.Sprintf("#%d", id)}
	err := s.withGraveyardLock(func() error {
		return s.resurrectStuckLocked(id, &result)
	})
	return result, errors.Join(err, finalErr)
}

func (s *Service) resurrectStuckLocked(id int64, result *GraveResult) error {
	state, err := s.Store.Read()
	if err != nil {
		return err
	}
	idx := state.BurialIndex(id)
	if idx < 0 {
		result.Error = fmt.Sprintf("grave #%d not found", id)
		return nil
	}
	b := state.Burials[idx]
	result.Burial = &b
	if b.PurgeIntent == nil {
		return s.resurrectBurial(result, b, state)
	}
	if b.IsExternal() {
		result.Error = fmt.Sprintf("#%d: external burial cannot clear purge intent", id)
		return nil
	}
	done, err := s.recoverRecordedResurrection(result, b, state)
	if done || err != nil {
		return err
	}
	dir, err := s.verifyGrave(b)
	if err != nil {
		result.Error = err.Error()
		return nil
	}
	if err := requireAuditSpace(&state); err != nil {
		return err
	}
	if err := s.cleanEmptyPurgeStage(dir, b); err != nil {
		result.Error = err.Error()
		return nil
	}
	// Preserve PurgeIntent and retry backoff intact until commitResurrection
	// atomically removes the burial, so a failed restore never drops backoff.
	return s.restoreBurial(result, b, state)
}

func (s *Service) cleanEmptyPurgeStage(dir string, b Burial) error {
	if runtime.GOOS == "windows" || b.PurgeIntent == nil {
		return nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	stage, _ := gravePurgeStage(b, entries)
	if stage == "" {
		return nil
	}
	stagePath := filepath.Join(dir, stage)
	id, mode, err := s.FS.Inspect(stagePath)
	if err != nil || !mode.IsDir() || mode&(fs.ModeSymlink|fs.ModeIrregular) != 0 || b.GraveID == nil || !b.GraveID.SameVolume(id) {
		return fmt.Errorf("#%d: unsafe purge staging directory %s: %w", b.ID, stage, ErrUnsafe)
	}
	stageEntries, err := os.ReadDir(stagePath)
	if err != nil {
		return err
	}
	if len(stageEntries) != 0 {
		return fmt.Errorf("#%d: purge staging directory %s is not empty: %w", b.ID, stage, ErrUnsafe)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	return root.Remove(stage)
}
