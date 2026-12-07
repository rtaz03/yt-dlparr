# syntax=docker/dockerfile:1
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
 && apt-get install -y --no-install-recommends ca-certificates curl unzip \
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

# setuid and setgid bits are stripped: the app runs as 1000 and needs none.
FROM debian:trixie-slim@sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0
SHELL ["/bin/bash", "-euo", "pipefail", "-c"]
RUN apt-get update \
 && apt-get install -y --no-install-recommends ffmpeg tini ca-certificates \
 && rm -rf /var/lib/apt/lists/* \
 && find / -xdev -perm /6000 -type f -exec chmod a-s {} + \
 && install -d -o 1000 -g 1000 -m 0755 /data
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
ARG YTDLP_VERSION
ARG DENO_VERSION
RUN { \
      echo "Where to get the source of the third-party software in this image."; \
      echo "GPL-licensed Debian sources are also attached to each release:"; \
      echo "https://github.com/rtaz03/yt-dlparr/releases"; \
      echo; \
      echo "yt-dlp ${YTDLP_VERSION} https://github.com/yt-dlp/yt-dlp/tree/${YTDLP_VERSION}"; \
      echo "deno ${DENO_VERSION} https://github.com/denoland/deno/tree/v${DENO_VERSION}"; \
      echo; \
      echo "Debian source packages (name, version, snapshot.debian.org):"; \
      dpkg-query -W -f '${source:Package} ${source:Version}\n' | sort -u \
        | while read -r pkg ver; do \
            printf '%s %s https://snapshot.debian.org/package/%s/%s/\n' \
              "$pkg" "$ver" "$pkg" "$(printf '%s' "$ver" | sed 's/:/%3A/g; s/+/%2B/g')"; \
          done; \
    } >/usr/share/licenses/yt-dlparr/SOURCES \
 && grep -q '^ffmpeg .* https://snapshot.debian.org/' /usr/share/licenses/yt-dlparr/SOURCES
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
      org.opencontainers.image.licenses="0BSD" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.revision="${COMMIT}"
