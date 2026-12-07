#!/usr/bin/env bash
# Creates or refreshes the draft GitHub release for a tag, so a re-run of the
# tag workflow can finish what an earlier run started. With no release for the
# tag it creates a draft; with a draft it replaces the notes and re-uploads
# the assets (--clobber); a published release is never changed. Every call
# keeps --verify-tag, so nothing creates the tag. Needs gh with GH_TOKEN and
# GH_REPO set. Exits 1 on failure or a published release, 2 on bad arguments.
# Usage: scripts/release-draft.sh <tag> <notes file> <asset>...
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
