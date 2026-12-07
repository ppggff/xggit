#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
python3 scripts/build-macos-config.py
./scripts/build-icon-macos.sh
python3 scripts/bundle-notices.py
python3 scripts/build-layered-icon-macos.py
bundle_id=$(python3 -c 'import plistlib; print(plistlib.load(open("build/xggit.app/Contents/Info.plist", "rb"))["CFBundleIdentifier"])')
codesign --force --sign "${XGGIT_CODESIGN_IDENTITY:--}" --identifier "$bundle_id.ctl" build/xggit.app/Contents/MacOS/xggitctl
codesign --force --sign "${XGGIT_CODESIGN_IDENTITY:--}" --identifier "$bundle_id" build/xggit.app
codesign --verify --strict build/xggit.app
touch build/xggit.app/Contents build/xggit.app
if [ "${XGGIT_REGISTER_APP:-1}" = "1" ]; then
  /System/Library/Frameworks/CoreServices.framework/Frameworks/LaunchServices.framework/Support/lsregister -f "$PWD/build/xggit.app"
fi
