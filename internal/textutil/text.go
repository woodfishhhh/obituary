// Package textutil shares small English display conventions across CLI and hooks.
package textutil

import (
	"fmt"
	"time"

	"github.com/woodfishhhh/obituary/internal/core/lifespan"
	"github.com/woodfishhhh/obituary/internal/sizeunit"
)

// Count formats a count, optionally accepting an irregular plural.
func Count(n int, noun string, plural ...string) string {
	if n != 1 {
		if len(plural) > 0 {
			noun = plural[0]
		} else {
			noun += "s"
		}
	}
	return fmt.Sprintf("%d %s", n, noun)
}

func DueIn(left time.Duration) string {
	if left <= 0 {
		return "due"
	}
	return "in " + lifespan.FormatRemaining(left)
}

// Bytes formats a size with FileTomb's default decimal units, such as "1.5 MB".
func Bytes(n int64) string {
	return sizeunit.Format(n, sizeunit.MB)
}

// BytesWith formats a size using the requested display unit.
func BytesWith(n int64, unit sizeunit.Unit) string {
	return sizeunit.Format(n, unit)
}
