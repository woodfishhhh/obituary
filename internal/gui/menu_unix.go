//go:build !windows

package gui

import (
	"os"

	"github.com/woodfishhhh/obituary/internal/contextmenu"
	corefs "github.com/woodfishhhh/obituary/internal/core/fs"
	"github.com/woodfishhhh/obituary/internal/i18n"
)

func (a *API) classicContextMenuPlan(enabled bool, labels, ui i18n.Language) ([]contextmenu.Change, []ChangePreview, error) {
	if enabled {
		if _, err := os.Stat(a.deps.Executable); err != nil {
			return nil, nil, err
		}
	}
	changes, err := contextmenu.PlanLanguage(a.deps.ContextMenu, a.deps.Executable, !enabled, labels)
	if err != nil {
		return nil, nil, err
	}
	preview := make([]ChangePreview, 0, len(changes))
	for _, change := range changes {
		preview = append(preview, menuPreview(change, ui))
	}
	return changes, preview, nil
}

func (a *API) inspectContextMenu(language i18n.Language) (contextmenu.WindowsMenuStatus, error) {
	menu, err := contextmenu.InspectLanguage(a.deps.ContextMenu, a.deps.Executable, language)
	if err != nil {
		return contextmenu.WindowsMenuStatus{}, err
	}
	return contextmenu.WindowsMenuStatus{
		Installed:             menu.Installed,
		Current:               menu.Current,
		LabelLanguageMismatch: menu.LabelLanguageMismatch,
		Detail:                menu.Detail,
	}, nil
}

func (a *API) planContextMenu(enabled bool, labels, ui i18n.Language) ([]ChangePreview, func() (contextmenu.ApplyReceipt, error), error) {
	changes, preview, err := a.classicContextMenuPlan(enabled, labels, ui)
	if err != nil {
		return nil, nil, err
	}
	return preview, func() (contextmenu.ApplyReceipt, error) {
		return contextmenu.ApplyWithReceipt(a.deps.ContextMenu, changes)
	}, nil
}

func (a *API) planLanguageMenu(_ string, effective, ui i18n.Language) ([]ChangePreview, []string, func() (contextmenu.ApplyReceipt, error), error) {
	menu, err := contextmenu.InspectLanguage(a.deps.ContextMenu, a.deps.Executable, effective)
	if err != nil || !menu.Installed {
		return nil, nil, nil, err
	}
	changes, preview, err := a.classicContextMenuPlan(true, effective, ui)
	if err != nil || len(changes) == 0 {
		return nil, nil, nil, err
	}
	keys := make([]string, 0, len(changes))
	for _, change := range changes {
		keys = append(keys, change.Path)
	}
	return preview, keys, func() (contextmenu.ApplyReceipt, error) {
		return contextmenu.ApplyWithReceipt(a.deps.ContextMenu, changes)
	}, nil
}

// OpenDeveloperSettings is Windows-only.
func (a *API) OpenDeveloperSettings() error {
	return corefs.ErrUnsupported
}
