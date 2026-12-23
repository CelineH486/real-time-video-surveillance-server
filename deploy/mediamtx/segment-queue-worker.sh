#!/bin/sh
set -eu
recordings_root=${RECORDINGS_DIR:-/recordings}
status_root=${RECORDING_STATUS_DIR:-/recording-status}
validator=${SEGMENT_VALIDATOR:-/segment-status.sh}
interval=${RECORDING_VALIDATION_RETRY_SECONDS:-10}
case "$interval" in ''|*[!0-9]*|0) echo 'Invalid RECORDING_VALIDATION_RETRY_SECONDS' >&2; exit 1 ;; esac
mkdir -p "$status_root"
process_one() (
  pending=$1
  # The pending inode is the lock; enqueuers touch rather than replace it.
  exec 9< "$pending" || exit 0
  flock -n 9 || exit 0
  [ -f "$pending" ] || exit 0
  rel=${pending#"$status_root"/}
  case "$rel" in *.mp4.pending) ;; *) exit 1 ;; esac
  file="$recordings_root/${rel%.pending}"
  if "$validator" "$file"; then
    rm -f "$pending"
  else
    echo "recording validation failed, will retry: $file" >&2
  fi
)
while :; do
  # Generated recording paths do not contain newlines.
  find "$status_root" -type f -name '*.mp4.pending' -print | while IFS= read -r pending; do
    process_one "$pending" || echo "recording queue error: $pending" >&2
  done
  count=$(find "$status_root" -type f -name '*.mp4.pending' -print | wc -l)
  [ "$count" -eq 0 ] || echo "recording validation pending: $count"
  [ "${RECORDING_VALIDATION_RUN_ONCE:-false}" = true ] && exit 0
  sleep "$interval"
done
