#!/usr/bin/env bash
set -euo pipefail

rd_usage() {
  echo "usage: scripts/release-draft.sh <tag> <notes file> <asset>..."
}

rd_main() {
  if (($# == 1)) && [[ "$1" == -h || "$1" == --help ]]; then
    rd_usage
    exit 0
  fi
  if (($# < 3)) || [[ -z "$1" || -z "$2" ]]; then
    rd_usage >&2
    exit 2
  fi
  local tag="$1" notes="$2" err state status=0
  shift 2
  err="$(mktemp "${TMPDIR:-/tmp}/release-draft.XXXXXX")"
  RD_ERR="$err"
  trap 'rm -f "$RD_ERR"' EXIT
  state="$(gh release view "$tag" --json isDraft --jq .isDraft 2>"$err")" || status=$?
  if ((status != 0)); then
    if grep -q 'release not found' "$err"; then
      gh release create "$tag" --draft --verify-tag --title "$tag" --notes-file "$notes" "$@"
      echo "release-draft: created a draft release for $tag"
      return
    fi
    cat "$err" >&2
    echo "release-draft: could not read the release for $tag" >&2
    exit 1
  fi
  case "$state" in
    true)
      gh release edit "$tag" --draft --verify-tag --title "$tag" --notes-file "$notes"
      gh release upload "$tag" --clobber "$@"
      echo "release-draft: refreshed the draft release for $tag"
      ;;
    false)
      echo "release-draft: $tag is already published, so its notes and assets stay as they are; tag a new version instead" >&2
      exit 1
      ;;
    *)
      echo "release-draft: unexpected answer from gh release view: '$state'" >&2
      exit 1
      ;;
  esac
}

if [[ "${BASH_SOURCE[0]}" == "$0" ]]; then
  rd_main "$@"
fi
