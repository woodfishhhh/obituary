package podman

import "github.com/woodfishhhh/obituary/internal/containercli"

func errorSummary(err error) string { return containercli.ErrorSummary(err) }

// Diagnostic keeps Podman error details bounded and gives an actionable next step.
func Diagnostic(err error) string {
	return containercli.Diagnostic(err, containercli.DiagnosticHints{
		Default:    "Check your Podman installation, local storage, or active Podman connection.",
		NotFound:   "Install Podman CLI and ensure podman is on PATH if you want Podman container support.",
		Timeout:    "Podman timed out; check Podman responsiveness and endpoint connectivity.",
		Permission: "Podman access denied; check rootless storage or socket permissions.",
	})
}
