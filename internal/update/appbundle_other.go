//go:build !darwin

package update

import (
	"context"
	"errors"
	"io"
)

func extractMacDMG(context.Context, io.Writer, string, string) error {
	return errors.New("macOS disk image extraction is only supported on macOS")
}
