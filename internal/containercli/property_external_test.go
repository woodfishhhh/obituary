package containercli_test

import (
	"encoding/json"
	"errors"
	"math"
	"math/rand/v2"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/woodfishhhh/obituary/internal/containercli"
)

func randomHexID(rng *rand.Rand) string {
	const hexChars = "0123456789abcdef"
	b := make([]byte, 64)
	for i := range b {
		b[i] = hexChars[rng.IntN(len(hexChars))]
	}
	return string(b)
}

// Property: ValidFullID accepts iff s is 64 lowercase hex characters.
func TestPropertyValidFullID(t *testing.T) {
	t.Parallel()
	rng := rand.New(rand.NewPCG(0x20090678, 0x691d27d3))
	for range 300 {
		id := randomHexID(rng)
		if !containercli.ValidFullID(id) {
			t.Fatalf("ValidFullID rejected canonical id %q", id)
		}
		upper := strings.ToUpper(id)
		if upper != id && containercli.ValidFullID(upper) {
			t.Fatalf("ValidFullID accepted uppercase id %q", upper)
		}
		if containercli.ValidFullID(id[:12]) {
			t.Fatalf("ValidFullID accepted short id")
		}
		if containercli.ValidFullID(id + "0") {
			t.Fatalf("ValidFullID accepted 65-char id")
		}
	}
}

// Property: ParsePSEntries decodes JSON array and NDJSON identically, and rejects
// any entry whose container ID is not a canonical 64-hex full ID.
func TestPropertyParsePSEntriesArrayNDJSONEquivalence(t *testing.T) {
	t.Parallel()
	rng := rand.New(rand.NewPCG(0xc204f4d9, 0x94f1ff12))
	errID := errors.New("invalid identity")
	for range 100 {
		n := rng.IntN(6)
		rows := make([]map[string]any, n)
		var ndjson strings.Builder
		for i := range n {
			id := randomHexID(rng)
			names := []string{"/web-" + id[:4], "/db-" + id[4:8]}
			row := map[string]any{"ID": id, "Names": strings.Join(names, ",")}
			rows[i] = row
			line, err := json.Marshal(row)
			if err != nil {
				t.Fatal(err)
			}
			ndjson.Write(line)
			ndjson.WriteByte('\n')
		}
		arrBytes, err := json.Marshal(rows)
		if err != nil {
			t.Fatal(err)
		}
		fromArr, err := containercli.ParsePSEntries(arrBytes, errID)
		if err != nil {
			t.Fatalf("array parse: %v", err)
		}
		fromND, err := containercli.ParsePSEntries([]byte(ndjson.String()), errID)
		if err != nil {
			t.Fatalf("ndjson parse: %v", err)
		}
		if !reflect.DeepEqual(containercli.EntryIDs(fromArr), containercli.EntryIDs(fromND)) {
			t.Fatalf("IDs mismatch: array=%v ndjson=%v", containercli.EntryIDs(fromArr), containercli.EntryIDs(fromND))
		}
		for i := range fromArr {
			if !reflect.DeepEqual(fromArr[i].AllNames(), fromND[i].AllNames()) {
				t.Fatalf("names mismatch at %d: %v vs %v", i, fromArr[i].AllNames(), fromND[i].AllNames())
			}
		}
	}
	bad := []byte(`{"ID":"short123","Names":"/app"}`)
	if _, err := containercli.ParsePSEntries(bad, errID); !errors.Is(err, errID) {
		t.Fatalf("expected errID on short id, got %v", err)
	}
}

// Property: CheckNameCollision detects any container named equal to wantID,
// and CheckRemoval detects any collateral disappearance != target.
func TestPropertyCollisionAndCollateralRemoval(t *testing.T) {
	t.Parallel()
	rng := rand.New(rand.NewPCG(0x1111, 0x2222))
	errCol := errors.New("collision")
	errAmb := errors.New("ambiguous")
	for range 100 {
		target := randomHexID(rng)
		other := randomHexID(rng)
		entries := []containercli.PSEntry{{ID: target, Name: "/app"}, {ID: other, Names: containercli.NameList{"/" + target}}}
		if err := containercli.CheckNameCollision(entries, target, errCol); !errors.Is(err, errCol) {
			t.Fatalf("missed name collision for %s: %v", target, err)
		}
		safe := []containercli.PSEntry{{ID: target, Name: "/app"}, {ID: other, Names: containercli.NameList{"/worker"}}}
		if err := containercli.CheckNameCollision(safe, target, errCol); err != nil {
			t.Fatalf("false collision: %v", err)
		}
		third := randomHexID(rng)
		if err := containercli.CheckRemoval([]string{target, other, third}, []string{other, third}, target, errAmb); err != nil {
			t.Fatalf("valid removal flagged: %v", err)
		}
		if err := containercli.CheckRemoval([]string{target, other, third}, []string{other}, target, errAmb); !errors.Is(err, errAmb) {
			t.Fatalf("collateral disappearance missed: %v", err)
		}
	}
}

// Property: Reclaimed relies strictly on engine-reported StartedAt (never local clock)
// and StopWait never overflows int64 or returns negative duration.
func TestPropertyReclaimedAndStopWaitBounds(t *testing.T) {
	t.Parallel()
	if rec, err := containercli.Reclaimed(true, "", "", "docker"); !rec || err != nil {
		t.Fatalf("running container must be reclaimed: %v %v", rec, err)
	}
	if rec, err := containercli.Reclaimed(false, "2026-01-01T00:00:00Z", "2026-01-01T00:00:00Z", "docker"); rec || err != nil {
		t.Fatalf("unchanged StartedAt must not be reclaimed: %v %v", rec, err)
	}
	if rec, err := containercli.Reclaimed(false, "2026-01-02T00:00:00Z", "2026-01-01T00:00:00Z", "docker"); !rec || err != nil {
		t.Fatalf("changed StartedAt must be reclaimed: %v %v", rec, err)
	}
	if _, err := containercli.Reclaimed(false, "", "2026-01-01T00:00:00Z", "docker"); err == nil {
		t.Fatal("missing current StartedAt when stoppedStartedAt is set must error")
	}
	for _, secs := range []int{-100, -1, 0, 1, 10, 3600, math.MaxInt} {
		s := secs
		d := containercli.StopWait("linux", &s, 30*time.Second)
		if d <= 0 {
			t.Fatalf("StopWait(%d) returned non-positive duration %v", secs, d)
		}
	}
}

// Property: AttributeBinds refuses multi-project ambiguity and returns the sole
// project when all matched absolute binds belong to one project.
func TestPropertyAttributeBinds(t *testing.T) {
	t.Parallel()
	rootA, rootB := "/proj/a", "/proj/b"
	if runtime.GOOS == "windows" {
		rootA, rootB = `C:\proj\a`, `C:\proj\b`
	}
	find := func(p string) (string, bool, error) {
		if strings.HasPrefix(strings.ToLower(p), strings.ToLower(rootA)) {
			return rootA, true, nil
		}
		if strings.HasPrefix(strings.ToLower(p), strings.ToLower(rootB)) {
			return rootB, true, nil
		}
		return "", false, nil
	}
	got, _, err := containercli.AttributeBinds([]string{filepath.Join(rootA, "x"), filepath.Join(rootB, "y")}, find)
	if err != nil || got != "" {
		t.Fatalf("multi-project binds must not attribute: got=%q err=%v", got, err)
	}
	got, reason, err := containercli.AttributeBinds([]string{"relative/path", filepath.Join(rootA, "x"), filepath.Join(rootA, "y")}, find)
	if err != nil || got != rootA || reason == "" {
		t.Fatalf("single-project binds failed: got=%q reason=%q err=%v", got, reason, err)
	}
}
