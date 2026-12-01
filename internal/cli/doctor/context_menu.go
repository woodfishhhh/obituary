package doctor

import (
	"runtime"

	"github.com/woodfishhhh/obituary/internal/cli/cmdutil"
	"github.com/woodfishhhh/obituary/internal/contextmenu"
	"github.com/woodfishhhh/obituary/internal/i18n"
)

var ContextMenuRegistry = contextmenu.UserRegistry

func (lang diagnostics) diagnoseContextMenu(executable cmdutil.Executable) DoctorCheck {
	c := DoctorCheck{Name: "context-menu", Status: "PASS"}
	exe, err := executable.Path()
	if err != nil {
		c.Status, c.Detail = "FAIL", err.Error()
		return c
	}
	display := lang.Localizer
	if lang.machine {
		display = nil
	}
	if runtime.GOOS == "windows" {
		return diagnoseWindowsContextMenu(exe, display)
	}
	st, err := contextmenu.InspectDisplay(ContextMenuRegistry(), exe, cmdutil.Language(), display)
	if err != nil {
		c.Status, c.Detail = "FAIL", err.Error()
		return c
	}
	c.Detail = st.Detail
	if !st.Installed {
		c.Status = "INFO"
	} else if st.LabelLanguageMismatch {
		c.Status, c.Installation = "INFO", "label-language-mismatch"
	} else if !st.Current {
		c.Status = "WARN"
	}
	return c
}

func diagnoseWindowsContextMenu(exe string, display *i18n.Localizer) DoctorCheck {
	st, err := contextmenu.InspectWindowsMenuDisplay(ContextMenuRegistry(), exe, cmdutil.Language(), display)
	if err != nil {
		return DoctorCheck{Name: "context-menu", Status: "FAIL", Detail: err.Error()}
	}
	return windowsMenuDoctorCheck(st)
}

func windowsMenuDoctorCheck(st contextmenu.WindowsMenuStatus) DoctorCheck {
	c := DoctorCheck{Name: "context-menu", Status: "PASS", Detail: st.Detail}
	switch {
	case !st.Installed:
		c.Status = "INFO"
	case st.LabelLanguageMismatch:
		c.Status, c.Installation = "INFO", "label-language-mismatch"
	case !st.Current:
		c.Status = "WARN"
	case st.Mode == contextmenu.MenuModeClassic && st.IsWindows11 && st.FallbackReason == contextmenu.FallbackDeveloperModeOff:
		c.Status = "INFO"
	}
	return c
}
