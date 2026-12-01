package init

import (
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"slices"
	"strings"

	"github.com/woodfishhhh/obituary/internal/cli/cmdutil"
	"github.com/woodfishhhh/obituary/internal/config"
	"github.com/woodfishhhh/obituary/internal/contextmenu"
	"github.com/woodfishhhh/obituary/internal/integrate"
	"github.com/woodfishhhh/obituary/internal/shortcut"
)

var ShortcutCodec shortcut.Codec = shortcut.Native{}

type desktopPlan struct {
	registry  contextmenu.Registry
	menu      []contextmenu.Change
	winMenu   *contextmenu.WindowsMenuPlan
	shortcuts []integrate.Change
}

func planDesktop(out io.Writer, self cmdutil.Executable, uninstall, noMenu, noShortcuts bool) (desktopPlan, error) {
	p := desktopPlan{registry: ContextMenuRegistry()}
	exe, err := self.Path()
	if err != nil {
		return p, err
	}
	if !noMenu {
		if runtime.GOOS == "windows" {
			p.winMenu, err = planWindowsDesktopMenu(out, p.registry, exe, uninstall)
		} else {
			p.menu, err = planDesktopMenu(out, p.registry, exe, uninstall)
		}
		if err != nil {
			return p, err
		}
	}
	if !noShortcuts && runtime.GOOS == "windows" {
		p.shortcuts, err = planShortcuts(out, exe, uninstall)
	}
	return p, err
}

func planWindowsDesktopMenu(out io.Writer, reg contextmenu.Registry, exe string, uninstall bool) (*contextmenu.WindowsMenuPlan, error) {
	fmt.Fprintln(out, cmdutil.Text("cli.init.context_menu"))
	if !uninstall {
		if err := checkMenuDaemon(exe); errors.Is(err, os.ErrNotExist) {
			fmt.Fprintln(out, cmdutil.Text("cli.init.unavailable_obitd_exe_is_missing"))
			return nil, nil
		} else if err != nil {
			return nil, err
		}
	}
	plan, err := contextmenu.PlanWindowsMenu(reg, exe, uninstall, config.UILanguage())
	if err != nil {
		return nil, err
	}
	printWindowsMenuPlan(out, plan)
	return plan, nil
}

func planDesktopMenu(out io.Writer, reg contextmenu.Registry, exe string, uninstall bool) ([]contextmenu.Change, error) {
	fmt.Fprintln(out, cmdutil.Text("cli.init.context_menu"))
	changes, err := contextmenu.Plan(reg, exe, uninstall)
	if err != nil {
		return nil, err
	}
	for _, change := range changes {
		printContextMenuChange(out, change)
	}
	return changes, nil
}

func planShortcuts(out io.Writer, exe string, uninstall bool) ([]integrate.Change, error) {
	changes := []integrate.Change{}
	for _, place := range []shortcut.Location{shortcut.StartMenu, shortcut.Desktop} {
		fmt.Fprintf(out, "%s:\n", place)
		plan, err := shortcut.Plan(ShortcutCodec, exe, place, !uninstall)
		if !uninstall && errors.Is(err, os.ErrNotExist) {
			fmt.Fprintln(out, cmdutil.Text("cli.init.unavailable_obit_gui_exe_is_missing"))
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, ch := range plan {
			fmt.Fprintf(out, "  %-9s %s %s\n", cmdutil.Column(cmdutil.Localizer(), cmdutil.Localizer().Label(ch.Action)), ch.Path, ch.Detail)
		}
		// Other installers' links remain visible in the plan and untouched.
		plan = slices.DeleteFunc(plan, func(c integrate.Change) bool { return c.Action == "preserve" })
		changes = append(changes, plan...)
	}
	return changes, nil
}

func (p desktopPlan) pending() bool {
	return len(p.menu) > 0 || p.winMenu.Pending() || integrate.Pending(p.shortcuts)
}

func (p desktopPlan) apply(out io.Writer) error {
	if p.winMenu.Pending() {
		if _, err := p.winMenu.Apply(); err != nil {
			return err
		}
		printWindowsMenuOutcome(out, p.winMenu)
	} else if len(p.menu) > 0 {
		if err := contextmenu.Apply(p.registry, p.menu); err != nil {
			return err
		}
	}
	return integrate.Apply(p.shortcuts)
}

func printWindowsMenuOutcome(out io.Writer, plan *contextmenu.WindowsMenuPlan) {
	if plan.Uninstall {
		return
	}
	switch {
	case plan.TargetMode == contextmenu.MenuModeWin11TopLevel:
		fmt.Fprintln(out, cmdutil.Text("cli.init.win11_context_menu_updated"))
	case plan.FallbackReason == contextmenu.FallbackDeveloperModeOff:
		fmt.Fprintln(out, cmdutil.Text("cli.init.win11_classic_dev_mode_hint"))
	case plan.FallbackReason == contextmenu.FallbackMissingDLL:
		fmt.Fprintln(out, cmdutil.Text("cli.init.win11_missing_dll_hint"))
	default:
		fmt.Fprintln(out, cmdutil.Text("cli.init.classic_context_menu_updated_windows_show_more"))
	}
}

func showDesktop(out io.Writer, self cmdutil.Executable, verbose bool) error {
	exe, err := self.Path()
	if err != nil {
		return err
	}
	var detail string
	if runtime.GOOS == "windows" {
		st, err := contextmenu.InspectWindowsMenuDisplay(ContextMenuRegistry(), exe, cmdutil.Language(), cmdutil.Localizer())
		if err != nil {
			return err
		}
		detail = st.Detail
	} else {
		menu, err := contextmenu.InspectDisplay(ContextMenuRegistry(), exe, cmdutil.Language(), cmdutil.Localizer())
		if err != nil {
			return err
		}
		detail = menu.Detail
	}
	if !verbose { // the per-entry registration rows follow the first line
		detail, _, _ = strings.Cut(detail, "\n")
	}
	fmt.Fprintf(out, cmdutil.Text("cli.init.context_menu_showdesktop"), detail)
	if runtime.GOOS != "windows" {
		return nil
	}
	for _, place := range []shortcut.Location{shortcut.StartMenu, shortcut.Desktop} {
		path, err := shortcut.Inspect(ShortcutCodec, exe, place)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, cmdutil.Text("cli.init.installed"), place, path != "", path)
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	fmt.Fprintf(out, cmdutil.Text("cli.init.tray_icon_taskbar"), cfg.UI.Tray, cfg.UI.Taskbar)
	startup, err := readStartupPlan(self, false)
	if err == nil && startup != nil {
		fmt.Fprintf(out, cmdutil.Text("cli.init.tray_startup"), startup.Before != "")
	}
	return err
}
