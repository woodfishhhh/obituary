package lifecycle

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/woodfishhhh/obituary/internal/core/ledger"
)

const WatchFirstSeen = ledger.WatchFirstSeen
const WatchModified = ledger.WatchModified
const ProposalWatch = ledger.ProposalWatch

type WatchPolicy = ledger.WatchPolicy

// Watches returns persisted policies, including policies waiting for approval.
func (s *Service) Watches() ([]WatchPolicy, error) {
	st, err := s.Store.ReadHot() // policies live in the hot ledger
	return st.Watches, err
}

// SetWatch is an explicit request to manage a directory's children. Existing
// lifespans are preserved; a changed duration applies to new registrations.
func (s *Service) SetWatch(path, lifespan, age string) (WatchPolicy, error) {
	var out WatchPolicy
	if _, err := ParseDuration(lifespan); err != nil {
		return out, err
	}
	if age != WatchFirstSeen && age != WatchModified {
		return out, fmt.Errorf("age must be first-seen or modified")
	}
	alias, _, err := s.FS.LongPath(path)
	if err != nil {
		return out, err
	}
	path, identity, err := s.watchDirectory(path)
	if err != nil {
		return out, err
	}
	root := ""
	if s.Owner != nil {
		// Owner's Git pathspec contract requires a strict child of its root.
		// This read-only metadata lookup also works for the worktree root.
		root, _, err = s.Owner(filepath.Join(path, ".git"))
		if err != nil {
			return out, err
		}
	}
	return s.saveWatch(WatchPolicy{Path: path, Identity: identity, Project: root, Lifespan: lifespan, Age: age, Aliases: []string{alias}})
}

func (s *Service) saveWatch(policy WatchPolicy) (WatchPolicy, error) {
	return s.saveWatchPolicy(policy, nil)
}

func (s *Service) saveWatchPolicy(policy WatchPolicy, patch *WatchFilterPatch) (WatchPolicy, error) {
	out := policy
	var auditEvent *Event
	err := s.Store.UpdateHot(func(st *State) error {
		out.ID, out.Rev, out.Consent, out.CreatedAt = st.NextID, 1, "pending", s.now()
		idx := slices.IndexFunc(st.Watches, func(p WatchPolicy) bool { return sameWatchIdentity(p.Identity, out.Identity) || p.Path == out.Path })
		if idx >= 0 {
			var err error
			out, auditEvent, err = s.mergeWatchPolicy(st, st.Watches[idx], out, patch)
			if err != nil {
				return err
			}
			st.Watches[idx] = out
			return nil
		}
		if patch != nil {
			merged, err := patch.Apply(WatchFilters{})
			if err != nil {
				return err
			}
			out.ApplyFilters(merged)
		}
		st.NextID++
		proposeWatch(st, out, s.now())
		st.Watches = append(st.Watches, out)
		return nil
	})
	if err != nil || auditEvent == nil {
		return out, err
	}
	return out, s.Store.RecordCommitted(*auditEvent)
}

func (s *Service) mergeWatchPolicy(st *State, old, out WatchPolicy, patch *WatchFilterPatch) (WatchPolicy, *Event, error) {
	out.Exclusions = old.Exclusions
	if patch == nil {
		out.ApplyFilters(old.Filters())
	} else {
		merged, err := patch.Apply(old.Filters())
		if err != nil {
			return out, nil, err
		}
		out.ApplyFilters(merged)
	}
	out.Aliases = slices.Compact(slices.Sorted(slices.Values(append(slices.Clone(old.Aliases), out.Aliases...))))
	oldDuration, _ := ParseDuration(old.Lifespan)
	newDuration, _ := ParseDuration(out.Lifespan)
	sameBase := sameWatchIdentity(old.Identity, out.Identity) && old.Project == out.Project && oldDuration == newDuration && old.Age == out.Age
	reviewed := out
	reviewed.ID, reviewed.Rev, reviewed.Consent = old.ID, old.Rev, old.Consent
	if sameBase && old.Filters().Equal(out.Filters()) && (old.Consent != ConsentApproved || explicitlyApproved(old)) && hasWatchReview(st, reviewed) {
		out.ID, out.Rev, out.Consent, out.CreatedAt = old.ID, old.Rev, old.Consent, old.CreatedAt
		out.ApprovedRev = old.ApprovedRev
		return out, nil, nil
	}
	if sameBase && explicitlyApproved(old) && ledger.WatchFiltersTighterOrEqual(old.Filters(), out.Filters()) {
		out.ID, out.Rev, out.Consent, out.ApprovedRev, out.CreatedAt = old.ID, old.Rev, old.Consent, old.ApprovedRev, old.CreatedAt
		reviseScope(&out)
		st.Proposals = slices.DeleteFunc(st.Proposals, func(p Proposal) bool { return p.WatchID == old.ID })
		return out, &Event{Time: s.now(), Action: "watch-filters-updated", ID: out.ID, Path: out.Path, Detail: "folder policy filters tightened"}, nil
	}
	out.ID, out.Rev, out.CreatedAt = old.ID, old.Rev+1, old.CreatedAt
	out.Consent, out.ApprovedRev = "pending", 0
	st.Proposals = slices.DeleteFunc(st.Proposals, func(p Proposal) bool { return p.WatchID == old.ID })
	proposeWatch(st, out, s.now())
	return out, nil, nil
}

// ApproveWatch is called while the existing proposal claim is held.
func (s *Service) ApproveWatch(proposal Proposal) error {
	var approved WatchPolicy
	err := s.Store.UpdateHot(func(st *State) error {
		idx := slices.IndexFunc(st.Watches, func(p WatchPolicy) bool { return p.ID == proposal.WatchID })
		if idx < 0 || len(proposal.Candidates) != 1 || st.ProposalIndex(proposal.ID) < 0 {
			return fmt.Errorf("folder policy proposal is no longer pending")
		}
		p := &st.Watches[idx]
		if err := checkWatchReview(proposal, *p); err != nil {
			return err
		}
		if err := checkProposalReview(st.Proposals[st.ProposalIndex(proposal.ID)], ProposalFingerprint(proposal)); err != nil {
			return err
		}
		_, id, err := s.watchDirectory(p.Path)
		if err != nil {
			return err
		}
		if id != p.Identity {
			return fmt.Errorf("watched directory was replaced: %w", ErrUnsafe)
		}
		p.Consent = ConsentApproved
		p.ApprovedRev = p.Rev
		approved = *p
		return nil
	})
	if err != nil {
		return err
	}
	if len(approved.IgnoreDirs) > 0 {
		return s.pruneWatchItemsForIgnoreDirs(approved)
	}
	return nil
}

func (s *Service) watchDirectory(path string) (string, Identity, error) {
	path, _, err := s.FS.LongPath(path)
	if err != nil {
		return "", Identity{}, err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return "", Identity{}, err
	}
	if !info.IsDir() || isLink(info) {
		return "", Identity{}, fmt.Errorf("watch requires an ordinary directory: %w", ErrUnsafe)
	}
	path, err = s.FS.RealPath(path)
	if err != nil {
		return "", Identity{}, err
	}
	if insideGitMetadata(path) {
		return "", Identity{}, &RefusedError{Path: path, Reason: "Git metadata cannot have a folder policy"}
	}
	if reason := s.watchGuard().ProtectedReason(path); reason != "" {
		return "", Identity{}, &RefusedError{Path: path, Reason: reason}
	}
	id, err := s.FS.Identify(path)
	if err == nil {
		err = id.RequirePersistent()
	}
	return filepath.Clean(path), id, err
}

func insideGitMetadata(path string) bool {
	for parent := filepath.Dir(path); parent != path; parent = filepath.Dir(path) {
		if strings.EqualFold(filepath.Base(path), ".git") {
			return true
		}
		path = parent
	}
	return false
}
