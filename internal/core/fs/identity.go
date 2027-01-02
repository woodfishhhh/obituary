package fs

import (
	"fmt"
	"runtime"
	"strings"
)

// RequirePersistent rejects POSIX records that contain only device and inode.
// Those values can be reused after deletion, even at the same pathname.
func (id Identity) RequirePersistent() error {
	if (runtime.GOOS == "linux" || runtime.GOOS == "darwin") && strings.HasPrefix(id.FileID, "0000000000000000") {
		return fmt.Errorf("POSIX identity lacks a persistent creation time/generation; cannot distinguish a deleted and recreated object or assign a safe lifespan; inspect the path and run obit mark <path> <lifespan> again; if the filesystem cannot supply it, use obit bury for an immediate move (later automatic recovery and purge are unavailable): %w", ErrUnsupported)
	}
	return nil
}

// Identity pins a tracked item to one file system object, so a renamed or
// moved item can be found again and a replaced path is never deleted by mistake.
type Identity struct {
	Volume string `json:"volume"` // volume root such as `C:\`
	Serial uint64 `json:"serial"` // volume serial number
	FileID string `json:"fileId"` // 128-bit file ID, hex
}

// LegacyDarwinSerial reports whether s falls in Darwin's positive 32-bit dev_t
// range assigned dynamically on mount before persistent volume UUID serials.
func LegacyDarwinSerial(s uint64) bool {
	return runtime.GOOS == "darwin" && s >= 0x01000000 && s <= 0x7fffffff
}

// SameVolume reports whether a recorded volume serial matches current, accepting
// pre-UUID Darwin st_dev values only when current holds a persistent volume UUID
// hash (upper 32 bits non-zero).
func SameVolume(recorded, current uint64) bool {
	if recorded == current {
		return true
	}
	return LegacyDarwinSerial(recorded) && current>>32 != 0
}

// SameVolume reports whether id's volume matches current, accepting pre-UUID
// Darwin st_dev serials only when the volume root also matches.
func (id Identity) SameVolume(current Identity) bool {
	if id.Serial == current.Serial {
		return true
	}
	return LegacyDarwinSerial(id.Serial) && current.Serial>>32 != 0 && id.Volume == current.Volume
}

// Matches reports whether a recorded identity still identifies the live object
// current. Pre-UUID Darwin st_dev serials match only when the volume root and
// persistent 128-bit birth+inode FileID match identically.
func (id Identity) Matches(current Identity) bool {
	if id == current {
		return true
	}
	if !id.SameVolume(current) {
		return false
	}
	return id.FileID == current.FileID && current.RequirePersistent() == nil
}

// Normalized makes volume spelling independent of the caller's path casing.
func (id Identity) Normalized() Identity {
	if runtime.GOOS != "windows" {
		return id
	}
	if strings.HasPrefix(strings.ToLower(id.Volume), `\\?\unc\`) {
		id.Volume = `\\` + id.Volume[8:]
	} else if strings.HasPrefix(id.Volume, `\\?\`) && len(id.Volume) >= 6 && id.Volume[5] == ':' {
		id.Volume = id.Volume[4:]
	}
	if len(id.Volume) >= 2 && id.Volume[1] == ':' {
		id.Volume = strings.ToUpper(id.Volume[:1]) + id.Volume[1:]
	} else {
		id.Volume = strings.ToLower(id.Volume)
	}
	return id
}
