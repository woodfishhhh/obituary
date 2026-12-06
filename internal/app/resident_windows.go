package app

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"golang.org/x/sys/windows"
)

func daemonMutexName(home string) (*uint16, error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, err
	}
	if real, err := filepath.EvalSymlinks(home); err == nil {
		home = real
	}
	sum := sha256.Sum256([]byte(strings.ToUpper(filepath.Clean(home))))
	return windows.UTF16PtrFromString(fmt.Sprintf(`Local\Obituary-obitd-%s-%x`, user.User.Sid.String(), sum[:16]))
}

var publishDaemonStart = func(home string) error { return writeDaemonProcess(home, false, nil) }

// NewResident returns nil without error when this user's store is served already.
func NewResident(svc *lifecycle.Service, logger *log.Logger) (r *Resident, err error) {
	if err := os.MkdirAll(svc.Store.Home, 0o700); err != nil {
		return nil, err
	}
	name, err := daemonMutexName(svc.Store.Home)
	if err != nil {
		return nil, err
	}
	// Stop may see the mutex before the process receipt exists. Keep it
	// owned until startup publishes the receipt; ownership is thread-local.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	mutex, err := windows.CreateMutex(nil, true, name)
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		windows.CloseHandle(mutex)
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() {
		windows.ReleaseMutex(mutex)
		if r == nil {
			windows.CloseHandle(mutex)
		}
	}()
	return startResidentWatcher(svc, logger, func() { windows.CloseHandle(mutex) })
}

func beforeResidentStart(home string) error {
	if err := publishDaemonStart(home); err != nil {
		return err
	}
	_ = clearStoppedSupervisionReason(home)
	return nil
}

func afterResidentClose(r *Resident, watchErr error) {
	if writeErr := writeDaemonProcess(r.Service.Store.Home, true, errors.Join(r.runErr, watchErr)); writeErr != nil {
		r.logger.Printf("shutdown receipt: %v", writeErr)
	}
}
