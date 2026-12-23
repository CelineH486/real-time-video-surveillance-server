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
# Two hooks must never run ffprobe concurrently.
mkdir -p "$test_dir/bin"
cat > "$test_dir/bin/ffprobe" <<'MOCK'
#!/bin/sh
if ! mkdir "$TEST_PROBE_GUARD" 2>/dev/null; then
  echo 'overlapping probes' >&2
  exit 1
fi
sleep 0.2
rmdir "$TEST_PROBE_GUARD"
printf 'codec_type=video\nduration=1.0\n'
MOCK
chmod +x "$test_dir/bin/ffprobe"
export TEST_PROBE_GUARD="$test_dir/probe-guard" PATH="$test_dir/bin:$PATH"
second="$RECORDINGS_DIR/truck/cam01/main/second.mp4"
printf 'first' > "$video"
printf 'second' > "$second"
"$script_dir/segment-status.sh" "$video" &
first_pid=$!
"$script_dir/segment-status.sh" "$second" &
second_pid=$!
wait "$first_pid"
wait "$second_pid"
[ -s "$marker" ]
[ -s "$RECORDING_STATUS_DIR/truck/cam01/main/second.mp4.complete" ]
echo 'segment concurrency test passed'
