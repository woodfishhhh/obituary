package lifecycle

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"

	"github.com/woodfishhhh/obituary/internal/core/extres"
)

func (s *Service) resurrectExternal(r *GraveResult, b Burial) error {
	pending, err := s.pendingExternalGrave(b)
	if err != nil {
		return err
	}
	if pending != nil {
		return s.settleExternalGrave(*pending, r)
	}
	if b.PurgeIntent != nil {
		r.Error = fmt.Sprintf("#%d: purge is in progress; retry obit purge %d", b.ID, b.ID)
		return nil
	}
	p := ExternalIntent{Kind: b.Kind, Operation: "start", Burial: &b}
	if err := s.beginExternalIntent(&p, false); err != nil {
		return err
	}
	obs, err := s.verifyExternal(p)
	if err == nil && !obs.Active {
		prov, ok := s.provider(b.Kind)
		if !ok {
			err = extres.ErrUnavailable
		} else {
			err = prov.Resurrect(s.Store.Context(), *b.External, extres.GraveArtifact{}, extres.MutateHooks{})
		}
	}
	if err != nil {
		r.Error = err.Error()
		if auditErr := s.externalActionError(&p, err); auditErr != nil {
			return auditErr
		}
		if !errors.Is(err, extres.ErrNotFound) {
			return nil
		}
	}
	return s.settleExternalGrave(p, r)
}

func (s *Service) checkExternalBurial(st *State, b Burial) error {
	idx := st.BurialIndex(b.ID)
	if idx < 0 || b.External == nil {
		return extres.ErrIdentity
	}
	current := st.Burials[idx]
	if current.Kind != b.Kind || current.External == nil ||
		current.External.Key != b.External.Key || !bytes.Equal(current.External.Payload, b.External.Payload) ||
		!current.BuriedAt.Equal(b.BuriedAt) || !current.PurgeAt.Equal(b.PurgeAt) || !reflect.DeepEqual(current.PurgeIntent, b.PurgeIntent) {
		return extres.ErrIdentity
	}
	return nil
}

func (s *Service) prepareExternalPurge(r *GraveResult, dryRun bool) (bool, error) {
	b := *r.Burial
	action, err := s.externalPurgeAction(b)
	if err != nil {
		r.Error = err.Error()
		return true, nil
	}
	if action == "" {
		return false, nil
	}
	if dryRun {
		r.Action = action
		return true, nil
	}
	err = s.Store.UpdateGraveyard(func(st *State) error {
		if err := s.checkExternalBurial(st, b); err != nil {
			return err
		}
		if b.PurgeIntent == nil {
			if err := requireAuditSpace(st); err != nil {
				return err
			}
		}
		finishContainerGrave(st, b, action, s.now(), b.Kind+" actual state reconciled")
		return nil
	})
	if err == nil {
		r.Action = action
		if action == ActionResurrected {
			r.Path = b.Path
		}
	}
	return true, err
}

func (s *Service) externalPurgeAction(b Burial) (string, error) {
	p := ExternalIntent{Kind: b.Kind, Operation: "rm", Burial: &b}
	obs, err := s.verifyExternal(p)
	if errors.Is(err, extres.ErrNotFound) {
		if b.PurgeIntent != nil {
			return ActionPurged, nil
		}
		return ActionLost, nil
	}
	if err != nil {
		return "", err
	}
	if obs.Verdict == extres.VerdictReclaimed || obs.Active {
		return ActionResurrected, nil
	}
	return "", nil
}

func (s *Service) purgeExternal(r *GraveResult, dryRun bool) error {
	b := *r.Burial
	done, err := s.preflightExternalPurge(r, b, dryRun)
	if done || err != nil {
		return err
	}
	p := ExternalIntent{Kind: b.Kind, Operation: "rm", Burial: &b}
	if err := s.beginExternalIntent(&p, false); err != nil {
		return err
	}
	obs, err := s.verifyExternal(p)
	if err == nil && !obs.Active && obs.Verdict == extres.VerdictPresent {
		err = s.purgeExternalViaProvider(&p, b)
	}
	if err != nil {
		r.Error = err.Error()
		if auditErr := s.externalActionError(&p, err); auditErr != nil {
			return auditErr
		}
		if !errors.Is(err, extres.ErrNotFound) {
			return nil
		}
	}
	return s.settleExternalGrave(p, r)
}

func (s *Service) purgeExternalViaProvider(p *ExternalIntent, b Burial) error {
	prov, ok := s.provider(b.Kind)
	if !ok {
		return extres.ErrUnavailable
	}
	hooks := extres.MutateHooks{
		BeforeSend: func(_ string, raw json.RawMessage) error {
			var ev extres.RemovalEvidence
			if len(raw) > 0 {
				if err := json.Unmarshal(raw, &ev); err != nil {
					return err
				}
			}
			return s.updateExternalIntent(p, func(p *ExternalIntent) { p.RemovalIDs = ev.IDs })
		},
	}
	err := prov.Purge(s.Store.Context(), *b.External, extres.GraveArtifact{}, hooks)
	if errors.Is(err, extres.ErrReclaimed) {
		return nil
	}
	return err
}

func (s *Service) preflightExternalPurge(r *GraveResult, b Burial, dryRun bool) (bool, error) {
	pending, err := s.pendingExternalGrave(b)
	if err != nil {
		return true, err
	}
	if pending != nil {
		if dryRun {
			r.Error = "container operation pending; run obit reap"
			return true, nil
		}
		return true, s.settleExternalGrave(*pending, r)
	}
	if done, err := s.prepareExternalPurge(r, dryRun); done || err != nil {
		return true, err
	}
	if s.requireElapsedRetention(b.Kind) && b.PurgeAt.After(s.now()) {
		r.Error = fmt.Sprintf("#%d: container retention has not elapsed", b.ID)
		return true, nil
	}
	if dryRun {
		r.Action = ActionPurged
		return true, nil
	}
	return false, nil
}

func (s *Service) settleExternalGrave(p ExternalIntent, r *GraveResult) error {
	if p.Diagnostic != "" {
		r.Error = p.Diagnostic
		return nil
	}
	if err := s.checkExternalRemoval(p); err != nil {
		r.Error = err.Error()
		return s.externalActionError(&p, err)
	}
	action, detail, message, err := s.inspectSettledExternal(p)
	if err != nil {
		r.Error = err.Error()
		return nil
	}
	r.Error = message
	err = s.Store.UpdateGraveyard(func(st *State) error {
		if err := checkExternalIntent(st, p); err != nil {
			return err
		}
		if err := s.checkExternalBurial(st, *p.Burial); err != nil {
			return err
		}
		dropExternalIntent(st, p)
		if action != "" {
			finishContainerGrave(st, *p.Burial, action, s.now(), detail)
		}
		return nil
	})
	if err == nil && action != "" {
		r.Action, r.Error = action, ""
		if action == ActionResurrected {
			r.Path = p.Burial.Path
		}
	}
	return err
}

func (s *Service) inspectSettledExternal(p ExternalIntent) (string, string, string, error) {
	obs, err := s.verifyExternal(p)
	switch {
	case errors.Is(err, extres.ErrNotFound) && p.Operation == "rm":
		return ActionPurged, p.Kind + " rm confirmed; volumes and images retained", "", nil
	case errors.Is(err, extres.ErrNotFound):
		return ActionLost, p.Kind + " removed externally on original engine", "", nil
	case err != nil:
		return "", "", "", err
	case obs.Active:
		return ActionResurrected, "container running; resurrection confirmed", "", nil
	case p.Operation == "rm" && obs.Verdict == extres.VerdictReclaimed:
		return ActionResurrected, "container restarted since burial; kept stopped", "", nil
	}
	return "", "", "container remains stopped; operation cleared for retry", nil
}

func (s *Service) checkExternalRemoval(p ExternalIntent) error {
	if p.Operation != "rm" || len(p.RemovalIDs) == 0 {
		return nil
	}
	prov, ok := s.provider(p.Kind)
	if !ok {
		return extres.ErrUnavailable
	}
	verifier, ok := prov.(extres.RemovalVerifier)
	if !ok {
		return nil
	}
	cred := externalIntentCredential(p)
	if cred == nil {
		return extres.ErrIdentity
	}
	return verifier.CheckRemoval(s.Store.Context(), *cred, p.RemovalIDs)
}

func (s *Service) pendingExternalGrave(b Burial) (*ExternalIntent, error) {
	st, err := s.Store.ReadSnapshot()
	if err != nil {
		return nil, err
	}
	return externalIntent(&st, b.ID), nil
}
