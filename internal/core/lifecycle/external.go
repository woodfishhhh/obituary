package lifecycle

import (
	"errors"
	"fmt"
	"time"

	"github.com/woodfishhhh/obituary/internal/core/extres"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
)

// AddExternal resolves ref through the registered extres.Provider for kind and
// registers the resulting immutable credential without holding store.lock during
// inspection.
func (s *Service) AddExternal(kind, ref string, opt AddOptions) (Item, error) {
	if kind == KindContainer {
		return s.AddContainer(ref, opt)
	}
	prov, ok := s.provider(kind)
	if !ok {
		return Item{}, extres.ErrUnavailable
	}
	cred, err := prov.Inspect(s.Store.Context(), ref)
	if err != nil {
		return Item{}, err
	}
	return s.registerExternal(prov, cred, opt)
}

func (s *Service) registerExternal(prov extres.Provider, cred extres.Credential, opt AddOptions) (item Item, err error) {
	if err := validateRegistrationCredential(prov, cred, opt, s.now()); err != nil {
		return item, err
	}
	s, notify := s.trackChanges()
	defer notify()
	s, flush := s.auditBatch(false)
	defer func() { err = errors.Join(err, flush()) }()
	err = s.Store.UpdateGraveyard(func(st *State) error {
		return s.commitExternalRegistration(st, prov, cred, opt, &item)
	})
	return item, err
}

func validateRegistrationCredential(prov extres.Provider, cred extres.Credential, opt AddOptions, now time.Time) error {
	if prov == nil {
		return extres.ErrUnavailable
	}
	if !ledger.ValidExternalCredential(prov.Kind(), cred) {
		return extres.ErrIdentity
	}
	if err := prov.Validate(cred); err != nil {
		return err
	}
	for field, value := range map[string]string{"note": opt.Note, "session": opt.Session, "source": opt.Source} {
		if err := ValidateMetadata(field, value); err != nil {
			return err
		}
	}
	if !opt.ExpiresAt.After(now) || opt.ExpiresAt.After(now.Add(MaxLifespan)) {
		return errors.New("container lifespan must be positive and within the maximum lifespan")
	}
	return nil
}

func (s *Service) commitExternalRegistration(st *State, prov extres.Provider, cred extres.Credential, opt AddOptions, out *Item) error {
	if err := requireAuditSpace(st); err != nil {
		return err
	}
	for _, b := range st.Burials {
		if b.Kind == cred.Kind && b.External != nil && sameExternalCredential(prov, *b.External, cred) {
			return fmt.Errorf("container is buried as #%d; obit resurrect %d", b.ID, b.ID)
		}
	}
	idx := externalItemIndex(st.Items, cred.Kind, cred.Key)
	if idx >= 0 && !sameExternalCredential(prov, *st.Items[idx].External, cred) {
		return extres.ErrIdentity
	}
	if idx >= 0 && opt.OnlyNew {
		*out = st.Items[idx]
		return nil
	}
	stored := cred
	item := Item{
		Kind: cred.Kind, External: &stored, ID: st.NextID, Rev: 1, Path: cred.Display,
		CreatedAt: s.now(), ExpiresAt: opt.ExpiresAt, Note: opt.Note, Source: opt.Source,
		Project: opt.Project, Session: opt.Session,
	}
	if item.Source == "" {
		item.Source = "cli"
	}
	if idx >= 0 {
		item.ID, item.Rev, item.CreatedAt = st.Items[idx].ID, st.Items[idx].Rev+1, st.Items[idx].CreatedAt
		st.Items[idx] = item
	} else {
		st.NextID++
		st.Items = append(st.Items, item)
		recordAutoReceipts(st, []Result{{Item: &item}}, opt, s.now())
	}
	*out = item
	queueAudit(st, Event{Time: s.now(), Action: "added", ID: item.ID, Path: item.Path, Detail: cred.Kind + " expires " + item.ExpiresAt.Format(time.RFC3339)})
	return nil
}

func externalItemIndex(items []Item, kind, key string) int {
	for i, it := range items {
		if it.Kind == kind && it.External != nil && it.External.Key == key {
			return i
		}
	}
	return -1
}

// sweepExternal settles non-Docker external items and filters them from state.Items
// before file sweep runs.
func (s *Service) sweepExternal(state *State, dryRun bool) ([]Outcome, error) {
	var rows []Outcome
	blocked := map[int64]bool{}
	if !dryRun {
		var err error
		rows, blocked, err = s.recoverExternalStops(state)
		if err != nil {
			return rows, err
		}
	}
	var files []Item
	for _, it := range state.Items {
		if it.IsFile() || it.Kind == KindContainer || it.Kind == KindDockerVolume {
			files = append(files, it)
			continue
		}
		if blocked[it.ID] || !it.Due(s.now()) {
			continue
		}
		out := s.stopExternal(it, dryRun, true, ReasonExpired)
		rows = append(rows, out)
		if out.err != nil {
			return rows, out.err
		}
		if !dryRun && out.Action == ActionRetry {
			if err := s.commitExternalRetry(out); err != nil {
				return rows, err
			}
		}
	}
	state.Items = files
	return rows, nil
}

// ApproveExternal re-verifies an external proposal candidate on its pinned provider
// before registering it.
func (s *Service) ApproveExternal(p Proposal, c Candidate, class string) ([]Result, bool, error) {
	result := Result{Ref: c.Path}
	prov, cred, err := s.verifyExternalCandidate(c)
	if err != nil {
		result.Error = err.Error()
		return []Result{result}, true, err
	}
	lifespan, err := ParseDuration(c.Lifespan)
	if err != nil {
		result.Error = err.Error()
		return []Result{result}, true, err
	}
	note := fmt.Sprintf("approved #%d", p.ID)
	if class != "" {
		note = fmt.Sprintf("auto-approved #%d (%s)", p.ID, class)
	}
	item, err := s.registerExternal(prov, cred, AddOptions{
		ExpiresAt: s.now().Add(lifespan), Source: "proposal", Project: p.Project,
		Session: NormalizeSession(p.Session), Note: note, OnlyNew: true, AutoClass: class,
	})
	if err != nil {
		result.Error = err.Error()
		return []Result{result}, true, err
	}
	result.Item = &item
	return []Result{result}, false, nil
}

func (s *Service) verifyExternalCandidate(c Candidate) (extres.Provider, extres.Credential, error) {
	prov, ok := s.provider(c.Kind)
	if !ok {
		return nil, extres.Credential{}, extres.ErrUnavailable
	}
	if c.External == nil || !ledger.ValidExternalCredential(c.Kind, *c.External) {
		return nil, extres.Credential{}, extres.ErrIdentity
	}
	if err := prov.Validate(*c.External); err != nil {
		return nil, extres.Credential{}, err
	}
	obs, err := prov.Verify(s.Store.Context(), *c.External)
	if err != nil {
		return nil, extres.Credential{}, err
	}
	switch obs.Verdict {
	case extres.VerdictPresent, extres.VerdictReclaimed:
	case extres.VerdictNotFound:
		return nil, extres.Credential{}, extres.ErrNotFound
	case extres.VerdictIdentity:
		return nil, extres.Credential{}, extres.ErrIdentity
	default:
		return nil, extres.Credential{}, extres.ErrUnavailable
	}
	if obs.Updated != nil && ledger.ValidExternalCredential(c.Kind, *obs.Updated) {
		return prov, *obs.Updated, nil
	}
	return prov, *c.External, nil
}
