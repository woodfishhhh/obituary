// Command obitd is the FileTomb background process: it recycles items when
// their lifespan runs out. Build it with -ldflags=-H=windowsgui so it runs
// without a console window; `obit daemon` starts and stops it.
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"sync"

	"github.com/woodfishhhh/obituary/internal/app"
	"github.com/woodfishhhh/obituary/internal/contextmenu"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"github.com/woodfishhhh/obituary/internal/pathutil"
	"github.com/woodfishhhh/obituary/internal/tray"
	"github.com/woodfishhhh/obituary/internal/userdirs"
)

const logLimit = 1 << 20

// Subprocess tests override this at link time, keeping all test runs headless.
var defaultTray = "true"

func main() {
	home := flag.String("home", "", "data directory (default: OBIT_HOME or %LOCALAPPDATA%\\obituary)")
	configDir := flag.String("config-dir", "", "configuration directory (default: OBIT_CONFIG_DIR or %APPDATA%\\obituary)")
	once := flag.Bool("once", false, "do one round of work (reap and purge) and exit")
	menu := flag.Bool("context-menu", false, "run an explicit Explorer action and show its result")
	menuServer := flag.Bool("context-menu-server", false, "receive an Explorer selection through COM")
	menuStdin := flag.Bool("context-menu-stdin", false, "receive an Explorer selection as NUL-separated UTF-8 paths on stdin")
	withTray := flag.Bool("tray", defaultTray == "true", "show the resident tray icon")
	supervise := flag.Bool("supervise", false, "supervise the Windows login tray")
	managed := flag.Bool("managed", false, "apply the crash budget for a system-managed tray")
	usageStamp := flag.String("usage-report", "", "")
	flag.Parse()
	if err := setDirectoryOverrides(map[*string]string{home: "OBIT_HOME", configDir: "OBIT_CONFIG_DIR"}); err != nil {
		os.Exit(2)
	}
	if *usageStamp != "" {
		app.SendUsage(*usageStamp)
		return
	}
	if *menu || *menuServer || *menuStdin {
		var err error
		switch {
		case *menuStdin:
			err = contextmenu.RunFromStdin(flag.Args(), os.Stdin, contextmenu.Execute, contextmenu.Notify)
		case *menuServer:
			err = contextmenu.RunDropServer(flag.Args(), contextmenu.Execute, contextmenu.Notify)
		default:
			err = contextmenu.Run(flag.Args(), contextmenu.Execute, contextmenu.Notify)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if *supervise || *managed {
		h, err := userdirs.Data()
		if err == nil && *supervise {
			err = app.Supervise(h)
		} else if err == nil {
			err = app.ManagedTray(h, func() error { return runDaemon(false, true) })
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if err := runDaemon(*once, *withTray); err != nil {
		os.Exit(1)
	}
}

func runDaemon(once, withTray bool) error {
	svc, err := app.Open()
	if err != nil {
		return err
	}
	logger := log.New(&rotatingLog{path: filepath.Join(svc.Store.Home, "obitd.log")}, "", log.LstdFlags)
	if once {
		defer app.CheckUpdatesOnce(svc.Store.Home)
		runOnce(svc, logger)
		logger.Printf("obitd one-shot completed")
		return nil
	}
	serve := app.Serve
	if withTray {
		serve = tray.Run
	}
	if err := serve(svc, logger); err != nil {
		logger.Printf("obitd: %v", err)
		if runtime.GOOS != "windows" {
			fmt.Fprintln(os.Stderr, err)
		}
		return err
	}
	logger.Printf("obitd stopped normally")
	return nil
}

func runOnce(svc *lifecycle.Service, logger *log.Logger) {
	outcomes, purged, err := app.Tick(svc)
	for _, o := range outcomes {
		logger.Printf("once: #%d %s %s %s", o.Item.ID, o.Action, o.Path, o.Detail)
	}
	for _, r := range purged {
		logger.Printf("once: %s %s %s", r.Ref, r.Action, r.Error)
	}
	logErr := app.ProposalLogErrors(svc.Store.Home, logger, err)
	if logErr != nil {
		logger.Printf("once: %v", logErr)
	}
	if err != nil || logErr != nil {
		logger.Printf("obitd one-shot failed")
		os.Exit(1)
	}
}

func setDirectoryOverrides(overrides map[*string]string) error {
	for value, env := range overrides {
		if *value == "" {
			continue
		}
		abs, err := pathutil.Abs(*value)
		if err != nil {
			return err
		}
		os.Setenv(env, abs)
	}
	return nil
}

// rotatingLog appends to path and moves it to path.1 once it exceeds logLimit.
// Write errors are swallowed: the daemon must keep running without its log.
type rotatingLog struct {
	mu   sync.Mutex
	path string
}

func (r *rotatingLog) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := os.MkdirAll(filepath.Dir(r.path), 0o700); err != nil {
		return len(p), nil
	}
	if info, err := os.Stat(r.path); err == nil && info.Size() > logLimit {
		_ = os.Rename(r.path, r.path+".1")
	}
	f, err := os.OpenFile(r.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return len(p), nil
	}
	defer f.Close()
	_, _ = f.Write(p)
	return len(p), nil
}
