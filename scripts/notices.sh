#!/usr/bin/env bash
# Writes the third-party notices for the Go binary (as built for the image:
# linux, CGO_ENABLED=0): each
# module it links, with its version, licence and licence text, from
# go-licenses, after the Go toolchain's own licence (the runtime and standard
# library are in every binary; go-licenses leaves them out). The Docker build runs this for the image's
# /usr/share/licenses/yt-dlparr/THIRD_PARTY_NOTICES.go.txt; run it locally to
# read what the image will ship. Our own module is left out: the image carries
# its LICENSE beside the notices.
# GO_LICENSES names a go-licenses binary; without it, the one pinned in
# tools/go.mod is built into a temporary folder.
# Usage: scripts/notices.sh <output file>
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

# Homebrew moves the toolchain's LICENSE out of GOROOT, one folder up.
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
# go-licenses exits 0 when it finds nothing (a -trimpath build of it treats
# every package as standard library) or can't name a licence; both are errors.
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
