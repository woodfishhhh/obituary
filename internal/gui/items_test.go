package gui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	corefs "github.com/woodfishhhh/obituary/internal/core/fs"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"github.com/woodfishhhh/obituary/internal/docker"
	"github.com/woodfishhhh/obituary/internal/winfs"
)

func TestContainerBackendLists(t *testing.T) {
	a, _ := fixture(t)
	now := time.Now()
	id := docker.Identity{ID: strings.Repeat("a", 64), ShortID: strings.Repeat("a", 12), Name: "cache", Created: now}
	if err := a.deps.Service.Store.Update(func(st *ledger.State) error {
		st.Items = []ledger.Item{{ID: 1, Kind: ledger.KindContainer, Container: &id, Path: id.Display(), ExpiresAt: now.Add(time.Hour)}}
		st.Burials = []ledger.Burial{{ID: 2, Kind: ledger.KindContainer, Container: &id, Path: id.Display(), BuriedAt: now, PurgeAt: now.Add(time.Hour)}}
		st.Proposals = []ledger.Proposal{{ID: 3, Kind: ledger.ProposalContainer, Candidates: []ledger.Candidate{{Kind: ledger.KindContainer, Container: &id, Path: id.Display(), Lifespan: "2d"}}}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	items, err := a.Upcoming("")
	if err != nil {
		t.Fatal(err)
	}
	graves, err := a.Graveyard(GraveyardQuery{})
	if err != nil {
		t.Fatal(err)
	}
	proposals, err := a.Proposals()
	if err != nil {
		t.Fatal(err)
	}
	for name, row := range map[string]any{"items": items, "graves": graves, "proposals": proposals} {
		data, err := json.Marshal(row)
		if err != nil || !strings.Contains(string(data), `"kind":"container"`) || !strings.Contains(string(data), "docker:cache") || !strings.Contains(string(data), `"shortId"`) {
			t.Fatalf("container missing from GUI %s: %s %v", name, data, err)
		}
	}
}

func TestUpcomingWindowsAndFailures(t *testing.T) {
	a, root := fixture(t)
	now := time.Now()
	a.deps.Now = func() time.Time { return now }
	add(t, a, filepath.Join(root, "late"), now.Add(8*24*time.Hour))
	soon := add(t, a, filepath.Join(root, "soon"), now.Add(2*time.Hour))
	add(t, a, filepath.Join(root, "week"), now.Add(3*24*time.Hour))
	for window, count := range map[string]int{"": 3, "24h": 1, "7d": 2} {
		out, err := a.Upcoming(window)
		if err != nil || len(out.Items) != count || out.Items[0].ID != soon.ID {
			t.Fatalf("%s: %+v %v", window, out, err)
		}
	}
	if _, err := a.Upcoming("1d"); err == nil {
		t.Fatal("invalid window accepted")
	}
	breakStore(t, a)
	if _, err := a.Upcoming(""); err == nil {
		t.Fatal("store error hidden")
	}
}

func TestUpcomingZeroColdRead(t *testing.T) {
	a, root := fixture(t)
	bury(t, a, filepath.Join(root, "buried.log"))
	active := add(t, a, filepath.Join(root, "active.log"), time.Now().Add(time.Hour))
	home := a.deps.Service.Store.Home
	matches, err := filepath.Glob(filepath.Join(home, "graveyard.*.json"))
	if err != nil || len(matches) == 0 {
		t.Fatalf("locate cold snapshot: %v %v", matches, err)
	}
	for _, match := range matches {
		if err := os.WriteFile(match, []byte("broken cold snapshot"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(filepath.Join(home, "store.json")); err != nil {
		t.Fatalf("hot ledger unavailable: %v", err)
	}
	out, err := a.Upcoming("")
	if err != nil || len(out.Items) != 1 || out.Items[0].ID != active.ID {
		t.Fatalf("Upcoming read cold snapshot: %+v %v", out, err)
	}
}

func TestExtendAndCancelKeepReceipts(t *testing.T) {
	a, root := fixture(t)
	it := add(t, a, filepath.Join(root, "file"), time.Now().Add(time.Hour))
	out, err := a.Extend([]string{ref(it.ID), "999999"}, "2h")
	if err != nil || out.Results[0].Action != ledger.ActionExtended || !out.Results[0].Item.ExpiresAt.Equal(it.ExpiresAt.Add(2*time.Hour)) || out.Results[1].Error == "" {
		t.Fatalf("extend: %+v %v", out, err)
	}
	if _, err := a.Extend([]string{ref(it.ID)}, "wrong"); err == nil {
		t.Fatal("invalid duration accepted")
	}
	if _, err := a.Extend(nil, "2h"); err == nil {
		t.Fatal("empty refs accepted")
	}
	out, err = a.Cancel([]string{ref(it.ID), "999999"})
	if err != nil || out.Results[0].Action != ledger.ActionCanceled || out.Results[1].Error == "" {
		t.Fatalf("cancel: %+v %v", out, err)
	}
	if _, err := a.Cancel(nil); err == nil {
		t.Fatal("empty refs accepted")
	}
	left, err := a.Upcoming("")
	if err != nil || len(left.Items) != 0 {
		t.Fatalf("cancel not persisted: %+v %v", left, err)
	}
}

// A burial that stopped retrying is made due again from the window.
func TestRetryMakesAStuckItemDue(t *testing.T) {
	a, root := fixture(t)
	it := add(t, a, filepath.Join(root, "locked"), time.Now().Add(time.Hour))
	if err := a.deps.Service.Store.Update(func(st *ledger.State) error {
		st.Items[0].ExpiresAt = time.Now().Add(-time.Hour)
		st.Items[0].Attempts, st.Items[0].NextAttempt, st.Items[0].LastError = 12, ledger.RetryStopped, "in use"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if s, err := a.Summary(); err != nil || s.DecisionCount != 1 {
		t.Fatalf("a stuck burial is not waiting for a decision: %+v %v", s, err)
	}
	out, err := a.Retry([]string{ref(it.ID)})
	if err != nil || out.Results[0].Action != ledger.ActionRetried || out.Results[0].Item.Stuck() || !out.Results[0].Item.Due(time.Now()) {
		t.Fatalf("retry: %+v %v", out, err)
	}
	if s, err := a.Summary(); err != nil || s.DecisionCount != 0 {
		t.Fatalf("a retried burial still waits for a decision: %+v %v", s, err)
	}
	if _, err := a.Retry(nil); err == nil {
		t.Fatal("empty refs accepted")
	}
}

func TestBuryBatchUndoPartialAndCrossState(t *testing.T) {
	a, root := fixture(t)
	firstPath := filepath.Join(root, "first.bin")
	secondPath := filepath.Join(root, "second.bin")
	first := add(t, a, firstPath, time.Now().Add(24*time.Hour))
	second := add(t, a, secondPath, time.Now().Add(48*time.Hour))
	write(t, firstPath, strings.Repeat("x", 300))
	write(t, secondPath, strings.Repeat("y", 700))
	already := bury(t, a, filepath.Join(root, "already.bin"))

	if _, err := a.Bury(nil); err == nil {
		t.Fatal("empty refs accepted")
	}
	out, err := a.Bury([]string{"#" + ref(first.ID), "#" + ref(already.ID), "#" + ref(second.ID), "#999999"})
	if err != nil {
		t.Fatalf("Bury: %v", err)
	}
	if len(out.BuriedIDs) != 2 || out.BuriedIDs[0] != first.ID || out.BuriedIDs[1] != second.ID {
		t.Fatalf("unexpected BuriedIDs: %+v", out)
	}
	if out.Results[1].Error == "" || out.Results[3].Error == "" {
		t.Fatalf("cross-state and missing refs must report errors: %+v", out.Results)
	}
	// Verify graveyard rows carry accurate byte sizes for total size calculation.
	page, err := a.Graveyard(GraveyardQuery{})
	if err != nil {
		t.Fatal(err)
	}
	sizes := map[int64]int64{}
	for _, row := range page.Rows {
		if row.Burial != nil {
			sizes[row.ID] = row.Burial.Size
		}
	}
	if sizes[first.ID] != 300 || sizes[second.ID] != 700 {
		t.Fatalf("burial sizes missing: %+v", sizes)
	}
	// Undo via Resurrect restores both newly buried items in place.
	undoRefs := []string{"#" + ref(out.BuriedIDs[0]), "#" + ref(out.BuriedIDs[1])}
	restored, err := a.Resurrect(undoRefs)
	if err != nil || len(restored.Results) != 2 || restored.Results[0].Action != ledger.ActionResurrected || restored.Results[1].Action != ledger.ActionResurrected {
		t.Fatalf("undo resurrect: %+v %v", restored, err)
	}
}

func TestBuriedIDsKeepsBuriedRecordWithCleanupError(t *testing.T) {
	ids := buriedIDs([]lifecycle.GraveResult{
		{Ref: "#1", Action: ledger.ActionBuried, Burial: &ledger.Burial{ID: 1}},
		{Ref: "#2", Action: ledger.ActionBuried, Burial: &ledger.Burial{ID: 2}, Error: "manifest locked during cleanup"},
		{Ref: "#3", Action: ledger.ActionRecycled},
		{Ref: "#4", Action: ledger.ActionRefused, Error: "refused"},
	})
	if len(ids) != 2 || ids[0] != 1 || ids[1] != 2 {
		t.Fatalf("buriedIDs = %v, want [1 2]", ids)
	}
}

type fakeRecycleFS struct {
	winfs.FS
	recycled []string
}

func (f *fakeRecycleFS) Recycle(path string, _ corefs.Identity) error {
	f.recycled = append(f.recycled, path)
	return os.Remove(path)
}

func TestBuryAndUpcomingStayAlignedInRecycleModeAfterDiskConfigEdit(t *testing.T) {
	a, root := fixture(t)
	rfs := &fakeRecycleFS{}
	a.deps.Service.FS = rfs
	a.deps.Service.Mode = lifecycle.ModeRecycle
	// Externally edit config.toml to graveyard while the live GUI service runs in recycle mode.
	write(t, filepath.Join(a.deps.ConfigDir, "config.toml"), "[graveyard]\nmode = \"graveyard\"\n")

	plain := add(t, a, filepath.Join(root, "plain.txt"), time.Now().Add(time.Hour))
	up, err := a.Upcoming("")
	if err != nil || up.Mode != lifecycle.ModeRecycle {
		t.Fatalf("Upcoming mode = %q, err = %v; want recycle", up.Mode, err)
	}
	reply, err := a.Bury([]string{"#" + ref(plain.ID)})
	if err != nil || len(reply.Results) != 1 || reply.Results[0].Action != ledger.ActionRecycled || len(reply.BuriedIDs) != 0 {
		t.Fatalf("Bury should recycle plain file matching Upcoming.Mode: %+v %v", reply, err)
	}
	if len(rfs.recycled) != 1 {
		t.Fatalf("expected 1 recycled file, got %v", rfs.recycled)
	}
}

func TestAddRegistersFilesAndFolders(t *testing.T) {
	a, root := fixture(t)
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	a.deps.Now = func() time.Time { return now }
	a.deps.Service.Now = a.deps.Now

	filePath := filepath.Join(root, "report.pdf")
	dirPath := filepath.Join(root, "scratch-dir")
	write(t, filePath, "hello")
	write(t, filepath.Join(dirPath, "inner.txt"), "inside")

	reply, err := a.Add([]string{filePath, dirPath}, "7d", "dropped from desktop")
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	if reply.Error != "" || reply.AddedCount != 2 || reply.ProtectedCount != 0 || reply.FailedCount != 0 || len(reply.Results) != 2 {
		t.Fatalf("unexpected AddReply: %+v", reply)
	}
	for _, r := range reply.Results {
		if r.Item == nil || r.Error != "" || r.Protected {
			t.Fatalf("unexpected item result: %+v", r)
		}
		if !r.Item.ExpiresAt.Equal(now.Add(7 * 24 * time.Hour)) {
			t.Fatalf("expiry = %v, want %v", r.Item.ExpiresAt, now.Add(7*24*time.Hour))
		}
		if r.Item.Note != "dropped from desktop" {
			t.Fatalf("note = %q, want %q", r.Item.Note, "dropped from desktop")
		}
	}
	up, err := a.Upcoming("")
	if err != nil || len(up.Items) != 2 {
		t.Fatalf("Upcoming after Add: %+v %v", up, err)
	}
}

func TestAddGuardRefusesProtectedAndKeepsValidBatch(t *testing.T) {
	a, root := fixture(t)
	protectedDir := filepath.Join(root, "protected-zone")
	validFile := filepath.Join(root, "temp.log")
	missingFile := filepath.Join(root, "missing.log")
	write(t, filepath.Join(protectedDir, "keep.txt"), "important")
	write(t, validFile, "ephemeral")
	a.deps.Service.Guard.Keep = append(a.deps.Service.Guard.Keep, protectedDir)

	reply, err := a.Add([]string{protectedDir, validFile, missingFile}, "3d", "")
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	if reply.AddedCount != 1 || reply.ProtectedCount != 1 || reply.FailedCount != 1 || len(reply.Results) != 3 {
		t.Fatalf("unexpected batch counts: %+v", reply)
	}
	if !reply.Results[0].Protected || reply.Results[0].Reason == "" || reply.Results[0].Error == "" {
		t.Fatalf("expected protected refusal on slot 0: %+v", reply.Results[0])
	}
	if reply.Results[1].Error != "" || reply.Results[1].Protected || reply.Results[1].Item == nil {
		t.Fatalf("valid file in same batch should succeed: %+v", reply.Results[1])
	}
	if reply.Results[2].Protected || reply.Results[2].Error == "" {
		t.Fatalf("missing file should report non-protected failure: %+v", reply.Results[2])
	}
}

func TestAddValidationErrors(t *testing.T) {
	a, root := fixture(t)
	if _, err := a.Add(nil, "1d", ""); err == nil {
		t.Fatal("empty paths accepted")
	}
	if _, err := a.Add([]string{"  ", ""}, "1d", ""); err == nil {
		t.Fatal("blank paths accepted")
	}
	filePath := filepath.Join(root, "file.txt")
	write(t, filePath, "x")
	if _, err := a.Add([]string{filePath}, "not-a-duration", ""); err == nil {
		t.Fatal("invalid lifespan accepted")
	}
}

func TestBuryPathsBatchPartialAndGuard(t *testing.T) {
	a, root := fixture(t)
	protectedDir := filepath.Join(root, "safe-dir")
	buriableFile := filepath.Join(root, "throwaway.tmp")
	write(t, filepath.Join(protectedDir, "doc.txt"), "keep")
	write(t, buriableFile, "bye")
	a.deps.Service.Guard.Keep = append(a.deps.Service.Guard.Keep, protectedDir)

	if _, err := a.BuryPaths(nil, ""); err == nil {
		t.Fatal("empty paths accepted")
	}
	reply, err := a.BuryPaths([]string{protectedDir, buriableFile}, "dropped bury")
	if err != nil {
		t.Fatalf("BuryPaths: %v", err)
	}
	if reply.BuriedCount != 1 || reply.ProtectedCount != 1 || reply.FailedCount != 0 || len(reply.BuriedIDs) != 1 {
		t.Fatalf("unexpected BuryPathsReply: %+v", reply)
	}
	raw, err := json.Marshal(reply)
	if err != nil {
		t.Fatalf("marshal BuryPathsReply: %v", err)
	}
	var decoded BuryPathsReply
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal BuryPathsReply: %v", err)
	}
	if decoded.ProtectedCount != 1 || decoded.BuriedCount != 1 || decoded.FailedCount != 0 {
		t.Fatalf("decoded BuryPathsReply counts mismatch: %+v", decoded)
	}
	if len(decoded.Results) != 2 || decoded.Results[0].Action != ledger.ActionRefused || decoded.Results[1].Action != ledger.ActionBuried {
		t.Fatalf("decoded BuryPathsReply actions mismatch: %+v", decoded.Results)
	}
	if _, err := os.Stat(protectedDir); err != nil {
		t.Fatalf("protected dir was touched: %v", err)
	}
	if _, err := os.Stat(buriableFile); !os.IsNotExist(err) {
		t.Fatalf("buriable file still at original location: %v", err)
	}
}

func TestPickFilesWiring(t *testing.T) {
	a, _ := fixture(t)
	if _, err := a.PickFiles(); err == nil {
		t.Fatal("expected error without file picker")
	}
	SetFilesPicker(a, func() ([]string, error) { return nil, nil })
	got, err := a.PickFiles()
	if err != nil || got == nil || len(got) != 0 {
		t.Fatalf("cancelled PickFiles = %#v, %v; want empty non-nil slice", got, err)
	}
	SetFilesPicker(a, func() ([]string, error) { return []string{"a.txt", "b.txt"}, nil })
	got, err = a.PickFiles()
	if err != nil || len(got) != 2 || got[0] != "a.txt" || got[1] != "b.txt" {
		t.Fatalf("PickFiles = %#v, %v", got, err)
	}
}

func TestResetOnboardingClearsOnlyMarker(t *testing.T) {
	a, root := fixture(t)
	marker := filepath.Join(a.deps.ConfigDir, "onboarding.json")
	cfgPath := filepath.Join(a.deps.ConfigDir, "config.toml")
	write(t, marker, `{"completed":true}`)
	write(t, cfgPath, "[graveyard]\nretention_days = 14\n")
	tracked := add(t, a, filepath.Join(root, "keep.log"), time.Now().Add(time.Hour))

	if err := a.ResetOnboarding(); err != nil {
		t.Fatalf("ResetOnboarding: %v", err)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("onboarding.json still present: %v", err)
	}
	// Idempotent when called again after marker is already gone.
	if err := a.ResetOnboarding(); err != nil {
		t.Fatalf("second ResetOnboarding: %v", err)
	}
	// Config and tracked items remain untouched.
	if _, err := os.Stat(cfgPath); err != nil {
		t.Fatalf("config.toml missing: %v", err)
	}
	up, err := a.Upcoming("")
	if err != nil || len(up.Items) != 1 || up.Items[0].ID != tracked.ID {
		t.Fatalf("ledger disturbed by ResetOnboarding: %+v %v", up, err)
	}
	// Refuse if onboarding.json is a directory instead of a regular file.
	if err := os.Mkdir(marker, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := a.ResetOnboarding(); err == nil {
		t.Fatal("expected error when onboarding.json is a directory")
	}
}

func TestSpaceStatsSeparatesPurgedFromGraveBytes(t *testing.T) {
	a, root := fixture(t)
	firstPath := filepath.Join(root, "purge-me.bin")
	secondPath := filepath.Join(root, "stay-in-grave.bin")
	thirdPath := filepath.Join(root, "rescue-me.bin")
	write(t, firstPath, strings.Repeat("a", 400))
	write(t, secondPath, strings.Repeat("b", 600))
	write(t, thirdPath, strings.Repeat("c", 250))

	b1, err := a.deps.Service.Bury([]string{firstPath}, false, "")
	if err != nil || len(b1) != 1 || b1[0].Burial == nil {
		t.Fatalf("bury 1: %+v %v", b1, err)
	}
	b2, err := a.deps.Service.Bury([]string{secondPath}, false, "")
	if err != nil || len(b2) != 1 || b2[0].Burial == nil {
		t.Fatalf("bury 2: %+v %v", b2, err)
	}
	b3, err := a.deps.Service.Bury([]string{thirdPath}, false, "")
	if err != nil || len(b3) != 1 || b3[0].Burial == nil {
		t.Fatalf("bury 3: %+v %v", b3, err)
	}
	if _, err := a.Purge([]string{"#" + ref(b1[0].Burial.ID)}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Resurrect([]string{"#" + ref(b3[0].Burial.ID)}); err != nil {
		t.Fatal(err)
	}

	stats, err := a.SpaceStats()
	if err != nil {
		t.Fatalf("SpaceStats: %v", err)
	}
	if stats.PurgedBytes != 400 {
		t.Fatalf("PurgedBytes = %d, want 400", stats.PurgedBytes)
	}
	if stats.GraveBytes != 600 || stats.GraveCount != 1 {
		t.Fatalf("GraveBytes=%d GraveCount=%d, want 600 / 1", stats.GraveBytes, stats.GraveCount)
	}
	if stats.Resurrected != 1 {
		t.Fatalf("Resurrected = %d, want 1", stats.Resurrected)
	}
}
