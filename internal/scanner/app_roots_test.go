package scanner

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestScanAppRootsWeChatMonthLimitAndChatDBExclusion(t *testing.T) {
	root := t.TempDir()
	wechatRoot := filepath.Join(root, "WeChat Files", "wxid_demo", "FileStorage", "File")
	qqRoot := filepath.Join(root, "Tencent Files", "10001", "FileRecv")
	downloads := filepath.Join(root, "Downloads")
	telegramRoot := filepath.Join(downloads, "Telegram Desktop")

	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	old40 := now.Add(-40 * 24 * time.Hour)
	old20 := now.Add(-20 * 24 * time.Hour)
	fresh := now.Add(-1 * 24 * time.Hour)

	// WeChat valid candidates:
	// - YYYY-MM old file (>= 10 MiB, >= 30d)
	// - YYYY-MM fresh extracted archive (>= 1 MiB + non-empty sibling dir)
	wechatOldVideo := filepath.Join(wechatRoot, "2026-10", "meeting-clip.mp4")
	wechatExtractedZip := filepath.Join(wechatRoot, "2026-11", "design-pack.zip")
	createAgedFile(t, wechatOldVideo, 20<<20, old40)
	createAgedFile(t, wechatExtractedZip, 2<<20, fresh)
	createAgedFile(t, filepath.Join(wechatRoot, "2026-11", "design-pack", "spec.txt"), 64, fresh)

	// WeChat must NEVER surface:
	// - chat database extensions (.db, .db-wal, .sqlite, .dat)
	// - nested files inside YYYY-MM/sub/ (beyond 1-layer YYYY-MM bound)
	// - non-YYYY-MM subdirs (like Msg or arbitrary folder)
	createAgedFile(t, filepath.Join(wechatRoot, "2026-10", "MSG0.db"), 200<<20, old40)
	createAgedFile(t, filepath.Join(wechatRoot, "2026-10", "MSG0.db-wal"), 50<<20, old40)
	createAgedFile(t, filepath.Join(wechatRoot, "2026-10", "cache.sqlite"), 80<<20, old40)
	createAgedFile(t, filepath.Join(wechatRoot, "2026-10", "image.dat"), 80<<20, old40)
	createAgedFile(t, filepath.Join(wechatRoot, "2026-10", "nested", "deep.mkv"), 150<<20, old40)
	createAgedFile(t, filepath.Join(wechatRoot, "Msg", "history.mkv"), 150<<20, old40)
	createAgedFile(t, filepath.Join(wechatRoot, "2026-13", "bad-month.mkv"), 150<<20, old40)
	createAgedFile(t, filepath.Join(wechatRoot, "2026-11", "design-pack", "inside.exe"), 30<<20, old40)

	// QQ FileRecv valid candidate + blocked DB subdirs & SQLite journals.
	qqInstaller := filepath.Join(qqRoot, "old-tool.exe")
	createAgedFile(t, qqInstaller, 15<<20, old20)
	createAgedFile(t, filepath.Join(qqRoot, "db_storage", "chat.mkv"), 200<<20, old40)
	createAgedFile(t, filepath.Join(qqRoot, "nt_db", "chat.mkv"), 200<<20, old40)
	createAgedFile(t, filepath.Join(qqRoot, "tdata", "session.mkv"), 200<<20, old40)
	createAgedFile(t, filepath.Join(qqRoot, "xwechat_files", "leak.mkv"), 200<<20, old40)
	createAgedFile(t, filepath.Join(qqRoot, "msg.db"), 200<<20, old40)
	createAgedFile(t, filepath.Join(qqRoot, "chat.sqlite-journal"), 200<<20, old40)
	createAgedFile(t, filepath.Join(qqRoot, "chat.sqlite3-wal"), 200<<20, old40)
	createAgedFile(t, filepath.Join(qqRoot, "chat.sqlite3-shm"), 200<<20, old40)
	createAgedFile(t, filepath.Join(qqRoot, "chat.sqlite3-journal"), 200<<20, old40)

	// Telegram Desktop inside Downloads must be attributed to app:telegram without duplication.
	tgVideo := filepath.Join(telegramRoot, "demo-recording.mp4")
	createAgedFile(t, tgVideo, 120<<20, old20)

	// Symlinked YYYY-MM dir in WeChat must not be followed.
	outside := filepath.Join(root, "OutsideMonth")
	createAgedFile(t, filepath.Join(outside, "escape.mkv"), 200<<20, old40)
	_ = os.Symlink(outside, filepath.Join(wechatRoot, "2026-09"))

	rep := Scan(context.Background(), Options{
		DownloadsDir: downloads,
		AppRoots: []AppRoot{
			{Path: wechatRoot, AppKey: "wechat"},
			{Path: qqRoot, AppKey: "qq"},
			{Path: telegramRoot, AppKey: "telegram"},
		},
		Now: func() time.Time { return now },
	})

	got := byPath(rep.Items)
	if len(got) != 4 {
		t.Fatalf("expected 4 app candidates, got %d: %+v", len(got), rep.Items)
	}

	check := func(path, wantSource, wantAppKey, wantReason string) {
		t.Helper()
		it, ok := got[filepath.Clean(path)]
		if !ok {
			t.Fatalf("missing candidate %s in %+v", path, rep.Items)
		}
		if it.Category != CategoryApp || it.Source != wantSource || it.AppKey != wantAppKey || it.Reason != wantReason {
			t.Fatalf("%s = %+v, want cat=%s source=%s appKey=%s reason=%q",
				path, it, CategoryApp, wantSource, wantAppKey, wantReason)
		}
	}

	check(wechatOldVideo, "app:wechat", "wechat", "")
	check(wechatExtractedZip, "app:wechat", "wechat", ReasonExtractedArchive)
	check(qqInstaller, "app:qq", "qq", "")
	check(tgVideo, "app:telegram", "telegram", "")

	if rep.Categories[CategoryApp].Count != 4 {
		t.Fatalf("CategoryApp count = %d, want 4", rep.Categories[CategoryApp].Count)
	}
}
