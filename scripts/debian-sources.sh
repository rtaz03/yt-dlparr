#!/usr/bin/env bash
# Collects the corresponding source of the image's GPL-family Debian packages,
# for the release (GPLv2 section 3(a): source accompanies the binaries).
# For each image (one per platform, since the package set can differ), it
# reads the installed packages and their /usr/share/doc/<pkg>/copyright files,
# and keeps the source packages whose copyright names a GPL, LGPL or AGPL
# licence, or that have no copyright file (kept to be safe). Then, in a
# throwaway root container from the first image with deb-src enabled, it runs
# apt-get source --download-only for each at its exact version, falling back
# to snapshot.debian.org once Debian has superseded that version, and writes
# the .dsc files and tarballs to <output>, a .tar.gz.
# Each image is named with its platform, as <image>@<platform>: a local tag
# from a multi-platform build can point at the whole index, and without
# --platform docker would run the host's variant instead.
# Needs docker; the images must already be local (--pull never). Network is
# needed for the downloads. Exits 1 on failure, 2 on bad arguments.
# Usage: scripts/debian-sources.sh <output.tar.gz> <image>@<platform>...
set -euo pipefail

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
# in the shipped binaries, reviewed against Debian trixie on 2026-12-06:
#   llvm-toolchain-19  Apache-2.0 WITH LLVM-exception; GPLv2 appears only in
#                      the exception's text.
#   openssl            Apache-2.0; GPL only for a bundled Perl build module.
#   flite              GPL only for autoconf helpers and Debian packaging.
#   krb5               BSD, with GPL-2+ offered as an alternative.
DS_EXCLUDED=" llvm-toolchain-19 openssl flite krb5 "

# ds_select <doc folder>: reads "<package>\t<source>\t<source version>" lines
# on stdin and prints "<source>=<version>" for each GPL-family source not in
# DS_EXCLUDED, once, sorted. Warns on stderr about packages without a
# copyright file.
ds_select() {
  local docs="$1" pkg src ver
  while IFS=$'\t' read -r pkg src ver; do
    [[ -n "$pkg" && "$DS_EXCLUDED" != *" $src "* ]] || continue
    if [[ ! -f "$docs/$pkg/copyright" ]]; then
      echo "debian-sources: $pkg has no copyright file; keeping its source" >&2
      echo "${src}=${ver}"
    elif ds_names_gpl "$docs/$pkg/copyright"; then
      echo "${src}=${ver}"
    fi
  done | LC_ALL=C sort -u
}

# ds_listing <image> <platform>: the image's packages as ds_select reads them.
ds_listing() {
  docker run --rm --pull never --platform "$2" --user 0 --entrypoint dpkg-query "$1" \
    -W -f '${Package}\t${source:Package}\t${source:Version}\n'
}

# ds_docs <image> <platform> <folder>: copies the image's copyright files into
# <folder>.
ds_docs() {
  docker run --rm --pull never --platform "$2" --user 0 --entrypoint sh "$1" -c \
    'cd /usr/share/doc && find -L . -maxdepth 2 -name copyright -print0 | xargs -0 tar -chf -' |
    tar -xf - -C "$3"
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
  local started=$SECONDS tmp image i=0
  tmp="$(mktemp -d "${TMPDIR:-/tmp}/debian-sources.XXXXXX")"
  DS_TMP="$tmp"
  trap 'rm -rf "$DS_TMP"' EXIT
  for image in "${DS_IMAGES[@]}"; do
    mkdir -p "$tmp/doc$i"
    ds_docs "$image" "${DS_PLATFORMS[$i]}" "$tmp/doc$i"
    ds_listing "$image" "${DS_PLATFORMS[$i]}" | ds_select "$tmp/doc$i" >>"$tmp/selected"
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
  docker run --rm --pull never --platform "${DS_PLATFORMS[0]}" --user 0 --entrypoint bash "${DS_IMAGES[0]}" \
    -c "$ds_fetch_script" _ "${pkgs[@]}" | tar -xf - -C "$tmp/src"
  printf '%s\n' "${pkgs[@]}" >"$tmp/src/PACKAGES"
  tar -czf "$DS_OUTPUT" -C "$tmp/src" .
  echo "debian-sources: wrote $DS_OUTPUT ($(du -h "$DS_OUTPUT" | cut -f1)) in $((SECONDS - started))s" >&2
}

if [[ "${BASH_SOURCE[0]}" == "$0" ]]; then
  ds_main "$@"
fi
