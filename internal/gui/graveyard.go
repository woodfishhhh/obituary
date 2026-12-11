package gui

import (
	"cmp"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
	corelifespan "github.com/woodfishhhh/obituary/internal/core/lifespan"
)

type GraveyardQuery struct {
	Filter string `json:"filter"`
	Limit  int    `json:"limit"`
	After  string `json:"after"`
	Sort   string `json:"sort,omitempty"` // "" | "recent" | "purge"
}

type GraveRow struct {
	ID      int64                   `json:"id"`
	Status  string                  `json:"status"`
	Burial  *ledger.Burial          `json:"burial,omitempty"`
	Pending *lifecycle.PendingGrave `json:"pending,omitempty"`
}

type GraveyardPage struct {
	Rows          []GraveRow              `json:"rows"`
	Total         int                     `json:"total"`
	PendingCount  int                     `json:"pendingCount"`
	GraveBytes    int64                   `json:"graveBytes"`
	GraveMaxBytes int64                   `json:"graveMaxBytes"`
	HasMore       bool                    `json:"hasMore"`
	NextAfter     string                  `json:"nextAfter"`
	Restored      []lifecycle.GraveResult `json:"restored"`
	Error         string                  `json:"error,omitempty"`
}

// Use a stable key so removals between pages cannot shift unread entries behind
// the cursor. GUI sorts by time, so its opaque cursor includes time, ID and
// manifest (even for unnumbered errors).
type graveCursor struct {
	Time      time.Time `json:"time"`
	ID        int64     `json:"id"`
	Manifest  string    `json:"manifest"`
	Filter    string    `json:"filter"`
	Sort      string    `json:"sort,omitempty"`
	HasBurial bool      `json:"hasBurial,omitempty"`
}

func normalizeGraveSort(raw string) (string, error) {
	switch raw {
	case "", "recent":
		return "recent", nil
	case "purge":
		return "purge", nil
	default:
		return "", fmt.Errorf("sort must be empty, recent or purge")
	}
}

func rowCursor(row GraveRow, filter, sort string) graveCursor {
	c := graveCursor{ID: row.ID, Filter: filter, Sort: sort, HasBurial: row.Burial != nil}
	if row.Burial != nil {
		if sort == "purge" {
			c.Time = row.Burial.PurgeAt
		} else {
			c.Time = row.Burial.BuriedAt
		}
	}
	if row.Pending != nil {
		c.Manifest = row.Pending.Manifest
	}
	return c
}

func compareGraves(a, b graveCursor) int {
	if a.HasBurial != b.HasBurial {
		if a.HasBurial {
			return -1
		}
		return 1
	}
	if n := compareGraveOrder(a, b); n != 0 {
		return n
	}
	return cmp.Compare(a.Manifest, b.Manifest)
}

func compareGraveOrder(a, b graveCursor) int {
	if a.Sort == "purge" {
		return cmp.Or(a.Time.Compare(b.Time), cmp.Compare(a.ID, b.ID))
	}
	return cmp.Or(b.Time.Compare(a.Time), cmp.Compare(b.ID, a.ID))
}

func graveBounds(query GraveyardQuery) (int, string, *graveCursor, error) {
	if query.Limit < 0 || query.Limit > 200 {
		return 0, "", nil, fmt.Errorf("limit must be between 0 and 200")
	}
	sort, err := normalizeGraveSort(query.Sort)
	if err != nil {
		return 0, "", nil, err
	}
	limit := query.Limit
	if limit == 0 {
		limit = 200
	}
	if query.After == "" {
		return limit, sort, nil, nil
	}
	data, err := base64.RawURLEncoding.DecodeString(query.After)
	var cursor graveCursor
	if err != nil || json.Unmarshal(data, &cursor) != nil || cursor.Filter != query.Filter {
		return 0, "", nil, fmt.Errorf("invalid cursor; restart the graveyard query")
	}
	cursorSort, err := normalizeGraveSort(cursor.Sort)
	if err != nil || cursorSort != sort {
		return 0, "", nil, fmt.Errorf("invalid cursor; restart the graveyard query")
	}
	return limit, sort, &cursor, nil
}

func (a *API) Graveyard(query GraveyardQuery) (GraveyardPage, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	limit, sort, cursor, err := graveBounds(query)
	if err != nil {
		return GraveyardPage{}, err
	}
	view, readErr := a.deps.Service.ReadGraveyard()
	if view == nil {
		return GraveyardPage{}, readErr
	}
	rows := graveRows(view, query.Filter, sort)
	maxBytes := a.deps.Service.GraveyardMaxBytes
	if cfg, cfgErr := a.readConfig(); cfgErr == nil {
		maxBytes = cfg.Graveyard.MaxBytes()
	}
	var diskBytes int64
	for _, b := range view.Burials {
		if b.IsFile() && b.Source != "quota-decision" {
			diskBytes += b.Size
		}
	}
	page := GraveyardPage{Rows: []GraveRow{}, Total: len(rows), PendingCount: len(view.Pending), GraveBytes: diskBytes, GraveMaxBytes: maxBytes, Restored: list(view.Restored), Error: errorText(readErr)}
	for _, row := range rows {
		if cursor != nil && compareGraves(rowCursor(row, query.Filter, sort), *cursor) <= 0 {
			continue
		}
		if len(page.Rows) == limit {
			page.HasMore = true
			break
		}
		page.Rows = append(page.Rows, row)
	}
	if page.HasMore {
		data, err := json.Marshal(rowCursor(page.Rows[len(page.Rows)-1], query.Filter, sort))
		if err != nil {
			return page, err
		}
		page.NextAfter = base64.RawURLEncoding.EncodeToString(data)
	}
	return page, nil
}

func graveRows(view *lifecycle.GraveyardView, filter, sort string) []GraveRow {
	rows := make([]GraveRow, 0, len(view.Burials)+len(view.Pending))
	for i := range view.Burials {
		b := &view.Burials[i]
		rows = append(rows, GraveRow{ID: b.ID, Status: "buried", Burial: b})
	}
	for i := range view.Pending {
		p := &view.Pending[i]
		rows = append(rows, GraveRow{ID: p.Number(), Status: p.Status, Burial: p.Burial, Pending: p})
	}
	rows = slices.DeleteFunc(rows, func(row GraveRow) bool {
		path := ""
		if row.Burial != nil {
			path = row.Burial.Path
		}
		if row.Pending != nil {
			path += "\n" + row.Pending.Path + "\n" + row.Pending.Manifest
		}
		return !strings.Contains(strings.ToLower(path), strings.ToLower(filter))
	})
	slices.SortStableFunc(rows, func(a, b GraveRow) int { return compareGraves(rowCursor(a, filter, sort), rowCursor(b, filter, sort)) })
	return rows
}

func (a *API) Resurrect(refs []string) (GraveReply, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := requireRefs(refs); err != nil {
		return GraveReply{Results: []lifecycle.GraveResult{}}, err
	}
	results, err := a.deps.Service.Resurrect(refs)
	return GraveReply{Results: list(results), Error: errorText(err)}, nil
}

func (a *API) Purge(refs []string) (GraveReply, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := requireRefs(refs); err != nil {
		return GraveReply{Results: []lifecycle.GraveResult{}}, err
	}
	results, err := a.deps.Service.PurgeRefs(refs, false)
	return GraveReply{Results: list(results), Error: errorText(err)}, nil
}

// ExtendGraves pushes the cremation deadline of buried records back by lifespan.
func (a *API) ExtendGraves(refs []string, lifespan string) (GraveReply, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := requireRefs(refs); err != nil {
		return GraveReply{Results: []lifecycle.GraveResult{}}, err
	}
	duration, err := corelifespan.ParseDuration(lifespan)
	if err != nil {
		return GraveReply{Results: []lifecycle.GraveResult{}}, err
	}
	results, err := a.deps.Service.ExtendGraves(refs, duration)
	return GraveReply{Results: list(results), Error: errorText(err)}, nil
}
