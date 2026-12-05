package gui

import (
	"context"
	"errors"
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
		if err := g.CheckContext(ctx, folder.Path, false); err != nil {
			continue
		}
		folder.AlreadyWatched = isSuggestedFolderWatched(folder.Path, watches, fsImpl)
		out = append(out, folder)
	}
	return out
}

func isSuggestedFolderWatched(path string, watches []ledger.WatchPolicy, fsImpl corefs.FS) bool {
	if len(watches) == 0 {
		return false
	}
	targets := []string{cleanSuggestedKey(path)}
	var dirID corefs.Identity
	if fsImpl != nil {
		if real, err := fsImpl.RealPath(path); err == nil {
			targets = append(targets, cleanSuggestedKey(real))
		}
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
