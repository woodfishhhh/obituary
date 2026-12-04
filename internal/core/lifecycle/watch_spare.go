package lifecycle

import (
	"errors"
	"os"
	"time"

	"github.com/woodfishhhh/obituary/internal/pathutil"
)

// SparePaths spares tracked items and gracefully protects untracked existing
// paths (including recording watch/auto exemptions when inside watched folders).
func (s *Service) SparePaths(refs []string) ([]Result, error) {
	s, notify := s.trackChanges()
	defer notify()
	now := s.now()
	results := make([]Result, len(refs))
	var events []Event
	err := s.Store.UpdateHot(func(st *State) error {
		roots := s.resolveGraveyardRoots(*st)
		for i, ref := range refs {
			if ev := s.spareOnePath(st, roots, now, ref, &results[i]); ev != nil {
				events = append(events, *ev)
			}
		}
		return nil
	})
	if commitFailed(err) {
		return nil, lifespanCommitError(err)
	}
	return results, errors.Join(err, s.Store.RecordCommitted(events...))
}

func (s *Service) spareOnePath(st *State, roots []resolvedGraveyardRoot, now time.Time, ref string, res *Result) *Event {
	res.Ref = ref
	idx, path, err := s.find(st, ref)
	if err != nil {
		res.Error, res.Err = err.Error(), err
		return nil
	}
	if idx < 0 {
		s.spareUntrackedPath(st, ref, res)
		return nil
	}
	if err := s.checkItemMutation(st, idx, path, roots); err != nil {
		res.Error, res.Err = err.Error(), err
		return nil
	}
	return s.cancelTrackedItem(st, idx, path, now, res)
}

func (s *Service) cancelTrackedItem(st *State, idx int, path string, now time.Time, res *Result) *Event {
	id := st.Items[idx].ID
	identity := st.Items[idx].Identity
	st.Items[idx].Path = path
	after := st.Items[idx]
	s.spareWatchObject(st, after.WatchID, after.Identity, after.Path, "spared")
	s.spareAutomaticObject(st, after.Identity, after.Path)
	s.forgetAutoReceipt(st, after)
	st.Items = append(st.Items[:idx], st.Items[idx+1:]...)
	dropWatchBurial(st, id)
	dropQuotaProposal(st, id, identity)
	res.Action, res.Item = ActionCanceled, &after
	return &Event{Time: now, Action: ActionCanceled, ID: after.ID, Path: after.Path,
		Detail: "expires " + after.ExpiresAt.Format(time.RFC3339)}
}

func (s *Service) spareUntrackedPath(st *State, ref string, res *Result) {
	abs, err := pathutil.Abs(ref)
	if err != nil {
		res.Err = s.untrackedLifespanHint(st, ref)
		res.Error = res.Err.Error()
		return
	}
	if _, err := os.Lstat(abs); err != nil {
		res.Err = s.untrackedLifespanHint(st, ref)
		res.Error = res.Err.Error()
		return
	}
	if id, err := s.FS.Identify(abs); err == nil && id.RequirePersistent() == nil {
		realPath := abs
		if rp, err := s.FS.RealPath(abs); err == nil {
			realPath = rp
		}
		s.spareWatchObject(st, 0, &id, realPath, "spared")
		s.spareAutomaticObject(st, &id, realPath)
	}
	res.Action = ActionSkipped
	res.Item = &Item{Path: abs}
}
