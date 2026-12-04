package winfs

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	corefs "github.com/woodfishhhh/obituary/internal/core/fs"
)

func TestDarwinTrashCommandArgsUsesArgvWithoutInterpolation(t *testing.T) {
	tricky := `/Users/alice/Downloads/quote' " $(whoami) ` + "`id`" + ` --flag.txt`
	args, err := darwinTrashCommandArgs(tricky)
	if err != nil {
		t.Fatal(err)
	}
	if len(args) != 6 || args[0] != "-l" || args[1] != "JavaScript" || args[2] != "-e" || args[4] != "--" || args[5] != tricky {
		t.Fatalf("unexpected argv: %q", args)
	}
	if strings.Contains(args[3], "whoami") || strings.Contains(args[3], tricky) {
		t.Fatal("path was interpolated into JXA script")
	}
	for _, bad := range []string{"", "relative/file.txt", "/tmp/bad\x00name"} {
		if _, err := darwinTrashCommandArgs(bad); !errors.Is(err, corefs.ErrUnsafe) {
			t.Fatalf("darwinTrashCommandArgs(%q) = %v, want ErrUnsafe", bad, err)
		}
	}
}

func TestDarwinTrashOutputAndOverlapChecks(t *testing.T) {
	if got := parseDarwinTrashOutput("  /Users/alice/.Trash/report 2.pdf\n"); got != "/Users/alice/.Trash/report 2.pdf" {
		t.Fatalf("parseDarwinTrashOutput = %q", got)
	}
	for _, tc := range []struct {
		target, home string
		want         bool
	}{
		{"/Users/alice/.Trash", "/Users/alice", true},
		{"/Users/alice/.Trash/old.txt", "/Users/alice", true},
		{"/Users/alice/.trash/Old.txt", "/Users/alice", true},
		{"/Users/alice", "/Users/alice", true},
		{"/.Trashes/501/item", "/Users/alice", true},
		{"/.TRASHES/501/item", "/Users/alice", true},
		{"/Volumes/Ext/.Trashes/501/item", "/Users/alice", true},
		{"/volumes/Ext/.TRASHES/501/item", "/Users/alice", true},
		{"/Users/alice/Downloads/report.pdf", "/Users/alice", false},
		{"/Users/alice/.TrashCan/keep.txt", "/Users/alice", false},
	} {
		if got := isInsideDarwinTrash(tc.target, tc.home); got != tc.want {
			t.Fatalf("isInsideDarwinTrash(%q, %q) = %v, want %v", tc.target, tc.home, got, tc.want)
		}
	}
}

func TestConfirmDarwinRecycledVerifiesDiskState(t *testing.T) {
	dir := t.TempDir()
	existing := filepath.Join(dir, "still-there.txt")
	if err := os.WriteFile(existing, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(dir, "moved.txt")

	if err := confirmDarwinRecycled(missing, "/Users/alice/.Trash/moved.txt", nil); err != nil {
		t.Fatalf("confirmed missing file failed: %v", err)
	}
	if err := confirmDarwinRecycled(existing, "", nil); !errors.Is(err, ErrDarwinNotRecycled) {
		t.Fatalf("file still on disk got %v, want ErrDarwinNotRecycled", err)
	}
	sentinel := errors.New("volume does not support Trash")
	if err := confirmDarwinRecycled(existing, "", sentinel); !errors.Is(err, sentinel) {
		t.Fatalf("file still on disk with error got %v, want sentinel", err)
	}
	if err := confirmDarwinRecycled(missing, "", sentinel); !errors.Is(err, sentinel) {
		t.Fatalf("error without resulting path swallowed: %v", err)
	}
}
