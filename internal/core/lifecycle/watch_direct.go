package lifecycle

import (
	"fmt"
	"path/filepath"
	"slices"
	"time"

	"github.com/woodfishhhh/obituary/internal/core/ledger"
)

// SetWatchApproved creates or updates a folder policy and immediately activates
// it after explicit user confirmation (for example from the onboarding wizard
// or Settings preset cards where the exact path, lifespan and safety rules were
// presented). It runs every Guard and identity check performed by SetWatch and
// ApproveWatch, and records an explicit audit entry.
func (s *Service) SetWatchApproved(path, lifespan, age string) (WatchPolicy, error) {
	policy, err := s.prepareWatchPolicy(path, lifespan, age)
	if err != nil {
		return WatchPolicy{}, err
	}
	return s.commitApprovedWatch(policy, false, false)
}

// SetWatchApprovedWithConfig creates or updates a folder policy with explicit
// filter and recursive-scope consent. Nil scope preserves an existing scope.
func (s *Service) SetWatchApprovedWithConfig(path, lifespan, age string, filters *WatchFilters, scope *WatchScopeConfig) (WatchPolicy, error) {
	replaceFilters := filters != nil
	if filters != nil {
		norm, err := ledger.NormalizeWatchFilters(*filters)
		if err != nil {
			return WatchPolicy{}, err
		}
		filters = &norm
	}
	policy, err := s.prepareWatchPolicy(path, lifespan, age)
	if err != nil {
		return WatchPolicy{}, err
	}
	if filters != nil {
		policy.ApplyFilters(*filters)
	}
	replaceScope := scope != nil
	if scope != nil {
		norm, err := ledger.NormalizeWatchScope(*scope)
		if err != nil {
			return WatchPolicy{}, err
		}
		policy.ApplyScope(norm)
	}
	return s.commitApprovedWatch(policy, replaceFilters, replaceScope)
}

func (s *Service) commitApprovedWatch(policy WatchPolicy, replaceFilters, replaceScope bool) (WatchPolicy, error) {
	out := policy
	changed := false
	err := s.Store.UpdateHot(func(st *State) error {
		_, currentID, err := s.watchDirectory(out.Path)
		if err != nil {
			return err
		}
		if currentID != out.Identity {
			return fmt.Errorf("watched directory was replaced: %w", ErrUnsafe)
		}
		out, changed = upsertApprovedWatch(st, out, s.now(), replaceFilters, replaceScope)
		return nil
	})
	if err != nil {
		return out, err
	}
	pruned, pruneErr := s.pruneWatchItemsForPolicyChangeCount(out)
	if pruned > 0 {
		s.notifyChange()
	}
	if pruneErr != nil {
		return out, pruneErr
	}
	if !changed {
		return out, nil
	}
	detail := fmt.Sprintf("folder policy approved: %s from %s (explicit consent, volume=%x)", out.Lifespan, out.Age, out.Identity.Serial)
	return out, s.Store.RecordCommitted(Event{Time: s.now(), Action: "watch-approved", ID: out.ID, Path: out.Path, Detail: detail})
}

// UpdateWatch edits an existing folder policy's lifespan and age basis in place,
// preserving its ID, exclusions, exemptions and approval state after re-verifying
// the pinned directory's identity and Guard boundaries.
func (s *Service) UpdateWatch(id int64, lifespan, age string) (WatchPolicy, error) {
	if _, err := ParseDuration(lifespan); err != nil {
		return WatchPolicy{}, err
	}
	if age != WatchFirstSeen && age != WatchModified {
		return WatchPolicy{}, fmt.Errorf("age must be first-seen or modified")
	}
	var out WatchPolicy
	changed := false
	err := s.Store.UpdateHot(func(st *State) error {
		idx := slices.IndexFunc(st.Watches, func(p WatchPolicy) bool { return p.ID == id })
		if idx < 0 {
			return fmt.Errorf("no folder policy #%d", id)
		}
		old := st.Watches[idx]
		if _, err := s.WatchPath(old); err != nil {
			return err
		}
		if old.Lifespan == lifespan && old.Age == age {
			out = old
			return nil
		}
		p := old
		p.Lifespan, p.Age, p.Rev = lifespan, age, old.Rev+1
		st.Proposals = slices.DeleteFunc(st.Proposals, func(prop Proposal) bool { return prop.WatchID == p.ID })
		if explicitlyApproved(old) {
			p.Consent, p.ApprovedRev = ConsentApproved, p.Rev
		} else {
			p.Consent, p.ApprovedRev = "pending", 0
			proposeWatch(st, p, s.now())
		}
		st.Watches[idx] = p
		out = p
		changed = true
		return nil
	})
	if err != nil || !changed {
		return out, err
	}
	detail := fmt.Sprintf("folder policy updated: %s from %s", out.Lifespan, out.Age)
	return out, s.Store.RecordCommitted(Event{Time: s.now(), Action: "watch-updated", ID: out.ID, Path: out.Path, Detail: detail})
}

func (s *Service) prepareWatchPolicy(path, lifespan, age string) (WatchPolicy, error) {
	if _, err := ParseDuration(lifespan); err != nil {
		return WatchPolicy{}, err
	}
	if age != WatchFirstSeen && age != WatchModified {
		return WatchPolicy{}, fmt.Errorf("age must be first-seen or modified")
	}
	alias, _, err := s.FS.LongPath(path)
	if err != nil {
		return WatchPolicy{}, err
	}
	realPath, identity, err := s.watchDirectory(path)
	if err != nil {
		return WatchPolicy{}, err
	}
	root := ""
	if s.Owner != nil {
		root, _, err = s.Owner(filepath.Join(realPath, ".git"))
		if err != nil {
			return WatchPolicy{}, err
		}
	}
	return WatchPolicy{Path: realPath, Identity: identity, Project: root, Lifespan: lifespan, Age: age, Aliases: []string{alias}}, nil
}

func upsertApprovedWatch(st *State, out WatchPolicy, now time.Time, replaceFilters, replaceScope bool) (WatchPolicy, bool) {
	out.ID, out.Rev, out.Consent, out.ApprovedRev, out.CreatedAt = st.NextID, 1, ConsentApproved, 1, now
	idx := slices.IndexFunc(st.Watches, func(p WatchPolicy) bool {
		return sameWatchIdentity(p.Identity, out.Identity) || p.Path == out.Path
	})
	if idx >= 0 {
		return mergeApprovedWatch(st, idx, out, replaceFilters, replaceScope)
	}
	st.NextID++
	st.Watches = append(st.Watches, out)
	return out, true
}

func mergeApprovedWatch(st *State, idx int, out WatchPolicy, replaceFilters, replaceScope bool) (WatchPolicy, bool) {
	old := st.Watches[idx]
	out.ID, out.CreatedAt = old.ID, old.CreatedAt
	out.Exclusions = old.Exclusions
	if !replaceFilters {
		out.ApplyFilters(old.Filters())
	}
	if !replaceScope {
		out.ApplyScope(old.ScopeConfig())
	}
	out.Aliases = slices.Compact(slices.Sorted(slices.Values(append(slices.Clone(old.Aliases), out.Aliases...))))
	sameConfig := sameWatchIdentity(old.Identity, out.Identity) &&
		old.Path == out.Path &&
		old.Project == out.Project &&
		old.Lifespan == out.Lifespan &&
		old.Age == out.Age &&
		old.Filters().Equal(out.Filters()) &&
		old.ScopeConfig().Equal(out.ScopeConfig())
	if sameConfig && explicitlyApproved(old) {
		out.Rev, out.Consent, out.ApprovedRev = old.Rev, old.Consent, old.ApprovedRev
		if !slices.Equal(old.Aliases, out.Aliases) {
			st.Watches[idx] = out
		}
		return out, false
	}
	out.Rev = old.Rev + 1
	out.ApprovedRev = out.Rev
	st.Proposals = slices.DeleteFunc(st.Proposals, func(p Proposal) bool { return p.WatchID == old.ID })
	st.Watches[idx] = out
	return out, true
}
