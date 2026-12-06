#!/usr/bin/env bash
# The e2e layer (the design's Testing section): the Go lifecycle tests in e2e/
# when that folder exists, then the Playwright journeys in web/e2e, which
# start the built binary through scripts/e2e-server.sh. Needs Chromium
# (`just setup` installs it).
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

# Each run leaves its server folder and Playwright output for inspection;
# remove those over an hour old (never a run still in progress).
tmp="${TMPDIR:-/tmp}"
find "${tmp%/}" -maxdepth 1 -type d -name 'yt-dlparr-e2e-*' -mmin +60 -exec rm -rf {} + 2>/dev/null || true
if [[ -d web/test-results ]]; then
  find web/test-results -maxdepth 1 -type d -name 'e2e-*' -mmin +60 -exec rm -rf {} + 2>/dev/null || true
fi

if [[ -d e2e ]]; then
  go test -race ./e2e/...
fi
npm run test:e2e --prefix web
