#!/usr/bin/env bash

percent_encode() {
  local input="${1-}"
  local output=""
  local character hex index

  LC_ALL=C
  for ((index = 0; index < ${#input}; index++)); do
    character="${input:index:1}"
    case "${character}" in
      [a-zA-Z0-9.~_-]) output+="${character}" ;;
      *)
        printf -v hex '%02X' "'${character}"
        output+="%${hex}"
        ;;
    esac
  done
  printf '%s' "${output}"
}

rtsp_base_url() {
  local truck_id="$1"
  local password="$2"
  local server="$3"
  local camera_id="$4"

  server="${server#rtsp://}"
  server="${server%/}"
  printf 'rtsp://%s:%s@%s/%s/%s' \
    "$(percent_encode "${truck_id}")" \
    "$(percent_encode "${password}")" \
    "${server}" \
    "$(percent_encode "${truck_id}")" \
    "$(percent_encode "${camera_id}")"
}

# resolve_camera_encoder selects the video encoder based on CAMERA_ENCODER
# (auto | mpp | x264) and RK3588 MPP availability, never hardcoding one backend.
resolve_camera_encoder() {
  local mode="${1:-auto}"
  local mpp_available="${2:-false}"

  case "${mode}" in
    x264|libx264)
      printf 'libx264'
      ;;
    mpp|rkmpp)
      if [[ "${mpp_available}" == "true" ]]; then
        printf 'h264_rkmpp'
      else
        printf 'libx264'
      fi
      ;;
    auto|*)
      if [[ "${mpp_available}" == "true" ]]; then
        printf 'h264_rkmpp'
      else
        printf 'libx264'
      fi
      ;;
  esac
}

# Rawvideo has no timestamps. Use arrival time so dropped capture frames do
# not make the RTSP timeline run slower than elapsed time.
camera_rawvideo_input_args() {
  local pixel_format="$1" width="$2" height="$3" fps="$4"
  CAMERA_RAWVIDEO_INPUT_ARGS=(
    -f rawvideo -pixel_format "$pixel_format" -video_size "${width}x${height}"
    -framerate "$fps" -use_wallclock_as_timestamps 1 -i pipe:0
  )
}

# Drop excess frames before scaling to avoid scaling frames that will not be encoded.
camera_filter_complex() {
  if [[ "${CAMERA_SUB_ENABLED:-true}" == "false" ]]; then
    printf '[0:v]fps=%s,scale=-2:%s[main]' "${CAMERA_MAIN_FPS:-10}" "${CAMERA_MAIN_HEIGHT:-480}"
    return
  fi
  printf '[0:v]split=2[main_input][sub_input];[main_input]fps=%s,scale=-2:%s[main];[sub_input]fps=%s,scale=-2:%s[sub]' \
    "${CAMERA_MAIN_FPS:-10}" "${CAMERA_MAIN_HEIGHT:-480}" \
    "${CAMERA_SUB_FPS:-4}" "${CAMERA_SUB_HEIGHT:-360}"
}
