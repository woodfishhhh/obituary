package gui

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/woodfishhhh/obituary/internal/auto"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
)

// ProposalFailure summarizes one proposal that did not fully succeed during a
// batch approval, preserving its reference and concise failure reason.
type ProposalFailure struct {
	Ref       string `json:"ref"`
	Error     string `json:"error"`
	ErrorCode string `json:"errorCode,omitempty"`
}

// ApproveAllProposalsReply summarizes a snapshot-scoped batch approval.
// Individual proposal results preserve every candidate outcome, while the
// top-level counters and Failures let the UI report partial success clearly.
type ApproveAllProposalsReply struct {
	Results       []lifecycle.ProposalResult `json:"results"`
	ApprovedCount int                        `json:"approvedCount"`
	BuriedCount   int                        `json:"buriedCount"`
	FailedCount   int                        `json:"failedCount"`
	Failures      []ProposalFailure          `json:"failures"`
	ErrorCode     string                     `json:"errorCode,omitempty"`
	Error         string                     `json:"error,omitempty"`
}

// ApproveAllProposals approves only the reviewed proposal snapshot identified
// by (refs, fingerprints) one by one, reusing the exact per-proposal validation
// and safety checks of Approve. Concurrent proposals created after the snapshot
// are never touched, graveyard-quota decisions are refused for batch approval,
// partial failures keep already-approved proposals committed, and Explorer
// labels refresh once after the batch finishes.
func (a *API) ApproveAllProposals(refs, fingerprints []string) (ApproveAllProposalsReply, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	reply := ApproveAllProposalsReply{
		Results:  []lifecycle.ProposalResult{},
		Failures: []ProposalFailure{},
	}
	if err := requireRefs(refs); err != nil {
		return reply, err
	}
	if err := rejectDuplicateProposalRefs(refs); err != nil {
		reply.Error = errorText(err)
		return reply, nil
	}
	if err := lifecycle.ValidateProposalReviews(refs, fingerprints); err != nil {
		reply.Error = errorText(err)
		reply.ErrorCode = proposalErrorCode(err)
		return reply, nil
	}
	svc, err := a.service()
	if err != nil {
		reply.Error = errorText(err)
		return reply, nil
	}
	return a.runApproveAllProposals(svc, refs, fingerprints), nil
}

func (a *API) runApproveAllProposals(svc *lifecycle.Service, refs, fingerprints []string) ApproveAllProposalsReply {
	reply := ApproveAllProposalsReply{
		Results:  make([]lifecycle.ProposalResult, 0, len(refs)),
		Failures: []ProposalFailure{},
	}
	changed := false
	afterChange := svc.AfterChange
	batchSvc := *svc
	batchSvc.AfterChange = func(*lifecycle.Service) { changed = true }

	var auditErr error
	for i, ref := range refs {
		res, err := a.approveOneReviewed(&batchSvc, ref, fingerprints[i])
		if ledger.HasAuditWarning(err) && ledger.OnlyAuditErrors(err) {
			auditErr = errors.Join(auditErr, err)
		}
		reply.Results = append(reply.Results, res)
		recordProposalBatchOutcome(&reply, res)
	}
	a.scheduleApprovedWatchProposals(svc, reply.Results)
	if changed && afterChange != nil && svc.Store.Context().Err() == nil {
		afterChange(svc)
	}
	if auditErr != nil {
		reply.Error = auditErr.Error()
	}
	return reply
}

func (a *API) approveOneReviewed(batchSvc *lifecycle.Service, ref, fingerprint string) (lifecycle.ProposalResult, error) {
	if refused, ok := quotaBatchRefusal(batchSvc, ref); ok {
		return refused, nil
	}
	engine := &auto.Engine{Svc: batchSvc, Trust: a.deps.Engine.Trust}
	results, err := engine.ApproveReviewed([]string{ref}, []string{fingerprint})
	if len(results) == 0 {
		return lifecycle.ProposalResult{
			Ref:       ref,
			Error:     errorText(err),
			ErrorCode: proposalErrorCode(err),
		}, err
	}
	res := results[0]
	if res.Error == "" && err != nil && !ledger.OnlyAuditErrors(err) && !hasCandidateFailure(res) {
		res.Error = err.Error()
		if res.ErrorCode == "" {
			res.ErrorCode = proposalErrorCode(err)
		}
	}
	return res, err
}

func rejectDuplicateProposalRefs(refs []string) error {
	seenIDs := make(map[int64]string, len(refs))
	seenRaw := make(map[string]bool, len(refs))
	for _, ref := range refs {
		if id, err := strconv.ParseInt(strings.TrimPrefix(ref, "#"), 10, 64); err == nil {
			if first, dup := seenIDs[id]; dup {
				return fmt.Errorf("duplicate proposal reference %s (same as %s)", ref, first)
			}
			seenIDs[id] = ref
			continue
		}
		if seenRaw[ref] {
			return fmt.Errorf("duplicate proposal reference %s", ref)
		}
		seenRaw[ref] = true
	}
	return nil
}

func quotaBatchRefusal(svc *lifecycle.Service, ref string) (lifecycle.ProposalResult, bool) {
	id, err := strconv.ParseInt(strings.TrimPrefix(ref, "#"), 10, 64)
	if err != nil {
		return lifecycle.ProposalResult{}, false
	}
	st, err := svc.Store.ReadHot()
	if err != nil {
		// Fail closed so a hot-ledger read failure cannot bypass the
		// graveyard-quota batch refusal gate.
		return lifecycle.ProposalResult{
			Ref:   ref,
			Error: fmt.Sprintf("could not verify proposal %s before batch approval: %v", ref, err),
		}, true
	}
	idx := st.ProposalIndex(id)
	if idx < 0 || st.Proposals[idx].Kind != ledger.ProposalGraveyardQuota {
		return lifecycle.ProposalResult{}, false
	}
	return lifecycle.ProposalResult{
		Ref:      ref,
		Proposal: st.Proposals[idx],
		Error:    "oversized graveyard quota decisions must be handled individually",
	}, true
}

func recordProposalBatchOutcome(reply *ApproveAllProposalsReply, res lifecycle.ProposalResult) {
	if res.Proposal.Kind == ledger.ProposalWatchBurial {
		reply.BuriedCount += buriedProposalResultCount(res)
	}
	if res.Error != "" {
		reply.FailedCount++
		reply.Failures = append(reply.Failures, ProposalFailure{
			Ref:       res.Ref,
			Error:     res.Error,
			ErrorCode: res.ErrorCode,
		})
		return
	}
	if hasCandidateFailure(res) {
		reply.FailedCount++
		reply.Failures = append(reply.Failures, ProposalFailure{
			Ref:   res.Ref,
			Error: summarizeCandidateFailures(res),
		})
		return
	}
	reply.ApprovedCount++
}

func buriedProposalResultCount(res lifecycle.ProposalResult) int {
	count := 0
	for _, row := range res.Results {
		if row.Action == ledger.ActionBuried {
			count++
		}
	}
	return count
}

func hasCandidateFailure(res lifecycle.ProposalResult) bool {
	if len(res.Remaining) > 0 {
		return true
	}
	for _, r := range res.Results {
		if r.Error != "" {
			return true
		}
	}
	return false
}

func summarizeCandidateFailures(res lifecycle.ProposalResult) string {
	var parts []string
	for _, r := range res.Results {
		if r.Error != "" {
			parts = append(parts, r.Ref+": "+r.Error)
		}
	}
	if len(parts) > 0 {
		return strings.Join(parts, "; ")
	}
	if len(res.Remaining) > 0 {
		return "pending: " + strings.Join(res.Remaining, ", ")
	}
	return res.Error
}
