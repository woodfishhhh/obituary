package doctor

import "github.com/woodfishhhh/obituary/internal/testenv"

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/woodfishhhh/obituary/internal/cli/clitest"
	corefs "github.com/woodfishhhh/obituary/internal/core/fs"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"github.com/woodfishhhh/obituary/internal/winfs"
)

func TestDoctorWatches(t *testing.T) {
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name, consent, status string
		pathErr               error
	}{
		{"approved", ledger.ConsentApproved, "PASS", nil},
		{"pending", "pending", "WARN", nil},
		{"missing", ledger.ConsentApproved, "WARN", corefs.ErrNotFound},
		{"changed", ledger.ConsentApproved, "WARN", corefs.ErrUnsafe},
		{"unreadable", ledger.ConsentApproved, "WARN", os.ErrPermission},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state := ledger.State{Watches: []ledger.WatchPolicy{{ID: 1, Path: testenv.NativeFixture(`C:\downloads`), Consent: tc.consent,
				Exclusions: []ledger.WatchExclusion{{ID: 2}}}}, WatchExemptions: []ledger.WatchExemption{{WatchID: 1}}}
			calls := 0
			folder := t.TempDir()
			got := english.diagnoseWatches(state, nil, now, func(policy ledger.WatchPolicy) (string, error) {
				calls++
				return folder, tc.pathErr
			})
			if !strings.Contains(got.Detail, "1 folder policy,") || !strings.Contains(got.Detail, "1 exemption,") || !strings.Contains(got.Detail, "obit watch --list shows exemptions") {
				t.Fatal(got.Detail)
			}
			w := got.Watch
			if got.Status != tc.status || calls != 1 || w.Policies != 1 || w.Exclusions != 1 || w.Exemptions != 1 || w.Unstable != 0 {
				t.Fatalf("folder policy diagnosis: %+v %+v", got, w)
			}
			if (w.Pending == 1) != (tc.consent == "pending") || (w.Unavailable == 1) != (tc.pathErr != nil) {
				t.Fatalf("policy counts: %+v", w)
			}
			if tc.pathErr != nil && (!strings.Contains(got.Detail, tc.pathErr.Error()) || w.FirstUnavailable != testenv.NativeFixture(`C:\downloads`)) {
				t.Fatalf("missing folder failure reason: %+v", got)
			}
		})
	}
	got := english.diagnoseWatches(ledger.State{}, errors.New("bad store"), now, nil)
	if got.Status != "FAIL" || !strings.Contains(got.Detail, "bad store") {
		t.Fatal(got)
	}
}

func TestDoctorWatchesRecursiveCap(t *testing.T) {
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name       string
		items      []ledger.Item
		wantStatus string
		wantAtCap  int
	}{
		{name: "under cap", items: []ledger.Item{{Source: "watch", WatchID: 1}}, wantStatus: "PASS"},
		{name: "at cap", items: []ledger.Item{{Source: "watch", WatchID: 1}, {Source: "watch", WatchID: 1}}, wantStatus: "WARN", wantAtCap: 1},
		{
			name: "other sources and policies do not count",
			items: []ledger.Item{
				{Source: "watch", WatchID: 1},
				{Source: "watch", WatchID: 2},
				{Source: "watch"},
				{Source: "cli", WatchID: 1},
			},
			wantStatus: "PASS",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state := ledger.State{
				Watches: []ledger.WatchPolicy{{ID: 1, Path: t.TempDir(), Consent: ledger.ConsentApproved, Scope: ledger.WatchScopeRecursive, MaxItems: 2}},
				Items:   tc.items,
			}
			got := english.diagnoseWatches(state, nil, now, func(policy ledger.WatchPolicy) (string, error) {
				return policy.Path, nil
			})
			if got.Status != tc.wantStatus || got.Watch.Recursive != 1 || got.Watch.AtCap != tc.wantAtCap {
				t.Fatalf("recursive watch diagnosis: %+v %+v", got, got.Watch)
			}
			if !strings.Contains(got.Detail, "1 recursive (file-manager labels off)") {
				t.Fatalf("missing recursive label status: %+v", got)
			}
			if tc.wantAtCap == 1 {
				if !strings.Contains(got.Detail, "active item cap") || !strings.Contains(got.Detail, "--ignore-dir/--only-ext") {
					t.Fatalf("missing cap guidance: %+v", got)
				}
			} else if strings.Contains(got.Detail, "active item cap") {
				t.Fatalf("unexpected cap warning: %+v", got)
			}
		})
	}
}

func TestDoctorWatchStability(t *testing.T) {
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name     string
		age      time.Duration
		stable   time.Time
		lastErr  string
		source   string
		unstable bool
	}{
		{"old active", 25 * time.Hour, now, "", "watch", true},
		{"boundary age", 24 * time.Hour, now, "", "watch", false},
		{"new active", time.Hour, now, "", "watch", false},
		{"old stable", 48 * time.Hour, now.Add(-24 * time.Hour), "", "watch", false},
		{"stable window elapsed", 25 * time.Hour, now.Add(-ledger.WatchStableWindow), "", "watch", false},
		{"clock in future", 25 * time.Hour, now.Add(time.Hour), "", "watch", false},
		{"legacy unknown", 25 * time.Hour, time.Time{}, "", "watch", false},
		{"unfinished download", 25 * time.Hour, time.Time{}, "download temporary name is still present: part", "watch", true},
		{"saved active retry", 25 * time.Hour, now.Add(-time.Hour), "folder child is still active or its modified deadline was extended", "watch", true},
		{"unrelated retry", 25 * time.Hour, now.Add(-time.Hour), "access denied", "watch", false},
		{"manual item", 25 * time.Hour, now, "", "cli", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			it := ledger.Item{ID: 1, Path: testenv.NativeFixture(`C:\downloads\file.zip`), CreatedAt: now.Add(-tc.age), Source: tc.source,
				LastError: tc.lastErr, Watch: &ledger.WatchTiming{StableSince: tc.stable}}
			got := english.diagnoseWatches(ledger.State{Items: []ledger.Item{it}}, nil, now, nil)
			if (got.Status == "WARN") != tc.unstable || (got.Watch.Unstable == 1) != tc.unstable {
				t.Fatalf("stability diagnosis: %+v %+v", got, got.Watch)
			}
			if tc.unstable && (got.Watch.FirstUnstable != it.Path || !strings.Contains(got.Detail, "unfinished downloads")) {
				t.Fatalf("missing download advice: %+v", got)
			}
		})
	}
}

func TestDoctorWatchIdentityReadOnly(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "watched")
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	fs := winfs.FS{}
	id, err := fs.Identify(path)
	if err != nil {
		t.Fatal(err)
	}
	state := ledger.State{Watches: []ledger.WatchPolicy{{ID: 1, Path: path, Identity: id, Consent: ledger.ConsentApproved}}}
	svc := &lifecycle.Service{FS: fs}
	for _, status := range []string{"PASS", "WARN"} {
		before := clitest.TreeSnapshot(t, root)
		got := english.diagnoseWatches(state, nil, time.Now(), svc.WatchPath)
		if got.Status != status || !reflect.DeepEqual(before, clitest.TreeSnapshot(t, root)) {
			t.Fatalf("identity check changed files or missed replacement: %+v", got)
		}
		if status == "PASS" {
			if err := os.Rename(path, path+"-old"); err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(path, 0o700); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestDoctorExplainsDownloadSkips(t *testing.T) {
	path := t.TempDir()
	clitest.WriteFixture(t, filepath.Join(path, "archive.tmp"), "ordinary archive")
	id, err := (winfs.FS{}).Identify(path)
	if err != nil {
		t.Fatal(err)
	}
	st := ledger.State{Watches: []ledger.WatchPolicy{{ID: 1, Path: path, Identity: id, Consent: ledger.ConsentApproved}}}
	svc := &lifecycle.Service{FS: winfs.FS{}}
	got := english.diagnoseWatches(st, nil, time.Now(), svc.WatchPath)
	if !strings.Contains(got.Detail, "archive.tmp") || !strings.Contains(got.Detail, "obit add") || !strings.Contains(got.Detail, "download") {
		t.Fatalf("doctor omitted download skip explanation: %+v", got)
	}
}

func TestDoctorReportsRecursiveCleanEmptyDirs(t *testing.T) {
	path := t.TempDir()
	id, err := (winfs.FS{}).Identify(path)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	st := ledger.State{
		Watches: []ledger.WatchPolicy{{
			ID: 1, Path: path, Identity: id, Consent: ledger.ConsentApproved,
			Scope: ledger.WatchScopeRecursive, CleanEmptyDirs: true,
		}},
		Items: []ledger.Item{{
			ID: 2, Path: filepath.Join(path, "empty"), IsDir: true, Source: ledger.SourceWatch, WatchID: 1,
			Watch: &ledger.WatchTiming{EmptyDir: true, EmptySince: now},
		}},
	}
	svc := &lifecycle.Service{FS: winfs.FS{}}
	got := english.diagnoseWatches(st, nil, now, svc.WatchPath)
	if got.Watch == nil || got.Watch.CleanEmptyDirs != 1 || got.Watch.EmptyDirItems != 1 {
		t.Fatalf("expected doctor CleanEmptyDirs=1 EmptyDirItems=1, got %+v", got.Watch)
	}
	if !strings.Contains(got.Detail, "empty-dir cleanup (1 empty dirs tracked)") {
		t.Fatalf("doctor detail missing clean-empty-dirs summary: %q", got.Detail)
	}
}
