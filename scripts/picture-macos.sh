#!/bin/sh
# Takes pictures of the two windows on a Mac: the message after a start by hand, and the question
# about a practice. It is made for the build machine: it puts the app in Applications for a moment.
set -eu
cd "$(dirname "$0")/.."
app="/Applications/MatoCare eID.app"
if [ -e "$app" ]; then
	echo "The app is in Applications already. Remove it first."
	exit 1
fi
work=$(mktemp -d)
trap 'pkill -x matocare-eid || true; rm -rf "$work" "$app"' EXIT
mkdir -p dist/pictures

ditto -x -k dist/matocare-eid-macos.zip /Applications
open "$app"
sleep 8
screencapture -x dist/pictures/macos-installed.png
pgrep -x matocare-eid >/dev/null || { echo "The app shows no window: it ended."; exit 1; }
pkill -x matocare-eid

go build -o "$work/question" ./scripts/question
"$work/question" &
question=$!
sleep 8
screencapture -x dist/pictures/macos-question.png
code=0
wait $question || code=$?
echo "The question closed by itself with exit code $code (1 is a no)."
[ $code -eq 1 ]
