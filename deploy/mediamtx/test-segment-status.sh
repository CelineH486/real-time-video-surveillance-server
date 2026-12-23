#!/bin/sh
set -eu
script_dir=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
test_dir=$(mktemp -d)
trap 'rm -rf "$test_dir"' EXIT HUP INT TERM
export RECORDINGS_DIR="$test_dir/recordings" RECORDING_STATUS_DIR="$test_dir/status"
mkdir -p "$RECORDINGS_DIR/truck/cam01/main"
video="$RECORDINGS_DIR/truck/cam01/main/video.mp4"
marker="$RECORDING_STATUS_DIR/truck/cam01/main/video.mp4.complete"
ffmpeg -v error -f lavfi -i color=c=black:s=64x64:r=1 -t 1 -c:v mpeg4 -y "$video"
"$script_dir/segment-status.sh" "$video"
[ "$(cat "$marker")" = "$(stat -c %s "$video")" ]
rm "$marker"
printf 'broken' > "$video"
if "$script_dir/segment-status.sh" "$video" 2>/dev/null; then echo 'invalid video accepted' >&2; exit 1; fi
[ ! -e "$marker" ]
ffmpeg -v error -f lavfi -i anullsrc -t 1 -c:a aac -y "$video"
if "$script_dir/segment-status.sh" "$video" 2>/dev/null; then echo 'audio-only file accepted' >&2; exit 1; fi
[ ! -e "$marker" ]
echo 'segment validation tests passed'
