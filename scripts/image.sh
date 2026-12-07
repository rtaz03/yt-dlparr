#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

platforms=linux/amd64,linux/arm64
tag=
target=runtime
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
    --target) target="$(value "$@")" || exit 2; shift 2 ;;
    *) echo "image: unknown argument '$1'" >&2; exit 2 ;;
  esac
done
case "$target" in
  runtime) tag="${tag:-yt-dlparr:local}" ;;
  debug) tag="${tag:-yt-dlparr:debug}" ;;
  *) echo "image: --target is runtime or debug, not '$target'" >&2; exit 2 ;;
esac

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
  --target "$target" \
  --file docker/Dockerfile \
  --load \
  .
