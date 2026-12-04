//go:build windows || ((linux || darwin) && desktop)

// Windows native build, without Wails CLI, Node or a C compiler:
// CGO_ENABLED=0 go build -tags desktop,production -ldflags "-H windowsgui" -o bin/obit-gui.exe ./cmd/obit-gui
package main

import (
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/wailsapp/wails/v2"
	"github.com/woodfishhhh/obituary/internal/gui"
	"github.com/woodfishhhh/obituary/internal/userdirs"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string, output io.Writer) error {
	flags := flag.NewFlagSet("obit-gui", flag.ContinueOnError)
	smoke := flags.Bool("smoke", false, "print backend Summary as JSON without opening a window")
	onboardingFlag := flags.Bool("onboarding", false, "show the 30-second first-run onboarding wizard")
	startTray := flags.Bool("start-tray", false, "ensure the tray daemon is running on startup")
	width := flags.Int("width", 1040, "window width")
	height := flags.Int("height", 700, "window height")
	pageFlag := registerPageFlag(flags)
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected arguments: %v", flags.Args())
	}
	if *width < 600 || *height < 400 {
		return fmt.Errorf("window must be at least 600x400")
	}
	api, err := gui.Open()
	if err != nil {
		return err
	}
	api.SetInitialPage(normalizePageFlag(*pageFlag))
	if *smoke {
		summary, err := api.Summary()
		if err != nil {
			return err
		}
		return json.NewEncoder(output).Encode(summary)
	}
	configDir, err := userdirs.Config()
	if err != nil {
		return err
	}
	onboarding := newOnboarding(api, configDir, *onboardingFlag)
	opts, err := windowOptions(api, onboarding, *width, *height, *startTray)
	if err != nil {
		return err
	}
	return wails.Run(opts)
}
