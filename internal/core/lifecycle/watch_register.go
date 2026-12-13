package lifecycle

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/woodfishhhh/obituary/internal/core/guard"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/pathutil"
)

// RegisterWatchChild retains first-seen age and refreshes modified deadlines.
// Registration and observations share Add's identity/conflict checks and the
// policy revision under the existing store lock.
func (s *Service) RegisterWatchChild(policy WatchPolicy, path string) error {
	if pathutil.IsExplorerMetadata(filepath.Base(path)) {
		return &RefusedError{Path: path, Reason: "Explorer label infrastructure is never registered automatically"}
	}
	if guard.IsSystemMetadata(filepath.Base(path)) {
		return &RefusedError{Path: path, Reason: "system metadata is never registered automatically"}
	}
	if s.isDesktopWatch(policy) && guard.IsDesktopShortcut(filepath.Base(path)) {
		return &RefusedError{Path: path, Reason: "desktop shortcut is protected by default"}
	}
	if watchDownload(path) {
		return nil
	}
	if insideGitMetadata(path) {
		return &RefusedError{Path: path, Reason: "Git metadata is never registered automatically"}
	}
	c, err := s.inspectContext(s.Store.Context(), path, false)
	if err == nil {
		err = c.identity.RequirePersistent()
	}
	if err != nil {
		return err
	}
	var event *Event
	var filterRefused error
	err = s.Store.UpdateHot(func(st *State) error {
		p, watchRoot, real, rel, err := s.watchRegistrationPolicy(st, policy, c)
		if err != nil {
			return err
		}
		if err := s.checkWatchChildCandidate(st, p, watchRoot, real, rel, c); err != nil {
			if ev, dropped := s.dropFilteredWatchItem(st, p.ID, c, err); dropped {
				event, filterRefused = ev, err
				return nil
			}
			return err
		}
		if watchExempt(st, p.ID, c.identity) {
			return errWatchUnchanged
		}
		if idx := st.FindIdentity(c.identity); idx >= 0 {
			return s.refreshWatchItem(st, idx, p, c)
		}
		if err := s.checkWatchCap(st, p, c); err != nil {
			return err
		}
		roots := s.resolveGraveyardRoots(*st, path)
		if err := s.checkWatchNew(st, c, roots); err != nil {
			return err
		}
		item, err := s.newWatchItem(p, c, rel)
		if err != nil {
			return err
		}
		item.ID = st.NextID
		st.NextID++
		st.Items = append(st.Items, item)
		detail := "folder policy " + p.Lifespan + " from " + p.Age
		if isEmptyDirWatchItem(item) {
			detail = "folder policy empty dir " + p.Lifespan + " from empty-since"
		}
		event = &Event{Time: s.now(), Action: ActionAdded, ID: item.ID, Path: item.Path, Detail: detail}
		return nil
	})
	if errors.Is(err, errWatchUnchanged) {
		return nil
	}
	if err != nil {
		return err
	}
	if event != nil {
		if auditErr := s.Store.RecordCommitted(*event); auditErr != nil && filterRefused == nil {
			return auditErr
		}
	}
	return filterRefused
}

func (s *Service) checkWatchNew(st *State, c *candidate, roots []resolvedGraveyardRoot) error {
	if c.isDir {
		// Directories only receive dates; descendant keep decisions are shown
		// in their burial proposal instead of suppressing that proposal.
		return s.checkNew(st, c, roots)
	}
	return s.checkAutomaticNew(st, c, roots)
}

// WatchPolicyStaleReason is the refusal reason returned when a policy was
// removed, revised, or moved back to pending before a child could register.
const WatchPolicyStaleReason = "folder policy changed or awaits approval"

func (s *Service) checkWatchChildCandidate(st *State, p WatchPolicy, watchRoot, real, rel string, c *candidate) error {
	if p.EffectiveCleanEmptyDirs() && c.isDir {
		nested, err := s.resolveNestedWatchPolicies(st.Watches, p, watchRoot)
		if err != nil {
			return err
		}
		if _, err := s.checkCleanableEmptyDir(st, p, watchRoot, real, rel, c.identity, nested); err != nil {
			return err
		}
	}
	return s.checkWatchFilter(p, real, rel, c.identity, c.isDir)
}

func (s *Service) watchRegistrationPolicy(st *State, snapshot WatchPolicy, c *candidate) (WatchPolicy, string, string, string, error) {
	idx := slices.IndexFunc(st.Watches, func(p WatchPolicy) bool { return p.ID == snapshot.ID && p.Rev == snapshot.Rev })
	if idx < 0 || st.Watches[idx].Consent != ConsentApproved {
		return WatchPolicy{}, "", "", "", &RefusedError{Path: c.path, Reason: WatchPolicyStaleReason}
	}
	p := st.Watches[idx]
	if p.IsRecursive() && c.isDir && !p.EffectiveCleanEmptyDirs() {
		return p, "", "", "", &RefusedError{Path: c.path, Reason: WatchRecursiveFilesOnlyReason}
	}
	watchRoot, err := s.WatchPath(p)
	if err != nil {
		return p, "", "", "", err
	}
	real, err := s.FS.RealPath(c.path)
	if err != nil {
		return p, watchRoot, "", "", err
	}
	if err := s.checkNestedWatchPolicy(st, p, watchRoot, real); err != nil {
		return p, watchRoot, "", "", err
	}
	const notChild = "not a top-level child of the watched folder"
	rel, ancestors, err := s.walkWatchAncestors(p, watchRoot, c.path, real, notChild)
	if err != nil {
		return p, watchRoot, "", "", err
	}
	if err := s.checkWatchAncestors(p, real, ancestors, notChild); err != nil {
		return p, watchRoot, "", "", err
	}
	if err := s.checkWatchExclusions(p, c.path, c.identity); err != nil {
		return p, watchRoot, "", "", err
	}
	if err := s.checkWatchedFolders(st, c.path, c.identity, c.isDir); err != nil {
		return p, watchRoot, "", "", err
	}
	return p, watchRoot, real, rel, nil
}

func (s *Service) checkWatchCap(st *State, p WatchPolicy, c *candidate) error {
	if !p.IsRecursive() {
		return nil
	}
	count := 0
	for _, it := range st.Items {
		if it.Source == ledger.SourceWatch && it.WatchID == p.ID {
			count++
		}
	}
	if count >= p.EffectiveMaxItems() {
		return &RefusedError{Path: c.path, Reason: fmt.Sprintf("%s (%d)", WatchCapReachedReason, p.EffectiveMaxItems())}
	}
	return nil
}

func (s *Service) newWatchItem(p WatchPolicy, c *candidate, rel string) (Item, error) {
	if s.Owner == nil {
		return Item{}, fmt.Errorf("folder policies require Git ownership checks")
	}
	root, tracked, err := s.Owner(c.path)
	if err != nil {
		return Item{}, err
	}
	if tracked {
		return Item{}, &RefusedError{Path: c.path, Reason: "Git tracks it or something inside it"}
	}
	if !samePath(root, p.Project) {
		return Item{}, &RefusedError{Path: c.path, Reason: "the folder's Git ownership changed; set its policy again"}
	}
	if root != "" && s.Recheck != nil {
		if err := s.Recheck(root, c.path, c.isDir); err != nil {
			return Item{}, err
		}
	}
	var snap WatchSnapshot
	var release func()
	if p.EffectiveCleanEmptyDirs() && c.isDir {
		snap, release, err = s.observeEmptyDirWatch(c.path, c.identity)
	} else {
		snap, release, err = s.observeWatchChild(c.path, c.identity, c.isDir, p.Age)
	}
	if err != nil {
		return Item{}, err
	}
	defer release()
	if reason := watchFilterSkipReason(p, rel, snap.Size, c.isDir); reason != "" {
		return Item{}, &RefusedError{Path: c.path, Reason: reason}
	}
	got, err := s.FS.Identify(c.path)
	if err != nil {
		return Item{}, err
	}
	if got != c.identity {
		return Item{}, ErrUnsafe
	}
	it := Item{Path: c.path, IsDir: c.isDir, Identity: &c.identity,
		CreatedAt: s.now(), Source: "watch", WatchID: p.ID, Project: root}
	err = updateWatchTiming(&it, p, snap, s.now())
	return it, err
}

var errWatchUnchanged = errors.New("watch observation unchanged")

func (s *Service) refreshWatchItem(st *State, idx int, p WatchPolicy, c *candidate) error {
	it := &st.Items[idx]
	if it.Source != "watch" || it.WatchID != p.ID {
		return errWatchUnchanged
	}
	age := p.Age
	if it.Watch != nil {
		age = it.Watch.Age
	}
	var snap WatchSnapshot
	var release func()
	var err error
	if isEmptyDirWatchItem(*it) || p.EffectiveCleanEmptyDirs() && c.isDir {
		snap, release, err = s.observeEmptyDirWatch(c.path, c.identity)
	} else {
		snap, release, err = s.observeWatchChild(c.path, c.identity, c.isDir, age)
	}
	if err != nil {
		return err
	}
	defer release()
	rev := it.Rev
	if err := updateWatchTiming(it, p, snap, s.now()); err != nil {
		return err
	}
	// Old POSIX sweeps could exhaust every retry while writer exclusion was unavailable.
	if posixWatchFile(*it) && strings.HasPrefix(it.LastError, "excluding concurrent writers is unavailable;") {
		it.Attempts, it.NextAttempt, it.LastError = 0, time.Time{}, ""
		it.Rev++
	}
	if it.Rev == rev {
		return errWatchUnchanged
	}
	dropWatchBurial(st, it.ID)
	return nil
}
