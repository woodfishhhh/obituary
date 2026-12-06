//go:build (linux || darwin) && desktop

package app

import (
	"log"
	"os"
	"path/filepath"

	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
)

// NewResident returns nil without error when this user's store is served already.
func NewResident(svc *lifecycle.Service, logger *log.Logger) (*Resident, error) {
	if err := os.MkdirAll(svc.Store.Home, 0o700); err != nil {
		return nil, err
	}
	release, ok, err := ledger.TryLockExclusive(filepath.Join(svc.Store.Home, "obitd.lock"))
	if err != nil || !ok {
		return nil, err
	}
	r, err := startResidentWatcher(svc, logger, release)
	if err != nil {
		release()
		return nil, err
	}
	return r, nil
}

func beforeResidentStart(string) error    { return nil }
func afterResidentClose(*Resident, error) {}
