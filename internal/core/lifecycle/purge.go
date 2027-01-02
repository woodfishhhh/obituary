package lifecycle

import (
	"context"
	"crypto/rand"
	"errors"
)

func (s *Service) newPurgeIntent(basis string) *PurgeIntent {
	return &PurgeIntent{VerifiedAt: s.now(), Basis: basis, Stage: ".obit-purge-" + rand.Text()}
}

func (s *Service) beginPurge(b *Burial, basis string) error {
	intent := b.PurgeIntent
	if intent == nil {
		intent = s.newPurgeIntent(basis)
	}
	// A visible intent may come from an unconfirmed replacement; confirm it
	// under the ledger lock before authorizing another permanent deletion.
	if err := s.Store.Confirm(func(st *State) error {
		idx := st.BurialIndex(b.ID)
		if idx < 0 || !sameBurial(st.Burials[idx], *b) {
			return ErrUnsafe
		}
		if b.PurgeIntent == nil {
			if err := requireAuditSpace(st); err != nil {
				return err
			}
		}
		st.Burials[idx].PurgeIntent = intent
		return nil
	}); err != nil {
		return err
	}
	b.PurgeIntent = intent
	if s.beforePurgeDelete != nil {
		s.beforePurgeDelete()
	}
	return nil
}

// Purge deletes, for good, burials whose retention has passed (all of them
// with all). This is the only permanent deletion in Obituary, and it only
// ever removes a grave directory that verifyGrave vouches for.
func (s *Service) Purge(all, dryRun bool) ([]GraveResult, error) {
	return s.purge(all, dryRun, false)
}

// PurgeRefs acts only on explicitly selected records, including an unresolved
// resurrection that the user has chosen to abandon.
func (s *Service) PurgeRefs(refs []string, dryRun bool) ([]GraveResult, error) {
	return s.purgeSelected(false, dryRun, false, refs)
}

func (s *Service) purge(all, dryRun, background bool) ([]GraveResult, error) {
	return s.purgeSelected(all, dryRun, background, nil)
}

func (s *Service) purgeSelected(all, dryRun, background bool, refs []string) (results []GraveResult, finalErr error) {
	// Purge must finish its ledger commit after permanent deletion; neither
	// the explicit nor background entry point accepts request cancellation.
	s = s.WithContext(context.WithoutCancel(s.Store.Context()))
	s, flushAudit := s.auditBatch(dryRun)
	defer func() { finalErr = errors.Join(finalErr, flushAudit()) }()
	run := purgeRun{all: all, dryRun: dryRun, background: background, refs: refs}
	err := s.withGraveyardLock(func() error { return s.purgeLocked(&run) })
	return run.receipts(err), errors.Join(err, run.auditErr)
}

func purgeBasis(all, selected bool) string {
	if selected {
		return "explicit selection"
	}
	if all {
		return "explicit all"
	}
	return "retention elapsed"
}

type purgeRetry struct {
	id      int64
	detail  string
	blocked bool
}

func (s *Service) retryPurge(b *Burial, detail string) error {
	updated, err := s.retryPurges([]purgeRetry{{id: b.ID, detail: detail}})
	if err == nil {
		if cur, ok := updated[b.ID]; ok {
			*b = cur
		}
	}
	return err
}

func (s *Service) retryPurges(pending []purgeRetry) (map[int64]Burial, error) {
	if len(pending) == 0 {
		return nil, nil
	}
	updated := make(map[int64]Burial, len(pending))
	now := s.now()
	err := s.Store.UpdateGraveyard(func(st *State) error {
		indexByID := make(map[int64]int, len(st.Burials))
		for i := range st.Burials {
			indexByID[st.Burials[i].ID] = i
		}
		for _, item := range pending {
			idx, ok := indexByID[item.id]
			if !ok {
				continue
			}
			current := &st.Burials[idx]
			if !current.NextPurgeAttempt.After(now) || current.LastPurgeError != item.detail {
				current.PurgeAttempts++
				current.NextPurgeAttempt = now.Add(backoff(current.PurgeAttempts))
				current.LastPurgeError = item.detail
			}
			updated[item.id] = *current
		}
		return nil
	})
	return updated, err
}
