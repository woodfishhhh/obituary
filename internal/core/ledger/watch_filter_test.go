package ledger_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/woodfishhhh/obituary/internal/core/ledger"
)

func TestNormalizeWatchExtValidationAndCanonicalization(t *testing.T) {
	valid := map[string]string{
		"pdf":        ".pdf",
		".PDF":       ".pdf",
		"  .DocX ":   ".docx",
		"tar.gz":     ".tar.gz",
		".appref-ms": ".appref-ms",
		"7z":         ".7z",
	}
	for in, want := range valid {
		got, err := ledger.NormalizeWatchExt(in)
		if err != nil || got != want {
			t.Errorf("NormalizeWatchExt(%q) = (%q, %v), want (%q, nil)", in, got, err, want)
		}
	}

	invalid := []string{
		"", "   ", ".", "..", "..pdf", ".pdf.", ".a..b",
		"*.pdf", ".p?f", "a/b.pdf", `a\b.pdf`, ".pdf:ads",
		".a b", ".pdf,docx", ".pdf;exe", ".pdf\x00",
		"." + strings.Repeat("a", 64),
	}
	for _, in := range invalid {
		if got, err := ledger.NormalizeWatchExt(in); err == nil {
			t.Errorf("NormalizeWatchExt(%q) accepted as %q, want error", in, got)
		}
	}
}

func TestNormalizeWatchFiltersDeduplicatesSortsAndChecksSizeBounds(t *testing.T) {
	got, err := ledger.NormalizeWatchFilters(ledger.WatchFilters{
		IgnoreExts:   []string{"PDF", ".docx", "pdf", ".TXT"},
		OnlyExts:     []string{"EXE", ".msi", "exe"},
		MinSizeBytes: 1024,
		MaxSizeBytes: 4096,
	})
	if err != nil {
		t.Fatalf("NormalizeWatchFilters: %v", err)
	}
	if strings.Join(got.IgnoreExts, ",") != ".docx,.pdf,.txt" {
		t.Fatalf("IgnoreExts = %v", got.IgnoreExts)
	}
	if strings.Join(got.OnlyExts, ",") != ".exe,.msi" {
		t.Fatalf("OnlyExts = %v", got.OnlyExts)
	}

	for _, bad := range []ledger.WatchFilters{
		{MinSizeBytes: -1},
		{MaxSizeBytes: -10},
		{MinSizeBytes: 2048, MaxSizeBytes: 1024},
		{IgnoreExts: []string{"*.pdf"}},
		{OnlyExts: []string{"bad/ext"}},
	} {
		if _, err := ledger.NormalizeWatchFilters(bad); err == nil {
			t.Errorf("accepted invalid filters %+v", bad)
		}
	}
}

func TestWatchFilterMatchCaseInsensitiveProtectionFirstAndDirectories(t *testing.T) {
	// Empty filters match everything.
	empty := ledger.WatchPolicy{}
	if !ledger.WatchFilterMatch(empty, "report.PDF", 999999999, false) || !ledger.WatchFilterMatch(empty, "folder", 0, true) {
		t.Fatal("empty filters must match all files and folders")
	}

	// IgnoreExts protects case-insensitively and beats OnlyExts on conflict.
	conflict := ledger.WatchPolicy{
		IgnoreExts: []string{".pdf", ".docx"},
		OnlyExts:   []string{".pdf", ".exe", ".tar.gz"},
	}
	if ledger.WatchFilterMatch(conflict, "Important.PDF", 100, false) {
		t.Fatal("IgnoreExts must take precedence over OnlyExts for .PDF")
	}
	if ledger.WatchFilterMatch(conflict, "notes.docx", 100, false) {
		t.Fatal("IgnoreExts must protect .docx")
	}
	if !ledger.WatchFilterMatch(conflict, "Setup.EXE", 100, false) {
		t.Fatal("OnlyExts must match .EXE case-insensitively")
	}
	if !ledger.WatchFilterMatch(conflict, "archive.TAR.GZ", 100, false) {
		t.Fatal("OnlyExts must match compound .tar.gz")
	}
	if ledger.WatchFilterMatch(conflict, "random.png", 100, false) {
		t.Fatal("file outside OnlyExts must not match")
	}
	// Directories must never match when OnlyExts is configured (even if dir name ends in .exe).
	if ledger.WatchFilterMatch(conflict, "extracted", 0, true) || ledger.WatchFilterMatch(conflict, "fake.exe", 0, true) {
		t.Fatal("directory matched when OnlyExts is active")
	}

	// Only IgnoreExts: ordinary directories follow existing behavior; bundle with ignored ext is protected.
	ignoreOnly := ledger.WatchPolicy{IgnoreExts: []string{".pdf"}}
	if !ledger.WatchFilterMatch(ignoreOnly, "ordinary-folder", 0, true) {
		t.Fatal("ordinary folder should match when only IgnoreExts is set")
	}
	if ledger.WatchFilterMatch(ignoreOnly, "package.PDF", 0, true) {
		t.Fatal("folder ending in ignored extension should be protected")
	}

	// Size bounds (inclusive boundaries, fail closed on negative unknown size).
	sized := ledger.WatchPolicy{MinSizeBytes: 100, MaxSizeBytes: 500}
	if ledger.WatchFilterMatch(sized, "tiny.bin", 99, false) {
		t.Fatal("file smaller than MinSizeBytes matched")
	}
	if !ledger.WatchFilterMatch(sized, "exact-min.bin", 100, false) || !ledger.WatchFilterMatch(sized, "exact-max.bin", 500, false) {
		t.Fatal("boundary sizes should match inclusively")
	}
	if ledger.WatchFilterMatch(sized, "huge.bin", 501, false) {
		t.Fatal("file larger than MaxSizeBytes matched")
	}
	if ledger.WatchFilterMatch(sized, "unknown.bin", -1, false) {
		t.Fatal("negative unknown size must fail closed")
	}
	if ledger.WatchFilterMatch(sized, "subdir", 0, true) {
		t.Fatal("directory must be skipped when MinSizeBytes is active")
	}

	// MaxSizeBytes alone must also skip directories because directory metadata
	// size does not reflect recursive contents (0 on Windows, 4096 on Linux).
	maxOnly := ledger.WatchPolicy{MaxSizeBytes: 500 << 20}
	if ledger.WatchFilterMatch(maxOnly, "huge-dir", 0, true) {
		t.Fatal("directory must be skipped when MaxSizeBytes is active")
	}
	if ledger.WatchFilterMatch(maxOnly, "huge-dir", 4096, true) {
		t.Fatal("directory with block metadata size must be skipped when MaxSizeBytes is active")
	}
	if !ledger.WatchFilterMatch(maxOnly, "small.bin", 1024, false) {
		t.Fatal("file within MaxSizeBytes should match")
	}
}

func TestWatchFiltersTighterOrEqualSemantics(t *testing.T) {
	cases := []struct {
		name      string
		old, next ledger.WatchFilters
		want      bool
	}{
		{"empty to ignore", ledger.WatchFilters{}, ledger.WatchFilters{IgnoreExts: []string{".pdf"}}, true},
		{"empty to only", ledger.WatchFilters{}, ledger.WatchFilters{OnlyExts: []string{".exe"}}, true},
		{"empty to max size", ledger.WatchFilters{}, ledger.WatchFilters{MaxSizeBytes: 500}, true},
		{"empty to min size", ledger.WatchFilters{}, ledger.WatchFilters{MinSizeBytes: 100}, true},
		{"add ignore ext", ledger.WatchFilters{IgnoreExts: []string{".pdf"}}, ledger.WatchFilters{IgnoreExts: []string{".docx", ".pdf"}}, true},
		{"remove ignore ext widens", ledger.WatchFilters{IgnoreExts: []string{".docx", ".pdf"}}, ledger.WatchFilters{IgnoreExts: []string{".pdf"}}, false},
		{"narrow only ext", ledger.WatchFilters{OnlyExts: []string{".exe", ".msi"}}, ledger.WatchFilters{OnlyExts: []string{".exe"}}, true},
		{"expand only ext widens", ledger.WatchFilters{OnlyExts: []string{".exe"}}, ledger.WatchFilters{OnlyExts: []string{".exe", ".zip"}}, false},
		{"clear only ext widens", ledger.WatchFilters{OnlyExts: []string{".exe"}}, ledger.WatchFilters{}, false},
		{"raise min size tightens", ledger.WatchFilters{MinSizeBytes: 100}, ledger.WatchFilters{MinSizeBytes: 200}, true},
		{"lower min size widens", ledger.WatchFilters{MinSizeBytes: 200}, ledger.WatchFilters{MinSizeBytes: 100}, false},
		{"lower max size tightens", ledger.WatchFilters{MaxSizeBytes: 500}, ledger.WatchFilters{MaxSizeBytes: 200}, true},
		{"raise max size widens", ledger.WatchFilters{MaxSizeBytes: 200}, ledger.WatchFilters{MaxSizeBytes: 500}, false},
		{"clear max size widens", ledger.WatchFilters{MaxSizeBytes: 200}, ledger.WatchFilters{MaxSizeBytes: 0}, false},
	}
	for _, tc := range cases {
		if got := ledger.WatchFiltersTighterOrEqual(tc.old, tc.next); got != tc.want {
			t.Errorf("%s: WatchFiltersTighterOrEqual = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestWatchPolicyV18BackwardCompatibleJSON(t *testing.T) {
	// Legacy JSON without filter fields decodes cleanly with zero filters.
	legacy := `{"id":1,"rev":1,"path":"/dl","identity":{"serial":1,"fileId":"abc"},"lifespan":"30d","age":"first-seen","consent":"approved","approvedRev":1}`
	var p ledger.WatchPolicy
	if err := json.Unmarshal([]byte(legacy), &p); err != nil {
		t.Fatalf("unmarshal legacy: %v", err)
	}
	if p.HasFilters() {
		t.Fatalf("legacy policy should have no filters: %+v", p)
	}

	// Marshaling policy without filters omits all 4 new keys (omitempty).
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	for _, key := range []string{"ignoreExts", "onlyExts", "minSizeBytes", "maxSizeBytes"} {
		if strings.Contains(string(raw), key) {
			t.Errorf("empty filter field %q was not omitted: %s", key, raw)
		}
	}
}

func TestWatchFilterPatchMergesOnlySuppliedFields(t *testing.T) {
	base := ledger.WatchFilters{
		IgnoreExts:   []string{".pdf"},
		OnlyExts:     []string{".exe"},
		MinSizeBytes: 1024,
		MaxSizeBytes: 500 << 20,
	}
	newMin := int64(2048)
	got, err := (ledger.WatchFilterPatch{MinSizeBytes: &newMin}).Apply(base)
	if err != nil {
		t.Fatalf("Apply min patch: %v", err)
	}
	if len(got.IgnoreExts) != 1 || got.IgnoreExts[0] != ".pdf" || len(got.OnlyExts) != 1 || got.OnlyExts[0] != ".exe" || got.MinSizeBytes != 2048 || got.MaxSizeBytes != 500<<20 {
		t.Fatalf("unexpected merged filters: %+v", got)
	}

	// Clearing max size only keeps other fields intact.
	zero := int64(0)
	got, err = (ledger.WatchFilterPatch{MaxSizeBytes: &zero}).Apply(got)
	if err != nil || got.MaxSizeBytes != 0 || got.MinSizeBytes != 2048 || len(got.IgnoreExts) != 1 {
		t.Fatalf("clear max size patch: %+v %v", got, err)
	}

	// Merging a minSize above existing maxSize fails validation.
	tooBig := int64(600 << 20)
	if _, err := (ledger.WatchFilterPatch{MinSizeBytes: &tooBig}).Apply(base); err == nil {
		t.Fatal("accepted merged minSize > maxSize")
	}
}
