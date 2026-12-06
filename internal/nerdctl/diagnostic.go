package nerdctl

import "github.com/woodfishhhh/obituary/internal/containercli"

func errorSummary(err error) string { return containercli.ErrorSummary(err) }

// Diagnostic keeps nerdctl error details bounded and gives an actionable next step.
func Diagnostic(err error) string {
	return containercli.Diagnostic(err, containercli.DiagnosticHints{
		Default:    "Check your containerd / Rancher Desktop installation, namespace, or active nerdctl setup.",
		NotFound:   "Install nerdctl (or Rancher Desktop) and ensure nerdctl is on PATH if you want nerdctl container support.",
		Timeout:    "nerdctl timed out; check containerd / Rancher Desktop responsiveness and socket connectivity.",
		Permission: "nerdctl access denied; check rootless containerd setup or containerd socket permissions.",
	})
}
