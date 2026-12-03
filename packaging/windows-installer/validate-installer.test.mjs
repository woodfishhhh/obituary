import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { test } from 'node:test';

const dir = resolve(import.meta.dirname);
const issPath = join(dir, 'filetomb.iss');
const zhIslPath = join(dir, 'Languages', 'ChineseSimplified.isl');
const buildScriptPath = join(dir, 'build-installer.ps1');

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
