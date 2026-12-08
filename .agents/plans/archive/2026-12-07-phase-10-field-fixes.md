# Phase 10: Fixes from the first field report

| Field | Value |
| --- | --- |
| Design | [2026-12-06-yt-dlparr-design.md](../2026-12-06-yt-dlparr-design.md) |
| BASE | 929bbb33bd9118fa054fc70475fad54834561b62 |
| Date | 2026-12-07 |

## Goal

Fix what the first outside deployment of v0.1.0 (Unraid, a busy array) ran into, and make the next report easier to diagnose: the container no longer dies on a slow first start or logs three failures for one SIGTERM, saved files can follow a share's group-write convention, a SponsorBlock job's phase never goes backwards, the debug log gives a command a person can paste, and the Unraid notes match what Unraid does. Job owners are [Phase 11](../2026-12-07-phase-11-job-owners.md); blocking private addresses and an Unraid template are not planned (owner, 2026-12-07). Reviewed on 2026-12-07; the findings are applied.

## Done when

1. The image runs yt-dlp's onedir build; compose, `run-image.sh`, `smoke.sh` and CI mount `/tmp` `noexec`, and `just smoke --full` downloads real video and audio that way on both platforms.
2. Renovate updates `YTDLP_VERSION` and every yt-dlp checksum, and Deno's still, proven by a tooling test; the SBOM lists yt-dlp once at `YTDLP_VERSION`.
3. A SIGTERM during startup logs one `stopped during startup` line and exits 0, never `startup check failed` lines.
4. `YTDLPARR_UMASK` (default `022`) sets the mode of every file yt-dlparr publishes to a save folder (main file and NFO) and every folder it creates there; staging keeps `0755`.
5. A job with SponsorBlock on logs `job phase` as `postprocessing` then `saving` only, with no `downloading` line.
6. At `debug`, the `yt-dlp argv` line carries `command`: one line starting `yt-dlp`, shell-quoted, with the `--parse-metadata` rules intact.
7. README, deploy guide, CHANGELOG, implementation notes and the design are updated (T6).
8. `just check` passes twice and on a clean clone; `just smoke` and `just smoke --full` pass.

## Pinned versions

Researcher, 2026-12-07, real runs on `cc-debian13` by the Dockerfile's digest (arm64 native, amd64 emulated), `--read-only --cap-drop=ALL --security-opt no-new-privileges:true`, user 1000:1000:

| Item | Finding |
| --- | --- |
| yt-dlp | 2026.12.06, unchanged. `yt-dlp_linux.zip` (`a8ecb0d9…`) and `yt-dlp_linux_aarch64.zip` (`8e6009b3…`) are in `SHA2-256SUMS`, today's `YTDLP_SHA256_ZIP_AMD64`/`_ARM64`. |
| Layout | Entry executable `yt-dlp_linux` (amd64) or `yt-dlp_linux_aarch64` beside `_internal/`. A symlink `/usr/local/bin/yt-dlp` to it works; a copy of the executable alone fails (`Failed to load Python shared library`). Renaming it is untested, so we don't. |
| `/tmp` | Works with `/tmp` `noexec,size=16m` and with no `/tmp`: `--version`, `--list-impersonate-targets` (curl_cffi, libffi), a YouTube `--simulate` with Deno 2.9.8, curl_cffi impersonation. Nothing written to `/tmp`; `docker diff` shows writes only under `/data`. No `__pycache__`. One-file fails with `noexec` at any size. |
| Speed | `yt-dlp --version` in a container: onedir 0.145 s, one-file 0.37 s (arm64 median). |
| Size | Uncompressed about 100 MB vs 41 MB; gzip layer +0.6 MB per arch. |
| Bundled | Python 3.14.10, curl_cffi 0.17.0, yt-dlp-ejs 0.9.0, its own `libffi.so.6`, `libcrypto.so.3`, `_internal/THIRD_PARTY_LICENSES.txt`; needs only glibc 2.17+. |
| BuildKit | `COPY --from=<stage> <symlink>` fails when the target isn't in that stage; build the tree (`/out/opt/yt-dlp/…` and the `/out/usr/local/bin/yt-dlp` symlink) and `COPY --link --from=<stage> /out/ /`. Unzip, then `chmod -R a+rX,go-w`. |
| Unraid | dockerMan passes Extra Parameters verbatim; Unraid stops containers with its own timeout (Settings > Docker, default 10 s), which overrides `--stop-timeout`. Shares are `nobody:users`, files `0666`, folders `0777`. |
| PyInstaller | One-file makes a new `_MEI*` folder per run and leaves it when killed, so each SIGKILLed job leaked about 90 MiB of tmpfs; onedir has none. |

## Owner decisions

| # | Question | Decision |
| --- | --- | --- |
| D1 | Onedir | Yes (owner). |
| D2 | `/tmp` | `tmpfs: /tmp:noexec,nosuid,mode=1777,size=64m` everywhere: small and `noexec`, kept because FFmpeg or Deno may want scratch space (coordinator). |
| D3 | Checksum ARGs and licences | The zip digests move into `YTDLP_SHA256_AMD64`/`_ARM64`; `_ZIP_*` ARGs and Renovate matchStrings 4–5 go, so Deno's shared strings 1–2 keep matching. Final order: `YTDLP_VERSION`, `YTDLP_SHA256_AMD64`, `YTDLP_SHA256_ARM64`, `YTDLP_SHA256_TARBALL`. One `ytdlp` stage installs the zip and copies `LICENSE` (tarball) and `THIRD_PARTY_LICENSES.txt` (zip; the build fails without it); the `ytdlp-licences` stage goes (coordinator). |
| D4 | Startup | No parallel checks (onedir answers in 0.15 s); the 30 s per check stays. After `config.Check` and after `openStore`, a done context logs `stopped during startup` (info, `step`: `checks` or `store`) and returns 0; the store is closed first. Cancellation wins over check errors in the same run. The field log's `context canceled` lines prove a SIGTERM arrived mid-check; we don't guess its sender (coordinator). |
| D5 | `UMASK` | `YTDLPARR_UMASK`: three octal digits, or four with a leading `0` (`022`, `0002`); owner digit `0`. Published files get `0666 &^ umask` and folders created under a save folder `0777 &^ umask`, each by explicit `chmod`. Staging, `jobs.jsonl` and cookies keep their modes, so another account on a share can't swap a file before it's published. Existing folders keep theirs. The process umask is not changed. An empty env var keeps `022`; `--umask=` is refused. Logged as `config.umask=022` (owner chose the setting and default; scope from review). |
| D6 | Unraid advice | One Extra Parameters line (`--user 99:100 --read-only --tmpfs /tmp:noexec,nosuid,mode=1777,size=64m --cap-drop=ALL --security-opt no-new-privileges:true`), Settings > Docker stop timeout at least 15 s, and `YTDLPARR_UMASK=002` for group-writable files (`000` matches Unraid's own 0666/0777). |
| D7 | SponsorBlock before the download | Until the first download line, any post-processor keeps the phase `downloading`; its step still shows. A pre-download `SponsorBlock` `finished` doesn't mark the step done; the later `ModifyChapters` does (coordinator). |
| D8 | Debug command | The `yt-dlp argv` message stays; its `argv` attribute becomes `command`: `yt-dlp` then the argv without the sentinel `--progress-template` and `--print` flags, built from the raw argv with exact substitutions only (cookies path `<cookies>`, the URL through `RedactURL`, the proxy strings), each word POSIX-quoted. The URL query stays `<redacted>`; the docs say to paste the job's URL as the last word, and that the proxy and cookies aren't in it. `logattr.Argv` goes (coordinator). |

## Shared interfaces

- `YTDLPARR_UMASK`, `config.Config.Umask fs.FileMode` (T3). `files.Modes{File, Dir fs.FileMode}` and pure `files.ModesFor(umask fs.FileMode) Modes`, built in `internal/app/app.go`; a zero `Modes` means `0644`/`0755`, so existing constructors and tests keep working (T3).
- Log key `command` (`logattr.Command`, declared locally in `internal/ytdlp`) replacing `argv` (T5).
- Log message `stopped during startup` with `step` (T2).

## Tasks

### T1: Onedir yt-dlp in the image

**Files**: `docker/Dockerfile`, `docker/compose.yaml`, `.github/renovate.json` (matchStrings and the description), `.github/workflows/image.yaml`, `scripts/run-image.sh`, `scripts/smoke.sh`, `scripts/sbom.sh`, `scripts/test-tooling.sh`, `scripts/testdata/`.

**API**: [Container](../2026-12-06-yt-dlparr-design.md#container) and D1–D3. The `ytdlp` stage fetches the tarball and the arch's zip, `sha256sum -c` both, unzips to `/out/opt/yt-dlp`, symlinks `/out/usr/local/bin/yt-dlp`, writes the licences; the runtime copies `/out/` to `/` with `--link`. Every `/tmp` mount becomes D2's. Smoke runs `yt-dlp --version` under the read-only `noexec` run. `sbom.sh` adds yt-dlp only if Syft didn't list it, by name and version, so it appears once.

**Tests first**: a tooling test that runs each `matchStrings` regex from `renovate.json` with Node (`tools/`'s Node; JavaScript regexes, like Renovate) against the Dockerfile and asserts every yt-dlp and Deno digest ARG matches exactly once with the right `depName`; a tooling assertion that `/tmp:exec` appears in none of compose, `run-image.sh`, `smoke.sh` and `image.yaml`.

**Verify**: `scripts/test-tooling.sh`; `just image --platform linux/arm64 && just smoke && just smoke --full`, the same for `linux/amd64`; `scripts/sbom.sh` on the image with a `jq` check for exactly one `yt-dlp` at `YTDLP_VERSION`.

**Out of scope**: Deno and FFmpeg stages; the macOS one-file in `record-fixtures.sh`.

### T2: Stop quietly on SIGTERM during startup

**Files**: `internal/app/app.go`, `internal/app/app_test.go`, `internal/app/logging_test.go`, `internal/app/integration/`.

**API**: D4, [Logging](../2026-12-06-yt-dlparr-design.md#logging) Startup row. `config.Check` is unchanged.

**Tests first**: a `ToolVersion` fake that blocks until its context is done; cancelling the parent mid-check gives one `stopped during startup` record with `step=checks`, no `startup check failed`, exit 0; a tool that times out with the parent alive gives exactly one `startup check failed`; cancellation after `openStore` gives `step=store`, exit 0, the store closed.

**Verify**: `just test-unit && just test-integ`.

**Out of scope**: `internal/config`, the e2e fake, the healthcheck's timings.

### T3: `YTDLPARR_UMASK`

**Files**: `internal/config/config.go` and tests, `internal/files/publish.go` and tests, a new `internal/files/modes.go`, `internal/app/app.go` (wiring only), `README.md` settings row (after `YTDLPARR_STALL_TIMEOUT`, in `config.Usage` order).

**API**: D5, [Files and storage](../2026-12-06-yt-dlparr-design.md#files-and-storage), [Publish algorithm](../2026-12-06-yt-dlparr-design.md#publish-algorithm). `Publisher` takes `Modes`; the `chmod`s at `publish.go:129,316,368` use them, and the published NFO gets its mode from the same chmod. `show` prints `fmt.Sprintf("%03o", …)`. Stale `//nolint:gosec` reasons go (`nolintlint` refuses unused ones).

**Tests first**: parsing (`022`, `0002`, `000`, `077` accepted; `122`, `1022`, `22`, `8`, a leading space, `0o22`, `0022x` and `--umask=` refused, naming the setting; empty env keeps `022`); log value `022`; with `002`, a published main file (link and copy paths), its NFO and a template subfolder are `0664`/`0775`, which fails if only the `OpenFile` literal changes; staging stays `0755`; zero `Modes` gives `0644`/`0755`; README settings convention.

**Verify**: `just test-unit && just test-integ`; on the image, `-e YTDLPARR_UMASK=002` and `stat` from the debug sidecar.

**Out of scope**: staging, `sidecar.go`, chown, PUID/PGID.

### T4: SponsorBlock phase order

**Files**: `internal/ytdlp/progress.go`, `internal/ytdlp/progress_test.go`, `internal/ytdlp/ytdlptest/testdata/fixtures/synthetic-sponsorblock.jsonl` and the fixtures README's Synthetic table, `internal/jobs/steps_test.go`, `internal/jobs/integration/`.

**API**: D7, [Job](../2026-12-06-yt-dlparr-design.md#job) `phase` and [Progress](../2026-12-06-yt-dlparr-design.md#progress).

**Tests first**: tracker: `SponsorBlock` started and finished before the first download line leaves phase `downloading` with step `sponsorblock` while it runs, and not in `doneSteps`; a later `ModifyChapters` marks it. Manager (integration, through the fake): the synthetic fixture and the recorded `video.jsonl` each log `job phase` exactly `postprocessing`, `saving`. `TestStepsThroughAVideoJob` uses `ytdlp.Options{}`.

**Verify**: `just test-unit && just test-integ`.

**Out of scope**: `record-fixtures.sh`, web.

### T5: Pasteable debug command

**Files**: `internal/ytdlp/run.go`, `internal/ytdlp/run_test.go`, `internal/ytdlp/integration/run_test.go`, `internal/logattr/logattr.go`, `internal/app/integration/logging_test.go`, `internal/app/integration/meta_test.go`.

**API**: D8. Pure `shellQuote(words []string) string`: a word matching `^[A-Za-z0-9_./:=,@%+-]+$` stays bare, others are single-quoted with `'` as `'\''`.

**Tests first**: quoting table (space, `'`, `$`, `(`, newline, empty word); a default video job's command starts with the word `yt-dlp`, keeps `(?P<channel>_)` and has no `YTDLPARR_`; a cookies and proxy job's command has `--cookies=<cookies>`, a `<redacted>` query and no proxy; `TestPlantedSecretsNeverReachTheLog` passes.

**Verify**: `just test-unit && just test-integ`.

**Out of scope**: the `yt-dlp output` lines and their redaction; logging the URL query.

### T6: Docs

**Files**: `README.md` (`MAX_CONCURRENT` text, Built on's yt-dlp line, debug mention), `docs/how-to/deploy.md`, `CHANGELOG.md`, `docs/explanation/implementation-notes.md`.

**API**: deploy guide: D2's tmpfs and why; Unraid per D6; `YTDLPARR_UMASK` and that staging and existing folders keep their modes; the debug command per D8 (`YTDLPARR_LOG_FORMAT=json` and `jq -r .command`, replace the last word with the job's URL, proxy and cookies not included). Implementation notes: why onedir, why the umask keeps owner bits and spares staging. The coordinator updates the design from the reports: [Decisions](../2026-12-06-yt-dlparr-design.md#decisions) (Image, Licence, CI and release), [Versions and dependencies](../2026-12-06-yt-dlparr-design.md#versions-and-dependencies), [Configuration](../2026-12-06-yt-dlparr-design.md#configuration) (`UMASK`, `MAX_CONCURRENT`, the 30 s note), [Container](../2026-12-06-yt-dlparr-design.md#container) (Environment, Hardening, Size, Files written), [Files and storage](../2026-12-06-yt-dlparr-design.md#files-and-storage), [Publish algorithm](../2026-12-06-yt-dlparr-design.md#publish-algorithm), [Job](../2026-12-06-yt-dlparr-design.md#job), [Progress](../2026-12-06-yt-dlparr-design.md#progress), [Logging](../2026-12-06-yt-dlparr-design.md#logging), [Documentation](../2026-12-06-yt-dlparr-design.md#documentation), [Risks](../2026-12-06-yt-dlparr-design.md#risks).

**Tests first**: none (docs); the README settings convention test and markdownlint.

**Verify**: `just lint`; docs-reviewer.

**Out of scope**: an Unraid template; Phase 11's docs.

## Integration and review

T1, T2, T4 and T5 run in parallel; their files are disjoint (T4's fixture lives beside the fake but changes no shared file). T3 starts after T2 because both edit `internal/app/app.go`. T6 last, then the coordinator's design edits. Reviewers: code, security (image, modes, redaction), docs; no UI reviewer (no `web/` change). Commits: `fix(docker): ship yt-dlp's onedir build and a noexec tmp`, `fix(config): stop quietly when signalled during startup`, `feat(config): add YTDLPARR_UMASK for saved files`, `fix(ytdlp): keep the phase on downloading before the first download`, `feat(ytdlp): log the yt-dlp command ready to paste`, `docs(docs): update deploy notes for unraid and onedir`.

## Out of scope

Job owners (Phase 11); blocking private addresses; an Unraid template; parallel or configurable version checks; the healthcheck's timings; the process umask; the child's `TMPDIR`.
