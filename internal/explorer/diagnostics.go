package explorer

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	corefs "github.com/woodfishhhh/obituary/internal/core/fs"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
)

// AffectedItem is a tracked FileTomb item currently located inside a folder
// where Explorer label writes failed due to permissions.
type AffectedItem struct {
	ID      int64  `json:"id"`
	Path    string `json:"path"`
	Name    string `json:"name"`
	Source  string `json:"source,omitempty"`
	WatchID int64  `json:"watchId,omitempty"`
}

// PermissionConflict summarizes a folder where writing desktop.ini failed due
// to permissions/ownership so the GUI can offer a safe one-click dismiss.
type PermissionConflict struct {
	Directory     string         `json:"directory"`
	Error         string         `json:"error"`
	FailureCount  int            `json:"failureCount"`
	HasOwnedLabel bool           `json:"hasOwnedLabel"`
	CanDismiss    bool           `json:"canDismiss"`
	Items         []AffectedItem `json:"items"`
}

// DismissResult reports what DismissPermissionConflict cancelled and cleaned up.
// Original user files are always left untouched on disk.
type DismissResult struct {
	Directory      string   `json:"directory"`
	CancelledIDs   []int64  `json:"cancelledIds"`
	CancelledPaths []string `json:"cancelledPaths"`
	RemovedTarget  bool     `json:"removedTarget"`
}

// hasOwnedLabels checks read-only whether dir's desktop.ini contains FileTomb's
// label marker. If desktop.ini does not exist, returns false; if unreadable,
// fails closed (true) so owned labels are never silently orphaned.
func hasOwnedLabels(dir string) bool {
	data, err := os.ReadFile(filepath.Join(dir, "desktop.ini"))
	if errors.Is(err, os.ErrNotExist) {
		return false
	}
	if err != nil {
		return true
	}
	text, err := decode(data)
	if err != nil {
		return false
	}
	return strings.Contains(text, marker)
}

// directoryHasOwnedLabels resolves target's live path by file identity when
// available so renamed or moved folders cannot bypass owned-label protection.
// Non-ErrNotFound Locate failures fail closed (true).
func directoryHasOwnedLabels(svc *lifecycle.Service, target directory) (bool, string) {
	if target.Identity.FileID != "" {
		live, err := svc.FS.Locate(target.Identity)
		if err == nil && live != "" {
			return hasOwnedLabels(live), live
		}
		if errors.Is(err, corefs.ErrNotFound) {
			return false, ""
		}
		return true, ""
	}
	if target.Path == "" {
		return true, ""
	}
	return hasOwnedLabels(target.Path), target.Path
}

// DiagnosePermissions inspects explorer.json, explorer.log and store.json
// read-only to surface folders blocked by desktop.ini permission/ownership errors.
func DiagnosePermissions(svc *lifecycle.Service) ([]PermissionConflict, error) {
	home := svc.Store.Home
	dirs, err := loadDirectories(filepath.Join(home, "explorer.json"))
	if err != nil {
		return nil, err
	}
	if len(dirs) == 0 {
		return nil, nil
	}
	logCounts, logDetail := scanExplorerPermissionLog(filepath.Join(home, "explorer.log"), dirs)
	state, stateErr := svc.Store.Inspect()
	var conflicts []PermissionConflict
	for _, dir := range dirs {
		conflict, ok := buildPermissionConflict(svc, dir, logCounts[dir.Path], logDetail[dir.Path], state, stateErr == nil)
		if ok {
			conflicts = append(conflicts, conflict)
		}
	}
	slices.SortFunc(conflicts, func(a, b PermissionConflict) int {
		return strings.Compare(strings.ToLower(a.Directory), strings.ToLower(b.Directory))
	})
	return conflicts, nil
}

func buildPermissionConflict(
	svc *lifecycle.Service,
	dir directory,
	logCount int,
	logErr string,
	state ledger.State,
	hasState bool,
) (PermissionConflict, bool) {
	errMsg := dir.PermissionError
	count := dir.FailureCount
	if errMsg == "" && logCount > 0 && isPermissionErrorText(logErr) {
		errMsg = logErr
		count = logCount
	}
	if errMsg == "" {
		return PermissionConflict{}, false
	}
	owned, live := directoryHasOwnedLabels(svc, dir)
	displayDir := dir.Path
	if live != "" {
		displayDir = live
	}
	var items []AffectedItem
	if hasState {
		items = itemsInDirectory(svc, state.Items, dir)
	}
	return PermissionConflict{
		Directory:     displayDir,
		Error:         errMsg,
		FailureCount:  max(count, 1),
		HasOwnedLabel: owned,
		CanDismiss:    !owned,
		Items:         items,
	}, true
}

func scanExplorerPermissionLog(logPath string, dirs map[string]directory) (map[string]int, map[string]string) {
	counts := make(map[string]int)
	details := make(map[string]string)
	f, err := os.Open(logPath)
	if err != nil {
		return counts, details
	}
	defer f.Close()
	targets := make([]string, 0, len(dirs))
	for _, dir := range dirs {
		if dir.Path != "" {
			targets = append(targets, dir.Path)
		}
	}
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64<<10), 1<<20)
	for scanner.Scan() {
		line := scanner.Text()
		if _, detail, ok := strings.Cut(line, "Explorer labels: "); ok {
			line = detail
		}
		for _, target := range targets {
			if rest, ok := strings.CutPrefix(line, target+": "); ok {
				counts[target]++
				details[target] = rest
			}
		}
	}
	return counts, details
}

func itemsInDirectory(svc *lifecycle.Service, items []ledger.Item, target directory) []AffectedItem {
	var matched []AffectedItem
	for _, it := range items {
		if it.IsExternal() || it.Identity == nil {
			continue
		}
		live, err := svc.FS.Locate(*it.Identity)
		if err != nil || live == "" {
			continue
		}
		if sameDirectoryTarget(svc, filepath.Dir(live), target) {
			matched = append(matched, AffectedItem{
				ID:      it.ID,
				Path:    live,
				Name:    filepath.Base(live),
				Source:  it.Source,
				WatchID: it.WatchID,
			})
		}
	}
	slices.SortFunc(matched, func(a, b AffectedItem) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return matched
}

func sameDirectoryTarget(svc *lifecycle.Service, dirPath string, target directory) bool {
	if target.Path != "" {
		if same, err := svc.FS.SameName(filepath.Clean(dirPath), filepath.Clean(target.Path)); err == nil && same {
			return true
		}
	}
	if target.Identity.FileID != "" {
		if id, err := svc.FS.Identify(dirPath); err == nil && id.Serial == target.Identity.Serial && id.FileID == target.Identity.FileID {
			return true
		}
	}
	return false
}

// DismissPermissionConflict safely stops FileTomb from writing Explorer labels
// to dirPath: it verifies desktop.ini carries no FileTomb labels, cancels
// tracking for any items currently located inside dirPath (leaving all original
// files untouched), and removes dirPath from explorer.json.
func DismissPermissionConflict(svc *lifecycle.Service, dirPath string) (DismissResult, error) {
	if strings.TrimSpace(dirPath) == "" {
		return DismissResult{}, errors.New("directory path is required")
	}
	if err := os.MkdirAll(svc.Store.Home, 0o700); err != nil {
		return DismissResult{}, err
	}
	release, ok, err := ledger.TryLockExclusive(filepath.Join(svc.Store.Home, "explorer.lock"))
	if err != nil {
		return DismissResult{}, err
	}
	if !ok {
		return DismissResult{}, errors.New("explorer sync busy; try again")
	}
	defer release()
	return dismissLocked(svc, dirPath)
}

func dismissLocked(svc *lifecycle.Service, dirPath string) (DismissResult, error) {
	index := filepath.Join(svc.Store.Home, "explorer.json")
	dirs, err := loadDirectories(index)
	if err != nil {
		return DismissResult{}, err
	}
	key, target, found := findIndexedDirectory(svc, dirs, dirPath)
	if !found {
		return DismissResult{Directory: dirPath}, nil
	}
	owned, live := directoryHasOwnedLabels(svc, target)
	displayDir := target.Path
	if live != "" {
		displayDir = live
	}
	if owned {
		return DismissResult{}, fmt.Errorf("%s desktop.ini still contains FileTomb labels or cannot be verified; refusing to drop cleanup target", displayDir)
	}
	state, err := svc.Store.ReadSnapshot()
	if err != nil {
		return DismissResult{}, err
	}
	affected := itemsInDirectory(svc, state.Items, target)
	out := DismissResult{Directory: displayDir}
	if len(affected) > 0 {
		refs := make([]string, len(affected))
		for i, item := range affected {
			refs[i] = fmt.Sprintf("#%d", item.ID)
		}
		results, cancelErr := svc.Cancel(refs)
		for i, res := range results {
			if res.Error != "" {
				return out, fmt.Errorf("stop tracking %s: %s", affected[i].Path, res.Error)
			}
			out.CancelledIDs = append(out.CancelledIDs, affected[i].ID)
			out.CancelledPaths = append(out.CancelledPaths, affected[i].Path)
		}
		if cancelErr != nil {
			return out, cancelErr
		}
	}
	delete(dirs, key)
	if err := saveDirectories(index, dirs); err != nil {
		return out, err
	}
	out.RemovedTarget = true
	return out, nil
}

func findIndexedDirectory(svc *lifecycle.Service, dirs map[string]directory, dirPath string) (string, directory, bool) {
	for k, dir := range dirs {
		if sameDirectoryTarget(svc, dirPath, dir) {
			return k, dir, true
		}
	}
	return "", directory{}, false
}
