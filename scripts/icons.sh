#!/usr/bin/env bash
# Renders the favicon, app icons and link-preview image into web/public/ with
# Playwright's Chromium (web/scripts/render-icons.ts). The outputs are
# committed; run this only after changing the mark or the preview.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/../web"
node scripts/render-icons.ts
