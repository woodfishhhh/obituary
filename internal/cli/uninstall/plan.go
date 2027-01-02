package uninstall

import (
	"errors"
	"fmt"
	"github.com/woodfishhhh/obituary/internal/cli/cmdutil"
	"io"
	"os"
	"path/filepath"
	"runtime"

	"github.com/woodfishhhh/obituary/internal/app"
	initcmd "github.com/woodfishhhh/obituary/internal/cli/init"
	"github.com/woodfishhhh/obituary/internal/config"
	"github.com/woodfishhhh/obituary/internal/contextmenu"
	corefs "github.com/woodfishhhh/obituary/internal/core/fs"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"github.com/woodfishhhh/obituary/internal/explorer"
	"github.com/woodfishhhh/obituary/internal/integrate"
	"github.com/woodfishhhh/obituary/internal/project"
	"github.com/woodfishhhh/obituary/internal/userdirs"
)

type integration struct {
	scope   string
	agents  []string
	changes []integrate.Change
}

type plan struct {
	svc          *lifecycle.Service
	state        ledger.State
	pending      []lifecycle.PendingGrave
	config       string
	schedule     string
	integrations []integration
	startup      *app.AutostartPlan
	menus        []contextmenu.Change
	winMenu      *contextmenu.WindowsMenuPlan
	labels       []string
}

func prepare(d dependencies) (*plan, error) {
	svc, err := app.Open()
	if err != nil {
		return nil, err
	}
	// Uninstall must never create new Explorer labels as a side effect of purge.
	svc.AfterChange = nil
	p := &plan{svc: svc}
	if p.state, err = svc.Store.Inspect(); err != nil {
		return nil, err
	}
	if p.pending, err = svc.PendingGraves(); err != nil {
		return nil, err
	}
	if p.config, err = userdirs.Config(); err != nil {
		return nil, err
	}
	exe, err := d.executable.Path()
	if err != nil {
		return nil, err
	}
	daemon := "obitd"
	if runtime.GOOS == "windows" {
		daemon += ".exe"
	}
	p.schedule = d.previewSchedule(filepath.Join(filepath.Dir(exe), daemon), svc.Store.Home, p.config)
	if err := p.prepareDesktop(d, exe); err != nil {
		return nil, err
	}
	p.integrations, err = integrationPlans(initcmd.Planner{Executable: d.executable})
	return p, err
}

func (p *plan) prepareDesktop(d dependencies, exe string) error {
	var err error
	svc := p.svc
	daemon := "obitd"
	if runtime.GOOS == "windows" {
		daemon += ".exe"
	}
	planStartup := d.planAutostart
	if planStartup == nil {
		planStartup = app.PlanAutostart
	}
	p.startup, err = planStartup(d.runRegistry, filepath.Join(filepath.Dir(exe), daemon), svc.Store.Home, p.config, false)
	if errors.Is(err, corefs.ErrUnsupported) {
		p.startup, err = nil, nil
	}
	if err != nil {
		return err
	}
	if runtime.GOOS == "windows" {
		if p.winMenu, err = contextmenu.PlanWindowsMenu(d.menuRegistry, exe, true, config.UILanguage()); err != nil {
			return err
		}
		p.menus = p.winMenu.RegistryChanges
	} else if p.menus, err = contextmenu.Plan(d.menuRegistry, exe, true); err != nil {
		return err
	}
	if p.labels, err = explorer.CleanupTargets(svc.Store.Home); err != nil {
		return err
	}
	return nil
}

// Route uninstall through each agent's existing planner so shared ownership
// checks and the official Claude MCP CLI remain part of the same transaction.
func integrationPlans(planner initcmd.Planner) ([]integration, error) {
	scopes := []integrate.Scope{{Global: true}}
	cwd, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	proj, found, err := project.Find(cwd)
	if err != nil {
		return nil, err
	}
	if found {
		scopes = append(scopes, integrate.Scope{Project: proj.Root})
	}
	var result []integration
	for _, scope := range scopes {
		entry, err := scopePlan(planner, scope)
		if err != nil {
			return nil, err
		}
		result = append(result, entry)
	}
	return result, nil
}

func scopePlan(planner initcmd.Planner, scope integrate.Scope) (integration, error) {
	entry := integration{scope: scope.Project}
	if scope.Global {
		entry.scope = "global"
	}
	inspector := initcmd.NewAgentInspector(scope, planner.Executable, cmdutil.Localizer())
	for _, agent := range initcmd.AgentNames() {
		present, err := inspector.Present(agent)
		if err != nil {
			return entry, err
		}
		if present {
			entry.agents = append(entry.agents, agent)
		}
	}
	var err error
	entry.changes, err = planner.IntegrationPlans(entry.agents, scope, true)
	return entry, err
}

func (p *plan) print(out io.Writer, purge bool) {
	fmt.Fprintln(out, cmdutil.Text("cli.uninstall.uninstall_plan_current_data_directory_global_agents"))
	for _, entry := range p.integrations {
		fmt.Fprintf(out, cmdutil.Text("cli.uninstall.agents_hooks_mcp_skill"), entry.scope, entry.agents)
		for _, c := range entry.changes {
			if c.Action != "unchanged" {
				fmt.Fprintf(out, "    %s %s (%s)\n", cmdutil.Localizer().Label(c.Action), c.Path, c.DisplayDetail(cmdutil.Localizer()))
			}
		}
	}
	fmt.Fprintf(out, cmdutil.Text("cli.uninstall.stop_resident_tray_for"), p.schedule, p.svc.Store.Home)
	if p.startup != nil && p.startup.Pending() {
		key := "cli.uninstall.remove_tray_startup"
		if runtime.GOOS == "windows" {
			key = "cli.uninstall.remove_hkcu_run"
		}
		fmt.Fprintf(out, cmdutil.Text(key), p.startup.Name)
	}
	if p.winMenu != nil && p.winMenu.SparseAction == "remove" {
		fmt.Fprintln(out, cmdutil.Text("cli.uninstall.remove_sparse_package"), contextmenu.SparsePackageName, p.winMenu.SparseDir)
	}
	if p.winMenu != nil && p.winMenu.RemoveShellLang {
		fmt.Fprintln(out, cmdutil.Text("cli.uninstall.remove_shell_language"), contextmenu.ShellRegKey)
	}
	for _, menu := range p.menus {
		fmt.Fprintln(out, cmdutil.Text("cli.uninstall.remove_context_menu"), menu.Path)
	}
	for _, dir := range p.labels {
		label := cmdutil.Text("cli.uninstall.remove_explorer_desktop_ini_labels")
		if runtime.GOOS == "windows" {
			label += " (desktop.ini)"
		}
		fmt.Fprintln(out, label, dir)
	}
	for _, watch := range p.state.Watches {
		fmt.Fprintf(out, cmdutil.Text("cli.uninstall.remove_folder_policy_files_stay_in_place"), watch.ID, watch.Path)
	}
	p.printData(out, purge)
}

func (p *plan) apply(d dependencies, out io.Writer, purge bool) error {
	if purge {
		if err := p.preflightData(out); err != nil {
			return err
		}
	}
	// Disable wakeups before touching policies or their labels. An unsuccessful
	// stop must block data cleanup, since a resident could recreate metadata.
	serviceErr := p.removeServices(d)
	failures := []error{serviceErr}
	for _, entry := range p.integrations {
		failures = append(failures, initcmd.ApplyUninstall(entry.changes))
	}
	if p.winMenu.Pending() {
		_, err := p.winMenu.Apply()
		failures = append(failures, err)
	} else if len(p.menus) > 0 {
		failures = append(failures, contextmenu.Apply(d.menuRegistry, p.menus))
	}
	if serviceErr != nil {
		return errors.Join(failures...)
	}
	for _, watch := range p.state.Watches {
		failures = append(failures, p.svc.RemoveWatchID(watch.ID))
	}
	if len(p.labels) > 0 {
		failures = append(failures, explorer.Sync(p.svc, explorer.Options{}))
	}
	if err := errors.Join(failures...); err != nil {
		return err
	}
	if purge {
		return p.purgeData(out)
	}
	p.printData(out, false)
	return nil
}

func (p *plan) removeServices(d dependencies) error {
	scheduleErr := d.removeSchedule()
	var startupErr error
	if p.startup != nil {
		startupErr = p.startup.Apply()
	}
	return errors.Join(scheduleErr, startupErr, d.stop(p.svc.Store.Home))
}
