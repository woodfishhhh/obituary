//go:build linux

package doctor

func (lang diagnostics) diagnoseStartup(string, string) DoctorCheck {
	return DoctorCheck{Name: "tray-startup", Status: "INFO", Detail: lang.Text("cli.doctor.tray_startup_and_explorer_labels_are_windows", nil)}
}
