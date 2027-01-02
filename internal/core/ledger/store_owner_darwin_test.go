//go:build darwin

package ledger

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
)

func TestStoreDataOwnershipDarwinLegacyAndMismatch(t *testing.T) {
	home := t.TempDir()
	store := Store{Home: home}
	if err := store.Update(func(*State) error { return nil }); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(home, DataOwnerFile))
	if err != nil {
		t.Fatal(err)
	}
	var owner dataOwner
	if err := json.Unmarshal(raw, &owner); err != nil {
		t.Fatal(err)
	}
	serialHex, inoHex, ok := strings.Cut(owner.Directory, ":")
	if !ok {
		t.Fatalf("unexpected directory encoding: %q", owner.Directory)
	}
	serial, err := strconv.ParseUint(serialHex, 16, 64)
	if err != nil || serial>>32 == 0 {
		t.Fatalf("new .obituary-data did not use persistent UUID serial: %q", owner.Directory)
	}
	info, err := os.Stat(home)
	if err != nil {
		t.Fatal(err)
	}
	st := info.Sys().(*syscall.Stat_t)
	if inoHex != fmt.Sprintf("%x", st.Ino) {
		t.Fatalf("inode mismatch: got %q want %x", inoHex, st.Ino)
	}
	writeOwner := func(dir, dataID string) {
		b, err := json.Marshal(dataOwner{Owner: "obituary-data-v1", DataID: dataID, Directory: dir})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(home, DataOwnerFile), append(b, '\n'), 0600); err != nil {
			t.Fatal(err)
		}
	}
	root, err := os.OpenRoot(home)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()

	// Legacy v2.8.2 st_dev:ino marker survives st_dev drift across reboot.
	writeOwner(fmt.Sprintf("%x:%s", uint64(0x01000011), inoHex), owner.DataID)
	if err := VerifyDataOwner(root); err != nil {
		t.Fatalf("legacy drifted st_dev marker rejected: %v", err)
	}

	// Wrong inode (copied directory) must be refused with diagnostic details.
	badDir := fmt.Sprintf("%x:%x", uint64(0x01000011), st.Ino+1)
	writeOwner(badDir, owner.DataID)
	if err := VerifyDataOwner(root); err == nil || !strings.Contains(err.Error(), badDir) || !strings.Contains(err.Error(), owner.Directory) {
		t.Fatalf("wrong inode accepted or lacked diagnostics: %v", err)
	}

	// Wrong persistent 64-bit volume serial must be refused with diagnostic details.
	badSerial := fmt.Sprintf("%x:%s", serial^1, inoHex)
	writeOwner(badSerial, owner.DataID)
	if err := VerifyDataOwner(root); err == nil || !strings.Contains(err.Error(), badSerial) || !strings.Contains(err.Error(), owner.Directory) {
		t.Fatalf("wrong persistent serial accepted or lacked diagnostics: %v", err)
	}

	// Wrong dataId must be refused with diagnostic details.
	writeOwner(owner.Directory, "foreign-data-id")
	if err := VerifyDataOwner(root); err == nil || !strings.Contains(err.Error(), "foreign-data-id") || !strings.Contains(err.Error(), owner.DataID) {
		t.Fatalf("wrong dataId accepted or lacked diagnostics: %v", err)
	}
}
