package ledger

import (
	"fmt"
	"slices"
	"strings"
)

// WatchReview is the consent-sensitive policy saved with its proposal.
// Missing snapshots from older ledgers require a fresh SetWatch review.
type WatchReview struct {
	ID              int64    `json:"id"`
	Rev             int64    `json:"rev"`
	Path            string   `json:"path"`
	Project         string   `json:"project"`
	Identity        Identity `json:"identity"`
	Lifespan        string   `json:"lifespan"`
	Age             string   `json:"age"`
	IgnoreDirs      []string `json:"ignoreDirs,omitempty"`
	IgnoreExts      []string `json:"ignoreExts,omitempty"`
	OnlyExts        []string `json:"onlyExts,omitempty"`
	MinSizeBytes    int64    `json:"minSizeBytes,omitempty"`
	MaxSizeBytes    int64    `json:"maxSizeBytes,omitempty"`
	Scope           string   `json:"scope,omitempty"`
	CleanEmptyDirs  bool     `json:"cleanEmptyDirs,omitempty"`
	MaxDepth        int      `json:"maxDepth,omitempty"`
	MaxItems        int      `json:"maxItems,omitempty"`
	ApplyToExisting bool     `json:"applyToExisting,omitempty"`
}

func (r WatchReview) Equal(other WatchReview) bool {
	return r.ID == other.ID &&
		r.Rev == other.Rev &&
		r.Path == other.Path &&
		r.Project == other.Project &&
		r.Identity == other.Identity &&
		r.Lifespan == other.Lifespan &&
		r.Age == other.Age &&
		slices.Equal(r.IgnoreDirs, other.IgnoreDirs) &&
		slices.Equal(r.IgnoreExts, other.IgnoreExts) &&
		slices.Equal(r.OnlyExts, other.OnlyExts) &&
		r.MinSizeBytes == other.MinSizeBytes &&
		r.MaxSizeBytes == other.MaxSizeBytes &&
		r.Scope == other.Scope &&
		r.CleanEmptyDirs == other.CleanEmptyDirs &&
		r.MaxDepth == other.MaxDepth &&
		r.MaxItems == other.MaxItems &&
		r.ApplyToExisting == other.ApplyToExisting
}

func WatchReviewOf(p WatchPolicy) WatchReview {
	return WatchReview{
		ID:             p.ID,
		Rev:            p.Rev,
		Path:           p.Path,
		Project:        p.Project,
		Identity:       p.Identity,
		Lifespan:       p.Lifespan,
		Age:            p.Age,
		IgnoreDirs:     slices.Clone(p.IgnoreDirs),
		IgnoreExts:     slices.Clone(p.IgnoreExts),
		OnlyExts:       slices.Clone(p.OnlyExts),
		MinSizeBytes:   p.MinSizeBytes,
		MaxSizeBytes:   p.MaxSizeBytes,
		Scope:          p.Scope,
		CleanEmptyDirs: p.CleanEmptyDirs,
		MaxDepth:       p.MaxDepth,
		MaxItems:       p.MaxItems,
	}
}

func WatchProposal(p WatchPolicy, id int64) Proposal {
	return WatchProposalWithOptions(p, id, false)
}

func WatchProposalWithOptions(p WatchPolicy, id int64, applyToExisting bool) Proposal {
	rule := "folder policy, age=" + p.Age
	if p.Age == WatchModified {
		rule += "; modified dates may expire immediately"
	}
	if applyToExisting {
		rule += "; apply-existing"
	}
	if summary := watchFilterRuleSummary(p); summary != "" {
		rule += "; " + summary
	}
	review := WatchReviewOf(p)
	review.ApplyToExisting = applyToExisting
	return Proposal{ID: id, Kind: ProposalWatch, WatchID: p.ID, Project: p.Path,
		WatchReview: &review,
		Candidates:  []Candidate{{Path: p.Path, Lifespan: p.Lifespan, Rev: uint64(p.Rev), Rule: rule}}}
}

func watchFilterRuleSummary(p WatchPolicy) string {
	var parts []string
	if p.IsRecursive() {
		rec := fmt.Sprintf("scope=%s; max-depth=%d; max-items=%d", WatchScopeRecursive, p.EffectiveMaxDepth(), p.EffectiveMaxItems())
		if p.CleanEmptyDirs {
			rec += "; clean-empty-dirs=true"
		}
		parts = append(parts, rec)
	}
	if len(p.IgnoreDirs) > 0 {
		parts = append(parts, "ignore-dir="+strings.Join(p.IgnoreDirs, ","))
	}
	if len(p.IgnoreExts) > 0 {
		parts = append(parts, "ignore-ext="+strings.Join(p.IgnoreExts, ","))
	}
	if len(p.OnlyExts) > 0 {
		parts = append(parts, "only-ext="+strings.Join(p.OnlyExts, ","))
	}
	if p.MinSizeBytes > 0 {
		parts = append(parts, fmt.Sprintf("min-size=%dB", p.MinSizeBytes))
	}
	if p.MaxSizeBytes > 0 {
		parts = append(parts, fmt.Sprintf("max-size=%dB", p.MaxSizeBytes))
	}
	return strings.Join(parts, "; ")
}
