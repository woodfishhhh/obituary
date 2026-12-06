package contextmenu

// WindowsMenuMode identifies the active Windows context menu presentation.
type WindowsMenuMode string

const (
	MenuModeNone          WindowsMenuMode = "none"
	MenuModeClassic       WindowsMenuMode = "classic"
	MenuModeWin11TopLevel WindowsMenuMode = "win11_top_level"
)

// FallbackReason explains why Windows 11 is using the classic menu instead of
// the top-level Sparse Package menu.
type FallbackReason string

const (
	FallbackNone             FallbackReason = ""
	FallbackWin10            FallbackReason = "win10"
	FallbackDeveloperModeOff FallbackReason = "developer_mode_off"
	FallbackMissingDLL       FallbackReason = "missing_dll"
)

// WindowsMenuStatus is the structured inspection result consumed by CLI
// (`init`, `doctor`) and the desktop GUI settings page.
type WindowsMenuStatus struct {
	Mode                  WindowsMenuMode `json:"mode"`
	Installed             bool            `json:"installed"`
	Current               bool            `json:"current"`
	IsWindows11           bool            `json:"isWindows11"`
	DeveloperMode         bool            `json:"developerMode"`
	ShellExtPresent       bool            `json:"shellExtPresent"`
	ShellExtPath          string          `json:"shellExtPath,omitempty"`
	SparseRegistered      bool            `json:"sparseRegistered"`
	SparsePackageFullName string          `json:"sparsePackageFullName,omitempty"`
	SparseExternalPath    string          `json:"sparseExternalPath,omitempty"`
	LegacyMenuDetected    bool            `json:"legacyMenuDetected"`
	ClassicResidual       bool            `json:"classicResidual"`
	LabelLanguageMismatch bool            `json:"labelLanguageMismatch"`
	FallbackReason        FallbackReason  `json:"fallbackReason,omitempty"`
	DeveloperSettingsURI  string          `json:"developerSettingsUri"`
	Detail                string          `json:"detail"`
}
