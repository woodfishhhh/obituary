package app

import (
	"path/filepath"
	"testing"
)

func TestDarwinBundlePathHelpers(t *testing.T) {
	for _, tc := range []struct {
		exe        string
		wantBundle string
		wantCLI    string
		wantDaemon string
	}{
		{
			exe:        "/Applications/FileTomb.app/Contents/MacOS/obit-gui",
			wantBundle: filepath.FromSlash("/Applications/FileTomb.app"),
			wantCLI:    filepath.FromSlash("/Applications/FileTomb.app/Contents/MacOS/obit"),
			wantDaemon: filepath.FromSlash("/Applications/FileTomb.app/Contents/MacOS/obitd"),
		},
		{
			exe:        "/Users/alice/Applications/Obituary.app/Contents/Helpers/Obituary Menu.app/Contents/MacOS/obitd",
			wantBundle: filepath.FromSlash("/Users/alice/Applications/Obituary.app"),
			wantCLI:    filepath.FromSlash("/Users/alice/Applications/Obituary.app/Contents/MacOS/obit"),
			wantDaemon: filepath.FromSlash("/Users/alice/Applications/Obituary.app/Contents/MacOS/obitd"),
		},
		{
			exe:        "/usr/local/bin/obit",
			wantBundle: "",
			wantCLI:    "/usr/local/bin/obit",
			wantDaemon: filepath.FromSlash("/usr/local/bin/obitd"),
		},
	} {
		if got := darwinBundleRoot(tc.exe); got != tc.wantBundle {
			t.Fatalf("darwinBundleRoot(%q) = %q, want %q", tc.exe, got, tc.wantBundle)
		}
		if got := darwinUpdaterCLI(tc.exe); got != tc.wantCLI {
			t.Fatalf("darwinUpdaterCLI(%q) = %q, want %q", tc.exe, got, tc.wantCLI)
		}
		if got := darwinBundleDaemon(tc.exe); got != tc.wantDaemon {
			t.Fatalf("darwinBundleDaemon(%q) = %q, want %q", tc.exe, got, tc.wantDaemon)
		}
	}
}
