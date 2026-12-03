#Requires -Version 5.1
<#
.SYNOPSIS
Builds the FileTomb Windows per-user graphical installer (.exe) with Inno Setup 6.
.EXAMPLE
./packaging/windows-installer/build-installer.ps1 -Version 2.1.0-dev -SourceDir ./build/stage -OutputDir ./dist-installer
.EXAMPLE
./packaging/windows-installer/build-installer.ps1 -Version 2.1.0 -ArchivePath ./bin/release/obituary_2.1.0_windows_amd64.zip -OutputDir ./bin/release
#>
[CmdletBinding()]
param(
    [Parameter(Mandatory = $true)]
    [ValidatePattern('^v?[0-9]+\.[0-9]+\.[0-9]+(?:[-+][0-9A-Za-z.+-]+)?$')]
    [string]$Version,

    [string]$SourceDir,

    [string]$ArchivePath,

    [string]$OutputDir = 'dist-installer',

    [string]$ISCCPath,

    [ValidateSet('github', 'mirror', 'custom')]
    [string]$DownloadSource = 'github',

    [switch]$AppendChecksum
)

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

function Resolve-ISCC {
    param([string]$Explicit)
    if ($Explicit) {
        if (-not (Test-Path -LiteralPath $Explicit -PathType Leaf)) {
            throw "Specified ISCC.exe not found: $Explicit"
        }
        return (Resolve-Path -LiteralPath $Explicit).Path
    }
    $cmd = Get-Command iscc -ErrorAction SilentlyContinue
    if ($cmd) { return $cmd.Source }
    $candidates = @(@(
        (Join-Path ${env:ProgramFiles(x86)} 'Inno Setup 6\ISCC.exe'),
        (Join-Path $env:ProgramFiles 'Inno Setup 6\ISCC.exe'),
        (Join-Path $env:LOCALAPPDATA 'Programs\Inno Setup 6\ISCC.exe')
    ) | Where-Object { $_ -and (Test-Path -LiteralPath $_ -PathType Leaf) })
    if ($candidates.Count -gt 0) {
        return $candidates[0]
    }
    throw 'Inno Setup 6 compiler (ISCC.exe) not found. Install JRSoftware.InnoSetup or pass -ISCCPath.'
}

function ConvertTo-NumericVersion {
    param([string]$CleanVersion)
    if ($CleanVersion -match '^([0-9]+)\.([0-9]+)\.([0-9]+)') {
        return "$($Matches[1]).$($Matches[2]).$($Matches[3]).0"
    }
    throw "Cannot extract numeric version from: $CleanVersion"
}

function Get-Sha256Hex {
    param([string]$Path)
    $sha = [Security.Cryptography.SHA256]::Create()
    try {
        $stream = [IO.File]::OpenRead($Path)
        try {
            return ([BitConverter]::ToString($sha.ComputeHash($stream)) -replace '-', '').ToLowerInvariant()
        }
        finally { $stream.Dispose() }
    }
    finally { $sha.Dispose() }
}

$scriptDir = Split-Path -Parent $MyInvocation.MyCommand.Path
$repoRoot = (Resolve-Path (Join-Path $scriptDir '..\..')).Path
$issFile = Join-Path $scriptDir 'filetomb.iss'
$iconFile = Join-Path $repoRoot 'internal\tray\obituary.ico'

if (-not (Test-Path -LiteralPath $issFile -PathType Leaf)) {
    throw "Missing Inno Setup script: $issFile"
}
if (-not (Test-Path -LiteralPath $iconFile -PathType Leaf)) {
    throw "Missing icon file: $iconFile"
}
if ([string]::IsNullOrWhiteSpace($SourceDir) -and [string]::IsNullOrWhiteSpace($ArchivePath)) {
    throw 'Provide either -SourceDir or -ArchivePath.'
}
if ($SourceDir -and $ArchivePath) {
    throw 'Provide either -SourceDir or -ArchivePath, not both.'
}

$cleanVersion = $Version -replace '^v', ''
$numericVersion = ConvertTo-NumericVersion $cleanVersion
$iscc = Resolve-ISCC -Explicit $ISCCPath
$resolvedOutputDir = $ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($OutputDir)
$null = New-Item -ItemType Directory -Path $resolvedOutputDir -Force

$requiredFiles = @('obit.exe', 'obitd.exe', 'obit-gui.exe', 'filetomb-shell.dll', 'LICENSE', 'README.txt')
$tempStage = Join-Path ([IO.Path]::GetTempPath()) ('filetomb-iscc-stage-' + [guid]::NewGuid().ToString('N'))
$null = New-Item -ItemType Directory -Path $tempStage -Force

try {
    if ($ArchivePath) {
        $resolvedArchive = (Resolve-Path -LiteralPath $ArchivePath).Path
        Add-Type -AssemblyName System.IO.Compression.FileSystem
        [IO.Compression.ZipFile]::ExtractToDirectory($resolvedArchive, $tempStage)
    }
    else {
        $resolvedSource = (Resolve-Path -LiteralPath $SourceDir).Path
        foreach ($name in @('obit.exe', 'obitd.exe', 'obit-gui.exe', 'filetomb-shell.dll')) {
            $src = Join-Path $resolvedSource $name
            if (Test-Path -LiteralPath $src -PathType Leaf) {
                Copy-Item -LiteralPath $src -Destination (Join-Path $tempStage $name) -Force
            }
        }
        $licenseSrc = Join-Path $resolvedSource 'LICENSE'
        if (-not (Test-Path -LiteralPath $licenseSrc -PathType Leaf)) {
            $licenseSrc = Join-Path $repoRoot 'LICENSE'
        }
        if (Test-Path -LiteralPath $licenseSrc -PathType Leaf) {
            Copy-Item -LiteralPath $licenseSrc -Destination (Join-Path $tempStage 'LICENSE') -Force
        }
        $readmeSrc = Join-Path $resolvedSource 'README.txt'
        if (-not (Test-Path -LiteralPath $readmeSrc -PathType Leaf)) {
            $readmeSrc = Join-Path $repoRoot 'packaging\README.txt'
        }
        if (Test-Path -LiteralPath $readmeSrc -PathType Leaf) {
            Copy-Item -LiteralPath $readmeSrc -Destination (Join-Path $tempStage 'README.txt') -Force
        }
    }

    $missing = @($requiredFiles | Where-Object { -not (Test-Path -LiteralPath (Join-Path $tempStage $_) -PathType Leaf) })
    if ($missing.Count -gt 0) {
        throw "Installer staging directory is missing required files: $($missing -join ', ')"
    }

    $args = @(
        "/DMyAppVersion=$cleanVersion",
        "/DMyNumericVersion=$numericVersion",
        "/DMySourceDir=$tempStage",
        "/DMyOutputDir=$resolvedOutputDir",
        "/DMyIconFile=$iconFile",
        "/DMyDownloadSource=$DownloadSource",
        $issFile
    )
    Write-Output "Compiling installer with $iscc ..."
    & $iscc @args
    if ($LASTEXITCODE -ne 0) {
        throw "ISCC.exe failed with exit code $LASTEXITCODE"
    }

    $exeName = "FileTomb-Setup-$cleanVersion-windows-amd64.exe"
    $exePath = Join-Path $resolvedOutputDir $exeName
    if (-not (Test-Path -LiteralPath $exePath -PathType Leaf)) {
        throw "Expected installer was not produced: $exePath"
    }
    $hash = Get-Sha256Hex -Path $exePath
    if ($AppendChecksum) {
        $checksumFile = Join-Path $resolvedOutputDir 'checksums.txt'
        if (Test-Path -LiteralPath $checksumFile -PathType Leaf) {
            $existing = @([IO.File]::ReadAllLines($checksumFile) | Where-Object { $_ -and ($_ -notmatch ([regex]::Escape($exeName) + '$')) })
            $lines = @($existing) + @("$hash  $exeName")
        }
        else {
            $lines = @("$hash  $exeName")
        }
        $content = ($lines -join "`n") + "`n"
        [IO.File]::WriteAllText($checksumFile, $content, [Text.UTF8Encoding]::new($false))
    }
    Write-Output "Built: $exePath"
    Write-Output "SHA-256: $hash  $exeName"
}
finally {
    if (Test-Path -LiteralPath $tempStage) {
        Remove-Item -LiteralPath $tempStage -Recurse -Force
    }
}
