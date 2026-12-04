package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/woodfishhhh/obituary/internal/buildinfo"
)

const installerLimit = 256 << 20

var installerAssetPattern = regexp.MustCompile(`^FileTomb-Setup-[0-9]+\.[0-9]+\.[0-9]+-windows-amd64\.exe$`)

func installerAssetName(ver, goos, goarch string) (string, bool) {
	if goos != "windows" || goarch != "amd64" {
		return "", false
	}
	clean := strings.TrimPrefix(ver, "v")
	if !stable(clean) {
		return "", false
	}
	name := "FileTomb-Setup-" + clean + "-windows-amd64.exe"
	if !installerAssetPattern.MatchString(name) {
		return "", false
	}
	return name, true
}

func (p plan) installerArgs(installerPath string) []string {
	args := []string{
		installerPath,
		"/VERYSILENT",
		"/SUPPRESSMSGBOXES",
		"/NORESTART",
		"/NOCLOSEAPPLICATIONS",
	}
	if p.dir != "" {
		args = append(args, "/DIR="+p.dir)
	}
	return args
}

func hasDefaultHTTPSPort(u *url.URL) bool {
	port := u.Port()
	return port == "" || port == "443"
}

func validateInstallerURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("invalid update URL: %w", err)
	}
	if u.User != nil || strings.Contains(u.Path, "..") {
		return fmt.Errorf("refusing untrusted update URL %s", u.Redacted())
	}
	if loopbackHTTP(raw) {
		return nil
	}
	if u.Scheme != "https" || !hasDefaultHTTPSPort(u) {
		return fmt.Errorf("refusing untrusted update URL %s", u.Redacted())
	}
	switch strings.ToLower(u.Hostname()) {
	case "github.com":
		if strings.HasPrefix(u.Path, "/woodfishhhh/obituary/releases/download/") {
			return nil
		}
	case "cn.obituary.woodfish.site":
		if strings.HasPrefix(u.Path, "/download/") {
			return nil
		}
	}
	return fmt.Errorf("refusing untrusted update URL %s", u.Redacted())
}

func allowedInstallerRedirectHost(host string) bool {
	switch strings.ToLower(host) {
	case "github.com", "cn.obituary.woodfish.site", "objects.githubusercontent.com", "release-assets.githubusercontent.com":
		return true
	}
	return false
}

func installerRedirectCheck(allowLoopback bool) func(*http.Request, []*http.Request) error {
	return func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return errors.New("too many redirects")
		}
		if req.URL.User != nil {
			return fmt.Errorf("refusing redirect with credentials to %s", req.URL.Redacted())
		}
		if allowLoopback && loopbackHTTP(req.URL.String()) {
			return nil
		}
		if req.URL.Scheme != "https" || !hasDefaultHTTPSPort(req.URL) || !allowedInstallerRedirectHost(req.URL.Hostname()) {
			return fmt.Errorf("refusing redirect to %s", req.URL.Redacted())
		}
		return nil
	}
}

func (s sources) installerHTTPGet(ctx context.Context, endpoint string) (*http.Response, error) {
	if err := validateInstallerURL(endpoint); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Obituary/"+buildinfo.Version)
	client := s.client
	if client == nil {
		client = &http.Client{}
	}
	c := *client
	c.Jar = nil
	c.CheckRedirect = installerRedirectCheck(loopbackHTTP(endpoint))
	resp, err := c.Do(req)
	if err != nil {
		return nil, noAnswer{fmt.Errorf("download %s: %w", endpoint, err)}
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("download %s: HTTP %d", endpoint, resp.StatusCode)
	}
	ct := resp.Header.Get("Content-Type")
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(ct)), "text/html") {
		resp.Body.Close()
		return nil, fmt.Errorf("download %s: unexpected Content-Type %q (HTTP %d)", endpoint, ct, resp.StatusCode)
	}
	return resp, nil
}

func (s sources) installerGetChecksums(ctx context.Context, dir string) ([]byte, error) {
	resp, err := s.installerHTTPGet(ctx, dir+"checksums.txt")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.ContentLength > checksumsLimit {
		return nil, fmt.Errorf("checksums.txt is larger than %d bytes", checksumsLimit)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, checksumsLimit+1))
	if err != nil {
		return nil, fmt.Errorf("download %schecksums.txt: %w", dir, err)
	}
	if len(data) == 0 || int64(len(data)) > checksumsLimit {
		return nil, fmt.Errorf("unexpected checksums.txt size (%d bytes)", len(data))
	}
	return data, nil
}

func (s sources) checksumsFor(ctx context.Context, log io.Writer, source string) ([]byte, string, error) {
	primary, fallback := s.github, s.mirror
	if fallback == primary {
		fallback = ""
	}
	if source == "mirror" && s.mirror != "" && s.mirror != s.github {
		primary, fallback = s.mirror, s.github
	}
	if err := validateInstallerURL(primary + "checksums.txt"); err != nil {
		return nil, "", err
	}
	if fallback != "" {
		if err := validateInstallerURL(fallback + "checksums.txt"); err != nil {
			return nil, "", err
		}
	}
	firstCtx := ctx
	var cancel context.CancelFunc
	if fallback != "" {
		firstCtx, cancel = context.WithTimeout(ctx, githubAnswerTimeout)
		defer cancel()
	}
	data, err := s.installerGetChecksums(firstCtx, primary)
	var silent noAnswer
	if err == nil || fallback == "" || !errors.As(err, &silent) || ctx.Err() != nil {
		return data, primary, err
	}
	fmt.Fprintf(log, "Primary source did not answer (%v); downloading from fallback instead.\n", err)
	data, err = s.installerGetChecksums(ctx, fallback)
	return data, fallback, err
}

func createSafeInstallerDir(home string) (string, func(), error) {
	if err := rejectReparseDir(home); err != nil {
		return "", nil, err
	}
	dir, err := os.MkdirTemp(home, "update-installer-*")
	if err != nil {
		return "", nil, err
	}
	if err := rejectReparseDir(dir); err != nil {
		_ = os.Remove(dir)
		return "", nil, err
	}
	cleanup := func() {
		entries, err := os.ReadDir(dir)
		if err == nil {
			for _, entry := range entries {
				_ = os.Remove(filepath.Join(dir, entry.Name()))
			}
		}
		_ = os.Remove(dir)
	}
	return dir, cleanup, nil
}

func copyCountingToFile(dst io.Writer, src io.Reader, size, limit int64, progress func(done, total int64)) error {
	if size > limit {
		return fmt.Errorf("the file is larger than %d bytes", limit)
	}
	buf := make([]byte, 64<<10)
	var written int64
	for {
		n, readErr := src.Read(buf)
		if n > 0 {
			written += int64(n)
			if written > limit {
				return fmt.Errorf("the file is larger than %d bytes", limit)
			}
			if _, writeErr := dst.Write(buf[:n]); writeErr != nil {
				return writeErr
			}
			if progress != nil {
				progress(written, size)
			}
		}
		if errors.Is(readErr, io.EOF) {
			return nil
		}
		if readErr != nil {
			return readErr
		}
	}
}

func verifyOpenFileSHA256(f *os.File, want, name string) error {
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	if hex.EncodeToString(h.Sum(nil)) != want {
		return fmt.Errorf("SHA-256 mismatch for %s; refusing to install", name)
	}
	return nil
}

func verifyStagedInstaller(stageDir, installerPath, want, asset string) error {
	if err := rejectReparseDir(stageDir); err != nil {
		return err
	}
	if err := rejectReparseFile(installerPath); err != nil {
		return err
	}
	root, err := os.OpenRoot(stageDir)
	if err != nil {
		return err
	}
	defer root.Close()
	f, err := root.Open(asset)
	if err != nil {
		return err
	}
	defer f.Close()
	return verifyOpenFileSHA256(f, want, asset)
}

func downloadAndVerifyInstaller(ctx context.Context, s session, dir, asset, stageDir, want string) (string, error) {
	if !installerAssetPattern.MatchString(asset) {
		return "", fmt.Errorf("refusing unexpected installer filename %q", asset)
	}
	resp, err := s.src.installerHTTPGet(ctx, dir+asset)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	root, err := os.OpenRoot(stageDir)
	if err != nil {
		return "", err
	}
	defer root.Close()
	f, err := root.OpenFile(asset, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o700)
	if err != nil {
		return "", err
	}
	destPath := filepath.Join(stageDir, asset)
	removeOnError := true
	defer func() {
		if removeOnError {
			_ = os.Remove(destPath)
		}
	}()
	if err := copyCountingToFile(f, resp.Body, resp.ContentLength, installerLimit, s.progress.bytes); err != nil {
		_ = f.Close()
		return "", fmt.Errorf("download %s: %w", asset, err)
	}
	s.progress.phase(PhaseVerifying)
	if err := verifyOpenFileSHA256(f, want, asset); err != nil {
		_ = f.Close()
		return "", err
	}
	if err := f.Close(); err != nil {
		return "", err
	}
	removeOnError = false
	return destPath, nil
}

func (p plan) fetchInstaller(ctx context.Context, s session, asset, stageDir string) (string, string, error) {
	s.progress.phase(PhaseDownloading)
	sums, dir, err := s.src.checksumsFor(ctx, s.log, p.source)
	if err != nil {
		return "", "", err
	}
	want, err := checksumFor(sums, asset)
	if err != nil {
		return "", "", err
	}
	path, err := downloadAndVerifyInstaller(ctx, s, dir, asset, stageDir, want)
	if err != nil {
		return "", "", err
	}
	fmt.Fprintf(s.log, "SHA-256 verified: %s\n", asset)
	return path, want, nil
}

func (p plan) installInstaller(ctx context.Context, s session) (string, error) {
	return p.installInstallerFor(ctx, s, runtime.GOOS, runtime.GOARCH)
}

func (p plan) installInstallerFor(ctx context.Context, s session, goos, goarch string) (string, error) {
	asset, ok := installerAssetName(p.version, goos, goarch)
	if !ok {
		return "", fmt.Errorf("no Windows installer for %s/%s (%s)", goos, goarch, p.version)
	}
	ctx, cancel := context.WithTimeout(ctx, installTimeout)
	defer cancel()
	stageDir, cleanup, err := createSafeInstallerDir(filepath.Dir(s.log.Name()))
	if err != nil {
		return "", err
	}
	defer cleanup()
	installerPath, want, err := p.fetchInstaller(ctx, s, asset, stageDir)
	if err != nil {
		return "", err
	}
	s.progress.phase(PhaseReady)
	if err := s.wait(); err != nil {
		return "", err
	}
	if err := p.verifyBeforeInstall(ctx, s.exe, s.current, s.log, s.run); err != nil {
		return "", err
	}
	if err := s.stop(); err != nil {
		return "", err
	}
	if err := verifyStagedInstaller(stageDir, installerPath, want, asset); err != nil {
		return "", err
	}
	s.progress.phase(PhaseInstalling)
	fmt.Fprintf(s.log, "Updating %s from %s to %s\n", p.channel, s.current, p.version)
	if err := s.run(ctx, s.log, p.installerArgs(installerPath)); err != nil {
		return "", fmt.Errorf("run %s update: %w", p.channel, err)
	}
	return p.verify(ctx, s.exe, s.current, s.log, s.run)
}
