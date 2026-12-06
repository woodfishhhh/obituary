package ledger

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

// The disposable path index is only a negative filter for hook notices. A hit
// always requires a fresh shared-lock ledger read; stale entries confer no
// authority. It deliberately uses exact names, avoiding case-sensitive aliases.
type graveNoticePath struct {
	ID        int64  `json:"id,omitempty"`
	Path      string `json:"path"`
	Directory bool   `json:"directory,omitempty"`
}

type graveNoticeIndex struct {
	Generation string            `json:"generation"`
	Paths      []graveNoticePath `json:"paths"`
}

type cachedNoticeIndex struct {
	stamp FileStamp
	exact map[string][]int64
	dirs  []graveNoticePath
}

var noticeCache = struct {
	sync.RWMutex
	epoch  uint64
	byFile map[string]cachedNoticeIndex
}{byFile: make(map[string]cachedNoticeIndex)}

func invalidateNoticeCache(name string) {
	noticeCache.Lock()
	noticeCache.epoch++
	delete(noticeCache.byFile, name)
	noticeCache.Unlock()
}

func loadNoticeCache(name string) (cachedNoticeIndex, bool) {
	stamp, err := statStamp(name)
	if err != nil {
		invalidateNoticeCache(name)
		return cachedNoticeIndex{}, false
	}
	noticeCache.RLock()
	gen := noticeCache.epoch
	entry, ok := noticeCache.byFile[name]
	noticeCache.RUnlock()
	if ok && stamp.Valid && entry.stamp == stamp {
		return entry, true
	}
	data, readStamp, err := readSharedWithStamp(name)
	if err != nil {
		return cachedNoticeIndex{}, false
	}
	var idx graveNoticeIndex
	if json.Unmarshal(data, &idx) != nil {
		return cachedNoticeIndex{}, false
	}
	built := buildNoticeIndex(readStamp, idx.Paths)
	storeNoticeCache(name, gen, built)
	return built, true
}

func buildNoticeIndex(stamp FileStamp, paths []graveNoticePath) cachedNoticeIndex {
	built := cachedNoticeIndex{
		stamp: stamp,
		exact: make(map[string][]int64, len(paths)),
	}
	for _, p := range paths {
		cleaned := filepath.Clean(p.Path)
		built.exact[cleaned] = append(built.exact[cleaned], p.ID)
		if p.Directory {
			built.dirs = append(built.dirs, graveNoticePath{ID: p.ID, Path: cleaned, Directory: true})
		}
	}
	return built
}

func storeNoticeCache(name string, gen uint64, built cachedNoticeIndex) {
	if !built.stamp.Valid {
		return
	}
	// Re-verify the path still resolves to the exact handle we read so a
	// concurrent replacement cannot be overwritten with stale bytes.
	cur, err := statStamp(name)
	if err != nil || cur != built.stamp {
		return
	}
	noticeCache.Lock()
	if noticeCache.epoch == gen {
		if len(noticeCache.byFile) >= 32 {
			clear(noticeCache.byFile)
		}
		noticeCache.epoch++
		noticeCache.byFile[name] = built
	}
	noticeCache.Unlock()
}

func (c cachedNoticeIndex) matchesUnseen(path string, seen []int64) bool {
	cleaned := filepath.Clean(path)
	for _, id := range c.exact[cleaned] {
		if id == 0 || !slices.Contains(seen, id) {
			return true
		}
	}
	for _, d := range c.dirs {
		if hasPathPrefix(cleaned, d.Path) && (d.ID == 0 || !slices.Contains(seen, d.ID)) {
			return true
		}
	}
	return false
}

func hasPathPrefix(cleaned, dir string) bool {
	if len(cleaned) <= len(dir) || !strings.HasPrefix(cleaned, dir) {
		return false
	}
	if len(dir) > 0 && dir[len(dir)-1] == filepath.Separator {
		return true
	}
	return cleaned[len(dir)] == filepath.Separator
}

func (s Store) writeGraveNoticeIndex(st State) {
	name := filepath.Join(s.Home, "grave-notice-paths.json")
	if len(st.Burials) == 0 {
		if _, err := os.Stat(name); os.IsNotExist(err) {
			return
		}
	}
	unlock, ok, err := TryLockExclusive(filepath.Join(s.Home, "grave-notice-paths.lock"))
	if err != nil || !ok {
		return
	}
	defer unlock()
	paths := make([]graveNoticePath, 0, len(st.Burials))
	for _, b := range st.Burials {
		paths = append(paths, graveNoticePath{ID: b.ID, Path: filepath.Clean(b.Path), Directory: b.IsDir})
	}
	index := graveNoticeIndex{Paths: paths}
	if st.Graveyard != nil {
		index.Generation = st.Graveyard.Generation
	}
	data, err := json.Marshal(index)
	if err != nil {
		return
	}
	if old, err := readShared(name); err == nil && string(old) == string(data) {
		return
	}
	root, err := os.OpenRoot(s.Home)
	if err != nil {
		return
	}
	defer root.Close()
	if err := root.WriteFile("grave-notice-paths.json.tmp", data, 0600); err == nil {
		_ = root.Rename("grave-notice-paths.json.tmp", "grave-notice-paths.json")
		invalidateNoticeCache(name)
	}
}

// MightHaveBurial avoids reading the ledger for unrelated absent paths. Legacy
// homes acquire this cache on their next ordinary ledger write or session start.
func (s Store) MightHaveBurial(path string) bool {
	entry, ok := loadNoticeCache(filepath.Join(s.Home, "grave-notice-paths.json"))
	return ok && entry.matchesUnseen(path, nil)
}

// FilterMightHaveBurial retains paths that might match an unseen burial in the
// advisory notice index, reading the index file at most once per call.
func (s Store) FilterMightHaveBurial(paths []string, seen []int64) []string {
	if len(paths) == 0 {
		return nil
	}
	entry, ok := loadNoticeCache(filepath.Join(s.Home, "grave-notice-paths.json"))
	if !ok {
		return nil
	}
	return slices.DeleteFunc(paths, func(p string) bool { return !entry.matchesUnseen(p, seen) })
}

// BurialPathMatches is a conservative lexical match, including a separator at
// directory boundaries. Exact case avoids treating a missing case-sensitive
// neighbour as the buried object. Callers normalize paths before matching.
func BurialPathMatches(buried string, directory bool, path string) bool {
	buried, path = filepath.Clean(buried), filepath.Clean(path)
	return buried == path || directory && hasPathPrefix(path, buried)
}

// RefreshGraveNoticeIndex initializes the advisory cache from a locked snapshot.
// It does not change the ledger or upgrade its version.
func (s Store) RefreshGraveNoticeIndex() {
	_ = s.withLock("store.lock", false, func() error {
		st, _, err := s.loadHot()
		if err != nil {
			return err
		}
		var index graveNoticeIndex
		data, readErr := readShared(filepath.Join(s.Home, "grave-notice-paths.json"))
		if readErr == nil && json.Unmarshal(data, &index) == nil && st.Graveyard != nil && index.Generation == st.Graveyard.Generation {
			return nil
		}
		err = s.loadGraveyard(&st)
		if err == nil {
			s.writeGraveNoticeIndex(st)
		}
		return err
	})
}
