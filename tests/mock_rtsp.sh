#!/usr/bin/env bash
# Demonstration streams only, bound to this computer; no camera or external traffic.
set -euo pipefail
mode=${1:-serve}
rtsp_port=${RTSP_TEST_PORT:-18554}
mtx=${MEDIAMTX:-mediamtx}
tmp=$(mktemp -d)
pids=()
cleanup() {
  for pid in "${pids[@]}"; do kill "$pid" 2>/dev/null || true; done
  for pid in "${pids[@]}"; do wait "$pid" 2>/dev/null || true; done
  rm -rf "$tmp"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
command -v "$mtx" >/dev/null || { echo "请安装 MediaMTX，或设置 MEDIAMTX=/path/to/mediamtx"; exit 1; }
command -v ffmpeg >/dev/null
[[ "$rtsp_port" =~ ^[0-9]+$ ]] && ((10#$rtsp_port >= 1024 && 10#$rtsp_port <= 65535)) || exit 2
cat > "$tmp/config.yml" <<YAML
logLevel: warn
api: false
metrics: false
pprof: false
playback: false
rtsp: true
rtspAddress: 127.0.0.1:$rtsp_port
rtspTransports: [tcp]
rtmp: false
hls: false
webrtc: false
srt: false
paths:
  north:
  south:
YAML
"$mtx" "$tmp/config.yml" > "$tmp/mediamtx.log" 2>&1 & pids+=("$!")
sleep 0.7
kill -0 "${pids[0]}" 2>/dev/null || { cat "$tmp/mediamtx.log"; exit 1; }
for cam in north south; do
  if [[ "$cam" == north ]]; then video='testsrc2=s=384x216:r=12'; else video='smptebars=s=384x216:r=12'; fi
  ffmpeg -nostdin -hide_banner -loglevel error -re -f lavfi -i "$video" -an -c:v libx264 -threads 1 -preset ultrafast -tune zerolatency -g 12 -pix_fmt yuv420p -f rtsp -rtsp_transport tcp "rtsp://127.0.0.1:$rtsp_port/$cam" > "$tmp/$cam.log" 2>&1 &
  pids+=("$!")
done
sleep 1.5
kill -0 "${pids[1]}" "${pids[2]}" 2>/dev/null || { cat "$tmp/"*.log; exit 1; }
printf '%s\n' "rtsp://127.0.0.1:$rtsp_port/north" "rtsp://127.0.0.1:$rtsp_port/south"
if [[ "$mode" == verify ]]; then
  readers=()
  for cam in north south; do
    ffmpeg -nostdin -hide_banner -loglevel error -rtsp_transport tcp -timeout 6000000 -i "rtsp://127.0.0.1:$rtsp_port/$cam" -an -c:v rawvideo -threads 1 -frames:v 24 -f framemd5 "$tmp/$cam.frames" &
    readers+=("$!")
    pids+=("$!")
  done
  for pid in "${readers[@]}"; do wait "$pid"; done
  for cam in north south; do
    [[ $(grep -cv '^#' "$tmp/$cam.frames") == 24 ]]
    echo "$cam: decoded 24 frames at 384x216"
  done
  north=$(grep -m 1 -v '^#' "$tmp/north.frames")
  south=$(grep -m 1 -v '^#' "$tmp/south.frames")
  [[ ${north##*,} != "${south##*,}" ]]
  echo "Simultaneous streams contain distinct content."
elif [[ "$mode" == serve ]]; then
  wait "${pids[0]}"
else
  exit 2
fi
