#Requires -Version 5.1
<#
.SYNOPSIS
Installs a FileTomb release (the latest unless -Version names one) after
mandatory SHA-256 verification.
.EXAMPLE
./install.ps1
.EXAMPLE
./install.ps1 -Version 2.0.0 -WhatIf
.EXAMPLE
./install.ps1 -Version 2.0.0 -InstallDir C:\Temp\obituary -NoPath
.EXAMPLE
./install.ps1 -Version 2.0.0 -Mirror cn
.NOTES
The installer downloads the archive, verifies its checksum, then extracts it.
Checksum verification is mandatory; there is no bypass switch.
Close FileTomb programs before upgrading. Use -Uninstall to remove this
installation and its integrations while retaining the ledger and graveyard.
BaseUrl may point to an HTTPS mirror or a loopback HTTP snapshot server.
Without BaseUrl the release comes from GitHub; when GitHub does not answer
within 10 seconds, it comes from the mainland China mirror instead. -Mirror cn
uses that mirror from the start. checksums.txt always comes from the same
place as the archive.
#>
[CmdletBinding(SupportsShouldProcess = $true, DefaultParameterSetName = 'Install')]
param(
    [Parameter(ParameterSetName = 'Install')]
    [ValidatePattern('^v?[0-9]+\.[0-9]+\.[0-9]+(?:[-+][0-9A-Za-z.+-]+)?$')]
    [string]$Version,

    [ValidateSet('amd64', 'arm64')]
    [string]$Architecture,

    [ValidateNotNullOrEmpty()]
    [string]$InstallDir = [IO.Path]::Combine($env:LOCALAPPDATA, 'Programs\obituary'),

    [uri]$BaseUrl,

    [Parameter(ParameterSetName = 'Install')]
    [ValidateSet('cn')]
    [string]$Mirror,

    [switch]$NoPath,

    [Parameter(Mandatory = $true, ParameterSetName = 'Uninstall')]
    [switch]$Uninstall,

    # Explicit destination also lets installer tests stay out of the real menu.
    [ValidateNotNullOrEmpty()]
    [string]$StartMenuDir = [Environment]::GetFolderPath('Programs')
)

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

if ([Environment]::OSVersion.Platform -ne [PlatformID]::Win32NT) {
    throw 'install.ps1 installs the Windows edition. On macOS / Linux use install.sh: https://raw.githubusercontent.com/woodfishhhh/obituary/main/install.sh'
}
# Load this engine's file, web, JSON and Add-Type cmdlets, not a parent's PSModulePath.
foreach ($module in 'Microsoft.PowerShell.Management', 'Microsoft.PowerShell.Utility') {
    Import-Module "$PSHOME/Modules/$module/$module.psd1" -ErrorAction Stop
}
if (-not $Architecture) {
    $nativeArchitecture = $env:PROCESSOR_ARCHITEW6432
    if (-not $nativeArchitecture) { $nativeArchitecture = $env:PROCESSOR_ARCHITECTURE }
    switch ($nativeArchitecture) {
        'AMD64' { $Architecture = 'amd64' }
        'ARM64' { $Architecture = 'arm64' }
        default { throw "Unsupported Windows architecture: $nativeArchitecture" }
    }
}
$Architecture = $Architecture.ToLowerInvariant()
if (-not $Uninstall -and -not $Version) {
    if ($BaseUrl) { throw '-BaseUrl needs -Version.' }
    [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
    # GitHub's API and the mirror's latest.json carry the same release record.
    $latest = @('https://cn.obituary.woodfish.site/download/latest.json')
    if (-not $Mirror) { $latest = @('https://api.github.com/repos/woodfishhhh/obituary/releases/latest') + $latest }
    # $Version keeps its ValidatePattern on every assignment, so a failed
    # lookup must not write an empty value to it.
    $found = ''
    foreach ($source in $latest) {
        try { $found = [string](Invoke-RestMethod -UseBasicParsing -Uri $source -TimeoutSec 10).tag_name } catch { $found = '' }
        if ($found -match '^v[0-9]+\.[0-9]+\.[0-9]+(?:[-+][0-9A-Za-z.+-]+)?$') { break }
        $found = ''
    }
    if (-not $found) { throw 'Could not look up the latest release; pass -Version.' }
    $Version = $found
    Write-Output "Latest release: $($Version -replace '^v', '')"
}
if (-not $Uninstall) { $Version = $Version -replace '^v', '' }
# A mirror only replaces the default source; an explicit BaseUrl is final.
$fallbackUrl = $null
$downloadSource = if ($BaseUrl) { 'custom' } elseif ($Mirror) { 'mirror' } else { 'github' }
if ($Mirror -and $BaseUrl) { throw 'Use either -Mirror or -BaseUrl, not both.' }
if (-not $BaseUrl -and -not $Uninstall) {
    $githubUrl = [uri]"https://github.com/woodfishhhh/obituary/releases/download/v$Version/"
    $mirrorUrl = [uri]"https://cn.obituary.woodfish.site/download/v$Version/"
    if ($Mirror) { $BaseUrl = $mirrorUrl } else { $BaseUrl = $githubUrl; $fallbackUrl = $mirrorUrl }
}
if (-not $Uninstall -and (-not $BaseUrl.IsAbsoluteUri -or
    ($BaseUrl.Scheme -ne 'https' -and -not ($BaseUrl.Scheme -eq 'http' -and $BaseUrl.IsLoopback)) -or
    $BaseUrl.Query -or $BaseUrl.Fragment -or $BaseUrl.UserInfo)) {
    throw 'BaseUrl must be an HTTPS directory URL (or loopback HTTP for local snapshots).'
}
$InstallDir = $ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($InstallDir)
$StartMenuDir = $ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($StartMenuDir)
# ASCII source remains readable by Windows PowerShell 5.1 without a UTF-8 BOM.
$shortcutName = ([string][char]0x6587) + ([char]0x4ef6) + ([char]0x5893) + ([char]0x7891) + ' FileTomb.lnk'
$shortcutPath = Join-Path $StartMenuDir $shortcutName
$legacyShortcutPaths = @(
    (Join-Path $StartMenuDir (([string][char]0x8ba3) + ([char]0x544a) + ' Obituary.lnk')),
    (Join-Path $StartMenuDir 'Obituary.lnk')
)
$shortcutDescription = 'FileTomb installer shortcut'
$ownedShortcutDescriptions = @($shortcutDescription, 'Obituary installer shortcut')
$receiptPath = Join-Path $InstallDir '.obituary-install.json'
$archiveName = "obituary_${Version}_windows_${Architecture}.zip"
$source = if ($BaseUrl) { $BaseUrl.AbsoluteUri.TrimEnd('/') } else { '' }
$fallback = if ($fallbackUrl) { $fallbackUrl.AbsoluteUri.TrimEnd('/') } else { '' }
$action = if ($Uninstall) { 'Run obit uninstall --yes (keep data), remove owned shortcut and installed files' } else {
    $from = if ($fallback) { "$source (or $fallback if GitHub does not answer within 10 seconds)" } else { $source }
    "Download $archiveName and checksums.txt from $from, verify SHA-256, install and create Start menu shortcut"
}
if (-not $NoPath) { $action += $(if ($Uninstall) { ', then remove the unchanged installer-owned PATH entry' } else { ', then add the directory to the user PATH' }) }
$updateNotice = 'FileTomb checks for updates at most once a day, reading only public release information. You can turn off "Check for updates automatically" in Settings or set check = false under [update] in config.toml. Privacy: https://filetomb.woodfish.site/docs/en/privacy'
if (-not $PSCmdlet.ShouldProcess($InstallDir, $action)) {
    if ($WhatIfPreference -and -not $Uninstall) { Write-Output $updateNotice }
    return
}

# Windows PowerShell 5.1's .NET APIs do not expose link counts or no-follow handles.
# Use Win32 for those checks/pins and handle deletion; System.IO.File.Move performs same-volume
# entry renames without rewriting an existing file (unlike Copy-Item -Force).
Add-Type -TypeDefinition @'
using System;
using System.Collections.Generic;
using System.ComponentModel;
using System.IO;
using System.Runtime.InteropServices;
using Microsoft.Win32.SafeHandles;
public static class ObituaryInstall {
    [StructLayout(LayoutKind.Sequential)]
    struct Info {
        public uint Attributes;
        public System.Runtime.InteropServices.ComTypes.FILETIME Creation, Access, Write;
        public uint Volume, SizeHigh, SizeLow, Links, IndexHigh, IndexLow;
    }
    [DllImport("kernel32.dll", CharSet = CharSet.Unicode, SetLastError = true)]
    static extern SafeFileHandle CreateFileW(string path, uint access, uint share,
        IntPtr security, uint disposition, uint flags, IntPtr template);
    [DllImport("kernel32.dll", SetLastError = true)]
    static extern bool GetFileInformationByHandle(SafeFileHandle handle, out Info info);
    [DllImport("kernel32.dll", SetLastError = true)]
    static extern bool SetFileInformationByHandle(SafeFileHandle handle, int kind, ref byte data, uint size);

    static void Inspect(SafeFileHandle handle, string path, bool directory) {
        Info info;
        if (!GetFileInformationByHandle(handle, out info))
            throw new Win32Exception(Marshal.GetLastWin32Error(), "Cannot inspect " + path);
        if ((info.Attributes & 0x400) != 0)
            throw new IOException("Refusing reparse point: " + path);
        if (((info.Attributes & 0x10) != 0) != directory)
            throw new IOException("Refusing unexpected file or directory: " + path);
        if (!directory && info.Links > 1)
            throw new IOException("Refusing file with multiple hard links: " + path);
    }

    public static SafeFileHandle Check(string path, bool directory) {
        // OPEN_REPARSE_POINT | BACKUP_SEMANTICS; directories deny write/delete
        // sharing so the checked chain cannot be renamed or turned into a link.
        var handle = CreateFileW(path, 0x80, directory ? 1u : 7u,
            IntPtr.Zero, 3, 0x02200000, IntPtr.Zero);
        int error = Marshal.GetLastWin32Error();
        try {
            if (handle.IsInvalid) {
                if (!directory && error == 2) { handle.Dispose(); return null; }
                throw new Win32Exception(error, "Cannot inspect " + path);
            }
            Inspect(handle, path, directory);
            return handle;
        } catch { handle.Dispose(); throw; }
    }

    // .NET Framework File.Delete reopens a name. Keep one no-write/no-delete
    // sharing handle from inspection through hashing, execution and deletion.
    // FILE_DISPOSITION_INFO is the documented Win32 handle deletion contract.
    public static FileStream PinFile(string path) {
        var handle = CreateFileW(path, 0x80010000, 1, IntPtr.Zero, 3, 0x02200000, IntPtr.Zero);
        int error = Marshal.GetLastWin32Error();
        try {
            if (handle.IsInvalid) {
                if (error == 2) { handle.Dispose(); return null; }
                throw new Win32Exception(error, "Cannot pin " + path);
            }
            Inspect(handle, path, false);
            return new FileStream(handle, FileAccess.Read);
        } catch { handle.Dispose(); throw; }
    }

    public static string Hash(FileStream stream) {
        stream.Position = 0;
        using (var hash = System.Security.Cryptography.SHA256.Create())
            return BitConverter.ToString(hash.ComputeHash(stream)).Replace("-", "");
    }

    public static string Hash(string path) {
        using (var stream = File.OpenRead(path)) return Hash(stream);
    }

    public static string Text(FileStream stream) {
        stream.Position = 0;
        using (var reader = new StreamReader(stream, System.Text.Encoding.UTF8, true, 1024, true))
            return reader.ReadToEnd();
    }

    static void Disposition(FileStream stream, bool delete) {
        byte disposition = delete ? (byte)1 : (byte)0;
        if (!SetFileInformationByHandle(stream.SafeFileHandle, 4, ref disposition, 1))
            throw new Win32Exception(Marshal.GetLastWin32Error(), "Cannot delete pinned file");
    }

    public static FileStream TryPinFile(string path, out bool busy) {
        busy = false;
        try { return PinFile(path); }
        catch (Win32Exception ex) {
            if (ex.NativeErrorCode == 5 || ex.NativeErrorCode == 32) { busy = true; return null; }
            throw;
        }
    }

    public static FileStream PinFileWithRetry(string path, int attempts, int delayMs) {
        for (int i = 0; i < attempts; i++) {
            try { return PinFile(path); }
            catch (Win32Exception ex) {
                if (i + 1 >= attempts || (ex.NativeErrorCode != 5 && ex.NativeErrorCode != 32)) throw;
                System.Threading.Thread.Sleep(delayMs);
            }
        }
        return PinFile(path);
    }

    public static void MoveWithRetry(string source, string destination, int attempts, int delayMs) {
        for (int i = 0; i < attempts; i++) {
            try { File.Move(source, destination); return; }
            catch (IOException) {
                if (i + 1 >= attempts) throw;
                System.Threading.Thread.Sleep(delayMs);
            } catch (UnauthorizedAccessException) {
                if (i + 1 >= attempts) throw;
                System.Threading.Thread.Sleep(delayMs);
            }
        }
    }

    public static void Delete(FileStream stream) {
        Disposition(stream, true);
        stream.Dispose();
    }

    public static void DeleteWithRetry(FileStream stream, int attempts, int delayMs) {
        for (int i = 0; i < attempts; i++) {
            try {
                Disposition(stream, true);
                stream.Dispose();
                return;
            } catch (Win32Exception ex) {
                if (i + 1 >= attempts || (ex.NativeErrorCode != 5 && ex.NativeErrorCode != 32)) throw;
                System.Threading.Thread.Sleep(delayMs);
            }
        }
    }

    public static void Complete(FileStream cli, FileStream receipt) {
        // Validate receipt deletion before retiring the recovery executable.
        // If the last payload refuses deletion, cancel the pending receipt
        // deletion while its same handle is still open, so retry is possible.
        Disposition(receipt, true);
        try { Disposition(cli, true); }
        catch { Disposition(receipt, false); throw; }
        cli.Dispose();
        receipt.Dispose();
    }

    public static List<SafeFileHandle> PinDirectories(string path) {
        var chain = new Stack<string>();
        for (var dir = new DirectoryInfo(path); dir != null; dir = dir.Parent)
            chain.Push(dir.FullName);
        var handles = new List<SafeFileHandle>();
        try {
            foreach (string dir in chain) {
                Directory.CreateDirectory(dir);
                handles.Add(Check(dir, true));
            }
            return handles;
        } catch {
            foreach (var handle in handles) handle.Dispose();
            throw;
        }
    }
}
'@

# WScript.Shell creates the Start Menu shortcut through the standard Windows API.
function Update-StartMenuShortcut([bool]$Remove) {
    if ($Remove) { Remove-StartMenuShortcut; return }
    $pins = [ObituaryInstall]::PinDirectories($StartMenuDir)
    # WScript.Shell cannot load or save a .lnk whose name has characters
    # outside the system ANSI code page (the Chinese name on English
    # Windows). It works on an ASCII-named copy in the same folder, which is
    # then copied into place under the real name.
    $work = Join-Path $StartMenuDir ('obituary-shortcut-' + [guid]::NewGuid().ToString('N') + '.lnk')
    try {
        $handle = [ObituaryInstall]::Check($shortcutPath, $false)
        if ($handle) { $handle.Dispose() }
        $shell = New-Object -ComObject WScript.Shell
        $target = Join-Path $InstallDir 'obit-gui.exe'
        if (Test-Path -LiteralPath $shortcutPath) {
            [IO.File]::Copy($shortcutPath, $work)
            $existing = $shell.CreateShortcut($work)
            if ($existing.TargetPath -ine $target -or $ownedShortcutDescriptions -cnotcontains $existing.Description) {
                throw "Preserving a shortcut not owned by this installation: $shortcutPath"
            }
            [IO.File]::Delete($work)
        }
        $shortcut = $shell.CreateShortcut($work)
        $shortcut.TargetPath = $target
        $shortcut.WorkingDirectory = $InstallDir
        $shortcut.IconLocation = "$target,0"
        $shortcut.Description = $shortcutDescription
        $shortcut.Save()
        [IO.File]::Copy($work, $shortcutPath, $true)
        Write-Output "Start menu shortcut: $shortcutPath"
    }
    finally {
        if (Test-Path -LiteralPath $work) { [IO.File]::Delete($work) }
        foreach ($handle in $pins) { $handle.Dispose() }
    }
    foreach ($legacy in $legacyShortcutPaths) {
        Remove-OwnedShortcut $legacy $false
    }
}

function Remove-OwnedShortcut([string]$Path, [bool]$ThrowOnForeign) {
    if (-not (Test-Path -LiteralPath $Path)) { return }
    $pins = [ObituaryInstall]::PinDirectories($StartMenuDir)
    $file = $null
    $snapshot = $null
    try {
        $file = [ObituaryInstall]::PinFile($Path)
        if (-not $file) { return }
        # WScript may open without delete sharing. Parse a private copy of the
        # pinned bytes while the original object remains locked for deletion.
        $snapshot = Join-Path ([IO.Path]::GetTempPath()) ('obituary-shortcut-' + [guid]::NewGuid().ToString('N') + '.lnk')
        $copy = [IO.File]::Open($snapshot, 'CreateNew', 'Write', 'None')
        try { $file.CopyTo($copy) } finally { $copy.Dispose() }
        $shell = New-Object -ComObject WScript.Shell
        $shortcut = $shell.CreateShortcut($snapshot)
        if ($shortcut.TargetPath -ine (Join-Path $InstallDir 'obit-gui.exe') -or
            $ownedShortcutDescriptions -cnotcontains $shortcut.Description) {
            if ($ThrowOnForeign) {
                throw "Preserving a shortcut not owned by this installation: $Path"
            }
            Write-Output "Preserving shortcut not owned by this installation: $Path"
            return
        }
        [ObituaryInstall]::Delete($file)
    }
    finally {
        if ($file) { $file.Dispose() }
        if ($snapshot) { [IO.File]::Delete($snapshot) }
        foreach ($handle in $pins) { $handle.Dispose() }
    }
}

function Remove-StartMenuShortcut {
    Remove-OwnedShortcut $shortcutPath $true
    foreach ($legacy in $legacyShortcutPaths) {
        Remove-OwnedShortcut $legacy $false
    }
}

function Read-InstallReceipt([IO.FileStream]$Stream) {
    if (-not $Stream) { throw "No installer receipt at $receiptPath; reinstall first to establish file ownership." }
    $receipt = [ObituaryInstall]::Text($Stream) | ConvertFrom-Json
    if ($receipt.owner -ne 'obituary-install-v1' -or $receipt.directory -ine $InstallDir) {
        throw "Invalid installation ownership receipt: $receiptPath"
    }
    $allowed = @('obit.exe', 'obitd.exe', 'obit-gui.exe', 'filetomb-shell.dll', 'LICENSE', 'README.txt')
    foreach ($file in $receipt.files) {
        if ($allowed -cnotcontains $file.name -or $file.sha256 -cnotmatch '^[0-9a-fA-F]{64}$') {
            throw "Invalid installed-file receipt: $receiptPath"
        }
    }
    return $receipt
}

function Update-InnoSetupDisplayVersion([string]$NewVersion, [bool]$IsInnoInstall) {
    $subKey = 'Software\Microsoft\Windows\CurrentVersion\Uninstall\{7A9B3F2E-4C1D-4E8A-9F5B-2D6C8A1E4B70}_is1'
    if ($env:OBIT_TEST_REGISTRY_ROOT) {
        if ($env:OBIT_TEST_REGISTRY_ROOT -cnotmatch '^Software\\obituary-test-[A-Za-z0-9_-]+(\\[A-Za-z0-9_-]+)*$') {
            throw "OBIT_TEST_REGISTRY_ROOT must be a disposable Software\obituary-test- key: $($env:OBIT_TEST_REGISTRY_ROOT)"
        }
        $subKey = "$($env:OBIT_TEST_REGISTRY_ROOT)\Uninstall\{7A9B3F2E-4C1D-4E8A-9F5B-2D6C8A1E4B70}_is1"
    } elseif ($env:OBIT_TEST_REGISTRY -eq '1') {
        return
    }
    $readKey = [Microsoft.Win32.Registry]::CurrentUser.OpenSubKey($subKey, $false)
    if (-not $readKey) { return }
    $shouldUpdate = $false
    try {
        $normInstall = $InstallDir.TrimEnd('\')
        $loc = ([string]$readKey.GetValue('InstallLocation', '')).TrimEnd('\')
        $appPath = ([string]$readKey.GetValue('Inno Setup: App Path', '')).TrimEnd('\')
        $shouldUpdate = ($loc -ieq $normInstall) -or ($appPath -ieq $normInstall) -or ($IsInnoInstall -and -not $loc -and -not $appPath)
    }
    finally {
        $readKey.Dispose()
    }
    if (-not $shouldUpdate) { return }
    $writeKey = [Microsoft.Win32.Registry]::CurrentUser.OpenSubKey($subKey, $true)
    if (-not $writeKey) { return }
    try {
        $writeKey.SetValue('DisplayVersion', $NewVersion, [Microsoft.Win32.RegistryValueKind]::String)
    }
    finally {
        $writeKey.Dispose()
    }
}

function Remove-InstallPath($Receipt, $OwnedNames) {
    # Old receipts cannot prove who added PATH. Changed spelling, duplicates,
    # and other programs left in the directory also require preserving it.
    if ($NoPath -or $Receipt.PSObject.Properties.Name -notcontains 'pathAdded' -or
        $Receipt.pathAdded -isnot [bool] -or -not $Receipt.pathAdded) { return }
    if ($Receipt.PSObject.Properties.Name -notcontains 'pathEntry' -or
        $Receipt.pathEntry -cne $InstallDir) { throw 'Invalid PATH ownership receipt; PATH retained.' }
    $unknown = @(Get-ChildItem -LiteralPath $InstallDir -Force | Where-Object {
        $_.Name -cne '.obituary-install.json' -and $OwnedNames -cnotcontains $_.Name
    })
    if ($unknown.Count -gt 0) { Write-Output 'Preserving PATH for other or modified files.'; return }
    $userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
    $entries = @($userPath -split ';')
    if (@($entries | Where-Object { $_ -ceq $Receipt.pathEntry }).Count -ne 1) {
        Write-Output 'Preserving PATH: the recorded entry changed or is ambiguous.'
        return
    }
    $remaining = @($entries | Where-Object { $_ -cne $Receipt.pathEntry }) -join ';'
    [Environment]::SetEnvironmentVariable('Path', $remaining, 'User')
    $env:PATH = @($env:PATH -split ';' | Where-Object { $_ -cne $Receipt.pathEntry }) -join ';'
}

function Stop-FileTombShellSurrogate {
    # Must stay byte-identical to windows/shell-ext/src/clsid.h and AppxManifest.xml.tmpl.
    $selectionFlag = '/Processid:{6E8C4D21-7B3A-4F91-9A52-F11E70B00001}'
    $backgroundFlag = '/Processid:{6E8C4D21-7B3A-4F91-9A52-F11E70B00002}'
    $stopped = $false
    try {
        Get-CimInstance Win32_Process -Filter "Name='DllHost.exe'" -ErrorAction SilentlyContinue |
            Where-Object {
                $_.CommandLine -and (
                    $_.CommandLine.IndexOf($selectionFlag, [System.StringComparison]::OrdinalIgnoreCase) -ge 0 -or
                    $_.CommandLine.IndexOf($backgroundFlag, [System.StringComparison]::OrdinalIgnoreCase) -ge 0
                )
            } |
            ForEach-Object {
                Stop-Process -Id $_.ProcessId -Force -ErrorAction SilentlyContinue
                $stopped = $true
            }
    } catch {
        # Best-effort only: non-admin or WMI errors must never block install or uninstall.
    }
    if ($stopped) { Start-Sleep -Milliseconds 350 }
}

function Uninstall-ReleaseFiles {
    if (-not (Test-Path -LiteralPath $InstallDir)) {
        Write-Output "Installation directory is absent: $InstallDir"
        return
    }
    $pins = [ObituaryInstall]::PinDirectories($InstallDir)
    $opened = [Collections.Generic.List[IO.FileStream]]::new()
    try {
        $receiptFile = [ObituaryInstall]::PinFile($receiptPath)
        if ($receiptFile) { $opened.Add($receiptFile) }
        $receipt = Read-InstallReceipt $receiptFile
        $owned = @()
        $deferredShellExt = $null
        foreach ($file in $receipt.files) {
            $path = Join-Path $InstallDir $file.name
            if ($file.name -ceq 'filetomb-shell.dll') {
                $shellBusy = $false
                $handle = [ObituaryInstall]::TryPinFile($path, [ref]$shellBusy)
                if ($shellBusy) {
                    $deferredShellExt = $file
                    continue
                }
            } else {
                $handle = [ObituaryInstall]::PinFile($path)
            }
            if (-not $handle) { continue }
            $opened.Add($handle)
            if ([ObituaryInstall]::Hash($handle) -ine $file.sha256) {
                Write-Output "Preserving modified installed file: $path"
            } else { $owned += @{ Name = $file.name; Stream = $handle } }
        }
        # Never execute a replaced obit.exe, and never delete binaries when its
        # integration cleanup failed (the remaining executable enables retry).
        if (@($owned | Where-Object { $_.Name -ceq 'obit.exe' }).Count -ne 1) { throw 'Owned obit.exe is unavailable; integrations were not removed.' }
        & (Join-Path $InstallDir 'obit.exe') uninstall --yes
        if ($LASTEXITCODE -ne 0) { throw "obit uninstall failed ($LASTEXITCODE); installation files retained." }
        if ($deferredShellExt -or @($owned | Where-Object { $_.Name -ceq 'filetomb-shell.dll' }).Count -gt 0) {
            Stop-FileTombShellSurrogate
        }
        if ($deferredShellExt) {
            $shellPath = Join-Path $InstallDir $deferredShellExt.name
            $shellHandle = [ObituaryInstall]::PinFileWithRetry($shellPath, 8, 250)
            if ($shellHandle) {
                $opened.Add($shellHandle)
                if ([ObituaryInstall]::Hash($shellHandle) -ine $deferredShellExt.sha256) {
                    Write-Output "Preserving modified installed file: $shellPath"
                } else { $owned += @{ Name = $deferredShellExt.name; Stream = $shellHandle } }
            }
        }
        Update-StartMenuShortcut $true
        Remove-InstallPath $receipt @($owned | ForEach-Object { $_.Name })
        # All files were opened with DELETE access before executing anything.
        # Keep the verified CLI until every other owned payload is removed.
        foreach ($file in @($owned | Where-Object { $_.Name -cne 'obit.exe' })) {
            if ($file.Name -ceq 'filetomb-shell.dll') {
                [ObituaryInstall]::DeleteWithRetry($file.Stream, 8, 250)
            } else {
                [ObituaryInstall]::Delete($file.Stream)
            }
        }
        $cli = @($owned | Where-Object { $_.Name -ceq 'obit.exe' })[0]
        [ObituaryInstall]::Complete($cli.Stream, $receiptFile)
    }
    finally {
        foreach ($file in $opened) { $file.Dispose() }
        foreach ($handle in $pins) { $handle.Dispose() }
    }
    if (@(Get-ChildItem -LiteralPath $InstallDir -Force).Count -eq 0) {
        [IO.Directory]::Delete($InstallDir, $false)
        Write-Output "Removed installation directory: $InstallDir"
    } else {
        Write-Output "Preserving directory containing other or modified files: $InstallDir"
    }
}

if ($Uninstall) { Uninstall-ReleaseFiles; return }

# Some routes cap each connection (about 4 Mbit/s into mainland China), so the
# archive comes as four byte ranges at once. A server that ignores ranges, a
# failed part or a wrong total size falls back to one stream; the SHA-256 check
# below covers either way.
function Get-Archive([string]$Uri, [string]$OutFile) {
    try {
        Add-Type -AssemblyName System.Net.Http
        $client = New-Object System.Net.Http.HttpClient
        $client.Timeout = [TimeSpan]::FromMinutes(10)
        try {
            $head = $client.SendAsync((New-Object System.Net.Http.HttpRequestMessage ([System.Net.Http.HttpMethod]::Head), $Uri)).GetAwaiter().GetResult()
            $size = $head.Content.Headers.ContentLength
            if (-not $head.IsSuccessStatusCode -or -not $size -or $size -lt 4MB) { throw 'the server reported no size' }
            $tasks = foreach ($i in 0..3) {
                $request = New-Object System.Net.Http.HttpRequestMessage ([System.Net.Http.HttpMethod]::Get), $Uri
                $from = [long][math]::Floor($size * $i / 4)
                $to = [long][math]::Floor($size * ($i + 1) / 4) - 1
                $request.Headers.Range = New-Object System.Net.Http.Headers.RangeHeaderValue $from, $to
                $client.SendAsync($request)
            }
            [System.Threading.Tasks.Task]::WaitAll([System.Threading.Tasks.Task[]]$tasks)
            $parts = foreach ($task in $tasks) {
                $response = $task.Result
                if ([int]$response.StatusCode -ne 206) { throw "a range request returned $([int]$response.StatusCode)" }
                , $response.Content.ReadAsByteArrayAsync().GetAwaiter().GetResult()
            }
            if (($parts | Measure-Object -Property Length -Sum).Sum -ne $size) { throw 'the parts do not add up' }
            $stream = [IO.File]::Open($OutFile, [IO.FileMode]::CreateNew)
            try { foreach ($part in $parts) { $stream.Write($part, 0, $part.Length) } } finally { $stream.Dispose() }
            return
        }
        finally { $client.Dispose() }
    }
    catch {
        if (Test-Path -LiteralPath $OutFile) { Remove-Item -LiteralPath $OutFile }
        Write-Output "Parallel download did not work ($($_.Exception.Message)); using one connection."
    }
    Invoke-WebRequest -UseBasicParsing -Uri $Uri -OutFile $OutFile
}

function Install-ReleaseFiles($Expanded, $Names) {
    $pins = [ObituaryInstall]::PinDirectories($InstallDir)
    $transaction = $null
    $removeTransaction = $false
    $saved = [Collections.Generic.List[string]]::new()
    $committed = [Collections.Generic.List[string]]::new()
    try {
        foreach ($name in $Names) {
            $handle = [ObituaryInstall]::Check((Join-Path $InstallDir $name), $false)
            if ($handle) { $handle.Dispose() }
        }
        $transaction = Join-Path $InstallDir ('.obituary-update-' + [guid]::NewGuid().ToString('N'))
        $null = New-Item -ItemType Directory -Path $transaction
        $new = Join-Path $transaction 'new'
        $old = Join-Path $transaction 'old'
        $null = New-Item -ItemType Directory -Path $new, $old
        # Prepare the whole version on the destination volume before moving any
        # old entries. Keep stable executable paths used by PATH and Explorer.
        foreach ($name in $Names) {
            [IO.File]::Copy((Join-Path $Expanded $name), (Join-Path $new $name), $false)
        }
        if ($Names -ccontains 'filetomb-shell.dll' -and (Test-Path -LiteralPath (Join-Path $InstallDir 'filetomb-shell.dll') -PathType Leaf)) {
            Stop-FileTombShellSurrogate
        }
        foreach ($name in $Names) {
            $target = Join-Path $InstallDir $name
            $handle = [ObituaryInstall]::Check($target, $false)
            if ($handle) {
                $handle.Dispose()
                if ($name -ceq 'filetomb-shell.dll') {
                    [ObituaryInstall]::MoveWithRetry($target, (Join-Path $old $name), 8, 250)
                } else {
                    [IO.File]::Move($target, (Join-Path $old $name))
                }
                $saved.Add($name)
            }
        }
        foreach ($name in $Names) {
            if ($name -ceq 'filetomb-shell.dll') {
                [ObituaryInstall]::MoveWithRetry((Join-Path $new $name), (Join-Path $InstallDir $name), 8, 250)
            } else {
                [IO.File]::Move((Join-Path $new $name), (Join-Path $InstallDir $name))
            }
            $committed.Add($name)
        }
        $removeTransaction = $true
    }
    catch {
        $failure = $_
        try {
            foreach ($name in $committed) {
                [IO.File]::Move((Join-Path $InstallDir $name), (Join-Path $new $name))
            }
            foreach ($name in $saved) {
                [IO.File]::Move((Join-Path $old $name), (Join-Path $InstallDir $name))
            }
            $removeTransaction = $true
        }
        catch {
            throw "Installation failed: $failure. Recovery files retained at ${transaction}: $_"
        }
        throw $failure
    }
    finally {
        try {
            if ($transaction -and $removeTransaction) {
                $cleaned = $false
                for ($attempt = 0; $attempt -lt 4; $attempt++) {
                    try {
                        Remove-Item -LiteralPath $transaction -Recurse -Force
                        $cleaned = $true
                        break
                    }
                    catch {
                        if ($committed.Count -ne $Names.Count -or -not ($saved -ccontains 'filetomb-shell.dll')) { throw }
                        Start-Sleep -Milliseconds 250
                    }
                }
                if (-not $cleaned) {
                    Write-Output "Previous shell extension is still in use; leftover directory can be removed after Explorer releases it: $transaction"
                }
            }
        }
        finally { foreach ($handle in $pins) { $handle.Dispose() } }
    }
}

# Only this newly created directory is ever removed, including on checksum errors.
$workDir = Join-Path ([IO.Path]::GetTempPath()) ('obituary-install-' + [guid]::NewGuid().ToString('N'))
$null = New-Item -ItemType Directory -Path $workDir
try {
    $archive = Join-Path $workDir $archiveName
    $checksums = Join-Path $workDir 'checksums.txt'
    [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
    if ($fallback) {
        try {
            Invoke-WebRequest -UseBasicParsing -Uri "$source/checksums.txt" -OutFile $checksums -TimeoutSec 10
        }
        catch {
            # An HTTP answer (404, 500...) means GitHub is reachable: report it.
            # Only no answer at all (timeout, DNS, refused) moves to the mirror.
            $answer = $_.Exception.PSObject.Properties['Response']
            if ($answer -and $answer.Value) { throw }
            Write-Output "GitHub did not answer ($($_.Exception.Message)); downloading from $fallback instead."
            $source = $fallback
            $downloadSource = 'mirror'
            Invoke-WebRequest -UseBasicParsing -Uri "$source/checksums.txt" -OutFile $checksums
        }
    } else {
        Invoke-WebRequest -UseBasicParsing -Uri "$source/checksums.txt" -OutFile $checksums
    }
    Get-Archive "$source/$archiveName" $archive

    $pattern = '^(?<Hash>[0-9a-fA-F]{64})\s+\*?' + [regex]::Escape($archiveName) + '$'
    $expected = @(foreach ($line in [IO.File]::ReadLines($checksums)) {
        if ($line -cmatch $pattern) { $Matches.Hash }
    })
    if ($expected.Count -ne 1) {
        throw "Expected exactly one SHA-256 entry for $archiveName in checksums.txt; found $($expected.Count)."
    }
    $actual = [ObituaryInstall]::Hash($archive)
    if ($actual -ine $expected[0]) {
        throw "SHA-256 mismatch for $archiveName; refusing to install."
    }
    Write-Output "SHA-256 verified: $archiveName"

    # Built-in extraction rejects paths outside its destination. Nothing from the
    # download is extracted, copied to the install directory, or executed before this point.
    $expanded = Join-Path $workDir 'expanded'
    Add-Type -AssemblyName System.IO.Compression.FileSystem
    [IO.Compression.ZipFile]::ExtractToDirectory($archive, $expanded)
    $files = @('obit.exe', 'obitd.exe', 'LICENSE', 'README.txt')
    if ($Architecture -eq 'amd64') { $files += 'obit-gui.exe' }
    foreach ($name in $files) {
        if (-not (Test-Path -LiteralPath (Join-Path $expanded $name) -PathType Leaf)) {
            throw "Release archive is missing $name; refusing to install."
        }
    }
    if (Test-Path -LiteralPath (Join-Path $expanded 'filetomb-shell.dll') -PathType Leaf) {
        $files += 'filetomb-shell.dll'
    }
    $pathAdded = $false
    $existingInstaller = $null
    # Upgrades retain a previous proven addition and existing installer metadata; a legacy receipt claims none.
    if (Test-Path -LiteralPath $receiptPath) {
        $previousFile = [ObituaryInstall]::PinFile($receiptPath)
        try {
            $previous = Read-InstallReceipt $previousFile
            $pathAdded = $previous.PSObject.Properties.Name -contains 'pathAdded' -and
                $previous.pathAdded -is [bool] -and $previous.pathAdded -and
                $previous.PSObject.Properties.Name -contains 'pathEntry' -and $previous.pathEntry -ceq $InstallDir
            if ($previous.PSObject.Properties.Name -contains 'installer' -and
                $previous.installer -is [string] -and -not [string]::IsNullOrWhiteSpace($previous.installer)) {
                $existingInstaller = $previous.installer
            }
        } finally { if ($previousFile) { $previousFile.Dispose() } }
    }
    $receipt = [ordered]@{ owner = 'obituary-install-v1' }
    if ($existingInstaller) { $receipt.installer = $existingInstaller }
    $receipt.source = $downloadSource
    $receipt.directory = $InstallDir
    $receipt.pathAdded = $pathAdded
    $receipt.pathEntry = $InstallDir
    $receipt.files = @(
        foreach ($name in $files) {
            @{ name = $name; sha256 = [ObituaryInstall]::Hash([IO.Path]::Combine($expanded, $name)) }
        }
    )
    # The receipt participates in the same pinned-directory transaction as the
    # binaries, including rollback; never rewrite it through a released path.
    [IO.File]::WriteAllText((Join-Path $expanded '.obituary-install.json'), ($receipt | ConvertTo-Json -Depth 4), [Text.UTF8Encoding]::new($false))
    Install-ReleaseFiles $expanded ($files + '.obituary-install.json')
    if ($Architecture -eq 'amd64') { Update-StartMenuShortcut $false }

    if (-not $NoPath) {
        $userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
        $alreadyPresent = @($userPath -split ';' | Where-Object {
            [Environment]::ExpandEnvironmentVariables($_.Trim().Trim('"')).TrimEnd('\') -ieq $InstallDir.TrimEnd('\')
        }).Count -gt 0
        if (-not $alreadyPresent) {
            $updatedPath = if ([string]::IsNullOrEmpty($userPath)) { $InstallDir } else { $userPath + ';' + $InstallDir }
            [Environment]::SetEnvironmentVariable('Path', $updatedPath, 'User')
            # Commit ownership only after the OS write succeeds. An interruption
            # before this receipt leaves an unclaimed PATH entry, never a false claim.
            $receipt.pathAdded = $true
            [IO.File]::WriteAllText((Join-Path $expanded '.obituary-install.json'), ($receipt | ConvertTo-Json -Depth 4), [Text.UTF8Encoding]::new($false))
            Install-ReleaseFiles $expanded @('.obituary-install.json')
        }
        if (($env:PATH -split ';') -inotcontains $InstallDir) { $env:PATH += ";$InstallDir" }
        Write-Output 'User PATH is ready. Open a new terminal to use obit.'
    }
    Update-InnoSetupDisplayVersion $Version ($existingInstaller -ceq 'inno-setup')
    Write-Output "Installed FileTomb $Version ($Architecture) in $InstallDir"
    Write-Output $updateNotice
}
finally {
    Remove-Item -LiteralPath $workDir -Recurse -Force
}
