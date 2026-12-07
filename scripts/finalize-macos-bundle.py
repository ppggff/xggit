#!/usr/bin/env python3
"""Set a monotonically increasing local bundle build number before signing."""
from pathlib import Path
import plistlib

ROOT = Path(__file__).resolve().parent.parent


def finalize(root=ROOT):
    info_path = root / 'build/xggit.app/Contents/Info.plist'
    counter = root / '.cache/macos-build-number'
    number = int(counter.read_text().strip()) + 1 if counter.exists() else 1
    if number < 1:
        raise ValueError('Invalid local macOS build number')
    with info_path.open('rb') as f:
        info = plistlib.load(f)
    info['CFBundleVersion'] = str(number)
    with info_path.open('wb') as f:
        plistlib.dump(info, f)
    counter.parent.mkdir(parents=True, exist_ok=True)
    counter.write_text(str(number) + '\n')
    print(f'macOS bundle build: {number}')


if __name__ == '__main__':
    finalize()
