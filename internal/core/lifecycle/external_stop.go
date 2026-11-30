package lifecycle

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/woodfishhhh/obituary/internal/core/extres"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
)

func (s *Service) stopExternal(item Item, dryRun, requireDue bool, reason string) (out Outcome) {
	out = Outcome{Item: item, Path: item.Path, Action: ActionRetry}
	if s.recycleMode() && !s.excludeFromRecycleMode(item.Kind) {
		out.Action, out.Detail = ActionRefused, ErrUnsupported.Error()
		return out
	}
	p := ExternalIntent{Kind: item.Kind, Operation: "stop", Reason: containerBurialReason(reason), Phase: "prepared", Item: &item}
	if dryRun {
		return s.dryRunStopExternal(p, out)
	}
	out.err = s.withGraveyardLock(func() error {
		return s.executeExternalStop(&p, requireDue, &out)
	})
	return out
}

func (s *Service) executeExternalStop(p *ExternalIntent, requireDue bool, out *Outcome) error {
	if err := s.beginExternalIntent(p, requireDue); err != nil {
		if errors.Is(err, ErrUnsafe) {
			out.Action = ActionSkipped
			return nil
		}
		return err
	}
	_, err := s.verifyExternal(*p)
	if err == nil {
		var writeErr error
		err, writeErr = s.sendExternalStop(p, requireDue)
		if writeErr != nil {
			return writeErr
		}
		if errors.Is(err, ErrUnsafe) && p.Phase == "prepared" {
			out.Action = ActionSkipped
			return nil
		}
	}
	if err != nil {
		out.Detail = err.Error()
		if auditErr := s.externalActionError(p, err); auditErr != nil {
			return auditErr
		}
		if p.Phase == "sent" {
			return nil
		}
	}
	return s.settleExternalStop(*p, out)
}

func (s *Service) dryRunStopExternal(p ExternalIntent, out Outcome) Outcome {
	if _, err := s.verifyExternal(p); err != nil {
		out.Detail = err.Error()
	} else {
		out.Action = ActionBuried
	}
	return out
}

func (s *Service) sendExternalStop(p *ExternalIntent, requireDue bool) (error, error) {
	prov, ok := s.provider(p.Kind)
	if !ok {
		return extres.ErrUnavailable, nil
	}
	var writeErr error
	aborted := false
	hooks := extres.MutateHooks{
		BeforeSend: func(_ string, raw json.RawMessage) error {
			err, skipped := s.markExternalStopSent(p, requireDue, raw)
			if err != nil {
				writeErr = err
				return err
			}
			if skipped {
				aborted = true
				return ErrUnsafe
			}
			return nil
		},
	}
	_, err := prov.Bury(s.Store.Context(), *externalIntentCredential(*p), hooks)
	if aborted {
		return ErrUnsafe, nil
	}
	if errors.Is(err, extres.ErrNotSent) && p.Phase == "sent" {
		writeErr = s.updateExternalIntent(p, func(p *ExternalIntent) { p.Phase = "prepared" })
	}
	if err == nil {
		writeErr = s.updateExternalIntent(p, func(p *ExternalIntent) { p.Phase = "confirmed" })
	}
	return err, writeErr
}

func (s *Service) markExternalStopSent(p *ExternalIntent, requireDue bool, raw json.RawMessage) (error, bool) {
	var ev extres.StopEvidence
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &ev); err != nil {
			return err, false
		}
	}
	next := applyStopEvidence(*p, ev)
	skipped := false
	err := s.Store.UpdateGraveyard(func(st *State) error {
		if err := checkExternalIntent(st, *p); err != nil {
			return err
		}
		if !s.externalItemReadyForStop(st, *p.Item, requireDue) {
			dropExternalIntent(st, *p)
			skipped = true
			return nil
		}
		*externalIntent(st, externalIntentID(*p)) = next
		return nil
	})
	if err == nil && !skipped {
		*p = next
	}
	return err, skipped
}

func (s *Service) externalItemReadyForStop(st *State, item Item, requireDue bool) bool {
	if !s.sameExternalItem(st, item) {
		return false
	}
	return !requireDue || st.Items[st.Index(item.ID)].Due(s.now())
}

func applyStopEvidence(p ExternalIntent, ev extres.StopEvidence) ExternalIntent {
	item := *p.Item
	if ev.Updated != nil && ledger.ValidExternalCredential(p.Kind, *ev.Updated) {
		updated := *ev.Updated
		item.External = &updated
	}
	p.Item = &item
	p.Phase = "sent"
	running := ev.Running
	p.WasRunning = &running
	p.StopTimeout = ev.StopTimeout
	p.StopWait = ev.StopWait
	p.RunningSince = nil
	return p
}

func (s *Service) settleExternalStop(p ExternalIntent, out *Outcome) error {
	if p.Diagnostic != "" {
		out.Detail = p.Diagnostic
		return nil
	}
	obs, err := s.verifyExternal(p)
	if errors.Is(err, extres.ErrNotFound) {
		return s.loseExternal(p, out)
	}
	if err != nil {
		out.Detail = err.Error()
		return nil
	}
	if obs.Active && (p.Phase == "sent" || p.Phase == "") {
		return s.observeRunningExternalStop(p, out)
	}
	return s.commitExternalStop(p, out, obs)
}

func (s *Service) commitExternalStop(p ExternalIntent, out *Outcome, obs extres.Observation) error {
	resume := false
	err := s.Store.UpdateGraveyard(func(st *State) error {
		if err := checkExternalIntent(st, p); err != nil {
			return err
		}
		if !s.sameExternalItem(st, *p.Item) {
			next := externalIntent(st, externalIntentID(p))
			next.Operation = "resume"
			if !obs.Active && p.Phase != "prepared" {
				next.Phase = "confirmed"
			}
			next.StoppedByUs = !obs.Active && p.WasRunning != nil && *p.WasRunning && p.Phase != "prepared"
			p = *next
			resume = true
			return nil
		}
		if obs.Active {
			dropExternalIntent(st, p)
			out.Detail = "container is still running; retry original lifespan"
			return nil
		}
		s.commitExternalBurial(st, p, out)
		return nil
	})
	if err != nil {
		out.Action, out.Burial = ActionRetry, nil
		out.Detail = "container stop needs ledger recovery: " + err.Error()
		return err
	}
	if resume {
		return s.resumeExternal(p, out)
	}
	return nil
}

func (s *Service) observeRunningExternalStop(p ExternalIntent, out *Outcome) error {
	out.Detail = "container stop result unknown; awaiting engine completion"
	if p.Phase != "sent" || p.WasRunning == nil || p.StopTimeout != nil && *p.StopTimeout < 0 {
		return nil
	}
	if p.RunningSince == nil {
		now := s.now()
		return s.updateExternalIntent(&p, func(p *ExternalIntent) { p.RunningSince = &now })
	}
	wait := p.StopWait
	if wait <= 0 {
		wait = 15 * time.Second
	}
	if s.now().Sub(*p.RunningSince) < wait {
		return nil
	}
	return s.Store.UpdateGraveyard(func(st *State) error {
		if err := checkExternalIntent(st, p); err != nil {
			return err
		}
		dropExternalIntent(st, p)
		queueAudit(st, Event{Time: s.now(), Action: "container-stop-retry", ID: externalIntentID(p), Path: p.Item.Path, Detail: "container observed running across stop grace period plus transport margin; original lifespan may retry"})
		out.Detail = "container still running after stop grace period; retry original lifespan"
		return nil
	})
}

func (s *Service) commitExternalBurial(st *State, p ExternalIntent, out *Outcome) {
	b := s.externalBurial(*p.Item, p.Reason)
	idx := st.Index(externalIntentID(p))
	st.Items = append(st.Items[:idx], st.Items[idx+1:]...)
	st.Burials = append(st.Burials, b)
	st.Stats.Buried++
	dropExternalIntent(st, p)
	queueAudit(st, Event{Time: s.now(), Action: ActionBuried, ID: b.ID, Path: b.Path, Detail: b.Kind + " stop confirmed; writable layer retained"})
	out.Action, out.Burial, out.Detail = ActionBuried, &b, ""
}

func (s *Service) externalBurial(item Item, reason string) Burial {
	return Burial{
		Kind: item.Kind, External: item.External, ID: item.ID, Path: item.Path,
		BuriedAt: s.now(), PurgeAt: s.now().Add(s.retention()),
		Reason: containerBurialReason(reason), Note: item.Note, Source: item.Source,
		Project: item.Project, Session: item.Session,
	}
}

func (s *Service) recoverExternalStops(state *State) ([]Outcome, map[int64]bool, error) {
	var rows []Outcome
	blocked := map[int64]bool{}
	err := s.withGraveyardLock(func() error {
		current, err := s.Store.ReadSnapshot()
		if err != nil {
			return err
		}
		for _, p := range current.ExternalIntents {
			if p.Item == nil {
				continue
			}
			blocked[externalIntentID(p)] = true
			out := Outcome{Item: *p.Item, Path: p.Item.Path, Action: ActionRetry}
			if p.Operation == "resume" {
				err = s.resumeExternal(p, &out)
			} else {
				err = s.settleExternalStop(p, &out)
			}
			rows = append(rows, out)
			if err != nil {
				return err
			}
			if out.Action == ActionRetry {
				if err := s.commitExternalRetry(out); err != nil {
					return err
				}
			}
		}
		*state, err = s.Store.ReadSnapshot()
		return err
	})
	return rows, blocked, err
}

func (s *Service) resumeExternal(p ExternalIntent, out *Outcome) error {
	obs, err := s.verifyExternal(p)
	if errors.Is(err, extres.ErrNotFound) {
		return s.loseExternal(p, out)
	}
	if err != nil {
		out.Detail = err.Error()
		return nil
	}
	if p.Diagnostic != "" {
		out.Detail = p.Diagnostic
		return nil
	}
	if p.Phase == "prepared" {
		return s.finishExternalResume(p, out, false)
	}
	if p.WasRunning == nil {
		out.Detail = "legacy stop lacks initial running state; verify the original container before manual recovery"
		return nil
	}
	if obs.Active && (p.Phase == "sent" || p.Phase == "") && !p.StoppedByUs {
		return s.observeRunningExternalStop(p, out)
	}
	compensate := p.StoppedByUs || p.WasRunning != nil && *p.WasRunning && !obs.Active && p.Phase != "prepared"
	if !compensate || obs.Active {
		return s.finishExternalResume(p, out, compensate)
	}
	return s.restartExternal(p, out)
}

func (s *Service) restartExternal(p ExternalIntent, out *Outcome) error {
	if err := s.updateExternalIntent(&p, func(p *ExternalIntent) { p.StoppedByUs = true; p.Phase = "confirmed" }); err != nil {
		return err
	}
	prov, ok := s.provider(p.Kind)
	var err error
	if !ok {
		err = extres.ErrUnavailable
	} else {
		err = prov.Resurrect(s.Store.Context(), *externalIntentCredential(p), extres.GraveArtifact{}, extres.MutateHooks{})
	}
	if auditErr := s.externalActionError(&p, err); auditErr != nil {
		return auditErr
	}
	var obs extres.Observation
	if err == nil {
		obs, err = s.verifyExternal(p)
	}
	if errors.Is(err, extres.ErrNotFound) {
		return s.loseExternal(p, out)
	}
	if err != nil || !obs.Active {
		out.Detail = "lifespan changed; container restart pending"
		if err != nil {
			out.Detail += ": " + err.Error()
		}
		return nil
	}
	return s.finishExternalResume(p, out, true)
}

func (s *Service) finishExternalResume(p ExternalIntent, out *Outcome, compensated bool) error {
	detail := "latest lifespan decision preserved; initial stopped state retained"
	if compensated {
		detail = "container running after concurrent lifespan change or spare"
	}
	err := s.Store.UpdateGraveyard(func(st *State) error {
		if err := checkExternalIntent(st, p); err != nil {
			return err
		}
		dropExternalIntent(st, p)
		queueAudit(st, Event{Time: s.now(), Action: "container-resumed", ID: externalIntentID(p), Path: p.Item.Path, Detail: detail})
		return nil
	})
	if err == nil {
		out.Action, out.Detail = ActionSkipped, detail
	}
	return err
}

func (s *Service) loseExternal(p ExternalIntent, out *Outcome) error {
	err := s.Store.UpdateGraveyard(func(st *State) error {
		if err := checkExternalIntent(st, p); err != nil {
			return err
		}
		if idx := st.Index(externalIntentID(p)); idx >= 0 {
			prov, _ := s.provider(p.Kind)
			current := st.Items[idx].External
			if current == nil || !sameExternalCredential(prov, *current, *externalIntentCredential(p)) {
				return extres.ErrIdentity
			}
			st.Items = append(st.Items[:idx], st.Items[idx+1:]...)
		}
		dropExternalIntent(st, p)
		st.Stats.ContainersLost++
		queueAudit(st, Event{Time: s.now(), Action: ActionLost, ID: externalIntentID(p), Path: p.Item.Path, Detail: p.Kind + " removed externally on original engine"})
		return nil
	})
	if err == nil {
		out.Action, out.Detail = ActionLost, "container removed externally"
	}
	return err
}

func (s *Service) commitExternalRetry(out Outcome) error {
	return s.Store.UpdateHot(func(st *State) error {
		if externalIntent(st, out.Item.ID) == nil {
			s.commitOutcome(st, out)
		}
		return nil
	})
}
