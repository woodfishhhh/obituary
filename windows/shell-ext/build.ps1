[CmdletBinding()]
param(
    [ValidateSet("auto", "msvc", "mingw")]
    [string]$Compiler = "auto",

    [ValidateSet("x64", "arm64")]
    [string]$Arch = "",

    [string]$Version = "2.0.0",

    [string]$BuildDir = "",

    [switch]$RunTests,

    [switch]$Clean
)

Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

$scriptRoot = Split-Path -Parent $MyInvocation.MyCommand.Path

if ([string]::IsNullOrWhiteSpace($Arch)) {
    $rawArch = if ([string]::IsNullOrWhiteSpace($env:PROCESSOR_ARCHITECTURE)) { "AMD64" } else { $env:PROCESSOR_ARCHITECTURE }
    $procArch = $rawArch.ToUpperInvariant()
    $Arch = if ($procArch -eq "ARM64") { "arm64" } else { "x64" }
}

function Find-Tool([string]$name, [string[]]$extraDirs = @()) {
    $cmd = Get-Command $name -ErrorAction SilentlyContinue
    if ($cmd) {
        return $cmd.Source
    }
    foreach ($dir in $extraDirs) {
        if (-not [string]::IsNullOrWhiteSpace($dir)) {
            $candidate = Join-Path $dir $name
            if (Test-Path -LiteralPath $candidate) {
                return $candidate
            }
        }
    }
    return $null
}

$mingwHints = @()
$customMingwBin = [Environment]::GetEnvironmentVariable("MINGW_BIN")
if (-not [string]::IsNullOrWhiteSpace($customMingwBin)) {
    $mingwHints += ($customMingwBin -split ';' | Where-Object { -not [string]::IsNullOrWhiteSpace($_) })
}
$mingwHints += @("C:\msys64\ucrt64\bin", "C:\mingw64\bin")

$selectedCompiler = $Compiler
if ($selectedCompiler -eq "auto") {
    if (Find-Tool "cl.exe") {
        $selectedCompiler = "msvc"
    } elseif ((Find-Tool "g++.exe" $mingwHints) -or (Find-Tool "clang++.exe" $mingwHints)) {
        $selectedCompiler = "mingw"
    } else {
        throw "No supported C++20 compiler found (checked cl.exe, g++.exe, clang++.exe)."
    }
}

if ([string]::IsNullOrWhiteSpace($BuildDir)) {
    $BuildDir = Join-Path $scriptRoot "build\$selectedCompiler-$Arch"
}

if ($Clean -and (Test-Path -LiteralPath $BuildDir)) {
    Remove-Item -LiteralPath $BuildDir -Recurse -Force
}

function To-CMakePath([string]$p) {
    return ($p -replace '\\', '/')
}

$cmakeExe = Find-Tool "cmake.exe" $mingwHints
if (-not $cmakeExe) {
    throw "cmake.exe not found in PATH or MinGW hints."
}

$ninjaExe = Find-Tool "ninja.exe" $mingwHints

$cmakeArgs = @(
    "-S", (To-CMakePath $scriptRoot),
    "-B", (To-CMakePath $BuildDir),
    "-DCMAKE_BUILD_TYPE=Release",
    "-DFILETOMB_VERSION=$Version",
    "-DFILETOMB_BUILD_TESTS=$(if ($RunTests) { 'ON' } else { 'OFF' })"
)

if ($selectedCompiler -eq "msvc") {
    if (-not (Find-Tool "cl.exe")) {
        throw "MSVC compiler cl.exe not found in PATH. Initialize the MSVC developer environment first."
    }
    if ($ninjaExe) {
        $cmakeArgs += @("-G", "Ninja", "-DCMAKE_MAKE_PROGRAM=$(To-CMakePath $ninjaExe)")
    } else {
        $cmakeArgs += @("-G", "NMake Makefiles")
    }
    $cmakeArgs += @("-DCMAKE_CXX_COMPILER=cl.exe")
} else {
    if ($Arch -eq "arm64") {
        throw "MinGW-w64 local build targets x64; use -Compiler msvc on an ARM64 or MSVC cross environment for arm64."
    }
    $cxxExe = Find-Tool "g++.exe" $mingwHints
    if (-not $cxxExe) {
        $cxxExe = Find-Tool "clang++.exe" $mingwHints
    }
    if (-not $cxxExe) {
        throw "Neither g++.exe nor clang++.exe found for MinGW-w64 build."
    }
    $rcExe = Find-Tool "windres.exe" $mingwHints
    if (-not $rcExe) {
        throw "windres.exe not found for MinGW-w64 resource compilation."
    }
    if ($ninjaExe) {
        $cmakeArgs += @("-G", "Ninja", "-DCMAKE_MAKE_PROGRAM=$(To-CMakePath $ninjaExe)")
    } else {
        $mingwMake = Find-Tool "mingw32-make.exe" $mingwHints
        if (-not $mingwMake) {
            throw "Neither ninja.exe nor mingw32-make.exe found."
        }
        $cmakeArgs += @("-G", "MinGW Makefiles", "-DCMAKE_MAKE_PROGRAM=$(To-CMakePath $mingwMake)")
    }
    $cmakeArgs += @(
        "-DCMAKE_CXX_COMPILER=$(To-CMakePath $cxxExe)",
        "-DCMAKE_RC_COMPILER=$(To-CMakePath $rcExe)"
    )
}

Write-Host "[build.ps1] Configuring ($selectedCompiler / $Arch / v$Version) -> $BuildDir"
& $cmakeExe @cmakeArgs
if ($LASTEXITCODE -ne 0) {
    exit $LASTEXITCODE
}

Write-Host "[build.ps1] Building..."
& $cmakeExe --build $BuildDir --config Release
if ($LASTEXITCODE -ne 0) {
    exit $LASTEXITCODE
}

$dllPath = Join-Path $BuildDir "filetomb-shell.dll"
if (-not (Test-Path -LiteralPath $dllPath)) {
    throw "Expected DLL artifact missing: $dllPath"
}
$dllInfo = Get-Item -LiteralPath $dllPath
Write-Host ("[build.ps1] Built {0} ({1} bytes / {2:N1} KB)" -f $dllInfo.FullName, $dllInfo.Length, ($dllInfo.Length / 1024.0))

if ($RunTests) {
    $testExe = Join-Path $BuildDir "com_contract_test.exe"
    if (-not (Test-Path -LiteralPath $testExe)) {
        throw "Expected test binary missing: $testExe"
    }
    Write-Host "[build.ps1] Running native COM contract tests..."
    & $testExe
    if ($LASTEXITCODE -ne 0) {
        exit $LASTEXITCODE
    }
}
