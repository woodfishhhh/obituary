package ledger

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/woodfishhhh/obituary/internal/pathutil"
)

// Index returns the position of the item with id, or -1.
func (st *State) Index(id int64) int {
	for i, item := range st.Items {
		if item.ID == id {
			return i
		}
	}
	return -1
}

// BurialReferenceID classifies the spelling before parsing its value. A failed
// numeric parse must never turn a destructive grave reference into a filename.
// Lifespan commands deliberately retain their historical fallback in find.
func BurialReferenceID(ref string) (id int64, numeric bool, err error) {
	trimmed := strings.TrimSpace(ref)
	digits := strings.TrimPrefix(trimmed, "#")
	if len(digits) > 0 && (digits[0] == '+' || digits[0] == '-') {
		digits = digits[1:]
	}
	if digits == "" {
		return 0, false, nil
	}
	for _, c := range digits {
		if c < '0' || c > '9' {
			return 0, false, nil
		}
	}
	id, err = strconv.ParseInt(strings.TrimPrefix(ref, "#"), 10, 64)
	if err != nil || trimmed != ref {
		return 0, true, fmt.Errorf("%q is not a valid burial ID; for a filename use ./%s or an absolute path", ref, ref)
	}
	return id, true, nil
}

// BurialIndex returns the position of the burial with id, or -1.
func (st *State) BurialIndex(id int64) int {
	for i, b := range st.Burials {
		if b.ID == id {
			return i
		}
	}
	return -1
}

// FindBurial matches a numeric ID or an original path (the latest burial wins).
func (st *State) FindBurial(ref string) (int, error) {
	if id, numeric, err := BurialReferenceID(ref); numeric {
		if err != nil {
			return -1, err
		}
		if idx := st.BurialIndex(id); idx >= 0 {
			return idx, nil
		}
		return -1, nil // every numeric grave reference is an ID, even when absent
	}
	abs, err := pathutil.Abs(ref)
	if err != nil {
		return -1, err
	}
	paths := make([]string, len(st.Burials))
	for i, b := range st.Burials {
		if !pathutil.RequiresDirectory(ref) || b.IsDir {
			paths[i] = b.Path
		}
	}
	matches, exact := matchingPaths(paths, abs)
	if !exact && len(matches) > 1 {
		return -1, fmt.Errorf("%s matches multiple burials; use an ID", ref)
	}
	found := -1
	for _, i := range matches {
		if found < 0 || st.Burials[i].BuriedAt.After(st.Burials[found].BuriedAt) {
			found = i
		}
	}
	return found, nil
}

// FindPath returns the sole matching record, refusing ambiguous ledger paths.
func (st *State) FindPath(path string) (int, error) {
	found := -1
	var ids []string
	paths := make([]string, len(st.Items))
	for i, item := range st.Items {
		if !pathutil.RequiresDirectory(path) || item.IsDir {
			paths[i] = item.Path
		}
	}
	matches, _ := matchingPaths(paths, path)
	for _, i := range matches {
		found = i
		ids = append(ids, fmt.Sprintf("#%d", st.Items[i].ID))
	}
	if len(ids) > 1 {
		return -1, fmt.Errorf("%s matches multiple records: %s; use an ID", path, strings.Join(ids, ", "))
	}
	return found, nil
}

// FindIdentity returns the index of the item tracking the object id, or -1.
func (st *State) FindIdentity(id Identity) int {
	id = id.Normalized()
	for i, item := range st.Items {
		if item.Identity != nil && item.Identity.Normalized() == id {
			return i
		}
	}
	return -1
}

// NextDue returns the earliest moment any item or burial needs attention.
func (st *State) NextDue() (time.Time, bool) {
	return st.NextDueFor(0)
}

// NextDueFor returns the earliest moment any item or burial needs attention
// under the active graveyard capacity limit (0 means unlimited), skipping
// expired items already waiting on a pending quota decision.
func (st *State) NextDueFor(maxBytes int64) (time.Time, bool) {
	var next time.Time
	for _, item := range st.Items {
		if AwaitingWatchBurial(st, item) || AwaitingQuotaDecision(st, item, maxBytes) {
			continue
		}
		due := item.ExpiresAt
		if item.NextAttempt.After(due) {
			due = item.NextAttempt
		}
		if next.IsZero() || due.Before(next) {
			next = due
		}
	}
	for _, b := range st.Burials {
		due := b.PurgeAt
		if b.PurgeIntent != nil {
			due = b.NextPurgeAttempt
			if due.IsZero() {
				due = b.PurgeIntent.VerifiedAt
			}
		} else if b.NextPurgeAttempt.After(due) {
			due = b.NextPurgeAttempt
		}
		if next.IsZero() || due.Before(next) {
			next = due
		}
	}
	for _, intent := range st.ContainerIntents {
		if next.IsZero() || intent.At.Before(next) {
			next = intent.At
		}
	}
	for _, intent := range st.ExternalIntents {
		if next.IsZero() || intent.At.Before(next) {
			next = intent.At
		}
	}
	return next, !next.IsZero()
}
