#!/usr/bin/env bash
# Runs the Go server and the Vite dev server together; Ctrl-C stops both.
#
# The server runs on the fake yt-dlp (internal/ytdlp/ytdlptest/testdata/fakeytdlp),
# built here the same way ytdlptest.Build does it, first on PATH with its
# ffmpeg and deno links. Paste https://fixtures.invalid/audio (or /failure)
# into the form. YTDLPARR_DEV_REAL=1 uses the yt-dlp, ffmpeg and deno on PATH.
#
# Data and save folders are temporary and removed on exit. Vite proxies /api,
# /livez and /readyz to the server on port 8080.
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

# Vite's proxy keeps the browser's Host, localhost:5173.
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
