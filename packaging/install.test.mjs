import assert from 'node:assert/strict';
import { createHash, randomBytes } from 'node:crypto';
import { execFile } from 'node:child_process';
import { createServer } from 'node:http';
import { mkdtempSync, readFileSync, rmSync, writeFileSync, mkdirSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { promisify } from 'node:util';
import test from 'node:test';

const execute = promisify(execFile);
const sha256 = (data) => createHash('sha256').update(data).digest('hex');
const innoAppKey = '{7A9B3F2E-4C1D-4E8A-9F5B-2D6C8A1E4B70}_is1';
const installScript = resolve(import.meta.dirname, 'install.ps1');

function cleanEnv(extra = {}) {
  const env = { ...process.env, ...extra };
  for (const key of Object.keys(env)) {
    if (key.toUpperCase() === 'PSMODULEPATH') delete env[key];
  }
  return env;
}

async function makeSyntheticRelease(dir, version) {
  const stage = join(dir, `stage-${version}`);
  mkdirSync(stage, { recursive: true });
  const files = ['obit.exe', 'obitd.exe', 'obit-gui.exe', 'filetomb-shell.dll', 'LICENSE', 'README.txt'];
  for (const name of files) {
    writeFileSync(join(stage, name), `FileTomb-${version}-${name}`);
  }
  const archiveName = `obituary_${version}_windows_amd64.zip`;
  const zipPath = join(dir, archiveName);
  const ps7 = join(process.env.ProgramFiles, 'PowerShell/7/pwsh.exe');
  const shell = process.env.SystemRoot ? ps7 : 'pwsh';
  await execute(shell, [
    '-NoProfile', '-NonInteractive', '-Command',
    'Add-Type -AssemblyName System.IO.Compression.FileSystem; [IO.Compression.ZipFile]::CreateFromDirectory($env:SRC, $env:DST)',
  ], { env: cleanEnv({ SRC: stage, DST: zipPath }), windowsHide: true });
  const zipBytes = readFileSync(zipPath);
  const checksums = `${sha256(zipBytes)}  ${archiveName}\n`;
  return { archiveName, zipBytes, checksums };
}

function writeExistingInnoReceipt(installDir, versionTag, files) {
  const receiptFiles = files.map((name) => {
    const p = join(installDir, name);
    writeFileSync(p, `FileTomb-${versionTag}-${name}`);
    return { name, sha256: sha256(readFileSync(p)).toUpperCase() };
  });
  const receipt = {
    owner: 'obituary-install-v1',
    installer: 'inno-setup',
    source: 'github',
    directory: installDir,
    pathAdded: false,
    pathEntry: installDir,
    files: receiptFiles,
  };
  writeFileSync(join(installDir, '.obituary-install.json'), JSON.stringify(receipt, null, 2), 'utf8');
}

async function regAdd(keyPath, name, value) {
  await execute('reg.exe', ['add', keyPath, '/v', name, '/t', 'REG_SZ', '/d', value, '/f'], { windowsHide: true });
}

async function regQuery(keyPath, name) {
  const { stdout } = await execute('reg.exe', ['query', keyPath, '/v', name], { windowsHide: true });
  const match = stdout.match(new RegExp(`${name}\\s+REG_SZ\\s+(.+)`));
  return match ? match[1].trim() : '';
}

async function regDeleteTree(keyPath) {
  try {
    await execute('reg.exe', ['delete', keyPath, '/f'], { windowsHide: true });
  } catch {
    // Ignore if already absent.
  }
}

test('install.ps1 preserves inno-setup receipt marker and syncs isolated DisplayVersion', {
  skip: process.platform !== 'win32',
}, async (t) => {
  const root = mkdtempSync(join(tmpdir(), 'filetomb-inno-upgrade-'));
  const testRegRoot = `Software\\obituary-test-${randomBytes(6).toString('hex')}`;
  const hkcuTestRoot = `HKCU\\${testRegRoot}`;
  const uninstallKey = `${hkcuTestRoot}\\Uninstall\\${innoAppKey}`;
  t.after(async () => {
    await regDeleteTree(hkcuTestRoot);
    rmSync(root, { recursive: true, force: true });
  });

  const rel = await makeSyntheticRelease(root, '2.2.0');
  const server = createServer((req, res) => {
    if (req.url === '/checksums.txt') {
      res.writeHead(200, { 'Content-Length': Buffer.byteLength(rel.checksums) }).end(rel.checksums);
      return;
    }
    if (req.url === `/${rel.archiveName}`) {
      res.writeHead(200, { 'Content-Length': rel.zipBytes.length }).end(req.method === 'HEAD' ? undefined : rel.zipBytes);
      return;
    }
    res.writeHead(404).end();
  });
  await new Promise((r) => server.listen(0, '127.0.0.1', r));
  t.after(() => new Promise((r) => server.close(r)));
  const baseUrl = `http://127.0.0.1:${server.address().port}`;

  const ps7 = join(process.env.ProgramFiles, 'PowerShell/7/pwsh.exe');
  const ps5 = join(process.env.SystemRoot, 'System32/WindowsPowerShell/v1.0/powershell.exe');

  await t.test('preserves installer=inno-setup and updates matching DisplayVersion under OBIT_TEST_REGISTRY=1', async () => {
    const installDir = join(root, 'app-ps7');
    const menuDir = join(root, 'menu-ps7');
    mkdirSync(installDir, { recursive: true });
    writeExistingInnoReceipt(installDir, '2.1.0', ['obit.exe', 'obitd.exe', 'obit-gui.exe', 'filetomb-shell.dll', 'LICENSE', 'README.txt']);

    await regAdd(uninstallKey, 'DisplayVersion', '2.1.0');
    await regAdd(uninstallKey, 'InstallLocation', `${installDir}\\`);

    await execute(ps7, [
      '-NoProfile', '-NonInteractive', '-ExecutionPolicy', 'Bypass',
      '-File', installScript,
      '-Version', '2.2.0',
      '-Architecture', 'amd64',
      '-InstallDir', installDir,
      '-StartMenuDir', menuDir,
      '-BaseUrl', baseUrl,
      '-NoPath',
    ], {
      env: cleanEnv({
        OBIT_TEST_REGISTRY: '1',
        OBIT_TEST_REGISTRY_ROOT: testRegRoot,
      }),
      windowsHide: true,
    });

    const receipt = JSON.parse(readFileSync(join(installDir, '.obituary-install.json'), 'utf8'));
    assert.equal(receipt.owner, 'obituary-install-v1');
    assert.equal(receipt.installer, 'inno-setup');
    assert.equal(receipt.source, 'custom');
    assert.equal(await regQuery(uninstallKey, 'DisplayVersion'), '2.2.0');
  });

  await t.test('does not update DisplayVersion when InstallLocation points to a different folder', async () => {
    const installDir = join(root, 'app-other-dir');
    const menuDir = join(root, 'menu-other-dir');
    mkdirSync(installDir, { recursive: true });
    writeExistingInnoReceipt(installDir, '2.1.0', ['obit.exe', 'obitd.exe', 'obit-gui.exe', 'filetomb-shell.dll', 'LICENSE', 'README.txt']);

    await regAdd(uninstallKey, 'DisplayVersion', '2.1.0');
    await regAdd(uninstallKey, 'InstallLocation', join(root, 'somewhere-else'));

    await execute(ps5, [
      '-NoProfile', '-NonInteractive', '-ExecutionPolicy', 'Bypass',
      '-File', installScript,
      '-Version', '2.2.0',
      '-Architecture', 'amd64',
      '-InstallDir', installDir,
      '-StartMenuDir', menuDir,
      '-BaseUrl', baseUrl,
      '-NoPath',
    ], {
      env: cleanEnv({
        OBIT_TEST_REGISTRY: '1',
        OBIT_TEST_REGISTRY_ROOT: testRegRoot,
      }),
      windowsHide: true,
    });

    const receipt = JSON.parse(readFileSync(join(installDir, '.obituary-install.json'), 'utf8'));
    assert.equal(receipt.installer, 'inno-setup');
    assert.equal(await regQuery(uninstallKey, 'DisplayVersion'), '2.1.0');
  });

  await t.test('rejects invalid OBIT_TEST_REGISTRY_ROOT before touching registry', async () => {
    const installDir = join(root, 'app-bad-root');
    const menuDir = join(root, 'menu-bad-root');
    mkdirSync(installDir, { recursive: true });
    writeExistingInnoReceipt(installDir, '2.1.0', ['obit.exe', 'obitd.exe', 'obit-gui.exe', 'filetomb-shell.dll', 'LICENSE', 'README.txt']);

    await assert.rejects(
      execute(ps7, [
        '-NoProfile', '-NonInteractive', '-ExecutionPolicy', 'Bypass',
        '-File', installScript,
        '-Version', '2.2.0',
        '-Architecture', 'amd64',
        '-InstallDir', installDir,
        '-StartMenuDir', menuDir,
        '-BaseUrl', baseUrl,
        '-NoPath',
      ], {
        env: cleanEnv({
          OBIT_TEST_REGISTRY: '1',
          OBIT_TEST_REGISTRY_ROOT: 'Software\\Microsoft',
        }),
        windowsHide: true,
      }),
      /OBIT_TEST_REGISTRY_ROOT must be a disposable/,
    );
  });
});
