// Package watch discovers top-level folder policy children; core owns the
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
	var errs []error
	for _, p := range policies {
		if p.Consent == ledger.ConsentApproved {
			errs = append(errs, reconcileFolder(svc, p))
		}
	}
	return errors.Join(errs...)
}

// ReconcilePolicy scans one approved folder policy under ctx, emitting throttled
// progress updates and summarizing non-fatal per-child errors without blocking
// callers or aborting sibling entries.
func ReconcilePolicy(ctx context.Context, svc *lifecycle.Service, p ledger.WatchPolicy, onProgress func(ReconcileProgress)) ReconcilePolicyResult {
	if ctx == nil {
		ctx = context.Background()
	}
	if ctx.Err() != nil {
		return ReconcilePolicyResult{Canceled: true}
	}
	runSvc := svc.WithContext(ctx)
	path, err := runSvc.WatchPath(p)
	if err != nil {
		if ctx.Err() != nil || errors.Is(err, context.Canceled) {
			return ReconcilePolicyResult{Canceled: true}
		}
		return ReconcilePolicyResult{WarningCount: 1, SampleError: fmt.Sprintf("watch %s: %v", p.Path, err)}
	}
	children, err := os.ReadDir(path)
	if err != nil {
		if ctx.Err() != nil {
			return ReconcilePolicyResult{Canceled: true}
		}
		return ReconcilePolicyResult{WarningCount: 1, SampleError: err.Error()}
	}
	return scanPolicyChildren(ctx, runSvc, p, path, children, onProgress)
}

func scanPolicyChildren(ctx context.Context, svc *lifecycle.Service, p ledger.WatchPolicy, path string, children []os.DirEntry, onProgress func(ReconcileProgress)) ReconcilePolicyResult {
	res := ReconcilePolicyResult{Total: len(children)}
	emit := makeProgressEmitter(onProgress)
	emit(res, true)
	for i, child := range children {
		if ctx.Err() != nil {
			res.Canceled = true
			return res
		}
		err := svc.RegisterWatchChild(p, filepath.Join(path, child.Name()))
		if isScanAborted(ctx, err) {
			res.Canceled = true
			return res
		}
		if err != nil && !isDefiniteSkip(err) {
			res.WarningCount++
			if res.SampleError == "" {
				res.SampleError = fmt.Sprintf("%s: %v", child.Name(), err)
			}
		}
		res.Scanned = i + 1
		emit(res, i+1 == len(children))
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
	path, err := svc.WatchPath(p)
	if err != nil {
		return fmt.Errorf("watch %s: %w", p.Path, err)
	}
	children, err := os.ReadDir(path)
	if err != nil {
		return err
	}
	var errs []error
	ctx := svc.Store.Context()
	for _, child := range children {
		if err := ctx.Err(); err != nil {
			return errors.Join(append(errs, err)...)
		}
		err := svc.RegisterWatchChild(p, filepath.Join(path, child.Name()))
		if isScanAborted(ctx, err) {
			if ctx.Err() != nil {
				return errors.Join(append(errs, ctx.Err())...)
			}
			return errors.Join(errs...)
		}
		if err != nil && !isDefiniteSkip(err) {
			errs = append(errs, fmt.Errorf("watch %s: %w", child.Name(), err))
		}
	}
	return errors.Join(errs...)
}
