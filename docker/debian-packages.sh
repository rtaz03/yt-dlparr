#!/usr/bin/env bash
set -euo pipefail

dp_usage() {
  echo "usage: docker/debian-packages.sh [--sources] <status.d folder>..."
}

dp_list() {
  local dir file
  for dir in "$@"; do
    for file in "$dir"/*; do
      [[ -f "$file" && "$file" != *.md5sums ]] || continue
      awk '
        function emit() {
          if (pkg != "") {
            if (src == "") src = pkg
            if (srcver == "") srcver = ver
            printf "%s\t%s\t%s\n", pkg, src, srcver
          }
          pkg = ""; src = ""; srcver = ""; ver = ""
        }
        /^Package:/ { pkg = $2 }
        /^Version:/ { ver = $2 }
        /^Source:/ {
          src = $2
          if (NF >= 3) { srcver = $3; gsub(/[()]/, "", srcver) }
        }
        /^$/ { emit() }
        END { emit() }
      ' "$file"
    done
  done | LC_ALL=C sort -u
}

dp_overlap() {
  local dir file
  for dir in "$@"; do
    for file in "$dir"/*; do
      [[ -f "$file" && "$file" != *.md5sums ]] || continue
      awk -v dir="$dir" '/^Package:/ { print $2 "\t" dir }' "$file"
    done
  done | awk -F '\t' '
    $1 in seen && seen[$1] != $2 { printf "%s is in both %s and %s\n", $1, seen[$1], $2; next }
    { seen[$1] = $2 }
  '
}

dp_snapshot_version() {
  local v="$1"
  v="${v//:/%3A}"
  v="${v//+/%2B}"
  printf '%s\n' "${v//\~/%7E}"
}

dp_sources() {
  local src ver
  dp_list "$@" | while IFS=$'\t' read -r _ src ver; do
    printf '%s %s https://snapshot.debian.org/package/%s/%s/\n' "$src" "$ver" "$src" "$(dp_snapshot_version "$ver")"
  done | LC_ALL=C sort -u
}

dp_main() {
  local sources=0 dirs=() arg out line
  for arg in "$@"; do
    case "$arg" in
      -h | --help)
        dp_usage
        return 0
        ;;
      --sources) sources=1 ;;
      -*)
        echo "debian-packages: unknown argument '$arg'" >&2
        dp_usage >&2
        return 2
        ;;
      *)
        if [[ ! -d "$arg" ]]; then
          echo "debian-packages: '$arg' is not a folder" >&2
          return 2
        fi
        dirs+=("$arg")
        ;;
    esac
  done
  if ((${#dirs[@]} == 0)); then
    dp_usage >&2
    return 2
  fi
  out="$(dp_overlap "${dirs[@]}")"
  if [[ -n "$out" ]]; then
    while IFS= read -r line; do echo "debian-packages: $line" >&2; done <<<"$out"
    return 1
  fi
  if ((sources)); then out="$(dp_sources "${dirs[@]}")"; else out="$(dp_list "${dirs[@]}")"; fi
  if [[ -z "$out" ]]; then
    echo "debian-packages: no packages in ${dirs[*]}" >&2
    return 1
  fi
  printf '%s\n' "$out"
}

if [[ "${BASH_SOURCE[0]}" == "$0" ]]; then
  dp_main "$@"
fi
