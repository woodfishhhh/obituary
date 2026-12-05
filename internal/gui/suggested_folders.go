package gui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	corefs "github.com/woodfishhhh/obituary/internal/core/fs"
	"github.com/woodfishhhh/obituary/internal/core/guard"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/pathutil"
	"github.com/woodfishhhh/obituary/internal/userdirs"
)

// SuggestedFoldersReply returns discovered high-churn app download/receive
// subdirectories that passed safety checks, annotated with watch status.
type SuggestedFoldersReply struct {
	Folders []userdirs.SuggestedFolder `json:"folders"`
	Error   string                     `json:"error,omitempty"`
}

func (a *API) suggestedFolders() (SuggestedFoldersReply, error) {
	ctx, cancel := context.WithTimeout(context.Background(), userdirs.DefaultProbeTimeout)
	defer cancel()
	return a.suggestedFoldersContext(ctx)
}

func (a *API) suggestedFoldersContext(ctx context.Context) (SuggestedFoldersReply, error) {
	a.mu.Lock()
	svc, err := a.service()
	if err != nil {
		a.mu.Unlock()
		return SuggestedFoldersReply{Folders: []userdirs.SuggestedFolder{}, Error: err.Error()}, nil
	}
	g := svc.Guard
	fsImpl := svc.FS
	watches, watchErr := svc.Watches()
	a.mu.Unlock()

	candidates, probeErr := userdirs.DiscoverSuggestedFolders(ctx)
	filtered := filterSuggestedFolders(ctx, g, fsImpl, watches, candidates)
	return SuggestedFoldersReply{
		Folders: list(filtered),
		Error:   errorText(filterSuggestedProbeErr(watchErr, probeErr)),
	}, nil
}

func filterSuggestedProbeErr(watchErr, probeErr error) error {
	if errors.Is(probeErr, context.DeadlineExceeded) || errors.Is(probeErr, context.Canceled) {
		probeErr = nil
	}
	return errors.Join(watchErr, probeErr)
}

func filterSuggestedFolders(ctx context.Context, g guard.Guard, fsImpl corefs.FS, watches []ledger.WatchPolicy, candidates []userdirs.SuggestedFolder) []userdirs.SuggestedFolder {
	out := make([]userdirs.SuggestedFolder, 0, len(candidates))
	for _, folder := range candidates {
		if ctx.Err() != nil {
			break
		}
		if !suggestedFolderAllowed(ctx, g, fsImpl, folder.Path) {
			continue
		}
		if isSuggestedAncestorWatched(folder.Path, watches, fsImpl) {
			continue
		}
		folder.AlreadyWatched = isSuggestedFolderWatched(folder.Path, watches, fsImpl)
		out = append(out, folder)
	}
	return out
}

// suggestedFolderAllowed aligns with lifecycle.watchDirectory: non-recursive
// Guard bounds + link check + O(1) root/ancestor .git exclusion + persistent ID.
func suggestedFolderAllowed(ctx context.Context, g guard.Guard, fsImpl corefs.FS, path string) bool {
	if err := g.CheckContext(ctx, path, true); err != nil {
		return false
	}
	if insideGitDir(path) {
		return false
	}
	if _, err := os.Lstat(filepath.Join(path, ".git")); err == nil {
		return false
	}
	if fsImpl != nil {
		id, err := fsImpl.Identify(path)
		if err != nil || id.RequirePersistent() != nil {
			return false
		}
	}
	return true
}

func insideGitDir(path string) bool {
	for cur := filepath.Clean(path); ; cur = filepath.Dir(cur) {
		if strings.EqualFold(filepath.Base(cur), ".git") {
			return true
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return false
		}
	}
}

func isSuggestedAncestorWatched(path string, watches []ledger.WatchPolicy, fsImpl corefs.FS) bool {
	if len(watches) == 0 {
		return false
	}
	targets := candidateCompareKeys(path, fsImpl)
	return slices.ContainsFunc(watches, func(w ledger.WatchPolicy) bool {
		return watchAncestorsCover(w, targets, fsImpl)
	})
}

func watchAncestorsCover(w ledger.WatchPolicy, targets []string, fsImpl corefs.FS) bool {
	watchKeys := []string{cleanSuggestedKey(w.Path)}
	if fsImpl != nil && w.Path != "" {
		if real, err := fsImpl.RealPath(w.Path); err == nil {
			watchKeys = append(watchKeys, cleanSuggestedKey(real))
		}
	}
	for _, alias := range w.Aliases {
		if alias != "" {
			watchKeys = append(watchKeys, cleanSuggestedKey(alias))
		}
	}
	for _, tk := range targets {
		for _, wk := range watchKeys {
			if isSuggestedPathInside(tk, wk) {
				return true
			}
		}
	}
	return false
}

func isSuggestedPathInside(childKey, parentKey string) bool {
	p := strings.TrimRight(parentKey, `\/`)
	if p == "" || len(childKey) <= len(p)+1 || !strings.HasPrefix(childKey, p) {
		return false
	}
	sep := childKey[len(p)]
	return sep == '\\' || sep == '/'
}

func candidateCompareKeys(path string, fsImpl corefs.FS) []string {
	keys := []string{cleanSuggestedKey(path)}
	if fsImpl != nil {
		if real, err := fsImpl.RealPath(path); err == nil {
			rk := cleanSuggestedKey(real)
			if !slices.Contains(keys, rk) {
				keys = append(keys, rk)
			}
		}
	}
	return keys
}

func isSuggestedFolderWatched(path string, watches []ledger.WatchPolicy, fsImpl corefs.FS) bool {
	if len(watches) == 0 {
		return false
	}
	targets := candidateCompareKeys(path, fsImpl)
	var dirID corefs.Identity
	if fsImpl != nil {
		if id, err := fsImpl.Identify(path); err == nil {
			dirID = id
		}
	}
	return slices.ContainsFunc(watches, func(w ledger.WatchPolicy) bool {
		return watchMatchesSuggested(w, targets, dirID)
	})
}

func watchMatchesSuggested(w ledger.WatchPolicy, targets []string, dirID corefs.Identity) bool {
	if dirID != (corefs.Identity{}) && w.Identity == dirID {
		return true
	}
	if slices.Contains(targets, cleanSuggestedKey(w.Path)) {
		return true
	}
	return slices.ContainsFunc(w.Aliases, func(alias string) bool {
		return slices.Contains(targets, cleanSuggestedKey(alias))
	})
}

func cleanSuggestedKey(path string) string {
	key := pathutil.ComparisonPath(filepath.Clean(path))
	if runtime.GOOS == "windows" {
		return strings.ToLower(key)
	}
	return key
}
