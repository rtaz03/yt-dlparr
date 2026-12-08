#!/usr/bin/env bash
set -euo pipefail

sb_usage() {
  echo "usage: scripts/sbom.sh <image> <output.spdx.json>"
}

sb_version() {
  local value
  value="$(sed -n "s/^ARG $2=//p" "$1" | head -n 1)"
  if [[ -z "$value" ]]; then
    echo "sbom: $1 has no pinned $2" >&2
    return 1
  fi
  echo "$value"
}

sb_complete() {
  local doc="$1" dockerfile="$2" ytdlp deno ffmpeg
  ytdlp="$(sb_version "$dockerfile" YTDLP_VERSION)" || return 1
  deno="$(sb_version "$dockerfile" DENO_VERSION)" || return 1
  ffmpeg="$(sb_version "$dockerfile" FFMPEG_VERSION)" || return 1
  jq --arg ytdlp "$ytdlp" --arg deno "$deno" --arg ffmpeg "$ffmpeg" '
    def pkg($name; $version; $purl; $licence; $download):
      {
        SPDXID: ("SPDXRef-Package-" + $name),
        name: $name,
        versionInfo: $version,
        supplier: "NOASSERTION",
        downloadLocation: $download,
        filesAnalyzed: false,
        licenseConcluded: $licence,
        licenseDeclared: $licence,
        copyrightText: "NOASSERTION",
        externalRefs: [{referenceCategory: "PACKAGE-MANAGER", referenceType: "purl", referenceLocator: $purl}]
      };
    def key:
      (.name | ascii_downcase | gsub("_"; "-")) + " "
      + ((.versionInfo // "") | ltrimstr("v") | split(".") | map(if test("^[0-9]+$") then tonumber | tostring else . end) | join("."));
    . as $doc
    | ([.relationships[] | select(.spdxElementId == "SPDXRef-DOCUMENT" and .relationshipType == "DESCRIBES") | .relatedSpdxElement][0]) as $root
    | ([.packages[] | key]) as $have
    | [
        pkg("yt-dlp"; $ytdlp; "pkg:github/yt-dlp/yt-dlp@" + $ytdlp; "Unlicense";
          "https://github.com/yt-dlp/yt-dlp/releases/tag/" + $ytdlp),
        pkg("deno"; $deno; "pkg:github/denoland/deno@v" + $deno; "MIT";
          "https://github.com/denoland/deno/releases/tag/v" + $deno),
        pkg("ffmpeg"; $ffmpeg; "pkg:generic/ffmpeg@" + $ffmpeg; "LGPL-2.1-or-later";
          "https://ffmpeg.org/releases/ffmpeg-" + $ffmpeg + ".tar.xz")
      ]
    | map(select(key as $k | $have | index($k) | not)) as $missing
    | $doc
    | .packages += $missing
    | .relationships += [$missing[] | {spdxElementId: $root, relationshipType: "CONTAINS", relatedSpdxElement: .SPDXID}]
  ' "$doc"
}

sb_main() {
  if (($# == 1)) && [[ "$1" == -h || "$1" == --help ]]; then
    sb_usage
    exit 0
  fi
  if (($# != 2)) || [[ -z "$1" || -z "$2" ]]; then
    sb_usage >&2
    exit 2
  fi
  local image="$1" out="$2" root raw
  root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
  raw="$(mktemp "${TMPDIR:-/tmp}/sbom.XXXXXX")"
  SB_RAW="$raw"
  trap 'rm -f "$SB_RAW"' EXIT
  go -C "$root/tools/syft" tool syft scan --quiet "docker:${image}" --output "spdx-json=${raw}"
  sb_complete "$raw" "$root/docker/Dockerfile" >"$out"
  echo "sbom: wrote $out"
}

if [[ "${BASH_SOURCE[0]}" == "$0" ]]; then
  sb_main "$@"
fi
