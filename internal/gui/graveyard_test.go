package gui

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
)

func TestGraveyardSortFilterAndCursor(t *testing.T) {
	a, root := fixture(t)
	first := bury(t, a, filepath.Join(root, "first.log"))
	second := bury(t, a, filepath.Join(root, "second.log"))
	page, err := a.Graveyard(GraveyardQuery{Limit: 1})
	if err != nil || page.Error != "" || len(page.Rows) != 1 || page.Rows[0].ID != second.ID || !page.HasMore {
		t.Fatalf("first page: %+v %v", page, err)
	}
	// Removing the cursor item does not skip the next item as offsets do.
	if _, err := a.Resurrect([]string{ref(second.ID)}); err != nil {
		t.Fatal(err)
	}
	next, err := a.Graveyard(GraveyardQuery{Limit: 1, After: page.NextAfter})
	if err != nil || len(next.Rows) != 1 || next.Rows[0].ID != first.ID || next.HasMore {
		t.Fatalf("next: %+v %v", next, err)
	}
	filtered, err := a.Graveyard(GraveyardQuery{Filter: "FIRST"})
	if err != nil || len(filtered.Rows) != 1 {
		t.Fatalf("filter: %+v %v", filtered, err)
	}
	for _, q := range []GraveyardQuery{{Limit: -1}, {Limit: 201}, {After: "bad"}, {Filter: "changed", After: page.NextAfter}} {
		if _, err := a.Graveyard(q); err == nil {
			t.Fatalf("accepted %+v", q)
		}
	}
	breakStore(t, a)
	if _, err := a.Graveyard(GraveyardQuery{}); err == nil {
		t.Fatal("unreadable store hidden")
	}
}

func TestGraveyardIncludesPendingManifestErrors(t *testing.T) {
	a, root := fixture(t)
	b := bury(t, a, filepath.Join(root, "pending.log"))
	manifest := filepath.Join(filepath.Dir(filepath.Dir(b.Grave)), "999.json")
	write(t, manifest, "broken manifest")
	page, err := a.Graveyard(GraveyardQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if page.PendingCount == 0 {
		t.Fatalf("pending manifest omitted: %+v", page)
	}
	found := false
	for _, row := range page.Rows {
		if row.Pending != nil && row.Pending.Error != "" {
			found = true
		}
	}
	if !found {
		t.Fatalf("manifest failure hidden: %+v", page)
	}
}

func TestGraveyardReceiptPreservesRestoreAndPurgeFailures(t *testing.T) {
	a, root := fixture(t)
	b := bury(t, a, filepath.Join(root, "restore.log"))
	write(t, b.Path, "replacement")
	failed, err := a.Resurrect([]string{ref(b.ID)})
	if err != nil || len(failed.Results) != 1 || failed.Results[0].Action != ledger.ActionResurrected || strings.EqualFold(failed.Results[0].Path, b.Path) {
		t.Fatalf("alternate restore path: %+v %v", failed, err)
	}
	data, _ := os.ReadFile(b.Path)
	if string(data) != "replacement" {
		t.Fatal("overwrote replacement")
	}
	b = bury(t, a, filepath.Join(root, "restore-ok.log"))
	restored, err := a.Resurrect([]string{ref(b.ID), "999999"})
	if err != nil || restored.Results[0].Action != ledger.ActionResurrected || !strings.EqualFold(restored.Results[0].Path, b.Path) || restored.Results[1].Error == "" {
		t.Fatalf("restore: %+v %v", restored, err)
	}
	b = bury(t, a, filepath.Join(root, "purge.log"))
	purged, err := a.Purge([]string{ref(b.ID), "999999"})
	if err != nil || purged.Results[0].Action != ledger.ActionPurged || purged.Results[1].Error == "" {
		t.Fatalf("purge: %+v %v", purged, err)
	}
	if _, err := os.Stat(b.Grave); !os.IsNotExist(err) {
		t.Fatalf("purge did not remove payload: %v", err)
	}
	if _, err := a.Purge(nil); err == nil {
		t.Fatal("empty purge selected all")
	}
	if _, err := a.Resurrect(nil); err == nil {
		t.Fatal("empty restore accepted")
	}
}

func TestGraveyardCursorUsesTimeBeforeID(t *testing.T) {
	a, root := fixture(t)
	b1 := bury(t, a, filepath.Join(root, "older-id.log"))
	b2 := bury(t, a, filepath.Join(root, "newer-id.log"))
	if err := a.deps.Service.Store.Update(func(st *ledger.State) error {
		for i := range st.Burials {
			if st.Burials[i].ID == b1.ID {
				st.Burials[i].BuriedAt = time.Now().Add(time.Hour)
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	page, err := a.Graveyard(GraveyardQuery{Limit: 1})
	if err != nil || page.Rows[0].ID != b1.ID {
		t.Fatalf("time ordering: %+v %v", page, err)
	}
	page, err = a.Graveyard(GraveyardQuery{Limit: 1, After: page.NextAfter})
	if err != nil || page.Rows[0].ID != b2.ID {
		t.Fatalf("cursor ordering: %+v %v", page, err)
	}
}

func TestGraveyardSortPurgeAndCursorStability(t *testing.T) {
	a, root := fixture(t)
	seedSortBurials(t, a, root)
	for sort, want := range map[string][]int64{
		"":       {13, 11, 12, 10, 999},
		"recent": {13, 11, 12, 10, 999},
		"purge":  {11, 12, 10, 13, 999},
	} {
		all, err := a.Graveyard(GraveyardQuery{Sort: sort})
		if err != nil {
			t.Fatal(err)
		}
		assertGraveRowIDs(t, all.Rows, want)
		for _, limit := range []int{1, 2, 3, 5} {
			got := collectPagedGraveIDs(t, a, sort, limit)
			if !slices.Equal(got, want) {
				t.Fatalf("sort=%q limit=%d got=%v want=%v", sort, limit, got, want)
			}
		}
	}
	assertPurgeCursorAfterRemoval(t, a)
}

func seedSortBurials(t *testing.T, a *API, root string) {
	t.Helper()
	burials := []ledger.Burial{
		{ID: 10, Path: filepath.Join(root, "a.log"), BuriedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), PurgeAt: time.Date(2026, 1, 4, 0, 0, 0, 0, time.UTC)},
		{ID: 11, Path: filepath.Join(root, "b.log"), BuriedAt: time.Date(2026, 1, 3, 0, 0, 0, 0, time.UTC), PurgeAt: time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)},
		{ID: 12, Path: filepath.Join(root, "c.log"), BuriedAt: time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC), PurgeAt: time.Date(2026, 1, 3, 0, 0, 0, 0, time.UTC)},
		{ID: 13, Path: filepath.Join(root, "d.log"), BuriedAt: time.Date(2026, 1, 4, 0, 0, 0, 0, time.UTC), PurgeAt: time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)},
	}
	if err := a.deps.Service.Store.Update(func(st *ledger.State) error {
		st.Burials = burials
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(a.deps.Service.Store.Home, "graveyard", "999.json"), "broken manifest")
}

func collectPagedGraveIDs(t *testing.T, a *API, sort string, limit int) []int64 {
	t.Helper()
	var got []int64
	query := GraveyardQuery{Sort: sort, Limit: limit}
	for {
		page, err := a.Graveyard(query)
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range page.Rows {
			got = append(got, row.ID)
		}
		if !page.HasMore {
			if page.NextAfter != "" {
				t.Fatalf("last page has cursor: %+v", page)
			}
			return got
		}
		query.After = page.NextAfter
	}
}

func assertPurgeCursorAfterRemoval(t *testing.T, a *API) {
	t.Helper()
	first, err := a.Graveyard(GraveyardQuery{Sort: "purge", Limit: 1})
	if err != nil || len(first.Rows) != 1 || first.Rows[0].ID != 11 {
		t.Fatalf("first purge page: %+v %v", first, err)
	}
	if err := a.deps.Service.Store.Update(func(st *ledger.State) error {
		st.Burials = slices.DeleteFunc(st.Burials, func(b ledger.Burial) bool { return b.ID == 11 })
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	next, err := a.Graveyard(GraveyardQuery{Sort: "purge", Limit: 1, After: first.NextAfter})
	if err != nil || len(next.Rows) != 1 || next.Rows[0].ID != 12 {
		t.Fatalf("removed cursor skipped a row: %+v %v", next, err)
	}
	recent, err := a.Graveyard(GraveyardQuery{Sort: "recent", Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	for _, query := range []GraveyardQuery{{Sort: "purge", After: recent.NextAfter}, {Sort: "bogus"}} {
		if _, err := a.Graveyard(query); err == nil {
			t.Fatalf("accepted %+v", query)
		}
	}
}

func TestPropertyGraveyardCursorPagination(t *testing.T) {
	_, root := fixture(t)
	rng := rand.New(rand.NewPCG(42, 99))
	base := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	view := &lifecycle.GraveyardView{}
	for i := int64(1); i <= 36; i++ {
		buried := base.Add(time.Duration(rng.IntN(4)) * 24 * time.Hour)
		view.Burials = append(view.Burials, ledger.Burial{ID: i, Path: filepath.Join(root, fmt.Sprintf("%d.log", i)), BuriedAt: buried, PurgeAt: base.Add(time.Duration(rng.IntN(4)) * 24 * time.Hour)})
	}
	for _, sort := range []string{"", "recent", "purge"} {
		want := graveRows(view, "", sort)
		for _, limit := range []int{1, 2, 5, 7, 13, 50} {
			got := paginateGraveRows(t, view, sort, limit)
			if len(got) != len(want) {
				t.Fatalf("sort=%q limit=%d len=%d want=%d", sort, limit, len(got), len(want))
			}
			for i := range want {
				if got[i].ID != want[i].ID {
					t.Fatalf("sort=%q limit=%d row %d: got %d want %d", sort, limit, i, got[i].ID, want[i].ID)
				}
			}
		}
	}
}

func paginateGraveRows(t *testing.T, view *lifecycle.GraveyardView, sort string, pageSize int) []GraveRow {
	t.Helper()
	var got []GraveRow
	var after string
	for pages := 0; ; pages++ {
		if pages > len(view.Burials)+2 {
			t.Fatal("pagination did not terminate")
		}
		limit, normalized, cursor, err := graveBounds(GraveyardQuery{Sort: sort, Limit: pageSize, After: after})
		if err != nil {
			t.Fatal(err)
		}
		rows := graveRows(view, "", normalized)
		page := make([]GraveRow, 0, limit)
		hasMore := false
		for _, row := range rows {
			if cursor != nil && compareGraves(rowCursor(row, "", normalized), *cursor) <= 0 {
				continue
			}
			if len(page) == limit {
				hasMore = true
				break
			}
			page = append(page, row)
		}
		got = append(got, page...)
		if !hasMore {
			return got
		}
		data, err := json.Marshal(rowCursor(page[len(page)-1], "", normalized))
		if err != nil {
			t.Fatal(err)
		}
		after = base64.RawURLEncoding.EncodeToString(data)
	}
}

func assertGraveRowIDs(t *testing.T, rows []GraveRow, want []int64) {
	t.Helper()
	got := make([]int64, len(rows))
	for i, row := range rows {
		got[i] = row.ID
	}
	if !slices.Equal(got, want) {
		t.Fatalf("grave IDs = %v, want %v", got, want)
	}
}

func TestExtendGravesAndPurgeRejectActiveItems(t *testing.T) {
	a, root := fixture(t)
	b1 := bury(t, a, filepath.Join(root, "grave-a.log"))
	b2 := bury(t, a, filepath.Join(root, "grave-b.log"))
	active := add(t, a, filepath.Join(root, "active.log"), time.Now().Add(24*time.Hour))

	if _, err := a.ExtendGraves(nil, "1d"); err == nil {
		t.Fatal("empty refs accepted")
	}
	if _, err := a.ExtendGraves([]string{"#" + ref(b1.ID)}, "bad"); err == nil {
		t.Fatal("invalid duration accepted")
	}
	ext, err := a.ExtendGraves([]string{"#" + ref(b1.ID), "#" + ref(active.ID), "#" + ref(b2.ID)}, "3d")
	if err != nil {
		t.Fatalf("ExtendGraves: %v", err)
	}
	if ext.Results[0].Action != ledger.ActionExtended || !ext.Results[0].Burial.PurgeAt.Equal(b1.PurgeAt.Add(72*time.Hour)) {
		t.Fatalf("b1 not extended: %+v", ext.Results[0])
	}
	if ext.Results[1].Error == "" {
		t.Fatalf("active item must fail ExtendGraves: %+v", ext.Results[1])
	}
	if ext.Results[2].Action != ledger.ActionExtended {
		t.Fatalf("b2 not extended: %+v", ext.Results[2])
	}
	// Batch purge also refuses active tracked item while purging both graves.
	purged, err := a.Purge([]string{"#" + ref(b1.ID), "#" + ref(active.ID), "#" + ref(b2.ID)})
	if err != nil {
		t.Fatalf("Purge: %v", err)
	}
	if purged.Results[0].Action != ledger.ActionPurged || purged.Results[1].Error == "" || purged.Results[2].Action != ledger.ActionPurged {
		t.Fatalf("unexpected purge batch: %+v", purged.Results)
	}
}
