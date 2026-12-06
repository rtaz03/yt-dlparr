#!/usr/bin/env bash
# Fails if any tracked or untracked-but-not-ignored text file, or symlink
# target, contains a home-directory path (macOS, Linux or Windows user folder
# followed by a name). JSON-escaped separators count too.
#
#   scripts/check-private.sh                  scan the working tree
#   scripts/check-private.sh --message <file> scan a commit-message file
#
# The patterns are written so that this file does not match itself.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

name='[A-Za-z0-9._-]'
sep='[\\/]+'
users='[Uu][Ss][Ee][Rr][Ss]'
pattern="${sep}Use[r]s${sep}${name}|${sep}hom[e]${sep}${name}|[A-Za-z]:${sep}${users}${sep}${name}"

advice="use a relative path or a placeholder like ~ instead."

if [[ "${1:-}" == "--message" ]]; then
  if [[ $# -ne 2 ]]; then
    echo "usage: scripts/check-private.sh [--message <file>]" >&2
    exit 2
  fi
  status=0
  grep -qE -- "$pattern" "$2" || status=$?
  case "$status" in
    0)
      echo "check-private: the commit message contains a home-directory path; ${advice}" >&2
      exit 1
      ;;
    1) exit 0 ;;
    *) echo "check-private: grep failed" >&2; exit "$status" ;;
  esac
fi

found=0
files=()
while IFS= read -r -d '' f; do
  if [[ -L "$f" ]]; then
    target="$(readlink -- "$f")"
    if grep -qE -- "$pattern" <<<"$target"; then
      printf '%s -> %s\n' "$f" "$target" >&2
      found=1
    fi
  elif [[ -f "$f" ]]; then
    # Paths deleted from the working tree are skipped.
    files+=("$f")
  fi
done < <(git ls-files -co --exclude-standard -z)

if ((${#files[@]} > 0)); then
  status=0
  hits="$(grep -nHIE -- "$pattern" "${files[@]}")" || status=$?
  case "$status" in
    0)
      printf '%s\n' "$hits" | cut -d: -f1,2 >&2
      found=1
      ;;
    1) ;;
    *) echo "check-private: grep failed" >&2; exit "$status" ;;
  esac
fi

if ((found)); then
  echo "check-private: home-directory paths found; ${advice}" >&2
  exit 1
fi
