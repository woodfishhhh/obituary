package lifecycle

import (
	"context"
	"io/fs"
	"os"
	"slices"
	"time"

	"github.com/woodfishhhh/obituary/internal/core/guard"
	"github.com/woodfishhhh/obituary/internal/core/internal/fileio"
	"github.com/woodfishhhh/obituary/internal/core/internal/pathcheck"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/core/lifespan"
)

const (
	ActionAdded     = ledger.ActionAdded
	ActionUpdated   = ledger.ActionUpdated
	ActionExtended  = ledger.ActionExtended
	ActionCanceled  = ledger.ActionCanceled
	ActionRetried   = ledger.ActionRetried
	ActionRecycled  = ledger.ActionRecycled
	ActionVanished  = ledger.ActionVanished
	ActionReplaced  = ledger.ActionReplaced
	ActionRefused   = ledger.ActionRefused
	ActionRetry     = ledger.ActionRetry
	ActionSkipped   = ledger.ActionSkipped
	DataOwnerFile   = ledger.DataOwnerFile
	MaxLifespan     = lifespan.MaxLifespan
	maxPendingAudit = ledger.MaxPendingAudit
)

var (
	RetryStopped    = ledger.RetryStopped
	errAuditBacklog = ledger.ErrAuditBacklog
)

type (
	Store                  = ledger.Store
	FileStamp              = ledger.FileStamp
	GraveyardReference     = ledger.GraveyardReference
	ObservationQueueStatus = ledger.ObservationQueueStatus
	Event                  = ledger.Event
	AuditError             = ledger.AuditError
	Guard                  = guard.Guard
	RefusedError           = guard.RefusedError
)

func writeDurably(path string, data []byte) error          { return fileio.WriteDurably(path, data) }
func readShared(path string) ([]byte, error)               { return fileio.ReadShared(path) }
func ReadMetadata(path string) ([]byte, error)             { return readShared(path) }
func WriteMetadata(path string, data []byte) error         { return writeDurably(path, data) }
func VerifyDataOwner(root *os.Root) error                  { return ledger.VerifyDataOwner(root) }
func OwnedLedgerFile(root *os.Root, name string) bool      { return ledger.OwnedLedgerFile(root, name) }
func SetFileSyncForTesting(fn func(*os.File) error) func() { return fileio.SetFileSyncForTesting(fn) }
func BurialPathMatches(buried string, dir bool, path string) bool {
	return ledger.BurialPathMatches(buried, dir, path)
}
func graveyardMayMatch(st *State, path string, id *Identity) bool {
	return ledger.GraveyardMayMatch(st, path, id)
}
func LockFile(path string, exclusive bool) (func(), error) { return ledger.LockFile(path, exclusive) }
func TryLockExclusive(path string) (func(), bool, error)   { return ledger.TryLockExclusive(path) }
func lockFileContext(ctx context.Context, path string, ex bool) (func(), error) {
	return fileio.LockFileContext(ctx, path, ex)
}
func DefaultGuard(home string, keep ...string) Guard        { return guard.DefaultGuard(home, keep...) }
func samePath(a, b string) bool                             { return pathcheck.SamePath(a, b) }
func isInside(child, parent string) bool                    { return pathcheck.IsInside(child, parent) }
func isLink(info fs.FileInfo) bool                          { return pathcheck.IsLink(info) }
func ParseDuration(text string) (time.Duration, error)      { return lifespan.ParseDuration(text) }
func ParseAt(text string, now time.Time) (time.Time, error) { return lifespan.ParseAt(text, now) }
func FormatRemaining(left time.Duration) string             { return lifespan.FormatRemaining(left) }
func OnlyAuditErrors(err error) bool                        { return ledger.OnlyAuditErrors(err) }
func HasAuditWarning(err error) bool                        { return ledger.HasAuditWarning(err) }
func commitFailed(err error) bool                           { return err != nil && !OnlyAuditErrors(err) }
func requireAuditSpace(st *State) error                     { return ledger.RequireAuditSpace(st) }
func pendingAuditCount(st *State) int                       { return ledger.PendingAuditCount(st) }
func queueAudit(st *State, event Event)                     { ledger.QueueAudit(st, event) }
func explicitlyApproved(p WatchPolicy) bool                 { return ledger.ExplicitlyApproved(p) }
func proposeWatch(st *State, p WatchPolicy, now time.Time)  { ledger.ProposeWatch(st, p, now) }
func proposeWatchWithOptions(st *State, p WatchPolicy, now time.Time, applyToExisting bool) {
	ledger.ProposeWatchWithOptions(st, p, now, applyToExisting)
}

func reviseScope(p *WatchPolicy) {
	approved := explicitlyApproved(*p)
	p.Rev++
	if approved {
		p.ApprovedRev = p.Rev
	}
}

func (s *Service) auditBatch(dryRun bool) (*Service, func() error) {
	if dryRun {
		return s, func() error { return nil }
	}
	store, finish, created := s.Store.BeginAuditBatch()
	if !created {
		return s, finish
	}
	s = s.WithContext(s.Store.Context())
	s.Store = store
	return s, finish
}

func (s *Service) MarkReceiptsTold(ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	return s.Store.UpdateHot(func(st *State) error {
		for i := range st.AutoReceipts {
			if slices.Contains(ids, st.AutoReceipts[i].ID) {
				st.AutoReceipts[i].Told = true
			}
		}
		return nil
	})
}

func (s *Service) forgetAutoReceipt(st *State, it Item) {
	r, ok := st.AutoReceipt(it.ID)
	if !ok {
		return
	}
	st.AutoReceipts = slices.DeleteFunc(st.AutoReceipts, func(old AutoReceipt) bool { return old.ID == it.ID })
	if it.Kind == KindContainer && it.Container != nil {
		rememberRejectedLeftovers(st, Proposal{Project: r.Project, Session: r.Session,
			Candidates: []Candidate{{Kind: KindContainer, Container: it.Container, Path: it.Path}}}, s.now())
	} else if it.IsExternal() && it.External != nil {
		rememberRejectedLeftovers(st, Proposal{Project: r.Project, Session: r.Session,
			Candidates: []Candidate{{Kind: it.Kind, External: it.External, Path: it.Path}}}, s.now())
	}
}
