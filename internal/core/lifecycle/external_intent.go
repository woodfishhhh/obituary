package lifecycle

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"

	"github.com/woodfishhhh/obituary/internal/core/extres"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
)

type ExternalIntent = ledger.ExternalIntent

func externalIntentCredential(p ExternalIntent) *extres.Credential {
	return ledger.ExternalIntentCredential(p)
}

func externalIntentID(p ExternalIntent) int64 { return ledger.ExternalIntentID(p) }

func externalIntent(st *State, id int64) *ExternalIntent { return ledger.FindExternalIntent(st, id) }

func checkExternalIntent(st *State, p ExternalIntent) error {
	current := externalIntent(st, externalIntentID(p))
	if current == nil || !sameExternalIntent(*current, p) {
		return ErrUnsafe
	}
	return nil
}

func sameExternalIntent(a, b ExternalIntent) bool {
	left, err := json.Marshal(a)
	right, otherErr := json.Marshal(b)
	return err == nil && otherErr == nil && bytes.Equal(left, right)
}

func dropExternalIntent(st *State, p ExternalIntent) {
	for i, current := range st.ExternalIntents {
		if current.Token == p.Token {
			st.ExternalIntents = append(st.ExternalIntents[:i], st.ExternalIntents[i+1:]...)
			return
		}
	}
}

func sameExternalCredential(prov extres.Provider, a, b extres.Credential) bool {
	if a.Kind != b.Kind {
		return false
	}
	if matcher, ok := prov.(extres.IdentityMatcher); ok {
		return matcher.SameIdentity(a, b)
	}
	return a.Key != "" && a.Key == b.Key
}

func (s *Service) sameExternalItem(st *State, it Item) bool {
	idx := st.Index(it.ID)
	if idx < 0 || st.Items[idx].Rev != it.Rev || st.Items[idx].Kind != it.Kind || st.Items[idx].External == nil || it.External == nil {
		return false
	}
	prov, _ := s.provider(it.Kind)
	return sameExternalCredential(prov, *st.Items[idx].External, *it.External)
}

func (s *Service) beginExternalIntent(p *ExternalIntent, requireDue bool) error {
	p.Token, p.At = rand.Text(), s.now()
	return s.Store.UpdateGraveyard(func(st *State) error {
		if externalIntent(st, externalIntentID(*p)) != nil {
			return errors.New("container operation pending; run obit reap")
		}
		if pendingAuditCount(st) > maxPendingAudit-2 {
			return errAuditBacklog
		}
		if p.Item != nil {
			if !s.sameExternalItem(st, *p.Item) || (requireDue && !st.Items[st.Index(externalIntentID(*p))].Due(s.now())) {
				return ErrUnsafe
			}
		} else if err := s.checkExternalBurial(st, *p.Burial); err != nil {
			return err
		}
		if p.Operation == "rm" && s.requireElapsedRetention(p.Burial.Kind) && p.Burial.PurgeAt.After(s.now()) {
			return errors.New("container retention has not elapsed")
		}
		st.ExternalIntents = append(st.ExternalIntents, *p)
		return nil
	})
}

func (s *Service) updateExternalIntent(p *ExternalIntent, change func(*ExternalIntent)) error {
	next := *p
	change(&next)
	err := s.Store.UpdateGraveyard(func(st *State) error {
		if err := checkExternalIntent(st, *p); err != nil {
			return err
		}
		*externalIntent(st, externalIntentID(*p)) = next
		return nil
	})
	if err == nil {
		*p = next
	}
	return err
}

func (s *Service) externalActionError(p *ExternalIntent, err error) error {
	if !errors.Is(err, extres.ErrAmbiguousAction) {
		return nil
	}
	next := *p
	next.Diagnostic = err.Error()
	auditErr := s.Store.UpdateGraveyard(func(st *State) error {
		if err := checkExternalIntent(st, *p); err != nil {
			return err
		}
		*externalIntent(st, externalIntentID(*p)) = next
		display := p.Kind
		if cred := externalIntentCredential(*p); cred != nil && cred.Display != "" {
			display = cred.Display
		}
		queueAudit(st, Event{Time: s.now(), Action: "container-ambiguous", ID: externalIntentID(*p), Path: display, Detail: next.Diagnostic})
		return nil
	})
	if auditErr == nil {
		*p = next
	}
	return auditErr
}

func (s *Service) verifyExternal(p ExternalIntent) (extres.Observation, error) {
	prov, ok := s.provider(p.Kind)
	if !ok {
		return extres.Observation{Verdict: extres.VerdictUnavailable}, extres.ErrUnavailable
	}
	cred := externalIntentCredential(p)
	if cred == nil || !ledger.ValidExternalCredential(p.Kind, *cred) {
		return extres.Observation{Verdict: extres.VerdictIdentity}, extres.ErrIdentity
	}
	obs, err := prov.Verify(s.Store.Context(), *cred)
	if err != nil {
		return obs, err
	}
	switch obs.Verdict {
	case extres.VerdictNotFound:
		return obs, extres.ErrNotFound
	case extres.VerdictIdentity:
		return obs, extres.ErrIdentity
	case extres.VerdictUnavailable:
		return obs, extres.ErrUnavailable
	case extres.VerdictBusy:
		if obs.Detail != "" {
			return obs, errors.New(obs.Detail)
		}
		return obs, ErrUnsafe
	}
	return obs, nil
}
