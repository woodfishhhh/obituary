package docker

import "github.com/woodfishhhh/obituary/internal/containercli"

func errorSummary(err error) string { return containercli.ErrorSummary(err) }

// Diagnostic keeps daemon details bounded and gives the user an actionable next step.
func Diagnostic(err error) string {
	return containercli.Diagnostic(err, containercli.DiagnosticHints{
		Default:    "Start Docker Desktop or the Docker daemon and check the selected endpoint.",
		NotFound:   "Install Docker CLI and ensure docker is on PATH.",
		Timeout:    "Docker timed out; check daemon responsiveness and endpoint connectivity.",
		Permission: "Docker access denied; check socket permissions and Docker Desktop access.",
	})
}
