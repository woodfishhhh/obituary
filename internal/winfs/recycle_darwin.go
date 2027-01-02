//go:build darwin

package winfs

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	corefs "github.com/woodfishhhh/obituary/internal/core/fs"
	"github.com/woodfishhhh/obituary/internal/userdirs"
)

// Recycle moves path to the macOS Trash after verifying it still matches want.
// Directories always use FileTomb's verifiable graveyard. Failures leave the
// original file intact for retry and never fall back to permanent deletion.
func (fs FS) Recycle(path string, want corefs.Identity) error {
	if strings.TrimSpace(path) == "" {
		return fmt.Errorf("empty path cannot be moved to Trash: %w", corefs.ErrUnsafe)
	}
	canonical, err := Canonical(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return corefs.ErrNotFound
		}
		return err
	}
	home, _ := userdirs.Home()
	if home != "" {
		if realHome, err := filepath.EvalSymlinks(home); err == nil {
			home = realHome
		}
	}
	if isInsideDarwinTrash(canonical, home) {
		return fmt.Errorf("source overlaps macOS Trash: %w", corefs.ErrUnsafe)
	}
	got, mode, err := fs.Inspect(canonical)
	if err != nil {
		return err
	}
	if mode.IsDir() {
		return fmt.Errorf("directories require the FileTomb graveyard: %w", corefs.ErrUnsafe)
	}
	if !want.Matches(got) {
		return fmt.Errorf("%s is no longer the tracked object: %w", canonical, corefs.ErrUnsafe)
	}
	resulting, trashErr := trashDarwinItem(canonical)
	return confirmDarwinRecycled(canonical, resulting, trashErr)
}
