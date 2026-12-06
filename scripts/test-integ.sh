#!/usr/bin/env bash
# The integration layer (the design's Testing section): Go tests in
# integration/ folders, which run the fake yt-dlp or serve HTTP, with the race
# detector, and the web's *.integ.test.tsx component tests in jsdom.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

# A loop, not mapfile: macOS ships bash 3.2.
pkgs=()
while IFS= read -r p; do pkgs+=("$p"); done < <(go list ./... | grep -E '/integration(/|$)')
go test -race "${pkgs[@]}"
npm run test:integ --prefix web
