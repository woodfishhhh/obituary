"""Exercise registered Explorer handlers on a disposable Windows runner, not Explorer UI."""
import datetime as dt
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import sys
import tempfile
import time
import traceback
import urllib.request
import zipfile

if sys.platform != 'win32' or os.getenv('RUNNER_ENVIRONMENT') != 'github-hosted' or os.getenv('GITHUB_ACTIONS') != 'true':
    sys.exit('requires a disposable GitHub-hosted Windows runner')

import winreg

temp = Path(os.environ['RUNNER_TEMP']).resolve()
work = Path(tempfile.mkdtemp(dir=temp, prefix='obit-menu-'))
evidence = temp / 'obit-explorer-acceptance'
evidence.mkdir(exist_ok=True)
cli, daemon, client = [work / name for name in ('obit.exe', 'obitd.exe', 'drop.exe')]
shell_ext = work / 'filetomb-shell.dll'
failures = []


def record(name, value):
    (evidence / (name + '.json')).write_text(json.dumps(value, ensure_ascii=False, indent=2), encoding='utf-8')
    print(name, value, flush=True)


def value(key, field=''):
    with winreg.OpenKey(winreg.HKEY_CURRENT_USER, 'Software\\Classes\\' + key) as k:
        return winreg.QueryValueEx(k, field)[0]


def key_exists(key):
    try:
        with winreg.OpenKey(winreg.HKEY_CURRENT_USER, 'Software\\Classes\\' + key):
            return True
    except FileNotFoundError:
        return False


def read_developer_mode():
    try:
        with winreg.OpenKey(winreg.HKEY_LOCAL_MACHINE, r'SOFTWARE\Microsoft\Windows\CurrentVersion\AppModelUnlock') as k:
            val, _ = winreg.QueryValueEx(k, 'AllowDevelopmentWithoutDevLicense')
            return val == 1
    except OSError:
        return False


def read_shell_language():
    try:
        with winreg.OpenKey(winreg.HKEY_CURRENT_USER, r'Software\FileTomb\Shell') as k:
            return winreg.QueryValueEx(k, 'Language')[0]
    except FileNotFoundError:
        return None


def list_sparse_packages():
    ps = subprocess.run(
        ['powershell', '-NoProfile', '-Command',
         '@(Get-AppxPackage -Name FileTomb.ShellExtension | Select-Object -ExpandProperty PackageFullName) | ConvertTo-Json -Compress'],
        capture_output=True, text=True, timeout=30,
    )
    if ps.returncode != 0 or not ps.stdout.strip():
        return []
    parsed = json.loads(ps.stdout)
    if isinstance(parsed, str):
        return [parsed]
    return list(parsed or [])


def assert_isolated_env():
    for name in ('OBIT_HOME', 'OBIT_CONFIG_DIR', 'OBIT_USER_HOME'):
        assert Path(os.environ[name]).resolve().is_relative_to(work), name


def command(args):
    assert_isolated_env()
    result = subprocess.run(args, capture_output=True, encoding='utf-8', errors='replace', timeout=90, cwd=work)
    if result.returncode:
        raise RuntimeError((args, result.returncode, result.stdout, result.stderr))
    return result.stdout


def doctor_context_menu():
    assert_isolated_env()
    result = subprocess.run([cli, 'doctor', '--json'], capture_output=True, encoding='utf-8', errors='replace', timeout=90, cwd=work)
    checks = json.loads(result.stdout)
    for check in checks:
        if check.get('name') == 'context-menu':
            return check
    raise AssertionError(f'context-menu check missing from doctor output: {checks}')


def attrs(paths):
    return {p.name: p.stat().st_file_attributes for p in paths}


def app_display_name(language):
    return '文件墓碑 FileTomb' if language == 'zh-CN' else 'FileTomb'


def registration_classic(language):
    verbs = {}
    for kind in ('*', 'Directory'):
        for verb in ('Mark', 'Bury', 'Resurrect'):
            key = kind + '\\shell\\FileTomb.' + verb
            verbs[key] = (value(key, 'MUIVerb'), value(key, 'MultiSelectModel'))
        assert value(kind + r'\shell\FileTomb.Mark', 'ExtendedSubCommandsKey') == 'FileTomb.ContextMenu'
    policy = r'Directory\Background\shell\FileTomb.Policy'
    verbs[policy] = value(policy, 'MUIVerb')
    shared = r'FileTomb.ContextMenu\shell'
    durations = [value(shared + '\\' + str(i).zfill(2), 'MUIVerb') for i in (1, 2, 3)]
    aumid = value(r'AppUserModelId\FileTomb.ContextMenu', 'DisplayName')
    record(language + '-registry', dict(mode='classic', verbs=verbs, durations=durations, aumid=aumid))
    assert durations == (['1 天', '7 天', '30 天'] if language == 'zh-CN' else ['1 day', '7 days', '30 days'])
    assert aumid == app_display_name(language), aumid
    for verb in ('Mark', 'Bury', 'Resurrect'):
        assert verbs['*\\shell\\FileTomb.' + verb] == verbs['Directory\\shell\\FileTomb.' + verb]
    for legacy in (r'*\shell\Obituary.Mark', r'Directory\shell\Obituary.Mark', 'Obituary.ContextMenu'):
        assert not key_exists(legacy), f'legacy key unexpectedly present: {legacy}'
    return shared, policy


def registration_win11(root, language):
    aumid = value(r'AppUserModelId\FileTomb.ContextMenu', 'DisplayName')
    shell_lang = read_shell_language()
    sparse_dir = root / 'data' / 'win11-shell'
    manifest = sparse_dir / 'AppxManifest.xml'
    receipt_path = sparse_dir / 'receipt.json'
    assert manifest.is_file(), f'missing {manifest}'
    assert receipt_path.is_file(), f'missing {receipt_path}'
    receipt = json.loads(receipt_path.read_text(encoding='utf-8'))
    pkgs = list_sparse_packages()
    record(language + '-registry', dict(
        mode='win11_top_level', aumid=aumid, shell_lang=shell_lang, receipt=receipt, packages=pkgs,
    ))
    assert aumid == app_display_name(language), aumid
    assert shell_lang == language, (shell_lang, language)
    assert receipt.get('packageName') == 'FileTomb.ShellExtension', receipt
    assert receipt.get('packageFullName') in pkgs, (receipt, pkgs)
    for unwanted in (r'*\shell\FileTomb.Mark', r'Directory\shell\FileTomb.Mark', 'FileTomb.ContextMenu', r'*\shell\Obituary.Mark'):
        assert not key_exists(unwanted), f'classic or legacy key leaked under Win11 top-level mode: {unwanted}'


def compile_drop_client():
    src = str(Path(__file__).with_name('explorer-drop.cpp'))
    if shutil.which('g++'):
        subprocess.run(
            ['g++', '-std=c++17', '-municode', src, '-o', str(client), '-lole32', '-lshell32', '-luuid'],
            check=True,
        )
        return
    if shutil.which('cl'):
        subprocess.run(
            ['cl', '/nologo', '/std:c++17', '/EHsc', '/DUNICODE', '/D_UNICODE', src,
             f'/Fe:{client}', 'ole32.lib', 'shell32.lib'],
            check=True, cwd=work,
        )
        return
    raise RuntimeError('neither g++ nor cl found to compile explorer-drop.cpp')


def stage_binaries():
    version = os.environ.get('EXPECTED_VERSION', '').strip()
    bin_dir = os.environ.get('OBIT_ACCEPTANCE_BIN_DIR', '').strip()
    if version:
        assert re.fullmatch(r'[0-9]+\.[0-9]+\.[0-9]+', version), version
        archive = f'obituary_{version}_windows_amd64.zip'
        base = f'https://github.com/woodfishhhh/obituary/releases/download/v{version}/'
        for name in (archive, 'checksums.txt'):
            urllib.request.urlretrieve(base + name, work / name)
        expected, = [line.split()[0] for line in (work / 'checksums.txt').read_text().splitlines() if line.split()[-1] == archive]
        digest = hashlib.sha256((work / archive).read_bytes()).hexdigest()
        assert digest == expected
        with zipfile.ZipFile(work / archive) as z:
            names = set(z.namelist())
            required = ('obit.exe', 'obitd.exe', 'obit-gui.exe', 'filetomb-shell.dll')
            for name in required:
                assert name in names, f'{archive} missing required {name}'
                (work / name).write_bytes(z.read(name))
        record('release', dict(source='release', archive=archive, sha256=digest, shell_ext_present=shell_ext.is_file()))
        return
    if bin_dir:
        src_dir = Path(bin_dir).resolve()
        copied = []
        for name in ('obit.exe', 'obitd.exe', 'filetomb-shell.dll'):
            src = src_dir / name
            assert src.is_file(), f'candidate binary missing: {src}'
            shutil.copy2(src, work / name)
            copied.append(name)
        gui_src = src_dir / 'obit-gui.exe'
        if gui_src.is_file():
            shutil.copy2(gui_src, work / 'obit-gui.exe')
            copied.append('obit-gui.exe')
        record('release', dict(source='candidate', bin_dir=str(src_dir), files=copied, shell_ext_present=shell_ext.is_file()))
        return
    sys.exit('requires EXPECTED_VERSION or OBIT_ACCEPTANCE_BIN_DIR')


def exercise(language, env_info):
    root = work / language
    for key, leaf in [('OBIT_HOME', 'data'), ('OBIT_CONFIG_DIR', 'config'), ('OBIT_USER_HOME', 'user')]:
        path = root / leaf
        path.mkdir(parents=True)
        os.environ[key] = str(path)
    os.environ['OBIT_LANG'] = language
    config = root / 'config' / 'config.toml'
    config.write_text(f'[ui]\nlanguage="{language}"\n[explorer]\neverywhere=true\n[update]\ncheck=false\n')
    samples = root / 'samples'
    folder = samples / 'test folder'
    folder.mkdir(parents=True)
    file = samples / 'test file.txt'
    stdin_file = samples / 'stdin file.txt'
    ini = samples / 'desktop.ini'
    ini.write_bytes(b'; preserve this comment\r\n[.ShellClassInfo]\r\nInfoTip=original\r\n')
    original = ini.read_bytes()
    file.write_bytes(b'unchanged')
    stdin_file.write_bytes(b'stdin sample')
    (folder / 'inside').write_bytes(b'folder contents')
    paths = [file, folder, samples, ini]
    before = attrs(paths)
    foreign = r'*\shell\Acceptance.Foreign'
    with winreg.CreateKey(winreg.HKEY_CURRENT_USER, 'Software\\Classes\\' + foreign) as k:
        winreg.SetValueEx(k, 'MUIVerb', 0, winreg.REG_SZ, 'Third party sample')
    init = command([cli, 'init', '-g', '--yes', '--no-shortcuts', '--no-skill'])
    (evidence / f'{language}-init.txt').write_text(init, encoding='utf-8')

    doc = doctor_context_menu()
    record(language + '-doctor', doc)
    expect_win11 = env_info['expected_mode'] == 'win11_top_level'
    if expect_win11:
        assert doc['status'] == 'PASS', doc
    elif env_info['is_win11'] and not env_info['developer_mode']:
        assert doc['status'] == 'INFO', doc
    else:
        assert doc['status'] == 'PASS', doc

    def stdin_run(action, selection):
        assert_isolated_env()
        payload = '\x00'.join(str(p) for p in selection).encode('utf-8')
        result = subprocess.run(
            [daemon, '--context-menu-stdin', cli, action],
            input=payload, capture_output=True, timeout=90, cwd=work,
        )
        if result.returncode:
            raise RuntimeError((action, result.returncode,
                                result.stdout.decode('utf-8', 'replace'),
                                result.stderr.decode('utf-8', 'replace')))
        receipt = (root / 'data/context-menu/last-result.txt').read_text(encoding='utf-8')
        record(f'{language}-{action}-stdin', dict(exit=result.returncode, receipt=receipt))
        if selection:
            assert all(str(p) in receipt for p in selection), receipt
        else:
            assert receipt.strip(), receipt

    def drop(key, action, selection):
        clsid = value(key + r'\DropTarget', 'CLSID')
        registered = value('CLSID\\' + clsid + r'\LocalServer32')
        # Shell would launch this exact server; start it here so it inherits the test home.
        normalized = registered.replace('"', '').casefold()
        assert normalized == f'{daemon} --context-menu-server {cli} {action}'.casefold(), registered
        with subprocess.Popen(registered, cwd=work, stdout=subprocess.PIPE, stderr=subprocess.PIPE) as server:
            try:
                time.sleep(1)
                command([client, clsid, samples, *selection])
                stdout, stderr = server.communicate(timeout=80)
            except (OSError, RuntimeError, subprocess.SubprocessError) as exc:
                failures.append(f'{language} {action}: {exc}')
                server.kill()
                server.wait()
                # Report handler-only coverage separately if COM transport failed before dispatch.
                if action != 'bury' or all(p.exists() for p in selection):
                    command([daemon, '--context-menu', cli, action, *selection])
                record(language + '-' + action + '-fallback', failures[-1])
                return
            finally:
                if server.poll() is None:
                    server.kill()
            receipt = (root / 'data/context-menu/last-result.txt').read_text(encoding='utf-8')
            record(language + '-' + action, dict(command=registered, exit=server.returncode, receipt=receipt,
                                                 stderr=stderr.decode('utf-8', 'replace')))
            if server.returncode:
                failures.append(f'{language} {action}: registered server returned {server.returncode}: {stderr!r}')
            assert all(str(p) in receipt for p in selection), (stdout, stderr)

    def direct(key, action, placeholder, path):
        registered = value(key + r'\command')
        assert registered.replace('"', '').casefold() == f'{daemon} --context-menu {cli} {action} {placeholder}'.casefold()
        actual = registered.replace(placeholder, str(path) + ('\\.' if placeholder == '%V\\.' else ''))
        try:
            command(actual)
        except RuntimeError as exc:
            failures.append(f'{language} {action}: {exc}')
        record(language + '-' + action, actual)

    if expect_win11:
        registration_win11(root, language)
        for days, selected in [(1, [file]), (7, [folder]), (30, [file, folder])]:
            start = time.time()
            stdin_run(f'{days}d', selected)
            rows = {r['path']: r for r in json.loads(command([cli, 'list', '--json']))}
            for p in selected:
                expiry = dt.datetime.fromisoformat(rows[str(p)]['expiresAt'].replace('Z', '+00:00')).timestamp()
                assert start - 2 <= expiry - days * 86400 <= time.time() + 2 and p.exists(), rows
            record(f'{language}-list-{days}', rows)
        command([cli, 'spare', '--', str(folder)])
        assert str(folder) not in {row['path'] for row in json.loads(command([cli, 'list', '--json']))}
        stdin_run('bury', [folder])
        assert not folder.exists() and file.read_bytes() == b'unchanged'
        graves = json.loads(command([cli, 'graveyard', '--json']))
        assert [row['path'] for row in graves['burials']] == [str(folder)], graves
        stdin_run('resurrect', [])
        assert (folder / 'inside').read_bytes() == b'folder contents' and not json.loads(command([cli, 'graveyard', '--json']))['burials']
        stdin_run('policy', [samples])
    else:
        shared, policy = registration_classic(language)
        for index, days, selected in [(1, 1, [file]), (2, 7, [folder]), (3, 30, [file, folder])]:
            start = time.time()
            drop(shared + '\\' + str(index).zfill(2), f'{days}d', selected)
            rows = {r['path']: r for r in json.loads(command([cli, 'list', '--json']))}
            for p in selected:
                expiry = dt.datetime.fromisoformat(rows[str(p)]['expiresAt'].replace('Z', '+00:00')).timestamp()
                assert start - 2 <= expiry - days * 86400 <= time.time() + 2 and p.exists(), rows
            record(f'{language}-list-{days}', rows)
        command([cli, 'spare', '--', str(folder)])
        assert str(folder) not in {row['path'] for row in json.loads(command([cli, 'list', '--json']))}
        drop(r'Directory\shell\FileTomb.Bury', 'bury', [folder])
        assert not folder.exists() and file.read_bytes() == b'unchanged'
        graves = json.loads(command([cli, 'graveyard', '--json']))
        assert [row['path'] for row in graves['burials']] == [str(folder)], graves
        direct(r'*\shell\FileTomb.Resurrect', 'resurrect', '%1', file)
        assert (folder / 'inside').read_bytes() == b'folder contents' and not json.loads(command([cli, 'graveyard', '--json']))['burials']
        direct(policy, 'policy', '%V\\.', samples)
        # Also verify the v2.0.0 NUL-delimited stdin transport end-to-end on classic runners.
        start = time.time()
        stdin_run('7d', [stdin_file])
        stdin_rows = {r['path']: r for r in json.loads(command([cli, 'list', '--json']))}
        expiry_s = dt.datetime.fromisoformat(stdin_rows[str(stdin_file)]['expiresAt'].replace('Z', '+00:00')).timestamp()
        assert start - 2 <= expiry_s - 7 * 86400 <= time.time() + 2 and stdin_file.exists(), stdin_rows

    watches = json.loads(command([cli, 'watch', '--list', '--json']))
    record(language + '-policy-proposals', watches)
    assert any(w['path'] == str(samples) and w['consent'] == 'pending' for w in watches), watches
    labelled = ini.read_bytes().decode('utf-16')
    expiry = dt.datetime.fromisoformat(rows[str(file)]['expiresAt'].replace('Z', '+00:00')).astimezone()
    day = expiry.strftime('%m-%d')
    label = f'{file.stem}（{day} 下葬）' if language == 'zh-CN' else f'{file.stem} ({day} burial)'
    assert f'{file.name}={label}' in labelled.splitlines() and 'InfoTip=original' in labelled, labelled
    during = attrs(paths)
    output = command([cli, 'uninstall', '--yes'])
    (evidence / f'{language}-uninstall.txt').write_text(output, encoding='utf-8')
    after = attrs(paths)
    record(language + '-cleanup', dict(before=before, labelled=during, after=after,
                                       ini_restored=ini.read_bytes() == original, foreign=value(foreign, 'MUIVerb')))
    assert ini.read_bytes() == original and before == after and file.read_bytes() == b'unchanged'
    assert value(foreign, 'MUIVerb') == 'Third party sample'
    assert not key_exists(r'AppUserModelId\FileTomb.ContextMenu'), 'AppUserModelId survived uninstall'
    if expect_win11:
        assert not list_sparse_packages(), f'sparse package survived uninstall: {list_sparse_packages()}'
        assert not (root / 'data' / 'win11-shell').exists(), 'win11-shell dir survived uninstall'
        assert read_shell_language() is None, 'Shell Language key survived uninstall'
    else:
        assert not key_exists(r'*\shell\FileTomb.Mark'), 'owned menu survived uninstall'
        assert not key_exists('FileTomb.ContextMenu'), 'shared menu survived uninstall'


stage_binaries()
winver = sys.getwindowsversion()
is_win11 = winver.major > 10 or (winver.major == 10 and winver.build >= 22000)
dev_mode = read_developer_mode()
dll_present = shell_ext.is_file()
env_info = dict(
    major=winver.major,
    minor=winver.minor,
    build=winver.build,
    is_win11=is_win11,
    developer_mode=dev_mode,
    shell_ext_present=dll_present,
    expected_mode='win11_top_level' if (is_win11 and dev_mode and dll_present) else 'classic',
)
record('environment', env_info)

if env_info['expected_mode'] == 'classic':
    try:
        compile_drop_client()
    except (OSError, RuntimeError, subprocess.CalledProcessError) as error:
        failures.append(str(error))

for language in ('zh-CN', 'en'):
    try:
        exercise(language, env_info)
    except Exception:
        failures.append(traceback.format_exc())
record('failures', failures)
if failures:
    sys.exit(1)
