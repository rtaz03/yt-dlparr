#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."
root="$PWD"

port="${YTDLPARR_E2E_PORT:?set by web/playwright.config.ts}"
dir="${YTDLPARR_E2E_DIR:-${TMPDIR:-/tmp}/yt-dlparr-e2e-${port}}"
dir="${dir%/}"
case "$(basename "$dir")" in
yt-dlparr-e2e*) ;;
*)
  echo "e2e-server: YTDLPARR_E2E_DIR must end in a folder named yt-dlparr-e2e*, got '${dir}'" >&2
  exit 2
  ;;
esac

scripts/build.sh >&2

rm -rf "$dir"
mkdir -p "$dir/bin" "$dir/data" "$dir/video" "$dir/audio"

fixtures="$root/internal/ytdlp/ytdlptest/testdata/fixtures"
(cd internal/ytdlp/ytdlptest/testdata/fakeytdlp &&
  go build -o "$dir/bin/yt-dlp" -ldflags="-X 'main.fixturesDir=$fixtures'" .)
for tool in ffmpeg deno; do
  if ! command -v "$tool" >/dev/null; then
    ln -s yt-dlp "$dir/bin/$tool"
  fi
done

export PATH="$dir/bin:$PATH"
export YTDLPARR_PORT="$port"
export YTDLPARR_ALLOWED_HOSTS=127.0.0.1
export YTDLPARR_DATA_DIR="$dir/data"
export YTDLPARR_VIDEO_DIR="$dir/video"
export YTDLPARR_AUDIO_DIR="$dir/audio"
export YTDLPARR_VIDEO_TEMPLATE="%(title)s [%(id)s].%(ext)s"
export YTDLPARR_AUDIO_TEMPLATE="Music/%(title)s [%(id)s].%(ext)s"
exec "$root/bin/yt-dlparr"
