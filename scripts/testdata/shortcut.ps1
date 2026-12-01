param([string]$Path, [string]$ReplaceTarget, [string]$Description = 'User shortcut')
$ErrorActionPreference = 'Stop'
# WScript.Shell cannot load or save a .lnk whose name has characters outside
# the system ANSI code page (the Chinese name on English Windows), so it works
# on an ASCII-named copy and writes changes back under the real name.
$work = Join-Path ([IO.Path]::GetTempPath()) ('obit-test-shortcut-' + [guid]::NewGuid().ToString('N') + '.lnk')
try {
    if (Test-Path -LiteralPath $Path) { [IO.File]::Copy($Path, $work) }
    $shell = New-Object -ComObject WScript.Shell
    $shortcut = $shell.CreateShortcut($work)
    if ($ReplaceTarget) {
        $parent = Split-Path -Parent $Path
        if ($parent -and -not (Test-Path -LiteralPath $parent)) { $null = New-Item -ItemType Directory -Path $parent -Force }
        $shortcut.TargetPath = $ReplaceTarget
        $shortcut.Description = $Description
        $shortcut.Save()
        [IO.File]::Copy($work, $Path, $true)
    }
    @{ target = $shortcut.TargetPath; icon = $shortcut.IconLocation; workingDirectory = $shortcut.WorkingDirectory; description = $shortcut.Description } | ConvertTo-Json -Compress
}
finally {
    if (Test-Path -LiteralPath $work) { [IO.File]::Delete($work) }
}
