#!/usr/bin/env bash
# Runs the local image in the foreground with the hardened flags docker/compose.yaml uses:
# read-only root, an exec /tmp, no capabilities, no new privileges.
# Folders live in .cache/run-image/; on Linux they must be writable by 1000:1000.
# Usage: scripts/run-image.sh [image]   (PORT=8080 by default)
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

image="${1:-yt-dlparr:local}"
port="${PORT:-8080}"
dir="$PWD/.cache/run-image"
mkdir -p "$dir/data" "$dir/video" "$dir/audio"

tty=()
if [[ -t 0 && -t 1 ]]; then
  tty=(--interactive --tty)
fi

exec docker run --rm ${tty[@]+"${tty[@]}"} \
  --read-only \
  --tmpfs /tmp:exec,mode=1777,size=512m \
  --cap-drop ALL \
  --security-opt no-new-privileges \
  --stop-timeout 15 \
  --publish "127.0.0.1:${port}:8080" \
  --volume "$dir/data:/data" \
  --volume "$dir/video:/media/video" \
  --volume "$dir/audio:/media/audio" \
  --env YTDLPARR_VIDEO_DIR=/media/video \
  --env YTDLPARR_AUDIO_DIR=/media/audio \
  --env YTDLPARR_ALLOWED_HOSTS=localhost,127.0.0.1 \
  "$image"
