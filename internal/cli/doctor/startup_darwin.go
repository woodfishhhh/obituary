//go:build darwin

package doctor

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/woodfishhhh/obituary/internal/app"
	"github.com/woodfishhhh/obituary/internal/userdirs"
)

const darwinLaunchctlTimeout = 1500 * time.Millisecond

var darwinLaunchctlLoaded = defaultDarwinLaunchctlLoaded

func defaultDarwinLaunchctlLoaded() (bool, error) {
	if os.Getenv("OBIT_TEST_NO_UPDATE") == "1" {
		return true, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), darwinLaunchctlTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, "launchctl", "print", app.DarwinTrayLaunchdService(os.Getuid())).CombinedOutput()
	if err != nil {
		return false, nil
	}
	if strings.Contains(string(out), "disabled = true") {
		return false, nil
	}
	return true, nil
}

func (lang diagnostics) diagnoseStartup(_ string, home string) DoctorCheck {
	configDir, err := userdirs.Config()
	if err != nil {
		return DoctorCheck{Name: "tray-startup", Status: "FAIL", Detail: err.Error()}
	}
	st, err := app.InspectDarwinTrayAutostart(home, configDir)
	if err != nil {
		return DoctorCheck{Name: "tray-startup", Status: "FAIL", Detail: err.Error()}
	}
	if !st.Present {
		return DoctorCheck{Name: "tray-startup", Status: "WARN", Detail: lang.Text("cli.doctor.tray_login_startup_is_absent_enable_it", nil)}
	}
	if st.ParseProblem != nil {
		return DoctorCheck{Name: "tray-startup", Status: "WARN", Detail: st.ParseProblem.Error() + ": " + st.PlistPath}
	}
	if !st.SameScope {
		return DoctorCheck{Name: "tray-startup", Status: "WARN", Detail: lang.Text("cli.doctor.tray_launchd_other_scope", nil) + st.PlistPath}
	}
	if err := lang.regularFile(st.DaemonPath); err != nil {
		return DoctorCheck{Name: "tray-startup", Status: "WARN", Detail: lang.Text("cli.doctor.tray_launchd_missing_binary", nil) + err.Error()}
	}
	if loaded, _ := darwinLaunchctlLoaded(); !loaded {
		return DoctorCheck{Name: "tray-startup", Status: "WARN", Detail: lang.Text("cli.doctor.tray_launchd_not_loaded", nil) + st.PlistPath}
	}
	return DoctorCheck{Name: "tray-startup", Status: "PASS", Detail: lang.Text("cli.doctor.tray_starts_at_login", nil) + st.PlistPath}
}
