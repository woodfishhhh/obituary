//go:build (darwin && !desktop) || (linux && !desktop)

package tray

import (
	"errors"
	"io"
	"log"
	"testing"

	corefs "github.com/woodfishhhh/obituary/internal/core/fs"
)

func TestTrayUnsupportedWithoutDesktopBuildTag(t *testing.T) {
	err := Run(nil, log.New(io.Discard, "", 0))
	if !errors.Is(err, corefs.ErrUnsupported) {
		t.Fatalf("Run without desktop tag = %v, want ErrUnsupported", err)
	}
}
