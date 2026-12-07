#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."
root="$PWD"

tmpdir="${TMPDIR:-/tmp}"
tmp="$(mktemp -d "${tmpdir%/}/yt-dlparr-dev.XXXXXX")"
pids=()
cleanup() {
  local pid
  for pid in "${pids[@]+"${pids[@]}"}"; do
    kill "$pid" 2>/dev/null || true
  done
  wait 2>/dev/null || true
  rm -rf "$tmp"
}
trap cleanup EXIT
trap 'exit 130' INT TERM

mkdir -p "$tmp/bin" "$tmp/data" "$tmp/video" "$tmp/audio"

if [[ "${YTDLPARR_DEV_REAL:-}" == 1 ]]; then
  echo "dev: using yt-dlp, ffmpeg and deno from PATH" >&2
else
  fixtures="$root/internal/ytdlp/ytdlptest/testdata/fixtures"
  (cd internal/ytdlp/ytdlptest/testdata/fakeytdlp &&
    go build -o "$tmp/bin/yt-dlp" -ldflags="-X 'main.fixturesDir=$fixtures'" .)
  ln -s yt-dlp "$tmp/bin/ffmpeg"
  ln -s yt-dlp "$tmp/bin/deno"
  export PATH="$tmp/bin:$PATH"
  echo "dev: fake yt-dlp; paste https://fixtures.invalid/audio into the form" >&2
fi

go build -o "$tmp/yt-dlparr" ./cmd/yt-dlparr

YTDLPARR_ALLOWED_HOSTS=localhost,127.0.0.1 \
  YTDLPARR_DATA_DIR="$tmp/data" \
  YTDLPARR_VIDEO_DIR="$tmp/video" \
  YTDLPARR_AUDIO_DIR="$tmp/audio" \
  "$tmp/yt-dlparr" &
pids+=("$!")

npm run dev --prefix web &
pids+=("$!")

echo "dev: saved files go to $tmp/audio and $tmp/video" >&2
while kill -0 "${pids[0]}" 2>/dev/null && kill -0 "${pids[1]}" 2>/dev/null; do
  sleep 1
done
