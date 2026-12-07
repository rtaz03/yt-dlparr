# Phase 4: docs and v0.1.0

| Field | Value |
| --- | --- |
| Design | [2026-12-06-yt-dlparr-design.md](../2026-12-06-yt-dlparr-design.md) |
| BASE | 076294805f55df554d1c29820ffe4362aedebbdb |
| Date | 2026-12-06 |

## Goal

The [Phasing](../2026-12-06-yt-dlparr-design.md#phasing) row for Phase 4 and the [Documentation](../2026-12-06-yt-dlparr-design.md#documentation) section: the README, the deploy how-to, the job-flow explanation, licence notices and corresponding source for the image, and everything a `v0.1.0` release needs except pushing the tag (owner).

## Done when

1. Following the README quickstart in an empty folder on this host (with `YTDLPARR_IMAGE=yt-dlparr:local` standing in for the unpublished image) gives a working app that downloads a video into the mounted folder.
2. The image carries `/usr/share/licenses/yt-dlparr/` (our licence, generated third-party notices for the Go binary and the web bundle, yt-dlp's and Deno's licence files, `SOURCES`), and the UI links to the web notices.
3. The tag workflow attaches the corresponding source of the image's GPL packages and the notices to a draft GitHub release (written and linted; runs only on the owner's tag push).
4. A convention test proves the README's settings table matches `config.Usage`.
5. `just check` passes twice and on a clean clone; docs, code and security reviewers have no open blocking findings.

## Pinned versions

From the researcher on 2026-12-06. This is information, not legal advice.

| Item | Value | Pinned in |
| --- | --- | --- |
| `github.com/google/go-licenses/v2` | v2.0.1 | `tools/go.mod` |
| `rollup-plugin-license` | ^3.7.2 (dev) | `web/package.json` |
| yt-dlp licence files | `LICENSE`, `THIRD_PARTY_LICENSES.txt` at tag 2026.12.06 (commit `8e2116f51251506f0f041f089695a375b528ed4b`), SHA-256 checked | `Dockerfile` |
| Deno licence | `LICENSE.md` at v2.9.8, SHA-256 checked | `Dockerfile` |

Licences as shipped: Debian ffmpeg 7.1.6 is **GPL-2.0-or-later** (`--enable-gpl`, links x264 and x265); `yt-dlp_linux*` is **GPLv3+** as a combined work; Deno and tini MIT; Debian keeps every package's `/usr/share/doc/*/copyright` in the slim image; our Go dependencies are BSD-3-Clause, Apache-2.0 and MIT; the web bundle is MIT, ISC, Apache-2.0 and 0BSD (tslib), with the Geist fonts under OFL-1.1.

## Owner decisions

Owner away; each recommendation is applied and logged for the final report.

| # | Question | Decision |
| --- | --- | --- |
| D1 | GPLv2 source for Debian's GPL packages: ship it or make a written offer? | Ship it: the tag workflow runs `apt-get source` for every image package whose copyright file names a GPL licence and attaches a tarball to the draft release, so no personal 3-year offer is needed. `SOURCES` in the image also lists exact versions with snapshot.debian.org links. |
| D2 | Commit generated notices or build them? | Build them: the web notices come from `rollup-plugin-license` during `vite build` (embedded, served at `/third-party-notices.txt`); the Go notices from `go-licenses` in the Docker build. Nothing generated is committed, so nothing drifts. |
| D3 | Deno's embedded third-party code (V8, ICU, crates). | Ship Deno's `LICENSE.md` and a source link; a generated Deno crate list is out of scope and recorded as a known gap in the design's Risks. |
| D4 | Changelog. | `CHANGELOG.md` in Keep a Changelog form, one `0.1.0` entry written by hand from the phase plans; release notes reuse it. |
| D5 | Screenshot. | `docs/images/screenshot.png` from the ui-check `form-advanced-sponsorblock-1280` state, committed. |
| D6 | Tag. | The plan prepares everything and prints the exact commands; the owner creates and pushes `v0.1.0`. |

## Shared interfaces

- Image path `/usr/share/licenses/yt-dlparr/` with `LICENSE`, `THIRD_PARTY_NOTICES.go.txt`, `third-party-notices.web.txt`, `yt-dlp/LICENSE`, `yt-dlp/THIRD_PARTY_LICENSES.txt`, `deno/LICENSE.md`, `SOURCES` (T1 writes, T3 documents).
- Web notices served at `/third-party-notices.txt` (T1), linked from the UI header's version line as "Licences" (T1).
- Release asset names: `yt-dlparr-<version>-debian-sources.tar.gz`, `yt-dlparr-<version>-notices.tar.gz` (T2 writes, T3 documents).
- README settings table: a Markdown table whose first column lists every env var `config.Usage` prints, in the same order (T3 writes; T4's convention test reads).

## Tasks

T1, T2, T3 and T4 run in parallel on disjoint files.

### T1: Notices in the image and UI

**Files**: `Dockerfile`, `.dockerignore`, `tools/go.mod`/`go.sum` (go-licenses), `web/package.json` and lockfile, `web/vite.config.ts`, `web/src/components/header.tsx` and its test, `internal/httpapi/static.go` and its test (only if `/third-party-notices.txt` needs routing), `scripts/notices.sh` (local generation for checking).

**API**: as in Shared interfaces; the Docker build generates the Go notices with `go-licenses report` (template listing each module, version, licence and text) and copies the web notices from `dist`; fetches the yt-dlp and Deno licence files with checksums; writes `SOURCES` from `dpkg-query -W -f '${source:Package} ${source:Version}\n'` plus the yt-dlp and Deno tag URLs.

**Tests first**: web test that the header links to `/third-party-notices.txt`; build test that `dist/third-party-notices.txt` lists react and the Geist OFL text; image check (in `scripts/smoke.sh`'s PR checks) that each file under `/usr/share/licenses/yt-dlparr/` exists and is non-empty.

**Verify**: `just check`; `just image --platform linux/arm64`; `just smoke`.

**Out of scope**: release workflow, README.

### T2: Release workflow and changelog

**Files**: `.github/workflows/image.yaml` (a `release` job after `publish` on tags), `scripts/debian-sources.sh`, `CHANGELOG.md`, `scripts/test-tooling.sh` (tests for `debian-sources.sh`'s package selection).

**API**: `debian-sources.sh <image>` runs in a throwaway container from the runtime base with `deb-src` enabled, selects packages whose `/usr/share/doc/<pkg>/copyright` names a GPL licence, runs `apt-get source --download-only` for each at its exact version, and writes the tarball; the `release` job (`contents: write`; no environment of its own: it needs `publish`, which already waited for the `release` approval, so a tag needs one approval) creates a draft release with `CHANGELOG.md`'s entry as the body and attaches the source and notices tarballs. `CHANGELOG.md` `0.1.0` lists what v1 does.

**Tests first**: tooling tests for package selection from fixture copyright files; actionlint; a local run of `debian-sources.sh yt-dlparr:local` (network allowed) reporting the tarball size.

**Verify**: `just lint`, `just test-unit`.

**Out of scope**: creating tags or releases.

### T3: README

**Files**: `README.md`, `docs/images/screenshot.png`.

**API**: per the design's Documentation: pitch; screenshot; security warning on the first screen (no auth, reverse proxy, published ports bypass host firewalls, cookies, `YTDLPARR_ALLOWED_HOSTS`); quickstart with `compose.yaml` (download it, make folders owned by 1000:1000, `docker compose up -d`, open the page); the settings table per Shared interfaces; updating; legal note; "Built on" with corrected licences (FFmpeg GPL-2.0-or-later as built by Debian, yt-dlp GPLv3+ as shipped); the GPL notice pointing to the image's licences folder and the release's source tarball; development pointer to `AGENTS.md`; 0BSD.

**Tests first**: T4's settings-table test fails against the current README.

**Verify**: run the quickstart in a temp folder against `yt-dlparr:local` and download the Wikimedia smoke video through the UI or API; `just lint`.

**Out of scope**: `docs/`.

### T4: Docs pages and the README settings check

**Files**: `docs/how-to/deploy.md`, `docs/explanation/job-flow.md`, `internal/conventions/readme_test.go` and its `testdata/` fixture.

**API**: deploy how-to per the design (Compose on a NAS, uid 1000 folder ownership including Synology and Unraid notes, reverse proxy with auth, `ALLOWED_HOSTS`, updating by pulling, backups of `/data`); job-flow explanation with a Mermaid `sequenceDiagram` from POST through queue, yt-dlp, publish, SSE and browser download, plus a `stateDiagram-v2` of job states matching `internal/jobs`; the convention test compares the README settings table's first column with the env vars `config.Usage` prints, and catches a fixture README with a missing row.

**Tests first**: the convention test, failing on the current README.

**Verify**: `go test ./internal/conventions/`; `just lint`.

**Out of scope**: README content.

## Integration and review

The coordinator integrates, updates the design (Documentation, Risks: Legal with D1–D3), runs the quickstart check, `just check` twice and on a clean clone, then `end-of-phase` with docs, code, security and UI reviewers. Planned commits:

- `feat(docker): ship licence notices and source pointers in the image`
- `ci(ci): attach corresponding source and notices to tag releases`
- `docs(docs): write the readme, deploy guide and job flow`
- `test(docs): check the readme settings table against the config`

## Out of scope

Pushing, creating the GitHub repository, the `release` environment, tagging and publishing (owner).
