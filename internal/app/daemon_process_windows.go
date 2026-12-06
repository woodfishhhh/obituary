package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"golang.org/x/sys/windows"
)

type daemonProcess struct {
	PID     uint32 `json:"pid"`
	Created uint64 `json:"created"`
	Closed  bool   `json:"closed"`
	Error   string `json:"error,omitempty"`
}

var waitStartupMutex = windows.WaitForSingleObject

func waitDaemonStartup(home string, limit time.Duration) (bool, error) {
	name, err := daemonMutexName(home)
	if err != nil {
		return false, err
	}
	h, err := windows.OpenMutex(windows.SYNCHRONIZE|windows.MUTEX_MODIFY_STATE, false, name)
	if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	// Do not keep the presence mutex alive while waiting for the resident to exit.
	defer windows.CloseHandle(h)
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	status, err := waitStartupMutex(h, uint32(max(0, limit/time.Millisecond)))
	if err != nil {
		return false, err
	}
	switch status {
	case windows.WAIT_OBJECT_0:
		return true, windows.ReleaseMutex(h)
	case windows.WAIT_ABANDONED:
		return false, errors.Join(errors.New("daemon abandoned startup"), windows.ReleaseMutex(h))
	default:
		return false, errors.New("daemon did not finish startup")
	}
}

func processCreated(h windows.Handle) (uint64, error) {
	var created, exited, kernel, user windows.Filetime
	err := windows.GetProcessTimes(h, &created, &exited, &kernel, &user)
	return uint64(created.HighDateTime)<<32 | uint64(created.LowDateTime), err
}

func writeDaemonProcess(home string, closed bool, runErr error) error {
	return writeProcessReceipt(filepath.Join(home, "obitd.process.json"), closed, runErr)
}

func writeProcessReceipt(path string, closed bool, runErr error) error {
	created, err := processCreated(windows.CurrentProcess())
	if err != nil {
		return err
	}
	p := daemonProcess{PID: uint32(os.Getpid()), Created: created, Closed: closed}
	if runErr != nil {
		p.Error = runErr.Error()
	}
	data, err := json.Marshal(p)
	if err != nil {
		return err
	}
	return lifecycle.WriteMetadata(path, data)
}

func readDaemonProcess(home string) (daemonProcess, error) {
	return readProcessReceipt(filepath.Join(home, "obitd.process.json"))
}

func readProcessReceipt(path string) (daemonProcess, error) {
	var p daemonProcess
	data, err := lifecycle.ReadMetadata(path)
	if err == nil {
		err = json.Unmarshal(data, &p)
	}
	return p, err
}

// Wait and query exit status through the process handle. os.Process does not
// expose creation-time validation or a bounded wait, so use x/sys here.
// Pin before requesting stop and check creation time against PID reuse.
func daemonExitCheck(home string) (func() error, func(), error) {
	p, err := readDaemonProcess(home)
	if err != nil {
		return nil, nil, fmt.Errorf("cannot verify daemon process: %w", err)
	}
	h, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, p.PID)
	if err != nil {
		return nil, nil, err
	}
	closeHandle := func() { windows.CloseHandle(h) }
	created, err := processCreated(h)
	if err != nil {
		closeHandle()
		return nil, nil, err
	}
	if created != p.Created {
		closeHandle()
		return nil, nil, fmt.Errorf("daemon process identity changed")
	}
	return func() error { return verifyDaemonExit(home, p, h) }, closeHandle, nil
}

type daemonExitPending struct{ cause error }

func (e *daemonExitPending) Error() string { return e.cause.Error() }
func (e *daemonExitPending) Unwrap() error { return e.cause }

func waitDaemonExit(h windows.Handle) error {
	status, err := windows.WaitForSingleObject(h, uint32((10*time.Second)/time.Millisecond))
	if err != nil {
		return &daemonExitPending{err}
	}
	if status != windows.WAIT_OBJECT_0 {
		return &daemonExitPending{fmt.Errorf("daemon process did not exit")}
	}
	var code uint32
	if err := windows.GetExitCodeProcess(h, &code); err != nil {
		return err
	}
	if code != 0 {
		return fmt.Errorf("daemon exited with code %d", code)
	}
	return nil
}

func verifyDaemonExit(home string, p daemonProcess, h windows.Handle) error {
	// In-process Serve users have no separate process to wait for.
	if p.PID != uint32(os.Getpid()) {
		if err := waitDaemonExit(h); err != nil {
			return err
		}
	}
	closed, err := readDaemonProcess(home)
	if err != nil {
		return err
	}
	if closed.PID != p.PID || closed.Created != p.Created || !closed.Closed || closed.Error != "" {
		return fmt.Errorf("daemon shutdown was not confirmed: %s", closed.Error)
	}
	return nil
}

// ResidentPID returns the verified live resident PID for home when its process
// receipt exists and matches the running process's creation time.
func ResidentPID(home string) (uint32, bool) {
	p, err := residentProcessAlive(home)
	if err != nil || p.PID == 0 {
		return 0, false
	}
	return p.PID, true
}

// residentProcessAlive verifies that obitd.process.json names a live resident
// process whose creation time matches the receipt (preventing PID reuse false positives).
func residentProcessAlive(home string) (daemonProcess, error) {
	p, err := readDaemonProcess(home)
	if err != nil {
		return daemonProcess{}, err
	}
	if p.Closed {
		if p.Error != "" {
			return p, fmt.Errorf("resident exited during startup: %s", p.Error)
		}
		return p, errors.New("resident already closed")
	}
	if p.Error != "" {
		return p, fmt.Errorf("resident startup error: %s", p.Error)
	}
	if err := verifyLiveProcess(p.PID, p.Created); err != nil {
		return p, err
	}
	return p, nil
}

func verifyLiveProcess(pid uint32, wantCreated uint64) error {
	if pid == 0 {
		return errors.New("resident process receipt has empty PID")
	}
	h, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return fmt.Errorf("open resident process %d: %w", pid, err)
	}
	defer windows.CloseHandle(h)
	created, err := processCreated(h)
	if err != nil {
		return err
	}
	if created != wantCreated {
		return errors.New("resident process identity changed")
	}
	status, err := windows.WaitForSingleObject(h, 0)
	if err != nil {
		return err
	}
	if status != uint32(windows.WAIT_TIMEOUT) {
		return fmt.Errorf("resident process %d exited", pid)
	}
	return nil
}
