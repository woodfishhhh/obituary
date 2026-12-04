package gui

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/pelletier/go-toml/v2"
	"github.com/pelletier/go-toml/v2/unstable"
	"github.com/woodfishhhh/obituary/internal/config"
)

// NotificationSettings mirrors [notifications] in config.toml for the GUI.
type NotificationSettings struct {
	Enabled          bool `json:"enabled"`
	UpcomingDigest   bool `json:"upcomingDigest"`
	AttentionAlerts  bool `json:"attentionAlerts"`
	SpaceMilestones  bool `json:"spaceMilestones"`
	SpaceMilestoneMB int  `json:"spaceMilestoneMb"`
}

func notificationSettingsFromConfig(n config.Notifications) NotificationSettings {
	return NotificationSettings{
		Enabled:          n.Enabled,
		UpcomingDigest:   n.UpcomingDigest,
		AttentionAlerts:  n.AttentionAlerts,
		SpaceMilestones:  n.SpaceMilestones,
		SpaceMilestoneMB: n.SpaceMilestoneMB,
	}
}

// SetInitialPage records the requested startup/navigation tab for the frontend.
func (a *API) SetInitialPage(page string) {
	a.mu.Lock()
	a.initialPage = page
	a.mu.Unlock()
}

// InitialPage returns the startup/navigation tab requested on launch.
func (a *API) InitialPage() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.initialPage
}

// UpdateNotifications validates and atomically persists [notifications] in
// config.toml while preserving existing comments, formatting, and other tables.
func (a *API) UpdateNotifications(next NotificationSettings) (NotificationSettings, error) {
	if next.SpaceMilestoneMB < 1 || next.SpaceMilestoneMB > config.MaxNotificationMilestoneMB {
		return NotificationSettings{}, fmt.Errorf("notifications.space_milestone_mb must be between 1 and %d", config.MaxNotificationMilestoneMB)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	path := filepath.Join(a.deps.ConfigDir, "config.toml")
	orig, existed, err := readOptionalConfigBytes(path)
	if err != nil {
		return NotificationSettings{}, err
	}
	if existed {
		if _, err := config.Parse(orig, path); err != nil {
			return NotificationSettings{}, err
		}
	}
	updated, err := applyNotificationTOML(orig, existed, path, next)
	if err != nil {
		return NotificationSettings{}, err
	}
	if err := writeFileAtomic(path, updated); err != nil {
		return NotificationSettings{}, err
	}
	cfg, err := a.readConfig()
	if err != nil {
		return NotificationSettings{}, err
	}
	return notificationSettingsFromConfig(cfg.Notifications), nil
}

func readOptionalConfigBytes(path string) ([]byte, bool, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return data, true, nil
}

func applyNotificationTOML(orig []byte, existed bool, path string, next NotificationSettings) ([]byte, error) {
	data := orig
	if !existed {
		data = []byte(config.Template)
	}
	edits := []struct{ key, val string }{
		{"enabled", strconv.FormatBool(next.Enabled)},
		{"upcoming_digest", strconv.FormatBool(next.UpcomingDigest)},
		{"attention_alerts", strconv.FormatBool(next.AttentionAlerts)},
		{"space_milestones", strconv.FormatBool(next.SpaceMilestones)},
		{"space_milestone_mb", strconv.Itoa(next.SpaceMilestoneMB)},
	}
	var err error
	for _, e := range edits {
		data, err = setTOMLKey(data, "notifications", e.key, e.val)
		if err != nil {
			return nil, err
		}
	}
	if _, err := config.Parse(data, path); err != nil {
		return nil, err
	}
	return data, nil
}

func setTOMLKey(original []byte, table, key, literal string) ([]byte, error) {
	bom := []byte("\xef\xbb\xbf")
	hasBOM := bytes.HasPrefix(original, bom)
	data := bytes.TrimPrefix(original, bom)
	ranges, insert, err := findTOMLKeyRanges(data, table, key)
	if err != nil {
		return nil, err
	}
	eol := "\n"
	if bytes.Contains(data, []byte("\r\n")) {
		eol = "\r\n"
	}
	updated, err := applyTOMLKeyEdit(data, ranges, insert, table, key, literal, eol)
	if err != nil {
		return nil, err
	}
	if hasBOM {
		return append(bytes.Clone(bom), updated...), nil
	}
	return updated, nil
}

func applyTOMLKeyEdit(data []byte, ranges []unstable.Range, insert int, table, key, literal, eol string) ([]byte, error) {
	if len(ranges) > 0 {
		out := bytes.Clone(data)
		for i := len(ranges) - 1; i >= 0; i-- {
			r := ranges[i]
			out = replaceRange(out, int(r.Offset), int(r.Offset+r.Length), literal)
		}
		return out, nil
	}
	if insert >= 0 {
		prefix := ""
		if insert > 0 && data[insert-1] != '\n' {
			prefix = eol
		}
		return replaceRange(data, insert, insert, prefix+key+" = "+literal+eol), nil
	}
	return insertMissingTOMLKey(data, table, key, literal, eol)
}

func insertMissingTOMLKey(data []byte, table, key, literal, eol string) ([]byte, error) {
	var values map[string]any
	if err := toml.Unmarshal(data, &values); err != nil {
		return nil, err
	}
	exists := false
	for name := range values {
		if strings.EqualFold(name, table) {
			exists = true
			break
		}
	}
	if !exists {
		sep := eol
		if len(data) == 0 || bytes.HasSuffix(data, []byte("\n")) {
			sep = ""
		}
		return append(bytes.Clone(data), []byte(sep+eol+"["+table+"]"+eol+key+" = "+literal+eol)...), nil
	}
	return insertRootTableKey(data, table, key, literal, eol), nil
}

func insertRootTableKey(data []byte, table, key, literal, eol string) []byte {
	p := unstable.Parser{}
	p.Reset(data)
	for p.NextExpression() {
		n := p.Expression()
		if n.Kind == unstable.Table || n.Kind == unstable.ArrayTable {
			break
		}
		if n.Kind == unstable.KeyValue && slices.Equal(nodeKeys(n), []string{table}) && n.Value().Kind == unstable.InlineTable {
			start := int(n.Value().Raw.Offset) + 1
			separator := " "
			if n.Value().Child() != nil {
				separator = ", "
			}
			return replaceRange(data, start, start, key+" = "+literal+separator)
		}
	}
	return append([]byte(table+"."+key+" = "+literal+eol), data...)
}

func findTOMLKeyRanges(data []byte, table, key string) ([]unstable.Range, int, error) {
	p := unstable.Parser{}
	p.Reset(data)
	var scope []string
	var ranges []unstable.Range
	insert := -1
	for p.NextExpression() {
		n := p.Expression()
		if n.Kind == unstable.Table || n.Kind == unstable.ArrayTable {
			scope = nodeKeys(n)
			if slices.Equal(scope, []string{table}) {
				keys := n.Key()
				keys.Next()
				insert = lineEndAfter(data, int(keys.Node().Raw.Offset))
			}
			continue
		}
		if n.Kind == unstable.KeyValue {
			ranges = append(ranges, collectMatchingValues(n, scope, []string{table, key})...)
		}
	}
	return ranges, insert, p.Error()
}

func nodeKeys(n *unstable.Node) []string {
	var keys []string
	iter := n.Key()
	for iter.Next() {
		keys = append(keys, strings.ToLower(string(iter.Node().Data)))
	}
	return keys
}

func collectMatchingValues(n *unstable.Node, prefix, want []string) []unstable.Range {
	path := append(slices.Clone(prefix), nodeKeys(n)...)
	if slices.Equal(path, want) {
		return []unstable.Range{n.Value().Raw}
	}
	var ranges []unstable.Range
	if n.Value().Kind == unstable.InlineTable {
		iter := n.Value().Children()
		for iter.Next() {
			ranges = append(ranges, collectMatchingValues(iter.Node(), path, want)...)
		}
	}
	return ranges
}

func lineEndAfter(data []byte, offset int) int {
	if n := bytes.IndexByte(data[offset:], '\n'); n >= 0 {
		return offset + n + 1
	}
	return len(data)
}

func replaceRange(data []byte, start, end int, replacement string) []byte {
	out := append(bytes.Clone(data[:start]), replacement...)
	return append(out, data[end:]...)
}

func writeFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}
