// Package sizeunit defines FileTomb's file-size display unit preference and
// provides the single byte-formatting implementation shared across CLI,
// desktop notifications, and lifecycle summaries.
package sizeunit

import (
	"fmt"
	"os"
	"strings"
)

// Unit selects the radix and unit labels used when formatting human-readable
// file sizes.
type Unit string

const (
	// MB formats sizes with decimal SI powers of 1000 (B, KB, MB, GB, TB, PB, EB).
	MB Unit = "mb"
	// MiB formats sizes with binary IEC powers of 1024 (B, KiB, MiB, GiB, TiB, PiB, EiB).
	MiB Unit = "mib"
)

// EnvVar overrides [ui] size_unit for a single process.
const EnvVar = "OBIT_SIZE_UNIT"

var (
	decimalUnits = [...]string{"B", "KB", "MB", "GB", "TB", "PB", "EB"}
	binaryUnits  = [...]string{"B", "KiB", "MiB", "GiB", "TiB", "PiB", "EiB"}
)

// Parse normalizes a size-unit name or alias into a canonical Unit.
func Parse(raw string) (Unit, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "mb", "decimal", "si", "1000":
		return MB, true
	case "mib", "binary", "iec", "1024":
		return MiB, true
	default:
		return "", false
	}
}

// Valid reports whether raw names a supported display size unit or alias.
func Valid(raw string) bool {
	_, ok := Parse(raw)
	return ok
}

// Resolve applies FileTomb's shared size-unit precedence: OBIT_SIZE_UNIT, then
// the configured setting, then the default decimal unit (MB).
func Resolve(setting string) Unit {
	return ResolveWith(setting, os.Getenv)
}

// ResolveWith is the injectable form of Resolve for tests.
func ResolveWith(setting string, getenv func(string) string) Unit {
	if getenv != nil {
		if raw := strings.TrimSpace(getenv(EnvVar)); raw != "" {
			if unit, ok := Parse(raw); ok {
				return unit
			}
			return MB
		}
	}
	if unit, ok := Parse(setting); ok {
		return unit
	}
	return MB
}

// Format renders n bytes using unit's radix and labels. Negative counts clamp
// to "0 B". Rounding uses exact integer half-up arithmetic and promotes
// values that round to the next radix boundary (e.g. 999950 B -> "1.0 MB").
func Format(n int64, unit Unit) string {
	if n <= 0 {
		return "0 B"
	}
	base := uint64(1000)
	units := &decimalUnits
	if unit == MiB {
		base = 1024
		units = &binaryUnits
	}
	un := uint64(n)
	if un < base {
		return fmt.Sprintf("%d B", un)
	}
	div, exp := base, 1
	for exp < len(units)-1 && un/div >= base {
		div *= base
		exp++
	}
	whole := un / div
	rem := un % div
	frac := (rem*10 + div/2) / div
	if frac == 10 {
		whole++
		frac = 0
	}
	if whole >= base && exp < len(units)-1 {
		whole = 1
		frac = 0
		exp++
	}
	return fmt.Sprintf("%d.%d %s", whole, frac, units[exp])
}
