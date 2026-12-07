#!/usr/bin/env bash
set -euo pipefail

VS_SIGNER_SHA256=397b3becedcd5a98769967ff1ff8501ddc89f8368b8f766e4701377d7dbaabe5
VS_FPR=FCF986EA15E6E293A5644F10B4322F04D67658D8

vs_good_signature() {
  grep -q '^\[GNUPG:\] GOODSIG ' "$1" &&
    awk -v fpr="$2" '$1 == "[GNUPG:]" && $2 == "VALIDSIG" && $NF == fpr { found = 1 } END { exit !found }' "$1"
}

vs_sha256() {
  if command -v sha256sum >/dev/null; then
    sha256sum "$1" | cut -d' ' -f1
  else
    shasum -a 256 "$1" | cut -d' ' -f1
  fi
}

vs_main() {
  if (($# != 3)) || [[ ! -f "$1" || ! -f "$2" || ! -f "$3" ]]; then
    echo "usage: docker/ffmpeg/verify-signature.sh <key> <file> <signature>" >&2
    exit 2
  fi
  local key="$1" file="$2" sig="$3" sum
  sum="$(vs_sha256 "$key")"
  if [[ "$sum" != "$VS_SIGNER_SHA256" ]]; then
    echo "verify-signature: $key has SHA-256 $sum, not the pinned $VS_SIGNER_SHA256" >&2
    exit 1
  fi
  VS_TMP="$(mktemp -d "${TMPDIR:-/tmp}/verify-signature.XXXXXX")"
  trap 'rm -rf "$VS_TMP"' EXIT
  mkdir -m 0700 "$VS_TMP/gnupg"
  if ! gpg --homedir "$VS_TMP/gnupg" --batch --no-autostart --quiet --import "$key" 2>/dev/null; then
    echo "verify-signature: gpg could not import $key" >&2
    exit 1
  fi
  gpg --homedir "$VS_TMP/gnupg" --batch --no-autostart --status-file "$VS_TMP/status" \
    --verify "$sig" "$file" 2>/dev/null || true
  if ! vs_good_signature "$VS_TMP/status" "$VS_FPR"; then
    echo "verify-signature: $file has no good signature from $VS_FPR" >&2
    exit 1
  fi
  echo "verify-signature: $file is signed by $VS_FPR" >&2
}

if [[ "${BASH_SOURCE[0]}" == "$0" ]]; then
  vs_main "$@"
fi
