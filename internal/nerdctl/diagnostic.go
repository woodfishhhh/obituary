package nerdctl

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

// Diagnostic keeps nerdctl error details bounded and gives an actionable next step.
func Diagnostic(err error) string {
	hint := "Check your containerd / Rancher Desktop installation, namespace, or active nerdctl setup."
	text := strings.ToLower(err.Error())
	switch {
	case errors.Is(err, exec.ErrNotFound), errors.Is(err, os.ErrNotExist):
		hint = "Install nerdctl (or Rancher Desktop) and ensure nerdctl is on PATH if you want nerdctl container support."
	case errors.Is(err, context.DeadlineExceeded):
		hint = "nerdctl timed out; check containerd / Rancher Desktop responsiveness and socket connectivity."
	case strings.Contains(text, "permission"), strings.Contains(text, "access is denied"), strings.Contains(text, "access denied"):
		hint = "nerdctl access denied; check rootless containerd setup or containerd socket permissions."
	}
	return err.Error() + "; " + hint
}
