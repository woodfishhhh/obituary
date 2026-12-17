// Package config reads config.toml from the user's configuration directory,
// with every key optional and defaults built in. `obit config --create`
// writes a commented file with those defaults.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"time"

	"github.com/pelletier/go-toml/v2"
	"github.com/woodfishhhh/obituary/internal/i18n"
	"github.com/woodfishhhh/obituary/internal/sizeunit"
	"github.com/woodfishhhh/obituary/internal/userdirs"
)

// Delete modes.
const (
	ModeGraveyard = "graveyard" // move into FileTomb's graveyard; resurrect until purged
	ModeRecycle   = "recycle"   // hand to the system Recycle Bin / Trash
)

// MaxNotificationMilestoneMB caps [notifications] space_milestone_mb at 1 TiB
// (in MiB) so shifting to bytes never overflows int64.
const MaxNotificationMilestoneMB = 1048576

// Config is the whole configuration file.
type Config struct {
	Graveyard         Graveyard         `toml:"graveyard"`
	Explorer          Explorer          `toml:"explorer"`
	Watch             Watch             `toml:"watch"`
	UI                UI                `toml:"ui"`
	Hooks             Hooks             `toml:"hooks"`
	Proposals         Proposals         `toml:"proposals"`
	Update            Update            `toml:"update"`
	Telemetry         Telemetry         `toml:"telemetry"`
	Notifications     Notifications     `toml:"notifications"`
	CodexWindowsShell string            `toml:"codex_windows_shell,omitempty"`
	AgentShells       map[string]string `toml:"agent_shells,omitempty"`
}

// WindowsShell is the owner's declaration that this agent executes locally on
// this Windows machine using the named shell, not over SSH or in a cloud runtime.
// Codex's original root key remains an alias; Parse rejects conflicting values.
func (c Config) WindowsShell(agent string) string {
	if shell := c.AgentShells[agent]; shell != "" {
		return shell
	}
	if agent == "codex" {
		return c.CodexWindowsShell
	}
	return ""
}

// Explorer controls display-only dates in desktop.ini.
type Explorer struct {
	Enabled    bool `toml:"enabled"`
	InGit      bool `toml:"in_git"`
	Everywhere bool `toml:"everywhere"`
}

// Watch controls the quiet interval before folder-policy movement.
// Use Go duration syntax, as in time.ParseDuration.
type Watch struct {
	StableWindow string `toml:"stable_window"`
	FileExpiry   string `toml:"file_expiry"`
}

func (w Watch) Stability() time.Duration {
	d, _ := time.ParseDuration(w.StableWindow) // validated by Parse
	return d
}

// Hooks controls what agents are told at session start and end.
type Hooks struct {
	SessionSummary bool `toml:"session_summary"`
	SessionCleanup bool `toml:"session_cleanup"`
}

// Proposal modes: whether automatic registration runs, and what it may do
// without asking.
const (
	ProposalsOff    = "off"    // nothing is registered automatically; only obit commands and the context menu
	ProposalsTiered = "tiered" // the agent's own files and session containers go in; the rest waits
	ProposalsAuto   = "auto"   // everything automatic registration finds goes in
	ProposalsAsk    = "ask"    // everything waits for approval
)

// Proposals controls which automatic registrations wait for the user.
type Proposals struct {
	Mode string `toml:"mode"`
}

// Update controls automatic public release checks.
type Update struct {
	Check bool `toml:"check"`
}

type Telemetry struct {
	Enabled bool `toml:"enabled"`
}

// Notifications controls gentle, rate-limited background reminders.
type Notifications struct {
	Enabled          bool `toml:"enabled"`
	UpcomingDigest   bool `toml:"upcoming_digest"`
	AttentionAlerts  bool `toml:"attention_alerts"`
	SpaceMilestones  bool `toml:"space_milestones"`
	SpaceMilestoneMB int  `toml:"space_milestone_mb"`
}

// UI controls the language and display preferences shared by CLI, native desktop and the window.
type UI struct {
	Language string `toml:"language"`
	SizeUnit string `toml:"size_unit"`
	Tray     bool   `toml:"tray"`
	Taskbar  bool   `toml:"taskbar"`
}

// Graveyard controls what happens when a lifespan runs out.
type Graveyard struct {
	Mode          string `toml:"mode"`
	RetentionDays int    `toml:"retention_days"`
	MaxSize       string `toml:"max_size"`
}

// Retention is how long burials stay restorable before they are purged.
func (g Graveyard) Retention() time.Duration {
	return time.Duration(g.RetentionDays) * 24 * time.Hour
}

// MaxBytes is the configured graveyard capacity limit in bytes (0 = unlimited).
func (g Graveyard) MaxBytes() int64 {
	n, _ := ParseByteSize(g.MaxSize) // validated by Parse
	return n
}

// Default returns the built-in configuration.
func Default() Config {
	return Config{
		Graveyard:     Graveyard{Mode: ModeGraveyard, RetentionDays: 7},
		Explorer:      Explorer{Enabled: true},
		Watch:         Watch{StableWindow: "10m", FileExpiry: "quiet"},
		UI:            UI{Language: i18n.Auto, SizeUnit: string(sizeunit.MB), Tray: true, Taskbar: true},
		Update:        Update{Check: true},
		Telemetry:     Telemetry{Enabled: true},
		Hooks:         Hooks{SessionCleanup: true},
		Proposals:     Proposals{Mode: ProposalsOff},
		Notifications: Notifications{Enabled: true, UpcomingDigest: true, AttentionAlerts: true, SpaceMilestones: true, SpaceMilestoneMB: 500},
	}
}

// Template is what `obit config --create` writes.
const Template = `# FileTomb (文件墓碑) configuration. Every key is optional; these are the defaults.
# Docs: https://filetomb.woodfish.site

# Codex native Windows shell: "bash" or "powershell".
# Unset: ambiguous Windows shell commands pass through the delete guard.
# codex_windows_shell = "powershell"

[graveyard]
# What happens when a lifespan runs out:
#   "graveyard"  move it into FileTomb's graveyard (resurrect with obit resurrect)
#   "recycle"    hand it to the system Recycle Bin
mode = "graveyard"
# Days a burial stays restorable before it is purged for good.
retention_days = 7
# Maximum total size of local files in the graveyard before oldest burials are
# purged first (FIFO). Empty, "0" or "unlimited" disables the limit.
# Examples: "500MB", "5GB", "10GiB", "1024M".
max_size = ""

# A declaration confirms local execution on this Windows machine in this shell.
# Values: "bash" or "powershell"; keys are agent names used by obit hook.
# Used by codex, codebuddy, codebuddy-ide and minimax-code.
# Unset agents pass ambiguous commands through; remote payloads stay skipped.
# Codex accepts either this table or codex_windows_shell above; conflicts fail.
[agent_shells]
# codex = "powershell"
# codebuddy = "bash"
# codebuddy-ide = "powershell"
# minimax-code = "powershell"

[hooks]
# At session start, also tell the agent which items in the project expire
# within 24 hours and what was buried recently. Off by default to save tokens:
# the agent is told anyway when a tool call touches a buried path.
session_summary = false
# Once per session, when the agent is about to stop, list the files it created
# in this session that still have no lifespan and Git does not track, and ask it
# to give its scratch files a lifespan (obit mark) or bury them; deliverables
# stay. Agents that cannot be asked to continue hear it at the next session start.
session_cleanup = true

[proposals]
# Automatic registration, off by default:
#   "off"     nothing goes in by itself: only what an agent or you register
#             (obit mark / mktemp / bury, the Explorer context menu, folder
#             policies you set).
#   "tiered"  files the agent created in this session (seen by the hook) and
#             containers the session started go in directly; you are told
#             afterwards and can undo it (obit spare / extend / resurrect).
#             Anything else waits in obit proposals for your approval.
#   "auto"    everything automatic registration finds goes in directly;
#             you are told afterwards.
#   "ask"     everything waits for your approval first.
# In every mode, Git-tracked files and dependencies, build output and caches
# (node_modules, dist, __pycache__ and the like) are never registered.
mode = "off"

[update]
# Read public GitHub release metadata at most once per day; no usage data is sent.
# Manual checks remain available when automatic checks are disabled.
check = true

[telemetry]
enabled = true

[watch]
# Quiet interval before moving a folder-policy child (Go duration syntax).
# Quiet time alone cannot prove a paused download is complete.
stable_window = "10m"
# macOS/Linux regular files: wait for quiet and check open files, or ask for approval.
file_expiry = "quiet" # "quiet" | "propose"

[explorer]
# Show burial dates in Explorer without changing real file names.
# By default: Downloads, Desktop (including subfolders), and folder-policy items.
enabled = true
# Label tracked items in other locations too; Git still follows in_git.
everywhere = false
# Git workspaces are excluded unless explicitly enabled here.
in_git = false

[ui]
# Language shared by CLI, native desktop and the window: "auto", "zh-CN", "zh-TW", "ja" or "en".
# auto follows OBIT_LANG, locale environment variables and the OS UI language.
language = "auto"
# File size display unit: "mb" (decimal, 1000-based: KB/MB/GB) or "mib" (binary, 1024-based: KiB/MiB/GiB).
# OBIT_SIZE_UNIT overrides this setting for a single process.
size_unit = "mb"
# Show the tray icon; background cleanup and update checks continue when hidden.
tray = true
# Show the management window in the taskbar.
taskbar = true

[notifications]
# Master switch for gentle, silent background notifications.
enabled = true
# At most once every 24h: summary of items due within the next 24 hours.
upcoming_digest = true
# Deduplicated summary when pending decisions or recovery alerts appear.
attention_alerts = true
# Celebrate newly reclaimed graveyard space every N MB (at most once per 24h).
space_milestones = true
space_milestone_mb = 500
`

// Path is the location of config.toml.
func Path() (string, error) {
	dir, err := userdirs.Config()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "config.toml"), nil
}

// Load reads config.toml over the defaults. A missing file is not an error.
func Load() (Config, error) {
	cfg := Default()
	path, err := Path()
	if err != nil {
		return cfg, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	return Parse(data, path)
}

// Parse decodes one configuration snapshot, also used by the installer before
// it plans a byte-preserving update through integrate.Apply.
func Parse(data []byte, path string) (Config, error) {
	cfg := Default()
	// A misspelled key would otherwise leave its default in force silently,
	// e.g. "retention = 30" keeps the 7-day retention.
	dec := toml.NewDecoder(bytes.NewReader(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")))).DisallowUnknownFields()
	if err := dec.Decode(&cfg); err != nil {
		var strict *toml.StrictMissingError
		if errors.As(err, &strict) {
			return Default(), unknownKeys(path, strict)
		}
		return Default(), fmt.Errorf("%s: %w", path, err)
	}
	if err := cfg.validate(path); err != nil {
		return Default(), err
	}
	return cfg, nil
}

func unknownKeys(path string, strict *toml.StrictMissingError) error {
	lines := make([]string, 0, len(strict.Errors))
	for _, e := range strict.Errors {
		row, _ := e.Position()
		key := strings.Join(e.Key(), ".")
		line := fmt.Sprintf("%s:%d: unknown key %q", path, row, key)
		if near := nearestKey(key); near != "" {
			line += fmt.Sprintf(" (did you mean %q?)", near)
		}
		lines = append(lines, line)
	}
	return errors.New(strings.Join(lines, "; "))
}

// nearestKey suggests the closest known key in the same table, if any is
// within half its own length of edits.
func nearestKey(key string) string {
	key = strings.ToLower(key)
	parent := key[:strings.LastIndex(key, ".")+1]
	best, bestDistance := "", -1
	for _, known := range knownKeys("", reflect.TypeFor[Config]()) {
		leaf, ok := strings.CutPrefix(known, parent)
		if !ok || strings.Contains(leaf, ".") {
			continue
		}
		if d := editDistance(key, known); d < len(leaf)/2 && (bestDistance < 0 || d < bestDistance) {
			best, bestDistance = known, d
		}
	}
	return best
}

// knownKeys lists every table and key Config accepts, from its toml tags.
func knownKeys(prefix string, t reflect.Type) []string {
	var keys []string
	for field := range t.Fields() {
		name, _, _ := strings.Cut(field.Tag.Get("toml"), ",")
		keys = append(keys, prefix+name)
		if field.Type.Kind() == reflect.Struct {
			keys = append(keys, knownKeys(prefix+name+".", field.Type)...)
		}
	}
	return keys
}

// editDistance is the Levenshtein distance; the standard library has none and
// cobra's copy is unexported.
func editDistance(a, b string) int {
	prev := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur := make([]int, len(b)+1)
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(b)]
}

func (c *Config) validate(path string) error {
	if !i18n.Valid(c.UI.Language) {
		return fmt.Errorf("%s: ui.language must be %q, %q, %q, %q or %q", path, i18n.Auto, i18n.Chinese, i18n.TraditionalChinese, i18n.Japanese, i18n.English)
	}
	unit, ok := sizeunit.Parse(c.UI.SizeUnit)
	if !ok {
		return fmt.Errorf("%s: ui.size_unit must be %q or %q", path, sizeunit.MB, sizeunit.MiB)
	}
	c.UI.SizeUnit = string(unit)
	if c.CodexWindowsShell != "" && c.CodexWindowsShell != "bash" && c.CodexWindowsShell != "powershell" {
		return fmt.Errorf("%s: codex_windows_shell must be %q or %q, or unset", path, "bash", "powershell")
	}
	for agent, shell := range c.AgentShells {
		if shell != "bash" && shell != "powershell" {
			return fmt.Errorf("%s: agent_shells.%s must be %q or %q", path, agent, "bash", "powershell")
		}
	}
	if shell := c.AgentShells["codex"]; shell != "" && c.CodexWindowsShell != "" && shell != c.CodexWindowsShell {
		return fmt.Errorf("%s: agent_shells.codex conflicts with codex_windows_shell", path)
	}
	if d, err := time.ParseDuration(c.Watch.StableWindow); err != nil || d <= 0 {
		return fmt.Errorf("%s: watch.stable_window must be a positive duration (for example 10m)", path)
	}
	if c.Watch.FileExpiry != "quiet" && c.Watch.FileExpiry != "propose" {
		return fmt.Errorf("%s: watch.file_expiry must be quiet or propose", path)
	}
	switch c.Proposals.Mode {
	case ProposalsOff, ProposalsTiered, ProposalsAuto, ProposalsAsk:
	default:
		return fmt.Errorf("%s: proposals.mode must be %q, %q, %q or %q, not %q", path, ProposalsOff, ProposalsTiered, ProposalsAuto, ProposalsAsk, c.Proposals.Mode)
	}
	switch c.Graveyard.Mode {
	case ModeGraveyard, ModeRecycle:
	default:
		return fmt.Errorf("%s: graveyard.mode must be %q or %q, not %q", path, ModeGraveyard, ModeRecycle, c.Graveyard.Mode)
	}
	if c.Graveyard.RetentionDays < 1 || c.Graveyard.RetentionDays > 3650 {
		return fmt.Errorf("%s: graveyard.retention_days must be between 1 and 3650", path)
	}
	if _, err := ParseByteSize(c.Graveyard.MaxSize); err != nil {
		return fmt.Errorf("%s: graveyard.max_size: %w", path, err)
	}
	if c.Notifications.SpaceMilestoneMB < 1 || c.Notifications.SpaceMilestoneMB > MaxNotificationMilestoneMB {
		return fmt.Errorf("%s: notifications.space_milestone_mb must be between 1 and %d", path, MaxNotificationMilestoneMB)
	}
	return nil
}

// Create writes the template unless a config file already exists.
func Create() (string, error) {
	path, err := Path()
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(path); err == nil {
		return path, fmt.Errorf("%s already exists", path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return path, err
	}
	return path, os.WriteFile(path, []byte(Template), 0o600)
}
