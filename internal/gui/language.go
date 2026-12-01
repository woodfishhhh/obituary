package gui

import (
	"fmt"
	"path/filepath"

	"github.com/woodfishhhh/obituary/internal/contextmenu"
	"github.com/woodfishhhh/obituary/internal/i18n"
	"github.com/woodfishhhh/obituary/internal/integrate"
)

// PlanLanguage includes the installed Explorer labels or Win11 shell language
// key in the same confirmation. Config and menu planners each recheck state.
func (a *API) PlanLanguage(language string) (Plan, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	path := filepath.Join(a.deps.ConfigDir, "config.toml")
	change, err := integrate.PlanLanguageConfig(path, language)
	if err != nil {
		return Plan{}, err
	}
	old, err := a.readConfig()
	if err != nil {
		return Plan{}, err
	}
	effective := i18n.Resolve(language, a.deps.SystemLanguage)
	ui := i18n.Resolve(old.UI.Language, a.deps.SystemLanguage)
	preview := []ChangePreview{{Key: path, Target: path, Before: fmt.Sprintf("language=%s", old.UI.Language), After: fmt.Sprintf("language=%s effectiveLanguage=%s", language, effective)}}
	menuPreviewList, menuKeys, applyMenu, err := a.planLanguageMenu(language, effective, ui)
	if err != nil {
		return Plan{}, err
	}
	preview = append(preview, menuPreviewList...)
	view := a.savePlan("language", preview, nil)
	a.plan.applyMenu = func() (contextmenu.ApplyReceipt, error) {
		return a.applyLanguage(change, menuKeys, applyMenu)
	}
	return view, nil
}

// Config and menu state are separate resources: retain the committed config
// path if a menu write fails, so Wails can show the remaining work without
// losing it to a rejected promise. Replanning also repairs partial updates.
func (a *API) applyLanguage(change integrate.Change, menuKeys []string, applyMenu func() (contextmenu.ApplyReceipt, error)) (contextmenu.ApplyReceipt, error) {
	receipt := contextmenu.ApplyReceipt{Applied: []string{}, Remaining: append([]string{change.Path}, menuKeys...)}
	if err := integrate.Apply([]integrate.Change{change}); err != nil {
		return receipt, err
	}
	receipt.Remaining = receipt.Remaining[1:]
	if change.Action != "unchanged" {
		receipt.Applied = append(receipt.Applied, change.Path)
	}
	if applyMenu == nil {
		return receipt, nil
	}
	menu, err := applyMenu()
	receipt.Applied = append(receipt.Applied, menu.Applied...)
	receipt.Remaining = menu.Remaining
	return receipt, err
}
