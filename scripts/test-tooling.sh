#!/usr/bin/env bash
# Tests for the repo tooling: scripts/check-private.sh, the commitlint config,
# the pure helpers in scripts/record-fixtures.sh, the argument handling in
# scripts/smoke.sh, scripts/notices.sh and scripts/release-draft.sh, the SBOM
# completion in scripts/sbom.sh, the
# package selection and snapshot fallback in scripts/debian-sources.sh, the
# status.d reader docker/debian-packages.sh, the stage lookup in
# scripts/dockerfile-image.sh, the published stage's contract and FFmpeg's
# check stages in docker/Dockerfile, the
# arguments of scripts/pin-ffmpeg.sh, the shared FFmpeg signature check in
# docker/ffmpeg/verify-signature.sh, the capability diff in
# docker/ffmpeg/check.sh, the generated-code drift check in
# scripts/generate.sh, the lint boundaries in scripts/lint.sh, Go's test cache
# for the fake yt-dlp's fixtures and the pre-commit hook's spec check.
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
# A package of its own for depguard fixtures that need no particular folder.
depguard_pkg=internal/zz_depguard_plant_$$
promise_plant=web/src/zz-floating-promise-$$.ts
shell_plant=docker/ffmpeg/zz-shellcheck-plant-$$.sh
docker_shell_plant=docker/zz-shellcheck-plant-$$.sh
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
  rm -f "$plant" "$link" "$depguard_plant" "$promise_plant" "$shell_plant" "$docker_shell_plant" || true
  rm -rf "$depguard_pkg" || true
  rm -f internal/pathsafe/zz_depguard_plant_$$.go internal/files/zz_depguard_plant_$$.go || true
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

# exit_status <command...>: prints the command's exit status.
exit_status() {
  local status=0
  "$@" >/dev/null 2>&1 || status=$?
  echo "$status"
}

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

meta_in=$'1\t1\tYTDLPARR_M {"title": "T", "uploader": "Some \\"One\\" \\u00e9", "duration": 15}\n2\t1\tYTDLPARR_F "uploader": "keep"'
meta_want=$'1\t1\tYTDLPARR_M {"title": "T", "uploader": "Test Uploader", "duration": 15}\n2\t1\tYTDLPARR_F "uploader": "keep"'
got="$(printf '%s\n' "$meta_in" | rf_redact_meta)"
expect_eq "rf_redact_meta replaces the uploader in metadata lines only" "$meta_want" "$got"

album_in=$'3\t1\t[MetadataParser] Parsed meta_album from \'%(album,channel,uploader|)s\': "Some O\'ne"\n4\t1\t[MetadataParser] Parsed meta_date from \'%(upload_date>%Y-%m-%d|)s\': \'2024-01-31\''
album_want=$'3\t1\t[MetadataParser] Parsed meta_album from \'%(album,channel,uploader|)s\': \'Test Uploader\'\n4\t1\t[MetadataParser] Parsed meta_date from \'%(upload_date>%Y-%m-%d|)s\': \'2024-01-31\''
got="$(printf '%s\n' "$album_in" | rf_redact_meta)"
expect_eq "rf_redact_meta replaces the album yt-dlp parsed from the channel" "$album_want" "$got"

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
cp scripts/testdata/lint/ytdlp-imports-files.go.txt "$depguard_plant"
expect_fail_with "ytdlp importing another internal package fails depguard" "ytdlp-is-a-leaf" scripts/lint.sh golangci
rm -f "$depguard_plant"

# lint_case <fixture in scripts/testdata/lint> <file to plant> <pattern> <description>:
# plants the fixture, lints only its folder and expects output matching the
# pattern (a depguard rule name, or a forbidigo message).
lint_case() {
  local fixture="$1" dest="$2" rule="$3" desc="$4"
  mkdir -p "$(dirname "$dest")"
  cp "scripts/testdata/lint/$fixture" "$dest"
  expect_fail_with "$desc" "$rule" golangci-lint run "./$(dirname "$dest")/..."
  rm -f "$dest"
}
lint_case app-imported-outside-cmd.go.txt "$depguard_pkg/plant.go" only-cmd-imports-app \
  "a package outside cmd importing internal/app fails depguard"
rm -rf "$depguard_pkg"
lint_case testutil-in-production.go.txt "$depguard_pkg/plant.go" test-helpers-are-test-only \
  "production code importing internal/testutil fails depguard"
rm -rf "$depguard_pkg"
lint_case goleak-in-production.go.txt "$depguard_pkg/plant.go" "goleak is imported only from tests" \
  "production code importing goleak fails depguard"
rm -rf "$depguard_pkg"
lint_case exec-outside-e2e.go.txt "$depguard_pkg/plant.go" "and the e2e tests run processes" \
  "running a process outside e2e/, internal/ytdlp and internal/config fails forbidigo"
rm -rf "$depguard_pkg"
lint_case pathsafe-imports-internal.go.txt "internal/pathsafe/zz_depguard_plant_$$.go" pathsafe-is-a-leaf \
  "pathsafe importing another internal package fails depguard"
lint_case files-imports-ytdlp.go.txt "internal/files/zz_depguard_plant_$$.go" files-imports-only-pathsafe \
  "files importing an internal package other than pathsafe fails depguard"
lint_case cookie-jar-imports-ytdlp.go.txt "internal/cookies/zz_depguard_plant_$$.go" cookies-imports-only-pathsafe \
  "cookies importing an internal package other than pathsafe fails depguard"
lint_case config-imports-ytdlp.go.txt "internal/config/zz_depguard_plant_$$.go" config-imports-only-pathsafe \
  "config importing an internal package other than pathsafe fails depguard"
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

smoke_json='{"streams": [{"codec_name": "h264"}, {"codec_name": "mov_text"}], "format": {"duration": "494.2"}}'
expect 0 "smoke_media_ok accepts media matching every pattern" smoke_media_ok "$smoke_json" '"codec_name": "mov_text"' '"duration": "4[0-9]{2}\.'
expect 1 "smoke_media_ok rejects media missing one pattern" smoke_media_ok "$smoke_json" '"codec_name": "mov_text"' '"codec_name": "opus"'
expect 1 "smoke_media_ok rejects empty ffprobe output" smoke_media_ok "" '"codec_name"'
expect 0 "smoke_media_ok accepts anything without patterns" smoke_media_ok "$smoke_json"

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

# The image has no shell: smoke reads files with docker cp and runs uid and
# stat checks in a helper container on distroless's pinned :debug image.
expect_eq "smoke's helper joins the container's PID and network namespaces as 1000:1000, read-only, with no capabilities" \
  "--rm --pid container:box --network container:box --volumes-from box:ro --user 1000:1000 --read-only --cap-drop ALL --security-opt no-new-privileges" \
  "$(smoke_helper_args box | tr '\n' ' ' | sed 's/ $//')"
expect 1 "smoke.sh runs no shell or file tool inside the image" \
  grep -nE 'docker exec [^ ]+ (sh|bash|test|stat|cat|id|ls)( |$)' scripts/smoke.sh
expect 0 "smoke_uids_ok accepts processes that all run as 1000:1000" smoke_uids_ok $'1000:1000\n1000:1000'
expect 1 "smoke_uids_ok rejects a process running as root" smoke_uids_ok $'0:0\n1000:1000'
expect 1 "smoke_uids_ok rejects empty output" smoke_uids_ok ""
expect 0 "smoke_pidns_ok accepts tini as PID 1 with yt-dlparr running" \
  smoke_pidns_ok $'1 1000:1000 tini\n7 1000:1000 yt-dlparr\n31 1000:1000 sh'
expect 1 "smoke_pidns_ok rejects a helper that sees only its own PID namespace" \
  smoke_pidns_ok $'1 1000:1000 sh\n8 1000:1000 cat'
expect 1 "smoke_pidns_ok rejects a namespace without yt-dlparr" smoke_pidns_ok $'1 1000:1000 tini\n9 1000:1000 sh'
expect 1 "smoke_pidns_ok rejects tini when it is not PID 1" \
  smoke_pidns_ok $'1 1000:1000 sh\n2 1000:1000 tini\n7 1000:1000 yt-dlparr'
expect 1 "smoke_pidns_ok rejects empty output" smoke_pidns_ok ""
expect_eq "smoke_proc_uids takes the uid:gid column of the process lines, once each" "1000:1000" \
  "$(smoke_proc_uids $'1 1000:1000 tini\n7 1000:1000 yt-dlparr')"
expect_eq "every docker run in smoke.sh names the platform" \
  "$(grep -c 'docker run -' scripts/smoke.sh)" "$(grep -c 'docker run -.*--platform "[$]SMOKE_PLATFORM"' scripts/smoke.sh)"
expect_eq "every docker pull in smoke.sh names the platform" \
  "$(grep -c 'docker pull -' scripts/smoke.sh)" "$(grep -c 'docker pull -.*--platform "[$]SMOKE_PLATFORM"' scripts/smoke.sh)"
mkdir -p "$tmp/licences/yt-dlp" "$tmp/licences/deno" "$tmp/licences/ffmpeg"
for licence in "${SMOKE_LICENCE_FILES[@]}"; do echo text >"$tmp/licences/$licence"; done
expect_eq "smoke_licences_missing finds every licence file in a copied folder" "" "$(smoke_licences_missing "$tmp/licences")"
: >"$tmp/licences/deno/LICENSE.md"
rm "$tmp/licences/SOURCES"
expect_eq "smoke_licences_missing names empty and missing licence files" "deno/LICENSE.md SOURCES" \
  "$(smoke_licences_missing "$tmp/licences" | tr '\n' ' ' | sed 's/ $//')"

# dockerfile-image.sh: the digest-pinned image a Dockerfile stage starts from
stages=scripts/testdata/dockerfile/stages.txt
expect_eq "dockerfile-image prints the image a stage starts from, whatever the keywords' case" \
  "gcr.io/distroless/cc-debian13:debug@sha256:2e282ba15d7fb2facb5ab3cc97af5a5a61b3e1fdb79531e788c8294a19da1d4e" \
  "$(scripts/dockerfile-image.sh helper "$stages")"
expect_eq "dockerfile-image skips a stage's --platform flag" \
  "debian:trixie-slim@sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0" \
  "$(scripts/dockerfile-image.sh debs "$stages")"
expect_fail_with "dockerfile-image refuses an image not pinned by digest" "not pinned by digest" \
  scripts/dockerfile-image.sh unpinned "$stages"
expect_fail_with "dockerfile-image refuses a stage built on another stage" "not pinned by digest" \
  scripts/dockerfile-image.sh app "$stages"
expect_fail_with "dockerfile-image fails on a stage the Dockerfile lacks" "no stage 'nosuch'" \
  scripts/dockerfile-image.sh nosuch "$stages"
expect_eq "dockerfile-image exits 2 without a stage" 2 "$(exit_status scripts/dockerfile-image.sh)"
expect 0 "the Dockerfile pins smoke's helper, distroless's :debug image, by digest" \
  grep -qE '^gcr\.io/distroless/cc-debian13:debug@sha256:[0-9a-f]{64}$' <(scripts/dockerfile-image.sh distroless-debug)
expect 0 "the Dockerfile pins the trixie-slim debian-sources fetches in, by digest" \
  grep -qE '^debian:trixie-slim@sha256:[0-9a-f]{64}$' <(scripts/dockerfile-image.sh runtime-debs)

# df_runtime_problems <Dockerfile>: prints each way the published image's
# stages break the Container contract. A stage inherits ENTRYPOINT and USER
# from the stage it starts from, and its base is the image at the end of that
# chain.
df_runtime_problems() {
  awk '
    toupper($1) == "FROM" {
      image = ""
      for (i = 2; i <= NF; i++) if ($i !~ /^--/) { image = $i; break }
      stage = (NF >= 4 && tolower($(NF - 1)) == "as") ? $NF : ""
      from[stage] = image
      last = stage
      next
    }
    toupper($1) == "ENTRYPOINT" { line = $0; sub(/^[^ ]+ +/, "", line); entry[stage] = line }
    toupper($1) == "USER" { user[stage] = $2 }
    function base(s) { while (s in from) s = from[s]; return s }
    function inherited(map, s) { while (s in from) { if (s in map) return map[s]; s = from[s] } return "" }
    END {
      if (last != "runtime") printf "the last stage is %s, not runtime\n", last
      if (last == "debug") print "debug is the last stage, so a build without --target makes the debug image"
      split("app runtime", stages, " ")
      for (i = 1; i <= 2; i++) {
        b = base(stages[i])
        if (b !~ /^gcr\.io\/distroless\/cc-debian13(:[A-Za-z0-9._-]+)?@sha256:[0-9a-f]+$/ || length(b) - index(b, "@sha256:") != 71 || b ~ /:debug@/)
          printf "%s starts from %s, not gcr.io/distroless/cc-debian13 by digest\n", stages[i], b
      }
      e = inherited(entry, "runtime")
      if (e !~ /^\["tini", "--", "[^"]+"/) printf "runtime'"'"'s ENTRYPOINT is %s, not [\"tini\", \"--\", ...]\n", e
      u = inherited(user, "runtime")
      if (u != "1000:1000") printf "runtime'"'"'s USER is %s, not 1000:1000\n", u
    }
  ' "$1"
}
expect_eq "the published image is distroless by digest, runs tini as 1000:1000 and is the last stage" "" \
  "$(df_runtime_problems docker/Dockerfile)"
expect_eq "df_runtime_problems names every broken rule of a bad Dockerfile" \
  "$(cat scripts/testdata/dockerfile/bad-runtime.problems.txt)" \
  "$(df_runtime_problems scripts/testdata/dockerfile/bad-runtime.txt)"
sed 's/^FROM distroless AS app$/FROM distroless-debug AS app/' docker/Dockerfile >"$tmp/Dockerfile.debug-base"
expect 0 "df_runtime_problems refuses distroless's :debug image as the runtime's base" \
  grep -q '^runtime starts from gcr.io/distroless/cc-debian13:debug@' <(df_runtime_problems "$tmp/Dockerfile.debug-base")

# FFmpeg's checks: the static ones (readelf) on the build host, the runtime
# ones on the distroless base with the added .debs, so FFmpeg loads exactly
# the libraries that ship, and the runtime copies FFmpeg only once both pass.
expect 0 "FFmpeg's runtime checks run on the distroless base" grep -qx 'FROM distroless AS ffmpeg-checked' docker/Dockerfile
expect 0 "the runtime checks see the added .debs as the runtime does" \
  grep -qx 'COPY --link --from=runtime-debs /rootfs/ /' <(awk '/^FROM distroless AS ffmpeg-checked$/,/^RUN /' docker/Dockerfile)
expect 0 "the runtime checks take FFmpeg from the hardening check" \
  grep -q -- '--from=ffmpeg-hardened /out/ffmpeg /out/ffprobe' <(awk '/^FROM distroless AS ffmpeg-checked$/,/^RUN /' docker/Dockerfile)
expect 0 "the hardening check takes FFmpeg from its build" grep -qx 'FROM ffmpeg AS ffmpeg-hardened' docker/Dockerfile
expect_eq "the app copies ffmpeg and ffprobe from ffmpeg-checked alone" \
  "COPY --link --from=ffmpeg-checked /out/ /usr/local/bin/" \
  "$(awk '/^FROM distroless AS app$/,/^FROM app AS debug$/' docker/Dockerfile | grep -E -- '--from=ffmpeg[a-z-]* /out/( |$|ff)')"

# mutate.sh argument handling (sourced; no mutation run)
# shellcheck source=scripts/mutate.sh
source scripts/mutate.sh

# mutate_args <args...>: prints "<min efficacy> <packages>" from
# mutate_parse_args, or "error <status>".
mutate_args() {
  local status=0
  mutate_parse_args "$@" 2>/dev/null || status=$?
  if ((status != 0)); then echo "error $status"; else echo "${MUTATE_MIN_EFFICACY:--} ${MUTATE_PKGS[*]}"; fi
}
expect_eq "mutate defaults to the logic packages and no threshold" \
  "- internal/jobs internal/jobstore internal/ytdlp internal/files internal/pathsafe internal/config internal/httpapi" "$(mutate_args)"
expect_eq "mutate takes packages as arguments" "- internal/files internal/config" "$(mutate_args internal/files ./internal/config/)"
expect_eq "mutate takes --min-efficacy" "75.5 internal/jobs" "$(mutate_args --min-efficacy 75.5 internal/jobs)"
expect_eq "mutate takes --min-efficacy=N" "80 internal/jobs" "$(mutate_args internal/jobs --min-efficacy=80)"
expect_eq "mutate rejects an unknown flag with status 2" "error 2" "$(mutate_args --fast)"
expect_eq "mutate rejects --min-efficacy without a value" "error 2" "$(mutate_args --min-efficacy)"
expect_eq "mutate rejects a non-numeric --min-efficacy" "error 2" "$(mutate_args --min-efficacy high)"
expect_eq "mutate rejects --min-efficacy over 100" "error 2" "$(mutate_args --min-efficacy 101)"
expect_eq "mutate rejects a package that is not a folder" "error 2" "$(mutate_args internal/nope)"
expect_eq "mutate rejects a package outside the repository" "error 2" "$(mutate_args ../x)"
expect_eq "mutate rejects an absolute package path" "error 2" "$(mutate_args /tmp)"
expect 0 "mutate --help succeeds" scripts/mutate.sh --help
expect_fail_with "mutate exits 2 on an unknown flag, naming it" "unknown argument '--fast'" scripts/mutate.sh --fast
expect 0 "mutate_below flags an efficacy under the threshold" mutate_below 74.99 75
expect 1 "mutate_below accepts an efficacy at the threshold" mutate_below 75.00 75
expect 1 "mutate_below accepts an efficacy over the threshold" mutate_below 100.00 99.5

# docker/debian-packages.sh, which reads the image's dpkg status.d records for
# SOURCES and debian-sources.sh (fixture folders recorded from the image)
deb_fix=scripts/testdata/debian
expect_eq "debian-packages lists each package with its source and source version, binNMUs stripped" \
  "$(cat "$deb_fix/listing.txt")" "$(docker/debian-packages.sh "$deb_fix/base" "$deb_fix/added")"
expect_eq "debian-packages --sources writes SOURCES' Debian lines, one per source, with snapshot URLs" \
  "$(cat "$deb_fix/sources.txt")" "$(docker/debian-packages.sh --sources "$deb_fix/added" "$deb_fix/base")"
expect_eq "debian-packages exits 2 without a status.d folder" 2 "$(exit_status docker/debian-packages.sh)"
expect_eq "debian-packages exits 2 on a missing folder" 2 "$(exit_status docker/debian-packages.sh "$tmp/no-such-status.d")"
mkdir -p "$tmp/empty-status.d"
expect_fail_with "debian-packages fails on a folder without packages" "no packages" \
  docker/debian-packages.sh "$tmp/empty-status.d"
expect_fail_with "debian-packages fails on a package in two status.d folders, which one copy would overwrite" \
  "zlib1g is in both .*/base and .*/overlap" docker/debian-packages.sh "$deb_fix/base" "$deb_fix/overlap"
expect_fail_with "debian-packages --sources fails on a package in two status.d folders" \
  "zlib1g is in both" docker/debian-packages.sh --sources "$deb_fix/base" "$deb_fix/overlap"
expect 0 "the sources stage reads the base's and the added status.d folders together" \
  grep -q 'debian-packages.sh --sources /status/base /status/added' docker/Dockerfile
expect 0 "debian-packages --help succeeds" docker/debian-packages.sh --help
expect 0 "the image writes SOURCES with debian-packages" \
  grep -q 'debian-packages.sh --sources' docker/Dockerfile
expect 1 "the image build no longer asks dpkg-query" grep -q 'dpkg-query' docker/Dockerfile
expect 0 "the build context lets debian-packages in" grep -qx '!docker/debian-packages.sh' docker/Dockerfile.dockerignore
# shellcheck disable=SC2016
printf '#!/usr/bin/env bash\nx=a\necho "$x" | sed s/a/b/\n' >"$docker_shell_plant"
expect_fail_with "shellcheck covers docker/'s scripts" "SC2001" scripts/lint.sh shell
rm -f "$docker_shell_plant"

# debian-sources.sh package selection (sourced; no Docker, fixture doc folders)
# shellcheck source=scripts/debian-sources.sh
source scripts/debian-sources.sh

docs="$tmp/doc"
mkdir -p "$docs"/{ffmpeg,libavcodec61,libc6,tini,libgomp1,nodoc,libfull,libother}
printf 'Files: *\nLicense: GPL-2+\n' >"$docs/ffmpeg/copyright"
printf 'Files: *\nLicense: GPL-2+\n' >"$docs/libavcodec61/copyright"
printf 'Files: *\nLicense: LGPL-2.1+\n' >"$docs/libc6/copyright"
printf 'Files: *\nLicense: Expat\n' >"$docs/tini/copyright"
printf 'Files: *\nLicense: GPL-3+ with GCC-Runtime-3.1 exception\n' >"$docs/libgomp1/copyright"
printf 'This package is under the GNU General Public License, version 2.\n' >"$docs/libfull/copyright"
printf 'Files: *\nLicense: BSD-3-clause\n' >"$docs/libother/copyright"
ln -s libavcodec61 "$docs/libavlink"

expect 0 "ds_names_gpl finds a GPL licence field" ds_names_gpl "$docs/ffmpeg/copyright"
expect 0 "ds_names_gpl finds an LGPL licence field" ds_names_gpl "$docs/libc6/copyright"
expect 0 "ds_names_gpl finds the spelled-out GNU General Public License" ds_names_gpl "$docs/libfull/copyright"
expect 1 "ds_names_gpl passes over an Expat licence" ds_names_gpl "$docs/tini/copyright"
expect 1 "ds_names_gpl passes over a BSD licence" ds_names_gpl "$docs/libother/copyright"

listing="$(printf '%s\t%s\t%s\n' \
  ffmpeg ffmpeg 7:7.1.6-0+deb13u1 \
  libavcodec61 ffmpeg 7:7.1.6-0+deb13u1 \
  libc6 glibc 2.41-12 \
  tini tini 0.19.0-3 \
  libgomp1 gcc-14 14.2.0-19 \
  nodoc nodoc 1.0-1 \
  libfull libfull 2.0-1 \
  libother libother 3.0-1 \
  libavlink ffmpeg 7:7.1.6-0+deb13u1)"
got="$(ds_select "$docs" <<<"$listing" 2>/dev/null | tr '\n' ' ')"
expect_eq "ds_select keeps GPL-family sources once each, at their exact versions, sorted" \
  "ffmpeg=7:7.1.6-0+deb13u1 gcc-14=14.2.0-19 glibc=2.41-12 libfull=2.0-1 nodoc=1.0-1 " "$got"
warned="$(ds_select "$docs" <<<"$listing" 2>&1 >/dev/null)"
if grep -q 'nodoc has no copyright file' <<<"$warned"; then
  pass "ds_select warns about a package without a copyright file"
else
  fail "ds_select warns about a package without a copyright file (got '$warned')"
fi
mkdir -p "$docs/libssl3t64" "$docs/libllvm19"
printf 'Files: external/perl/Text-Template-1.56/*\nLicense: Artistic or GPL-1+\n' >"$docs/libssl3t64/copyright"
printf 'software that is licensed under the GPLv2 ("Combined Software")\n' >"$docs/libllvm19/copyright"
expect_eq "ds_select leaves out the reviewed exclusion, whatever its copyright says" "" \
  "$(printf 'libssl3t64\topenssl\t3.5.10-1~deb13u1\n' | ds_select "$docs")"
expect_eq "ds_select keeps a source whose exclusion left with the package" "llvm-toolchain-19=1:19.1.7-3" \
  "$(printf 'libllvm19\tllvm-toolchain-19\t1:19.1.7-3\n' | ds_select "$docs")"
expect_eq "ds_select prints nothing for an empty listing" "" "$(ds_select "$docs" </dev/null)"

# A copied doc tree is the image's, so its links must stay inside the copy.
expect 0 "ds_check_doc accepts relative links inside the copied docs" ds_check_doc "$docs"
mkdir -p "$tmp/absdoc/libabs"
ln -s /usr/share/common-licenses/GPL-2 "$tmp/absdoc/libabs/copyright"
expect_fail_with "ds_check_doc refuses an absolute symlink in the copied docs" \
  "absolute symlink .*libabs/copyright" ds_check_doc "$tmp/absdoc"
mkdir -p "$tmp/outside" "$docs/libescape"
printf 'Files: *\nLicense: GPL-2+\n' >"$tmp/outside/copyright"
ln -s ../../outside/copyright "$docs/libescape/copyright"
# ds_select_one <doc folder> <listing line>: ds_select on one package.
ds_select_one() { printf '%s\n' "$2" | ds_select "$1"; }
expect_fail_with "ds_select refuses a copyright file that resolves outside the copied docs" \
  "libescape/copyright resolves outside" ds_select_one "$docs" $'libescape\tescape\t1.0-1'
expect_eq "ds_select follows a relative link inside the copied docs" "ffmpeg=7:7.1.6-0+deb13u1" \
  "$(ds_select_one "$docs" $'libavlink\tffmpeg\t7:7.1.6-0+deb13u1')"
rm "$docs/libescape/copyright"
# shellcheck disable=SC2016
expect 0 "debian-sources checks each copied doc tree before reading it" \
  grep -q 'ds_check_doc "$tmp/image$i/doc"' scripts/debian-sources.sh

# ds_args <args...>: prints "<output> <images...> | <platforms...>" from
# ds_parse_args, or "error <status>".
ds_args() {
  local status=0
  ds_parse_args "$@" 2>/dev/null || status=$?
  if ((status == 0)); then
    echo "${DS_OUTPUT} ${DS_IMAGES[*]} | ${DS_PLATFORMS[*]}"
  else
    echo "error ${status}"
  fi
}
expect_eq "debian-sources takes an output and one image with its platform" \
  "out.tar.gz yt-dlparr:local | linux/arm64" "$(ds_args out.tar.gz yt-dlparr:local@linux/arm64)"
expect_eq "debian-sources takes several images, each with its platform" \
  "o.tar.gz a:amd64 a:arm64 | linux/amd64 linux/arm64" "$(ds_args o.tar.gz a:amd64@linux/amd64 a:arm64@linux/arm64)"
expect_eq "debian-sources splits the platform off an image pinned by digest" \
  "o.tar.gz ghcr.io/x/y@sha256:abc | linux/arm64/v8" "$(ds_args o.tar.gz ghcr.io/x/y@sha256:abc@linux/arm64/v8)"
expect_eq "debian-sources needs each image's platform" "error 2" "$(ds_args out.tar.gz yt-dlparr:local)"
expect_eq "debian-sources does not take a digest for a platform" "error 2" "$(ds_args out.tar.gz x@sha256:abc)"
expect_eq "debian-sources needs an image" "error 2" "$(ds_args out.tar.gz)"
expect_eq "debian-sources needs an output ending .tar.gz" "error 2" "$(ds_args out.tar yt-dlparr:local@linux/amd64)"
expect_eq "debian-sources rejects an unknown flag" "error 2" "$(ds_args --nope out.tar.gz x@linux/amd64)"
expect 0 "debian-sources --help succeeds" scripts/debian-sources.sh --help
expect_eq "every docker run in debian-sources.sh names the platform" \
  "$(grep -c 'docker run ' scripts/debian-sources.sh)" "$(grep -c 'docker run .*--platform "' scripts/debian-sources.sh)"
expect_eq "every docker create in debian-sources.sh names the platform" \
  "$(grep -c 'docker create ' scripts/debian-sources.sh)" "$(grep -c 'docker create .*--platform "' scripts/debian-sources.sh)"
expect 1 "debian-sources runs nothing inside the image, which has no shell or dpkg-query" \
  grep -nE '^[^#]*(dpkg-query|--entrypoint [^ ]+ "\$\{?(1|image|DS_IMAGES))' scripts/debian-sources.sh
expect_eq "ds_listing reads a copied status.d folder" \
  "$(grep -E '^(liblzma5|libmp3lame0|libxml2|tini)'$'\t' "$deb_fix/listing.txt")" "$(ds_listing "$deb_fix/added")"

expect_eq "ds_snapshot_version escapes the epoch colon, plus and tilde" "7%3A7.1.6-0%2Bdeb13u1%7E1" \
  "$(ds_snapshot_version '7:7.1.6-0+deb13u1~1')"

# ds_snapshot_fetch against a fake curl serving snapshot.debian.org's API
mkdir -p "$tmp/snap/files" "$tmp/snap/ok" "$tmp/snap/bad"
printf 'dsc body\n' >"$tmp/snap/files/tini_0.19.0-3.dsc"
printf 'orig body\n' >"$tmp/snap/files/tini_0.19.0.orig.tar.gz"
snap_dsc_sha1="$(sha1sum "$tmp/snap/files/tini_0.19.0-3.dsc" | cut -d' ' -f1)"
snap_orig_sha1="$(sha1sum "$tmp/snap/files/tini_0.19.0.orig.tar.gz" | cut -d' ' -f1)"
printf '{"fileinfo":{"%s":[{"name":"tini_0.19.0-3.dsc"}],"%s":[{"name":"tini_0.19.0.orig.tar.gz"},{"name":"tini_0.19.0.orig.tar.gz"}]}}\n' \
  "$snap_dsc_sha1" "$snap_orig_sha1" >"$tmp/snap/srcfiles.json"
# snap_fetch <folder> <tamper 0|1>: runs ds_snapshot_fetch tini=0.19.0-3 in <folder>.
snap_fetch() {
  (
    cd "$1"
    SNAP="$tmp/snap" TAMPER="$2"
    curl() {
      local url="${*: -1}" out
      while (($#)); do
        if [[ "$1" == -o ]]; then out="$2"; fi
        shift
      done
      case "$url" in
        */mr/package/tini/0.19.0-3/srcfiles\?fileinfo=1) cat "$SNAP/srcfiles.json" ;;
        */file/"$snap_dsc_sha1") cp "$SNAP/files/tini_0.19.0-3.dsc" "$out" ;;
        */file/"$snap_orig_sha1")
          cp "$SNAP/files/tini_0.19.0.orig.tar.gz" "$out"
          if ((TAMPER)); then echo x >>"$out"; fi
          ;;
        *) return 22 ;;
      esac
    }
    ds_snapshot_fetch tini=0.19.0-3
  )
}
if snap_fetch "$tmp/snap/ok" 0 >/dev/null 2>&1 &&
  cmp -s "$tmp/snap/ok/tini_0.19.0-3.dsc" "$tmp/snap/files/tini_0.19.0-3.dsc" &&
  cmp -s "$tmp/snap/ok/tini_0.19.0.orig.tar.gz" "$tmp/snap/files/tini_0.19.0.orig.tar.gz"; then
  pass "ds_snapshot_fetch downloads each source file by its SHA-1"
else
  fail "ds_snapshot_fetch downloads each source file by its SHA-1"
fi
expect 1 "ds_snapshot_fetch fails on a file that does not match its SHA-1" snap_fetch "$tmp/snap/bad" 1

# notices.sh argument handling (fails before it builds anything)
expect_eq "notices without an output exits 2" 2 "$(exit_status scripts/notices.sh)"
expect_eq "notices with an empty output exits 2" 2 "$(exit_status scripts/notices.sh '')"
expect_eq "notices with two outputs exits 2" 2 "$(exit_status scripts/notices.sh a b)"
expect_fail_with "notices prints its usage on bad arguments" "usage: scripts/notices.sh" scripts/notices.sh

# release-draft.sh against a fake gh on PATH
mkdir -p "$tmp/fakegh"
cat >"$tmp/fakegh/gh" <<'FAKEGH'
#!/usr/bin/env bash
echo "$*" >>"$FAKE_GH_LOG"
if [[ "$1 $2" == "release view" ]]; then
  case "$FAKE_GH_STATE" in
    draft) echo true ;;
    published) echo false ;;
    none) echo "release not found" >&2; exit 1 ;;
    *) echo "HTTP 401: Bad credentials" >&2; exit 1 ;;
  esac
fi
FAKEGH
chmod +x "$tmp/fakegh/gh"
# release_draft <state>: runs release-draft.sh for v1.2.3 with a fake release
# in <state> and prints "<exit status>|<gh calls after the view, joined by ;>".
release_draft() {
  local log="$tmp/fakegh/log.$1" status=0
  : >"$log"
  PATH="$tmp/fakegh:$PATH" FAKE_GH_LOG="$log" FAKE_GH_STATE="$1" \
    scripts/release-draft.sh v1.2.3 notes.md a.tar.gz b.tar.gz >/dev/null 2>&1 || status=$?
  echo "${status}|$(grep -v '^release view ' "$log" | paste -sd ';' -)"
}
expect_eq "release-draft creates a draft when the tag has no release" \
  "0|release create v1.2.3 --draft --verify-tag --title v1.2.3 --notes-file notes.md a.tar.gz b.tar.gz" \
  "$(release_draft none)"
expect_eq "release-draft refreshes an existing draft's notes and assets" \
  "0|release edit v1.2.3 --draft --verify-tag --title v1.2.3 --notes-file notes.md;release upload v1.2.3 --clobber a.tar.gz b.tar.gz" \
  "$(release_draft draft)"
expect_eq "release-draft refuses to touch a published release" "1|" "$(release_draft published)"
expect_eq "release-draft stops when gh cannot read the release" "1|" "$(release_draft broken)"
expect_fail_with "release-draft says why it refuses a published release" "already published" \
  env PATH="$tmp/fakegh:$PATH" FAKE_GH_LOG=/dev/null FAKE_GH_STATE=published scripts/release-draft.sh v1.2.3 notes.md a.tar.gz
expect_eq "release-draft needs a tag, notes and an asset" 2 "$(exit_status scripts/release-draft.sh v1.2.3 notes.md)"
expect 0 "release-draft --help succeeds" scripts/release-draft.sh --help

# sbom.sh: completing Syft's SPDX document (sourced; no Docker)
# shellcheck source=scripts/sbom.sh
source scripts/sbom.sh
cat >"$tmp/sbom-dockerfile" <<'DOCKERFILE'
ARG YTDLP_VERSION=2026.12.06
ARG DENO_VERSION=2.9.8
ARG FFMPEG_VERSION=9.1
DOCKERFILE
cat >"$tmp/sbom-syft.json" <<'SPDX'
{"spdxVersion":"SPDX-2.3","SPDXID":"SPDXRef-DOCUMENT","packages":[
 {"SPDXID":"SPDXRef-image","name":"yt-dlparr","versionInfo":"1.2.3"},
 {"SPDXID":"SPDXRef-deno","name":"deno","versionInfo":"2.9.8"}],
 "relationships":[{"spdxElementId":"SPDXRef-DOCUMENT","relationshipType":"DESCRIBES","relatedSpdxElement":"SPDXRef-image"}]}
SPDX
sb_complete "$tmp/sbom-syft.json" "$tmp/sbom-dockerfile" >"$tmp/sbom-out.json" 2>/dev/null || true
expect_eq "sbom adds the yt-dlp and FFmpeg Syft missed, at the Dockerfile's versions" \
  "deno 2.9.8;ffmpeg 9.1;yt-dlp 2026.12.06;yt-dlparr 1.2.3" \
  "$(jq -r '[.packages[] | "\(.name) \(.versionInfo)"] | sort | join(";")' "$tmp/sbom-out.json" 2>/dev/null)"
expect_eq "sbom puts the added packages inside the image" \
  "SPDXRef-image CONTAINS SPDXRef-Package-ffmpeg;SPDXRef-image CONTAINS SPDXRef-Package-yt-dlp" \
  "$(jq -r '[.relationships[] | select(.relationshipType == "CONTAINS") | "\(.spdxElementId) CONTAINS \(.relatedSpdxElement)"] | sort | join(";")' "$tmp/sbom-out.json" 2>/dev/null)"
expect_eq "sbom gives each added package a purl and a licence" \
  "pkg:generic/ffmpeg@9.1 LGPL-2.1-or-later;pkg:github/yt-dlp/yt-dlp@2026.12.06 Unlicense" \
  "$(jq -r '[.packages[] | select(.SPDXID | startswith("SPDXRef-Package-")) | "\(.externalRefs[0].referenceLocator) \(.licenseDeclared)"] | sort | join(";")' "$tmp/sbom-out.json" 2>/dev/null)"
sed '/DENO/d' "$tmp/sbom-dockerfile" >"$tmp/sbom-dockerfile-short"
expect_fail_with "sbom fails when the Dockerfile lacks a pinned version" "DENO_VERSION" \
  sb_complete "$tmp/sbom-syft.json" "$tmp/sbom-dockerfile-short"
expect_eq "sbom needs an image and an output" 2 "$(exit_status scripts/sbom.sh yt-dlparr:local)"
expect 0 "sbom --help succeeds" scripts/sbom.sh --help

# image.sh argument handling (fails before it reaches Docker)
expect_eq "image --platform without a value exits 2" 2 "$(exit_status scripts/image.sh --platform)"
expect_eq "image --tag without a value exits 2" 2 "$(exit_status scripts/image.sh --tag)"
expect_eq "image exits 2 on an unknown argument" 2 "$(exit_status scripts/image.sh --nope)"
expect_eq "image --target without a value exits 2" 2 "$(exit_status scripts/image.sh --target)"
expect_eq "image --target takes only runtime or debug" 2 "$(exit_status scripts/image.sh --target ffmpeg)"
# image_build <args...>: prints the build command image.sh runs, from a fake docker.
mkdir -p "$tmp/fakedocker"
# shellcheck disable=SC2016
printf '#!/bin/sh\nif [ "$2" != --check ]; then echo "$*"; fi\n' >"$tmp/fakedocker/docker"
chmod +x "$tmp/fakedocker/docker"
image_build() { PATH="$tmp/fakedocker:$PATH" scripts/image.sh "$@"; }
expect 0 "image builds the published runtime target by default" grep -q -- '--target runtime ' <(image_build --platform linux/arm64)
expect 0 "image tags the runtime yt-dlparr:local" grep -q -- '--tag yt-dlparr:local ' <(image_build --platform linux/arm64)
expect 0 "image --target debug builds the debug target" grep -q -- '--target debug ' <(image_build --platform linux/arm64 --target debug)
expect 0 "image --target debug tags yt-dlparr:debug, leaving yt-dlparr:local alone" \
  grep -q -- '--tag yt-dlparr:debug ' <(image_build --platform linux/arm64 --target debug)
expect 0 "image --tag overrides the debug tag" grep -q -- '--tag mine ' <(image_build --target debug --tag mine)
expect 0 "the build's allowlist sits beside docker/Dockerfile, where BuildKit reads it" test -f docker/Dockerfile.dockerignore
expect 1 "no root .dockerignore competes with the allowlist" test -e .dockerignore
expect_eq "every image build in image.sh names docker/Dockerfile" \
  "$(grep -c 'docker buildx build' scripts/image.sh)" "$(grep -c -e '--file docker/Dockerfile' scripts/image.sh)"

# pin-ffmpeg.sh argument handling (sourced; no network)
# shellcheck source=scripts/pin-ffmpeg.sh
source scripts/pin-ffmpeg.sh
# pf_args <args...>: prints the version from pf_parse_args, or "error <status>".
pf_args() {
  local status=0
  pf_parse_args "$@" 2>/dev/null || status=$?
  if ((status == 0)); then echo "$PF_VERSION"; else echo "error ${status}"; fi
}
expect_eq "pin-ffmpeg takes a major.minor version" 9.1 "$(pf_args 9.1)"
expect_eq "pin-ffmpeg takes a major.minor.patch version" 9.1.2 "$(pf_args 9.1.2)"
expect_eq "pin-ffmpeg rejects a tag name" "error 2" "$(pf_args n9.1)"
expect_eq "pin-ffmpeg rejects a path" "error 2" "$(pf_args ../9.1)"
expect_eq "pin-ffmpeg rejects a second version" "error 2" "$(pf_args 9.1 9.2)"
expect_eq "pin-ffmpeg needs a version" "error 2" "$(pf_args)"
expect 0 "pin-ffmpeg --help succeeds" scripts/pin-ffmpeg.sh --help
expect_eq "pin-ffmpeg exits 2 on a bad version" 2 "$(exit_status scripts/pin-ffmpeg.sh latest)"
expect_fail_with "pin-ffmpeg prints its usage on bad arguments" "usage: scripts/pin-ffmpeg.sh" scripts/pin-ffmpeg.sh
# docker/ffmpeg/verify-signature.sh, which the build, the pin script and the
# release job share, against a fake gpg that writes a recorded status
mkdir -p "$tmp/fakegpg" "$tmp/sig"
cat >"$tmp/fakegpg/gpg" <<'FAKE'
#!/bin/sh
while [ "$#" -gt 0 ]; do
  if [ "$1" = --status-file ]; then
    printf '%b' "$FAKE_GPG_STATUS" >"$2"
    exit "${FAKE_GPG_EXIT:-0}"
  fi
  shift
done
FAKE
chmod +x "$tmp/fakegpg/gpg"
printf 'tarball' >"$tmp/sig/ffmpeg.tar.xz"
printf 'signature' >"$tmp/sig/ffmpeg.tar.xz.asc"
printf 'not the key' >"$tmp/sig/other-key.asc"
vs_fpr=FCF986EA15E6E293A5644F10B4322F04D67658D8
vs_other=0123456789ABCDEF0123456789ABCDEF01234567
# vs <status> [<key>] [<gpg exit status>]: runs the helper with gpg reporting
# <status>.
vs() {
  FAKE_GPG_STATUS="$1" FAKE_GPG_EXIT="${3:-0}" PATH="$tmp/fakegpg:$PATH" \
    docker/ffmpeg/verify-signature.sh "${2:-docker/ffmpeg/ffmpeg-devel.asc}" "$tmp/sig/ffmpeg.tar.xz" "$tmp/sig/ffmpeg.tar.xz.asc"
}
vs_good="[GNUPG:] GOODSIG B4322F04D67658D8 FFmpeg release signing key\n[GNUPG:] VALIDSIG $vs_fpr 2026-12-01 1 0 4 0 1 10 00 $vs_fpr\n"
expect_eq "the committed FFmpeg signing key has the pinned SHA-256" \
  397b3becedcd5a98769967ff1ff8501ddc89f8368b8f766e4701377d7dbaabe5 "$(pf_sha256 docker/ffmpeg/ffmpeg-devel.asc)"
expect 0 "verify-signature accepts a good signature from the pinned primary key" vs "$vs_good"
expect_fail_with "verify-signature rejects a good signature from another key" "no good signature from $vs_fpr" \
  vs "[GNUPG:] GOODSIG 0123456789ABCDEF Someone\n[GNUPG:] VALIDSIG $vs_other 2026-12-01 1 0 4 0 1 10 00 $vs_other\n"
expect_fail_with "verify-signature rejects a subkey signature whose primary is another key" "no good signature" \
  vs "[GNUPG:] GOODSIG 0123456789ABCDEF Someone\n[GNUPG:] VALIDSIG $vs_fpr 2026-12-01 1 0 4 0 1 10 00 $vs_other\n"
expect_fail_with "verify-signature rejects a bad signature" "no good signature" \
  vs "[GNUPG:] BADSIG B4322F04D67658D8 FFmpeg release signing key\n" docker/ffmpeg/ffmpeg-devel.asc 1
expect_fail_with "verify-signature rejects a signature it could not check" "no good signature" \
  vs "[GNUPG:] ERRSIG B4322F04D67658D8 1 10 00 1764547200 9 -\n[GNUPG:] NO_PUBKEY B4322F04D67658D8\n"
expect_fail_with "verify-signature rejects a VALIDSIG without a GOODSIG" "no good signature" \
  vs "[GNUPG:] VALIDSIG $vs_fpr 2026-12-01 1 0 4 0 1 10 00 $vs_fpr\n"
expect_fail_with "verify-signature rejects a key file without the pinned SHA-256" "not the pinned" \
  vs "$vs_good" "$tmp/sig/other-key.asc"
expect_eq "verify-signature exits 2 without its three files" 2 \
  "$(exit_status docker/ffmpeg/verify-signature.sh docker/ffmpeg/ffmpeg-devel.asc "$tmp/sig/ffmpeg.tar.xz")"
expect_eq "verify-signature exits 2 on a missing file" 2 \
  "$(exit_status docker/ffmpeg/verify-signature.sh docker/ffmpeg/ffmpeg-devel.asc "$tmp/sig/none" "$tmp/sig/ffmpeg.tar.xz.asc")"
expect 0 "the FFmpeg build verifies the tarball's signature with the shared helper" \
  grep -q 'verify-signature.sh .*ffmpeg-devel.asc' docker/Dockerfile
expect 0 "the release job verifies FFmpeg's signature with the shared helper" \
  grep -q 'docker/ffmpeg/verify-signature.sh docker/ffmpeg/ffmpeg-devel.asc' .github/workflows/image.yaml
expect 0 "pin-ffmpeg verifies with the shared helper" grep -q 'verify-signature.sh' scripts/pin-ffmpeg.sh

# docker/ffmpeg/check.sh's capability diff, against a fake ffmpeg that prints
# listings recorded from FFmpeg 9.1
ffdir="$tmp/ffmpeg"
cp -R scripts/testdata/ffmpeg "$ffdir"
ff_check() { PATH="$ffdir:$PATH" docker/ffmpeg/check.sh "$@"; }
expect_eq "ffmpeg check lists every kind of component ffmpeg reports, sorted" \
  "$(cat scripts/testdata/ffmpeg/capabilities.txt)" "$(ff_check --list 2>&1)"
expect 0 "ffmpeg check passes when ffmpeg has exactly the listed components" \
  ff_check scripts/testdata/ffmpeg/capabilities.txt
printf ' A....D aac                  AAC (Advanced Audio Coding)\n' >>"$ffdir/listings/encoders.txt"
expect_fail_with "ffmpeg check fails on a component beyond the list, naming it" '^\+encoder aac$' \
  ff_check scripts/testdata/ffmpeg/capabilities.txt
cp scripts/testdata/ffmpeg/listings/encoders.txt "$ffdir/listings/encoders.txt"
printf 'Supported file protocols:\nInput:\n  file\n  https\nOutput:\n' >"$ffdir/listings/protocols.txt"
expect_fail_with "ffmpeg check fails on a listed component ffmpeg lacks, naming it" '^-protocol-output file$' \
  ff_check scripts/testdata/ffmpeg/capabilities.txt
expect_eq "ffmpeg check exits 2 without a capability list" 2 "$(exit_status ff_check)"
# shellcheck disable=SC2016
printf '#!/usr/bin/env bash\nx=a\necho "$x" | sed s/a/b/\n' >"$shell_plant"
expect_fail_with "shellcheck covers docker/ffmpeg's scripts" "SC2001" scripts/lint.sh shell
rm -f "$shell_plant"
# check.sh --hardening, against a fake readelf printing listings recorded from
# the arm64 build; each case edits a copy and restores it
elf="$ffdir/elf"
expect 0 "ffmpeg hardening passes a PIE with BIND_NOW and a non-executable stack" ff_check --hardening "$ffdir/ffmpeg"
sed -i.bak 's/DYN (Position-Independent Executable file)/EXEC (Executable file)/' "$elf/h.txt"
expect_fail_with "ffmpeg hardening fails on a binary that is not PIE" "not a position-independent executable" \
  ff_check --hardening "$ffdir/ffmpeg"
mv "$elf/h.txt.bak" "$elf/h.txt"
sed -i.bak '/FLAGS/d' "$elf/d.txt"
expect_fail_with "ffmpeg hardening fails without BIND_NOW" "BIND_NOW" ff_check --hardening "$ffdir/ffmpeg"
mv "$elf/d.txt.bak" "$elf/d.txt"
sed -i.bak '/(FLAGS_1)/d' "$elf/d.txt"
expect 0 "ffmpeg hardening takes BIND_NOW in FLAGS alone" ff_check --hardening "$ffdir/ffmpeg"
mv "$elf/d.txt.bak" "$elf/d.txt"
sed -i.bak '/GNU_STACK/s/ RW  / RWE /' "$elf/l.txt"
expect_fail_with "ffmpeg hardening fails on an executable stack" "executable stack" ff_check --hardening "$ffdir/ffmpeg"
mv "$elf/l.txt.bak" "$elf/l.txt"
sed -i.bak '/GNU_STACK/d' "$elf/l.txt"
expect_fail_with "ffmpeg hardening fails without a GNU_STACK header" "executable stack" ff_check --hardening "$ffdir/ffmpeg"
mv "$elf/l.txt.bak" "$elf/l.txt"
expect_eq "ffmpeg hardening exits 2 without a binary" 2 "$(exit_status ff_check --hardening)"
expect_eq "the release job reads one FFmpeg version from the Dockerfile" 1 \
  "$(sed -n 's/^ARG FFMPEG_VERSION=//p' docker/Dockerfile | grep -cE '^[0-9]+\.[0-9]+(\.[0-9]+)?$')"
expect_eq "the release job reads one FFmpeg checksum from the Dockerfile" 1 \
  "$(sed -n 's/^ARG FFMPEG_SHA256=//p' docker/Dockerfile | grep -cE '^[0-9a-f]{64}$')"
expect_eq "ffmpeg check exits 2 when the fixtures folder is missing" 2 \
  "$(exit_status ff_check scripts/testdata/ffmpeg/capabilities.txt "$tmp/no-such-fixtures")"
expect_eq "ffmpeg-fixtures exits 2 on an argument" 2 "$(exit_status scripts/ffmpeg-fixtures.sh --now)"
expect_eq "every FFmpeg fixture is under 200 KB" "" \
  "$(find docker/ffmpeg/fixtures -type f -size +199k)"
expect 0 "the FFmpeg fixtures are there" test -s docker/ffmpeg/fixtures/playlist.m3u8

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

# Go's test cache: the fake yt-dlp reads its fixtures in a subprocess the cache
# can't see, so ytdlptest embeds them and the test binary changes with them.
# Each case runs a fake test in a copy of the module, appends a blank line to
# the fixture it replays, and runs it again; in the fixture copy ytdlptest
# reads them from disk, and the second run must come from the cache.
# fc_copy <folder>: copies the module's Go sources and fixtures, dated in the
# past so the cache will store results.
fc_copy() {
  git ls-files --cached --others --exclude-standard -- go.mod go.sum internal/ytdlp internal/testutil |
    tar -cf - -T - | tar -xf - -C "$1"
  find "$1" -exec touch -t 202001010000 {} +
}
# fc_second_run <folder>: prints the second run's result line.
fc_second_run() {
  local run=(go test -run '^TestScenarioFallsBackToSynthetic$' ./internal/ytdlp/ytdlptest/integration/)
  (cd "$1" && GOWORK=off GOFLAGS=-mod=readonly "${run[@]}" >/dev/null 2>&1) || return 1
  printf '\n' >>"$1/internal/ytdlp/ytdlptest/testdata/fixtures/synthetic-untagged-failure.jsonl"
  (cd "$1" && GOWORK=off GOFLAGS=-mod=readonly "${run[@]}" 2>&1 | tail -1)
}
mkdir "$tmp/fc-tracked" "$tmp/fc-untracked"
fc_copy "$tmp/fc-tracked"
fc_copy "$tmp/fc-untracked"
cp scripts/testdata/gocache/inputs_untracked.go "$tmp/fc-untracked/internal/ytdlp/ytdlptest/inputs.go"
if [[ "$(fc_second_run "$tmp/fc-tracked")" =~ ^ok.*[0-9]s$ ]]; then
  pass "a changed fake fixture reruns the tests that replay it"
else
  fail "a changed fake fixture reruns the tests that replay it"
fi
if [[ "$(fc_second_run "$tmp/fc-untracked")" == *"(cached)"* ]]; then
  pass "the cache check catches a fake whose fixtures go untracked"
else
  fail "the cache check catches a fake whose fixtures go untracked"
fi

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
