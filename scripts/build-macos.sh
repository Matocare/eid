#!/bin/sh
# Builds the macOS app for Intel and Apple silicon into dist/. It needs a Mac with Xcode's
# command-line tools.
set -eu
cd "$(dirname "$0")/.."
version=$(cat internal/version/VERSION)
app="dist/MatoCare eID.app"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

rm -rf "$app"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"

export MACOSX_DEPLOYMENT_TARGET=13.0
for arch in amd64 arm64; do
	CGO_ENABLED=1 GOOS=darwin GOARCH=$arch go build -trimpath -o "$work/$arch" ./cmd/matocare-eid
done
lipo -create -output "$app/Contents/MacOS/matocare-eid" "$work/amd64" "$work/arm64"

sed "s/@VERSION@/$version/" packaging/macos/Info.plist >"$app/Contents/Info.plist"
plutil -lint "$app/Contents/Info.plist"

mkdir "$work/icon.iconset"
for size in 16 32 128 256 512; do
	sips -z $size $size packaging/icon.png --out "$work/icon.iconset/icon_${size}x$size.png" >/dev/null
done
iconutil -c icns -o "$app/Contents/Resources/icon.icns" "$work/icon.iconset"

# Apple silicon starts no program without a signature. This one names nobody.
codesign --force --sign - "$app"
rm -f dist/matocare-eid-macos.zip
ditto -c -k --keepParent "$app" dist/matocare-eid-macos.zip
