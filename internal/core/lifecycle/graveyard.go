package lifecycle

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	corefs "github.com/woodfishhhh/obituary/internal/core/fs"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/pathutil"
)

const (
	ActionBuried          = ledger.ActionBuried
	ActionResurrected     = ledger.ActionResurrected
	ActionPurged          = ledger.ActionPurged
	ActionLost            = ledger.ActionLost
	ActionRecoveryPending = ledger.ActionRecoveryPending
	ActionNotExecuted     = ledger.ActionNotExecuted
	ActionBlocked         = ledger.ActionBlocked
	ReasonExpired         = ledger.ReasonExpired
	ReasonBury            = ledger.ReasonBury
)

// GraveResult describes what happened to one burial or requested path.
type GraveResult struct {
	Err             error          `json:"-"`
	Ref             string         `json:"ref"`
	Action          string         `json:"action,omitempty"`
	Burial          *Burial        `json:"burial,omitempty"`
	Path            string         `json:"path,omitempty"`  // where a resurrected item now lies
	Grave           string         `json:"grave,omitempty"` // moved location when burial commit is still pending
	Detail          string         `json:"detail,omitempty"`
	Error           string         `json:"error,omitempty"`
	Warning         string         `json:"warning,omitempty"`
	RecoveryCount   int            `json:"recoveryCount,omitempty"` // supplemental receipts, before display limiting
	RecoveryOmitted int            `json:"recoveryOmitted,omitempty"`
	QuotaOverflow   *QuotaOverflow `json:"quotaOverflow,omitempty"`
	QuotaEviction   *QuotaEviction `json:"quotaEviction,omitempty"`
}

func errorText(err error) string {
	if err != nil {
		return err.Error()
	}
	return ""
}

// GraveFailed reports whether any result carries an error.
func GraveFailed(results []GraveResult) bool {
	for _, r := range results {
		if r.Error != "" {
			return true
		}
	}
	return false
}

// ledgerKey tells ledgers apart on volumes they share: two data directories
// must never share a grave directory.
func (s *Service) ledgerKey() string {
	sum := sha256.Sum256([]byte(strings.ToLower(filepath.Clean(s.Store.Home))))
	return hex.EncodeToString(sum[:6])
}

func isPlainDriveRoot(root string) bool {
	return len(root) == 3 && root[1] == ':' && root[2] == '\\' &&
		(root[0] >= 'A' && root[0] <= 'Z' || root[0] >= 'a' && root[0] <= 'z')
}

// graveyardRoot is the graveyard on the same volume as path, so a burial is
// always a rename and never a copy: inside the data directory on its own
// volume, `<volume>\.obituary\graveyard\<ledger>` elsewhere.
func (s *Service) graveyardRoot(path string) string {
	sourceRoot, homeRoot := pathutil.VolumeRoot(path), pathutil.VolumeRoot(s.Store.Home)
	// Abs is Win32 string normalization, not an object/volume probe. It also
	// accepts the equivalent extended roots found in older ledger spellings.
	if !isPlainDriveRoot(sourceRoot) {
		if plain, err := pathutil.Abs(sourceRoot); err == nil {
			sourceRoot = plain
		}
	}
	if !isPlainDriveRoot(homeRoot) {
		if plain, err := pathutil.Abs(homeRoot); err == nil {
			homeRoot = plain
		}
	}
	if strings.EqualFold(sourceRoot, homeRoot) {
		return filepath.Join(s.Store.Home, "graveyard")
	}
	return filepath.Join(sourceRoot, ".obituary", "graveyard", s.ledgerKey())
}

// prepareGrave creates an exclusive destination without moving the object.
func (s *Service) prepareGrave(path string, id int64, at time.Time) (string, *Identity, error) {
	root := s.graveyardRoot(path)
	if err := s.checkGraveyardOwner(root, true); err != nil {
		return "", nil, err
	}
	var dir string
	for attempt := 0; ; attempt++ {
		suffix := make([]byte, 3)
		if _, err := rand.Read(suffix); err != nil {
			return "", nil, err
		}
		dir = filepath.Join(root, fmt.Sprintf("%d-%s-%s", id, at.UTC().Format("20060102T150405Z"), hex.EncodeToString(suffix)))
		err := s.FS.MakeGrave(dir)
		if err == nil {
			break
		}
		if !errors.Is(err, fs.ErrExist) || attempt >= 4 {
			return "", nil, fmt.Errorf("prepare grave: %w", err)
		}
	}
	graveID, err := s.FS.Identify(dir)
	if err != nil {
		_ = os.Remove(dir) // the empty grave just made
		return "", nil, err
	}
	grave := filepath.Join(dir, filepath.Base(path))
	if pathutil.IsReservedLeaf(filepath.Base(path)) {
		grave, err = pathutil.Abs(grave)
		if err != nil {
			_ = os.Remove(dir) // the empty grave just made
			return "", nil, err
		}
	}
	return grave, &graveID, nil
}

// graveDir returns the grave directory of b if it lies exactly one level
// under b's graveyard root and carries b's id.
func (s *Service) graveDir(b Burial) (string, error) {
	dir := filepath.Dir(b.Grave)
	if err := s.checkGraveyardOwner(s.graveyardRoot(b.Path), false); err != nil {
		return "", err
	}
	root, err := s.FS.RealPath(s.graveyardRoot(b.Path))
	if err != nil {
		if s.missingOnOnlineVolume(s.graveyardRoot(b.Path), err, burialVolume(b)) {
			_, graveErr := os.Lstat(dir)
			if s.missingOnOnlineVolume(dir, graveErr, burialVolume(b)) {
				return "", fmt.Errorf("graveyard root and grave directory are gone: %w", ErrNotFound)
			}
			return "", fmt.Errorf("#%d: expected graveyard root is missing; burial layout or ownership is unsupported: %w", b.ID, ErrUnsafe)
		}
		return "", fmt.Errorf("resolve graveyard root: %v", err) //nolint:errorlint // An offline volume's ErrNotFound must not discard the burial record.
	}
	parent, err := s.FS.RealPath(filepath.Dir(dir))
	if err != nil {
		return "", fmt.Errorf("resolve grave parent: %v", err) //nolint:errorlint // Parent lookup failure does not prove the grave is gone; retain it for retry.
	}
	sameRoot, err := s.sameDirectory(parent, root)
	if err != nil {
		return "", err
	}
	ok := sameRoot &&
		strings.HasPrefix(filepath.Base(dir), fmt.Sprintf("%d-", b.ID)) &&
		samePath(filepath.Base(b.Grave), filepath.Base(b.Path))
	if !ok {
		return "", fmt.Errorf("#%d: %s is not a grave in the graveyard", b.ID, b.Grave)
	}
	return dir, nil
}

// Callers first resolve RealPath, which preserves a final junction. Both its
// location and identity must match: identity alone follows that junction into
// a foreign root, while Unicode-folded names alone can conflate distinct roots.
func (s *Service) sameDirectory(a, b string) (bool, error) {
	equal, err := s.FS.SameName(a, b)
	if err != nil || !equal {
		return false, err
	}
	first, err := s.FS.Identify(a)
	if err != nil {
		return false, err
	}
	second, err := s.FS.Identify(b)
	if err != nil {
		return false, err
	}
	return first.Serial == second.Serial && first.FileID == second.FileID, nil
}

var errEmptyGrave = errors.New("grave is empty")

func burialVolume(b Burial) *Identity {
	if b.GraveID != nil {
		return b.GraveID
	}
	return b.Identity
}

// verifyGrave is the check every purge and resurrection passes first. The
// grave directory must be where b's graveyard puts it, still be the very
// directory Obituary created (its file ID; a junction or swap changes it),
// hold nothing but the buried object, and that object must be the one buried.
// A tampered or stale ledger therefore cannot aim either at anything else.
func (s *Service) verifyGrave(b Burial) (string, error) {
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
	dir, err := s.graveDir(b)
	if err != nil {
		return "", err
	}
	return s.verifyGraveAt(b, dir)
}

func (s *Service) verifyGraveAt(b Burial, dir string) (string, error) {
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
	if b.GraveID == nil || b.Identity == nil {
		return "", fmt.Errorf("#%d: the burial record lacks the identities needed to verify its grave", b.ID)
	}
	got, err := s.FS.Identify(dir)
	if err != nil {
		return "", fmt.Errorf("#%d: grave %s: %w", b.ID, dir, err)
	}
	if !b.GraveID.Matches(got) {
		return "", fmt.Errorf("#%d: %s is no longer the grave Obituary made (recorded %s, current %s): %w", b.ID, dir, formatIdentity(*b.GraveID), formatIdentity(got), ErrUnsafe)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	if len(entries) == 0 {
		return dir, fmt.Errorf("#%d: %w; its object was removed outside Obituary; obit purge %d clears the record", b.ID, errEmptyGrave, b.ID)
	}
	_, entries = gravePurgeStage(b, entries)
	if len(entries) != 1 || !strings.EqualFold(entries[0].Name(), filepath.Base(b.Grave)) {
		return "", fmt.Errorf("#%d: grave %s holds something besides the buried object: %w", b.ID, dir, ErrUnsafe)
	}
	got, err = s.FS.Identify(b.Grave)
	if err != nil {
		return "", fmt.Errorf("#%d: %w", b.ID, err)
	}
	if !b.Identity.Matches(got) {
		return "", fmt.Errorf("#%d: %s is not the object that was buried (recorded %s, current %s): %w", b.ID, b.Grave, formatIdentity(*b.Identity), formatIdentity(got), ErrUnsafe)
	}
	return dir, nil
}

// Old intents predate recorded stage names. Only one private directory of the
// exact historical nonce format may accompany the verified payload.
func gravePurgeStage(b Burial, entries []os.DirEntry) (string, []os.DirEntry) {
	if runtime.GOOS == "windows" || b.PurgeIntent == nil || len(entries) != 2 {
		return "", entries
	}
	for i, e := range entries {
		if !e.IsDir() || e.Type()&os.ModeSymlink != 0 {
			continue
		}
		plan := corefs.PurgePlan{Name: filepath.Base(b.Grave), Stage: e.Name()}
		if !plan.ValidStage() || b.PurgeIntent.Stage != "" && plan.Stage != b.PurgeIntent.Stage {
			continue
		}
		return plan.Stage, []os.DirEntry{entries[1-i]}
	}
	return "", entries
}

func (s *Service) withGraveyardLock(fn func() error) error {
	return s.Store.WithLock("graveyard.lock", true, fn)
}

// GraveyardView combines recorded burials with manifests still needing recovery.
type GraveyardView struct {
	Burials  []Burial
	Pending  []PendingGrave
	Restored []GraveResult
}

// ReadGraveyard prevents recovery from moving a manifest into the ledger between
// the two reads. It reads without migration, then reconciles verified restore
// intents under the exclusive graveyard lock. Lock waits honor context/deadline.
func (s *Service) ReadGraveyard() (view *GraveyardView, err error) {
	s, flushAudit := s.auditBatch(false)
	defer func() { err = errors.Join(err, flushAudit()) }()
	err = s.Store.WithLock("graveyard.lock", true, func() error {
		st, err := s.Store.ReadSnapshot()
		if err != nil {
			return err
		}
		pending, scanErr := s.pendingGraves(st)
		view = &GraveyardView{Burials: st.Burials}
		for _, p := range pending {
			if p.Status != "resurrected" && p.Status != "restore-committed" && p.Status != "restore-ready" && p.Status != "restore-abandoned" {
				view.Pending = append(view.Pending, p)
				continue
			}
			if err := s.Store.Context().Err(); err != nil {
				return err
			}
			tx := s.WithContext(context.WithoutCancel(s.Store.Context()))
			r, err := tx.recoverRestoreIntent(p)
			scanErr = errors.Join(scanErr, err)
			if commitFailed(err) {
				p.Error = err.Error()
				view.Pending = append(view.Pending, p)
				continue
			}
			if r.Warning != nil {
				p.Error = r.Warning.Error()
				if r.Committed {
					p.Status, p.Path = "restore-committed", r.Path
				}
				view.Pending = append(view.Pending, p)
			}
			if r.Committed {
				view.Restored = append(view.Restored, GraveResult{Ref: fmt.Sprintf("#%d", p.Burial.ID), Action: ActionResurrected, Burial: p.Burial, Path: r.Path, Warning: errorText(r.Warning)})
				for i, b := range view.Burials {
					if b.ID == p.Burial.ID {
						view.Burials = append(view.Burials[:i], view.Burials[i+1:]...)
						break
					}
				}
			}
		}
		return scanErr
	})
	return view, err
}

type resolvedGraveyardRoot struct {
	path string
	real string
	err  error
}

func (s *Service) resolveGraveyardRoots(st State, paths ...string) []resolvedGraveyardRoot {
	return s.resolveMissingGraveyardRoots(nil, s.graveyardRoots(st, paths...))
}

func (s *Service) resolveMissingGraveyardRoots(resolved []resolvedGraveyardRoot, roots []string) []resolvedGraveyardRoot {
	for _, root := range roots {
		if slices.ContainsFunc(resolved, func(known resolvedGraveyardRoot) bool { return samePath(known.path, root) }) {
			continue
		}
		real, err := s.FS.RealPath(root)
		resolved = append(resolved, resolvedGraveyardRoot{root, real, err})
	}
	return resolved
}

// Cache successful resolutions only: the first burial can create a root that
// was missing at the start of this very operation.
func (s *Service) insideGraveyard(roots []resolvedGraveyardRoot, path string) bool {
	for i := range roots {
		root := &roots[i]
		if samePath(path, root.path) || isInside(path, root.path) {
			return true
		}
		if root.err != nil {
			root.real, root.err = s.FS.RealPath(root.path)
		}
		if root.err == nil && (samePath(path, root.real) || isInside(path, root.real)) {
			return true
		}
	}
	return false
}

// HasPendingManifests reports whether any graveyard root currently holds an
// unretired manifest JSON file, without reading the ledger or acquiring locks.
func (s *Service) HasPendingManifests(st State) bool {
	for _, root := range s.graveyardRoots(st) {
		entries, err := os.ReadDir(root)
		if err != nil {
			if s.isPendingRootError(root, err) {
				return true
			}
			continue
		}
		for _, entry := range entries {
			if !entry.IsDir() && strings.HasSuffix(strings.ToLower(entry.Name()), ".json") {
				return true
			}
		}
	}
	return false
}

func (s *Service) isPendingRootError(root string, err error) bool {
	if s.FS == nil {
		return !errors.Is(err, os.ErrNotExist)
	}
	return !s.missingOnOnlineVolume(root, err, nil)
}

func (s *Service) graveyardRoots(st State, paths ...string) []string {
	roots := []string{filepath.Join(s.Store.Home, "graveyard")}
	seenVols := make(map[string]struct{}, 8)
	addPath := func(path string) {
		if path == "" {
			return
		}
		if vol := pathutil.VolumeRoot(path); vol != "" {
			if _, ok := seenVols[vol]; ok {
				return
			}
			seenVols[vol] = struct{}{}
			path = vol
		}
		abs, err := pathutil.Abs(path)
		if err != nil {
			return // an invalid input is reported by its command/ledger lookup
		}
		root := s.graveyardRoot(abs)
		for _, known := range roots {
			if samePath(root, known) {
				return
			}
		}
		roots = append(roots, root)
	}
	if st.GraveyardIndex != nil {
		paths = append(paths, st.GraveyardIndex.Volumes...)
	}
	for _, p := range paths {
		addPath(p)
	}
	for _, it := range st.Items {
		if it.IsExternal() {
			continue
		}
		addPath(it.Path)
		if it.Identity != nil {
			addPath(it.Identity.Volume)
		}
	}
	for _, b := range st.Burials {
		if !b.IsExternal() {
			addPath(b.Path)
		}
	}
	for _, c := range st.RestoreCleanups {
		if c.Burial.Grave != "" {
			addPath(c.Burial.Path)
		}
	}
	return roots
}

// Windows may report PATH_NOT_FOUND for a disconnected volume as well.
// Only a separately successful volume probe permits a lost-index conclusion.
func (s *Service) missingOnOnlineVolume(path string, err error, want *Identity) bool {
	if !errors.Is(err, os.ErrNotExist) && !errors.Is(err, ErrNotFound) {
		return false
	}
	volume := pathutil.VolumeRoot(path)
	if _, volumeErr := s.FS.RealPath(volume); volumeErr != nil {
		return false
	}
	got, volumeErr := s.FS.Identify(volume)
	return volumeErr == nil && (want == nil || corefs.SameVolume(want.Serial, got.Serial))
}
