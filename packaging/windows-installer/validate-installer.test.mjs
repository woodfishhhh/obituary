import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { mkdtempSync, readFileSync, rmSync } from 'node:fs';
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

  assert.ok(text.includes('--onboarding --start-tray'), 'post-install launch must trigger onboarding and tray startup');
  assert.ok(text.includes('.obituary-install.json'), 'installer must maintain compatible install receipt');
  assert.ok(text.includes('"owner": "obituary-install-v1"'), 'receipt must stay compatible with obit update channel detection');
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
