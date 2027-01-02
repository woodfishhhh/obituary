package lifecycle

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	corefs "github.com/woodfishhhh/obituary/internal/core/fs"
	"github.com/woodfishhhh/obituary/internal/core/guard"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/pathutil"
)

const (
	// WatchEmptyDirMetadataMaxBytes caps ignored OS thumbnail/view metadata
	// files (.DS_Store, Thumbs.db) so disguised large files never look empty.
	WatchEmptyDirMetadataMaxBytes = 1 << 20

	// WatchEmptyDirRepopulatedReason is audited and returned when a tracked
	// recursive empty directory ceases to satisfy INV-17.2.
	WatchEmptyDirRepopulatedReason = "empty-dir-repopulated"
)

// IsEmptyDirWatchItem reports whether it is tracked as a recursive empty leaf directory.
func IsEmptyDirWatchItem(it Item) bool { return isEmptyDirWatchItem(it) }

func isEmptyDirWatchItem(it Item) bool {
	return it.IsDir && it.Source == ledger.SourceWatch && it.Watch != nil && it.Watch.EmptyDir
}

// IsCleanableEmptyDir reports whether realPath satisfies all six INV-17.2
// conditions for recursive empty-directory cleanup under policy p.
func (s *Service) IsCleanableEmptyDir(st *State, p WatchPolicy, watchRoot, realPath, rel string, id Identity) (bool, error) {
	var nested []resolvedNestedPolicy
	if st != nil && p.IsRecursive() {
		var err error
		nested, err = s.resolveNestedWatchPolicies(st.Watches, p, watchRoot)
		if err != nil {
			return false, err
		}
	}
	_, err := s.checkCleanableEmptyDir(st, p, watchRoot, realPath, rel, id, nested)
	if err == nil {
		return true, nil
	}
	var refused *RefusedError
	if errors.As(err, &refused) || errors.Is(err, ErrUnsafe) {
		return false, nil
	}
	return false, err
}

// checkCleanableEmptyDir verifies INV-17.2 and returns the identities of any
// allowed system metadata files (.DS_Store / Thumbs.db) inside the leaf folder.
func (s *Service) checkCleanableEmptyDir(
	st *State,
	p WatchPolicy,
	watchRoot, realPath, rel string,
	id Identity,
	nested []resolvedNestedPolicy,
) ([]Identity, error) {
	if !p.EffectiveCleanEmptyDirs() {
		return nil, &RefusedError{Path: realPath, Reason: WatchRecursiveFilesOnlyReason}
	}
	if err := s.checkCleanableEmptyHeader(st, p, watchRoot, realPath, rel, id, nested); err != nil {
		return nil, err
	}
	return s.scanCleanableEmptyEntries(st, p.ID, realPath, id)
}

func (s *Service) checkCleanableEmptyHeader(
	st *State,
	p WatchPolicy,
	watchRoot, realPath, rel string,
	id Identity,
	nested []resolvedNestedPolicy,
) error {
	base := filepath.Base(realPath)
	if strings.EqualFold(base, ".git") || strings.EqualFold(base, "DwnlData") || strings.EqualFold(base, ".obituary") {
		return &RefusedError{Path: realPath, Reason: WatchEmptyDirRepopulatedReason}
	}
	info, err := os.Lstat(realPath)
	if err != nil {
		return err
	}
	if !info.IsDir() || isLink(info) || isReparse(info) {
		return fmt.Errorf("empty directory candidate is not an ordinary directory: %w", ErrUnsafe)
	}
	if (!p.Identity.SameVolume(id) && !id.SameVolume(p.Identity)) || sameWatchIdentity(id, p.Identity) || samePath(realPath, watchRoot) {
		return &RefusedError{Path: realPath, Reason: WatchEmptyDirRepopulatedReason}
	}
	if err := s.checkCleanableEmptyBoundaries(st, p, realPath, rel, id, nested); err != nil {
		return err
	}
	if reason := s.Guard.ProtectedReason(realPath); reason != "" {
		return &RefusedError{Path: realPath, Reason: reason}
	}
	return nil
}

func (s *Service) checkCleanableEmptyBoundaries(
	st *State,
	p WatchPolicy,
	realPath, rel string,
	id Identity,
	nested []resolvedNestedPolicy,
) error {
	if err := matchNestedWatchPolicy(nested, realPath); err != nil {
		return err
	}
	if st != nil {
		if err := s.checkWatchedFolders(st, realPath, id, true); err != nil {
			return err
		}
	}
	if err := s.checkWatchExclusions(p, realPath, id); err != nil {
		return err
	}
	if err := s.checkWatchIgnoreDirTarget(p, realPath, rel, true); err != nil {
		return err
	}
	if _, err := os.Lstat(filepath.Join(realPath, ".git")); err == nil {
		return &RefusedError{Path: realPath, Reason: "inside nested Git repository"}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func (s *Service) scanCleanableEmptyEntries(st *State, watchID int64, dirPath string, dirID Identity) ([]Identity, error) {
	f, err := s.FS.OpenBurialDirectory(dirPath, dirID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	var metaIDs []Identity
	for {
		entries, readErr := f.ReadDir(32)
		for _, entry := range entries {
			if err := s.Store.Context().Err(); err != nil {
				return nil, err
			}
			cid, err := s.checkCleanableEmptyEntry(st, watchID, dirPath, dirID, entry)
			if err != nil {
				return nil, err
			}
			metaIDs = append(metaIDs, cid)
		}
		if errors.Is(readErr, io.EOF) {
			return metaIDs, nil
		}
		if readErr != nil {
			return nil, readErr
		}
	}
}

func (s *Service) checkCleanableEmptyEntry(
	st *State,
	watchID int64,
	dirPath string,
	dirID Identity,
	entry fs.DirEntry,
) (Identity, error) {
	name := entry.Name()
	if entry.IsDir() {
		return Identity{}, &RefusedError{Path: dirPath, Reason: WatchEmptyDirRepopulatedReason}
	}
	if strings.EqualFold(name, "desktop.ini") || pathutil.IsExplorerMetadata(name) {
		return Identity{}, &RefusedError{Path: dirPath, Reason: WatchEmptyDirRepopulatedReason}
	}
	if strings.EqualFold(name, "Icon\r") {
		return Identity{}, &RefusedError{Path: dirPath, Reason: WatchEmptyDirRepopulatedReason}
	}
	if !guard.IsSystemMetadata(name) {
		return Identity{}, &RefusedError{Path: dirPath, Reason: WatchEmptyDirRepopulatedReason}
	}
	return s.verifyCleanableMetadataFile(st, watchID, dirPath, dirID, filepath.Join(dirPath, name))
}

func (s *Service) verifyCleanableMetadataFile(
	st *State,
	watchID int64,
	dirPath string,
	dirID Identity,
	childPath string,
) (Identity, error) {
	info, err := os.Lstat(childPath)
	if err != nil {
		return Identity{}, err
	}
	if !info.Mode().IsRegular() || isLink(info) || isReparse(info) || info.Size() > WatchEmptyDirMetadataMaxBytes {
		return Identity{}, &RefusedError{Path: dirPath, Reason: WatchEmptyDirRepopulatedReason}
	}
	cid, err := s.identifySingleLinkMetadata(childPath)
	if err != nil {
		if errors.Is(err, ErrUnsafe) {
			return Identity{}, &RefusedError{Path: dirPath, Reason: WatchEmptyDirRepopulatedReason}
		}
		return Identity{}, err
	}
	if !corefs.SameVolume(dirID.Serial, cid.Serial) || cid.RequirePersistent() != nil {
		return Identity{}, &RefusedError{Path: dirPath, Reason: WatchEmptyDirRepopulatedReason}
	}
	if st != nil && (st.FindIdentity(cid) >= 0 || watchExempt(st, watchID, cid) || automaticallyKept(st, cid)) {
		return Identity{}, &RefusedError{Path: dirPath, Reason: WatchEmptyDirRepopulatedReason}
	}
	return cid, nil
}

func (s *Service) identifySingleLinkMetadata(path string) (Identity, error) {
	if inspector, ok := s.FS.(corefs.HardlinkInspector); ok {
		id, mode, links, err := inspector.InspectHardlinks(path)
		if err != nil {
			return Identity{}, err
		}
		if !mode.IsRegular() || links != 1 {
			return Identity{}, ErrUnsafe
		}
		return id, nil
	}
	return s.FS.Identify(path)
}

// verifyMovedEmptyDirGrave runs O(1) verification on an already-isolated grave
// directory right after MovePinned so empty leaf directories can be entombed in
// the same cold snapshot batch without risking missed concurrent child items.
func (s *Service) verifyMovedEmptyDirGrave(st *State, b Burial) error {
	if !b.IsDir || b.Identity == nil {
		return ErrUnsafe
	}
	_, err := s.scanCleanableEmptyEntries(st, b.WatchID, b.Grave, *b.Identity)
	return err
}

func isRepopulatedEmptyDirError(err error) bool {
	var refused *RefusedError
	return errors.As(err, &refused) && refused.Reason == WatchEmptyDirRepopulatedReason
}

func attachWatchRootID(out *Outcome, st *State) {
	if out == nil || st == nil || out.Item.Source != ledger.SourceWatch || out.Item.WatchID == 0 {
		return
	}
	wp := watchByID(st, out.Item.WatchID)
	if !wp.IsRecursive() || wp.Identity == (Identity{}) {
		return
	}
	rootID := wp.Identity.Normalized()
	out.watchRootID = &rootID
}

// withdrawRepopulatedEmptyDir removes a no-longer-empty directory item, strips
// it from any pending aggregated proposal, and queues its audit event inside an
// active ledger transaction.
func (s *Service) withdrawRepopulatedEmptyDir(st *State, it Item, path string) bool {
	idx := st.Index(it.ID)
	if idx < 0 || !isEmptyDirWatchItem(st.Items[idx]) {
		return false
	}
	cur := st.Items[idx]
	if cur.Rev != it.Rev || cur.Identity == nil || it.Identity == nil || *cur.Identity != *it.Identity {
		return false
	}
	dropWatchBurial(st, cur.ID)
	if s.approvedWatchDone != nil {
		s.approvedWatchDone[cur.ID] = true
	}
	dropQuotaProposal(st, cur.ID, cur.Identity)
	st.Items = slices.Delete(st.Items, idx, idx+1)
	queueAudit(st, Event{Time: s.now(), Action: ActionCanceled, ID: cur.ID, Path: path, Detail: WatchEmptyDirRepopulatedReason})
	return true
}

func (s *Service) withdrawRepopulatedEmptyDirItem(it Item, path string) error {
	var event *Event
	err := s.Store.UpdateHot(func(st *State) error {
		idx := st.Index(it.ID)
		if idx < 0 || !isEmptyDirWatchItem(st.Items[idx]) {
			return nil
		}
		cur := st.Items[idx]
		if cur.Rev != it.Rev || cur.Identity == nil || it.Identity == nil || *cur.Identity != *it.Identity {
			return nil
		}
		dropWatchBurial(st, cur.ID)
		dropQuotaProposal(st, cur.ID, cur.Identity)
		st.Items = slices.Delete(st.Items, idx, idx+1)
		event = &Event{Time: s.now(), Action: ActionCanceled, ID: cur.ID, Path: path, Detail: WatchEmptyDirRepopulatedReason}
		return nil
	})
	if err != nil || event == nil {
		return err
	}
	return s.Store.RecordCommitted(*event)
}
