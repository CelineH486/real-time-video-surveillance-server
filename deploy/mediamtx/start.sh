#!/bin/sh
set -eu
workers=${RECORDING_VALIDATION_WORKERS:-1}
case "$workers" in ''|*[!0-9]*|0) echo 'Invalid RECORDING_VALIDATION_WORKERS' >&2; exit 1 ;; esac
[ "$workers" -le 32 ] || { echo 'RECORDING_VALIDATION_WORKERS must be 1 to 32' >&2; exit 1; }
# Recover existing unmarked segments. Snapshot before accepting new streams.
find /recordings -type f -name '*.mp4' > /tmp/recording-recovery-list
while IFS= read -r file; do
  marker="/recording-status/${file#/recordings/}.complete"
  if [ ! -f "$marker" ] || [ "$(cat "$marker" 2>/dev/null || true)" != "$(stat -c %s "$file")" ]; then
    /segment-enqueue.sh "$file" || echo "Could not queue recording: $file" >&2
  fi
done < /tmp/recording-recovery-list &
i=0
while [ "$i" -lt "$workers" ]; do
  (while :; do /segment-queue-worker.sh || echo "recording validation worker exited" >&2; sleep 5; done) &
  i=$((i + 1))
done
exec /mediamtx "$@"
