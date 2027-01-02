package contextmenu

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"time"

	"github.com/woodfishhhh/obituary/internal/config"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"github.com/woodfishhhh/obituary/internal/i18n"
)

const notifyTimeout = 2 * time.Second

var desktopNotifyRunner = defaultDesktopNotify

func countResults(results []lifecycle.Result) (okCount, failCount int) {
	for _, r := range results {
		if r.Error != "" {
			failCount++
		} else {
			okCount++
		}
	}
	return okCount, failCount
}

func countGraveResults(results []lifecycle.GraveResult) (okCount, failCount int) {
	for _, r := range results {
		if r.Error != "" {
			failCount++
		} else {
			okCount++
		}
	}
	return okCount, failCount
}

// formatActionNotification produces a strictly desensitized count-only summary
// so notification banners never leak filenames or user directory paths.
func formatActionNotification(lang i18n.Language, action string, okCount, failCount int, runErr error) (string, string) {
	if runErr != nil && failCount == 0 {
		failCount = 1
	}
	titleKey := i18n.OperationComplete
	if failCount > 0 || runErr != nil {
		titleKey = i18n.OperationIncomplete
	}
	var body string
	switch action {
	case "1d", "7d", "30d":
		durKey := map[string]i18n.Key{"1d": i18n.OneDay, "7d": i18n.SevenDays, "30d": i18n.ThirtyDays}[action]
		body = fmt.Sprintf(lang.Text(i18n.MenuMarked), okCount, lang.Text(durKey), failCount)
	case "bury":
		body = fmt.Sprintf(lang.Text(i18n.MenuBuried), okCount, failCount)
	case "spare":
		if failCount == 0 && runErr == nil {
			body = fmt.Sprintf(lang.Text(i18n.MenuSparedClean), okCount)
		} else {
			body = fmt.Sprintf(lang.Text(i18n.MenuSpared), okCount, failCount)
		}
	case "resurrect":
		if failCount == 0 && runErr == nil {
			body = lang.Text(i18n.Resurrected)
		} else {
			body = lang.Text(i18n.NotCompleted)
		}
	case "policy":
		body = fmt.Sprintf("%s (%d/%d)", lang.Text(i18n.FolderPolicy), okCount, okCount+failCount)
	default:
		body = lang.Text(i18n.NotCompleted)
	}
	return lang.Text(titleKey), body
}

func deliverActionNotification(action string, okCount, failCount int, runErr error) {
	if desktopNotifyRunner == nil {
		return
	}
	title, body := formatActionNotification(config.UILanguage(), action, okCount, failCount, runErr)
	desktopNotifyRunner(title, body)
}

func defaultDesktopNotify(title, body string) {
	if runtime.GOOS != "darwin" || os.Getenv("OBIT_TEST_NO_UPDATE") == "1" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), notifyTimeout)
	defer cancel()
	_ = exec.CommandContext(
		ctx,
		"/usr/bin/osascript",
		"-e", "on run argv",
		"-e", "display notification (item 2 of argv) with title (item 1 of argv)",
		"-e", "end run",
		"--",
		title,
		body,
	).Run()
}
