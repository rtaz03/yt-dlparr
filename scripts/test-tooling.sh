#!/usr/bin/env bash
# Tests for the repo tooling: scripts/check-private.sh and the commitlint config.
# Every home-directory path is built at runtime, so none appears in this file.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

tmp="$(mktemp -d "${TMPDIR:-/tmp}/test-tooling.XXXXXX")"
# check-private only scans files git can see, so this one lives in the repo
# (untracked, not ignored).
plant="test-tooling-plant.$$.txt"
link="test-tooling-link.$$"
cleanup() { rm -rf "$tmp"; rm -f "$plant" "$link"; }
trap cleanup EXIT

failures=0
pass() { echo "PASS: $*"; }
fail() { echo "FAIL: $*" >&2; failures=$((failures + 1)); }

# expect <0|1> <description> <command...>: 0 means the command must succeed.
expect() {
  local want="$1" desc="$2"
  shift 2
  local got=0
  "$@" >/dev/null 2>&1 || got=1
  if [[ "$got" == "$want" ]]; then pass "$desc"; else fail "$desc"; fi
}

# check-private
printf 'see %s\n' "$(printf '/%s/%s/x' Users someone)" >"$plant"
expect 1 "check-private fails on a macOS home path" scripts/check-private.sh
printf 'see %s\n' "$(printf '/%s/%s/x' home someone)" >"$plant"
expect 1 "check-private fails on a Linux home path" scripts/check-private.sh
printf 'see %s\n' "$(printf '%s:\\%s\\%s\\x' c Users someone)" >"$plant"
expect 1 "check-private fails on a Windows home path" scripts/check-private.sh
printf 'see %s\n' "$(printf '%s:\\%s\\%s\\x' c users someone)" >"$plant"
expect 1 "check-private fails on a lowercase Windows home path" scripts/check-private.sh
printf '{"p":"%s"}\n' "$(printf '\\/%s\\/%s\\/x' Users someone)" >"$plant"
expect 1 "check-private fails on a JSON-escaped macOS home path" scripts/check-private.sh
printf '{"p":"%s"}\n' "$(printf '%s:\\\\%s\\\\%s\\\\x' C Users someone)" >"$plant"
expect 1 "check-private fails on a JSON-escaped Windows home path" scripts/check-private.sh
rm -f "$plant"
ln -s "$(printf '/%s/%s/x' home someone)" "$link"
expect 1 "check-private fails on a symlink to a home path" scripts/check-private.sh
rm -f "$link"
expect 0 "check-private passes without a planted path" scripts/check-private.sh

printf 'chore(tooling): see %s\n' "$(printf '/%s/%s/x' Users someone)" >"$tmp/homemsg"
expect 1 "check-private --message fails on a home path" scripts/check-private.sh --message "$tmp/homemsg"
printf 'chore(tooling): add justfile\n' >"$tmp/cleanmsg"
expect 0 "check-private --message passes a clean message" scripts/check-private.sh --message "$tmp/cleanmsg"

# commitlint
commitlint() {
  npx --no-install --prefix tools commitlint --config tools/commitlint.config.mjs --edit "$1"
}
msg() { printf '%b' "$2" >"$tmp/$1"; echo "$tmp/$1"; }

expect 0 "commitlint accepts a scoped one-line message" commitlint "$(msg good 'chore(tooling): add justfile\n')"
expect 1 "commitlint rejects a missing scope" commitlint "$(msg noscope 'chore: no scope\n')"
expect 1 "commitlint rejects an unknown scope" commitlint "$(msg badscope 'feat(nope): bad scope\n')"
expect 1 "commitlint rejects a body" commitlint "$(msg body 'chore(tooling): add justfile\n\nSome body text.\n')"
expect 1 "commitlint rejects a Co-Authored-By trailer" commitlint "$(msg coauth 'chore(tooling): add justfile\n\nCo-Authored-By: A Bot <bot@example.com>\n')"
expect 1 "commitlint rejects a lowercase co-authored-by line" commitlint "$(msg coauth2 'chore(tooling): add justfile\nco-authored-by: a bot <bot@example.com>\n')"

if ((failures > 0)); then
  echo "test-tooling: ${failures} failed" >&2
  exit 1
fi
echo "test-tooling: all passed"
