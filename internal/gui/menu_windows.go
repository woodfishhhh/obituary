//go:build windows

package gui

import (
	"fmt"
	"os"

	"github.com/woodfishhhh/obituary/internal/contextmenu"
	"github.com/woodfishhhh/obituary/internal/i18n"
	"golang.org/x/sys/windows"
)

var (
	allowedSettingsURIs = map[string]bool{
		contextmenu.DeveloperSettingsURI: true,
	}
	shellExecuteURI = openURIWithShellExecute
)

func (a *API) inspectContextMenu(language i18n.Language) (contextmenu.WindowsMenuStatus, error) {
	return contextmenu.InspectWindowsMenuDisplay(a.deps.ContextMenu, a.deps.Executable, language, i18n.NewLocalizer(language))
}

func (a *API) planContextMenu(enabled bool, labels, ui i18n.Language) ([]ChangePreview, func() (contextmenu.ApplyReceipt, error), error) {
	if enabled {
		if _, err := os.Stat(a.deps.Executable); err != nil {
			return nil, nil, err
		}
		if _, err := os.Stat(a.deps.Daemon); err != nil {
			return nil, nil, err
		}
	}
	plan, err := contextmenu.PlanWindowsMenu(a.deps.ContextMenu, a.deps.Executable, !enabled, labels)
	if err != nil {
		return nil, nil, err
	}
	return windowsMenuPreviews(plan, ui), plan.Apply, nil
}

func (a *API) planLanguageMenu(setting string, effective, ui i18n.Language) ([]ChangePreview, []string, func() (contextmenu.ApplyReceipt, error), error) {
	plan, err := contextmenu.PlanWindowsLanguage(a.deps.ContextMenu, a.deps.Executable, setting, effective)
	if err != nil {
		return nil, nil, nil, err
	}
	if !plan.Pending() {
		return nil, nil, nil, nil
	}
	return windowsMenuPreviews(plan, ui), windowsMenuKeys(plan), plan.Apply, nil
}

// OpenDeveloperSettings opens Windows Developer Mode settings through an
// allowlisted URI without accepting caller-supplied URLs.
func (a *API) OpenDeveloperSettings() error {
	return openAllowlistedSettingsURI(contextmenu.DeveloperSettingsURI)
}

func openAllowlistedSettingsURI(uri string) error {
	if !allowedSettingsURIs[uri] {
		return fmt.Errorf("settings URI %q is not allowed", uri)
	}
	return shellExecuteURI(uri)
}

func openURIWithShellExecute(uri string) error {
	verb, err := windows.UTF16PtrFromString("open")
	if err != nil {
		return err
	}
	target, err := windows.UTF16PtrFromString(uri)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, verb, target, nil, nil, windows.SW_SHOWNORMAL)
}

func windowsMenuPreviews(plan *contextmenu.WindowsMenuPlan, ui i18n.Language) []ChangePreview {
	if plan == nil {
		return []ChangePreview{}
	}
	preview := make([]ChangePreview, 0, len(plan.RegistryChanges)+2)
	if sparse, ok := sparseActionPreview(plan, ui); ok {
		preview = append(preview, sparse)
	}
	if lang, ok := shellLanguagePreview(plan, ui); ok {
		preview = append(preview, lang)
	}
	for _, change := range plan.RegistryChanges {
		preview = append(preview, menuPreview(change, ui))
	}
	return preview
}

func sparseActionPreview(plan *contextmenu.WindowsMenuPlan, ui i18n.Language) (ChangePreview, bool) {
	target, label := "Win11 top-level right-click menu", "FileTomb (top-level menu)"
	switch ui {
	case i18n.Chinese:
		target, label = "Win11 一级右键菜单", "文件墓碑 FileTomb（顶层菜单）"
	case i18n.TraditionalChinese:
		target, label = "Win11 一級右鍵選單", "文件墓碑 FileTomb（頂層選單）"
	case i18n.Japanese:
		target, label = "Win11 トップレベル右クリックメニュー", "FileTomb（トップレベルメニュー）"
	}
	switch plan.SparseAction {
	case "register":
		return ChangePreview{Key: "Appx:" + contextmenu.SparsePackageName, Target: target, After: label}, true
	case "remove":
		return ChangePreview{Key: "Appx:" + contextmenu.SparsePackageName, Target: target, Before: label}, true
	default:
		return ChangePreview{}, false
	}
}

func shellLanguagePreview(plan *contextmenu.WindowsMenuPlan, ui i18n.Language) (ChangePreview, bool) {
	target := "Context menu language"
	switch ui {
	case i18n.Chinese:
		target = "右键菜单语言"
	case i18n.TraditionalChinese:
		target = "右鍵選單語言"
	case i18n.Japanese:
		target = "右クリックメニューの言語"
	}
	if plan.ShellLanguage != "" {
		before, _ := contextmenu.ReadShellLanguage()
		return ChangePreview{
			Key:    `HKCU\` + contextmenu.ShellRegKey + `\Language`,
			Target: target,
			Before: before,
			After:  plan.ShellLanguage,
		}, true
	}
	if plan.RemoveShellLang {
		before, _ := contextmenu.ReadShellLanguage()
		if before == "" {
			before = ui.Text(i18n.Enabled)
		}
		return ChangePreview{
			Key:    `HKCU\` + contextmenu.ShellRegKey,
			Target: target,
			Before: before,
		}, true
	}
	return ChangePreview{}, false
}

func windowsMenuKeys(plan *contextmenu.WindowsMenuPlan) []string {
	if plan == nil {
		return nil
	}
	var keys []string
	if plan.SparseAction != "" {
		keys = append(keys, "Appx:"+contextmenu.SparsePackageName)
	}
	if plan.ShellLanguage != "" {
		keys = append(keys, `HKCU\`+contextmenu.ShellRegKey+`\Language`)
	}
	if plan.RemoveShellLang {
		keys = append(keys, `HKCU\`+contextmenu.ShellRegKey)
	}
	for _, change := range plan.RegistryChanges {
		keys = append(keys, change.Path)
	}
	return keys
}
