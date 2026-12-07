#!/usr/bin/env bash
set -euo pipefail

PF_BASE=https://ffmpeg.org

pf_usage() {
  echo "usage: scripts/pin-ffmpeg.sh <version>   (such as 9.1 or 9.1.2)"
}

pf_parse_args() {
  PF_VERSION=
  PF_HELP=0
  local arg
  for arg in "$@"; do
    case "$arg" in
      -h | --help) PF_HELP=1 ;;
      *)
        if [[ -n "$PF_VERSION" ]] || ! [[ "$arg" =~ ^[0-9]+\.[0-9]+(\.[0-9]+)?$ ]]; then
          echo "pin-ffmpeg: expected one version such as 9.1 or 9.1.2, got '$arg'" >&2
          pf_usage >&2
          return 2
        fi
        PF_VERSION="$arg"
        ;;
    esac
  done
  ((PF_HELP)) && return 0
  if [[ -z "$PF_VERSION" ]]; then
    echo "pin-ffmpeg: expected a version" >&2
    pf_usage >&2
    return 2
  fi
}

pf_sha256() {
  if command -v sha256sum >/dev/null; then
    sha256sum "$1" | cut -d' ' -f1
  else
    shasum -a 256 "$1" | cut -d' ' -f1
  fi
}

pf_curl() {
  curl -fsSL --proto '=https' --proto-redir '=https' --tlsv1.2 --retry 3 \
    --connect-timeout 10 --max-time 300 "$@"
}

pf_main() {
  local status=0
  pf_parse_args "$@" || status=$?
  ((status == 0)) || exit "$status"
  if ((PF_HELP)); then
    pf_usage
    exit 0
  fi
  local tool
  for tool in curl gpg; do
    if ! command -v "$tool" >/dev/null; then
      echo "pin-ffmpeg: ${tool} is required" >&2
      exit 1
    fi
  done
  local tmp tarball="ffmpeg-${PF_VERSION}.tar.xz" root
  root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
  tmp="$(mktemp -d "${TMPDIR:-/tmp}/pin-ffmpeg.XXXXXX")"
  PF_TMP="$tmp"
  trap 'rm -rf "$PF_TMP"' EXIT

  pf_curl -o "$tmp/$tarball" "$PF_BASE/releases/$tarball"
  pf_curl -o "$tmp/$tarball.asc" "$PF_BASE/releases/$tarball.asc"
  "$root/docker/ffmpeg/verify-signature.sh" "$root/docker/ffmpeg/ffmpeg-devel.asc" "$tmp/$tarball" "$tmp/$tarball.asc"
  echo "pin-ffmpeg: $tarball is $(wc -c <"$tmp/$tarball" | tr -d ' ') bytes" >&2
  echo "ARG FFMPEG_VERSION=${PF_VERSION}"
  echo "ARG FFMPEG_SHA256=$(pf_sha256 "$tmp/$tarball")"
}

if [[ "${BASH_SOURCE[0]}" == "$0" ]]; then
  pf_main "$@"
fi
