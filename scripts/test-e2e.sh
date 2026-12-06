#!/usr/bin/env bash
# The e2e layer (the design's Testing section): the Go lifecycle tests in e2e/
# when that folder exists, then the Playwright journeys in web/e2e, which
# start the built binary through scripts/e2e-server.sh. Needs Chromium
# (`just setup` installs it).
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

if [[ -d e2e ]]; then
  go test -race ./e2e/...
fi
npm run test:e2e --prefix web
