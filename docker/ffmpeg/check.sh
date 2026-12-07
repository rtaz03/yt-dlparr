#!/usr/bin/env bash
# Checks the ffmpeg on PATH inside the image build. Its components (encoders,
# decoders, muxers, demuxers, bitstream filters, protocols and filters) must
# match <capabilities.txt> exactly: a missing one breaks a yt-dlp step, and an
# extra one is code we ship without a reason.
# With a fixtures folder (made by scripts/ffmpeg-fixtures.sh), it then runs
# the ffmpeg and ffprobe commands yt-dlp runs for our options, shaped as
# yt-dlp 2026.12.06 builds them, on those fixtures in a temporary folder.
# --list prints the components in the capabilities.txt format, to refresh the
# list after a deliberate change to the configure line.
# --hardening checks with readelf that each binary is a position-independent
# executable bound at load time (BIND_NOW) with a non-executable stack.
# Exits 1 on a failed check, 2 on bad arguments.
# Usage: docker/ffmpeg/check.sh <capabilities.txt> [<fixtures folder>] | --list
#        | --hardening <binary...>
set -euo pipefail

ffc_usage() {
  echo "usage: docker/ffmpeg/check.sh <capabilities.txt> [<fixtures folder>] | --list | --hardening <binary...>"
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
  local want got extra missing line
  want="$(LC_ALL=C sort "$1")"
  got="$(ffc_list)"
  extra="$(LC_ALL=C comm -13 <(printf '%s\n' "$want") <(printf '%s\n' "$got"))"
  missing="$(LC_ALL=C comm -23 <(printf '%s\n' "$want") <(printf '%s\n' "$got"))"
  if [[ -z "$extra" && -z "$missing" ]]; then
    echo "ok: ffmpeg has exactly the $(wc -l <<<"$want" | tr -d ' ') components in $1"
    return 0
  fi
  echo "FAIL: ffmpeg's components differ from $1 (+ ffmpeg has it, - ffmpeg lacks it):" >&2
  [[ -z "$extra" ]] || while IFS= read -r line; do echo "+$line"; done <<<"$extra" >&2
  [[ -z "$missing" ]] || while IFS= read -r line; do echo "-$line"; done <<<"$missing" >&2
  return 1
}

# ffc_hardening <binary...>: checks each binary's ELF headers with readelf and
# prints each failure on stderr.
ffc_hardening() {
  local bin bad status=0
  for bin in "$@"; do
    bad=0
    if ! grep -Eq '^ *Type: +DYN ' <<<"$(readelf -hW "$bin")"; then
      echo "FAIL: $bin is not a position-independent executable" >&2
      bad=1
    fi
    if ! grep -Eq '\(FLAGS\) +.*BIND_NOW|\(FLAGS_1\) +Flags:.* NOW( |$)' <<<"$(readelf -dW "$bin")"; then
      echo "FAIL: $bin is not linked with BIND_NOW" >&2
      bad=1
    fi
    if [[ "$(readelf -lW "$bin" | awk '$1 == "GNU_STACK" { print $7 }')" != RW ]]; then
      echo "FAIL: $bin may have an executable stack (no GNU_STACK header with flags RW)" >&2
      bad=1
    fi
    if ((bad)); then
      status=1
    else
      echo "ok: $bin is PIE, BIND_NOW, with a non-executable stack"
    fi
  done
  return "$status"
}

ffc_failures=0

# ffc_t <name> <command...>: runs one command test and reports it.
ffc_t() {
  local name="$1" out
  shift
  if out="$("$@" 2>&1)"; then
    echo "ok: $name"
  else
    echo "FAIL: $name: $(tail -n 3 <<<"$out" | tr '\n' ' ')" >&2
    ffc_failures=$((ffc_failures + 1))
  fi
}

# ffc_ff <args...>: ffmpeg with the options yt-dlp always passes.
ffc_ff() {
  ffmpeg -y -loglevel repeat+info "$@"
}

# ffc_probe_has <file> <pattern>: succeeds if ffprobe's streams, format and
# chapters, as JSON, match <pattern>.
ffc_probe_has() {
  local json
  json="$(ffprobe -hide_banner -loglevel error -show_format -show_streams -show_chapters -print_format json "file:$1")"
  grep -Eq "$2" <<<"$json"
}

# ffc_commands <fixtures folder>: the yt-dlp post-processor and downloader
# commands for our options, in a temporary folder.
ffc_commands() {
  local w f="$1" copy=(-map 0 -dn -ignore_unknown -c copy) fast=(-movflags +faststart)
  w="$(mktemp -d)"
  FFC_WORK="$w"
  trap 'cd / && rm -rf "$FFC_WORK"' EXIT
  cp -R "$f"/. "$w"/
  mkdir "$w/out"
  cd "$w"

  # FFmpegExtractAudioPP: audioFormat mp3, m4a, opus, flac, wav and best.
  ffc_t "extract mp3 from opus" ffc_ff -i file:audio-opus.webm -vn -acodec libmp3lame -q:a 5.0 "${fast[@]}" file:out/x.mp3
  ffc_t "extract m4a from opus" ffc_ff -i file:audio-opus.webm -vn -acodec aac -q:a 2.05 -bsf:a aac_adtstoasc "${fast[@]}" file:out/x.m4a
  ffc_t "extract opus from aac" ffc_ff -i file:audio-aac.m4a -vn -acodec libopus "${fast[@]}" file:out/x.opus
  ffc_t "extract flac" ffc_ff -i file:audio-opus.webm -vn -acodec flac "${fast[@]}" file:out/x.flac
  ffc_t "extract wav" ffc_ff -i file:audio-opus.webm -vn -f wav "${fast[@]}" file:out/x.wav
  ffc_t "extract mp3 from ac3" ffc_ff -i file:audio-ac3.mp4 -vn -acodec libmp3lame "${fast[@]}" file:out/ac3.mp3
  ffc_t "extract mp3 from h264 and aac in ts" ffc_ff -i file:hls-native.mp4 -vn -acodec libmp3lame "${fast[@]}" file:out/ts.mp3
  ffc_t "extract best opus by copy" ffc_ff -i file:audio-opus.webm -vn -acodec copy "${fast[@]}" file:out/best.opus
  ffc_t "extract best aac by copy" ffc_ff -i file:audio-aac.m4a -vn -acodec copy -bsf:a aac_adtstoasc "${fast[@]}" file:out/best.m4a
  ffc_t "extract best vorbis by copy" ffc_ff -i file:audio-vorbis.webm -vn -acodec copy "${fast[@]}" file:out/best.ogg

  # FFmpegMergerPP and FFmpegVideoRemuxerPP: videoContainer mp4, mkv and webm.
  ffc_t "merge h264 and aac to mp4" ffc_ff -i file:video-h264.mp4 -i file:audio-aac.m4a -c copy -map 0:v:0 -map 1:a:0 "${fast[@]}" file:out/m.mp4
  ffc_t "merge h264 and aac to mkv" ffc_ff -i file:video-h264.mp4 -i file:audio-aac.m4a -c copy -map 0:v:0 -map 1:a:0 "${fast[@]}" file:out/m.mkv
  ffc_t "merge vp9 and opus to webm" ffc_ff -i file:video-vp9.webm -i file:audio-opus.webm -c copy -map 0:v:0 -map 1:a:0 "${fast[@]}" file:out/m.webm
  ffc_t "merge vp9 and opus to mp4" ffc_ff -i file:video-vp9.webm -i file:audio-opus.webm -c copy -map 0:v:0 -map 1:a:0 "${fast[@]}" file:out/vp9.mp4
  ffc_t "merge av1 and opus to mkv" ffc_ff -i file:video-av1.mp4 -i file:audio-opus.webm -c copy -map 0:v:0 -map 1:a:0 "${fast[@]}" file:out/av1.mkv
  ffc_t "merge av1 and opus to webm" ffc_ff -i file:video-av1.mp4 -i file:audio-opus.webm -c copy -map 0:v:0 -map 1:a:0 "${fast[@]}" file:out/av1.webm
  ffc_t "merge av1 and opus to mp4" ffc_ff -i file:video-av1.mp4 -i file:audio-opus.webm -c copy -map 0:v:0 -map 1:a:0 "${fast[@]}" file:out/av1.mp4
  ffc_t "remux av1 mkv to mp4" ffc_ff -i file:out/av1.mkv "${copy[@]}" "${fast[@]}" file:out/av1-remux.mp4
  ffc_t "the remuxed mp4 holds av1" ffc_probe_has out/av1-remux.mp4 '"codec_name": "av1"'
  ffc_t "the remuxed mp4 holds opus" ffc_probe_has out/av1-remux.mp4 '"codec_name": "opus"'
  ffc_t "remux mkv to mp4" ffc_ff -i file:out/m.mkv "${copy[@]}" "${fast[@]}" file:out/remux.mp4
  ffc_t "remux webm to mkv" ffc_ff -i file:out/m.webm "${copy[@]}" "${fast[@]}" file:out/remux.mkv
  ffc_t "remux hevc in ts to mp4" ffc_ff -i file:video-hevc.ts "${copy[@]}" -f mp4 "${fast[@]}" file:out/hevc.mp4

  # Fixups: native HLS to mp4, DASH m4a, timestamps and aspect ratio.
  ffc_t "fixup HLS ts to mp4 with aac_adtstoasc" ffc_ff -i file:hls-native.mp4 "${copy[@]}" -f mp4 -bsf:a aac_adtstoasc "${fast[@]}" file:out/fixup.mp4
  ffc_t "fixup DASH m4a" ffc_ff -i file:audio-aac.m4a "${copy[@]}" -f mp4 "${fast[@]}" file:out/fixup.m4a
  ffc_t "fixup timestamps with setts" ffc_ff -i file:out/m.mp4 -c copy -bsf setts=ts=TS-STARTPTS -map 0 -dn -ignore_unknown -ss 0.001 "${fast[@]}" file:out/setts.mp4
  ffc_t "fixup aspect ratio" ffc_ff -i file:out/m.mp4 "${copy[@]}" -aspect 1.777778 "${fast[@]}" file:out/aspect.mp4

  # FFmpegEmbedSubtitlePP: subtitles in mp4 (mov_text), mkv, webm and m4a.
  ffc_t "embed vtt in mp4 as mov_text" ffc_ff -i file:out/m.mp4 -i file:subtitles.en.vtt -map 0 -dn -ignore_unknown -c copy -c:s mov_text -map -0:s -map 1:0 -metadata:s:s:0 language=eng "${fast[@]}" file:out/subs.mp4
  ffc_t "embed srt in mp4 as mov_text" ffc_ff -i file:out/m.mp4 -i file:subtitles.en.srt -map 0 -dn -ignore_unknown -c copy -c:s mov_text -map -0:s -map 1:0 "${fast[@]}" file:out/srt.mp4
  ffc_t "embed vtt in mkv" ffc_ff -i file:out/m.mkv -i file:subtitles.en.vtt -map 0 -dn -ignore_unknown -c copy -map -0:s -map 1:0 -metadata:s:s:0 language=eng "${fast[@]}" file:out/subs.mkv
  ffc_t "embed vtt in webm" ffc_ff -i file:out/m.webm -i file:subtitles.en.vtt -map 0 -dn -ignore_unknown -c copy -map -0:s -map 1:0 "${fast[@]}" file:out/subs.webm
  ffc_t "embed vtt in m4a as mov_text" ffc_ff -i file:out/best.m4a -i file:subtitles.en.vtt -map 0 -dn -ignore_unknown -c copy -c:s mov_text -map -0:s -map 1:0 "${fast[@]}" file:out/subs.m4a
  ffc_t "embed ass in mp4 as mov_text" ffc_ff -i file:out/m.mp4 -i file:subtitles.en.ass -map 0 -dn -ignore_unknown -c copy -c:s mov_text -map -0:s -map 1:0 "${fast[@]}" file:out/ass.mp4
  ffc_t "the mp4 holds a mov_text track" ffc_probe_has out/subs.mp4 '"codec_name": "mov_text"'
  ffc_t "the mp4 from ass holds a mov_text track" ffc_probe_has out/ass.mp4 '"codec_name": "mov_text"'

  # FFmpegMetadataPP: metadata and ffmetadata chapters.
  local ext
  for ext in mp4 mkv webm; do
    ffc_t "metadata and chapters in $ext" ffc_ff -i "file:out/subs.$ext" -i file:chapters.txt -map 0 -dn -ignore_unknown -c copy -map_metadata 1 -metadata title=T -metadata artist=A "${fast[@]}" "file:out/meta.$ext"
  done
  for ext in mp3 opus flac m4a; do
    ffc_t "metadata and chapters in $ext" ffc_ff -i "file:out/x.$ext" -i file:chapters.txt -map 0 -dn -ignore_unknown -c copy -map_metadata 1 -metadata title=T "${fast[@]}" "file:out/meta.$ext"
  done
  ffc_t "the mp4 holds both chapters" ffc_probe_has out/meta.mp4 '"title": "Two"'

  # FFmpegThumbnailsConvertorPP and EmbedThumbnailPP.
  ffc_t "convert a webp thumbnail to png" ffc_ff -f image2 -pattern_type none -i file:thumbnail.webp -update 1 "${fast[@]}" file:out/thumbnail.png
  ffc_t "embed a png thumbnail in mp3" ffc_ff -i file:out/x.mp3 -i file:out/thumbnail.png -c copy -map 0:0 -map 1:0 -write_id3v1 1 -id3v2_version 3 -metadata:s:v "title=Album cover" -metadata:s:v "comment=Cover (front)" "${fast[@]}" file:out/cover.mp3
  ffc_t "embed a jpg thumbnail in mp3" ffc_ff -i file:out/x.mp3 -i file:thumbnail.jpg -c copy -map 0:0 -map 1:0 -id3v2_version 3 "${fast[@]}" file:out/cover-jpg.mp3
  ffc_t "attach a webp thumbnail to mkv" ffc_ff -i file:out/meta.mkv -map 0 -dn -ignore_unknown -c copy -attach file:thumbnail.webp -metadata:s:3 mimetype=image/webp -metadata:s:3 filename=cover.webp "${fast[@]}" file:out/cover.mkv
  ffc_t "embed a png thumbnail in mp4" ffc_ff -i file:out/meta.mp4 -i file:out/thumbnail.png -map 0 -dn -ignore_unknown -c copy -map 1 -disposition:3 attached_pic "${fast[@]}" file:out/cover.mp4
  ffc_t "the mp3 holds the cover" ffc_probe_has out/cover.mp3 '"codec_name": "png"'

  # ModifyChaptersPP: SponsorBlock cut through the concat demuxer, keeping 0-2 s
  # and 4-6 s of each 6 s file.
  local cut=(-hide_banner -nostdin -f concat -safe 0)
  local src
  for src in meta.mp4 meta.mkv meta.webm x.mp3 x.m4a x.opus; do
    ext="${src##*.}"
    printf "ffconcat version 1.0\nfile 'file:%s/out/%s'\noutpoint 2.0\nfile 'file:%s/out/%s'\ninpoint 4.0\n" "$w" "$src" "$w" "$src" >"out/cut-$ext.concat"
    if [[ "$ext" == mp4 ]]; then
      ffc_t "cut a SponsorBlock segment from $ext" ffc_ff "${cut[@]}" -i "file:out/cut-$ext.concat" -map 0 -dn -ignore_unknown -c copy -c:s mov_text "${fast[@]}" "file:out/cut.$ext"
    else
      ffc_t "cut a SponsorBlock segment from $ext" ffc_ff "${cut[@]}" -i "file:out/cut-$ext.concat" -map 0 -dn -ignore_unknown -c copy "${fast[@]}" "file:out/cut.$ext"
    fi
    ffc_t "the cut $ext is about 4 s long" ffc_probe_has "out/cut.$ext" '"duration": "(3\.[5-9]|4\.[0-4])'
  done

  # FFmpegFD: an HLS playlist read by the hls demuxer, to mp4 and to ts.
  ffc_t "download HLS to mp4" ffc_ff -hide_banner -i file:playlist.m3u8 -c copy -f mp4 -bsf:a aac_adtstoasc "${fast[@]}" file:out/hls.mp4.part
  ffc_t "download HLS to mpegts" ffc_ff -hide_banner -i file:playlist.m3u8 -c copy -f mpegts file:out/hls.ts.part

  # ffprobe, and what yt-dlp reads from ffmpeg itself.
  ffc_t "ffprobe reports the opus codec" ffc_probe_has audio-opus.webm '"codec_name": "opus"'
  ffc_t "ffprobe reads a webp thumbnail's size" ffc_probe_has thumbnail.webp '"width": 320'
  ffc_t "ffmpeg -bsfs lists setts" sh -c 'ffmpeg -hide_banner -bsfs | grep -qx setts'

  if ((ffc_failures > 0)); then
    echo "FAIL: ${ffc_failures} ffmpeg command tests failed" >&2
    return 1
  fi
  echo "ok: every ffmpeg command test passed"
}

ffc_main() {
  case "${1:-}" in
    --list) ffc_list ;;
    --hardening)
      shift
      if (($# == 0)); then
        ffc_usage >&2
        exit 2
      fi
      ffc_hardening "$@"
      ;;
    -h | --help) ffc_usage ;;
    "" | -*)
      ffc_usage >&2
      exit 2
      ;;
    *)
      if (($# > 2)) || [[ ! -f "$1" ]] || { (($# == 2)) && [[ ! -d "$2" ]]; }; then
        ffc_usage >&2
        exit 2
      fi
      local status=0
      ffc_capabilities "$1" || status=1
      if (($# == 2)); then
        ffc_commands "$(cd "$2" && pwd)" || status=1
      fi
      exit "$status"
      ;;
  esac
}

ffc_main "$@"
