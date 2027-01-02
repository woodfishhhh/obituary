//go:build darwin

package lifecycle_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	core "github.com/woodfishhhh/obituary/internal/core/lifecycle"
)

func TestGraveyardOwnerDarwinLegacyStDevMigrationAndRejections(t *testing.T) {
	f := newFixture(t)
	if err := os.Mkdir(f.svc.Store.Home, 0700); err != nil {
		t.Fatal(err)
	}
	id, err := f.fs.IdentifyFollowing(f.svc.Store.Home)
	if err != nil {
		t.Fatal(err)
	}
	if id.Serial>>32 == 0 {
		t.Fatalf("expected persistent UUID serial on darwin, got %+v", id)
	}
	root := filepath.Join(f.dir, "external", "8dac5ec5a23f")
	if err := os.MkdirAll(filepath.Dir(root), 0700); err != nil {
		t.Fatal(err)
	}
	legacyID := core.Identity{Volume: id.Volume, Serial: 16777234, FileID: id.FileID} // 0x01000012 from bug report
	legacyJSON, err := json.Marshal(struct {
		Version  int           `json:"version"`
		Path     string        `json:"path"`
		Identity core.Identity `json:"identity"`
	}{Version: 1, Path: f.svc.Store.Home, Identity: legacyID})
	if err != nil {
		t.Fatal(err)
	}
	marker := root + ".owner"
	if err := os.WriteFile(marker, append(legacyJSON, '\n'), 0600); err != nil {
		t.Fatal(err)
	}

	// Normal non-create call validates and upgrades the legacy v2.8.2 marker.
	if err := core.CheckGraveyardOwner(f.svc, root, false); err != nil {
		t.Fatalf("legacy drifted st_dev owner rejected: %v", err)
	}
	// Normal call upgrades the marker to the persistent UUID serial.
	var upgraded struct {
		Version  int           `json:"version"`
		Path     string        `json:"path"`
		Identity core.Identity `json:"identity"`
	}
	if err := json.Unmarshal([]byte(read(t, marker)), &upgraded); err != nil {
		t.Fatal(err)
	}
	if upgraded.Version != 1 || upgraded.Identity != id {
		t.Fatalf("legacy owner was not upgraded to persistent UUID serial: got=%+v want=%+v", upgraded, id)
	}

	// Mismatched persistent 64-bit serial (volume replacement after upgrade) MUST fail with expected/actual fields.
	badUUID := core.Identity{Volume: id.Volume, Serial: id.Serial ^ 1, FileID: id.FileID}
	badJSON, _ := json.Marshal(struct {
		Version  int           `json:"version"`
		Path     string        `json:"path"`
		Identity core.Identity `json:"identity"`
	}{Version: 1, Path: f.svc.Store.Home, Identity: badUUID})
	if err := os.WriteFile(marker, append(badJSON, '\n'), 0600); err != nil {
		t.Fatal(err)
	}
	err = core.CheckGraveyardOwner(f.svc, root, true)
	if !errors.Is(err, core.ErrUnsafe) || !strings.Contains(err.Error(), fmt.Sprint(badUUID.Serial)) || !strings.Contains(err.Error(), fmt.Sprint(id.Serial)) || !strings.Contains(err.Error(), id.FileID) {
		t.Fatalf("mismatched persistent serial accepted or lacked diagnostics: %v", err)
	}

	// Different home path with same FileID (collision) MUST fail even for legacy st_dev.
	otherHome := filepath.Join(f.dir, "other-home")
	if err := os.Mkdir(otherHome, 0700); err != nil {
		t.Fatal(err)
	}
	otherSVC := *f.svc
	otherSVC.Store.Home = otherHome
	if err := os.WriteFile(marker, append(legacyJSON, '\n'), 0600); err != nil {
		t.Fatal(err)
	}
	otherID, err := f.fs.IdentifyFollowing(otherHome)
	if err != nil {
		t.Fatal(err)
	}
	err = core.CheckGraveyardOwner(&otherSVC, root, false)
	if !errors.Is(err, core.ErrUnsafe) || !strings.Contains(err.Error(), "16777234") || !strings.Contains(err.Error(), fmt.Sprint(otherID.Serial)) || !strings.Contains(err.Error(), id.FileID) || !strings.Contains(err.Error(), otherID.FileID) {
		t.Fatalf("colliding home accepted or lacked identity diagnostics: %v", err)
	}

	// Replaced OBIT_HOME at the exact same path MUST fail even for legacy st_dev.
	if err := os.Rename(f.svc.Store.Home, f.svc.Store.Home+"-old"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(f.svc.Store.Home, 0700); err != nil {
		t.Fatal(err)
	}
	replacedID, err := f.fs.IdentifyFollowing(f.svc.Store.Home)
	if err != nil {
		t.Fatal(err)
	}
	err = core.CheckGraveyardOwner(f.svc, root, true)
	if !errors.Is(err, core.ErrUnsafe) || !strings.Contains(err.Error(), id.FileID) || !strings.Contains(err.Error(), replacedID.FileID) || !strings.Contains(err.Error(), "16777234") {
		t.Fatalf("replaced home accepted or lacked identity diagnostics: %v", err)
	}
}

func TestDarwinLegacyStDevRecordsSweepResurrectAndPurge(t *testing.T) {
	const oldDev = uint64(0x01000011)

	t.Run("sweep-upgrades-item", func(t *testing.T) {
		f := newFixture(t)
		p := f.file("sweep.txt")
		f.add(p, time.Hour)
		if err := f.svc.Store.UpdateHot(func(st *core.State) error {
			st.Items[0].Identity.Serial = oldDev
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		f.sweepAt(time.Hour)
		burials := f.burials()
		if len(burials) != 1 || burials[0].Identity.Serial>>32 == 0 {
			t.Fatalf("legacy item did not sweep and upgrade identity: %+v", burials)
		}
	})

	t.Run("resurrect-legacy-burial", func(t *testing.T) {
		f := newFixture(t)
		b := buryOne(t, f, "restore.txt")
		if err := f.svc.Store.UpdateGraveyard(func(st *core.State) error {
			st.Burials[0].Identity.Serial = oldDev
			st.Burials[0].GraveID.Serial = oldDev
			for i := range st.Burials[0].Parents {
				st.Burials[0].Parents[i].Identity.Serial = oldDev
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		rows, err := f.svc.Resurrect([]string{fmt.Sprint(b.ID)})
		if err != nil || core.GraveFailed(rows) || read(t, b.Path) != "restore.txt" {
			t.Fatalf("legacy burial did not resurrect: %+v %v", rows, err)
		}
	})

	t.Run("purge-legacy-burial-and-diagnostics", func(t *testing.T) {
		f := newFixture(t)
		b := buryOne(t, f, "purge.txt")
		if err := f.svc.Store.UpdateGraveyard(func(st *core.State) error {
			st.Burials[0].Identity.Serial = oldDev
			st.Burials[0].GraveID.Serial = oldDev
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		rows, err := f.svc.Purge(true, false)
		if err != nil || core.GraveFailed(rows) || len(f.burials()) != 0 || exists(b.Grave) {
			t.Fatalf("legacy burial did not purge: %+v %v", rows, err)
		}

		// A real replacement (different FileID) must still be refused with both identities printed.
		b2 := buryOne(t, f, "replaced.txt")
		replacement := f.file("stranger.txt")
		if err := os.Remove(b2.Grave); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(replacement, b2.Grave); err != nil {
			t.Fatal(err)
		}
		newID, err := f.fs.Identify(b2.Grave)
		if err != nil {
			t.Fatal(err)
		}
		rows, err = f.svc.Purge(true, false)
		if err != nil || len(rows) != 1 || !strings.Contains(rows[0].Error, b2.Identity.FileID) || !strings.Contains(rows[0].Error, newID.FileID) || !exists(b2.Grave) {
			t.Fatalf("replaced grave accepted or lacked diagnostics: %+v %v", rows, err)
		}
	})
}
