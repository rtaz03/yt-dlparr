# Phase 3: image and CI

| Field | Value |
| --- | --- |
| Design | [2026-12-06-yt-dlparr-design.md](../2026-12-06-yt-dlparr-design.md) |
| BASE | 2b58c964883378ab5a2ddc1e77d37abc706353a5 |
| Date | 2026-12-06 |

## Goal

The [Phasing](../2026-12-06-yt-dlparr-design.md#phasing) row for Phase 3: a multi-arch Dockerfile meeting [Container](../2026-12-06-yt-dlparr-design.md#container), the `compose.yaml` example, the `image.yaml` workflow, `scripts/smoke.sh`, and Renovate.

## Done when

1. `just image` builds `linux/amd64` and `linux/arm64`; `just smoke` on the local image (native arch) passes the PR checks (`/livez`, `/readyz`, healthcheck healthy) and the full checks: a permissively licensed video and a YouTube source needing the JS runtime land in the mounted save folder, owned by 1000:1000, mode `0644`, and the file endpoint serves them.
2. `compose.yaml` starts the image read-only with the documented volumes and passes the PR smoke checks.
3. `image.yaml` and `check.yaml` pass actionlint; actions are pinned by SHA.
4. Renovate's config validates, and a local dry run proposes the yt-dlp, Deno, base digest and action updates, with checksums.
5. `just check` passes twice and on a clean clone. Publishing to ghcr (the phasing row's "edge image from ghcr") needs the owner's go-ahead and is reported, not done.

## Pinned versions

From the researcher on 2026-12-06.

| Tool | Version | Pinned in |
| --- | --- | --- |
| `debian:trixie-slim` | `sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0`; apt `ffmpeg 7:7.1.6-0+deb13u1`, `tini 0.19.0-3+b8`, `ca-certificates 20250419+deb13u1` (unpinned in apt, recorded here) | `Dockerfile` |
| `golang:1.27.4-trixie` | `sha256:0265811751813d84b20ece57dc7af6c2f9832595c5e8dc3d138f05aca9f9bf28` | `Dockerfile` |
| `node:24.23.0-trixie-slim` | `sha256:83079001d4ca6bf276035aa1c7b819b9542fc87a858a4fdc52ccc014bbf92143` | `Dockerfile` |
| yt-dlp 2026.12.06 | `yt-dlp_linux` `babeaad74de6d6457ea026b3934fff8de57e0d65a353d93895957af07c427046`; `yt-dlp_linux_aarch64` `08f4e51c5b8ed97db1a9ee4b0a30d4865472223f8ebb8684dc343f726e2cac31` | `Dockerfile` |
| Deno 2.9.8 | `deno-x86_64-unknown-linux-gnu.zip` `e890975bc2549807bbcc0b584ffafda72cc7c93349dd99c80483dd784f6c4609`; `deno-aarch64-unknown-linux-gnu.zip` `d49596c20b9788cf8f5d8ddf644103d4bde56ed239753f0bdb92ba9361d51905` | `Dockerfile` |
| Actions | checkout `3d3c42e5aac5ba805825da76410c181273ba90b1` v7.0.1; setup-qemu `99012661954931238ded8c8b007157a8430204e1` v4.4.0; setup-buildx `f87e5991a6d7451dcb8d9637bfbc97413f497069` v4.4.1; login `8aa5831fb8d48d8f76594c7ddde61ae58019f550` v4.8.0; metadata `dc802804100637a589fabce1cb79ff13a1411302` v6.2.0; build-push `c3c9e263c25d99ce0380d002d59b67737d91b0dc` v7.4.0; attest `1e69f48acb82d1966a394da916b4c1698aa569d6` v4.2.2 | `.github/workflows/image.yaml` |
| Renovate | `config:recommended`, `docker:pinDigests`, `helpers:pinGitHubActionDigests`; `github-release-attachments` datasource for version plus checksum | `renovate.json` |

The one-file yt-dlp unpacks into `$TMPDIR`: `/tmp` must be writable and executable (a default `--tmpfs` is `noexec` and fails).

## Owner decisions

Owner away; each recommendation is applied and logged for the final report.

| # | Question | Decision |
| --- | --- | --- |
| D1 | Builder base. | trixie for Go and Node, matching the runtime. |
| D2 | Read-only root in compose? | Yes: `read_only: true`, `tmpfs: /tmp:exec,mode=1777`, `cap_drop: [ALL]`, `no-new-privileges`. The smoke test runs the same flags. |
| D3 | Image tags. | metadata-action semver defaults: `0.1.0`, `0.1`, `latest` on `v*` tags; `edge` on `main`; `sha-<short>` always. |
| D4 | Healthcheck. | `yt-dlparr --healthcheck` (stdlib GET to `127.0.0.1:$PORT/readyz`, 3 s timeout, exit 0/1), before config validation; `HEALTHCHECK` in the Dockerfile. `/readyz`, so a full disk or unwritable folder shows as unhealthy. |
| D5 | Smoke sources. | A Wikimedia Commons CC video (stable, no bot checks) and the YouTube fixture video (`almHxrDJeuE`, CC BY) for the JS runtime. YouTube failures in CI are reported, not fatal on PRs. |
| D6 | Checksums under Renovate. | One `matchStrings` entry per checksum line, each carrying the version, via `github-release-attachments`; the build verifies every checksum, so a bad update fails CI. If the dry run shows collisions, fall back to per-arch version ARGs. |
| D7 | Provenance. | `actions/attest` with `push-to-registry`; build-push `provenance: mode=max`, `sbom: true`. |
| D8 | Publishing. | Workflows are written and linted; nothing is pushed or published without the owner. |

## Shared interfaces

- **Dockerfile ARG block (T1 writes, T3's Renovate matches it exactly):**

  ```dockerfile
  # renovate: datasource=github-release-attachments depName=yt-dlp/yt-dlp versioning=loose
  ARG YTDLP_VERSION=2026.12.06
  ARG YTDLP_SHA256_AMD64=<hex>
  ARG YTDLP_SHA256_ARM64=<hex>
  # renovate: datasource=github-release-attachments depName=denoland/deno versioning=semver
  ARG DENO_VERSION=2.9.8
  ARG DENO_SHA256_AMD64=<hex>
  ARG DENO_SHA256_ARM64=<hex>
  ```

  `scripts/record-fixtures.sh` keeps its own `YTDLP_VERSION` and checksum lines; T3 adds matching `# renovate:` comments there.
- **Image name**: `yt-dlparr:local` for `just image`; `ghcr.io/rtaz03/yt-dlparr` in CI.
- **`scripts/smoke.sh [--full] [image]`** (T2): exits non-zero on failure; `--full` adds the downloads; prints one line per check.
- **`--healthcheck`** (T1): flag on the binary; honours `YTDLPARR_PORT`.

## Tasks

T1 and T3 run in parallel; T2 starts with T1 and finishes against its image.

### T1: Dockerfile and healthcheck

**Files**: `Dockerfile`, `.dockerignore`, `cmd/yt-dlparr/main.go` and `cmd/yt-dlparr/internal/app/**` (healthcheck), `scripts/image.sh`, `scripts/run-image.sh`, `justfile` (`image`, `run-image`).

**API**: stages per the researcher: node builds `web/dist` on `$BUILDPLATFORM`; Go builds `CGO_ENABLED=0` for `$TARGETARCH` with `-trimpath` and the version and commit ldflags the binary already reads; a fetch stage verifies yt-dlp and Deno with `sha256sum -c`; the runtime installs `ffmpeg tini ca-certificates` with `--no-install-recommends`, copies the binaries, creates `/data` owned by 1000:1000, sets the Container env (`HOME`, `XDG_CACHE_HOME`, `DENO_DIR`, `LANG`), `USER 1000:1000`, `EXPOSE 8080`, `ENTRYPOINT ["tini","--","yt-dlparr"]`, `HEALTHCHECK`, OCI labels. Umask `022` is the server's.

**Tests first**: Go unit tests for `--healthcheck` (healthy, unhealthy, refused, timeout) with an injected client; `just image` builds both platforms; a container starts as 1000:1000 and `/livez` answers.

**Verify**: `just check`; `docker buildx build --platform linux/amd64,linux/arm64`; `just run-image`.

**Out of scope**: workflows, compose.

### T2: Compose and smoke

**Files**: `compose.yaml`, `scripts/smoke.sh`, `justfile` (`smoke`), `scripts/test-tooling.sh` (shellcheck-clean argument parsing tests only).

**API**: compose per D2 and [Container](../2026-12-06-yt-dlparr-design.md#container): port 8080, `./data:/data`, `./media/video:/media/video`, `./media/audio:/media/audio`, env for the save folders, `user: "1000:1000"`, healthcheck reference. `smoke.sh` runs the image with temp folders and D2's flags, waits for health, checks probes; `--full` posts the D5 sources through the API, waits on `GET /api/jobs/{id}`, checks the saved file's owner, mode and the file endpoint, and cleans up.

**Tests first**: tooling tests for `smoke.sh` argument handling; then the smoke run itself against T1's image, both modes.

**Verify**: `just smoke` and `just smoke --full` locally; `docker compose up` with the example and the PR checks.

**Out of scope**: CI wiring.

### T3: Workflows and Renovate

**Files**: `.github/workflows/image.yaml`, `.github/workflows/check.yaml` (an image build and PR smoke job if it fits there better than in `image.yaml`), `renovate.json`, `scripts/record-fixtures.sh` (only `# renovate:` comments).

**API**: `image.yaml`: on PRs build both platforms without pushing and run `smoke.sh` on amd64; on `main` push `edge` and `sha-<short>`; on `v*` tags push D3's tags, run `smoke.sh --full` before pushing (a network failure blocks the release), attest (D7). Permissions per job, least privilege: `contents: read`; publish jobs add `packages: write`, `id-token: write`, `attestations: write`. Renovate per D6 with the presets above, grouped minor and patch for npm and Go, `YTDLP_VERSION` and Deno as their own PRs.

**Tests first**: actionlint passes; `npx --yes renovate-config-validator` passes; `npx --yes renovate --platform=local --dry-run=full` (network allowed for this read-only run) proposes the expected updates, recorded in the report.

**Verify**: `just lint`.

**Out of scope**: pushing or publishing anything.

## Integration and review

The coordinator integrates T1–T3, updates the design (Container `/tmp` exec, healthcheck flag, compose hardening, smoke sources, Renovate approach), runs `just check` twice and on a clean clone, then `end-of-phase` with code, security and docs reviewers (no web change). Planned commits:

- `feat(docker): add the multi-arch image with a healthcheck`
- `feat(docker): add the compose example and smoke script`
- `ci(ci): build, smoke and publish the image`
- `chore(deps): configure renovate`

## Out of scope

Pushing to GitHub, creating the repository, publishing images (owner); README quickstart and docs (Phase 4).
