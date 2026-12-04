package winfs

import (
	"errors"
	"fmt"
	"os"
	"path"
	"strings"

	corefs "github.com/woodfishhhh/obituary/internal/core/fs"
)

// darwinTrashJXAScript is a constant JavaScript for Automation snippet that
// receives the target path strictly through argv[0] — never via interpolation —
// and delegates to Foundation's NSFileManager trashItemAtURL:resultingItemURL:error:.
const darwinTrashJXAScript = `ObjC.import("Foundation");
function run(argv) {
  if (!argv || argv.length !== 1 || !argv[0]) {
    throw new Error("missing path argument");
  }
  var url = $.NSURL.fileURLWithPath(argv[0]);
  var out = Ref();
  var err = Ref();
  var ok = $.NSFileManager.defaultManager.trashItemAtURLResultingItemURLError(url, out, err);
  if (!ok) {
    var msg = err[0] ? ObjC.unwrap(err[0].localizedDescription) : "trash failed";
    throw new Error(msg);
  }
  return out[0] ? ObjC.unwrap(out[0].path) : "";
}`

// ErrDarwinNotRecycled means macOS refused to move the item to the Trash.
// Nothing was permanently deleted.
var ErrDarwinNotRecycled = errors.New("macOS would not move it to the Trash; nothing was deleted")

func darwinTrashCommandArgs(absPath string) ([]string, error) {
	if absPath == "" || !strings.HasPrefix(absPath, "/") || strings.ContainsRune(absPath, 0) {
		return nil, fmt.Errorf("invalid macOS Trash path %q: %w", absPath, corefs.ErrUnsafe)
	}
	return []string{"-l", "JavaScript", "-e", darwinTrashJXAScript, "--", absPath}, nil
}

func parseDarwinTrashOutput(stdout string) string {
	return strings.TrimSpace(stdout)
}

// isInsideDarwinTrash reports whether target overlaps ~/.Trash or a volume's
// /.Trashes directory so FileTomb never attempts to trash the Trash itself.
// Comparisons are case-insensitive to match default case-insensitive APFS volumes.
func isInsideDarwinTrash(target, home string) bool {
	clean := strings.ToLower(path.Clean(strings.ReplaceAll(target, `\`, "/")))
	if home != "" {
		userTrash := strings.ToLower(path.Clean(strings.ReplaceAll(home, `\`, "/") + "/.Trash"))
		if clean == userTrash || strings.HasPrefix(clean, userTrash+"/") || strings.HasPrefix(userTrash, clean+"/") {
			return true
		}
	}
	if clean == "/.trashes" || strings.HasPrefix(clean, "/.trashes/") {
		return true
	}
	if rest, ok := strings.CutPrefix(clean, "/volumes/"); ok {
		_, sub, hasSub := strings.Cut(rest, "/")
		if hasSub && (sub == ".trashes" || strings.HasPrefix(sub, ".trashes/")) {
			return true
		}
	}
	return false
}

func confirmDarwinRecycled(target, resulting string, trashErr error) error {
	_, statErr := os.Lstat(target)
	if errors.Is(statErr, os.ErrNotExist) {
		if trashErr != nil && resulting == "" {
			return trashErr
		}
		return nil
	}
	if statErr != nil {
		return fmt.Errorf("could not confirm the Trash move: %w", statErr)
	}
	if trashErr != nil {
		return trashErr
	}
	return ErrDarwinNotRecycled
}
