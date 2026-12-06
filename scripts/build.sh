#!/usr/bin/env bash
# Builds the web app into web/dist, then the Go binary (which embeds it).
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

# Vite empties web/dist; put the tracked placeholder back even if the build fails.
restore_gitkeep() { mkdir -p web/dist && touch web/dist/.gitkeep; }
trap restore_gitkeep EXIT

npm run build --prefix web
restore_gitkeep
go build -o bin/yt-dlparr ./cmd/yt-dlparr
