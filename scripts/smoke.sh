#!/usr/bin/env bash
# Smoke-tests a built image with the hardened flags compose uses: read-only
# root, an exec /tmp, no capabilities, no new privileges, a 15 s stop timeout.
# A read-only root needs /data mounted (the image declares no VOLUME), so the
# run mounts a temporary data folder beside the temporary save folders.
# Default: the container turns healthy and /livez and /readyz answer 200.
# --full also downloads a Wikimedia Commons video (CC BY) and a YouTube video
# (CC BY, needs Deno) through the API and checks the saved files' owner and
# mode and the file endpoint. It needs the network and fails if YouTube
# bot-checks the host.
# Needs docker, curl and jq. Prints one line per check; exits 1 on a failed
# check, 2 on bad arguments.
# Usage: scripts/smoke.sh [--full] [image]   (image defaults to yt-dlparr:local)
set -euo pipefail

SMOKE_REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SMOKE_HEALTH_TIMEOUT="${SMOKE_HEALTH_TIMEOUT:-120}"
SMOKE_JOB_TIMEOUT="${SMOKE_JOB_TIMEOUT:-600}"

smoke_usage() {
  echo "usage: scripts/smoke.sh [--full] [image]   (image defaults to yt-dlparr:local)"
}

# smoke_parse_args <args...>: sets SMOKE_FULL (0 or 1), SMOKE_IMAGE and
# SMOKE_HELP; returns 2 on a bad argument.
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

# smoke_owner_mode_ok <"uid:gid mode">: succeeds for what the Container
# contract promises a saved file.
smoke_owner_mode_ok() {
  [[ "$1" == "1000:1000 644" ]]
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
    # The container's files belong to uid 1000; on Linux only root may remove them.
    docker run --rm --user 0:0 --entrypoint rm --volume "$smoke_tmp:/smoke" "$SMOKE_IMAGE" \
      -rf /smoke/data /smoke/video /smoke/audio >/dev/null 2>&1 || true
    rm -rf "$smoke_tmp"
  fi
}

smoke_wait_healthy() {
  local deadline=$((SECONDS + SMOKE_HEALTH_TIMEOUT)) status
  while ((SECONDS < deadline)); do
    status="$(docker inspect --format '{{.State.Status}} {{if .State.Health}}{{.State.Health.Status}}{{end}}' "$smoke_name")"
    case "$status" in
      "running healthy") return 0 ;;
      running*) sleep 1 ;;
      *) echo "container is ${status}" >&2; return 1 ;;
    esac
  done
  echo "not healthy after ${SMOKE_HEALTH_TIMEOUT}s" >&2
  return 1
}

smoke_probe() {
  local path="$1" code
  code="$(curl -sS -o /dev/null -w '%{http_code}' "${smoke_base}${path}" || true)"
  if [[ "$code" == 200 ]]; then smoke_ok "GET ${path} is 200"; else smoke_fail "GET ${path} is 200 (got ${code})"; fi
}

# smoke_download <label> <url> <options JSON> <save folder name>
smoke_download() {
  local label="$1" url="$2" options="$3" folder="$4"
  local started=$SECONDS body job id state deadline saved file_id size host_file owner_mode code
  body="$(jq -n --arg url "$url" --argjson options "$options" '{url: $url, options: $options}')"
  job="$(curl -sS -X POST -H 'Content-Type: application/json' --data "$body" "${smoke_base}/api/jobs" || true)"
  id="$(jq -r '.id // empty' <<<"$job" 2>/dev/null || true)"
  if [[ -z "$id" ]]; then
    smoke_fail "${label}: POST /api/jobs creates a job (got ${job})"
    return
  fi

  deadline=$((SECONDS + SMOKE_JOB_TIMEOUT))
  state=queued
  while ((SECONDS < deadline)); do
    job="$(curl -sS "${smoke_base}/api/jobs/${id}" || true)"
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

  owner_mode="$(docker exec "$smoke_name" stat -c '%u:%g %a' "/media/${folder}/${saved}" || true)"
  if smoke_owner_mode_ok "$owner_mode"; then
    smoke_ok "${label}: the saved file is owned by 1000:1000 with mode 0644"
  else
    smoke_fail "${label}: the saved file is owned by 1000:1000 with mode 0644 (got '${owner_mode}')"
  fi

  code="$(curl -sS -o "${smoke_tmp}/served" -w '%{http_code}' "${smoke_base}/api/jobs/${id}/files/${file_id}" || true)"
  if [[ "$code" == 200 ]] && cmp -s "${smoke_tmp}/served" "$host_file"; then
    smoke_ok "${label}: GET /api/jobs/{id}/files/{fileId} serves the saved file"
  else
    smoke_fail "${label}: GET /api/jobs/{id}/files/{fileId} serves the saved file (status ${code})"
  fi
  rm -f "${smoke_tmp}/served"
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

  local started=$SECONDS
  smoke_tmp="$(mktemp -d "${TMPDIR:-/tmp}/yt-dlparr-smoke.XXXXXX")"
  smoke_name="yt-dlparr-smoke-$$"
  trap smoke_cleanup EXIT
  mkdir "$smoke_tmp/data" "$smoke_tmp/video" "$smoke_tmp/audio"
  # The container runs as 1000:1000, which may not own these on a Linux host.
  chmod 0777 "$smoke_tmp/data" "$smoke_tmp/video" "$smoke_tmp/audio"

  echo "smoke: ${SMOKE_IMAGE}$( ((SMOKE_FULL)) && echo ' (full)')"
  docker run --detach --name "$smoke_name" \
    --read-only \
    --tmpfs /tmp:exec,mode=1777 \
    --cap-drop ALL \
    --stop-timeout 15 \
    --security-opt no-new-privileges \
    --publish 127.0.0.1::8080 \
    --volume "$smoke_tmp/data:/data" \
    --volume "$smoke_tmp/video:/media/video" \
    --volume "$smoke_tmp/audio:/media/audio" \
    --env YTDLPARR_VIDEO_DIR=/media/video \
    --env YTDLPARR_AUDIO_DIR=/media/audio \
    "$SMOKE_IMAGE" >/dev/null

  if smoke_wait_healthy; then
    smoke_ok "the healthcheck reports healthy"
  else
    smoke_fail "the healthcheck reports healthy"
    exit 1
  fi
  local port
  port="$(docker port "$smoke_name" 8080/tcp | head -n 1)"
  smoke_base="http://127.0.0.1:${port##*:}"

  local user
  user="$(docker exec "$smoke_name" sh -c 'echo "$(id -u):$(id -g)"' || true)"
  if [[ "$user" == 1000:1000 ]]; then smoke_ok "the server runs as 1000:1000"; else smoke_fail "the server runs as 1000:1000 (got '${user}')"; fi
  smoke_probe /livez
  smoke_probe /readyz

  if ((SMOKE_FULL)); then
    smoke_download "Wikimedia Commons" \
      "https://commons.wikimedia.org/wiki/File:Big_Buck_Bunny_Trailer_400p.ogv" \
      '{"videoContainer": "webm"}' video
    smoke_download "YouTube" \
      "https://www.youtube.com/watch?v=almHxrDJeuE" \
      '{"audioOnly": true}' audio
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
