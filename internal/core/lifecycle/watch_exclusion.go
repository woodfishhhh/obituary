package lifecycle

import (
	"fmt"
	"slices"

	"github.com/woodfishhhh/obituary/internal/core/ledger"
)

type WatchExclusion = ledger.WatchExclusion

func (s *Service) checkWatchExclusions(p WatchPolicy, path string, id Identity) error {
	for _, e := range p.Exclusions {
		if watchExclusionPath(e.Path, path) || sameWatchIdentity(e.Identity, id) {
			return &RefusedError{Path: path, Reason: fmt.Sprintf("excluded folder #%d; explicitly clear its watch exclusion to resume", e.ID)}
		}
		current, err := s.resolveWatchPathFallback(e.Path, e.Identity, p.Identity)
		if err != nil {
			return err
		}
		if current != e.Path && watchExclusionPath(current, path) {
			return &RefusedError{Path: path, Reason: fmt.Sprintf("excluded folder #%d; explicitly clear its watch exclusion to resume", e.ID)}
		}
	}
	return nil
}

func watchExclusionPath(excluded, target string) bool {
	return samePath(excluded, target) || isInside(target, excluded) || isInside(excluded, target)
}

// ClearWatchExclusion explicitly allows an ancestor to manage this unit again.
func (s *Service) ClearWatchExclusion(policyID, exclusionID int64) error {
	return s.Store.UpdateHot(func(st *State) error {
		idx := slices.IndexFunc(st.Watches, func(p WatchPolicy) bool { return p.ID == policyID })
		if idx < 0 {
			return fmt.Errorf("no folder policy #%d", policyID)
		}
		p := &st.Watches[idx]
		i := slices.IndexFunc(p.Exclusions, func(e WatchExclusion) bool { return e.ID == exclusionID })
		if i < 0 {
			return fmt.Errorf("no exclusion #%d on policy #%d", exclusionID, policyID)
		}
		p.Exclusions = slices.Delete(p.Exclusions, i, i+1)
		reviseScope(p)
		return nil
	})
}
