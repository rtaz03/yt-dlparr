#!/usr/bin/env bash
# Runs the Vite dev server only.
# Note: the Go server (with the fake yt-dlp and a Vite proxy to /api) arrives in Phase 1.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

echo "dev: Vite dev server only; the Go server arrives in Phase 1." >&2
exec npm run dev --prefix web
