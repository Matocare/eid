#!/bin/sh
# Builds the Windows programs for Intel and ARM into dist/. It works on every system with Go.
set -eu
cd "$(dirname "$0")/.."
version=$(cat internal/version/VERSION)

# The name, version, publisher, icon and manifest, as normal Windows resources.
go run github.com/tc-hib/go-winres@v0.3.3 make \
	--in packaging/windows/winres.json --out cmd/matocare-eid/rsrc --arch amd64,arm64 \
	--file-version "$version" --product-version "$version"

# windowsgui: no console window. The symbols and Go's own version information stay in the file.
for arch in amd64 arm64; do
	CGO_ENABLED=0 GOOS=windows GOARCH=$arch go build -trimpath -ldflags=-H=windowsgui \
		-o "dist/matocare-eid-windows-$arch.exe" ./cmd/matocare-eid
done
