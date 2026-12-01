package init

import (
	"fmt"
	"github.com/woodfishhhh/obituary/internal/cli/cmdutil"
	"io"
	"maps"
	"os"
	"path/filepath"
	"runtime"

	"slices"

	"github.com/woodfishhhh/obituary/internal/contextmenu"
)

// ContextMenuRegistry is injectable so command tests never register real verbs.
var ContextMenuRegistry = contextmenu.UserRegistry

func printWindowsMenuPlan(out io.Writer, plan *contextmenu.WindowsMenuPlan) {
	if plan == nil {
		return
	}
	switch plan.SparseAction {
	case "register":
		fmt.Fprintf(out, cmdutil.Text("cli.init.win11_preview_register"), cmdutil.Column(cmdutil.Localizer(), cmdutil.Localizer().Label("create")), contextmenu.SparsePackageName, plan.SparseDir, plan.ExternalLocation)
	case "remove":
		fmt.Fprintf(out, cmdutil.Text("cli.init.win11_preview_remove"), cmdutil.Column(cmdutil.Localizer(), cmdutil.Localizer().Label("remove")), contextmenu.SparsePackageName, plan.SparseDir)
	}
	if plan.ShellLanguage != "" {
		fmt.Fprintf(out, cmdutil.Text("cli.init.win11_preview_lang"), cmdutil.Column(cmdutil.Localizer(), cmdutil.Localizer().Label("update")), contextmenu.ShellRegKey, plan.ShellLanguage)
	}
	if plan.RemoveShellLang {
		fmt.Fprintf(out, cmdutil.Text("cli.init.win11_preview_remove_lang"), cmdutil.Column(cmdutil.Localizer(), cmdutil.Localizer().Label("remove")), contextmenu.ShellRegKey)
	}
	for _, change := range plan.RegistryChanges {
		printContextMenuChange(out, change)
	}
}

func printContextMenuChange(out io.Writer, change contextmenu.Change) {
	action, tree := "update", change.After
	if change.Before == nil {
		action = "create"
	}
	if change.After == nil {
		action, tree = "remove", change.Before
	}
	if runtime.GOOS != "windows" {
		fmt.Fprintf(out, "  %-9s %s\n", cmdutil.Column(cmdutil.Localizer(), cmdutil.Localizer().Label(action)), change.Path)
		return
	}
	fmt.Fprintf(out, "  %-9s HKCU\\Software\\Classes\\%s\n", cmdutil.Column(cmdutil.Localizer(), cmdutil.Localizer().Label(action)), change.Path)
	for _, key := range slices.Sorted(maps.Keys(tree)) {
		values := tree[key]
		label := values["MUIVerb"]
		if label == "" {
			label = values["DisplayName"]
		}
		if label == "" {
			continue
		}
		commandKey := "command"
		if key != "" {
			commandKey = key + `\command`
		}
		command := tree[commandKey][""]
		dropKey := "DropTarget"
		if key != "" {
			dropKey = key + `\DropTarget`
		}
		if submenu := values["ExtendedSubCommandsKey"]; submenu != "" {
			command = cmdutil.Text("cli.init.shared_submenu") + submenu
		} else if clsid := tree[dropKey]["CLSID"]; clsid != "" {
			command = cmdutil.Text("cli.init.com_selection_handler") + clsid
		} else if server := tree["LocalServer32"][""]; server != "" {
			command = server
		} else if command == "" {
			command = cmdutil.Text("cli.init.application_identity_no_command")
		}
		fmt.Fprintf(out, "    %s\n      %s\n", label, command)
	}
}

func checkMenuDaemon(executable string) error {
	path := filepath.Join(filepath.Dir(executable), "obitd.exe")
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf(cmdutil.Text("cli.init.context_menu_needs_gui_companion"), path, err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf(cmdutil.Text("cli.init.context_menu_companion_is_not_a_regular"), path)
	}
	return nil
}
