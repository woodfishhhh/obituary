package winfs

import (
	"encoding/hex"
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

type allowedGraveRoot struct {
	path   string
	serial uint64
	fileID string
}

var enumerateHardlinkNames = HardlinkNames

// OpenCommitFile holds each ancestor against rename and opens reparse points literally.
// DeleteCommitFile applies deletion to the very handle whose identity was checked.
func (FS) PurgeGrave(path string, want fs.Identity, plan fs.PurgePlan) error {
	var allowed []allowedGraveRoot
	if len(plan.AllowHardlinksIn) > 0 {
		var err error
		allowed, err = normalizeAllowedDirs(plan.AllowHardlinksIn)
		if err != nil {
			return err
		}
	}
	return purgeEntry(path, want, &want, plan, allowed)
}

func purgeEntry(path string, root fs.Identity, expected *fs.Identity, plan fs.PurgePlan, allowed []allowedGraveRoot) error {
	top := expected != nil && *expected == root
	f, err := openPurgeCommitFile(path, root, top, plan, allowed)
	if err != nil {
		return err
	}
	defer f.Close()
	id, mode, err := inspectPurgeHandle(windows.Handle(f.Fd()), root.Volume, allowed)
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
		err = purgeEntry(filepath.Join(path, plan.Name), root, &plan.Object, plan, allowed)
	} else if mode.IsDir() {
		err = purgeChildren(f, path, root, plan, allowed)
	}
	if err != nil {
		return err
	}
	return plan.WithObject(id.FileID, false, func() error { return DeleteCommitFile(f) })
}

func openPurgeCommitFile(path string, root fs.Identity, top bool, plan fs.PurgePlan, allowed []allowedGraveRoot) (*os.File, error) {
	f, err := OpenCommitFile(path, windows.DELETE)
	if err == nil || top || len(allowed) == 0 || !errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		return f, err
	}
	if relaxErr := relaxInternalGraveEntryAccess(path, root, plan, allowed); relaxErr != nil {
		if errors.Is(relaxErr, fs.ErrUnsafe) {
			return nil, relaxErr
		}
		return nil, err
	}
	return OpenCommitFile(path, windows.DELETE)
}

func inspectPurgeHandle(h windows.Handle, volume string, allowed []allowedGraveRoot) (fs.Identity, iofs.FileMode, error) {
	if len(allowed) == 0 {
		return inspectHandle(h, volume)
	}
	id, mode, links, err := inspectHandleAllowHardlinks(h, volume)
	if err != nil {
		return fs.Identity{}, 0, err
	}
	if !mode.IsDir() && links > 1 {
		if err := verifyHandleHardlinksWithin(h, id, links, allowed); err != nil {
			return fs.Identity{}, 0, err
		}
	}
	return id, mode, nil
}

func verifyHandleHardlinksWithin(h windows.Handle, expectedID fs.Identity, links uint32, allowed []allowedGraveRoot) error {
	resolved, err := checkedFinalPath(h, open)
	if err != nil {
		return fmt.Errorf("resolve hard-linked object (%w): %w", err, fs.ErrUnsafe)
	}
	names, err := enumerateHardlinkNames(resolved)
	if err != nil {
		return fmt.Errorf("cannot verify hard links (%w): %w", err, fs.ErrUnsafe)
	}
	if uint32(len(names)) < links {
		return fmt.Errorf("incomplete hard-link list (%d < %d): %w", len(names), links, fs.ErrUnsafe)
	}
	for _, name := range names {
		canon, err := Canonical(longPath(name))
		if err != nil {
			return fmt.Errorf("cannot resolve hard link %q: %w", name, fs.ErrUnsafe)
		}
		if err := verifyLinkIdentity(canon, expectedID); err != nil {
			return err
		}
		if !pathInsideAnyRoot(canon, allowed) {
			return fmt.Errorf("hard link exists outside graveyard (%s): %w", canon, fs.ErrUnsafe)
		}
	}
	return nil
}

func verifyLinkIdentity(canonPath string, expectedID fs.Identity) error {
	h, err := open(longPath(canonPath))
	if err != nil {
		return fmt.Errorf("cannot open hard link %q (%w): %w", canonPath, err, fs.ErrUnsafe)
	}
	defer windows.CloseHandle(h)
	info, err := queryID(h)
	if err != nil {
		return fmt.Errorf("cannot query hard link identity %q (%w): %w", canonPath, err, fs.ErrUnsafe)
	}
	fileID := hex.EncodeToString(info.FileID[:])
	if info.VolumeSerialNumber != expectedID.Serial || !strings.EqualFold(fileID, expectedID.FileID) {
		return fmt.Errorf("hard link %q identity mismatch: %w", canonPath, fs.ErrUnsafe)
	}
	return nil
}

func normalizeAllowedDirs(dirs []string) ([]allowedGraveRoot, error) {
	out := make([]allowedGraveRoot, 0, len(dirs))
	for _, dir := range dirs {
		canon, err := Canonical(longPath(dir))
		if err != nil {
			return nil, fmt.Errorf("verify allowed grave dir %q: %w", dir, fs.ErrUnsafe)
		}
		root, err := identifyAllowedRoot(filepath.Clean(canon))
		if err != nil {
			return nil, fmt.Errorf("identify allowed grave dir %q (%w): %w", dir, err, fs.ErrUnsafe)
		}
		out = append(out, root)
	}
	return out, nil
}

func identifyAllowedRoot(cleanCanon string) (allowedGraveRoot, error) {
	h, err := open(longPath(cleanCanon))
	if err != nil {
		return allowedGraveRoot{}, err
	}
	defer windows.CloseHandle(h)
	var basic windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &basic); err != nil {
		return allowedGraveRoot{}, err
	}
	if basic.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY == 0 || basic.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return allowedGraveRoot{}, fs.ErrUnsafe
	}
	info, err := queryID(h)
	if err != nil {
		return allowedGraveRoot{}, err
	}
	return allowedGraveRoot{
		path:   cleanCanon,
		serial: info.VolumeSerialNumber,
		fileID: hex.EncodeToString(info.FileID[:]),
	}, nil
}

func pathInsideAnyRoot(candidate string, roots []allowedGraveRoot) bool {
	clean := filepath.Clean(candidate)
	for _, root := range roots {
		if same, err := (FS{}).SameName(clean, root.path); err == nil && same {
			if sameDirectoryIdentity(clean, root) {
				return true
			}
			continue
		}
		rel, err := filepath.Rel(root.path, clean)
		if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
			continue
		}
		prefix := strings.TrimRight(clean[:len(clean)-len(rel)], `\/`)
		if len(prefix) == 2 && prefix[1] == ':' {
			prefix += `\`
		}
		if same, err := (FS{}).SameName(prefix, root.path); err == nil && same && sameDirectoryIdentity(prefix, root) {
			return true
		}
	}
	return false
}

func sameDirectoryIdentity(dirPath string, root allowedGraveRoot) bool {
	got, err := identifyAllowedRoot(filepath.Clean(dirPath))
	return err == nil && got.serial == root.serial && strings.EqualFold(got.fileID, root.fileID)
}

// relaxInternalGraveEntryAccess clears READONLY or restrictive DACL through a
// single pinned non-reparse handle strictly inside verified graves ONLY after
// confirming identity, non-reparse, 0 external hard links, and plan.WithObject.
func relaxInternalGraveEntryAccess(path string, root fs.Identity, plan fs.PurgePlan, allowed []allowedGraveRoot) error {
	h, hasDAC, err := openRelaxHandle(longPath(path))
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	attrs, err := verifyRelaxHandle(h, root, plan, allowed)
	if err != nil {
		return err
	}
	clearedReadOnly := false
	if attrs&windows.FILE_ATTRIBUTE_READONLY != 0 {
		clearedReadOnly = clearReadOnlyHandle(h, attrs&^windows.FILE_ATTRIBUTE_READONLY)
	}
	if hasDAC {
		if err := grantCurrentUserDeleteHandle(h); err != nil && !clearedReadOnly {
			return err
		}
		return nil
	}
	if clearedReadOnly {
		return nil
	}
	return windows.ERROR_ACCESS_DENIED
}

func openRelaxHandle(path string) (windows.Handle, bool, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, false, err
	}
	fullAccess := uint32(windows.FILE_READ_ATTRIBUTES | windows.FILE_WRITE_ATTRIBUTES | windows.READ_CONTROL | windows.WRITE_DAC)
	h, err := windows.CreateFile(p, fullAccess, shareAll, nil, windows.OPEN_EXISTING, openFlags, 0)
	if err == nil {
		return h, true, nil
	}
	if !errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		return 0, false, err
	}
	attrAccess := uint32(windows.FILE_READ_ATTRIBUTES | windows.FILE_WRITE_ATTRIBUTES)
	h, err = windows.CreateFile(p, attrAccess, shareAll, nil, windows.OPEN_EXISTING, openFlags, 0)
	return h, false, err
}

func verifyRelaxHandle(h windows.Handle, root fs.Identity, plan fs.PurgePlan, allowed []allowedGraveRoot) (uint32, error) {
	id, mode, links, err := inspectHandleAllowHardlinks(h, root.Volume)
	if err != nil || id.Serial != root.Serial || mode&(iofs.ModeSymlink|iofs.ModeIrregular) != 0 {
		return 0, fs.ErrUnsafe
	}
	var attrs windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &attrs); err != nil {
		return 0, err
	}
	if attrs.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return 0, fs.ErrUnsafe
	}
	resolved, err := checkedFinalPath(h, open)
	if err != nil || !pathInsideAnyRoot(resolved, allowed) {
		return 0, fs.ErrUnsafe
	}
	if !mode.IsDir() && links > 1 {
		if err := verifyHandleHardlinksWithin(h, id, links, allowed); err != nil {
			return 0, err
		}
	}
	if err := plan.WithObject(id.FileID, false, nil); err != nil {
		return 0, err
	}
	return attrs.FileAttributes, nil
}

func grantCurrentUserDeleteHandle(h windows.Handle) error {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return err
	}
	sd, err := windows.GetSecurityInfo(h, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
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
	return windows.SetSecurityInfo(h, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION, nil, nil, newACL, nil)
}

func clearReadOnlyHandle(h windows.Handle, attrs uint32) bool {
	info := struct {
		Creation, Access, Write, Change int64
		Attributes                      uint32
		Padding                         uint32
	}{Attributes: attrs}
	return windows.SetFileInformationByHandle(h, windows.FileBasicInfo, (*byte)(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))) == nil
}

func purgeChildren(f *os.File, path string, root fs.Identity, plan fs.PurgePlan, allowed []allowedGraveRoot) error {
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
			if err := purgeEntry(filepath.Join(path, name), root, nil, plan, allowed); err != nil {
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
