#!/bin/sh
set -eu
file=${1:?missing segment}
recordings_root=${RECORDINGS_DIR:-/recordings}
status_root=${RECORDING_STATUS_DIR:-/recording-status}
case "$file" in "$recordings_root"/*.mp4) ;; *) exit 1 ;; esac
[ -f "$file" ] || exit 1
pending="$status_root/${file#"$recordings_root"/}.pending"
mkdir -p "$(dirname "$pending")"
# Do not replace an existing pending inode: a worker may hold its lock.
touch "$pending"
