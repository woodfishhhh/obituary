package winfs

import (
	"github.com/woodfishhhh/obituary/internal/pathutil"
	"golang.org/x/sys/unix"
)

func checkManagedPath(string) error { return nil }

func readPOSIXStat(fd int, name string) (posixStat, error) {
	var st unix.Stat_t
	var err error
	if name == "" {
		err = unix.Fstat(fd, &st)
	} else {
		err = unix.Fstatat(fd, name, &st, unix.AT_SYMLINK_NOFOLLOW)
	}
	if err != nil {
		return posixStat{}, err
	}
	volSerial := uint64(st.Dev)
	if uuidSerial, ok, vErr := pathutil.VolumeSerialAt(fd, name); vErr != nil {
		return posixStat{}, vErr
	} else if ok {
		volSerial = uuidSerial
	}
	return posixStat{Dev: uint64(st.Dev), VolSerial: volSerial, Ino: st.Ino, Mode: uint32(st.Mode), Uid: st.Uid, Nlink: uint64(st.Nlink), Size: st.Size, Mtim: st.Mtim, Incarnation: birthNanos(st.Btim.Sec, st.Btim.Nsec)}, nil
}

const hintMetadataOnly = unix.O_EVTONLY

func openHintDirectory(fd int, name string, access int) (int, error) {
	return unix.Openat(fd, name, access|unix.O_CLOEXEC|unix.O_DIRECTORY|unix.O_NOFOLLOW, 0)
}
