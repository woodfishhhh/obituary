package auto

import (
	"errors"
	"path/filepath"
	"time"

	"github.com/woodfishhhh/obituary/internal/config"
	"github.com/woodfishhhh/obituary/internal/core/extres"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"github.com/woodfishhhh/obituary/internal/docker"
	"github.com/woodfishhhh/obituary/internal/i18n"
	"github.com/woodfishhhh/obituary/internal/pathutil"
	"github.com/woodfishhhh/obituary/internal/project"
)

// SnapshotSession records only time for sessions outside a Git project.
func (e *Engine) SnapshotSession(root, session string) error {
	root, err := pathutil.LongAbs(root)
	if err != nil {
		return err
	}
	path := e.snapshotPath(root, session)
	if _, err := e.readSnapshot(path); err == nil {
		return nil
	}
	return e.saveSnapshot(path, snapshot{Project: root, Session: session, At: e.now()})
}

// ContainerLeftovers preserves the existing entry point for container-session
// discovery while delegating to generic extres.Discoverer dispatch.
func (e *Engine) ContainerLeftovers(root, session string) ([]Notice, error) {
	return e.ExternalLeftovers(root, session)
}

// ExternalLeftovers runs only in the background finish process. Snapshot writes
// only its existing timestamp; hook entry points never enumerate external engines.
func (e *Engine) ExternalLeftovers(root, session string) ([]Notice, error) {
	if e.off() {
		return nil, nil
	}
	discoverers := e.discoverers()
	if len(discoverers) == 0 {
		return nil, nil
	}
	root, err := pathutil.LongAbs(root)
	if err != nil {
		return nil, err
	}
	snap, err := e.readSnapshot(e.snapshotPath(root, session))
	if err != nil || snap.At.IsZero() {
		return nil, nil
	}
	window := extres.SessionWindow{
		Project:     root,
		Session:     session,
		Started:     snap.At,
		Ended:       e.now(),
		ResolvePath: pathutil.LongAbs,
		FindProject: findProjectRoot,
	}
	state, err := e.Svc.Store.Read()
	if err != nil {
		return nil, err
	}
	groups, order := e.collectExternalCandidates(discoverers, window, state)
	return e.proposeExternalGroups(groups, order, session)
}

func (e *Engine) discoverers() []extres.Discoverer {
	var out []extres.Discoverer
	for _, kind := range e.Svc.ProviderKinds() {
		prov, ok := e.Svc.Provider(kind)
		if !ok {
			continue
		}
		if disc, ok := prov.(extres.Discoverer); ok {
			out = append(out, disc)
		}
	}
	return out
}

func (e *Engine) collectExternalCandidates(discoverers []extres.Discoverer, window extres.SessionWindow, state ledger.State) (map[string][]ledger.Candidate, []string) {
	groups := map[string][]ledger.Candidate{}
	var order []string
	ctx := e.Svc.Store.Context()
	for _, disc := range discoverers {
		found, err := disc.Discover(ctx, window)
		if err != nil {
			continue // optional external engine unavailable: quietly retry next finish
		}
		for _, cand := range found {
			owner, row, ok := e.externalCandidate(state, window, cand)
			if !ok {
				continue
			}
			if _, exists := groups[owner]; !exists {
				order = append(order, owner)
			}
			groups[owner] = append(groups[owner], row)
		}
	}
	return groups, order
}

func (e *Engine) externalCandidate(state ledger.State, window extres.SessionWindow, cand extres.Candidate) (string, ledger.Candidate, bool) {
	// D-0045: every external proposal candidate must carry explicit project ownership evidence.
	if !filepath.IsAbs(cand.Project) || cand.Reason == "" {
		return "", ledger.Candidate{}, false
	}
	if cand.Credential.Kind == ledger.KindContainer {
		return dockerCandidate(state, window, cand)
	}
	return e.genericExternalCandidate(state, window, cand)
}

func dockerCandidate(state ledger.State, window extres.SessionWindow, cand extres.Candidate) (string, ledger.Candidate, bool) {
	id, err := docker.DecodeContainerCredential(cand.Credential)
	if err != nil || !id.Valid() || knownContainer(state, id) {
		return "", ledger.Candidate{}, false
	}
	created := cand.CreatedAt
	if created.IsZero() {
		created = id.Created
	}
	if !withinExternalWindow(created, window) {
		return "", ledger.Candidate{}, false
	}
	owner, err := pathutil.LongAbs(cand.Project)
	if err != nil || owner == "" {
		return "", ledger.Candidate{}, false
	}
	lifespan := cand.Lifespan
	if lifespan == "" {
		lifespan = LeftoverLifespan
	}
	display := cand.Credential.Display
	if display == "" {
		display = id.Display()
	}
	return owner, ledger.Candidate{Kind: ledger.KindContainer, Container: &id, Path: display, Lifespan: lifespan, Reason: cand.Reason}, true
}

func (e *Engine) genericExternalCandidate(state ledger.State, window extres.SessionWindow, cand extres.Candidate) (string, ledger.Candidate, bool) {
	cred := cand.Credential
	if !ledger.ValidExternalCredential(cred.Kind, cred) {
		return "", ledger.Candidate{}, false
	}
	prov, ok := e.Svc.Provider(cred.Kind)
	if !ok || prov.Validate(cred) != nil || knownExternal(state, prov, cred) {
		return "", ledger.Candidate{}, false
	}
	if !withinExternalWindow(cand.CreatedAt, window) {
		return "", ledger.Candidate{}, false
	}
	owner, err := pathutil.LongAbs(cand.Project)
	if err != nil || owner == "" {
		return "", ledger.Candidate{}, false
	}
	lifespan := cand.Lifespan
	if lifespan == "" {
		lifespan = LeftoverLifespan
	}
	return owner, ledger.Candidate{Kind: cred.Kind, External: &cred, Path: cred.Display, Lifespan: lifespan, Reason: cand.Reason}, true
}

func withinExternalWindow(created time.Time, window extres.SessionWindow) bool {
	if created.IsZero() {
		return false
	}
	if !window.Started.IsZero() && created.Before(window.Started) {
		return false
	}
	if !window.Ended.IsZero() && created.After(window.Ended) {
		return false
	}
	return true
}

func (e *Engine) proposeExternalGroups(groups map[string][]ledger.Candidate, order []string, session string) ([]Notice, error) {
	var notices []Notice
	for _, owner := range order {
		notice, err := e.propose(ledger.ProposalContainer, owner, session, groups[owner], nil)
		if notice != nil {
			notice, err = e.settleNotice(*notice, err)
		}
		if err != nil {
			return notices, err
		}
		if notice != nil {
			notices = append(notices, *notice)
		}
	}
	return notices, nil
}

func knownContainer(state ledger.State, id docker.Identity) bool {
	for _, it := range state.Items {
		if it.Container != nil && it.Container.Same(id) {
			return true
		}
	}
	for _, b := range state.Burials {
		if b.Container != nil && b.Container.Same(id) {
			return true
		}
	}
	for _, p := range state.Proposals {
		for _, c := range p.Candidates {
			if c.Container != nil && c.Container.ID == id.ID {
				return true
			}
		}
	}
	return false
}

func findProjectRoot(path string) (string, bool, error) {
	p, found, err := project.Find(path)
	return p.Root, found, err
}

// Container metadata establishes ownership independently of the session cwd.
func projectContainer(row docker.Container) (string, string, error) {
	return docker.AttributeContainer(row, pathutil.LongAbs, findProjectRoot)
}

func knownExternal(state ledger.State, prov extres.Provider, cred extres.Credential) bool {
	same := func(other extres.Credential) bool {
		if other.Kind != cred.Kind {
			return false
		}
		if matcher, ok := prov.(extres.IdentityMatcher); ok {
			return matcher.SameIdentity(other, cred)
		}
		return other.Key == cred.Key
	}
	for _, it := range state.Items {
		if it.External != nil && same(*it.External) {
			return true
		}
	}
	for _, b := range state.Burials {
		if b.External != nil && same(*b.External) {
			return true
		}
	}
	for _, p := range state.Proposals {
		for _, c := range p.Candidates {
			if c.External != nil && c.Kind == cred.Kind && c.External.Key == cred.Key {
				return true
			}
		}
	}
	return false
}

func (e *Engine) approveExternal(p ledger.Proposal, c ledger.Candidate, class string) ([]lifecycle.Result, bool, error) {
	results, retry, err := e.Svc.ApproveExternal(p, c, class)
	if errors.Is(err, extres.ErrUnavailable) {
		var key i18n.Key
		switch c.Kind {
		case "podman-container":
			key = i18n.StartPodman
		case "nerdctl-container":
			key = i18n.StartNerdctl
		default:
			return results, retry, err
		}
		err = errors.New(config.UILanguage().Text(key))
		for i := range results {
			results[i].Error = err.Error()
		}
	}
	return results, retry, err
}

func (e *Engine) approveContainer(p ledger.Proposal, c ledger.Candidate, class string) ([]lifecycle.Result, bool, error) {
	results, retry, err := e.Svc.ApproveContainer(p, c, class)
	if errors.Is(err, docker.ErrUnavailable) {
		err = errors.New(config.UILanguage().Text(i18n.StartDocker))
		for i := range results {
			results[i].Error = err.Error()
		}
	}
	return results, retry, err
}
