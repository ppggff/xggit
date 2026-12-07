#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
iconset=build/xggit.iconset
mkdir -p "$iconset" build/xggit.app/Contents/Resources
for size in 16 32 128 256 512; do
    sips -z "$size" "$size" assets/icon-macos.png --out "$iconset/icon_${size}x${size}.png" >/dev/null
    retina=$((size * 2))
    sips -z "$retina" "$retina" assets/icon-macos.png --out "$iconset/icon_${size}x${size}@2x.png" >/dev/null
done
iconutil -c icns "$iconset" -o build/xggit.app/Contents/Resources/xggit.icns
