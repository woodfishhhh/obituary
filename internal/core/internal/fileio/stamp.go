package fileio

// FileStamp identifies one observed version of a file by its filesystem object
// identity, size, modification timestamp and metadata-change timestamp.
// Valid is true only when a non-zero file identity was obtained.
type FileStamp struct {
	Valid      bool
	Size       int64
	ModTick    int64
	ChangeTick int64
	Volume     uint64
	ID         [16]byte
}

func StatStamp(path string) (FileStamp, error) { return statStamp(path) }

func ReadSharedWithStamp(path string) ([]byte, FileStamp, error) {
	return readSharedWithStamp(path)
}
