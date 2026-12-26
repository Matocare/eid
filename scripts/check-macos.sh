#!/bin/sh
# Checks the built macOS app as macOS sees it: its signature, its processors, and a start through a
# bad link, which must end by itself without a window.
set -eu
cd "$(dirname "$0")/.."
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

# The app from the zip, because that is what a person gets.
ditto -x -k dist/matocare-eid-macos.zip "$work"
app="$work/MatoCare eID.app"
program="$app/Contents/MacOS/matocare-eid"

codesign --verify --deep --strict --verbose=2 "$app"
codesign -dv "$app"
lipo -info "$program"
for arch in x86_64 arm64; do
	otool -arch $arch -l "$program" | grep -A 4 LC_BUILD_VERSION
done

# The check in the terminal. A build machine has no reader, so it must say that and fail.
if report=$("$program" -check); then
	echo "The check without a reader does not fail."
	exit 1
fi
echo "$report"
echo "$report" | grep -q "readers: 0"

# "open -W" waits until the app has ended. An app that shows a window does not end. When the app
# ends very fast, "open" cannot find it any more and says so; the look at the processes decides.
open -W -a "$app" "matocare-eid:read?h=nowhere&k=bad" &
opened=$!
for second in $(seq 1 30); do
	if ! kill -0 $opened 2>/dev/null; then
		wait $opened
		if pgrep -x matocare-eid; then
			echo "A bad link: the app is still at work."
			exit 1
		fi
		echo "A bad link: the app ended by itself after about $second seconds."
		exit 0
	fi
	sleep 1
done
echo "A bad link: the app is still open after 30 seconds."
pkill -x matocare-eid
exit 1
