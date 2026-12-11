package gui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/woodfishhhh/obituary/internal/app"
	"github.com/woodfishhhh/obituary/internal/auto"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
	corelifespan "github.com/woodfishhhh/obituary/internal/core/lifespan"
	"github.com/woodfishhhh/obituary/internal/integrate"
	"github.com/woodfishhhh/obituary/internal/rules"
)

type ReviewedProposal struct {
	ledger.Proposal
	Fingerprint string `json:"fingerprint"`
	Blocked     string `json:"blocked,omitempty"`
}

type ProposalList struct {
	Proposals []ReviewedProposal `json:"proposals"`
	// Handled is what the proposal mode let in without asking, while tracked.
	Handled []ledger.AutoHandled `json:"handled"`
	// Mode is [proposals] mode: tiered, auto or ask.
	Mode string `json:"mode"`
	// GraveMaxBytes is the currently effective [graveyard] max_size (0 means unlimited).
	GraveMaxBytes int64 `json:"graveMaxBytes"`
	// RetentionDays is the currently effective graveyard retention period in days.
	RetentionDays int `json:"retentionDays,omitempty"`
}
type ProposalReply struct {
	ErrorCode string                     `json:"errorCode,omitempty"`
	Results   []lifecycle.ProposalResult `json:"results"`
	Error     string                     `json:"error,omitempty"`
}

func retentionDaysOf(d time.Duration) int {
	if d <= 0 {
		d = lifecycle.DefaultRetention
	}
	return max(1, int(d/(24*time.Hour)))
}

func (a *API) Proposals() (ProposalList, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	state, err := a.deps.Service.Store.Inspect()
	rows := ProposalList{Proposals: []ReviewedProposal{}}
	// The fingerprint covers exactly the displayed candidates. A partial view
	// cannot authorize the full ledger snapshot; background pruning refreshes it.
	for _, p := range app.ProposalViews(a.deps.Service, state.Proposals) {
		rows.Proposals = append(rows.Proposals, ReviewedProposal{Proposal: p.Proposal, Fingerprint: lifecycle.ProposalFingerprint(p.Proposal), Blocked: p.Blocked})
	}
	rows.Handled = state.AutoHandled()
	if svc, svcErr := a.service(); svcErr == nil {
		rows.Mode = svc.Proposals()
		rows.GraveMaxBytes = svc.GraveyardMaxBytes
		rows.RetentionDays = retentionDaysOf(svc.Retention)
	} else {
		rows.Mode = a.deps.Service.Proposals()
		rows.GraveMaxBytes = a.deps.Service.GraveyardMaxBytes
		rows.RetentionDays = retentionDaysOf(a.deps.Service.Retention)
	}
	return rows, err
}

// PlanProposalMode previews [proposals] mode from the Decisions page. Hooks
// read the config on every event; the service here follows at once.
func (a *API) PlanProposalMode(mode string) (Plan, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	path := filepath.Join(a.deps.ConfigDir, "config.toml")
	old, err := a.readConfig()
	if err != nil {
		return Plan{}, err
	}
	if old.Proposals.Mode == mode {
		return a.savePlan("proposalMode", []ChangePreview{}, func() error { return nil }), nil
	}
	change, err := integrate.PlanProposalModeConfig(path, mode)
	if err != nil {
		return Plan{}, err
	}
	preview := []ChangePreview{{Target: path, Before: "[proposals] mode=" + old.Proposals.Mode, After: "[proposals] mode=" + mode}}
	return a.savePlan("proposalMode", preview, func() error {
		if err := integrate.Apply([]integrate.Change{change}); err != nil {
			return err
		}
		cfg, err := a.readConfig()
		if err == nil {
			a.deps.Service.ProposalMode = cfg.Proposals.Mode
		}
		return err
	}), nil
}

func (a *API) Approve(refs, fingerprints []string) (ProposalReply, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := requireRefs(refs); err != nil {
		return ProposalReply{Results: []lifecycle.ProposalResult{}}, err
	}
	svc, err := a.service()
	if err != nil {
		return ProposalReply{Results: []lifecycle.ProposalResult{}, Error: errorText(err)}, nil
	}
	// Request-local rules also observe edits made outside this GUI.
	engine := &auto.Engine{Svc: svc, Trust: a.deps.Engine.Trust}
	results, err := engine.ApproveReviewed(refs, fingerprints)
	a.scheduleApprovedWatchProposals(svc, results)
	return ProposalReply{Results: list(results), Error: errorText(err), ErrorCode: proposalErrorCode(err)}, nil
}

func (a *API) scheduleApprovedWatchProposals(svc *lifecycle.Service, results []lifecycle.ProposalResult) {
	approvedWatchIDs := map[int64]bool{}
	for _, r := range results {
		if r.Error == "" && r.Proposal.Kind == ledger.ProposalWatch && r.Proposal.WatchID > 0 {
			approvedWatchIDs[r.Proposal.WatchID] = true
		}
	}
	if len(approvedWatchIDs) == 0 {
		return
	}
	policies, err := svc.Watches()
	if err != nil {
		return
	}
	for _, p := range policies {
		if approvedWatchIDs[p.ID] && ledger.ExplicitlyApproved(p) {
			a.scheduleWatchScan(a.watchServiceSnapshot(), p)
		}
	}
}

func (a *API) Reject(refs, fingerprints []string) (ProposalReply, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := requireRefs(refs); err != nil {
		return ProposalReply{Results: []lifecycle.ProposalResult{}}, err
	}
	results, err := a.deps.Service.RejectReviewed(refs, fingerprints)
	return ProposalReply{Results: list(results), Error: errorText(err), ErrorCode: proposalErrorCode(err)}, nil
}

// PurgeQuotaProposal permanently deletes the single reviewed oversized object
// via FileTomb's verified grave-and-purge path without evicting existing graves.
func (a *API) PurgeQuotaProposal(ref, fingerprint string) (ProposalReply, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	svc, err := a.service()
	if err != nil {
		return ProposalReply{Results: []lifecycle.ProposalResult{}, Error: errorText(err)}, nil
	}
	res, err := svc.PurgeQuotaProposal(ref, fingerprint)
	return ProposalReply{Results: []lifecycle.ProposalResult{res}, Error: errorText(err), ErrorCode: proposalErrorCode(err)}, nil
}

// ExtendQuotaProposal gives the reviewed oversized object a fresh lifespan and
// clears its pending quota decision without moving or deleting the object.
func (a *API) ExtendQuotaProposal(ref, fingerprint, lifespan string) (ProposalReply, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	d, err := corelifespan.ParseDuration(lifespan)
	if err != nil {
		return ProposalReply{Results: []lifecycle.ProposalResult{}}, err
	}
	svc, err := a.service()
	if err != nil {
		return ProposalReply{Results: []lifecycle.ProposalResult{}, Error: errorText(err)}, nil
	}
	res, err := svc.ExtendQuotaProposal(ref, fingerprint, d)
	return ProposalReply{Results: []lifecycle.ProposalResult{res}, Error: errorText(err), ErrorCode: proposalErrorCode(err)}, nil
}

func proposalErrorCode(err error) string {
	if errors.Is(err, lifecycle.ErrProposalChanged) {
		return lifecycle.ErrorCodeProposalChanged
	}
	return ""
}

type RuleFile struct {
	rules.FileState
	Content    string `json:"content"`
	ParseError string `json:"parseError,omitempty"`
}
type RuleList struct {
	Rules []RuleFile `json:"rules"`
}

// Rules lists files in projects known to this ledger, including trusted files
// so the user can revoke trust. It never recursively scans unrelated folders.
func (a *API) Rules() (RuleList, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.ruleFiles()
}

func (a *API) ruleFiles() (RuleList, error) {
	state, err := a.deps.Service.Store.Inspect()
	if err != nil {
		return RuleList{}, err
	}
	return a.ruleFilesFromState(state)
}

func (a *API) ruleFilesFromState(state ledger.State) (RuleList, error) {
	rows := RuleList{Rules: []RuleFile{}}
	seen := map[string]bool{}
	var projects []os.FileInfo
	for _, root := range projectRoots(state) {
		file, err := a.deps.Engine.Trust.Check(filepath.Join(root, ".obitrules"))
		if err != nil {
			return rows, err
		}
		if file.Status == rules.Absent || seen[file.Path] {
			continue
		}
		// Case aliases share a directory identity even when canonical path
		// spelling is preserved. Distinct case-sensitive projects stay separate.
		if info, err := os.Stat(root); err == nil {
			if slices.ContainsFunc(projects, func(known os.FileInfo) bool { return os.SameFile(info, known) }) {
				continue
			}
			projects = append(projects, info)
		} else if !os.IsNotExist(err) {
			return rows, err
		}
		rf := RuleFile{FileState: file, Content: file.Content()}
		if file.Status != rules.Missing && file.Status != rules.Absent {
			if _, parseErr := rules.Parse(file.Content(), file.Path); parseErr != nil {
				rf.ParseError = parseErr.Error()
			}
		}
		rows.Rules = append(rows.Rules, rf)
		seen[file.Path] = true
	}
	return rows, nil
}

func projectRoots(state ledger.State) []string {
	roots := []string{}
	for root := range state.Projects {
		roots = append(roots, root)
	}
	for _, p := range state.Proposals {
		roots = append(roots, p.Project)
	}
	for _, i := range state.Items {
		roots = append(roots, i.Project)
	}
	for _, b := range state.Burials {
		roots = append(roots, b.Project)
	}
	for _, w := range state.Watches {
		roots = append(roots, w.Project)
	}
	slices.Sort(roots)
	return slices.DeleteFunc(slices.Compact(roots), func(root string) bool { return root == "" })
}

// Trust requires the digest the user reviewed, just like obit trust. Edits
// made while a confirmation is open cannot silently become trusted.
func (a *API) Trust(path, reviewedSHA256 string) (RuleFile, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if reviewedSHA256 == "" {
		return RuleFile{}, fmt.Errorf("review the rules and provide their sha256 before trusting")
	}
	file, err := a.deps.Engine.Trust.Trust(path, reviewedSHA256)
	return RuleFile{FileState: file, Content: file.Content()}, err
}

func (a *API) Untrust(path string) (Receipt, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if strings.TrimSpace(path) == "" {
		return Receipt{Action: "untrust"}, fmt.Errorf("rules file path is required")
	}
	changed, err := a.deps.Engine.Trust.Untrust(path)
	return Receipt{Action: "untrust", Path: path, Changed: changed}, err
}

type WatchList struct {
	Policies []ledger.WatchPolicy `json:"policies"`
	Scans    []WatchScanStatus    `json:"scans,omitempty"`
}
type WatchReply struct {
	Policy             ledger.WatchPolicy `json:"policy"`
	Scan               *WatchScanStatus   `json:"scan,omitempty"`
	Unchanged          bool               `json:"unchanged,omitempty"`
	RecalculatedCount  int                `json:"recalculatedCount,omitempty"`
	ShortenedCount     int                `json:"shortenedCount,omitempty"`
	ImmediateCount     int                `json:"immediateCount,omitempty"`
	SkippedCustomCount int                `json:"skippedCustomCount,omitempty"`
	SkippedErrorCount  int                `json:"skippedErrorCount,omitempty"`
	Error              string             `json:"error,omitempty"`
}

func (a *API) Watches() (WatchList, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	policies, err := a.deps.Service.Watches()
	if err != nil {
		return WatchList{Policies: []ledger.WatchPolicy{}}, err
	}
	var scans []WatchScanStatus
	if a.watchScans != nil {
		scans = a.watchScans.Snapshot(policies)
	}
	return WatchList{Policies: list(policies), Scans: scans}, nil
}

func (a *API) SetWatch(path, lifespan, age string) (WatchReply, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if age == "" {
		age = ledger.WatchFirstSeen
	}
	before, _ := a.deps.Service.Watches()
	policy, err := a.deps.Service.SetWatch(path, lifespan, age)
	if err != nil && !ledger.OnlyAuditErrors(err) {
		return WatchReply{Policy: policy, Error: errorText(err)}, nil
	}
	unchanged := watchPolicyUnchanged(before, policy)
	scan := a.scheduleWatchScan(a.watchServiceSnapshot(), policy)
	return WatchReply{Policy: policy, Scan: scan, Unchanged: unchanged, Error: errorText(err)}, nil
}

// SetWatchApproved activates a folder policy in one step after explicit user
// confirmation in onboarding or Settings, then scans children asynchronously so
// the window stays responsive on large directory trees.
func (a *API) SetWatchApproved(path, lifespan, age string) (WatchReply, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if age == "" {
		age = ledger.WatchFirstSeen
	}
	before, _ := a.deps.Service.Watches()
	policy, err := a.deps.Service.SetWatchApproved(path, lifespan, age)
	if err != nil && !ledger.OnlyAuditErrors(err) {
		return WatchReply{Policy: policy, Error: errorText(err)}, nil
	}
	unchanged := watchPolicyUnchanged(before, policy)
	scan := a.scheduleWatchScan(a.watchServiceSnapshot(), policy)
	return WatchReply{Policy: policy, Scan: scan, Unchanged: unchanged, Error: errorText(err)}, nil
}

// UpdateWatch updates an existing folder policy's lifespan and age basis in place.
func (a *API) UpdateWatch(id int64, lifespan, age string) (WatchReply, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if age == "" {
		age = ledger.WatchFirstSeen
	}
	before, _ := a.deps.Service.Watches()
	policy, err := a.deps.Service.UpdateWatch(id, lifespan, age)
	if err != nil && !ledger.OnlyAuditErrors(err) {
		return WatchReply{Policy: policy, Error: errorText(err)}, nil
	}
	unchanged := watchPolicyUnchanged(before, policy)
	scan := a.scheduleWatchScan(a.watchServiceSnapshot(), policy)
	return WatchReply{Policy: policy, Scan: scan, Unchanged: unchanged, Error: errorText(err)}, nil
}

func (a *API) RemoveWatch(path string) (Receipt, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.cancelWatchScansForPath(path)
	err := a.deps.Service.RemoveWatch(path)
	if policies, listErr := a.deps.Service.Watches(); listErr == nil {
		a.syncWatchScans(policies)
	}
	return Receipt{Action: "removeWatch", Path: path, Changed: err == nil}, err
}
