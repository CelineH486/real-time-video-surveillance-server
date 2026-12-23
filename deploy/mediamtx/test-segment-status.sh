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
# Completed files are durably queued and failed jobs remain for retry.
export RECORDING_VALIDATION_RUN_ONCE=true SEGMENT_VALIDATOR="$script_dir/segment-status.sh"
printf 'broken' > "$video"
"$script_dir/segment-enqueue.sh" "$video"
pending="$RECORDING_STATUS_DIR/truck/cam01/main/video.mp4.pending"
[ -f "$pending" ]
"$script_dir/segment-queue-worker.sh"
[ -f "$pending" ]
[ -f "$video" ]
[ ! -e "$marker" ]
ffmpeg -v error -f lavfi -i color=c=black:s=64x64:r=1 -t 1 -c:v mpeg4 -y "$video"
"$script_dir/segment-queue-worker.sh"
[ ! -e "$pending" ]
[ -s "$marker" ]
echo 'queue failure and retry tests passed'
# Multiple workers processing the same job must not overlap.
mkdir -p "$test_dir/bin"
cat > "$test_dir/bin/validator" <<'MOCK'
#!/bin/sh
if ! mkdir "$TEST_PROBE_GUARD" 2>/dev/null; then
  echo 'overlapping validation' >&2
  exit 1
fi
sleep 0.2
rmdir "$TEST_PROBE_GUARD"
printf 'done' > "$TEST_DONE"
MOCK
chmod +x "$test_dir/bin/validator"
export TEST_PROBE_GUARD="$test_dir/probe-guard" TEST_DONE="$test_dir/done" SEGMENT_VALIDATOR="$test_dir/bin/validator"
"$script_dir/segment-enqueue.sh" "$video"
"$script_dir/segment-queue-worker.sh" &
first_pid=$!
"$script_dir/segment-queue-worker.sh" &
second_pid=$!
wait "$first_pid"
wait "$second_pid"
[ ! -e "$pending" ]
[ -s "$TEST_DONE" ]
echo 'queue concurrency test passed'
