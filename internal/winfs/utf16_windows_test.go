package winfs

import (
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode/utf16"
	"unicode/utf8"
	"unsafe"

	corefs "github.com/woodfishhhh/obituary/internal/core/fs"
	"golang.org/x/sys/windows"
)

func TestDecodeUTF16StrictBoundaries(t *testing.T) {
	t.Parallel()
	testDecodeUTF16StrictValid(t)
	testDecodeUTF16StrictInvalid(t)
}

func testDecodeUTF16StrictValid(t *testing.T) {
	valid := []struct {
		name  string
		units []uint16
		want  string
	}{
		{"empty", nil, ""},
		{"ascii", []uint16{'a', '.', 'j', 's'}, "a.js"},
		{"literal_fffd", []uint16{'a', 0xFFFD, '.', 'h', 'm', 'r', '-', '0', '.', 'j', 's'}, "a\uFFFD.hmr-0.js"},
		{"multiple_fffd", []uint16{0xFFFD, 0xFFFD, 'x', 0xFFFD}, "\uFFFD\uFFFDx\uFFFD"},
		{"valid_surrogate_pair_emoji", []uint16{0xD83E, 0xDEA6, '.', 'j', 's'}, "🪦.js"},
		{"min_surrogate_pair", []uint16{0xD800, 0xDC00}, "\U00010000"},
		{"max_surrogate_pair", []uint16{0xDBFF, 0xDFFF}, "\U0010FFFF"},
		{"mixed_fffd_and_surrogate_pair", []uint16{0xFFFD, 0xD83D, 0xDE00, 0xFFFD}, "\uFFFD😀\uFFFD"},
		{"noncharacters_fffe_ffff", []uint16{0xFFFE, 0xFFFF}, "\uFFFE\uFFFF"},
	}
	for _, tc := range valid {
		t.Run("valid/"+tc.name, func(t *testing.T) {
			got, err := decodeUTF16Strict(tc.units)
			if err != nil {
				t.Fatalf("decodeUTF16Strict(%x) err = %v, want nil", tc.units, err)
			}
			if got != tc.want {
				t.Fatalf("decodeUTF16Strict(%x) = %q, want %q", tc.units, got, tc.want)
			}
		})
	}
}

func testDecodeUTF16StrictInvalid(t *testing.T) {
	invalid := []struct {
		name  string
		units []uint16
	}{
		{"lone_high_only", []uint16{0xD800}},
		{"lone_high_max", []uint16{0xDBFF}},
		{"lone_high_before_ascii", []uint16{'a', 0xD800, '.', 'j', 's'}},
		{"lone_high_at_end", []uint16{'a', 0xD83D}},
		{"lone_low_only", []uint16{0xDC00}},
		{"lone_low_max", []uint16{0xDFFF}},
		{"lone_low_in_middle", []uint16{'a', 0xDC00, '.', 'j', 's'}},
		{"reversed_surrogate_pair", []uint16{0xDC00, 0xD800}},
		{"high_high_low", []uint16{0xD800, 0xD800, 0xDC00}},
		{"high_low_low", []uint16{0xD800, 0xDC00, 0xDC00}},
		{"fffd_plus_lone_high", []uint16{0xFFFD, 0xD800}},
		{"embedded_nul_only", []uint16{0}},
		{"embedded_nul_middle", []uint16{'a', 0, 'b'}},
	}
	for _, tc := range invalid {
		t.Run("invalid/"+tc.name, func(t *testing.T) {
			got, err := decodeUTF16Strict(tc.units)
			if !errors.Is(err, corefs.ErrUnsafe) {
				t.Fatalf("decodeUTF16Strict(%x) = (%q, %v), want ErrUnsafe", tc.units, got, err)
			}
		})
	}
}

func refValidUTF16NoNUL(units []uint16) bool {
	for i := 0; i < len(units); i++ {
		u := units[i]
		if u == 0 {
			return false
		}
		if utf16.IsSurrogate(rune(u)) {
			if u > 0xDBFF || i+1 >= len(units) {
				return false
			}
			low := units[i+1]
			if low < 0xDC00 || low > 0xDFFF {
				return false
			}
			i++
		}
	}
	return true
}

func randomValidRunes(rng *rand.Rand) []rune {
	n := rng.IntN(32)
	out := make([]rune, n)
	for i := range n {
		switch rng.IntN(6) {
		case 0:
			out[i] = utf8.RuneError // literal U+FFFD
		case 1:
			out[i] = rune('a' + rng.IntN(26))
		case 2:
			out[i] = rune(0x4E00 + rng.IntN(0x100)) // BMP CJK
		case 3:
			out[i] = rune(0x10000 + rng.IntN(0x100000)) // supplementary plane (surrogate pair)
		case 4:
			out[i] = rune(1 + rng.IntN(0xD7FE)) // arbitrary non-NUL low BMP
		default:
			out[i] = rune(0xE000 + rng.IntN(0x2000)) // high BMP (including U+FFFD..U+FFFF)
		}
	}
	return out
}

// Property: decodeUTF16Strict accepts every valid UTF-16 sequence without NUL
// (including literal U+FFFD and supplementary surrogate pairs) with lossless
// UTF-16 -> UTF-8 -> UTF-16 round-trip, and rejects every sequence containing
// an unpaired UTF-16 surrogate or embedded NUL with corefs.ErrUnsafe.
func TestPropertyDecodeUTF16StrictBijectionAndSurrogateRejection(t *testing.T) {
	t.Parallel()
	rng := rand.New(rand.NewPCG(0xfffd2026, 0xd800dfff))
	assertValidUTF16RoundTrips(t, rng)
	assertCorruptedUTF16Rejected(t, rng)
	assertRandomUTF16MatchesRef(t, rng)
}

func assertValidUTF16RoundTrips(t *testing.T, rng *rand.Rand) {
	t.Helper()
	for range 2000 {
		runes := randomValidRunes(rng)
		units := utf16.Encode(runes)
		got, err := decodeUTF16Strict(units)
		if err != nil {
			t.Fatalf("valid UTF-16 %x rejected: %v", units, err)
		}
		if !utf8.ValidString(got) {
			t.Fatalf("decodeUTF16Strict(%x) produced invalid UTF-8: %q", units, got)
		}
		roundTrip := utf16.Encode([]rune(got))
		if !slices.Equal(roundTrip, units) {
			t.Fatalf("round-trip mismatch: in=%x out=%x", units, roundTrip)
		}
		winZ, err := windows.UTF16FromString(got)
		if err != nil {
			t.Fatalf("windows.UTF16FromString(%q): %v", got, err)
		}
		if !slices.Equal(winZ[:len(winZ)-1], units) {
			t.Fatalf("Win32 UTF-16 mismatch: in=%x win=%x", units, winZ)
		}
	}
}

func assertCorruptedUTF16Rejected(t *testing.T, rng *rand.Rand) {
	t.Helper()
	for range 2000 {
		runes := randomValidRunes(rng)
		split := rng.IntN(len(runes) + 1)
		left := utf16.Encode(runes[:split])
		right := utf16.Encode(runes[split:])
		var inject []uint16
		switch rng.IntN(4) {
		case 0: // unpaired high surrogate at a rune boundary
			inject = []uint16{uint16(0xD800 + rng.IntN(0x400))}
		case 1: // unpaired low surrogate at a rune boundary
			inject = []uint16{uint16(0xDC00 + rng.IntN(0x400))}
		case 2: // reversed surrogate pair (low then high) at a rune boundary
			inject = []uint16{uint16(0xDC00 + rng.IntN(0x400)), uint16(0xD800 + rng.IntN(0x400))}
		default: // embedded NUL
			inject = []uint16{0}
		}
		bad := slices.Concat(left, inject, right)
		if got, err := decodeUTF16Strict(bad); !errors.Is(err, corefs.ErrUnsafe) {
			t.Fatalf("corrupted UTF-16 %x was not rejected with ErrUnsafe: got=(%q, %v)", bad, got, err)
		}
	}
}

func assertRandomUTF16MatchesRef(t *testing.T, rng *rand.Rand) {
	t.Helper()
	for range 1000 {
		units := make([]uint16, rng.IntN(24))
		for i := range units {
			switch rng.IntN(6) {
			case 0:
				units[i] = 0xFFFD
			case 1:
				units[i] = uint16(0xD800 + rng.IntN(0x400))
			case 2:
				units[i] = uint16(0xDC00 + rng.IntN(0x400))
			case 3:
				units[i] = 0
			case 4:
				units[i] = uint16('a' + rng.IntN(26))
			default:
				units[i] = uint16(rng.IntN(0x10000))
			}
		}
		got, err := decodeUTF16Strict(units)
		if refValidUTF16NoNUL(units) {
			if err != nil || !slices.Equal(utf16.Encode([]rune(got)), units) {
				t.Fatalf("valid random %x failed: got=(%q, %v)", units, got, err)
			}
		} else if !errors.Is(err, corefs.ErrUnsafe) {
			t.Fatalf("invalid random %x accepted: got=(%q, %v)", units, got, err)
		}
	}
}

func populateStrictDirPaginationFixtures(t *testing.T, dir string) map[string]bool {
	t.Helper()
	want := make(map[string]bool)
	longPad := strings.Repeat("p", 110)
	for i := range 80 {
		var name string
		switch i % 4 {
		case 0:
			name = fmt.Sprintf("a\uFFFD-%02d-%s.hmr.js", i, longPad)
		case 1:
			name = fmt.Sprintf("emoji-🪦-%02d-%s.js", i, longPad)
		case 2:
			name = fmt.Sprintf("plain-%02d-%s.txt", i, longPad)
		default:
			name = fmt.Sprintf("\uFFFD%02d\uFFFD.js", i)
		}
		write(t, filepath.Join(dir, name))
		want[name] = true
	}
	return want
}

func readAllStrictDirEntries(t *testing.T, backend FS, dir string, id corefs.Identity, batchSize int) map[string]bool {
	t.Helper()
	f, err := backend.OpenBurialDirectory(dir, id)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	got := make(map[string]bool)
	for {
		entries, err := f.ReadDir(batchSize)
		for _, e := range entries {
			if got[e.Name()] {
				t.Fatalf("duplicate entry %q", e.Name())
			}
			got[e.Name()] = true
		}
		if errors.Is(err, io.EOF) || batchSize <= 0 && err == nil {
			return got
		}
		if err != nil {
			t.Fatalf("ReadDir(%d): %v", batchSize, err)
		}
	}
}

func TestStrictDirEnumeratorPaginationAndRefill(t *testing.T) {
	dir := t.TempDir()
	want := populateStrictDirPaginationFixtures(t, dir)
	backend := FS{}
	id, err := backend.Identify(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, batchSize := range []int{1, 7, 32, -1} {
		t.Run(fmt.Sprintf("batch_%d", batchSize), func(t *testing.T) {
			got := readAllStrictDirEntries(t, backend, dir, id, batchSize)
			if len(got) != len(want) {
				t.Fatalf("got %d entries, want %d", len(got), len(want))
			}
			for name := range want {
				if !got[name] {
					t.Fatalf("missing entry %q", name)
				}
			}
		})
	}
}

func TestStrictDirEnumeratorRejectsZeroLengthFileName(t *testing.T) {
	t.Parallel()
	buf := make([]uint64, strictDirBufWords)
	raw := unsafe.Slice((*byte)(unsafe.Pointer(&buf[0])), len(buf)*8)
	info := (*fileFullDirInfo)(unsafe.Pointer(&raw[0]))
	info.FileNameLength = 0
	info.NextEntryOffset = 0

	var enum strictDirEnumerator
	_, _, _, err := enum.nextEntry(raw, `C:\dummy`)
	if !errors.Is(err, windows.ERROR_INVALID_DATA) {
		t.Fatalf("nextEntry(FileNameLength=0) err = %v, want ERROR_INVALID_DATA", err)
	}
}

func TestStrictDirEntryInfoUsesLongPath(t *testing.T) {
	dir := t.TempDir()
	rawName := "trailing-space "
	rawFull := longPath(filepath.Join(dir, rawName))
	write(t, rawFull)
	t.Cleanup(func() { _ = os.Remove(rawFull) })

	entry := strictDirEntry{dir: dir, name: rawName}
	info, err := entry.Info()
	if err != nil {
		t.Fatalf("strictDirEntry.Info() failed for trailing-space name: %v", err)
	}
	if info.Size() == 0 {
		t.Fatalf("strictDirEntry.Info() returned unexpected zero size")
	}
}

func TestFinalPathAndCanonicalLiteralUFFFDVsUnpairedSurrogate(t *testing.T) {
	dir := t.TempDir()
	literal := filepath.Join(dir, "a\uFFFD.hmr-0.js")
	write(t, literal)

	backend := FS{}
	canon, err := backend.RealPath(literal)
	if err != nil {
		t.Fatalf("RealPath literal U+FFFD: %v", err)
	}
	if filepath.Base(canon) != "a\uFFFD.hmr-0.js" {
		t.Fatalf("RealPath base = %q, want a\\uFFFD.hmr-0.js", filepath.Base(canon))
	}
	expanded, complete, err := backend.LongPath(literal)
	if err != nil || !complete || filepath.Base(expanded) != "a\uFFFD.hmr-0.js" {
		t.Fatalf("LongPath literal U+FFFD = (%q, %v, %v)", expanded, complete, err)
	}
	id, err := backend.Identify(literal)
	if err != nil {
		t.Fatal(err)
	}
	located, err := backend.Locate(id)
	if err != nil || filepath.Base(located) != "a\uFFFD.hmr-0.js" {
		t.Fatalf("Locate literal U+FFFD = (%q, %v)", located, err)
	}

	// Open a handle to a real NTFS file with an unpaired low surrogate (0xDC00)
	// and verify finalPath rejects it with ErrUnsafe.
	createRawUTF16File(t, dir, []uint16{'b', 0xDC00, '.', 'j', 's'})
	prefix, err := windows.UTF16FromString(longPath(dir) + `\`)
	if err != nil {
		t.Fatal(err)
	}
	full := slices.Concat(prefix[:len(prefix)-1], []uint16{'b', 0xDC00, '.', 'j', 's', 0})
	h, err := windows.CreateFile(&full[0], windows.FILE_READ_ATTRIBUTES, shareAll, nil, windows.OPEN_EXISTING, openFlags, 0)
	if err != nil {
		t.Fatalf("open unpaired low surrogate: %v", err)
	}
	defer windows.CloseHandle(h)
	if got, err := finalPath(h); !errors.Is(err, corefs.ErrUnsafe) {
		t.Fatalf("finalPath(unpaired low surrogate) = (%q, %v), want ErrUnsafe", got, err)
	}
}
