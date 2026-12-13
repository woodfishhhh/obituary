package ledger

import (
	"encoding/json"
	"math/rand/v2"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode"
)

// Counterexample #4: NoticesQuiet must validate FileStamp (128-bit file ID + volume +
// change tick), not only (Size, ModTime). Replacing store.json with a same-size file
// carrying the same ModTime must invalidate NoticesQuiet.
func TestNoticesQuietRejectsSameSizeSameMtimeReplacement(t *testing.T) {
	s := snapshotTestStore(t).WithResidentReplay()
	touch := func(change func(*State)) func(Store) error {
		return func(tx Store) error { return tx.UpdateHot(func(st *State) error { change(st); return nil }) }
	}
	if err := s.ReplayBatch(touch(func(st *State) { st.Items[0].Note = "aaaa" })); err != nil {
		t.Fatal(err)
	}
	if !s.NoticesQuiet() {
		t.Fatal("expected quiet immediately after resident commit")
	}
	origInfo, err := os.Stat(s.statePath())
	if err != nil {
		t.Fatal(err)
	}
	// Replace store.json via a new file with identical size and preserved ModTime.
	direct := Store{Home: s.Home}
	if err := direct.UpdateHot(func(st *State) error { st.Items[0].Note = "bbbb"; return nil }); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(s.statePath(), origInfo.ModTime(), origInfo.ModTime()); err != nil {
		t.Fatal(err)
	}
	newInfo, err := os.Stat(s.statePath())
	if err != nil {
		t.Fatal(err)
	}
	if newInfo.Size() != origInfo.Size() || !newInfo.ModTime().Equal(origInfo.ModTime()) {
		t.Fatalf("test setup failed: size %d vs %d, mtime %v vs %v", newInfo.Size(), origInfo.Size(), newInfo.ModTime(), origInfo.ModTime())
	}
	if s.NoticesQuiet() {
		t.Fatal("NoticesQuiet returned true after external same-size same-mtime replacement")
	}
}

// Property: graveyardPathKey ASCII fast path equals the Unicode SimpleFold slow path
// across arbitrary ASCII, non-ASCII, and >512-byte paths.
func TestPropertyGraveyardPathKeyEquivalence(t *testing.T) {
	t.Parallel()
	rng := rand.New(rand.NewPCG(0x101010, 0x202020))
	refPathKey := func(path string) uint64 {
		cleaned := filepath.Clean(path)
		folded := strings.Map(func(r rune) rune {
			lowest := r
			for next := unicode.SimpleFold(r); next != r; next = unicode.SimpleFold(next) {
				lowest = min(lowest, next)
			}
			return lowest
		}, cleaned)
		return graveyardKey("path", folded)
	}
	atoms := []string{"a", "Z", "k", "K", "\u212a", "s", "\u017f", "0", "_", "-", "中文", "dir", "..", "."}
	for i := range 500 {
		depth := 1 + rng.IntN(6)
		if i%25 == 0 {
			depth = 60 // exceed the 512-byte stack buffer
		}
		parts := make([]string, depth)
		for j := range depth {
			parts[j] = atoms[rng.IntN(len(atoms))]
		}
		p := filepath.Join(parts...)
		if got, want := graveyardPathKey(p), refPathKey(p); got != want {
			t.Fatalf("graveyardPathKey(%q) = %x, want %x", p, got, want)
		}
	}
}

// Property: graveyardIdentityKey fast path equals json.Marshal(id.Normalized())
// across arbitrary volumes, serials, file IDs, and JSON-escaped characters.
func TestPropertyGraveyardIdentityKeyEquivalence(t *testing.T) {
	t.Parallel()
	rng := rand.New(rand.NewPCG(0x303030, 0x404040))
	vols := []string{`C:\`, `c:\`, `\\?\C:\`, `\\?\UNC\srv\share\`, `\\srv\share\`, `/`, `C:\a"b\`, `C:\a<b&c>\`, `C:\中文\`, "\x01"}
	for range 400 {
		id := Identity{
			Volume: vols[rng.IntN(len(vols))],
			Serial: rng.Uint64(),
			FileID: randomHexOrSpecial(rng),
		}
		norm := id.Normalized()
		data, err := json.Marshal(norm)
		if err != nil {
			t.Fatal(err)
		}
		want := graveyardKey("identity", string(data))
		if got := graveyardIdentityKey(id); got != want {
			t.Fatalf("graveyardIdentityKey(%+v) = %x, want %x", id, got, want)
		}
	}
}

func randomHexOrSpecial(rng *rand.Rand) string {
	if rng.IntN(5) == 0 {
		specials := []string{"", `a"b`, `a\b`, "a<b&c>", "中文", "\t\n"}
		return specials[rng.IntN(len(specials))]
	}
	const hexChars = "0123456789abcdef"
	b := make([]byte, 32)
	for i := range b {
		b[i] = hexChars[rng.IntN(len(hexChars))]
	}
	return string(b)
}

// Property: coldHasher (graveyardFingerprint) detects mutation of any Burial field.
func TestPropertyGraveyardFingerprintSensitivity(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 7, 10, 0, 0, 123456789, time.UTC)
	orig, err := graveyardFingerprint(sampleFingerprintState(now))
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range burialFieldMutations(now) {
		st := sampleFingerprintState(now)
		m.fn(&st)
		got, err := graveyardFingerprint(st)
		if err != nil {
			t.Fatal(err)
		}
		if got == orig {
			t.Errorf("graveyardFingerprint missed mutation %s", m.name)
		}
	}
}

func sampleFingerprintState(now time.Time) State {
	return State{
		DataID: "data-1",
		Burials: []Burial{{
			ID:        7,
			Path:      `C:\tmp\a.txt`,
			Grave:     `C:\home\graveyard\7-t-abc\a.txt`,
			GraveID:   &Identity{Volume: `C:\`, Serial: 1, FileID: "00000000000000000000000000000001"},
			Identity:  &Identity{Volume: `C:\`, Serial: 1, FileID: "00000000000000000000000000000002"},
			Parents:   []BurialParent{{Path: `C:\tmp`, Identity: Identity{Volume: `C:\`, Serial: 1, FileID: "00000000000000000000000000000003"}}},
			Size:      1024,
			BuriedAt:  now,
			PurgeAt:   now.Add(24 * time.Hour),
			Reason:    ReasonBury,
			Note:      "n",
			Source:    "cli",
			Project:   `C:\proj`,
			Session:   "s1",
			Operation: &BurialOperation{ID: "op1", StartedAt: now},
			Contains:  []int64{8},
			Children:  []BuriedChild{{ID: 8, Identity: &Identity{Volume: `C:\`, Serial: 1, FileID: "00000000000000000000000000000004"}}},
		}},
	}
}

type stateMutation struct {
	name string
	fn   func(*State)
}

func burialFieldMutations(now time.Time) []stateMutation {
	return []stateMutation{
		{"DataID", func(s *State) { s.DataID = "data-2" }},
		{"ID", func(s *State) { s.Burials[0].ID = 8 }},
		{"Path", func(s *State) { s.Burials[0].Path = `C:\tmp\b.txt` }},
		{"Grave", func(s *State) { s.Burials[0].Grave = `C:\home\graveyard\7-t-abd\a.txt` }},
		{"LongNames", func(s *State) { s.Burials[0].LongNames = true }},
		{"IsDir", func(s *State) { s.Burials[0].IsDir = true }},
		{"Size", func(s *State) { s.Burials[0].Size = 2048 }},
		{"BuriedAt", func(s *State) { s.Burials[0].BuriedAt = now.Add(time.Nanosecond) }},
		{"PurgeAt", func(s *State) { s.Burials[0].PurgeAt = now.Add(48 * time.Hour) }},
		{"Reason", func(s *State) { s.Burials[0].Reason = ReasonExpired }},
		{"Note", func(s *State) { s.Burials[0].Note = "m" }},
		{"Source", func(s *State) { s.Burials[0].Source = "rule" }},
		{"Project", func(s *State) { s.Burials[0].Project = `C:\proj2` }},
		{"Session", func(s *State) { s.Burials[0].Session = "s2" }},
		{"WatchID", func(s *State) { s.Burials[0].WatchID = 3 }},
		{"WatchRootID", func(s *State) {
			s.Burials[0].WatchRootID = &Identity{Volume: `C:\`, Serial: 1, FileID: "000000000000000000000000000000cc"}
		}},
		{"ParentReparse", func(s *State) { s.Burials[0].Parents[0].Reparse = true }},
		{"OperationID", func(s *State) { s.Burials[0].Operation.ID = "op2" }},
		{"Contains", func(s *State) { s.Burials[0].Contains = []int64{9} }},
		{"ChildWatchID", func(s *State) { s.Burials[0].Children[0].WatchID = 5 }},
		{"PurgeAttempts", func(s *State) { s.Burials[0].PurgeAttempts = 1 }},
		{"LastPurgeError", func(s *State) { s.Burials[0].LastPurgeError = "err" }},
		{"PurgeIntent", func(s *State) {
			s.Burials[0].PurgeIntent = &PurgeIntent{Stage: ".obit-purge-A", VerifiedAt: now, Basis: "x"}
		}},
		{"IdentityMismatch", func(s *State) { s.Burials[0].IdentityMismatch = "mismatch" }},
	}
}

// Property: packLedger -> marshal -> unmarshal -> unpackLedger is a lossless round-trip
// across versions 15..18 and arbitrary burial / cleanup combinations.
func TestPropertyLedgerCodecRoundTrip(t *testing.T) {
	t.Parallel()
	rng := rand.New(rand.NewPCG(0x55aa55aa, 0xaa55aa55))
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	for _, ver := range []int{15, 16, 17, 18, 19, 20} {
		for range 30 {
			st := randomCodecState(rng, ver, now)
			data, err := json.Marshal(st)
			if err != nil {
				t.Fatalf("v%d marshal: %v", ver, err)
			}
			var decoded State
			if err := json.Unmarshal(data, &decoded); err != nil {
				t.Fatalf("v%d unmarshal: %v", ver, err)
			}
			if !reflect.DeepEqual(decoded.Burials, st.Burials) {
				t.Fatalf("v%d burials changed across codec round-trip", ver)
			}
			if !reflect.DeepEqual(decoded.RestoreCleanups, st.RestoreCleanups) {
				t.Fatalf("v%d cleanups changed across codec round-trip", ver)
			}
		}
	}
}

func randomCodecState(rng *rand.Rand, ver int, now time.Time) State {
	n := rng.IntN(5)
	var burials []Burial
	for i := range n {
		burials = append(burials, randomCodecBurial(rng, int64(i+1), i, now))
	}
	cleanups := randomRestoreCleanups(rng, n, now)
	return State{Version: ver, NextID: int64(n + len(cleanups) + 1), Burials: burials, RestoreCleanups: cleanups}
}

func randomCodecBurial(rng *rand.Rand, id int64, idx int, now time.Time) Burial {
	b := Burial{
		ID:       id,
		Path:     filepath.Join(`C:\proj`, "f"+strconv.Itoa(idx)),
		Grave:    filepath.Join(`C:\home\graveyard`, strconv.Itoa(int(id))+"-t-aaa", "f"+strconv.Itoa(idx)),
		Identity: &Identity{Volume: `C:\`, Serial: uint64(1 + rng.IntN(2)), FileID: "0000000000000000000000000000000" + strconv.Itoa(idx+1)},
		GraveID:  &Identity{Volume: `C:\`, Serial: uint64(1 + rng.IntN(2)), FileID: "0000000000000000000000000000001" + strconv.Itoa(idx+1)},
		BuriedAt: now,
		PurgeAt:  now.Add(24 * time.Hour),
		Reason:   ReasonBury,
	}
	if rng.IntN(2) == 0 {
		b.Parents = []BurialParent{{Path: `C:\proj`, Identity: Identity{Volume: `C:\`, Serial: 1, FileID: "000000000000000000000000000000aa"}}}
	}
	if rng.IntN(2) == 0 {
		b.Operation = &BurialOperation{ID: "op-" + strconv.Itoa(rng.IntN(2)), StartedAt: now, Session: "s"}
	}
	if rng.IntN(2) == 0 {
		b.Project, b.Session = `C:\proj`, "sess"
	}
	if rng.IntN(2) == 0 {
		b.WatchID = 42
		b.WatchRootID = &Identity{Volume: `C:\`, Serial: uint64(1 + rng.IntN(2)), FileID: "000000000000000000000000000000dd"}
	}
	return b
}

func randomRestoreCleanups(rng *rand.Rand, offset int, now time.Time) []RestoreCleanup {
	m := rng.IntN(4)
	if m == 0 {
		return nil
	}
	cleanups := make([]RestoreCleanup, m)
	for i := range m {
		b := randomCodecBurial(rng, int64(offset+i+1), offset+i, now)
		c := RestoreCleanup{
			Kind:        ActionResurrected,
			Burial:      b,
			Path:        b.Path,
			CommittedAt: now.Add(time.Duration(i+1) * time.Minute),
		}
		if rng.IntN(2) == 0 {
			c.Restore = &RestoreIntent{
				Parent: Identity{Volume: `C:\`, Serial: 1, FileID: "000000000000000000000000000000bb"},
				Name:   "restored-" + strconv.Itoa(i),
			}
		}
		cleanups[i] = c
	}
	return cleanups
}

// Property: Numeric-shaped references (including int64 overflow, +/- signs, # prefix,
// and surrounding spaces) are ALWAYS classified as numeric IDs and never fall back to filenames.
func TestPropertyBurialReferenceIDNeverFallsBack(t *testing.T) {
	t.Parallel()
	rng := rand.New(rand.NewPCG(0xf00d, 0xcafe))
	for range 300 {
		n := rng.Int64N(1_000_000)
		ref := strconv.FormatInt(n, 10)
		if rng.IntN(2) == 0 {
			ref = "#" + ref
		}
		got, numeric, err := BurialReferenceID(ref)
		if !numeric || err != nil || got != n {
			t.Fatalf("BurialReferenceID(%q) = (%d, %v, %v), want (%d, true, nil)", ref, got, numeric, err, n)
		}
		spaced := " " + ref + " "
		if _, numeric, err := BurialReferenceID(spaced); !numeric || err == nil {
			t.Fatalf("spaced numeric ref %q must fail as invalid numeric ID, got numeric=%v err=%v", spaced, numeric, err)
		}
	}
	for _, overflow := range []string{"9223372036854775808", "#9223372036854775808", "-9223372036854775809"} {
		if _, numeric, err := BurialReferenceID(overflow); !numeric || err == nil {
			t.Fatalf("overflow ref %q must be rejected as numeric, got numeric=%v err=%v", overflow, numeric, err)
		}
	}
	for _, pathRef := range []string{"./9001", "foo.txt", `C:\9001`, "#", "+", "-"} {
		if _, numeric, err := BurialReferenceID(pathRef); numeric || err != nil {
			t.Fatalf("path ref %q misclassified: numeric=%v err=%v", pathRef, numeric, err)
		}
	}
}
