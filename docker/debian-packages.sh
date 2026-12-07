#!/usr/bin/env bash
# Reads the Debian packages in a distroless image from its dpkg status.d
# folders: one control record per package, with no dpkg or dpkg-query to ask.
# Each record's source is its Source field, else the package itself; the
# source version is the one Source gives in brackets (a binNMU such as
# 3.100-6+b3 is built from 3.100-6), else the package's Version.
# Default: prints "<package>\t<source>\t<source version>" per package, sorted.
# --sources: prints "<source> <version> <snapshot.debian.org URL>" once per
# source, sorted, the Debian lines of the image's SOURCES file.
# The image build runs it for SOURCES, and scripts/debian-sources.sh for the
# release's source bundle. A package in two folders fails: the image copies
# the added records over the base's, so one would silently replace the other.
# Exits 1 when the folders hold no package or share one, 2 on bad arguments.
# Usage: docker/debian-packages.sh [--sources] <status.d folder>...
set -euo pipefail

dp_usage() {
  echo "usage: docker/debian-packages.sh [--sources] <status.d folder>..."
}

# dp_list <folder>...: the per-package listing, sorted.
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

# dp_overlap <folder>...: prints "<package> is in both <a> and <b>" for each
# package recorded in more than one folder.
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

# dp_snapshot_version <version>: the version as snapshot.debian.org's URLs
# spell it.
dp_snapshot_version() {
  local v="$1"
  v="${v//:/%3A}"
  v="${v//+/%2B}"
  printf '%s\n' "${v//\~/%7E}"
}

# dp_sources <folder>...: one "<source> <version> <URL>" line per source.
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
