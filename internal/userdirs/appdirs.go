package userdirs

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/woodfishhhh/obituary/internal/pathutil"
)

// DefaultProbeTimeout caps total time spent discovering suggested app folders
// so slow or network-backed directories never stall the settings screen.
const DefaultProbeTimeout = 1500 * time.Millisecond

const (
	maxShallowEntries              = 50_000
	maxWildcardDirsPerLevel        = 128
	maxExpandedPathsPerCandidate   = 32
	maxWildcardScanEntriesPerLevel = 512
)

// SuggestedFolder describes a discovered high-churn app receive/download
// directory that can be safely managed by FileTomb without touching chat logs.
type SuggestedFolder struct {
	ID              string `json:"id"`
	AppKey          string `json:"appKey"`
	Path            string `json:"path"`
	RecommendedDays int    `json:"recommendedDays"`
	RecommendedAge  string `json:"recommendedAge,omitempty"`
	FileCount       int    `json:"fileCount"`
	TotalBytes      int64  `json:"totalBytes"`
	AlreadyWatched  bool   `json:"alreadyWatched"`
}

type probeCandidate struct {
	baseID          string
	appKey          string
	recommendedDays int
	recommendedAge  string
	root            string
	segments        []string
	wildcardDepth   int // -1 for fixed segments, >=0 for immediate-subdir wildcard index
}

type probeFunc func(context.Context) ([]probeCandidate, error)

type statDirFunc func(context.Context, string, string) (int, int64, bool, error)

// DiscoverSuggestedFolders performs a read-only, bounded probe for known
// IM/recording download subdirectories while strictly excluding chat databases,
// account configuration, caches, and symlink/junction escapes.
func DiscoverSuggestedFolders(ctx context.Context) ([]SuggestedFolder, error) {
	return discoverSuggestedFolders(ctx, platformSuggestedCandidates, shallowFolderStats)
}

func discoverSuggestedFolders(ctx context.Context, listCandidates probeFunc, statDir statDirFunc) ([]SuggestedFolder, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, DefaultProbeTimeout)
		defer cancel()
	}
	if err := ctx.Err(); err != nil {
		return []SuggestedFolder{}, err
	}
	candidates, err := listCandidates(ctx)
	if err != nil {
		return []SuggestedFolder{}, err
	}
	return collectSuggestedFolders(ctx, candidates, statDir)
}

func collectSuggestedFolders(ctx context.Context, candidates []probeCandidate, statDir statDirFunc) ([]SuggestedFolder, error) {
	seen := make(map[string]struct{})
	var out []SuggestedFolder
	for _, c := range candidates {
		if err := ctx.Err(); err != nil {
			return assignStableSuggestedIDs(out), err
		}
		paths, err := expandCandidatePaths(ctx, c)
		if err != nil {
			return assignStableSuggestedIDs(out), err
		}
		for _, p := range paths {
			key := pathCompareKey(p)
			if _, dup := seen[key]; dup {
				continue
			}
			count, size, ok, statErr := statDir(ctx, p, c.appKey)
			if statErr != nil {
				return assignStableSuggestedIDs(out), statErr
			}
			if !ok {
				continue
			}
			seen[key] = struct{}{}
			age := c.recommendedAge
			if age == "" {
				age = "first-seen"
			}
			out = append(out, SuggestedFolder{
				ID:              c.baseID,
				AppKey:          c.appKey,
				Path:            p,
				RecommendedDays: c.recommendedDays,
				RecommendedAge:  age,
				FileCount:       count,
				TotalBytes:      size,
			})
		}
	}
	return assignStableSuggestedIDs(out), nil
}

func expandCandidatePaths(ctx context.Context, c probeCandidate) ([]string, error) {
	if c.wildcardDepth < 0 && !slices.Contains(c.segments, "*") {
		if resolved, ok := verifyOrdinaryChildChain(c.root, c.segments...); ok {
			return []string{resolved}, nil
		}
		return nil, nil
	}
	var matched []string
	err := expandWildcardSegments(ctx, c.root, nil, c.segments, &matched)
	return matched, err
}

func expandWildcardSegments(ctx context.Context, root string, prefix, remaining []string, matched *[]string) error {
	if len(*matched) >= maxExpandedPathsPerCandidate {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	starIdx := slices.Index(remaining, "*")
	if starIdx < 0 {
		segs := append(slices.Clone(prefix), remaining...)
		if resolved, ok := verifyOrdinaryChildChain(root, segs...); ok {
			*matched = append(*matched, resolved)
		}
		return nil
	}
	parentSegs := append(slices.Clone(prefix), remaining[:starIdx]...)
	parentDir := root
	if len(parentSegs) > 0 {
		var ok bool
		parentDir, ok = verifyOrdinaryChildChain(root, parentSegs...)
		if !ok {
			return nil
		}
	}
	dirs, err := readImmediateAccountDirs(ctx, parentDir)
	if err != nil {
		return err
	}
	tail := remaining[starIdx+1:]
	for _, name := range dirs {
		if len(*matched) >= maxExpandedPathsPerCandidate {
			return nil
		}
		nextPrefix := append(slices.Clone(parentSegs), name)
		if err := expandWildcardSegments(ctx, root, nextPrefix, tail, matched); err != nil {
			return err
		}
	}
	return nil
}

func readImmediateAccountDirs(ctx context.Context, parentDir string) ([]string, error) {
	f, err := os.Open(parentDir)
	if err != nil {
		return nil, nil
	}
	defer f.Close()
	var names []string
	scanned := 0
	for scanned < maxWildcardScanEntriesPerLevel && len(names) < maxWildcardDirsPerLevel {
		if err := ctx.Err(); err != nil {
			return names, err
		}
		entries, err := f.ReadDir(128)
		for _, e := range entries {
			scanned++
			if e.IsDir() && !isExcludedAccountContainer(e.Name()) {
				names = append(names, e.Name())
				if len(names) >= maxWildcardDirsPerLevel {
					break
				}
			}
		}
		if err != nil {
			break
		}
	}
	slices.Sort(names)
	return names, nil
}

func isExcludedAccountContainer(name string) bool {
	switch strings.ToLower(name) {
	case "", ".", "..", ".git", "all users", "all_users", "applet", "wmpf", "backup", "temp", "config", "default", "public", "db_storage", "nt_db", "database", "databases":
		return true
	default:
		return false
	}
}

func isMonthlyReceiveApp(appKey string) bool {
	return appKey == "wechat" || appKey == "wecom"
}

func verifyOrdinaryChildChain(root string, segments ...string) (string, bool) {
	if root == "" || len(segments) == 0 {
		return "", false
	}
	rootInfo, err := os.Stat(root)
	if err != nil || !rootInfo.IsDir() {
		return "", false
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", false
	}
	cur := filepath.Clean(root)
	for _, seg := range segments {
		if seg == "" || seg == "." || seg == ".." {
			return "", false
		}
		cur = filepath.Join(cur, seg)
		info, err := os.Lstat(cur)
		if err != nil || !info.IsDir() || isLinkOrReparse(info) {
			return "", false
		}
	}
	realTarget, err := filepath.EvalSymlinks(cur)
	if err != nil || !isStrictlyInside(realTarget, realRoot) {
		return "", false
	}
	return cur, true
}

func isStrictlyInside(child, parent string) bool {
	p := strings.TrimRight(pathCompareKey(parent), `\/`)
	c := pathCompareKey(child)
	if len(c) <= len(p)+1 || !strings.HasPrefix(c, p) {
		return false
	}
	sep := c[len(p)]
	return sep == '\\' || sep == '/'
}

func pathCompareKey(path string) string {
	key := pathutil.ComparisonPath(filepath.Clean(path))
	if runtime.GOOS == "windows" {
		return strings.ToLower(key)
	}
	return key
}

func shallowFolderStats(ctx context.Context, dir, appKey string) (int, int64, bool, error) {
	if _, gitErr := os.Lstat(filepath.Join(dir, ".git")); gitErr == nil {
		return 0, 0, false, nil
	}
	seen := 0
	count, total, monthDirs, ok, err := readTopLevelStats(ctx, dir, appKey, &seen)
	if err != nil || !ok {
		return 0, 0, false, err
	}
	if !isMonthlyReceiveApp(appKey) || len(monthDirs) == 0 {
		return count, total, true, nil
	}
	slices.Sort(monthDirs)
	for i := len(monthDirs) - 1; i >= 0 && seen < maxShallowEntries; i-- {
		subCount, subBytes, subErr := readMonthSubdirStats(ctx, dir, monthDirs[i], &seen)
		if subErr != nil {
			return count, total, true, subErr
		}
		count += subCount
		total += subBytes
	}
	return count, total, true, nil
}

func readTopLevelStats(ctx context.Context, dir, appKey string, seen *int) (int, int64, []string, bool, error) {
	f, err := os.Open(dir)
	if err != nil {
		return 0, 0, nil, false, nil
	}
	defer f.Close()
	var count int
	var total int64
	var monthDirs []string
	for *seen < maxShallowEntries {
		if err := ctx.Err(); err != nil {
			return count, total, monthDirs, false, err
		}
		entries, err := f.ReadDir(256)
		for _, e := range entries {
			*seen++
			if strings.EqualFold(e.Name(), ".git") {
				return 0, 0, nil, false, nil
			}
			if e.Type().IsRegular() {
				if info, infoErr := e.Info(); infoErr == nil {
					count++
					total += info.Size()
				}
				continue
			}
			if isMonthlyReceiveApp(appKey) && e.IsDir() && isYearMonthDir(e.Name()) {
				monthDirs = append(monthDirs, e.Name())
			}
		}
		if err != nil {
			return count, total, monthDirs, errors.Is(err, io.EOF), nil
		}
	}
	return count, total, monthDirs, true, nil
}

func readMonthSubdirStats(ctx context.Context, parent, name string, seen *int) (int, int64, error) {
	sub := filepath.Join(parent, name)
	info, err := os.Lstat(sub)
	if err != nil || !info.IsDir() || isLinkOrReparse(info) {
		return 0, 0, nil
	}
	f, err := os.Open(sub)
	if err != nil {
		return 0, 0, nil
	}
	defer f.Close()
	var count int
	var total int64
	for *seen < maxShallowEntries {
		if err := ctx.Err(); err != nil {
			return count, total, err
		}
		entries, err := f.ReadDir(256)
		for _, e := range entries {
			*seen++
			if e.Type().IsRegular() {
				if fi, infoErr := e.Info(); infoErr == nil {
					count++
					total += fi.Size()
				}
			}
		}
		if err != nil {
			return count, total, nil
		}
	}
	return count, total, nil
}

func isYearMonthDir(name string) bool {
	if len(name) != 7 || name[4] != '-' {
		return false
	}
	for i := range 7 {
		if i == 4 {
			continue
		}
		if name[i] < '0' || name[i] > '9' {
			return false
		}
	}
	month := (name[5]-'0')*10 + (name[6] - '0')
	return month >= 1 && month <= 12
}

func assignStableSuggestedIDs(items []SuggestedFolder) []SuggestedFolder {
	if len(items) == 0 {
		return []SuggestedFolder{}
	}
	used := make(map[string]bool, len(items))
	for i := range items {
		base := items[i].ID
		if !used[base] {
			used[base] = true
			continue
		}
		items[i].ID = base + "-" + shortPathHash(items[i].Path)
	}
	return items
}

func shortPathHash(path string) string {
	sum := sha256.Sum256([]byte(pathCompareKey(path)))
	return hex.EncodeToString(sum[:3])
}

func addFixedCandidate(out []probeCandidate, id, appKey string, days int, age, root string, segs ...string) []probeCandidate {
	if root == "" {
		return out
	}
	return append(out, probeCandidate{
		baseID:          id,
		appKey:          appKey,
		recommendedDays: days,
		recommendedAge:  age,
		root:            root,
		segments:        segs,
		wildcardDepth:   -1,
	})
}

func addWildcardCandidate(out []probeCandidate, id, appKey string, days int, age, root string, wildcardIdx int, segs ...string) []probeCandidate {
	if root == "" {
		return out
	}
	return append(out, probeCandidate{
		baseID:          id,
		appKey:          appKey,
		recommendedDays: days,
		recommendedAge:  age,
		root:            root,
		segments:        segs,
		wildcardDepth:   wildcardIdx,
	})
}
