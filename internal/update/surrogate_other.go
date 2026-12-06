//go:build !windows

package update

import (
	"context"
	"io"
)

func defaultReleaseShellSurrogate(context.Context, io.Writer) {}
