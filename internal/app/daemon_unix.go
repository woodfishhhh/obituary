//go:build (darwin || linux) && !desktop

package app

import (
	"fmt"
	"log"
	"sync"

	corefs "github.com/woodfishhhh/obituary/internal/core/fs"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
)

func DesktopSession() bool        { return false }
func ResidentEnabled(string) bool { return false }

func cancelPendingRestart(string) error { return nil }

func Running(string) bool { return false }
func Start(string) error {
	return fmt.Errorf("resident mode is unavailable; use obit daemon enable for a user timer: %w", corefs.ErrUnsupported)
}
func startAt(string, string) error                 { return nil }
func migrateAutostartIfOwned(string, string) error { return nil }
func Stop(string) error                            { return nil } // no resident process can be started here
func DaemonPath() (string, error)                  { return daemonPathUnix() }

// GUI actions keep compiling; the POSIX runner uses one-shot timer invocations.
type Resident struct {
	Service *lifecycle.Service
	mu      sync.Mutex
	hot     *ledger.State
	graves  *graves
}

func Serve(*lifecycle.Service, *log.Logger) error { return Start("") }

type AutostartPlan struct{ Name, Before, After string }

func (*AutostartPlan) Pending() bool { return false }
func (*AutostartPlan) Apply() error  { return corefs.ErrUnsupported }
func PlanAutostart(RunRegistry, string, string, string, bool) (*AutostartPlan, error) {
	return nil, corefs.ErrUnsupported
}
func SetAutostart(_ string, enabled bool) error {
	if !enabled {
		return nil
	}
	return fmt.Errorf("tray login startup is Windows-only: %w", corefs.ErrUnsupported)
}
func Autostart() string { return "" }
