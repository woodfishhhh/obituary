package cmdutil

import (
	"fmt"
	"io"

	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"github.com/woodfishhhh/obituary/internal/i18n"
	"github.com/woodfishhhh/obituary/internal/sizeunit"
)

// FormatQuotaOverflow renders a human- and AI-readable Plan A reminder when an
// oversized object stays in place and moves to pending decisions.
func FormatQuotaOverflow(l *i18n.Localizer, o *lifecycle.QuotaOverflow, dryRun bool) string {
	key := "cli.quota.overflow"
	if dryRun {
		key = "cli.quota.overflow_dry_run"
	}
	unit := SizeUnit()
	return l.Text(key, map[string]any{
		"Path":       o.Path,
		"Size":       sizeunit.Format(o.ItemBytes, unit),
		"Limit":      sizeunit.Format(o.MaxBytes, unit),
		"ProposalID": o.ProposalID,
	})
}

// PrintQuotaEviction writes a concise FIFO auto-purge summary to w when quota
// enforcement purged or retried any graveyard items.
func PrintQuotaEviction(w io.Writer, l *i18n.Localizer, ev *lifecycle.QuotaEviction, dryRun bool) {
	if ev == nil {
		return
	}
	if ev.PurgedCount > 0 {
		key := "cli.quota.evicted"
		if dryRun {
			key = "cli.quota.evicted_dry_run"
		}
		unit := SizeUnit()
		fmt.Fprintln(w, l.Text(key, map[string]any{
			"Limit": sizeunit.Format(ev.MaxBytes, unit),
			"Count": ev.PurgedCount,
			"Freed": sizeunit.Format(ev.FreedBytes, unit),
			"Used":  sizeunit.Format(ev.AfterBytes, unit),
		}))
	}
	if ev.FailedCount > 0 {
		fmt.Fprintln(w, l.Text("cli.quota.eviction_partial_failed", map[string]any{
			"Failed": ev.FailedCount,
		}))
	}
}
