package ledger

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
)

// Recognize content as well as the filename. A malformed/foreign file is never
// ours to collect, including partially written snapshots after interruption.
func ownedGraveyardSnapshot(root *os.Root, name, dataID string, version int) bool {
	if dataID == "" || !graveyardSnapshotName(name) {
		return false
	}
	info, err := root.Lstat(name)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	data, err := root.ReadFile(name)
	if err != nil {
		return false
	}
	var snap graveyardSummarySnapshot
	if json.Unmarshal(data, &snap) != nil || snap.Owner != graveyardSnapshotOwner || snap.Version < 17 || snap.Version > version || snap.Version > maxStateVersion || snap.DataID != dataID {
		return false
	}
	if !validGraveyardGeneration(snap.Generation) {
		return false
	}
	file := "graveyard." + snap.Generation + ".json"
	if name != file && name != file+".tmp" {
		return false
	}
	return validateSummaryRefs(snap) == nil && validateSummaryVolumes(snap)
}

func validateSummaryVolumes(snap graveyardSummarySnapshot) bool {
	validID := func(id *ledgerIdentity) bool {
		if id == nil {
			return true
		}
		return len(id.Volume) == 0 && len(id.Serial) == 0 && id.VolumeRef != nil &&
			*id.VolumeRef >= 0 && *id.VolumeRef < len(snap.Volumes) && snap.Volumes[*id.VolumeRef] != nil
	}
	for _, b := range snap.Burials {
		if !validID(b.Identity) || !validID(b.GraveID) {
			return false
		}
	}
	for _, c := range snap.RestoreCleanups {
		if !validID(c.Burial.Identity) || !validID(c.Burial.GraveID) {
			return false
		}
	}
	return true
}

var removeGraveyardSnapshot = (*os.Root).Remove

func graveyardSnapshotName(name string) bool {
	name = strings.TrimSuffix(name, ".tmp")
	if !strings.HasPrefix(name, "graveyard.") || !strings.HasSuffix(name, ".json") {
		return false
	}
	return validGraveyardGeneration(strings.TrimSuffix(strings.TrimPrefix(name, "graveyard."), ".json"))
}

// Bound validation attempts, including damaged or foreign files, so orphan
// accumulation cannot monopolize store.lock. Two leaves room for hook writers
// while retiring snapshots faster than one new generation per joint commit.
const snapshotCollectionLimit = 2

// Advance the cursor in the existing hot commit, without another write/flush.
// Sorted cyclic traversal survives new Store instances and does not let an
// unreadable or undeletable early name starve later candidates.
func (s Store) snapshotCollectionBatch(st State) []string {
	root, err := os.OpenRoot(s.Home)
	if err != nil {
		return nil
	}
	defer root.Close()
	dir, err := root.Open(".")
	if err != nil {
		return nil
	}
	names, err := dir.Readdirnames(-1)
	dir.Close()
	if err != nil {
		return nil
	}
	retained := backupReferencedSnapshots(root, names)
	names = slices.DeleteFunc(names, func(name string) bool {
		if !graveyardSnapshotName(name) ||
			st.Graveyard != nil && name == st.Graveyard.File ||
			st.PreviousGraveyard != nil && name == st.PreviousGraveyard.File {
			return true
		}
		_, keptByBackup := retained[name]
		return keptByBackup
	})
	slices.Sort(names)
	start, found := slices.BinarySearch(names, st.GraveyardGCCursor)
	if found {
		start++
	}
	var batch []string
	for i := range min(len(names), snapshotCollectionLimit) {
		batch = append(batch, names[(start+i)%len(names)])
	}
	return batch
}

// The caller owns store.lock exclusively and has confirmed the hot commit.
// Keep its predecessor for unlocked diagnostics; sharing-delete reads finish
// on their open handle, and a reader that has not opened it retries the reference.
func (s Store) collectGraveyardSnapshots(st State, names []string) {
	root, err := os.OpenRoot(s.Home)
	if err != nil {
		return
	}
	defer root.Close()
	for _, name := range names {
		if !ownedGraveyardSnapshot(root, name, st.DataID, st.Version) {
			continue
		}
		// Failure retains an orphan; it never invalidates the committed state.
		_ = removeGraveyardSnapshot(root, name)
	}
}

func backupReferencedSnapshots(root *os.Root, names []string) map[string]struct{} {
	var retained map[string]struct{}
	for _, name := range names {
		if !migrationBackup.MatchString(name) {
			continue
		}
		data, err := root.ReadFile(name)
		if err != nil {
			continue
		}
		var header struct {
			Graveyard *GraveyardReference `json:"graveyard"`
		}
		if json.Unmarshal(data, &header) == nil && header.Graveyard != nil && graveyardSnapshotName(header.Graveyard.File) {
			if retained == nil {
				retained = make(map[string]struct{})
			}
			retained[header.Graveyard.File] = struct{}{}
		}
	}
	return retained
}

// OwnedLedgerFile extends uninstall's allowlist only with validated snapshots
// belonging to its already verified ledger. Migration backups remain evidence.
func OwnedLedgerFile(root *os.Root, name string) bool {
	data, err := root.ReadFile("store.json")
	if err != nil {
		return false
	}
	st, err := unmarshalLedger(data)
	if err != nil {
		return false
	}
	return ownedGraveyardSnapshot(root, name, st.DataID, st.Version)
}
