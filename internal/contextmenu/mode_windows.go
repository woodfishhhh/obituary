//go:build windows

package contextmenu

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"github.com/woodfishhhh/obituary/internal/buildinfo"
	"github.com/woodfishhhh/obituary/internal/config"
	"github.com/woodfishhhh/obituary/internal/i18n"
	"github.com/woodfishhhh/obituary/internal/pathutil"
)

// WindowsMenuMode identifies the active Windows context menu presentation.
type WindowsMenuMode string

const (
	MenuModeNone          WindowsMenuMode = "none"
	MenuModeClassic       WindowsMenuMode = "classic"
	MenuModeWin11TopLevel WindowsMenuMode = "win11_top_level"
)

// FallbackReason explains why Windows 11 is using the classic menu instead of
// the top-level Sparse Package menu.
type FallbackReason string

const (
	FallbackNone             FallbackReason = ""
	FallbackWin10            FallbackReason = "win10"
	FallbackDeveloperModeOff FallbackReason = "developer_mode_off"
	FallbackMissingDLL       FallbackReason = "missing_dll"
)

// WindowsMenuStatus is the structured inspection result consumed by CLI
// (`init`, `doctor`) and the desktop GUI settings page.
type WindowsMenuStatus struct {
	Mode                  WindowsMenuMode `json:"mode"`
	Installed             bool            `json:"installed"`
	Current               bool            `json:"current"`
	IsWindows11           bool            `json:"isWindows11"`
	DeveloperMode         bool            `json:"developerMode"`
	ShellExtPresent       bool            `json:"shellExtPresent"`
	ShellExtPath          string          `json:"shellExtPath,omitempty"`
	SparseRegistered      bool            `json:"sparseRegistered"`
	SparsePackageFullName string          `json:"sparsePackageFullName,omitempty"`
	SparseExternalPath    string          `json:"sparseExternalPath,omitempty"`
	LegacyMenuDetected    bool            `json:"legacyMenuDetected"`
	ClassicResidual       bool            `json:"classicResidual"`
	LabelLanguageMismatch bool            `json:"labelLanguageMismatch"`
	FallbackReason        FallbackReason  `json:"fallbackReason,omitempty"`
	DeveloperSettingsURI  string          `json:"developerSettingsUri"`
	Detail                string          `json:"detail"`
}

// WindowsMenuPlan previews and applies a complete Windows context menu change,
// coordinating Sparse Package registration, shell language key and HKCU verbs.
type WindowsMenuPlan struct {
	TargetMode       WindowsMenuMode
	FallbackReason   FallbackReason
	Uninstall        bool
	SparseAction     string // "", "register", "remove"
	SparseDir        string
	ExternalLocation string
	Version          string
	Arch             string
	RemovePackages   []string
	ShellLanguage    string
	RemoveShellLang  bool
	RegistryChanges  []Change

	reg      Registry
	platform windowsPlatform
}

// Pending reports whether applying this plan performs any mutation.
func (p *WindowsMenuPlan) Pending() bool {
	if p == nil {
		return false
	}
	return p.SparseAction != "" || p.ShellLanguage != "" || p.RemoveShellLang || len(p.RegistryChanges) > 0
}

type windowsPlatform struct {
	isWin11         func() bool
	devMode         func() bool
	shellExt        func(string) (string, bool)
	sparseDir       func() (string, error)
	backend         func() SparseBackend
	readShellLang   func() (string, error)
	writeShellLang  func(string) error
	deleteShellLang func() error
	uiLangSetting   func() string
	version         func() string
	arch            func() string
}

var (
	probeIsWin11 func() bool
	probeDevMode func() bool
)

// SetWindowsProbeForTesting overrides Win11 / Developer Mode detection and
// CurrentSparse until the returned restore function is called.
func SetWindowsProbeForTesting(isWin11, devMode func() bool, backend SparseBackend) func() {
	oldWin11, oldDev, oldSparse := probeIsWin11, probeDevMode, CurrentSparse
	probeIsWin11, probeDevMode, CurrentSparse = isWin11, devMode, backend
	return func() {
		probeIsWin11, probeDevMode, CurrentSparse = oldWin11, oldDev, oldSparse
	}
}

func defaultWindowsPlatform() windowsPlatform {
	isWin11 := IsWindows11
	if probeIsWin11 != nil {
		isWin11 = probeIsWin11
	}
	devMode := DeveloperModeEnabled
	if probeDevMode != nil {
		devMode = probeDevMode
	}
	return windowsPlatform{
		isWin11:         isWin11,
		devMode:         devMode,
		shellExt:        ShellExtPath,
		sparseDir:       SparseDir,
		backend:         defaultSparseBackend,
		readShellLang:   ReadShellLanguage,
		writeShellLang:  WriteShellLanguage,
		deleteShellLang: DeleteShellLanguage,
		uiLangSetting:   configuredUILanguage,
		version:         func() string { return buildinfo.Version },
		arch:            currentArch,
	}
}

func configuredUILanguage() string {
	cfg, err := config.Load()
	if err != nil || !i18n.Valid(cfg.UI.Language) {
		return i18n.Auto
	}
	return cfg.UI.Language
}

func decideWindowsMode(isWin11, devMode, dllPresent bool) (WindowsMenuMode, FallbackReason) {
	if !isWin11 {
		return MenuModeClassic, FallbackWin10
	}
	if !dllPresent {
		return MenuModeClassic, FallbackMissingDLL
	}
	if !devMode {
		return MenuModeClassic, FallbackDeveloperModeOff
	}
	return MenuModeWin11TopLevel, FallbackNone
}

// InspectWindowsMenu inspects both Win11 Sparse Package and classic menu state.
func InspectWindowsMenu(reg Registry, executable string, language i18n.Language) (WindowsMenuStatus, error) {
	return InspectWindowsMenuDisplay(reg, executable, language, nil)
}

// InspectWindowsMenuDisplay inspects Windows menu state with localized diagnostics.
func InspectWindowsMenuDisplay(reg Registry, executable string, language i18n.Language, l *i18n.Localizer) (WindowsMenuStatus, error) {
	return inspectWindowsMenuWith(reg, executable, language, l, defaultWindowsPlatform())
}

func (p windowsPlatform) findSparsePackages() ([]SparsePackageInfo, error) {
	if !p.isWin11() {
		return nil, nil
	}
	return p.backend().Find(SparsePackageName, SparsePackagePublisher)
}

func inspectWindowsMenuWith(reg Registry, executable string, language i18n.Language, l *i18n.Localizer, p windowsPlatform) (WindowsMenuStatus, error) {
	st := WindowsMenuStatus{
		Mode:                 MenuModeNone,
		IsWindows11:          p.isWin11(),
		DeveloperMode:        p.devMode(),
		DeveloperSettingsURI: DeveloperSettingsURI,
	}
	st.ShellExtPath, st.ShellExtPresent = p.shellExt(executable)
	pkgs, err := p.findSparsePackages()
	if err != nil {
		return st, err
	}
	legacyFound, err := existingPaths(reg, legacyClassicPaths())
	if err != nil {
		return st, err
	}
	st.LegacyMenuDetected = len(legacyFound) > 0
	classicVerbs, err := existingPaths(reg, classicVerbPaths())
	if err != nil {
		return st, err
	}
	st.ClassicResidual = len(classicVerbs) > 0
	if len(pkgs) > 0 {
		return inspectWin11Active(st, reg, executable, language, l, p, pkgs[0])
	}
	return inspectClassicOrAbsent(st, reg, executable, language, l)
}

func inspectWin11Active(st WindowsMenuStatus, reg Registry, executable string, language i18n.Language, l *i18n.Localizer, p windowsPlatform, pkg SparsePackageInfo) (WindowsMenuStatus, error) {
	st.Mode = MenuModeWin11TopLevel
	st.Installed = true
	st.SparseRegistered = true
	st.SparsePackageFullName = pkg.FullName
	st.SparseExternalPath = pkg.ExternalLocation
	absExe, err := pathutil.Abs(executable)
	if err != nil {
		return st, err
	}
	wantExt := filepath.Dir(absExe)
	if st.SparseExternalPath == "" {
		if dir, err := p.sparseDir(); err == nil {
			if rec, ok, _ := readSparseReceipt(dir); ok {
				st.SparseExternalPath = rec.ExternalLocation
			}
		}
	}
	aumidOK, err := appUserModelMatches(reg, language)
	if err != nil {
		return st, err
	}
	problems := win11Problems(st, wantExt, aumidOK)
	if len(problems) == 0 || (!aumidOK && len(problems) == 1) {
		detail, mismatch, err := win11LanguageMismatch(reg, p, language, aumidOK, l)
		if err != nil {
			return st, err
		}
		if mismatch {
			st.LabelLanguageMismatch = true
			st.Detail = detail
			return st, nil
		}
	}
	if len(problems) == 0 {
		st.Current = true
		st.Detail = localizeOrDefault(l, "cli.context_menu.win11_active",
			fmt.Sprintf("Win11 top-level menu active (Sparse Package, developer mode); pointing to %s", wantExt),
			map[string]any{"Dir": wantExt})
		return st, nil
	}
	st.Detail = localizeOrDefault(l, "cli.context_menu.win11_needs_repair",
		fmt.Sprintf("Win11 top-level menu needs repair (%s); run obit init --context-menu --yes", strings.Join(problems, "; ")),
		map[string]any{"Problems": strings.Join(problems, "; ")})
	return st, nil
}

func win11LanguageMismatch(reg Registry, p windowsPlatform, language i18n.Language, aumidOK bool, l *i18n.Localizer) (string, bool, error) {
	shellLang, err := p.readShellLang()
	if err != nil {
		return "", false, err
	}
	if installed, ok := explicitMismatchedShellLang(shellLang, desiredShellLanguage(p.uiLangSetting(), language), language); ok {
		if !aumidOK {
			// Confirm AUMID is a valid alternate language rather than missing/corrupted.
			if _, valid, err := win11AUMIDLanguageMismatch(reg, language, l); err != nil || !valid {
				return "", false, err
			}
		}
		return labelLanguageMismatchNote(l, installed, language), true, nil
	}
	if aumidOK {
		return "", false, nil
	}
	return win11AUMIDLanguageMismatch(reg, language, l)
}

func explicitMismatchedShellLang(raw, desired string, current i18n.Language) (i18n.Language, bool) {
	shellLang := strings.TrimSpace(raw)
	if shellLang == "" || shellLang == i18n.Auto || shellLang == desired {
		return "", false
	}
	installed := i18n.Language(shellLang)
	if !i18n.IsSupported(installed) || installed == current {
		return "", false
	}
	return installed, true
}

func win11AUMIDLanguageMismatch(reg Registry, language i18n.Language, l *i18n.Localizer) (string, bool, error) {
	for _, other := range i18n.SupportedLanguages() {
		if other == language {
			continue
		}
		altOK, err := appUserModelMatches(reg, other)
		if err != nil {
			return "", false, err
		}
		if altOK {
			return labelLanguageMismatchNote(l, other, language), true, nil
		}
	}
	return "", false, nil
}

func win11Problems(st WindowsMenuStatus, wantExt string, aumidOK bool) []string {
	var problems []string
	if !st.ShellExtPresent {
		problems = append(problems, ShellExtDLL+" is missing")
	}
	if !sameWindowsPath(st.SparseExternalPath, wantExt) {
		problems = append(problems, fmt.Sprintf("package points to %q instead of %q", st.SparseExternalPath, wantExt))
	}
	if st.LegacyMenuDetected {
		problems = append(problems, "legacy 1.x Obituary.* keys remain")
	}
	if st.ClassicResidual {
		problems = append(problems, "residual classic menu keys remain")
	}
	if !aumidOK {
		problems = append(problems, `AppUserModelId\`+AppID+" needs update")
	}
	return problems
}

func inspectClassicOrAbsent(st WindowsMenuStatus, reg Registry, executable string, language i18n.Language, l *i18n.Localizer) (WindowsMenuStatus, error) {
	classic, err := InspectDisplay(reg, executable, language, l)
	if err != nil {
		return st, err
	}
	st.Installed = classic.Installed
	st.Current = classic.Current && !st.LegacyMenuDetected
	st.LabelLanguageMismatch = classic.LabelLanguageMismatch
	st.Detail = classic.Detail
	if !st.Installed {
		_, st.FallbackReason = decideWindowsMode(st.IsWindows11, st.DeveloperMode, st.ShellExtPresent)
		return st, nil
	}
	st.Mode = MenuModeClassic
	_, st.FallbackReason = decideWindowsMode(st.IsWindows11, st.DeveloperMode, st.ShellExtPresent)
	if st.IsWindows11 && st.Current {
		switch st.FallbackReason {
		case FallbackDeveloperModeOff:
			first := localizeOrDefault(l, "cli.context_menu.win11_classic_dev_off",
				"classic context menu active (Show more options); enable Windows Developer Mode to upgrade to Win11 top-level menu",
				nil)
			_, rest, hasRest := strings.Cut(st.Detail, "\n")
			if hasRest {
				st.Detail = first + "\n" + rest
			} else {
				st.Detail = first
			}
		case FallbackMissingDLL:
			if info, err := os.Stat(executable); err == nil && info.Mode().IsRegular() {
				st.Current = false
				st.Detail = localizeOrDefault(l, "cli.context_menu.win11_missing_dll",
					fmt.Sprintf("classic context menu active; %s is missing beside %s", ShellExtDLL, executable),
					map[string]any{"DLL": ShellExtDLL, "Exe": executable})
			}
		}
	}
	return st, nil
}

// PlanWindowsMenu builds the unified Win11Sparse / Classic / Uninstall plan.
func PlanWindowsMenu(reg Registry, executable string, remove bool, language i18n.Language) (*WindowsMenuPlan, error) {
	return planWindowsMenuWith(reg, executable, remove, language, defaultWindowsPlatform())
}

func planWindowsMenuWith(reg Registry, executable string, remove bool, language i18n.Language, p windowsPlatform) (*WindowsMenuPlan, error) {
	absExe, err := validateMenuExecutable(executable)
	if err != nil {
		return nil, err
	}
	sparseDir, err := p.sparseDir()
	if err != nil {
		return nil, err
	}
	pkgs, err := p.findSparsePackages()
	if err != nil {
		return nil, err
	}
	plan := &WindowsMenuPlan{
		Uninstall:        remove,
		SparseDir:        sparseDir,
		ExternalLocation: filepath.Dir(absExe),
		Version:          p.version(),
		Arch:             p.arch(),
		reg:              reg,
		platform:         p,
	}
	if remove {
		return fillUninstallPlan(plan, absExe, language, pkgs)
	}
	_, dllPresent := p.shellExt(absExe)
	plan.TargetMode, plan.FallbackReason = decideWindowsMode(p.isWin11(), p.devMode(), dllPresent)
	if plan.TargetMode == MenuModeWin11TopLevel {
		return fillWin11Plan(plan, language, pkgs)
	}
	return fillClassicPlan(plan, absExe, language, pkgs)
}

func fillUninstallPlan(plan *WindowsMenuPlan, absExe string, language i18n.Language, pkgs []SparsePackageInfo) (*WindowsMenuPlan, error) {
	plan.TargetMode = MenuModeNone
	for _, pkg := range pkgs {
		plan.RemovePackages = append(plan.RemovePackages, pkg.FullName)
	}
	if len(plan.RemovePackages) > 0 || sparseDirPresent(plan.SparseDir) {
		plan.SparseAction = "remove"
	}
	shellLang, err := plan.platform.readShellLang()
	if err != nil {
		return nil, err
	}
	if shellLang != "" || plan.SparseAction == "remove" {
		plan.RemoveShellLang = true
	}
	changes, err := PlanLanguage(plan.reg, absExe, true, language)
	if err != nil {
		return nil, err
	}
	plan.RegistryChanges = changes
	return plan, nil
}

func fillWin11Plan(plan *WindowsMenuPlan, language i18n.Language, pkgs []SparsePackageInfo) (*WindowsMenuPlan, error) {
	needsReg, err := sparseNeedsRegister(plan.SparseDir, plan.ExternalLocation, plan.Version, plan.Arch, pkgs)
	if err != nil {
		return nil, err
	}
	if needsReg {
		plan.SparseAction = "register"
	}
	desiredLang := desiredShellLanguage(plan.platform.uiLangSetting(), language)
	currentLang, err := plan.platform.readShellLang()
	if err != nil {
		return nil, err
	}
	if currentLang != desiredLang {
		plan.ShellLanguage = desiredLang
	}
	changes, err := planWin11Registry(plan.reg, language)
	if err != nil {
		return nil, err
	}
	plan.RegistryChanges = changes
	return plan, nil
}

func fillClassicPlan(plan *WindowsMenuPlan, absExe string, language i18n.Language, pkgs []SparsePackageInfo) (*WindowsMenuPlan, error) {
	for _, pkg := range pkgs {
		plan.RemovePackages = append(plan.RemovePackages, pkg.FullName)
	}
	if len(plan.RemovePackages) > 0 || sparseDirPresent(plan.SparseDir) {
		plan.SparseAction = "remove"
		plan.RemoveShellLang = true
	}
	changes, err := PlanLanguage(plan.reg, absExe, false, language)
	if err != nil {
		return nil, err
	}
	plan.RegistryChanges = changes
	return plan, nil
}

// PlanWindowsLanguage updates menu language cleanly without re-adding classic
// verbs when Win11 top-level mode is active.
func PlanWindowsLanguage(reg Registry, executable, setting string, resolved i18n.Language) (*WindowsMenuPlan, error) {
	return planWindowsLanguageWith(reg, executable, setting, resolved, defaultWindowsPlatform())
}

func planWindowsLanguageWith(reg Registry, executable, setting string, resolved i18n.Language, p windowsPlatform) (*WindowsMenuPlan, error) {
	if !i18n.Valid(setting) {
		return nil, fmt.Errorf("invalid language %q", setting)
	}
	pkgs, err := p.findSparsePackages()
	if err != nil {
		return nil, err
	}
	if len(pkgs) > 0 {
		return planWin11Language(reg, setting, resolved, p)
	}
	st, err := InspectLanguage(reg, executable, resolved)
	if err != nil || !st.Installed {
		return &WindowsMenuPlan{TargetMode: MenuModeNone, reg: reg, platform: p}, err
	}
	changes, err := PlanLanguage(reg, executable, false, resolved)
	if err != nil {
		return nil, err
	}
	return &WindowsMenuPlan{TargetMode: MenuModeClassic, RegistryChanges: changes, reg: reg, platform: p}, nil
}

func planWin11Language(reg Registry, setting string, resolved i18n.Language, p windowsPlatform) (*WindowsMenuPlan, error) {
	plan := &WindowsMenuPlan{TargetMode: MenuModeWin11TopLevel, reg: reg, platform: p}
	currentLang, err := p.readShellLang()
	if err != nil {
		return nil, err
	}
	if currentLang != setting {
		plan.ShellLanguage = setting
	}
	aumidChange, err := planAppUserModelChange(reg, resolved)
	if err != nil {
		return nil, err
	}
	if aumidChange != nil {
		plan.RegistryChanges = []Change{*aumidChange}
	}
	return plan, nil
}

func (p *WindowsMenuPlan) plannedKeys() []string {
	keys := make([]string, 0, len(p.RegistryChanges)+2)
	if p.SparseAction == "register" || p.SparseAction == "remove" {
		keys = append(keys, "Appx:"+SparsePackageName)
	}
	if p.ShellLanguage != "" {
		keys = append(keys, `HKCU\`+ShellRegKey+`\Language`)
	}
	if p.RemoveShellLang {
		keys = append(keys, `HKCU\`+ShellRegKey)
	}
	for _, change := range p.RegistryChanges {
		keys = append(keys, change.Path)
	}
	return keys
}

func completeReceiptStep(receipt *ApplyReceipt) {
	if len(receipt.Remaining) == 0 {
		return
	}
	receipt.Applied = append(receipt.Applied, receipt.Remaining[0])
	receipt.Remaining = receipt.Remaining[1:]
}

// Apply executes the planned Windows context menu changes in safe order:
//   - Win11 register: stage assets -> RegisterPackageByUriAsync -> receipt -> shell language -> clean owned classic/1.x verbs & update AUMID.
//   - Uninstall / downgrade to classic: RemovePackageAsync -> clean win11-shell -> delete shell language -> apply registry changes.
func (p *WindowsMenuPlan) Apply() (ApplyReceipt, error) {
	receipt := ApplyReceipt{Applied: []string{}, Remaining: []string{}}
	if p == nil || !p.Pending() {
		return receipt, nil
	}
	receipt.Remaining = p.plannedKeys()
	switch p.SparseAction {
	case "register":
		if err := p.applySparseRegister(); err != nil {
			return receipt, err
		}
		completeReceiptStep(&receipt)
	case "remove":
		if err := p.applySparseRemove(); err != nil {
			return receipt, err
		}
		completeReceiptStep(&receipt)
	}
	if p.ShellLanguage != "" {
		if err := p.platform.writeShellLang(p.ShellLanguage); err != nil {
			return receipt, err
		}
		completeReceiptStep(&receipt)
	}
	if p.RemoveShellLang {
		if err := p.platform.deleteShellLang(); err != nil {
			return receipt, err
		}
		completeReceiptStep(&receipt)
	}
	if len(p.RegistryChanges) > 0 {
		regReceipt, err := ApplyWithReceipt(p.reg, p.RegistryChanges)
		receipt.Applied = append(receipt.Applied, regReceipt.Applied...)
		receipt.Remaining = regReceipt.Remaining
		return receipt, err
	}
	return receipt, nil
}

func (p *WindowsMenuPlan) applySparseRegister() error {
	manifestPath, manifestHash, err := stageSparseAssets(p.SparseDir, p.Version, p.Arch)
	if err != nil {
		return err
	}
	info, err := p.platform.backend().Register(manifestPath, p.ExternalLocation)
	if err != nil {
		return err
	}
	rec := SparseReceipt{
		PackageName:       SparsePackageName,
		PackageFullName:   info.FullName,
		PackageFamilyName: info.FamilyName,
		ExternalLocation:  p.ExternalLocation,
		Version:           SparsePackageVersion(p.Version),
		Arch:              SparseProcessorArch(p.Arch),
		ManifestSHA256:    manifestHash,
	}
	return writeSparseReceipt(p.SparseDir, rec)
}

func (p *WindowsMenuPlan) applySparseRemove() error {
	for _, fullName := range p.RemovePackages {
		if err := p.platform.backend().Remove(fullName); err != nil {
			return err
		}
	}
	return cleanupSparseDir(p.SparseDir)
}

func planWin11Registry(reg Registry, language i18n.Language) ([]Change, error) {
	var changes []Change
	aumid, err := planAppUserModelChange(reg, language)
	if err != nil {
		return nil, err
	}
	if aumid != nil {
		changes = append(changes, *aumid)
	}
	toRemove := append(classicVerbPaths(), legacyClassicPaths()...)
	slices.Sort(toRemove)
	removals, err := planOwnedRemovals(reg, toRemove)
	if err != nil {
		return nil, err
	}
	return append(changes, removals...), nil
}

func planAppUserModelChange(reg Registry, language i18n.Language) (*Change, error) {
	path := `AppUserModelId\` + AppID
	before, err := reg.ReadTree(path)
	if err != nil {
		return nil, fmt.Errorf("inspect %s: %w", path, err)
	}
	if before != nil && !owned(before) {
		return nil, fmt.Errorf("preserved %s: not owned by FileTomb or changed since installation", path)
	}
	after, err := appUserModelTree(language)
	if err != nil {
		return nil, err
	}
	if reflect.DeepEqual(before, after) {
		return nil, nil
	}
	return &Change{Path: path, Before: before, After: after}, nil
}

func appUserModelMatches(reg Registry, language i18n.Language) (bool, error) {
	before, err := reg.ReadTree(`AppUserModelId\` + AppID)
	if err != nil {
		return false, err
	}
	after, err := appUserModelTree(language)
	if err != nil {
		return false, err
	}
	return reflect.DeepEqual(before, after), nil
}

func sparseNeedsRegister(dir, extLoc, version, arch string, pkgs []SparsePackageInfo) (bool, error) {
	if len(pkgs) == 0 {
		return true, nil
	}
	pkg := pkgs[0]
	if pkg.ExternalLocation != "" && !sameWindowsPath(pkg.ExternalLocation, extLoc) {
		return true, nil
	}
	rec, ok, err := readSparseReceipt(dir)
	if err != nil || !ok {
		return true, nil
	}
	if !sameWindowsPath(rec.ExternalLocation, extLoc) || rec.Version != SparsePackageVersion(version) || rec.Arch != SparseProcessorArch(arch) {
		return true, nil
	}
	manifest, err := renderSparseManifest(version, arch)
	if err != nil {
		return false, err
	}
	sum := sha256.Sum256(manifest)
	if rec.ManifestSHA256 != hex.EncodeToString(sum[:]) {
		return true, nil
	}
	for _, name := range append([]string{"AppxManifest.xml"}, sparseLogoFiles...) {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			return true, nil
		}
	}
	return false, nil
}

func validateMenuExecutable(executable string) (string, error) {
	abs, err := pathutil.Abs(executable)
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(executable) || strings.ContainsAny(executable, "\x00\"") {
		return "", errors.New("context menu requires an absolute executable path without quotes")
	}
	return abs, nil
}

func desiredShellLanguage(setting string, resolved i18n.Language) string {
	if setting == i18n.Auto {
		return i18n.Auto
	}
	if i18n.Valid(string(resolved)) {
		return string(resolved)
	}
	return i18n.Auto
}

func sameWindowsPath(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}

func localizeOrDefault(l *i18n.Localizer, id, fallback string, data map[string]any) string {
	if l == nil {
		return fallback
	}
	if text := l.Text(id, data); text != "" && text != id {
		return text
	}
	return fallback
}
