package podman

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"unicode"
)

var terminalEscape = regexp.MustCompile(`\x1b\[[0-?]*[ -/]*[@-~]`)

func errorSummary(err error) string {
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		return ""
	}
	text := terminalEscape.ReplaceAllString(string(exit.Stderr), "")
	text = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, text)
	runes := []rune(strings.Join(strings.Fields(text), " "))
	if len(runes) > 512 {
		runes = append(runes[:512], []rune("…")...)
	}
	if len(runes) == 0 {
		return ""
	}
	return ": " + string(runes)
}

// Diagnostic keeps Podman error details bounded and gives an actionable next step.
func Diagnostic(err error) string {
	hint := "Check your Podman installation, local storage, or active Podman connection."
	text := strings.ToLower(err.Error())
	switch {
	case errors.Is(err, exec.ErrNotFound), errors.Is(err, os.ErrNotExist):
		hint = "Install Podman CLI and ensure podman is on PATH if you want Podman container support."
	case errors.Is(err, context.DeadlineExceeded):
		hint = "Podman timed out; check Podman responsiveness and endpoint connectivity."
	case strings.Contains(text, "permission"), strings.Contains(text, "access is denied"), strings.Contains(text, "access denied"):
		hint = "Podman access denied; check rootless storage or socket permissions."
	}
	return err.Error() + "; " + hint
}
