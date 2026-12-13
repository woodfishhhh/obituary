package explorer

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/woodfishhhh/obituary/internal/config"
	corefs "github.com/woodfishhhh/obituary/internal/core/fs"
	"github.com/woodfishhhh/obituary/internal/core/guard"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"github.com/woodfishhhh/obituary/internal/i18n"
	"github.com/woodfishhhh/obituary/internal/pathutil"
	"github.com/woodfishhhh/obituary/internal/project"
)

// Options selects where display-only dates are enabled. Folders contains the
// current Downloads and Desktop known-folder paths, supplied by the caller.
type Options struct {
	Enabled, InGit, Everywhere bool
	Folders                    []string
	Language                   i18n.Language // Empty uses the current interface language.
}

type directory struct {
	Tag             string          `json:"tag,omitempty"`
	PreviousTag     string          `json:"previousTag,omitempty"`
	Path            string          `json:"path"`
	Identity        corefs.Identity `json:"identity"`
	Candidate       bool            `json:"-"` // No write has been attempted in this sync.
	PermissionError string          `json:"permissionError,omitempty"`
	FailureCount    int             `json:"failureCount,omitempty"`
	LastFailureAt   time.Time       `json:"lastFailureAt,omitempty"`
	NextRetryAt     time.Time       `json:"nextRetryAt,omitempty"`
	NoOwnedLabels   bool            `json:"noOwnedLabels,omitempty"`
}

type projection struct {
	dates map[string]map[string]time.Time
	dirs  map[string]directory
	auth  map[string]authorization
}

var (
	findProject        = project.FindContext
	nowFunc            = time.Now
	persistDirectories = saveDirectories
)

// Sync reconciles the current ledger with directories previously labelled by
// this home. The shared lock serializes CLI and daemon projections; it never
// holds store.lock while writing Explorer files or asking Git.
func Sync(svc *lifecycle.Service, options Options) error {
	if err := os.MkdirAll(svc.Store.Home, 0o700); err != nil {
		return err
	}
	release, ok, err := ledger.TryLockExclusive(filepath.Join(svc.Store.Home, "explorer.lock"))
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("explorer sync busy; next tick will reconcile")
	}
	defer release()
	index := filepath.Join(svc.Store.Home, "explorer.json")
	previous, err := loadDirectories(index)
	if err != nil {
		return err
	}
	state, err := svc.Store.ReadSnapshot()
	if err != nil {
		return err
	}
	if options.Language == "" {
		options.Language = config.UILanguage()
	}
	return projectLabels(svc, index, state, previous, options)
}

func projectDirectories(svc *lifecycle.Service, index string, state ledger.State, previous map[string]directory, options Options) error {
	wanted, err := desired(svc, state, options)
	if err != nil {
		return err
	} // retain all old labels when a location is uncertain
	for _, old := range previous {
		wanted.dirs[directoryKey(old.Identity)] = old
	}
	return syncDirectories(svc, index, wanted, options.Language, previous)
}

type preparedDirectory struct {
	id, path string
	dir      directory
	plan     *Plan
}

// persistedBytes is the deterministic baseline for avoiding redundant writes.
// Candidate entries have never been written and must not reach disk.
func persistedBytes(dirs map[string]directory) ([]byte, bool) {
	if dirs == nil {
		return nil, false
	}
	return persistedDirectories(dirs, nil), true
}

func persistedDirectories(dirs map[string]directory, unchanged []byte) []byte {
	data, err := marshalPersistedDirectories(dirs)
	if err != nil {
		return unchanged
	}
	return data
}

func marshalPersistedDirectories(dirs map[string]directory) ([]byte, error) {
	targets := make(map[string]directory, len(dirs))
	for id, dir := range dirs {
		if !dir.Candidate {
			targets[id] = dir
		}
	}
	return json.Marshal(targets)
}

func syncDirectories(svc *lifecycle.Service, index string, wanted projection, lang i18n.Language, previous map[string]directory) error {
	lastPersisted, hasBaseline := persistedBytes(previous)
	prepared, failures := prepareDirectories(svc, wanted, lang, nowFunc())
	nextPersisted, nextHasBaseline, err := persistPrepared(index, wanted, prepared, lastPersisted, hasBaseline)
	if err != nil {
		return err
	}
	lastPersisted, hasBaseline = nextPersisted, nextHasBaseline
	applyPrepared(wanted, prepared, nowFunc(), &failures)
	if final := persistedDirectories(wanted.dirs, lastPersisted); shouldPersist(final, lastPersisted, hasBaseline) {
		if err := persistDirectories(index, wanted.dirs); err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

func shouldPersist(current, lastPersisted []byte, hasBaseline bool) bool {
	if hasBaseline {
		return !bytes.Equal(current, lastPersisted)
	}
	return !bytes.Equal(current, []byte("{}"))
}

func prepareDirectories(svc *lifecycle.Service, wanted projection, lang i18n.Language, now time.Time) ([]preparedDirectory, []error) {
	ids := make([]string, 0, len(wanted.dirs))
	for id := range wanted.dirs {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	var prepared []preparedDirectory
	var failures []error
	for _, id := range ids {
		item, err := prepareDirectory(svc, wanted, id, lang, now)
		if err != nil {
			failures = append(failures, err)
			continue
		}
		if item != nil {
			prepared = append(prepared, *item)
		}
	}
	return prepared, failures
}

func prepareDirectory(svc *lifecycle.Service, wanted projection, id string, lang i18n.Language, now time.Time) (*preparedDirectory, error) {
	dir := wanted.dirs[id]
	path, err := svc.FS.Locate(dir.Identity)
	if errors.Is(err, corefs.ErrNotFound) {
		delete(wanted.dirs, id)
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", dir.Path, err)
	}
	if insideGraveyard(svc, path) || dir.inPermissionBackoff(now) {
		return nil, nil
	}
	auth := wanted.auth[path]
	auth.Identity = dir.Identity
	plan, err := Prepare(path, auth, wanted.dates[path], lang)
	if err != nil {
		if isPermissionError(err) {
			dir.recordPermissionFailure(path, err, now)
			wanted.dirs[id] = dir
		}
		return nil, fmt.Errorf("%s: %w", dir.Path, err)
	}
	if plan.NoOp() {
		dir.clearPermissionFailure()
		if len(wanted.dates[path]) == 0 {
			delete(wanted.dirs, id)
		} else {
			wanted.dirs[id] = dir
		}
		return nil, nil
	}
	if len(wanted.dates[path]) > 0 && auth.Project.Root != "" {
		if err := auth.Project.ExcludeExplorerLabels(); err != nil {
			return nil, fmt.Errorf("%s: %w", dir.Path, err)
		}
	}
	return &preparedDirectory{id: id, path: path, dir: dir, plan: plan}, nil
}

func persistPrepared(index string, wanted projection, prepared []preparedDirectory, lastPersisted []byte, hasBaseline bool) ([]byte, bool, error) {
	if len(prepared) == 0 {
		return lastPersisted, hasBaseline, nil
	}
	for i := range prepared {
		prepared[i].dir.Candidate = false
		wanted.dirs[prepared[i].id] = prepared[i].dir
	}
	current := persistedDirectories(wanted.dirs, lastPersisted)
	if !shouldPersist(current, lastPersisted, hasBaseline) {
		return lastPersisted, hasBaseline, nil
	}
	if err := persistDirectories(index, wanted.dirs); err != nil {
		return lastPersisted, hasBaseline, err
	}
	return current, true, nil
}

func applyPrepared(wanted projection, prepared []preparedDirectory, now time.Time, failures *[]error) {
	for _, d := range prepared {
		if err := d.plan.Apply(); err != nil {
			if isPermissionError(err) {
				d.dir.recordPermissionFailure(d.path, err, now)
				wanted.dirs[d.id] = d.dir
			}
			*failures = append(*failures, fmt.Errorf("%s: %w", d.path, err))
			continue
		}
		d.dir.clearPermissionFailure()
		if len(wanted.dates[d.path]) == 0 {
			delete(wanted.dirs, d.id)
		} else {
			wanted.dirs[d.id] = d.dir
		}
	}
}

func (d directory) inPermissionBackoff(now time.Time) bool {
	if d.PermissionError == "" || !d.NoOwnedLabels || d.NextRetryAt.IsZero() {
		return false
	}
	if !d.LastFailureAt.IsZero() && now.Before(d.LastFailureAt) {
		return false
	}
	if d.NextRetryAt.Sub(now) > 24*time.Hour {
		return false
	}
	return now.Before(d.NextRetryAt)
}

func (d *directory) recordPermissionFailure(path string, err error, now time.Time) {
	d.PermissionError = err.Error()
	d.FailureCount++
	d.LastFailureAt = now
	if path != "" {
		d.NoOwnedLabels = !hasOwnedLabels(path)
	}
	if d.NoOwnedLabels {
		d.Candidate = false
		d.NextRetryAt = now.Add(permissionBackoff(d.FailureCount))
	}
}

func (d *directory) clearPermissionFailure() {
	d.PermissionError = ""
	d.FailureCount = 0
	d.LastFailureAt = time.Time{}
	d.NextRetryAt = time.Time{}
	d.NoOwnedLabels = false
}

func permissionBackoff(attempts int) time.Duration {
	switch {
	case attempts <= 1:
		return 10 * time.Minute
	case attempts == 2:
		return 30 * time.Minute
	case attempts == 3:
		return 2 * time.Hour
	case attempts == 4:
		return 6 * time.Hour
	default:
		return 24 * time.Hour
	}
}

func recursiveWatchIDSet(watches []ledger.WatchPolicy) map[int64]bool {
	recursive := make(map[int64]bool)
	for _, p := range watches {
		if p.IsRecursive() {
			recursive[p.ID] = true
		}
	}
	return recursive
}

func desired(svc *lifecycle.Service, state ledger.State, options Options) (projection, error) {
	wanted := projection{make(map[string]map[string]time.Time), make(map[string]directory), make(map[string]authorization)}
	if !options.Enabled {
		return wanted, nil
	}
	folders, err := scopeFolders(svc.FS, options.Folders)
	if err != nil {
		return wanted, err
	}
	recursiveWatches := recursiveWatchIDSet(state.Watches)
	for _, item := range state.Items {
		if item.Identity == nil {
			continue
		}
		if item.WatchID != 0 && recursiveWatches[item.WatchID] {
			continue
		}
		path, err := livePath(svc, *item.Identity)
		if err != nil {
			return wanted, err
		}
		if path == "" || pathutil.IsExplorerMetadata(filepath.Base(path)) {
			continue
		}
		if err := wanted.add(svc, path, item, options, folders, recursiveWatches); err != nil {
			return wanted, err
		}
	}
	return wanted, nil
}

func scopeFolders(fs corefs.FS, folders []string) ([]string, error) {
	roots := make([]string, 0, len(folders))
	for _, folder := range folders {
		path, err := pathutil.Abs(folder)
		if err != nil {
			return nil, err
		}
		// Locate returns resolved long names, so compare known folders in the
		// same spelling, including redirected folders reached through a junction.
		path, err = fs.Resolve(path)
		if err != nil {
			return nil, err
		}
		roots = append(roots, path)
	}
	return roots, nil
}

func inFolders(fs corefs.FS, dir string, folders []string) (bool, error) {
	for {
		for _, folder := range folders {
			if same, err := fs.SameName(dir, folder); err != nil || same {
				return same, err
			}
		}
		parent := pathutil.Parent(dir)
		if parent == dir {
			return false, nil
		}
		dir = parent
	}
}

func directoryKey(id corefs.Identity) string { return fmt.Sprintf("%d:%s", id.Serial, id.FileID) }

func livePath(svc *lifecycle.Service, id corefs.Identity) (string, error) {
	path, err := svc.FS.Locate(id)
	if errors.Is(err, corefs.ErrNotFound) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	// A successful move can precede its ledger commit. Reuse the existing
	// protected-location rules so a stale Item never decorates a grave.
	err = svc.Guard.CheckContext(svc.Store.Context(), path, true)
	var refused *guard.RefusedError
	if errors.As(err, &refused) {
		return "", nil
	}
	return path, err
}

// insideGraveyard protects both the per-volume and home graveyards without
// applying Guard's protected-parent rules to Downloads or Desktop themselves.
func insideGraveyard(svc *lifecycle.Service, path string) bool {
	volumeGraves := filepath.Join(pathutil.VolumeRoot(path), ".obituary")
	if sameDir(path, volumeGraves) || pathInside(path, volumeGraves) {
		return true
	}
	if svc.Store.Home == "" {
		return false
	}
	homeGraves := filepath.Join(svc.Store.Home, "graveyard")
	resolved := homeGraves
	if real, err := svc.FS.Resolve(homeGraves); err == nil {
		resolved = real
	}
	return sameDir(path, homeGraves) || pathInside(path, homeGraves) ||
		sameDir(path, resolved) || pathInside(path, resolved)
}

func sameDir(a, b string) bool {
	return strings.EqualFold(normalizeGraveyardPath(a), normalizeGraveyardPath(b))
}

func pathInside(path, parent string) bool {
	path = normalizeGraveyardPath(path)
	parent = normalizeGraveyardPath(parent)
	if len(path) <= len(parent) {
		return false
	}
	prefix := strings.TrimRight(parent, `\/`)
	if len(path) <= len(prefix) || !strings.EqualFold(path[:len(prefix)], prefix) {
		return false
	}
	return path[len(prefix)] == filepath.Separator || path[len(prefix)] == '/'
}

func normalizeGraveyardPath(p string) string {
	p = filepath.Clean(p)
	if len(p) >= 8 && strings.EqualFold(p[:8], `\\?\unc\`) {
		return `\\` + p[8:]
	}
	if len(p) >= 7 && strings.HasPrefix(p, `\\?\`) && p[5] == ':' && (p[6] == '\\' || p[6] == '/') {
		return p[4:]
	}
	return p
}

func loadDirectories(path string) (map[string]directory, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var dirs map[string]directory
	err = json.Unmarshal(data, &dirs)
	return dirs, err
}

func saveDirectories(path string, dirs map[string]directory) error {
	data, err := marshalPersistedDirectories(dirs)
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer root.Close()
	name := filepath.Base(path) + ".tmp"
	if err := root.WriteFile(name, data, 0o600); err != nil {
		return err
	}
	return root.Rename(name, filepath.Base(path))
}
