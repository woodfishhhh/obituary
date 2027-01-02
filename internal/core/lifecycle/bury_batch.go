package lifecycle

import (
	"context"
	"errors"

	"github.com/woodfishhhh/obituary/internal/pathutil"
)

type burialRequest struct {
	index     int
	candidate *candidate
	item      Item
	realPath  string
}

func (s *Service) buryBatches(paths []string, results []GraveResult, force bool, note, source string, recovery recovery) (finalErr error) {
	var batch []burialRequest
	flush := func() error {
		err := s.buryRequestBatch(batch, paths, results, force, note, source, recovery)
		batch = nil
		finalErr = errors.Join(finalErr, err)
		return err
	}
	for i, ref := range paths {
		abs, absErr := pathutil.Abs(ref)
		if len(batch) == sweepBatchSize || absErr == nil && s.burialOverlap(abs, batch) {
			if commitFailed(flush()) {
				return finalErr
			}
		}
		if err := s.Store.Context().Err(); err != nil {
			return errors.Join(finalErr, flush(), err)
		}
		c, row := s.inspectBuryRequest(ref, force, recovery)
		if c == nil {
			results[i] = row
			continue
		}
		if c.immediateFS != nil {
			if commitFailed(flush()) {
				c.release()
				return finalErr
			}
			err := s.buryPinnedRequest(c, i, paths, results, force, note, source, recovery)
			finalErr = errors.Join(finalErr, err)
			if commitFailed(err) {
				return finalErr
			}
			continue
		}
		batch = append(batch, burialRequest{index: i, candidate: c, realPath: s.resolvedRealPath(c.path)})
	}
	flush()
	return finalErr
}

func (s *Service) resolvedRealPath(path string) string {
	if real, err := s.FS.RealPath(path); err == nil {
		return real
	}
	return path
}

// Ancestor and alias operands must observe earlier moves, including rmdir
// becoming empty after its child. Real paths also catch junction aliases.
func (s *Service) burialOverlap(path string, batch []burialRequest) bool {
	if len(batch) == 0 {
		return false
	}
	real := s.resolvedRealPath(path)
	for _, request := range batch {
		previous := request.realPath
		if previous == "" {
			previous = s.resolvedRealPath(request.candidate.path)
		}
		if samePath(real, previous) || isInside(real, previous) || isInside(previous, real) {
			return true
		}
	}
	return false
}

func (s *Service) inspectBuryRequest(ref string, force bool, recovery recovery) (*candidate, GraveResult) {
	r := GraveResult{Ref: ref}
	if s.deletionCheck != nil {
		ok, err := s.deletionCheck(ref)
		if err != nil {
			r.Error = err.Error()
		}
		if !ok || err != nil {
			return nil, r
		}
	}
	abs, err := pathutil.Abs(ref)
	if err != nil {
		r.Error = err.Error()
		return nil, r
	}
	if detail := recovery.roots[ProjectKey(s.graveyardRoot(abs))]; detail != "" {
		r.Action, r.Error = ActionBlocked, detail
		return nil, r
	}
	c, err := s.inspectImmediate(ref, force)
	if err != nil {
		return nil, s.recoveredBuryRef(ref, abs, recovery.burials, err)
	}
	return c, r
}

func (s *Service) inspectImmediate(ref string, force bool) (*candidate, error) {
	c, err := s.inspect(ref, force)
	if err != nil {
		return c, err
	}
	if s.expectedIdentity != nil && !s.expectedIdentity.Matches(c.identity) {
		return nil, ErrProposalChanged
	}
	if c.identity.RequirePersistent() == nil {
		return c, nil
	}
	backend, ok := s.FS.(interface{ BeginImmediate() (FS, func()) })
	if !ok {
		return nil, c.identity.RequirePersistent()
	}
	scoped, release := backend.BeginImmediate()
	copy := *s
	copy.FS = scoped
	// The first inspection only selects this path. The identity that can
	// authorize a move is acquired anew while its inode is held open.
	c, err = copy.inspect(ref, force)
	if err != nil {
		release()
		return nil, err
	}
	if s.expectedIdentity != nil && !s.expectedIdentity.Matches(c.identity) {
		release()
		return nil, ErrProposalChanged
	}
	c.immediateFS, c.release = scoped, release
	return c, nil
}

func (s *Service) buryPinnedRequest(c *candidate, index int, paths []string, results []GraveResult, force bool, note, source string, recovery recovery) error {
	defer c.release()
	copy := *s
	copy.FS = c.immediateFS
	return copy.buryRequestBatch([]burialRequest{{index: index, candidate: c}}, paths, results, force, note, source, recovery)
}

func (s *Service) reserveBuryBatch(batch []burialRequest, force bool, note, source string) (state State, err error) {
	err = s.Store.UpdateHot(func(st *State) error {
		for i := range batch {
			r := &batch[i]
			idx := st.FindIdentity(r.candidate.identity)
			if idx >= 0 {
				r.item = st.Items[idx]
			} else {
				r.item = Item{ID: st.NextID, CreatedAt: s.now(), ExpiresAt: s.now(), Source: "cli"}
				st.NextID++
			}
			c := r.candidate
			r.item.Path, r.item.IsDir, r.item.Identity, r.item.Force = c.path, r.item.IsDir || c.isDir, &c.identity, force
			if note != "" {
				r.item.Note = note
			}
			if source != "" {
				r.item.Source = source
			}
		}
		state = *st
		return nil
	})
	return state, err
}

func (s *Service) buryRequestBatch(batch []burialRequest, paths []string, results []GraveResult, force bool, note, source string, recovery recovery) error {
	if len(batch) == 0 {
		return nil
	}
	state, err := s.reserveBuryBatch(batch, force, note, source)
	if commitFailed(err) {
		results[batch[0].index].Error = err.Error()
		return err
	}
	pending := make([]*preparedBurial, 0, len(batch))
	var prepErr error
	for _, r := range batch {
		if recovery.blocked[r.item.ID] {
			pending = append(pending, &preparedBurial{out: Outcome{Item: r.item, Path: r.item.Path, Action: ActionRetry, Detail: "unverifiable burial manifest; see obit doctor"}})
			continue
		}
		out := s.prepareSettlement(r.item, false, ReasonBury, recovery.locations, &state)
		if r.candidate.searched && samePath(out.Path, r.candidate.path) {
			// inspect searched this folder before the lock, as an expired
			// burial does; the quick search under the lock cannot fit one
			// of tens of thousands of entries (node_modules, say).
			out.searched = true
		}
		p := &preparedBurial{out: out}
		if out.Action == "" && out.err == nil {
			p = s.prepareBurial(out, ReasonBury)
		}
		if p.out.err != nil {
			results[r.index], prepErr = s.finishBuryRef(paths[r.index], r.item, p.out, true)
			break
		}
		pending = append(pending, p)
	}
	return errors.Join(err, s.commitBuryRequests(pending, batch, paths, results), prepErr)
}

func (s *Service) commitBuryRequests(pending []*preparedBurial, batch []burialRequest, paths []string, results []GraveResult) error {
	rows, err := s.commitBurialBatch(pending, nil, ReasonBury)
	var measured []Burial
	for i, out := range rows {
		r := batch[i]
		results[r.index], _ = s.finishBuryRef(paths[r.index], r.item, out, true)
		if out.Burial != nil {
			measured = append(measured, *out.Burial)
		}
	}
	if len(measured) > 0 {
		// Finish accounting for committed moves even after caller cancellation.
		tx := s.WithContext(context.WithoutCancel(s.Store.Context()))
		err = errors.Join(err, tx.saveBurialSizes(measured))
	}
	return err
}
