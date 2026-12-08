#!/usr/bin/env bash
set -euo pipefail

SMOKE_REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SMOKE_HEALTH_TIMEOUT="${SMOKE_HEALTH_TIMEOUT:-120}"
SMOKE_JOB_TIMEOUT="${SMOKE_JOB_TIMEOUT:-600}"

smoke_usage() {
  echo "usage: scripts/smoke.sh [--full] [image]   (image defaults to yt-dlparr:local)"
}

smoke_parse_args() {
  SMOKE_FULL=0
  SMOKE_IMAGE=yt-dlparr:local
  SMOKE_HELP=0
  local image_set=0
  while (($# > 0)); do
    case "$1" in
      --full) SMOKE_FULL=1 ;;
      -h | --help) SMOKE_HELP=1 ;;
      -*)
        echo "smoke: unknown argument '$1'" >&2
        smoke_usage >&2
        return 2
        ;;
      *)
        if ((image_set)) || [[ -z "$1" ]]; then
          echo "smoke: expected one non-empty image, got '$1'" >&2
          smoke_usage >&2
          return 2
        fi
        SMOKE_IMAGE="$1"
        image_set=1
        ;;
    esac
    shift
  done
}

smoke_owner_mode_ok() {
  [[ "$1" == "1000:1000 644" ]]
}

smoke_root_tree_ok() {
  [[ "$1" == 0 && -z "$2" ]]
}

smoke_tmp_root() {
  echo "${SMOKE_TMPDIR:-${TMPDIR:-/tmp}}"
}

smoke_health_verdict() {
  case "$1" in
    "running healthy") echo ok ;;
    "running unhealthy") echo fail ;;
    running*) echo wait ;;
    *) echo fail ;;
  esac
}

smoke_curl() {
  local bounds=(--max-time 10 --connect-timeout 5)
  curl "${bounds[@]}" "$@"
}

SMOKE_LICENCE_FILES=(
  LICENSE
  THIRD_PARTY_NOTICES.go.txt
  third-party-notices.web.txt
  yt-dlp/LICENSE
  yt-dlp/THIRD_PARTY_LICENSES.txt
  deno/LICENSE.md
  ffmpeg/COPYING.LGPLv2.1
  ffmpeg/LICENSE.md
  SOURCES
)

smoke_helper_args() {
  printf '%s\n' --rm --pid "container:$1" --network "container:$1" --volumes-from "$1:ro" \
    --user 1000:1000 --read-only --cap-drop ALL --security-opt no-new-privileges
}

smoke_helper() {
  local applet="$1" args=() arg
  shift
  while IFS= read -r arg; do args+=("$arg"); done < <(smoke_helper_args "$smoke_name")
  docker run --pull never --platform "$SMOKE_PLATFORM" "${args[@]}" --entrypoint "/busybox/${applet}" "$SMOKE_HELPER" "$@"
}

smoke_uids_ok() {
  [[ -n "$1" ]] && ! grep -qvx '1000:1000' <<<"$1"
}

smoke_proc_uids() {
  [[ -z "$1" ]] || awk '{ print $2 }' <<<"$1" | sort -u
}

smoke_pidns_ok() {
  awk '$1 == 1 && $3 == "tini" { tini = 1 } $3 == "yt-dlparr" { app = 1 } END { exit !(tini && app) }' <<<"$1"
}

smoke_licences_missing() {
  local file
  for file in "${SMOKE_LICENCE_FILES[@]}"; do
    [[ -s "$1/$file" ]] || echo "$file"
  done
}

smoke_pinned_ytdlp() {
  sed -n 's/^ARG YTDLP_VERSION=//p' "$1" | head -n 1
}

smoke_running() {
  [[ "$(docker inspect --format '{{.State.Running}}' "$smoke_name" 2>/dev/null)" == true ]]
}

smoke_failures=0
smoke_ok() { echo "ok: $*"; }
smoke_fail() { echo "FAIL: $*" >&2; smoke_failures=$((smoke_failures + 1)); }

smoke_cleanup() {
  if [[ -n "${smoke_name:-}" ]]; then
    if ((smoke_failures > 0)); then
      echo "--- container log (last 40 lines) ---" >&2
      docker logs --tail 40 "$smoke_name" >&2 || true
    fi
    docker rm --force "$smoke_name" >/dev/null 2>&1 || true
  fi
  if [[ -n "${smoke_tmp:-}" && -d "$smoke_tmp" ]]; then
    docker run --pull never --platform "$SMOKE_PLATFORM" --rm --user 0:0 --entrypoint /busybox/rm \
      --network none --read-only --cap-drop ALL --cap-add DAC_OVERRIDE \
      --security-opt no-new-privileges \
      --volume "$smoke_tmp:/smoke" "$SMOKE_HELPER" \
      -rf /smoke/data /smoke/video /smoke/audio >/dev/null 2>&1 || true
    rm -rf "$smoke_tmp"
  fi
}

smoke_wait_healthy() {
  local deadline=$((SECONDS + SMOKE_HEALTH_TIMEOUT)) status
  while ((SECONDS < deadline)); do
    status="$(docker inspect --format '{{.State.Status}} {{if .State.Health}}{{.State.Health.Status}}{{end}}' "$smoke_name" 2>/dev/null || true)"
    case "$(smoke_health_verdict "$status")" in
      ok) return 0 ;;
      wait) sleep 1 ;;
      *) echo "container is ${status:-gone}" >&2; return 1 ;;
    esac
  done
  echo "not healthy after ${SMOKE_HEALTH_TIMEOUT}s" >&2
  return 1
}

smoke_probe() {
  local path="$1" code
  code="$(smoke_curl -sS -o /dev/null -w '%{http_code}' "${smoke_base}${path}" || true)"
  if [[ "$code" == 200 ]]; then smoke_ok "GET ${path} is 200"; else smoke_fail "GET ${path} is 200 (got ${code})"; fi
}

smoke_host_check() {
  local ok refused
  ok="$(smoke_curl -sS -o /dev/null -w '%{http_code}' "${smoke_base}/api/info" || true)"
  refused="$(smoke_curl -sS -o /dev/null -w '%{http_code}' -H 'Host: rebound.example' "${smoke_base}/api/info" || true)"
  if [[ "$ok" == 200 && "$refused" == 403 ]]; then
    smoke_ok "GET /api/info is 200 for 127.0.0.1 and 403 for another host"
  else
    smoke_fail "GET /api/info is 200 for 127.0.0.1 and 403 for another host (got ${ok} and ${refused})"
  fi
}

smoke_media_ok() {
  local json="$1" pattern
  shift
  [[ -n "$json" ]] || return 1
  for pattern in "$@"; do
    grep -Eq -- "$pattern" <<<"$json" || return 1
  done
}

smoke_download() {
  local label="$1" url="$2" options="$3" folder="$4"
  local patterns=("${@:5}")
  local started=$SECONDS body job id state deadline saved file_id size host_file owner_mode code
  body="$(jq -n --arg url "$url" --argjson options "$options" '{url: $url, options: $options}')"
  job="$(smoke_curl -sS -X POST -H 'Content-Type: application/json' --data "$body" "${smoke_base}/api/jobs" || true)"
  id="$(jq -r '.id // empty' <<<"$job" 2>/dev/null || true)"
  if [[ -z "$id" ]]; then
    smoke_fail "${label}: POST /api/jobs creates a job (got ${job})"
    return
  fi

  deadline=$((SECONDS + SMOKE_JOB_TIMEOUT))
  state=queued
  while ((SECONDS < deadline)); do
    if ! smoke_running; then
      smoke_fail "${label}: the container stops while the job runs"
      return
    fi
    job="$(smoke_curl -sS "${smoke_base}/api/jobs/${id}" || true)"
    state="$(jq -r '.state // empty' <<<"$job" 2>/dev/null || true)"
    case "$state" in
      completed | failed | cancelled) break ;;
    esac
    sleep 2
  done
  if [[ "$state" != completed ]]; then
    smoke_fail "${label}: the job completes (state ${state:-unknown}: $(jq -r '.error // empty' <<<"$job" 2>/dev/null))"
    return
  fi
  smoke_ok "${label}: the job completes in $((SECONDS - started))s"

  saved="$(jq -r '.files[0].savedPath // empty' <<<"$job")"
  file_id="$(jq -r '.files[0].id // empty' <<<"$job")"
  size="$(jq -r '.files[0].size // empty' <<<"$job")"
  host_file="${smoke_tmp}/${folder}/${saved}"
  if [[ -n "$saved" && -f "$host_file" && "$(wc -c <"$host_file" | tr -d ' ')" == "$size" ]]; then
    smoke_ok "${label}: ${saved} (${size} bytes) is in the mounted ${folder} folder"
  else
    smoke_fail "${label}: the file is in the mounted ${folder} folder (savedPath '${saved}', size ${size})"
    return
  fi

  owner_mode="$(smoke_helper stat -c '%u:%g %a' "/media/${folder}/${saved}" || true)"
  if smoke_owner_mode_ok "$owner_mode"; then
    smoke_ok "${label}: the saved file is owned by 1000:1000 with mode 0644"
  else
    smoke_fail "${label}: the saved file is owned by 1000:1000 with mode 0644 (got '${owner_mode}')"
  fi

  code="$(smoke_curl -sS -o "${smoke_tmp}/served" -w '%{http_code}' "${smoke_base}/api/jobs/${id}/files/${file_id}" || true)"
  if [[ "$code" == 200 ]] && cmp -s "${smoke_tmp}/served" "$host_file"; then
    smoke_ok "${label}: GET /api/jobs/{id}/files/{fileId} serves the saved file"
  else
    smoke_fail "${label}: GET /api/jobs/{id}/files/{fileId} serves the saved file (status ${code})"
  fi
  rm -f "${smoke_tmp}/served"

  if ((${#patterns[@]} > 0)); then
    local probe
    probe="$(docker exec "$smoke_name" ffprobe -hide_banner -loglevel error -show_format -show_streams \
      -show_chapters -print_format json "file:/media/${folder}/${saved}" || true)"
    if smoke_media_ok "$probe" "${patterns[@]}"; then
      smoke_ok "${label}: ffprobe finds ${patterns[*]}"
    else
      smoke_fail "${label}: ffprobe finds ${patterns[*]}"
    fi
  fi
}

smoke_main() {
  local status=0
  smoke_parse_args "$@" || status=$?
  if ((status != 0)); then exit "$status"; fi
  if ((SMOKE_HELP)); then
    smoke_usage
    exit 0
  fi
  cd "$SMOKE_REPO"
  local tool
  for tool in docker curl jq; do
    if ! command -v "$tool" >/dev/null; then
      echo "smoke: ${tool} is required" >&2
      exit 1
    fi
  done

  if ! SMOKE_HELPER="$(scripts/dockerfile-image.sh distroless-debug)"; then
    exit 1
  fi
  if ! SMOKE_PLATFORM="$(docker image inspect --format '{{.Os}}/{{.Architecture}}' "$SMOKE_IMAGE")"; then
    echo "smoke: ${SMOKE_IMAGE} is not a local image" >&2
    exit 1
  fi
  if ! docker image inspect --platform "$SMOKE_PLATFORM" "$SMOKE_HELPER" >/dev/null 2>&1 &&
    ! docker pull -q --platform "$SMOKE_PLATFORM" "$SMOKE_HELPER" >/dev/null; then
    echo "smoke: cannot pull the helper ${SMOKE_HELPER}" >&2
    exit 1
  fi

  local started=$SECONDS
  smoke_tmp="$(mktemp -d "$(smoke_tmp_root)/yt-dlparr-smoke.XXXXXX")"
  smoke_name="yt-dlparr-smoke-$$"
  trap smoke_cleanup EXIT
  mkdir "$smoke_tmp/data" "$smoke_tmp/video" "$smoke_tmp/audio"
  chmod 0777 "$smoke_tmp/data" "$smoke_tmp/video" "$smoke_tmp/audio"

  echo "smoke: ${SMOKE_IMAGE}$( ((SMOKE_FULL)) && echo ' (full)')"
  if ! docker run --pull never --platform "$SMOKE_PLATFORM" --detach --name "$smoke_name" \
    --read-only \
    --tmpfs /tmp:noexec,nosuid,mode=1777,size=64m \
    --cap-drop ALL \
    --stop-timeout 15 \
    --security-opt no-new-privileges \
    --publish 127.0.0.1::8080 \
    --volume "$smoke_tmp/data:/data" \
    --volume "$smoke_tmp/video:/media/video" \
    --volume "$smoke_tmp/audio:/media/audio" \
    --env YTDLPARR_VIDEO_DIR=/media/video \
    --env YTDLPARR_AUDIO_DIR=/media/audio \
    --env YTDLPARR_ALLOWED_HOSTS=127.0.0.1 \
    "$SMOKE_IMAGE" >/dev/null; then
    smoke_fail "docker run starts ${SMOKE_IMAGE}"
    exit 1
  fi

  if smoke_wait_healthy; then
    smoke_ok "the healthcheck reports healthy"
  else
    smoke_fail "the healthcheck reports healthy"
    exit 1
  fi
  local port
  if ! port="$(docker port "$smoke_name" 8080/tcp)" || [[ -z "$port" ]]; then
    smoke_fail "docker port finds the published port"
    exit 1
  fi
  port="$(head -n 1 <<<"$port")"
  smoke_base="http://127.0.0.1:${port##*:}"

  local procs uids
  # shellcheck disable=SC2016 # the single-quoted script runs in the helper container
  procs="$(smoke_helper sh -c 'for p in /proc/[0-9]*; do
    u="$(stat -c "%u:%g" "$p" 2>/dev/null)" && c="$(cat "$p/comm" 2>/dev/null)" && echo "${p#/proc/} $u $c"
  done' 2>/dev/null || true)"
  uids="$(smoke_proc_uids "$procs")"
  if smoke_pidns_ok "$procs"; then
    smoke_ok "the helper sees the container's processes: tini as PID 1, and yt-dlparr"
  else
    smoke_fail "the helper sees the container's processes: tini as PID 1, and yt-dlparr (got '$(tr '\n' ';' <<<"$procs")')"
  fi
  if smoke_uids_ok "$uids"; then
    smoke_ok "every process in the container runs as 1000:1000"
  else
    smoke_fail "every process in the container runs as 1000:1000 (got '$(tr '\n' ' ' <<<"$uids")')"
  fi
  smoke_probe /livez
  smoke_probe /readyz
  smoke_host_check
  local missing
  if docker cp -q "${smoke_name}:/usr/share/licenses/yt-dlparr" "${smoke_tmp}/licences"; then
    missing="$(smoke_licences_missing "${smoke_tmp}/licences")"
  else
    missing="${SMOKE_LICENCE_FILES[*]}"
  fi
  if [[ -z "$missing" ]]; then
    smoke_ok "the image ships its ${#SMOKE_LICENCE_FILES[@]} licence files in /usr/share/licenses/yt-dlparr"
  else
    smoke_fail "the image ships its licence files in /usr/share/licenses/yt-dlparr (missing or empty: $(tr '\n' ' ' <<<"$missing"))"
  fi

  local tree tree_status=0
  tree="$(smoke_helper find /proc/1/root/opt/yt-dlp ! -user 0 -o -perm /022 2>&1)" || tree_status=$?
  if smoke_root_tree_ok "$tree_status" "$tree"; then
    smoke_ok "everything under /opt/yt-dlp is owned by root and not writable by group or others"
  else
    smoke_fail "everything under /opt/yt-dlp is owned by root and not writable by group or others (status ${tree_status}: $(head -n 5 <<<"$tree" | tr '\n' ' '))"
  fi

  local pinned ran
  pinned="$(smoke_pinned_ytdlp docker/Dockerfile)"
  ran="$(docker exec "$smoke_name" yt-dlp --version 2>&1 || true)"
  if [[ -n "$pinned" && "$ran" == "$pinned" ]]; then
    smoke_ok "yt-dlp --version is ${pinned} with a read-only root and a noexec /tmp"
  else
    smoke_fail "yt-dlp --version is ${pinned:-the pinned version} with a read-only root and a noexec /tmp (got '${ran}')"
  fi

  if ((SMOKE_FULL)); then
    local commons="https://commons.wikimedia.org/wiki/File:Big_Buck_Bunny_Trailer_400p.ogv"
    local youtube="https://www.youtube.com/watch?v=almHxrDJeuE"
    smoke_download "Wikimedia Commons webm" "$commons" '{"videoContainer": "webm"}' video \
      '"format_name": "matroska,webm"'
    smoke_download "YouTube mp4 with subtitles" "https://www.youtube.com/watch?v=eRsGyueVLvQ" \
      '{"videoContainer": "mp4", "videoQuality": "480", "subtitles": true, "subtitleLangs": "en"}' video \
      '"format_name": "mov,mp4' '"codec_name": "h264"' '"codec_name": "mov_text"'
    smoke_download "YouTube mp3 with thumbnail" "$youtube" '{"audioOnly": true}' audio \
      '"codec_name": "mp3"' '"codec_name": "(png|mjpeg)"' '"date": "[0-9]{4}-[0-9]{2}-[0-9]{2}"' '"album": "[^"]+"'
    smoke_download "YouTube m4a" "$youtube" '{"audioOnly": true, "audioFormat": "m4a"}' audio \
      '"codec_name": "aac"'
    smoke_download "YouTube opus" "$youtube" '{"audioOnly": true, "audioFormat": "opus"}' audio \
      '"codec_name": "opus"'
    smoke_download "YouTube mkv" "$youtube" '{"videoContainer": "mkv", "videoQuality": "480"}' video \
      '"format_name": "matroska,webm"' '"codec_type": "video"' '"codec_type": "audio"'
    smoke_download "YouTube SponsorBlock cut" "https://www.youtube.com/watch?v=aqz-KE-bpKQ" \
      '{"audioOnly": true, "audioFormat": "best", "sponsorblockMode": "cut", "sponsorblockCategories": ["outro"]}' audio \
      '"duration": "([0-9]{1,2}|[1-5][0-9]{2})\.'
  fi

  if ((smoke_failures > 0)); then
    echo "smoke: ${smoke_failures} failed after $((SECONDS - started))s" >&2
    exit 1
  fi
  echo "smoke: all passed in $((SECONDS - started))s"
}

if [[ "${BASH_SOURCE[0]}" == "$0" ]]; then
  smoke_main "$@"
fi
