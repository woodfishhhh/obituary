package sizeunit

import (
	"math"
	"math/rand/v2"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestParseAndResolve(t *testing.T) {
	for _, raw := range []string{"mb", "MB", " decimal ", "SI", "1000"} {
		if got, ok := Parse(raw); !ok || got != MB {
			t.Fatalf("Parse(%q) = (%q, %v), want (%q, true)", raw, got, ok, MB)
		}
	}
	for _, raw := range []string{"mib", "MiB", " binary ", "IEC", "1024"} {
		if got, ok := Parse(raw); !ok || got != MiB {
			t.Fatalf("Parse(%q) = (%q, %v), want (%q, true)", raw, got, ok, MiB)
		}
	}
	for _, bad := range []string{"", "kb", "gb", "auto", "2000", "invalid"} {
		if got, ok := Parse(bad); ok || got != "" {
			t.Fatalf("Parse(%q) = (%q, %v), want invalid", bad, got, ok)
		}
	}
	env := map[string]string{EnvVar: "binary"}
	if got := ResolveWith("mb", func(k string) string { return env[k] }); got != MiB {
		t.Fatalf("env override failed: got %q", got)
	}
	env[EnvVar] = "nonsense"
	if got := ResolveWith("mib", func(k string) string { return env[k] }); got != MB {
		t.Fatalf("invalid env should fall back to MB, got %q", got)
	}
	env[EnvVar] = ""
	if got := ResolveWith("mib", func(k string) string { return env[k] }); got != MiB {
		t.Fatalf("setting mib failed: got %q", got)
	}
	if got := ResolveWith("", func(k string) string { return env[k] }); got != MB {
		t.Fatalf("default unit failed: got %q", got)
	}
}

func TestFormatBoundariesAndNegatives(t *testing.T) {
	cases := []struct {
		n       int64
		wantMB  string
		wantMiB string
	}{
		{math.MinInt64, "0 B", "0 B"},
		{-1024, "0 B", "0 B"},
		{-1, "0 B", "0 B"},
		{0, "0 B", "0 B"},
		{1, "1 B", "1 B"},
		{999, "999 B", "999 B"},
		{1000, "1.0 KB", "1000 B"},
		{1023, "1.0 KB", "1023 B"},
		{1024, "1.0 KB", "1.0 KiB"},
		{1500, "1.5 KB", "1.5 KiB"},
		{1536, "1.5 KB", "1.5 KiB"},
		{999_949, "999.9 KB", "976.5 KiB"},
		{999_950, "1.0 MB", "976.5 KiB"},
		{1_000_000, "1.0 MB", "976.6 KiB"},
		{1_048_524, "1.0 MB", "1023.9 KiB"},
		{1_048_525, "1.0 MB", "1.0 MiB"},
		{1 << 20, "1.0 MB", "1.0 MiB"},
		{540_500_000, "540.5 MB", "515.5 MiB"},
		{566_755_328, "566.8 MB", "540.5 MiB"},
		{5_000_000_000, "5.0 GB", "4.7 GiB"},
		{5 << 30, "5.4 GB", "5.0 GiB"},
		{1 << 40, "1.1 TB", "1.0 TiB"},
		{1 << 50, "1.1 PB", "1.0 PiB"},
		{1 << 60, "1.2 EB", "1.0 EiB"},
		{math.MaxInt64, "9.2 EB", "8.0 EiB"},
	}
	for _, tc := range cases {
		if got := Format(tc.n, MB); got != tc.wantMB {
			t.Errorf("Format(%d, MB) = %q, want %q", tc.n, got, tc.wantMB)
		}
		if got := Format(tc.n, MiB); got != tc.wantMiB {
			t.Errorf("Format(%d, MiB) = %q, want %q", tc.n, got, tc.wantMiB)
		}
	}
}

func TestFormatInvariantsAndMonotonicity(t *testing.T) {
	decimalRE := regexp.MustCompile(`^(?:[0-9]{1,3} B|[1-9][0-9]{0,2}\.[0-9] (?:KB|MB|GB|TB|PB|EB))$`)
	binaryRE := regexp.MustCompile(`^(?:[0-9]{1,4} B|[1-9][0-9]{0,3}\.[0-9] (?:KiB|MiB|GiB|TiB|PiB|EiB))$`)
	samples := collectMonotonicSamples()
	for _, tc := range []struct {
		unit  Unit
		base  float64
		units []string
		re    *regexp.Regexp
	}{
		{MB, 1000, decimalUnits[:], decimalRE},
		{MiB, 1024, binaryUnits[:], binaryRE},
	} {
		prev := -1.0
		for _, n := range samples {
			got := Format(n, tc.unit)
			if !tc.re.MatchString(got) {
				t.Fatalf("Format(%d, %s) = %q violated format invariant", n, tc.unit, got)
			}
			val := parseFormattedMagnitude(t, got, tc.base, tc.units)
			if val+1e-9 < prev {
				t.Fatalf("non-monotonic Format(%d, %s) = %q (%.6f < %.6f)", n, tc.unit, got, val, prev)
			}
			prev = val
		}
	}
}

func collectMonotonicSamples() []int64 {
	samples := []int64{math.MinInt64, -100, -1, 0, 1, 999, 1000, 1023, 1024, 999_949, 999_950, 1_048_524, 1_048_525, math.MaxInt64}
	rng := rand.New(rand.NewPCG(65, 2026))
	for range 256 {
		shift := uint(rng.IntN(63))
		base := int64(1) << shift
		samples = append(samples, base-1, base, rng.Int64N(math.MaxInt64))
	}
	slices.Sort(samples)
	return slices.Compact(samples)
}

func parseFormattedMagnitude(t *testing.T, s string, base float64, units []string) float64 {
	t.Helper()
	numStr, suffix, ok := strings.Cut(s, " ")
	if !ok {
		t.Fatalf("missing space in %q", s)
	}
	num, err := strconv.ParseFloat(numStr, 64)
	if err != nil {
		t.Fatalf("bad number in %q: %v", s, err)
	}
	idx := slices.Index(units, suffix)
	if idx < 0 {
		t.Fatalf("unexpected suffix in %q", s)
	}
	return num * math.Pow(base, float64(idx))
}
