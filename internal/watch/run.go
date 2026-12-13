package watch

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"github.com/fsnotify/fsnotify"
	coreledger "github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
)

// Run is the resident/tray entry point. The caller owns cancellation and
// logging (report may be nil). It never sweeps: app.Tick owns expiration.
// The interval provides full reconciliation after missed events or outages.
// Consume both channels to handle changes and watcher errors; close the watcher
// on exit. Windows uses fsnotify's ReadDirectoryChangesW backend.
func Run(ctx context.Context, svc *lifecycle.Service, interval time.Duration, report func(error)) error {
	if interval <= 0 {
		return fmt.Errorf("watch reconciliation interval must be positive")
	}
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return err
	}
	return run(ctx, svc, interval, report, watchSource{w.Add, w.Remove, w.Close, w.Events, w.Errors})
}

type watchSource struct {
	Add    func(string) error
	Remove func(string) error
	Close  func() error
	Events <-chan fsnotify.Event
	Errors <-chan error
}

func run(ctx context.Context, svc *lifecycle.Service, interval time.Duration, report func(error), w watchSource) error {
	svc = svc.WithContext(ctx)
	r := &resident{
		svc: svc, watcher: w, policies: make(map[int64]coreledger.WatchPolicy),
		lastRecursiveScan: make(map[int64]time.Time), now: time.Now, report: report,
	}
	ledger, folders, failures, drained := r.drain()
	defer func() { _ = w.Close(); <-drained }()
	if _, err := svc.Watches(); err != nil {
		return err
	}
	if err := w.Add(svc.Store.Home); err != nil {
		return err
	}
	r.refresh(true, true)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	// Bursts settle into one refresh. A ledger commit only re-checks the
	// policies; a folder event (or lost events) rescans the folders.
	var quiet, latest <-chan time.Time
	all := false
	settle := func(folder bool) {
		all = all || folder
		quiet = time.After(settleQuiet)
		if latest == nil {
			latest = time.After(settleMax)
		}
	}
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			r.refresh(true, true)
		case <-drained:
			return nil
		case err := <-failures:
			r.record(err)
			settle(true)
		case <-folders:
			settle(true)
		case <-ledger:
			settle(false)
		case <-quiet:
			r.refresh(all, false)
			quiet, latest, all = nil, nil, false
		case <-latest:
			r.refresh(all, false)
			quiet, latest, all = nil, nil, false
		}
	}
}

// settleQuiet and settleMax bound how long a burst of events is held back.
const settleQuiet, settleMax = 300 * time.Millisecond, 2 * time.Second

const maxExtraWatchedDirs = 256

var recursiveRescanCooldown = 30 * time.Second

type resident struct {
	svc               *lifecycle.Service
	watcher           watchSource
	policies          map[int64]coreledger.WatchPolicy
	policyDirs        map[int64][]string
	dirRefs           map[string]int
	lastRecursiveScan map[int64]time.Time
	now               func() time.Time
	report            func(error)
}

func (r *resident) record(err error) {
	if err != nil && !errors.Is(err, context.Canceled) && r.report != nil {
		r.report(err)
	}
}

func (r *resident) refresh(all, forced bool) {
	r.initRefreshState()
	policies, err := r.svc.Watches()
	if err != nil {
		r.record(err)
		return
	}
	changed := false
	batchSvc := *r.svc
	batchSvc.Store = batchSvc.Store.WithChangeFlag(&changed)
	next := make(map[int64]coreledger.WatchPolicy)
	for _, p := range policies {
		if p.Consent != coreledger.ConsentApproved {
			continue
		}
		path, err := r.svc.WatchPath(p)
		if err != nil {
			r.record(err)
			continue
		}
		key := p.ID
		old, exists := r.policies[key]
		if !exists || old.Path != path {
			if err := r.watchRootDir(key, path); err != nil {
				r.record(err)
				continue
			}
		}
		next[key] = p
		wantDirs := r.policyDirs[key]
		if p.IsRecursive() {
			wantDirs = []string{path}
		}
		if r.shouldReconcile(p, old, exists, all, forced) {
			ancestors, recErr := reconcileFolderWithAncestors(&batchSvc, p)
			r.record(recErr)
			wantDirs = buildPolicyWatchDirs(path, ancestors)
			if p.IsRecursive() {
				r.lastRecursiveScan[key] = r.now()
				wantDirs = []string{path}
			}
		}
		r.syncPolicyDirs(key, wantDirs)
	}
	r.removeDeletedPolicyScans(next)
	r.policies = next
	notifyWatchChange(r.svc, changed)
}

func (r *resident) initRefreshState() {
	if r.policyDirs == nil {
		r.policyDirs = make(map[int64][]string)
		r.dirRefs = make(map[string]int)
	}
	if r.lastRecursiveScan == nil {
		r.lastRecursiveScan = make(map[int64]time.Time)
	}
	if r.now == nil {
		r.now = time.Now
	}
}

func (r *resident) shouldReconcile(p coreledger.WatchPolicy, old coreledger.WatchPolicy, exists, all, forced bool) bool {
	if !p.IsRecursive() {
		return all || !exists || old.ID != p.ID || old.Rev != p.Rev
	}
	if forced || !exists || old.ID != p.ID || old.Rev != p.Rev {
		return true
	}
	if !all {
		return false
	}
	return r.now().Sub(r.lastRecursiveScan[p.ID]) >= recursiveRescanCooldown
}

func (r *resident) removeDeletedPolicyScans(next map[int64]coreledger.WatchPolicy) {
	for key := range r.policies {
		if _, keep := next[key]; !keep {
			r.syncPolicyDirs(key, nil)
			delete(r.lastRecursiveScan, key)
		}
	}
}

func buildPolicyWatchDirs(root string, ancestors []string) []string {
	limit := min(len(ancestors), maxExtraWatchedDirs)
	out := make([]string, 0, 1+limit)
	out = append(out, root)
	out = append(out, ancestors[:limit]...)
	return out
}

func (r *resident) watchRootDir(policyID int64, dir string) error {
	for _, existing := range r.policyDirs[policyID] {
		if existing == dir {
			return nil
		}
	}
	if r.dirRefs[dir] == 0 {
		if err := r.watcher.Add(dir); err != nil {
			return err
		}
	}
	r.dirRefs[dir]++
	r.policyDirs[policyID] = append(r.policyDirs[policyID], dir)
	return nil
}

func (r *resident) syncPolicyDirs(policyID int64, want []string) {
	old := r.policyDirs[policyID]
	oldSet := make(map[string]struct{}, len(old))
	for _, d := range old {
		oldSet[d] = struct{}{}
	}
	kept := make([]string, 0, len(want))
	wantSet := make(map[string]struct{}, len(want))
	for _, d := range want {
		if _, dup := wantSet[d]; dup {
			continue
		}
		wantSet[d] = struct{}{}
		if _, had := oldSet[d]; !had {
			if r.dirRefs[d] == 0 {
				if err := r.watcher.Add(d); err != nil {
					r.record(err)
					continue
				}
			}
			r.dirRefs[d]++
		}
		kept = append(kept, d)
	}
	for _, d := range old {
		if _, still := wantSet[d]; still {
			continue
		}
		r.dirRefs[d]--
		if r.dirRefs[d] <= 0 {
			delete(r.dirRefs, d)
			if err := r.watcher.Remove(d); err != nil && !errors.Is(err, fsnotify.ErrNonExistentWatch) {
				r.record(err)
			}
		}
	}
	if len(kept) == 0 {
		delete(r.policyDirs, policyID)
	} else {
		r.policyDirs[policyID] = kept
	}
}

// fsnotify/backend_windows.go sends events while servicing Add/Remove/Close.
// Keep draining independently through Close; one pending signal of each kind
// covers all coalesced events without blocking the backend or growing a queue.
func (r *resident) drain() (ledger, folders <-chan struct{}, failures <-chan error, done <-chan struct{}) {
	ledgerC, foldersC := make(chan struct{}, 1), make(chan struct{}, 1)
	failuresC, doneC := make(chan error, 1), make(chan struct{})
	signal := func(c chan struct{}) {
		select {
		case c <- struct{}{}:
		default:
		}
	}
	go func() {
		defer close(doneC)
		events, errs := r.watcher.Events, r.watcher.Errors
		for events != nil || errs != nil {
			select {
			case event, ok := <-events:
				switch {
				case !ok:
					events = nil
				case filepath.Dir(event.Name) != r.svc.Store.Home:
					signal(foldersC)
				case filepath.Base(event.Name) == "store.json":
					signal(ledgerC)
				}
			case err, ok := <-errs:
				if !ok {
					errs = nil
					continue
				}
				select {
				case failuresC <- err:
				default:
				}
			}
		}
	}()
	return ledgerC, foldersC, failuresC, doneC
}
