package doctor

import (
	"debug/buildinfo"
	"fmt"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
)

type GUICheck struct {
	Path          string `json:"path"`
	DaemonPath    string `json:"daemonPath"`
	Version       string `json:"version,omitempty"`
	DaemonVersion string `json:"daemonVersion,omitempty"`
}

func (lang diagnostics) diagnoseGUI(daemon string, daemonErr error, version func(string) string) DoctorCheck {
	switch {
	case runtime.GOOS == "linux" && runtime.GOARCH == "amd64":
		return lang.diagnoseLinuxGUI(daemon, daemonErr)
	case runtime.GOOS == "darwin":
		return lang.diagnoseDarwinGUI(daemon, daemonErr, version)
	case runtime.GOOS != "windows":
		return DoctorCheck{Name: "gui", Status: "INFO", Detail: lang.Text("cli.doctor.use_the_cli_on_this_platform", nil)}
	}
	guiPath := filepath.Join(filepath.Dir(daemon), "obit-gui.exe")
	return lang.checkCompanionGUI(
		guiPath,
		daemon,
		daemonErr,
		lang.Text("cli.doctor.reinstall_obit_gui_exe_alongside_obitd_exe", nil),
		lang.Text("cli.doctor.place_obit_gui_exe_in_the_same", nil)+filepath.Dir(daemon),
		version,
	)
}

func (lang diagnostics) diagnoseLinuxGUI(daemon string, daemonErr error) DoctorCheck {
	if daemonErr == nil {
		path := filepath.Join(filepath.Dir(daemon), "obit-gui")
		if lang.regularFile(path) == nil {
			return DoctorCheck{Name: "gui", Status: "PASS", Detail: lang.Text("cli.doctor.desktop_companion", nil) + path}
		}
	}
	return DoctorCheck{Name: "gui", Status: "INFO", Detail: lang.Text("cli.doctor.the_optional_ubuntu_desktop_package_provides_the", nil)}
}

func (lang diagnostics) diagnoseDarwinGUI(daemon string, daemonErr error, version func(string) string) DoctorCheck {
	guiPath, inBundle := darwinCompanionGUIPath(daemon)
	if !inBundle && (daemonErr != nil || lang.regularFile(guiPath) != nil) {
		return DoctorCheck{Name: "gui", Status: "INFO", Detail: lang.Text("cli.doctor.macos_desktop_optional", nil)}
	}
	missingHint := lang.Text("cli.doctor.place_obit_gui_in_bundle", nil) + filepath.Dir(guiPath)
	return lang.checkCompanionGUI(guiPath, daemon, daemonErr, missingHint, missingHint, version)
}

func darwinCompanionGUIPath(daemon string) (string, bool) {
	dir := filepath.Dir(daemon)
	slashed := filepath.ToSlash(dir)
	for _, suffix := range []string{
		"/Helpers/FileTomb Menu.app/Contents/MacOS",
		"/Helpers/Obituary Menu.app/Contents/MacOS",
	} {
		if len(slashed) > len(suffix) && strings.EqualFold(slashed[len(slashed)-len(suffix):], suffix) {
			outer := filepath.FromSlash(slashed[:len(slashed)-len(suffix)])
			return filepath.Join(outer, "MacOS", "obit-gui"), true
		}
	}
	inBundle := strings.HasSuffix(strings.ToLower(slashed), ".app/contents/macos")
	return filepath.Join(dir, "obit-gui"), inBundle
}

func (lang diagnostics) checkCompanionGUI(guiPath, daemon string, daemonErr error, daemonHint, missingHint string, version func(string) string) DoctorCheck {
	g := &GUICheck{Path: guiPath, DaemonPath: daemon}
	c := DoctorCheck{Name: "gui", Status: "WARN", GUI: g}
	if daemonErr != nil {
		c.Detail = lang.Text("cli.doctor.cannot_verify_gui_companion", nil) + daemonErr.Error() + daemonHint
		return c
	}
	if err := lang.regularFile(g.Path); err != nil {
		c.Detail = err.Error() + missingHint
		return c
	}
	g.Version, g.DaemonVersion = version(g.Path), version(daemon)
	if g.Version != "" && g.DaemonVersion != "" && g.Version != g.DaemonVersion {
		c.Detail = fmt.Sprintf(lang.Text("cli.doctor.gui_version_differs_from_obitd_reinstall_both", nil), g.Version, g.DaemonVersion)
		return c
	}
	c.Status, c.Detail = "PASS", lang.Text("cli.doctor.gui_companion_exists_alongside_obitd", nil)+g.Path
	if g.Version == "" || g.DaemonVersion == "" {
		c.Detail += lang.Text("cli.doctor.comparable_version_metadata_unavailable_path_check_only", nil)
	} else {
		c.Detail += lang.Text("cli.doctor.matching_version", nil) + g.Version
	}
	c.Detail += lang.Text("cli.doctor.keep_both_executables_together_when_upgrading", nil)
	return c
}

// Inspect build information with the standard library so checking a version
// cannot launch a GUI or daemon.
func binaryVersion(path string) string {
	info, err := buildinfo.ReadFile(path)
	if err != nil {
		return ""
	}
	return buildVersion(info)
}

func buildVersion(info *debug.BuildInfo) string {
	if v := info.Main.Version; v != "" && v != "(devel)" {
		return v
	}
	var revision string
	for _, setting := range info.Settings {
		if setting.Key == "vcs.modified" && setting.Value == "true" {
			return "" // the revision cannot identify uncommitted build inputs
		}
		if setting.Key == "vcs.revision" {
			revision = setting.Value
		}
	}
	return revision
}
