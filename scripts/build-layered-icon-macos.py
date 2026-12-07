#!/usr/bin/env python3
"""Compile Icon Composer artwork when Xcode is available; preserve ICNS fallback."""
import argparse
import json
import os
from pathlib import Path
import plistlib
import shutil
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parent.parent

def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--mode', choices=['auto', 'layered', 'legacy'], default=os.environ.get('XGGIT_ICON_MODE', 'auto'))
    args = parser.parse_args()
    contents = ROOT / 'build/xggit.app/Contents'
    resources = contents / 'Resources'
    info_path = contents / 'Info.plist'
    with info_path.open('rb') as f:
        info = plistlib.load(f)
    # Never leave a previous build's layered catalog active in a fallback build.
    for name in ['Assets.car', 'xggit-layered-icon']:
        (resources / name).unlink(missing_ok=True)
    info.pop('CFBundleIconName', None)
    with info_path.open('wb') as f:
        plistlib.dump(info, f)
    tool = subprocess.run(['xcrun', '--find', 'actool'], capture_output=True, text=True) if args.mode != 'legacy' else None
    if args.mode == 'legacy' or tool.returncode != 0:
        if args.mode == 'layered':
            raise SystemExit('Layered icon requires Xcode 26+ actool. Install/select Xcode, or set DEVELOPER_DIR; no layered icon was built.')
        print('App icon: legacy ICNS (layered compiler unavailable or legacy mode selected).')
        return
    with tempfile.TemporaryDirectory(prefix='xggit-icon-') as directory:
        out = Path(directory)
        partial = out / 'partial.plist'
        subprocess.run(['xcrun', 'actool', str(ROOT / 'assets/xggit.icon'),
                        '--compile', str(out), '--output-partial-info-plist', str(partial),
                        '--app-icon', 'xggit', '--platform', 'macosx', '--target-device', 'mac',
                        '--minimum-deployment-target', '12.0', '--development-region', 'en',
                        '--include-all-app-icons', '--output-format', 'human-readable-text'], check=True)
        catalog = out / 'Assets.car'
        if not catalog.is_file() or catalog.stat().st_size == 0:
            raise SystemExit('actool did not produce a layered Assets.car; icon was not activated.')
        with partial.open('rb') as f:
            info.update(plistlib.load(f))
        info['CFBundleIconName'] = 'xggit'
        info['CFBundleIconFile'] = 'xggit.icns'
        shutil.copy2(catalog, resources / 'Assets.car')
        with info_path.open('wb') as f:
            plistlib.dump(info, f)
        # The runtime must not override a system layered icon with a PNG.
        (resources / 'xggit-layered-icon').write_text('xggit\n')
    print('App icon: layered Assets.car + legacy xggit.icns.')

if __name__ == '__main__':
    main()
