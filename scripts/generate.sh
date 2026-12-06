#!/usr/bin/env bash
# Regenerates the code built from api/openapi.yaml: `go generate ./...` (the
# oapi-codegen and policygen directives in internal/httpapi/api/generate.go),
# then Orval for the web client in web/src/api/gen.
#
# --check: regenerate the same way, then fail if any generated file changed.
# The files as they were are put back, so a hand edit is reported, not lost.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

generated=(
  internal/httpapi/api/api.gen.go
  internal/httpapi/api/policy.gen.go
  web/src/api/gen
)

generate() {
  go generate ./...
  npm run --silent generate --prefix web >/dev/null
}

if [[ "${1:-}" != "--check" ]]; then
  generate
  exit 0
fi

snap="$(mktemp -d "${TMPDIR:-/tmp}/generate-check.XXXXXX")"
trap 'rm -rf "$snap"' EXIT
for p in "${generated[@]}"; do
  mkdir -p "$snap/$(dirname "$p")"
  if [[ -e "$p" ]]; then cp -R "$p" "$snap/$p"; fi
done

generate

drift=0
for p in "${generated[@]}"; do
  if ! diff -r "$snap/$p" "$p" >&2; then
    drift=1
  fi
done
if ((drift)); then
  for p in "${generated[@]}"; do
    rm -rf "$p"
    if [[ -e "$snap/$p" ]]; then cp -R "$snap/$p" "$p"; fi
  done
  echo "generate: generated code differs from api/openapi.yaml; run 'just generate' (never edit generated files)" >&2
  exit 1
fi
