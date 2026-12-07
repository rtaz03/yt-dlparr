#!/usr/bin/env bash
# Verifies an FFmpeg release tarball against its OpenPGP signature and prints
# the SHA-256 that docker/Dockerfile pins as FFMPEG_SHA256. Run it in the
# Renovate PR that bumps FFMPEG_VERSION: the build fails on the old checksum
# until the new one is pinned.
# FFmpeg's signing key is fetched from ffmpeg.org and checked against the
# SHA-256 pinned below; the signature must come from its primary key. gpg does
# the check because Debian's sqv rejects the key's SHA-1 binding signature.
# Needs curl and gpg. Exits 1 on a failed download or check, 2 on bad
# arguments. Temporary files go under TMPDIR, else /tmp.
# Usage: scripts/pin-ffmpeg.sh <version>   (such as 9.1 or 9.1.2)
set -euo pipefail

PF_BASE=https://ffmpeg.org
PF_SIGNER_SHA256=397b3becedcd5a98769967ff1ff8501ddc89f8368b8f766e4701377d7dbaabe5
PF_SIGNER_FPR=FCF986EA15E6E293A5644F10B4322F04D67658D8

pf_usage() {
  echo "usage: scripts/pin-ffmpeg.sh <version>   (such as 9.1 or 9.1.2)"
}

# pf_parse_args <args...>: sets PF_VERSION and PF_HELP; returns 2 on a bad
# argument.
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

# pf_good_signature <gpg --status-fd output> <fingerprint>: succeeds if gpg
# reports a good, valid signature whose primary key is <fingerprint>.
pf_good_signature() {
  grep -q '^\[GNUPG:\] GOODSIG ' "$1" &&
    awk -v fpr="$2" '$1 == "[GNUPG:]" && $2 == "VALIDSIG" && $NF == fpr { found = 1 } END { exit !found }' "$1"
}

# pf_sha256 <file>: prints the file's SHA-256.
pf_sha256() {
  if command -v sha256sum >/dev/null; then
    sha256sum "$1" | cut -d' ' -f1
  else
    shasum -a 256 "$1" | cut -d' ' -f1
  fi
}

pf_curl() {
  curl -fsSL --proto '=https' --proto-redir '=https' --tlsv1.2 --retry 3 "$@"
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
  local tmp tarball="ffmpeg-${PF_VERSION}.tar.xz" sum
  tmp="$(mktemp -d "${TMPDIR:-/tmp}/pin-ffmpeg.XXXXXX")"
  PF_TMP="$tmp"
  trap 'gpgconf --homedir "$PF_TMP/gnupg" --kill all >/dev/null 2>&1 || true; rm -rf "$PF_TMP"' EXIT
  mkdir -m 0700 "$tmp/gnupg"

  pf_curl -o "$tmp/ffmpeg-devel.asc" "$PF_BASE/ffmpeg-devel.asc"
  sum="$(pf_sha256 "$tmp/ffmpeg-devel.asc")"
  if [[ "$sum" != "$PF_SIGNER_SHA256" ]]; then
    echo "pin-ffmpeg: ffmpeg-devel.asc has SHA-256 $sum, not the pinned $PF_SIGNER_SHA256" >&2
    exit 1
  fi
  gpg --homedir "$tmp/gnupg" --batch --quiet --import "$tmp/ffmpeg-devel.asc" 2>/dev/null

  pf_curl -o "$tmp/$tarball" "$PF_BASE/releases/$tarball"
  pf_curl -o "$tmp/$tarball.asc" "$PF_BASE/releases/$tarball.asc"
  gpg --homedir "$tmp/gnupg" --batch --status-file "$tmp/status" \
    --verify "$tmp/$tarball.asc" "$tmp/$tarball" 2>/dev/null || true
  if ! pf_good_signature "$tmp/status" "$PF_SIGNER_FPR"; then
    echo "pin-ffmpeg: $tarball has no good signature from $PF_SIGNER_FPR" >&2
    exit 1
  fi

  echo "pin-ffmpeg: $tarball is signed by $PF_SIGNER_FPR ($(wc -c <"$tmp/$tarball" | tr -d ' ') bytes)" >&2
  echo "ARG FFMPEG_VERSION=${PF_VERSION}"
  echo "ARG FFMPEG_SHA256=$(pf_sha256 "$tmp/$tarball")"
}

if [[ "${BASH_SOURCE[0]}" == "$0" ]]; then
  pf_main "$@"
fi
