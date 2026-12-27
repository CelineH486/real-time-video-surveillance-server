#!/usr/bin/env bash

set -euo pipefail

script_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
source "${script_dir}/camera-agent-lib.sh"

assert_equal() {
  local expected="$1"
  local actual="$2"
  if [[ "${actual}" != "${expected}" ]]; then
    printf 'expected: %s\nactual:   %s\n' "${expected}" "${actual}" >&2
    exit 1
  fi
}

assert_equal 'abc%40123' "$(percent_encode 'abc@123')"
assert_equal 'abc%3A123' "$(percent_encode 'abc:123')"
assert_equal 'abc%2F123' "$(percent_encode 'abc/123')"
assert_equal 'abc%25123' "$(percent_encode 'abc%123')"
assert_equal \
  'rtsp://truck001:abc%40123@stream.example.com:8554/truck001/cam01' \
  "$(rtsp_base_url 'truck001' 'abc@123' 'rtsp://stream.example.com:8554/' 'cam01')"

assert_equal '[0:v]fps=10,scale=-2:480[main]' "$(CAMERA_SUB_ENABLED=false camera_filter_complex)"
assert_equal '[0:v]split=2[main_input][sub_input];[main_input]fps=10,scale=-2:480[main];[sub_input]fps=4,scale=-2:360[sub]' "$(CAMERA_SUB_ENABLED=true camera_filter_complex)"

echo 'camera-agent tests passed'

# Simulate capture delivering 10 frames/s while configured for 25. With
# frame-count timestamps the output lasts ~1.2s; arrival timestamps preserve
# approximately three seconds. Use only the same input arguments as the agent.
if command -v ffmpeg >/dev/null && command -v ffprobe >/dev/null && command -v python3 >/dev/null; then
  tmpdir="$(mktemp -d)"
  trap 'rm -rf "$tmpdir"' EXIT
  camera_rawvideo_input_args rgb24 16 16 25
  CAMERA_MAIN_HEIGHT=16 CAMERA_MAIN_FPS=10
  CAMERA_SUB_HEIGHT=16 CAMERA_SUB_FPS=4
  filters="$(camera_filter_complex)"
  python3 -u -c 'import sys,time
for i in range(30):
    sys.stdout.buffer.write(bytes([i * 7 % 256, 0, 0]) * 256)
    sys.stdout.buffer.flush()
    time.sleep(0.1)' |
    ffmpeg -hide_banner -loglevel error -y "${CAMERA_RAWVIDEO_INPUT_ARGS[@]}" \
      -filter_complex "$filters" \
      -map '[main]' -an -c:v mpeg4 "$tmpdir/main.mp4" \
      -map '[sub]' -an -c:v mpeg4 "$tmpdir/sub.mp4"
  for stream in main sub; do
    duration="$(ffprobe -v error -show_entries format=duration -of default=nw=1:nk=1 "$tmpdir/${stream}.mp4")"
    python3 -c 'import sys
value=float(sys.argv[1])
if not 2.0 <= value <= 10.0:
    raise SystemExit("capture timing not preserved: duration=" + str(value))' "$duration"
    fps="$(ffprobe -v error -select_streams v:0 -show_entries stream=r_frame_rate -of default=nw=1:nk=1 "$tmpdir/${stream}.mp4")"
    case "$stream:$fps" in
      main:10/1|sub:4/1) ;;
      *) echo "unexpected $stream frame rate: $fps" >&2; exit 1 ;;
    esac
    echo "${stream} capture timing test passed: ${duration}s, ${fps}fps"
  done
else
  echo 'capture timing test skipped: ffmpeg, ffprobe or python3 unavailable'
fi
