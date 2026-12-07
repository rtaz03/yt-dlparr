#!/usr/bin/env bash
# Builds the container image for both platforms and loads it as yt-dlparr:local.
# Usage: scripts/image.sh [--platform <list>] [--tag <name>]
# Loading a multi-platform image needs Docker's containerd image store; pass
# --platform linux/<native arch> where it is off.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

platforms=linux/amd64,linux/arm64
tag=yt-dlparr:local
while (($# > 0)); do
  case "$1" in
    --platform) platforms="${2:?--platform needs a value}"; shift 2 ;;
    --tag) tag="${2:?--tag needs a value}"; shift 2 ;;
    *) echo "image: unknown argument '$1'" >&2; exit 2 ;;
  esac
done

version="$(git describe --tags --exact-match 2>/dev/null || echo dev)"
commit="$(git rev-parse HEAD)"
if [[ -n "$(git status --porcelain)" ]]; then
  commit="${commit}-dirty"
fi

docker buildx build --check .

docker buildx build \
  --platform "$platforms" \
  --build-arg VERSION="$version" \
  --build-arg COMMIT="$commit" \
  --tag "$tag" \
  --load \
  .
