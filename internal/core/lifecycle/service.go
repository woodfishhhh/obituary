package lifecycle

import (
	"context"
	"errors"
	"time"

	"github.com/woodfishhhh/obituary/internal/core/extres"
	corefs "github.com/woodfishhhh/obituary/internal/core/fs"
	"github.com/woodfishhhh/obituary/internal/docker"
	"github.com/woodfishhhh/obituary/internal/sizeunit"
)

var (
	ErrNotFound    = corefs.ErrNotFound
	ErrUnsupported = corefs.ErrUnsupported
	ErrUnsafe      = corefs.ErrUnsafe
	// ErrProtected means a rule explicitly protects an automatic item.
	ErrProtected = errors.New("a rule now protects it (or something inside it)")
	// ErrSweepBusy means another process is sweeping the same store.
	ErrSweepBusy    = errors.New("another sweep is running, try again")
	errClaimChanged = errors.New("lifespan changed before burial; left in place")
)

type FS = corefs.FS

type RestoreParent = corefs.RestoreParent

// Delete modes.
const (
	ModeGraveyard = "graveyard"
	ModeRecycle   = "recycle"
)

// Proposal modes ([proposals] mode in config.toml).
const (
	ProposalsOff    = "off"
	ProposalsTiered = "tiered"
	ProposalsAuto   = "auto"
	ProposalsAsk    = "ask"
)

// Proposals returns the effective proposal mode. Empty means off: a service
// that never read the configuration registers nothing by itself.
func (s *Service) Proposals() string {
	if s.ProposalMode == "" {
		return ProposalsOff
	}
	return s.ProposalMode
}

// DefaultRetention is how long burials stay restorable by default.
const DefaultRetention = 7 * 24 * time.Hour

// Service implements the Obituary operations on top of a Store.
type Service struct {
	Docker    docker.Client
	Providers map[string]extres.Provider
	// Fault injection belongs to this service and its request-local copies.
	beforePurgeDelete func()             // after durable pre-delete persistence
	afterBurialStep   func(string) error // interruption without cleanup
	// Only successful durable owner claims in this operation are cached.
	confirmedOwners        map[string]bool
	readOnlyOwners         bool // diagnostics validate legacy markers without migrating them
	burialOperation        *BurialOperation
	approvedWatch          *Proposal                  // request-local explicit directory burial approval
	approvedWatchItem      int64                      // request-local aggregate entry currently moving
	approvedWatchDone      map[int64]bool             // request-local aggregate entries already committed
	approvedWatchRefreshed map[int64]WatchBurialEntry // request-local aggregate entries refreshed during review
	expectedIdentity       *Identity                  // request-local reviewed object identity for quota decisions
	deletionCheck          func(string) (bool, error) // command-specific checks, outside ledger locks
	Store                  Store
	Guard                  Guard
	FS                     FS
	Now                    func() time.Time
	// AfterChange refreshes optional presentation after locks are released.
	// It must report failures itself and never change the operation's result.
	AfterChange func(*Service)
	// Mode is ModeGraveyard (default) or ModeRecycle.
	Mode string
	// Retention is how long burials stay restorable (DefaultRetention if 0).
	Retention time.Duration
	// GraveyardMaxBytes caps local disk burials in the graveyard (0 means unlimited).
	GraveyardMaxBytes int64
	// SizeUnit selects decimal ("mb", default) or binary ("mib") formatting for
	// human-readable lifecycle messages such as quota review descriptions.
	SizeUnit sizeunit.Unit
	// WatchStableWindow is the quiet interval for folder policies (10m if zero).
	WatchStableWindow  time.Duration
	WatchFileProposals bool // POSIX regular files require individual approval
	// SessionSummary lists expiring items and recent burials at session start
	// ([hooks] session_summary); off by default to save agents' tokens.
	SessionSummary bool
	// SessionCleanup asks the agent, once per session, to sort the files it
	// created that still have no lifespan ([hooks] session_cleanup).
	SessionCleanup bool
	// ProposalMode is [proposals] mode: what automatic registration may do
	// without asking. Empty means ProposalsTiered.
	ProposalMode string
	// Owner reports which Git work tree a real path lies in ("" for none)
	// and whether Git tracks it or anything inside it. Items registered
	// automatically are re-checked before burial: one that left its project
	// or is tracked by then is left alone. Nil disables the check.
	Owner func(path string) (root string, tracked bool, err error)
	// OwnerBatch returns one answer per path using bounded Git queries.
	OwnerBatch OwnerBatchFunc
	// PrepareOwners resolves Git metadata outside store.lock for one sweep.
	// It records discovered worktree roots by real path for per-repository query budgets.
	PrepareOwners func(context.Context, []string, map[string]string) OwnerBatchFunc
	// Recheck re-applies a project's rules before an automatic item is
	// buried; ErrProtected refuses it, other errors retry. Nil disables it.
	Recheck func(project, path string, isDir bool) error
}

func (s *Service) trackChanges() (*Service, func()) {
	copy := *s
	changed := false
	copy.Store = copy.Store.WithChangeFlag(&changed)
	return &copy, func() {
		if changed {
			copy.notifyChange()
		}
	}
}

func (s *Service) notifyChange() {
	if s.AfterChange != nil && s.Store.Context().Err() == nil {
		s.AfterChange(s)
	}
}

type Ownership struct {
	Root    string
	Tracked bool
	Err     error
	// CheckedAt is the Git reply time or start of its final generation check.
	CheckedAt time.Time
	// Current proves the answer's index generation and project still apply.
	// Nil answers cannot be reused for a later move.
	Current func(context.Context) (bool, time.Time, error)
	// CurrentRoot proves the path still belongs to the same project without
	// querying Git's index.
	CurrentRoot func(context.Context) (bool, error)
}

type OwnerBatchFunc func(context.Context, []string) []Ownership

// WithContext binds one request without changing the shared service. Moving
// transactions detach cancellation only after their first committed write.
func (s *Service) WithContext(ctx context.Context) *Service {
	copy := *s
	copy.Store = s.Store.WithContext(ctx)
	return &copy
}

func automatic(it Item) bool { return it.Automatic() }

func (s *Service) retention() time.Duration {
	if s.Retention > 0 {
		return s.Retention
	}
	return DefaultRetention
}

func (s *Service) recycleMode() bool { return s.Mode == ModeRecycle }

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// Result describes what happened to one requested path or reference.
type Result struct {
	Ref    string `json:"ref"`
	Action string `json:"action,omitempty"`
	Item   *Item  `json:"item,omitempty"`
	Error  string `json:"error,omitempty"`
	Err    error  `json:"-"` // inspection cause; ledger lookup failures remain retryable
}

// Failed reports whether any result carries an error.
func Failed(results []Result) bool {
	for _, r := range results {
		if r.Error != "" {
			return true
		}
	}
	return false
}
