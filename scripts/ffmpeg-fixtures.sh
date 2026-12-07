#!/usr/bin/env bash
# Regenerates docker/ffmpeg/fixtures/, the media docker/ffmpeg/check.sh runs
# yt-dlp-shaped ffmpeg commands on. Everything is made from FFmpeg's own lavfi
# test sources (testsrc and sine) and text written here, so the fixtures carry
# no third-party content. Debian's full ffmpeg makes them, in a container,
# because the image's own build has no video encoders. Each file must stay
# under 200 KB. The bytes are not guaranteed to be reproducible: another host
# architecture or Debian ffmpeg version can rewrite every file, so commit only
# the files a change needs.
# Needs docker and the network. Exits 1 on failure, 2 on bad arguments.
# Usage: scripts/ffmpeg-fixtures.sh
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

if (($# > 0)); then
  echo "usage: scripts/ffmpeg-fixtures.sh" >&2
  exit 2
fi

out=docker/ffmpeg/fixtures
max_bytes=204800

# shellcheck disable=SC2016
body='
set -euo pipefail
apt-get update -qq >&2
DEBIAN_FRONTEND=noninteractive apt-get install -y -qq --no-install-recommends ffmpeg >/dev/null
cd /out
f() { ffmpeg -hide_banner -loglevel error -y "$@"; }
bitexact=(-map_metadata -1 -fflags +bitexact -flags:v +bitexact -flags:a +bitexact)
video=(-f lavfi -i testsrc=size=320x180:rate=25:duration=6)
audio48=(-f lavfi -i sine=frequency=440:sample_rate=48000:duration=6)
audio44=(-f lavfi -i sine=frequency=440:sample_rate=44100:duration=6)
dash=(-movflags +frag_keyframe+empty_moov+default_base_moof)
h264=(-c:v libx264 -preset ultrafast -crf 40 -g 25 -pix_fmt yuv420p)

# Separate video and audio, as YouTube serves them for a merge.
f "${video[@]}" -c:v libvpx-vp9 -b:v 60k -deadline realtime -cpu-used 8 -an "${bitexact[@]}" video-vp9.webm
f "${audio48[@]}" -c:a libopus -b:a 24k "${bitexact[@]}" audio-opus.webm
f "${audio48[@]}" -c:a libvorbis -q:a 0 "${bitexact[@]}" audio-vorbis.webm
f "${video[@]}" "${h264[@]}" -an "${dash[@]}" "${bitexact[@]}" video-h264.mp4
f "${video[@]}" -c:v libaom-av1 -usage realtime -cpu-used 8 -crf 50 -b:v 0 -g 25 -an "${dash[@]}" "${bitexact[@]}" video-av1.mp4
f "${audio44[@]}" -c:a aac -b:a 32k "${dash[@]}" "${bitexact[@]}" audio-aac.m4a
f "${audio48[@]}" -c:a ac3 -b:a 64k "${bitexact[@]}" audio-ac3.mp4

# HLS: the TS stream yt-dlp saves from native HLS (fixed up to mp4), a
# playlist with its segments, and HEVC in TS.
f "${video[@]}" "${audio44[@]}" "${h264[@]}" -c:a aac -b:a 32k -f mpegts "${bitexact[@]}" hls-native.mp4
f "${video[@]}" "${audio44[@]}" "${h264[@]}" -c:a aac -b:a 32k "${bitexact[@]}" \
  -f hls -hls_time 3 -hls_playlist_type vod -hls_segment_filename "playlist-%d.ts" playlist.m3u8
f -f lavfi -i testsrc=size=320x180:rate=25:duration=2 -c:v libx265 -preset ultrafast -crf 40 \
  -x265-params log-level=error -an -f mpegts "${bitexact[@]}" video-hevc.ts

# Thumbnails as YouTube serves them (WebP) and as other sites do (JPEG).
f -f lavfi -i testsrc=size=320x180:rate=1:duration=1 -frames:v 1 -c:v libwebp "${bitexact[@]}" thumbnail.webp
f -f lavfi -i testsrc=size=320x180:rate=1:duration=1 -frames:v 1 "${bitexact[@]}" thumbnail.jpg

printf "WEBVTT\n\n00:00:01.000 --> 00:00:02.000\nOne\n\n00:00:04.000 --> 00:00:05.000\nTwo\n" >subtitles.en.vtt
printf "1\n00:00:01,000 --> 00:00:02,000\nOne\n" >subtitles.en.srt
printf "[Script Info]\nScriptType: v4.00+\nPlayResX: 320\nPlayResY: 180\n\n[V4+ Styles]\nFormat: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, OutlineColour, BackColour, Bold, Italic, Underline, StrikeOut, ScaleX, ScaleY, Spacing, Angle, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, Encoding\nStyle: Default,Arial,16,&H00FFFFFF,&H000000FF,&H00000000,&H00000000,0,0,0,0,100,100,0,0,1,1,0,2,10,10,10,1\n\n[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\nDialogue: 0,0:00:01.00,0:00:02.00,Default,,0,0,0,,One\nDialogue: 0,0:00:04.00,0:00:05.00,Default,,0,0,0,,Two\n" >subtitles.en.ass
printf ";FFMETADATA1\ntitle=Fixture\n[CHAPTER]\nTIMEBASE=1/1000\nSTART=0\nEND=3000\ntitle=One\n[CHAPTER]\nTIMEBASE=1/1000\nSTART=3000\nEND=6000\ntitle=Two\n" >chapters.txt
chown -R "$OWNER" /out
'

rm -rf "$out"
mkdir -p "$out"
docker run --rm --pull missing --network bridge \
  --env OWNER="$(id -u):$(id -g)" \
  --volume "$PWD/$out:/out" \
  debian:trixie-slim@sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0 \
  timeout 600 bash -c "$body"

status=0
for file in "$out"/*; do
  size="$(wc -c <"$file" | tr -d ' ')"
  if ((size >= max_bytes)); then
    echo "ffmpeg-fixtures: $file is $size bytes, over $max_bytes" >&2
    status=1
  fi
done
echo "ffmpeg-fixtures: wrote $(find "$out" -type f | wc -l | tr -d ' ') files, $(du -sk "$out" | cut -f1) KB, to $out" >&2
exit "$status"
