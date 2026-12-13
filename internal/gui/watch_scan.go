package gui

import (
	"context"
	"slices"
	"sync"

	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"github.com/woodfishhhh/obituary/internal/watch"
)

// WatchScanState describes the background initial-scan lifecycle for an
// approved folder policy.
type WatchScanState string

const (
	WatchScanScanning WatchScanState = "scanning"
	WatchScanReady    WatchScanState = "ready"
	WatchScanDegraded WatchScanState = "degraded"

	maxConcurrentWatchScans = 2
)

// WatchScanStatus exposes lightweight background scan progress for one folder
// policy without blocking GUI requests on large directory trees.
type WatchScanStatus struct {
	PolicyID            int64          `json:"policyId"`
	Rev                 int64          `json:"rev"`
	State               WatchScanState `json:"state"`
	Total               int            `json:"total,omitempty"`
	Scanned             int            `json:"scanned,omitempty"`
	WarningCount        int            `json:"warningCount,omitempty"`
	SampleError         string         `json:"sampleError,omitempty"`
	TrackedCount        int            `json:"trackedCount,omitempty"`
	Cap                 int            `json:"cap,omitempty"`
	Truncated           bool           `json:"truncated,omitempty"`
	DepthTruncatedCount int            `json:"depthTruncatedCount,omitempty"`
}

type watchReconcileFunc func(ctx context.Context, svc *lifecycle.Service, p ledger.WatchPolicy, onProgress func(watch.ReconcileProgress)) watch.ReconcilePolicyResult

type watchScanEntry struct {
	gen    uint64
	rev    int64
	cancel context.CancelFunc
	status WatchScanStatus
}

// watchScanner coordinates bounded, cancellable background folder policy scans.
// Lock order: API.mu -> watchScanner.mu (leaf lock; never calls back into API
// or touches disk while held).
type watchScanner struct {
	mu        sync.Mutex
	closed    bool
	nextGen   uint64
	sem       chan struct{}
	entries   map[int64]*watchScanEntry
	wg        sync.WaitGroup
	reconcile watchReconcileFunc
}

func newWatchScanner() *watchScanner {
	return &watchScanner{
		sem:       make(chan struct{}, maxConcurrentWatchScans),
		entries:   make(map[int64]*watchScanEntry),
		reconcile: watch.ReconcilePolicy,
	}
}

// Close cancels all in-flight background folder scans and waits for their
// goroutines to exit. It is a package function so Wails does not bind it.
func Close(a *API) {
	if a == nil || a.watchScans == nil {
		return
	}
	a.watchScans.Close()
}

func (s *watchScanner) Schedule(svc *lifecycle.Service, p ledger.WatchPolicy) *WatchScanStatus {
	if !ledger.ExplicitlyApproved(p) {
		s.Cancel(p.ID)
		return nil
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	if cur := s.entries[p.ID]; cur != nil && cur.rev == p.Rev && (cur.status.State == WatchScanScanning || cur.status.State == WatchScanReady) {
		cp := cur.status
		s.mu.Unlock()
		return &cp
	}
	if cur := s.entries[p.ID]; cur != nil && cur.cancel != nil {
		cur.cancel()
	}
	s.nextGen++
	gen := s.nextGen
	ctx, cancel := context.WithCancel(context.Background())
	entry := &watchScanEntry{
		gen:    gen,
		rev:    p.Rev,
		cancel: cancel,
		status: WatchScanStatus{PolicyID: p.ID, Rev: p.Rev, State: WatchScanScanning},
	}
	s.entries[p.ID] = entry
	cp := entry.status
	reconcile := s.reconcile
	s.wg.Add(1)
	s.mu.Unlock()
	go s.run(ctx, cancel, gen, svc, p, reconcile)
	return &cp
}

func (s *watchScanner) run(ctx context.Context, cancel context.CancelFunc, gen uint64, svc *lifecycle.Service, p ledger.WatchPolicy, reconcile watchReconcileFunc) {
	defer s.wg.Done()
	defer cancel()
	select {
	case s.sem <- struct{}{}:
		defer func() { <-s.sem }()
	case <-ctx.Done():
		s.dropIfCurrent(p.ID, gen)
		return
	}
	res := reconcile(ctx, svc, p, func(prog watch.ReconcileProgress) {
		s.updateProgress(p.ID, gen, prog)
	})
	s.finish(p.ID, gen, ctx, res)
}

func (s *watchScanner) updateProgress(policyID int64, gen uint64, prog watch.ReconcileProgress) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur := s.entries[policyID]
	if cur == nil || cur.gen != gen {
		return
	}
	cur.status.Total = prog.Total
	cur.status.Scanned = prog.Scanned
	cur.status.WarningCount = prog.WarningCount
	cur.status.SampleError = prog.SampleError
	cur.status.TrackedCount = prog.TrackedCount
	cur.status.Cap = prog.Cap
	cur.status.Truncated = prog.Truncated
	cur.status.DepthTruncatedCount = prog.DepthTruncatedCount
}

func (s *watchScanner) finish(policyID int64, gen uint64, ctx context.Context, res watch.ReconcilePolicyResult) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur := s.entries[policyID]
	if cur == nil || cur.gen != gen {
		return
	}
	if res.Canceled || ctx.Err() != nil {
		delete(s.entries, policyID)
		return
	}
	cur.cancel = nil
	cur.status.Total = res.Total
	cur.status.Scanned = res.Scanned
	cur.status.WarningCount = res.WarningCount
	cur.status.SampleError = res.SampleError
	cur.status.TrackedCount = res.TrackedCount
	cur.status.Cap = res.Cap
	cur.status.Truncated = res.Truncated
	cur.status.DepthTruncatedCount = res.DepthTruncatedCount
	if res.WarningCount > 0 || res.Truncated || res.DepthTruncatedCount > 0 {
		cur.status.State = WatchScanDegraded
		return
	}
	cur.status.State = WatchScanReady
}

func (s *watchScanner) dropIfCurrent(policyID int64, gen uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if cur := s.entries[policyID]; cur != nil && cur.gen == gen {
		delete(s.entries, policyID)
	}
}

func (s *watchScanner) Cancel(policyID int64) {
	s.mu.Lock()
	cur := s.entries[policyID]
	delete(s.entries, policyID)
	s.mu.Unlock()
	if cur != nil && cur.cancel != nil {
		cur.cancel()
	}
}

// Snapshot returns scan statuses matching currently persisted approved policies
// and cancels any orphaned scans whose policy was removed or superseded.
func (s *watchScanner) Snapshot(policies []ledger.WatchPolicy) []WatchScanStatus {
	active := make(map[int64]int64, len(policies))
	for _, p := range policies {
		if ledger.ExplicitlyApproved(p) {
			active[p.ID] = p.Rev
		}
	}
	s.mu.Lock()
	var cancels []context.CancelFunc
	out := make([]WatchScanStatus, 0, len(s.entries))
	for id, entry := range s.entries {
		rev, ok := active[id]
		if !ok || rev != entry.rev {
			if entry.cancel != nil {
				cancels = append(cancels, entry.cancel)
			}
			delete(s.entries, id)
			continue
		}
		out = append(out, entry.status)
	}
	s.mu.Unlock()
	for _, cancel := range cancels {
		cancel()
	}
	slices.SortFunc(out, func(a, b WatchScanStatus) int {
		if a.PolicyID < b.PolicyID {
			return -1
		}
		if a.PolicyID > b.PolicyID {
			return 1
		}
		return 0
	})
	return out
}

func (s *watchScanner) Wait(ctx context.Context) error {
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.wg.Wait()
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *watchScanner) Close() {
	s.mu.Lock()
	s.closed = true
	cancels := make([]context.CancelFunc, 0, len(s.entries))
	for id, entry := range s.entries {
		if entry.cancel != nil {
			cancels = append(cancels, entry.cancel)
		}
		delete(s.entries, id)
	}
	s.mu.Unlock()
	for _, cancel := range cancels {
		cancel()
	}
	s.wg.Wait()
}

func (a *API) watchServiceSnapshot() *lifecycle.Service {
	svc, err := a.service()
	if err != nil {
		cp := *a.deps.Service
		return &cp
	}
	return svc
}

func (a *API) scheduleWatchScan(svc *lifecycle.Service, p ledger.WatchPolicy) *WatchScanStatus {
	if a.watchScans == nil {
		return nil
	}
	return a.watchScans.Schedule(svc, p)
}

func (a *API) cancelWatchScan(policyID int64) {
	if a.watchScans != nil {
		a.watchScans.Cancel(policyID)
	}
}

func (a *API) cancelWatchScansForPath(path string) {
	if a.watchScans == nil {
		return
	}
	policies, err := a.deps.Service.Watches()
	if err != nil {
		return
	}
	fsImpl := a.deps.Service.FS
	longPath := path
	if fsImpl != nil {
		if lp, _, lpErr := fsImpl.LongPath(path); lpErr == nil {
			longPath = lp
		}
	}
	targets := candidateCompareKeys(longPath, fsImpl)
	var dirID = identityForPath(longPath, fsImpl)
	for _, p := range policies {
		if watchMatchesSuggested(p, targets, dirID) {
			a.watchScans.Cancel(p.ID)
		}
	}
}

func identityForPath(path string, fsImpl interface {
	Identify(string) (ledger.Identity, error)
}) ledger.Identity {
	if fsImpl == nil {
		return ledger.Identity{}
	}
	id, err := fsImpl.Identify(path)
	if err != nil {
		return ledger.Identity{}
	}
	return id
}

func (a *API) syncWatchScans(policies []ledger.WatchPolicy) {
	if a.watchScans != nil {
		a.watchScans.Snapshot(policies)
	}
}

func watchPolicyUnchanged(before []ledger.WatchPolicy, after ledger.WatchPolicy) bool {
	idx := slices.IndexFunc(before, func(p ledger.WatchPolicy) bool { return p.ID == after.ID })
	if idx < 0 {
		return false
	}
	old := before[idx]
	return old.Rev == after.Rev &&
		old.Consent == after.Consent &&
		old.ApprovedRev == after.ApprovedRev &&
		old.Lifespan == after.Lifespan &&
		old.Age == after.Age &&
		old.Filters().Equal(after.Filters()) &&
		old.ScopeConfig().Equal(after.ScopeConfig())
}
