//go:build windows

package update

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/woodfishhhh/obituary/internal/contextmenu"
	"golang.org/x/sys/windows"
)

func TestSurrogateReleaseArgvMatchesShellExtCLSIDsOnly(t *testing.T) {
	if shellExtSelectionCLSID != contextmenu.SelectionCLSID {
		t.Fatalf("selection CLSID %q != contextmenu.SelectionCLSID %q", shellExtSelectionCLSID, contextmenu.SelectionCLSID)
	}
	if shellExtBackgroundCLSID != contextmenu.BackgroundCLSID {
		t.Fatalf("background CLSID %q != contextmenu.BackgroundCLSID %q", shellExtBackgroundCLSID, contextmenu.BackgroundCLSID)
	}

	argv := surrogateReleaseArgv()
	if len(argv) < 7 || argv[0] != "powershell.exe" || argv[5] != "-Command" {
		t.Fatalf("unexpected argv: %q", argv)
	}
	script := argv[6]
	for _, want := range []string{
		"/Processid:{6E8C4D21-7B3A-4F91-9A52-F11E70B00001}",
		"/Processid:{6E8C4D21-7B3A-4F91-9A52-F11E70B00002}",
		`Name='DllHost.exe'`,
		"$_.CommandLine -and",
		"[System.StringComparison]::OrdinalIgnoreCase) -ge 0",
		"Stop-Process -Id $_.ProcessId -Force -ErrorAction SilentlyContinue",
		"try {",
		"} catch {}",
	} {
		if !strings.Contains(script, want) {
			t.Errorf("surrogate release command missing %q:\n%s", want, script)
		}
	}
	if regexp.MustCompile(`(?i)\btaskkill\b.*dllhost`).MatchString(script) {
		t.Errorf("surrogate release command must never broadly taskkill DllHost.exe: %s", script)
	}
	if regexp.MustCompile(`(?i)Stop-Process\s+-Name\s+['"]?dllhost`).MatchString(script) {
		t.Errorf("surrogate release command must never stop DllHost.exe by name alone: %s", script)
	}
}

func TestReleaseShellSurrogateWithIgnoresErrorsAndSetsDeadline(t *testing.T) {
	var gotArgv []string
	var hasDeadline bool
	var log bytes.Buffer
	releaseShellSurrogateWith(t.Context(), &log, func(ctx context.Context, _ io.Writer, argv []string) error {
		_, hasDeadline = ctx.Deadline()
		gotArgv = append([]string(nil), argv...)
		return errors.New("access denied")
	})
	if !hasDeadline {
		t.Error("expected surrogate release context to have a bounded deadline")
	}
	wantArgv := surrogateReleaseArgv()
	if strings.Join(gotArgv, "\x00") != strings.Join(wantArgv, "\x00") {
		t.Fatalf("argv=%q want %q", gotArgv, wantArgv)
	}
	if !strings.Contains(log.String(), "Skipping FileTomb COM surrogate release: access denied") {
		t.Errorf("expected non-fatal log line, got %q", log.String())
	}
}

func TestSurrogateReleasePowerShellSyntaxAndFilter(t *testing.T) {
	system, err := windows.GetSystemDirectory()
	if err != nil {
		t.Fatal(err)
	}
	ps := filepath.Join(system, "WindowsPowerShell", "v1.0", "powershell.exe")
	script := surrogateReleaseArgv()[6]

	parseCmd := exec.CommandContext(t.Context(), ps, "-NoProfile", "-NonInteractive", "-Command", `
$errors = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($env:SURROGATE_SCRIPT, [ref]$null, [ref]$errors)
if ($errors -and $errors.Count -gt 0) {
    $errors | ForEach-Object { Write-Error $_.Message }
    exit 1
}
`)
	parseCmd.Env = append(parseCmd.Environ(), "SURROGATE_SCRIPT="+script)
	if out, err := parseCmd.CombinedOutput(); err != nil {
		t.Fatalf("surrogate PowerShell syntax error: %v\n%s", err, out)
	}

	filterCmd := exec.CommandContext(t.Context(), ps, "-NoProfile", "-NonInteractive", "-Command", `
$flags = @('/Processid:{6E8C4D21-7B3A-4F91-9A52-F11E70B00001}', '/Processid:{6E8C4D21-7B3A-4F91-9A52-F11E70B00002}')
$procs = @(
    [pscustomobject]@{ ProcessId = 101; CommandLine = 'C:\WINDOWS\system32\DllHost.exe /Processid:{6E8C4D21-7B3A-4F91-9A52-F11E70B00001}' }
    [pscustomobject]@{ ProcessId = 102; CommandLine = 'C:\WINDOWS\system32\DllHost.exe /processid:{6e8c4d21-7b3a-4f91-9a52-f11e70b00001}' }
    [pscustomobject]@{ ProcessId = 103; CommandLine = 'C:\WINDOWS\system32\DllHost.exe /Processid:{6E8C4D21-7B3A-4F91-9A52-F11E70B00002}' }
    [pscustomobject]@{ ProcessId = 201; CommandLine = 'C:\WINDOWS\system32\DllHost.exe /Processid:{973D20D7-562D-44B9-B70B-5A0F49CCDF3F}' }
    [pscustomobject]@{ ProcessId = 202; CommandLine = $null }
    [pscustomobject]@{ ProcessId = 203; CommandLine = '' }
)
$matched = $procs | Where-Object { $_.CommandLine -and ($_.CommandLine.IndexOf($flags[0], [System.StringComparison]::OrdinalIgnoreCase) -ge 0 -or $_.CommandLine.IndexOf($flags[1], [System.StringComparison]::OrdinalIgnoreCase) -ge 0) } | ForEach-Object { $_.ProcessId }
($matched -join ',')
`)
	out, err := filterCmd.CombinedOutput()
	if err != nil {
		t.Fatalf("filter evaluation failed: %v\n%s", err, out)
	}
	if got := strings.TrimSpace(string(out)); got != "101,102,103" {
		t.Fatalf("matched surrogate PIDs = %q, want 101,102,103", got)
	}
}
