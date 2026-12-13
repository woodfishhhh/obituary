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
	ctx        context.Context
	svc        *lifecycle.Service
	policy     ledger.WatchPolicy
	root       string
	out        discoveredEntries
	matcher    *ledger.WatchIgnoreMatcher
	watches    []ledger.WatchPolicy
	maxDepth   int
	capLimit   int
	active     map[string]bool
	exemptIDs  map[corefs.Identity]bool
	graveDirs  []string
	graveIDs   map[corefs.Identity]bool
	tracked    []string
	candidates []recursiveCandidate
	walked     int
	stopped    bool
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
		ctx: ctx, svc: svc, policy: p, root: root, maxDepth: p.EffectiveMaxDepth(), capLimit: p.EffectiveMaxItems(),
		active: make(map[string]bool), exemptIDs: make(map[corefs.Identity]bool), graveIDs: make(map[corefs.Identity]bool),
		watches: baseline.Watches,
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
		candidates = append(candidates, s.svc.Store.Home, filepath.Join(s.svc.Store.Home, "graveyard"))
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
	key := graveyardPathKey(dir)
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
		if it.Source != "watch" || it.WatchID != s.policy.ID || it.IsExternal() {
			continue
		}
		s.out.trackedCount++
		s.active[recursivePathKey(it.Path)] = true
		if it.Identity != nil {
			s.out.activeIDs[it.Identity.Normalized()] = true
		}
	}
	for _, e := range st.WatchExemptions {
		if e.WatchID == s.policy.ID {
			s.exemptIDs[e.Identity.Normalized()] = true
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
			continue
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
		if _, ok := s.matcher.MatchesDir(rel); ok {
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
	if id.Serial != s.policy.Identity.Serial || s.isGraveyardOrProtectedDir(abs, id) || s.coveredByOtherWatch(abs, id) {
		return nil, true
	}
	if node.depth+1 >= s.maxDepth {
		s.out.depthTruncatedCount++
		return nil, true
	}
	return &drillNode{abs: abs, rel: rel, depth: node.depth + 1}, true
}

func (s *recursiveScan) isGraveyardOrProtectedDir(abs string, id corefs.Identity) bool {
	if s.graveIDs[id.Normalized()] || s.insideGraveyardPath(abs) {
		return true
	}
	return s.isGuardProtected(abs)
}

func (s *recursiveScan) insideGraveyardPath(abs string) bool {
	key := graveyardPathKey(abs)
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
	key := graveyardPathKey(abs)
	for _, ex := range s.svc.Guard.Exempt {
		exKey := graveyardPathKey(ex)
		if exKey == key || pathHasDirPrefix(exKey, key) {
			return false
		}
	}
	return true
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
	info, err := entry.Info()
	if err != nil {
		s.warn(rel, err)
		return
	}
	if !info.Mode().IsRegular() || isLinkOrReparse(info) || s.insideGraveyardPath(abs) || s.svc.Guard.ProtectedReason(abs) != "" {
		return
	}
	key := recursivePathKey(abs)
	if s.active[key] {
		s.tracked = append(s.tracked, abs)
		return
	}
	if ledger.WatchFilterSkipReason(s.policy, rel, info.Size(), false) != "" {
		return
	}
	if len(s.exemptIDs) > 0 {
		if id, err := s.svc.FS.Identify(abs); err == nil && s.exemptIDs[id.Normalized()] {
			return
		}
	}
	s.candidates = append(s.candidates, recursiveCandidate{abs: abs, rel: rel, modTime: info.ModTime().UnixNano()})
}

func (s *recursiveScan) selectCandidates() []string {
	remaining := max(0, s.capLimit-s.out.trackedCount)
	if len(s.candidates) > remaining {
		s.out.truncated = true
		slices.SortStableFunc(s.candidates, func(a, b recursiveCandidate) int {
			if a.modTime != b.modTime {
				if a.modTime < b.modTime {
					return -1
				}
				return 1
			}
			return strings.Compare(a.rel, b.rel)
		})
		s.candidates = s.candidates[:remaining]
	}
	paths := make([]string, len(s.candidates))
	for i, c := range s.candidates {
		paths[i] = c.abs
	}
	return paths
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
		return asciiLower(norm)
	}
	return norm
}

func graveyardPathKey(path string) string {
	return strings.ToLower(normalizeExtendedPath(filepath.Clean(path)))
}

func normalizeExtendedPath(p string) string {
	if len(p) >= 8 && strings.EqualFold(p[:8], `\\?\unc\`) {
		return `\\` + p[8:]
	}
	if len(p) >= 7 && strings.HasPrefix(p, `\\?\`) && p[5] == ':' && (p[6] == '\\' || p[6] == '/') {
		return p[4:]
	}
	return pathutil.ComparisonPath(p)
}

func asciiLower(s string) string {
	var b strings.Builder
	for i := range len(s) {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			if b.Len() == 0 {
				b.Grow(len(s))
				b.WriteString(s[:i])
			}
			b.WriteByte(c + ('a' - 'A'))
		} else if b.Len() > 0 {
			b.WriteByte(c)
		}
	}
	if b.Len() == 0 {
		return s
	}
	return b.String()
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
