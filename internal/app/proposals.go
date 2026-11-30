package app

import (
	"context"

	"github.com/woodfishhhh/obituary/internal/core/extres"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"github.com/woodfishhhh/obituary/internal/docker"
	"github.com/woodfishhhh/obituary/internal/nerdctl"
	"github.com/woodfishhhh/obituary/internal/podman"
)

// ProposalView adds live availability without persisting it in the ledger.
type ProposalView struct {
	ledger.Proposal
	Blocked string `json:"blocked,omitempty"`
}

type availabilityKey struct {
	kind   string
	target docker.Target
	scope  string
}

func ProposalViews(svc *lifecycle.Service, proposals []ledger.Proposal) []ProposalView {
	views := make([]ProposalView, 0, len(proposals))
	checked := map[availabilityKey]string{}
	for _, p := range lifecycle.ExistingProposals(proposals) {
		view := ProposalView{Proposal: p}
		for _, c := range p.Candidates {
			if !c.IsExternal() {
				continue
			}
			if blocked := proposalCandidateBlocked(svc, c, checked); blocked != "" {
				view.Blocked = blocked
			}
		}
		views = append(views, view)
	}
	return views
}

func proposalCandidateBlocked(svc *lifecycle.Service, c ledger.Candidate, checked map[availabilityKey]string) string {
	key, ctx := candidateAvailabilityContext(svc, c)
	if blocked, ok := checked[key]; ok {
		return blocked
	}
	doc := proposalDoctor(svc, c.Kind)
	var blocked string
	if doc != nil {
		blocked, _ = doc.Available(ctx)
	}
	checked[key] = blocked
	return blocked
}

func candidateAvailabilityContext(svc *lifecycle.Service, c ledger.Candidate) (availabilityKey, context.Context) {
	ctx := context.Background()
	if svc != nil {
		ctx = svc.Store.Context()
	}
	key := availabilityKey{kind: c.Kind}
	if c.Container != nil && c.Container.Target != nil {
		key.target = *c.Container.Target
		ctx = docker.WithTarget(ctx, c.Container.Target)
	} else if c.Volume != nil {
		key.target = c.Volume.Target
		ctx = docker.WithTarget(ctx, &c.Volume.Target)
	} else if c.External != nil {
		ctx = extres.WithCredential(ctx, *c.External)
		if svc != nil {
			if prov, ok := svc.Provider(c.Kind); ok {
				if scoper, ok := prov.(extres.AvailabilityScoper); ok {
					key.scope = scoper.AvailabilityScope(*c.External)
				}
			}
		}
	}
	return key, ctx
}

func proposalDoctor(svc *lifecycle.Service, kind string) extres.Doctor {
	if svc != nil {
		if prov, ok := svc.Provider(kind); ok {
			if doc, ok := prov.(extres.Doctor); ok {
				return doc
			}
			return nil
		}
	}
	switch kind {
	case docker.KindContainer:
		return docker.NewContainerProvider(nil)
	case docker.KindDockerVolume:
		return docker.NewVolumeProvider(nil)
	case podman.KindContainer:
		return podman.NewContainerProvider(nil)
	case nerdctl.KindContainer:
		return nerdctl.NewContainerProvider(nil)
	}
	return nil
}
