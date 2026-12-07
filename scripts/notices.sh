#!/usr/bin/env bash
set -euo pipefail

if (($# != 1)) || [[ -z "$1" ]]; then
  echo "usage: scripts/notices.sh <output file>" >&2
  exit 2
fi
out="$1"
case "$out" in
  /*) ;;
  *) out="$PWD/$out" ;;
esac
cd "$(dirname "${BASH_SOURCE[0]}")/.."

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

go_licenses="${GO_LICENSES:-}"
if [[ -z "$go_licenses" ]]; then
  go_licenses="$work/go-licenses"
  go -C tools build -o "$go_licenses" github.com/google/go-licenses/v2
fi

cat >"$work/notices.tmpl" <<'TEMPLATE'
{{- range $i, $lib := . -}}
{{- if $i}}
---

{{end -}}
Name: {{$lib.Name}}
Version: {{$lib.Version}}
License: {{$lib.LicenseName}}

{{$lib.LicenseText}}
{{end -}}
TEMPLATE

goroot="$(go env GOROOT)"
go_license=""
for candidate in "$goroot/LICENSE" "$goroot/../LICENSE"; do
  if [[ -s "$candidate" ]]; then
    go_license="$candidate"
    break
  fi
done
if [[ -z "$go_license" ]]; then
  echo "notices: no LICENSE in or beside GOROOT ($goroot)" >&2
  exit 1
fi
{
  echo "Name: Go standard library and runtime"
  echo "Version: $(go env GOVERSION)"
  echo "License: BSD-3-Clause"
  echo
  cat "$go_license"
  echo
  echo "---"
  echo
} >"$work/notices.txt"
CGO_ENABLED=0 GOOS=linux GOFLAGS=-mod=readonly "$go_licenses" report \
  --template "$work/notices.tmpl" \
  --ignore github.com/rtaz03/yt-dlparr \
  ./cmd/yt-dlparr >"$work/modules.txt"
if ! grep -q '^Name: ' "$work/modules.txt"; then
  echo "notices: go-licenses listed no modules" >&2
  exit 1
fi
if grep -q '^License: Unknown$' "$work/modules.txt"; then
  echo "notices: go-licenses could not name a licence:" >&2
  grep -B2 '^License: Unknown$' "$work/modules.txt" | grep '^Name: ' >&2
  exit 1
fi
cat "$work/modules.txt" >>"$work/notices.txt"
mv "$work/notices.txt" "$out"
