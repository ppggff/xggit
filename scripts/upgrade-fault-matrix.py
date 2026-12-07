#!/usr/bin/env python3
"""Disposable signed macOS upgrade fixtures; never opens/replaces the daily app.

prepare builds fixtures and exercises real downloader failures, then stops at an
installed fixture whose executable deliberately exits. Native recovery/next
upgrade is manual through CUA. next switches only the loopback feed. finish
verifies the final healthy transaction and stops this fixture's server.
"""
import argparse
import base64
import hashlib
import json
import os
from pathlib import Path
import plistlib
import shutil
import signal
import subprocess
import tempfile
import time

PROJECT = Path(__file__).resolve().parent.parent
IDENTITY = 'dev.xggit.qa.upgradefaults'


def write_json(path, value):
    path.write_text(json.dumps(value, ensure_ascii=False, indent=2) + '\n')


def run(args, **kwargs):
    return subprocess.run([str(v) for v in args], cwd=PROJECT, check=True, **kwargs)


def plist(bundle):
    return plistlib.loads((bundle / 'Contents/Info.plist').read_bytes())


def prepare(receipt):
    if receipt.exists():
        raise ValueError('receipt already exists')
    root = Path(tempfile.mkdtemp(prefix='xggit-upgradefaults-')).resolve()
    web = root / 'web'; web.mkdir()
    control = root / 'control.json'; write_json(control, {})
    port_file = root / 'port'
    server_log = (root / 'server.log').open('w')
    server = subprocess.Popen(['python3', str(PROJECT / 'scripts/serve-update-test.py'), '--root', str(web), '--control', str(control), '--port-file', str(port_file)], stdout=server_log, stderr=server_log, start_new_session=True)
    r = {'root': str(root), 'serverPID': server.pid, 'identity': IDENTITY, 'cases': [], 'stage': 'preparing'}
    write_json(receipt, r)  # Keep the owned server recoverable after a build error.
    for _ in range(100):
        if port_file.exists(): break
        if server.poll() is not None: raise RuntimeError('fixture server exited')
        time.sleep(.05)
    port = int(port_file.read_text()); feed = f'http://127.0.0.1:{port}/feed.json'
    r['feed'] = feed
    key = root / 'fixture.key'
    run(['./scripts/go.sh', 'run', './cmd/releasectl', 'keygen', '--out', key])
    pub = Path(str(key) + '.pub').read_text().strip()
    fixture_env = {**os.environ, 'XGGIT_UPDATE_QA_ROOT': str(root)}
    run(['./scripts/go.sh', 'test', './internal/app', '-run', '^TestWriteUpgradeAcceptanceFixture$', '-count=1', '-v'], env=fixture_env)
    state = root / 'state'; r['state'] = str(state)
    # A genuine supported legacy workspace; future schema is introduced only
    # after installing the failed-start fixture, then recovered from backup.
    session_file = state / 'workspace/session.json'
    session = json.loads(session_file.read_text()); session['Version'] = 1
    write_json(session_file, session)
    r['originalSessionSHA256'] = hashlib.sha256(session_file.read_bytes()).hexdigest()
    bundles = root / 'bundles'; bundles.mkdir()
    for version, name in [('0.1.0', 'old'), ('0.1.1', 'bad'), ('0.1.2', 'good')]:
        bundle = bundles / (name + '.app')
        shutil.copytree(PROJECT / 'build/xggit.app', bundle)
        info = plist(bundle)
        info.update(CFBundleIdentifier=IDENTITY, CFBundleDisplayName='xggit upgrade QA', CFBundleShortVersionString=version, CFBundleVersion={'old': '1', 'bad': '2', 'good': '3'}[name], XGGitVersion=version, XGGitChannel='test', XGGitUpdateFeed=feed, XGGitUpdateKey=pub)
        (bundle / 'Contents/Info.plist').write_bytes(plistlib.dumps(info))
        # Finder/CUA may reopen the bundle without inheriting the launcher's
        # environment. Every real fixture binary must still own only this state.
        flags = f'-X=xggit/internal/buildinfo.Version={version} -X=xggit/internal/buildinfo.Build={info["CFBundleVersion"]} -X=xggit/internal/buildinfo.Channel=test -X=xggit/internal/buildinfo.Identifier={IDENTITY} -X=xggit/internal/buildinfo.StateDirectory={state} -X=xggit/internal/buildinfo.Feed={feed} -X=xggit/internal/buildinfo.PublicKey={pub} -X=github.com/egoist/mygo.production=1 -X=github.com/egoist/mygo.packageUpdateFeed={feed} -X=github.com/egoist/mygo.packageUpdateKey={pub} -X=github.com/egoist/mygo.packageUpdateAllowHTTP=true'
        if name == 'bad':
            source = root / 'failed-start.go'
            source.write_text('package main\nimport("fmt";"os")\nfunc main(){fmt.Fprintln(os.Stderr,"intentional QA startup failure");os.Exit(78)}\n')
            run(['./scripts/go.sh', 'build', '-o', bundle / 'Contents/MacOS/xggit', source])
        else:
            run(['./scripts/go.sh', 'build', '-trimpath', '-tags', 'mygo_noinspector', '-ldflags', flags, '-o', bundle / 'Contents/MacOS/xggit', '.'])
        run(['./scripts/go.sh', 'build', '-trimpath', '-tags', 'mygo_noinspector', '-ldflags', flags, '-o', bundle / 'Contents/MacOS/matrix-driver', './scripts/update-smoke'])
        run(['codesign', '--force', '--sign', '-', '--identifier', IDENTITY, bundle])
        run(['codesign', '--verify', '--strict', bundle])
        if name != 'old':
            run(['./scripts/go.sh', 'run', './cmd/releasectl', 'pack', '--app', bundle, '--key', key, '--base-url', f'http://127.0.0.1:{port}/{name}', '--out', web / name, '--allow-loopback'])
    install_dir = root / 'install'; install_dir.mkdir()
    target = install_dir / 'xggit.app'; shutil.copytree(bundles / 'old.app', target)
    r['target'] = str(target)
    good_manifest = web / 'good/update-darwin-arm64.json'
    bad_manifest = web / 'bad/update-darwin-arm64.json'
    if not good_manifest.exists():
        good_manifest = web / 'good/update-darwin-amd64.json'; bad_manifest = web / 'bad/update-darwin-amd64.json'
    r['goodManifest'] = str(good_manifest)
    shutil.copyfile(bad_manifest, web / 'feed.json')
    env = {**os.environ, 'XGGIT_UPDATE_QA_ROOT': str(root), 'XGGIT_STATE_DIR': str(state)}

    def exercise(name, switches=(), controls=None, should_fail=True):
        write_json(control, controls or {})
        result = subprocess.run([str(target / 'Contents/MacOS/matrix-driver'), *switches], env=env, capture_output=True, text=True, timeout=120)
        tx = json.loads((state / 'updates/transaction.json').read_text())
        if not should_fail and result.returncode == 0:
            deadline = time.monotonic() + 15
            while time.monotonic() < deadline:
                try:
                    if plist(target)['XGGitVersion'] == '0.1.1':
                        break
                except FileNotFoundError:
                    pass  # The helper is between its two renames.
                time.sleep(.05)
        actual_version = plist(target)['XGGitVersion']
        record = {'case': name, 'returncode': result.returncode, 'phase': tx['Phase'], 'version': actual_version, 'stderr': result.stderr.strip(), 'transaction': tx['ID']}
        r['cases'].append(record); write_json(receipt, r)
        if should_fail:
            assert result.returncode != 0 and tx['Phase'] == 'failed' and actual_version == '0.1.0', record
        else:
            assert result.returncode == 0 and tx['Phase'] == 'staged' and actual_version == '0.1.1', record

    exercise('truncated HTTP download', controls={'truncate': True})
    exercise('canceled HTTP download', ['--cancel-after', '131072'], controls={'slow': True})
    exercise('unwritable install parent', ['--deny-parent'])
    bad = json.loads(bad_manifest.read_text()); bad['signature'] = base64.b64encode(bytes(64)).decode()
    write_json(web / 'feed.json', bad)
    exercise('wrong archive signature')
    shutil.copyfile(bad_manifest, web / 'feed.json')
    exercise('valid signed but failed-start update', should_fail=False)
    result = subprocess.run([str(target / 'Contents/MacOS/xggit')], capture_output=True, text=True, timeout=15)
    assert result.returncode == 78 and 'intentional QA startup failure' in result.stderr
    tx = json.loads((state / 'updates/transaction.json').read_text())
    assert tx['Phase'] == 'staged'
    r['failedStart'] = {'returncode': result.returncode, 'phaseAfterExit': tx['Phase'], 'noAutomaticRollback': True}
    transaction_dir = state / 'updates/transactions' / tx['ID']
    assert (transaction_dir / 'Recover.command').is_file()
    # Simulate files a future incompatible GUI may have left. Do not start it.
    write_json(session_file, {'Version': 999, 'Future': 'retained after-state draft'})
    write_json(state / 'catalog.json', {'version': 999, 'future': 'retained after-state catalog'})
    r['recoveryScript'] = str(transaction_dir / 'Recover.command')
    r['transactionDir'] = str(transaction_dir)
    r['stage'] = 'awaiting-native-recovery'
    write_json(receipt, r)
    print(json.dumps(r, ensure_ascii=False, indent=2))


def next_update(receipt):
    r = json.loads(receipt.read_text()); root = Path(r['root']); state = Path(r['state'])
    assert r['identity'] == IDENTITY and root.name.startswith('xggit-upgradefaults-')
    tx = json.loads((state / 'updates/transaction.json').read_text())
    assert tx['Phase'] == 'recovered' and plist(Path(r['target']))['XGGitVersion'] == '0.1.0'
    after = json.loads((Path(r['transactionDir']) / 'after-state.json').read_text())
    bodies = {f['Path']: base64.b64decode(f['Data']) for f in after if f.get('Exists')}
    assert json.loads(bodies['workspace/session.json'])['Version'] == 999
    assert json.loads(bodies['catalog.json'])['version'] == 999
    backup = json.loads((Path(r['transactionDir']) / 'state.json').read_text())
    original = next(base64.b64decode(f['Data']) for f in backup if f['Path'] == 'workspace/session.json')
    assert hashlib.sha256(original).hexdigest() == r['originalSessionSHA256']
    r['recovery'] = {'phase': tx['Phase'], 'afterStatePreservedFutureSession': True, 'afterStatePreservedFutureCatalog': True, 'originalLegacySessionBackupExact': True}
    shutil.copyfile(r['goodManifest'], root / 'web/feed.json')
    write_json(root / 'control.json', {})
    r['stage'] = 'awaiting-native-upgrade-0.1.2'; write_json(receipt, r)
    print(json.dumps(r['recovery'], indent=2))


def finish(receipt):
    r = json.loads(receipt.read_text()); root = Path(r['root']); state = Path(r['state'])
    assert r['identity'] == IDENTITY and root.name.startswith('xggit-upgradefaults-')
    tx = json.loads((state / 'updates/transaction.json').read_text())
    assert tx['Phase'] == 'healthy' and tx['Version'] == '0.1.2' and plist(Path(r['target']))['XGGitVersion'] == '0.1.2'
    session = json.loads((state / 'workspace/session.json').read_text())
    assert session['Version'] == 2
    pages = [p for s in session['Sessions'] for p in s['Pages']]
    assert any(p['Query']['Text'] == 'BASE' and p['Inputs']['Text'] == 'UNSUBMITTED upgrade 草稿' for p in pages)
    assert not Path(r['transactionDir']).exists()  # Single successful-update retention.
    r['final'] = {'phase': tx['Phase'], 'version': tx['Version'], 'workspaceSchema': session['Version'], 'applied': 'BASE', 'draft': 'UNSUBMITTED upgrade 草稿', 'previousFailedTransactionPruned': True}
    # Stop only the process recorded for this root, after verifying its command.
    command = subprocess.check_output(['ps', '-p', str(r['serverPID']), '-o', 'command='], text=True)
    assert 'serve-update-test.py' in command and str(root / 'web') in command
    os.kill(r['serverPID'], signal.SIGTERM)
    for name in ('fixture.key', 'fixture.key.pub'):
        (root / name).unlink()
    r['stage'] = 'complete'; write_json(receipt, r)
    print(json.dumps(r['final'], ensure_ascii=False, indent=2))


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('mode', choices=['prepare', 'next', 'finish'])
    parser.add_argument('--receipt', type=Path, required=True)
    args = parser.parse_args()
    {'prepare': prepare, 'next': next_update, 'finish': finish}[args.mode](args.receipt)
