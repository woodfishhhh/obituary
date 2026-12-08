// Package gui exposes the same service operations as the CLI, without a window
// framework dependency. The Wails shell binds only API.
package gui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/woodfishhhh/obituary/internal/auto"
	"github.com/woodfishhhh/obituary/internal/contextmenu"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"github.com/woodfishhhh/obituary/internal/i18n"
	"github.com/woodfishhhh/obituary/internal/runkey"
	"github.com/woodfishhhh/obituary/internal/shortcut"
	"github.com/woodfishhhh/obituary/internal/update"
)

type Dependencies struct {
	Service        *lifecycle.Service
	Engine         *auto.Engine
	ConfigDir      string
	Executable     string
	Daemon         string
	ContextMenu    contextmenu.Registry
	RunKey         runkey.Registry
	Now            func() time.Time
	SystemLanguage func() string
	UpdateChecker  *update.Checker
	Shortcuts      shortcut.Codec
	Health         *HealthHooks
}

type API struct {
	deps Dependencies
	// healthMu serializes health probes and one-click repairs without blocking
	// unrelated read-only queries while a daemon starts. Always lock healthMu
	// before mu when both are needed.
	healthMu sync.Mutex
	// Wails calls methods concurrently. Serialize access to the service's
	// mutable configuration and to the one confirmation currently displayed.
	mu           sync.Mutex
	nextPlan     uint64
	plan         *pendingPlan
	configLoaded bool
	// pickFolder and pickFiles open the window's native dialogs.
	pickFolder  func() (string, error)
	pickFiles   func() ([]string, error)
	setTaskbar  func(bool) error
	initialPage string
	watchScans  *watchScanner
}

func New(deps Dependencies) (*API, error) {
	if deps.Service == nil || deps.Engine == nil || deps.Engine.Svc != deps.Service {
		return nil, fmt.Errorf("GUI requires a service and its engine")
	}
	if deps.ConfigDir == "" || deps.Executable == "" || deps.Daemon == "" || deps.ContextMenu == nil || deps.RunKey == nil {
		return nil, fmt.Errorf("GUI configuration directory, executables and registries are required")
	}
	if deps.Now == nil {
		deps.Now = time.Now
	}
	if deps.SystemLanguage == nil {
		deps.SystemLanguage = i18n.SystemLanguage
	}
	if deps.Shortcuts == nil {
		deps.Shortcuts = shortcut.Native{}
	}
	return &API{deps: deps, watchScans: newWatchScanner()}, nil
}

type Receipt struct {
	Action  string `json:"action"`
	Path    string `json:"path,omitempty"`
	Changed bool   `json:"changed"`
}

// Batch errors live alongside receipts: Wails discards the value when a Go
// error rejects a binding promise. Never lose a successful move's actual path
// just because writing its audit log (or another member of the batch) failed.
type GraveReply struct {
	Results []lifecycle.GraveResult `json:"results"`
	Error   string                  `json:"error,omitempty"`
}

type BuryReply struct {
	Results   []lifecycle.GraveResult `json:"results"`
	BuriedIDs []int64                 `json:"buriedIds"`
	Error     string                  `json:"error,omitempty"`
}

type ItemReply struct {
	Results []lifecycle.Result `json:"results"`
	Error   string             `json:"error,omitempty"`
}

// AddItemResult reports the per-path outcome of Add, preserving Guard refusal
// reasons without discarding other valid paths in the same batch.
type AddItemResult struct {
	Ref       string       `json:"ref"`
	Action    string       `json:"action,omitempty"`
	Item      *ledger.Item `json:"item,omitempty"`
	Protected bool         `json:"protected,omitempty"`
	Reason    string       `json:"reason,omitempty"`
	Error     string       `json:"error,omitempty"`
}

type AddReply struct {
	Results        []AddItemResult `json:"results"`
	AddedCount     int             `json:"addedCount"`
	ProtectedCount int             `json:"protectedCount"`
	FailedCount    int             `json:"failedCount"`
	Error          string          `json:"error,omitempty"`
}

type BuryPathsReply struct {
	Results        []lifecycle.GraveResult `json:"results"`
	BuriedIDs      []int64                 `json:"buriedIds"`
	BuriedCount    int                     `json:"buriedCount"`
	RecycledCount  int                     `json:"recycledCount"`
	ProtectedCount int                     `json:"protectedCount"`
	FailedCount    int                     `json:"failedCount"`
	Error          string                  `json:"error,omitempty"`
}

// SpaceStats separates truly reclaimed disk space (PurgedBytes) from currently
// recoverable graveyard storage (GraveBytes) and rescued items (Resurrected).
type SpaceStats struct {
	PurgedBytes int64 `json:"purgedBytes"`
	GraveBytes  int64 `json:"graveBytes"`
	GraveCount  int   `json:"graveCount"`
	Buried      int64 `json:"buried"`
	BuriedBytes int64 `json:"buriedBytes"`
	Resurrected int64 `json:"resurrected"`
}

// SetFilesPicker connects the window's native multi-file dialog. It is a
// function, not a method, so Wails does not bind it for the page.
func SetFilesPicker(a *API, pick func() ([]string, error)) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.pickFiles = pick
}

// PickFiles asks the user for one or more files; an empty slice means they cancelled.
func (a *API) PickFiles() ([]string, error) {
	a.mu.Lock()
	pick := a.pickFiles
	a.mu.Unlock()
	if pick == nil {
		return []string{}, errors.New("no file dialog in this window")
	}
	paths, err := pick()
	return list(paths), err
}

// ResetOnboarding clears the local onboarding.json completion/skip marker
// without touching any folder policies, configuration, or ledger state.
func (a *API) ResetOnboarding() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	path := filepath.Join(a.deps.ConfigDir, "onboarding.json")
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("onboarding state path is not a regular file")
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// list keeps an empty answer an empty JSON array. A nil slice marshals as
// null, and the window reads every list field as an array.
func list[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

func errorText(err error) string {
	if err != nil {
		return err.Error()
	}
	return ""
}

func requireRefs(refs []string) error {
	if len(refs) == 0 {
		return fmt.Errorf("select at least one item")
	}
	return nil
}
func (a *API) SuggestedFolders() (SuggestedFoldersReply, error) { return a.suggestedFolders() }

func (a *API) ScanSpaceRadar(opts SpaceRadarOptions) (SpaceRadarReport, error) {
	return a.scanSpaceRadar(opts)
}
