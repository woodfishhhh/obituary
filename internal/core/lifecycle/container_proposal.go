package lifecycle

import (
	"fmt"

	"github.com/woodfishhhh/obituary/internal/core/extres"
	"github.com/woodfishhhh/obituary/internal/docker"
)

func candidateKey(c Candidate) string {
	if c.Kind == KindContainer && c.Container != nil {
		return c.Container.Key()
	}
	if c.IsExternal() && c.External != nil {
		return c.External.Key
	}
	return ProjectKey(c.Path)
}

func sameCandidate(a, b Candidate) bool {
	if a.IsExternal() || b.IsExternal() {
		return a.Kind == b.Kind && candidateKey(a) == candidateKey(b)
	}
	return samePath(a.Path, b.Path)
}

// Called under the ledger lock so overlapping sessions cannot both propose an ID.
func pendingContainer(st *State, c Candidate) bool {
	if c.Kind == KindContainer && c.Container != nil {
		for _, p := range st.Proposals {
			for _, have := range p.Candidates {
				if have.Container != nil && have.Container.ID == c.Container.ID {
					return true
				}
			}
		}
		return false
	}
	if !c.IsExternal() || c.External == nil {
		return false
	}
	for _, p := range st.Proposals {
		for _, have := range p.Candidates {
			if have.Kind == c.Kind && have.External != nil && have.External.Key == c.External.Key {
				return true
			}
		}
	}
	return false
}

// ApproveContainer re-inspects the immutable identity saved in the proposal.
// A non-empty class marks a registration Obituary made without asking.
func (s *Service) ApproveContainer(p Proposal, c Candidate, class string) ([]Result, bool, error) {
	result := Result{Ref: c.Path}
	gotID, err := s.verifyContainerCandidate(c)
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
	item, err := s.registerContainer(gotID, AddOptions{ExpiresAt: s.now().Add(lifespan), Source: "proposal", Project: p.Project, Session: NormalizeSession(p.Session), Note: note, OnlyNew: true, AutoClass: class})
	if err != nil {
		result.Error = err.Error()
		return []Result{result}, true, err
	}
	result.Item = &item
	return []Result{result}, false, nil
}

func (s *Service) verifyContainerCandidate(c Candidate) (docker.Identity, error) {
	prov, ok := s.provider(KindContainer)
	if !ok {
		return docker.Identity{}, docker.ErrUnavailable
	}
	if err := containerIdentity(c.Kind, c.Container); err != nil {
		return docker.Identity{}, err
	}
	cred := docker.EncodeContainerCredential(*c.Container)
	if err := prov.Validate(cred); err != nil {
		return docker.Identity{}, err
	}
	obs, err := prov.Verify(s.Store.Context(), cred)
	if err != nil {
		return docker.Identity{}, err
	}
	switch obs.Verdict {
	case extres.VerdictPresent, extres.VerdictReclaimed:
	case extres.VerdictNotFound:
		return docker.Identity{}, docker.ErrNotFound
	case extres.VerdictIdentity:
		return docker.Identity{}, docker.ErrIdentity
	case extres.VerdictUnavailable:
		return docker.Identity{}, docker.ErrUnavailable
	default:
		return docker.Identity{}, docker.ErrUnavailable
	}
	if obs.Updated != nil {
		if decoded, decErr := docker.DecodeContainerCredential(*obs.Updated); decErr == nil {
			return decoded, nil
		}
	}
	return *c.Container, nil
}
