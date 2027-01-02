//go:build darwin

package pathutil

import (
	"os"
	"testing"
)

func TestVolumeSerialUsesPersistentUUID(t *testing.T) {
	dir := t.TempDir()
	sPath, ok, err := VolumeSerial(dir)
	if err != nil || !ok || sPath>>32 == 0 {
		t.Fatalf("VolumeSerial(%q) = (%#x, %v, %v), want persistent upper-32-bit serial", dir, sPath, ok, err)
	}
	f, err := os.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sFD, ok, err := VolumeSerialFD(int(f.Fd()))
	if err != nil || !ok || sFD != sPath {
		t.Fatalf("VolumeSerialFD = (%#x, %v, %v), want %#x", sFD, ok, err, sPath)
	}
	sAt, ok, err := VolumeSerialAt(int(f.Fd()), ".")
	if err != nil || !ok || sAt != sPath {
		t.Fatalf("VolumeSerialAt = (%#x, %v, %v), want %#x", sAt, ok, err, sPath)
	}
	// Firmlinked root "/" shares st_dev with /System/Volumes/Data and must map
	// to the persistent Data volume UUID rather than the OS snapshot UUID.
	sRoot, ok, err := VolumeSerial("/")
	if err != nil || !ok || sRoot != sPath {
		t.Fatalf("VolumeSerial(\"/\") = (%#x, %v, %v), want Data volume %#x", sRoot, ok, err, sPath)
	}
	if _, ok, err := VolumeSerial("/dev"); err != nil || ok {
		t.Fatalf("VolumeSerial(\"/dev\") = (%v, %v), want (false, nil)", ok, err)
	}
}
