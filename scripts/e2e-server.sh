#!/usr/bin/env bash
# Serves the built binary for the Playwright journeys (web/playwright.config.ts
# starts it and stops it with SIGTERM).
#
# Builds the UI and the binary (scripts/build.sh) and the fake yt-dlp, the way
# ytdlptest.Build does it, then empties and recreates YTDLPARR_E2E_DIR with a
# bin folder, a data folder and two save folders. The fake goes first on PATH.
# A real ffmpeg or deno on PATH is kept; a missing one is stood in for by the
# fake, which answers -version (all the startup checks ask) and is never run
# for anything else, since the fake yt-dlp calls neither.
#
# The folder stays after the run so a failed journey can be inspected; the
# next run empties it.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."
root="$PWD"

# web/playwright.config.ts picks a free port per run and names the folder
# after it, so concurrent runs get their own server and folder.
port="${YTDLPARR_E2E_PORT:?set by web/playwright.config.ts}"
dir="${YTDLPARR_E2E_DIR:-${TMPDIR:-/tmp}/yt-dlparr-e2e-${port}}"
dir="${dir%/}"
# The folder is emptied below, so refuse anything not made for this script.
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
# web/playwright.config.ts browses 127.0.0.1.
export YTDLPARR_ALLOWED_HOSTS=127.0.0.1
export YTDLPARR_DATA_DIR="$dir/data"
export YTDLPARR_VIDEO_DIR="$dir/video"
export YTDLPARR_AUDIO_DIR="$dir/audio"
export YTDLPARR_AUDIO_TEMPLATE="Music/%(title)s [%(id)s].%(ext)s"
exec "$root/bin/yt-dlparr"
