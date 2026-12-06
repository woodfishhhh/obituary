//go:build darwin || linux

package daemon

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/woodfishhhh/obituary/internal/app"
	"github.com/woodfishhhh/obituary/internal/cli/cmdutil"
	corefs "github.com/woodfishhhh/obituary/internal/core/fs"
	"github.com/woodfishhhh/obituary/internal/userdirs"
)

func preview(out io.Writer, self cmdutil.Executable, home string, enabled, resident bool) error {
	if resident {
		key := "cli.daemon.resident_mode_is_unavailable_use_the_user"
		if runtime.GOOS == "darwin" {
			key = "cli.daemon.resident_mode_is_unavailable_use_the_launchd"
		}
		return fmt.Errorf(cmdutil.Text(key), corefs.ErrUnsupported)
	}
	exe, err := self.Path()
	if err != nil {
		return err
	}
	config, err := userdirs.Config()
	if err != nil {
		return err
	}
	units, err := app.PreviewSchedule(filepath.Join(filepath.Dir(exe), "obitd"), home, config, enabled)
	if err != nil {
		return err
	}
	headerKey := "cli.daemon.user_unit"
	if runtime.GOOS == "darwin" {
		headerKey = "cli.daemon.launchd_user_agent"
		units = units[:1]
	}
	changed := false
	for _, unit := range units {
		fmt.Fprintf(out, cmdutil.Text(headerKey), cmdutil.Column(cmdutil.Localizer(), cmdutil.Localizer().Label(unit.Action)), unit.Path)
		for _, line := range strings.Split(strings.TrimSuffix(unit.Content, "\n"), "\n") {
			fmt.Fprintln(out, "    "+line)
		}
		changed = changed || unit.Action != "unchanged"
	}
	printPreviewCommands(out, units[0].Path, units[0].Action, enabled, changed)
	fmt.Fprintln(out, cmdutil.Text("cli.daemon.preview_made_no_changes"))
	return nil
}

func printPreviewCommands(out io.Writer, firstPath, firstAction string, enabled, changed bool) {
	if runtime.GOOS == "darwin" {
		if enabled {
			fmt.Fprintf(out, cmdutil.Text("cli.daemon.launchctl_bootout_gui_if_loaded"), os.Getuid(), app.TaskName)
			fmt.Fprintf(out, "  launchctl enable gui/%d/%s\n", os.Getuid(), app.TaskName)
			fmt.Fprintf(out, "  launchctl bootstrap gui/%d %q\n", os.Getuid(), firstPath)
		} else if firstAction == "remove" {
			fmt.Fprintf(out, cmdutil.Text("cli.daemon.launchctl_bootout_gui_if_loaded"), os.Getuid(), app.TaskName)
		}
		return
	}
	if !enabled && !changed {
		return
	}
	fmt.Fprintln(out, "  systemctl --user daemon-reload")
	action := "enable"
	if !enabled {
		action = "disable"
	}
	fmt.Fprintf(out, "  systemctl --user %s --now %s\n", action, app.TaskName)
}
