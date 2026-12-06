package ledger

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/woodfishhhh/obituary/internal/pathutil"
)

// Keys only select a full snapshot check; a hash collision adds a check. They
// never select a grave or authorize a move, purge, or recovery operation.
// This index commits with its snapshot reference, unlike the advisory notice file.
type graveyardIndex struct {
	Keys          []uint64 `json:"keys,omitempty"`
	Volumes       []string `json:"volumes,omitempty"`
	MaxID         int64    `json:"maxId"`
	ReservedAudit int      `json:"reservedAudit"`
}

func hashKeyBytes(data []byte) uint64 {
	digest := sha256.Sum256(data)
	return binary.LittleEndian.Uint64(digest[:8])
}

func graveyardKey(kind, value string) uint64 {
	var stack [256]byte
	if len(kind)+1+len(value) <= len(stack) {
		n := copy(stack[:], kind)
		stack[n] = ':'
		n += 1 + copy(stack[n+1:], value)
		return hashKeyBytes(stack[:n])
	}
	h := sha256.New()
	_, _ = h.Write([]byte(kind))
	_, _ = h.Write([]byte{':'})
	_, _ = h.Write([]byte(value))
	var sum [sha256.Size]byte
	h.Sum(sum[:0])
	return binary.LittleEndian.Uint64(sum[:8])
}

func graveyardIDKey(id int64) uint64 {
	var buf [32]byte
	b := append(buf[:0], "id:"...)
	b = strconv.AppendInt(b, id, 10)
	return hashKeyBytes(b)
}

func graveyardPathKey(path string) uint64 {
	cleaned := filepath.Clean(path)
	if isASCII(cleaned) {
		var stack [512]byte
		if 5+len(cleaned) <= len(stack) {
			b := append(stack[:0], "path:"...)
			for i := range len(cleaned) {
				c := cleaned[i]
				if c >= 'a' && c <= 'z' {
					c -= 'a' - 'A'
				}
				b = append(b, c)
			}
			return hashKeyBytes(b)
		}
	}
	// samePath uses Unicode simple folding for conservative protection. Use
	// the least rune in each fold cycle so every equivalent spelling hits.
	folded := strings.Map(func(r rune) rune {
		lowest := r
		for next := unicode.SimpleFold(r); next != r; next = unicode.SimpleFold(next) {
			lowest = min(lowest, next)
		}
		return lowest
	}, cleaned)
	return graveyardKey("path", folded)
}

func isASCII(s string) bool {
	for i := range len(s) {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}

func appendJSONSafeASCII(dst []byte, s string) ([]byte, bool) {
	dst = append(dst, '"')
	for i := range len(s) {
		c := s[i]
		if c < 0x20 || c >= 0x80 || c == '"' || c == '<' || c == '>' || c == '&' {
			return nil, false
		}
		if c == '\\' {
			dst = append(dst, '\\', '\\')
		} else {
			dst = append(dst, c)
		}
	}
	return append(dst, '"'), true
}

func graveyardIdentityKey(id Identity) uint64 {
	id = id.Normalized()
	var stack [256]byte
	b := append(stack[:0], `identity:{"volume":`...)
	var ok bool
	if b, ok = appendJSONSafeASCII(b, id.Volume); ok {
		b = append(b, `,"serial":`...)
		b = strconv.AppendUint(b, id.Serial, 10)
		b = append(b, `,"fileId":`...)
		if b, ok = appendJSONSafeASCII(b, id.FileID); ok {
			b = append(b, '}')
			return hashKeyBytes(b)
		}
	}
	data, _ := json.Marshal(id)
	return graveyardKey("identity", string(data))
}

func (idx *graveyardIndex) addID(id int64) {
	idx.MaxID = max(idx.MaxID, id)
	idx.Keys = append(idx.Keys, graveyardIDKey(id))
}

func (idx *graveyardIndex) add(b Burial) {
	idx.addID(b.ID)
	idx.Keys = append(idx.Keys, graveyardPathKey(b.Path))
	if b.Identity != nil {
		idx.Keys = append(idx.Keys, graveyardIdentityKey(*b.Identity))
	}
	if b.IsFile() {
		idx.Volumes = append(idx.Volumes, pathutil.VolumeRoot(b.Path))
	}
	for _, id := range b.Contains {
		idx.addID(id)
	}
}

func buildGraveyardIndex(st State) *graveyardIndex {
	idx := &graveyardIndex{}
	if capKeys := (len(st.Burials) + len(st.RestoreCleanups)) * 3; capKeys > 0 {
		idx.Keys = make([]uint64, 0, capKeys)
	}

	for _, b := range st.Burials {
		idx.add(b)
		if b.PurgeIntent != nil && FindContainerIntent(&st, b.ID) == nil && FindExternalIntent(&st, b.ID) == nil {
			idx.ReservedAudit++
		}
	}
	for _, c := range st.RestoreCleanups {
		idx.add(c.Burial)
	}
	idx.compact()
	return idx
}

func (idx *graveyardIndex) compact() {
	slices.Sort(idx.Keys)
	idx.Keys = slices.Compact(idx.Keys)
	slices.Sort(idx.Volumes)
	idx.Volumes = slices.Compact(idx.Volumes)
}

func GraveyardMayMatch(st *State, path string, identity *Identity) bool {
	if st.graveyardLoaded || st.GraveyardIndex == nil {
		return true
	}
	if _, hit := slices.BinarySearch(st.GraveyardIndex.Keys, graveyardPathKey(path)); hit {
		return true
	}
	if identity != nil {
		_, hit := slices.BinarySearch(st.GraveyardIndex.Keys, graveyardIdentityKey(*identity))
		return hit
	}
	return false
}

// Only called under the same store.lock that loaded the hot reference. It
// takes no graveyard lock, preserving the graveyard -> store lock order.
func (s Store) loadGraveyardForReference(st *State, ref string) error {
	if st.graveyardLoaded || st.GraveyardIndex == nil {
		return s.loadGraveyard(st)
	}
	if id, numeric, err := BurialReferenceID(ref); numeric {
		if err != nil {
			return err
		}
		if _, hit := slices.BinarySearch(st.GraveyardIndex.Keys, graveyardIDKey(id)); !hit {
			return nil
		}
	} else if !GraveyardMayMatch(st, ref, nil) {
		return nil
	}
	return s.loadGraveyard(st)
}
