#!/usr/bin/env bash
# Builds the container image for both platforms and loads it as yt-dlparr:local.
# Usage: scripts/image.sh [--platform <list>] [--tag <name>]
# Loading a multi-platform image needs Docker's containerd image store; pass
# --platform linux/<native arch> where it is off.
# The context is the repo root; BuildKit reads docker/Dockerfile.dockerignore,
# the allowlist beside the Dockerfile, in place of a root .dockerignore.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

platforms=linux/amd64,linux/arm64
tag=yt-dlparr:local
# value <flag> <value...>: prints the flag's value, or exits 2 when it has none.
value() {
  if (($# < 2)) || [[ -z "$2" ]]; then
    echo "image: $1 needs a value" >&2
    exit 2
  fi
  echo "$2"
}
while (($# > 0)); do
  case "$1" in
    --platform) platforms="$(value "$@")" || exit 2; shift 2 ;;
    --tag) tag="$(value "$@")" || exit 2; shift 2 ;;
    *) echo "image: unknown argument '$1'" >&2; exit 2 ;;
  esac
done

version="$(git describe --tags --exact-match 2>/dev/null || echo dev)"
commit="$(git rev-parse HEAD)"
if [[ -n "$(git status --porcelain)" ]]; then
  commit="${commit}-dirty"
fi

docker buildx build --check --file docker/Dockerfile .

docker buildx build \
  --platform "$platforms" \
  --build-arg VERSION="$version" \
  --build-arg COMMIT="$commit" \
  --tag "$tag" \
  --file docker/Dockerfile \
  --load \
  .
