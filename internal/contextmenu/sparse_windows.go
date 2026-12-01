//go:build windows

package contextmenu

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"text/template"

	"github.com/woodfishhhh/obituary/internal/i18n"
	"github.com/woodfishhhh/obituary/internal/regtxn"
	"github.com/woodfishhhh/obituary/internal/userdirs"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	// SelectionCLSID and BackgroundCLSID must stay byte-identical to windows/shell-ext.
	SelectionCLSID         = "{6E8C4D21-7B3A-4F91-9A52-F11E70B00001}"
	BackgroundCLSID        = "{6E8C4D21-7B3A-4F91-9A52-F11E70B00002}"
	SparsePackageName      = "FileTomb.ShellExtension"
	SparsePackagePublisher = "CN=FileTomb"
	ShellExtDLL            = "filetomb-shell.dll"
	ShellRegKey            = `Software\FileTomb\Shell`
	DeveloperSettingsURI   = "ms-settings:developers"

	sparseDirName    = "win11-shell"
	sparseReceipt    = "receipt.json"
	appxMetaDirName  = "microsoft.system.package.metadata"
	appModelUnlock   = `SOFTWARE\Microsoft\Windows\CurrentVersion\AppModelUnlock`
	devModeValueName = "AllowDevelopmentWithoutDevLicense"
)

//go:embed assets/AppxManifest.xml.tmpl assets/StoreLogo.png assets/Square44x44Logo.png assets/Square150x150Logo.png
var sparseAssetsFS embed.FS

var sparseLogoFiles = []string{
	"StoreLogo.png",
	"Square44x44Logo.png",
	"Square150x150Logo.png",
}

// SparseReceipt records the staged Sparse Package state under win11-shell/receipt.json.
type SparseReceipt struct {
	PackageName       string `json:"packageName"`
	PackageFullName   string `json:"packageFullName"`
	PackageFamilyName string `json:"packageFamilyName"`
	ExternalLocation  string `json:"externalLocation"`
	Version           string `json:"version"`
	Arch              string `json:"arch"`
	ManifestSHA256    string `json:"manifestSha256"`
}

// IsWindows11 reports whether the host OS is Windows 11 (NT 10.0 build >= 22000).
func IsWindows11() bool {
	major, _, build := windows.RtlGetNtVersionNumbers()
	build &= 0xFFFF
	return major > 10 || (major == 10 && build >= 22000)
}

// DeveloperModeEnabled performs a read-only HKLM check for Windows Developer Mode.
func DeveloperModeEnabled() bool {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, appModelUnlock, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer key.Close()
	val, _, err := key.GetIntegerValue(devModeValueName)
	return err == nil && val == 1
}

// ShellExtPath checks whether filetomb-shell.dll exists as a regular file beside executable.
func ShellExtPath(executable string) (string, bool) {
	if executable == "" {
		return "", false
	}
	path := filepath.Join(filepath.Dir(executable), ShellExtDLL)
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return path, false
	}
	return path, true
}

// SparseDir returns %LOCALAPPDATA%\obituary\win11-shell (honoring OBIT_HOME).
func SparseDir() (string, error) {
	data, err := userdirs.Data()
	if err != nil {
		return "", err
	}
	return filepath.Join(data, sparseDirName), nil
}

// SparsePackageVersion formats a semver build version into a 4-part MSIX version.
func SparsePackageVersion(raw string) string {
	v := strings.TrimPrefix(strings.TrimSpace(raw), "v")
	if i := strings.IndexAny(v, "-+"); i >= 0 {
		v = v[:i]
	}
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return "0.0.0.1"
	}
	nums := make([]uint64, 3)
	for i, p := range parts {
		n, err := strconv.ParseUint(p, 10, 16)
		if err != nil {
			return "0.0.0.1"
		}
		nums[i] = n
	}
	if nums[0] == 0 && nums[1] == 0 && nums[2] == 0 {
		return "0.0.0.1"
	}
	return fmt.Sprintf("%d.%d.%d.0", nums[0], nums[1], nums[2])
}

// SparseProcessorArch maps runtime.GOARCH to the AppxManifest ProcessorArchitecture value.
func SparseProcessorArch(goarch string) string {
	switch goarch {
	case "arm64":
		return "arm64"
	case "386":
		return "x86"
	default:
		return "x64"
	}
}

func renderSparseManifest(version, arch string) ([]byte, error) {
	raw, err := sparseAssetsFS.ReadFile("assets/AppxManifest.xml.tmpl")
	if err != nil {
		return nil, err
	}
	tmpl, err := template.New("AppxManifest.xml").Parse(string(raw))
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	data := struct{ Version, Arch string }{
		Version: SparsePackageVersion(version),
		Arch:    SparseProcessorArch(arch),
	}
	if err := tmpl.Execute(&buf, data); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func stageSparseAssets(dir, version, arch string) (manifestPath, manifestHash string, err error) {
	manifest, err := renderSparseManifest(version, arch)
	if err != nil {
		return "", "", err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", "", err
	}
	manifestPath = filepath.Join(dir, "AppxManifest.xml")
	if err := os.WriteFile(manifestPath, manifest, 0o600); err != nil {
		return "", "", err
	}
	for _, name := range sparseLogoFiles {
		data, err := sparseAssetsFS.ReadFile("assets/" + name)
		if err != nil {
			return "", "", err
		}
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
			return "", "", err
		}
	}
	sum := sha256.Sum256(manifest)
	return manifestPath, hex.EncodeToString(sum[:]), nil
}

func readSparseReceipt(dir string) (SparseReceipt, bool, error) {
	data, err := os.ReadFile(filepath.Join(dir, sparseReceipt))
	if errors.Is(err, os.ErrNotExist) {
		return SparseReceipt{}, false, nil
	}
	if err != nil {
		return SparseReceipt{}, false, err
	}
	var r SparseReceipt
	if err := json.Unmarshal(data, &r); err != nil {
		return SparseReceipt{}, true, err
	}
	return r, true, nil
}

func writeSparseReceipt(dir string, r SparseReceipt) error {
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(filepath.Join(dir, sparseReceipt), data, 0o600)
}

// cleanupSparseDir removes only FileTomb's own staged manifest, logos and
// receipt, plus the empty hidden AppX metadata directory created by Windows
// deployment, then removes the directory only if empty.
func cleanupSparseDir(dir string) error {
	clean := filepath.Clean(dir)
	if filepath.Base(clean) != sparseDirName {
		return fmt.Errorf("refusing to clean unexpected sparse dir %q", dir)
	}
	info, err := os.Lstat(clean)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.Mode().Type() != os.ModeDir {
		return fmt.Errorf("refusing to clean non-directory sparse path %q", dir)
	}
	owned := append([]string{"AppxManifest.xml", sparseReceipt}, sparseLogoFiles...)
	for _, name := range owned {
		if err := os.Remove(filepath.Join(clean, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	removeEmptyPlainDir(filepath.Join(clean, appxMetaDirName))
	err = os.Remove(clean)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	// Preserve directory if user placed extra files inside it.
	if err != nil && dirHasEntries(clean) {
		return nil
	}
	return err
}

func removeEmptyPlainDir(path string) {
	info, err := os.Lstat(path)
	if err != nil || info.Mode().Type() != os.ModeDir {
		return
	}
	_ = os.Remove(path)
}

func dirHasEntries(dir string) bool {
	entries, err := os.ReadDir(dir)
	return err == nil && len(entries) > 0
}

func sparseDirPresent(dir string) bool {
	_, err := os.Stat(dir)
	return err == nil
}

func shellLangRegistryPath() (string, error) {
	return regtxn.UserPath(ShellRegKey, "FileTombShell")
}

// WriteShellLanguage writes HKCU\Software\FileTomb\Shell\Language ("auto", "zh-CN", or "en")
// so filetomb-shell.dll picks up language changes immediately without restarting Explorer.
func WriteShellLanguage(lang string) error {
	if !i18n.Valid(lang) {
		return fmt.Errorf("invalid shell language %q", lang)
	}
	path, err := shellLangRegistryPath()
	if err != nil {
		return err
	}
	key, _, err := registry.CreateKey(registry.CURRENT_USER, path, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	return key.SetStringValue("Language", lang)
}

// ReadShellLanguage reads HKCU\Software\FileTomb\Shell\Language, returning "" when absent.
func ReadShellLanguage() (string, error) {
	path, err := shellLangRegistryPath()
	if err != nil {
		return "", err
	}
	key, err := registry.OpenKey(registry.CURRENT_USER, path, registry.QUERY_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	defer key.Close()
	val, _, err := key.GetStringValue("Language")
	if errors.Is(err, registry.ErrNotExist) {
		return "", nil
	}
	return val, err
}

// DeleteShellLanguage removes HKCU\Software\FileTomb\Shell\Language and empty parent keys.
func DeleteShellLanguage() error {
	path, err := shellLangRegistryPath()
	if err != nil {
		return err
	}
	if err := registry.DeleteKey(registry.CURRENT_USER, path); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	// Try deleting the empty parent HKCU\Software\FileTomb if no other subkeys exist.
	parent := strings.TrimSuffix(path, `\Shell`)
	if parent != path {
		_ = registry.DeleteKey(registry.CURRENT_USER, parent)
	}
	return nil
}

// SyncShellLanguage updates HKCU\Software\FileTomb\Shell\Language if the key
// already exists (i.e. Win11 shell extension has been configured).
func SyncShellLanguage(lang string) error {
	current, err := ReadShellLanguage()
	if err != nil || current == "" {
		return err
	}
	return WriteShellLanguage(lang)
}

func currentArch() string { return runtime.GOARCH }
