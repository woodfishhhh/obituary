package main

import (
	"archive/zip"
	"bytes"
	"debug/pe"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/tc-hib/winres"
	"github.com/tc-hib/winres/version"
)

type peReader interface {
	io.ReaderAt
	io.ReadSeeker
}

func checkRelease(root, dist string) error {
	icon, err := os.ReadFile(filepath.Join(root, "internal", "tray", "obituary.ico"))
	if err != nil {
		return err
	}
	data, err := os.ReadFile(filepath.Join(dist, "metadata.json"))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			found, shellErr := checkDirectoryShellExts(root, dist, "", icon)
			if shellErr != nil {
				return shellErr
			}
			if found > 0 {
				return nil
			}
		}
		return err
	}
	var metadata struct{ Version string }
	if err := json.Unmarshal(data, &metadata); err != nil {
		return err
	}
	if err := checkApplications(root, dist, metadata.Version, icon); err != nil {
		return err
	}
	if _, err := checkDirectoryShellExts(root, dist, metadata.Version, icon); err != nil {
		return err
	}
	return checkArchiveShellExts(root, dist, metadata.Version, icon)
}

func checkApplications(root, dist, release string, icon []byte) error {
	for _, app := range applications {
		for _, arch := range app.arches {
			paths, err := filepath.Glob(filepath.Join(dist, app.name+"_windows_"+string(arch)+"*", app.name+".exe"))
			if err != nil {
				return err
			}
			if len(paths) != 1 {
				return fmt.Errorf("expected one %s/%s executable, found %d", app.name, arch, len(paths))
			}
			if err := checkExecutable(root, paths[0], app, arch, release, icon); err != nil {
				return fmt.Errorf("%s: %w", paths[0], err)
			}
			fmt.Printf("OK %s/%s: %s; version, icon, manifest, subsystem\n", app.name, arch, release)
		}
	}
	return nil
}

func checkDirectoryShellExts(root, dir, release string, icon []byte) (int, error) {
	candidates := []struct {
		path string
		arch winres.Arch
	}{
		{filepath.Join(dir, shellExtName), ""},
		{filepath.Join(dir, string(winres.ArchAMD64), shellExtName), winres.ArchAMD64},
		{filepath.Join(dir, string(winres.ArchARM64), shellExtName), winres.ArchARM64},
	}
	found := 0
	for _, c := range candidates {
		info, err := os.Stat(c.path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return found, err
		}
		if info.IsDir() {
			return found, fmt.Errorf("%s is a directory", c.path)
		}
		arch, ver, err := checkShellExtFile(root, c.path, c.arch, release, icon)
		if err != nil {
			return found, fmt.Errorf("%s: %w", c.path, err)
		}
		found++
		fmt.Printf("OK %s/%s: %s; version, icon\n", shellExtName, arch, ver)
	}
	return found, nil
}

func checkArchiveShellExts(root, dist, release string, icon []byte) error {
	for _, arch := range []winres.Arch{winres.ArchAMD64, winres.ArchARM64} {
		archivePath := filepath.Join(dist, fmt.Sprintf("obituary_%s_windows_%s.zip", release, arch))
		if _, err := os.Stat(archivePath); errors.Is(err, os.ErrNotExist) {
			continue
		} else if err != nil {
			return err
		}
		ver, ok, err := checkShellExtInZip(root, archivePath, arch, release, icon)
		if err != nil {
			return fmt.Errorf("%s (%s): %w", archivePath, shellExtName, err)
		}
		if !ok {
			return fmt.Errorf("%s: missing required %s", archivePath, shellExtName)
		}
		fmt.Printf("OK %s/%s (zip): %s; version, icon\n", shellExtName, arch, ver)
	}
	return nil
}

func checkShellExtInZip(root, archivePath string, arch winres.Arch, release string, icon []byte) (string, bool, error) {
	zr, err := zip.OpenReader(archivePath)
	if err != nil {
		return "", false, err
	}
	defer zr.Close()
	for _, f := range zr.File {
		if f.Name != shellExtName {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return "", true, err
		}
		raw, readErr := io.ReadAll(rc)
		closeErr := rc.Close()
		if readErr != nil {
			return "", true, readErr
		}
		if closeErr != nil {
			return "", true, closeErr
		}
		_, ver, err := checkShellExtReader(root, bytes.NewReader(raw), arch, release, icon)
		return ver, true, err
	}
	return "", false, nil
}

func checkExecutable(root, path string, app application, arch winres.Arch, release string, icon []byte) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	peFile, err := pe.NewFile(file)
	if err != nil {
		return err
	}
	header, ok := peFile.OptionalHeader.(*pe.OptionalHeader64)
	machine := machineForArch(arch)
	if !ok || header.Subsystem != app.subsystem || peFile.Machine != machine {
		return fmt.Errorf("wrong PE architecture or subsystem for %s/%s", app.name, arch)
	}
	rs, err := winres.LoadFromEXE(file)
	if err != nil {
		return err
	}
	return checkResources(root, rs, app, release, icon)
}

func checkResources(root string, rs *winres.ResourceSet, app application, release string, icon []byte) error {
	actual, err := version.FromBytes(rs.Get(winres.RT_VERSION, winres.ID(1), winres.LCIDDefault))
	if err != nil {
		return fmt.Errorf("version resource: %w", err)
	}
	expected, err := versionInfo(root, app, release)
	if err != nil {
		return err
	}
	if actual.FileVersion != expected.FileVersion || actual.ProductVersion != expected.ProductVersion {
		return fmt.Errorf("fixed version does not match %s", release)
	}
	table := actual.Table().GetMainTranslation()
	for key, value := range expected.Table().GetMainTranslation() {
		if table[key] != value {
			return fmt.Errorf("%s = %q, want %q", key, table[key], value)
		}
	}
	if !bytes.Equal(rs.Get(winres.RT_MANIFEST, winres.ID(1), winres.LCIDDefault), manifest) {
		return fmt.Errorf("missing or incorrect application manifest")
	}
	if group := rs.Get(winres.RT_GROUP_ICON, appIconID, winres.LCIDNeutral); len(group) == 0 || !bytes.Equal(rs.Get(winres.RT_GROUP_ICON, classIconID, winres.LCIDNeutral), group) {
		return fmt.Errorf("taskbar icon (IDI_APPLICATION) missing or different from the application icon")
	}
	return checkIconResource(rs, appIconID, icon, "application icon")
}

func checkShellExtFile(root, path string, wantArch winres.Arch, release string, icon []byte) (winres.Arch, string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", "", err
	}
	defer file.Close()
	return checkShellExtReader(root, file, wantArch, release, icon)
}

func checkShellExtReader(root string, r peReader, wantArch winres.Arch, release string, icon []byte) (winres.Arch, string, error) {
	peFile, err := pe.NewFile(r)
	if err != nil {
		return "", "", err
	}
	arch, err := checkShellExtHeader(peFile, wantArch)
	if err != nil {
		return "", "", err
	}
	if _, err := r.Seek(0, io.SeekStart); err != nil {
		return "", "", err
	}
	rs, err := winres.LoadFromEXE(r)
	if err != nil {
		return "", "", err
	}
	ver, err := checkShellExtResources(root, rs, release, icon)
	return arch, ver, err
}

func checkShellExtHeader(peFile *pe.File, wantArch winres.Arch) (winres.Arch, error) {
	if peFile.Characteristics&pe.IMAGE_FILE_DLL == 0 {
		return "", fmt.Errorf("not a PE DLL (missing IMAGE_FILE_DLL)")
	}
	if _, ok := peFile.OptionalHeader.(*pe.OptionalHeader64); !ok {
		return "", fmt.Errorf("expected 64-bit PE+ optional header")
	}
	arch := archForMachine(peFile.Machine)
	if arch == "" {
		return "", fmt.Errorf("unsupported PE machine 0x%x (want AMD64 or ARM64)", peFile.Machine)
	}
	if wantArch != "" && arch != wantArch {
		return "", fmt.Errorf("wrong PE architecture %s, want %s", arch, wantArch)
	}
	return arch, nil
}

func checkShellExtResources(root string, rs *winres.ResourceSet, release string, icon []byte) (string, error) {
	raw := versionResourceBytes(rs)
	if len(raw) == 0 {
		return "", fmt.Errorf("version resource: missing RT_VERSION")
	}
	actual, err := version.FromBytes(raw)
	if err != nil {
		return "", fmt.Errorf("version resource: %w", err)
	}
	ver, err := checkShellExtVersion(root, actual, release)
	if err != nil {
		return "", err
	}
	if err := checkIconResource(rs, shellExtIconID, icon, "shell extension icon (ID 101)"); err != nil {
		return "", err
	}
	return ver, nil
}

func checkShellExtVersion(root string, actual *version.Info, release string) (string, error) {
	company, notice, err := licenseCopyright(root)
	if err != nil {
		return "", err
	}
	table := actual.Table().GetMainTranslation()
	for key, want := range map[string]string{
		version.ProductName:      productName,
		version.CompanyName:      company,
		version.LegalCopyright:   notice,
		version.InternalName:     "filetomb-shell",
		version.OriginalFilename: shellExtName,
	} {
		if table[key] != want {
			return "", fmt.Errorf("%s = %q, want %q", key, table[key], want)
		}
	}
	ver := table[version.FileVersion]
	if ver == "" || table[version.ProductVersion] != ver {
		return "", fmt.Errorf("FileVersion %q and ProductVersion %q must match and be non-empty", ver, table[version.ProductVersion])
	}
	fixed, err := parseVersion(ver)
	if err != nil {
		return "", err
	}
	if actual.FileVersion != fixed || actual.ProductVersion != fixed {
		return "", fmt.Errorf("fixed version %v/%v does not match %s", actual.FileVersion, actual.ProductVersion, ver)
	}
	if release != "" && !isSnapshotVersion(release) {
		wantFixed, err := parseVersion(release)
		if err != nil {
			return "", err
		}
		if actual.FileVersion != wantFixed || ver != release {
			return "", fmt.Errorf("shell extension version %q does not match release %q", ver, release)
		}
	}
	return ver, nil
}

func checkIconResource(rs *winres.ResourceSet, id winres.ID, icon []byte, label string) error {
	extracted, err := rs.GetIcon(id)
	if err != nil {
		return fmt.Errorf("%s: %w", label, err)
	}
	var data bytes.Buffer
	if err := extracted.SaveICO(&data); err != nil {
		return err
	}
	if !bytes.Equal(data.Bytes(), icon) {
		return fmt.Errorf("%s differs from the multi-size tray ICO", label)
	}
	return nil
}

func versionResourceBytes(rs *winres.ResourceSet) []byte {
	if data := rs.Get(winres.RT_VERSION, winres.ID(1), winres.LCIDDefault); len(data) > 0 {
		return data
	}
	var found []byte
	rs.WalkType(winres.RT_VERSION, func(resID winres.Identifier, _ uint16, data []byte) bool {
		if resID == winres.ID(1) && len(data) > 0 {
			found = data
			return false
		}
		return true
	})
	return found
}

func isSnapshotVersion(release string) bool {
	return strings.Contains(release, "-dev.") || strings.Contains(release, "-SNAPSHOT")
}

func machineForArch(arch winres.Arch) uint16 {
	return map[winres.Arch]uint16{
		winres.ArchAMD64: pe.IMAGE_FILE_MACHINE_AMD64,
		winres.ArchARM64: pe.IMAGE_FILE_MACHINE_ARM64,
	}[arch]
}

func archForMachine(machine uint16) winres.Arch {
	switch machine {
	case pe.IMAGE_FILE_MACHINE_AMD64:
		return winres.ArchAMD64
	case pe.IMAGE_FILE_MACHINE_ARM64:
		return winres.ArchARM64
	default:
		return ""
	}
}
