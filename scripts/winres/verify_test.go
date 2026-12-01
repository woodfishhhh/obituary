package main

import (
	"archive/zip"
	"bytes"
	"debug/pe"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tc-hib/winres"
	"github.com/tc-hib/winres/version"
)

func TestCheckResourcesRejectsIncompleteOrStaleArtifacts(t *testing.T) {
	icon, err := brandIcon("../..")
	if err != nil {
		t.Fatal(err)
	}
	var ico bytes.Buffer
	if err := icon.SaveICO(&ico); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, want string
		change     func(*winres.ResourceSet) error
	}{
		{"complete", "", func(*winres.ResourceSet) error { return nil }},
		{"no-version", "version resource", func(rs *winres.ResourceSet) error {
			return rs.Set(winres.RT_VERSION, winres.ID(1), winres.LCIDDefault, []byte("broken"))
		}},
		{"old-version", "fixed version", func(rs *winres.ResourceSet) error {
			vi, err := versionInfo("../..", applications[0], "0.0.0-dev")
			if err == nil {
				rs.SetVersionInfo(*vi)
			}
			return err
		}},
		{"wrong-description", "FileDescription", func(rs *winres.ResourceSet) error {
			app := applications[0]
			app.description = "后台与托盘"
			vi, err := versionInfo("../..", app, "1.2.3-SNAPSHOT-abc123")
			if err == nil {
				rs.SetVersionInfo(*vi)
			}
			return err
		}},
		{"no-manifest", "manifest", func(rs *winres.ResourceSet) error {
			return rs.Set(winres.RT_MANIFEST, winres.ID(1), winres.LCIDDefault, []byte("broken"))
		}},
		{"no-icon", "icon", func(rs *winres.ResourceSet) error {
			return rs.Set(winres.RT_GROUP_ICON, appIconID, winres.LCIDNeutral, []byte("broken"))
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rs, err := resources("../..", applications[0], "1.2.3-SNAPSHOT-abc123", icon)
			if err != nil {
				t.Fatal(err)
			}
			if err := tc.change(rs); err != nil {
				t.Fatal(err)
			}
			err = checkResources("../..", rs, applications[0], "1.2.3-SNAPSHOT-abc123", ico.Bytes())
			if tc.want == "" && err != nil || tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
		})
	}
}

func shellExtResourceSet(t *testing.T, ver string, icon *winres.Icon) *winres.ResourceSet {
	t.Helper()
	fixed, err := parseVersion(ver)
	if err != nil {
		t.Fatal(err)
	}
	vi := &version.Info{FileVersion: fixed, ProductVersion: fixed}
	for k, v := range map[string]string{
		version.ProductName:      productName,
		version.FileDescription:  "FileTomb Windows 11 Explorer Context Menu",
		version.CompanyName:      "woodfishhhh",
		version.LegalCopyright:   "Copyright (c) 2026 woodfishhhh",
		version.FileVersion:      ver,
		version.ProductVersion:   ver,
		version.InternalName:     "filetomb-shell",
		version.OriginalFilename: shellExtName,
	} {
		if err := vi.Set(version.LangDefault, k, v); err != nil {
			t.Fatal(err)
		}
	}
	rs := &winres.ResourceSet{}
	rs.SetVersionInfo(*vi)
	if err := rs.SetIconTranslation(shellExtIconID, winres.LCIDDefault, icon); err != nil {
		t.Fatal(err)
	}
	return rs
}

func TestCheckShellExtResources(t *testing.T) {
	icon, err := brandIcon("../..")
	if err != nil {
		t.Fatal(err)
	}
	var ico bytes.Buffer
	if err := icon.SaveICO(&ico); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, release, want string
		change              func(*winres.ResourceSet) error
	}{
		{"exact-release", "2.0.0", "", func(*winres.ResourceSet) error { return nil }},
		{"snapshot-allows-dll-version", "1.8.0-dev.abc1234", "", func(*winres.ResourceSet) error { return nil }},
		{"standalone-empty-release", "", "", func(*winres.ResourceSet) error { return nil }},
		{"release-mismatch", "2.1.0", "does not match release", func(*winres.ResourceSet) error { return nil }},
		{"wrong-product-name", "2.0.0", "ProductName", func(rs *winres.ResourceSet) error {
			vi, err := version.FromBytes(versionResourceBytes(rs))
			if err != nil {
				return err
			}
			if err := vi.Set(version.LangDefault, version.ProductName, "Obituary 讣告"); err != nil {
				return err
			}
			rs.SetVersionInfo(*vi)
			return nil
		}},
		{"missing-version", "2.0.0", "version resource", func(rs *winres.ResourceSet) error {
			return rs.Set(winres.RT_VERSION, winres.ID(1), winres.LCIDDefault, nil)
		}},
		{"missing-icon-101", "2.0.0", "icon (ID 101)", func(rs *winres.ResourceSet) error {
			return rs.Set(winres.RT_GROUP_ICON, shellExtIconID, winres.LCIDDefault, nil)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rs := shellExtResourceSet(t, "2.0.0", icon)
			if err := tc.change(rs); err != nil {
				t.Fatal(err)
			}
			_, err := checkShellExtResources("../..", rs, tc.release, ico.Bytes())
			if tc.want == "" && err != nil || tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestCheckShellExtHeader(t *testing.T) {
	for _, tc := range []struct {
		name     string
		file     *pe.File
		wantArch winres.Arch
		wantErr  string
	}{
		{
			name: "amd64-dll",
			file: &pe.File{
				FileHeader:     pe.FileHeader{Machine: pe.IMAGE_FILE_MACHINE_AMD64, Characteristics: pe.IMAGE_FILE_DLL},
				OptionalHeader: &pe.OptionalHeader64{},
			},
			wantArch: winres.ArchAMD64,
		},
		{
			name: "arm64-dll",
			file: &pe.File{
				FileHeader:     pe.FileHeader{Machine: pe.IMAGE_FILE_MACHINE_ARM64, Characteristics: pe.IMAGE_FILE_DLL},
				OptionalHeader: &pe.OptionalHeader64{},
			},
			wantArch: winres.ArchARM64,
		},
		{
			name: "arch-mismatch",
			file: &pe.File{
				FileHeader:     pe.FileHeader{Machine: pe.IMAGE_FILE_MACHINE_AMD64, Characteristics: pe.IMAGE_FILE_DLL},
				OptionalHeader: &pe.OptionalHeader64{},
			},
			wantArch: winres.ArchARM64,
			wantErr:  "wrong PE architecture",
		},
		{
			name: "not-a-dll",
			file: &pe.File{
				FileHeader:     pe.FileHeader{Machine: pe.IMAGE_FILE_MACHINE_AMD64},
				OptionalHeader: &pe.OptionalHeader64{},
			},
			wantArch: winres.ArchAMD64,
			wantErr:  "IMAGE_FILE_DLL",
		},
		{
			name: "unsupported-machine",
			file: &pe.File{
				FileHeader:     pe.FileHeader{Machine: pe.IMAGE_FILE_MACHINE_I386, Characteristics: pe.IMAGE_FILE_DLL},
				OptionalHeader: &pe.OptionalHeader64{},
			},
			wantErr: "unsupported PE machine",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := checkShellExtHeader(tc.file, tc.wantArch)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("err = %v, want %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.wantArch {
				t.Fatalf("arch = %q, want %q", got, tc.wantArch)
			}
		})
	}
}

func TestCheckShellExtInZipDetectsCorruptOrMissingEntry(t *testing.T) {
	icon, err := os.ReadFile("../../internal/tray/obituary.ico")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	withoutDLL := filepath.Join(dir, "legacy.zip")
	if err := writeTestZip(withoutDLL, map[string][]byte{"README.txt": []byte("hello")}); err != nil {
		t.Fatal(err)
	}
	_, ok, err := checkShellExtInZip("../..", withoutDLL, winres.ArchAMD64, "2.0.0", icon)
	if err != nil || ok {
		t.Fatalf("legacy zip: ok=%v err=%v, want ok=false err=nil", ok, err)
	}

	corruptDLL := filepath.Join(dir, "corrupt.zip")
	if err := writeTestZip(corruptDLL, map[string][]byte{shellExtName: []byte("not-a-pe-dll")}); err != nil {
		t.Fatal(err)
	}
	_, ok, err = checkShellExtInZip("../..", corruptDLL, winres.ArchAMD64, "2.0.0", icon)
	if !ok || err == nil {
		t.Fatalf("corrupt dll zip: ok=%v err=%v, want ok=true err!=nil", ok, err)
	}
}

func TestCheckArchiveShellExtsRejectsMissingDLL(t *testing.T) {
	icon, err := os.ReadFile("../../internal/tray/obituary.ico")
	if err != nil {
		t.Fatal(err)
	}
	dist := t.TempDir()
	archive := filepath.Join(dist, "obituary_2.0.0_windows_amd64.zip")
	if err := writeTestZip(archive, map[string][]byte{"obit.exe": []byte("stub")}); err != nil {
		t.Fatal(err)
	}
	err = checkArchiveShellExts("../..", dist, "2.0.0", icon)
	if err == nil || !strings.Contains(err.Error(), shellExtName) {
		t.Fatalf("expected missing %s error, got %v", shellExtName, err)
	}
}

func writeTestZip(path string, files map[string][]byte) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(f)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			_ = zw.Close()
			_ = f.Close()
			return err
		}
		if _, err := w.Write(body); err != nil {
			_ = zw.Close()
			_ = f.Close()
			return err
		}
	}
	if err := zw.Close(); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}
