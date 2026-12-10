package watch

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/woodfishhhh/obituary/internal/cli/clitest"
	"github.com/woodfishhhh/obituary/internal/cli/cmdutil"
	"github.com/woodfishhhh/obituary/internal/cli/proposals"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
)

func TestWatchCommandsAndModifiedApproval(t *testing.T) {
	starts := clitest.IsolateRunner(t)
	root := t.TempDir()
	for name, sub := range map[string]string{"OBIT_HOME": "data", "OBIT_CONFIG_DIR": "config", "OBIT_USER_HOME": "user"} {
		t.Setenv(name, filepath.Join(root, sub))
	}
	name := "Downloads"
	dir := filepath.Join(root, "user", name)
	clitest.WriteFixture(t, filepath.Join(dir, "file.txt"), "fixture")
	out, _, err := clitest.Execute(t, NewCmd(), "~/"+name, "30d", "--json")
	var policy ledger.WatchPolicy
	if err != nil || json.Unmarshal([]byte(out), &policy) != nil || policy.Consent != "pending" || len(*starts) != 1 {
		t.Fatalf("watch: %s %v starts=%v", out, err, *starts)
	}
	out, _, err = clitest.Execute(t, NewCmd(), "--list", "--json")
	var policies []ledger.WatchPolicy
	if err != nil || json.Unmarshal([]byte(out), &policies) != nil || len(policies) != 1 || policies[0].Path != dir {
		t.Fatalf("list: %s %v", out, err)
	}
	out, _, err = clitest.Execute(t, NewCmd(), "--remove", "~/"+name, "--json")
	if err != nil {
		t.Fatalf("remove: %s %v", out, err)
	}
	svc, err := cmdutil.Open()
	if err != nil {
		t.Fatal(err)
	}
	st, err := svc.Store.Read()
	if err != nil || len(st.Items) != 0 || len(st.Watches) != 0 {
		t.Fatalf("remove left policy lifespans: %+v %v", st, err)
	}
	out, _, err = clitest.Execute(t, NewCmd(), dir, "30d", "--age", "modified", "--no-daemon")
	if err != nil {
		t.Fatal(err)
	}
	st, err = svc.Store.Read()
	if err != nil || len(st.Proposals) != 1 || len(st.Items) != 0 {
		t.Fatalf("date consent: %+v %v", st, err)
	}
	if !strings.Contains(out, fmt.Sprintf("obit approve %d", st.Proposals[0].ID)) {
		t.Fatalf("watch did not show the approval command: %s", out)
	}
	if _, _, err := clitest.Execute(t, proposals.NewDecideCmd("approve", "approve", true), fmt.Sprint(st.Proposals[0].ID)); err != nil {
		t.Fatal(err)
	}
}

func TestWatchRejectsInvalidArguments(t *testing.T) {
	for _, args := range [][]string{{}, {"dir"}, {"--list", "dir"}, {"--list", "--remove", "dir"}, {"dir", "0d"}, {"dir", "1d", "--age", "created"}} {
		if _, _, err := clitest.Execute(t, NewCmd(), args...); err == nil {
			t.Errorf("accepted %v", args)
		}
	}
}

func TestWatchListExplainsDownloadSkips(t *testing.T) {
	clitest.IsolateRunner(t)
	root := t.TempDir()
	t.Setenv("OBIT_HOME", filepath.Join(root, "home"))
	t.Setenv("OBIT_CONFIG_DIR", filepath.Join(root, "config"))
	dir := filepath.Join(root, "downloads")
	clitest.WriteFixture(t, filepath.Join(dir, "source.td"), "ordinary source")
	if _, _, err := clitest.Execute(t, NewCmd(), dir, "1h", "--no-daemon"); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"--list"}, {"--list", "--json"}} {
		out, _, err := clitest.Execute(t, NewCmd(), args...)
		if err != nil || !strings.Contains(out, "source.td") || !strings.Contains(out, "download") || !strings.Contains(out, "obit add") {
			t.Fatalf("download skip explanation missing: %s %v", out, err)
		}
	}
}

func TestWatchRemoveIDAndClearExclusionCommands(t *testing.T) {
	clitest.IsolateRunner(t)
	root := t.TempDir()
	t.Setenv("OBIT_HOME", filepath.Join(root, "data"))
	t.Setenv("OBIT_CONFIG_DIR", filepath.Join(root, "config"))
	dir := filepath.Join(root, "downloads")
	nested := filepath.Join(dir, "nested")
	clitest.WriteFixture(t, filepath.Join(nested, "keep.txt"), "keep")
	var ids []int64
	for _, path := range []string{dir, nested} {
		out, _, err := clitest.Execute(t, NewCmd(), path, "1d", "--json", "--no-daemon")
		var p ledger.WatchPolicy
		if err != nil || json.Unmarshal([]byte(out), &p) != nil {
			t.Fatalf("watch: %s %v", out, err)
		}
		ids = append(ids, p.ID)
	}
	if _, _, err := clitest.Execute(t, NewCmd(), "--remove-id", fmt.Sprint(ids[1]), "--json"); err != nil {
		t.Fatal(err)
	}
	out, _, err := clitest.Execute(t, NewCmd(), "--list")
	if err != nil || !strings.Contains(out, "excluded #") || !strings.Contains(out, "--clear-exclusion") {
		t.Fatalf("list hid exclusion: %s %v", out, err)
	}
	if _, _, err := clitest.Execute(t, NewCmd(), "--policy", fmt.Sprint(ids[0]), "--clear-exclusion", fmt.Sprint(ids[1])); err != nil {
		t.Fatal(err)
	}
	out, _, err = clitest.Execute(t, NewCmd(), "--list", "--json")
	var policies []ledger.WatchPolicy
	if err != nil || json.Unmarshal([]byte(out), &policies) != nil || len(policies[0].Exclusions) != 0 {
		t.Fatalf("clear: %s %v", out, err)
	}
	if err := os.Rename(dir, dir+"-moved"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := clitest.Execute(t, NewCmd(), "--remove-id", fmt.Sprint(ids[0])); err != nil {
		t.Fatal(err)
	}
}

func TestWatchFilterFlagsListAndHelp(t *testing.T) {
	clitest.IsolateRunner(t)
	root := t.TempDir()
	t.Setenv("OBIT_HOME", filepath.Join(root, "data"))
	t.Setenv("OBIT_CONFIG_DIR", filepath.Join(root, "config"))
	dir := filepath.Join(root, "downloads")
	clitest.WriteFixture(t, filepath.Join(dir, "contract.pdf"), "important")
	clitest.WriteFixture(t, filepath.Join(dir, "installer.exe"), strings.Repeat("a", 2048))

	// Set policy with filter flags.
	out, _, err := clitest.Execute(t, NewCmd(), dir, "14d", "--ignore-ext", "PDF,.docx", "--only-ext", ".exe,.msi", "--min-size", "1KB", "--max-size", "500MB", "--json", "--no-daemon")
	var policy ledger.WatchPolicy
	if err != nil || json.Unmarshal([]byte(out), &policy) != nil {
		t.Fatalf("watch with filters: %s %v", out, err)
	}
	if len(policy.IgnoreExts) != 2 || policy.IgnoreExts[0] != ".docx" || policy.IgnoreExts[1] != ".pdf" {
		t.Fatalf("unexpected IgnoreExts: %+v", policy.IgnoreExts)
	}
	if len(policy.OnlyExts) != 2 || policy.OnlyExts[0] != ".exe" || policy.OnlyExts[1] != ".msi" {
		t.Fatalf("unexpected OnlyExts: %+v", policy.OnlyExts)
	}
	if policy.MinSizeBytes != 1024 || policy.MaxSizeBytes != 500<<20 {
		t.Fatalf("unexpected size bounds: min=%d max=%d", policy.MinSizeBytes, policy.MaxSizeBytes)
	}

	// List prints filter summary in human output.
	t.Setenv("OBIT_LANG", "en")
	listOut, _, err := clitest.Execute(t, NewCmd(), "--list")
	for _, want := range []string{"ignore-ext:", ".pdf", "only-ext:", ".exe", "size:", "1.0 KiB .. 500.0 MiB"} {
		if err != nil || !strings.Contains(listOut, want) {
			t.Fatalf("list missing %q: %s %v", want, listOut, err)
		}
	}

	// Help exposes localized descriptions for all four filter flags.
	t.Setenv("OBIT_LANG", "zh-CN")
	helpOut, _, err := clitest.Execute(t, NewCmd(), "--help")
	for _, want := range []string{"--ignore-ext", "--only-ext", "--min-size", "--max-size", "保护匹配的扩展名"} {
		if err != nil || !strings.Contains(helpOut, want) {
			t.Fatalf("help missing %q: %s %v", want, helpOut, err)
		}
	}

	// Invalid size range and bad extensions fail cleanly.
	for _, args := range [][]string{
		{dir, "14d", "--min-size", "500MB", "--max-size", "10MB", "--no-daemon"},
		{dir, "14d", "--ignore-ext", "*.pdf", "--no-daemon"},
		{dir, "14d", "--max-size", "-5MB", "--no-daemon"},
		{"--list", "--ignore-ext", ".pdf"},
	} {
		if _, _, err := clitest.Execute(t, NewCmd(), args...); err == nil {
			t.Errorf("accepted invalid filter args: %v", args)
		}
	}
}

func TestWatchFilterFlagsPartialUpdatePreservesUnpassedRules(t *testing.T) {
	clitest.IsolateRunner(t)
	root := t.TempDir()
	t.Setenv("OBIT_HOME", filepath.Join(root, "data"))
	t.Setenv("OBIT_CONFIG_DIR", filepath.Join(root, "config"))
	dir := filepath.Join(root, "downloads")
	clitest.WriteFixture(t, filepath.Join(dir, "doc.pdf"), "keep")

	// Initial policy sets --ignore-ext and --max-size.
	out, _, err := clitest.Execute(t, NewCmd(), dir, "30d", "--ignore-ext", ".pdf,.docx", "--max-size", "500MB", "--json", "--no-daemon")
	var policy ledger.WatchPolicy
	if err != nil || json.Unmarshal([]byte(out), &policy) != nil {
		t.Fatalf("initial watch: %s %v", out, err)
	}

	// Approve initial policy so tightening via partial flag activates immediately.
	svc, err := cmdutil.Open()
	if err != nil {
		t.Fatal(err)
	}
	st, err := svc.Store.Read()
	if err != nil || len(st.Proposals) != 1 {
		t.Fatalf("proposals: %+v %v", st.Proposals, err)
	}
	if _, _, err := clitest.Execute(t, proposals.NewDecideCmd("approve", "approve", true), fmt.Sprint(st.Proposals[0].ID)); err != nil {
		t.Fatal(err)
	}

	// Appending --min-size must preserve existing --ignore-ext and --max-size, and stay approved.
	out, _, err = clitest.Execute(t, NewCmd(), dir, "30d", "--min-size", "10MB", "--json", "--no-daemon")
	var updated ledger.WatchPolicy
	if err != nil || json.Unmarshal([]byte(out), &updated) != nil {
		t.Fatalf("partial min-size update: %s %v", out, err)
	}
	if len(updated.IgnoreExts) != 2 || updated.MaxSizeBytes != 500<<20 || updated.MinSizeBytes != 10<<20 || updated.Consent != ledger.ConsentApproved {
		t.Fatalf("partial update dropped existing rules or approval: %+v", updated)
	}

	// Passing --min-size above existing --max-size fails without corrupting persisted policy.
	if _, _, err := clitest.Execute(t, NewCmd(), dir, "30d", "--min-size", "600MB", "--no-daemon"); err == nil {
		t.Fatal("accepted merged min-size > existing max-size")
	}

	// Passing --max-size 0 clears ONLY max-size, keeping --ignore-ext and --min-size.
	out, _, err = clitest.Execute(t, NewCmd(), dir, "30d", "--max-size", "0", "--json", "--no-daemon")
	var clearedMax ledger.WatchPolicy
	if err != nil || json.Unmarshal([]byte(out), &clearedMax) != nil {
		t.Fatalf("clear max-size: %s %v", out, err)
	}
	if clearedMax.MaxSizeBytes != 0 || clearedMax.MinSizeBytes != 10<<20 || len(clearedMax.IgnoreExts) != 2 || clearedMax.Consent != "pending" {
		t.Fatalf("clearing max-size should widen cleanly while preserving ignore-ext and min-size: %+v", clearedMax)
	}

	// Passing --ignore-ext "" clears ONLY ignore-ext, keeping --min-size.
	out, _, err = clitest.Execute(t, NewCmd(), dir, "30d", "--ignore-ext", "", "--json", "--no-daemon")
	var clearedIgnore ledger.WatchPolicy
	if err != nil || json.Unmarshal([]byte(out), &clearedIgnore) != nil {
		t.Fatalf("clear ignore-ext: %s %v", out, err)
	}
	if len(clearedIgnore.IgnoreExts) != 0 || clearedIgnore.MinSizeBytes != 10<<20 {
		t.Fatalf("clearing ignore-ext should keep min-size: %+v", clearedIgnore)
	}
}

func TestWatchIgnoreDirFlagAbsPathConversionPartialPatchAndList(t *testing.T) {
	clitest.IsolateRunner(t)
	root := t.TempDir()
	t.Setenv("OBIT_HOME", filepath.Join(root, "data"))
	t.Setenv("OBIT_CONFIG_DIR", filepath.Join(root, "config"))
	dir := filepath.Join(root, "sdk-cache")
	outside := filepath.Join(root, "outside-dir")
	clitest.WriteFixture(t, filepath.Join(dir, "android", "ndk", "deps", "lib.a"), "keep")
	clitest.WriteFixture(t, filepath.Join(dir, "top-keep", "meta.txt"), "keep")
	clitest.WriteFixture(t, filepath.Join(outside, "x.txt"), "outside")

	// Rejects policy root itself and outside absolute path.
	if _, _, err := clitest.Execute(t, NewCmd(), dir, "14d", "--ignore-dir", dir, "--no-daemon"); err == nil {
		t.Fatal("accepted policy root itself in --ignore-dir")
	}
	if _, _, err := clitest.Execute(t, NewCmd(), dir, "14d", "--ignore-dir", outside, "--no-daemon"); err == nil {
		t.Fatal("accepted outside directory in --ignore-dir")
	}
	if _, _, err := clitest.Execute(t, NewCmd(), dir, "14d", "--ignore-dir", "../escape", "--no-daemon"); err == nil {
		t.Fatal("accepted path traversal in --ignore-dir")
	}

	// Accepts mix of absolute nested path, absolute top-level path, and .gitignore pattern,
	// alongside --ignore-ext.
	out, _, err := clitest.Execute(t, NewCmd(), dir, "14d",
		"--ignore-dir", filepath.Join(dir, "android", "ndk", "deps"),
		"--ignore-dir", filepath.Join(dir, "top-keep"),
		"--ignore-dir", "**/vendor",
		"--ignore-ext", ".pdf",
		"--json", "--no-daemon",
	)
	var p ledger.WatchPolicy
	if err != nil || json.Unmarshal([]byte(out), &p) != nil {
		t.Fatalf("watch --ignore-dir: %s %v", out, err)
	}
	wantDirs := []string{"**/vendor", "/top-keep", "android/ndk/deps"}
	if strings.Join(p.IgnoreDirs, ",") != strings.Join(wantDirs, ",") || len(p.IgnoreExts) != 1 {
		t.Fatalf("unexpected ignoreDirs/ignoreExts: %+v", p)
	}

	// --list (human & JSON) shows ignore-dir.
	listText, _, err := clitest.Execute(t, NewCmd(), "--list")
	if err != nil || !strings.Contains(listText, "android/ndk/deps") {
		t.Fatalf("list text omitted ignore-dir: %s %v", listText, err)
	}
	listJSON, _, err := clitest.Execute(t, NewCmd(), "--list", "--json")
	if err != nil || !strings.Contains(listJSON, `"ignoreDirs"`) {
		t.Fatalf("list json omitted ignoreDirs: %s %v", listJSON, err)
	}

	// Clearing --ignore-dir "" preserves --ignore-ext.
	out, _, err = clitest.Execute(t, NewCmd(), dir, "14d", "--ignore-dir", "", "--json", "--no-daemon")
	var cleared ledger.WatchPolicy
	if err != nil || json.Unmarshal([]byte(out), &cleared) != nil {
		t.Fatalf("clear ignore-dir: %s %v", out, err)
	}
	if len(cleared.IgnoreDirs) != 0 || len(cleared.IgnoreExts) != 1 {
		t.Fatalf("clearing ignore-dir should preserve ignore-ext: %+v", cleared)
	}
}

func TestShouldResolveAbsIgnoreDirPOSIXAndWindows(t *testing.T) {
	existingOSPaths := map[string]bool{
		"/bin":         true,
		"/tmp":         true,
		"/var":         true,
		"/lib":         true,
		"/tmp/outside": true,
		"/usr/local":   true,
	}
	fakeLstat := func(p string) (os.FileInfo, error) {
		if existingOSPaths[p] {
			return nil, nil
		}
		return nil, os.ErrNotExist
	}

	for _, goos := range []string{"linux", "darwin"} {
		watchDir := "/var/sdk"
		watchReal := "/private/var/sdk"
		for _, rule := range []string{"/bin", "/tmp", "/var", "/lib", "/deps"} {
			if shouldResolveAbsIgnoreDirForOS(watchDir, watchReal, rule, rule, goos, fakeLstat) {
				t.Errorf("%s: root-anchored pattern %q misclassified as OS path", goos, rule)
			}
		}
		if shouldResolveAbsIgnoreDirForOS(watchDir, watchReal, "/android/ndk/deps", "/android/ndk/deps", goos, fakeLstat) {
			t.Errorf("%s: non-existent pattern /android/ndk/deps misclassified as OS path", goos)
		}
		for _, inside := range []string{"/var/sdk", "/var/sdk/deps", "/var/sdk/android/ndk/deps", "/private/var/sdk/deps"} {
			if !shouldResolveAbsIgnoreDirForOS(watchDir, watchReal, inside, inside, goos, fakeLstat) {
				t.Errorf("%s: path inside/equal to watchDir %q was not resolved", goos, inside)
			}
		}
		for _, outside := range []string{"/tmp/outside", "/usr/local", "/"} {
			if !shouldResolveAbsIgnoreDirForOS(watchDir, watchReal, outside, outside, goos, fakeLstat) {
				t.Errorf("%s: outside OS path %q was not resolved for rejection", goos, outside)
			}
		}
		if !shouldResolveAbsIgnoreDirForOS(watchDir, watchReal, "~/other", "/home/user/other", goos, fakeLstat) {
			t.Errorf("%s: ~/other was not resolved", goos)
		}
	}

	if shouldResolveAbsIgnoreDirForOS(`C:\sdk`, `C:\sdk`, "/bin", "/bin", "windows", fakeLstat) {
		t.Error("windows: /bin misclassified as OS path")
	}
	for _, winAbs := range []string{`C:\sdk\deps`, `D:\outside`, `\\server\share`} {
		if !shouldResolveAbsIgnoreDirForOS(`C:\sdk`, `C:\sdk`, winAbs, winAbs, "windows", fakeLstat) {
			t.Errorf("windows: %q was not classified as OS path", winAbs)
		}
	}
}
