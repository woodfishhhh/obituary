package lifecycle

import (
	"errors"
	"fmt"
	"os"
)

// Scan the private grave while graveyard.lock excludes recovery and purge. The manifest
// protects a moved directory until the inventory and current ledger agree.
func (s *Service) graveInventory(b Burial) (*lifespanSnapshot, error) {
	if !b.IsDir {
		return nil, nil
	}
	snap := &lifespanSnapshot{real: b.Grave}
	if err := s.scanInventory(snap, *b.Identity); err != nil {
		snap.close()
		return nil, err
	}
	if err := s.checkDeparted(b, snap.inventory); err != nil {
		snap.close()
		return nil, err
	}
	return snap, nil
}
func (s *Service) checkDeparted(b Burial, inside map[string]bool) error {
	for _, child := range b.Children {
		if child.Identity == nil {
			return ErrUnsafe
		}
		if child.Identity.SameVolume(*b.Identity) && inside[child.Identity.FileID] {
			continue
		}
		current, e := s.FS.Locate(*child.Identity)
		if errors.Is(e, ErrNotFound) {
			continue
		}
		if e != nil {
			return fmt.Errorf("locate departed #%d: %w", child.ID, e)
		}
		if isInside(current, b.Grave) {
			return fmt.Errorf("departed #%d still in grave", child.ID)
		}
	}
	return nil
}

func reconcileChildren(st *State, b *Burial, inside map[string]bool) error {
	if !b.IsDir {
		return nil
	}
	known := make(map[int64]bool, len(b.Children))
	var contained []int64
	for _, child := range b.Children {
		idx := st.Index(child.ID)
		if child.Identity == nil || st.BurialIndex(child.ID) >= 0 || st.ProposalIndex(child.ID) >= 0 || idx >= 0 && (st.Items[idx].Identity == nil || *st.Items[idx].Identity != *child.Identity) {
			return fmt.Errorf("contained #%d belongs to another object: %w", child.ID, ErrUnsafe)
		}
		known[child.ID] = true
		if child.Identity.SameVolume(*b.Identity) && inside[child.Identity.FileID] {
			contained = append(contained, child.ID)
		}
	}
	for _, it := range st.Items {
		if known[it.ID] || it.ID == b.ID || it.IsExternal() {
			continue
		}
		if it.Identity == nil || it.Identity.SameVolume(*b.Identity) && inside[it.Identity.FileID] {
			return fmt.Errorf("cannot confirm grave #%d with unaccounted active item #%d; retaining manifest", b.ID, it.ID)
		}
	}
	b.Contains = contained
	return nil
}

// checkErr identifies a local receipt requiring retry. A storage failure stops the batch.
func (s *Service) publishBurial(b *Burial) (checkErr, err error) {
	snap, checkErr := s.graveInventory(*b)
	if checkErr != nil {
		return checkErr, nil
	}
	defer snap.close()
	err = s.Store.UpdateGraveyard(func(st *State) error {
		inside, err := snap.verified(st, b.ID)
		if err == nil {
			err = s.entomb(st, b, inside)
		}
		checkErr = err
		return err
	})
	if checkErr != nil {
		return checkErr, nil
	}
	return
}

type recovery struct {
	burials    []Burial
	blocked    map[int64]bool
	roots      map[string]string
	details    map[int64]string
	outcomes   []Outcome
	locations  []resolvedGraveyardRoot
	state      *State
	stateStamp FileStamp
}

// Even rejected content can name parent/child records that need protection.
func (s *Service) manifestIDs(st State, p PendingGrave) []int64 {
	ids := []int64{p.id}
	b := p.Burial
	if b == nil {
		b = p.partial
	}
	if b != nil {
		ids = appendManifestBurialIDs(ids, st, b, p.id)
	}
	if p.root != "" {
		for _, it := range st.Items {
			if it.IsExternal() {
				continue
			}
			if samePath(s.graveyardRoot(it.Path), p.root) || it.Identity != nil && samePath(s.graveyardRoot(it.Identity.Volume), p.root) {
				ids = append(ids, it.ID)
			}
		}
		for _, b := range st.Burials {
			if b.IsExternal() {
				continue
			}
			if samePath(s.graveyardRoot(b.Path), p.root) {
				ids = append(ids, b.ID)
			}
		}
	}
	return ids
}

func appendManifestBurialIDs(ids []int64, st State, b *Burial, manifestID int64) []int64 {
	if b.ID > 0 && b.ID != manifestID {
		ids = append(ids, b.ID)
	}
	ids = append(ids, b.Contains...)
	for _, child := range b.Children {
		ids = append(ids, child.ID)
		if child.Identity != nil {
			if idx := st.FindIdentity(*child.Identity); idx >= 0 {
				ids = append(ids, st.Items[idx].ID)
			}
		}
	}
	return ids
}

// Caller owns sweep.lock. Serialize recovery with resurrection/purge, too.
// Ledger read/commit failures abort the batch. Inspection and metadata cleanup
// failures block only their receipt; audit warnings accompany confirmed results.
func (s *Service) recoverManifests(paths ...string) (recovery, error) {
	r := recovery{blocked: make(map[int64]bool), roots: make(map[string]string), details: make(map[int64]string)}
	var warnings error
	err := s.withGraveyardLock(func() error {
		var err error
		warnings, err = s.recoverManifestBatch(&r, paths)
		return err
	})
	if err != nil {
		return r, err
	}
	if err := s.sizeRecoveredBurials(r.burials); commitFailed(err) {
		return r, errors.Join(warnings, fmt.Errorf("burial confirmed; updating recovered burial sizes failed: %w", err))
	} else {
		warnings = errors.Join(warnings, err)
	}
	r.updateOutcomeSizes()
	return r, warnings
}

func (s *Service) recoverManifestBatch(r *recovery, paths []string) (warnings, fatal error) {
	stampBefore := s.Store.StateStamp()
	st, err := s.Store.Read()
	if commitFailed(err) {
		return nil, err
	}
	warnings = errors.Join(warnings, err)
	r.locations = s.resolveGraveyardRoots(st, paths...)
	pending, _ := s.scanGraveyardRoots(st, r.locations) // failures have per-root receipts
	if len(pending) == 0 && len(r.blocked) == 0 && stampBefore.Valid && s.Store.StateStamp() == stampBefore {
		r.state, r.stateStamp = &st, stampBefore
		return warnings, nil
	}
	for _, p := range pending {
		result, err := s.recoverManifest(p)
		if commitFailed(err) {
			return warnings, err
		}
		warnings = errors.Join(warnings, err)
		if result.burial != nil {
			r.burials = append(r.burials, *result.burial)
		}
		if result.outcome != nil {
			r.outcomes = append(r.outcomes, *result.outcome)
		}
		if result.warning != nil {
			warnings = errors.Join(warnings, s.warnRecovery(r, st, p, result.warning))
		}
	}
	retryWarnings, err := s.retryBlockedRecovery(r, st)
	return errors.Join(warnings, retryWarnings), err
}

// A single receipt's warning is local. The separate error is a ledger failure
// (abort) or an audit warning (keep the confirmed result and continue).
type manifestRecovery struct {
	burial  *Burial
	outcome *Outcome
	warning error
}

func (s *Service) recoverManifest(p PendingGrave) (manifestRecovery, error) {
	switch p.Status {
	case "resurrected", "restore-ready", "restore-committed", "restore-abandoned":
		return s.recoverRestoreManifest(p)
	case "recorded":
		return s.recoverRecordedManifest(p)
	case "empty":
		return manifestRecovery{warning: s.discardEmptyGrave(p.Manifest, *p.Burial)}, nil
	case "pending":
		return s.recoverPendingManifest(p)
	default:
		return manifestRecovery{warning: errors.New(p.Error)}, nil
	}
}

func (s *Service) recoverRestoreManifest(p PendingGrave) (manifestRecovery, error) {
	restored, err := s.recoverRestoreIntent(p)
	if commitFailed(err) {
		return manifestRecovery{}, err
	}
	result := manifestRecovery{warning: restored.Warning}
	if restored.Committed {
		result.outcome = &Outcome{Item: Item{ID: p.Burial.ID}, Action: ActionResurrected,
			Path: restored.Path, Burial: p.Burial, Detail: errorText(restored.Warning)}
	}
	return result, err
}

func (s *Service) recoverRecordedManifest(p PendingGrave) (manifestRecovery, error) {
	confirmed, checkErr, err := s.confirmRecordedBurial(*p.Burial)
	if checkErr != nil {
		return manifestRecovery{warning: checkErr}, nil
	}
	if commitFailed(err) {
		return manifestRecovery{}, err
	}
	result := recoveredManifestBurial(confirmed, "confirmed from "+p.Manifest)
	// At least once: failed audit/metadata cleanup retains the evidence,
	// so a later confirmation may repeat the same numbered event.
	if err != nil {
		return result, err
	}
	result.warning = os.Remove(p.Manifest)
	return result, nil
}

func (s *Service) recoverPendingManifest(p PendingGrave) (manifestRecovery, error) {
	b := *p.Burial
	checkErr, err := s.publishBurial(&b)
	if checkErr != nil {
		return manifestRecovery{warning: checkErr}, nil
	}
	if commitFailed(err) {
		return manifestRecovery{}, err
	}
	result := recoveredManifestBurial(b, "recovered from "+p.Manifest)
	result.warning = os.Remove(p.Manifest)
	return result, err
}

func recoveredManifestBurial(b Burial, detail string) manifestRecovery {
	return manifestRecovery{burial: &b, outcome: &Outcome{
		Item:   Item{ID: b.ID, Path: b.Path, Identity: b.Identity},
		Action: ActionBuried, Path: b.Path, Grave: b.Grave, GraveID: b.GraveID,
		Burial: &b, Detail: detail,
	}}
}

func (r *recovery) block(id int64, path string, err error) {
	r.blocked[id] = true
	r.details[id] = err.Error()
	r.outcomes = append(r.outcomes, Outcome{Item: Item{ID: id}, Action: ActionBlocked, Path: path, Detail: err.Error()})
}

func (s *Service) blockRecoveryRoot(r *recovery, st State, root string, err error) {
	r.roots[ProjectKey(root)] = err.Error()
	before := len(r.outcomes)
	for _, it := range st.Items {
		if !it.IsExternal() && (samePath(s.graveyardRoot(it.Path), root) || it.Identity != nil && samePath(s.graveyardRoot(it.Identity.Volume), root)) {
			r.block(it.ID, it.Path, err)
		}
	}
	for _, b := range st.Burials {
		if !b.IsExternal() && samePath(s.graveyardRoot(b.Path), root) {
			r.block(b.ID, b.Grave, err)
		}
	}
	if len(r.outcomes) == before {
		r.block(0, root, err)
	}
}

func (s *Service) warnRecovery(r *recovery, st State, p PendingGrave, err error) error {
	if p.root != "" {
		s.blockRecoveryRoot(r, st, p.root, err)
	} else {
		r.block(p.id, p.Manifest, err)
	}
	ids := s.manifestIDs(st, p)
	for _, id := range ids {
		r.blocked[id] = true
		r.details[id] = err.Error()
	}
	for _, id := range ids {
		idx := st.BurialIndex(id)
		if idx < 0 {
			continue
		}
		b := st.Burials[idx]
		if b.NextPurgeAttempt.After(s.now()) && b.LastPurgeError == err.Error() {
			return nil
		}
	}
	return s.Store.Record(Event{Time: s.now(), Action: "recovery warning", ID: p.id, Path: p.Manifest, Detail: err.Error()})
}

// Retry commits preserve audit warnings; any purge-backoff error aborts just as
// a failed item commit does. Neither failure is converted into a local warning.
func (s *Service) retryBlockedRecovery(r *recovery, st State) (warnings, fatal error) {
	for _, it := range st.Items {
		if !r.blocked[it.ID] || !it.Due(s.now()) {
			continue
		}
		err := s.commit(Outcome{Item: it, Path: it.Path, Action: ActionRetry, Detail: r.details[it.ID]})
		if commitFailed(err) {
			return warnings, err
		}
		warnings = errors.Join(warnings, err)
	}
	var retries []purgeRetry
	for _, b := range st.Burials {
		if !r.blocked[b.ID] || b.PurgeAt.After(s.now()) || b.NextPurgeAttempt.After(s.now()) {
			continue
		}
		retries = append(retries, purgeRetry{id: b.ID, detail: r.details[b.ID]})
	}
	if _, err := s.retryPurges(retries); err != nil {
		return warnings, err
	}
	return warnings, nil
}

func (r *recovery) updateOutcomeSizes() {
	for i := range r.outcomes {
		if r.outcomes[i].Action != ActionBuried {
			continue
		}
		for _, b := range r.burials {
			if b.ID == r.outcomes[i].Item.ID {
				r.outcomes[i].Size, r.outcomes[i].Burial = b.Size, &b
				break
			}
		}
	}
}

func (snap *lifespanSnapshot) verified(st *State, id int64) (map[string]bool, error) {
	if snap == nil {
		return nil, nil
	}
	active := false
	for _, it := range st.Items {
		if it.ID != id && it.IsFile() {
			active = true
			break
		}
	}
	return snap.inventory, snap.check(active)
}
