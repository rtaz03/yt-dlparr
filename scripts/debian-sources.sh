#!/usr/bin/env bash
# Collects the corresponding source of the image's GPL-family Debian packages,
# for the release (GPLv2 section 3(a): source accompanies the binaries).
# For each image (one per platform, since the package set can differ), it
# copies out the dpkg status.d records and /usr/share/doc with docker create
# and docker cp (the distroless image has no shell or dpkg), reads the
# packages with docker/debian-packages.sh, and keeps the source packages whose
# copyright names a GPL, LGPL or AGPL licence, or that have no copyright file
# (kept to be safe). The copied docs come from the image, so an absolute
# symlink in them, or a copyright file that resolves outside the copy, fails
# the run rather than reading a file on this host. Then, in a throwaway root container on the trixie-slim
# digest docker/Dockerfile pins (stage runtime-debs) with
# deb-src enabled, it runs apt-get source --download-only for each at its
# exact version, falling back to snapshot.debian.org once Debian has
# superseded that version, and writes the .dsc files and tarballs to
# <output>, a .tar.gz.
# FFmpeg is not a Debian package here: the image builds it from the pinned
# release tarball, which the release attaches with its signature.
# Each image is named with its platform, as <image>@<platform>: a local tag
# from a multi-platform build can point at the whole index, and without
# --platform docker would copy the host's variant instead.
# Needs docker; the images must already be local (--pull never). Network is
# needed for the downloads. Exits 1 on failure, 2 on bad arguments.
# Usage: scripts/debian-sources.sh <output.tar.gz> <image>@<platform>...
set -euo pipefail

DS_REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

ds_usage() {
  echo "usage: scripts/debian-sources.sh <output.tar.gz> <image>@<platform>..."
}

# ds_parse_args <args...>: sets DS_OUTPUT, DS_IMAGES, DS_PLATFORMS (one per
# image) and DS_HELP; returns 2 on a bad argument. The platform is split off
# at the last @, so an image pinned by digest keeps its own.
ds_parse_args() {
  DS_OUTPUT=
  DS_IMAGES=()
  DS_PLATFORMS=()
  DS_HELP=0
  local arg platform
  for arg in "$@"; do
    case "$arg" in
      -h | --help) DS_HELP=1 ;;
      -*)
        echo "debian-sources: unknown argument '$arg'" >&2
        ds_usage >&2
        return 2
        ;;
      *)
        if [[ -z "$DS_OUTPUT" ]]; then
          DS_OUTPUT="$arg"
          continue
        fi
        platform="${arg##*@}"
        if [[ "$arg" != *@* || -z "${arg%@*}" ]] ||
          ! [[ "$platform" =~ ^[a-z0-9]+/[a-z0-9_]+(/v[0-9]+)?$ ]]; then
          echo "debian-sources: '$arg' is not <image>@<platform>, such as yt-dlparr:local@linux/amd64" >&2
          ds_usage >&2
          return 2
        fi
        DS_IMAGES+=("${arg%@*}")
        DS_PLATFORMS+=("$platform")
        ;;
    esac
  done
  ((DS_HELP)) && return 0
  if [[ "$DS_OUTPUT" != *.tar.gz ]] || ((${#DS_IMAGES[@]} == 0)); then
    echo "debian-sources: expected an output ending .tar.gz and at least one image" >&2
    ds_usage >&2
    return 2
  fi
}

# ds_names_gpl <copyright file>: succeeds if it names a GPL-family licence.
ds_names_gpl() {
  grep -qE '(^|[^[:alnum:]])(L|A)?GPL|GNU (Lesser |Library |Affero )?General Public License' "$1"
}

# Sources whose copyright file names a GPL licence only for files that are not
# in the shipped binaries, reviewed against the image's Debian trixie packages
# on 2026-12-06 (llvm-toolchain-19, flite and krb5 left the image with
# Debian's ffmpeg, so their exclusions went too):
#   openssl  Apache-2.0; GPL only for a bundled Perl build module.
DS_EXCLUDED=" openssl "

# ds_check_doc <doc folder>: fails, naming each, on an absolute symlink in a
# copied doc tree.
ds_check_doc() {
  local link status=0
  while IFS= read -r -d '' link; do
    if [[ "$(readlink "$link")" == /* ]]; then
      echo "debian-sources: absolute symlink $link in the image's docs" >&2
      status=1
    fi
  done < <(find "$1" -type l -print0)
  return "$status"
}

# ds_select <doc folder>: reads "<package>\t<source>\t<source version>" lines
# on stdin and prints "<source>=<version>" for each GPL-family source not in
# DS_EXCLUDED, once, sorted. Warns on stderr about packages without a
# copyright file, and fails on one that resolves outside <doc folder>.
ds_select() {
  local docs="$1" root pkg src ver real
  root="$(realpath "$docs")" || return 1
  while IFS=$'\t' read -r pkg src ver; do
    [[ -n "$pkg" && "$DS_EXCLUDED" != *" $src "* ]] || continue
    if [[ ! -f "$docs/$pkg/copyright" ]]; then
      echo "debian-sources: $pkg has no copyright file; keeping its source" >&2
      echo "${src}=${ver}"
      continue
    fi
    real="$(realpath "$docs/$pkg/copyright")"
    if [[ "$real" != "$root"/* ]]; then
      echo "debian-sources: $docs/$pkg/copyright resolves outside the copied docs, to $real" >&2
      return 1
    fi
    if ds_names_gpl "$real"; then
      echo "${src}=${ver}"
    fi
  done | LC_ALL=C sort -u
}

# ds_listing <status.d folder>: the packages as ds_select reads them.
ds_listing() {
  "$DS_REPO/docker/debian-packages.sh" "$1"
}

# ds_copy <image> <platform> <folder>: copies the image's status.d records
# and docs into <folder>/status.d and <folder>/doc.
ds_copy() {
  local id status=0
  id="$(docker create --pull never --platform "$2" "$1")" || return 1
  docker cp -q "${id}:/var/lib/dpkg/status.d" "$3/status.d" || status=1
  docker cp -q "${id}:/usr/share/doc" "$3/doc" || status=1
  docker rm "$id" >/dev/null || true
  return "$status"
}

# ds_snapshot_version <version>: the version as snapshot.debian.org's URLs
# spell it.
ds_snapshot_version() {
  local v="$1"
  v="${v//:/%3A}"
  v="${v//+/%2B}"
  printf '%s\n' "${v//\~/%7E}"
}

# ds_snapshot_fetch <source>=<version>: downloads the source package's files
# from snapshot.debian.org into the current folder, each checked against the
# SHA-1 snapshot names it by. For versions the archive no longer carries.
ds_snapshot_fetch() {
  local src="${1%%=*}" ver="${1#*=}" base=https://snapshot.debian.org files hash name n=0
  files="$(curl -fsSL --retry 3 "$base/mr/package/$src/$(ds_snapshot_version "$ver")/srcfiles?fileinfo=1" |
    grep -oE '"[0-9a-f]{40}":\[\{[^}]*"name":"[^"/]+"' |
    sed -E 's/^"([0-9a-f]{40})".*"name":"([^"]+)"$/\1 \2/')" || files=
  while read -r hash name; do
    [[ -n "$hash" ]] || continue
    curl -fsSL --retry 3 -o "$name" "$base/file/$hash"
    printf '%s  %s\n' "$hash" "$name" | sha1sum -c --quiet - >&2 || return 1
    n=$((n + 1))
  done <<<"$files"
  if ((n == 0)); then
    echo "debian-sources: snapshot.debian.org has no files for $src $ver" >&2
    return 1
  fi
}

# Runs as root inside the container: enables deb-src, downloads each source
# into /src (from snapshot.debian.org when apt no longer has that version) and
# streams /src as a tar on stdout (apt's output goes to stderr).
# shellcheck disable=SC2016
ds_fetch_body='
set -euo pipefail
sed -i "s/^Types: deb\$/Types: deb deb-src/" /etc/apt/sources.list.d/debian.sources
apt-get update >&2
mkdir /src
chown _apt /src
cd /src
for pkg in "$@"; do
  if ! apt-get source --download-only "$pkg" >&2; then
    echo "debian-sources: apt has no $pkg; trying snapshot.debian.org" >&2
    command -v curl >/dev/null || apt-get install -y --no-install-recommends curl >&2
    ds_snapshot_fetch "$pkg"
  fi
done
tar -cf - .
'
ds_fetch_script="$(declare -f ds_snapshot_version ds_snapshot_fetch)
$ds_fetch_body"

ds_main() {
  local status=0
  ds_parse_args "$@" || status=$?
  ((status == 0)) || exit "$status"
  if ((DS_HELP)); then
    ds_usage
    exit 0
  fi
  local started=$SECONDS tmp image i=0 fetch_image
  fetch_image="$("$DS_REPO/scripts/dockerfile-image.sh" runtime-debs)" || exit 1
  docker pull -q --platform "${DS_PLATFORMS[0]}" "$fetch_image" >/dev/null
  tmp="$(mktemp -d "${TMPDIR:-/tmp}/debian-sources.XXXXXX")"
  DS_TMP="$tmp"
  trap 'rm -rf "$DS_TMP"' EXIT
  for image in "${DS_IMAGES[@]}"; do
    mkdir -p "$tmp/image$i"
    ds_copy "$image" "${DS_PLATFORMS[$i]}" "$tmp/image$i"
    ds_check_doc "$tmp/image$i/doc"
    ds_listing "$tmp/image$i/status.d" | ds_select "$tmp/image$i/doc" >>"$tmp/selected"
    i=$((i + 1))
  done
  local pkgs=() pkg
  while IFS= read -r pkg; do pkgs+=("$pkg"); done < <(LC_ALL=C sort -u "$tmp/selected")
  if ((${#pkgs[@]} == 0)); then
    echo "debian-sources: no GPL-family packages found" >&2
    exit 1
  fi
  echo "debian-sources: ${#pkgs[@]} source packages: ${pkgs[*]}" >&2
  mkdir "$tmp/src"
  docker run --rm --pull never --platform "${DS_PLATFORMS[0]}" --user 0 --entrypoint bash "$fetch_image" \
    -c "$ds_fetch_script" _ "${pkgs[@]}" | tar -xf - -C "$tmp/src"
  printf '%s\n' "${pkgs[@]}" >"$tmp/src/PACKAGES"
  tar -czf "$DS_OUTPUT" -C "$tmp/src" .
  echo "debian-sources: wrote $DS_OUTPUT ($(du -h "$DS_OUTPUT" | cut -f1)) in $((SECONDS - started))s" >&2
}

if [[ "${BASH_SOURCE[0]}" == "$0" ]]; then
  ds_main "$@"
fi
