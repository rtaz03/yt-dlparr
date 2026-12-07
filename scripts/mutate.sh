#!/usr/bin/env bash
set -euo pipefail

MUTATE_REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
MUTATE_DEFAULT_PKGS=(internal/jobs internal/jobstore internal/ytdlp internal/files internal/pathsafe internal/config internal/httpapi)
MUTATE_TIMEOUT_COEFFICIENT=10
MUTATE_TIMEOUT_MIN=30s
MUTATE_EXCLUDES=('\.gen\.go$' '(^|/)testdata/' '(^|/)e2e/' '^internal/httpapi/api/')

mutate_usage() {
  echo "usage: scripts/mutate.sh [--min-efficacy N] [package folder...]"
  echo "  default packages: ${MUTATE_DEFAULT_PKGS[*]}"
}

mutate_set_min() {
  if ! [[ "$1" =~ ^[0-9]+(\.[0-9]+)?$ ]] || ! awk -v n="$1" 'BEGIN { exit !(n <= 100) }'; then
    echo "mutate: --min-efficacy takes a percentage from 0 to 100, got '$1'" >&2
    return 2
  fi
  MUTATE_MIN_EFFICACY="$1"
}

mutate_parse_args() {
  MUTATE_MIN_EFFICACY=
  MUTATE_PKGS=()
  MUTATE_HELP=0
  local pkg
  while (($# > 0)); do
    case "$1" in
      -h | --help) MUTATE_HELP=1 ;;
      --min-efficacy)
        if (($# < 2)); then
          echo "mutate: --min-efficacy needs a value" >&2
          return 2
        fi
        mutate_set_min "$2" || return 2
        shift
        ;;
      --min-efficacy=*) mutate_set_min "${1#*=}" || return 2 ;;
      -*)
        echo "mutate: unknown argument '$1'" >&2
        mutate_usage >&2
        return 2
        ;;
      *)
        pkg="${1#./}"
        pkg="${pkg%/}"
        if [[ "$pkg" == /* || "$pkg" == .. || "$pkg" == ../* || "$pkg" == */../* || ! -d "$MUTATE_REPO/$pkg" ]]; then
          echo "mutate: '$1' is not a package folder in the repository" >&2
          return 2
        fi
        MUTATE_PKGS+=("$pkg")
        ;;
    esac
    shift
  done
  if ((${#MUTATE_PKGS[@]} == 0)); then
    MUTATE_PKGS=("${MUTATE_DEFAULT_PKGS[@]}")
  fi
}

mutate_below() {
  awk -v e="$1" -v t="$2" 'BEGIN { exit !(e < t) }'
}

mutate_field() {
  local v
  v="$(grep -oE "$2: [0-9.]+%?" "$1" | tail -n 1 | sed -E "s/^$2: //")" || true
  echo "${v:--}"
}

mutate_main() {
  local status=0
  mutate_parse_args "$@" || status=$?
  if ((status != 0)); then exit "$status"; fi
  if ((MUTATE_HELP)); then
    mutate_usage
    exit 0
  fi

  cd "$MUTATE_REPO"
  local out=.cache/mutate gremlins
  mkdir -p "$out"
  MUTATE_LOGS="$(mktemp -d "${TMPDIR:-/tmp}/mutate.XXXXXX")"
  trap 'rm -rf "$MUTATE_LOGS"' EXIT
  gremlins="$(go -C tools tool -n gremlins)"

  local excludes=() pattern
  for pattern in "${MUTATE_EXCLUDES[@]}"; do excludes+=(--exclude-files "$pattern"); done

  git ls-files --others --exclude-standard | sort >"$MUTATE_LOGS/untracked.before"

  local pkg name log started rows=() below=() efficacy
  for pkg in "${MUTATE_PKGS[@]}"; do
    name="${pkg//\//_}"
    log="$MUTATE_LOGS/$name.log"
    echo "== mutate: $pkg"
    started=$SECONDS
    "$gremlins" unleash \
      --timeout-coefficient "$MUTATE_TIMEOUT_COEFFICIENT" \
      --timeout-min "$MUTATE_TIMEOUT_MIN" \
      --output-statuses lct \
      --output "$out/$name.json" \
      "${excludes[@]}" \
      "./$pkg" 2>&1 | tee "$log"
    efficacy="$(mutate_field "$log" "Test efficacy")"
    rows+=("$(printf '%-20s %7s %7s %12s %10s %10s %10s %6ss' "$pkg" \
      "$(mutate_field "$log" Killed)" "$(mutate_field "$log" Lived)" \
      "$(mutate_field "$log" "Not covered")" "$(mutate_field "$log" "Timed out")" \
      "$efficacy" "$(mutate_field "$log" "Mutator coverage")" "$((SECONDS - started))")")
    if [[ -n "$MUTATE_MIN_EFFICACY" && "$efficacy" != - ]] && mutate_below "${efficacy%\%}" "$MUTATE_MIN_EFFICACY"; then
      below+=("$pkg")
    fi
  done

  echo
  printf '%-20s %7s %7s %12s %10s %10s %10s %7s\n' package killed lived "not covered" "timed out" efficacy coverage time
  printf '%s\n' "${rows[@]}"
  echo "mutate: JSON reports in $out/"
  git ls-files --others --exclude-standard | sort >"$MUTATE_LOGS/untracked.after"
  if comm -13 "$MUTATE_LOGS/untracked.before" "$MUTATE_LOGS/untracked.after" | grep . >"$MUTATE_LOGS/untracked.new"; then
    echo "mutate: mutants left these files in the tree; delete them:" >&2
    sed 's/^/  /' "$MUTATE_LOGS/untracked.new" >&2
  fi
  if ((${#below[@]} > 0)); then
    echo "mutate: efficacy below ${MUTATE_MIN_EFFICACY}% in ${below[*]}" >&2
    exit 1
  fi
}

if [[ "${BASH_SOURCE[0]}" == "$0" ]]; then
  mutate_main "$@"
fi
