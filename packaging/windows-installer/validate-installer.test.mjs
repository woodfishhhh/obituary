import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { test } from 'node:test';

const dir = resolve(import.meta.dirname);
const repoRoot = resolve(dir, '..', '..');
const issPath = join(dir, 'filetomb.iss');
const zhIslPath = join(dir, 'Languages', 'ChineseSimplified.isl');
const buildScriptPath = join(dir, 'build-installer.ps1');
const clsidHeaderPath = join(repoRoot, 'windows', 'shell-ext', 'src', 'clsid.h');
const appxManifestPath = join(repoRoot, 'windows', 'shell-ext', 'manifest', 'AppxManifest.xml.tmpl');
const installPs1Path = join(repoRoot, 'packaging', 'install.ps1');
const scoopManifestPath = join(repoRoot, 'packaging', 'scoop', 'obituary.json');

test('filetomb.iss enforces per-user compatibility, full payload and safe uninstall', () => {
  const raw = readFileSync(issPath);
  assert.equal(raw[0], 0xef, 'filetomb.iss must start with UTF-8 BOM for Inno Setup Unicode safety');
  assert.equal(raw[1], 0xbb);
  assert.equal(raw[2], 0xbf);
  const text = raw.toString('utf8');

  assert.match(text, /^PrivilegesRequired=lowest$/m);
  assert.match(text, /^DefaultDirName=\{localappdata\}\\Programs\\obituary$/m);
  assert.match(text, /^OutputBaseFilename=FileTomb-Setup-\{#MyAppVersion\}-windows-amd64$/m);
  assert.match(text, /^ChangesEnvironment=yes$/m);
  assert.match(text, /^Name: "chinese"; MessagesFile: "compiler:Default\.isl,Languages\\ChineseSimplified\.isl"$/m);
  assert.match(text, /^Name: "english"; MessagesFile: "compiler:Default\.isl"$/m);

  for (const file of ['obit.exe', 'obitd.exe', 'obit-gui.exe', 'filetomb-shell.dll', 'LICENSE', 'README.txt']) {
    assert.ok(text.includes(`\\${file}"`), `missing required payload entry: ${file}`);
  }

  // [Run] must start tray only so existing users are skipped quietly while new users auto-enter onboarding.
  assert.match(text, /^Filename: "\{app\}\\obit-gui\.exe"; Parameters: "--start-tray";/m);
  assert.ok(!text.includes('--onboarding'), 'installer [Run] must not force --onboarding on upgrades');

  // Receipt must be written as UTF-8 (safe for non-ASCII Windows usernames).
  assert.ok(text.includes('.obituary-install.json'), 'installer must maintain compatible install receipt');
  assert.ok(text.includes('"owner": "obituary-install-v1"'), 'receipt must stay compatible with obit update channel detection');
  assert.ok(text.includes('Utf8Encode(Json)'), 'receipt must be encoded with Utf8Encode, not AnsiString');
  assert.ok(!text.includes('AnsiString(Json)'), 'receipt must never use local ANSI codepage');

  // PATH helper must check existence before querying so a read failure never wipes existing user PATH.
  assert.ok(text.includes("RegValueExists(HKCU, 'Environment', 'Path')"), 'AddDirToUserPath must check RegValueExists before fallback');
  assert.match(text, /if not RegQueryStringValue\(HKCU, 'Environment', 'Path', CurrentPath\) then\s+Exit;/);

  assert.ok(text.includes('uninstall --yes'), 'uninstall must invoke obit uninstall --yes while keeping user graveyard data');
  assert.ok(!text.includes('--purge-data'), 'uninstall must never pass --purge-data automatically');
});

test('ChineseSimplified.isl has UTF-8 BOM and required Chinese UI translations', () => {
  const raw = readFileSync(zhIslPath);
  assert.equal(raw[0], 0xef, 'ChineseSimplified.isl must start with UTF-8 BOM');
  assert.equal(raw[1], 0xbb);
  assert.equal(raw[2], 0xbf);
  const text = raw.toString('utf8');

  assert.match(text, /^\[LangOptions\]$/m);
  assert.match(text, /^LanguageID=\$0804$/m);
  assert.match(text, /^LanguageCodePage=0$/m);
  assert.match(text, /^\[Messages\]$/m);
  assert.ok(text.includes('安装向导'));
  assert.ok(text.includes('下一步'));
  assert.ok(text.includes('卸载'));
});

test('build-installer.ps1 writes checksums.txt as LF-only UTF-8 without BOM', () => {
  const text = readFileSync(buildScriptPath, 'utf8');
  assert.ok(text.includes('($lines -join "`n") + "`n"'), 'checksums.txt must join with LF');
  assert.ok(text.includes('[IO.File]::WriteAllText($checksumFile, $content, [Text.UTF8Encoding]::new($false))'), 'checksums.txt must use UTF-8 without BOM via WriteAllText');
  assert.ok(!text.includes('WriteAllLines($checksumFile'), 'WriteAllLines writes CRLF on Windows and breaks Linux sha256sum');
});

test('build-installer.ps1 rejects incomplete staging directory before invoking ISCC', { skip: process.platform !== 'win32' }, () => {
  const emptyDir = mkdtempSync(join(tmpdir(), 'filetomb-iscc-empty-'));
  const outDir = mkdtempSync(join(tmpdir(), 'filetomb-iscc-out-'));
  try {
    let failed = false;
    try {
      execFileSync('powershell.exe', [
        '-NoProfile',
        '-ExecutionPolicy', 'Bypass',
        '-File', buildScriptPath,
        '-Version', '2.1.0-test',
        '-SourceDir', emptyDir,
        '-OutputDir', outDir,
      ], { encoding: 'utf8', stdio: 'pipe' });
    } catch (err) {
      failed = true;
      const combined = `${err.stdout ?? ''}\n${err.stderr ?? ''}`;
      assert.match(combined, /missing required files/i);
    }
    assert.ok(failed, 'build-installer.ps1 must fail when required binaries are missing');
  } finally {
    rmSync(emptyDir, { recursive: true, force: true });
    rmSync(outDir, { recursive: true, force: true });
  }
});

test('build-installer.ps1 -AppendChecksum produces LF-only UTF-8 without BOM when appending to checksums.txt', { skip: process.platform !== 'win32' }, () => {
  const stageDir = mkdtempSync(join(tmpdir(), 'filetomb-iscc-lf-stage-'));
  const outDir = mkdtempSync(join(tmpdir(), 'filetomb-iscc-lf-out-'));
  const fakeIscc = join(stageDir, 'fake-iscc.cmd');
  const existingChecksum = '0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef  obituary_2.1.0-test_windows_amd64.zip\n';
  try {
    for (const f of ['obit.exe', 'obitd.exe', 'obit-gui.exe', 'filetomb-shell.dll', 'LICENSE', 'README.txt']) {
      writeFileSync(join(stageDir, f), f);
    }
    writeFileSync(join(outDir, 'checksums.txt'), existingChecksum, 'utf8');
    // Fake ISCC creates the expected output file so we can verify -AppendChecksum byte-for-byte.
    writeFileSync(fakeIscc, `@echo off\r\necho dummy-exe>"${join(outDir, 'FileTomb-Setup-2.1.0-test-windows-amd64.exe')}"\r\nexit /b 0\r\n`, 'ascii');

    execFileSync('powershell.exe', [
      '-NoProfile',
      '-ExecutionPolicy', 'Bypass',
      '-File', buildScriptPath,
      '-Version', '2.1.0-test',
      '-SourceDir', stageDir,
      '-OutputDir', outDir,
      '-ISCCPath', fakeIscc,
      '-AppendChecksum',
    ], { encoding: 'utf8', stdio: 'pipe' });

    const raw = readFileSync(join(outDir, 'checksums.txt'));
    assert.ok(!(raw[0] === 0xef && raw[1] === 0xbb && raw[2] === 0xbf), 'checksums.txt must not have UTF-8 BOM');
    assert.ok(!raw.includes(0x0d), 'checksums.txt must not contain CR (\\r) bytes');
    const content = raw.toString('utf8');
    assert.ok(content.endsWith('\n'), 'checksums.txt must end with LF');
    assert.ok(content.includes('obituary_2.1.0-test_windows_amd64.zip\n'));
    assert.match(content, /^[0-9a-f]{64}  FileTomb-Setup-2\.1\.0-test-windows-amd64\.exe$/m);
  } finally {
    rmSync(stageDir, { recursive: true, force: true });
    rmSync(outDir, { recursive: true, force: true });
  }
});

test('filetomb.iss releases only FileTomb COM surrogate DllHost.exe matching shell-ext CLSIDs', () => {
  const issText = readFileSync(issPath, 'utf8');
  const clsidHeader = readFileSync(clsidHeaderPath, 'utf8');
  const appxManifest = readFileSync(appxManifestPath, 'utf8');

  const selMatch = issText.match(/ShellExtSelectionCLSID\s*=\s*'(\{[0-9A-F-]+\})'/i);
  const bgMatch = issText.match(/ShellExtBackgroundCLSID\s*=\s*'(\{[0-9A-F-]+\})'/i);
  assert.ok(selMatch, 'filetomb.iss must define ShellExtSelectionCLSID');
  assert.ok(bgMatch, 'filetomb.iss must define ShellExtBackgroundCLSID');

  const selectionClsid = selMatch[1];
  const backgroundClsid = bgMatch[1];
  assert.equal(selectionClsid, '{6E8C4D21-7B3A-4F91-9A52-F11E70B00001}');
  assert.equal(backgroundClsid, '{6E8C4D21-7B3A-4F91-9A52-F11E70B00002}');

  // Verify byte-identical CLSIDs across clsid.h and AppxManifest.xml.tmpl.
  assert.ok(clsidHeader.includes(selectionClsid), 'windows/shell-ext/src/clsid.h must match ShellExtSelectionCLSID');
  assert.ok(clsidHeader.includes(backgroundClsid), 'windows/shell-ext/src/clsid.h must match ShellExtBackgroundCLSID');
  const bareSel = selectionClsid.slice(1, -1);
  const bareBg = backgroundClsid.slice(1, -1);
  assert.ok(appxManifest.includes(`Id="${bareSel}"`), 'AppxManifest.xml.tmpl must register ShellExtSelectionCLSID');
  assert.ok(appxManifest.includes(`Id="${bareBg}"`), 'AppxManifest.xml.tmpl must register ShellExtBackgroundCLSID');

  // StopTargetProcesses must filter DllHost.exe strictly by /Processid:<CLSID> (case-insensitive)
  // and must never kill unrelated DllHost.exe processes.
  const stopProcMatch = issText.match(/procedure StopTargetProcesses[\s\S]*?^end;/m);
  assert.ok(stopProcMatch, 'StopTargetProcesses procedure not found');
  const stopProc = stopProcMatch[0];
  assert.ok(stopProc.includes("SelectionFlag := '/Processid:' + ShellExtSelectionCLSID;"), 'must build /Processid:<SelectionCLSID> matcher');
  assert.ok(stopProc.includes("BackgroundFlag := '/Processid:' + ShellExtBackgroundCLSID;"), 'must build /Processid:<BackgroundCLSID> matcher');
  assert.ok(stopProc.includes("Name=''DllHost.exe''"), 'must query DllHost.exe processes via Win32_Process');
  assert.ok(stopProc.includes('$_.CommandLine -and'), 'must require CommandLine before matching DllHost.exe');
  assert.ok(stopProc.includes("IndexOf(''' + SelectionFlag + ''', [System.StringComparison]::OrdinalIgnoreCase) -ge 0"), 'must match selection /Processid case-insensitively');
  assert.ok(stopProc.includes("IndexOf(''' + BackgroundFlag + ''', [System.StringComparison]::OrdinalIgnoreCase) -ge 0"), 'must match background /Processid case-insensitively');
  assert.ok(stopProc.includes('Stop-Process -Id $_.ProcessId -Force -ErrorAction SilentlyContinue'), 'must stop matched processes without failing installation');
  assert.doesNotMatch(stopProc, /taskkill\b.*dllhost/i, 'must never broadly taskkill DllHost.exe');
  assert.doesNotMatch(stopProc, /Stop-Process\s+-Name\s+['"]?dllhost/i, 'must never stop DllHost.exe by name alone');
});

test('filetomb.iss DllHost.exe PowerShell filter matches only FileTomb surrogates case-insensitively', { skip: process.platform !== 'win32' }, () => {
  const issText = readFileSync(issPath, 'utf8');
  const selMatch = issText.match(/ShellExtSelectionCLSID\s*=\s*'(\{[0-9A-F-]+\})'/i);
  const bgMatch = issText.match(/ShellExtBackgroundCLSID\s*=\s*'(\{[0-9A-F-]+\})'/i);
  assert.ok(selMatch && bgMatch);
  const selectionFlag = `/Processid:${selMatch[1]}`;
  const backgroundFlag = `/Processid:${bgMatch[1]}`;

  const psScript = `
    $procs = @(
      [pscustomobject]@{ ProcessId = 101; CommandLine = 'C:\\WINDOWS\\system32\\DllHost.exe /Processid:{6E8C4D21-7B3A-4F91-9A52-F11E70B00001}' }
      [pscustomobject]@{ ProcessId = 102; CommandLine = 'C:\\WINDOWS\\system32\\DllHost.exe /processid:{6e8c4d21-7b3a-4f91-9a52-f11e70b00001}' }
      [pscustomobject]@{ ProcessId = 103; CommandLine = 'C:\\WINDOWS\\system32\\DllHost.exe /Processid:{6E8C4D21-7B3A-4F91-9A52-F11E70B00002}' }
      [pscustomobject]@{ ProcessId = 201; CommandLine = 'C:\\WINDOWS\\system32\\DllHost.exe /Processid:{973D20D7-562D-44B9-B70B-5A0F49CCDF3F}' }
      [pscustomobject]@{ ProcessId = 202; CommandLine = $null }
      [pscustomobject]@{ ProcessId = 203; CommandLine = '' }
    )
    $matched = $procs | Where-Object { $_.CommandLine -and ($_.CommandLine.IndexOf('${selectionFlag}', [System.StringComparison]::OrdinalIgnoreCase) -ge 0 -or $_.CommandLine.IndexOf('${backgroundFlag}', [System.StringComparison]::OrdinalIgnoreCase) -ge 0) } | ForEach-Object { $_.ProcessId }
    ($matched -join ',')
  `;
  const out = execFileSync('powershell.exe', ['-NoProfile', '-NonInteractive', '-Command', psScript], { encoding: 'utf8' }).trim();
  assert.equal(out, '101,102,103', `unexpected matched surrogate PIDs: ${out}`);
});

test('install.ps1 and scoop manifest align Win11 COM surrogate release with filetomb.iss', () => {
  const clsidHeader = readFileSync(clsidHeaderPath, 'utf8');
  const appxManifest = readFileSync(appxManifestPath, 'utf8');
  const selectionClsid = '{6E8C4D21-7B3A-4F91-9A52-F11E70B00001}';
  const backgroundClsid = '{6E8C4D21-7B3A-4F91-9A52-F11E70B00002}';
  const selectionFlag = `/Processid:${selectionClsid}`;
  const backgroundFlag = `/Processid:${backgroundClsid}`;

  assert.ok(clsidHeader.includes(selectionClsid));
  assert.ok(clsidHeader.includes(backgroundClsid));
  assert.ok(appxManifest.includes(`Id="${selectionClsid.slice(1, -1)}"`));
  assert.ok(appxManifest.includes(`Id="${backgroundClsid.slice(1, -1)}"`));

  const ps1Text = readFileSync(installPs1Path, 'utf8');
  assert.doesNotMatch(ps1Text, /[^\x00-\x7f]/, 'install.ps1 must stay pure ASCII for Windows PowerShell 5.1');
  const stopFnMatch = ps1Text.match(/function Stop-FileTombShellSurrogate\s*\{[\s\S]*?^\}/m);
  assert.ok(stopFnMatch, 'install.ps1 must define Stop-FileTombShellSurrogate');
  const stopFn = stopFnMatch[0];
  assert.ok(stopFn.includes(selectionFlag), 'install.ps1 must match selection CLSID /Processid');
  assert.ok(stopFn.includes(backgroundFlag), 'install.ps1 must match background CLSID /Processid');
  assert.ok(stopFn.includes(`Name='DllHost.exe'`), 'install.ps1 must filter Win32_Process by DllHost.exe');
  assert.ok(stopFn.includes('$_.CommandLine -and'), 'install.ps1 must require CommandLine before matching');
  assert.ok(stopFn.includes('[System.StringComparison]::OrdinalIgnoreCase) -ge 0'), 'install.ps1 must match /Processid case-insensitively');
  assert.ok(stopFn.includes('Stop-Process -Id $_.ProcessId -Force -ErrorAction SilentlyContinue'), 'install.ps1 must stop only matched PIDs silently');
  assert.doesNotMatch(stopFn, /taskkill\b.*dllhost/i);
  assert.doesNotMatch(stopFn, /Stop-Process\s+-Name\s+['"]?dllhost/i);

  const uninstallFnMatch = ps1Text.match(/function Uninstall-ReleaseFiles\s*\{[\s\S]*?^\}/m);
  const installFnMatch = ps1Text.match(/function Install-ReleaseFiles[\s\S]*?^\}/m);
  assert.ok(uninstallFnMatch?.[0].includes('Stop-FileTombShellSurrogate'), 'Uninstall-ReleaseFiles must invoke Stop-FileTombShellSurrogate');
  assert.ok(installFnMatch?.[0].includes('Stop-FileTombShellSurrogate'), 'Install-ReleaseFiles must invoke Stop-FileTombShellSurrogate');

  const scoopManifest = JSON.parse(readFileSync(scoopManifestPath, 'utf8'));
  assert.ok(Array.isArray(scoopManifest.pre_uninstall), 'scoop manifest pre_uninstall must be an array');
  const preUninstall = scoopManifest.pre_uninstall.join('\n');
  assert.ok(preUninstall.includes(selectionFlag), 'scoop pre_uninstall must match selection CLSID /Processid');
  assert.ok(preUninstall.includes(backgroundFlag), 'scoop pre_uninstall must match background CLSID /Processid');
  assert.ok(preUninstall.includes(`Name='DllHost.exe'`), 'scoop pre_uninstall must filter Win32_Process by DllHost.exe');
  assert.ok(preUninstall.includes('$_.CommandLine -and'), 'scoop pre_uninstall must require CommandLine before matching');
  assert.ok(preUninstall.includes('[System.StringComparison]::OrdinalIgnoreCase) -ge 0'), 'scoop pre_uninstall must match /Processid case-insensitively');
  assert.ok(preUninstall.includes('Stop-Process -Id $_.ProcessId -Force -ErrorAction SilentlyContinue'), 'scoop pre_uninstall must stop only matched PIDs silently');
  assert.doesNotMatch(preUninstall, /taskkill\b.*dllhost/i);
  assert.doesNotMatch(preUninstall, /Stop-Process\s+-Name\s+['"]?dllhost/i);
});

test('install.ps1 and scoop pre_uninstall pass PowerShell syntax parser without errors', { skip: process.platform !== 'win32' }, () => {
  const scoopManifest = JSON.parse(readFileSync(scoopManifestPath, 'utf8'));
  const preUninstall = scoopManifest.pre_uninstall.join('\n');

  execFileSync('powershell.exe', [
    '-NoProfile', '-NonInteractive', '-Command',
    `
    $errors = $null
    $null = [System.Management.Automation.Language.Parser]::ParseFile($env:INSTALL_PS1, [ref]$null, [ref]$errors)
    if ($errors -and $errors.Count -gt 0) {
      $errors | ForEach-Object { Write-Error $_.Message }
      exit 1
    }
    $scoopErrors = $null
    $null = [System.Management.Automation.Language.Parser]::ParseInput($env:SCOOP_PRE_UNINSTALL, [ref]$null, [ref]$scoopErrors)
    if ($scoopErrors -and $scoopErrors.Count -gt 0) {
      $scoopErrors | ForEach-Object { Write-Error $_.Message }
      exit 1
    }
    `,
  ], {
    encoding: 'utf8',
    env: { ...process.env, INSTALL_PS1: installPs1Path, SCOOP_PRE_UNINSTALL: preUninstall },
  });
});
