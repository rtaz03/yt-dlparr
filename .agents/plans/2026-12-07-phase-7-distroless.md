# Phase 7: Distroless runtime

| Field | Value |
| --- | --- |
| Design | [2026-12-06-yt-dlparr-design.md](2026-12-06-yt-dlparr-design.md) |
| BASE | b6a808e2e1fc46a305de72c77d5e26eef9d10493 |
| Date | 2026-12-07 |

## Goal

Move the runtime stage from `debian:trixie-slim` to `gcr.io/distroless/cc-debian13`, adding only the Debian packages the binaries need (libmp3lame0, libopus0, libxml2, liblzma5, libssl3t64 if not in the base, tini-static) from Debian's own `.deb`s with `status.d` records, so scanners and the corresponding-source tooling keep working. Owner-approved on 2026-12-06 from the researcher's measured prototype (arm64 109.0 MB, amd64 110.6 MB compressed; 84 → 19 packages; Trivy 214 → 65 findings; GPL source packages 49 → 8).

## Done when

1. The runtime stage is distroless `cc-debian13` pinned by digest, with tini as PID 1, uid 1000, no shell, no package manager.
2. yt-dlp, Deno, FFmpeg (including HTTPS) and the server work read-only with `cap_drop: ALL` on arm64 and amd64; `docker/ffmpeg/check.sh` still runs in the build against exactly the shipped libraries.
3. `SOURCES` and `scripts/debian-sources.sh` read package names and versions from `status.d` (no `dpkg-query` in the image); the release source bundle is regenerated and its size recorded.
4. `scripts/smoke.sh` works without a shell in the image (`docker cp` for files, a pinned distroless `:debug` helper sharing PID and network namespaces for uid, `stat` and cleanup), default and `--full`.
5. A local-only `debug` build target exists (`just image --target debug`), never published; `docs/how-to/deploy.md` documents the debug sidecar recipe and notes that `docker debug` is Docker Desktop only.
6. Renovate pins and bumps both Debian digests (distroless and trixie-slim) and the distroless `:debug` helper digest from one place.
7. Measured compressed sizes for both platforms are in the design; `just check` passes twice and on a clean clone.

## Owner decisions

| # | Question | Decision |
| --- | --- | --- |
| D1 | Base | `cc-debian13` (base lacks libgcc-s1 for Deno; static lacks glibc). |
| D2 | Init | Keep tini (`tini-static`): yt-dlp's FFmpeg and Deno children must be reaped after group kills. |
| D3 | Debug variant | No published debug tag; local `debug` target plus a documented sidecar. |
| D4 | Library source | Debian `.deb`s extracted with `dpkg-deb -x` and `dpkg-deb -f` into `status.d`, not an `ldd` copy and not static linking. |

## Tasks

### T1: Dockerfile runtime on distroless

**Files**: `docker/Dockerfile`, `docker/Dockerfile.dockerignore`, `docker/ffmpeg/check.sh` if paths change, `.github/renovate.json`, the design (Image, Container, Versions and dependencies, Size, Risks: Legal and Unpatched libraries, Decisions).

**API**: stages `runtime-debs` (trixie-slim on `$BUILDPLATFORM`, `dpkg --add-architecture`, `apt-get download <pkg>:$TARGETARCH`, extract into `/rootfs`, write `status.d/<pkg>`, keep `/debs`), `ffmpeg-checked` (installs `/debs/*.deb` plus binutils so checks run against shipped libs), `sources` (writes `SOURCES` from `status.d` of the distroless digest plus `/rootfs`), `debug` (distroless `:debug` digest, same COPYs, local only), `runtime` last as the default target. Same ENTRYPOINT, HEALTHCHECK, USER, labels and env (`HOME`, `XDG_CACHE_HOME`, `DENO_DIR`).

**Tests first**: a tooling test that `SOURCES` generation from a fixture `status.d` (including binNMU `Source: x (v)`) matches expected output; the build's existing checks.

### T2: Smoke and sources without a shell

**Files**: `scripts/smoke.sh`, `scripts/debian-sources.sh`, `scripts/test-tooling.sh` and `scripts/testdata/`, `.github/workflows/image.yaml` (drop QEMU from the release job if no longer needed), `docs/how-to/release.md`, `docs/how-to/deploy.md` (debug sidecar).

**API**: smoke copies licences and notices out with `docker cp`; uid, `stat` and cleanup run in a helper container on the pinned distroless `:debug` digest (read from the Dockerfile `ARG`), `--pid container:X --network container:X --user 1000:1000`; `ffprobe` checks use `docker exec` (no shell needed). `debian-sources.sh` lists packages via `docker create` and `docker cp` of `status.d` and `/usr/share/doc`, then fetches sources in a pinned trixie-slim container.

**Tests first**: tooling tests for the `status.d` parser and the helper-digest lookup with fixtures.

**Verify**: `just image` (both platforms), `just smoke`, `just smoke --full` if network, `scripts/debian-sources.sh` on the arm64 image with the bundle size recorded, `just check` twice.

## Integration and review

T1 then T2 (T2 depends on the image). Reviewers: code, security, docs. Commits: `feat(docker): run on a distroless base`, `fix(docker): smoke-test and list sources without a shell`, `docs(docs): describe the distroless image and debug sidecar`.
