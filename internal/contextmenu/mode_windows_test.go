//go:build windows

package contextmenu

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/woodfishhhh/obituary/internal/i18n"
	"golang.org/x/sys/windows"
)

type fakeSparseBackend struct {
	pkgs      map[string]SparsePackageInfo
	findCalls int
	regCalls  int
	remCalls  int
	findErr   error
	regErr    error
	remErr    error
	lastMan   string
	lastExt   string
}

func newFakeSparseBackend() *fakeSparseBackend {
	return &fakeSparseBackend{pkgs: map[string]SparsePackageInfo{}}
}

func (f *fakeSparseBackend) Find(name, publisher string) ([]SparsePackageInfo, error) {
	f.findCalls++
	if f.findErr != nil {
		return nil, f.findErr
	}
	var out []SparsePackageInfo
	for _, pkg := range f.pkgs {
		if pkg.Name == name && pkg.Publisher == publisher {
			out = append(out, pkg)
		}
	}
	return out, nil
}

func (f *fakeSparseBackend) Register(manifestPath, externalLocation string) (SparsePackageInfo, error) {
	f.regCalls++
	f.lastMan = manifestPath
	f.lastExt = externalLocation
	if f.regErr != nil {
		return SparsePackageInfo{}, f.regErr
	}
	info := SparsePackageInfo{
		Name:             SparsePackageName,
		Publisher:        SparsePackagePublisher,
		FullName:         SparsePackageName + "_2.0.0.0_x64__fakehash",
		FamilyName:       SparsePackageName + "_fakehash",
		InstalledPath:    filepath.Dir(manifestPath),
		ExternalLocation: externalLocation,
	}
	f.pkgs[info.FullName] = info
	return info, nil
}

func (f *fakeSparseBackend) Remove(fullName string) error {
	f.remCalls++
	if f.remErr != nil {
		return f.remErr
	}
	delete(f.pkgs, fullName)
	return nil
}

type fakeShellLang struct {
	value     string
	deleted   bool
	writeErr  error
	deleteErr error
}

func newTestPlatform(t *testing.T, isWin11, devMode, dllPresent bool, backend *fakeSparseBackend, shellLang *fakeShellLang) (windowsPlatform, string) {
	t.Helper()
	sparseDir := filepath.Join(t.TempDir(), "win11-shell")
	p := windowsPlatform{
		isWin11:   func() bool { return isWin11 },
		devMode:   func() bool { return devMode },
		shellExt:  func(exe string) (string, bool) { return filepath.Join(filepath.Dir(exe), ShellExtDLL), dllPresent },
		sparseDir: func() (string, error) { return sparseDir, nil },
		backend:   func() SparseBackend { return backend },
		readShellLang: func() (string, error) {
			return shellLang.value, nil
		},
		writeShellLang: func(v string) error {
			if shellLang.writeErr != nil {
				return shellLang.writeErr
			}
			shellLang.value = v
			shellLang.deleted = false
			return nil
		},
		deleteShellLang: func() error {
			if shellLang.deleteErr != nil {
				return shellLang.deleteErr
			}
			shellLang.value = ""
			shellLang.deleted = true
			return nil
		},
		uiLangSetting: func() string { return i18n.Auto },
		version:       func() string { return "2.0.0" },
		arch:          func() string { return "amd64" },
	}
	return p, sparseDir
}

// seedLegacy1xRegistration builds all 13 trees that v1.x Obituary wrote.
func seedLegacy1xRegistration(t *testing.T, reg *lockedRegistry, exe string, lang i18n.Language) {
	t.Helper()
	daemon := filepath.Join(filepath.Dir(exe), "obitd.exe")
	cmd := func(action, operand string) string {
		return windows.ComposeCommandLine([]string{daemon, "--context-menu", exe, action}) + ` "` + operand + `"`
	}
	mark := Tree{"": {}, "shell": {}}
	for i, d := range []struct {
		key i18n.Key
		id  string
	}{{i18n.OneDay, "1d"}, {i18n.SevenDays, "7d"}, {i18n.ThirtyDays, "30d"}} {
		k := "shell\\0" + string(rune('1'+i))
		mark[k] = map[string]string{"MUIVerb": lang.Text(d.key), "MultiSelectModel": "Player"}
		mark[k+`\DropTarget`] = map[string]string{"CLSID": dropClasses[d.id]}
	}
	trees := map[string]Tree{
		legacyAppID:                     mark,
		`AppUserModelId\` + legacyAppID: {"": {"DisplayName": "Obituary"}},
	}
	for _, action := range []string{"1d", "7d", "30d", "bury"} {
		clsid := dropClasses[action]
		trees[`CLSID\`+clsid] = Tree{
			"":              {"DisplayName": "Obituary"},
			"LocalServer32": {"": windows.ComposeCommandLine([]string{daemon, "--context-menu-server", exe, action})},
		}
	}
	for _, assoc := range []string{"*", "Directory"} {
		trees[assoc+`\shell\Obituary.Mark`] = Tree{"": {"MUIVerb": "Add to Obituary", "ExtendedSubCommandsKey": legacyAppID, "MultiSelectModel": "Player"}}
		trees[assoc+`\shell\Obituary.Bury`] = Tree{"": {"MUIVerb": lang.Text(i18n.BuryNow), "MultiSelectModel": "Player"}, "DropTarget": {"CLSID": dropClasses["bury"]}}
		trees[assoc+`\shell\Obituary.Resurrect`] = Tree{"": {"MUIVerb": lang.Text(i18n.ResurrectLatest), "MultiSelectModel": "Single"}, "command": {"": cmd("resurrect", "%1")}}
	}
	trees[`Directory\Background\shell\Obituary.Policy`] = Tree{"": {"MUIVerb": lang.Text(i18n.FolderPolicy)}, "command": {"": cmd("policy", `%V\.`)}}
	if len(trees) != 13 {
		t.Fatalf("expected 13 legacy trees, got %d", len(trees))
	}
	for path, tree := range trees {
		data, err := json.Marshal(tree)
		if err != nil {
			t.Fatal(err)
		}
		tree[""][legacyOwnerName] = legacyOwner
		tree[""][legacyManifestName] = string(data)
		reg.trees[path] = tree
	}
}

func TestWindowsMenuDecisionMatrix(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "obit.exe")
	if err := os.WriteFile(exe, []byte("exe"), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Run("win10_uses_classic", func(t *testing.T) {
		reg := &lockedRegistry{trees: map[string]Tree{}}
		be, sl := newFakeSparseBackend(), &fakeShellLang{}
		p, _ := newTestPlatform(t, false, false, true, be, sl)
		plan, err := planWindowsMenuWith(reg, exe, false, i18n.English, p)
		if err != nil || plan.TargetMode != MenuModeClassic || plan.FallbackReason != FallbackWin10 || plan.SparseAction != "" {
			t.Fatalf("win10 plan: %+v %v", plan, err)
		}
		if _, err := plan.Apply(); err != nil {
			t.Fatal(err)
		}
		if be.regCalls != 0 || len(reg.trees) != 16 {
			t.Fatalf("win10 apply: regCalls=%d trees=%d", be.regCalls, len(reg.trees))
		}
		st, err := inspectWindowsMenuWith(reg, exe, i18n.English, nil, p)
		if err != nil || st.Mode != MenuModeClassic || !st.Installed || !st.Current {
			t.Fatalf("win10 inspect: %+v %v", st, err)
		}
	})

	t.Run("win11_dev_mode_on_uses_sparse_and_cleans_classic", func(t *testing.T) {
		reg := &lockedRegistry{trees: map[string]Tree{}}
		be, sl := newFakeSparseBackend(), &fakeShellLang{}
		p, sparseDir := newTestPlatform(t, true, true, true, be, sl)

		plan, err := planWindowsMenuWith(reg, exe, false, i18n.Chinese, p)
		if err != nil || plan.TargetMode != MenuModeWin11TopLevel || plan.SparseAction != "register" {
			t.Fatalf("win11 plan: %+v %v", plan, err)
		}
		if _, err := plan.Apply(); err != nil {
			t.Fatal(err)
		}
		if be.regCalls != 1 || sl.value != i18n.Auto {
			t.Fatalf("win11 apply: regCalls=%d lang=%q", be.regCalls, sl.value)
		}
		// Only AppUserModelId\FileTomb.ContextMenu should exist in HKCU\Software\Classes.
		if len(reg.trees) != 1 || reg.trees[`AppUserModelId\`+AppID] == nil {
			t.Fatalf("expected only AppUserModelId, got %v", sortedKeys(reg.trees))
		}
		for _, f := range []string{"AppxManifest.xml", "StoreLogo.png", "Square44x44Logo.png", "Square150x150Logo.png", "receipt.json"} {
			if _, err := os.Stat(filepath.Join(sparseDir, f)); err != nil {
				t.Fatalf("missing staged file %s: %v", f, err)
			}
		}
		manifestBytes, _ := os.ReadFile(filepath.Join(sparseDir, "AppxManifest.xml"))
		for _, want := range []string{`Name="FileTomb.ShellExtension"`, `Publisher="CN=FileTomb"`, `Version="2.0.0.0"`, `ProcessorArchitecture="x64"`, `AppListEntry="none"`, `6E8C4D21-7B3A-4F91-9A52-F11E70B00001`, `6E8C4D21-7B3A-4F91-9A52-F11E70B00002`, `RegistryWriteVirtualization>disabled<`, `FileSystemWriteVirtualization>disabled<`} {
			if !strings.Contains(string(manifestBytes), want) {
				t.Fatalf("manifest missing %q:\n%s", want, manifestBytes)
			}
		}
		// Idempotent second run.
		plan2, err := planWindowsMenuWith(reg, exe, false, i18n.Chinese, p)
		if err != nil || plan2.Pending() {
			t.Fatalf("second plan not idempotent: %+v %v", plan2, err)
		}
		// Language switch in Win11 top-level mode must NOT re-add classic verbs.
		langPlan, err := planWindowsLanguageWith(reg, exe, "en", i18n.English, p)
		if err != nil || langPlan.TargetMode != MenuModeWin11TopLevel || langPlan.ShellLanguage != "en" {
			t.Fatalf("langPlan: %+v %v", langPlan, err)
		}
		if _, err := langPlan.Apply(); err != nil {
			t.Fatal(err)
		}
		if sl.value != "en" || len(reg.trees) != 1 || reg.trees[`AppUserModelId\`+AppID][""]["DisplayName"] != "FileTomb" {
			t.Fatalf("language switch corrupted Win11 state: lang=%q trees=%v", sl.value, sortedKeys(reg.trees))
		}
		st, err := inspectWindowsMenuWith(reg, exe, i18n.English, nil, p)
		if err != nil || st.Mode != MenuModeWin11TopLevel || !st.Installed || !st.Current || st.ClassicResidual || st.LegacyMenuDetected {
			t.Fatalf("win11 inspect: %+v %v", st, err)
		}
	})

	t.Run("win11_dev_mode_off_falls_back_to_classic", func(t *testing.T) {
		reg := &lockedRegistry{trees: map[string]Tree{}}
		be, sl := newFakeSparseBackend(), &fakeShellLang{}
		p, _ := newTestPlatform(t, true, false, true, be, sl)
		plan, err := planWindowsMenuWith(reg, exe, false, i18n.English, p)
		if err != nil || plan.TargetMode != MenuModeClassic || plan.FallbackReason != FallbackDeveloperModeOff {
			t.Fatalf("dev-off plan: %+v %v", plan, err)
		}
		if _, err := plan.Apply(); err != nil {
			t.Fatal(err)
		}
		if be.regCalls != 0 || len(reg.trees) != 16 {
			t.Fatalf("dev-off apply: regCalls=%d trees=%d", be.regCalls, len(reg.trees))
		}
		st, err := inspectWindowsMenuWith(reg, exe, i18n.English, nil, p)
		if err != nil || st.Mode != MenuModeClassic || !st.Current || st.FallbackReason != FallbackDeveloperModeOff || !strings.Contains(st.Detail, "Developer Mode") {
			t.Fatalf("dev-off inspect: %+v %v", st, err)
		}
	})

	t.Run("win11_missing_dll_falls_back_to_classic_and_warns", func(t *testing.T) {
		reg := &lockedRegistry{trees: map[string]Tree{}}
		be, sl := newFakeSparseBackend(), &fakeShellLang{}
		p, _ := newTestPlatform(t, true, true, false, be, sl)
		plan, err := planWindowsMenuWith(reg, exe, false, i18n.English, p)
		if err != nil || plan.TargetMode != MenuModeClassic || plan.FallbackReason != FallbackMissingDLL {
			t.Fatalf("missing-dll plan: %+v %v", plan, err)
		}
		if _, err := plan.Apply(); err != nil {
			t.Fatal(err)
		}
		st, err := inspectWindowsMenuWith(reg, exe, i18n.English, nil, p)
		if err != nil || st.Mode != MenuModeClassic || st.Current || st.FallbackReason != FallbackMissingDLL || !strings.Contains(st.Detail, ShellExtDLL) {
			t.Fatalf("missing-dll inspect: %+v %v", st, err)
		}
	})

	t.Run("uninstall_removes_sparse_dir_shell_lang_and_registry", func(t *testing.T) {
		reg := &lockedRegistry{trees: map[string]Tree{}}
		be, sl := newFakeSparseBackend(), &fakeShellLang{}
		p, sparseDir := newTestPlatform(t, true, true, true, be, sl)
		installPlan, err := planWindowsMenuWith(reg, exe, false, i18n.English, p)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := installPlan.Apply(); err != nil {
			t.Fatal(err)
		}
		uninstallPlan, err := planWindowsMenuWith(reg, exe, true, i18n.English, p)
		if err != nil || uninstallPlan.SparseAction != "remove" || !uninstallPlan.RemoveShellLang {
			t.Fatalf("uninstall plan: %+v %v", uninstallPlan, err)
		}
		if _, err := uninstallPlan.Apply(); err != nil {
			t.Fatal(err)
		}
		if be.remCalls != 1 || len(be.pkgs) != 0 || !sl.deleted || len(reg.trees) != 0 {
			t.Fatalf("uninstall residue: rem=%d pkgs=%d del=%t trees=%v", be.remCalls, len(be.pkgs), sl.deleted, sortedKeys(reg.trees))
		}
		if _, err := os.Stat(sparseDir); !os.IsNotExist(err) {
			t.Fatalf("win11-shell directory remained after uninstall: %v", err)
		}
	})
}

func TestLegacy1xAll13TreesMigrationAndUserEditProtection(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "obit.exe")
	if err := os.WriteFile(exe, []byte("exe"), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Run("migrate_1x_to_win11_sparse_cleans_all_13_trees", func(t *testing.T) {
		reg := &lockedRegistry{trees: map[string]Tree{}}
		seedLegacy1xRegistration(t, reg, exe, i18n.English)
		be, sl := newFakeSparseBackend(), &fakeShellLang{}
		p, _ := newTestPlatform(t, true, true, true, be, sl)

		before, err := inspectWindowsMenuWith(reg, exe, i18n.English, nil, p)
		if err != nil || !before.LegacyMenuDetected || before.Current {
			t.Fatalf("1.x detection failed: %+v %v", before, err)
		}
		plan, err := planWindowsMenuWith(reg, exe, false, i18n.English, p)
		if err != nil || plan.TargetMode != MenuModeWin11TopLevel {
			t.Fatalf("migration plan: %+v %v", plan, err)
		}
		if _, err := plan.Apply(); err != nil {
			t.Fatal(err)
		}
		if len(reg.trees) != 1 || reg.trees[`AppUserModelId\`+AppID] == nil {
			t.Fatalf("legacy or classic keys leaked after Win11 migration: %v", sortedKeys(reg.trees))
		}
		after, err := inspectWindowsMenuWith(reg, exe, i18n.English, nil, p)
		if err != nil || after.Mode != MenuModeWin11TopLevel || !after.Current || after.LegacyMenuDetected || after.ClassicResidual {
			t.Fatalf("after migration inspect: %+v %v", after, err)
		}
	})

	t.Run("migrate_1x_to_classic_2x_cleans_all_obituary_keys", func(t *testing.T) {
		reg := &lockedRegistry{trees: map[string]Tree{}}
		seedLegacy1xRegistration(t, reg, exe, i18n.English)
		be, sl := newFakeSparseBackend(), &fakeShellLang{}
		p, _ := newTestPlatform(t, false, false, false, be, sl)

		plan, err := planWindowsMenuWith(reg, exe, false, i18n.English, p)
		if err != nil || plan.TargetMode != MenuModeClassic {
			t.Fatalf("classic migration plan: %+v %v", plan, err)
		}
		if _, err := plan.Apply(); err != nil {
			t.Fatal(err)
		}
		if len(reg.trees) != 16 {
			t.Fatalf("expected exactly 16 FileTomb classic trees, got %d: %v", len(reg.trees), sortedKeys(reg.trees))
		}
		for path := range reg.trees {
			if strings.Contains(strings.ToLower(path), "obituary") {
				t.Fatalf("1.x key remained after classic migration: %s", path)
			}
		}
		after, err := inspectWindowsMenuWith(reg, exe, i18n.English, nil, p)
		if err != nil || after.Mode != MenuModeClassic || !after.Current || after.LegacyMenuDetected {
			t.Fatalf("after classic migration: %+v %v", after, err)
		}
	})

	t.Run("user_edited_1x_key_is_preserved_not_overwritten", func(t *testing.T) {
		for _, win11 := range []bool{true, false} {
			name := "classic"
			if win11 {
				name = "win11"
			}
			t.Run(name, func(t *testing.T) {
				reg := &lockedRegistry{trees: map[string]Tree{}}
				seedLegacy1xRegistration(t, reg, exe, i18n.English)
				// User manually edited 1.x Obituary.Mark label.
				reg.trees[`*\shell\Obituary.Mark`][""]["MUIVerb"] = "My custom label"
				be, sl := newFakeSparseBackend(), &fakeShellLang{}
				p, _ := newTestPlatform(t, win11, win11, win11, be, sl)

				for _, remove := range []bool{false, true} {
					if _, err := planWindowsMenuWith(reg, exe, remove, i18n.English, p); err == nil || !strings.Contains(err.Error(), "preserved") {
						t.Fatalf("expected preserved error (win11=%t remove=%t), got %v", win11, remove, err)
					}
				}
				if reg.trees[`*\shell\Obituary.Mark`][""]["MUIVerb"] != "My custom label" {
					t.Fatal("user-edited 1.x key was modified")
				}
			})
		}
	})
}

func TestWriteReadDeleteShellLanguageRespectsTestRoot(t *testing.T) {
	if err := WriteShellLanguage("zh-CN"); err != nil {
		t.Fatalf("WriteShellLanguage: %v", err)
	}
	got, err := ReadShellLanguage()
	if err != nil || got != "zh-CN" {
		t.Fatalf("ReadShellLanguage=%q err=%v", got, err)
	}
	if err := SyncShellLanguage("en"); err != nil {
		t.Fatalf("SyncShellLanguage: %v", err)
	}
	if got, err := ReadShellLanguage(); err != nil || got != "en" {
		t.Fatalf("after sync=%q err=%v", got, err)
	}
	if err := DeleteShellLanguage(); err != nil {
		t.Fatalf("DeleteShellLanguage: %v", err)
	}
	if got, err := ReadShellLanguage(); err != nil || got != "" {
		t.Fatalf("after delete=%q err=%v", got, err)
	}
}

func TestCleanupSparseDirRemovesEmptySystemMetadataAndPreservesUserFiles(t *testing.T) {
	t.Run("removes_empty_appx_system_metadata_dir", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "win11-shell")
		if _, _, err := stageSparseAssets(dir, "2.0.0", "amd64"); err != nil {
			t.Fatal(err)
		}
		if err := writeSparseReceipt(dir, SparseReceipt{PackageName: SparsePackageName}); err != nil {
			t.Fatal(err)
		}
		meta := filepath.Join(dir, "microsoft.system.package.metadata")
		if err := os.Mkdir(meta, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := cleanupSparseDir(dir); err != nil {
			t.Fatalf("cleanupSparseDir: %v", err)
		}
		if _, err := os.Stat(dir); !os.IsNotExist(err) {
			t.Fatalf("expected win11-shell dir to be removed, stat err = %v", err)
		}
	})

	t.Run("preserves_non_empty_metadata_or_user_files", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "win11-shell")
		if _, _, err := stageSparseAssets(dir, "2.0.0", "amd64"); err != nil {
			t.Fatal(err)
		}
		meta := filepath.Join(dir, "microsoft.system.package.metadata")
		if err := os.Mkdir(meta, 0o700); err != nil {
			t.Fatal(err)
		}
		extra := filepath.Join(meta, "keep.txt")
		if err := os.WriteFile(extra, []byte("keep"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := cleanupSparseDir(dir); err != nil {
			t.Fatalf("cleanupSparseDir: %v", err)
		}
		if _, err := os.Stat(extra); err != nil {
			t.Fatalf("expected user file inside metadata dir to be preserved: %v", err)
		}
	})

	t.Run("refuses_unexpected_basename", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "other-dir")
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		manifest := filepath.Join(dir, "AppxManifest.xml")
		if err := os.WriteFile(manifest, []byte("keep"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := cleanupSparseDir(dir); err == nil {
			t.Fatal("expected error for unexpected basename")
		}
		if _, err := os.Stat(manifest); err != nil {
			t.Fatalf("file in unexpected dir was removed: %v", err)
		}
	})

	t.Run("refuses_regular_file", func(t *testing.T) {
		file := filepath.Join(t.TempDir(), sparseDirName)
		if err := os.WriteFile(file, []byte("keep"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := cleanupSparseDir(file); err == nil {
			t.Fatal("expected error for regular file")
		}
		if _, err := os.Stat(file); err != nil {
			t.Fatalf("regular file was removed: %v", err)
		}
	})

	t.Run("refuses_directory_junction", func(t *testing.T) {
		root := t.TempDir()
		target := filepath.Join(root, "real-target")
		if err := os.Mkdir(target, 0o700); err != nil {
			t.Fatal(err)
		}
		victim := filepath.Join(target, "AppxManifest.xml")
		if err := os.WriteFile(victim, []byte("do-not-delete"), 0o600); err != nil {
			t.Fatal(err)
		}
		junction := filepath.Join(root, sparseDirName)
		if out, err := exec.Command("cmd", "/c", "mklink", "/J", junction, target).CombinedOutput(); err != nil {
			t.Fatalf("mklink /J failed: %v (%s)", err, out)
		}
		t.Cleanup(func() { _ = os.Remove(junction) })
		if err := cleanupSparseDir(junction); err == nil {
			t.Fatal("expected error when sparse dir is a junction")
		}
		if _, err := os.Stat(victim); err != nil {
			t.Fatalf("file behind junction was deleted: %v", err)
		}
	})
}

func TestNonWin11SkipsSparseBackendFind(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "obit.exe")
	if err := os.WriteFile(exe, []byte("exe"), 0o600); err != nil {
		t.Fatal(err)
	}
	reg := &lockedRegistry{trees: map[string]Tree{}}
	be, sl := newFakeSparseBackend(), &fakeShellLang{}
	be.findErr = errors.New("AppX Deployment Service disabled")
	p, _ := newTestPlatform(t, false, false, true, be, sl)

	st, err := inspectWindowsMenuWith(reg, exe, i18n.English, nil, p)
	if err != nil || st.Installed || st.IsWindows11 || be.findCalls != 0 {
		t.Fatalf("inspect on non-Win11: st=%+v err=%v findCalls=%d", st, err, be.findCalls)
	}
	plan, err := planWindowsMenuWith(reg, exe, false, i18n.English, p)
	if err != nil || plan.TargetMode != MenuModeClassic || be.findCalls != 0 {
		t.Fatalf("plan install on non-Win11: plan=%+v err=%v findCalls=%d", plan, err, be.findCalls)
	}
	if _, err := plan.Apply(); err != nil {
		t.Fatal(err)
	}
	langPlan, err := planWindowsLanguageWith(reg, exe, "zh-CN", i18n.Chinese, p)
	if err != nil || langPlan.TargetMode != MenuModeClassic || !langPlan.Pending() || be.findCalls != 0 {
		t.Fatalf("plan language on non-Win11: plan=%+v err=%v findCalls=%d", langPlan, err, be.findCalls)
	}
	uninstallPlan, err := planWindowsMenuWith(reg, exe, true, i18n.English, p)
	if err != nil || uninstallPlan.TargetMode != MenuModeNone || be.findCalls != 0 {
		t.Fatalf("plan uninstall on non-Win11: plan=%+v err=%v findCalls=%d", uninstallPlan, err, be.findCalls)
	}
}

func TestWindowsMenuPlanApplyEarlyFailureReceipt(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "obit.exe")
	if err := os.WriteFile(exe, []byte("exe"), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Run("register_failure_preserves_full_remaining_queue", func(t *testing.T) {
		reg := &lockedRegistry{trees: map[string]Tree{}}
		seedLegacy1xRegistration(t, reg, exe, i18n.English)
		be, sl := newFakeSparseBackend(), &fakeShellLang{}
		be.regErr = errors.New("developer mode disabled")
		p, _ := newTestPlatform(t, true, true, true, be, sl)

		plan, err := planWindowsMenuWith(reg, exe, false, i18n.English, p)
		if err != nil {
			t.Fatal(err)
		}
		wantRemaining := plan.plannedKeys()
		receipt, err := plan.Apply()
		if err == nil {
			t.Fatal("expected register error")
		}
		if len(receipt.Applied) != 0 || !reflect.DeepEqual(receipt.Remaining, wantRemaining) {
			t.Fatalf("register failure receipt: applied=%v remaining=%v want=%v", receipt.Applied, receipt.Remaining, wantRemaining)
		}
	})

	t.Run("shell_language_write_failure_reports_applied_and_remaining", func(t *testing.T) {
		reg := &lockedRegistry{trees: map[string]Tree{}}
		seedLegacy1xRegistration(t, reg, exe, i18n.English)
		be, sl := newFakeSparseBackend(), &fakeShellLang{writeErr: errors.New("registry write denied")}
		p, _ := newTestPlatform(t, true, true, true, be, sl)

		plan, err := planWindowsMenuWith(reg, exe, false, i18n.English, p)
		if err != nil {
			t.Fatal(err)
		}
		keys := plan.plannedKeys()
		receipt, err := plan.Apply()
		if err == nil {
			t.Fatal("expected shell language write error")
		}
		if !reflect.DeepEqual(receipt.Applied, keys[:1]) || !reflect.DeepEqual(receipt.Remaining, keys[1:]) {
			t.Fatalf("shell write failure receipt: applied=%v remaining=%v keys=%v", receipt.Applied, receipt.Remaining, keys)
		}
	})

	t.Run("remove_and_shell_delete_failures_report_exact_remaining", func(t *testing.T) {
		reg := &lockedRegistry{trees: map[string]Tree{}}
		be, sl := newFakeSparseBackend(), &fakeShellLang{}
		p, _ := newTestPlatform(t, true, true, true, be, sl)
		installPlan, err := planWindowsMenuWith(reg, exe, false, i18n.English, p)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := installPlan.Apply(); err != nil {
			t.Fatal(err)
		}

		be.remErr = errors.New("remove failed")
		uninstallPlan, err := planWindowsMenuWith(reg, exe, true, i18n.English, p)
		if err != nil {
			t.Fatal(err)
		}
		keys := uninstallPlan.plannedKeys()
		receipt, err := uninstallPlan.Apply()
		if err == nil || len(receipt.Applied) != 0 || !reflect.DeepEqual(receipt.Remaining, keys) {
			t.Fatalf("remove failure receipt: err=%v applied=%v remaining=%v keys=%v", err, receipt.Applied, receipt.Remaining, keys)
		}

		be.remErr = nil
		sl.deleteErr = errors.New("delete shell key failed")
		receipt, err = uninstallPlan.Apply()
		if err == nil || !reflect.DeepEqual(receipt.Applied, keys[:1]) || !reflect.DeepEqual(receipt.Remaining, keys[1:]) {
			t.Fatalf("shell delete failure receipt: err=%v applied=%v remaining=%v keys=%v", err, receipt.Applied, receipt.Remaining, keys)
		}
	})
}

func TestAppxManifestTemplatesStayIdentical(t *testing.T) {
	assetPath := filepath.Join("assets", "AppxManifest.xml.tmpl")
	shellExtPath := filepath.Join("..", "..", "windows", "shell-ext", "manifest", "AppxManifest.xml.tmpl")
	assetBytes, err := os.ReadFile(assetPath)
	if err != nil {
		t.Fatalf("read %s: %v", assetPath, err)
	}
	shellExtBytes, err := os.ReadFile(shellExtPath)
	if err != nil {
		t.Fatalf("read %s: %v", shellExtPath, err)
	}
	embeddedBytes, err := sparseAssetsFS.ReadFile("assets/AppxManifest.xml.tmpl")
	if err != nil {
		t.Fatalf("read embedded manifest: %v", err)
	}
	if !bytes.Equal(assetBytes, shellExtBytes) {
		t.Fatalf("manifest templates drifted: %s (%d bytes) != %s (%d bytes)", assetPath, len(assetBytes), shellExtPath, len(shellExtBytes))
	}
	if !bytes.Equal(assetBytes, embeddedBytes) {
		t.Fatalf("embedded manifest template differs from %s", assetPath)
	}
}

func TestWin11AUMIDLanguageMismatchIsInfoNotRepair(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "obit.exe")
	if err := os.WriteFile(exe, []byte("exe"), 0o600); err != nil {
		t.Fatal(err)
	}
	reg := &lockedRegistry{trees: map[string]Tree{}}
	be, sl := newFakeSparseBackend(), &fakeShellLang{}
	p, _ := newTestPlatform(t, true, true, true, be, sl)

	installPlan, err := planWindowsMenuWith(reg, exe, false, i18n.Chinese, p)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := installPlan.Apply(); err != nil {
		t.Fatal(err)
	}
	// Simulate `obit config --language en` updating only HKCU\Software\FileTomb\Shell\Language.
	sl.value = "en"
	st, err := inspectWindowsMenuWith(reg, exe, i18n.English, i18n.NewLocalizer(i18n.English), p)
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode != MenuModeWin11TopLevel || !st.Installed || st.Current || !st.LabelLanguageMismatch {
		t.Fatalf("expected LabelLanguageMismatch=true, got %+v", st)
	}
	if !strings.Contains(st.Detail, "Menu labels are in Chinese; the interface is in English.") {
		t.Fatalf("unexpected mismatch detail: %q", st.Detail)
	}

	// Missing AUMID is a real repair issue, not a language mismatch.
	delete(reg.trees, `AppUserModelId\`+AppID)
	broken, err := inspectWindowsMenuWith(reg, exe, i18n.English, nil, p)
	if err != nil || broken.LabelLanguageMismatch || broken.Current {
		t.Fatalf("missing AUMID must not set LabelLanguageMismatch: %+v %v", broken, err)
	}
}

func TestWin11AUMIDFourLanguageMismatch(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "obit.exe")
	if err := os.WriteFile(exe, []byte("exe"), 0o600); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name      string
		installed i18n.Language
		current   i18n.Language
		wantSub   string
	}{
		// Cross-group transitions report the exact Shell\Language rather than AUMID order.
		{"en_to_zhTW", i18n.English, i18n.TraditionalChinese, "右鍵選單標籤為英文，目前介面為繁體中文"},
		{"ja_to_zhTW", i18n.Japanese, i18n.TraditionalChinese, "右鍵選單標籤為日語，目前介面為繁體中文"},
		{"zhCN_to_ja", i18n.Chinese, i18n.Japanese, "右クリックメニューのラベルは簡体字中国語、現在の表示言語は日本語"},
		{"zhTW_to_ja", i18n.TraditionalChinese, i18n.Japanese, "右クリックメニューのラベルは繁体字中国語、現在の表示言語は日本語"},
		{"zhTW_to_en", i18n.TraditionalChinese, i18n.English, "Menu labels are in Traditional Chinese; the interface is in English."},
		{"ja_to_zhCN", i18n.Japanese, i18n.Chinese, "右键菜单的标签是日语，当前界面是简体中文"},
		// Same-AUMID pairs (zh-CN <-> zh-TW share "文件墓碑 FileTomb", en <-> ja share "FileTomb").
		{"zhCN_to_zhTW", i18n.Chinese, i18n.TraditionalChinese, "右鍵選單標籤為簡體中文，目前介面為繁體中文"},
		{"zhTW_to_zhCN", i18n.TraditionalChinese, i18n.Chinese, "右键菜单的标签是繁体中文，当前界面是简体中文"},
		{"en_to_ja", i18n.English, i18n.Japanese, "右クリックメニューのラベルは英語、現在の表示言語は日本語"},
		{"ja_to_en", i18n.Japanese, i18n.English, "Menu labels are in Japanese; the interface is in English."},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reg := &lockedRegistry{trees: map[string]Tree{}}
			be, sl := newFakeSparseBackend(), &fakeShellLang{}
			p, _ := newTestPlatform(t, true, true, true, be, sl)
			p.uiLangSetting = func() string { return string(tc.installed) }
			installPlan, err := planWindowsMenuWith(reg, exe, false, tc.installed, p)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := installPlan.Apply(); err != nil {
				t.Fatal(err)
			}
			if sl.value != string(tc.installed) {
				t.Fatalf("expected Shell\\Language=%q after install, got %q", tc.installed, sl.value)
			}
			// Switch configured UI language without refreshing the context menu.
			p.uiLangSetting = func() string { return string(tc.current) }
			l := i18n.NewLocalizer(tc.current)
			st, err := inspectWindowsMenuWith(reg, exe, tc.current, l, p)
			if err != nil {
				t.Fatal(err)
			}
			if st.Mode != MenuModeWin11TopLevel || !st.Installed || st.Current || !st.LabelLanguageMismatch {
				t.Fatalf("expected LabelLanguageMismatch=true, got %+v", st)
			}
			if !strings.Contains(st.Detail, tc.wantSub) {
				t.Fatalf("detail %q does not contain %q", st.Detail, tc.wantSub)
			}
		})
	}
}

func TestWin11ShellLanguageFallbackAndIntegrity(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "obit.exe")
	if err := os.WriteFile(exe, []byte("exe"), 0o600); err != nil {
		t.Fatal(err)
	}
	// When Shell\Language is empty or "auto", fall back to AUMID DisplayName comparison.
	for _, shellVal := range []string{"", i18n.Auto} {
		t.Run("fallback_"+shellVal, func(t *testing.T) {
			reg := &lockedRegistry{trees: map[string]Tree{}}
			be, sl := newFakeSparseBackend(), &fakeShellLang{}
			p, _ := newTestPlatform(t, true, true, true, be, sl)
			installPlan, err := planWindowsMenuWith(reg, exe, false, i18n.Chinese, p)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := installPlan.Apply(); err != nil {
				t.Fatal(err)
			}
			sl.value = shellVal
			st, err := inspectWindowsMenuWith(reg, exe, i18n.English, i18n.NewLocalizer(i18n.English), p)
			if err != nil {
				t.Fatal(err)
			}
			if !st.LabelLanguageMismatch || st.Current || !strings.Contains(st.Detail, "Menu labels are in Chinese; the interface is in English.") {
				t.Fatalf("expected AUMID fallback mismatch, got %+v", st)
			}
		})
	}
	// Missing AUMID must still require repair even when Shell\Language differs.
	t.Run("missing_aumid_still_needs_repair", func(t *testing.T) {
		reg := &lockedRegistry{trees: map[string]Tree{}}
		be, sl := newFakeSparseBackend(), &fakeShellLang{}
		p, _ := newTestPlatform(t, true, true, true, be, sl)
		p.uiLangSetting = func() string { return string(i18n.Japanese) }
		installPlan, err := planWindowsMenuWith(reg, exe, false, i18n.Japanese, p)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := installPlan.Apply(); err != nil {
			t.Fatal(err)
		}
		delete(reg.trees, `AppUserModelId\`+AppID)
		p.uiLangSetting = func() string { return string(i18n.TraditionalChinese) }
		st, err := inspectWindowsMenuWith(reg, exe, i18n.TraditionalChinese, i18n.NewLocalizer(i18n.TraditionalChinese), p)
		if err != nil {
			t.Fatal(err)
		}
		if st.LabelLanguageMismatch || st.Current {
			t.Fatalf("missing AUMID must not report benign language mismatch: %+v", st)
		}
	})
}

func TestWinRTFindPackagesReadOnlySmoke(t *testing.T) {
	// Pure read-only WinRT PackageManager ABI verification on real Windows.
	pkgs, err := (winrtSparseBackend{}).Find(SparsePackageName, SparsePackagePublisher)
	if err != nil {
		t.Fatalf("WinRT PackageManager.FindPackagesForUser failed: %v", err)
	}
	t.Logf("read-only WinRT FindPackagesForUser returned %d package(s)", len(pkgs))
}
