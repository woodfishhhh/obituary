package gui

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/woodfishhhh/obituary/internal/core/guard"
	"github.com/woodfishhhh/obituary/internal/winfs"
)

func TestSuggestedFoldersMergesWatchesAndFiltersGuardRefusals(t *testing.T) {
	a, root := fixture(t)
	userHome := filepath.Join(root, "user")
	t.Setenv("OBIT_USER_HOME", userHome)

	wechatFile := filepath.Join(userHome, "Documents", "WeChat Files", "wxid_demo", "FileStorage", "File")
	qqRecv := filepath.Join(userHome, "Documents", "Tencent Files", "12345", "FileRecv")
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
	watchReply, err := a.SetWatchApproved(wechatFile, "30d", "first-seen")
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
