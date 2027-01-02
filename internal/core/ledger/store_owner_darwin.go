//go:build darwin

package ledger

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"syscall"

	corefs "github.com/woodfishhhh/obituary/internal/core/fs"
	"github.com/woodfishhhh/obituary/internal/pathutil"
)

func dataDirectoryID(root *os.Root) (string, error) {
	f, err := root.Open(".")
	if err != nil {
		return "", err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", err
	}
	st := info.Sys().(*syscall.Stat_t)
	serial := uint64(st.Dev)
	if uuidSerial, ok, err := pathutil.VolumeSerialFD(int(f.Fd())); err != nil {
		return "", err
	} else if ok {
		serial = uuidSerial
	}
	return fmt.Sprintf("%x:%x", serial, st.Ino), nil
}

// Accept pre-UUID st_dev:ino markers when the inode matches and the current
// identity carries a persistent volume UUID serial (upper 32 bits non-zero).
func matchingDataDirectory(recorded, current string) bool {
	if recorded == current {
		return true
	}
	recDev, recIno, ok := parseHexPair(recorded)
	if !ok || !corefs.LegacyDarwinSerial(recDev) {
		return false
	}
	curSerial, curIno, ok := parseHexPair(current)
	return ok && curSerial>>32 != 0 && recIno == curIno
}

func parseHexPair(s string) (uint64, uint64, bool) {
	left, right, ok := strings.Cut(s, ":")
	if !ok || left == "" || right == "" || strings.Contains(right, ":") {
		return 0, 0, false
	}
	a, err := strconv.ParseUint(left, 16, 64)
	if err != nil {
		return 0, 0, false
	}
	b, err := strconv.ParseUint(right, 16, 64)
	if err != nil {
		return 0, 0, false
	}
	// Require canonical lowercase %x:%x encoding with no leading zeros/signs.
	if fmt.Sprintf("%x:%x", a, b) != s {
		return 0, 0, false
	}
	return a, b, true
}
