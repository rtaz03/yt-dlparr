#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

tmp="${TMPDIR:-/tmp}"
find "${tmp%/}" -maxdepth 1 -type d -name 'yt-dlparr-e2e-*' -mmin +60 -exec rm -rf {} + 2>/dev/null || true
if [[ -d web/test-results ]]; then
  find web/test-results -maxdepth 1 -type d -name 'e2e-*' -mmin +60 -exec rm -rf {} + 2>/dev/null || true
fi

go test -race ./e2e/...
npm run test:e2e --prefix web
