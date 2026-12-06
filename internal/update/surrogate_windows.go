//go:build windows

package update

import (
	"context"
	"fmt"
	"io"
	"time"
)

const (
	// Must stay byte-identical to windows/shell-ext/src/clsid.h and AppxManifest.xml.tmpl.
	shellExtSelectionCLSID  = "{6E8C4D21-7B3A-4F91-9A52-F11E70B00001}"
	shellExtBackgroundCLSID = "{6E8C4D21-7B3A-4F91-9A52-F11E70B00002}"

	surrogateReleaseTimeout = 10 * time.Second
)

func surrogateReleaseArgv() []string {
	cmd := "$flags = @('/Processid:" + shellExtSelectionCLSID + "', '/Processid:" + shellExtBackgroundCLSID + "'); " +
		"$stopped = $false; " +
		"try { " +
		"Get-CimInstance Win32_Process -Filter \"Name='DllHost.exe'\" -ErrorAction SilentlyContinue | " +
		"Where-Object { $_.CommandLine -and ($_.CommandLine.IndexOf($flags[0], [System.StringComparison]::OrdinalIgnoreCase) -ge 0 -or $_.CommandLine.IndexOf($flags[1], [System.StringComparison]::OrdinalIgnoreCase) -ge 0) } | " +
		"ForEach-Object { Stop-Process -Id $_.ProcessId -Force -ErrorAction SilentlyContinue; $stopped = $true } " +
		"} catch {}; " +
		"if ($stopped) { Start-Sleep -Milliseconds 350 }"
	return []string{"powershell.exe", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-Command", cmd}
}

func defaultReleaseShellSurrogate(ctx context.Context, log io.Writer) {
	releaseShellSurrogateWith(ctx, log, runCommand)
}

func releaseShellSurrogateWith(ctx context.Context, log io.Writer, run runner) {
	releaseCtx, cancel := context.WithTimeout(ctx, surrogateReleaseTimeout)
	defer cancel()
	if err := run(releaseCtx, log, surrogateReleaseArgv()); err != nil && log != nil {
		fmt.Fprintf(log, "Skipping FileTomb COM surrogate release: %v\n", err)
	}
}
