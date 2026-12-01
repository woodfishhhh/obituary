//go:build linux || darwin

package contextmenu

import (
	"fmt"
	"io"

	corefs "github.com/woodfishhhh/obituary/internal/core/fs"
	"github.com/woodfishhhh/obituary/internal/i18n"
)

// AppID matches the Windows registration so shared previews compile.
const AppID = "FileTomb.ContextMenu"

type Tree map[string]map[string]string
type Registry interface {
	ReadTree(string) (Tree, error)
	CompareAndSwap(Change) error
	Lock() (func(), error)
}
type Change struct {
	Path          string
	Before, After Tree
}
type Status struct {
	Installed, Current    bool
	LabelLanguageMismatch bool
	Detail                string
}

func unsupported() error {
	return fmt.Errorf("the Explorer context menu and notifications are Windows-only: %w", corefs.ErrUnsupported)
}

func InspectDisplay(reg Registry, exe string, language i18n.Language, _ *i18n.Localizer) (Status, error) {
	return InspectLanguage(reg, exe, language)
}
func Run([]string, func(string, []string) ([]byte, error), func(string, string) error) error {
	return unsupported()
}
func Execute(string, []string) ([]byte, error) { return nil, unsupported() }
func Notify(string, string) error              { return unsupported() }
func RunDropServer([]string, func(string, []string) ([]byte, error), func(string, string) error) error {
	return unsupported()
}
func RunFromStdin([]string, io.Reader, func(string, []string) ([]byte, error), func(string, string) error) error {
	return unsupported()
}

// WindowsMenuMode and related stubs let cross-platform CLI/GUI callers compile cleanly on Unix.
type WindowsMenuMode string

const (
	MenuModeNone          WindowsMenuMode = "none"
	MenuModeClassic       WindowsMenuMode = "classic"
	MenuModeWin11TopLevel WindowsMenuMode = "win11_top_level"
)

type FallbackReason string

const (
	FallbackNone             FallbackReason = ""
	FallbackWin10            FallbackReason = "win10"
	FallbackDeveloperModeOff FallbackReason = "developer_mode_off"
	FallbackMissingDLL       FallbackReason = "missing_dll"
)

const (
	DeveloperSettingsURI = "ms-settings:developers"
	SparsePackageName    = "FileTomb.ShellExtension"
	ShellRegKey          = `Software\FileTomb\Shell`
)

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

type WindowsMenuPlan struct {
	TargetMode       WindowsMenuMode
	FallbackReason   FallbackReason
	Uninstall        bool
	SparseAction     string
	SparseDir        string
	ExternalLocation string
	RemovePackages   []string
	ShellLanguage    string
	RemoveShellLang  bool
	RegistryChanges  []Change
}

func (*WindowsMenuPlan) Pending() bool                { return false }
func (*WindowsMenuPlan) Apply() (ApplyReceipt, error) { return ApplyReceipt{}, unsupported() }
func WriteShellLanguage(string) error                 { return nil }
func ReadShellLanguage() (string, error)              { return "", nil }
func DeleteShellLanguage() error                      { return nil }
func SyncShellLanguage(string) error                  { return nil }
func InspectWindowsMenu(Registry, string, i18n.Language) (WindowsMenuStatus, error) {
	return WindowsMenuStatus{}, unsupported()
}
func InspectWindowsMenuDisplay(Registry, string, i18n.Language, *i18n.Localizer) (WindowsMenuStatus, error) {
	return WindowsMenuStatus{}, unsupported()
}
func PlanWindowsMenu(Registry, string, bool, i18n.Language) (*WindowsMenuPlan, error) {
	return nil, unsupported()
}
func PlanWindowsLanguage(Registry, string, string, i18n.Language) (*WindowsMenuPlan, error) {
	return nil, unsupported()
}
