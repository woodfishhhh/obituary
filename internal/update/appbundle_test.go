package update

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func makeFakeAppBundle(t *testing.T, bundleDir, marker string) {
	t.Helper()
	macosDir := filepath.Join(bundleDir, "Contents", "MacOS")
	helperDir := filepath.Join(bundleDir, "Contents", "Helpers", "FileTomb Menu.app", "Contents", "MacOS")
	for _, d := range []string{macosDir, helperDir} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	files := map[string]string{
		filepath.Join(bundleDir, "Contents", "Info.plist"): "<plist>" + marker + "</plist>",
		filepath.Join(macosDir, "obit"):                    "obit-" + marker,
		filepath.Join(macosDir, "obit-gui"):                "gui-" + marker,
		filepath.Join(macosDir, "obitd"):                   "obitd-" + marker,
		filepath.Join(helperDir, "obitd"):                  "helper-" + marker,
	}
	for p, content := range files {
		if err := os.WriteFile(p, []byte(content), 0o700); err != nil {
			t.Fatal(err)
		}
	}
}

func TestMacDMGAssetNames(t *testing.T) {
	for _, tc := range []struct {
		ver, goos, goarch string
		wantPrimary       string
		ok                bool
	}{
		{"2.2.0", "darwin", "arm64", "FileTomb-2.2.0-darwin-universal.dmg", true},
		{"v2.2.0", "darwin", "amd64", "FileTomb-2.2.0-darwin-universal.dmg", true},
		{"2.2.0-rc.1", "darwin", "arm64", "", false},
		{"2.2.0+meta", "darwin", "arm64", "", false},
		{"../2.2.0", "darwin", "arm64", "", false},
		{"2.2.0", "darwin", "386", "", false},
		{"2.2.0", "linux", "amd64", "", false},
	} {
		got, ok := macDMGAssetNames(tc.ver, tc.goos, tc.goarch)
		if ok != tc.ok || (ok && got[0] != tc.wantPrimary) {
			t.Fatalf("macDMGAssetNames(%q,%q,%q) = (%v,%v), want primary %q ok=%v", tc.ver, tc.goos, tc.goarch, got, ok, tc.wantPrimary, tc.ok)
		}
	}
}

func TestAppBundleChannelDetectionAndHomebrewPrecedence(t *testing.T) {
	for _, tc := range []struct {
		exe  string
		want string
	}{
		{"/Applications/FileTomb.app/Contents/MacOS/obit", "appbundle"},
		{"/Users/alice/Applications/FileTomb.app/Contents/MacOS/obit-gui", "appbundle"},
		{"/Applications/FileTomb.app/Contents/Helpers/FileTomb Menu.app/Contents/MacOS/obitd", "appbundle"},
		{"/Applications/Obituary.app/Contents/MacOS/obit", "appbundle"},
		{"/Applications/Obituary.app/Contents/Helpers/Obituary Menu.app/Contents/MacOS/obitd", "appbundle"},
		{"/opt/homebrew/Caskroom/obituary/2.1.0/FileTomb.app/Contents/MacOS/obit", "homebrew"},
		{"/usr/local/Caskroom/obituary/2.1.0/Obituary.app/Contents/MacOS/obit", "homebrew"},
		{"/Applications/OtherApp.app/Contents/MacOS/obit", "other"},
	} {
		if got := Channel(tc.exe, "", false); got != tc.want {
			t.Fatalf("Channel(%q) = %q, want %q", tc.exe, got, tc.want)
		}
	}
}

func TestAppBundleEphemeralLocationAndCLISymlinkCommand(t *testing.T) {
	for _, tc := range []struct {
		exe        string
		wantReason string
		wantBundle string
		wantCmd    string
	}{
		{
			exe:     "/Applications/FileTomb.app/Contents/MacOS/obit-gui",
			wantCmd: "mkdir -p ~/.local/bin && ln -sf '/Applications/FileTomb.app/Contents/MacOS/obit' ~/.local/bin/obit",
		},
		{
			exe:     "/Users/alice/Applications/FileTomb.app/Contents/MacOS/obit-gui",
			wantCmd: "mkdir -p ~/.local/bin && ln -sf '/Users/alice/Applications/FileTomb.app/Contents/MacOS/obit' ~/.local/bin/obit",
		},
		{
			exe:        "/Volumes/FileTomb/FileTomb.app/Contents/MacOS/obit-gui",
			wantReason: "readonly_volume",
			wantBundle: filepath.FromSlash("/Volumes/FileTomb/FileTomb.app"),
			wantCmd:    "mkdir -p ~/.local/bin && ln -sf '/Applications/FileTomb.app/Contents/MacOS/obit' ~/.local/bin/obit",
		},
		{
			exe:        "/private/var/folders/ab/cd/T/AppTranslocation/1234/d/FileTomb.app/Contents/MacOS/obit-gui",
			wantReason: "translocation",
			wantBundle: filepath.FromSlash("/private/var/folders/ab/cd/T/AppTranslocation/1234/d/FileTomb.app"),
			wantCmd:    "mkdir -p ~/.local/bin && ln -sf '/Applications/FileTomb.app/Contents/MacOS/obit' ~/.local/bin/obit",
		},
		{
			exe:     "/usr/local/bin/obit",
			wantCmd: "",
		},
	} {
		reason, bundle := AppBundleEphemeralLocation(tc.exe)
		if reason != tc.wantReason || bundle != tc.wantBundle {
			t.Fatalf("AppBundleEphemeralLocation(%q) = (%q, %q), want (%q, %q)", tc.exe, reason, bundle, tc.wantReason, tc.wantBundle)
		}
		if got := AppBundleCLISymlinkCommand(tc.exe); got != tc.wantCmd {
			t.Fatalf("AppBundleCLISymlinkCommand(%q) = %q, want %q", tc.exe, got, tc.wantCmd)
		}
	}
}

func TestAppBundleBlockerWritableReadOnlyAndSymlink(t *testing.T) {
	appsDir := filepath.Join(t.TempDir(), "Applications")
	bundle := filepath.Join(appsDir, "FileTomb.app")
	makeFakeAppBundle(t, bundle, "2.1.0")
	exe := filepath.Join(bundle, "Contents", "MacOS", "obit")

	if reason, detail := appBundleBlocker(exe, "2.1.0", "darwin", "arm64"); reason != "" {
		t.Fatalf("writable FileTomb.app blocked: %s (%s)", reason, detail)
	}
	if reason, _ := appBundleBlocker(exe, "2.1.0-dev", "darwin", "arm64"); reason != BlockedDev {
		t.Fatalf("dev build reason=%q", reason)
	}
	if reason, _ := appBundleBlocker(exe, "2.1.0", "linux", "amd64"); reason != BlockedPlatform {
		t.Fatalf("non-darwin reason=%q", reason)
	}

	legacyAppsDir := filepath.Join(t.TempDir(), "LegacyApps")
	legacy := filepath.Join(legacyAppsDir, "Obituary.app")
	makeFakeAppBundle(t, legacy, "2.0.0")
	if reason, detail := appBundleBlocker(filepath.Join(legacy, "Contents", "MacOS", "obit"), "2.0.0", "darwin", "amd64"); reason != "" {
		t.Fatalf("writable legacy Obituary.app blocked: %s (%s)", reason, detail)
	}

	t.Run("legacy Obituary.app blocked when FileTomb.app already exists beside it", func(t *testing.T) {
		coexistLegacy := filepath.Join(appsDir, "Obituary.app")
		makeFakeAppBundle(t, coexistLegacy, "2.0.0")
		reason, detail := appBundleBlocker(filepath.Join(coexistLegacy, "Contents", "MacOS", "obit"), "2.0.0", "darwin", "arm64")
		if reason != BlockedBundle || !strings.Contains(detail, "refusing to overwrite existing") {
			t.Fatalf("coexisting legacy reason=%q detail=%q", reason, detail)
		}
	})

	t.Run("symlink bundle rejected", func(t *testing.T) {
		linkParent := t.TempDir()
		linkBundle := filepath.Join(linkParent, "FileTomb.app")
		if err := os.Symlink(bundle, linkBundle); err != nil {
			t.Skipf("symlink unavailable: %v", err)
		}
		if reason, _ := appBundleBlocker(filepath.Join(linkBundle, "Contents", "MacOS", "obit"), "2.1.0", "darwin", "arm64"); reason != BlockedBundle {
			t.Fatalf("symlink bundle reason=%q want %q", reason, BlockedBundle)
		}
	})

	t.Run("read-only parent directory reports BlockedWrite", func(t *testing.T) {
		if testing.Short() {
			t.Skip("changes folder permissions with a child process")
		}
		roParent := filepath.Join(t.TempDir(), "ROApps")
		roBundle := filepath.Join(roParent, "FileTomb.app")
		makeFakeAppBundle(t, roBundle, "2.1.0")
		if runtime.GOOS == "windows" {
			user := os.Getenv("USERDOMAIN") + `\` + os.Getenv("USERNAME")
			if out, err := exec.Command("icacls", roParent, "/deny", user+":(WD,AD)").CombinedOutput(); err != nil {
				t.Skipf("icacls: %v %s", err, out)
			}
			t.Cleanup(func() { exec.Command("icacls", roParent, "/remove:d", user).Run() })
		} else if err := os.Chmod(roParent, 0o555); err != nil {
			t.Fatal(err)
		} else {
			t.Cleanup(func() { os.Chmod(roParent, 0o755) })
		}
		if writable(roParent) == nil {
			t.Skip("this account writes through a deny entry")
		}
		reason, detail := appBundleBlocker(filepath.Join(roBundle, "Contents", "MacOS", "obit"), "2.1.0", "darwin", "arm64")
		if reason != BlockedWrite || detail != roParent {
			t.Fatalf("reason=%q detail=%q want BlockedWrite/%q", reason, detail, roParent)
		}
	})
}

func TestValidateAppBundleRejectsMalformedAndEscapingSymlink(t *testing.T) {
	bundle := filepath.Join(t.TempDir(), "FileTomb.app")
	makeFakeAppBundle(t, bundle, "2.2.0")
	if err := validateAppBundle(bundle); err != nil {
		t.Fatalf("valid bundle rejected: %v", err)
	}
	// Escaping symlink for obitd must be rejected.
	outside := filepath.Join(t.TempDir(), "evil-obitd")
	if err := os.WriteFile(outside, []byte("evil"), 0o700); err != nil {
		t.Fatal(err)
	}
	daemonPath := filepath.Join(bundle, "Contents", "MacOS", "obitd")
	if err := os.Remove(daemonPath); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, daemonPath); err == nil {
		if err := validateAppBundle(bundle); err == nil || !strings.Contains(err.Error(), "escaping") {
			t.Fatalf("expected escaping symlink rejection, got %v", err)
		}
		// Restore valid obitd and verify a nested escaping symlink under Contents/Resources is also rejected.
		if err := os.Remove(daemonPath); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(daemonPath, []byte("obitd-2.2.0"), 0o700); err != nil {
			t.Fatal(err)
		}
		resDir := filepath.Join(bundle, "Contents", "Resources")
		if err := os.MkdirAll(resDir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, filepath.Join(resDir, "escape")); err == nil {
			if err := validateAppBundle(bundle); err == nil || !strings.Contains(err.Error(), "escaping") {
				t.Fatalf("expected nested escaping symlink rejection, got %v", err)
			}
			_ = os.Remove(filepath.Join(resDir, "escape"))
		}
	}
	// Missing obit-gui must be rejected.
	if err := os.Remove(filepath.Join(bundle, "Contents", "MacOS", "obit-gui")); err != nil {
		t.Fatal(err)
	}
	if err := validateAppBundle(bundle); err == nil || !strings.Contains(err.Error(), "obit-gui") {
		t.Fatalf("expected missing obit-gui error, got %v", err)
	}
}

func TestInstallAppBundleMirrorSwapLegacyMigrationTamperAndRollback(t *testing.T) {
	payload := bytes.Repeat([]byte("UDZO-DMG-BYTES-"), 4096)
	sum := sha256.Sum256(payload)
	hexSum := hex.EncodeToString(sum[:])
	asset := "FileTomb-2.2.0-darwin-universal.dmg"
	legacyAsset := "obituary_2.2.0_darwin_universal.dmg"

	newDMGServer := func(assetName string, tamper bool) *httptest.Server {
		sumsBody := fmt.Sprintf("%s  %s\n", hexSum, assetName)
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/v2.2.0/checksums.txt":
				_, _ = w.Write([]byte(sumsBody))
			case "/v2.2.0/" + assetName:
				body := payload
				if tamper {
					body = append([]byte(nil), payload...)
					body[len(body)/2] ^= 0xff
				}
				w.Header().Set("Content-Length", fmt.Sprintf("%d", len(body)))
				_, _ = w.Write(body)
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		}))
	}

	withFakeExtractor := func(t *testing.T, marker string) {
		t.Helper()
		prev := extractAppBundle
		t.Cleanup(func() { extractAppBundle = prev })
		extractAppBundle = func(_ context.Context, _ io.Writer, dmgPath, destAppDir string) error {
			data, err := os.ReadFile(dmgPath)
			if err != nil {
				return fmt.Errorf("read dmg: %w", err)
			}
			if !bytes.Equal(data, payload) {
				return fmt.Errorf("unexpected dmg bytes: len=%d", len(data))
			}
			makeFakeAppBundle(t, destAppDir, marker)
			return nil
		}
	}

	t.Run("mirror fallback atomic swap and cleanup", func(t *testing.T) {
		withFakeExtractor(t, "2.2.0")
		mirror := newDMGServer(asset, false)
		defer mirror.Close()

		home := t.TempDir()
		appsDir := filepath.Join(t.TempDir(), "Applications")
		bundle := filepath.Join(appsDir, "FileTomb.app")
		makeFakeAppBundle(t, bundle, "2.1.0")
		logFile, err := os.CreateTemp(home, "update-*.log")
		if err != nil {
			t.Fatal(err)
		}
		defer logFile.Close()

		var steps []string
		p := plan{version: "2.2.0", channel: "appbundle", dir: filepath.Join(bundle, "Contents", "MacOS"), source: "github"}
		s := session{
			exe:      filepath.Join(bundle, "Contents", "MacOS", "obit-gui"),
			current:  "2.1.0",
			log:      logFile,
			src:      sources{github: closedServerURL(t) + "/v2.2.0/", mirror: mirror.URL + "/v2.2.0/", client: mirror.Client()},
			progress: &tracker{home: home},
			hooks: ApplyHooks{
				Wait: func() error { steps = append(steps, "wait"); return nil },
				Stop: func() error { steps = append(steps, "stop"); return nil },
			},
			run: func(_ context.Context, out io.Writer, argv []string) error {
				steps = append(steps, "verify")
				raw, err := os.ReadFile(argv[0])
				if err != nil {
					return err
				}
				ver := strings.TrimPrefix(string(raw), "obit-")
				fmt.Fprintf(out, "obit version %s\n", ver)
				return nil
			},
		}

		installed, err := p.installAppBundleFor(t.Context(), s, "darwin", "arm64")
		if err != nil || installed != "2.2.0" {
			t.Fatalf("installAppBundleFor=%q err=%v", installed, err)
		}
		if strings.Join(steps, " ") != "wait verify stop verify" {
			t.Fatalf("steps=%q", steps)
		}
		got, err := os.ReadFile(filepath.Join(bundle, "Contents", "MacOS", "obit"))
		if err != nil || string(got) != "obit-2.2.0" {
			t.Fatalf("updated binary=%q err=%v", got, err)
		}
		leftovers, _ := filepath.Glob(filepath.Join(appsDir, ".obituary-update-*"))
		if len(leftovers) != 0 {
			t.Fatalf("leftover staging dirs: %v", leftovers)
		}
	})

	t.Run("legacy Obituary.app migrates to FileTomb.app and supports legacy DMG name", func(t *testing.T) {
		withFakeExtractor(t, "2.2.0")
		srv := newDMGServer(legacyAsset, false)
		defer srv.Close()

		home := t.TempDir()
		appsDir := filepath.Join(t.TempDir(), "Applications")
		legacyBundle := filepath.Join(appsDir, "Obituary.app")
		targetBundle := filepath.Join(appsDir, "FileTomb.app")
		makeFakeAppBundle(t, legacyBundle, "2.1.0")
		logFile, _ := os.CreateTemp(home, "update-*.log")
		defer logFile.Close()

		p := plan{version: "2.2.0", channel: "appbundle", dir: filepath.Join(legacyBundle, "Contents", "MacOS"), source: "github"}
		s := session{
			exe:      filepath.Join(legacyBundle, "Contents", "MacOS", "obit"),
			current:  "2.1.0",
			log:      logFile,
			src:      sources{github: srv.URL + "/v2.2.0/", mirror: srv.URL + "/v2.2.0/", client: srv.Client()},
			progress: &tracker{home: home},
			run: func(_ context.Context, out io.Writer, argv []string) error {
				raw, err := os.ReadFile(argv[0])
				if err != nil {
					return err
				}
				fmt.Fprintf(out, "obit version %s\n", strings.TrimPrefix(string(raw), "obit-"))
				return nil
			},
		}

		installed, err := p.installAppBundleFor(t.Context(), s, "darwin", "amd64")
		if err != nil || installed != "2.2.0" {
			t.Fatalf("legacy migration=%q err=%v", installed, err)
		}
		if _, err := os.Lstat(legacyBundle); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("old Obituary.app still exists: %v", err)
		}
		got, err := os.ReadFile(filepath.Join(targetBundle, "Contents", "MacOS", "obit"))
		if err != nil || string(got) != "obit-2.2.0" {
			t.Fatalf("new FileTomb.app obit=%q err=%v", got, err)
		}
	})

	t.Run("legacy Obituary.app refuses to overwrite existing FileTomb.app before closing GUI or switching finishExe", func(t *testing.T) {
		withFakeExtractor(t, "2.2.0")
		srv := newDMGServer(asset, false)
		defer srv.Close()

		home := t.TempDir()
		appsDir := filepath.Join(t.TempDir(), "Applications")
		legacyBundle := filepath.Join(appsDir, "Obituary.app")
		existingTarget := filepath.Join(appsDir, "FileTomb.app")
		makeFakeAppBundle(t, legacyBundle, "2.1.0")
		makeFakeAppBundle(t, existingTarget, "existing-copy")
		logFile, _ := os.CreateTemp(home, "update-*.log")
		defer logFile.Close()

		waitOrStopCalled := false
		legacyCLI := filepath.Join(legacyBundle, "Contents", "MacOS", "obit")
		p := plan{version: "2.2.0", channel: "appbundle", dir: filepath.Join(legacyBundle, "Contents", "MacOS")}
		s := session{
			exe:      legacyCLI,
			current:  "2.1.0",
			log:      logFile,
			src:      sources{github: srv.URL + "/v2.2.0/", mirror: srv.URL + "/v2.2.0/", client: srv.Client()},
			progress: &tracker{home: home},
			hooks: ApplyHooks{
				Wait: func() error { waitOrStopCalled = true; return nil },
				Stop: func() error { waitOrStopCalled = true; return nil },
			},
			run: func(_ context.Context, out io.Writer, _ []string) error {
				fmt.Fprintln(out, "obit version 2.1.0")
				return nil
			},
		}
		_, err := p.installAppBundleFor(t.Context(), s, "darwin", "arm64")
		if err == nil || !strings.Contains(err.Error(), "refusing to overwrite existing") {
			t.Fatalf("expected overwrite refusal, got %v", err)
		}
		if waitOrStopCalled {
			t.Fatal("Wait or Stop ran before refusing coexisting FileTomb.app")
		}
		if got := p.finishExe(legacyCLI, false); got != legacyCLI {
			t.Fatalf("finishExe on failure = %q, want original %q", got, legacyCLI)
		}
		wantTargetCLI := filepath.Join(existingTarget, "Contents", "MacOS", "obit")
		if got := p.finishExe(legacyCLI, true); got != wantTargetCLI {
			t.Fatalf("finishExe on success = %q, want %q", got, wantTargetCLI)
		}
		got, _ := os.ReadFile(wantTargetCLI)
		if string(got) != "obit-existing-copy" {
			t.Fatalf("existing FileTomb.app was altered: %q", got)
		}
	})

	t.Run("tampered DMG fails SHA-256 and never touches bundle", func(t *testing.T) {
		extracted := false
		prev := extractAppBundle
		t.Cleanup(func() { extractAppBundle = prev })
		extractAppBundle = func(context.Context, io.Writer, string, string) error {
			extracted = true
			return nil
		}
		srv := newDMGServer(asset, true)
		defer srv.Close()

		home := t.TempDir()
		appsDir := filepath.Join(t.TempDir(), "Applications")
		bundle := filepath.Join(appsDir, "FileTomb.app")
		makeFakeAppBundle(t, bundle, "2.1.0")
		logFile, _ := os.CreateTemp(home, "update-*.log")
		defer logFile.Close()

		p := plan{version: "2.2.0", channel: "appbundle", dir: filepath.Join(bundle, "Contents", "MacOS")}
		s := session{
			exe:      filepath.Join(bundle, "Contents", "MacOS", "obit"),
			current:  "2.1.0",
			log:      logFile,
			src:      sources{github: srv.URL + "/v2.2.0/", mirror: srv.URL + "/v2.2.0/", client: srv.Client()},
			progress: &tracker{home: home},
		}
		_, err := p.installAppBundleFor(t.Context(), s, "darwin", "arm64")
		if err == nil || !strings.Contains(err.Error(), "SHA-256 mismatch") {
			t.Fatalf("expected SHA-256 mismatch, got %v", err)
		}
		if extracted {
			t.Fatal("tampered DMG reached extraction")
		}
		got, _ := os.ReadFile(filepath.Join(bundle, "Contents", "MacOS", "obit"))
		if string(got) != "obit-2.1.0" {
			t.Fatalf("original bundle altered: %q", got)
		}
	})

	t.Run("mid-swap rename failure rolls back to original bundle", func(t *testing.T) {
		withFakeExtractor(t, "2.2.0")
		srv := newDMGServer(asset, false)
		defer srv.Close()

		prevRename := rename
		t.Cleanup(func() { rename = prevRename })
		calls := 0
		rename = func(oldpath, newpath string) error {
			calls++
			if calls == 2 {
				return errors.New("simulated rename failure")
			}
			return os.Rename(oldpath, newpath)
		}

		home := t.TempDir()
		appsDir := filepath.Join(t.TempDir(), "Applications")
		bundle := filepath.Join(appsDir, "FileTomb.app")
		makeFakeAppBundle(t, bundle, "2.1.0")
		logFile, _ := os.CreateTemp(home, "update-*.log")
		defer logFile.Close()

		p := plan{version: "2.2.0", channel: "appbundle", dir: filepath.Join(bundle, "Contents", "MacOS")}
		s := session{
			exe:      filepath.Join(bundle, "Contents", "MacOS", "obit"),
			current:  "2.1.0",
			log:      logFile,
			src:      sources{github: srv.URL + "/v2.2.0/", mirror: srv.URL + "/v2.2.0/", client: srv.Client()},
			progress: &tracker{home: home},
			run: func(_ context.Context, out io.Writer, _ []string) error {
				fmt.Fprintln(out, "obit version 2.1.0")
				return nil
			},
		}
		_, err := p.installAppBundleFor(t.Context(), s, "darwin", "arm64")
		if err == nil || !strings.Contains(err.Error(), "previous version was put back") {
			t.Fatalf("expected rollback error, got %v", err)
		}
		got, err := os.ReadFile(filepath.Join(bundle, "Contents", "MacOS", "obit"))
		if err != nil || string(got) != "obit-2.1.0" {
			t.Fatalf("rollback failed to restore original bundle: %q %v", got, err)
		}
	})

	t.Run("post-swap verification failure rolls back to original bundle", func(t *testing.T) {
		withFakeExtractor(t, "2.2.0")
		srv := newDMGServer(asset, false)
		defer srv.Close()

		home := t.TempDir()
		appsDir := filepath.Join(t.TempDir(), "Applications")
		bundle := filepath.Join(appsDir, "FileTomb.app")
		makeFakeAppBundle(t, bundle, "2.1.0")
		logFile, _ := os.CreateTemp(home, "update-*.log")
		defer logFile.Close()

		verifyCalls := 0
		p := plan{version: "2.2.0", channel: "appbundle", dir: filepath.Join(bundle, "Contents", "MacOS")}
		s := session{
			exe:      filepath.Join(bundle, "Contents", "MacOS", "obit"),
			current:  "2.1.0",
			log:      logFile,
			src:      sources{github: srv.URL + "/v2.2.0/", mirror: srv.URL + "/v2.2.0/", client: srv.Client()},
			progress: &tracker{home: home},
			run: func(_ context.Context, out io.Writer, _ []string) error {
				verifyCalls++
				if verifyCalls == 1 {
					fmt.Fprintln(out, "obit version 2.1.0")
					return nil
				}
				return errors.New("corrupt new binary")
			},
		}
		_, err := p.installAppBundleFor(t.Context(), s, "darwin", "arm64")
		if err == nil || !strings.Contains(err.Error(), "previous version was put back") {
			t.Fatalf("expected verification rollback error, got %v", err)
		}
		got, err := os.ReadFile(filepath.Join(bundle, "Contents", "MacOS", "obit"))
		if err != nil || string(got) != "obit-2.1.0" {
			t.Fatalf("post-verify rollback failed to restore original bundle: %q %v", got, err)
		}
		leftovers, _ := filepath.Glob(filepath.Join(appsDir, ".obituary-update-*"))
		if len(leftovers) != 0 {
			t.Fatalf("leftover staging dirs after clean rollback: %v", leftovers)
		}
	})
}
