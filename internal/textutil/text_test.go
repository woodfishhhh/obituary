package textutil

import (
	"testing"
	"time"

	"github.com/woodfishhhh/obituary/internal/sizeunit"
)

func TestCount(t *testing.T) {
	for n, want := range []string{"0 items", "1 item", "2 items"} {
		if got := Count(n, "item"); got != want {
			t.Errorf("Count(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestCountIrregularPlural(t *testing.T) {
	for n, want := range []string{"0 policies", "1 policy", "2 policies"} {
		if got := Count(n, "policy", "policies"); got != want {
			t.Fatalf("got %q want %q", got, want)
		}
	}
}

func TestDueIn(t *testing.T) {
	for _, tc := range []struct {
		left time.Duration
		want string
	}{
		{-time.Hour, "due"}, {0, "due"}, {time.Minute, "in 1m"},
	} {
		if got := DueIn(tc.left); got != tc.want {
			t.Errorf("DueIn(%s) = %q, want %q", tc.left, got, tc.want)
		}
	}
}

func TestBytes(t *testing.T) {
	for n, want := range map[int64]string{0: "0 B", 999: "999 B", 1000: "1.0 KB", 1500: "1.5 KB", 1_000_000: "1.0 MB", 5_000_000_000: "5.0 GB"} {
		if got := Bytes(n); got != want {
			t.Errorf("Bytes(%d) = %q, want %q", n, got, want)
		}
	}
	for n, want := range map[int64]string{0: "0 B", 1023: "1023 B", 1024: "1.0 KiB", 1536: "1.5 KiB", 1 << 20: "1.0 MiB", 5 << 30: "5.0 GiB"} {
		if got := BytesWith(n, sizeunit.MiB); got != want {
			t.Errorf("BytesWith(%d, MiB) = %q, want %q", n, got, want)
		}
	}
}
