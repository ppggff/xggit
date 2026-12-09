#!/usr/bin/env python3
"""Validate public release metadata and build without interpolating shell code."""
import base64
import json
import os
from pathlib import Path
import plistlib
import re
import shlex
import subprocess
from urllib.parse import urlsplit
import importlib.util

ROOT=Path(__file__).resolve().parent.parent
RELEASE_NOTES_RESOURCE = "ReleaseNotes.md"

def bundle_release_notes(contents, source):
    target = contents / "Resources" / RELEASE_NOTES_RESOURCE
    if not source:
        target.unlink(missing_ok=True)
        return
    with Path(source).open("rb") as stream:
        notes = stream.read((64 << 10) + 1)
    if not notes.strip() or len(notes) > 64 << 10:
        raise ValueError("release notes must contain up to 64 KiB of UTF-8 Markdown")
    notes.decode("utf-8")
    target.parent.mkdir(parents=True, exist_ok=True)
    target.write_bytes(notes)

def profile():
    data={}
    if path:=os.environ.get('XGGIT_RELEASE_CONFIG'):
        data=json.loads(Path(path).read_text())
    allowed={'version','channel','identifier','feed','publicKey'}
    if set(data)-allowed: raise ValueError('Unknown release profile fields')
    data={'version':(ROOT/'VERSION').read_text().strip(),'channel':'development','identifier':'dev.xggit.desktop','feed':'','publicKey':'',**data}
    if len(data['version'])>64 or not re.fullmatch(r'\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?',data['version']):raise ValueError('Invalid release version')
    if data['channel'] not in {'development','stable','beta','test'}:raise ValueError('Invalid channel')
    if not re.fullmatch(r'[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)+',data['identifier']):raise ValueError('Invalid bundle identity')
    if bool(data['feed'])!=bool(data['publicKey']):raise ValueError('Set both feed and publicKey')
    if data['channel'] in {'stable','beta'} and not data['feed']:
        raise ValueError('Stable and beta release profiles require an HTTPS feed and an Ed25519 public key')
    if data['feed']:
        feed=urlsplit(data['feed'])
        local=feed.scheme=='http' and feed.hostname in {'127.0.0.1','::1','localhost'} and data['channel']=='test'
        if not(feed.scheme=='https' or local) or not feed.hostname or feed.username or feed.password:raise ValueError('Updates require HTTPS (loopback allowed only for test profiles)')
        if any(c.isspace() or c in "\"'" for c in data['feed']):raise ValueError('Encode special characters in feed URL')
        if len(base64.b64decode(data['publicKey'],validate=True))!=32:raise ValueError('Expected Ed25519 public key')
    return data

def main():
    data=profile()
    state = os.environ.get('XGGIT_TEST_STATE_DIR')
    if state and (data['channel'] != 'test' or not Path(state).is_absolute()):
        raise ValueError('An isolated state directory requires an absolute path and the test channel')
    bundle=ROOT/'build/xggit.app/Contents'
    (bundle/'MacOS').mkdir(parents=True,exist_ok=True)
    bundle_release_notes(bundle, os.environ.get("XGGIT_RELEASE_NOTES"))
    info={'CFBundleName':'xggit','CFBundleDisplayName':'xggit','CFBundleIdentifier':data['identifier'],'CFBundleExecutable':'xggit','CFBundleIconFile':'xggit.icns','CFBundlePackageType':'APPL','CFBundleShortVersionString':data['version'].split('-')[0],'NSHighResolutionCapable':True,'XGGitVersion':data['version'],'XGGitChannel':data['channel'],'XGGitUpdateFeed':data['feed'],'XGGitUpdateKey':data['publicKey']}
    if state:
        info['XGGitStateDirectory'] = state
    with (bundle/'Info.plist').open('wb') as f:plistlib.dump(info,f)
    spec=importlib.util.spec_from_file_location('xggit_finalize',ROOT/'scripts/finalize-macos-bundle.py')
    finalizer=importlib.util.module_from_spec(spec)
    spec.loader.exec_module(finalizer)
    finalizer.finalize()
    with (bundle/'Info.plist').open('rb') as f:info=plistlib.load(f)
    target=subprocess.check_output([str(ROOT/'scripts/go.sh'),'env','GOARCH'],text=True).strip()
    info['XGGitTarget']='darwin-'+target
    with (bundle/'Info.plist').open('wb') as f:plistlib.dump(info,f)
    values={'Version':data['version'],'Build':info['CFBundleVersion'],'Channel':data['channel'],'Identifier':data['identifier'],'Feed':data['feed'],'PublicKey':data['publicKey']}
    if state:
        values['FixedStateDirectory'] = state
    flags=['-X=xggit/internal/buildinfo.'+key+'='+value for key,value in values.items()]
    flags+=['-X=github.com/egoist/mygo.production=1','-X=github.com/egoist/mygo.packageUpdateAllowHTTP='+('true' if data['channel']=='test' else 'false'),'-X=github.com/egoist/mygo.packageUpdateFeed='+data['feed'],'-X=github.com/egoist/mygo.packageUpdateKey='+data['publicKey']]
    subprocess.run([str(ROOT/'scripts/go.sh'),'build','-trimpath','-tags','mygo_noinspector','-ldflags',shlex.join(flags),'-o',str(bundle/'MacOS/xggit'),'.'],cwd=ROOT,check=True)
    subprocess.run([str(ROOT/'scripts/go.sh'),'build','-trimpath','-tags','mygo_noinspector','-ldflags',shlex.join(flags),'-o',str(bundle/'MacOS/xggitctl'),'./cmd/xggitctl'],cwd=ROOT,check=True)

if __name__=='__main__':main()
