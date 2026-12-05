package userdirs

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestDiscoverSuggestedFoldersExcludesChatDBsAndIdentifiesReceiveDirs(t *testing.T) {
	home := t.TempDir()
	t.Setenv("OBIT_USER_HOME", home)

	docs := filepath.Join(home, "Documents")
	downloads := filepath.Join(home, "Downloads")
	videos := filepath.Join(home, "Videos")
	if runtime.GOOS == "darwin" {
		videos = filepath.Join(home, "Movies")
	}

	// Excluded WeChat / QQ chat DBs, configs, caches, and containers.
	excluded := []string{
		filepath.Join(docs, "WeChat Files", "wxid_demo", "Msg"),
		filepath.Join(docs, "WeChat Files", "wxid_demo", "Config"),
		filepath.Join(docs, "WeChat Files", "wxid_demo", "Image"),
		filepath.Join(docs, "WeChat Files", "wxid_demo", "FileStorage", "Cache"),
		filepath.Join(docs, "WeChat Files", "All Users", "FileStorage", "File"),
		filepath.Join(docs, "WeChat Files", "Applet", "FileStorage", "File"),
		filepath.Join(docs, "xwechat_files", "wxid_demo", "db_storage"),
		filepath.Join(docs, "xwechat_files", "wxid_demo", "msg", "attach"),
		filepath.Join(docs, "Tencent Files", "12345", "nt_db"),
		filepath.Join(docs, "Tencent Files", "12345", "Image"),
	}
	for _, dir := range excluded {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "chat.db"), []byte("secret-db"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	// Allowed receive/download subdirectories.
	wechatFile := filepath.Join(docs, "WeChat Files", "wxid_demo", "FileStorage", "File")
	xwechatFile := filepath.Join(docs, "xwechat_files", "wxid_demo", "msg", "file")
	qqFileRecv := filepath.Join(docs, "Tencent Files", "12345", "FileRecv")
	captures := filepath.Join(videos, "Captures")
	if runtime.GOOS == "darwin" {
		captures = filepath.Join(videos, "Screen Recordings")
	}
	telegram := filepath.Join(downloads, "Telegram Desktop")
	feishu := filepath.Join(downloads, "Feishu")

	for _, dir := range []string{wechatFile, xwechatFile, qqFileRecv, captures, telegram, feishu} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(wechatFile, "report.pdf"), []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Nested file must not be recursively walked by shallow stat.
	nestedDir := filepath.Join(wechatFile, "2026-12")
	if err := os.MkdirAll(nestedDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nestedDir, "nested.bin"), make([]byte, 4096), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(qqFileRecv, "archive.zip"), []byte("12345678"), 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := DiscoverSuggestedFolders(context.Background())
	if err != nil {
		t.Fatalf("DiscoverSuggestedFolders: %v", err)
	}

	byPath := make(map[string]SuggestedFolder, len(got))
	for _, f := range got {
		if strings.Contains(f.ID, "wxid") || strings.Contains(f.ID, "12345") {
			t.Fatalf("suggested folder ID leaked account identifier: %q", f.ID)
		}
		if strings.HasSuffix(f.Path, "Msg") || strings.Contains(f.Path, "db_storage") || strings.Contains(f.Path, "nt_db") {
			t.Fatalf("chat database directory must be excluded: %q", f.Path)
		}
		byPath[f.Path] = f
	}

	wantPaths := []string{wechatFile, xwechatFile, qqFileRecv, captures, telegram, feishu}
	if len(byPath) != len(wantPaths) {
		t.Fatalf("got %d folders (%+v), want %d (%v)", len(byPath), got, len(wantPaths), wantPaths)
	}
	for _, p := range wantPaths {
		if _, ok := byPath[p]; !ok {
			t.Fatalf("missing expected folder %q in %+v", p, got)
		}
	}

	wf := byPath[wechatFile]
	if wf.AppKey != "wechat" || wf.RecommendedDays != 30 || wf.FileCount != 1 || wf.TotalBytes != 5 {
		t.Fatalf("unexpected wechat stats (must be shallow): %+v", wf)
	}
	qf := byPath[qqFileRecv]
	if qf.ID != "qq-filerecv" || qf.AppKey != "qq" || qf.FileCount != 1 || qf.TotalBytes != 8 {
		t.Fatalf("unexpected qq stats: %+v", qf)
	}
}

func TestDiscoverSuggestedFoldersWindowsCustomWeChatConfig(t *testing.T) {
	windowsDirectoryTest(t, "3ebffe94.ini is Windows-specific")
	home := t.TempDir()
	customRoot := t.TempDir()
	t.Setenv("OBIT_USER_HOME", home)

	iniDir := filepath.Join(home, "AppData", "Roaming", "Tencent", "WeChat", "All Users", "config")
	if err := os.MkdirAll(iniDir, 0o700); err != nil {
		t.Fatal(err)
	}
	customWeChatFile := filepath.Join(customRoot, "WeChat Files", "wxid_custom", "FileStorage", "File")
	if err := os.MkdirAll(customWeChatFile, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(iniDir, "3ebffe94.ini"), []byte("\xef\xbb\xbf"+customRoot+"\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := DiscoverSuggestedFolders(context.Background())
	if err != nil {
		t.Fatalf("DiscoverSuggestedFolders: %v", err)
	}
	if len(got) != 1 || got[0].Path != customWeChatFile {
		t.Fatalf("expected custom WeChat Files path %q, got %+v", customWeChatFile, got)
	}
}

func TestDiscoverSuggestedFoldersRejectsSymlinkAndJunctionEscapes(t *testing.T) {
	home := t.TempDir()
	outside := t.TempDir()
	t.Setenv("OBIT_USER_HOME", home)

	docs := filepath.Join(home, "Documents")
	downloads := filepath.Join(home, "Downloads")
	if err := os.MkdirAll(filepath.Join(docs, "WeChat Files", "wxid_real", "FileStorage"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(downloads, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(outside, "FileStorage", "File"), 0o700); err != nil {
		t.Fatal(err)
	}

	leafLink := filepath.Join(docs, "WeChat Files", "wxid_real", "FileStorage", "File")
	interLink := filepath.Join(docs, "WeChat Files", "wxid_escape")
	dlLink := filepath.Join(downloads, "Telegram Desktop")

	createdAny := false
	for _, pair := range [][2]string{
		{leafLink, outside},
		{interLink, outside},
		{dlLink, outside},
	} {
		if createTestDirLink(t, pair[0], pair[1]) {
			createdAny = true
		}
	}
	if !createdAny {
		t.Skip("directory links cannot be created in this environment")
	}

	got, err := DiscoverSuggestedFolders(context.Background())
	if err != nil {
		t.Fatalf("DiscoverSuggestedFolders: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("symlink/junction escape was not rejected: %+v", got)
	}
}

func TestDiscoverSuggestedFoldersRespectsTimeoutAndSkipsGit(t *testing.T) {
	home := t.TempDir()
	t.Setenv("OBIT_USER_HOME", home)

	dl := filepath.Join(home, "Downloads", "Telegram Desktop")
	if err := os.MkdirAll(filepath.Join(dl, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	got, err := DiscoverSuggestedFolders(context.Background())
	if err != nil || len(got) != 0 {
		t.Fatalf("expected .git folder to be skipped, got=%+v err=%v", got, err)
	}

	cancelledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := DiscoverSuggestedFolders(cancelledCtx); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}

	// Simulate slow directory stat exceeding timeout.
	timeoutCtx, tcancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer tcancel()
	start := time.Now()
	_, err = discoverSuggestedFolders(
		timeoutCtx,
		func(context.Context) ([]probeCandidate, error) {
			return []probeCandidate{{
				baseID:          "telegram",
				appKey:          "telegram",
				recommendedDays: 30,
				root:            home,
				segments:        []string{"Downloads", "Telegram Desktop"},
				wildcardDepth:   -1,
			}}, nil
		},
		func(ctx context.Context, _ string) (int, int64, bool, error) {
			<-ctx.Done()
			return 0, 0, false, ctx.Err()
		},
	)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected DeadlineExceeded, got %v", err)
	}
	if elapsed := time.Since(start); elapsed > 500*time.Millisecond {
		t.Fatalf("probe took too long to abort on timeout: %v", elapsed)
	}
}

func createTestDirLink(t *testing.T, linkPath, target string) bool {
	t.Helper()
	if err := os.Symlink(target, linkPath); err == nil {
		return true
	}
	if runtime.GOOS == "windows" {
		if err := exec.Command("cmd", "/c", "mklink", "/J", linkPath, target).Run(); err == nil {
			return true
		}
	}
	return false
}
