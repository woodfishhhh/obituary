package update

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func TestInstallerAssetName(t *testing.T) {
	for _, tc := range []struct {
		ver, goos, goarch string
		want              string
		ok                bool
	}{
		{"2.2.0", "windows", "amd64", "FileTomb-Setup-2.2.0-windows-amd64.exe", true},
		{"v2.2.0", "windows", "amd64", "FileTomb-Setup-2.2.0-windows-amd64.exe", true},
		{"2.2.0-rc.1", "windows", "amd64", "", false},
		{"2.2.0+meta", "windows", "amd64", "", false},
		{"../2.2.0", "windows", "amd64", "", false},
		{"2.2.0", "windows", "arm64", "", false},
		{"2.2.0", "linux", "amd64", "", false},
	} {
		got, ok := installerAssetName(tc.ver, tc.goos, tc.goarch)
		if got != tc.want || ok != tc.ok {
			t.Fatalf("installerAssetName(%q, %q, %q) = (%q, %v), want (%q, %v)", tc.ver, tc.goos, tc.goarch, got, ok, tc.want, tc.ok)
		}
	}
}

func TestInstallerURLValidationAndRedirects(t *testing.T) {
	allowed := []string{
		"https://github.com/woodfishhhh/obituary/releases/download/v2.2.0/FileTomb-Setup-2.2.0-windows-amd64.exe",
		"https://github.com:443/woodfishhhh/obituary/releases/download/v2.2.0/checksums.txt",
		"https://cn.obituary.woodfish.site/download/v2.2.0/checksums.txt",
		"http://127.0.0.1:8080/v2.2.0/FileTomb-Setup-2.2.0-windows-amd64.exe",
	}
	for _, u := range allowed {
		if err := validateInstallerURL(u); err != nil {
			t.Fatalf("expected %q to be allowed: %v", u, err)
		}
	}
	rejected := []string{
		"http://github.com/woodfishhhh/obituary/releases/download/v2.2.0/FileTomb-Setup-2.2.0-windows-amd64.exe",
		"https://github.com:8443/woodfishhhh/obituary/releases/download/v2.2.0/checksums.txt",
		"https://cn.obituary.woodfish.site:8443/download/v2.2.0/checksums.txt",
		"https://evil.example.com/FileTomb-Setup-2.2.0-windows-amd64.exe",
		"https://github.com/someone/else/releases/download/v2.2.0/FileTomb-Setup-2.2.0-windows-amd64.exe",
		"https://user:pass@github.com/woodfishhhh/obituary/releases/download/v2.2.0/checksums.txt",
		"https://github.com/woodfishhhh/obituary/releases/download/v2.2.0/../../secret",
		"http://169.254.169.254/latest/meta-data/",
		"file:///C:/Windows/System32/calc.exe",
	}
	for _, u := range rejected {
		if err := validateInstallerURL(u); err == nil {
			t.Fatalf("expected %q to be rejected", u)
		}
	}

	checkHTTPS := installerRedirectCheck(false)
	via := []*http.Request{{}}
	for _, hop := range []string{
		"https://objects.githubusercontent.com/github-production-release-asset/foo",
		"https://release-assets.githubusercontent.com/bar",
		"https://cn.obituary.woodfish.site/download/v2.2.0/x",
	} {
		req, _ := http.NewRequest(http.MethodGet, hop, nil)
		if err := checkHTTPS(req, via); err != nil {
			t.Fatalf("redirect to %q rejected: %v", hop, err)
		}
	}
	for _, badHop := range []string{
		"http://127.0.0.1:8080/ssrf",
		"https://evil.example.com/payload.exe",
		"https://foo.githubusercontent.com/arbitrary",
		"https://objects.githubusercontent.com:8443/custom-port",
		"http://objects.githubusercontent.com/downgrade",
		"https://user@objects.githubusercontent.com/creds",
	} {
		req, _ := http.NewRequest(http.MethodGet, badHop, nil)
		if err := checkHTTPS(req, via); err == nil {
			t.Fatalf("redirect to %q was not blocked", badHop)
		}
	}
}

func TestInstallerChecksumsRejectsUntrustedRedirectsHTMLAndEmptyMirror(t *testing.T) {
	for _, tc := range []struct {
		name     string
		location string
		wantErr  string
	}{
		{"untrusted domain", "https://evil.example.com/checksums.txt", "refusing redirect"},
		{"wildcard githubusercontent", "https://untrusted.githubusercontent.com/checksums.txt", "refusing redirect"},
		{"credentialed redirect", "https://user@objects.githubusercontent.com/checksums.txt", "refusing redirect with credentials"},
		{"non-443 port", "https://objects.githubusercontent.com:8443/checksums.txt", "refusing redirect"},
		{"cross-protocol downgrade", "http://objects.githubusercontent.com/checksums.txt", "refusing redirect"},
	} {
		t.Run("redirect "+tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				http.Redirect(w, r, tc.location, http.StatusFound)
			}))
			defer srv.Close()

			// Exercise allowLoopback=false redirect rejection on a real HTTP redirect response:
			// a loopback server redirecting to a non-loopback target is checked by the HTTPS allowlist.
			src := sources{github: srv.URL + "/v2.2.0/", client: srv.Client()}
			var logBuf bytes.Buffer
			_, _, err := src.checksumsFor(t.Context(), &logBuf, "github")
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("err=%v want substring %q", err, tc.wantErr)
			}
		})
	}

	t.Run("checksums HTML response includes Content-Type", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte("<html>captive portal</html>"))
		}))
		defer srv.Close()

		src := sources{github: srv.URL + "/v2.2.0/", client: srv.Client()}
		var logBuf bytes.Buffer
		_, _, err := src.checksumsFor(t.Context(), &logBuf, "github")
		if err == nil || !strings.Contains(err.Error(), "text/html; charset=utf-8") {
			t.Fatalf("err=%v", err)
		}
	})

	t.Run("empty mirror never falls back to relative checksums.txt", func(t *testing.T) {
		src := sources{github: closedServerURL(t) + "/v2.2.0/", mirror: ""}
		var logBuf bytes.Buffer
		_, _, err := src.checksumsFor(t.Context(), &logBuf, "github")
		if err == nil || strings.Contains(logBuf.String(), "fallback") {
			t.Fatalf("err=%v log=%q", err, logBuf.String())
		}
	})
}

func TestInstallerMirrorFallbackChecksumAndProgress(t *testing.T) {
	payload := bytes.Repeat([]byte("MZ-installer-bytes-"), 8192)
	sum := sha256.Sum256(payload)
	hexSum := hex.EncodeToString(sum[:])
	asset := "FileTomb-Setup-2.2.0-windows-amd64.exe"
	sumsBody := fmt.Sprintf("%s  %s\n", hexSum, asset)

	newTestServer := func(tamper bool, missingSum bool, notFound bool) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if notFound {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			switch r.URL.Path {
			case "/v2.2.0/checksums.txt":
				if missingSum {
					fmt.Fprintln(w, strings.Repeat("0", 64)+"  other.exe")
					return
				}
				w.Header().Set("Content-Length", fmt.Sprintf("%d", len(sumsBody)))
				_, _ = w.Write([]byte(sumsBody))
			case "/v2.2.0/" + asset:
				body := payload
				if tamper {
					body = append([]byte(nil), payload...)
					body[len(body)/2] ^= 0xff
				}
				w.Header().Set("Content-Length", fmt.Sprintf("%d", len(body)))
				mid := len(body) / 2
				_, _ = w.Write(body[:mid])
				if f, ok := w.(http.Flusher); ok {
					f.Flush()
				}
				_, _ = w.Write(body[mid:])
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		}))
	}

	t.Run("github unreachable falls back to mirror and reports byte progress", func(t *testing.T) {
		mirror := newTestServer(false, false, false)
		defer mirror.Close()

		home := t.TempDir()
		installDir := filepath.Join(t.TempDir(), "FileTomb")
		if err := os.MkdirAll(installDir, 0o700); err != nil {
			t.Fatal(err)
		}
		exe := filepath.Join(installDir, "obit.exe")
		logFile, err := os.CreateTemp(home, "update-*.log")
		if err != nil {
			t.Fatal(err)
		}
		defer logFile.Close()

		var steps []string
		var ranArgv []string
		var ranInstall bool

		p := plan{version: "2.2.0", channel: "installer", dir: installDir, source: "github"}
		tr := &tracker{home: home}
		s := session{
			exe:      exe,
			current:  "2.1.0",
			log:      logFile,
			src:      sources{github: closedServerURL(t) + "/v2.2.0/", mirror: mirror.URL + "/v2.2.0/", client: mirror.Client()},
			progress: tr,
			hooks: ApplyHooks{
				Wait: func() error {
					steps = append(steps, "wait")
					prog, err := ReadProgress(home)
					if err != nil || prog.Phase != PhaseReady {
						t.Errorf("progress at wait=%+v err=%v", prog, err)
					}
					return nil
				},
				Stop: func() error {
					steps = append(steps, "stop")
					return nil
				},
			},
			run: func(_ context.Context, out io.Writer, argv []string) error {
				if len(argv) == 2 && argv[1] == "--version" {
					steps = append(steps, "verify")
					if ranInstall {
						fmt.Fprintln(out, "obit version 2.2.0")
					} else {
						fmt.Fprintln(out, "obit version 2.1.0")
					}
					return nil
				}
				steps = append(steps, "install")
				ranInstall = true
				ranArgv = append([]string(nil), argv...)
				data, err := os.ReadFile(argv[0])
				if err != nil || !bytes.Equal(data, payload) {
					t.Fatalf("staged installer bytes mismatch or unreadable: err=%v len=%d", err, len(data))
				}
				return nil
			},
		}

		installed, err := p.installInstallerFor(t.Context(), s, "windows", "amd64")
		if err != nil || installed != "2.2.0" {
			t.Fatalf("installInstallerFor=%q err=%v", installed, err)
		}
		if strings.Join(steps, " ") != "wait verify stop install verify" {
			t.Fatalf("steps=%q", steps)
		}
		wantFlags := []string{
			"/VERYSILENT",
			"/SUPPRESSMSGBOXES",
			"/NORESTART",
			"/NOCLOSEAPPLICATIONS",
			"/DIR=" + installDir,
		}
		if len(ranArgv) == 0 || filepath.Base(ranArgv[0]) != asset || !reflect.DeepEqual(ranArgv[1:], wantFlags) {
			t.Fatalf("ranArgv=%q want base %q + %q", ranArgv, asset, wantFlags)
		}
		leftovers, _ := filepath.Glob(filepath.Join(home, "update-installer-*"))
		if len(leftovers) != 0 {
			t.Fatalf("leftover installer dirs: %v", leftovers)
		}

		var sawDownloading bool
		var lastDone, lastTotal int64
		err = copyCountingToFile(io.Discard, bytes.NewReader(payload), int64(len(payload)), installerLimit, func(done, total int64) {
			sawDownloading = true
			lastDone, lastTotal = done, total
		})
		if err != nil || !sawDownloading || lastDone != int64(len(payload)) || lastTotal != int64(len(payload)) {
			t.Fatalf("progress err=%v saw=%v done=%d total=%d", err, sawDownloading, lastDone, lastTotal)
		}
	})

	t.Run("tampered installer fails SHA-256, deletes temp file, and never executes", func(t *testing.T) {
		srv := newTestServer(true, false, false)
		defer srv.Close()

		home := t.TempDir()
		installDir := filepath.Join(t.TempDir(), "FileTomb")
		if err := os.MkdirAll(installDir, 0o700); err != nil {
			t.Fatal(err)
		}
		logFile, err := os.CreateTemp(home, "update-*.log")
		if err != nil {
			t.Fatal(err)
		}
		defer logFile.Close()

		executed := false
		p := plan{version: "2.2.0", channel: "installer", dir: installDir, source: "github"}
		s := session{
			exe:      filepath.Join(installDir, "obit.exe"),
			current:  "2.1.0",
			log:      logFile,
			src:      sources{github: srv.URL + "/v2.2.0/", mirror: srv.URL + "/v2.2.0/", client: srv.Client()},
			progress: &tracker{home: home},
			hooks: ApplyHooks{
				Wait: func() error { executed = true; return nil },
				Stop: func() error { executed = true; return nil },
			},
			run: func(context.Context, io.Writer, []string) error {
				executed = true
				return nil
			},
		}

		_, err = p.installInstallerFor(t.Context(), s, "windows", "amd64")
		if err == nil || !strings.Contains(err.Error(), "SHA-256 mismatch") {
			t.Fatalf("expected SHA-256 mismatch error, got %v", err)
		}
		if executed {
			t.Fatal("tampered installer reached wait/stop/run")
		}
		leftovers, _ := filepath.Glob(filepath.Join(home, "update-installer-*"))
		if len(leftovers) != 0 {
			t.Fatalf("tampered temp installer was not cleaned up: %v", leftovers)
		}
	})

	t.Run("TOCTOU replacement during Wait is caught before execution", func(t *testing.T) {
		srv := newTestServer(false, false, false)
		defer srv.Close()

		home := t.TempDir()
		installDir := filepath.Join(t.TempDir(), "FileTomb")
		if err := os.MkdirAll(installDir, 0o700); err != nil {
			t.Fatal(err)
		}
		logFile, err := os.CreateTemp(home, "update-*.log")
		if err != nil {
			t.Fatal(err)
		}
		defer logFile.Close()

		executedInstaller := false
		p := plan{version: "2.2.0", channel: "installer", dir: installDir, source: "github"}
		s := session{
			exe:      filepath.Join(installDir, "obit.exe"),
			current:  "2.1.0",
			log:      logFile,
			src:      sources{github: srv.URL + "/v2.2.0/", mirror: srv.URL + "/v2.2.0/", client: srv.Client()},
			progress: &tracker{home: home},
			hooks: ApplyHooks{
				Wait: func() error {
					matches, _ := filepath.Glob(filepath.Join(home, "update-installer-*", asset))
					if len(matches) != 1 {
						return fmt.Errorf("expected 1 staged installer, got %v", matches)
					}
					return os.WriteFile(matches[0], []byte("tampered during wait"), 0o700)
				},
			},
			run: func(_ context.Context, out io.Writer, argv []string) error {
				if len(argv) == 2 && argv[1] == "--version" {
					fmt.Fprintln(out, "obit version 2.1.0")
					return nil
				}
				executedInstaller = true
				return nil
			},
		}

		_, err = p.installInstallerFor(t.Context(), s, "windows", "amd64")
		if err == nil || !strings.Contains(err.Error(), "SHA-256 mismatch") {
			t.Fatalf("expected TOCTOU SHA-256 mismatch, got %v", err)
		}
		if executedInstaller {
			t.Fatal("TOCTOU-tampered installer was executed")
		}
	})

	t.Run("github 404 is not retried on mirror", func(t *testing.T) {
		github404 := newTestServer(false, false, true)
		defer github404.Close()
		mirrorHits := 0
		mirror := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			mirrorHits++
			w.WriteHeader(http.StatusOK)
		}))
		defer mirror.Close()

		home := t.TempDir()
		logFile, _ := os.CreateTemp(home, "update-*.log")
		defer logFile.Close()
		p := plan{version: "2.2.0", channel: "installer", dir: t.TempDir(), source: "github"}
		s := session{
			log:      logFile,
			src:      sources{github: github404.URL + "/v2.2.0/", mirror: mirror.URL + "/v2.2.0/", client: github404.Client()},
			progress: &tracker{home: home},
		}
		if _, err := p.installInstallerFor(t.Context(), s, "windows", "amd64"); err == nil || !strings.Contains(err.Error(), "HTTP 404") {
			t.Fatalf("got err=%v", err)
		}
		if mirrorHits != 0 {
			t.Fatalf("mirror was hit %d times on GitHub 404", mirrorHits)
		}
	})

	t.Run("applyFrom end-to-end for inno-setup receipt", func(t *testing.T) {
		if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
			t.Skip("applyFrom installer channel requires windows/amd64")
		}
		srv := newTestServer(false, false, false)
		defer srv.Close()

		home := t.TempDir()
		installDir := filepath.Join(t.TempDir(), "FileTomb")
		if err := os.MkdirAll(installDir, 0o700); err != nil {
			t.Fatal(err)
		}
		exe := filepath.Join(installDir, "obit.exe")
		if err := os.WriteFile(filepath.Join(installDir, ".obituary-install.json"), []byte(`{"owner":"obituary-install-v1","installer":"inno-setup","source":"mirror"}`), 0o600); err != nil {
			t.Fatal(err)
		}

		var ranInstall bool
		var steps []string
		run := func(_ context.Context, out io.Writer, argv []string) error {
			if len(argv) == 2 && argv[1] == "--version" {
				steps = append(steps, "verify")
				if ranInstall {
					fmt.Fprintln(out, "obit version 2.2.0")
				} else {
					fmt.Fprintln(out, "obit version 2.1.0")
				}
				return nil
			}
			steps = append(steps, "install")
			ranInstall = true
			return nil
		}
		hooks := ApplyHooks{
			Ready:    func(ApplyResult) error { steps = append(steps, "ack"); return nil },
			Wait:     func() error { steps = append(steps, "wait"); return nil },
			Stop:     func() error { steps = append(steps, "stop"); return nil },
			Restart:  func(string) error { steps = append(steps, "restart"); return nil },
			Relaunch: func(string) error { steps = append(steps, "relaunch"); return nil },
		}
		src := sources{github: closedServerURL(t) + "/v2.2.0/", mirror: srv.URL + "/v2.2.0/", client: srv.Client()}
		res, err := applyFrom(t.Context(), home, exe, "2.1.0", "2.2.0", hooks, run, func(string) sources { return src })
		if err != nil || !res.Success || res.Version != "2.2.0" {
			t.Fatalf("res=%+v err=%v", res, err)
		}
		if strings.Join(steps, " ") != "ack wait verify stop install verify restart relaunch" {
			t.Fatalf("steps=%q", steps)
		}
	})
}

func TestInstallerRejectsSymlinkHome(t *testing.T) {
	realDir := t.TempDir()
	linkParent := t.TempDir()
	linkDir := filepath.Join(linkParent, "linked-home")
	if err := os.Symlink(realDir, linkDir); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if _, _, err := createSafeInstallerDir(linkDir); err == nil {
		t.Fatal("expected symlink home directory to be rejected")
	}
}
