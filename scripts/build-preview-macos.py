#!/usr/bin/env python3
"""Build an independent current-version preview; never overwrite the daily app."""
import argparse
from pathlib import Path
import json,plistlib,shlex,shutil,subprocess,tempfile

ROOT=Path(__file__).resolve().parents[1]
IDENTIFIER='dev.xggit.preview'

def owned(bundle):
    return plistlib.loads((bundle/'Contents/Info.plist').read_bytes())['CFBundleIdentifier']==IDENTIFIER

def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        '--state-dir', type=Path,
        default=Path.home() / 'Library/Application Support/xggit-preview',
        help='absolute Preview state directory on the Mac that will run the bundle',
    )
    args = parser.parse_args()
    if not args.state_dir.is_absolute():
        parser.error('--state-dir must be an absolute path on the destination Mac')
    state = str(args.state_dir)
    source=ROOT/'build/xggit.app/Contents'
    if not (source/'Resources').is_dir():
        raise SystemExit('Build the base macOS resources first with scripts/build-macos.sh')
    destination=ROOT/'build/xggit-preview.app'
    previous=ROOT/'build/xggit-preview-previous.app'
    for p in [destination,previous]:
        if p.exists() and not owned(p):raise SystemExit('Refusing to replace an unrelated app: '+str(p))
    counter=ROOT/'.cache/macos-preview-build-number'
    number=max(257,int(counter.read_text()) if counter.exists() else 0)+1
    directory=Path(tempfile.mkdtemp(prefix='preview-build-',dir=ROOT/'build'))
    bundle=directory/'xggit-preview.app';contents=bundle/'Contents'
    try:
        shutil.copytree(source/'Resources',contents/'Resources')
        (contents/'Resources/ReleaseNotes.md').unlink(missing_ok=True)
        (contents/'MacOS').mkdir()
        info=plistlib.loads((source/'Info.plist').read_bytes())
        target = subprocess.check_output([str(ROOT/'scripts/go.sh'), 'env', 'GOARCH'], text=True).strip()
        version=(ROOT/'VERSION').read_text().strip()
        info.update(
            CFBundleIdentifier=IDENTIFIER, CFBundleName='xggit Preview',
            CFBundleDisplayName='xggit 预览', CFBundleVersion=str(number),
            CFBundleShortVersionString=version.split('-')[0], XGGitVersion=version,
            XGGitChannel='test', XGGitTarget=f'darwin-{target}', XGGitUpdateFeed='',
            XGGitUpdateKey='', XGGitStateDirectory=state,
        )
        (contents/'Info.plist').write_bytes(plistlib.dumps(info))
        values = {
            'Version': version, 'Build': str(number), 'Channel': 'test',
            'Identifier': IDENTIFIER, 'FixedStateDirectory': state,
        }
        flags=[]
        for key,value in values.items():flags+=['-X','xggit/internal/buildinfo.'+key+'='+value]
        flags+=['-X','github.com/egoist/mygo.production=1']
        subprocess.run([str(ROOT/'scripts/go.sh'),'build','-trimpath','-tags','mygo_noinspector','-ldflags',shlex.join(flags),'-o',str(contents/'MacOS/xggit'),'.'],cwd=ROOT,check=True)
        subprocess.run([str(ROOT/'scripts/go.sh'),'build','-trimpath','-tags','mygo_noinspector','-ldflags',shlex.join(flags),'-o',str(contents/'MacOS/xggitctl'),'./cmd/xggitctl'],cwd=ROOT,check=True)
        subprocess.run(['codesign','--force','--sign','-','--identifier',IDENTIFIER+'.ctl',str(contents/'MacOS/xggitctl')],check=True)
        subprocess.run(['codesign','--force','--sign','-','--identifier',IDENTIFIER,str(bundle)],check=True)
        subprocess.run(['codesign','--verify','--deep','--strict',str(bundle)],check=True)
        if previous.exists():shutil.rmtree(previous)
        if destination.exists():destination.rename(previous)
        bundle.rename(destination)
        counter.parent.mkdir(exist_ok=True);counter.write_text(str(number)+'\n')
        print(json.dumps({'bundle':str(destination),'build':number,'stateDirectory':state},ensure_ascii=False))
    finally:shutil.rmtree(directory)

if __name__=='__main__':main()
