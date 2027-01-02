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
		// On macOS, ~/Documents/WeChat Files is a Windows path and must NOT be probed.
		if err := os.MkdirAll(wechatFile, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(wechatFile, "win-only.pdf"), []byte("ignored"), 0o600); err != nil {
			t.Fatal(err)
		}
		wechatFile = filepath.Join(home, "Library", "Containers", "com.tencent.xinWeChat", "Data", "Library", "Application Support", "com.tencent.xinWeChat", "2.0b4.0.9", "acc_hash", "Message", "MessageTemp", "sess_hash", "File")
		qqFileRecv = filepath.Join(home, "Library", "Containers", "com.tencent.qq", "Data", "Library", "Application Support", "QQ", "nt_qq_12345", "nt_data", "File")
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
	// Real WeChat stores files inside YYYY-MM month subdirs (bounded 1-level scan).
	monthDir := filepath.Join(wechatFile, "2026-12")
	if err := os.MkdirAll(monthDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(monthDir, "month.bin"), make([]byte, 4096), 0o600); err != nil {
		t.Fatal(err)
	}
	// 2 levels deeper inside YYYY-MM must NOT be walked.
	deepDir := filepath.Join(monthDir, "extracted")
	if err := os.MkdirAll(deepDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(deepDir, "deep.bin"), make([]byte, 8192), 0o600); err != nil {
		t.Fatal(err)
	}
	// Non-YYYY-MM subdir in WeChat must NOT be walked.
	nonMonthDir := filepath.Join(wechatFile, "Misc")
	if err := os.MkdirAll(nonMonthDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nonMonthDir, "ignored.bin"), make([]byte, 2048), 0o600); err != nil {
		t.Fatal(err)
	}
	// Symlink/junction YYYY-MM subdir must be skipped.
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "leak.bin"), make([]byte, 16384), 0o600); err != nil {
		t.Fatal(err)
	}
	_ = createTestDirLink(t, filepath.Join(wechatFile, "2026-11"), outside)

	// New WeChat YYYY-MM month dir (zero top-level files).
	xmonthDir := filepath.Join(xwechatFile, "2026-12")
	if err := os.MkdirAll(xmonthDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(xmonthDir, "doc.docx"), []byte("1234567890"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(qqFileRecv, "archive.zip"), []byte("12345678"), 0o600); err != nil {
		t.Fatal(err)
	}
	// QQ subdir must NOT be walked (only WeChat YYYY-MM gets 1-level subdir scan).
	qqSub := filepath.Join(qqFileRecv, "2026-12")
	if err := os.MkdirAll(qqSub, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(qqSub, "nested.zip"), make([]byte, 1024), 0o600); err != nil {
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
	if wf.AppKey != "wechat" || wf.RecommendedDays != 30 || wf.RecommendedAge != "modified" || wf.FileCount != 2 || wf.TotalBytes != 5+4096 {
		t.Fatalf("unexpected wechat stats (must count 1-level YYYY-MM only): %+v", wf)
	}
	xwf := byPath[xwechatFile]
	if xwf.AppKey != "wechat" || xwf.RecommendedAge != "modified" || xwf.FileCount != 1 || xwf.TotalBytes != 10 {
		t.Fatalf("unexpected xwechat stats: %+v", xwf)
	}
	qf := byPath[qqFileRecv]
	if qf.ID != "qq-filerecv" || qf.AppKey != "qq" || qf.RecommendedAge != "first-seen" || qf.FileCount != 1 || qf.TotalBytes != 8 {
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
	iniPath := filepath.Join(iniDir, "3ebffe94.ini")

	// Reject UNC path in 3ebffe94.ini even when it aliases an existing local directory.
	xwechatBase := filepath.Join(customRoot, "xwechat_files")
	xwechatFile := filepath.Join(xwechatBase, "wxid_custom", "msg", "file")
	if err := os.MkdirAll(xwechatFile, 0o700); err != nil {
		t.Fatal(err)
	}
	uncPath := `\\localhost\` + strings.ToUpper(xwechatBase[:1]) + `$` + xwechatBase[2:]
	if err := os.WriteFile(iniPath, []byte(uncPath), 0o600); err != nil {
		t.Fatal(err)
	}
	uncGot, err := DiscoverSuggestedFolders(context.Background())
	if err != nil {
		t.Fatalf("DiscoverSuggestedFolders(UNC): %v", err)
	}
	if len(uncGot) != 0 {
		t.Fatalf("UNC path in 3ebffe94.ini must be rejected, got %+v", uncGot)
	}

	// Accept trailing xwechat_files and strip to parent.
	if err := os.WriteFile(iniPath, []byte("\xef\xbb\xbf"+xwechatBase+"\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := DiscoverSuggestedFolders(context.Background())
	if err != nil {
		t.Fatalf("DiscoverSuggestedFolders: %v", err)
	}
	if len(got) != 1 || got[0].Path != xwechatFile {
		t.Fatalf("expected custom xwechat_files path %q, got %+v", xwechatFile, got)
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
				recommendedAge:  "first-seen",
				root:            home,
				segments:        []string{"Downloads", "Telegram Desktop"},
				wildcardDepth:   -1,
			}}, nil
		},
		func(ctx context.Context, _, _ string) (int, int64, bool, error) {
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

func TestDiscoverSuggestedFoldersDarwinContainersAndCap(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS sandbox container layouts")
	}
	home := t.TempDir()
	t.Setenv("OBIT_USER_HOME", home)

	containers := filepath.Join(home, "Library", "Containers")
	wechat4 := filepath.Join(containers, "com.tencent.xinWeChat", "Data", "Documents", "xwechat_files", "wxid_mac4", "msg", "file")
	wechat4DB := filepath.Join(containers, "com.tencent.xinWeChat", "Data", "Documents", "xwechat_files", "wxid_mac4", "db_storage")
	qqLegacy := filepath.Join(containers, "com.tencent.qq", "Data", "Library", "Application Support", "QQ", "98765", "FileRecv")
	qqDB := filepath.Join(containers, "com.tencent.qq", "Data", "Library", "Application Support", "QQ", "nt_qq_98765", "nt_db")
	wecomMonth := filepath.Join(containers, "com.tencent.WeWorkMac", "Data", "Documents", "Profiles", "prof_01", "Caches", "Files", "2026-12")

	for _, dir := range []string{wechat4, wechat4DB, qqLegacy, qqDB, wecomMonth} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(wechat4, "deck.pdf"), make([]byte, 128), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wechat4DB, "message.sqlite3-wal"), []byte("db"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(qqLegacy, "demo.dmg"), make([]byte, 256), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wecomMonth, "spec.docx"), make([]byte, 512), 0o600); err != nil {
		t.Fatal(err)
	}

	// Create 60 WeChat 3.x session MessageTemp/<hash>/File folders to verify expansion cap.
	wechat3MsgTemp := filepath.Join(containers, "com.tencent.xinWeChat", "Data", "Library", "Application Support", "com.tencent.xinWeChat", "2.0b4.0.9", "acc01", "Message", "MessageTemp")
	for i := range 60 {
		sessFile := filepath.Join(wechat3MsgTemp, "sess_"+string(rune('a'+i/26))+string(rune('a'+i%26)), "File")
		if err := os.MkdirAll(sessFile, 0o700); err != nil {
			t.Fatal(err)
		}
	}

	got, err := DiscoverSuggestedFolders(context.Background())
	if err != nil {
		t.Fatalf("DiscoverSuggestedFolders: %v", err)
	}
	byPath := make(map[string]SuggestedFolder, len(got))
	wechat3Count := 0
	for _, f := range got {
		byPath[f.Path] = f
		if strings.Contains(f.Path, "MessageTemp") {
			wechat3Count++
		}
	}
	if wechat3Count != maxExpandedPathsPerCandidate {
		t.Fatalf("expected WeChat 3.x MessageTemp expansion capped at %d, got %d", maxExpandedPathsPerCandidate, wechat3Count)
	}
	if _, ok := byPath[wechat4]; !ok {
		t.Fatalf("missing WeChat 4.x container path %s", wechat4)
	}
	if _, ok := byPath[qqLegacy]; !ok {
		t.Fatalf("missing legacy QQ path %s", qqLegacy)
	}
	wecomRoot := filepath.Dir(wecomMonth)
	wf, ok := byPath[wecomRoot]
	if !ok || wf.AppKey != "wecom" || wf.FileCount != 1 || wf.TotalBytes != 512 {
		t.Fatalf("unexpected WeCom folder stats: ok=%v folder=%+v", ok, wf)
	}
}
