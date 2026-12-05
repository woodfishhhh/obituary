package lifecycle_test

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/woodfishhhh/obituary/internal/auto"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	core "github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"github.com/woodfishhhh/obituary/internal/watch"
)

func TestWatchFilterProtectsIgnoredExtsAndSizeBoundsOnRegisterAndSweep(t *testing.T) {
	f := newFixture(t)
	f.svc.Owner = auto.Owner
	dl := filepath.Join(f.dir, "Downloads")
	if err := os.MkdirAll(dl, 0o700); err != nil {
		t.Fatal(err)
	}

	pdfLower := f.file("Downloads/contract.pdf")
	pdfUpper := f.file("Downloads/INVOICE.PDF")
	installer := f.file("Downloads/setup.exe")
	tinyFile := f.file("Downloads/tiny.exe")
	hugeFile := f.file("Downloads/huge.exe")
	if err := os.WriteFile(installer, []byte(strings.Repeat("x", 200)), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tinyFile, []byte("small"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(hugeFile, []byte(strings.Repeat("h", 600)), 0o600); err != nil {
		t.Fatal(err)
	}

	p, err := f.svc.SetWatchApprovedWithFilters(dl, "1h", core.WatchFirstSeen, core.WatchFilters{
		IgnoreExts:   []string{"PDF", ".docx"},
		MinSizeBytes: 100,
		MaxSizeBytes: 500,
	})
	if err != nil {
		t.Fatalf("SetWatchApprovedWithFilters: %v", err)
	}
	if err := watch.Reconcile(f.svc); err != nil {
		t.Fatalf("Reconcile: %v", err)
	}

	// Only setup.exe (200 bytes, not ignored) should be registered.
	items := f.items()
	if len(items) != 1 || items[0].Path != installer {
		t.Fatalf("expected only %s registered, got %+v", installer, items)
	}
	for _, protected := range []string{pdfLower, pdfUpper, tinyFile, hugeFile} {
		if err := f.svc.RegisterWatchChild(p, protected); err == nil {
			t.Errorf("protected file %s was registered", protected)
		}
	}

	// Sweep buries setup.exe on Windows (or safely retains/retries on POSIX where
	// folder-policy file burial enforces concurrent-writer safety), while keeping
	// all protected files intact.
	out := f.sweepAt(2 * time.Hour)
	if runtime.GOOS == "windows" {
		if len(out) != 1 || out[0].Action != core.ActionBuried {
			t.Fatalf("expected setup.exe buried, got %+v", out)
		}
	} else {
		if len(out) != 1 || (out[0].Action != core.ActionBuried && out[0].Action != core.ActionRetry) {
			t.Fatalf("expected setup.exe buried or safely retained on POSIX, got %+v", out)
		}
	}
	for _, protected := range []string{pdfLower, pdfUpper, tinyFile, hugeFile} {
		if !exists(protected) {
			t.Fatalf("protected file disappeared after sweep: %s", protected)
		}
	}
	for _, b := range f.burials() {
		for _, protected := range []string{pdfLower, pdfUpper, tinyFile, hugeFile} {
			if b.Path == protected {
				t.Fatalf("protected file was buried: %+v", b)
			}
		}
	}
}

func TestWatchFilterSweepBlocksRenamedToProtectedExtAndGrownBeyondMaxSize(t *testing.T) {
	t.Run("renamed-to-pdf", func(t *testing.T) {
		f := newFixture(t)
		f.svc.Owner = auto.Owner
		target := f.file("Downloads/draft.bin")
		dl := filepath.Dir(target)
		if _, err := f.svc.SetWatchApprovedWithFilters(dl, "1h", core.WatchFirstSeen, core.WatchFilters{
			IgnoreExts: []string{".pdf"},
		}); err != nil {
			t.Fatal(err)
		}
		if err := watch.Reconcile(f.svc); err != nil {
			t.Fatal(err)
		}
		if len(f.items()) != 1 {
			t.Fatalf("expected draft.bin tracked, got %+v", f.items())
		}

		// User renames the tracked file to .PDF before expiry.
		renamed := filepath.Join(dl, "important.PDF")
		if err := os.Rename(target, renamed); err != nil {
			t.Fatal(err)
		}
		out := f.sweepAt(2 * time.Hour)
		if runtime.GOOS != "windows" {
			requireRetainedRetry(t, f, out)
			if !exists(renamed) || len(f.burials()) != 0 {
				t.Fatalf("renamed .PDF was buried on POSIX: %+v", out)
			}
			return
		}
		if !exists(renamed) || len(f.burials()) != 0 || len(f.fs.recycled) != 0 || len(out) != 1 || out[0].Action != core.ActionRefused {
			t.Fatalf("renamed .PDF was not refused at sweep: exists=%t burials=%d out=%+v", exists(renamed), len(f.burials()), out)
		}
	})

	t.Run("grown-above-max-size", func(t *testing.T) {
		f := newFixture(t)
		f.svc.Owner = auto.Owner
		target := f.file("Downloads/archive.zip")
		dl := filepath.Dir(target)
		if err := os.WriteFile(target, []byte(strings.Repeat("a", 50)), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(target, f.clock, f.clock); err != nil {
			t.Fatal(err)
		}
		if _, err := f.svc.SetWatchApprovedWithFilters(dl, "1h", core.WatchFirstSeen, core.WatchFilters{
			MaxSizeBytes: 200,
		}); err != nil {
			t.Fatal(err)
		}
		if err := watch.Reconcile(f.svc); err != nil {
			t.Fatal(err)
		}
		if len(f.items()) != 1 {
			t.Fatalf("expected small zip tracked, got %+v", f.items())
		}

		// File grows past MaxSizeBytes before sweep (keeping old mtime so stability window is elapsed).
		if err := os.WriteFile(target, []byte(strings.Repeat("b", 500)), 0o600); err != nil {
			t.Fatal(err)
		}
		old := f.clock
		if err := os.Chtimes(target, old, old); err != nil {
			t.Fatal(err)
		}
		out := f.sweepAt(2 * time.Hour)
		if !exists(target) || len(f.burials()) != 0 || len(f.fs.recycled) != 0 || len(out) != 1 || out[0].Action != core.ActionRefused {
			t.Fatalf("file grown past MaxSizeBytes was not refused at sweep: exists=%t burials=%d out=%+v", exists(target), len(f.burials()), out)
		}
	})

	t.Run("policy-tightened-after-registration", func(t *testing.T) {
		f := newFixture(t)
		f.svc.Owner = auto.Owner
		doc := f.file("Downloads/thesis.pdf")
		dl := filepath.Dir(doc)
		p, err := f.svc.SetWatchApproved(dl, "1h", core.WatchFirstSeen)
		if err != nil {
			t.Fatal(err)
		}
		if err := watch.Reconcile(f.svc); err != nil {
			t.Fatal(err)
		}
		if len(f.items()) != 1 {
			t.Fatalf("expected thesis.pdf tracked before filter, got %+v", f.items())
		}
		// Tighten policy to protect .pdf without running Reconcile before Sweep.
		updated, err := f.svc.UpdateWatchFilters(p.ID, core.WatchFilters{IgnoreExts: []string{".pdf"}})
		if err != nil || !ledger.ExplicitlyApproved(updated) {
			t.Fatalf("tightening filter should stay approved: %+v %v", updated, err)
		}
		out := f.sweepAt(2 * time.Hour)
		if !exists(doc) || len(f.burials()) != 0 || len(out) != 1 || out[0].Action != core.ActionRefused {
			t.Fatalf("newly protected .pdf was buried at sweep: exists=%t burials=%d out=%+v", exists(doc), len(f.burials()), out)
		}
	})
}

func TestWatchFilterOnlyExtsSkipsDirectoriesAndNeverOverridesBuiltInGuards(t *testing.T) {
	f := newFixture(t)
	f.svc.Owner = auto.Owner
	desktop := filepath.Join(f.dir, "Desktop")
	if err := os.MkdirAll(desktop, 0o700); err != nil {
		t.Fatal(err)
	}
	f.svc.Guard.Keep = append(f.svc.Guard.Keep, desktop)
	f.svc.Guard.WatchAllowed = append(f.svc.Guard.WatchAllowed, desktop)
	f.svc.Guard.DesktopDirs = append(f.svc.Guard.DesktopDirs, desktop)

	shortcut := f.file("Desktop/Browser.lnk")
	meta := f.file("Desktop/desktop.ini")
	thumbs := f.file("Desktop/Thumbs.db")
	dsStore := f.file("Desktop/.DS_Store")
	installer := f.file("Desktop/tool.exe")
	folder := filepath.Dir(f.file("Desktop/project-dir/readme.md"))
	fakeExtDir := filepath.Dir(f.file("Desktop/looks-like.exe/inside.txt"))

	// Even if OnlyExts explicitly lists .lnk, .ini, .db, .ds_store, .exe, built-in
	// exemptions and directory rules must never be bypassed.
	if _, err := f.svc.SetWatchApprovedWithFilters(desktop, "1h", core.WatchFirstSeen, core.WatchFilters{
		OnlyExts: []string{".lnk", ".ini", ".db", ".ds_store", ".exe"},
	}); err != nil {
		t.Fatalf("SetWatchApprovedWithFilters: %v", err)
	}
	if err := watch.Reconcile(f.svc); err != nil {
		t.Fatalf("Reconcile: %v", err)
	}

	items := f.items()
	if len(items) != 1 || items[0].Path != installer {
		t.Fatalf("expected only %s registered, got %+v", installer, items)
	}
	for _, kept := range []string{shortcut, meta, thumbs, dsStore, folder, fakeExtDir} {
		if !exists(kept) {
			t.Fatalf("protected path missing: %s", kept)
		}
	}
}

func TestWatchFilterScopeRevisionConsentSemantics(t *testing.T) {
	f := newFixture(t)
	f.svc.Owner = auto.Owner
	dl := filepath.Dir(f.file("Downloads/a.pdf"))

	p, err := f.svc.SetWatchApproved(dl, "30d", core.WatchFirstSeen)
	if err != nil {
		t.Fatal(err)
	}

	// Tightening (adding IgnoreExts) stays approved immediately.
	tight, err := f.svc.UpdateWatchFilters(p.ID, core.WatchFilters{
		IgnoreExts:   []string{".pdf", ".docx"},
		MaxSizeBytes: 500 << 20,
	})
	if err != nil || !ledger.ExplicitlyApproved(tight) || tight.Rev != p.Rev+1 {
		t.Fatalf("tightening filter did not activate in place: %+v %v", tight, err)
	}

	// Unconfirmed widening (removing .docx protection) transitions to pending approval.
	widened, err := f.svc.UpdateWatchFilters(p.ID, core.WatchFilters{
		IgnoreExts:   []string{".pdf"},
		MaxSizeBytes: 500 << 20,
	})
	if err != nil || widened.Consent != "pending" || ledger.ExplicitlyApproved(widened) {
		t.Fatalf("unconfirmed widening must require approval: %+v %v", widened, err)
	}
	st, err := f.svc.Store.Read()
	if err != nil || len(st.Proposals) != 1 || st.Proposals[0].WatchReview == nil || len(st.Proposals[0].WatchReview.IgnoreExts) != 1 {
		t.Fatalf("missing updated watch review proposal: %+v %v", st.Proposals, err)
	}

	// Approve the pending widened policy via normal proposal flow.
	results, err := (&auto.Engine{Svc: f.svc}).Approve([]string{fmt.Sprint(st.Proposals[0].ID)})
	if err != nil || results[0].Error != "" {
		t.Fatalf("approve widened: %+v %v", results, err)
	}

	// Explicitly confirmed widening stays approved immediately via reviseScope.
	confirmed, err := f.svc.UpdateWatchFiltersApproved(p.ID, core.WatchFilters{})
	if err != nil || !ledger.ExplicitlyApproved(confirmed) || confirmed.HasFilters() {
		t.Fatalf("explicitly confirmed widening failed: %+v %v", confirmed, err)
	}

	// Invalid size range is rejected cleanly.
	if _, err := f.svc.UpdateWatchFilters(p.ID, core.WatchFilters{MinSizeBytes: 500, MaxSizeBytes: 100}); err == nil {
		t.Fatal("accepted MinSizeBytes > MaxSizeBytes")
	}
}

func TestWatchFilterTightenReconcileUntracksProtectedWatchItemOnly(t *testing.T) {
	f := newFixture(t)
	f.svc.Owner = auto.Owner
	doc := f.file("Downloads/report.pdf")
	manual := f.file("Downloads/manual.pdf")
	dl := filepath.Dir(doc)

	f.add(manual, 24*time.Hour)
	p, err := f.svc.SetWatchApproved(dl, "1h", core.WatchFirstSeen)
	if err != nil {
		t.Fatal(err)
	}
	if err := watch.Reconcile(f.svc); err != nil {
		t.Fatal(err)
	}
	if len(f.items()) != 2 {
		t.Fatalf("expected manual + watch pdfs tracked, got %+v", f.items())
	}

	if _, err := f.svc.UpdateWatchFilters(p.ID, core.WatchFilters{IgnoreExts: []string{".pdf"}}); err != nil {
		t.Fatal(err)
	}
	if err := watch.Reconcile(f.svc); err != nil {
		t.Fatal(err)
	}
	items := f.items()
	if len(items) != 1 || items[0].Path != manual || items[0].Source != "cli" {
		t.Fatalf("reconcile should drop only watch-managed protected item, got %+v", items)
	}
	if !exists(doc) {
		t.Fatal("protected pdf must remain on disk")
	}
}

func TestWatchFilterMaxSizeSkipsDirectoriesOnRegisterReconcileAndSweep(t *testing.T) {
	t.Run("skip-dir-at-registration", func(t *testing.T) {
		f := newFixture(t)
		f.svc.Owner = auto.Owner
		smallFile := f.file("Downloads/small.zip")
		subFile := f.file("Downloads/big-project/payload.bin")
		subDir := filepath.Dir(subFile)
		dl := filepath.Dir(smallFile)

		if _, err := f.svc.SetWatchApprovedWithFilters(dl, "1h", core.WatchFirstSeen, core.WatchFilters{
			MaxSizeBytes: 500 << 20,
		}); err != nil {
			t.Fatal(err)
		}
		if err := watch.Reconcile(f.svc); err != nil {
			t.Fatal(err)
		}
		items := f.items()
		if len(items) != 1 || items[0].Path != smallFile {
			t.Fatalf("MaxSizeBytes must skip directory %s, got %+v", subDir, items)
		}
	})

	t.Run("tighten-max-size-untracks-and-blocks-sweep-for-dir", func(t *testing.T) {
		f := newFixture(t)
		f.svc.Owner = auto.Owner
		subDir := filepath.Dir(f.file("Downloads/archive-dir/file.bin"))
		dl := filepath.Dir(subDir)

		p, err := f.svc.SetWatchApproved(dl, "1h", core.WatchFirstSeen)
		if err != nil {
			t.Fatal(err)
		}
		if err := watch.Reconcile(f.svc); err != nil {
			t.Fatal(err)
		}
		if len(f.items()) != 1 || !f.items()[0].IsDir {
			t.Fatalf("expected directory tracked before size filter, got %+v", f.items())
		}

		// Tighten with MaxSizeBytes and sweep directly (before Reconcile): must refuse directory.
		if _, err := f.svc.UpdateWatchFilters(p.ID, core.WatchFilters{MaxSizeBytes: 500 << 20}); err != nil {
			t.Fatal(err)
		}
		out := f.sweepAt(2 * time.Hour)
		if !exists(subDir) || len(out) != 1 || out[0].Action != core.ActionRefused {
			t.Fatalf("sweep must refuse tracked directory once MaxSizeBytes is set: exists=%t out=%+v", exists(subDir), out)
		}
	})

	t.Run("tighten-max-size-reconcile-untracks-dir", func(t *testing.T) {
		f := newFixture(t)
		f.svc.Owner = auto.Owner
		subDir := filepath.Dir(f.file("Downloads/media-dir/clip.mkv"))
		dl := filepath.Dir(subDir)

		p, err := f.svc.SetWatchApproved(dl, "1h", core.WatchFirstSeen)
		if err != nil {
			t.Fatal(err)
		}
		if err := watch.Reconcile(f.svc); err != nil {
			t.Fatal(err)
		}
		if len(f.items()) != 1 {
			t.Fatalf("expected directory tracked initially, got %+v", f.items())
		}

		if _, err := f.svc.UpdateWatchFilters(p.ID, core.WatchFilters{MaxSizeBytes: 500 << 20}); err != nil {
			t.Fatal(err)
		}
		if err := watch.Reconcile(f.svc); err != nil {
			t.Fatal(err)
		}
		if len(f.items()) != 0 || !exists(subDir) {
			t.Fatalf("reconcile should untrack directory after MaxSizeBytes added: items=%+v exists=%t", f.items(), exists(subDir))
		}
	})
}
