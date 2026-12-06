package ledger

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"unicode"
)

func TestGraveyardSafetyIndexPreservesConservativeMatches(t *testing.T) {
	id := *benchmarkIdentity(1)
	st := State{Burials: []Burial{{ID: 1, Path: `C:\K\Σ\payload`, Identity: &id, Contains: []int64{7}}},
		RestoreCleanups: []RestoreCleanup{{Burial: Burial{ID: 9, Path: `C:\cleanup`}}}}
	st.GraveyardIndex = buildGraveyardIndex(st)
	for _, path := range []string{`c:\k\σ\payload`, `C:\K\ς\PAYLOAD`, `C:\cleanup`} {
		if !GraveyardMayMatch(&st, path, nil) {
			t.Fatal("complete safety index lost equivalent path", path)
		}
	}
	if runtime.GOOS == "windows" {
		id.Volume = `\\?\c:\`
	}
	if !GraveyardMayMatch(&st, "unrelated", &id) {
		t.Fatal("complete safety index lost identity spelling")
	}
	if _, ok := slices.BinarySearch(st.GraveyardIndex.Keys, graveyardKey("id", "7")); !ok || st.GraveyardIndex.MaxID != 9 {
		t.Fatal("complete safety index lost child or cleanup allocation")
	}
}

func TestGraveyardSafetyIndexExcludesExternalVolumes(t *testing.T) {
	st := State{Burials: []Burial{
		{ID: 1, Kind: KindContainer, Path: "docker:web (aaaaaaaaaaaa)"},
		{ID: 2, Kind: KindDockerVolume, Path: "cache"},
	}}
	idx := buildGraveyardIndex(st)
	if len(idx.Volumes) != 0 {
		t.Fatalf("external burials leaked into filesystem volumes: %v", idx.Volumes)
	}
	if idx.MaxID != 2 {
		t.Fatalf("MaxID = %d, want 2", idx.MaxID)
	}
}

func TestGraveyardIndexKeysMatchLegacy(t *testing.T) {
	legacy := func(kind, val string) uint64 {
		sum := sha256.Sum256([]byte(kind + ":" + val))
		return binary.LittleEndian.Uint64(sum[:8])
	}
	for _, p := range []string{`C:\Users\foo\Bar.txt`, `c:\k\payload`, `C:\K\Σ\a`, `/tmp/test/file`, `\\?\UNC\srv\share\a`} {
		folded := strings.Map(func(r rune) rune {
			low := r
			for next := unicode.SimpleFold(r); next != r; next = unicode.SimpleFold(next) {
				low = min(low, next)
			}
			return low
		}, filepath.Clean(p))
		if got, want := graveyardPathKey(p), legacy("path", folded); got != want {
			t.Fatalf("path %q: got %d, want %d", p, got, want)
		}
	}
	for _, id := range []Identity{
		{Volume: `C:\`, Serial: 123456789012345, FileID: "00000000000000000000000000000001"},
		{Volume: `\\srv\share\`, Serial: 0, FileID: "abcdef"},
		{Volume: `C:\a<b>&"c"`, Serial: 42, FileID: "1234"},
	} {
		raw, _ := json.Marshal(id.Normalized())
		if got, want := graveyardIdentityKey(id), legacy("identity", string(raw)); got != want {
			t.Fatalf("identity %+v: got %d, want %d", id, got, want)
		}
	}
}
