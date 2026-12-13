package watch

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/woodfishhhh/obituary/internal/cli/clitest"
	"github.com/woodfishhhh/obituary/internal/cli/cmdutil"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
)

func TestWatchListShowsExemptionsAndStability(t *testing.T) {
	root := t.TempDir()
	t.Setenv("OBIT_HOME", filepath.Join(root, "home"))
	t.Setenv("OBIT_CONFIG_DIR", filepath.Join(root, "config"))
	clitest.WriteFixture(t, filepath.Join(root, "config", "config.toml"), "[watch]\nstable_window = \"1h\"\n")
	path := filepath.Join(root, "downloads", "file.txt")
	clitest.WriteFixture(t, path, "keep")
	svc, err := cmdutil.Open()
	if err != nil {
		t.Fatal(err)
	}
	p, err := svc.SetWatch(filepath.Dir(path), "1s", ledger.WatchFirstSeen)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	if err := svc.Store.Update(func(st *ledger.State) error {
		for _, reason := range []string{"rejected", "restored", "spared"} {
			st.WatchExemptions = append(st.WatchExemptions, ledger.WatchExemption{WatchID: p.ID, Path: path, Reason: reason, KeptAt: now})
		}
		st.Items = []ledger.Item{{ID: st.NextID, Source: "watch", WatchID: p.ID, Path: path, ExpiresAt: now, Watch: &ledger.WatchTiming{StableSince: now}}}
		st.NextID++
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	out, _, err := clitest.Execute(t, NewCmd(), "--list")
	for _, want := range []string{path, "rejected", "restored", "spared", now.Format(time.RFC3339), "quiet for", "stable_window=1h0m0s", "next check"} {
		if err != nil || !strings.Contains(out, want) {
			t.Fatalf("missing %q: %s %v", want, out, err)
		}
	}
	out, _, err = clitest.Execute(t, NewCmd(), "--list", "--json")
	var rows []listing
	if err != nil || json.Unmarshal([]byte(out), &rows) != nil || len(rows) != 1 || len(rows[0].Exemptions) != 3 || len(rows[0].Stability) != 1 {
		t.Fatalf("JSON detail: %s %v", out, err)
	}
	if strings.Contains(out, "trackedCount") {
		t.Fatalf("top-level JSON gained trackedCount: %s", out)
	}
}

func TestWatchListRecursiveTrackedCountAndCapHint(t *testing.T) {
	clitest.IsolateRunner(t)
	root := t.TempDir()
	t.Setenv("OBIT_HOME", filepath.Join(root, "data"))
	t.Setenv("OBIT_CONFIG_DIR", filepath.Join(root, "config"))
	t.Setenv("OBIT_LANG", "en")
	dir := filepath.Join(root, "downloads")
	clitest.WriteFixture(t, filepath.Join(dir, "source.td"), "download skip stays visible")
	svc, err := cmdutil.Open()
	if err != nil {
		t.Fatal(err)
	}
	p, err := svc.SetWatchApprovedWithConfig(dir, "7d", ledger.WatchFirstSeen, nil, &ledger.WatchScopeConfig{
		Scope: ledger.WatchScopeRecursive, MaxDepth: 4, MaxItems: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	if err := svc.Store.Update(func(st *ledger.State) error {
		for _, path := range []string{filepath.Join(dir, "nested", "one.txt"), filepath.Join(dir, "nested", "two.txt")} {
			st.Items = append(st.Items, ledger.Item{ID: st.NextID, Source: ledger.SourceWatch, WatchID: p.ID, Path: path, ExpiresAt: now.Add(time.Hour), Watch: &ledger.WatchTiming{StableSince: now}})
			st.NextID++
		}
		st.Items = append(st.Items,
			ledger.Item{ID: st.NextID, Source: ledger.SourceWatch, WatchID: p.ID + 1, Path: filepath.Join(dir, "other.txt")},
			ledger.Item{ID: st.NextID + 1, Source: "cli", WatchID: p.ID, Path: filepath.Join(dir, "manual.txt")},
		)
		st.NextID += 2
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	out, _, err := clitest.Execute(t, NewCmd(), "--list")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"scope: recursive (max-depth=4, max-items=2; file-manager labels off)", "tracked: 2/2 active items", "cap reached", "source.td"} {
		if !strings.Contains(out, want) {
			t.Fatalf("recursive list missing %q: %s", want, out)
		}
	}
	out, _, err = clitest.Execute(t, NewCmd(), "--list", "--json")
	var rows []listing
	if err != nil || json.Unmarshal([]byte(out), &rows) != nil || len(rows) != 1 {
		t.Fatalf("recursive JSON list: %s %v", out, err)
	}
	if rows[0].TrackedCount != 2 {
		t.Fatalf("trackedCount = %d, want 2: %s", rows[0].TrackedCount, out)
	}
}

func TestPolicyListingRecursiveSkipsIgnoreDirDrilldown(t *testing.T) {
	root := t.TempDir()
	t.Setenv("OBIT_HOME", filepath.Join(root, "data"))
	t.Setenv("OBIT_CONFIG_DIR", filepath.Join(root, "config"))
	dir := filepath.Join(root, "downloads")
	clitest.WriteFixture(t, filepath.Join(dir, "file.txt"), "fixture")
	svc, err := cmdutil.Open()
	if err != nil {
		t.Fatal(err)
	}
	p, err := svc.SetWatchApprovedWithConfig(dir, "7d", ledger.WatchFirstSeen,
		&ledger.WatchFilters{IgnoreDirs: []string{"ignored"}}, &ledger.WatchScopeConfig{Scope: ledger.WatchScopeRecursive, MaxDepth: 4, MaxItems: 10})
	if err != nil {
		t.Fatal(err)
	}
	st := ledger.State{}
	row := policyListing(svc, st, p, time.Now())
	if len(row.Skipped) != 0 || row.ScanError != "" {
		t.Fatalf("recursive listing ran top-level probes: %+v", row)
	}
}
