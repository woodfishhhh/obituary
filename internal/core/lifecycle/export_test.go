package lifecycle

import (
	"os"
	"testing"
	"time"

	"github.com/woodfishhhh/obituary/internal/core/internal/fileio"
)

func init() { fileio.SyncFile = func(*os.File) error { return nil } }

// RequireFsync is only available in core's test binary. Like SetReplacementSync,
// it is for serial tests: callers and their subtests must not use t.Parallel.
// The core suite is serial, including all recovery and flush-failure tests.
func RequireFsync(t *testing.T) {
	t.Helper()
	previous := fileio.SyncFile
	fileio.SyncFile = (*os.File).Sync
	t.Cleanup(func() { fileio.SyncFile = previous })
}

func SyncFileForTesting(file *os.File) error { return fileio.SyncFile(file) }

func ObserveStoreLocks(s *Store, fn func(time.Duration)) { *s = s.WithLockObserver(fn) }

func ReserveBuryIdentity(s *Service, id Identity) (Item, error) {
	return s.reserveBuryItem(&candidate{identity: id})
}

func ReserveBuryIdentities(s *Service, items []Item) ([]Item, error) {
	batch := make([]burialRequest, len(items))
	for i, it := range items {
		batch[i].candidate = &candidate{path: it.Path, identity: *it.Identity, isDir: it.IsDir}
	}
	_, err := s.reserveBuryBatch(batch, false, "", "cli")
	var reserved []Item
	for _, request := range batch {
		reserved = append(reserved, request.item)
	}
	return reserved, err
}

func CommitSweepOutcome(s *Service, o Outcome) error { return s.commit(o) }

func CommitContainerRetry(s *Service, o Outcome) error { return s.commitContainerRetry(o) }

func CheckWatchDownload(path string) error { return checkWatchDownload(path) }

func ObserveWatchTree(s *Service, path string, id Identity, isDir, hold bool) (WatchSnapshot, func(), error) {
	return s.observeWatch(path, id, isDir, hold)
}

func SpareRestoredWatch(st *State, b Burial) { spareRestoredWatch(st, b, b.Path, time.Time{}) }

func GitVerificationBudget(elapsed time.Duration) time.Duration {
	return gitVerificationBudget(elapsed)
}

func SetBeforePurgeDelete(s *Service, fn func()) func() {
	previous := s.beforePurgeDelete
	s.beforePurgeDelete = fn
	return func() { s.beforePurgeDelete = previous }
}

func PurgeVerified(s *Service, b Burial) error { return s.purgeVerified(b) }

func SameDirectory(s *Service, a, b string) (bool, error) { return s.sameDirectory(a, b) }

func WriteRestoreIntent(b Burial, parent RestoreParent, name string) error {
	return writeRestoreIntent(b, parent, name)
}

func PendingBurialRetry(s *Service, st State, path string) string {
	return s.pendingBurialRetry(st, path)
}

func SetReplacementSync(fn func(*os.File) error) func() {
	previous := fileio.SyncReplacement
	fileio.SyncReplacement = fn
	return func() { fileio.SyncReplacement = previous }
}

// GraveyardRoot exposes graveyardRoot to the external tests.
func GraveyardRoot(s *Service, path string) string { return s.graveyardRoot(path) }

func GraveyardRoots(s *Service, st State) []string { return s.graveyardRoots(st) }

func CheckGraveyardOwner(s *Service, root string, create bool) error {
	return s.checkGraveyardOwner(root, create)
}

func ScanGraveyardRoot(s *Service, root string) ([]PendingGrave, error) {
	return s.scanGraveyardRoots(State{}, s.resolveMissingGraveyardRoots(nil, []string{root}))
}

func ScanManifests(s *Service, st State) ([]PendingGrave, error) { return s.scanManifests(st) }

// Return the operation's containment check with its initial root snapshot.
func GraveyardContainment(s *Service, root string) func(string) bool {
	roots := s.resolveMissingGraveyardRoots(nil, []string{root})
	return func(path string) bool { return s.insideGraveyard(roots, path) }
}

func PendingGraveSnapshot(s *Service, st State) ([]PendingGrave, error) { return s.pendingGraves(st) }

// SetBurialStep installs the interruption seam and returns its cleanup.
func SetBurialStep(s *Service, fn func(string) error) func() {
	previous := s.afterBurialStep
	s.afterBurialStep = fn
	return func() { s.afterBurialStep = previous }
}

func SetAfterManifest(s *Service, fn func()) func() {
	return SetBurialStep(s, func(step string) error {
		if step == "manifest" {
			fn()
		}
		return nil
	})
}

func RecoverManifestsCachedState(s *Service) (*State, error) {
	r, err := s.recoverManifests()
	return r.state, err
}

func PrepareRestoreParent(s *Service, b Burial) (*restoreParentChain, error) {
	return s.prepareRestoreParent(b, b.Path)
}

// SetWatchIgnoreWalkLimit lowers the IgnoreDirs probe budget in tests.
func SetWatchIgnoreWalkLimit(t *testing.T, limit int) {
	t.Helper()
	before := watchIgnoreWalkLimit
	watchIgnoreWalkLimit = limit
	t.Cleanup(func() { watchIgnoreWalkLimit = before })
}

func SetPOSIXWatchFileForTesting(t *testing.T, fn func(Item) bool) {
	t.Helper()
	prev := isPOSIXWatchFile
	isPOSIXWatchFile = fn
	t.Cleanup(func() { isPOSIXWatchFile = prev })
}

func RecordWatchBatchOutcomeForTesting(s *Service, res *ProposalResult, out Outcome) {
	recordWatchBatchOutcome(s, res, out)
}

func IsMissingPathErrorForTest(err error) bool {
	return isMissingPathError(err)
}

func RecordQuotaOverflowWithWatchDone(s *Service, item Item, path string, itemBytes int64, reason string) (proposalID int64, done bool, err error) {
	tx := *s
	tx.approvedWatchDone = make(map[int64]bool)
	proposalID, err = tx.recordQuotaOverflow(item, path, itemBytes, reason)
	return proposalID, tx.approvedWatchDone[item.ID], err
}
