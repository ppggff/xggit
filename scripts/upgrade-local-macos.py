#!/usr/bin/env python3
"""Build a numbered candidate from committed source and install it on macOS."""
import argparse
import json
import os
from pathlib import Path
import plistlib
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[1]
DAILY = ROOT / 'build/xggit.app'
COUNTER = ROOT / '.cache/macos-build-number'


def build_number(bundle):
    with (bundle / 'Contents/Info.plist').open('rb') as file:
        return int(plistlib.load(file)['CFBundleVersion'])


def build(target, work):
    source = work / 'source'
    revision = subprocess.check_output(['git', 'rev-parse', 'HEAD'], cwd=ROOT, text=True).strip()
    subprocess.run(['git', 'clone', '--quiet', '--no-hardlinks', '--no-checkout', ROOT, source], check=True)
    subprocess.run(['git', 'checkout', '--quiet', '--detach', revision], cwd=source, check=True)
    number = build_number(target)
    if target == DAILY and COUNTER.exists():
        number = max(number, int(COUNTER.read_text()))
    (source / '.cache').mkdir(exist_ok=True)
    (source / '.cache/macos-build-number').write_text(f'{number}\n')
    env = {**os.environ, 'XGGIT_REGISTER_APP': '0'}
    if env.get('XGGIT_RELEASE_CONFIG'):
        env['XGGIT_RELEASE_CONFIG'] = str(Path(env['XGGIT_RELEASE_CONFIG']).resolve())
    subprocess.run([source / 'scripts/build-macos.sh'], cwd=source, env=env, check=True)
    return source / 'build/xggit.app'


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--target', type=Path, default=DAILY)
    parser.add_argument('--state-dir', type=Path, help='existing application state directory')
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument('--candidate', type=Path, help='install this already-built candidate')
    mode.add_argument('--build-only', type=Path, metavar='OUT.app', help='save a candidate for rehearsal')
    args = parser.parse_args()
    target = args.target.resolve(strict=True)
    if args.build_only and (args.build_only.suffix != '.app' or os.path.lexists(args.build_only)):
        parser.error('--build-only requires a new .app path')
    with tempfile.TemporaryDirectory(prefix='xggit-local-') as temp:
        candidate = args.candidate.resolve(strict=True) if args.candidate else build(target, Path(temp))
        if args.build_only:
            # mkdir claims the destination exclusively before ditto fills it.
            args.build_only.mkdir()
            subprocess.run(['/usr/bin/ditto', candidate, args.build_only], check=True)
            subprocess.run(['/usr/bin/codesign', '--verify', '--deep', '--strict', args.build_only], check=True)
            print(args.build_only.resolve())
            return
        cmd = [str(ROOT / 'scripts/go.sh'), 'run', './cmd/localupgrade', '--candidate', str(candidate), '--target', str(target)]
        if args.state_dir:
            cmd += ['--state-dir', str(args.state_dir.resolve(strict=True))]
        result = subprocess.run(cmd, cwd=ROOT, stdout=subprocess.PIPE, text=True, check=True)
        print(result.stdout, end='')
        if target == DAILY:
            number = int(json.loads(result.stdout)['build'])
            if not COUNTER.exists() or int(COUNTER.read_text()) < number:
                COUNTER.parent.mkdir(exist_ok=True)
                with tempfile.NamedTemporaryFile(mode='w', dir=COUNTER.parent, delete=False) as file:
                    file.write(f'{number}\n')
                os.replace(file.name, COUNTER)


if __name__ == '__main__':
    main()
