# syntax=docker/dockerfile:1
# check=error=true

# renovate: datasource=github-release-attachments depName=yt-dlp/yt-dlp versioning=loose
ARG YTDLP_VERSION=2026.12.06
ARG YTDLP_SHA256_AMD64=babeaad74de6d6457ea026b3934fff8de57e0d65a353d93895957af07c427046
ARG YTDLP_SHA256_ARM64=08f4e51c5b8ed97db1a9ee4b0a30d4865472223f8ebb8684dc343f726e2cac31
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

# setuid and setgid bits are stripped: the app runs as 1000 and needs none.
FROM debian:trixie-slim@sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0
RUN apt-get update \
 && apt-get install -y --no-install-recommends ffmpeg tini ca-certificates \
 && rm -rf /var/lib/apt/lists/* \
 && find / -xdev -perm /6000 -type f -exec chmod a-s {} + \
 && install -d -o 1000 -g 1000 -m 0755 /data
COPY --link --from=deno /out/deno /usr/local/bin/deno
COPY --link --from=ytdlp /out/yt-dlp /usr/local/bin/yt-dlp
COPY --link --from=server /out/yt-dlparr /usr/local/bin/yt-dlparr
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
