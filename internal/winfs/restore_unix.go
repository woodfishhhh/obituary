//go:build linux || darwin

package winfs

import (
	"fmt"
	"os"
	"path/filepath"

	corefs "github.com/woodfishhhh/obituary/internal/core/fs"
	"golang.org/x/sys/unix"
)

const (
	restoreFollowFlags   = restoreParentAccess | unix.O_DIRECTORY | unix.O_CLOEXEC
	pinnedDirectoryFlags = unix.O_DIRECTORY | unix.O_NOFOLLOW | unix.O_CLOEXEC
	restoreParentFlags   = restoreParentAccess | pinnedDirectoryFlags
)

type restoreParent struct {
	file      *os.File
	path      string
	id        corefs.Identity
	created   bool
	checkPath func() error
}

func (p *restoreParent) BeforeRestoreRename(check func() error) { p.checkPath = check }

func (p *restoreParent) Close() error              { return p.file.Close() }
func (p *restoreParent) Path() string              { return p.path }
func (p *restoreParent) Identity() corefs.Identity { return p.id }
func (p *restoreParent) fd() int                   { return int(p.file.Fd()) }

// Open the pinned directory itself for enumeration, even if its pathname has moved.
func (p *restoreParent) openReadable() (*os.File, error) {
	fd, err := unix.Openat(p.fd(), ".", unix.O_RDONLY|pinnedDirectoryFlags, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(fd), p.path), nil
}

func (p *restoreParent) Rollback() error {
	if p.created {
		// POSIX cannot unlink a directory by its creation fd. A pathname
		// recheck followed by unlinkat could remove somebody else's directory.
		return fmt.Errorf("new restore parent retained at %s; inspect and remove it manually if empty", p.path)
	}
	return nil
}

func (fs FS) OpenRestoreParent(path string) (corefs.RestoreParent, error) {
	fd, err := unix.Open(path, restoreParentFlags, 0)
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(fd), path)
	st, err := fs.statAt(fd, "")
	if err != nil {
		f.Close()
		return nil, err
	}
	id, err := identity(&st, path)
	if err != nil {
		f.Close()
		return nil, err
	}
	real, err := Canonical(path)
	if err != nil {
		f.Close()
		return nil, err
	}
	back, err := fs.Identify(real)
	if err != nil || back != id {
		f.Close()
		return nil, &corefs.RestoreParentError{Kind: "pinned", Path: path, Cause: corefs.ErrUnsafe}
	}
	return &restoreParent{file: f, path: real, id: id}, nil
}

func (fs FS) MkdirRestoreParent(parent corefs.RestoreParent, name string) (corefs.RestoreParent, error) {
	return fs.mkdirRestoreParent(parent, name, restoreParentAccess, 0755)
}

func (fs FS) mkdirRestoreParent(parent corefs.RestoreParent, name string, access int, mode uint32) (corefs.RestoreParent, error) {
	p, ok := parent.(*restoreParent)
	if !ok || !singleName(name) {
		return nil, fmt.Errorf("invalid restore parent or filename: %w", corefs.ErrUnsafe)
	}
	err := unix.Mkdirat(p.fd(), name, mode)
	created := err == nil
	if err != nil && !os.IsExist(err) {
		return nil, err
	}
	fd, err := unix.Openat(p.fd(), name, access|pinnedDirectoryFlags, 0)
	if err != nil {
		return nil, err
	}
	path := filepath.Join(p.path, name)
	f := os.NewFile(uintptr(fd), path)
	id, err := fs.verifyCreatedRestoreDir(fd, p.id.Serial, path, created)
	if err != nil {
		f.Close()
		return nil, err
	}
	return &restoreParent{file: f, path: path, id: id, created: created}, nil
}

func (fs FS) verifyCreatedRestoreDir(fd int, parentSerial uint64, path string, created bool) (corefs.Identity, error) {
	st, err := fs.statAt(fd, "")
	if err != nil {
		return corefs.Identity{}, err
	}
	if st.Mode&unix.S_IFMT != unix.S_IFDIR {
		return corefs.Identity{}, fmt.Errorf("restore parent is not a directory: %w", corefs.ErrUnsafe)
	}
	id, err := identity(&st, path)
	if err != nil {
		return corefs.Identity{}, err
	}
	if id.Serial != parentSerial {
		return corefs.Identity{}, fmt.Errorf("restore parent crossed filesystem boundary: %w", corefs.ErrUnsafe)
	}
	if !created && os.Geteuid() != 0 && st.Uid != uint32(os.Geteuid()) {
		return corefs.Identity{}, fmt.Errorf("existing restore parent is owned by uid %d: %w", st.Uid, corefs.ErrUnsafe)
	}
	if err := restoreParentPathMatches(fd, path); err != nil {
		return corefs.Identity{}, fmt.Errorf("%w: %w", err, corefs.ErrUnsafe)
	}
	return id, nil
}

// FindRestoredIn supplies a spelling, never an identity assertion. The pinned
// parent and each candidate must still match the durable restore intent.
func (fs FS) FindRestoredIn(path string, parent, source corefs.Identity) (string, error) {
	if err := parent.RequirePersistent(); err != nil {
		return "", err
	}
	real, err := fs.Resolve(path)
	if err != nil {
		return "", fmt.Errorf("cannot locate recorded restore parent: %w", err)
	}
	opened, err := fs.OpenRestoreParent(real)
	if err != nil {
		return "", err
	}
	defer opened.Close()
	p := opened.(*restoreParent)
	if !parent.Matches(p.id) {
		return "", fmt.Errorf("recorded restore parent is no longer at %s; identity lookup is unavailable; retain record", path)
	}
	return fs.findRestoredChild(p, source)
}

func (fs FS) FindRestored(parent, source corefs.Identity) (string, error) {
	return fs.FindRestoredIn(parent.Volume, parent, source)
}

func (fs FS) findRestoredChild(parent *restoreParent, source corefs.Identity) (string, error) {
	dir, err := parent.openReadable()
	if err != nil {
		return "", err
	}
	defer dir.Close()
	entries, err := dir.ReadDir(-1)
	if err != nil {
		return "", err
	}
	for _, entry := range entries {
		fd, _, err := fs.pinMoveSource(parent, entry.Name(), source)
		if err != nil {
			continue
		}
		unix.Close(fd)
		if path := fs.verifiedChildPath(parent, entry.Name(), source); path != "" {
			return path, nil
		}
	}
	// A failed candidate inspection cannot prove absence of the inode.
	return "", fmt.Errorf("restored object could not be verified in its recorded parent; retain record")
}

func (fs FS) RestoreParentPath(path string) (string, error) {
	fd, err := unix.Open(path, restoreParentFlags, 0)
	if err != nil {
		return "", err
	}
	defer unix.Close(fd)
	return restoreParentPath(fd, path)
}

func (fs FS) VerifyRestoreParentChain(records []corefs.RestoreParentRecord) error {
	if len(records) == 0 {
		return nil
	}
	ordered := make([]corefs.RestoreParentRecord, len(records))
	for i, record := range records {
		ordered[len(records)-1-i] = record
	}
	fd, _, _, err := fs.openVerifiedRestorePrefixFD(ordered)
	if err != nil {
		return err
	}
	unix.Close(fd)
	return nil
}

// VerifyAndOpenRestorePrefix verifies ordered[0..len-1] from root via handle
// traversal (openat O_DIRECTORY|O_NOFOLLOW|O_CLOEXEC) and transfers the final
// pinned directory fd directly as a RestoreParent with zero TOCTOU reopen gap.
func (fs FS) VerifyAndOpenRestorePrefix(ordered []corefs.RestoreParentRecord) (corefs.RestoreParent, error) {
	if len(ordered) == 0 {
		return nil, restoreParentChainError("", corefs.ErrUnsafe)
	}
	fd, lastID, reparseAncestor, err := fs.openVerifiedRestorePrefixFD(ordered)
	if err != nil {
		return nil, err
	}
	lastPath := ordered[len(ordered)-1].Path
	resolved, err := restoreParentPath(fd, lastPath)
	if err != nil {
		unix.Close(fd)
		return nil, restoreParentChainError(lastPath, err)
	}
	if reparseAncestor {
		if real, canonErr := Canonical(lastPath); canonErr == nil {
			resolved = real
		}
	}
	return &restoreParent{file: os.NewFile(uintptr(fd), resolved), path: resolved, id: lastID}, nil
}

// VerifyRestoreParentChainWithRebuilt verifies ordered[0..anchorEndIdx] against
// recorded identities and ordered[anchorEndIdx+1..] against rebuiltIDs via
// openat(O_NOFOLLOW|O_DIRECTORY), asserting same Serial and exact Identity.
func (fs FS) VerifyRestoreParentChainWithRebuilt(ordered []corefs.RestoreParentRecord, anchorEndIdx int, rebuiltIDs []corefs.Identity) error {
	if anchorEndIdx < 0 || anchorEndIdx >= len(ordered) || len(rebuiltIDs) != len(ordered)-1-anchorEndIdx {
		return restoreParentChainError("", corefs.ErrUnsafe)
	}
	fd, prevID, reparseAncestor, err := fs.openVerifiedRestorePrefixFD(ordered[:anchorEndIdx+1])
	if err != nil {
		return err
	}
	defer func() { unix.Close(fd) }()
	for j, wantID := range rebuiltIDs {
		idx := anchorEndIdx + 1 + j
		record := ordered[idx]
		if record.Reparse || filepath.Dir(record.Path) != ordered[idx-1].Path {
			return restoreParentChainError(record.Path, corefs.ErrUnsafe)
		}
		child, childID, err := fs.verifyRebuiltRestoreChild(fd, prevID.Serial, record, wantID, reparseAncestor)
		if err != nil {
			return err
		}
		unix.Close(fd)
		fd, prevID = child, childID
	}
	return nil
}

func (fs FS) openVerifiedRestorePrefixFD(ordered []corefs.RestoreParentRecord) (int, corefs.Identity, bool, error) {
	fd, lastID, err := fs.openRestorePrefixRoot(ordered[0])
	if err != nil {
		return -1, corefs.Identity{}, false, err
	}
	reparseAncestor := false
	for i := 1; i < len(ordered); i++ {
		record := ordered[i]
		if filepath.Dir(record.Path) != ordered[i-1].Path {
			unix.Close(fd)
			return -1, corefs.Identity{}, false, restoreParentChainError(record.Path, corefs.ErrUnsafe)
		}
		child, childID, err := fs.verifyRestoreParentChild(fd, record, reparseAncestor)
		if err != nil {
			unix.Close(fd)
			return -1, corefs.Identity{}, false, err
		}
		unix.Close(fd)
		fd, lastID = child, childID
		reparseAncestor = reparseAncestor || record.Reparse
	}
	return fd, lastID, reparseAncestor, nil
}

func (fs FS) openRestorePrefixRoot(record corefs.RestoreParentRecord) (int, corefs.Identity, error) {
	root := filepath.Clean(record.Path)
	if !filepath.IsAbs(root) || record.Reparse {
		return -1, corefs.Identity{}, &corefs.RestoreParentError{Kind: "link", Path: record.Path, Cause: corefs.ErrUnsafe}
	}
	if root != string(filepath.Separator) {
		if real, err := Canonical(root); err != nil || filepath.Clean(real) != root {
			return -1, corefs.Identity{}, &corefs.RestoreParentError{Kind: "link", Path: record.Path, Cause: corefs.ErrUnsafe}
		}
	}
	fd, err := unix.Open(root, restoreParentFlags, 0)
	if err != nil {
		return -1, corefs.Identity{}, restoreParentChainError(record.Path, err)
	}
	lastID, err := fs.verifyRestoreParentHandleID(fd, record)
	if err == nil && filepath.Clean(lastID.Volume) != root {
		err = restoreParentChainError(record.Path, corefs.ErrUnsafe)
	}
	if err == nil && root != string(filepath.Separator) {
		if pathErr := restoreParentPathMatches(fd, root); pathErr != nil {
			err = restoreParentChainError(record.Path, pathErr)
		}
	}
	if err != nil {
		unix.Close(fd)
		return -1, corefs.Identity{}, err
	}
	return fd, lastID, nil
}

func (fs FS) verifyRebuiltRestoreChild(fd int, parentSerial uint64, record corefs.RestoreParentRecord, wantID corefs.Identity, reparseAncestor bool) (int, corefs.Identity, error) {
	name := filepath.Base(record.Path)
	child, err := unix.Openat(fd, name, restoreParentFlags, 0)
	if err != nil {
		return -1, corefs.Identity{}, restoreParentChainError(record.Path, err)
	}
	childStat, err := fs.statAt(child, "")
	if err == nil && childStat.Mode&unix.S_IFMT != unix.S_IFDIR {
		err = corefs.ErrUnsafe
	}
	var got corefs.Identity
	if err == nil {
		got, err = identity(&childStat, record.Path)
	}
	if err == nil && (got.Serial != parentSerial || !restoreIdentityMatches(wantID, got)) {
		err = corefs.ErrUnsafe
	}
	if err == nil && !reparseAncestor {
		err = restoreParentPathMatches(child, record.Path)
	}
	if err != nil {
		unix.Close(child)
		return -1, corefs.Identity{}, restoreParentChainError(record.Path, err)
	}
	return child, got, nil
}

func (fs FS) verifyRestoreParentChild(fd int, record corefs.RestoreParentRecord, reparseAncestor bool) (int, corefs.Identity, error) {
	name := filepath.Base(record.Path)
	st, err := fs.statAt(fd, name)
	if err != nil {
		return -1, corefs.Identity{}, restoreParentChainError(record.Path, err)
	}
	isLink := st.Mode&unix.S_IFMT == unix.S_IFLNK
	if isLink != record.Reparse {
		return -1, corefs.Identity{}, &corefs.RestoreParentError{Kind: "link", Path: record.Path, Cause: corefs.ErrUnsafe}
	}
	if record.Reparse {
		id, err := fs.IdentifyFollowing(record.Path)
		if err != nil {
			return -1, corefs.Identity{}, restoreParentChainError(record.Path, err)
		}
		if !restoreIdentityMatches(record.Identity, id) {
			return -1, corefs.Identity{}, restoreParentChainError(record.Path, corefs.ErrUnsafe)
		}
		child, err := unix.Openat(fd, name, restoreFollowFlags, 0)
		if err != nil {
			return -1, corefs.Identity{}, restoreParentChainError(record.Path, err)
		}
		return child, id, nil
	}
	child, err := unix.Openat(fd, name, restoreParentFlags, 0)
	if err != nil {
		return -1, corefs.Identity{}, restoreParentChainError(record.Path, err)
	}
	var id corefs.Identity
	childStat, err := fs.statAt(child, "")
	if err == nil && childStat.Mode&unix.S_IFMT != unix.S_IFDIR {
		err = corefs.ErrUnsafe
	}
	if err == nil {
		id, err = identity(&childStat, record.Path)
		if err == nil && !restoreIdentityMatches(record.Identity, id) {
			err = corefs.ErrUnsafe
		} else if err == nil && !reparseAncestor {
			err = restoreParentPathMatches(child, record.Path)
		}
	}
	if err != nil {
		unix.Close(child)
		return -1, corefs.Identity{}, restoreParentChainError(record.Path, err)
	}
	return child, id, nil
}

func (fs FS) verifyRestoreParentHandleID(fd int, record corefs.RestoreParentRecord) (corefs.Identity, error) {
	st, err := fs.statAt(fd, "")
	if err != nil {
		return corefs.Identity{}, restoreParentChainError(record.Path, err)
	}
	if st.Mode&unix.S_IFMT != unix.S_IFDIR || record.Reparse {
		return corefs.Identity{}, &corefs.RestoreParentError{Kind: "link", Path: record.Path, Cause: corefs.ErrUnsafe}
	}
	id, err := identity(&st, record.Path)
	if err != nil {
		return corefs.Identity{}, restoreParentChainError(record.Path, err)
	}
	if !restoreIdentityMatches(record.Identity, id) {
		return corefs.Identity{}, restoreParentChainError(record.Path, corefs.ErrUnsafe)
	}
	return id, nil
}

func restoreIdentityMatches(want, got corefs.Identity) bool {
	return want.RequirePersistent() == nil && got.RequirePersistent() == nil && want.Matches(got)
}

func restoreParentChainError(path string, err error) error {
	return &corefs.RestoreParentError{Kind: "unverified", Path: path, Cause: err}
}
