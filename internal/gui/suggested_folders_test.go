package gui

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/woodfishhhh/obituary/internal/core/guard"
	"github.com/woodfishhhh/obituary/internal/winfs"
)

func testWeChatAndQQDirs(userHome string) (wechatFile, wechatChatDB, qqRecv string) {
	if runtime.GOOS == "darwin" {
		containers := filepath.Join(userHome, "Library", "Containers")
		wechatFile = filepath.Join(containers, "com.tencent.xinWeChat", "Data", "Documents", "xwechat_files", "wxid_demo", "msg", "file")
		wechatChatDB = filepath.Join(containers, "com.tencent.xinWeChat", "Data", "Documents", "xwechat_files", "wxid_demo", "db_storage", "message_0.sqlite")
		qqRecv = filepath.Join(containers, "com.tencent.qq", "Data", "Library", "Application Support", "QQ", "nt_qq_12345", "nt_data", "File")
		return wechatFile, wechatChatDB, qqRecv
	}
	wechatFile = filepath.Join(userHome, "Documents", "WeChat Files", "wxid_demo", "FileStorage", "File")
	wechatChatDB = filepath.Join(userHome, "Documents", "WeChat Files", "wxid_demo", "Msg", "Multi", "MSG0.db")
	qqRecv = filepath.Join(userHome, "Documents", "Tencent Files", "12345", "FileRecv")
	return wechatFile, wechatChatDB, qqRecv
}

func TestSuggestedFoldersMergesWatchesAndFiltersGuardRefusals(t *testing.T) {
	a, root := fixture(t)
	userHome := filepath.Join(root, "user")
	t.Setenv("OBIT_USER_HOME", userHome)

	wechatFile, _, qqRecv := testWeChatAndQQDirs(userHome)
	telegram := filepath.Join(userHome, "Downloads", "Telegram Desktop")
	for _, dir := range []string{wechatFile, qqRecv, telegram} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(wechatFile, "doc.pdf"), []byte("1234"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Mark telegram as refused by Guard via Keep list.
	g := guard.DefaultGuard(a.deps.Service.Store.Home, telegram).WithCanonical(winfs.Canonical)
	a.deps.Service.Guard = g

	reply, err := a.SuggestedFolders()
	if err != nil {
		t.Fatalf("SuggestedFolders: %v", err)
	}
	if reply.Error != "" {
		t.Fatalf("unexpected error: %s", reply.Error)
	}
	if len(reply.Folders) != 2 {
		t.Fatalf("expected 2 folders (telegram refused by Guard), got %+v", reply.Folders)
	}
	for _, f := range reply.Folders {
		if f.AlreadyWatched {
			t.Fatalf("folder should not be watched yet: %+v", f)
		}
	}

	// Enable one-click policy via SetWatchApproved and confirm AlreadyWatched flips.
	watchReply, err := a.SetWatchApproved(wechatFile, "30d", "modified")
	if err != nil || watchReply.Error != "" {
		t.Fatalf("SetWatchApproved: %+v %v", watchReply, err)
	}
	reply, err = a.SuggestedFolders()
	if err != nil {
		t.Fatalf("SuggestedFolders after watch: %v", err)
	}
	watchedCount := 0
	for _, f := range reply.Folders {
		if f.Path == wechatFile {
			if !f.AlreadyWatched {
				t.Fatalf("expected %q to be marked AlreadyWatched", wechatFile)
			}
			watchedCount++
		}
		if f.Path == qqRecv && f.AlreadyWatched {
			t.Fatalf("expected %q to remain unwatched", qqRecv)
		}
	}
	if watchedCount != 1 {
		t.Fatalf("expected wechat folder in reply, got %+v", reply.Folders)
	}
}

func TestSuggestedFoldersAllowsNestedGitInsideReceiveArchive(t *testing.T) {
	a, root := fixture(t)
	userHome := filepath.Join(root, "user")
	t.Setenv("OBIT_USER_HOME", userHome)

	wechatFile, _, qqRecv := testWeChatAndQQDirs(userHome)
	// Received extracted repo inside a month folder must NOT hide WeChat or block QQ.
	nestedGit := filepath.Join(wechatFile, "2025-11", "demo", ".git")
	for _, dir := range []string{nestedGit, qqRecv} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	a.deps.Service.Guard = guard.DefaultGuard(a.deps.Service.Store.Home).WithCanonical(winfs.Canonical)

	reply, err := a.SuggestedFolders()
	if err != nil {
		t.Fatalf("SuggestedFolders: %v", err)
	}
	if len(reply.Folders) != 2 {
		t.Fatalf("expected both WeChat and QQ folders even with nested .git, got %+v", reply.Folders)
	}
}

func TestSuggestedFoldersExcludesNestedChildrenOfWatchedDownloads(t *testing.T) {
	a, root := fixture(t)
	userHome := filepath.Join(root, "user")
	t.Setenv("OBIT_USER_HOME", userHome)

	downloads := filepath.Join(userHome, "Downloads")
	telegram := filepath.Join(downloads, "Telegram Desktop")
	feishu := filepath.Join(downloads, "Feishu")
	_, _, qqRecv := testWeChatAndQQDirs(userHome)
	for _, dir := range []string{telegram, feishu, qqRecv} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	g := guard.DefaultGuard(a.deps.Service.Store.Home, downloads).WithCanonical(winfs.Canonical)
	g.WatchAllowed = []string{downloads}
	a.deps.Service.Guard = g

	watchReply, err := a.SetWatchApproved(downloads, "30d", "first-seen")
	if err != nil || watchReply.Error != "" {
		t.Fatalf("SetWatchApproved(downloads): %+v %v", watchReply, err)
	}

	reply, err := a.SuggestedFolders()
	if err != nil {
		t.Fatalf("SuggestedFolders: %v", err)
	}
	if len(reply.Folders) != 1 || reply.Folders[0].Path != qqRecv {
		t.Fatalf("expected only QQ (Downloads children must be excluded when Downloads is watched), got %+v", reply.Folders)
	}

	// Removing Downloads watch restores Telegram & Feishu as available.
	if _, err := a.RemoveWatch(downloads); err != nil {
		t.Fatalf("RemoveWatch: %v", err)
	}
	reply, err = a.SuggestedFolders()
	if err != nil {
		t.Fatalf("SuggestedFolders after RemoveWatch: %v", err)
	}
	if len(reply.Folders) != 3 {
		t.Fatalf("expected all 3 folders after removing Downloads watch, got %+v", reply.Folders)
	}
}

func TestSuggestedFoldersEmptyAndCancelledContext(t *testing.T) {
	a, _ := fixture(t)
	reply, err := a.SuggestedFolders()
	if err != nil || reply.Folders == nil || len(reply.Folders) != 0 {
		t.Fatalf("expected non-nil empty slice, got %+v err=%v", reply, err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	cancelledReply, err := a.suggestedFoldersContext(ctx)
	if err != nil || cancelledReply.Error != "" || cancelledReply.Folders == nil {
		t.Fatalf("cancelled context should degrade gracefully: %+v err=%v", cancelledReply, err)
	}
}
