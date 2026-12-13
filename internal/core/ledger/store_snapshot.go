package ledger

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"os"
	"path/filepath"
	"reflect"
	"time"
)

// GraveyardReference binds one immutable snapshot to the hot ledger commit.
type GraveyardReference struct {
	Generation string `json:"generation"`
	File       string `json:"file"`
	Hash       string `json:"hash"`
}

type graveyardSnapshot struct {
	Owner           string             `json:"owner"`
	Version         int                `json:"version"`
	DataID          string             `json:"dataId"`
	Generation      string             `json:"generation"`
	Burials         []ledgerBurial     `json:"burials,omitempty"`
	RestoreCleanups []ledgerCleanup    `json:"restoreCleanups,omitempty"`
	ParentChains    [][]BurialParent   `json:"parentChains,omitempty"`
	Operations      []*BurialOperation `json:"operations,omitempty"`
	Volumes         []*ledgerVolume    `json:"volumes,omitempty"`
	Origins         []*ledgerOrigin    `json:"origins,omitempty"`
}

const graveyardSnapshotOwner = "obituary-graveyard-v1"

var readGraveyardSnapshot = readShared

func copyGraveyardReference(ref *GraveyardReference) *GraveyardReference {
	if ref == nil {
		return nil
	}
	copy := *ref
	return &copy
}

func marshalGraveyard(st State, generation string) ([]byte, error) {
	wire, err := packLedger(st)
	if err != nil {
		return nil, err
	}
	version := st.Version
	if version < stateVersion {
		version = stateVersion
	}
	return json.Marshal(graveyardSnapshot{
		Owner: graveyardSnapshotOwner, Version: version, DataID: st.DataID, Generation: generation,
		Burials: wire.Burials, RestoreCleanups: wire.RestoreCleanups, ParentChains: wire.ParentChains,
		Operations: wire.Operations, Volumes: wire.Volumes, Origins: wire.Origins,
	})
}

func (snap graveyardSnapshot) state() (State, error) {
	return unpackLedger(ledgerState{plainState: &plainState{Version: snap.Version, DataID: snap.DataID},
		Burials: snap.Burials, RestoreCleanups: snap.RestoreCleanups, ParentChains: snap.ParentChains,
		Operations: snap.Operations, Volumes: snap.Volumes, Origins: snap.Origins})
}

func validGraveyardReference(ref *GraveyardReference) bool {
	return ref != nil && validGraveyardGeneration(ref.Generation) &&
		ref.File == "graveyard."+ref.Generation+".json" && len(ref.Hash) == 64
}

func validGraveyardGeneration(generation string) bool {
	if len(generation) != 26 {
		return false
	}
	for _, r := range generation {
		if (r < 'A' || r > 'Z') && (r < '2' || r > '7') {
			return false
		}
	}
	return true
}

func decodeGraveyard(data []byte, st State) (State, error) {
	ref := st.Graveyard
	if !validGraveyardReference(ref) || fmt.Sprintf("%x", sha256.Sum256(data)) != ref.Hash {
		return State{}, errors.New("graveyard snapshot hash or reference mismatch")
	}
	var snap graveyardSnapshot
	if err := json.Unmarshal(data, &snap); err != nil {
		return State{}, err
	}
	if snap.Owner != graveyardSnapshotOwner || snap.Version != st.Version || snap.DataID == "" || snap.DataID != st.DataID || snap.Generation != ref.Generation {
		return State{}, errors.New("graveyard snapshot version, data owner or generation mismatch")
	}
	return snap.state()
}

func (s Store) loadGraveyard(st *State) error {
	if st.graveyardLoaded || st.Version < 17 || st.Graveyard == nil {
		st.graveyardLoaded = true
		if st.graveyardOriginal == [32]byte{} {
			var err error
			st.graveyardOriginal, err = graveyardFingerprint(*st)
			return err
		}
		return nil
	}
	data, err := readGraveyardSnapshot(filepath.Join(s.Home, st.Graveyard.File))
	if err != nil {
		return fmt.Errorf("read referenced graveyard snapshot: %w", err)
	}
	cold, err := decodeGraveyard(data, *st)
	if err != nil {
		return fmt.Errorf("invalid referenced graveyard snapshot: %w", err)
	}
	next := *st
	next.Burials, next.RestoreCleanups = cold.Burials, cold.RestoreCleanups
	if !reflect.DeepEqual(next.GraveyardIndex, buildGraveyardIndex(next)) {
		return errors.New("graveyard safety index does not match committed snapshot")
	}
	next.graveyardOriginal, err = graveyardFingerprint(next)
	if normalizeSnapshotIdentities(&next) || st.Version < targetStateVersion(*st) {
		next.graveyardOriginal, err = graveyardFingerprint(next)
	}
	if err != nil {
		return err
	}
	next.graveyardLoaded = true
	*st = next
	return nil
}

// A lazy hot-transaction read must expose the same identities as a full read.
// Keep its mutation baseline after normalization, so spelling alone neither
// bypasses identity checks nor looks like a callback changed cold evidence.
func normalizeSnapshotIdentities(st *State) bool {
	changed := false
	for _, b := range st.Burials {
		for _, id := range []*Identity{b.Identity, b.GraveID} {
			if id != nil {
				normalized := id.Normalized()
				changed = changed || normalized != *id
				*id = normalized
			}
		}
	}
	return changed
}

func marshalHot(st State) ([]byte, error) {
	st.Burials, st.RestoreCleanups = nil, nil
	return json.Marshal(plainState(st))
}

// Snapshot bytes are published with an exclusive link: no existing name can
// be replaced. Only store.json's later replacement makes them authoritative.
// os.Root supplies confined publication on both Windows and Unix.
func (s Store) writeGraveyard(st *State, migrating bool) error {
	generation := rand.Text()
	data, err := marshalGraveyard(*st, generation)
	if err != nil {
		return err
	}
	data = append(data, '\n')
	ref := &GraveyardReference{generation, "graveyard." + generation + ".json", fmt.Sprintf("%x", sha256.Sum256(data))}
	if migrating {
		if err := verifyMigratedGraveyard(*st, ref, data); err != nil {
			return err
		}
	}
	if err := s.publishGraveyard(ref.File, data); err != nil {
		return err
	}
	st.PreviousGraveyard, st.Graveyard = st.Graveyard, ref
	st.GraveyardIndex = buildGraveyardIndex(*st)
	return nil
}

func verifyMigratedGraveyard(st State, ref *GraveyardReference, data []byte) error {
	st.Graveyard = ref
	decoded, err := decodeGraveyard(data, st)
	if err != nil {
		return err
	}
	checked, err := marshalGraveyard(decoded, ref.Generation)
	if err != nil || !bytes.Equal(checked, bytes.TrimSuffix(data, []byte{'\n'})) {
		return errors.New("graveyard snapshot changed recovery evidence")
	}
	return nil
}

var publishGraveyardLink = (*os.Root).Link

func (s Store) publishGraveyard(name string, data []byte) (err error) {
	root, err := os.OpenRoot(s.Home)
	if err != nil {
		return err
	}
	defer root.Close()
	tmp := name + ".tmp"
	f, err := root.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	if _, err := writeStoreBytes(f, data); err != nil {
		return err
	}
	if err := syncFile(f); err != nil {
		return err
	}
	if err := publishGraveyardLink(root, tmp, name); err != nil {
		return err
	}
	if err := syncReplacement(f); err != nil {
		return fmt.Errorf("confirm graveyard snapshot publication: %w", err)
	}
	if err := syncParentDirectory(root); err != nil {
		return err
	}
	return root.Remove(tmp)
}

func (s Store) confirmGraveyard(st State) error {
	if st.Graveyard == nil {
		return nil
	}
	f, err := os.OpenFile(filepath.Join(s.Home, st.Graveyard.File), os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	err = syncReplacement(f)
	return errors.Join(err, f.Close())
}

func graveyardChanged(st State) (bool, error) {
	digest, err := graveyardFingerprint(st)
	return st.Graveyard == nil || digest != st.graveyardOriginal, err
}

func graveyardFingerprint(st State) ([32]byte, error) {
	cw := coldHasher{h: sha256.New()}
	cw.str(st.DataID)
	cw.u64(uint64(len(st.Burials)))
	for i := range st.Burials {
		cw.burial(&st.Burials[i])
	}
	cw.u64(uint64(len(st.RestoreCleanups)))
	for i := range st.RestoreCleanups {
		cw.cleanup(&st.RestoreCleanups[i])
	}
	cw.flush()
	var sum [32]byte
	cw.h.Sum(sum[:0])
	return sum, nil
}

type coldHasher struct {
	h   hash.Hash
	buf [4096]byte
	n   int
}

func (c *coldHasher) flush() {
	if c.n > 0 {
		_, _ = c.h.Write(c.buf[:c.n])
		c.n = 0
	}
}

func (c *coldHasher) reserve(need int) {
	if c.n+need > len(c.buf) {
		c.flush()
	}
}

func (c *coldHasher) u64(v uint64) {
	c.reserve(8)
	binary.LittleEndian.PutUint64(c.buf[c.n:c.n+8], v)
	c.n += 8
}

func (c *coldHasher) bool(v bool) {
	c.reserve(1)
	if v {
		c.buf[c.n] = 1
	} else {
		c.buf[c.n] = 0
	}
	c.n++
}

func (c *coldHasher) str(s string) {
	c.u64(uint64(len(s)))
	for len(s) > 0 {
		if c.n == len(c.buf) {
			c.flush()
		}
		copied := copy(c.buf[c.n:], s)
		c.n += copied
		s = s[copied:]
	}
}

func (c *coldHasher) ts(t time.Time) {
	c.reserve(64)
	start := c.n + 8
	end := len(t.AppendFormat(c.buf[start:start], time.RFC3339Nano))
	binary.LittleEndian.PutUint64(c.buf[c.n:start], uint64(end))
	c.n = start + end
}

func (c *coldHasher) identity(id *Identity) {
	c.bool(id != nil)
	if id != nil {
		c.str(id.Volume)
		c.u64(id.Serial)
		c.str(id.FileID)
	}
}

func (c *coldHasher) jsonVal(present bool, v any) {
	c.bool(present)
	if present {
		data, _ := json.Marshal(v)
		c.u64(uint64(len(data)))
		c.flush()
		_, _ = c.h.Write(data)
	}
}

func (c *coldHasher) burial(b *Burial) {
	c.str(b.Kind)
	c.jsonVal(b.Container != nil, b.Container)
	c.jsonVal(b.Volume != nil, b.Volume)
	c.jsonVal(b.External != nil, b.External)
	c.str(b.VolumeArchiveDigest)
	c.str(b.VolumeHolderID)
	c.ts(b.VolumeEventStarted)
	c.u64(uint64(b.ID))
	c.str(b.Path)
	c.str(b.Grave)
	c.identity(b.GraveID)
	c.burialParents(b.Parents)
	c.bool(b.LongNames)
	c.bool(b.IsDir)
	c.identity(b.Identity)
	c.u64(uint64(b.Size))
	c.ts(b.BuriedAt)
	c.ts(b.PurgeAt)
	c.str(b.Reason)
	c.str(b.Note)
	c.str(b.Source)
	c.str(b.Project)
	c.str(b.Session)
	c.u64(uint64(b.WatchID))
	c.identity(b.WatchRootID)
	c.burialTail(b)
}

func (c *coldHasher) burialParents(parents []BurialParent) {
	c.bool(parents != nil)
	c.u64(uint64(len(parents)))
	for i := range parents {
		p := &parents[i]
		c.str(p.Path)
		c.str(p.Identity.Volume)
		c.u64(p.Identity.Serial)
		c.str(p.Identity.FileID)
		c.bool(p.Reparse)
	}
}

func (c *coldHasher) burialTail(b *Burial) {
	c.bool(b.Operation != nil)
	if b.Operation != nil {
		c.str(b.Operation.ID)
		c.ts(b.Operation.StartedAt)
		c.str(b.Operation.Session)
		c.str(b.Operation.Project)
	}
	c.u64(uint64(len(b.Contains)))
	for _, id := range b.Contains {
		c.u64(uint64(id))
	}
	c.u64(uint64(len(b.Children)))
	for i := range b.Children {
		c.u64(uint64(b.Children[i].WatchID))
		c.u64(uint64(b.Children[i].ID))
		c.identity(b.Children[i].Identity)
	}
	c.u64(uint64(b.PurgeAttempts))
	c.ts(b.NextPurgeAttempt)
	c.str(b.LastPurgeError)
	c.bool(b.PurgeIntent != nil)
	if b.PurgeIntent != nil {
		c.str(b.PurgeIntent.Stage)
		c.ts(b.PurgeIntent.VerifiedAt)
		c.str(b.PurgeIntent.Basis)
	}
	c.str(b.IdentityMismatch)
}

func (c *coldHasher) cleanup(rc *RestoreCleanup) {
	c.str(rc.Kind)
	c.burial(&rc.Burial)
	c.str(rc.Path)
	c.bool(rc.Restore != nil)
	if rc.Restore != nil {
		c.str(rc.Restore.Parent.Volume)
		c.u64(rc.Restore.Parent.Serial)
		c.str(rc.Restore.Parent.FileID)
		c.str(rc.Restore.Name)
	}
	c.ts(rc.CommittedAt)
}
