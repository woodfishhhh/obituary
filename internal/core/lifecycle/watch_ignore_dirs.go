package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/woodfishhhh/obituary/internal/core/ledger"
)

// watchIgnoreWalkLimit bounds dynamic descendant probes for IgnoreDirs. Tests
// may lower it via export_test.go without building huge directory fixtures.
var watchIgnoreWalkLimit = ledger.WatchIgnoreWalkLimit

// WatchIgnoreWalkLimit returns the current bounded descendant probe limit.
func WatchIgnoreWalkLimit() int { return watchIgnoreWalkLimit }

const maxWatchAncestorDepth = 64

type watchAncestor struct {
	abs string
	rel string
}

// ResolveWatchIgnoreDir validates pickedPath against policy and converts it to
// a normalized IgnoreDirs pattern relative to the watched folder root. Direct
// top-level children are anchored with a leading "/" (e.g. "/deps") so picking
// a specific folder does not unexpectedly match same-named nested folders.
func (s *Service) ResolveWatchIgnoreDir(policy WatchPolicy, pickedPath string) (string, error) {
	watchRoot, err := s.WatchPath(policy)
	if err != nil {
		return "", err
	}
	return s.resolveWatchIgnoreDirUnder(policy.Identity, watchRoot, pickedPath)
}

// ResolveWatchIgnoreDirAt validates pickedPath against a watch directory path
// (including before the policy is first saved) and converts it to a normalized
// IgnoreDirs pattern relative to that directory.
func (s *Service) ResolveWatchIgnoreDirAt(watchDir, pickedPath string) (string, error) {
	watchRoot, identity, err := s.watchDirectory(watchDir)
	if err != nil {
		return "", err
	}
	return s.resolveWatchIgnoreDirUnder(identity, watchRoot, pickedPath)
}

func (s *Service) resolveWatchIgnoreDirUnder(watchID Identity, watchRoot, pickedPath string) (string, error) {
	longPath, _, err := s.FS.LongPath(pickedPath)
	if err != nil {
		return "", err
	}
	info, err := os.Lstat(longPath)
	if err != nil {
		return "", err
	}
	if !info.IsDir() || isLink(info) {
		return "", fmt.Errorf("protected folder must be an ordinary directory: %w", ErrUnsafe)
	}
	realTarget, err := s.FS.RealPath(longPath)
	if err != nil {
		return "", err
	}
	if samePath(realTarget, watchRoot) {
		return "", fmt.Errorf("cannot protect the watched folder itself; remove the folder policy instead")
	}
	if !isInside(realTarget, watchRoot) {
		return "", fmt.Errorf("folder must be inside the watched folder %s", watchRoot)
	}
	policy := WatchPolicy{Path: watchRoot, Identity: watchID}
	if _, _, err := s.walkWatchAncestors(policy, watchRoot, longPath, realTarget, "folder must be inside the watched folder"); err != nil {
		return "", err
	}
	rel, err := filepath.Rel(watchRoot, realTarget)
	if err != nil {
		return "", err
	}
	slash := filepath.ToSlash(rel)
	if !strings.Contains(slash, "/") {
		slash = "/" + slash
	}
	return ledger.NormalizeWatchIgnoreDir(slash)
}

// walkWatchAncestors traces realPath's non-link directory chain back to
// policy's verified identity, returning the relative slash path and any
// intermediate ancestors between watchRoot and realPath.
func (s *Service) walkWatchAncestors(p WatchPolicy, watchRoot, rawPath, realPath, outsideReason string) (string, []watchAncestor, error) {
	parentID, err := s.FS.IdentifyFollowing(filepath.Dir(realPath))
	if err != nil {
		return "", nil, err
	}
	if sameWatchIdentity(parentID, p.Identity) {
		if p.IsRecursive() && strings.EqualFold(filepath.Base(realPath), ".git") {
			return "", nil, &RefusedError{Path: realPath, Reason: "inside nested Git repository"}
		}
		if rawPath != "" {
			if err := s.verifyRawDirectChild(p, rawPath); err != nil {
				return "", nil, err
			}
		}
		return filepath.Base(realPath), nil, nil
	}
	if !isInside(realPath, watchRoot) {
		return "", nil, &RefusedError{Path: realPath, Reason: outsideReason}
	}
	if rawPath != "" {
		if err := s.verifyRawAncestorChain(p, rawPath, outsideReason); err != nil {
			return "", nil, err
		}
	}
	return buildWatchAncestors(s, p, watchRoot, realPath, outsideReason)
}

func (s *Service) verifyRawDirectChild(p WatchPolicy, rawPath string) error {
	longRaw, _, err := s.FS.LongPath(rawPath)
	if err != nil {
		return err
	}
	info, err := os.Lstat(longRaw)
	if err != nil {
		return err
	}
	if isLink(info) || isReparse(info) {
		return fmt.Errorf("symbolic link or junction is not allowed: %w", ErrUnsafe)
	}
	parentID, err := s.FS.IdentifyFollowing(filepath.Dir(longRaw))
	if err != nil {
		return err
	}
	if !sameWatchIdentity(parentID, p.Identity) {
		return fmt.Errorf("path escapes the watched folder through a link: %w", ErrUnsafe)
	}
	return nil
}

func (s *Service) verifyRawAncestorChain(p WatchPolicy, rawPath, outsideReason string) error {
	longRaw, _, err := s.FS.LongPath(rawPath)
	if err != nil {
		return err
	}
	if info, err := os.Lstat(longRaw); err != nil {
		return err
	} else if isLink(info) || isReparse(info) {
		return fmt.Errorf("symbolic link or junction is not allowed: %w", ErrUnsafe)
	}
	if p.IsRecursive() && strings.EqualFold(filepath.Base(longRaw), ".git") {
		return &RefusedError{Path: rawPath, Reason: "inside nested Git repository"}
	}
	cur := filepath.Dir(longRaw)
	for range maxWatchAncestorDepth {
		id, err := s.FS.IdentifyFollowing(cur)
		if err != nil {
			return err
		}
		if sameWatchIdentity(id, p.Identity) {
			return nil
		}
		info, err := os.Lstat(cur)
		if err != nil {
			return err
		}
		if !info.IsDir() || isLink(info) || isReparse(info) {
			return fmt.Errorf("ancestor directory is a symbolic link or junction: %w", ErrUnsafe)
		}
		if !p.Identity.SameVolume(id) && !id.SameVolume(p.Identity) {
			return &RefusedError{Path: cur, Reason: "ancestor directory is on a different volume"}
		}
		if err := verifyNestedGitAncestor(p, rawPath, cur); err != nil {
			return err
		}
		next := filepath.Dir(cur)
		if next == cur {
			break
		}
		cur = next
	}
	return &RefusedError{Path: rawPath, Reason: outsideReason}
}

func buildWatchAncestors(s *Service, p WatchPolicy, watchRoot, realPath, outsideReason string) (string, []watchAncestor, error) {
	rel, err := filepath.Rel(watchRoot, realPath)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
		return "", nil, &RefusedError{Path: realPath, Reason: outsideReason}
	}
	slash := filepath.ToSlash(rel)
	parts := strings.Split(slash, "/")
	if len(parts) > maxWatchAncestorDepth {
		return "", nil, &RefusedError{Path: realPath, Reason: outsideReason}
	}
	ancestors := make([]watchAncestor, 0, len(parts)-1)
	curAbs := watchRoot
	for i := 0; i < len(parts)-1; i++ {
		curAbs = filepath.Join(curAbs, parts[i])
		if err := s.verifyRealAncestor(p, curAbs); err != nil {
			return "", nil, err
		}
		if err := verifyNestedGitAncestor(p, realPath, curAbs); err != nil {
			return "", nil, err
		}
		ancestors = append(ancestors, watchAncestor{
			abs: curAbs,
			rel: strings.Join(parts[:i+1], "/"),
		})
	}
	return slash, ancestors, nil
}

func verifyWatchAncestorDirectory(p WatchPolicy, abs string, info os.FileInfo, identify func(string) (Identity, error)) error {
	if !info.IsDir() || isLink(info) || isReparse(info) {
		return fmt.Errorf("ancestor directory is a symbolic link or junction: %w", ErrUnsafe)
	}
	id, err := identify(abs)
	if err != nil {
		return err
	}
	if !p.Identity.SameVolume(id) && !id.SameVolume(p.Identity) {
		return &RefusedError{Path: abs, Reason: "ancestor directory is on a different volume"}
	}
	return nil
}

func verifyNestedGitAncestor(p WatchPolicy, realPath, abs string) error {
	if !p.IsRecursive() {
		return nil
	}
	if strings.EqualFold(filepath.Base(realPath), ".git") || strings.EqualFold(filepath.Base(abs), ".git") {
		return &RefusedError{Path: realPath, Reason: "inside nested Git repository"}
	}
	if _, err := os.Lstat(filepath.Join(abs, ".git")); err == nil {
		return &RefusedError{Path: realPath, Reason: "inside nested Git repository"}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func (s *Service) verifyRealAncestor(p WatchPolicy, abs string) error {
	info, err := os.Lstat(abs)
	if err != nil {
		return err
	}
	return verifyWatchAncestorDirectory(p, abs, info, s.FS.IdentifyFollowing)
}

// checkWatchAncestors verifies recursive depth and protected ancestors, or the
// existing IgnoreDirs drill-down chain for top-level policies.
func (s *Service) checkWatchAncestors(p WatchPolicy, realPath string, ancestors []watchAncestor, outsideReason string) error {
	if p.IsRecursive() {
		return s.checkRecursiveWatchAncestors(p, realPath, ancestors)
	}
	return s.checkTopLevelWatchAncestors(p, realPath, ancestors, outsideReason)
}

func (s *Service) checkRecursiveWatchAncestors(p WatchPolicy, realPath string, ancestors []watchAncestor) error {
	if len(ancestors) == 0 {
		return nil
	}
	if len(ancestors)+1 > p.EffectiveMaxDepth() {
		return &RefusedError{Path: realPath, Reason: fmt.Sprintf("exceeds recursive folder policy max depth (%d)", p.EffectiveMaxDepth())}
	}
	if len(p.IgnoreDirs) == 0 {
		return nil
	}
	matcher, err := ledger.CompileWatchIgnoreDirs(p.IgnoreDirs)
	if err != nil {
		return &RefusedError{Path: realPath, Reason: fmt.Sprintf("folder policy ignore-dir rule is invalid: %v", err)}
	}
	for _, anc := range ancestors {
		if rule, ok := matcher.MatchesDir(anc.rel); ok {
			return &RefusedError{Path: realPath, Reason: fmt.Sprintf("inside folder %q protected by folder policy ignore-dir", rule)}
		}
	}
	return nil
}

func (s *Service) checkTopLevelWatchAncestors(p WatchPolicy, realPath string, ancestors []watchAncestor, outsideReason string) error {
	if len(ancestors) == 0 {
		return nil
	}
	if len(p.IgnoreDirs) == 0 {
		return &RefusedError{Path: realPath, Reason: outsideReason}
	}
	matcher, err := ledger.CompileWatchIgnoreDirs(p.IgnoreDirs)
	if err != nil {
		return &RefusedError{Path: realPath, Reason: fmt.Sprintf("folder policy ignore-dir rule is invalid: %v", err)}
	}
	for _, anc := range ancestors {
		if err := s.verifyDrillDownAncestor(matcher, realPath, anc, outsideReason); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) verifyDrillDownAncestor(matcher *ledger.WatchIgnoreMatcher, realPath string, anc watchAncestor, outsideReason string) error {
	if rule, ok := matcher.MatchesDir(anc.rel); ok {
		return &RefusedError{Path: realPath, Reason: fmt.Sprintf("inside folder %q protected by folder policy ignore-dir", rule)}
	}
	if matcher.IsStaticAncestor(anc.rel) {
		return nil
	}
	if !matcher.CanMatchUnder(anc.rel) {
		return &RefusedError{Path: realPath, Reason: outsideReason}
	}
	probe, err := matcher.HasProtectedDescendant(s.Store.Context(), anc.abs, anc.rel, watchIgnoreWalkLimit)
	if err != nil {
		return fmt.Errorf("cannot verify protected folders inside %s: %w", anc.abs, err)
	}
	if !probe.Found {
		return &RefusedError{Path: realPath, Reason: outsideReason}
	}
	return nil
}

// checkWatchIgnoreDirTarget ensures the target itself is neither protected by
// IgnoreDirs nor an ancestor of a protected descendant directory.
func (s *Service) checkWatchIgnoreDirTarget(p WatchPolicy, realPath, rel string, isDir bool) error {
	if len(p.IgnoreDirs) == 0 {
		return nil
	}
	matcher, err := ledger.CompileWatchIgnoreDirs(p.IgnoreDirs)
	if err != nil {
		return &RefusedError{Path: realPath, Reason: fmt.Sprintf("folder policy ignore-dir rule is invalid: %v", err)}
	}
	if rule, ok := matcher.MatchesPath(rel, isDir); ok {
		return &RefusedError{Path: realPath, Reason: fmt.Sprintf("folder %q is protected by folder policy ignore-dir", rule)}
	}
	if !isDir {
		return nil
	}
	if matcher.IsStaticAncestor(rel) {
		return &RefusedError{Path: realPath, Reason: "contains a folder protected by folder policy ignore-dir; managed by child entries instead"}
	}
	if !matcher.CanMatchUnder(rel) {
		return nil
	}
	probe, err := matcher.HasProtectedDescendant(s.Store.Context(), realPath, rel, watchIgnoreWalkLimit)
	if err != nil {
		return fmt.Errorf("cannot verify protected folders inside %s: %w", realPath, err)
	}
	if probe.Found {
		return &RefusedError{Path: realPath, Reason: fmt.Sprintf("contains folder matching ignore-dir %q; managed by child entries instead", probe.Rule)}
	}
	return nil
}

// WithdrawFilteredWatchItem drops an existing watch item and its pending
// directory burial proposal when a directory becomes protected or turns into a
// drill-down ancestor. It is a fast no-op when no matching item is registered.
func (s *Service) WithdrawFilteredWatchItem(policy WatchPolicy, path, reason string) error {
	id, err := s.FS.Identify(path)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil
		}
		return err
	}
	var event *Event
	err = s.Store.UpdateHot(func(st *State) error {
		idx := st.FindIdentity(id)
		if idx < 0 || st.Items[idx].Source != "watch" || st.Items[idx].WatchID != policy.ID {
			return nil
		}
		it := st.Items[idx]
		dropWatchBurial(st, it.ID)
		dropQuotaProposal(st, it.ID, it.Identity)
		st.Items = slices.Delete(st.Items, idx, idx+1)
		event = &Event{Time: s.now(), Action: ActionCanceled, ID: it.ID, Path: path, Detail: "folder policy filter: " + reason}
		return nil
	})
	if err != nil || event == nil {
		return err
	}
	return s.Store.RecordCommitted(*event)
}

// pruneWatchItemsForIgnoreDirs immediately withdraws existing registered items
// and pending burial proposals under policy that match or contain newly added
// IgnoreDirs rules. Probing runs outside store.lock.
func (s *Service) pruneWatchItemsForIgnoreDirs(policy WatchPolicy) error {
	pruned, err := s.pruneWatchItemsForIgnoreDirsCount(policy)
	if pruned > 0 {
		s.notifyChange()
	}
	return err
}

func (s *Service) pruneWatchItemsForIgnoreDirsCount(policy WatchPolicy) (int, error) {
	return s.pruneWatchItemsForPolicyChangeCount(policy)
}

func (s *Service) pruneWatchItemsForPolicyChangeCount(policy WatchPolicy) (int, error) {
	st, err := s.Store.ReadHot()
	if err != nil {
		return 0, err
	}
	var owned []Item
	for _, it := range st.Items {
		if it.Source == ledger.SourceWatch && it.WatchID == policy.ID {
			owned = append(owned, it)
		}
	}
	if len(owned) == 0 {
		return 0, nil
	}
	watchRoot, err := s.WatchPath(policy)
	if err != nil {
		return 0, nil
	}
	dropIDs, reasons := s.findIgnoreDirItemsToDrop(&st, policy, watchRoot, owned)
	if len(dropIDs) == 0 {
		return 0, nil
	}
	return s.commitDroppedWatchItems(policy.ID, dropIDs, reasons)
}

func (s *Service) findIgnoreDirItemsToDrop(st *State, policy WatchPolicy, watchRoot string, owned []Item) (map[int64]string, map[int64]string) {
	paths := make(map[int64]string)
	reasons := make(map[int64]string)
	var nested []resolvedNestedPolicy
	var nestedErr error
	if policy.IsRecursive() {
		nested, nestedErr = s.resolveNestedWatchPolicies(st.Watches, policy, watchRoot)
	}
	for _, it := range owned {
		if policy.IsRecursive() && it.IsDir {
			if !policy.EffectiveCleanEmptyDirs() || !isEmptyDirWatchItem(it) {
				paths[it.ID] = it.Path
				reasons[it.ID] = WatchRecursiveFilesOnlyReason
				continue
			}
		} else if !policy.IsRecursive() && isEmptyDirWatchItem(it) {
			paths[it.ID] = it.Path
			reasons[it.ID] = "empty-dir tracking disabled in top-level mode"
			continue
		}
		real, ok := s.resolveWatchItemRealPath(it)
		if !ok || !isInside(real, watchRoot) {
			continue
		}
		if reason, drop := s.ignoreDirDropReason(policy, watchRoot, nested, nestedErr, it, real); drop {
			paths[it.ID] = real
			reasons[it.ID] = reason
		}
	}
	return paths, reasons
}

func (s *Service) ignoreDirDropReason(policy WatchPolicy, watchRoot string, nested []resolvedNestedPolicy, nestedErr error, it Item, real string) (string, bool) {
	rel, ancestors, err := s.walkWatchAncestors(policy, watchRoot, "", real, "not a child of the watched folder")
	if err == nil {
		err = s.checkWatchAncestors(policy, real, ancestors, "not a child of the watched folder")
	}
	if err == nil {
		err = s.checkWatchIgnoreDirTarget(policy, real, rel, it.IsDir)
	}
	if err == nil && policy.IsRecursive() {
		if nestedErr != nil {
			err = nestedErr
		} else {
			err = matchNestedWatchPolicy(nested, real)
		}
	}
	if err == nil {
		return "", false
	}
	var refused *RefusedError
	if errors.As(err, &refused) {
		return refused.Reason, true
	}
	// Fail closed when descendant probes cannot verify IgnoreDirs (e.g.
	// permission error or exceeding WatchIgnoreWalkLimit), matching reconcile.
	return err.Error(), true
}

func (s *Service) resolveWatchItemRealPath(it Item) (string, bool) {
	if it.Identity != nil {
		if current, err := s.LocateKnown(it.Path, *it.Identity); err == nil {
			if real, err := s.FS.RealPath(current); err == nil {
				return real, true
			}
		}
	}
	if real, err := s.FS.RealPath(it.Path); err == nil {
		return real, true
	}
	return "", false
}

func (s *Service) commitDroppedWatchItems(watchID int64, paths, reasons map[int64]string) (int, error) {
	var events []Event
	changed := false
	err := s.Store.WithChangeFlag(&changed).UpdateHot(func(st *State) error {
		kept := st.Items[:0]
		for _, it := range st.Items {
			reason, drop := reasons[it.ID]
			if drop && it.Source == "watch" && it.WatchID == watchID {
				dropWatchBurial(st, it.ID)
				dropQuotaProposal(st, it.ID, it.Identity)
				events = append(events, Event{
					Time:   s.now(),
					Action: ActionCanceled,
					ID:     it.ID,
					Path:   paths[it.ID],
					Detail: "folder policy filter: " + reason,
				})
				continue
			}
			kept = append(kept, it)
		}
		st.Items = kept
		return nil
	})
	if !changed {
		return 0, err
	}
	if err != nil || len(events) == 0 {
		return len(events), err
	}
	return len(events), s.Store.RecordCommitted(events...)
}

// WatchIgnoreDirSkips reports directories skipped fail-closed because a
// bounded IgnoreDirs probe could not verify their descendants (for example due
// to unreadable permissions or exceeding WatchIgnoreWalkLimit).
func WatchIgnoreDirSkips(ctx context.Context, watchRoot string, ignoreDirs []string) ([]WatchSkip, error) {
	if len(ignoreDirs) == 0 {
		return nil, nil
	}
	matcher, err := ledger.CompileWatchIgnoreDirs(ignoreDirs)
	if err != nil {
		return nil, err
	}
	queue := []ignoreSkipNode{{abs: watchRoot, rel: "", depth: 0}}
	var skipped []WatchSkip
	for len(queue) > 0 {
		node := queue[0]
		queue = queue[1:]
		if ctx != nil && ctx.Err() != nil {
			return skipped, ctx.Err()
		}
		entries, err := os.ReadDir(node.abs)
		if err != nil {
			if node.depth == 0 {
				return nil, err
			}
			skipped = append(skipped, WatchSkip{
				Path:   node.abs,
				Reason: "因无法核验受保护子目录而跳过：" + err.Error(),
				Manage: fmt.Sprintf("obit add %q <lifespan>", node.abs),
			})
			continue
		}
		moreQueue, moreSkips := inspectIgnoreDirSkipEntries(ctx, matcher, node, entries)
		queue = append(queue, moreQueue...)
		skipped = append(skipped, moreSkips...)
	}
	return skipped, nil
}

type ignoreSkipNode struct {
	abs   string
	rel   string
	depth int
}

func inspectIgnoreDirSkipEntries(ctx context.Context, matcher *ledger.WatchIgnoreMatcher, node ignoreSkipNode, entries []os.DirEntry) ([]ignoreSkipNode, []WatchSkip) {
	var next []ignoreSkipNode
	var skipped []WatchSkip
	for _, entry := range entries {
		if !entry.IsDir() || entry.Type()&(os.ModeSymlink|os.ModeIrregular) != 0 {
			continue
		}
		childAbs := filepath.Join(node.abs, entry.Name())
		childRel := entry.Name()
		if node.rel != "" {
			childRel = node.rel + "/" + entry.Name()
		}
		if _, ok := matcher.MatchesDir(childRel); ok {
			continue
		}
		if matcher.IsStaticAncestor(childRel) {
			if node.depth+1 < maxWatchAncestorDepth {
				next = append(next, ignoreSkipNode{abs: childAbs, rel: childRel, depth: node.depth + 1})
			}
			continue
		}
		if !matcher.CanMatchUnder(childRel) {
			continue
		}
		probe, probeErr := matcher.HasProtectedDescendant(ctx, childAbs, childRel, watchIgnoreWalkLimit)
		if probeErr != nil {
			skipped = append(skipped, WatchSkip{
				Path:   childAbs,
				Reason: "因无法核验受保护子目录而跳过（安全保守策略）：" + probeErr.Error(),
				Manage: fmt.Sprintf("obit add %q <lifespan>", childAbs),
			})
			continue
		}
		if probe.Found && node.depth+1 < maxWatchAncestorDepth {
			next = append(next, ignoreSkipNode{abs: childAbs, rel: childRel, depth: node.depth + 1})
		}
	}
	return next, skipped
}
