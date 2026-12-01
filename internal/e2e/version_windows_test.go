//go:build windows

package e2e_test

import (
	"os/exec"
	"strings"
	"testing"
)

// TestObitVersionPrefixUnchanged guards the B1 compatibility contract required
// by 1.x self-update verification (internal/update/apply.go expects "obit version ").
func TestObitVersionPrefixUnchanged(t *testing.T) {
	out, err := exec.Command(binaryPath(t, "obit"), "--version").CombinedOutput()
	if err != nil {
		t.Fatalf("obit --version failed: %v\n%s", err, out)
	}
	if !strings.HasPrefix(string(out), "obit version ") {
		t.Fatalf("obit --version prefix changed: got %q, want prefix %q", string(out), "obit version ")
	}
}
