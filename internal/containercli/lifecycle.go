package containercli

import (
	"context"
	"errors"
	"slices"
)

// ListBatched inspects container IDs in chunks of 100 and verifies 1:1 ordering.
func ListBatched[C any](ctx context.Context, ids []string, inspectAll func(context.Context, []string) ([]C, error), idOf func(C) string, errIdentity error) ([]C, error) {
	var rows []C
	for batch := range slices.Chunk(ids, 100) {
		got, err := inspectAll(ctx, batch)
		if err != nil {
			return nil, err
		}
		if len(got) != len(batch) {
			return nil, errIdentity
		}
		for i, row := range got {
			if idOf(row) != batch[i] {
				return nil, errIdentity
			}
		}
		rows = append(rows, got...)
	}
	return rows, nil
}

// LifecycleOps parameterizes the shared Stop / Start / Remove safety state machine.
type LifecycleOps[C any] struct {
	ID          string
	ErrNotSent  error
	ListIDs     func() ([]string, error)
	Verify      func() (C, error)
	Admit       func(C) error
	Reclaimed   func(C) (bool, error)
	NoCollision func() error
	RunStop     func(C, func() error) error
	RunStart    func() error
	RunRemove   func(func() error) error
	AfterAction func(removed bool, err error) error
	CheckRem    func(before, after []string) error
}

// RunStop executes verified preflight, stop with beforeSend, and post-action verification.
func RunStop[C any](ops LifecycleOps[C], beforeSend func(C) error) error {
	got, err := ops.Verify()
	if err != nil {
		return errors.Join(ops.ErrNotSent, err)
	}
	if err := ops.Admit(got); err != nil {
		return errors.Join(ops.ErrNotSent, err)
	}
	if err := ops.NoCollision(); err != nil {
		return errors.Join(ops.ErrNotSent, err)
	}
	err = ops.RunStop(got, func() error {
		if beforeSend != nil {
			return beforeSend(got)
		}
		return nil
	})
	if errors.Is(err, ops.ErrNotSent) {
		return err
	}
	return ops.AfterAction(false, err)
}

// RunStart executes verified preflight, start, and post-action verification.
func RunStart[C any](ops LifecycleOps[C]) error {
	got, err := ops.Verify()
	if err != nil {
		return err
	}
	if err := ops.Admit(got); err != nil {
		return err
	}
	if err := ops.NoCollision(); err != nil {
		return err
	}
	return ops.AfterAction(false, ops.RunStart())
}

// RunRemove snapshots IDs, verifies identity & reclaim status, runs rm, and checks collateral removal.
func RunRemove[C any](ops LifecycleOps[C], beforeSend func([]string) error) (bool, error) {
	before, err := ops.ListIDs()
	if err != nil {
		return false, err
	}
	got, err := ops.Verify()
	if err != nil {
		return false, err
	}
	if err := ops.Admit(got); err != nil {
		return false, err
	}
	if reclaimed, err := ops.Reclaimed(got); reclaimed || err != nil {
		return reclaimed, err
	}
	if err := ops.NoCollision(); err != nil {
		return false, err
	}
	err = ops.RunRemove(func() error {
		if beforeSend != nil {
			return beforeSend(before)
		}
		return nil
	})
	if errors.Is(err, ops.ErrNotSent) {
		return false, err
	}
	err = ops.AfterAction(true, err)
	after, listErr := ops.ListIDs()
	if listErr == nil {
		listErr = ops.CheckRem(before, after)
	}
	return false, errors.Join(err, listErr)
}
