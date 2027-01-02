package update

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

var (
	macDMGPattern       = regexp.MustCompile(`^FileTomb-[0-9]+\.[0-9]+\.[0-9]+-darwin-universal\.dmg$`)
	legacyMacDMGPattern = regexp.MustCompile(`^obituary_[0-9]+\.[0-9]+\.[0-9]+_darwin_universal\.dmg$`)
)

// extractAppBundle mounts dmgPath and copies its .app bundle to destAppDir.
// Tests replace it to verify the full download/verify/swap/rollback flow on any OS.
var extractAppBundle = extractMacDMG

func macDMGAssetNames(ver, goos, goarch string) ([]string, bool) {
	if goos != "darwin" || (goarch != "amd64" && goarch != "arm64") {
		return nil, false
	}
	clean := strings.TrimPrefix(ver, "v")
	if !stable(clean) {
		return nil, false
	}
	primary := "FileTomb-" + clean + "-darwin-universal.dmg"
	legacy := "obituary_" + clean + "_darwin_universal.dmg"
	if !macDMGPattern.MatchString(primary) || !legacyMacDMGPattern.MatchString(legacy) {
		return nil, false
	}
	return []string{primary, legacy}, true
}

func isValidMacDMGName(name string) bool {
	return macDMGPattern.MatchString(name) || legacyMacDMGPattern.MatchString(name)
}

// appBundleRoot returns the outermost FileTomb.app or legacy Obituary.app root
// containing exe, or false if exe is not inside a recognized FileTomb bundle.
func appBundleRoot(exe string) (string, bool) {
	slashed := filepath.ToSlash(exe)
	lower := strings.ToLower(slashed)
	idx := strings.Index(lower, ".app/contents/")
	if idx < 0 {
		return "", false
	}
	bundle := slashed[:idx+4]
	base := filepath.Base(bundle)
	if !strings.EqualFold(base, "FileTomb.app") && !strings.EqualFold(base, "Obituary.app") {
		return "", false
	}
	return filepath.FromSlash(bundle), true
}

func appBundleTarget(currentBundle string) string {
	return filepath.Join(filepath.Dir(currentBundle), "FileTomb.app")
}

func appBundleCLI(bundle string) string {
	return filepath.Join(bundle, "Contents", "MacOS", "obit")
}

// AppBundleEphemeralLocation reports whether exe is running from a macOS .app
// bundle inside a mounted volume (/Volumes/...) or Gatekeeper App Translocation
// path (.../AppTranslocation/...), returning the reason code and bundle path.
func AppBundleEphemeralLocation(exe string) (reason, bundle string) {
	bundle, ok := appBundleRoot(exe)
	if !ok {
		return "", ""
	}
	slashed := strings.ToLower(filepath.ToSlash(filepath.Clean(bundle)))
	if strings.Contains(slashed, "/apptranslocation/") {
		return "translocation", bundle
	}
	if strings.HasPrefix(slashed, "/volumes/") {
		return "readonly_volume", bundle
	}
	return "", ""
}

// AppBundleCLISymlinkCommand returns a single copyable shell command that
// symlinks the app bundle's obit CLI into ~/.local/bin/obit without editing
// shell startup files. Ephemeral DMG or translocated bundles fall back to the
// standard /Applications/FileTomb.app path.
func AppBundleCLISymlinkCommand(exe string) string {
	bundle, ok := appBundleRoot(exe)
	if !ok {
		return ""
	}
	if reason, _ := AppBundleEphemeralLocation(exe); reason != "" {
		bundle = "/Applications/FileTomb.app"
	}
	cli := filepath.ToSlash(appBundleCLI(bundle))
	quoted := "'" + strings.ReplaceAll(cli, "'", `'\''`) + "'"
	return "mkdir -p ~/.local/bin && ln -sf " + quoted + " ~/.local/bin/obit"
}

func appBundleBlocker(exe, current, goos, goarch string) (reason, detail string) {
	if !stable(current) {
		return BlockedDev, current
	}
	if _, ok := macDMGAssetNames("0.0.0", goos, goarch); !ok {
		return BlockedPlatform, goos + "/" + goarch
	}
	bundle, ok := appBundleRoot(exe)
	if !ok {
		return BlockedBundle, ""
	}
	parent := filepath.Dir(bundle)
	if rejectReparseDir(parent) != nil || rejectReparseDir(bundle) != nil {
		return BlockedBundle, bundle
	}
	if err := checkTargetAvailable(bundle, appBundleTarget(bundle)); err != nil {
		return BlockedBundle, err.Error()
	}
	if writable(parent) != nil {
		return BlockedWrite, parent
	}
	return "", ""
}

func selectMacDMG(sums []byte, candidates []string) (asset, want string, err error) {
	for _, name := range candidates {
		sum, sumErr := checksumFor(sums, name)
		if sumErr == nil {
			return name, sum, nil
		}
		err = sumErr
	}
	return "", "", err
}

func downloadAndVerifyDMG(ctx context.Context, s session, dir, asset, stageDir, want string) (string, error) {
	if !isValidMacDMGName(asset) {
		return "", fmt.Errorf("refusing unexpected macOS disk image filename %q", asset)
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
	f, err := root.OpenFile(asset, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o600)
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

func (p plan) fetchMacDMG(ctx context.Context, s session, candidates []string, stageDir string) (dmgPath, asset, want string, err error) {
	s.progress.phase(PhaseDownloading)
	sums, dir, err := s.src.checksumsFor(ctx, s.log, p.source)
	if err != nil {
		return "", "", "", err
	}
	asset, want, err = selectMacDMG(sums, candidates)
	if err != nil {
		return "", "", "", err
	}
	dmgPath, err = downloadAndVerifyDMG(ctx, s, dir, asset, stageDir, want)
	if err != nil {
		return "", "", "", err
	}
	fmt.Fprintf(s.log, "SHA-256 verified: %s\n", asset)
	return dmgPath, asset, want, nil
}

func validateAppBundle(bundleDir string) error {
	if err := rejectReparseDir(bundleDir); err != nil {
		return fmt.Errorf("invalid app bundle: %w", err)
	}
	for _, rel := range []string{
		filepath.Join("Contents", "Info.plist"),
		filepath.Join("Contents", "MacOS", "obit"),
		filepath.Join("Contents", "MacOS", "obit-gui"),
	} {
		if err := rejectReparseFile(filepath.Join(bundleDir, rel)); err != nil {
			return fmt.Errorf("incomplete app bundle (%s): %w", rel, err)
		}
	}
	if err := validateAppBundleDaemon(bundleDir); err != nil {
		return err
	}
	return validateAppBundleSymlinks(bundleDir)
}

func validateAppBundleSymlinks(bundleDir string) error {
	realBundle, err := filepath.EvalSymlinks(bundleDir)
	if err != nil {
		return err
	}
	return filepath.WalkDir(bundleDir, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.Type()&os.ModeSymlink == 0 {
			return nil
		}
		resolved, err := filepath.EvalSymlinks(p)
		if err != nil {
			return fmt.Errorf("broken symlink in app bundle (%s): %w", p, err)
		}
		rel, err := filepath.Rel(realBundle, resolved)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return fmt.Errorf("refusing symlink escaping app bundle (%s -> %s)", p, resolved)
		}
		return nil
	})
}

func validateAppBundleDaemon(bundleDir string) error {
	daemonPath := filepath.Join(bundleDir, "Contents", "MacOS", "obitd")
	info, err := os.Lstat(daemonPath)
	if err != nil {
		return fmt.Errorf("incomplete app bundle (Contents/MacOS/obitd): %w", err)
	}
	if info.Mode().IsRegular() {
		return nil
	}
	if info.Mode()&os.ModeSymlink == 0 {
		return fmt.Errorf("unexpected non-regular daemon entry in app bundle")
	}
	realBundle, err := filepath.EvalSymlinks(bundleDir)
	if err != nil {
		return err
	}
	realDaemon, err := filepath.EvalSymlinks(daemonPath)
	if err != nil {
		return fmt.Errorf("broken daemon symlink in app bundle: %w", err)
	}
	rel, err := filepath.Rel(realBundle, realDaemon)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fmt.Errorf("refusing daemon symlink escaping app bundle: %s", realDaemon)
	}
	return rejectReparseFile(realDaemon)
}

func prepareBundleTx(parentDir string) (txRoot, stagedApp, backupDir string, err error) {
	if err := rejectReparseDir(parentDir); err != nil {
		return "", "", "", err
	}
	txRoot, err = os.MkdirTemp(parentDir, ".obituary-update-")
	if err != nil {
		return "", "", "", err
	}
	stagedDir := filepath.Join(txRoot, "new")
	backupDir = filepath.Join(txRoot, "old")
	for _, sub := range []string{stagedDir, backupDir} {
		if err := os.Mkdir(sub, 0o700); err != nil {
			_ = removeOwnedDir(txRoot)
			return "", "", "", err
		}
	}
	return txRoot, filepath.Join(stagedDir, "FileTomb.app"), backupDir, nil
}

func removeOwnedDir(dir string) error {
	root, err := os.OpenRoot(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	entries, readErr := os.ReadDir(dir)
	var removeErr error
	for _, entry := range entries {
		removeErr = errors.Join(removeErr, root.RemoveAll(entry.Name()))
	}
	closeErr := root.Close()
	return errors.Join(readErr, removeErr, closeErr, os.Remove(dir))
}

func swapAppBundle(currentBundle, targetBundle, stagedApp, backupDir string) (backupPath string, err error) {
	if err := checkSwapPreconditions(currentBundle, targetBundle, stagedApp); err != nil {
		return "", err
	}
	backupPath = filepath.Join(backupDir, filepath.Base(currentBundle))
	if err := rename(currentBundle, backupPath); err != nil {
		return "", fmt.Errorf("move current app bundle aside: %w", err)
	}
	if err := rename(stagedApp, targetBundle); err != nil {
		rbErr := rename(backupPath, currentBundle)
		if rbErr != nil {
			return backupPath, fmt.Errorf("install new app bundle: %w; rollback failed (backup kept at %s): %w", err, backupPath, rbErr)
		}
		return "", fmt.Errorf("install new app bundle: %w; the previous version was put back", err)
	}
	return backupPath, nil
}

func checkTargetAvailable(currentBundle, targetBundle string) error {
	if strings.EqualFold(currentBundle, targetBundle) {
		return nil
	}
	_, err := os.Lstat(targetBundle)
	if err == nil {
		return fmt.Errorf("refusing to overwrite existing %s while migrating %s", targetBundle, currentBundle)
	}
	if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func checkSwapPreconditions(currentBundle, targetBundle, stagedApp string) error {
	parent := filepath.Dir(currentBundle)
	if err := rejectReparseDir(parent); err != nil {
		return err
	}
	if err := rejectReparseDir(currentBundle); err != nil {
		return err
	}
	if err := rejectReparseDir(stagedApp); err != nil {
		return err
	}
	return checkTargetAvailable(currentBundle, targetBundle)
}

func rollbackAppBundle(currentBundle, targetBundle, stagedApp, backupPath string, cause error) (stranded bool, err error) {
	var failed error
	if err := rename(targetBundle, stagedApp); err != nil && !errors.Is(err, os.ErrNotExist) {
		failed = errors.Join(failed, err)
	}
	if err := rename(backupPath, currentBundle); err != nil {
		failed = errors.Join(failed, err)
	}
	if failed != nil {
		return true, fmt.Errorf("%w; the previous app bundle could not be put back and is in %s: %w", cause, backupPath, failed)
	}
	return false, fmt.Errorf("%w; the previous version was put back", cause)
}

func (p plan) installAppBundle(ctx context.Context, s session) (string, error) {
	return p.installAppBundleFor(ctx, s, runtime.GOOS, runtime.GOARCH)
}

func (p plan) installAppBundleFor(ctx context.Context, s session, goos, goarch string) (string, error) {
	candidates, ok := macDMGAssetNames(p.version, goos, goarch)
	if !ok {
		return "", fmt.Errorf("no macOS app bundle for %s/%s (%s)", goos, goarch, p.version)
	}
	currentBundle, ok := appBundleRoot(s.exe)
	if !ok {
		return "", &BlockedError{Reason: BlockedBundle}
	}
	ctx, cancel := context.WithTimeout(ctx, installTimeout)
	defer cancel()
	stageDir, cleanupStage, err := createSafeInstallerDir(filepath.Dir(s.log.Name()))
	if err != nil {
		return "", err
	}
	defer cleanupStage()

	dmgPath, asset, want, err := p.fetchMacDMG(ctx, s, candidates, stageDir)
	if err != nil {
		return "", err
	}
	return p.stageAndSwapAppBundle(ctx, s, currentBundle, stageDir, dmgPath, asset, want)
}

func (p plan) stageAndSwapAppBundle(ctx context.Context, s session, currentBundle, stageDir, dmgPath, asset, want string) (string, error) {
	txRoot, stagedApp, backupDir, err := prepareBundleTx(filepath.Dir(currentBundle))
	if err != nil {
		return "", fmt.Errorf("prepare app bundle staging: %w", err)
	}
	stranded := false
	defer func() {
		if !stranded {
			_ = removeOwnedDir(txRoot)
		}
	}()
	if err := verifyStagedInstaller(stageDir, dmgPath, want, asset); err != nil {
		return "", err
	}
	if err := extractAppBundle(ctx, s.log, dmgPath, stagedApp); err != nil {
		return "", fmt.Errorf("extract %s: %w", asset, err)
	}
	if err := validateAppBundle(stagedApp); err != nil {
		return "", err
	}
	if err := checkTargetAvailable(currentBundle, appBundleTarget(currentBundle)); err != nil {
		return "", err
	}
	return p.commitAppBundle(ctx, s, currentBundle, stagedApp, backupDir, &stranded)
}

func (p plan) commitAppBundle(ctx context.Context, s session, currentBundle, stagedApp, backupDir string, stranded *bool) (string, error) {
	s.progress.phase(PhaseReady)
	if err := s.wait(); err != nil {
		return "", err
	}
	if err := verifyBundleBeforeInstall(ctx, appBundleCLI(currentBundle), s.current, s.log, s.run); err != nil {
		return "", err
	}
	if err := s.stop(); err != nil {
		return "", err
	}
	targetBundle := appBundleTarget(currentBundle)
	s.progress.phase(PhaseInstalling)
	fmt.Fprintf(s.log, "Updating %s to %s (%s -> %s)\n", currentBundle, targetBundle, s.current, p.version)
	backupPath, err := swapAppBundle(currentBundle, targetBundle, stagedApp, backupDir)
	if err != nil {
		*stranded = backupPath != ""
		return "", err
	}
	installed, err := verifyBundleAfterInstall(ctx, appBundleCLI(targetBundle), s.current, p.version, s.log, s.run)
	if err != nil {
		var rbErr error
		*stranded, rbErr = rollbackAppBundle(currentBundle, targetBundle, stagedApp, backupPath, err)
		return "", rbErr
	}
	return installed, nil
}

func verifyBundleBeforeInstall(ctx context.Context, cli, current string, log io.Writer, run runner) error {
	actual, err := installedVersion(ctx, cli, log, run)
	if err != nil {
		return err
	}
	if actual != strings.TrimPrefix(current, "v") {
		return fmt.Errorf("installed version changed from %s to %s; open the installed version and try again", current, actual)
	}
	return nil
}

func verifyBundleAfterInstall(ctx context.Context, cli, current, target string, log io.Writer, run runner) (string, error) {
	actual, err := installedVersion(ctx, cli, log, run)
	if err != nil {
		return "", err
	}
	if !Newer(current, actual) || Newer(actual, target) {
		return "", fmt.Errorf("expected installed version %s or newer, got %q", target, actual)
	}
	return actual, nil
}
