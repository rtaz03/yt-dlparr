#!/usr/bin/env bash
# Tests for the repo tooling: scripts/check-private.sh, the commitlint config,
# the pure helpers in scripts/record-fixtures.sh, the argument handling in
# scripts/smoke.sh, the generated-code drift
# check in scripts/generate.sh, the lint boundaries in scripts/lint.sh and the
# pre-commit hook's spec check.
# Every home-directory path is built at runtime, so none appears in this file.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

# The tests below plant edits in tracked files and restore them on exit, so two
# runs in one working tree must not overlap: the second would save the first's
# planted edit as the original. A lock folder inside .git serialises them; it
# holds the owner's PID, so a lock left by a killed run is taken over.

# tt_lock <folder> <max wait in seconds>: takes the lock or returns 1.
tt_lock() {
  local dir="$1" max="$2" waited=0 holder
  until mkdir "$dir" 2>/dev/null; do
    holder="$(cat "$dir/pid" 2>/dev/null || true)"
    # A lock with no PID is either being written (a moment) or predates PIDs.
    if { [[ -n "$holder" ]] && ! kill -0 "$holder" 2>/dev/null; } || { [[ -z "$holder" ]] && ((waited >= 5)); }; then
      echo "test-tooling: taking over a lock left by PID ${holder:-unknown}" >&2
      rm -f "$dir/pid"
      rmdir "$dir" 2>/dev/null || true
      continue
    fi
    if ((waited >= max)); then
      echo "test-tooling: PID $holder has held $dir for ${max}s; remove it if no run is active" >&2
      return 1
    fi
    ((waited == 0)) && echo "test-tooling: waiting for another run in this tree" >&2
    sleep 1
    waited=$((waited + 1))
  done
  echo "$$" >"$dir/pid"
}

# tt_unlock <folder>
tt_unlock() {
  rm -f "$1/pid"
  rmdir "$1"
}

# check-private only scans files git can see, so this one lives in the repo
# (untracked, not ignored).
plant="test-tooling-plant.$$.txt"
link="test-tooling-link.$$"
# Generated files the drift check edits, restored from $tmp/gen on exit.
drift_go=internal/httpapi/api/policy.gen.go
drift_ts=web/src/api/gen/api.schemas.ts
depguard_plant=internal/ytdlp/zz_depguard_plant_$$.go
promise_plant=web/src/zz-floating-promise-$$.ts
tmp=
# Restores only what was saved, and releases the lock last, so no waiting run
# snapshots a planted edit; every step runs even if one fails.
cleanup() {
  if [[ -n "$tmp" ]]; then
    [[ -f "$tmp/gen/policy.gen.go" ]] && { cp "$tmp/gen/policy.gen.go" "$drift_go" || true; }
    [[ -f "$tmp/gen/api.schemas.ts" ]] && { cp "$tmp/gen/api.schemas.ts" "$drift_ts" || true; }
    [[ -f "$tmp/go.mod" ]] && { cp "$tmp/go.mod" go.mod || true; }
    rm -rf "$tmp" || true
  fi
  rm -f "$plant" "$link" "$depguard_plant" "$promise_plant" || true
  tt_unlock "$lock"
}

lock="$(git rev-parse --git-path test-tooling.lock)"
tt_lock "$lock" 600 || exit 1
trap cleanup EXIT

tmp="$(mktemp -d "${TMPDIR:-/tmp}/test-tooling.XXXXXX")"
mkdir -p "$tmp/gen"
cp "$drift_go" "$tmp/gen/policy.gen.go"
cp "$drift_ts" "$tmp/gen/api.schemas.ts"
cp go.mod "$tmp/go.mod"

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

# record-fixtures helpers (pure functions; no network, no yt-dlp)
# shellcheck source=scripts/record-fixtures.sh
source scripts/record-fixtures.sh

# expect_eq <description> <want> <got>
expect_eq() {
  if [[ "$2" == "$3" ]]; then pass "$1"; else fail "$1 (want '$2', got '$3')"; fi
}

tab=$'\t'
now="$(rf_now_ms)"
stamped="$(printf 'first\nsecond' | rf_stamp 2 "$now")"
if [[ "$(printf '%s\n' "$stamped" | wc -l | tr -d ' ')" == 2 ]] &&
  printf '%s\n' "$stamped" | grep -qE "^[0-9]+${tab}2${tab}first\$" &&
  printf '%s\n' "$stamped" | grep -qE "^[0-9]+${tab}2${tab}second\$"; then
  pass "rf_stamp prefixes each line, including an unterminated last one, with ms and fd"
else
  fail "rf_stamp prefixes each line with ms and fd (got '$stamped')"
fi

forms="$(rf_forms /var/folders/ab/T/rec.1 | sort -u | tr '\n' ' ')"
expect_eq "rf_forms adds the /private form of /var paths" "/private/var/folders/ab/T/rec.1 /var/folders/ab/T/rec.1 " "$forms"
forms="$(rf_forms /private/tmp/rec.2 | sort -u | tr '\n' ' ')"
expect_eq "rf_forms adds the bare form of /private paths" "/private/tmp/rec.2 /tmp/rec.2 " "$forms"
forms="$(rf_forms /srv/rec.3 | sort -u | tr '\n' ' ')"
expect_eq "rf_forms leaves other paths alone" "/srv/rec.3 " "$forms"

got="$(printf '1\t1\tYTDLPARR_F "/private/var/t/rec/data/staging/audio/a b.mp3"\n2\t2\tcache at /var/t/rec/cache\n' |
  rf_rewrite /var/t/rec /private/var/t/rec /private/var/t/rec/data/staging/audio /var/t/rec/data/staging/audio)"
want="$(printf '1\t1\tYTDLPARR_F "{{STAGING}}/a b.mp3"\n2\t2\tcache at {{STAGING}}/cache')"
expect_eq "rf_rewrite replaces the staging folder and temp root, longest first" "$want" "$got"

got="$(printf '7\t1\tsay "hi" \\ back\ttab\n9\t2\tcaf\xc3\xa9\n' | rf_encode)"
want="$(printf '{"ms":7,"fd":1,"line":"say \\"hi\\" \\\\ back\\ttab"}\n{"ms":9,"fd":2,"line":"caf\xc3\xa9"}')"
expect_eq "rf_encode writes one fixture object per line" "$want" "$got"

printf '5\t1\tout late\n' >"$tmp/rf1"
printf '0\t1\tout early\n' >>"$tmp/rf1"
printf '5\t2\terr tie\n3\t2\terr mid\n' >"$tmp/rf2"
got="$(rf_assemble "$tmp/rf1" "$tmp/rf2" 101 /var/t/rec)"
want="$(printf '%s\n' '{"ms":0,"fd":1,"line":"out early"}' '{"ms":3,"fd":2,"line":"err mid"}' \
  '{"ms":5,"fd":1,"line":"out late"}' '{"ms":5,"fd":2,"line":"err tie"}' '{"exit":101}')"
expect_eq "rf_assemble merges streams by time and ends with the exit code" "$want" "$got"

printf '{"ms":0,"fd":1,"line":"YTDLPARR_F \\"{{STAGING}}/Song [x].mp3\\""}\n{"exit":0}\n' >"$tmp/clean.jsonl"
expect 0 "rf_check passes a clean fixture" rf_check "$tmp/clean.jsonl" /var/t/rec -- Somebody
printf '{"ms":0,"fd":2,"line":"%s"}\n' "$(printf '/%s/%s/x' Users someone)" >"$tmp/home.jsonl"
expect 1 "rf_check fails on a home-directory path" rf_check "$tmp/home.jsonl" /var/t/rec --
printf '{"ms":0,"fd":2,"line":"left /private/var/t/rec/x"}\n' >"$tmp/root.jsonl"
expect 1 "rf_check fails when the temp root remains" rf_check "$tmp/root.jsonl" /private/var/t/rec --
printf '{"ms":0,"fd":2,"line":"by SOMEBODY here"}\n' >"$tmp/name.jsonl"
expect 1 "rf_check fails when a forbidden name appears, in any case" rf_check "$tmp/name.jsonl" /var/t/rec -- Somebody

# generate.sh --check (regenerates; slow, so run once per case)
expect 0 "the drift check passes on the committed generated code" scripts/generate.sh --check
printf '// hand edit\n' >>"$drift_go"
cp "$drift_go" "$tmp/edited.go"
expect 1 "the drift check fails when generated Go is edited" scripts/generate.sh --check
if cmp -s "$drift_go" "$tmp/edited.go"; then
  pass "the drift check leaves the edited file for the developer to see"
else
  fail "the drift check leaves the edited file for the developer to see"
fi
cp "$tmp/gen/policy.gen.go" "$drift_go"
printf '// hand edit\n' >>"$drift_ts"
expect 1 "the drift check fails when the generated web client is edited" scripts/generate.sh --check
cp "$tmp/gen/api.schemas.ts" "$drift_ts"

# lint boundaries (each case must fail for its own reason, named by the pattern)
# expect_fail_with <description> <pattern> <command...>
expect_fail_with() {
  local desc="$1" pattern="$2" out
  shift 2
  if out="$("$@" 2>&1)"; then
    fail "$desc (it passed)"
  elif grep -qE -- "$pattern" <<<"$out"; then
    pass "$desc"
  else
    fail "$desc (failed without matching '$pattern')"
  fi
}

expect 0 "golangci-lint and the tidy check pass on the tree" scripts/lint.sh golangci tidy
printf '\ntool github.com/rtaz03/yt-dlparr/cmd/yt-dlparr\n' >>go.mod
expect_fail_with "a tool directive in the root go.mod fails lint" "gomoddirectives" scripts/lint.sh golangci
cp "$tmp/go.mod" go.mod
sed 's|^\([[:space:]]*github.com/stretchr/testify [^ ]*\)$|\1 // indirect|' "$tmp/go.mod" >go.mod
expect_fail_with "an untidy root go.mod fails lint" "not tidy" scripts/lint.sh tidy
cp "$tmp/go.mod" go.mod
printf 'package ytdlp\n\nimport _ "github.com/rtaz03/yt-dlparr/internal/files"\n' >"$depguard_plant"
expect_fail_with "ytdlp importing another internal package fails depguard" "depguard" scripts/lint.sh golangci
rm -f "$depguard_plant"
printf 'export async function load() {\n  return 1;\n}\n\nexport function run(): void {\n  load();\n}\n' >"$promise_plant"
expect_fail_with "an unawaited promise in web/src fails Biome" "noFloatingPromises" scripts/lint.sh biome
rm -f "$promise_plant"

# smoke.sh argument handling (sourced; no Docker)
# shellcheck source=scripts/smoke.sh
source scripts/smoke.sh

# smoke_args <args...>: prints "<full> <image>" from smoke_parse_args, or "error <status>".
smoke_args() {
  local status=0
  smoke_parse_args "$@" 2>/dev/null || status=$?
  if ((status == 0)); then echo "${SMOKE_FULL} ${SMOKE_IMAGE}"; else echo "error ${status}"; fi
}

expect_eq "smoke defaults to the probes on yt-dlparr:local" "0 yt-dlparr:local" "$(smoke_args)"
expect_eq "smoke --full turns on the downloads" "1 yt-dlparr:local" "$(smoke_args --full)"
expect_eq "smoke takes the image as its argument" "0 ghcr.io/rtaz03/yt-dlparr:edge" "$(smoke_args ghcr.io/rtaz03/yt-dlparr:edge)"
expect_eq "smoke takes --full before the image" "1 yt-dlparr:smoke" "$(smoke_args --full yt-dlparr:smoke)"
expect_eq "smoke takes --full after the image" "1 yt-dlparr:smoke" "$(smoke_args yt-dlparr:smoke --full)"
expect_eq "smoke rejects an unknown flag with status 2" "error 2" "$(smoke_args --fast)"
expect_eq "smoke rejects a second image with status 2" "error 2" "$(smoke_args one two)"
expect_eq "smoke rejects an empty image with status 2" "error 2" "$(smoke_args '')"
expect 0 "smoke --help succeeds" scripts/smoke.sh --help
expect_fail_with "smoke exits 2 on an unknown flag, naming it" "unknown argument '--fast'" scripts/smoke.sh --fast

expect 0 "smoke_owner_mode_ok accepts 1000:1000 and 644" smoke_owner_mode_ok "1000:1000 644"
expect 1 "smoke_owner_mode_ok rejects another owner" smoke_owner_mode_ok "0:0 644"
expect 1 "smoke_owner_mode_ok rejects another mode" smoke_owner_mode_ok "1000:1000 600"
expect 1 "smoke_owner_mode_ok rejects empty output" smoke_owner_mode_ok ""

expect_eq "smoke waits while the container starts" wait "$(smoke_health_verdict 'running starting')"
expect_eq "smoke waits while the container has no health yet" wait "$(smoke_health_verdict 'running ')"
expect_eq "smoke accepts a healthy container" ok "$(smoke_health_verdict 'running healthy')"
expect_eq "smoke fails at once on an unhealthy container" fail "$(smoke_health_verdict 'running unhealthy')"
expect_eq "smoke fails at once on an exited container" fail "$(smoke_health_verdict 'exited unhealthy')"
expect_eq "smoke fails at once on a missing container" fail "$(smoke_health_verdict '')"

expect_eq "smoke's temp folder defaults to TMPDIR" /var/t "$(SMOKE_TMPDIR='' TMPDIR=/var/t smoke_tmp_root)"
expect_eq "smoke's temp folder defaults to /tmp without TMPDIR" /tmp "$(SMOKE_TMPDIR='' TMPDIR='' smoke_tmp_root)"
expect_eq "SMOKE_TMPDIR overrides smoke's temp folder" /srv/smoke "$(SMOKE_TMPDIR=/srv/smoke TMPDIR=/var/t smoke_tmp_root)"

# smoke_curl_args <args...>: prints the argv smoke_curl passes to curl.
smoke_curl_args() {
  curl() { echo "$*"; }
  smoke_curl "$@"
  unset -f curl
}
expect_eq "smoke_curl bounds every request" "--max-time 10 --connect-timeout 5 -sS http://x" "$(smoke_curl_args -sS http://x)"
expect 1 "smoke.sh calls curl only through smoke_curl" grep -nE '(^|[^_[:alnum:]])curl[[:space:]]+-' scripts/smoke.sh
expect_eq "every docker run in smoke.sh has --pull never" "$(grep -c 'docker run -' scripts/smoke.sh)" "$(grep -c 'docker run --pull never' scripts/smoke.sh)"

# image.sh argument handling (fails before it reaches Docker)
# exit_status <command...>: prints the command's exit status.
exit_status() {
  local status=0
  "$@" >/dev/null 2>&1 || status=$?
  echo "$status"
}
expect_eq "image --platform without a value exits 2" 2 "$(exit_status scripts/image.sh --platform)"
expect_eq "image --tag without a value exits 2" 2 "$(exit_status scripts/image.sh --tag)"
expect_eq "image exits 2 on an unknown argument" 2 "$(exit_status scripts/image.sh --nope)"

# the run lock (on folders in $tmp, not the lock this run holds)
sh -c 'exit 0' &
dead=$!
wait "$dead" || true
mkdir "$tmp/stale.lock"
echo "$dead" >"$tmp/stale.lock/pid"
expect 0 "the lock is taken over when its PID is gone" tt_lock "$tmp/stale.lock" 0
expect_eq "the taken-over lock holds this run's PID" "$$" "$(cat "$tmp/stale.lock/pid" 2>/dev/null)"
mkdir "$tmp/old.lock"
expect 0 "a lock without a PID is taken over after a few seconds" tt_lock "$tmp/old.lock" 10
mkdir "$tmp/live.lock"
echo "$$" >"$tmp/live.lock/pid"
expect 1 "a lock whose PID is alive is not taken over" tt_lock "$tmp/live.lock" 1
expect_eq "the live lock keeps its holder" "$$" "$(cat "$tmp/live.lock/pid" 2>/dev/null)"

# pre-commit: a staged spec change without its regenerated code, in a
# throwaway index so the developer's staging area is untouched
git read-tree --index-output="$tmp/index" HEAD
GIT_INDEX_FILE="$tmp/index" git update-index --add --cacheinfo "100644,$(git rev-parse HEAD:README.md),api/openapi.yaml"
expect_fail_with "pre-commit refuses a staged spec without its regenerated code" "api/openapi.yaml is staged" \
  env GIT_INDEX_FILE="$tmp/index" .githooks/pre-commit

if ((failures > 0)); then
  echo "test-tooling: ${failures} failed" >&2
  exit 1
fi
echo "test-tooling: all passed"
