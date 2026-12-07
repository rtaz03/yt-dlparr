#!/usr/bin/env bash
# Checks the ffmpeg on PATH inside the image build. Its components (encoders,
# decoders, muxers, demuxers, bitstream filters, protocols and filters) must
# match <capabilities.txt> exactly: a missing one breaks a yt-dlp step, and an
# extra one is code we ship without a reason.
# --list prints the components in the capabilities.txt format, to refresh the
# list after a deliberate change to the configure line.
# Exits 1 on a failed check, 2 on bad arguments.
# Usage: docker/ffmpeg/check.sh <capabilities.txt> | --list
set -euo pipefail

ffc_usage() {
  echo "usage: docker/ffmpeg/check.sh <capabilities.txt> | --list"
}

# ffc_list: prints "<kind> <name>" for each component ffmpeg reports, sorted.
ffc_list() {
  local kind
  {
    for kind in encoders decoders muxers demuxers; do
      ffmpeg -hide_banner "-${kind}" |
        awk -v k="${kind%s}" 'body && NF >= 2 { print k, $2 } /^ *-+ *$/ { body = 1 }'
    done
    ffmpeg -hide_banner -filters | awk '$3 ~ /->/ { print "filter", $2 }'
    ffmpeg -hide_banner -bsfs | awk 'body && NF { print "bsf", $1 } /^Bitstream filters:/ { body = 1 }'
    ffmpeg -hide_banner -protocols |
      awk '/^Input:/ { s = "protocol-input"; next } /^Output:/ { s = "protocol-output"; next } s && NF { print s, $1 }'
  } | LC_ALL=C sort
}

# ffc_capabilities <capabilities.txt>: diffs ffc_list against the file and
# prints each difference on stderr, + for a component ffmpeg has beyond the
# list and - for one it lacks.
ffc_capabilities() {
  local want got extra missing
  want="$(LC_ALL=C sort "$1")"
  got="$(ffc_list)"
  extra="$(LC_ALL=C comm -13 <(printf '%s\n' "$want") <(printf '%s\n' "$got"))"
  missing="$(LC_ALL=C comm -23 <(printf '%s\n' "$want") <(printf '%s\n' "$got"))"
  if [[ -z "$extra" && -z "$missing" ]]; then
    echo "ok: ffmpeg has exactly the $(wc -l <<<"$want" | tr -d ' ') components in $1"
    return 0
  fi
  echo "FAIL: ffmpeg's components differ from $1 (+ ffmpeg has it, - ffmpeg lacks it):" >&2
  [[ -z "$extra" ]] || sed 's/^/+/' <<<"$extra" >&2
  [[ -z "$missing" ]] || sed 's/^/-/' <<<"$missing" >&2
  return 1
}

ffc_main() {
  case "${1:-}" in
    --list) ffc_list ;;
    -h | --help) ffc_usage ;;
    "" | -*)
      ffc_usage >&2
      exit 2
      ;;
    *)
      if (($# != 1)) || [[ ! -f "$1" ]]; then
        ffc_usage >&2
        exit 2
      fi
      ffc_capabilities "$1"
      ;;
  esac
}

ffc_main "$@"
