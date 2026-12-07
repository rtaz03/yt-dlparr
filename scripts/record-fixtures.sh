#!/usr/bin/env bash
# Records the yt-dlp fixtures that the fake yt-dlp replays in tests:
# internal/ytdlp/ytdlptest/testdata/fixtures/<scenario>.jsonl.
#
# Scenarios: audio and video (the default job of each kind, from one CC BY
# test video) and failure (a video ID that doesn't exist).
#
# Downloads the pinned yt-dlp into .cache/yt-dlparr/ and checks its SHA-256,
# needs a local ffmpeg and deno, then runs each scenario once under a minimal
# environment in a temporary data folder. Each stdout and stderr line is
# timestamped (ms since start), the staging folder and temp root become
# {{STAGING}}, and the result is refused if a home-directory path, the temp
# root or a name from the video's metadata remains. Needs the network; never
# runs in CI.
#
# The rf_* helpers are pure and tested in scripts/test-tooling.sh, which
# sources this file; main only runs when the file is executed.
set -euo pipefail

RF_REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

# renovate: datasource=github-release-attachments depName=yt-dlp/yt-dlp versioning=loose
YTDLP_VERSION=2026.12.06
YTDLP_SHA256_MACOS=4cc85940e10e5d7f8705d1461dba87fda6d9f703fc3ea3de978349c4492c1417
YTDLP_SHA256_LINUX=babeaad74de6d6457ea026b3934fff8de57e0d65a353d93895957af07c427046
YTDLP_SHA256_LINUX_AARCH64=08f4e51c5b8ed97db1a9ee4b0a30d4865472223f8ebb8684dc343f726e2cac31

SOURCE_URL='https://www.youtube.com/watch?v=almHxrDJeuE'
# Well-formed, but no video has this ID.
FAILURE_URL='https://www.youtube.com/watch?v=yTdLpArR000'

FIXTURES_DIR="internal/ytdlp/ytdlptest/testdata/fixtures"

# rf_now_ms: milliseconds since the epoch.
rf_now_ms() {
  perl -MTime::HiRes=time -e 'printf "%d\n", time() * 1000'
}

# rf_stamp <fd> <start-ms>: stdin lines become "<ms>\t<fd>\t<line>", where ms
# is the time the line was read, relative to start-ms.
rf_stamp() {
  perl -MTime::HiRes=time -e '
    $| = 1;
    my ($fd, $start) = @ARGV;
    while (my $l = <STDIN>) {
      chomp $l;
      printf "%d\t%s\t%s\n", int(time() * 1000) - $start, $fd, $l;
    }' "$1" "$2"
}

# rf_forms <path>: the path plus its macOS /private alias (/var and /tmp are
# symlinks into /private there).
rf_forms() {
  printf '%s\n' "$1"
  case "$1" in
    /private/*) printf '%s\n' "${1#/private}" ;;
    /var/* | /tmp/*) printf '/private%s\n' "$1" ;;
  esac
}

# rf_rewrite <path>...: replaces each literal path in stdin with {{STAGING}},
# longest first, so the staging folder wins over the temp root above it.
rf_rewrite() {
  perl -e '
    my @paths = sort { length($b) <=> length($a) } @ARGV;
    while (my $l = <STDIN>) {
      $l =~ s/\Q$_\E/{{STAGING}}/g for @paths;
      print $l;
    }' "$@"
}

# rf_redact_meta: in YTDLPARR_M lines, the uploader becomes "Test Uploader",
# and so does the album the audio job's --parse-metadata takes from the
# channel, since the fixtures never carry a real channel name (rf_check
# refuses one).
rf_redact_meta() {
  perl -pe 's/^(\d+\t\d+\tYTDLPARR_M .*?"uploader": )"(?:[^"\\]|\\.)*"/$1"Test Uploader"/;
    s/^(\d+\t\d+\t\[MetadataParser\] Parsed meta_album from \x27[^\x27]*\x27: ).*$/$1\x27Test Uploader\x27/'
}

# rf_encode: "<ms>\t<fd>\t<line>" lines become fixture objects
# {"ms":<ms>,"fd":<fd>,"line":"<line>"}.
rf_encode() {
  perl -MJSON::PP -MEncode -e '
    my $json = JSON::PP->new->allow_nonref;
    binmode STDOUT, ":encoding(UTF-8)";
    while (my $l = <STDIN>) {
      chomp $l;
      my ($ms, $fd, $text) = split /\t/, $l, 3;
      $text = decode("UTF-8", $text // "");
      printf "{\"ms\":%d,\"fd\":%d,\"line\":%s}\n", $ms, $fd, $json->encode($text);
    }'
}

# rf_assemble <stdout-stamped> <stderr-stamped> <exit> <path>...: merges the
# two streams by time (stdout first on a tie), rewrites every form of each
# path to {{STAGING}}, redacts the uploader, and ends with {"exit":<exit>}.
rf_assemble() {
  local out="$1" err="$2" code="$3" p
  shift 3
  local paths=()
  for p in "$@"; do
    while IFS= read -r f; do paths+=("$f"); done < <(rf_forms "$p")
  done
  sort -s -t "$(printf '\t')" -k1,1n "$out" "$err" | rf_rewrite ${paths[@]+"${paths[@]}"} | rf_redact_meta | rf_encode
  printf '{"exit":%d}\n' "$code"
}

# rf_check <fixture> <path>... -- <name>...: fails if the fixture holds a
# home-directory path, any form of the given paths, or any of the names
# (case-insensitive; names shorter than three characters are skipped). Never
# prints a name.
rf_check() {
  local file="$1" a f seen=0 bad=0
  shift
  local paths=() names=()
  for a in "$@"; do
    if ((seen == 0)) && [[ "$a" == "--" ]]; then
      seen=1
    elif ((seen)); then
      names+=("$a")
    else
      paths+=("$a")
    fi
  done
  if ! "$RF_REPO/scripts/check-private.sh" --message "$file" 2>/dev/null; then
    echo "record-fixtures: ${file} contains a home-directory path" >&2
    bad=1
  fi
  for a in ${paths[@]+"${paths[@]}"}; do
    while IFS= read -r f; do
      if grep -qF -- "$f" "$file"; then
        echo "record-fixtures: ${file} still contains the temporary folder" >&2
        bad=1
      fi
    done < <(rf_forms "$a")
  done
  for a in ${names[@]+"${names[@]}"}; do
    if ((${#a} >= 3)) && grep -qiF -- "$a" "$file"; then
      echo "record-fixtures: ${file} contains a name from the video's metadata" >&2
      bad=1
    fi
  done
  return "$bad"
}

rf_sha256() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$1" | cut -d' ' -f1
  else
    shasum -a 256 "$1" | cut -d' ' -f1
  fi
}

# rf_fetch: prints the path of the pinned yt-dlp, downloading it if needed.
rf_fetch() {
  local asset sum dir bin
  case "$(uname -s)/$(uname -m)" in
    Darwin/*) asset=yt-dlp_macos sum="$YTDLP_SHA256_MACOS" ;;
    Linux/x86_64) asset=yt-dlp_linux sum="$YTDLP_SHA256_LINUX" ;;
    Linux/aarch64 | Linux/arm64) asset=yt-dlp_linux_aarch64 sum="$YTDLP_SHA256_LINUX_AARCH64" ;;
    *)
      echo "record-fixtures: no pinned yt-dlp for $(uname -s) $(uname -m)" >&2
      return 1
      ;;
  esac
  dir="$RF_REPO/.cache/yt-dlparr"
  bin="$dir/${asset}-${YTDLP_VERSION}"
  if [[ ! -x "$bin" || "$(rf_sha256 "$bin")" != "$sum" ]]; then
    mkdir -p "$dir"
    echo "record-fixtures: downloading ${asset} ${YTDLP_VERSION}" >&2
    curl -fsSL --retry 3 -o "$bin.part" \
      "https://github.com/yt-dlp/yt-dlp/releases/download/${YTDLP_VERSION}/${asset}"
    if [[ "$(rf_sha256 "$bin.part")" != "$sum" ]]; then
      rm -f "$bin.part"
      echo "record-fixtures: SHA-256 mismatch for ${asset} ${YTDLP_VERSION}" >&2
      return 1
    fi
    chmod +x "$bin.part"
    mv "$bin.part" "$bin"
  fi
  printf '%s\n' "$bin"
}

rf_need() {
  if ! command -v "$1" >/dev/null 2>&1; then
    echo "record-fixtures: $1 not found on PATH; $2" >&2
    exit 1
  fi
}

# rf_env <command...>: runs a command with only the minimal environment the
# server gives yt-dlp (design: Argv).
rf_env() {
  env -i PATH="$RF_PATH" HOME="$RF_TMP/home" XDG_CACHE_HOME="$RF_TMP/xdg-cache" \
    DENO_DIR="$RF_TMP/deno" LANG=C.UTF-8 TMPDIR="$RF_TMP/tmp" "$@"
}

# rf_argv <kind> <staging>: the argv for the default audio or video job.
# Must match internal/ytdlp/argv.go (BuildArgv with the default Options of
# that kind and the default network settings from internal/config);
# internal/ytdlp/integration/argv_recorder_test.go checks both.
rf_argv() {
  RF_ARGV=(
    --ignore-config --no-plugin-dirs --no-exec
    --no-playlist --max-downloads=1
    --no-mtime --no-quiet --progress --newline --color=no_color
    "--cache-dir=$RF_DATA/cache/yt-dlp"
    "--js-runtimes=deno:$RF_DENO"
    "--paths=$2"
    "--output=%(title)s [%(id)s].%(ext)s"
    --socket-timeout=20 --retries=10 --fragment-retries=10
    --extractor-retries=3 --file-access-retries=3
    --retry-sleep=http:exp=1:30 --retry-sleep=fragment:exp=1:30 --retry-sleep=extractor:exp=1:30
    --concurrent-fragments=1 --abort-on-unavailable-fragments
    '--progress-template=download:YTDLPARR_P {"status":%(progress.status|null)j,"downloaded":%(progress.downloaded_bytes|null)j,"total":%(progress.total_bytes|null)j,"estimate":%(progress.total_bytes_estimate|null)j,"speed":%(progress.speed|null)j,"eta":%(progress.eta|null)j,"frag":%(progress.fragment_index|null)j,"frags":%(progress.fragment_count|null)j,"format":%(info.format_id|null)j,"vcodec":%(info.vcodec|null)j,"acodec":%(info.acodec|null)j}'
    '--progress-template=postprocess:YTDLPARR_PP {"status":%(progress.status|null)j,"pp":%(progress.postprocessor|null)j}'
    '--print=after_move:YTDLPARR_F %(filepath)j'
    '--print=before_dl:YTDLPARR_M %(.{title,uploader,duration,extractor_key,playlist_title,playlist_count})j'
  )
  case "$1" in
    audio) RF_ARGV+=(-x --audio-format=mp3) ;;
    video) RF_ARGV+=('--format-sort=vcodec:h264,ext:mp4:m4a' --merge-output-format=mp4 --remux-video=mp4) ;;
    *)
      echo "record-fixtures: unknown kind $1" >&2
      return 1
      ;;
  esac
  RF_ARGV+=(--embed-thumbnail --embed-metadata '--parse-metadata=%(upload_date>%Y-%m-%d|)s:%(meta_date)s')
  if [[ $1 == audio ]]; then
    RF_ARGV+=('--parse-metadata=%(album,channel,uploader|)s:%(meta_album)s')
  fi
  RF_ARGV+=(--embed-chapters)
}

# rf_record <scenario> <kind> <url> <name>...: records one fixture.
rf_record() {
  local scenario="$1" kind="$2" url="$3"
  shift 3
  local staging="$RF_DATA/staging/$scenario"
  local out="$RF_TMP/$scenario.out" err="$RF_TMP/$scenario.err"
  local start code=0 p1 p2
  mkdir -p "$staging"
  rf_argv "$kind" "$staging"
  mkfifo "$out.fifo" "$err.fifo"
  start="$(rf_now_ms)"
  rf_stamp 1 "$start" <"$out.fifo" >"$out" &
  p1=$!
  rf_stamp 2 "$start" <"$err.fifo" >"$err" &
  p2=$!
  echo "record-fixtures: recording ${scenario}" >&2
  rf_env "$RF_YTDLP" "${RF_ARGV[@]}" -- "$url" </dev/null >"$out.fifo" 2>"$err.fifo" || code=$?
  wait "$p1" "$p2"
  rf_assemble "$out" "$err" "$code" "$staging" "$RF_STAGING_PHYS/$scenario" "$RF_TMP" "$RF_TMP_PHYS" \
    >"$RF_TMP/$scenario.jsonl"
  rf_check "$RF_TMP/$scenario.jsonl" "$RF_TMP" "$RF_TMP_PHYS" -- "$@"
  mv "$RF_TMP/$scenario.jsonl" "$RF_REPO/$FIXTURES_DIR/$scenario.jsonl"
  echo "record-fixtures: ${scenario}: exit ${code}, $(grep -c '' "$RF_REPO/$FIXTURES_DIR/$scenario.jsonl") lines" >&2
  RF_LAST_EXIT="$code"
}

main() {
  cd "$RF_REPO"
  rf_need curl "install it with your package manager."
  rf_need perl "install it with your package manager."
  rf_need ffmpeg "install it locally (for example brew install ffmpeg, or apt install ffmpeg)."
  rf_need deno "install Deno 2.x locally (see https://docs.deno.com/runtime/getting_started/installation/)."

  RF_YTDLP="$(rf_fetch)"
  RF_DENO="$(command -v deno)"
  RF_PATH="$(dirname "$(command -v ffmpeg)"):$(dirname "$RF_DENO"):/usr/bin:/bin"

  local base="${TMPDIR:-/tmp}"
  RF_TMP="$(mktemp -d "${base%/}/yt-dlparr-record.XXXXXX")"
  trap 'rm -rf "$RF_TMP"' EXIT
  RF_TMP_PHYS="$(cd -P "$RF_TMP" && pwd -P)"
  RF_DATA="$RF_TMP/data"
  RF_STAGING_PHYS="$RF_TMP_PHYS/data/staging"
  mkdir -p "$RF_TMP/home" "$RF_TMP/xdg-cache" "$RF_TMP/deno" "$RF_TMP/tmp" "$RF_DATA/cache/yt-dlp"

  local version
  version="$(rf_env "$RF_YTDLP" --version)"
  if [[ "$version" != "$YTDLP_VERSION" ]]; then
    echo "record-fixtures: expected yt-dlp ${YTDLP_VERSION}, got ${version}" >&2
    exit 1
  fi

  # Names from the source video's metadata, kept in the temp folder only, so
  # rf_check can refuse a fixture that mentions any of them.
  local meta="$RF_TMP/names.txt" names=() n licence
  rf_env "$RF_YTDLP" --ignore-config --no-plugin-dirs --no-exec --no-playlist --skip-download \
    "--cache-dir=$RF_DATA/cache/yt-dlp" "--js-runtimes=deno:$RF_DENO" \
    '--print=%(license|)s' '--print=%(uploader|)s' '--print=%(uploader_id|)s' \
    '--print=%(channel|)s' '--print=%(creators.0|)s' '--print=%(artists.0|)s' \
    -- "$SOURCE_URL" </dev/null >"$meta"
  licence="$(sed -n 1p "$meta")"
  case "$licence" in
    *"Creative Commons"*) ;;
    *)
      echo "record-fixtures: the source video is no longer Creative Commons (${licence})" >&2
      exit 1
      ;;
  esac
  while IFS= read -r n; do
    n="${n#@}"
    [[ -n "$n" ]] && names+=("$n")
  done < <(sed 1d "$meta")
  if ((${#names[@]} == 0)); then
    echo "record-fixtures: no uploader names in the metadata; cannot check the fixtures" >&2
    exit 1
  fi

  mkdir -p "$FIXTURES_DIR"
  local kind
  for kind in audio video; do
    rf_record "$kind" "$kind" "$SOURCE_URL" "${names[@]}"
    if [[ "$RF_LAST_EXIT" != 0 && "$RF_LAST_EXIT" != 101 ]] ||
      [[ "$(grep -c 'YTDLPARR_F ' "$FIXTURES_DIR/$kind.jsonl")" != 1 ]]; then
      echo "record-fixtures: the ${kind} scenario did not succeed with one file" >&2
      exit 1
    fi
  done
  rf_record failure audio "$FAILURE_URL" "${names[@]}"
  if [[ "$RF_LAST_EXIT" == 0 || "$RF_LAST_EXIT" == 101 ]]; then
    echo "record-fixtures: the failure scenario did not fail" >&2
    exit 1
  fi
}

if [[ "${BASH_SOURCE[0]}" == "$0" ]]; then
  main "$@"
fi
