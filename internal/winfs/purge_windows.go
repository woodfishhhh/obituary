package winfs

import (
	"errors"
	"fmt"
	"io"
	iofs "io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
	"unsafe"

	"github.com/woodfishhhh/obituary/internal/core/fs"
	"golang.org/x/sys/windows"
)

// OpenCommitFile holds each ancestor against rename and opens reparse points literally.
// DeleteCommitFile applies deletion to the very handle whose identity was checked.
func (FS) PurgeGrave(path string, want fs.Identity, plan fs.PurgePlan) error {
	if len(plan.AllowHardlinksIn) > 0 {
		normalized, err := normalizeAllowedDirs(plan.AllowHardlinksIn)
		if err != nil {
			return err
		}
		plan.AllowHardlinksIn = normalized
	}
	return purgeEntry(path, want, &want, plan)
}

func purgeEntry(path string, root fs.Identity, expected *fs.Identity, plan fs.PurgePlan) error {
	top := expected != nil && *expected == root
	f, err := openPurgeCommitFile(path, root, top, plan)
	if err != nil {
		return err
	}
	defer f.Close()
	id, mode, err := inspectPurgeHandle(windows.Handle(f.Fd()), root.Volume, plan.AllowHardlinksIn)
	if err != nil {
		return err
	}
	if id.Serial != root.Serial || expected != nil && id != *expected || top && !mode.IsDir() {
		return fmt.Errorf("changed or protected grave entry %s: %w", path, fs.ErrUnsafe)
	}
	if err := plan.WithObject(id.FileID, false, nil); err != nil {
		return err
	}
	if top {
		err = purgeEntry(filepath.Join(path, plan.Name), root, &plan.Object, plan)
	} else if mode.IsDir() {
		err = purgeChildren(f, path, root, plan)
	}
	if err != nil {
		return err
	}

	return plan.WithObject(id.FileID, false, func() error { return DeleteCommitFile(f) })
}

func openPurgeCommitFile(path string, root fs.Identity, top bool, plan fs.PurgePlan) (*os.File, error) {
	f, err := OpenCommitFile(path, windows.DELETE)
	if err == nil || top || len(plan.AllowHardlinksIn) == 0 || !errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		return f, err
	}
	if relaxErr := relaxInternalGraveEntryAccess(path, root, plan.AllowHardlinksIn); relaxErr != nil {
		return nil, err
	}
	return OpenCommitFile(path, windows.DELETE)
}

func inspectPurgeHandle(h windows.Handle, volume string, allowedDirs []string) (fs.Identity, iofs.FileMode, error) {
	if len(allowedDirs) == 0 {
		return inspectHandle(h, volume)
	}
	id, mode, links, err := inspectHandleAllowHardlinks(h, volume)
	if err != nil {
		return fs.Identity{}, 0, err
	}
	if !mode.IsDir() && links > 1 {
		if err := verifyHandleHardlinksWithin(h, links, allowedDirs); err != nil {
			return fs.Identity{}, 0, err
		}
	}
	return id, mode, nil
}

func verifyHandleHardlinksWithin(h windows.Handle, links uint32, allowedDirs []string) error {
	resolved, err := checkedFinalPath(h, open)
	if err != nil {
		return err
	}
	names, err := HardlinkNames(resolved)
	if err != nil {
		return fmt.Errorf("cannot verify hard links: %w", err)
	}
	if uint32(len(names)) < links {
		return fmt.Errorf("incomplete hard-link list (%d < %d): %w", len(names), links, fs.ErrUnsafe)
	}
	for _, name := range names {
		canon, err := Canonical(longPath(name))
		if err != nil {
			return fmt.Errorf("cannot resolve hard link %q: %w", name, fs.ErrUnsafe)
		}
		if !pathInsideAny(canon, allowedDirs) {
			return fmt.Errorf("hard link exists outside graveyard (%s): %w", canon, fs.ErrUnsafe)
		}
	}
	return nil
}

func normalizeAllowedDirs(dirs []string) ([]string, error) {
	out := make([]string, 0, len(dirs))
	for _, dir := range dirs {
		canon, err := Canonical(longPath(dir))
		if err != nil {
			return nil, fmt.Errorf("verify allowed grave dir %q: %w", dir, fs.ErrUnsafe)
		}
		out = append(out, filepath.Clean(canon))
	}
	return out, nil
}

func pathInsideAny(candidate string, roots []string) bool {
	clean := filepath.Clean(candidate)
	for _, root := range roots {
		if same, err := (FS{}).SameName(clean, root); err == nil && same {
			return true
		}
		rel, err := filepath.Rel(root, clean)
		if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
			continue
		}
		// Verify the matched prefix uses Windows ordinal name semantics, not loose folding.
		prefix := strings.TrimRight(clean[:len(clean)-len(rel)], `\/`)
		if len(prefix) == 2 && prefix[1] == ':' {
			prefix += `\`
		}
		if same, err := (FS{}).SameName(prefix, root); err == nil && same {
			return true
		}
	}
	return false
}

// relaxInternalGraveEntryAccess clears READONLY or restrictive DACL on an entry
// strictly inside verified graves ONLY after confirming it is not a reparse
// point and has 0 hard links outside allowedDirs.
func relaxInternalGraveEntryAccess(path string, root fs.Identity, allowedDirs []string) error {
	h, err := open(longPath(path))
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	id, mode, links, err := inspectHandleAllowHardlinks(h, root.Volume)
	if err != nil || id.Serial != root.Serial || mode&iofs.ModeSymlink != 0 {
		return fs.ErrUnsafe
	}
	var attrs windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &attrs); err != nil {
		return err
	}
	if attrs.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return fs.ErrUnsafe
	}
	resolved, err := checkedFinalPath(h, open)
	if err != nil || !pathInsideAny(resolved, allowedDirs) {
		return fs.ErrUnsafe
	}
	if !mode.IsDir() && links > 1 {
		if err := verifyHandleHardlinksWithin(h, links, allowedDirs); err != nil {
			return err
		}
	}
	clearedReadOnly := false
	if attrs.FileAttributes&windows.FILE_ATTRIBUTE_READONLY != 0 {
		clearedReadOnly = clearReadOnlyAttr(longPath(resolved), attrs.FileAttributes&^windows.FILE_ATTRIBUTE_READONLY)
	}
	if err := grantCurrentUserDelete(longPath(resolved)); err != nil {
		if clearedReadOnly {
			return nil
		}
		return err
	}
	return nil
}

func grantCurrentUserDelete(path string) error {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return err
	}
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	oldACL, _, err := sd.DACL()
	if err != nil {
		return err
	}
	ea := []windows.EXPLICIT_ACCESS{{
		AccessPermissions: windows.DELETE | windows.FILE_GENERIC_READ | windows.FILE_WRITE_ATTRIBUTES,
		AccessMode:        windows.GRANT_ACCESS,
		Inheritance:       windows.NO_INHERITANCE,
		Trustee: windows.TRUSTEE{
			TrusteeForm:  windows.TRUSTEE_IS_SID,
			TrusteeType:  windows.TRUSTEE_IS_USER,
			TrusteeValue: windows.TrusteeValueFromSID(user.User.Sid),
		},
	}}
	newACL, err := windows.ACLFromEntries(ea, oldACL)
	if err != nil {
		return err
	}
	return windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION, nil, nil, newACL, nil)
}

func clearReadOnlyAttr(path string, attrs uint32) bool {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return false
	}
	h, err := windows.CreateFile(p, windows.FILE_WRITE_ATTRIBUTES, shareAll, nil, windows.OPEN_EXISTING, openFlags, 0)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	info := struct {
		Creation, Access, Write, Change int64
		Attributes                      uint32
		Padding                         uint32
	}{Attributes: attrs}
	return windows.SetFileInformationByHandle(h, windows.FileBasicInfo, (*byte)(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))) == nil
}

func purgeChildren(f *os.File, path string, root fs.Identity, plan fs.PurgePlan) error {
	var attrs windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(windows.Handle(f.Fd()), &attrs); err != nil {
		return err
	}
	if attrs.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return fs.ErrUnsafe
	}
	for {
		names, err := f.Readdirnames(64)
		for _, name := range names {
			if strings.ContainsRune(name, utf8.RuneError) {
				return fs.ErrUnsafe
			}
			if err := purgeEntry(filepath.Join(path, name), root, nil, plan); err != nil {
				return err
			}
		}
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
	}
	return nil
}
