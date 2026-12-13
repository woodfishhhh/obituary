package ledger

import "slices"

const ProposalWatchBurial = "watch-burial"

const ActionProposed = "proposed"

const MaxWatchBurialProposalEntries = 200

// WatchBurialEntry is one reviewed object in an aggregated watch decision.
type WatchBurialEntry struct {
	ItemID          int64    `json:"itemId"`
	ItemRev         int64    `json:"itemRev"`
	Identity        Identity `json:"identity"`
	Path            string   `json:"path"`
	IsDir           bool     `json:"isDir"`
	EmptyDir        bool     `json:"emptyDir,omitempty"`
	Files           int64    `json:"files"`
	Size            int64    `json:"size"`
	Kept            []string `json:"kept,omitempty"`
	IgnoredExtFiles int64    `json:"ignoredExtFiles,omitempty"`
}

// WatchBurialReview binds the decision to lifespans and objects, not names.
// Single reviews retain the legacy fields; aggregated reviews use Entries.
type WatchBurialReview struct {
	ItemID          int64    `json:"itemId,omitempty"`
	ItemRev         int64    `json:"itemRev,omitempty"`
	Identity        Identity `json:"identity,omitempty"`
	EmptyDir        bool     `json:"emptyDir,omitempty"`
	Files           int64    `json:"files,omitempty"`
	Kept            []string `json:"kept,omitempty"`
	IgnoredExtFiles int64    `json:"ignoredExtFiles,omitempty"`

	PolicyPath string             `json:"policyPath,omitempty"`
	Entries    []WatchBurialEntry `json:"entries,omitempty"`
}

// NormalizedEntries presents both persisted review forms as one ordered list.
func (r *WatchBurialReview) NormalizedEntries(p Proposal) []WatchBurialEntry {
	if r == nil {
		return nil
	}
	if len(r.Entries) > 0 {
		return r.Entries
	}
	if r.ItemID <= 0 {
		return nil
	}
	e := WatchBurialEntry{ItemID: r.ItemID, ItemRev: r.ItemRev, Identity: r.Identity, EmptyDir: r.EmptyDir, IsDir: r.EmptyDir, Files: r.Files,
		Kept: r.Kept, IgnoredExtFiles: r.IgnoredExtFiles}
	if len(p.Candidates) == 1 {
		e.Path, e.Size = p.Candidates[0].Path, p.Candidates[0].Size
	}
	return []WatchBurialEntry{e}
}

// MatchesItem checks revision and identity without allocating.
func (r *WatchBurialReview) MatchesItem(it Item) bool {
	if r == nil || it.Identity == nil {
		return false
	}
	if len(r.Entries) > 0 {
		return slices.ContainsFunc(r.Entries, func(e WatchBurialEntry) bool {
			return e.ItemID == it.ID && e.ItemRev == it.Rev && e.Identity == *it.Identity
		})
	}
	return r.ItemID == it.ID && r.ItemRev == it.Rev && r.Identity == *it.Identity
}

func AwaitingWatchBurial(st *State, it Item) bool {
	if it.Source != "watch" {
		return false
	}
	return slices.ContainsFunc(st.Proposals, func(p Proposal) bool {
		return p.Kind == ProposalWatchBurial && p.WatchBurial != nil && p.WatchID == it.WatchID && p.WatchBurial.MatchesItem(it)
	})
}
