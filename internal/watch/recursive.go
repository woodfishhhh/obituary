package watch

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	corefs "github.com/woodfishhhh/obituary/internal/core/fs"
	"github.com/woodfishhhh/obituary/internal/core/guard"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"github.com/woodfishhhh/obituary/internal/pathutil"
)

const maxRecursiveWalkEntries = ledger.WatchIgnoreWalkLimit

var recursiveWalkLimit = maxRecursiveWalkEntries

type recursiveScan struct {
	ctx              context.Context
	svc              *lifecycle.Service
	policy           ledger.WatchPolicy
	root             string
	out              discoveredEntries
	matcher          *ledger.WatchIgnoreMatcher
	watches          []ledger.WatchPolicy
	baselineState    ledger.State
	isDesktop        bool
	maxDepth         int
	capLimit         int
	active           map[string]bool
	activeEmptyDirs  map[corefs.Identity]string
	otherActiveIDs   map[corefs.Identity]bool
	otherActiveDirs  []string
	exemptIDs        map[corefs.Identity]bool
	autoExemptIDs    map[corefs.Identity]bool
	hasDirAutoExempt bool
	graveDirs        []string
	graveIDs         map[corefs.Identity]bool
	tracked          []string
	candidates       []recursiveCandidate
	walked           int
	stopped          bool
}

type recursiveCandidate struct {
	abs     string
	rel     string
	modTime int64
}

func discoverRecursive(ctx context.Context, svc *lifecycle.Service, p ledger.WatchPolicy, watchRoot string) (discoveredEntries, error) {
	scan, err := newRecursiveScan(ctx, svc, p, watchRoot)
	if err != nil {
		return discoveredEntries{}, err
	}
	if err := scan.walk(); err != nil {
		return scan.out, err
	}
	if err := scan.contextError(); err != nil {
		return scan.out, err
	}
	if scan.stopped {
		scan.out.truncated = true
	}
	selected := scan.selectCandidates()
	scan.out.targets = append(scan.tracked, selected...)
	scan.out.cap = scan.capLimit
	return scan.out, nil
}

func newRecursiveScan(ctx context.Context, svc *lifecycle.Service, p ledger.WatchPolicy, root string) (*recursiveScan, error) {
	baseline, err := svc.Store.ReadCommittedHot()
	if err != nil {
		return nil, err
	}
	scan := &recursiveScan{
		ctx: ctx, svc: svc, policy: p, root: root, isDesktop: svc.IsDesktopWatch(p),
		maxDepth: p.EffectiveMaxDepth(), capLimit: p.EffectiveMaxItems(),
		active: make(map[string]bool), activeEmptyDirs: make(map[corefs.Identity]string), otherActiveIDs: make(map[corefs.Identity]bool),
		exemptIDs: make(map[corefs.Identity]bool), autoExemptIDs: make(map[corefs.Identity]bool),
		graveIDs: make(map[corefs.Identity]bool), watches: baseline.Watches, baselineState: baseline,
	}
	scan.baseline(baseline)
	scan.initGraveyardIsolation()
	if len(p.IgnoreDirs) > 0 {
		scan.matcher, err = ledger.CompileWatchIgnoreDirs(p.IgnoreDirs)
		if err != nil {
			return nil, fmt.Errorf("watch %s: invalid ignore-dir: %w", p.Path, err)
		}
	}
	return scan, nil
}

func (s *recursiveScan) initGraveyardIsolation() {
	candidates := []string{filepath.Join(pathutil.VolumeRoot(s.root), ".obituary")}
	if s.svc.Store.Home != "" {
		home := s.svc.Store.Home
		if absHome, err := filepath.Abs(home); err == nil {
			home = absHome
		}
		candidates = append(candidates, home, filepath.Join(home, "graveyard"))
	}
	for _, dir := range candidates {
		s.addGraveyardDir(dir)
		if real, err := s.svc.FS.RealPath(dir); err == nil && real != "" {
			s.addGraveyardDir(real)
		}
	}
}

func (s *recursiveScan) addGraveyardDir(dir string) {
	if dir == "" {
		return
	}
	key := recursivePathKey(dir)
	if !slices.Contains(s.graveDirs, key) {
		s.graveDirs = append(s.graveDirs, key)
	}
	if id, err := s.svc.FS.Identify(dir); err == nil {
		s.graveIDs[id.Normalized()] = true
	}
}

func (s *recursiveScan) baseline(st ledger.State) {
	s.out.activeIDs = make(map[corefs.Identity]bool)
	for _, it := range st.Items {
		if it.IsExternal() {
			continue
		}
		if it.Source == "watch" && it.WatchID == s.policy.ID {
			s.out.trackedCount++
			s.active[recursivePathKey(it.Path)] = true
			if it.Identity != nil {
				nid := it.Identity.Normalized()
				s.out.activeIDs[nid] = true
				if lifecycle.IsEmptyDirWatchItem(it) {
					s.activeEmptyDirs[nid] = it.Path
				}
			}
			continue
		}
		if it.Identity != nil {
			s.otherActiveIDs[it.Identity.Normalized()] = true
		}
		if it.IsDir && it.Path != "" {
			key := recursivePathKey(it.Path)
			if !slices.Contains(s.otherActiveDirs, key) {
				s.otherActiveDirs = append(s.otherActiveDirs, key)
			}
		}
	}
	for _, e := range st.WatchExemptions {
		if e.WatchID == s.policy.ID {
			s.exemptIDs[e.Identity.Normalized()] = true
		}
	}
	for _, e := range st.AutoExemptions {
		if s.policy.Identity != (corefs.Identity{}) && e.Identity.Serial != s.policy.Identity.Serial {
			continue
		}
		s.autoExemptIDs[e.Identity.Normalized()] = true
		if e.Snapshot == nil || e.Snapshot.Directory {
			s.hasDirAutoExempt = true
		}
	}
	s.out.hasActiveSet = true
}

func (s *recursiveScan) contextError() error {
	if s.ctx != nil {
		return s.ctx.Err()
	}
	return nil
}

func (s *recursiveScan) walk() error {
	queue := []drillNode{{abs: s.root, depth: 0}}
	for len(queue) > 0 && !s.stopped {
		node := queue[0]
		queue = queue[1:]
		if err := s.contextError(); err != nil {
			return err
		}
		entries, err := os.ReadDir(node.abs)
		if err != nil {
			s.readDirError(node, err)
			if node.depth == 0 {
				return err
			}
			continue
		}
		if node.depth > 0 && hasNestedGitEntry(entries) {
			s.withdrawActiveEmptyDir(node)
			continue
		}
		if node.depth > 0 && s.policy.EffectiveCleanEmptyDirs() {
			if s.handleEmptyDirNode(node, entries) {
				continue
			}
			if node.depth >= s.maxDepth {
				s.out.depthTruncatedCount++
				continue
			}
		}
		queue = append(queue, s.classifyDir(node, entries)...)
	}
	return s.contextError()
}

func (s *recursiveScan) readDirError(node drillNode, err error) {
	if node.depth == 0 {
		s.out.warnings = append(s.out.warnings, err)
		return
	}
	s.warn(node.rel, err)
}

func (s *recursiveScan) classifyDir(node drillNode, entries []os.DirEntry) []drillNode {
	var next []drillNode
	for _, entry := range entries {
		if !s.consumeWalkEntry(entry) {
			if s.stopped {
				break
			}
			continue
		}
		childAbs := filepath.Join(node.abs, entry.Name())
		childRel := entry.Name()
		if node.rel != "" {
			childRel = node.rel + "/" + entry.Name()
		}
		if entry.IsDir() {
			if child, ok := s.classifyDirChild(node, childAbs, childRel); ok && child != nil {
				next = append(next, *child)
			}
			continue
		}
		s.classifyFile(entry, childAbs, childRel)
	}
	return next
}

func (s *recursiveScan) consumeWalkEntry(entry os.DirEntry) bool {
	if s.stopped {
		return false
	}
	s.walked++
	if s.walked > recursiveWalkLimit {
		s.stopped = true
		return false
	}
	return !strings.EqualFold(entry.Name(), ".git") && entry.Type()&(os.ModeSymlink|os.ModeIrregular) == 0
}

func (s *recursiveScan) classifyDirChild(node drillNode, abs, rel string) (*drillNode, bool) {
	if strings.EqualFold(filepath.Base(abs), "DwnlData") || strings.EqualFold(filepath.Base(abs), ".obituary") {
		return nil, true
	}
	if s.matcher != nil {
		if rule, ok := s.matcher.MatchesDir(rel); ok {
			s.withdrawActiveEmptyDirPath(abs, fmt.Sprintf("folder %q is protected by folder policy ignore-dir", rule))
			return nil, true
		}
	}
	info, err := os.Lstat(abs)
	if err != nil || !info.IsDir() || isLinkOrReparse(info) {
		return nil, true
	}
	id, err := s.svc.FS.Identify(abs)
	if err != nil {
		s.warn(rel, err)
		return nil, true
	}
	nid := id.Normalized()
	if id.Serial != s.policy.Identity.Serial || s.isGraveyardOrProtectedDir(abs, id) || s.coveredByOtherWatch(abs, id) {
		if s.activeEmptyDirs[nid] != "" {
			s.out.withdraws = append(s.out.withdraws, watchWithdraw{path: abs, reason: lifecycle.WatchEmptyDirRepopulatedReason})
		}
		return nil, true
	}
	nextDepth := node.depth + 1
	if nextDepth >= s.maxDepth {
		if !s.policy.EffectiveCleanEmptyDirs() || nextDepth > s.maxDepth {
			s.out.depthTruncatedCount++
			return nil, true
		}
	}
	return &drillNode{abs: abs, rel: rel, depth: nextDepth, id: nid, modTime: info.ModTime().UnixNano()}, true
}

func (s *recursiveScan) withdrawActiveEmptyDir(node drillNode) {
	if s.activeEmptyDirs[node.id] != "" {
		s.out.withdraws = append(s.out.withdraws, watchWithdraw{path: node.abs, reason: lifecycle.WatchEmptyDirRepopulatedReason})
	}
}

func (s *recursiveScan) withdrawActiveEmptyDirPath(abs, reason string) {
	if len(s.activeEmptyDirs) == 0 {
		return
	}
	if id, err := s.svc.FS.Identify(abs); err == nil && s.activeEmptyDirs[id.Normalized()] != "" {
		s.out.withdraws = append(s.out.withdraws, watchWithdraw{path: abs, reason: reason})
	}
}

// handleEmptyDirNode checks INV-17.2 on a visited subdirectory. It returns true
// when the directory is a cleanable empty leaf (so no child walk is needed).
func (s *recursiveScan) handleEmptyDirNode(node drillNode, entries []os.DirEntry) bool {
	cleanable, err := s.nodeIsCleanableEmpty(node, entries)
	if err != nil {
		s.warn(node.rel, err)
		return false
	}
	if !cleanable {
		s.withdrawActiveEmptyDir(node)
		return false
	}
	if s.active[recursivePathKey(node.abs)] || s.out.activeIDs[node.id] {
		s.tracked = append(s.tracked, node.abs)
		return true
	}
	if ledger.WatchFilterSkipReason(s.policy, node.rel, 0, true) != "" || s.insideOtherActiveDir(node.abs) {
		return true
	}
	if s.exemptIDs[node.id] || s.otherActiveIDs[node.id] || s.hasActivePathUnder(node.abs) {
		return true
	}
	s.candidates = append(s.candidates, recursiveCandidate{abs: node.abs, rel: node.rel, modTime: node.modTime})
	return true
}

func (s *recursiveScan) hasActivePathUnder(dir string) bool {
	key := recursivePathKey(dir)
	for activePath := range s.active {
		if pathHasDirPrefix(activePath, key) {
			return true
		}
	}
	return false
}

func (s *recursiveScan) nodeIsCleanableEmpty(node drillNode, entries []os.DirEntry) (bool, error) {
	if s.matcher != nil && (s.matcher.IsStaticAncestor(node.rel) || s.matcher.CanMatchUnder(node.rel)) {
		if s.matcher.IsStaticAncestor(node.rel) {
			return false, nil
		}
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || strings.EqualFold(name, "desktop.ini") || strings.EqualFold(name, "Icon\r") || pathutil.IsExplorerMetadata(name) || !guard.IsSystemMetadata(name) {
			return false, nil
		}
	}
	return s.svc.IsCleanableEmptyDir(&s.baselineState, s.policy, s.root, node.abs, node.rel, node.id)
}

func (s *recursiveScan) isGraveyardOrProtectedDir(abs string, id corefs.Identity) bool {
	if s.graveIDs[id.Normalized()] || s.insideGraveyardPath(abs) {
		return true
	}
	return s.isGuardProtected(abs)
}

func (s *recursiveScan) insideGraveyardPath(abs string) bool {
	key := recursivePathKey(abs)
	for _, grave := range s.graveDirs {
		if key == grave || pathHasDirPrefix(key, grave) {
			return true
		}
	}
	return false
}

func (s *recursiveScan) isGuardProtected(abs string) bool {
	if s.svc.Guard.ProtectedReason(abs) == "" {
		return false
	}
	key := recursivePathKey(abs)
	for _, ex := range s.svc.Guard.Exempt {
		exKey := recursivePathKey(ex)
		if exKey == key || pathHasDirPrefix(exKey, key) {
			return false
		}
	}
	return true
}

func (s *recursiveScan) insideOtherActiveDir(abs string) bool {
	if len(s.otherActiveDirs) == 0 {
		return false
	}
	key := recursivePathKey(abs)
	for _, dir := range s.otherActiveDirs {
		if key == dir || pathHasDirPrefix(key, dir) {
			return true
		}
	}
	return false
}

func (s *recursiveScan) coveredByOtherWatch(abs string, id corefs.Identity) bool {
	for _, other := range s.watches {
		if other.ID == s.policy.ID {
			continue
		}
		if other.Identity.Normalized() == id.Normalized() {
			return true
		}
		if isStrictDescendant(s.root, other.Path) && recursivePathContains(other.Path, abs) {
			return true
		}
	}
	for _, exclusion := range s.policy.Exclusions {
		if recursivePathContains(exclusion.Path, abs) || exclusion.Identity.Normalized() == id.Normalized() {
			return true
		}
	}
	return false
}

func (s *recursiveScan) classifyFile(entry os.DirEntry, abs, rel string) {
	base := filepath.Base(abs)
	if pathutil.IsExplorerMetadata(base) || guard.IsSystemMetadata(base) || lifecycle.IsWatchDownloadTemp(abs) {
		return
	}
	if s.isDesktop && guard.IsDesktopShortcut(base) {
		return
	}
	info, err := entry.Info()
	if err != nil {
		s.warn(rel, err)
		return
	}
	if !info.Mode().IsRegular() || isLinkOrReparse(info) || s.insideGraveyardPath(abs) || s.svc.Guard.ProtectedReason(abs) != "" {
		return
	}
	if s.active[recursivePathKey(abs)] {
		s.tracked = append(s.tracked, abs)
		return
	}
	var rawID corefs.Identity
	var normID corefs.Identity
	var identified, hasID bool
	identify := func() (corefs.Identity, corefs.Identity, bool) {
		if !identified {
			identified = true
			if id, err := s.svc.FS.Identify(abs); err == nil {
				rawID, normID, hasID = id, id.Normalized(), true
			}
		}
		return rawID, normID, hasID
	}
	if len(s.out.activeIDs) > 0 {
		if _, nid, ok := identify(); ok && s.out.activeIDs[nid] {
			s.tracked = append(s.tracked, abs)
			return
		}
	}
	if ledger.WatchFilterSkipReason(s.policy, rel, info.Size(), false) != "" || s.insideOtherActiveDir(abs) {
		return
	}
	if s.skipCandidateByIdentity(abs, identify) {
		return
	}
	s.candidates = append(s.candidates, recursiveCandidate{abs: abs, rel: rel, modTime: info.ModTime().UnixNano()})
}

func (s *recursiveScan) skipCandidateByIdentity(abs string, identify func() (corefs.Identity, corefs.Identity, bool)) bool {
	if len(s.exemptIDs) == 0 && len(s.otherActiveIDs) == 0 && len(s.autoExemptIDs) == 0 {
		return false
	}
	rawID, nid, ok := identify()
	if !ok {
		return false
	}
	if s.exemptIDs[nid] || s.otherActiveIDs[nid] {
		return true
	}
	if s.autoExemptIDs[nid] || s.hasDirAutoExempt {
		if exempt, err := s.svc.AutomaticExempt(&s.baselineState, abs, rawID); err == nil && exempt {
			return true
		}
	}
	return false
}

func (s *recursiveScan) selectCandidates() []string {
	remaining := max(0, s.capLimit-s.out.trackedCount)
	if len(s.candidates) <= remaining {
		paths := make([]string, len(s.candidates))
		for i, c := range s.candidates {
			paths[i] = c.abs
		}
		return paths
	}
	slices.SortStableFunc(s.candidates, func(a, b recursiveCandidate) int {
		if a.modTime != b.modTime {
			if a.modTime < b.modTime {
				return -1
			}
			return 1
		}
		return strings.Compare(a.rel, b.rel)
	})
	ordered := make([]string, len(s.candidates))
	for i, c := range s.candidates {
		ordered[i] = c.abs
	}
	selected, truncated := s.svc.SelectWatchOwnerEligible(s.ctx, s.policy, ordered, remaining)
	if truncated {
		s.out.truncated = true
	}
	return selected
}

func (s *recursiveScan) warn(rel string, err error) {
	s.out.warnings = append(s.out.warnings, fmt.Errorf("watch %s: %w", rel, err))
}

func hasNestedGitEntry(entries []os.DirEntry) bool {
	return slices.ContainsFunc(entries, func(entry os.DirEntry) bool {
		return strings.EqualFold(entry.Name(), ".git")
	})
}

func recursivePathKey(path string) string {
	norm := normalizeExtendedPath(filepath.Clean(path))
	if runtime.GOOS == "windows" {
		return strings.ToLower(norm)
	}
	return norm
}

func normalizeExtendedPath(p string) string {
	if len(p) >= 8 && strings.EqualFold(p[:8], `\\?\unc\`) {
		rest := p[8:]
		if !hasTrailingDotOrSpaceComponent(rest) {
			return `\\` + rest
		}
		return p
	}
	return pathutil.ComparisonPath(p)
}

func hasTrailingDotOrSpaceComponent(rest string) bool {
	for part := range strings.SplitSeq(strings.ReplaceAll(rest, "/", `\`), `\`) {
		if strings.HasSuffix(part, ".") || strings.HasSuffix(part, " ") {
			return true
		}
	}
	return false
}

func pathHasDirPrefix(path, dir string) bool {
	prefix := strings.TrimRight(dir, `\/`)
	if len(path) <= len(prefix) || !strings.HasPrefix(path, prefix) {
		return false
	}
	return path[len(prefix)] == filepath.Separator || path[len(prefix)] == '/'
}

func recursivePathContains(parent, child string) bool {
	rel, err := filepath.Rel(recursivePathKey(parent), recursivePathKey(child))
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func isStrictDescendant(parent, child string) bool {
	rel, err := filepath.Rel(recursivePathKey(parent), recursivePathKey(child))
	return err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
