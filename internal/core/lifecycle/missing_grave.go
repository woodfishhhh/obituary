package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	corefs "github.com/woodfishhhh/obituary/internal/core/fs"
	"github.com/woodfishhhh/obituary/internal/pathutil"
)

const (
	missingScopeVolume = "volume"
	missingScopeGrave  = "grave"
)

func (s *Service) provePathMissing(path string) bool {
	if path == "" || s.FS == nil {
		return false
	}
	if _, err := os.Lstat(path); !isMissingPathError(err) {
		return false
	}
	if _, err := s.FS.RealPath(path); !isMissingPathError(err) {
		return false
	}
	if _, err := s.FS.Identify(path); !isMissingPathError(err) {
		return false
	}
	return true
}

func (s *Service) proveRootMissing(root string) bool {
	return s.provePathMissing(root) && s.provePathMissing(root+".owner")
}

func (s *Service) proveBurialMissing(b Burial) bool {
	if b.IsExternal() || b.Grave == "" || s.FS == nil {
		return false
	}
	dir := filepath.Dir(b.Grave)
	if _, err := s.graveDir(b); err != nil {
		if !errors.Is(err, ErrNotFound) && !isMissingPathError(err) && !s.proveRootMissing(s.graveyardRoot(b.Path)) {
			return false
		}
	}
	return s.provePathMissing(dir) && s.provePathMissing(dir+".json") && s.provePathMissing(b.Grave)
}

func (s *Service) missingScopeForPath(path string, want *Identity) (string, string) {
	vol := pathutil.VolumeRoot(path)
	if vol == "" || s.FS == nil {
		return vol, missingScopeGrave
	}
	_, lstatErr := os.Lstat(vol)
	_, realErr := s.FS.RealPath(vol)
	got, idErr := s.FS.Identify(vol)
	if lstatErr != nil || realErr != nil || idErr != nil {
		if isMissingOrNil(lstatErr) && isMissingOrNil(realErr) && isMissingOrNil(idErr) {
			return vol, missingScopeVolume
		}
		return vol, missingScopeGrave
	}
	if want != nil && want.Serial != 0 && !corefs.SameVolume(want.Serial, got.Serial) {
		return vol, missingScopeVolume
	}
	return vol, missingScopeGrave
}

func isMissingOrNil(err error) bool {
	return err == nil || isMissingPathError(err)
}

func (s *Service) applyMissingRootDiagnosis(d *GraveDiagnostic, root string) {
	if !s.proveRootMissing(root) {
		return
	}
	d.Kind = GraveKindMissing
	d.CanDismissMissing = true
	d.Volume, d.MissingScope = s.missingScopeForPath(root, nil)
}

func (s *Service) applyMissingBurialDiagnosis(d *GraveDiagnostic, b Burial) {
	if !s.proveBurialMissing(b) {
		return
	}
	d.Kind = GraveKindMissing
	d.CanDismissMissing = true
	d.Volume, d.MissingScope = s.missingScopeForPath(b.Grave, burialVolume(b))
}

// DismissMissingGrave removes a stale missing-grave or missing-volume record
// from the ledger ONLY after real-time verification under graveyard.lock
// proves the target path/volume is genuinely absent on disk.
func (s *Service) DismissMissingGrave(target string) (result GraveResult, finalErr error) {
	target = strings.TrimSpace(target)
	result = GraveResult{Ref: target}
	if target == "" {
		err := errors.New("missing target grave or root")
		result.Error = err.Error()
		return result, err
	}
	s, notify := s.trackChanges()
	defer notify()
	s = s.WithContext(context.WithoutCancel(s.Store.Context()))
	s, flushAudit := s.auditBatch(false)
	defer func() { finalErr = errors.Join(finalErr, flushAudit()) }()
	err := s.withGraveyardLock(func() error {
		return s.dismissMissingLocked(target, &result)
	})
	return result, errors.Join(err, finalErr)
}

func (s *Service) dismissMissingLocked(target string, result *GraveResult) error {
	st, err := s.Store.Read()
	if err != nil {
		result.Error = err.Error()
		return err
	}
	pending, _ := s.pendingGraves(st)
	dirs := s.verifiedBurialDirs(st)
	match, diag, err := s.findMissingDiagnostic(pending, dirs, target)
	if err != nil {
		result.Error = err.Error()
		return err
	}
	if !diag.CanDismissMissing {
		err := fmt.Errorf("refusing to dismiss %s: grave or volume still exists or cannot be verified missing: %w", target, ErrUnsafe)
		result.Error = err.Error()
		return err
	}
	if match.root != "" {
		return s.dismissMissingRootLocked(st, match.root, result)
	}
	if match.Burial == nil {
		err := fmt.Errorf("refusing to dismiss %s: record has no burial or root target: %w", target, ErrUnsafe)
		result.Error = err.Error()
		return err
	}
	return s.dismissMissingBurialLocked(*match.Burial, match.cleanup != nil, result)
}

func (s *Service) findMissingDiagnostic(pending []PendingGrave, dirs map[int64]verifiedGraveDir, target string) (PendingGrave, GraveDiagnostic, error) {
	if id, numeric, err := BurialReferenceID(target); numeric {
		if err != nil || id <= 0 {
			return PendingGrave{}, GraveDiagnostic{}, fmt.Errorf("invalid grave reference %q", target)
		}
		return s.findMissingByID(pending, dirs, id)
	}
	return s.findMissingByPath(pending, dirs, target)
}

func (s *Service) findMissingByID(pending []PendingGrave, dirs map[int64]verifiedGraveDir, id int64) (PendingGrave, GraveDiagnostic, error) {
	var matched []PendingGrave
	for _, p := range pending {
		if p.Number() == id {
			matched = append(matched, p)
		}
	}
	if len(matched) == 0 {
		return PendingGrave{}, GraveDiagnostic{}, fmt.Errorf("missing grave #%d not found or no longer pending", id)
	}
	if len(matched) > 1 {
		return PendingGrave{}, GraveDiagnostic{}, fmt.Errorf("multiple pending records match #%d: %w", id, ErrUnsafe)
	}
	return matched[0], s.diagnosePendingGrave(matched[0], dirs), nil
}

func (s *Service) findMissingByPath(pending []PendingGrave, dirs map[int64]verifiedGraveDir, target string) (PendingGrave, GraveDiagnostic, error) {
	var roots, others []PendingGrave
	for _, p := range pending {
		if p.root != "" && samePath(p.root, target) {
			roots = append(roots, p)
			continue
		}
		if matchesPendingPath(p, target) {
			others = append(others, p)
		}
	}
	candidates := roots
	if len(candidates) == 0 {
		candidates = others
	}
	if len(candidates) == 0 {
		return PendingGrave{}, GraveDiagnostic{}, fmt.Errorf("missing grave %q not found or no longer pending", target)
	}
	if len(candidates) > 1 {
		return PendingGrave{}, GraveDiagnostic{}, fmt.Errorf("multiple pending records match %q: %w", target, ErrUnsafe)
	}
	return candidates[0], s.diagnosePendingGrave(candidates[0], dirs), nil
}

func matchesPendingPath(p PendingGrave, target string) bool {
	if samePath(p.Manifest, target) {
		return true
	}
	if p.Burial == nil {
		return false
	}
	return samePath(p.Burial.Grave, target) || samePath(filepath.Dir(p.Burial.Grave), target)
}

type missingRootPlan struct {
	burials  map[int64]Burial
	cleanups map[int64]Burial
	items    map[int64]Item
}

func (s *Service) planMissingRootRemoval(st State, root string) (missingRootPlan, error) {
	plan := missingRootPlan{
		burials:  make(map[int64]Burial),
		cleanups: make(map[int64]Burial),
		items:    make(map[int64]Item),
	}
	for _, b := range st.Burials {
		if b.IsExternal() || !samePath(s.graveyardRoot(b.Path), root) {
			continue
		}
		if !s.proveBurialMissing(b) {
			return missingRootPlan{}, fmt.Errorf("refusing to dismiss root %s: burial #%d still exists or cannot be verified missing: %w", root, b.ID, ErrUnsafe)
		}
		plan.burials[b.ID] = b
	}
	for _, c := range st.RestoreCleanups {
		if c.Burial.Grave == "" || !samePath(s.graveyardRoot(c.Burial.Path), root) {
			continue
		}
		if !s.proveBurialMissing(c.Burial) {
			return missingRootPlan{}, fmt.Errorf("refusing to dismiss root %s: cleanup #%d still exists or cannot be verified missing: %w", root, c.Burial.ID, ErrUnsafe)
		}
		plan.cleanups[c.Burial.ID] = c.Burial
	}
	for _, it := range st.Items {
		if !s.itemMatchesMissingRoot(it, root) {
			continue
		}
		if !s.provePathMissing(it.Path) {
			return missingRootPlan{}, fmt.Errorf("refusing to dismiss root %s: tracked item #%d still exists or cannot be verified missing: %w", root, it.ID, ErrUnsafe)
		}
		plan.items[it.ID] = it
	}
	return plan, nil
}

func (s *Service) itemMatchesMissingRoot(it Item, root string) bool {
	if it.IsExternal() {
		return false
	}
	if samePath(s.graveyardRoot(it.Path), root) {
		return true
	}
	return it.Identity != nil && it.Identity.Volume != "" && samePath(s.graveyardRoot(it.Identity.Volume), root)
}

func (s *Service) dismissMissingRootLocked(st State, root string, result *GraveResult) error {
	if !s.proveRootMissing(root) {
		err := fmt.Errorf("refusing to dismiss %s: graveyard root still exists or cannot be verified missing: %w", root, ErrUnsafe)
		result.Error = err.Error()
		return err
	}
	plan, err := s.planMissingRootRemoval(st, root)
	if err != nil {
		result.Error = err.Error()
		return err
	}
	total := len(plan.burials) + len(plan.cleanups) + len(plan.items)
	if total == 0 {
		err := fmt.Errorf("missing graveyard root %s has no matching records to dismiss", root)
		result.Error = err.Error()
		return err
	}
	if err := requireAuditSpace(&st); err != nil {
		result.Error = err.Error()
		return err
	}
	if err := s.commitMissingRoot(root, plan); err != nil {
		result.Error = err.Error()
		return err
	}
	result.Action = ActionLost
	result.Path = root
	result.Detail = fmt.Sprintf("dismissed missing graveyard root %s", root)
	return nil
}

func (s *Service) commitMissingRoot(root string, plan missingRootPlan) error {
	now := s.now()
	return s.Store.UpdateGraveyard(func(st *State) error {
		if err := requireAuditSpace(st); err != nil {
			return err
		}
		keptBurials := st.Burials[:0]
		for _, b := range st.Burials {
			if want, ok := plan.burials[b.ID]; ok {
				if !sameBurial(b, want) {
					return ErrUnsafe
				}
				queueAudit(st, Event{Time: now, Action: ActionLost, ID: b.ID, Path: b.Path, Detail: "dismissed missing graveyard root: " + b.Grave})
				continue
			}
			keptBurials = append(keptBurials, b)
		}
		st.Burials = keptBurials

		keptCleanups := st.RestoreCleanups[:0]
		for _, c := range st.RestoreCleanups {
			if want, ok := plan.cleanups[c.Burial.ID]; ok {
				if !sameBurial(c.Burial, want) {
					return ErrUnsafe
				}
				queueAudit(st, Event{Time: now, Action: ActionAbandoned, ID: c.Burial.ID, Path: c.Burial.Path, Detail: "dismissed missing cleanup root: " + c.Burial.Grave})
				continue
			}
			keptCleanups = append(keptCleanups, c)
		}
		st.RestoreCleanups = keptCleanups

		keptItems := st.Items[:0]
		for _, it := range st.Items {
			if want, ok := plan.items[it.ID]; ok {
				if !samePath(it.Path, want.Path) {
					return ErrUnsafe
				}
				queueAudit(st, Event{Time: now, Action: ActionCanceled, ID: it.ID, Path: it.Path, Detail: "dismissed missing volume item: " + root})
				continue
			}
			keptItems = append(keptItems, it)
		}
		st.Items = keptItems
		return nil
	})
}

func (s *Service) dismissMissingBurialLocked(b Burial, isCleanup bool, result *GraveResult) error {
	if !s.proveBurialMissing(b) {
		err := fmt.Errorf("refusing to dismiss #%d: grave still exists or cannot be verified missing: %w", b.ID, ErrUnsafe)
		result.Error = err.Error()
		return err
	}
	st, err := s.Store.ReadSnapshot()
	if err != nil {
		result.Error = err.Error()
		return err
	}
	if err := requireAuditSpace(&st); err != nil {
		result.Error = err.Error()
		return err
	}
	now := s.now()
	err = s.Store.UpdateGraveyard(func(st *State) error {
		if err := requireAuditSpace(st); err != nil {
			return err
		}
		if isCleanup {
			idx := cleanupIndex(st, b.ID)
			if idx < 0 || !sameBurial(st.RestoreCleanups[idx].Burial, b) {
				return ErrUnsafe
			}
			st.RestoreCleanups = append(st.RestoreCleanups[:idx], st.RestoreCleanups[idx+1:]...)
			queueAudit(st, Event{Time: now, Action: ActionAbandoned, ID: b.ID, Path: b.Path, Detail: "dismissed missing grave: " + b.Grave})
			return nil
		}
		idx := st.BurialIndex(b.ID)
		if idx < 0 || !sameBurial(st.Burials[idx], b) {
			return ErrUnsafe
		}
		st.Burials = append(st.Burials[:idx], st.Burials[idx+1:]...)
		queueAudit(st, Event{Time: now, Action: ActionLost, ID: b.ID, Path: b.Path, Detail: "dismissed missing grave: " + b.Grave})
		return nil
	})
	if err != nil {
		result.Error = err.Error()
		return err
	}
	result.Action = ActionLost
	result.Burial = &b
	result.Path = b.Path
	result.Detail = "dismissed missing grave: " + b.Grave
	return nil
}
