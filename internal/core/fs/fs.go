package fs

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"
)

var (
	// ErrNotFound means a file system object definitely does not exist.
	ErrNotFound = errors.New("not found")
	// ErrUnsupported preserves tracked entries when a platform cannot honor FS.
	ErrUnsupported = errors.New("operation is not supported on this platform")
	// ErrUnsafe means the object exists but cannot be handled safely (for
	// example it has several hard links, or its name cannot be represented).
	ErrUnsafe = errors.New("unsafe to recycle")
)

// FS is the file system access Obituary needs; the Windows implementation
// lives in internal/winfs and tests substitute their own.
type FS interface {
	// OpenBurialDirectory opens an ordinary directory and verifies its identity on the enumeration handle.
	OpenBurialDirectory(path string, want Identity) (fs.ReadDirFile, error)
	// BurialEntry identifies the literal enumerated name and reports whether to descend.
	BurialEntry(parent fs.ReadDirFile, path string, dir Identity) (Identity, bool, error)
	// PurgeGrave removes a verified grave without crossing filesystem boundaries.
	PurgeGrave(path string, want Identity, plan PurgePlan) error
	// NewDirectoryChanges creates a synchronous namespace-change check for a large burial scan.
	NewDirectoryChanges(root string) (DirectoryChanges, error)
	// Inspect identifies the literal name and reads its type from the same handle.
	Inspect(path string) (Identity, fs.FileMode, error)
	// Identify returns the identity of the object at path (without following
	// links). Files with several hard links yield an error wrapping ErrUnsafe.
	Identify(path string) (Identity, error)
	// ObserveWatch reads identity, size and mtime on one handle. With hold set,
	// writers are excluded until release; sharing/metadata failures retry.
	ObserveWatch(path string, hold bool) (WatchSnapshot, func(), error)
	// CheckWatchClosed checks open descriptors for this POSIX file. Explicit
	// approval accepts incomplete process information, never a known open file.
	CheckWatchClosed(path string, id Identity, approved bool) error
	// IdentifyFollowing and Resolve inspect destination ancestors, following
	// reparse points, so resurrection can compare the original parent objects.
	IdentifyFollowing(path string) (Identity, error)
	Resolve(path string) (string, error)
	// LongPath expands existing 8.3 names without resolving lexical junctions;
	// a missing suffix retains its original spelling. Complete is false when
	// an existing ordinary component could not be expanded; never mark such
	// a burial's names as verified long names.
	LongPath(path string) (expanded string, complete bool, err error)
	// SameName compares individual spellings using Windows ordinal case rules,
	// distinguishing an 8.3 alias from a casing change without Unicode folding.
	SameName(a, b string) (bool, error)
	// Locate returns the current path of the object: ErrNotFound if it is
	// gone, ErrUnsafe if it cannot be handled, other errors if unknown.
	Locate(id Identity) (string, error)
	// Recycle moves path to the Recycle Bin after confirming it is still the
	// object want. It must fail rather than delete permanently.
	Recycle(path string, want Identity) error
	// MovePinned never replaces anything at to; its parent must exist on the
	// same volume. Windows verifies and renames through the source handle.
	// POSIX pins both parents, renames without replacement, then verifies the
	// moved identity, type and link count. A mismatch is renamed back without
	// replacement; failed rollback returns MoveMismatchError with Retained set,
	// requiring permanent quarantine rather than purge or successful burial.
	MovePinned(path string, want Identity, to string) error
	// OpenRestoreParent pins a non-reparse directory. Its identity is queried
	// on that handle, for comparison with the checked lexical parent path.
	OpenRestoreParent(path string) (RestoreParent, error)
	// MkdirRestoreParent creates or opens one ordinary child of a pinned parent,
	// without following a concurrently introduced reparse point.
	MkdirRestoreParent(parent RestoreParent, name string) (RestoreParent, error)
	// FindRestored verifies the source identity and its direct parent's identity
	// together, returning the actual location for interrupted-restore recovery.
	// POSIX callers supply the recorded parent spelling through FindRestoredIn;
	// a parent moved away from that spelling cannot be located by inode alone.
	FindRestored(parent, source Identity) (string, error)
	// MovePinnedInto renames through that parent handle and returns the source
	// handle's verified final path. An empty path with nil error means the move
	// succeeded but its final spelling is unavailable; callers audit a fallback.
	// POSIX uses MovePinned's move-then-verify policy with this pinned parent.
	MovePinnedInto(path string, want Identity, parent RestoreParent, name string) (string, error)
	// MakeGrave creates dir and fails if it already exists, creating its
	// parents and hiding a per-volume `.obituary` folder.
	MakeGrave(dir string) error
	// RealPath resolves path's real location: short names expanded, links
	// in parent folders resolved, the last component not followed.
	RealPath(path string) (string, error)
}

// RestoreParent owns a destination directory handle until Close.
type RestoreParent interface {
	Close() error
	// On Windows, Rollback removes only this attempt's newly created empty
	// directory by its creation handle. POSIX cannot delete by creation fd:
	// it preserves new directories and reports their paths for manual cleanup.
	// Existing and nonempty directories are always preserved.
	Rollback() error
	// Path is the verified resolved spelling at the time the handle was opened.
	Path() string
	// Identity was queried on the pinned handle, not by reopening Path.
	Identity() Identity
}

// DirectoryChanges detects changes from before each directory is read through the commit check.
// Check must report queued kernel events even when userspace has not scheduled a reader.
type DirectoryChanges interface {
	WatchDirectory(path string) error
	Check() error
	Close() error
}

// ProtectedIDs names active filesystem objects on the verified grave's device.
type ProtectedIDs map[string]bool

// PurgePlan authorizes one named payload in a verified grave. Guard keeps each
// final identity check and unlink ordered against commits of new registrations.
type PurgePlan struct {
	Name          string
	Object        Identity
	Stage         string
	Guard         func(func(ProtectedIDs) error) error
	LegacyMembers map[string]bool
	// AllowHardlinksIn, when non-empty, permits unlinking files with multiple
	// hard links ONLY if every hard-link name on the volume is verified in real
	// time to reside inside one of these verified grave directories. Any link
	// outside this set or any incomplete enumeration fails closed with ErrUnsafe.
	AllowHardlinksIn []string
}

func (p PurgePlan) WithObject(id string, weak bool, remove func() error) error {
	return p.Guard(func(ids ProtectedIDs) error {
		if ids[id] || weak && len(ids) != 0 {
			return fmt.Errorf("protected or unverifiable grave entry %s: %w", id, ErrUnsafe)
		}
		if remove != nil {
			return remove()
		}
		return nil
	})
}

// ValidStage restricts a stored token to the single basename produced by crypto/rand.Text.
func (p PurgePlan) ValidStage() bool {
	token, ok := strings.CutPrefix(p.Stage, ".obit-purge-")
	return ok && len(token) == 26 && strings.Trim(token, "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567") == "" && p.Stage != p.Name
}

// RestoreParentRecord is the durable evidence for one original ancestor.
// POSIX backends may use it to verify the entire chain through fixed handles.
type RestoreParentRecord struct {
	Path     string
	Identity Identity
	Reparse  bool
}

// RestoreParentChainChecker is an optional backend capability. It keeps the
// lifecycle package independent of platform-specific descriptor operations.
type RestoreParentChainChecker interface {
	VerifyRestoreParentChain([]RestoreParentRecord) error
}

// RestoreParentAnchorBuilder is an optional POSIX backend capability for safely
// rebuilding ordinary descendant directories beneath a verified recursive
// policy root without loosening non-recursive parent verification.
type RestoreParentAnchorBuilder interface {
	VerifyAndOpenRestorePrefix(ordered []RestoreParentRecord) (RestoreParent, error)
	VerifyRestoreParentChainWithRebuilt(ordered []RestoreParentRecord, anchorEndIdx int, rebuiltIDs []Identity) error
}

// RestoreParentPathResolver returns the kernel spelling of an opened ordinary
// directory when the platform provides one, such as Darwin F_GETPATH.
type RestoreParentPathResolver interface {
	RestoreParentPath(string) (string, error)
}

// HardlinkInspector is an optional backend capability for diagnosing and
// verifying hard-link containment inside verified grave directories.
type HardlinkInspector interface {
	HardlinkNames(path string) ([]string, error)
	InspectHardlinks(path string) (id Identity, mode fs.FileMode, links uint32, err error)
}

// HardlinkLocator is an optional backend capability for read-only containment
// checks against another tracked entry that now has multiple hard links. It
// returns every verified canonical path on the volume only when id still
// denotes a multiply linked regular file and the complete link set matches the
// pinned handle; otherwise it fails closed.
type HardlinkLocator interface {
	LocateHardlinks(id Identity) ([]string, error)
}
