package lifecycle

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	corefs "github.com/woodfishhhh/obituary/internal/core/fs"
	"github.com/woodfishhhh/obituary/internal/pathutil"
)

// tryPOSIXAnchoredRestoreParent implements Fail-Closed POSIX parent directory
// reconstruction strictly beneath a verified recursive watch-policy root anchor
// (b.WatchRootID != nil). Non-recursive records (WatchRootID == nil) never enter
// this path and retain full original inode verification unchanged.
func (s *Service) tryPOSIXAnchoredRestoreParent(b Burial, dest, dir string) (*restoreParentChain, bool, error) {
	if runtime.GOOS == "windows" || b.WatchRootID == nil {
		return nil, false, nil
	}
	ordered, records, err := orderedRestoreParents(b, dir)
	if err != nil {
		return nil, true, err
	}
	k, anchorIdx, err := s.locateVerifiedPOSIXPrefix(b, ordered)
	if err != nil {
		return nil, true, err
	}
	if k == len(ordered)-1 {
		return nil, false, nil
	}
	if err := s.validatePOSIXRebuildSuffix(ordered, k, anchorIdx); err != nil {
		return nil, true, err
	}
	builder, ok := s.FS.(corefs.RestoreParentAnchorBuilder)
	if !ok {
		return nil, true, changedRestoreParent(dir, nil)
	}
	return s.buildPOSIXAnchoredChain(dest, dir, builder, records, k)
}

func orderedRestoreParents(b Burial, dir string) ([]BurialParent, []corefs.RestoreParentRecord, error) {
	if b.WatchRootID == nil || b.WatchRootID.RequirePersistent() != nil || len(b.Parents) == 0 {
		return nil, nil, fmt.Errorf("original parent chain is incomplete: %w", ErrUnsafe)
	}
	var dirs []string
	for cur := dir; ; cur = pathutil.Parent(cur) {
		dirs = append(dirs, cur)
		if pathutil.Parent(cur) == cur {
			break
		}
	}
	if len(b.Parents) != len(dirs) {
		return nil, nil, fmt.Errorf("original parent chain is incomplete: %w", ErrUnsafe)
	}
	ordered := make([]BurialParent, len(b.Parents))
	records := make([]corefs.RestoreParentRecord, len(b.Parents))
	for i := range b.Parents {
		p := b.Parents[len(b.Parents)-1-i]
		if filepath.Clean(p.Path) != dirs[len(dirs)-1-i] {
			return nil, nil, fmt.Errorf("original parent chain is incomplete: %w", ErrUnsafe)
		}
		ordered[i] = p
		records[i] = corefs.RestoreParentRecord{Path: p.Path, Identity: p.Identity, Reparse: p.Reparse}
	}
	return ordered, records, nil
}

func (s *Service) locateVerifiedPOSIXPrefix(b Burial, ordered []BurialParent) (prefixEnd, anchorIdx int, err error) {
	wantAnchor := b.WatchRootID.Normalized()
	anchorIdx = -1
	for i, p := range ordered {
		if p.Identity.Normalized() == wantAnchor {
			anchorIdx = i
			break
		}
	}
	if anchorIdx < 0 {
		return -1, -1, changedRestoreParent(ordered[len(ordered)-1].Path, &ordered[len(ordered)-1])
	}
	prefixEnd = -1
	for i := range ordered {
		p := &ordered[i]
		matched, checkErr := s.posixParentMatchesRecorded(p)
		if checkErr != nil {
			return -1, anchorIdx, checkErr
		}
		if !matched {
			break
		}
		prefixEnd = i
	}
	return prefixEnd, anchorIdx, nil
}

func (s *Service) posixParentMatchesRecorded(recorded *BurialParent) (bool, error) {
	info, err := os.Lstat(recorded.Path)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("inspect original parent %s: %w", recorded.Path, err)
	}
	if isReparse(info) != recorded.Reparse {
		return false, nil
	}
	if !recorded.Reparse && !info.IsDir() {
		return false, nil
	}
	id, err := s.FS.IdentifyFollowing(recorded.Path)
	if err != nil {
		return false, err
	}
	return restoreParentIdentityMatches(recorded, id), nil
}

func (s *Service) validatePOSIXRebuildSuffix(ordered []BurialParent, prefixEnd, anchorIdx int) error {
	if prefixEnd < anchorIdx {
		failed := ordered[prefixEnd+1]
		return changedRestoreParent(failed.Path, &failed)
	}
	suffixLen := len(ordered) - 1 - prefixEnd
	if suffixLen <= 0 || suffixLen > HardRecursiveMaxDepth {
		failed := ordered[prefixEnd+1]
		return changedRestoreParent(failed.Path, &failed)
	}
	for j := prefixEnd + 1; j < len(ordered); j++ {
		rec := ordered[j]
		if rec.Reparse {
			return changedRestoreParent(rec.Path, &rec)
		}
		if reason := s.Guard.ProtectedReason(rec.Path); reason != "" {
			return &RefusedError{Path: rec.Path, Reason: reason}
		}
		if info, err := os.Lstat(rec.Path); err == nil {
			if info.Mode().IsRegular() {
				return occupiedRestoreParent(rec.Path, nil)
			}
			if isReparse(info) || !info.IsDir() {
				return &corefs.RestoreParentError{Kind: "link", Path: rec.Path, Cause: ErrUnsafe}
			}
		} else if !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

func (s *Service) buildPOSIXAnchoredChain(
	dest, dir string,
	builder corefs.RestoreParentAnchorBuilder,
	records []corefs.RestoreParentRecord,
	prefixEnd int,
) (*restoreParentChain, bool, error) {
	parent, err := builder.VerifyAndOpenRestorePrefix(records[:prefixEnd+1])
	if err != nil {
		return nil, true, restorePreparationError(records[prefixEnd].Path, err)
	}
	chain := &restoreParentChain{RestoreParent: parent, parents: []RestoreParent{parent}}
	rebuiltIDs := make([]Identity, 0, len(records)-1-prefixEnd)
	for j := prefixEnd + 1; j < len(records); j++ {
		name := filepath.Base(records[j].Path)
		child, err := s.FS.MkdirRestoreParent(parent, name)
		if err != nil {
			return chain, true, err
		}
		chain.parents = append(chain.parents, child)
		chain.RestoreParent = child
		parent = child
		if reason := s.Guard.ProtectedReason(child.Path()); reason != "" {
			return chain, true, &RefusedError{Path: child.Path(), Reason: reason}
		}
		rebuiltIDs = append(rebuiltIDs, child.Identity())
	}
	if err := s.checkRebuiltRestoreParent(dest, dir, parent, builder, records, prefixEnd, rebuiltIDs); err != nil {
		return chain, true, err
	}
	if p, ok := parent.(interface{ BeforeRestoreRename(func() error) }); ok {
		p.BeforeRestoreRename(func() error {
			return restorePreparationError(dir, s.checkRebuiltRestoreParent(dest, dir, parent, builder, records, prefixEnd, rebuiltIDs))
		})
	}
	return chain, true, nil
}

func (s *Service) checkRebuiltRestoreParent(
	dest, dir string,
	parent RestoreParent,
	builder corefs.RestoreParentAnchorBuilder,
	records []corefs.RestoreParentRecord,
	prefixEnd int,
	rebuiltIDs []Identity,
) error {
	if err := builder.VerifyRestoreParentChainWithRebuilt(records, prefixEnd, rebuiltIDs); err != nil {
		return err
	}
	pinned := parent.Identity()
	lastRebuilt := rebuiltIDs[len(rebuiltIDs)-1]
	if pinned.Serial != lastRebuilt.Serial || pinned.FileID != lastRebuilt.FileID {
		return &corefs.RestoreParentError{Kind: "pinned", Path: dir, Cause: ErrUnsafe}
	}
	path := filepath.Join(parent.Path(), filepath.Base(dest))
	if reason := s.Guard.ProtectedReason(path); reason != "" {
		return &RefusedError{Path: path, Reason: reason}
	}
	return nil
}
