package ledger

import (
	"time"

	corefs "github.com/woodfishhhh/obituary/internal/core/fs"
)

// Graveyard actions and burial reasons.
const (
	ActionBuried          = "buried"      // moved into the graveyard
	ActionResurrected     = "resurrected" // moved back out of the graveyard
	ActionPurged          = "purged"      // deleted for good after its retention
	ActionLost            = "lost"        // its grave was already empty
	ActionRecoveryPending = "recovery pending"
	ActionNotExecuted     = "not executed"
	ActionBlocked         = "blocked"
	ActionAbandoned       = "abandoned"

	ReasonExpired = "expired" // its lifespan ran out
	ReasonBury    = "bury"    // buried on request (obit bury, intercepted deletes)
)

const (
	observationBytes       = 1 << 20
	ObservationMaxAge      = 7 * 24 * time.Hour
	ObservationMaxAttempts = 20

	SourceWatch              = "watch"
	WatchFirstSeen           = "first-seen"
	WatchModified            = "modified"
	ProposalWatch            = "watch-policy"
	WatchStableWindow        = 10 * time.Minute
	WatchScopeTopLevel       = "top-level" // "" is equivalent to top-level
	WatchScopeRecursive      = "recursive"
	DefaultRecursiveMaxDepth = 8
	HardRecursiveMaxDepth    = 8
	DefaultRecursiveMaxItems = 500
	HardRecursiveMaxItems    = 1000
)

type WatchSnapshot = corefs.WatchSnapshot

type AutoExemption struct {
	Identity Identity       `json:"identity"`
	KeptAt   time.Time      `json:"keptAt"`
	Snapshot *WatchSnapshot `json:"snapshot,omitempty"`
}

type BurialOperation struct {
	ID        string    `json:"id"`
	StartedAt time.Time `json:"startedAt"`
	Session   string    `json:"session,omitempty"`
	Project   string    `json:"project,omitempty"`
}

type Observation struct {
	Path       string    `json:"path"`
	Host       string    `json:"host,omitempty"`
	Event      string    `json:"event,omitempty"`
	Project    string    `json:"project,omitempty"`
	Session    string    `json:"session"`
	Token      string    `json:"token"`
	Identity   *Identity `json:"identity,omitempty"`
	ObservedAt time.Time `json:"observedAt"`
	Attempts   int       `json:"attempts,omitempty"`
	LastError  string    `json:"lastError,omitempty"`
}

type RestoreIntent struct {
	Parent Identity `json:"parent"`
	Name   string   `json:"name"`
}

type RestoreCleanup struct {
	Kind        string         `json:"kind"`
	Burial      Burial         `json:"burial"`
	Path        string         `json:"path,omitempty"`
	Restore     *RestoreIntent `json:"resurrect,omitempty"`
	CommittedAt time.Time      `json:"committedAt"`
}

type WatchPolicy struct {
	ID             int64            `json:"id"`
	Rev            int64            `json:"rev"`
	Path           string           `json:"path"`
	Project        string           `json:"project,omitempty"`
	Identity       Identity         `json:"identity"`
	Lifespan       string           `json:"lifespan"`
	Age            string           `json:"age"`
	Consent        string           `json:"consent"`
	ApprovedRev    int64            `json:"approvedRev,omitempty"`
	CreatedAt      time.Time        `json:"createdAt"`
	Aliases        []string         `json:"aliases,omitempty"`
	Exclusions     []WatchExclusion `json:"exclusions,omitempty"`
	IgnoreDirs     []string         `json:"ignoreDirs,omitempty"`
	IgnoreExts     []string         `json:"ignoreExts,omitempty"`
	OnlyExts       []string         `json:"onlyExts,omitempty"`
	MinSizeBytes   int64            `json:"minSizeBytes,omitempty"`
	MaxSizeBytes   int64            `json:"maxSizeBytes,omitempty"`
	Scope          string           `json:"scope,omitempty"`
	CleanEmptyDirs bool             `json:"cleanEmptyDirs,omitempty"`
	MaxDepth       int              `json:"maxDepth,omitempty"`
	MaxItems       int              `json:"maxItems,omitempty"`
}

type WatchExclusion struct {
	ID       int64    `json:"id"`
	Path     string   `json:"path"`
	Identity Identity `json:"identity"`
}

type WatchExemption struct {
	WatchID  int64     `json:"watchId"`
	Identity Identity  `json:"identity"`
	Path     string    `json:"path,omitempty"`
	Reason   string    `json:"reason,omitempty"`
	KeptAt   time.Time `json:"keptAt,omitempty"`
}

type WatchTiming struct {
	Age         string        `json:"age"`
	Lifespan    string        `json:"lifespan"`
	Automatic   time.Time     `json:"automatic"`
	StableSince time.Time     `json:"stableSince"`
	Snapshot    WatchSnapshot `json:"snapshot"`
	EmptyDir    bool          `json:"emptyDir,omitempty"`
	EmptySince  time.Time     `json:"emptySince,omitzero"`
}

func (st *State) leftoverMatch(project, session, path string, matchSession bool) bool {
	for _, r := range st.LeftoverRejections {
		if !samePath(r.Project, project) || matchSession && r.Session != session {
			continue
		}
		for _, p := range r.Paths {
			if samePath(path, p) || isInside(path, p) || isInside(p, path) {
				return true
			}
		}
	}
	return false
}

// LeftoverPathRejected applies a file decision across sessions in its project.
func (st *State) LeftoverPathRejected(project, path string) bool {
	return st.leftoverMatch(project, "", path, false)
}

// LeftoverRejected excludes collapsed directories containing a rejected path
// and children of rejected directories, scoped to session.
func (st *State) LeftoverRejected(project, session, path string) bool {
	return st.leftoverMatch(project, session, path, true)
}
