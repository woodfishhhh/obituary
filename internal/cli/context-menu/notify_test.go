package contextmenu

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/woodfishhhh/obituary/internal/cli/clitest"
	"github.com/woodfishhhh/obituary/internal/cli/cmdutil"
)

func TestContextMenuNotifyDesensitizedSummaryAndErrorReporting(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "data")
	t.Setenv("OBIT_HOME", home)
	t.Setenv("OBIT_LANG", "zh-CN")

	oldStart := cmdutil.RunnerStart
	t.Cleanup(func() { cmdutil.RunnerStart = oldStart })
	cmdutil.RunnerStart = func(string) error { return nil }

	var gotTitle, gotBody string
	notifyCalls := 0
	oldNotify := desktopNotifyRunner
	t.Cleanup(func() { desktopNotifyRunner = oldNotify })
	desktopNotifyRunner = func(title, body string) {
		notifyCalls++
		gotTitle, gotBody = title, body
	}

	secretA := filepath.Join(root, "TopSecret_Salary_2026.xlsx")
	secretB := filepath.Join(root, "Confidential_Contract.pdf")
	missingC := filepath.Join(root, "Missing_Private_Note.md")
	clitest.WriteFixture(t, secretA, "a")
	clitest.WriteFixture(t, secretB, "b")

	// 1. Partial failure on 7d mark: 2 succeed, 1 missing fails -> incomplete notification, zero path leakage.
	_, _, err := clitest.Execute(t, NewCmd(), "--notify", "7d", secretA, secretB, missingC)
	if err == nil {
		t.Fatal("expected partial failure error for missing path")
	}
	if notifyCalls != 1 || !strings.Contains(gotTitle, "未完成") || !strings.Contains(gotBody, "2") || !strings.Contains(gotBody, "1") {
		t.Fatalf("unexpected partial mark notification: calls=%d title=%q body=%q", notifyCalls, gotTitle, gotBody)
	}
	for _, secret := range []string{"TopSecret", "Confidential", "Missing_Private", root} {
		if strings.Contains(gotTitle, secret) || strings.Contains(gotBody, secret) {
			t.Fatalf("notification leaked path/filename %q: title=%q body=%q", secret, gotTitle, gotBody)
		}
	}

	// 2. Clean spare on 2 tracked files.
	_, _, err = clitest.Execute(t, NewCmd(), "--notify", "spare", secretA, secretB)
	if err != nil {
		t.Fatalf("spare failed: %v", err)
	}
	if notifyCalls != 2 || !strings.Contains(gotTitle, "操作完成") || !strings.Contains(gotBody, "2") {
		t.Fatalf("unexpected spare notification: calls=%d title=%q body=%q", notifyCalls, gotTitle, gotBody)
	}

	// 3. Bury + Resurrect round-trip with --notify.
	_, _, err = clitest.Execute(t, NewCmd(), "--notify", "bury", secretA)
	if err != nil {
		t.Fatalf("bury failed: %v", err)
	}
	if notifyCalls != 3 || !strings.Contains(gotTitle, "操作完成") || !strings.Contains(gotBody, "1") {
		t.Fatalf("unexpected bury notification: calls=%d title=%q body=%q", notifyCalls, gotTitle, gotBody)
	}

	_, _, err = clitest.Execute(t, NewCmd(), "--notify", "resurrect", root)
	if err != nil {
		t.Fatalf("resurrect failed: %v", err)
	}
	if notifyCalls != 4 || !strings.Contains(gotTitle, "操作完成") || !strings.Contains(gotBody, "已复活") {
		t.Fatalf("unexpected resurrect notification: calls=%d title=%q body=%q", notifyCalls, gotTitle, gotBody)
	}
}
