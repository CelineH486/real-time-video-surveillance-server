#!/bin/sh
set -eu
file=${1:?missing segment}
recordings_root=${RECORDINGS_DIR:-/recordings}
status_root=${RECORDING_STATUS_DIR:-/recording-status}
case "$file" in "$recordings_root"/*.mp4) ;; *) exit 1 ;; esac
[ -f "$file" ] || exit 1
# Bound concurrent probes. Waiting hooks are replayed by start.sh on restart.
exec 9> /tmp/recording-segment-validation.lock
flock -x 9
[ -f "$file" ] || exit 1
before=$(stat -c '%s:%Y:%i' "$file")
size=${before%%:*}
[ "$size" -gt 0 ] || exit 1
# Inspect the container and first video track without decoding every frame.
metadata=$(timeout 30s ffprobe -v error -select_streams v:0 \
  -show_entries stream=codec_type:format=duration \
  -of default=noprint_wrappers=1 "$file" </dev/null) || exit 1
printf '%s\n' "$metadata" | awk -F= '
  $1 == "codec_type" && $2 == "video" { video = 1 }
  $1 == "duration" && $2 ~ /^[0-9]+([.][0-9]+)?$/ && $2 + 0 > 0 && $2 + 0 <= 86400 { duration = 1 }
  END { exit !(video && duration) }
' || exit 1
[ "$before" = "$(stat -c '%s:%Y:%i' "$file")" ] || exit 1
marker="$status_root/${file#"$recordings_root"/}.complete"
mkdir -p "$(dirname "$marker")"
tmp="$marker.tmp.$$"
trap 'rm -f "$tmp"' EXIT HUP INT TERM
printf '%s\n' "$size" > "$tmp"
mv -f "$tmp" "$marker"
