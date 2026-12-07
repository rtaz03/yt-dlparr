# syntax=docker/dockerfile:1@sha256:572cebbc2b15e6f84c077742952674889cb63cd5e9b80abdffcbe587b6f19183
# check=error=true

# renovate: datasource=github-release-attachments depName=yt-dlp/yt-dlp versioning=loose
ARG YTDLP_VERSION=2026.12.06
ARG YTDLP_SHA256_AMD64=babeaad74de6d6457ea026b3934fff8de57e0d65a353d93895957af07c427046
ARG YTDLP_SHA256_ARM64=08f4e51c5b8ed97db1a9ee4b0a30d4865472223f8ebb8684dc343f726e2cac31
ARG YTDLP_SHA256_TARBALL=cab73de8438ec1e56bd7bc50d7924e56cce46a75927cd58c5ea9ca8ad0676e4f
ARG YTDLP_SHA256_ZIP_AMD64=a8ecb0d968723bfadfe7df1f68153ac9e95f61beec5382b0f5059081b66969f3
ARG YTDLP_SHA256_ZIP_ARM64=8e6009b3e511786531c1a34d33f8d6e0b77ac2821a2d345a5052010e6de1d71b
# renovate: datasource=github-release-attachments depName=denoland/deno versioning=semver
ARG DENO_VERSION=2.9.8
ARG DENO_SHA256_AMD64=e890975bc2549807bbcc0b584ffafda72cc7c93349dd99c80483dd784f6c4609
ARG DENO_SHA256_ARM64=d49596c20b9788cf8f5d8ddf644103d4bde56ed239753f0bdb92ba9361d51905
# Renovate bumps the version only: run scripts/pin-ffmpeg.sh <version> in its PR,
# which checks the release's signature and prints the checksum to pin here.
# renovate: datasource=github-tags depName=FFmpeg/FFmpeg
ARG FFMPEG_VERSION=9.1
ARG FFMPEG_SHA256=1a4d394ae63d190a526cd052eb4415c156b5c5e2df37efab41a7de0b8fde2433

# VERSION and COMMIT are declared again just before their first use in each
# stage, so a new commit doesn't invalidate the apt and module layers above it.
ARG VERSION=dev
ARG COMMIT=

# The web app is platform independent, so it builds once on the build host.
FROM --platform=$BUILDPLATFORM node:24.23.0-trixie-slim@sha256:83079001d4ca6bf276035aa1c7b819b9542fc87a858a4fdc52ccc014bbf92143 AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json web/.npmrc ./
RUN --mount=type=cache,target=/root/.npm npm ci --ignore-scripts --no-audit --no-fund
COPY web/ ./
RUN npm run build

# Go cross-compiles for the target from the build host, without emulation.
FROM --platform=$BUILDPLATFORM golang:1.27.4-trixie@sha256:0265811751813d84b20ece57dc7af6c2f9832595c5e8dc3d138f05aca9f9bf28 AS server
ARG TARGETARCH
WORKDIR /src
ENV GOTOOLCHAIN=local
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY cmd/ cmd/
COPY internal/ internal/
COPY web/embed.go web/
COPY --from=web /src/web/dist/ web/dist/
ARG VERSION
ARG COMMIT
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=linux GOARCH="$TARGETARCH" go build -trimpath \
      -ldflags="-s -w -X main.version=${VERSION} -X main.commit=${COMMIT}" \
      -o /out/yt-dlparr ./cmd/yt-dlparr

# go-licenses, built from the version pinned in tools/go.mod. No -trimpath: it
# finds the standard library through its own GOROOT, and a trimmed build
# reports no modules at all (scripts/notices.sh fails on that).
FROM --platform=$BUILDPLATFORM golang:1.27.4-trixie@sha256:0265811751813d84b20ece57dc7af6c2f9832595c5e8dc3d138f05aca9f9bf28 AS go-licenses
WORKDIR /src
ENV GOTOOLCHAIN=local
COPY tools/go.mod tools/go.sum tools/
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go -C tools build -o /out/go-licenses github.com/google/go-licenses/v2

# The Go binary's third-party notices. The web build is not needed: an empty
# dist satisfies the embed, and the notices cover Go modules only.
FROM --platform=$BUILDPLATFORM golang:1.27.4-trixie@sha256:0265811751813d84b20ece57dc7af6c2f9832595c5e8dc3d138f05aca9f9bf28 AS go-notices
WORKDIR /src
ENV GOTOOLCHAIN=local
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY cmd/ cmd/
COPY internal/ internal/
COPY web/embed.go web/
RUN mkdir -p web/dist && touch web/dist/.gitkeep
COPY --link --from=go-licenses /out/go-licenses /usr/local/bin/go-licenses
COPY scripts/notices.sh scripts/
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    mkdir /out \
 && GO_LICENSES=/usr/local/bin/go-licenses scripts/notices.sh /out/THIRD_PARTY_NOTICES.go.txt

# Downloads only; every asset is checked against its pinned SHA-256.
FROM --platform=$BUILDPLATFORM debian:trixie-slim@sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0 AS fetch
SHELL ["/bin/bash", "-euo", "pipefail", "-c"]
RUN apt-get update \
 && apt-get install -y --no-install-recommends ca-certificates curl unzip xz-utils \
 && rm -rf /var/lib/apt/lists/*
WORKDIR /fetch

FROM fetch AS deno
ARG TARGETARCH
ARG DENO_VERSION
ARG DENO_SHA256_AMD64
ARG DENO_SHA256_ARM64
RUN case "$TARGETARCH" in \
      amd64) deno=deno-x86_64-unknown-linux-gnu.zip sum="$DENO_SHA256_AMD64" ;; \
      arm64) deno=deno-aarch64-unknown-linux-gnu.zip sum="$DENO_SHA256_ARM64" ;; \
      *) echo "unsupported TARGETARCH: $TARGETARCH" >&2; exit 1 ;; \
    esac \
 && curl -fsSL --proto '=https' --proto-redir '=https' --tlsv1.2 --retry 3 -o "$deno" \
      "https://github.com/denoland/deno/releases/download/v${DENO_VERSION}/${deno}" \
 && printf '%s  %s\n' "$sum" "$deno" | sha256sum -c - \
 && mkdir /out \
 && unzip -q "$deno" deno -d /out \
 && chmod 0755 /out/deno

FROM fetch AS ytdlp
ARG TARGETARCH
ARG YTDLP_VERSION
ARG YTDLP_SHA256_AMD64
ARG YTDLP_SHA256_ARM64
RUN case "$TARGETARCH" in \
      amd64) ytdlp=yt-dlp_linux sum="$YTDLP_SHA256_AMD64" ;; \
      arm64) ytdlp=yt-dlp_linux_aarch64 sum="$YTDLP_SHA256_ARM64" ;; \
      *) echo "unsupported TARGETARCH: $TARGETARCH" >&2; exit 1 ;; \
    esac \
 && curl -fsSL --proto '=https' --proto-redir '=https' --tlsv1.2 --retry 3 -o "$ytdlp" \
      "https://github.com/yt-dlp/yt-dlp/releases/download/${YTDLP_VERSION}/${ytdlp}" \
 && printf '%s  %s\n' "$sum" "$ytdlp" | sha256sum -c - \
 && mkdir /out \
 && install -m 0755 "$ytdlp" /out/yt-dlp

# yt-dlp's licence files from release assets its SHA2-256SUMS covers, so
# Renovate updates their checksums with the binaries': LICENSE from the source
# tarball, and THIRD_PARTY_LICENSES.txt (the licences of what PyInstaller
# bundles) from the same build's onedir zip, which the tarball lacks.
FROM fetch AS ytdlp-licences
ARG TARGETARCH
ARG YTDLP_VERSION
ARG YTDLP_SHA256_TARBALL
ARG YTDLP_SHA256_ZIP_AMD64
ARG YTDLP_SHA256_ZIP_ARM64
RUN case "$TARGETARCH" in \
      amd64) zip=yt-dlp_linux.zip sum="$YTDLP_SHA256_ZIP_AMD64" ;; \
      arm64) zip=yt-dlp_linux_aarch64.zip sum="$YTDLP_SHA256_ZIP_ARM64" ;; \
      *) echo "unsupported TARGETARCH: $TARGETARCH" >&2; exit 1 ;; \
    esac \
 && base="https://github.com/yt-dlp/yt-dlp/releases/download/${YTDLP_VERSION}" \
 && for file in yt-dlp.tar.gz "$zip"; do \
      curl -fsSL --proto '=https' --proto-redir '=https' --tlsv1.2 --retry 3 -o "$file" "$base/$file"; \
    done \
 && printf '%s  %s\n' "$YTDLP_SHA256_TARBALL" yt-dlp.tar.gz "$sum" "$zip" | sha256sum -c - \
 && mkdir /out \
 && tar -xzOf yt-dlp.tar.gz yt-dlp/LICENSE >/out/LICENSE \
 && unzip -p "$zip" _internal/THIRD_PARTY_LICENSES.txt >/out/THIRD_PARTY_LICENSES.txt \
 && test -s /out/LICENSE \
 && test -s /out/THIRD_PARTY_LICENSES.txt \
 && chmod 0644 /out/LICENSE /out/THIRD_PARTY_LICENSES.txt

# Deno's licence at the release tag the binary comes from. No release asset
# carries it, so Renovate can't update this checksum: a Deno bump that changes
# LICENSE.md fails here until a reviewer reads the file's diff between the two
# tags and pins the new file's SHA-256.
FROM fetch AS deno-licence
ARG DENO_VERSION
ARG DENO_LICENSE_SHA256=f62497fffecc0852960c8d3e6934b9db86d16396e9b604072e923892cae3a588
RUN curl -fsSL --proto '=https' --proto-redir '=https' --tlsv1.2 --retry 3 -o LICENSE.md \
      "https://raw.githubusercontent.com/denoland/deno/v${DENO_VERSION}/LICENSE.md" \
 && printf '%s  %s\n' "$DENO_LICENSE_SHA256" LICENSE.md | sha256sum -c - \
 && mkdir /out \
 && install -m 0644 LICENSE.md /out/

# FFmpeg's release tarball, checked against its pinned SHA-256 and against its
# signature by FFmpeg's committed release key (verify-signature.sh pins the
# key's SHA-256 and primary fingerprint).
FROM fetch AS ffmpeg-source
RUN apt-get update \
 && apt-get install -y --no-install-recommends gpg \
 && rm -rf /var/lib/apt/lists/*
COPY --link docker/ffmpeg/verify-signature.sh docker/ffmpeg/ffmpeg-devel.asc /verify/
ARG FFMPEG_VERSION
ARG FFMPEG_SHA256
RUN tarball="ffmpeg-${FFMPEG_VERSION}.tar.xz" \
 && for file in "$tarball" "${tarball}.asc"; do \
      curl -fsSL --proto '=https' --proto-redir '=https' --tlsv1.2 --retry 3 -o "$file" \
        "https://ffmpeg.org/releases/${file}"; \
    done \
 && printf '%s  %s\n' "$FFMPEG_SHA256" "$tarball" | sha256sum -c - \
 && /verify/verify-signature.sh /verify/ffmpeg-devel.asc "$tarball" "${tarball}.asc" \
 && mkdir /out \
 && tar -xJf "$tarball" -C /out --strip-components=1 --no-same-owner

# A minimal LGPL FFmpeg, cross-compiled for the target from the build host:
# only the protocols, formats, codecs and filters yt-dlp uses for our options
# (docker/ffmpeg/capabilities.txt lists them). libav* are linked statically;
# LAME, Opus, libxml2, OpenSSL and zlib come from Debian at run time.
FROM --platform=$BUILDPLATFORM debian:trixie-slim@sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0 AS ffmpeg
SHELL ["/bin/bash", "-euo", "pipefail", "-c"]
ARG TARGETARCH
RUN dpkg --add-architecture "$TARGETARCH" \
 && apt-get update \
 && apt-get install -y --no-install-recommends \
      make pkg-config nasm gcc libc6-dev "crossbuild-essential-${TARGETARCH}" \
      "libmp3lame-dev:${TARGETARCH}" "libopus-dev:${TARGETARCH}" "libxml2-dev:${TARGETARCH}" \
      "libssl-dev:${TARGETARCH}" "zlib1g-dev:${TARGETARCH}" \
 && rm -rf /var/lib/apt/lists/*
COPY --link --from=ffmpeg-source /out/ /src/ffmpeg/
WORKDIR /src/ffmpeg
RUN case "$TARGETARCH" in \
      amd64) triplet=x86_64-linux-gnu arch=x86_64 ;; \
      arm64) triplet=aarch64-linux-gnu arch=aarch64 ;; \
      *) echo "unsupported TARGETARCH: $TARGETARCH" >&2; exit 1 ;; \
    esac \
 && PKG_CONFIG_LIBDIR="/usr/lib/${triplet}/pkgconfig:/usr/share/pkgconfig" ./configure \
      --enable-cross-compile --cross-prefix="${triplet}-" --arch="$arch" --target-os=linux \
      --pkg-config=pkg-config --prefix=/usr/local \
      --toolchain=hardened \
      --disable-autodetect --disable-everything \
      --disable-doc --disable-debug --disable-ffplay --disable-avdevice \
      --enable-zlib --enable-libxml2 --enable-openssl --enable-libmp3lame --enable-libopus \
      --enable-protocol=file,pipe,http,https,tcp,tls,crypto,data \
      --enable-demuxer=dash,mov,matroska,mpegts,hls,flv,mp3,ogg,flac,wav,aac,ac3,eac3,webvtt,srt,ass,ffmetadata,concat,image2,image_png_pipe,image_jpeg_pipe,image_webp_pipe,image_gif_pipe,gif \
      --enable-muxer=mp4,ipod,matroska,webm,mpegts,mp3,ogg,opus,flac,wav,adts,image2 \
      --enable-decoder=aac,aac_latm,opus,vorbis,mp3float,mp3,flac,alac,pcm_s16le,pcm_s24le,pcm_f32le,mp2float,ac3,eac3,h264,hevc,webp,png,mjpeg,gif,webvtt,subrip,ass,ssa,movtext \
      --enable-encoder=libmp3lame,libopus,aac,flac,pcm_s16le,png,movtext \
      --enable-parser=aac,aac_latm,h264,hevc,av1,vp8,vp9,opus,vorbis,flac,mpegaudio,ac3,png,mjpeg,webp,gif \
      --enable-bsf=aac_adtstoasc,setts,h264_mp4toannexb,hevc_mp4toannexb,vp9_superframe,extract_extradata \
      --enable-filter=aresample,aformat,anull,atrim,format,null,trim,scale,crop,transpose,hflip,vflip,rotate,setpts,asetpts \
 && make -j"$(nproc)" \
 && mkdir /out \
 && "${triplet}-strip" -o /out/ffmpeg ffmpeg \
 && "${triplet}-strip" -o /out/ffprobe ffprobe \
 && install -m 0644 COPYING.LGPLv2.1 LICENSE.md /out/

# FFmpeg's static check, on the build host: readelf (binutils, which the
# cross toolchain brings) finds PIE, BIND_NOW and a non-executable stack.
FROM ffmpeg AS ffmpeg-hardened
COPY --link docker/ffmpeg/check.sh /check/
RUN /check/check.sh --hardening /out/ffmpeg /out/ffprobe

# The runtime's base: distroless cc, which carries glibc, libgcc, libstdc++,
# OpenSSL, zlib, CA certificates and tzdata, each recorded in
# /var/lib/dpkg/status.d, and no shell or package manager. Its :debug variant
# only lends busybox to the local debug target; scripts/smoke.sh runs it as
# its helper.
FROM gcr.io/distroless/cc-debian13:latest@sha256:2ff50a5ca32d33e00b1889977ea63e1baec14ae20cc6e0d4eb7559cf788934a0 AS distroless
FROM gcr.io/distroless/cc-debian13:debug@sha256:2e282ba15d7fb2facb5ab3cc97af5a5a61b3e1fdb79531e788c8294a19da1d4e AS distroless-debug

# What the runtime adds to distroless, from Debian's own .debs for the target:
# tini, and the libraries FFmpeg links that the base lacks (LAME, Opus,
# libxml2 and its liblzma). Each is unpacked into /rootfs with its control
# record in status.d, as distroless records its own, so scanners, SBOMs and
# SOURCES see it; of its docs only the copyright file stays, and tini's
# unused static build goes.
# FFmpeg reads OpenSSL's default CA file, which the base has only at its
# SSL_CERT_FILE, an environment variable yt-dlp's subprocesses never see, so
# cert.pem points there. setuid and setgid bits are stripped: the app runs as
# 1000 and needs none.
FROM --platform=$BUILDPLATFORM debian:trixie-slim@sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0 AS runtime-debs
SHELL ["/bin/bash", "-euo", "pipefail", "-c"]
ARG TARGETARCH
WORKDIR /debs
RUN chown _apt /debs \
 && dpkg --add-architecture "$TARGETARCH" \
 && apt-get update \
 && apt-get download "tini:${TARGETARCH}" "libmp3lame0:${TARGETARCH}" "libopus0:${TARGETARCH}" \
      "libxml2:${TARGETARCH}" "liblzma5:${TARGETARCH}" \
 && rm -rf /var/lib/apt/lists/*
RUN mkdir -p /rootfs/var/lib/dpkg/status.d \
 && for deb in /debs/*.deb; do \
      pkg="$(dpkg-deb --field "$deb" Package)"; \
      dpkg-deb --extract "$deb" /rootfs; \
      dpkg-deb --field "$deb" >"/rootfs/var/lib/dpkg/status.d/${pkg}"; \
      dpkg-deb --ctrl-tarfile "$deb" | tar -xOf - ./md5sums >"/rootfs/var/lib/dpkg/status.d/${pkg}.md5sums"; \
    done \
 && rm -rf /rootfs/usr/share/man /rootfs/usr/share/lintian /rootfs/usr/bin/tini-static \
 && find /rootfs/usr/share/doc ! -type d ! -name copyright -delete \
 && find /rootfs/usr/share/doc -type d -empty -delete \
 && find /rootfs -perm /6000 -type f -exec chmod a-s {} + \
 && for dir in bin lib sbin; do \
      if [[ -e "/rootfs/${dir}" ]]; then echo "a .deb ships /${dir}, which distroless links to /usr" >&2; exit 1; fi; \
    done \
 && install -d /rootfs/usr/lib/ssl \
 && ln -s /etc/ssl/certs/ca-certificates.crt /rootfs/usr/lib/ssl/cert.pem \
 && install -d -o 1000 -g 1000 -m 0755 /rootfs/data

# Debian's statically linked bash for the target, to run check.sh in
# ffmpeg-checked, which has only busybox; being static, it brings no library
# the runtime lacks.
FROM --platform=$BUILDPLATFORM debian:trixie-slim@sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0 AS check-shell
SHELL ["/bin/bash", "-euo", "pipefail", "-c"]
ARG TARGETARCH
WORKDIR /debs
RUN chown _apt /debs \
 && dpkg --add-architecture "$TARGETARCH" \
 && apt-get update \
 && apt-get download "bash-static:${TARGETARCH}" \
 && rm -rf /var/lib/apt/lists/* \
 && dpkg-deb --extract bash-static_*.deb /extract \
 && mkdir /out \
 && install -m 0755 /extract/usr/bin/bash-static /out/bash

# FFmpeg must pass its checks on the target before the runtime takes it: the
# component list matches capabilities.txt exactly, and the commands yt-dlp
# runs for our options work on the fixtures. The stage is the runtime's own
# base and added .debs, so FFmpeg loads exactly the libraries that ship, and
# one the image lacks fails the build. distroless's busybox and the static
# bash run the script and are not in the runtime.
FROM distroless AS ffmpeg-checked
COPY --link --from=runtime-debs /rootfs/ /
COPY --link --from=distroless-debug /busybox/ /busybox/
COPY --link --from=check-shell /out/bash /busybox/bash
COPY --link --from=ffmpeg-hardened /out/ffmpeg /out/ffprobe /usr/local/bin/
COPY --link docker/ffmpeg/check.sh docker/ffmpeg/capabilities.txt /check/
COPY --link docker/ffmpeg/fixtures/ /check/fixtures/
ENV PATH=/usr/local/bin:/usr/bin:/busybox
SHELL ["/busybox/bash", "-euo", "pipefail", "-c"]
RUN bash /check/check.sh /check/capabilities.txt /check/fixtures \
 && mkdir /out /report \
 && cp /usr/local/bin/ffmpeg /usr/local/bin/ffprobe /out/ \
 && ffmpeg -hide_banner -buildconf >/report/buildconf

# SOURCES: where to get the source of everything in the image. The Debian
# lines come from the status.d records of distroless and of the added .debs
# (a package in both fails, as the runtime's copy would replace the base's
# record), FFmpeg's configure line from the checked build.
FROM --platform=$BUILDPLATFORM debian:trixie-slim@sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0 AS sources
SHELL ["/bin/bash", "-euo", "pipefail", "-c"]
COPY --link --from=ffmpeg-checked /report/buildconf /status/ffmpeg-buildconf
COPY --link --from=distroless /var/lib/dpkg/status.d/ /status/base/
COPY --link --from=runtime-debs /rootfs/var/lib/dpkg/status.d/ /status/added/
COPY --link docker/debian-packages.sh /usr/local/bin/
ARG YTDLP_VERSION
ARG DENO_VERSION
ARG FFMPEG_VERSION
RUN mkdir /sources \
 && { \
      echo "Where to get the source of the third-party software in this image."; \
      echo "FFmpeg's tarball and signature and the GPL-licensed Debian sources"; \
      echo "are also attached to each release:"; \
      echo "https://github.com/rtaz03/yt-dlparr/releases"; \
      echo; \
      echo "yt-dlp ${YTDLP_VERSION} https://github.com/yt-dlp/yt-dlp/tree/${YTDLP_VERSION}"; \
      echo "deno ${DENO_VERSION} https://github.com/denoland/deno/tree/v${DENO_VERSION}"; \
      echo "ffmpeg ${FFMPEG_VERSION} https://ffmpeg.org/releases/ffmpeg-${FFMPEG_VERSION}.tar.xz"; \
      echo "  signature https://ffmpeg.org/releases/ffmpeg-${FFMPEG_VERSION}.tar.xz.asc"; \
      echo "  built with: ./configure $(sed -n 's/^ *//; /^--/p' /status/ffmpeg-buildconf | paste -sd ' ' -)"; \
      echo; \
      echo "Debian source packages (name, version, snapshot.debian.org):"; \
      debian-packages.sh --sources /status/base /status/added; \
    } >/sources/SOURCES \
 && grep -q "^ffmpeg ${FFMPEG_VERSION} https://ffmpeg.org/releases/" /sources/SOURCES \
 && grep -q '^  built with: ./configure .*--disable-everything' /sources/SOURCES \
 && grep -q '^glibc ' /sources/SOURCES \
 && grep -q '^tini ' /sources/SOURCES

FROM distroless AS app
COPY --link --from=runtime-debs /rootfs/ /
COPY --link --from=ffmpeg-checked /out/ /usr/local/bin/
COPY --link --from=deno /out/deno /usr/local/bin/deno
COPY --link --from=ytdlp /out/yt-dlp /usr/local/bin/yt-dlp
COPY --link --from=server /out/yt-dlparr /usr/local/bin/yt-dlparr
# Licences and source pointers for everything the image ships; Debian's own
# packages keep theirs in /usr/share/doc/*/copyright.
COPY --link --chmod=0644 LICENSE /usr/share/licenses/yt-dlparr/LICENSE
COPY --link --from=go-notices /out/THIRD_PARTY_NOTICES.go.txt /usr/share/licenses/yt-dlparr/
COPY --link --from=web /src/web/dist/third-party-notices.txt /usr/share/licenses/yt-dlparr/third-party-notices.web.txt
COPY --link --from=ytdlp-licences /out/ /usr/share/licenses/yt-dlparr/yt-dlp/
COPY --link --from=deno-licence /out/ /usr/share/licenses/yt-dlparr/deno/
COPY --link --from=ffmpeg /out/COPYING.LGPLv2.1 /out/LICENSE.md /usr/share/licenses/yt-dlparr/ffmpeg/
COPY --link --from=sources /sources/SOURCES /usr/share/licenses/yt-dlparr/SOURCES
ENV HOME=/data/home \
    XDG_CACHE_HOME=/data/cache \
    DENO_DIR=/data/deno \
    LANG=C.UTF-8
USER 1000:1000
WORKDIR /data
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=60s --start-interval=2s --retries=3 \
  CMD ["yt-dlparr", "--healthcheck"]
ENTRYPOINT ["tini", "--", "yt-dlparr"]
ARG VERSION
ARG COMMIT
LABEL org.opencontainers.image.title="yt-dlparr" \
      org.opencontainers.image.description="A self-hosted web UI around yt-dlp." \
      org.opencontainers.image.source="https://github.com/rtaz03/yt-dlparr" \
      org.opencontainers.image.url="https://github.com/rtaz03/yt-dlparr" \
      org.opencontainers.image.documentation="https://github.com/rtaz03/yt-dlparr/tree/main/docs" \
      org.opencontainers.image.licenses="0BSD" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.revision="${COMMIT}"

# Local only, never published (just image --target debug): the runtime plus
# distroless's busybox, to look around inside. docs/how-to/deploy.md shows a
# sidecar for the published image instead.
FROM app AS debug
COPY --link --from=distroless-debug /busybox/ /busybox/
ENV PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin:/busybox

# The default target: the published image.
FROM app AS runtime
