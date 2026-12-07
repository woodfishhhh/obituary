package winfs

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	corefs "github.com/woodfishhhh/obituary/internal/core/fs"
	"golang.org/x/sys/windows"
)

func TestPurgeGraveChecksProtectedHandle(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "member")
	write(t, file)
	fs := FS{}
	root, err := fs.Identify(dir)
	if err != nil {
		t.Fatal(err)
	}
	member, err := fs.Identify(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := fs.PurgeGrave(dir, root, corefs.PurgePlan{Name: "member", Object: member, Guard: func(check func(corefs.ProtectedIDs) error) error {
		return check(corefs.ProtectedIDs{member.FileID: true})
	}}); err == nil {
		t.Fatal("protected member approved for removal")
	}
	if _, err := os.Stat(file); err != nil {
		t.Fatal(err)
	}
}

func denyCurrentUserDelete(t *testing.T, path string) {
	t.Helper()
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	origSD, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	origACL, _, err := origSD.DACL()
	if err != nil {
		t.Fatal(err)
	}
	ea := []windows.EXPLICIT_ACCESS{{
		AccessPermissions: windows.DELETE,
		AccessMode:        windows.DENY_ACCESS,
		Inheritance:       windows.NO_INHERITANCE,
		Trustee: windows.TRUSTEE{
			TrusteeForm:  windows.TRUSTEE_IS_SID,
			TrusteeType:  windows.TRUSTEE_IS_USER,
			TrusteeValue: windows.TrusteeValueFromSID(user.User.Sid),
		},
	}}
	denyACL, err := windows.ACLFromEntries(ea, origACL)
	if err != nil {
		t.Fatal(err)
	}
	if err := windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION, nil, nil, denyACL, nil); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION, nil, nil, origACL, nil)
	})
}

func setReadOnly(t *testing.T, path string) {
	t.Helper()
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	attrs, err := windows.GetFileAttributes(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := windows.SetFileAttributes(p, attrs|windows.FILE_ATTRIBUTE_READONLY); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = windows.SetFileAttributes(p, attrs&^windows.FILE_ATTRIBUTE_READONLY)
	})
}

func TestRelaxAccessDoesNotMutateProtectedActiveItem(t *testing.T) {
	grave := t.TempDir()
	payload := filepath.Join(grave, "folder")
	if err := os.Mkdir(payload, 0o700); err != nil {
		t.Fatal(err)
	}
	member := filepath.Join(payload, "active.txt")
	write(t, member)

	fs := FS{}
	rootID, err := fs.Identify(grave)
	if err != nil {
		t.Fatal(err)
	}
	payloadID, err := fs.Identify(payload)
	if err != nil {
		t.Fatal(err)
	}
	memberID, err := fs.Identify(member)
	if err != nil {
		t.Fatal(err)
	}

	setReadOnly(t, member)
	denyCurrentUserDelete(t, member)

	beforeSD, err := windows.GetNamedSecurityInfo(member, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	beforeSDDL := beforeSD.String()

	plan := corefs.PurgePlan{
		Name:             "folder",
		Object:           payloadID,
		AllowHardlinksIn: []string{grave},
		Guard: func(check func(corefs.ProtectedIDs) error) error {
			return check(corefs.ProtectedIDs{memberID.FileID: true})
		},
	}
	err = fs.PurgeGrave(grave, rootID, plan)
	if !errors.Is(err, corefs.ErrUnsafe) {
		t.Fatalf("expected ErrUnsafe for protected active item, got %v", err)
	}
	p, err := windows.UTF16PtrFromString(member)
	if err != nil {
		t.Fatal(err)
	}
	attrs, err := windows.GetFileAttributes(p)
	if err != nil || attrs&windows.FILE_ATTRIBUTE_READONLY == 0 {
		t.Fatalf("protected item readonly attribute was cleared: attrs=%#x err=%v", attrs, err)
	}
	afterSD, err := windows.GetNamedSecurityInfo(member, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	if afterSD.String() != beforeSDDL {
		t.Fatalf("protected item DACL was mutated before guard check:\nbefore=%s\nafter =%s", beforeSDDL, afterSD.String())
	}
}

func TestRelaxAccessRefusesExternalHardlinkAndReparsePoint(t *testing.T) {
	outer := t.TempDir()
	grave := filepath.Join(outer, "grave")
	payload := filepath.Join(grave, "folder")
	if err := os.MkdirAll(payload, 0o700); err != nil {
		t.Fatal(err)
	}
	linked := filepath.Join(payload, "shared.bin")
	write(t, linked)
	outsideLink := filepath.Join(outer, "outside.bin")
	if err := os.Link(linked, outsideLink); err != nil {
		t.Fatal(err)
	}
	setReadOnly(t, linked)
	denyCurrentUserDelete(t, linked)

	fs := FS{}
	rootID, err := fs.Identify(grave)
	if err != nil {
		t.Fatal(err)
	}
	payloadID, err := fs.Identify(payload)
	if err != nil {
		t.Fatal(err)
	}
	noopGuard := func(check func(corefs.ProtectedIDs) error) error { return check(nil) }
	err = fs.PurgeGrave(grave, rootID, corefs.PurgePlan{
		Name:             "folder",
		Object:           payloadID,
		AllowHardlinksIn: []string{grave},
		Guard:            noopGuard,
	})
	if !errors.Is(err, corefs.ErrUnsafe) {
		t.Fatalf("expected ErrUnsafe for external hardlink, got %v", err)
	}
	p, _ := windows.UTF16PtrFromString(linked)
	if attrs, attrErr := windows.GetFileAttributes(p); attrErr != nil || attrs&windows.FILE_ATTRIBUTE_READONLY == 0 {
		t.Fatalf("external hardlink readonly attribute was mutated: attrs=%#x err=%v", attrs, attrErr)
	}

	// Verify relaxInternalGraveEntryAccess directly rejects a junction without touching its target.
	targetDir := filepath.Join(outer, "target-dir")
	if err := os.Mkdir(targetDir, 0o700); err != nil {
		t.Fatal(err)
	}
	setReadOnly(t, targetDir)
	junc := filepath.Join(payload, "link-out")
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", junc, targetDir).CombinedOutput(); err != nil {
		t.Fatalf("mklink /J failed: %v (%s)", err, string(out))
	}
	allowed, err := normalizeAllowedDirs([]string{grave})
	if err != nil {
		t.Fatal(err)
	}
	err = relaxInternalGraveEntryAccess(junc, rootID, corefs.PurgePlan{Guard: noopGuard}, allowed)
	if !errors.Is(err, corefs.ErrUnsafe) {
		t.Fatalf("expected ErrUnsafe for junction in relaxInternalGraveEntryAccess, got %v", err)
	}
	tp, _ := windows.UTF16PtrFromString(targetDir)
	if attrs, attrErr := windows.GetFileAttributes(tp); attrErr != nil || attrs&windows.FILE_ATTRIBUTE_READONLY == 0 {
		t.Fatalf("junction target readonly attribute was mutated: attrs=%#x err=%v", attrs, attrErr)
	}
}

func TestVerifyHandleHardlinksWrapsErrUnsafeOnEnumerationFailure(t *testing.T) {
	grave := t.TempDir()
	payload := filepath.Join(grave, "folder")
	if err := os.Mkdir(payload, 0o700); err != nil {
		t.Fatal(err)
	}
	a := filepath.Join(payload, "a.bin")
	b := filepath.Join(payload, "b.bin")
	write(t, a)
	if err := os.Link(a, b); err != nil {
		t.Fatal(err)
	}

	oldEnum := enumerateHardlinkNames
	enumerateHardlinkNames = func(string) ([]string, error) { return nil, windows.ERROR_NOT_SUPPORTED }
	t.Cleanup(func() { enumerateHardlinkNames = oldEnum })

	fs := FS{}
	rootID, err := fs.Identify(grave)
	if err != nil {
		t.Fatal(err)
	}
	payloadID, err := fs.Identify(payload)
	if err != nil {
		t.Fatal(err)
	}
	err = fs.PurgeGrave(grave, rootID, corefs.PurgePlan{
		Name:             "folder",
		Object:           payloadID,
		AllowHardlinksIn: []string{grave},
		Guard:            func(check func(corefs.ProtectedIDs) error) error { return check(nil) },
	})
	if !errors.Is(err, corefs.ErrUnsafe) {
		t.Fatalf("hardlink enumeration failure must wrap ErrUnsafe, got %v", err)
	}
	if !errors.Is(err, windows.ERROR_NOT_SUPPORTED) {
		t.Fatalf("hardlink enumeration failure must preserve underlying cause, got %v", err)
	}
}

func TestPurgeGraveAllowsLiteralUFFFD(t *testing.T) {
	grave := t.TempDir()
	payload := filepath.Join(grave, "rolldown\uFFFDdir")
	if err := os.Mkdir(payload, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"a\uFFFD.hmr-0.js", "a\uFFFD.js", "b\uFFFD.hmr-1.js", "b\uFFFD.js"} {
		write(t, filepath.Join(payload, name))
	}
	backend := FS{}
	rootID, err := backend.Identify(grave)
	if err != nil {
		t.Fatal(err)
	}
	payloadID, err := backend.Identify(payload)
	if err != nil {
		t.Fatal(err)
	}
	err = backend.PurgeGrave(grave, rootID, corefs.PurgePlan{
		Name:   filepath.Base(payload),
		Object: payloadID,
		Guard:  func(check func(corefs.ProtectedIDs) error) error { return check(nil) },
	})
	if err != nil {
		t.Fatalf("PurgeGrave literal U+FFFD failed: %v", err)
	}
	if _, err := os.Lstat(grave); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("grave still exists after purge: %v", err)
	}
}

func TestPurgeGraveRejectsUnpairedUTF16Surrogate(t *testing.T) {
	grave := t.TempDir()
	payload := filepath.Join(grave, "folder")
	if err := os.Mkdir(payload, 0o700); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(payload, "a\uFFFD.js"))
	createRawUTF16File(t, payload, []uint16{'a', 0xD800, '.', 'j', 's'})
	backend := FS{}
	rootID, err := backend.Identify(grave)
	if err != nil {
		t.Fatal(err)
	}
	payloadID, err := backend.Identify(payload)
	if err != nil {
		t.Fatal(err)
	}
	err = backend.PurgeGrave(grave, rootID, corefs.PurgePlan{
		Name:   "folder",
		Object: payloadID,
		Guard:  func(check func(corefs.ProtectedIDs) error) error { return check(nil) },
	})
	if !errors.Is(err, corefs.ErrUnsafe) {
		t.Fatalf("PurgeGrave unpaired surrogate = %v, want ErrUnsafe", err)
	}
}
