//go:build windows

package contextmenu

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// WinRT IIDs and vtable layouts verified against Windows 11 System32\WinMetadata
// (Windows.Foundation.winmd, Windows.Management.winmd, Windows.ApplicationModel.winmd).
var (
	iidAsyncInfo              = windows.GUID{Data1: 0x00000036, Data2: 0x0000, Data3: 0x0000, Data4: [8]byte{0xc0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}}
	iidUriFactory             = windows.GUID{Data1: 0x44a9796f, Data2: 0x723e, Data3: 0x4fdf, Data4: [8]byte{0xa2, 0x18, 0x03, 0x3e, 0x75, 0xb0, 0xc0, 0x84}}
	iidPackageManager         = windows.GUID{Data1: 0x9a7d4b65, Data2: 0x5e8f, Data3: 0x4fc7, Data4: [8]byte{0xa2, 0xe5, 0x7f, 0x69, 0x25, 0xcb, 0x8b, 0x53}}
	iidPackageManager9        = windows.GUID{Data1: 0x1aa79035, Data2: 0xcc71, Data3: 0x4b2e, Data4: [8]byte{0x80, 0xa6, 0xc7, 0x04, 0x1d, 0x85, 0x79, 0xa7}}
	iidRegisterPackageOptions = windows.GUID{Data1: 0x677112a7, Data2: 0x50d4, Data3: 0x496c, Data4: [8]byte{0x84, 0x15, 0x06, 0x02, 0xb4, 0xc6, 0xd3, 0xbf}}
	iidPackage8               = windows.GUID{Data1: 0x2c584f7b, Data2: 0xce2a, Data3: 0x4be6, Data4: [8]byte{0xa0, 0x93, 0x77, 0xcf, 0xbb, 0x2a, 0x7e, 0xa1}}
)

const (
	asyncStatusStarted   uint32 = 0
	asyncStatusCompleted uint32 = 1
	asyncStatusCanceled  uint32 = 2
	asyncStatusError     uint32 = 3
	deploymentTimeout           = 30 * time.Second
)

// SparsePackageInfo describes an installed user-level MSIX Sparse Package.
type SparsePackageInfo struct {
	Name             string `json:"name"`
	Publisher        string `json:"publisher"`
	FullName         string `json:"fullName"`
	FamilyName       string `json:"familyName"`
	InstalledPath    string `json:"installedPath"`
	ExternalLocation string `json:"externalLocation"`
}

// SparseBackend isolates Windows PackageManager calls so unit tests never touch
// the host Appx registry or deployment service.
type SparseBackend interface {
	Find(name, publisher string) ([]SparsePackageInfo, error)
	Register(manifestPath, externalLocation string) (SparsePackageInfo, error)
	Remove(packageFullName string) error
}

// CurrentSparse lets tests inject a mock SparseBackend process-wide.
var CurrentSparse SparseBackend

func defaultSparseBackend() SparseBackend {
	if CurrentSparse != nil {
		return CurrentSparse
	}
	// Subprocess tests set OBIT_TEST_REGISTRY_ROOT; never touch host Appx packages there.
	if _, isolated := os.LookupEnv("OBIT_TEST_REGISTRY_ROOT"); isolated {
		return isolatedSparseBackend{}
	}
	return winrtSparseBackend{}
}

// isolatedSparseBackend refuses host Appx mutations when test registry isolation
// is active, preventing subprocess tests from polluting the host OS.
type isolatedSparseBackend struct{}

func (isolatedSparseBackend) Find(string, string) ([]SparsePackageInfo, error) { return nil, nil }
func (isolatedSparseBackend) Register(string, string) (SparsePackageInfo, error) {
	return SparsePackageInfo{}, errors.New("sparse package registration is disabled under OBIT_TEST_REGISTRY_ROOT")
}
func (isolatedSparseBackend) Remove(string) error { return nil }

type winrtSparseBackend struct{}

func (winrtSparseBackend) Find(name, publisher string) ([]SparsePackageInfo, error) {
	var found []SparsePackageInfo
	err := withWinRT(func() error {
		var err error
		found, err = winrtFindPackages(name, publisher)
		return err
	})
	return found, err
}

func (winrtSparseBackend) Register(manifestPath, externalLocation string) (SparsePackageInfo, error) {
	var registered SparsePackageInfo
	err := withWinRT(func() error {
		if err := winrtRegisterSparse(manifestPath, externalLocation); err != nil {
			return err
		}
		pkgs, err := winrtFindPackages(SparsePackageName, SparsePackagePublisher)
		if err != nil {
			return err
		}
		if len(pkgs) > 0 {
			registered = pkgs[0]
		}
		return nil
	})
	return registered, err
}

func (winrtSparseBackend) Remove(packageFullName string) error {
	if packageFullName == "" {
		return nil
	}
	return withWinRT(func() error {
		return winrtRemovePackage(packageFullName)
	})
}

func stripExtendedPathPrefix(path string) string {
	switch {
	case len(path) >= 8 && strings.EqualFold(path[:8], `\\?\UNC\`):
		return `\\` + path[8:]
	case strings.HasPrefix(path, `\\?\`):
		return path[4:]
	default:
		return path
	}
}

func filePathToURI(path string) (string, error) {
	abs, err := filepath.Abs(stripExtendedPathPrefix(path))
	if err != nil {
		return "", err
	}
	slashed := filepath.ToSlash(stripExtendedPathPrefix(abs))
	if strings.HasPrefix(slashed, "//") {
		rest := strings.TrimPrefix(slashed, "//")
		host, tail, _ := strings.Cut(rest, "/")
		return (&url.URL{Scheme: "file", Host: host, Path: "/" + tail}).String(), nil
	}
	return (&url.URL{Scheme: "file", Path: "/" + slashed}).String(), nil
}

func newWinRTFileURI(path string) (*runtimeObject, error) {
	raw, err := filePathToURI(path)
	if err != nil {
		return nil, err
	}
	factory, err := activate("Windows.Foundation.Uri", &iidUriFactory)
	if err != nil {
		return nil, err
	}
	defer factory.release()
	var uri *runtimeObject
	err = withHString(raw, func(h uintptr) error {
		return winrtError(factory.call(6, h, uintptr(unsafe.Pointer(&uri))), "create WinRT Uri")
	})
	return uri, err
}

func winrtRegisterSparse(manifestPath, externalLocation string) error {
	pmRaw, err := activate("Windows.Management.Deployment.PackageManager", nil)
	if err != nil {
		return err
	}
	defer pmRaw.release()
	pm9, err := pmRaw.query(&iidPackageManager9)
	if err != nil {
		return err
	}
	defer pm9.release()
	opts, err := buildRegisterOptions(externalLocation)
	if err != nil {
		return err
	}
	defer opts.release()
	manifestURI, err := newWinRTFileURI(manifestPath)
	if err != nil {
		return err
	}
	defer manifestURI.release()
	var asyncOp *runtimeObject
	hr := pm9.call(9, uintptr(unsafe.Pointer(manifestURI)), uintptr(unsafe.Pointer(opts)), uintptr(unsafe.Pointer(&asyncOp)))
	if err := winrtError(hr, "RegisterPackageByUriAsync"); err != nil {
		return err
	}
	defer asyncOp.release()
	return awaitDeployment(asyncOp, "register sparse package")
}

func buildRegisterOptions(externalLocation string) (*runtimeObject, error) {
	raw, err := activate("Windows.Management.Deployment.RegisterPackageOptions", nil)
	if err != nil {
		return nil, err
	}
	opts, err := raw.query(&iidRegisterPackageOptions)
	raw.release()
	if err != nil {
		return nil, err
	}
	extURI, err := newWinRTFileURI(externalLocation)
	if err != nil {
		opts.release()
		return nil, err
	}
	defer extURI.release()
	steps := []struct {
		slot int
		arg  uintptr
		op   string
	}{
		{11, uintptr(unsafe.Pointer(extURI)), "put_ExternalLocationUri"},
		{13, 1, "put_DeveloperMode"},
		{15, 1, "put_ForceAppShutdown"},
		{19, 1, "put_ForceUpdateFromAnyVersion"},
	}
	for _, s := range steps {
		if err := winrtError(opts.call(s.slot, s.arg), s.op); err != nil {
			opts.release()
			return nil, err
		}
	}
	return opts, nil
}

func winrtRemovePackage(packageFullName string) error {
	pmRaw, err := activate("Windows.Management.Deployment.PackageManager", nil)
	if err != nil {
		return err
	}
	defer pmRaw.release()
	pm, err := pmRaw.query(&iidPackageManager)
	if err != nil {
		return err
	}
	defer pm.release()
	var asyncOp *runtimeObject
	err = withHString(packageFullName, func(h uintptr) error {
		return winrtError(pm.call(8, h, uintptr(unsafe.Pointer(&asyncOp))), "RemovePackageAsync")
	})
	if err != nil {
		return err
	}
	defer asyncOp.release()
	return awaitDeployment(asyncOp, "remove sparse package")
}

func awaitDeployment(asyncOp *runtimeObject, operation string) error {
	info, err := asyncOp.query(&iidAsyncInfo)
	if err != nil {
		return err
	}
	defer info.release()
	defer info.call(10) // IAsyncInfo::Close
	status, err := pollAsyncStatus(info, operation)
	if err != nil {
		return err
	}
	if status == asyncStatusCanceled {
		return fmt.Errorf("%s: canceled", operation)
	}
	var result *runtimeObject
	resHR := asyncOp.call(10, uintptr(unsafe.Pointer(&result)))
	if result != nil {
		defer result.release()
	}
	if status == asyncStatusCompleted && int32(resHR) >= 0 {
		return nil
	}
	return formatDeploymentError(operation, info, result, resHR)
}

func pollAsyncStatus(info *runtimeObject, operation string) (uint32, error) {
	deadline := time.Now().Add(deploymentTimeout)
	for {
		var status uint32
		if err := winrtError(info.call(7, uintptr(unsafe.Pointer(&status))), operation+" status"); err != nil {
			return 0, err
		}
		if status != asyncStatusStarted {
			return status, nil
		}
		if time.Now().After(deadline) {
			info.call(9) // Cancel
			return 0, fmt.Errorf("%s: timed out after %s", operation, deploymentTimeout)
		}
		time.Sleep(15 * time.Millisecond)
	}
}

func formatDeploymentError(operation string, info, result *runtimeObject, resHR uintptr) error {
	var errCode uintptr
	_ = info.call(8, uintptr(unsafe.Pointer(&errCode)))
	if errCode == 0 && int32(resHR) < 0 {
		errCode = resHR
	}
	var errText string
	var extCode uintptr
	if result != nil {
		var hText uintptr
		if int32(result.call(6, uintptr(unsafe.Pointer(&hText)))) >= 0 {
			errText = strings.TrimSpace(takeHString(hText))
		}
		_ = result.call(8, uintptr(unsafe.Pointer(&extCode)))
	}
	code := uint32(errCode)
	if extCode != 0 && int32(extCode) < 0 {
		code = uint32(extCode)
	}
	if errText != "" {
		return fmt.Errorf("%s: 0x%08x: %s", operation, code, errText)
	}
	return fmt.Errorf("%s: HRESULT 0x%08x", operation, code)
}

func winrtFindPackages(name, publisher string) ([]SparsePackageInfo, error) {
	pmRaw, err := activate("Windows.Management.Deployment.PackageManager", nil)
	if err != nil {
		return nil, err
	}
	defer pmRaw.release()
	pm, err := pmRaw.query(&iidPackageManager)
	if err != nil {
		return nil, err
	}
	defer pm.release()
	var iterable *runtimeObject
	err = withHString(name, func(hName uintptr) error {
		return withHString(publisher, func(hPub uintptr) error {
			// IPackageManager::FindPackagesForUser("", name, publisher) at slot 14.
			return winrtError(pm.call(14, 0, hName, hPub, uintptr(unsafe.Pointer(&iterable))), "FindPackagesForUser")
		})
	})
	if err != nil || iterable == nil {
		return nil, err
	}
	defer iterable.release()
	return collectPackages(iterable)
}

func collectPackages(iterable *runtimeObject) ([]SparsePackageInfo, error) {
	var iter *runtimeObject
	if err := winrtError(iterable.call(6, uintptr(unsafe.Pointer(&iter))), "packages First"); err != nil {
		return nil, err
	}
	defer iter.release()
	var out []SparsePackageInfo
	for {
		var has uint32
		if err := winrtError(iter.call(7, uintptr(unsafe.Pointer(&has))), "packages HasCurrent"); err != nil {
			return nil, err
		}
		if has&0xff == 0 {
			break
		}
		info, err := readCurrentPackage(iter)
		if err != nil {
			return nil, err
		}
		out = append(out, info)
		var moved uint32
		if err := winrtError(iter.call(8, uintptr(unsafe.Pointer(&moved))), "packages MoveNext"); err != nil {
			return nil, err
		}
		if moved&0xff == 0 {
			break
		}
	}
	return out, nil
}

func readCurrentPackage(iter *runtimeObject) (SparsePackageInfo, error) {
	var pkg *runtimeObject
	if err := winrtError(iter.call(6, uintptr(unsafe.Pointer(&pkg))), "packages Current"); err != nil {
		return SparsePackageInfo{}, err
	}
	defer pkg.release()
	var pkgID *runtimeObject
	if err := winrtError(pkg.call(6, uintptr(unsafe.Pointer(&pkgID))), "package Id"); err != nil {
		return SparsePackageInfo{}, err
	}
	defer pkgID.release()
	info := SparsePackageInfo{
		Name:       readHStringSlot(pkgID, 6),
		Publisher:  readHStringSlot(pkgID, 10),
		FullName:   readHStringSlot(pkgID, 12),
		FamilyName: readHStringSlot(pkgID, 13),
	}
	if pkg8, err := pkg.query(&iidPackage8); err == nil {
		defer pkg8.release()
		info.InstalledPath = readHStringSlot(pkg8, 9)
		info.ExternalLocation = readHStringSlot(pkg8, 12)
		if info.ExternalLocation == "" {
			info.ExternalLocation = readHStringSlot(pkg8, 14)
		}
	}
	return info, nil
}

func readHStringSlot(obj *runtimeObject, slot int) string {
	var h uintptr
	if int32(obj.call(slot, uintptr(unsafe.Pointer(&h)))) < 0 {
		return ""
	}
	return takeHString(h)
}
