#!/usr/bin/env bash
# Prints the image a Dockerfile stage starts FROM, so scripts that run a
# helper container use the image the Dockerfile pins and Renovate bumps:
# scripts/smoke.sh runs distroless's :debug image (stage distroless-debug),
# scripts/debian-sources.sh fetches sources in trixie-slim (stage
# runtime-debs). The image must be pinned by digest.
# Exits 1 when the stage is missing or its image is not pinned, 2 on bad
# arguments.
# Usage: scripts/dockerfile-image.sh <stage> [<Dockerfile>]   (default docker/Dockerfile)
set -euo pipefail

di_usage() {
  echo "usage: scripts/dockerfile-image.sh <stage> [<Dockerfile>]   (default docker/Dockerfile)"
}

# di_image <stage> <Dockerfile>: the stage's FROM image, pinned by digest.
di_image() {
  local stage="$1" file="$2" image
  image="$(awk -v stage="$stage" '
    toupper($1) == "FROM" && NF >= 4 && tolower($(NF - 1)) == "as" && $NF == stage {
      for (i = 2; i < NF - 1; i++) if ($i !~ /^--/) { print $i; exit }
    }
  ' "$file")"
  if [[ -z "$image" ]]; then
    echo "dockerfile-image: no stage '$stage' in $file" >&2
    return 1
  fi
  if ! [[ "$image" =~ ^[^@[:space:]]+@sha256:[0-9a-f]{64}$ ]]; then
    echo "dockerfile-image: stage '$stage' starts from '$image', which is not pinned by digest" >&2
    return 1
  fi
  printf '%s\n' "$image"
}

di_main() {
  case "${1:-}" in
    -h | --help)
      di_usage
      return 0
      ;;
    "" | -*)
      di_usage >&2
      return 2
      ;;
  esac
  if (($# > 2)); then
    di_usage >&2
    return 2
  fi
  local file="${2:-$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/docker/Dockerfile}"
  if [[ ! -f "$file" ]]; then
    echo "dockerfile-image: no file $file" >&2
    return 2
  fi
  di_image "$1" "$file"
}

if [[ "${BASH_SOURCE[0]}" == "$0" ]]; then
  di_main "$@"
fi
