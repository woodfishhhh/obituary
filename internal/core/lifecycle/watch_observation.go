package lifecycle

import (
	"crypto/sha256"
	"fmt"
	"hash"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/pathutil"
)

const WatchStableWindow = ledger.WatchStableWindow

func (s *Service) watchStableWindow() time.Duration {
	if s.WatchStableWindow > 0 {
		return s.WatchStableWindow
	}
	return WatchStableWindow
}

type WatchSnapshot = ledger.WatchSnapshot

type WatchTiming = ledger.WatchTiming

func (s *Service) observeWatch(path string, want Identity, isDir, hold bool) (WatchSnapshot, func(), error) {
	return s.observeObjectTree(path, want, isDir, hold, true)
}

// First-seen directories need only their own metadata. Modified policies still
// need the newest descendant date; that scan maintains the displayed lifespan,
// and never authorizes an automatic directory movement.
func (s *Service) observeWatchChild(path string, want Identity, isDir bool, age string) (WatchSnapshot, func(), error) {
	if !isDir || age == WatchModified {
		return s.observeWatch(path, want, isDir, false)
	}
	if err := checkWatchDownload(path); err != nil {
		return WatchSnapshot{}, nil, err
	}
	return s.FS.ObserveWatch(path, false)
}

func (s *Service) observeEmptyDirWatch(path string, want Identity) (WatchSnapshot, func(), error) {
	if err := checkWatchDownload(path); err != nil {
		return WatchSnapshot{}, nil, err
	}
	snap, release, err := s.FS.ObserveWatch(path, false)
	if err != nil {
		return WatchSnapshot{}, nil, err
	}
	if !sameWatchIdentity(snap.Identity, want) || !snap.Directory {
		release()
		return WatchSnapshot{}, nil, fmt.Errorf("watch observation identity changed")
	}
	return snap, release, nil
}

func (s *Service) observeObjectTree(path string, want Identity, isDir, hold, downloads bool) (WatchSnapshot, func(), error) {
	o := watchObserver{svc: s, root: path, hash: sha256.New(), hold: hold, downloads: downloads}
	snap, err := o.visit(path)
	if err == nil && (!sameWatchIdentity(snap.Identity, want) || snap.Directory != isDir) {
		err = fmt.Errorf("watch observation identity changed")
	}
	if err != nil {
		o.release()
		return snap, nil, err
	}
	if isDir {
		snap.Tree = fmt.Sprintf("%x", o.hash.Sum(nil))
		// Windows directory rename rejects open descendants even with shared
		// delete. Keep the tree snapshot, then release before MovePinned.
		o.release()
		o.releases = nil
	}
	return snap, o.release, nil
}

type watchObserver struct {
	svc       *Service
	root      string
	hash      hash.Hash
	hold      bool
	downloads bool
	count     int
	releases  []func()
}

func (o *watchObserver) release() {
	for i := len(o.releases) - 1; i >= 0; i-- {
		o.releases[i]()
	}
}

func (o *watchObserver) visit(path string) (WatchSnapshot, error) {
	if err := o.svc.Store.Context().Err(); err != nil {
		return WatchSnapshot{}, err
	}
	o.count++
	if o.count > 4096 {
		return WatchSnapshot{}, fmt.Errorf("folder stability observation exceeds 4096 objects; retry or spare it")
	}
	if o.downloads && watchDownload(path) {
		return WatchSnapshot{}, fmt.Errorf("download temporary name is still present: %s", path)
	}
	if o.downloads && path == o.root {
		if err := checkWatchDownload(path); err != nil {
			return WatchSnapshot{}, err
		}
	}
	snap, release, err := o.svc.FS.ObserveWatch(path, o.hold)
	if err != nil {
		return snap, err
	}
	if o.hold {
		o.releases = append(o.releases, release)
	} else {
		release()
	}
	rel, err := filepath.Rel(o.root, path)
	if err != nil {
		return snap, err
	}
	fmt.Fprintf(o.hash, "%q %v %d %d\n", rel, snap.Identity, snap.Size, snap.Modified.UnixNano())
	if !snap.Directory {
		return snap, nil
	}
	return o.children(path, snap)
}

func (o *watchObserver) children(path string, snap WatchSnapshot) (WatchSnapshot, error) {
	children, err := os.ReadDir(path)
	if err != nil {
		return snap, err
	}
	for _, child := range children {
		childPath := filepath.Join(path, child.Name())
		if err := pathutil.Unchanged(childPath); err != nil {
			return snap, err
		}
		nested, err := o.visit(childPath)
		if err != nil {
			return snap, err
		}
		if nested.Modified.After(snap.Modified) {
			snap.Modified = nested.Modified
		}
	}
	return snap, nil
}

func sameWatchSnapshot(a, b WatchSnapshot) bool {
	return sameWatchIdentity(a.Identity, b.Identity) && a.Size == b.Size && a.Modified.Equal(b.Modified) && a.Tree == b.Tree
}

func updateWatchTiming(it *Item, p WatchPolicy, snap WatchSnapshot, now time.Time) error {
	before := *it
	if it.Watch == nil {
		it.Watch = &WatchTiming{Age: p.Age, Lifespan: p.Lifespan, StableSince: now, Snapshot: snap}
	} else {
		copy := *it.Watch
		it.Watch = &copy
	}
	w := it.Watch
	if p.EffectiveCleanEmptyDirs() && it.IsDir {
		w.EmptyDir = true
		if w.EmptySince.IsZero() {
			w.EmptySince = now
		}
	}
	if w.StableSince.IsZero() || now.Before(w.StableSince) || !sameWatchSnapshot(w.Snapshot, snap) {
		w.StableSince, w.Snapshot = now, snap
	}
	d, err := ParseDuration(w.Lifespan)
	if err != nil {
		return err
	}
	age, err := watchTimingAgeBasis(*it, *w, snap)
	if err != nil {
		return err
	}
	if next := age.Add(d); next.After(w.Automatic) {
		w.Automatic = next
	}
	if w.Automatic.After(it.ExpiresAt) {
		it.ExpiresAt = w.Automatic
	}
	if before.Watch == nil || *before.Watch != *w || !before.ExpiresAt.Equal(it.ExpiresAt) {
		it.Rev++
		it.Attempts, it.NextAttempt, it.LastError = 0, time.Time{}, ""
	}
	return nil
}

func watchTimingAgeBasis(it Item, w WatchTiming, snap WatchSnapshot) (time.Time, error) {
	if w.EmptyDir {
		if w.EmptySince.IsZero() {
			return it.CreatedAt, nil
		}
		return w.EmptySince, nil
	}
	switch w.Age {
	case WatchFirstSeen:
		return it.CreatedAt, nil
	case WatchModified:
		return snap.Modified, nil
	default:
		return time.Time{}, fmt.Errorf("unknown watch age basis")
	}
}

// The caller commits timing changes even when the move must wait.
func (s *Service) holdWatchForMove(st *State, it Item, path, reason string) (func(), error) {
	noop := func() {}
	if !s.watchMove(it, reason) {
		return noop, nil
	}
	if it.IsDir {
		if s.approvedWatch == nil {
			return noop, fmt.Errorf("directory requires burial approval")
		}
		_, err := s.approvedWatchBurialItem(st, *s.approvedWatch, it.ID)
		return noop, err
	}
	if err := s.checkWatchScope(st, it, path, reason); err != nil {
		return noop, err
	}
	idx := st.Index(it.ID)
	if idx < 0 {
		return noop, errClaimChanged
	}
	if posixWatchFile(it) {
		if err := s.checkPOSIXWatchFile(st, idx, path); err != nil {
			return noop, err
		}
		return noop, s.checkWatchScope(st, it, path, reason)
	}
	p := watchByID(st, it.WatchID)
	snap, release, err := s.observeWatch(path, *it.Identity, it.IsDir, true)
	if err != nil {
		return noop, err
	}
	if err = updateWatchTiming(&st.Items[idx], p, snap, s.now()); err == nil {
		current := st.Items[idx]
		if s.now().Sub(current.Watch.StableSince) < s.watchStableWindow() || current.ExpiresAt.After(s.now()) {
			status := s.WatchStatus(current, s.now())
			err = fmt.Errorf("folder child is still active; quiet for %s more (stable_window=%s); stable at %s", status.QuietFor, status.StableWindow, status.StableAt.Format(time.RFC3339))
		}
	}
	if err == nil {
		err = s.checkWatchScope(st, it, path, reason)
	}
	if err != nil {
		release()
		return noop, err
	}
	return release, nil
}

func posixWatchFile(it Item) bool {
	return runtime.GOOS != "windows" && it.Source == "watch" && !it.IsDir
}

func (s *Service) checkPOSIXWatchFile(st *State, idx int, path string) error {
	it := &st.Items[idx]
	now := s.now()
	snap, release, err := s.observeWatch(path, *it.Identity, false, false)
	if err == nil {
		release()
		err = updateWatchTiming(it, watchByID(st, it.WatchID), snap, now)
	}
	if err == nil {
		err = s.FS.CheckWatchClosed(path, *it.Identity, s.approvedWatch != nil)
	}
	if s.approvedWatch != nil {
		if err != nil {
			return err
		}
		return s.checkWatchBurialReview(st, *s.approvedWatch)
	}
	if it.Watch == nil {
		return err
	}
	if err != nil || it.Watch.StableSince.Before(it.ExpiresAt) {
		it.Watch.StableSince = now
		it.Rev++
		it.Attempts = 0
	}
	if err != nil {
		return err
	}
	stableAt := s.WatchStatus(*it, now).StableAt
	if now.Before(stableAt) {
		return fmt.Errorf("folder child is still active; stable at %s", stableAt.Format(time.RFC3339))
	}
	return nil
}
