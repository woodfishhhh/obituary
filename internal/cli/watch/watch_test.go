package watch

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/woodfishhhh/obituary/internal/cli/clitest"
	"github.com/woodfishhhh/obituary/internal/cli/cmdutil"
	"github.com/woodfishhhh/obituary/internal/cli/proposals"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/testenv"
	folderwatch "github.com/woodfishhhh/obituary/internal/watch"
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

	// List prints filter summary in human output (decimal MB by default, binary MiB when configured).
	t.Setenv("OBIT_LANG", "en")
	listOut, _, err := clitest.Execute(t, NewCmd(), "--list")
	for _, want := range []string{"ignore-ext:", ".pdf", "only-ext:", ".exe", "size:", "1.0 KB .. 524.3 MB"} {
		if err != nil || !strings.Contains(listOut, want) {
			t.Fatalf("list missing %q: %s %v", want, listOut, err)
		}
	}
	t.Setenv("OBIT_SIZE_UNIT", "mib")
	listMiB, _, err := clitest.Execute(t, NewCmd(), "--list")
	if err != nil || !strings.Contains(listMiB, "1.0 KiB .. 500.0 MiB") {
		t.Fatalf("list with OBIT_SIZE_UNIT=mib missing binary range: %s %v", listMiB, err)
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

func TestWatchRecursiveScopeFlagsProposalApprovalAndOutput(t *testing.T) {
	if testing.Short() {
		t.Skip("recursive scope evidence uses real filesystem reconciliation")
	}
	clitest.IsolateRunner(t)
	root := t.TempDir()
	t.Setenv("OBIT_HOME", filepath.Join(root, "data"))
	t.Setenv("OBIT_CONFIG_DIR", filepath.Join(root, "config"))
	t.Setenv("OBIT_LANG", "en")
	dir := filepath.Join(root, "downloads")
	nested := filepath.Join(dir, "nested", "file.txt")
	clitest.WriteFixture(t, nested, "fixture")

	out, _, err := clitest.Execute(t, NewCmd(), dir, "7d", "--scope", "recursive", "--max-depth", "4", "--max-items", "200", "--json", "--no-daemon")
	var p ledger.WatchPolicy
	if err != nil || json.Unmarshal([]byte(out), &p) != nil {
		t.Fatalf("recursive watch JSON: %s %v", out, err)
	}
	if !p.IsRecursive() || p.MaxDepth != 4 || p.MaxItems != 200 || p.Consent != "pending" {
		t.Fatalf("recursive policy: %+v", p)
	}
	svc, err := cmdutil.Open()
	if err != nil {
		t.Fatal(err)
	}
	st, err := svc.Store.Read()
	if err != nil || st.Version != 20 || len(st.Proposals) != 1 || st.Proposals[0].WatchID != p.ID {
		t.Fatalf("recursive proposal/store: version=%d proposals=%+v err=%v", st.Version, st.Proposals, err)
	}
	if _, _, err := clitest.Execute(t, proposals.NewDecideCmd("approve", "approve", true), fmt.Sprint(st.Proposals[0].ID)); err != nil {
		t.Fatal(err)
	}
	if err := folderwatch.Reconcile(svc); err != nil {
		t.Fatal(err)
	}
	st, err = svc.Store.Read()
	if err != nil || len(st.Watches) != 1 || st.Watches[0].Consent != ledger.ConsentApproved {
		t.Fatalf("approved recursive policy: %+v %v", st.Watches, err)
	}
	tracked := 0
	for _, it := range st.Items {
		if it.Source == ledger.SourceWatch && it.WatchID == p.ID {
			tracked++
		}
	}
	if tracked != 1 {
		t.Fatalf("nested file registrations = %d, want 1", tracked)
	}

	out, _, err = clitest.Execute(t, NewCmd(), dir, "7d", "--scope", "recursive", "--max-depth", "4", "--max-items", "200", "--no-daemon")
	if err != nil || !strings.Contains(out, "scope: recursive (max-depth=4, max-items=200; file-manager labels off)") {
		t.Fatalf("recursive scope summary: %s %v", out, err)
	}
}

func TestWatchRejectsInvalidScopeFlags(t *testing.T) {
	clitest.IsolateRunner(t)
	root := t.TempDir()
	t.Setenv("OBIT_HOME", filepath.Join(root, "data"))
	t.Setenv("OBIT_CONFIG_DIR", filepath.Join(root, "config"))
	t.Setenv("OBIT_LANG", "en")
	dir := filepath.Join(root, "downloads")
	clitest.WriteFixture(t, filepath.Join(dir, "file.txt"), "fixture")

	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{dir, "7d", "--scope", "bogus", "--no-daemon"}, "invalid --scope:"},
		{[]string{dir, "7d", "--max-depth", "9", "--no-daemon"}, "max-depth must be between 1 and 8"},
		{[]string{dir, "7d", "--max-items", "1001", "--no-daemon"}, "max-items must be between 1 and 1000"},
		{[]string{dir, "7d", "--scope", "top-level", "--max-depth", "4", "--no-daemon"}, "only apply to recursive"},
		{[]string{dir, "7d", "--scope", "top-level", "--clean-empty-dirs", "--no-daemon"}, "clean-empty-dirs only applies to recursive"},
		{[]string{dir, "7d", "--clean-empty-dirs", "--no-daemon"}, "clean-empty-dirs only applies to recursive"},
		{[]string{"--list", "--scope", "recursive"}, "none of the others can be"},
		{[]string{"--list", "--clean-empty-dirs"}, "none of the others can be"},
	} {
		out, stderr, err := clitest.Execute(t, NewCmd(), tc.args...)
		if err == nil || !strings.Contains(out+stderr+err.Error(), tc.want) {
			t.Errorf("invalid flags %v: out=%q stderr=%q err=%v, want %q", tc.args, out, stderr, err, tc.want)
		}
	}

	// Individual recursive guardrail flags patch only the supplied field.
	out, _, err := clitest.Execute(t, NewCmd(), dir, "7d", "--scope", "recursive", "--max-depth", "4", "--json", "--no-daemon")
	var p ledger.WatchPolicy
	if err != nil || json.Unmarshal([]byte(out), &p) != nil || p.MaxDepth != 4 || p.EffectiveMaxItems() != ledger.DefaultRecursiveMaxItems {
		t.Fatalf("default max-items: %s %v", out, err)
	}
	svc, err := cmdutil.Open()
	if err != nil {
		t.Fatal(err)
	}
	st, _ := svc.Store.Read()
	if _, _, err := clitest.Execute(t, proposals.NewDecideCmd("approve", "approve", true), fmt.Sprint(st.Proposals[0].ID)); err != nil {
		t.Fatal(err)
	}
	out, _, err = clitest.Execute(t, NewCmd(), dir, "7d", "--max-items", "200", "--json", "--no-daemon")
	if err != nil || json.Unmarshal([]byte(out), &p) != nil || p.MaxDepth != 4 || p.MaxItems != 200 {
		t.Fatalf("partial max-items update: %s %v", out, err)
	}
	out, _, err = clitest.Execute(t, NewCmd(), dir, "7d", "--clean-empty-dirs", "--json", "--no-daemon")
	if err != nil || json.Unmarshal([]byte(out), &p) != nil || !p.CleanEmptyDirs || p.Consent != "pending" {
		t.Fatalf("enable clean-empty-dirs must require pending approval: %s %v", out, err)
	}
}

func TestWatchRecursiveScopeLocalizedHelp(t *testing.T) {
	t.Setenv("OBIT_LANG", "zh-CN")
	out, _, err := clitest.Execute(t, NewCmd(), "--help")
	for _, want := range []string{"--scope", "--clean-empty-dirs", "--max-depth", "--max-items", "扫描范围", "叶子空子文件夹", "最大文件夹深度", "最大活跃跟踪条目数"} {
		if err != nil || !strings.Contains(out, want) {
			t.Fatalf("recursive help missing %q: %s %v", want, out, err)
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

func TestWatchApplyExistingFlagRespectsApprovalAndRecalculates(t *testing.T) {
	clitest.IsolateRunner(t)
	root := t.TempDir()
	t.Setenv("OBIT_HOME", filepath.Join(root, "data"))
	t.Setenv("OBIT_CONFIG_DIR", filepath.Join(root, "config"))
	t.Setenv("OBIT_LANG", "zh-CN")
	dir := filepath.Join(root, "downloads")
	autoPath := filepath.Join(dir, "auto.txt")
	customPath := filepath.Join(dir, "custom.txt")
	clitest.WriteFixture(t, autoPath, "auto")
	clitest.WriteFixture(t, customPath, "custom")

	// Help text includes localized --apply-existing description.
	helpOut, _, err := clitest.Execute(t, NewCmd(), "--help")
	if err != nil || !strings.Contains(helpOut, "--apply-existing") || !strings.Contains(helpOut, "重算") {
		t.Fatalf("help missing --apply-existing: %s %v", helpOut, err)
	}
	if _, _, err := clitest.Execute(t, NewCmd(), "--list", "--apply-existing"); err == nil {
		t.Fatal("accepted mutually exclusive --list --apply-existing")
	}

	// Create and approve initial 14d policy, then reconcile and manually extend custom.txt.
	if _, _, err := clitest.Execute(t, NewCmd(), dir, "14d", "--no-daemon"); err != nil {
		t.Fatal(err)
	}
	svc, err := cmdutil.Open()
	if err != nil {
		t.Fatal(err)
	}
	st, err := svc.Store.Read()
	if err != nil || len(st.Proposals) != 1 {
		t.Fatalf("initial proposal: %+v %v", st.Proposals, err)
	}
	if _, _, err := clitest.Execute(t, proposals.NewDecideCmd("approve", "approve", true), fmt.Sprint(st.Proposals[0].ID)); err != nil {
		t.Fatal(err)
	}
	if err := folderwatch.Reconcile(svc); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Extend([]string{customPath}, 20*24*time.Hour); err != nil {
		t.Fatal(err)
	}
	before, _ := svc.Store.Read()
	origExpiry := map[string]time.Time{}
	for _, it := range before.Items {
		origExpiry[filepath.Clean(it.Path)] = it.ExpiresAt
	}

	// Changing 14d -> 7d with --apply-existing creates a pending proposal without touching items yet.
	out, _, err := clitest.Execute(t, NewCmd(), dir, "7d", "--apply-existing", "--no-daemon")
	if err != nil || !strings.Contains(out, "批准后将重算 1 个已有条目") {
		t.Fatalf("pending --apply-existing output: %s %v", out, err)
	}
	mid, _ := svc.Store.Read()
	for _, it := range mid.Items {
		if !it.ExpiresAt.Equal(origExpiry[filepath.Clean(it.Path)]) {
			t.Fatalf("unapproved --apply-existing mutated item %s", it.Path)
		}
	}
	if len(mid.Proposals) != 1 || mid.Proposals[0].WatchReview == nil || !mid.Proposals[0].WatchReview.ApplyToExisting {
		t.Fatalf("expected pending proposal with ApplyToExisting=true, got %+v", mid.Proposals)
	}

	// Approving the proposal activates 7d AND recalculates auto.txt while preserving custom.txt.
	approveOut, _, err := clitest.Execute(t, proposals.NewDecideCmd("approve", "approve", true), fmt.Sprint(mid.Proposals[0].ID))
	if err != nil || !strings.Contains(approveOut, "已重算 1 个已有条目") || !strings.Contains(approveOut, "保留 1 个手动调整项") {
		t.Fatalf("approve --apply-existing output: %s %v", approveOut, err)
	}
	after, _ := svc.Store.Read()
	for _, it := range after.Items {
		p := filepath.Clean(it.Path)
		if p == filepath.Clean(customPath) && !it.ExpiresAt.Equal(origExpiry[p]) {
			t.Fatalf("custom item changed on approve: got %v want %v", it.ExpiresAt, origExpiry[p])
		}
		if p == filepath.Clean(autoPath) && !it.ExpiresAt.Before(origExpiry[p]) {
			t.Fatalf("auto item was not shortened on approve: got %v old %v", it.ExpiresAt, origExpiry[p])
		}
	}

	// Re-running on an already-approved policy with matching lifespan + --json includes reapply object.
	jsonOut, _, err := clitest.Execute(t, NewCmd(), dir, "7d", "--apply-existing", "--json", "--no-daemon")
	var parsed struct {
		ledger.WatchPolicy
		Reapply *struct {
			RecalculatedCount  int `json:"recalculatedCount"`
			SkippedCustomCount int `json:"skippedCustomCount"`
		} `json:"reapply"`
	}
	if err != nil || json.Unmarshal([]byte(jsonOut), &parsed) != nil || parsed.Reapply == nil || parsed.Reapply.RecalculatedCount != 0 || parsed.Reapply.SkippedCustomCount != 1 {
		t.Fatalf("already-approved --apply-existing --json: %s %v", jsonOut, err)
	}
}

func TestWatchApplyExistingOnApprovedPolicyWithStaleLongItemsRequiresApproval(t *testing.T) {
	clitest.IsolateRunner(t)
	root := t.TempDir()
	t.Setenv("OBIT_HOME", filepath.Join(root, "data"))
	t.Setenv("OBIT_CONFIG_DIR", filepath.Join(root, "config"))
	t.Setenv("OBIT_LANG", "zh-CN")
	dir := filepath.Join(root, "downloads")
	oldFile := filepath.Join(dir, "old.txt")
	pdfFile := filepath.Join(dir, "doc.pdf")
	clitest.WriteFixture(t, oldFile, "old")
	clitest.WriteFixture(t, pdfFile, "pdf")

	svc, err := cmdutil.Open()
	if err != nil {
		t.Fatal(err)
	}
	// Step 1: Activate 30d policy and register existing items with 30d expiry.
	p, err := svc.SetWatchApproved(dir, "30d", ledger.WatchFirstSeen)
	if err != nil {
		t.Fatal(err)
	}
	if err := folderwatch.Reconcile(svc); err != nil {
		t.Fatal(err)
	}
	// Step 2: Change policy to 1d (default new-files-only, approved) while old items keep 30d.
	if _, err := svc.UpdateWatch(p.ID, "1d", ledger.WatchFirstSeen); err != nil {
		t.Fatal(err)
	}
	before, _ := svc.Store.Read()
	origExpiry := map[string]time.Time{}
	for _, it := range before.Items {
		origExpiry[filepath.Clean(it.Path)] = it.ExpiresAt
	}

	// Step 3a: Same-lifespan --apply-existing on approved 1d policy MUST require approval (P1-2).
	out, _, err := clitest.Execute(t, NewCmd(), dir, "1d", "--apply-existing", "--no-daemon")
	if err != nil || !strings.Contains(out, "批准后将重算 2 个已有条目") {
		t.Fatalf("expected pending approval for stale 30d items: %s %v", out, err)
	}
	st, _ := svc.Store.Read()
	if len(st.Watches) != 1 || st.Watches[0].Consent != "pending" || len(st.Proposals) != 1 {
		t.Fatalf("same-lifespan --apply-existing bypassed pending approval: watches=%+v proposals=%+v", st.Watches, st.Proposals)
	}
	for _, it := range st.Items {
		if !it.ExpiresAt.Equal(origExpiry[filepath.Clean(it.Path)]) {
			t.Fatalf("item %s shortened before approval", it.Path)
		}
	}

	// Step 3b: Tightening filter (--ignore-ext .pdf) + same lifespan + --apply-existing on
	// an approved 1d policy MUST also require approval when stale 30d items remain.
	if _, err := svc.SetWatchApproved(dir, "1d", ledger.WatchFirstSeen); err != nil {
		t.Fatal(err)
	}
	out2, _, err := clitest.Execute(t, NewCmd(), dir, "1d", "--ignore-ext", ".pdf", "--apply-existing", "--no-daemon")
	if err != nil || !strings.Contains(out2, "obit approve") {
		t.Fatalf("expected pending approval with tightened filter + --apply-existing: %s %v", out2, err)
	}
	st2, _ := svc.Store.Read()
	if st2.Watches[0].Consent != "pending" || len(st2.Proposals) != 1 || st2.Proposals[0].WatchReview == nil || !st2.Proposals[0].WatchReview.ApplyToExisting {
		t.Fatalf("tightened filter + --apply-existing bypassed approval: watches=%+v proposals=%+v", st2.Watches, st2.Proposals)
	}
	for _, it := range st2.Items {
		if !it.ExpiresAt.Equal(origExpiry[filepath.Clean(it.Path)]) {
			t.Fatalf("item %s shortened before approval with tightened filter", it.Path)
		}
	}

	// Step 4: Approving the pending proposal recalculates old items cleanly.
	approveOut, _, err := clitest.Execute(t, proposals.NewDecideCmd("approve", "approve", true), fmt.Sprint(st2.Proposals[0].ID))
	if err != nil || !strings.Contains(approveOut, "已重算 2 个已有条目") {
		t.Fatalf("approve output: %s %v", approveOut, err)
	}
	after, _ := svc.Store.Read()
	for _, it := range after.Items {
		if !it.ExpiresAt.Before(origExpiry[filepath.Clean(it.Path)]) {
			t.Fatalf("item %s was not recalculated after approve", it.Path)
		}
	}
}

func TestWatchCLIRemoveClearsExplorerLabelsImmediately(t *testing.T) {
	testenv.WindowsOnly(t, "Explorer desktop.ini labels are Windows-only")
	for _, byID := range []bool{false, true} {
		name := "remove-path"
		if byID {
			name = "remove-id"
		}
		t.Run(name, func(t *testing.T) {
			clitest.IsolateRunner(t)
			root := t.TempDir()
			cfgDir := filepath.Join(root, "config")
			t.Setenv("OBIT_HOME", filepath.Join(root, "data"))
			t.Setenv("OBIT_CONFIG_DIR", cfgDir)
			clitest.WriteFixture(t, filepath.Join(cfgDir, "config.toml"), "[explorer]\neverywhere=true\n")

			dir := filepath.Join(root, "downloads")
			clitest.WriteFixture(t, filepath.Join(dir, "report.log"), "payload")
			svc, err := cmdutil.Open()
			if err != nil {
				t.Fatal(err)
			}
			p, err := svc.SetWatchApproved(dir, "7d", ledger.WatchFirstSeen)
			if err != nil {
				t.Fatal(err)
			}
			if err := folderwatch.Reconcile(svc); err != nil {
				t.Fatal(err)
			}
			iniPath := filepath.Join(dir, "desktop.ini")
			if _, err := os.Stat(iniPath); err != nil {
				t.Fatalf("expected desktop.ini after watch reconcile: %v", err)
			}

			if byID {
				_, _, err = clitest.Execute(t, NewCmd(), "--remove-id", fmt.Sprint(p.ID))
			} else {
				_, _, err = clitest.Execute(t, NewCmd(), "--remove", dir)
			}
			if err != nil {
				t.Fatalf("watch remove failed: %v", err)
			}
			if _, err := os.Stat(iniPath); !os.IsNotExist(err) {
				t.Fatalf("desktop.ini still exists after obit watch %s: %v", name, err)
			}
		})
	}
}
