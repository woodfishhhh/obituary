package lifecycle

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/woodfishhhh/obituary/internal/core/ledger"
)

const ProposalWatchBurial = ledger.ProposalWatchBurial

const ActionProposed = ledger.ActionProposed

type WatchBurialReview = ledger.WatchBurialReview

type WatchBurialEntry = ledger.WatchBurialEntry

var isPOSIXWatchFile = posixWatchFile

func buildWatchBurialProposal(watchID int64, project, policyPath string, entries []ledger.WatchBurialEntry, candidateSeq uint64) Proposal {
	return buildWatchBurialProposalEntries(entries, policyPath, func() Proposal {
		return Proposal{Kind: ProposalWatchBurial, WatchID: watchID, Project: project}
	}, candidateSeq)
}

func buildWatchBurialProposalEntries(entries []ledger.WatchBurialEntry, policyPath string, base func() Proposal, candidateSeq uint64) Proposal {
	if len(entries) == 0 {
		return base()
	}
	entries = slices.Clone(entries)
	slices.SortStableFunc(entries, func(a, b ledger.WatchBurialEntry) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.ItemID, b.ItemID))
	})
	p := base()
	seq := max(uint64(1), candidateSeq)
	if len(entries) == 1 {
		seq = max(seq, uint64(entries[0].ItemRev))
	}
	p.CandidateSeq = seq
	p.Candidates = make([]Candidate, len(entries))
	for i, e := range entries {
		p.Candidates[i] = Candidate{Rev: seq, Path: e.Path, Lifespan: "expired", Size: e.Size, Rule: formatWatchBurialEntryRule(e)}
	}
	if len(entries) == 1 {
		e := entries[0]
		p.WatchBurial = &WatchBurialReview{ItemID: e.ItemID, ItemRev: e.ItemRev, Identity: e.Identity,
			EmptyDir: e.EmptyDir, Files: e.Files, Kept: e.Kept, IgnoredExtFiles: e.IgnoredExtFiles}
		return p
	}
	p.WatchBurial = &WatchBurialReview{PolicyPath: policyPath, Entries: entries}
	for _, e := range entries {
		p.WatchBurial.Files += e.Files
		p.WatchBurial.IgnoredExtFiles += e.IgnoredExtFiles
	}
	return p
}

// prepareWatchBurialProposal inspects one expired watch item outside store.lock
// without acquiring store.lock or mutating the ledger.
func (s *Service) prepareWatchBurialProposal(item Item, roots []resolvedGraveyardRoot, st *State) (ledger.WatchBurialEntry, Outcome, bool) {
	out, moved := s.settlementTarget(item, ReasonExpired)
	if out.Action != "" || out.err != nil {
		return ledger.WatchBurialEntry{}, out, false
	}
	if s.insideGraveyard(roots, out.Path) {
		out.Action, out.Detail = ActionRetry, "recovery warning: tracked object is in the graveyard without a verified manifest; see obit doctor"
		out.err = s.Store.Record(Event{Time: s.now(), Action: "recovery warning", ID: out.Item.ID, Path: out.Path, Detail: out.Detail})
		return ledger.WatchBurialEntry{}, out, false
	}
	if moved {
		out.Detail = "moved from " + out.Item.Path
	}
	e, err := s.watchBurialEntry(st, out)
	if err != nil {
		if isEmptyDirWatchItem(out.Item) && isRepopulatedEmptyDirError(err) {
			out.Action, out.Detail = ActionCanceled, WatchEmptyDirRepopulatedReason
			return ledger.WatchBurialEntry{}, out, false
		}
		return ledger.WatchBurialEntry{}, failedMove(out, err), false
	}
	out.Action, out.Detail = ActionProposed, formatWatchBurialEntryRule(e)
	return e, out, true
}

func formatWatchBurialEntryRule(e ledger.WatchBurialEntry) string {
	if e.EmptyDir {
		return "空文件夹已到期，批准后下葬；不包含业务文件"
	}
	return formatWatchBurialRule(&WatchBurialReview{Files: e.Files, Kept: e.Kept, IgnoredExtFiles: e.IgnoredExtFiles})
}

func needsWatchBurialProposal(it Item, watchFiles bool) bool {
	return it.Source == "watch" && (it.IsDir || posixWatchFile(it) && watchFiles)
}

func (s *Service) watchBurialEntry(st *State, out Outcome) (ledger.WatchBurialEntry, error) {
	it := out.Item
	emptyDir := isEmptyDirWatchItem(it)
	e := ledger.WatchBurialEntry{ItemID: it.ID, ItemRev: it.Rev, Identity: *it.Identity, Path: out.Path, IsDir: it.IsDir, EmptyDir: emptyDir}
	if err := s.checkWatchScope(st, it, out.Path, ReasonExpired); err != nil {
		return e, err
	}
	if emptyDir {
		// INV-17: checkWatchScope already ran O(1) checkCleanableEmptyDir; skip WalkDir.
		return e, nil
	}
	ignoreExts := watchByID(st, it.WatchID).IgnoreExts
	err := filepath.WalkDir(out.Path, func(current string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := s.Store.Context().Err(); err != nil {
			return err
		}
		id, err := s.FS.Identify(current)
		if err != nil {
			return err
		}
		if watchExempt(st, it.WatchID, id) || automaticallyKept(st, id) {
			e.Kept = append(e.Kept, current)
		}
		if !entry.IsDir() {
			info, err := entry.Info()
			if err != nil {
				return err
			}
			e.Files++
			e.Size += info.Size()
			if len(ignoreExts) > 0 && ledger.WatchMatchesIgnoreExt(entry.Name(), ignoreExts) {
				e.IgnoredExtFiles++
			}
		}
		return nil
	})
	return e, err
}

func (s *Service) proposeWatchBurialBatch(watchID int64, entries []ledger.WatchBurialEntry) error {
	if len(entries) == 0 {
		return nil
	}
	return s.Store.UpdateHot(func(st *State) error {
		valid := entries[:0]
		for _, e := range entries {
			i := st.Index(e.ItemID)
			if i < 0 || st.Items[i].Rev != e.ItemRev || st.Items[i].Identity == nil || *st.Items[i].Identity != e.Identity {
				continue
			}
			it := st.Items[i]
			if err := s.checkWatchScope(st, it, e.Path, ReasonExpired); err != nil {
				continue
			}
			valid = append(valid, e)
		}
		if len(valid) == 0 {
			return nil
		}
		s.mergeWatchBurialEntries(st, watchID, valid)
		return nil
	})
}

func (s *Service) proposeWatchBurial(out Outcome, dryRun bool) Outcome {
	st, err := s.Store.Read()
	if err != nil {
		return ledgerOutcome(out, err)
	}
	if err := s.checkWatchScope(&st, out.Item, out.Path, ReasonExpired); err != nil {
		if isEmptyDirWatchItem(out.Item) && isRepopulatedEmptyDirError(err) {
			out.Action, out.Detail = ActionCanceled, WatchEmptyDirRepopulatedReason
			if !dryRun {
				return ledgerOutcome(out, s.withdrawRepopulatedEmptyDirItem(out.Item, out.Path))
			}
			return out
		}
		return failedMove(out, err)
	}
	e, err := s.watchBurialEntry(&st, out)
	if err != nil {
		return failedMove(out, err)
	}
	p := buildWatchBurialProposal(out.Item.WatchID, out.Item.Project, watchByID(&st, out.Item.WatchID).Path, []ledger.WatchBurialEntry{e}, uint64(out.Item.Rev))
	out.Action, out.Detail = ActionProposed, p.Candidates[0].Rule
	if dryRun {
		return out
	}
	err = s.Store.UpdateHot(func(st *State) error {
		if _, err := s.burialRevision(st, out.Item, ReasonExpired); err != nil {
			return err
		}
		if err := s.checkWatchScope(st, out.Item, out.Path, ReasonExpired); err != nil {
			return err
		}
		s.mergeWatchBurialEntries(st, out.Item.WatchID, []ledger.WatchBurialEntry{e})
		return nil
	})
	return ledgerOutcome(out, err)
}

// Caller holds store.lock. New entries join the same policy card without ever
// evicting reviewed entries beyond the display cap.
func (s *Service) mergeWatchBurialEntries(st *State, watchID int64, entries []ledger.WatchBurialEntry) {
	idx := slices.IndexFunc(st.Proposals, func(p Proposal) bool {
		return p.Kind == ProposalWatchBurial && p.WatchID == watchID && p.WatchBurial != nil
	})
	policyPath := watchByID(st, watchID).Path
	var existing []ledger.WatchBurialEntry
	if idx >= 0 {
		old := st.Proposals[idx]
		if old.WatchBurial.PolicyPath != "" {
			policyPath = old.WatchBurial.PolicyPath
		}
		existing = old.WatchBurial.NormalizedEntries(old)
		entries = append(slices.Clone(existing), entries...)
	}
	deduped := dedupeWatchBurialEntries(entries)
	if idx >= 0 && sameWatchBurialEntrySlice(existing, deduped) {
		return
	}
	seq := uint64(0)
	if idx >= 0 {
		seq = st.Proposals[idx].CandidateSeq + 1
	}
	project := projectForWatchEntries(st, watchID)
	merged := buildWatchBurialProposal(watchID, project, policyPath, deduped, seq)
	if idx < 0 {
		merged.ID, merged.CreatedAt = st.NextID, s.now()
		st.NextID++
		st.Proposals = append(st.Proposals, merged)
		return
	}
	old := st.Proposals[idx]
	merged.ID, merged.CreatedAt, merged.Notified = old.ID, old.CreatedAt, old.Notified
	st.Proposals[idx] = merged
}

func sameWatchBurialEntrySlice(a, b []ledger.WatchBurialEntry) bool {
	if len(a) != len(b) {
		return false
	}
	sa := slices.Clone(a)
	sb := slices.Clone(b)
	cmpEntry := func(x, y ledger.WatchBurialEntry) int {
		return cmp.Or(cmp.Compare(x.Path, y.Path), cmp.Compare(x.ItemID, y.ItemID))
	}
	slices.SortStableFunc(sa, cmpEntry)
	slices.SortStableFunc(sb, cmpEntry)
	for i := range sa {
		if !sameWatchBurialEntry(sa[i], sb[i]) {
			return false
		}
	}
	return true
}

func projectForWatchEntries(st *State, watchID int64) string {
	for _, it := range st.Items {
		if it.WatchID == watchID {
			return it.Project
		}
	}
	return ""
}

func dedupeWatchBurialEntries(entries []ledger.WatchBurialEntry) []ledger.WatchBurialEntry {
	out := make([]ledger.WatchBurialEntry, 0, min(len(entries), ledger.MaxWatchBurialProposalEntries))
	indexByID := make(map[int64]int, len(entries))
	for _, e := range entries {
		if pos, ok := indexByID[e.ItemID]; ok {
			out[pos] = e
			continue
		}
		if len(out) < ledger.MaxWatchBurialProposalEntries {
			indexByID[e.ItemID] = len(out)
			out = append(out, e)
		}
	}
	return out
}

func formatWatchBurialRule(r *WatchBurialReview) string {
	rule := fmt.Sprintf("已到期，批准后下葬；%d 个文件；饶过或复活过的对象：无", r.Files)
	if len(r.Kept) > 0 {
		rule = fmt.Sprintf("已到期，批准后下葬；%d 个文件；包含饶过或复活过的对象：%s", r.Files, strings.Join(r.Kept, "、"))
	}
	if r.IgnoredExtFiles > 0 {
		rule += fmt.Sprintf("；目录内含 %d 个命中保护扩展名的文件（扩展名白名单仅匹配顶层条目）", r.IgnoredExtFiles)
	}
	return rule
}

func automaticallyKept(st *State, id Identity) bool {
	for _, e := range st.AutoExemptions {
		if sameWatchIdentity(e.Identity, id) {
			return true
		}
	}
	return false
}

// Caller holds the existing proposal decision lock. Reuse the explicit burial
// transaction, adding watch scope/Git and post-move verification to that path.
func (s *Service) ApproveWatchBurial(p Proposal) (Outcome, error) {
	s, notify := s.trackChanges()
	defer notify()
	st, err := s.Store.Read()
	if err != nil {
		return Outcome{}, err
	}
	it, err := watchBurialItem(&st, p)
	if err != nil {
		return Outcome{}, err
	}
	tx := *s
	tx.approvedWatch, tx.Mode = &p, ModeGraveyard
	roots := tx.resolveGraveyardRoots(st, it.Path)
	out := tx.settle(it, false, ReasonBury, roots)
	if isEmptyDirWatchItem(it) && out.Action == ActionRefused && strings.Contains(out.Detail, WatchEmptyDirRepopulatedReason) {
		if wErr := s.withdrawRepopulatedEmptyDirItem(it, out.Path); wErr != nil {
			return out, wErr
		}
		out.Action, out.Detail = ActionCanceled, WatchEmptyDirRepopulatedReason
		return out, nil
	}
	if out.Action == ActionBuried && s.GraveyardMaxBytes > 0 {
		ev, evErr := s.EnforceGraveyardQuota(false)
		if ev.PurgedCount > 0 || ev.FailedCount > 0 {
			out.QuotaEviction = ev.summary()
		}
		out.err = errors.Join(out.err, evErr)
	}
	if out.Action == ActionRetry {
		if !posixWatchFile(it) {
			if err := tx.commit(out); err != nil {
				return out, err
			}
		}
		return out, errors.Join(out.err, s.Store.RecordCommitted(Event{Time: s.now(), Action: out.Action, ID: it.ID, Path: out.Path, Detail: out.Detail}))
	}
	if out.Action == ActionRefused {
		if err := tx.commit(out); err != nil {
			return out, err
		}
		return out, errors.Join(out.err, s.Store.RecordCommitted(Event{Time: s.now(), Action: out.Action, ID: it.ID, Path: out.Path, Detail: out.Detail}))
	}
	return out, out.err
}

// ApproveWatchBurialBatch validates and commits every reviewed entry using the
// same movement, quota and audit path as explicit single-object burial.
func (s *Service) ApproveWatchBurialBatch(p Proposal) (ProposalResult, error) {
	s, notify := s.trackChanges()
	defer notify()
	res := ProposalResult{Proposal: p}
	st, err := s.Store.Read()
	if err != nil {
		return res, err
	}
	idx := st.ProposalIndex(p.ID)
	if idx < 0 || ProposalFingerprint(st.Proposals[idx]) != ProposalFingerprint(p) {
		return watchBatchProposalChanged(res), nil
	}
	items, err := s.prepareWatchBurialBatch(&st, p, &res)
	if err != nil {
		if errors.Is(err, ErrProposalChanged) {
			return watchBatchProposalChanged(res), nil
		}
		return res, err
	}
	if len(items) == 0 {
		return watchBatchProposalChanged(res), nil
	}
	return s.commitWatchBurialBatch(st, p, items, res)
}

func watchBatchProposalChanged(res ProposalResult) ProposalResult {
	res.Error, res.ErrorCode = ErrProposalChanged.Error(), ErrorCodeProposalChanged
	return res
}

func (s *Service) prepareWatchBurialBatch(st *State, p Proposal, res *ProposalResult) ([]Item, error) {
	var items []Item
	for _, e := range p.WatchBurial.NormalizedEntries(p) {
		it, err := watchBurialEntryItem(st, p.WatchID, e)
		if err != nil {
			recordWatchBatchEntryFailure(res, e, err)
			continue
		}
		items = append(items, it)
	}
	return items, nil
}

func recordWatchBatchEntryFailure(res *ProposalResult, e ledger.WatchBurialEntry, err error) {
	res.Results = append(res.Results, Result{Ref: e.Path, Action: ActionSkipped, Error: err.Error(), Err: err})
	res.Remaining = append(res.Remaining, e.Path)
}

func (s *Service) commitWatchBurialBatch(st State, p Proposal, items []Item, res ProposalResult) (ProposalResult, error) {
	tx := *s
	tx.Mode, tx.approvedWatch = ModeGraveyard, &p
	tx.approvedWatchDone = make(map[int64]bool, len(items))
	tx.approvedWatchRefreshed = make(map[int64]WatchBurialEntry)
	paths := make([]string, len(items))
	for i, it := range items {
		paths[i] = it.Path
	}
	roots := tx.resolveGraveyardRoots(st, paths...)
	owners := tx.prepareBatchOwners(items, nil)
	pending, outcomes := prepareWatchBatchMovements(&tx, items, roots)
	var batchErr error
	for len(pending) > 0 {
		rows, err := tx.commitBurialBatch(pending, owners, ReasonBury)
		outcomes = append(outcomes, rows...)
		batchErr = errors.Join(batchErr, err)
		if len(rows) == 0 || commitFailed(err) {
			if len(rows) < len(pending) {
				batchErr = errors.Join(batchErr, tx.discardUnmovedBatch(pending[len(rows):], nil))
			}
			break
		}
		pending = pending[len(rows):]
	}
	batchErr = errors.Join(batchErr, tx.saveSweepBurialSizes(outcomes, nil))
	for _, out := range outcomes {
		recordWatchBatchOutcome(&tx, &res, out)
	}
	if tx.hasBuriedWatchBatch(outcomes) && s.GraveyardMaxBytes > 0 {
		ev, err := tx.EnforceGraveyardQuota(false)
		if ev.PurgedCount > 0 || ev.FailedCount > 0 {
			res.QuotaEviction = ev.summary()
		}
		batchErr = errors.Join(batchErr, err)
	}
	return res, batchErr
}

func prepareWatchBatchMovements(tx *Service, items []Item, roots []resolvedGraveyardRoot) ([]*preparedBurial, []Outcome) {
	var pending []*preparedBurial
	var outcomes []Outcome
	for _, it := range items {
		tx.approvedWatchItem = it.ID
		out := tx.prepareSettlement(it, false, ReasonBury, roots, nil)
		if isEmptyDirWatchItem(it) && out.Action == ActionRefused && strings.Contains(out.Detail, WatchEmptyDirRepopulatedReason) {
			out = tx.withdrawApprovedEmptyDir(it, out)
			outcomes = append(outcomes, out)
			continue
		}
		out = tx.watchBatchGuard(out)
		if out.Action == "" && out.err == nil {
			prepared := tx.prepareBurial(out, ReasonBury)
			if prepared.out.err == nil {
				pending = append(pending, prepared)
				continue
			}
			out = prepared.out
		}
		outcomes = append(outcomes, out)
	}
	return pending, outcomes
}

func (tx *Service) withdrawApprovedEmptyDir(it Item, out Outcome) Outcome {
	if err := tx.withdrawRepopulatedEmptyDirItem(it, out.Path); err != nil {
		out.err = err
		return out
	}
	if tx.approvedWatchDone != nil {
		tx.approvedWatchDone[it.ID] = true
	}
	out.Action, out.Detail = ActionCanceled, WatchEmptyDirRepopulatedReason
	return out
}

func (s *Service) hasBuriedWatchBatch(outcomes []Outcome) bool {
	return slices.ContainsFunc(outcomes, func(o Outcome) bool { return o.Action == ActionBuried })
}

func recordWatchBatchOutcome(s *Service, res *ProposalResult, out Outcome) {
	row := Result{Ref: out.Path, Action: out.Action, Item: &out.Item}
	if out.Action != ActionBuried {
		row.Error = out.Detail
	}
	if out.err != nil {
		row.Error, row.Err = out.err.Error(), out.err
	}
	if out.err != nil || out.Action == ActionRetry || out.Action == ActionSkipped {
		res.Remaining = append(res.Remaining, out.Path)
	}
	res.Results = append(res.Results, row)
	if out.Action != ActionRetry && out.Action != ActionRefused {
		return
	}
	if out.Action == ActionRefused || !isPOSIXWatchFile(out.Item) {
		if err := s.commit(out); err != nil {
			last := &res.Results[len(res.Results)-1]
			last.Err = errors.Join(last.Err, err)
			last.Error = last.Err.Error()
			return
		}
	}
	if err := s.Store.RecordCommitted(Event{Time: s.now(), Action: out.Action, ID: out.Item.ID, Path: out.Path, Detail: out.Detail}); err != nil {
		last := &res.Results[len(res.Results)-1]
		last.Err = errors.Join(last.Err, err)
		last.Error = last.Err.Error()
	}
}

func sameWatchBurialAfterDrops(current, projected Proposal) bool {
	if current.ID != projected.ID || current.Kind != projected.Kind || current.WatchID != projected.WatchID || current.Project != projected.Project {
		return false
	}
	have := current.WatchBurial.NormalizedEntries(current)
	want := projected.WatchBurial.NormalizedEntries(projected)
	if len(have) != len(want) {
		return false
	}
	for _, e := range want {
		if !slices.ContainsFunc(have, func(other ledger.WatchBurialEntry) bool { return sameWatchBurialEntry(e, other) }) {
			return false
		}
	}
	return true
}

func (s *Service) pendingWatchBurialProposal(p Proposal) Proposal {
	if len(s.approvedWatchDone) == 0 && len(s.approvedWatchRefreshed) == 0 {
		return p
	}
	copy := p
	entries := slices.Clone(p.WatchBurial.NormalizedEntries(p))
	entries = slices.DeleteFunc(entries, func(e ledger.WatchBurialEntry) bool { return s.approvedWatchDone[e.ItemID] })
	for i := range entries {
		if refreshed, ok := s.approvedWatchRefreshed[entries[i].ItemID]; ok {
			entries[i] = refreshed
		}
	}
	updated := buildWatchBurialProposal(p.WatchID, p.Project, p.WatchBurial.PolicyPath, entries, p.CandidateSeq)
	updated.ID, updated.CreatedAt, updated.Notified = p.ID, p.CreatedAt, p.Notified
	copy.WatchBurial = updated.WatchBurial
	copy.Candidates, copy.CandidateSeq = updated.Candidates, updated.CandidateSeq
	return copy
}

func (s *Service) checkWatchBurialReview(st *State, p Proposal) error {
	if len(p.WatchBurial.Entries) == 0 {
		return s.checkSingleWatchBurialReview(st, p)
	}
	idx := st.ProposalIndex(p.ID)
	if idx < 0 || !sameWatchBurialAfterDrops(st.Proposals[idx], s.pendingWatchBurialProposal(p)) {
		return ErrProposalChanged
	}
	e, ok := findWatchBurialEntry(p, s.approvedWatchItem)
	if !ok {
		return ErrProposalChanged
	}
	it, err := watchBurialEntryItem(st, p.WatchID, e)
	if err != nil {
		return err
	}
	reviewed, err := s.watchBurialEntry(st, Outcome{Item: it, Path: e.Path})
	if err != nil {
		return err
	}
	if !sameWatchBurialEntry(reviewed, e) {
		s.refreshWatchBurialEntry(st, idx, p.WatchBurial.PolicyPath, reviewed)
		return fmt.Errorf("%w: reviewed=%+v current=%+v", ErrProposalChanged, e, reviewed)
	}
	return nil
}

func (s *Service) refreshWatchBurialEntry(st *State, idx int, fallbackPolicyPath string, reviewed ledger.WatchBurialEntry) {
	cur := st.Proposals[idx]
	entries := slices.Clone(cur.WatchBurial.NormalizedEntries(cur))
	replaced := false
	for i := range entries {
		if entries[i].ItemID == reviewed.ItemID {
			entries[i] = reviewed
			replaced = true
			break
		}
	}
	if !replaced {
		return
	}
	policyPath := cur.WatchBurial.PolicyPath
	if policyPath == "" {
		policyPath = fallbackPolicyPath
	}
	st.Proposals[idx] = buildWatchBurialProposalEntries(entries, policyPath, func() Proposal { return cur }, cur.CandidateSeq+1)
	if s.approvedWatchRefreshed != nil {
		s.approvedWatchRefreshed[reviewed.ItemID] = reviewed
	}
}

func (s *Service) watchBatchGuard(out Outcome) Outcome {
	if !out.Item.IsDir || out.Item.Force {
		return out
	}
	ctx, cancel := context.WithTimeout(s.Store.Context(), guardWalkBudget)
	defer cancel()
	if err := s.Guard.CheckContext(ctx, out.Path, false); err != nil {
		return settlementGuardFailure(out, err)
	}
	out.searched = true
	return out
}

func (s *Service) checkSingleWatchBurialReview(st *State, p Proposal) error {
	it, err := watchBurialItem(st, p)
	if err != nil {
		return err
	}
	current, err := s.watchBurialEntry(st, Outcome{Item: it, Path: p.Candidates[0].Path})
	if err != nil {
		return err
	}
	currentP := buildWatchBurialProposal(p.WatchID, p.Project, "", []ledger.WatchBurialEntry{current}, max(p.CandidateSeq+1, uint64(it.Rev)))
	e := p.WatchBurial.NormalizedEntries(p)[0]
	if p.Kind == ProposalGraveyardQuota {
		reviewed := reviewEntry(p, e)
		reviewed.IsDir = current.IsDir
		reviewed.Size = current.Size
		if !reflect.DeepEqual(current, reviewed) {
			st.Proposals[st.ProposalIndex(p.ID)].WatchBurial = currentP.WatchBurial
			return ErrProposalChanged
		}
		return nil
	}
	reviewed := reviewEntry(p, e)
	currentP.ID, currentP.CreatedAt, currentP.Notified = p.ID, p.CreatedAt, p.Notified
	if !sameWatchBurialEntry(current, reviewed) {
		st.Proposals[st.ProposalIndex(p.ID)] = currentP
		return ErrProposalChanged
	}
	return nil
}

func sameWatchBurialEntry(a, b ledger.WatchBurialEntry) bool {
	return a.ItemID == b.ItemID && a.ItemRev == b.ItemRev && a.Identity == b.Identity && a.Path == b.Path &&
		a.EmptyDir == b.EmptyDir &&
		a.Files == b.Files && a.Size == b.Size && a.IgnoredExtFiles == b.IgnoredExtFiles && slices.Equal(a.Kept, b.Kept)
}

func reviewEntry(p Proposal, e ledger.WatchBurialEntry) ledger.WatchBurialEntry {
	if len(p.WatchBurial.Entries) == 0 {
		e.EmptyDir = p.WatchBurial.EmptyDir
		e.Files, e.Kept, e.IgnoredExtFiles = p.WatchBurial.Files, p.WatchBurial.Kept, p.WatchBurial.IgnoredExtFiles
	}
	return e
}

func findWatchBurialEntry(p Proposal, id int64) (ledger.WatchBurialEntry, bool) {
	for _, e := range p.WatchBurial.NormalizedEntries(p) {
		if e.ItemID == id {
			return e, true
		}
	}
	return ledger.WatchBurialEntry{}, false
}

func watchBurialEntryItem(st *State, watchID int64, e ledger.WatchBurialEntry) (Item, error) {
	i := st.Index(e.ItemID)
	if i < 0 {
		return Item{}, ErrProposalChanged
	}
	it := st.Items[i]
	if it.Rev != e.ItemRev || it.Identity == nil || *it.Identity != e.Identity || it.WatchID != watchID || (!it.IsDir && !posixWatchFile(it)) {
		return Item{}, ErrProposalChanged
	}
	return it, nil
}

func watchBurialItems(st *State, p Proposal) ([]Item, error) {
	if p.WatchBurial == nil {
		return nil, ErrProposalChanged
	}
	idx := st.ProposalIndex(p.ID)
	if idx < 0 || ProposalFingerprint(st.Proposals[idx]) != ProposalFingerprint(p) {
		return nil, ErrProposalChanged
	}
	entries := p.WatchBurial.NormalizedEntries(p)
	if len(entries) == 0 {
		return nil, ErrProposalChanged
	}
	items := make([]Item, 0, len(entries))
	for _, e := range entries {
		it, err := watchBurialEntryItem(st, p.WatchID, e)
		if err != nil {
			if len(entries) == 1 {
				return nil, err
			}
			continue
		}
		items = append(items, it)
	}
	if len(items) == 0 {
		return nil, ErrProposalChanged
	}
	return items, nil
}

// Pending directory decisions have no timer deadline. A policy observation or
// lifespan edit invalidates the review; approval rechecks the displayed tree.
func awaitingWatchBurial(st *State, it Item) bool { return ledger.AwaitingWatchBurial(st, it) }

func dropWatchBurial(st *State, id int64) {
	for i := range st.Proposals {
		p := &st.Proposals[i]
		matched := p.WatchBurial != nil && (p.WatchBurial.ItemID == id ||
			len(p.WatchBurial.Entries) == 0 && p.WatchBurial.MatchesItem(Item{ID: id}) ||
			slices.ContainsFunc(p.WatchBurial.Entries, func(e ledger.WatchBurialEntry) bool { return e.ItemID == id }))
		if p.Kind != ProposalWatchBurial || !matched {
			continue
		}
		if len(p.WatchBurial.Entries) == 0 {
			st.Proposals = slices.Delete(st.Proposals, i, i+1)
			return
		}
		entries := slices.DeleteFunc(slices.Clone(p.WatchBurial.Entries), func(e ledger.WatchBurialEntry) bool { return e.ItemID == id })
		if len(entries) == len(p.WatchBurial.Entries) {
			return
		}
		if len(entries) == 0 {
			st.Proposals = slices.Delete(st.Proposals, i, i+1)
			return
		}
		*p = buildWatchBurialProposalEntries(entries, p.WatchBurial.PolicyPath, func() Proposal { return *p }, p.CandidateSeq+1)
		return
	}
}

func (s *Service) approvedWatchBurialItem(st *State, p Proposal, itemID int64) (Item, error) {
	if p.WatchBurial == nil || len(p.WatchBurial.Entries) == 0 {
		return watchBurialItem(st, p)
	}
	idx := st.ProposalIndex(p.ID)
	if idx < 0 || !sameWatchBurialAfterDrops(st.Proposals[idx], s.pendingWatchBurialProposal(p)) {
		return Item{}, ErrProposalChanged
	}
	e, ok := findWatchBurialEntry(p, itemID)
	if !ok {
		return Item{}, ErrProposalChanged
	}
	return watchBurialEntryItem(st, p.WatchID, e)
}

func watchBurialItem(st *State, p Proposal) (Item, error) {
	if p.Kind != ProposalWatchBurial && p.Kind != ProposalGraveyardQuota || p.WatchBurial == nil || len(p.WatchBurial.Entries) > 0 {
		return Item{}, ErrProposalChanged
	}
	idx := st.ProposalIndex(p.ID)
	if idx < 0 {
		return Item{}, ErrProposalChanged
	}
	if err := checkProposalReview(st.Proposals[idx], ProposalFingerprint(p)); err != nil {
		return Item{}, err
	}
	entries := p.WatchBurial.NormalizedEntries(p)
	if len(entries) != 1 {
		return Item{}, ErrProposalChanged
	}
	return watchBurialEntryItem(st, p.WatchID, entries[0])
}

func (s *Service) watchMove(it Item, reason string) bool {
	return it.Source == "watch" && (reason == ReasonExpired || s.approvedWatch != nil)
}

func rejectWatchBurial(st *State, p Proposal, at time.Time) {
	if p.WatchBurial == nil {
		return
	}
	for _, e := range p.WatchBurial.NormalizedEntries(p) {
		i := st.Index(e.ItemID)
		if i < 0 || st.Items[i].Identity == nil || *st.Items[i].Identity != e.Identity {
			continue
		}
		it := st.Items[i]
		spareWatch(st, p.WatchID, it.Identity, it.Path, "rejected", at)
		dropQuotaProposal(st, it.ID, it.Identity)
		st.Items = append(st.Items[:i], st.Items[i+1:]...)
	}
}
