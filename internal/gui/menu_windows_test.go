//go:build windows

package gui

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/woodfishhhh/obituary/internal/contextmenu"
)

type fakeSparse struct {
	pkgs     map[string]contextmenu.SparsePackageInfo
	regCalls int
	remCalls int
}

func newFakeSparse() *fakeSparse {
	return &fakeSparse{pkgs: map[string]contextmenu.SparsePackageInfo{}}
}

func (f *fakeSparse) Find(name, publisher string) ([]contextmenu.SparsePackageInfo, error) {
	var out []contextmenu.SparsePackageInfo
	for _, pkg := range f.pkgs {
		if pkg.Name == name && pkg.Publisher == publisher {
			out = append(out, pkg)
		}
	}
	return out, nil
}

func (f *fakeSparse) Register(manifestPath, externalLocation string) (contextmenu.SparsePackageInfo, error) {
	f.regCalls++
	info := contextmenu.SparsePackageInfo{
		Name:             contextmenu.SparsePackageName,
		Publisher:        contextmenu.SparsePackagePublisher,
		FullName:         contextmenu.SparsePackageName + "_2.0.0.0_x64__fake",
		FamilyName:       contextmenu.SparsePackageName + "_fake",
		InstalledPath:    filepath.Dir(manifestPath),
		ExternalLocation: externalLocation,
	}
	f.pkgs[info.FullName] = info
	return info, nil
}

func (f *fakeSparse) Remove(fullName string) error {
	f.remCalls++
	delete(f.pkgs, fullName)
	return nil
}

func setupWin11Fixture(t *testing.T, devMode *bool, withDLL bool) (*API, *fakeMenu, *fakeSparse) {
	t.Helper()
	a, root := fixture(t)
	if withDLL {
		write(t, filepath.Join(root, contextmenu.ShellExtDLL), "dll")
	}
	sparse := newFakeSparse()
	restore := contextmenu.SetWindowsProbeForTesting(
		func() bool { return true },
		func() bool { return *devMode },
		sparse,
	)
	t.Cleanup(restore)
	t.Cleanup(func() { _ = contextmenu.DeleteShellLanguage() })
	return a, a.deps.ContextMenu.(*fakeMenu), sparse
}

func seedLegacyMenuKey(t *testing.T, reg *fakeMenu) {
	t.Helper()
	tree := contextmenu.Tree{
		"": {"MUIVerb": "Add to Obituary"},
	}
	data, err := json.Marshal(tree)
	if err != nil {
		t.Fatal(err)
	}
	tree[""]["ObituaryOwner"] = "obituary-context-menu-v1"
	tree[""]["ObituaryManifest"] = string(data)
	reg.trees[`*\shell\Obituary.Mark`] = tree
}

func TestWin11TopLevelMenuAndLanguageSync(t *testing.T) {
	useSystemLocale(t)
	devMode := true
	a, reg, sparse := setupWin11Fixture(t, &devMode, true)
	a.deps.SystemLanguage = func() string { return "zh-CN" }

	plan, err := a.PlanContextMenu(true)
	if err != nil || len(plan.Changes) == 0 {
		t.Fatalf("plan win11: %+v %v", plan, err)
	}
	receipt, err := a.ApplyPlan(plan.ID)
	if err != nil || receipt.Error != "" || sparse.regCalls != 1 {
		t.Fatalf("apply win11: %+v %v reg=%d", receipt, err, sparse.regCalls)
	}
	st, err := a.Settings()
	if err != nil || st.ContextMenuMode != contextmenu.MenuModeWin11TopLevel || !st.ContextMenuCurrent || !st.IsWindows11 || !st.DeveloperMode || !st.ShellExtPresent {
		t.Fatalf("win11 settings: %+v %v", st, err)
	}
	if _, hasClassic := reg.trees[`*\shell\FileTomb.Mark`]; hasClassic {
		t.Fatalf("win11 mode unexpectedly wrote classic verb: %+v", reg.trees)
	}
	assertWin11LanguageSwitch(t, a, reg)
	assertWin11Uninstall(t, a, reg, sparse)
}

func assertWin11LanguageSwitch(t *testing.T, a *API, reg *fakeMenu) {
	t.Helper()
	langPlan, err := a.PlanLanguage("en")
	if err != nil || len(langPlan.Changes) < 2 {
		t.Fatalf("plan lang win11: %+v %v", langPlan, err)
	}
	receipt, err := a.ApplyPlan(langPlan.ID)
	if err != nil || receipt.Error != "" {
		t.Fatalf("apply lang win11: %+v %v", receipt, err)
	}
	shellLang, err := contextmenu.ReadShellLanguage()
	if err != nil || shellLang != "en" {
		t.Fatalf("shell language = %q (%v), want en", shellLang, err)
	}
	if _, hasClassic := reg.trees[`*\shell\FileTomb.Mark`]; hasClassic {
		t.Fatalf("language switch re-added classic verb: %+v", reg.trees)
	}
	st, err := a.Settings()
	if err != nil || st.ContextMenuMode != contextmenu.MenuModeWin11TopLevel || !st.ContextMenuCurrent {
		t.Fatalf("settings after lang switch: %+v %v", st, err)
	}
}

func assertWin11Uninstall(t *testing.T, a *API, reg *fakeMenu, sparse *fakeSparse) {
	t.Helper()
	offPlan, err := a.PlanContextMenu(false)
	if err != nil || len(offPlan.Changes) == 0 {
		t.Fatalf("plan uninstall: %+v %v", offPlan, err)
	}
	receipt, err := a.ApplyPlan(offPlan.ID)
	if err != nil || receipt.Error != "" || sparse.remCalls != 1 || len(reg.trees) != 0 {
		t.Fatalf("apply uninstall: %+v %v rem=%d trees=%v", receipt, err, sparse.remCalls, reg.trees)
	}
	if lang, err := contextmenu.ReadShellLanguage(); err != nil || lang != "" {
		t.Fatalf("shell language remained after uninstall: %q %v", lang, err)
	}
}

func TestWin11ClassicFallbackAndUpgradeOnDevMode(t *testing.T) {
	useSystemLocale(t)
	devMode := false
	a, reg, sparse := setupWin11Fixture(t, &devMode, true)

	plan, err := a.PlanContextMenu(true)
	if err != nil || len(plan.Changes) == 0 {
		t.Fatalf("plan fallback: %+v %v", plan, err)
	}
	if receipt, err := a.ApplyPlan(plan.ID); err != nil || receipt.Error != "" {
		t.Fatalf("apply fallback: %+v %v", receipt, err)
	}
	st, err := a.Settings()
	if err != nil || st.ContextMenuMode != contextmenu.MenuModeClassic || !st.ContextMenuCurrent || !st.IsWindows11 || st.DeveloperMode || st.ContextMenuFallbackReason != contextmenu.FallbackDeveloperModeOff {
		t.Fatalf("fallback settings: %+v %v", st, err)
	}

	devMode = true
	upgrade, err := a.PlanContextMenu(true)
	if err != nil || len(upgrade.Changes) == 0 {
		t.Fatalf("plan upgrade: %+v %v", upgrade, err)
	}
	if receipt, err := a.ApplyPlan(upgrade.ID); err != nil || receipt.Error != "" || sparse.regCalls != 1 {
		t.Fatalf("apply upgrade: %+v %v reg=%d", receipt, err, sparse.regCalls)
	}
	if _, hasClassic := reg.trees[`*\shell\FileTomb.Mark`]; hasClassic {
		t.Fatalf("classic verb remained after win11 upgrade: %+v", reg.trees)
	}
	st, err = a.Settings()
	if err != nil || st.ContextMenuMode != contextmenu.MenuModeWin11TopLevel || !st.ContextMenuCurrent {
		t.Fatalf("upgraded settings: %+v %v", st, err)
	}
}

func TestWin11LegacyMenuDetectedAndMigrated(t *testing.T) {
	useSystemLocale(t)
	devMode := true
	a, reg, sparse := setupWin11Fixture(t, &devMode, true)
	seedLegacyMenuKey(t, reg)

	st, err := a.Settings()
	if err != nil || !st.LegacyMenuDetected || !st.ContextMenuInstalled || st.ContextMenuCurrent {
		t.Fatalf("legacy settings: %+v %v", st, err)
	}
	plan, err := a.PlanContextMenu(true)
	if err != nil || len(plan.Changes) == 0 {
		t.Fatalf("plan migrate: %+v %v", plan, err)
	}
	if receipt, err := a.ApplyPlan(plan.ID); err != nil || receipt.Error != "" || sparse.regCalls != 1 {
		t.Fatalf("apply migrate: %+v %v reg=%d", receipt, err, sparse.regCalls)
	}
	if _, hasLegacy := reg.trees[`*\shell\Obituary.Mark`]; hasLegacy {
		t.Fatalf("legacy key survived migration: %+v", reg.trees)
	}
	st, err = a.Settings()
	if err != nil || st.LegacyMenuDetected || st.ContextMenuMode != contextmenu.MenuModeWin11TopLevel || !st.ContextMenuCurrent {
		t.Fatalf("migrated settings: %+v %v", st, err)
	}
}

func TestOpenDeveloperSettingsUsesStrictAllowlist(t *testing.T) {
	a, _ := fixture(t)
	var opened []string
	oldExec := shellExecuteURI
	shellExecuteURI = func(uri string) error {
		opened = append(opened, uri)
		return nil
	}
	t.Cleanup(func() { shellExecuteURI = oldExec })

	if err := a.OpenDeveloperSettings(); err != nil {
		t.Fatal(err)
	}
	if len(opened) != 1 || opened[0] != contextmenu.DeveloperSettingsURI {
		t.Fatalf("opened = %v, want [%s]", opened, contextmenu.DeveloperSettingsURI)
	}
	for _, bad := range []string{"https://example.com", "cmd.exe", "ms-settings:developers & calc", ""} {
		if err := openAllowlistedSettingsURI(bad); err == nil || !strings.Contains(err.Error(), "not allowed") {
			t.Fatalf("disallowed URI %q accepted: %v", bad, err)
		}
	}
	if len(opened) != 1 {
		t.Fatalf("disallowed URI reached launcher: %v", opened)
	}
}
