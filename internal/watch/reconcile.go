// Package watch discovers folder policy children (with transparent ancestor
// drill-down when IgnoreDirs protects nested subdirectories); core owns the
// identity checks, policy decisions and ordinary restorable burial pipeline.
package watch

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	corefs "github.com/woodfishhhh/obituary/internal/core/fs"
	"github.com/woodfishhhh/obituary/internal/core/guard"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
)

const maxDrillDepth = 64

// ReconcileProgress reports incremental progress while scanning a folder policy.
type ReconcileProgress struct {
	Total        int
	Scanned      int
	WarningCount int
	SampleError  string
}

// ReconcilePolicyResult summarizes a completed or cancelled single-policy scan.
type ReconcilePolicyResult struct {
	Total        int
	Scanned      int
	WarningCount int
	SampleError  string
	Canceled     bool
}

// Reconcile is the full scan used on every application tick, including --once.
// Repeated scans refresh stability and modified age while preserving manual extensions.
func Reconcile(svc *lifecycle.Service) error {
	policies, err := svc.Watches()
	if err != nil {
		return err
	}
	changed := false
	batchSvc := *svc
	batchSvc.Store = batchSvc.Store.WithChangeFlag(&changed)
	var errs []error
	for _, p := range policies {
		if p.Consent == ledger.ConsentApproved {
			errs = append(errs, reconcileFolder(&batchSvc, p))
		}
	}
	notifyWatchChange(svc, changed)
	return errors.Join(errs...)
}

// ReconcilePolicy scans one approved folder policy under ctx, emitting throttled
// progress updates and summarizing non-fatal per-child errors without blocking
// callers or aborting sibling entries.
func ReconcilePolicy(ctx context.Context, svc *lifecycle.Service, p ledger.WatchPolicy, onProgress func(ReconcileProgress)) (res ReconcilePolicyResult) {
	if ctx == nil {
		ctx = context.Background()
	}
	if ctx.Err() != nil {
		return ReconcilePolicyResult{Canceled: true}
	}
	changed := false
	runSvc := svc.WithContext(ctx)
	runSvc.Store = runSvc.Store.WithChangeFlag(&changed)
	defer func() {
		if !res.Canceled && ctx.Err() == nil {
			notifyWatchChange(svc, changed)
		}
	}()
	path, err := runSvc.WatchPath(p)
	if err != nil {
		if ctx.Err() != nil || errors.Is(err, context.Canceled) {
			return ReconcilePolicyResult{Canceled: true}
		}
		return ReconcilePolicyResult{WarningCount: 1, SampleError: fmt.Sprintf("watch %s: %v", p.Path, err)}
	}
	discovered, err := discoverPolicyEntries(ctx, runSvc, p, path)
	if err != nil {
		if ctx.Err() != nil || errors.Is(err, context.Canceled) {
			return ReconcilePolicyResult{Canceled: true}
		}
		return ReconcilePolicyResult{WarningCount: 1, SampleError: err.Error()}
	}
	return scanPolicyTargets(ctx, runSvc, p, discovered, onProgress)
}

func notifyWatchChange(svc *lifecycle.Service, changed bool) {
	if changed && svc != nil && svc.AfterChange != nil && svc.Store.Context().Err() == nil {
		svc.AfterChange(svc)
	}
}

func scanPolicyTargets(ctx context.Context, svc *lifecycle.Service, p ledger.WatchPolicy, discovered discoveredEntries, onProgress func(ReconcileProgress)) ReconcilePolicyResult {
	res := ReconcilePolicyResult{
		Total:        len(discovered.targets),
		WarningCount: len(discovered.warnings),
	}
	if len(discovered.warnings) > 0 {
		res.SampleError = discovered.warnings[0].Error()
	}
	emit := makeProgressEmitter(onProgress)
	emit(res, true)
	for i, target := range discovered.targets {
		if ctx.Err() != nil {
			res.Canceled = true
			return res
		}
		err := svc.RegisterWatchChild(p, target)
		if isScanAborted(ctx, err) {
			res.Canceled = true
			return res
		}
		if err != nil && !isDefiniteSkip(err) {
			res.WarningCount++
			if res.SampleError == "" {
				res.SampleError = fmt.Sprintf("%s: %v", filepath.Base(target), err)
			}
		}
		res.Scanned = i + 1
		emit(res, i+1 == len(discovered.targets))
	}
	return res
}

func makeProgressEmitter(onProgress func(ReconcileProgress)) func(ReconcilePolicyResult, bool) {
	if onProgress == nil {
		return func(ReconcilePolicyResult, bool) {}
	}
	lastEmit := time.Time{}
	return func(res ReconcilePolicyResult, force bool) {
		now := time.Now()
		if !force && res.Scanned%16 != 0 && now.Sub(lastEmit) < 50*time.Millisecond {
			return
		}
		lastEmit = now
		onProgress(ReconcileProgress{
			Total:        res.Total,
			Scanned:      res.Scanned,
			WarningCount: res.WarningCount,
			SampleError:  res.SampleError,
		})
	}
}

func isScanAborted(ctx context.Context, err error) bool {
	if ctx.Err() != nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var refused *guard.RefusedError
	return errors.As(err, &refused) && refused.Reason == lifecycle.WatchPolicyStaleReason
}

func isDefiniteSkip(err error) bool {
	var refused *guard.RefusedError
	return errors.As(err, &refused) ||
		errors.Is(err, corefs.ErrNotFound) ||
		errors.Is(err, corefs.ErrUnsafe) ||
		errors.Is(err, lifecycle.ErrProtected)
}

func reconcileFolder(svc *lifecycle.Service, p ledger.WatchPolicy) error {
	_, err := reconcileFolderWithAncestors(svc, p)
	return err
}

func reconcileFolderWithAncestors(svc *lifecycle.Service, p ledger.WatchPolicy) ([]string, error) {
	path, err := svc.WatchPath(p)
	if err != nil {
		return nil, fmt.Errorf("watch %s: %w", p.Path, err)
	}
	ctx := svc.Store.Context()
	discovered, err := discoverPolicyEntries(ctx, svc, p, path)
	if err != nil {
		return nil, err
	}
	errs := append([]error(nil), discovered.warnings...)
	for _, target := range discovered.targets {
		if err := ctx.Err(); err != nil {
			return discovered.ancestors, errors.Join(append(errs, err)...)
		}
		err := svc.RegisterWatchChild(p, target)
		if isScanAborted(ctx, err) {
			if ctx.Err() != nil {
				return discovered.ancestors, errors.Join(append(errs, ctx.Err())...)
			}
			return discovered.ancestors, errors.Join(errs...)
		}
		if err != nil && !isDefiniteSkip(err) {
			errs = append(errs, fmt.Errorf("watch %s: %w", filepath.Base(target), err))
		}
	}
	return discovered.ancestors, errors.Join(errs...)
}

type discoveredEntries struct {
	targets   []string
	ancestors []string
	warnings  []error
}

type drillNode struct {
	abs   string
	rel   string
	depth int
}

func discoverPolicyEntries(ctx context.Context, svc *lifecycle.Service, p ledger.WatchPolicy, watchRoot string) (discoveredEntries, error) {
	if len(p.IgnoreDirs) == 0 {
		return discoverTopLevel(watchRoot)
	}
	matcher, err := ledger.CompileWatchIgnoreDirs(p.IgnoreDirs)
	if err != nil {
		return discoveredEntries{}, fmt.Errorf("watch %s: invalid ignore-dir: %w", p.Path, err)
	}
	hasItems := policyHasActiveItems(svc, p.ID)
	queue := []drillNode{{abs: watchRoot, rel: "", depth: 0}}
	var out discoveredEntries
	for len(queue) > 0 {
		node := queue[0]
		queue = queue[1:]
		if ctx != nil && ctx.Err() != nil {
			return out, ctx.Err()
		}
		entries, err := os.ReadDir(node.abs)
		if err != nil {
			if node.depth == 0 {
				return out, err
			}
			out.warnings = append(out.warnings, fmt.Errorf("watch %s: %w", node.rel, err))
			continue
		}
		moreQueue := classifyDrillEntries(ctx, svc, p, matcher, hasItems, node, entries, &out)
		queue = append(queue, moreQueue...)
	}
	return out, nil
}

func discoverTopLevel(watchRoot string) (discoveredEntries, error) {
	children, err := os.ReadDir(watchRoot)
	if err != nil {
		return discoveredEntries{}, err
	}
	targets := make([]string, 0, len(children))
	for _, child := range children {
		targets = append(targets, filepath.Join(watchRoot, child.Name()))
	}
	return discoveredEntries{targets: targets}, nil
}

func classifyDrillEntries(
	ctx context.Context,
	svc *lifecycle.Service,
	p ledger.WatchPolicy,
	matcher *ledger.WatchIgnoreMatcher,
	hasItems bool,
	node drillNode,
	entries []os.DirEntry,
	out *discoveredEntries,
) []drillNode {
	var next []drillNode
	for _, entry := range entries {
		childAbs := filepath.Join(node.abs, entry.Name())
		childRel := entry.Name()
		if node.rel != "" {
			childRel = node.rel + "/" + entry.Name()
		}
		if !entry.IsDir() || entry.Type()&(os.ModeSymlink|os.ModeIrregular) != 0 {
			out.targets = append(out.targets, childAbs)
			continue
		}
		if drill, handled := classifyDirChild(ctx, svc, p, matcher, hasItems, node.depth, childAbs, childRel, out); handled {
			if drill != nil {
				next = append(next, *drill)
			}
			continue
		}
		out.targets = append(out.targets, childAbs)
	}
	return next
}

func classifyDirChild(
	ctx context.Context,
	svc *lifecycle.Service,
	p ledger.WatchPolicy,
	matcher *ledger.WatchIgnoreMatcher,
	hasItems bool,
	depth int,
	childAbs, childRel string,
	out *discoveredEntries,
) (*drillNode, bool) {
	if rule, ok := matcher.MatchesDir(childRel); ok {
		withdrawIfNeeded(svc, p, hasItems, childAbs, fmt.Sprintf("folder %q is protected by folder policy ignore-dir", rule))
		return nil, true
	}
	if matcher.IsStaticAncestor(childRel) {
		withdrawIfNeeded(svc, p, hasItems, childAbs, "contains a folder protected by folder policy ignore-dir; managed by child entries instead")
		return enqueueAncestor(childAbs, childRel, depth, out), true
	}
	if !matcher.CanMatchUnder(childRel) {
		return nil, false
	}
	probe, err := matcher.HasProtectedDescendant(ctx, childAbs, childRel, lifecycle.WatchIgnoreWalkLimit())
	if err != nil {
		withdrawIfNeeded(svc, p, hasItems, childAbs, "cannot verify protected folders: "+err.Error())
		out.warnings = append(out.warnings, fmt.Errorf("watch %s: %w", childRel, err))
		return nil, true
	}
	if probe.Found {
		withdrawIfNeeded(svc, p, hasItems, childAbs, fmt.Sprintf("contains folder matching ignore-dir %q; managed by child entries instead", probe.Rule))
		return enqueueAncestor(childAbs, childRel, depth, out), true
	}
	return nil, false
}

func enqueueAncestor(childAbs, childRel string, depth int, out *discoveredEntries) *drillNode {
	if depth+1 >= maxDrillDepth {
		out.warnings = append(out.warnings, fmt.Errorf("watch %s: protected-folder ancestor depth exceeded %d", childRel, maxDrillDepth))
		return nil
	}
	out.ancestors = append(out.ancestors, childAbs)
	return &drillNode{abs: childAbs, rel: childRel, depth: depth + 1}
}

func policyHasActiveItems(svc *lifecycle.Service, watchID int64) bool {
	st, err := svc.Store.ReadHot()
	if err != nil {
		return true
	}
	for _, it := range st.Items {
		if it.Source == "watch" && it.WatchID == watchID {
			return true
		}
	}
	return false
}

func withdrawIfNeeded(svc *lifecycle.Service, p ledger.WatchPolicy, hasItems bool, path, reason string) {
	if !hasItems {
		return
	}
	_ = svc.WithdrawFilteredWatchItem(p, path, reason)
}
