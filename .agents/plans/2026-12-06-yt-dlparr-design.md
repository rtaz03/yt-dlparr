# yt-dlparr design

## Purpose

yt-dlparr is a self-hosted web UI and Docker image around [yt-dlp](https://github.com/yt-dlp/yt-dlp). Paste a URL, pick a few options, get the file. Beyond running yt-dlp by hand it adds:

1. A form covering the common yt-dlp options, with the rarer ones behind "Advanced options".
2. Save folders: the operator can mount one folder for video and one for audio. A finished file can be published to the matching save folder (so Plex, Jellyfin or Navidrome picks it up), downloaded by the browser, or both. See [Files and storage](#files-and-storage).

We wrap yt-dlp as a subprocess and depend only on its command-line interface; we never fork, patch or vendor it.

## Non-goals (v1)

- Playlists and channels (v2). v1 downloads exactly one video per job and rejects playlist and channel URLs it can detect.
- Authentication and user accounts. Operators who expose the app beyond their LAN put a reverse proxy with auth in front.
- Per-job filename templates. Templates are operator-only env vars.
- A raw "extra arguments" field, or any yt-dlp flag outside the [Options](#options) table.
- Re-encoding (`--recode-video`). Quality and container are preferences, never a transcode.
- Separate subtitle files. Subtitles are embedded or not produced.
- Shared history across devices. Download history is per browser.
- Zip bundles, `--cookies-from-browser`, rate limiting, server-side rendering.
- Blocking private IP ranges (SSRF). See [Security](#security).
- Runtime yt-dlp self-update or a binary override. The image is the unit of release.

## Decisions

| Date | Topic | Decision and why |
| --- | --- | --- |
| 2026-12-06 | Frontend | Vite + React + TypeScript + Tailwind CSS v4 + shadcn/ui (Radix components copied into the repo, so we own them). Static build, no SSR. npm, Node 24 in `.nvmrc` and `engines`. |
| 2026-12-06 | Backend | Go (latest stable, pinned in `go.mod`), standard library `net/http` `ServeMux` patterns, JSON and SSE. One static binary embeds the UI. No RPC framework: only our UI calls the API. |
| 2026-12-06 | Running yt-dlp | Subprocess, argv from a typed allowlist ([Argv](#argv)): no shell, no user-supplied flags, `--flag=value`, `--` before the URL. |
| 2026-12-06 | Playlists | Deferred to v2: `--no-playlist`, one file per job, detectable playlist and channel URLs rejected with 400 "Playlists and channels aren't supported yet. Paste a single video's URL." |
| 2026-12-06 | Save and browser delivery | Two toggles, both on by default. "Download to browser" controls only the auto-download, in the tab that created the job (IDs kept in page memory, so a reload ends auto-download for jobs already running). With no save folder for the kind, both switches are hidden and the file goes to the browser. See [Files and storage](#files-and-storage). |
| 2026-12-06 | Name collisions | Never overwrite: suffix `Title (2).mp3` up to `(999)`, published atomically ([Publish algorithm](#publish-algorithm)). |
| 2026-12-06 | Filename templates | Operator-only env vars per kind, subfolders allowed, validated at startup, every final path containment-checked. No UI field: one template per library suits media servers. |
| 2026-12-06 | Video quality | A preference, never a hard cap or re-encode ([Options](#options)). |
| 2026-12-06 | Server state | A FIFO queue and a job map in memory, snapshotted to `<dataDir>/jobs.jsonl` ([Persistence](#persistence)) so queued, interrupted and finished-but-unexpired jobs survive a restart (image updates are the release model, so restarts are routine). Finished jobs are kept for `YTDLPARR_STAGING_TTL`. Behind a store interface (the manager sees records, not files). Standard library only, no database: the data is a few hundred records at most, and SQLite (pure-Go driver: +3.8 MB binary, 25 modules) adds nothing at that size and is unreliable on SMB/NFS, where a NAS user might put `/data`. Without a `/data` volume the snapshot is lost with the container and behaviour matches a memory-only server. Browser history stays per browser. |
| 2026-12-06 | History | Per browser, in IndexedDB via `idb-keyval`: records are small, keyed by job ID and listed in full, so Dexie's query layer isn't needed. Retry re-POSTs from the local record. |
| 2026-12-06 | IDs | UUID v4 from `crypto/rand`: path-safe, unguessable, no dependency. |
| 2026-12-06 | Output parsing | Sentinel-tagged `--print after_move:` and `--progress-template` lines, read from stdout and stderr, give the real final path and [Progress](#progress). |
| 2026-12-06 | Live updates | SSE: 15 s heartbeat, at most 2 progress events/s/job, bounded subscriber channels, deadline cleared via `http.ResponseController` and each frame setting a 30 s (2× ping) write deadline, so a client that stops reading is dropped; at most 64 open streams, else 503; client refetches `GET /api/jobs` on every (re)connect. |
| 2026-12-06 | Process lifecycle | `Setpgid`; cancel, timeout, stall and shutdown SIGTERM the group, SIGKILL after 5 s; tini is PID 1 to reap FFmpeg and Deno. |
| 2026-12-06 | Timeouts and retries | yt-dlp owns transient retries (`--retries`, `--fragment-retries`, `--extractor-retries`, `--file-access-retries`, with exponential `--retry-sleep` from 1 s to 30 s); the user owns the rest through Retry, which creates a new job. The server adds two bounds: the job timeout, and a stall timeout that fires when yt-dlp prints nothing for `YTDLPARR_STALL_TIMEOUT` (paused while a post-processor runs), because `--print` makes yt-dlp's own retries silent. A missing fragment fails the job (`--abort-on-unavailable-fragments`) rather than leaving a gap in the file. Every duration and retry count is defined once, named, in `config.Timings`; `internal/app` passes each into its package, and a convention test refuses `time.Second`-style literals in production Go outside `internal/config`. Only the job timeout, stall timeout, socket timeout, retries and staging TTL are settings: the rest are values nobody should need to tune, and a smaller surface. |
| 2026-12-06 | CSRF and DNS rebinding | JSON content type on writes, `http.CrossOriginProtection`, and a required `YTDLPARR_ALLOWED_HOSTS`: startup fails without it, and `*` accepts any host on purpose, so an operator turns DNS rebinding protection off knowingly rather than by default. Cheap protection without auth. |
| 2026-12-06 | Auth | None built in. The server holds no secrets worth a login: no accounts, no stored credentials, and cookies stay in each browser and reach the server only for one job. A reverse proxy with auth already does this well, and `docs/how-to/deploy.md` shows how. Radarr- and Sonarr-style "no auth for local addresses" is not copied, because the client IP can't be trusted behind a proxy or Docker's NAT. Compose listens on all interfaces like other arr-style apps; the README's first screen says to put a reverse proxy with auth in front beyond the LAN. |
| 2026-12-06 | Cookies | Kept per browser, not on the server. The user exports a `cookies.txt` from their own browser and loads it in the Sign-in tab, which stores it in IndexedDB. A job created with "Use cookies" carries it in the `POST /api/jobs` body. The server writes it to `<dataDir>/cookies/<jobId>.txt`, outside staging, for that one run and never stores, returns or logs it. This replaces an operator cookies file: one path, a stateless server, and each browser uses its own account (for example YouTube Premium). See [Cookies](#cookies). |
| 2026-12-06 | Image | `debian:trixie-slim` by digest; tini, CA certificates and FFmpeg's shared libraries from apt; a minimal LGPL FFmpeg built from the signed release tarball, pinned by SHA-256 (Debian's full `ffmpeg` was 169 MB of a 285 MB image, and FFmpeg-Builds assets are rolling and can't be checksum-pinned); yt-dlp and Deno release binaries with checksums. Non-root 1000:1000; amd64 and arm64 from `v0.1.0`. |
| 2026-12-06 | yt-dlp version | `ARG YTDLP_VERSION`, bumped by Renovate and shipped as a patch release. No runtime self-update or binary override: the image is the release. |
| 2026-12-06 | UI embedding | `web/embed.go` with `//go:embed all:dist` and a committed `web/dist/.gitkeep`, so Go builds on a clean clone; `ignore ./web/node_modules` in `go.mod`. |
| 2026-12-06 | CI and release | `check` on every push and PR; `edge` images on `main` (no `sha-<short>` tags: the digest and the `revision` label already identify a build, and per-commit tags pile up in the registry); SemVer, `major.minor` and `latest` on `v*` tags. A push builds both platforms once and pushes them by digest, smoke-tests that digest (`--full` on tags), then adds the tags with `imagetools create` and attests it, so the published image is the tested one; tag publishes run in the `release` environment (required reviewer) to `ghcr.io/rtaz03/yt-dlparr`. Tag builds skip the Actions build cache (`no-cache`, no `cache-from` or `cache-to`), so nothing a branch or PR run cached reaches a release. The `release` job writes an SPDX 2.3 SBOM per platform with `scripts/sbom.sh`: Syft (pinned in its own module, `tools/syft/go.mod`) scans the image, and the script adds yt-dlp, Deno and FFmpeg at the Dockerfile's pinned versions when Syft misses them (yt-dlp is a PyInstaller bundle and FFmpeg is built from source, so it misses both). Each SBOM is attached to the draft release and attested against the image digest with `actions/attest` (`sbom-path`). The Dockerfile's `# syntax=` frontend is pinned by digest. npm install scripts are off (`ignore-scripts=true` in `web/.npmrc` and `tools/.npmrc`): none of ours needs one (esbuild's postinstall only re-checks the binary its platform package holds, msw's copies a worker only when `msw.workerDirectory` is set, and fsevents ships prebuilt), and the Dockerfile's `npm ci` already ran with `--ignore-scripts`. |
| 2026-12-06 | Commits and hooks | One-line conventional commits with a required scope, no body (commitlint). Pre-commit: gitleaks, `just lint` and `just test-unit`. `just check` in CI and before a phase ends. |
| 2026-12-06 | API contract and server codegen | `api/openapi.yaml` (OpenAPI 3.1.1: the newest version both generators handle correctly; under 3.2.0 Orval mistypes the SSE `itemSchema` and oapi-codegen ignores it) is the source of truth for the HTTP contract. Spec rules: every value carries the tightest constraint that is true of it (`format`: `uuid`, `uri`, `date-time`, `int64`, `double`; `pattern`, `minLength`/`maxLength`, `minimum`/`maximum`, `minItems`/`maxItems`/`uniqueItems`, `enum`), and request objects set `additionalProperties: false`; the generated code does not enforce these, so the Go validator does, and a shared table of request examples (`api/testdata/requests.yaml`, each valid or invalid with the expected field; `fill` pads a string to a length, `schema: false` marks a cross-field rule only the server checks, `zod: false` a keyword Orval's zod output ignores, such as `uniqueItems`) is checked against the spec (`tools/cmd/speccheck`, tests only, kin-openapi with JSON Schema 2020-12 and a `uri` format check), the generated zod schema (`web/src/api/contract.test.ts`) and the server (`internal/httpapi/integration`, against the real manager: a valid case gets 201; an invalid case gets a 400 naming its field), so they cannot drift. Orval also generates zod schemas (`web/src/api/gen/zod/`, a second Orval target with strict request bodies so `additionalProperties: false` holds; zod 4); the form validates with them before submitting and shows the server's wording for the URL field, and the server stays the authority. An unknown property's field is its own name. Values the server defaults from Go zero values (such as `""` for an enum) are left out of the table, and SponsorBlock categories have no `minItems` because an empty list is valid while the mode is `off`; no YAML comments (the design holds the reasoning); a `description` only where it tells a client something the names and schema can't (a unit, a rule across fields, a non-obvious default), one short sentence, and response descriptions (required by OpenAPI) as terse as possible; nullable values as `type: [x, "null"]` or `oneOf: [$ref, {type: "null"}]`, never an inline `enum` containing `null` (oapi-codegen v2.9.0 bug); numbers with `format: double`. oapi-codegen v2.9.0 (runtime v1.10.0), run with `go -C tools tool`, generates the models and the strict server (`std-http-server` routing on `net/http.ServeMux` patterns, typed request and response objects including RFC 9457 problems). The file endpoint and SSE, which strict mode can't express (`http.ServeContent`, `http.ResponseController`), are plain `(w, r)` methods on the same server type that override the strict wrapper. The generator's request, response and binding error hooks return RFC 9457 problems (its defaults are plain text): a body that can't be decoded is a 400 (413 past the body limit), a response error a logged 500, and a path parameter that isn't a UUID a 404 on every route, `DELETE` included. The generated decoder ignores unknown members and matches names case-insensitively, so `POST /api/jobs` first checks the body itself: members must match the generated types' JSON names exactly (an unknown one is a field error "Unknown field." under its own name, at either level), every value must have its schema's JSON type (`null` included: "Must be a string.", "Must be true or false.", "Must be a whole number.", "Must be a list.", "Must be an object."), and only then does the strict handler decode it. Orval's output lives in `web/src/api/gen/`, excluded from Biome lint but formatted; SSE events are spec schemas consumed by hand-written code on both sides. The owner accepts the generated code's runtime modules in the binary: `github.com/oapi-codegen/runtime`, `github.com/google/uuid` and `github.com/apapsch/go-jsonmerge/v2`. On the web side Orval (`client: 'fetch'`, no runtime dependencies) generates the typed client from the same spec for the `info` and `jobs` tags (probes are for orchestrators); every call goes through a hand-written fetch mutator (`web/src/api/fetch.ts`) that reads non-JSON error bodies without throwing and turns network failures into a `NetworkError` with a user message, and `web/src/api/client.ts` turns non-2xx results into a `ProblemError`. Both generators and the OpenAPI version are pinned at the latest releases that work together (verified per phase by the researcher). Go generation runs only through `//go:generate` directives beside the generated files; `just generate` runs `go generate ./...` and then Orval. Generated code is committed, and `just lint` fails on a diff. `httpapi` maps generated types to the domain types (`ytdlp.Options`, `jobs.Job`), with a test that every generated field is mapped. |
| 2026-12-06 | Operation policy | Per-route transport rules live in the spec as the `x-ytdlparr-policy` vendor extension ([Operation policy](#operation-policy)), enforced by one middleware from a generated table. Standard OpenAPI fields are used where they exist: `requestBody.content` for content types, and `security` with scopes if auth arrives. |
| 2026-12-06 | Probes, info and errors | `/livez` and `/readyz` in the Kubernetes style (which deprecated `/healthz`), plain text with `?verbose`; the expired IETF `application/health+json` draft was considered and not used. `/api/info` reports capabilities and versions only; no config endpoint, because config dumps (such as Spring Boot Actuator's `/env`) leak paths and settings and this app has no auth. Errors use RFC 9457 problem details. Phase 3's Docker `HEALTHCHECK` runs `yt-dlparr --healthcheck`, which calls `/readyz` (so a full disk or an unwritable folder shows as unhealthy), since the image has no curl. |
| 2026-12-06 | Dependency injection | Each package receives its dependencies through constructor arguments or a `Deps` struct and declares, in its own package, the small interfaces it relies on; producers return concrete types. `internal/app` is the only place that wires concrete types together, and only `cmd/` imports it. This keeps packages testable with small fakes and free of import cycles. |
| 2026-12-06 | Go test library | `github.com/stretchr/testify` in tests only (`require` for preconditions and fatal checks, `assert` for the rest) and `go.uber.org/goleak` (leak checks in `TestMain`), both in tests only; neither ships in the binary. Production code stays on the standard library. Considered and rejected: cobra (one command, no subcommands), viper (no config file; its case-folding and key registration fight per-setting validation), OpenTelemetry (no collector in a typical home deployment; `slog` and job errors cover v1). |
| 2026-12-06 | Licence | 0BSD for yt-dlparr's own code: the most permissive OSI-approved licence (no attribution required), without the Unlicense's public-domain doubts in some jurisdictions. The README's "Built on" section credits yt-dlp, FFmpeg, Deno, tini, Go and the UI libraries with their licences, and states that the image's components keep theirs (the `yt-dlp_linux` binary is GPLv3+ as shipped). |
| 2026-12-06 | Repo process | `AGENTS.md` plus [agents and skills](#agents-and-skills) in `.agents/`; this living design plus disposable phase plans; git is the history. |

## Alternatives considered

- **No framework.** Hand-built selects, collapsibles and toasts cost more than React; shadcn needs React.
- **Node or Python backend.** Adds a runtime to the image; importing yt-dlp as a Python library couples us to internals that change without notice.
- **Streaming to the browser (`-o -`).** Breaks merging and post-processing, including all audio extraction, and conflicts with saving.
- **Raw "extra arguments" field.** Remote code execution through `--exec`, config and plugin options. Not planned.
- **Letting yt-dlp move files (`-P home:<saveDir>`).** Less code, but the move isn't atomic for media-server scanners and we lose collision control.
- **Polling instead of SSE.** Simpler, but SSE with refetch-on-reconnect is a small amount of code and avoids 1 s polling from every tab.
- **Operator cookies file (`YTDLPARR_COOKIES_FILE`) or a server-stored upload.** Rejected for per-browser cookies: a shared server-side jar lets anyone on the LAN download as its owner (and replace it, for an upload), and an upload needs a persistent `/data`.
- **Logging in to YouTube from a popup.** Impossible: browsers don't let one site read another's cookies, and yt-dlp's YouTube OAuth login was removed because YouTube blocked it.
- **Server-side SQLite history.** Rejected: history is per browser; the server keeps only the jobs it still holds (see [Persistence](#persistence)).
- **Memory-only jobs.** Rejected: every image update would cancel the queue and delete staged files waiting for download.
- **JSONL append-only log.** Rejected for a whole-file snapshot: a log needs compaction and torn-line recovery, which a few hundred records don't justify.
- **Automatic retries with backoff** (as in River), or Go-side reruns of a failed yt-dlp. yt-dlp already retries transient network errors itself, and what is left is mostly permanent (removed, private, region-locked); the user retries from history, which creates a new job.
- **More yt-dlp settings** (`FRAGMENT_RETRIES`, `RETRY_SLEEP`, `CONCURRENT_FRAGMENTS` as env vars) or per-job network options. A larger surface for values nobody tunes; per-job options would let one user hog slots or aim a proxy elsewhere.
- **`--no-quiet`** to show yt-dlp's retry warnings while a download looks stuck. Not adopted; it is the next step if users find stalls confusing.
- **Priorities, several queues, pausing.** One FIFO queue of a single user's downloads needs none of them.
- **Server-side unique jobs.** The UI disables Submit while a request is in flight and hints when the same URL and kind is already active; deliberate duplicates stay possible.
- **Retention per terminal state.** One `STAGING_TTL`; browser history keeps failures.
- **Per-attempt error history.** Only the final run produces an error; interruptions are counted, not described.
- **Orval's react-query or SWR hooks** in place of the plain fetch client. They would save 20 to 40 lines, but the jobs list is driven by SSE, not polling or cache invalidation, and they add about 13 KB gzip. Revisit if several polled read endpoints appear.
- **Thumbnails on job cards or in the form.** The card would load images from the video site (or a proxy we'd have to write), which leaks each viewer's IP to third parties and needs `img-src` widened to every site's image hosts. Title, channel and duration identify a download well enough.
- **linuxserver-style `PUID`/`PGID` with a root entrypoint.** Docker's `user:` key needs no root step; it doesn't chown volumes, so the README covers folder permissions.

## Versions and dependencies

Latest stable at scaffold time, pinned in `go.mod`, `package-lock.json` and the Dockerfile; the researcher agent checks versions before a phase plan pins them.

- Go (latest stable: 1.27 at scaffold time; at least 1.25 for the `ignore` directive and `http.CrossOriginProtection`), Node 24, React, Vite, Tailwind CSS v4, shadcn/ui CLI, Biome, Vitest, Testing Library, `idb-keyval`. Playwright (browser e2e and the `ui-check` skill) and axe-core are dev-only.
- Go modules: production code uses the standard library plus the generated API's runtime (`oapi-codegen/runtime`, `google/uuid`, `go-jsonmerge`); anything else needs a phase plan's justification. Go tools (oapi-codegen, kin-openapi, `policygen`) live in a separate module, `tools/go.mod`, run with `go -C tools tool <tool>`; the main `go.mod` lists only what the code imports. Tests use `github.com/stretchr/testify` and `go.uber.org/goleak` (test-only: `goleak.VerifyTestMain` in the unit and integration packages of `jobs`, `httpapi`, `jobstore`, `ytdlp` and `app`; depguard refuses it outside tests, and it never enters the binary).
- Image: `debian:trixie-slim` by digest; `tini`, `ca-certificates`, `libmp3lame0`, `libopus0`, `libxml2` and `libssl3t64` from apt (84 packages with the base); FFmpeg 9.1 from `ffmpeg-9.1.tar.xz`, pinned by SHA-256 and checked in every build against its signature by FFmpeg's release key, committed as `docker/ffmpeg/ffmpeg-devel.asc`; builders `golang:1.27.4-trixie` and `node:24.23.0-trixie-slim` by digest; yt-dlp (`yt-dlp_linux`, `yt-dlp_linux_aarch64`) and Deno 2.x pinned by version and per-arch SHA-256 ARGs, which Renovate updates from the release checksum files.
- Dev tools (in `tools/`): commitlint, markdownlint-cli2 and Biome (npm, `tools/package.json`); oapi-codegen, `policygen`, govulncheck and gitleaks (Go, `tools/go.mod`, a separate module, run with `go -C tools tool`); Syft in its own module, `tools/syft/go.mod` (`go -C tools/syft tool syft`, release job only), to keep its large dependency graph apart; actionlint in its own module, `tools/actionlint/go.mod` (`go -C tools/actionlint tool actionlint`), because it pins `go.yaml.in/yaml/v4` at `v4.0.0-rc.3`, which conflicts with the `v4.0.0` that kin-openapi and oapi-codegen need; golangci-lint (pinned binary, as its maintainers recommend) and shellcheck checked by `scripts/setup.sh`. The conventions tests parse YAML with `go.yaml.in/yaml/v3` (already in the graph through testify): an approved test-only dependency of the root module that never enters the binary (the conventions binary-dependency check enforces this).

## Repository layout

| Path | Contents |
| --- | --- |
| `cmd/yt-dlparr/` | `main.go`, a thin main: reads the environment and signals and calls `app.Run`. |
| `internal/app/` | Loads config, runs startup checks, opens the job store, sweeps, wires and serves; only `cmd/` imports it. `integration/` holds in-process lifecycle tests. |
| `internal/config/` | Flags and env vars, validation, startup checks. |
| `internal/ytdlp/` | Option types and validation, argv builder, line parser, process runner. `testdata/`: fake binary and recorded fixtures. |
| `internal/jobs/` | In-memory job map, queue, worker pool, state machine, TTL expiry, event broadcaster. |
| `internal/jobstore/` | Job stores (`Memory`, `JSONL`) and their conformance suite, `jobstoretest`. |
| `internal/cookies/` | Cookie validation and the per-job cookie files (imports only `pathsafe`). |
| `internal/files/` | Staging folders, publish algorithm, symlink-resolving containment checks, TTL and orphan sweeps. |
| `internal/pathsafe/` | Leaf package, standard library only: `Join` puts one name under a folder and refuses anything that would escape it; `Within` is the lexical containment check `files` and `config` share. |
| `internal/httpapi/` | Strict-server handlers, policy middleware (security, limits), problems, probes, SSE, file serving, static UI with SPA fallback; `integration/` tests. |
| `internal/httpapi/api/` | Generated server types and the policy table (`*.gen.go`) with `generate.go`. |
| `internal/testutil/` | Helpers shared by tests across packages (`SyncBuffer`); production code never imports it. |
| `internal/conventions/` | Convention checks as tests, with `testdata/` fixtures they must catch. |
| `api/` | `openapi.yaml`, the HTTP contract; `testdata/requests.yaml`, the shared request examples. |
| `e2e/`, `web/e2e/` | E2E tests against the built binary: Go tests of what only a real process shows (startup with the real tool lookup, SIGTERM, restart recovery) and Playwright journeys. In-process lifecycle tests live in `internal/app/integration/`. |
| `web/` | Vite app (including the IndexedDB history module); `web/embed.go` embeds `web/dist` as package `web`. `public/` holds the committed icons, `manifest.webmanifest` and `og-image.png`, which `scripts/icons.sh` renders from `scripts/render-icons.ts` with Playwright's Chromium. |
| `docker/` | `Dockerfile`, its allowlist `Dockerfile.dockerignore` (BuildKit reads `<Dockerfile>.dockerignore` beside it; the build context is the repo root) and `compose.yaml`, the example deployment. `ffmpeg/`: `check.sh`, `capabilities.txt` and `fixtures/`, the FFmpeg checks the build runs, and `verify-signature.sh` with FFmpeg's release key `ffmpeg-devel.asc`. |
| `.github/` | `workflows/` (`check.yaml` and `image.yaml`), `renovate.json` (Renovate's config) and `ISSUE_TEMPLATE/` (`bug.yml`, `feature.yml` and `config.yml`, which turns off blank issues and links the security policy; GitHub documents these names with `.yml`, so the `.yaml` convention exempts this folder). |
| `docs/` | `how-to/deploy.md`, `how-to/release.md`, `explanation/job-flow.md`. |
| `CONTRIBUTING.md`, `SECURITY.md`, `CHANGELOG.md` | The human contributor guide, the security policy, and the Keep a Changelog history the release notes come from. |
| `AGENTS.md`, `.agents/` | Agent entry point; `.agents/agents/`, `.agents/skills/`, `.agents/plans/` (the design and the current phase plan; finished plans in `archive/`). |
| `.claude/` | `CLAUDE.md` containing only `@../AGENTS.md`; `agents` and `skills` are symlinks into `.agents/`. |
| `scripts/`, `tools/`, `.githooks/`, `justfile` | Dev tooling, including `record-fixtures.sh`, `image.sh`, `run-image.sh`, `smoke.sh`, `pin-ffmpeg.sh` and `ffmpeg-fixtures.sh`; `scripts/testdata/` holds the fixtures the tooling tests plant. |

## Contracts

### Configuration

Flags, then env vars, then defaults; no config file. A save folder may not equal, contain or sit inside the data folder (checked after resolving symlinks, reported with the other setting errors). `MAX_QUEUED` is 1–100000. `JOB_TIMEOUT` and `STAGING_TTL` are Go durations (`90m`, `6h`) above zero; so are `SOCKET_TIMEOUT` (1 s to 10 m) and `STALL_TIMEOUT` (1 m up to `JOB_TIMEOUT`, and more than `(RETRIES + 1) × (SOCKET_TIMEOUT + 30 s)`, the longest yt-dlp's silent retries of one request can take); when `STALL_TIMEOUT` is unset and `JOB_TIMEOUT` is at most its `10m` default, the stall timer is off (`0`), because the job timeout already bounds the job, and neither check applies). yt-dlp gets seconds, written by `strconv.FormatFloat(d.Seconds(), 'f', -1, 64)` (`1.5`, never an exponent). `MIN_FREE_SPACE` is a whole number with an optional `B`, `KB`, `MB`, `GB`, `TB`, `KiB`, `MiB`, `GiB` or `TiB`; a bare number is bytes and `0` turns the check off. Each flag is the env var without `YTDLPARR_`, lowercased, `_` as `-` (`--video-dir`). The image passes `-X main.version` and `-X main.commit`; `/api/info` uses the build's commit when set, else the VCS revision.

| Env var | Default | Meaning |
| --- | --- | --- |
| `YTDLPARR_PORT` | `8080` | HTTP port, on all interfaces. |
| `YTDLPARR_VIDEO_DIR` | unset | Save folder for video. Unset disables saving video. |
| `YTDLPARR_AUDIO_DIR` | unset | Save folder for audio. Unset disables saving audio. |
| `YTDLPARR_DATA_DIR` | `/data` | The job snapshot (`jobs.jsonl`), staging folders and the yt-dlp and Deno caches. Mount a volume for jobs to survive restarts; without one it is ephemeral and still works. |
| `YTDLPARR_VIDEO_TEMPLATE` | `%(title)s [%(id)s].%(ext)s` | yt-dlp output template for video, relative to the save folder. |
| `YTDLPARR_AUDIO_TEMPLATE` | `%(title)s [%(id)s].%(ext)s` | Same, for audio. |
| `YTDLPARR_RESTRICT_FILENAMES` | `false` | Pass `--restrict-filenames` (ASCII, no spaces). |
| `YTDLPARR_MAX_CONCURRENT` | `2` | Jobs running at once. Each unpacks yt-dlp into `/tmp` (about 90 MiB), so the tmpfs needs about 100 MiB per job plus 100 MiB. |
| `YTDLPARR_MAX_QUEUED` | `50` | Queued jobs before `POST /api/jobs` returns 429. |
| `YTDLPARR_MAX_JOBS` | 10 × `MAX_QUEUED` | Jobs held in memory and `jobs.jsonl`, terminal ones included; at least `MAX_QUEUED` + `MAX_CONCURRENT` (else startup fails), at most 10,000,000. When it is full, `Create` drops the terminal job that finished first (ties by ID), with its staging folder and a `job-removed` event, as expiry would; only when every held job is queued or running is the create refused (429, "The server is holding too many active jobs. Try again when some have finished."). Without it a client looping create and cancel grows memory, the snapshot and `GET /api/jobs` until `STAGING_TTL`. |
| `YTDLPARR_JOB_TIMEOUT` | `6h` | Running time after which a job is killed and fails (`errorCode: timeout`) with "The download timed out." |
| `YTDLPARR_STAGING_TTL` | `24h` | How long a finished job, and its unsaved file, stay on the server. |
| `YTDLPARR_MIN_FREE_SPACE` | `1GiB` | New jobs are refused (507) when the data folder or the kind's save folder has less free space. |
| `YTDLPARR_MAX_FILESIZE` | unset | Passed as `--max-filesize=<v>`; pattern `^\d+[KMG]?$`. |
| `YTDLPARR_STALL_TIMEOUT` | `10m` | Time without any yt-dlp output line, on either stream, after which a job is killed and fails (`errorCode: stalled`) with "The download stopped making progress." The timer starts with the run, restarts on every line and pauses from a `YTDLPARR_PP` `started` line to its `finished` line, since FFmpeg is silent and the job timeout bounds it. It uses the manager's injected `AfterFunc`. |
| `YTDLPARR_SOCKET_TIMEOUT` | `20s` | Passed as `--socket-timeout=<seconds>`. |
| `YTDLPARR_RETRIES` | `10` | 0–100, passed as both `--retries` and `--fragment-retries`. |
| `YTDLPARR_LIMIT_RATE` | unset | Passed as `--limit-rate=<v>`; pattern `^\d+[KMG]?$`, like `MAX_FILESIZE`. |
| `YTDLPARR_PROXY` | unset | An `http`, `https`, `socks4`, `socks4a`, `socks5` or `socks5h` URL with a host and no path, query or whitespace. The runner passes it in the child's environment as `http_proxy`, `https_proxy` and `all_proxy` and their uppercase forms (yt-dlp reads them through Python's `getproxies`, preferring lowercase; FFmpeg reads only `http_proxy`), never in the argv, where any host user could read it in `ps`; and the argv adds `--downloader=native` ([Argv](#argv)). A secret, since it may carry a password: `config.Secret` prints and logs as `<redacted>`, a parse error never quotes it, and the runner replaces the URL, its password and its percent-decoded password with `<redacted>` in yt-dlp's output lines before they reach the log or `error`. Never in `/api/info` or events. For `docker inspect`, keep it in a Compose `env_file` with mode `0600` (deploy how-to). |
| `YTDLPARR_ALLOWED_HOSTS` | required | Comma-separated `Host` values (with or without port) accepted, or `*` alone for any host. Empty or unset fails startup (exit 2) with the user message "Set YTDLPARR_ALLOWED_HOSTS to the host names browsers use to reach yt-dlparr, such as nas.local:8080, or to * to accept any host." (`config.UserError`, logged without a setting prefix). The middleware accepts nothing when the list is empty. |
| `YTDLPARR_LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error` (case-insensitive), the `slog` level. `main` builds the handler on a `slog.LevelVar` that `app.Run` sets once the config loads, so config errors log at the default. At `debug` the runner logs each untagged yt-dlp line (`msg="yt-dlp output"`, with `pid` and `line`), except the `WARNING: skipping cookie file entry` lines it also keeps out of `error`, which quote cookie text. |

`main` logs with `slog`'s text handler to stderr at `YTDLPARR_LOG_LEVEL`, one line per problem. Startup fails, naming the setting (exit 2 for settings that don't parse, 1 for failed checks), unless: folders exist and are writable (probe file); templates are relative, have no `..` segment or `type:` prefix, and end in `.%(ext)s`; values parse; `yt-dlp`, `ffmpeg` and `deno` are found on `PATH` (there is no binary override setting) and report versions (`/api/info` shows the first word of each first line that starts with a digit, else the whole line). Each version command gets 30 s, because the one-file yt-dlp unpacks itself on its first run.

Fixed values, named defaults in `config.Timings` beside the settings above and not settable: kill grace 5 s, shutdown budget 9 s, HTTP server timeouts ([Security](#security)), SSE ping 15 s, `Retry-After` 5 s, the web's event stream reconnect delay 3 s (sent as `/api/info`'s `eventsRetryMs`), progress throttle 500 ms, expiry sweep every minute, folder check every 30 s, healthcheck 3 s, version check 30 s, crash attempts 3, extractor and file-access retries 3, retry sleep 1 s doubling to 30 s, concurrent fragments 1. The healthcheck runs before the config loads and uses the named default.

### Container

| Item | Value |
| --- | --- |
| Port | 8080 |
| Volumes | Save folders such as `/media/video` and `/media/audio`, and `/data` (recommended; the compose example mounts it so jobs survive restarts and image updates). |
| User | 1000:1000, numeric, never root, no entrypoint script; `/data` is created owned by it. Host folders must be writable by the uid the container runs as. The compose example's `user: "${PUID:-1000}:${PGID:-1000}"` lets Compose interpolate `PUID`/`PGID` from the shell or a `.env` file; the image never reads them, so under `environment:` they do nothing. `HOME`, `XDG_CACHE_HOME` and `DENO_DIR` are set in the image because a nameless uid has no passwd home (Deno fails without `DENO_DIR`). |
| PID 1 | `tini -- yt-dlparr` |
| Environment | `HOME=/data/home`, `XDG_CACHE_HOME=/data/cache`, `DENO_DIR=/data/deno`, `LANG=C.UTF-8`; `/tmp` writable and executable (the one-file yt-dlp extracts and runs its libraries there; a default `noexec` tmpfs fails). |
| Data volume | With a read-only root (the compose example), `/data` must be a mounted volume; the image declares no `VOLUME`. |
| Healthcheck | `yt-dlparr --healthcheck`: GET `127.0.0.1:<port>/readyz` (port from `--port`, then `YTDLPARR_PORT`, then 8080), 3 s timeout, exit 0 or 1; the port must be plain digits 1–65535; runs before config validation, so it works with any settings. |
| Stopping | SIGTERM through tini; the server takes up to 9 s, so the compose example sets `stop_grace_period: 15s`. |
| Hardening | Compose: `read_only`, `tmpfs: /tmp:exec,mode=1777,size=512m` (about 90 MiB per running job), `cap_drop: [ALL]`, `no-new-privileges`. The image strips setuid and setgid bits, so a plain `docker run` gains no privileges either. |
| Build | Multi-stage: web and server build on `$BUILDPLATFORM` (Go cross-compiles); yt-dlp, Deno and the FFmpeg tarball are fetched in separate stages and checked with `sha256sum -c`; the FFmpeg stage also fetches the tarball's `.asc` and runs `docker/ffmpeg/verify-signature.sh`, which checks the committed `ffmpeg-devel.asc` against its pinned SHA-256, verifies with gpg in a throwaway home and accepts only `GOODSIG` plus a `VALIDSIG` whose primary fingerprint is `FCF986EA15E6E293A5644F10B4322F04D67658D8` (`scripts/pin-ffmpeg.sh` and the release job run the same script); FFmpeg cross-compiles on `$BUILDPLATFORM` with `crossbuild-essential-$TARGETARCH` and the target's `-dev` packages (no emulated compile); an `ffmpeg-checked` stage on the target runs `docker/ffmpeg/check.sh` (below), including a `readelf` check (binutils in that stage only) that `ffmpeg` and `ffprobe` are PIE with `BIND_NOW` and a non-executable `GNU_STACK`, and the runtime copies FFmpeg only from it, so a failed check fails the build; the runtime is `debian:trixie-slim` by digest. `VERSION` and `COMMIT` are declared at their first use so a new commit doesn't bust the apt cache. `docker buildx build --check` with `check=error=true` runs before every build. |
| FFmpeg | 9.1, LGPL-2.1-or-later: `--toolchain=hardened --disable-autodetect --disable-everything`, then only the protocols, formats, codecs, parsers, bitstream filters and filters yt-dlp uses for our Options (the configure line is in the Dockerfile and `SOURCES`; `docker/ffmpeg/capabilities.txt` lists the 116 components it yields). libav* are static in `ffmpeg` and `ffprobe`; LAME, Opus, libxml2 (live DASH), OpenSSL (TLS, which FFmpeg 9.1 verifies by default) and zlib are Debian's shared libraries. Inputs and outputs: H.264, HEVC, VP9 and AV1 by copy; AAC, Opus, Vorbis, MP3, FLAC, ALAC, AC-3, E-AC-3 and PCM decoded; MP3, AAC, Opus, FLAC and WAV encoded; mp4, m4a, mkv, webm, ogg, opus, mp3, flac, wav, adts and mpegts muxed; WebVTT, SRT and ASS to `mov_text`; WebP, PNG, JPEG and GIF thumbnails. Dropped against Debian's build: RTMP, WMA and ASF, MPEG-2 and MPEG-4 Part 2 video, and every video encoder except PNG (for thumbnails), so a source that needs one of these fails its post-processing with yt-dlp's error. Security fixes are ours to take: Renovate proposes each FFmpeg release (see Tooling). |
| Size | Compressed, per layer, arm64 / amd64 (`docker save`, 2026-12-06): Debian base 30.2 / 29.8 MB, apt packages 9.0 / 8.7, FFmpeg 7.8 / 7.7, Deno 41.8 / 43.1, yt-dlp 40.4 / 40.8, yt-dlparr 3.6 / 4.0, notices 0.1; total 132.9 / 134.2 MB (285.4 / 292.4 MB with Debian's `ffmpeg`). |
| Files written | umask `022` (`0644`/`0755`), readable by a media server running as another uid. |
| Platforms | `linux/amd64`, `linux/arm64` |

### HTTP API

Request and response bodies are JSON except file downloads and SSE. Errors are [RFC 9457](https://www.rfc-editor.org/rfc/rfc9457) problem details with `Content-Type: application/problem+json`: `{"type", "title", "status", "detail"}`. `type` is `about:blank` (with `title` the status phrase) unless the error has its own meaning, which gets a relative URI under `/problems/` (`/problems/missing` for the file endpoint's 410). Validation errors (400) add the extension member `"fields": {"<field>": "<message>"}` with every invalid field, keyed by JSON name; a body that isn't a JSON object (malformed, empty, `null`, an array) is a 400 without `fields`. Every response carries the security headers in [Security](#security), and every `/api/` response except the event stream adds `Cache-Control: no-store`, so job URLs, titles and paths stay out of browser and proxy caches; a 503 problem carries `Retry-After: 5`. `detail` is plain language for the user and never contains cookie text. Request bodies are capped at 16 KiB, except `POST /api/jobs` at 256 KiB because it may carry cookies.

| Method and path | Purpose | Notable statuses |
| --- | --- | --- |
| `GET /api/info` | Capabilities and versions, for the UI: `{"version", "commit", "goVersion", "tools": {"ytDlp", "ffmpeg", "deno"}, "saveFolders": {"video", "audio"}}`, each folder a path or null. `limits`: `{"maxFilesize", "maxQueued"}`, the size a string or null. `eventsRetryMs`: how long the page waits before opening a new event stream after the browser gives up on one (it uses 3000 until info answers). Never the full configuration: there is no config endpoint. | |
| `POST /api/jobs` | Create a job from `{url, options, cookies?}` ([Cookies](#cookies)). Returns the job, which never includes cookies. Retry uses this too. | 201, 400, 429 queue full or every held job active (`MAX_JOBS`), 507 low disk |
| `GET /api/jobs` | Every job the server still holds (active and recently finished, from all clients), newest first (ties by ID descending). No pagination. | |
| `GET /api/jobs/{jobId}` | One job. | 404 |
| `POST /api/jobs/{jobId}/cancel` | Cancel a `queued` or `running` job. | 200, 404, 409 otherwise ("Only a queued or running job can be cancelled.") |
| `DELETE /api/jobs/{jobId}` | Drop a finished job early; deletes its staging folder, never a saved file. Idempotent: an unknown or already deleted ID is a no-op 204, so the response never tells whether the job existed. | 204, 404 if the ID isn't a UUID (as on every `/api/jobs/{jobId}` route), 409 if not terminal |
| `GET /api/jobs/{jobId}/files/{fileId}` | The file via `http.ServeContent` (Range for free) as `application/octet-stream`, `Content-Disposition: attachment; filename="<ASCII fallback>"; filename*=UTF-8''<RFC 5987 encoding>` (the fallback turns non-ASCII, control characters, `"` and `\` into `_`). The handler re-checks containment: the path must resolve inside the job's own staging folder or a save folder and is opened with `os.OpenInRoot` on that folder. At most 64 downloads run at once; each write moves the write deadline 60 s on (`WriteTimeout`), so a reader that stalls for a minute is dropped, and the read deadline is cleared. | 503 past 64 open downloads; 404 once the job is forgotten (or the IDs aren't UUIDs); 410 with type `/problems/missing` (title "File missing") if a saved file was moved or deleted, or the path fails the re-check |
| `GET /api/events` | SSE stream ([Events](#events)). | 503 past 64 open streams |
| `GET /livez` | Liveness (Kubernetes style): `200` with `ok` whenever the server answers. Checks no dependencies, so a full disk or lost mount never causes a restart loop. | |
| `GET /readyz` | Readiness: `200` with `ok` when every check passes: `startup` (the listener is serving), `shutdown` (no SIGTERM yet), `folders` (the data and save folders are writable, probed at most every 30 s; the reason names the settings, never the paths, which are logged) and `job-store` (the last store write succeeded). `?verbose` lists each check as `[+]<name> ok` or `[-]<name> failed: <reason>`, then `readyz check passed`; a 503 always lists them, then `readyz check failed`. `/readyz/<name>` checks one (`ok`, or its line); an unknown name is a plain-text 404. The UI polls `/readyz?verbose` every 30 s while its tab is visible and shows a banner naming each failing check. | 503 with `Retry-After: 5` |

Routing: `/` serves the UI (`index.html` with `Cache-Control: no-cache`, other files from the embedded build, typed by extension, with `.ico` as `image/x-icon` and `.webmanifest` as `application/manifest+json` set explicitly because Go's table lacks them) with an SPA fallback to `index.html` for any path that isn't a file, `GET` and `HEAD` only (405 otherwise); unknown `/api/` paths, and known ones with another method, return a problem-details 404, never the UI. `/livez` and `/readyz` sit outside `/api/`, answer `HEAD` as well as `GET`, return `text/plain`, and are exempt from the `Host` check so probes work by IP.

### Generated code

Go marks generated files only by the header `// Code generated ... DO NOT EDIT.` before the package clause (`go help generate`, `ast.IsGenerated`); it sets no rule for names or folders. golangci-lint (`exclusions.generated: strict`) and GitHub Linguist both detect the header.

- Go: generated files are named `*.gen.go` and sit beside the hand-written `generate.go` that holds their `//go:generate` directives, as oapi-codegen's own examples do (`internal/httpapi/api/{api,policy}.gen.go`). A file has the header if and only if its name ends in `.gen.go`; the conventions test checks both directions.
- TypeScript: Orval writes into `web/src/api/gen/`; every file there carries Orval's header and nothing hand-written lives there. `indexFiles` is off because Orval's index files carry no header; `client.ts` imports the tag files directly.
- Generated output is committed, never hand-edited, and checked for drift by `just lint`.
- The `//go:generate` directives run the generators with `go -C ../../../tools tool ...` (paths after `-C` are relative to `tools/`): `-modfile` would keep the root module's folder as the module root, so `policygen`, a package inside the tools module, would not resolve.
- `.gitattributes`: `*.gen.go linguist-generated` and `web/src/api/gen/** linguist-generated` (collapsed in GitHub diffs, left out of language stats). Not `-diff` or a merge driver: generated changes are reviewed locally and conflicts are resolved by regenerating. Lockfiles keep `-diff`.

### Operation policy

Each operation in `api/openapi.yaml` may carry `x-ytdlparr-policy`; omitted fields take the defaults.

| Field | Default | Effect |
| --- | --- | --- |
| `maxBodyBytes` | `16384` | `http.MaxBytesReader` limit; over it, 413 problem. `POST /api/jobs` sets `262144` (cookies). |
| `streaming` | `false` | Clears the 60 s write deadline (file download, SSE). |
| `probe` | `false` | Skips the `Host` check (`/livez`, `/readyz`). |
| `requiresReady` | `false` | 503 problem with `Retry-After` whenever `/readyz` would fail: starting, shutting down or a folder unwritable (`POST /api/jobs`). |

- `tools/cmd/policygen`, in the tools module and run by `go generate` beside oapi-codegen, reads the spec (kin-openapi, in the tools module only) and writes `policy.gen.go`: a map from `ServeMux` patterns (`"POST /api/jobs"`) to `Policy`, plus `DefaultPolicy` for routes the spec doesn't declare. The spec declares `/readyz/{check}` as well, so every probe route is exempt from the `Host` check. Unknown keys fail generation; the drift check covers the output.
- One middleware wraps the mux, looks up the route with `mux.Handler(r)` before dispatch, and applies, in order: the `Host` check unless `probe` (case-insensitive; an `ALLOWED_HOSTS` entry without a port matches any port, one with a port only that port); the content type against the operation's `requestBody.content` (415, media type compared without parameters); the body limit (413 at once for a larger `Content-Length`, else `http.MaxBytesReader`); `requiresReady`; `streaming`. `http.CrossOriginProtection` wraps it, with a 403 problem as its deny handler. Unknown routes get the defaults. It runs before the generated code decodes a body.
- Consistency tests: every spec operation has a registered route and a policy entry with its content types; an operation with a request body declares 413 and 415; one with `requiresReady` declares 503; a `Host`-checked one declares 403.
- Domain rules (free space, queue cap) stay in handlers. Authentication and scopes, if v2 adds them, use the standard `security` field through the same generated table.

### Job

```json
{
  "id": "6f1c2b0e-8a4d-4f3e-9b7a-2c5d1e0f9a3b",
  "url": "https://…",
  "kind": "audio",
  "options": { "…": "see Options" },
  "state": "running",
  "phase": "downloading",
  "progress": { "…": "see Progress, null unless running" },
  "error": null, "errorCode": null,
  "createdAt": "2026-12-06T10:00:00Z",
  "startedAt": "…", "finishedAt": null,
  "expiresAt": null,
  "files": [{ "id": "…", "name": "Title [id].mp3", "size": 5242880,
              "savedPath": "Artist/Title [id].mp3" }],
  "meta": { "title": "Title", "uploader": "Artist", "durationSeconds": 754,
            "site": "YouTube", "playlistTitle": "…", "playlistCount": 12 }
}
```

`files` is empty until the job completes and holds one entry in v1. `meta` is absent until yt-dlp has read the page (and stays absent when the job fails first); it comes from the first `YTDLPARR_M` line of the run and is never replaced by a later one. Each field is optional and left out when yt-dlp doesn't report it: `title` (at most 300 characters), `uploader`, `site`, `playlistTitle` (each at most 120), `durationSeconds` (whole seconds) and `playlistCount` (the playlist's size, for API clients; the UI doesn't show it, since a job downloads one item). The runner replaces invalid UTF-8, removes control characters and bidi controls (U+061C, U+200E, U+200F, U+202A–U+202E, U+2066–U+2069), trims spaces and cuts to the cap in characters; a field of the wrong type, a negative number or a fractional count is dropped. `site` is a display name from yt-dlp's `extractor_key` (`Youtube` and `YoutubeTab` read "YouTube", `Twitter` reads "X", `TwitchVod` reads "Twitch", and so on), else the key itself; `Generic` and `HTML5MediaEmbed` name no site and are dropped. `meta` is stored with the job and kept across a requeue. `expiresAt` is `finishedAt + YTDLPARR_STAGING_TTL` once the job is terminal, else null. `savedPath` is relative to the save folder for the job's kind, or null when not saved. `error` is yt-dlp's error text (the first 5 lines starting `ERROR:`, else the last 5 untagged lines), each line cleaned like `meta` (invalid UTF-8 replaced, control and bidi characters removed) and the whole cut to 2 KiB at a character boundary with a trailing `…`, so a remote site can't spoof or bloat it; or a yt-dlparr message such as "The download timed out." Storage failures always read "Couldn't save the file. Check the server log for details." and the underlying error, which names server paths, goes only to the log. `errorCode` is null unless `failed`, then one of `ytdlp` (yt-dlp failed, or reported no file, a missing one, one outside staging or a second one), `timeout`, `storage` (the staging folder or the save folder failed), `interrupted` (crashed while saving, a shutdown stopped a copy to the save folder, or the crash cap), `cookies-lost`, `stalled` (no yt-dlp output for `YTDLPARR_STALL_TIMEOUT`); the UI keys its hints on it, never on `error` text. `startedAt` is the start of the current attempt and is cleared when the job is requeued. `attempts` (internal, not in the API) counts crash recoveries only. In yt-dlp's text, the job's staging folder path (and its symlink-resolved form) is replaced by `<staging>`.

States and transitions; anything else is a 409:

| From | To | Trigger |
| --- | --- | --- |
| `queued` | `running` | A worker is free. |
| `queued` | `cancelled` | Cancel. |
| `running` | `cancelled` | Cancel is a request: the process group is signalled and the job stays `running` until it exits, then becomes `cancelled` unless it already reached `completed` or `failed`, which stand; a cancel wins until `saving` starts, even when yt-dlp has already exited successfully. During `saving` the cancel waits for the publish to finish (a local move), so a published file is never half-cancelled. The staging folder is deleted. One `job` event at the final state. |
| `running` | `completed` | Exit 0 or 101 (see Argv), exactly one file reported, publish succeeded. |
| `running` | `failed` | Non-zero exit, timeout, stall, publish error or a second file reported. |
| `running` | `queued` | Clean shutdown: the job keeps its `attempts` and restarts later. A crash is handled at startup ([Persistence](#persistence)). |

`phase` (running only): `downloading`, `postprocessing` (merge, extraction, SponsorBlock cuts or chapters, embedding), `saving` (publish). A progress line never moves `postprocessing` back to `downloading` unless its `pass` changes (stdout and stderr are read separately and can interleave).

On SIGTERM: `/readyz` turns 503, stop accepting and dispatching jobs, signal every process group, SIGKILL after 5 s, move interrupted jobs back to `queued`, stop any copy to a save folder (step 2 of the [Publish algorithm](#publish-algorithm)) and fail its job (`errorCode: interrupted`, "Shutdown interrupted saving the file. Retry the download."; a requeue would download again, so it fails like a crash while saving), write a final snapshot, exit (within Docker's 10 s). The HTTP server keeps answering until the jobs have stopped, so probes see the 503, then drains; both steps share a 9 s budget. Startup is described in [Persistence](#persistence). Files in save folders are never touched except stray `.*.yt-dlparr-tmp` files.

### Progress

yt-dlp progress templates (Argv) produce one JSON object per line. The runner turns them into:

```json
{ "jobId": "…", "phase": "downloading", "percent": 42.1, "downloadedBytes": 1048576,
  "totalBytes": 2490368, "speed": 524288, "eta": 3, "pass": 1 }
```

`percent` is `downloaded / (total ?? estimate)`, else fragment index over count, else null, rounded to one decimal and capped at 100. `totalBytes` is `total ?? estimate`. `speed` (bytes/s), `eta` (s) and `totalBytes` may be null: every template field is written `%(field|null)j`, because yt-dlp prints a missing value as a bare `NA`, which isn't JSON. `pass` increments when `format_id` changes, so the bar can label video then audio instead of jumping back to zero.

### Events

`GET /api/events` sends `Cache-Control: no-cache` and `X-Accel-Buffering: no`.

| Event | Data | When |
| --- | --- | --- |
| `job` | Full job JSON | Created, state or phase change, `meta` set (once per job), file published. |
| `progress` | Progress JSON | At most 2 per second per job. |
| `job-removed` | `{"id": "…"}` | Deleted or expired from memory. |
| comment `: ping` | | Every 15 s. |

Each subscriber has a 64-event channel; one that falls behind is disconnected, then reconnects and refetches. Each event carries one deep copy of the job or progress, made when it is published and shared read-only by every subscriber (one copy per event, not per subscriber); nothing in the manager aliases it.

### Options

The Go type is normative; the UI form mirrors it field for field. Omitted fields take the default. Validation failures return 400 with `fields`, keyed by the option's JSON name (`url` and `cookies` for the request's other fields). Values are checked even when the kind ignores the field; cross-field rules apply only to the job's kind.

| Field | Type / values | Default | argv | Rules |
| --- | --- | --- | --- | --- |
| `audioOnly` | bool | `false` | `-x` | Ignores every video field. |
| `videoQuality` | `best`, `2160`, `1440`, `1080`, `720`, `480` | `best` | `best`: none. `N`: `res:N` first in `--format-sort=` | Preference: largest at or below N, else the smallest above. |
| `videoContainer` | `mp4`, `mkv`, `webm` | `mp4` | `mp4`: `vcodec:h264,ext:mp4:m4a` in `--format-sort=`, `--merge-output-format=mp4 --remux-video=mp4`. `mkv`: `--merge-output-format=mkv --remux-video=mkv`. `webm`: `ext:webm:webm` in `--format-sort=`, `--merge-output-format=webm` (no remux: a source with no webm streams keeps its own container) | Sort terms join into one `--format-sort=res:1080,vcodec:h264,ext:mp4:m4a`. |
| `audioFormat` | `mp3`, `m4a`, `opus`, `flac`, `wav`, `best` | `mp3` | `--audio-format=<v>`; `best` passes nothing (keeps the source codec) | |
| `audioQuality` | int 0–10 (0 best) | unset | `--audio-quality=<n>` | Only with `mp3` and `m4a` (yt-dlp ignores it for opus, flac and wav). |
| `embedThumbnail` | bool | `true` where supported | `--embed-thumbnail` | Not with `wav` or `webm`. |
| `embedMetadata` | bool | `true` | `--embed-metadata` | |
| `embedChapters` | bool | `true` | `true`: `--embed-chapters`; `false`: `--no-embed-chapters` | `--embed-metadata` and `--sponsorblock-mark` turn chapters on by themselves, so off needs the explicit flag. |
| `subtitles` | bool | `false` | `--embed-subs --sub-langs=<langs>` | Video only. No sidecar files: `--write-subs` would keep them, so it is never passed. |
| `subtitleLangs` | `all` or up to 10 comma-separated codes matching `^[a-z]{2,3}(-[A-Za-z0-9]{2,8})*$` | `en` | `all` becomes `all,-live_chat` | |
| `sponsorblockMode` | `off`, `cut`, `mark` | `off` | `cut`: `--sponsorblock-remove=<csv>`; `mark`: `--sponsorblock-mark=<csv>` (segments become chapters, nothing removed); `off`: nothing | Sends the video ID to the SponsorBlock API unless `off`. YouTube only; on other sites yt-dlp skips it silently. |
| `sponsorblockCategories` | subset of `sponsor`, `intro`, `outro`, `selfpromo`, `preview`, `filler`, `interaction`, `music_offtopic`, `hook` | `["sponsor", "selfpromo"]` | the `<csv>` above; ignored when mode is `off`; empty with `cut`/`mark` is a 400 | |
| `useCookies` | bool | `false` | `--cookies=<dataDir>/cookies/<jobId>.txt` | 400 if true without `cookies` in the request, or with `cookies` while false. |
| `saveToServer` | bool | `true` if the kind has a save folder | none | 400 if true without a save folder. UI switch hidden when there is none. |
| `downloadToBrowser` | bool | `true` | none | 400 if both toggles are false. UI switch hidden (always on) when the kind has no save folder. |

H.264 ceiling: `mp4` prefers H.264 (`vcodec:h264`), because VP9 otherwise ranks first even at 1080 (verified at 2026.12.06). YouTube serves 1440p and 2160p only as VP9 or AV1, so `mp4` above 1080 holds VP9/AV1, which some Plex clients transcode, and H.264 rules out YouTube Premium's VP9 format 616; the UI hint says so and points to `mkv` for the best stream. A source whose codecs mp4 can't hold (such as Theora) fails the remux, and yt-dlp's error is shown. `webm` uses `ext:webm:webm` because `ext:webm` limits only the video and picks m4a audio, which then fails the merge (verified). `--max-filesize` skips are silent: a run that exits 0 or 101 with no file reported fails (`errorCode: ytdlp`) with "Nothing was downloaded. The file is probably larger than the server's limit (`<v>`)." when `MAX_FILESIZE` is set, else "yt-dlp finished without a file."; HLS and DASH downloads ignore the limit (documented).

### Argv

The URL must parse with `net/url` as absolute `http` or `https`, at most 2048 bytes, no control characters, and no user name or password ("Remove the user name and password from the URL."), since every client sees every job's URL. URLs detectable as playlists or channels are rejected: YouTube `/playlist`, `/channel/`, `/c/`, `/user/`, `/@handle` without a video, and `list=` without `v=`. Order:

```text
yt-dlp
  --ignore-config --no-plugin-dirs --no-exec
  --no-playlist --max-downloads=1
  --no-mtime --progress --newline --color=no_color
  --cache-dir=<dataDir>/cache/yt-dlp
  --js-runtimes=deno:<Deno's resolved path>
  --paths=<dataDir>/staging/<jobId>
  --output=<template for the kind>
  --socket-timeout=<SOCKET_TIMEOUT s> --retries=<RETRIES> --fragment-retries=<RETRIES>
  --extractor-retries=3 --file-access-retries=3
  --retry-sleep=http:exp=1:30 --retry-sleep=fragment:exp=1:30 --retry-sleep=extractor:exp=1:30
  --concurrent-fragments=1 --abort-on-unavailable-fragments
  [--limit-rate=<v>] [--downloader=native]
  [--restrict-filenames] [--max-filesize=<v>]
  --progress-template=download:YTDLPARR_P {"status":%(progress.status|null)j,"downloaded":%(progress.downloaded_bytes|null)j,"total":%(progress.total_bytes|null)j,"estimate":%(progress.total_bytes_estimate|null)j,"speed":%(progress.speed|null)j,"eta":%(progress.eta|null)j,"frag":%(progress.fragment_index|null)j,"frags":%(progress.fragment_count|null)j,"format":%(info.format_id|null)j}
  --progress-template=postprocess:YTDLPARR_PP {"status":%(progress.status|null)j,"pp":%(progress.postprocessor|null)j}
  --print=after_move:YTDLPARR_F %(filepath)j
  --print=before_dl:YTDLPARR_M %(.{title,uploader,duration,extractor_key,playlist_title,playlist_count})j
  <option flags, in Options table order>
  -- <url>
```

The subprocess gets a minimal environment: `PATH`, `HOME`, `XDG_CACHE_HOME`, `DENO_DIR`, `LANG`, `TMPDIR`, and with `YTDLPARR_PROXY` set, `http_proxy`, `https_proxy`, `all_proxy`, `HTTP_PROXY`, `HTTPS_PROXY` and `ALL_PROXY`, all holding the proxy URL. `--downloader=native` comes with the proxy because FFmpeg would otherwise fetch HLS (non-native `m3u8`) and live DASH itself: it ignores a SOCKS proxy and connects directly, leaking the host's address, and the image's FFmpeg has no `httpproxy` protocol, so an HTTP proxy fails its `https` fetches. Live HLS still goes through FFmpeg whatever `--downloader` says (yt-dlp 2026.12.06, `downloader/__init__.py`), so with a SOCKS proxy a live stream connects directly; v1 downloads single videos, and this limit is documented. The runner reads stdout and stderr concurrently and matches lines by sentinel prefix (`YTDLPARR_P`, `YTDLPARR_PP`, `YTDLPARR_M` or `YTDLPARR_F`, each followed by one space), not by stream (at 2026.12.06, `YTDLPARR_P`, `YTDLPARR_M` and `YTDLPARR_F` arrive on stdout, and `YTDLPARR_PP`, `ERROR:` and `WARNING:` lines on stderr). Untagged lines go to a 200-line ring buffer for `error` (see [Job](#job)), and each one, with no text, is an `OutputEvent` to the manager, which restarts the stall timer on every event. The `--retry-sleep` entries are left out when the sleep start is 0. At `debug` the runner logs the argv once per run (`msg="yt-dlp argv"`), which never holds the proxy. A second `YTDLPARR_F` line fails the job. Once the main process exits, the runner SIGKILLs anything left in its process group, so stragglers never hold the pipes or outlive the job.

Exit codes: with `--max-downloads=1`, a successful download exits **101**, so 0 and 101 both mean success, and success also needs exactly one `YTDLPARR_F` line. Any other code (1 for a download or post-processing error, 2 for a usage error) is a failure.

Verified by the researcher at yt-dlp 2026.12.06 (source at the tag, plus real runs on macOS):

- Every flag above exists with this spelling; `--print` implies `--quiet` and `--progress` restores progress output; streams and exit codes are as stated above.
- `%(.{a,b})j` in `before_dl` prints one JSON object with only the keys the video has (a missing one is left out, not `NA`), with non-ASCII escaped. `before_dl` fires once per item, before its download; an item of a playlist also carries `playlist_title` and `playlist_count`, and `--max-downloads=1` stops after the first (checked with real runs of the image's yt-dlp on local `file:` media and a two-item HTML page).
- `%(filepath)j` in `after_move` is the final absolute path (the `.mp3` after extraction), JSON-quoted with non-ASCII escaped.
- Every progress field is `%(field|null)j` because yt-dlp prints a missing value as a bare `NA`, which isn't JSON.
- The official binaries bundle `yt-dlp-ejs` (0.9.0), so no `--remote-components` fetch is needed (confirmed on macOS; the Linux binary's requirements pin it too, and Phase 3 confirms it in the image).
- yt-dlp writes the cookie jar back to the `--cookies` path on exit.
- `--embed-thumbnail` fails the job for `wav` and `webm`. `--embed-subs` with `-x` is skipped for mp3, opus, flac and wav, but embeds for m4a.
- `--remux-video=mp4` fails the job when the codecs can't go in mp4 (for example Theora).
- With `--print`, yt-dlp is quiet about HTTP and fragment retries, their sleeps and skipped fragments; only extractor retries warn on stderr, and giving up prints `ERROR: ... Giving up after N retries`. Its defaults are 10 retries and fragment retries, 3 extractor and file-access retries, no retry sleep, a 20 s socket timeout, one fragment at a time, and skipping unavailable fragments. `--retry-sleep` takes `[TYPE:]exp=START[:END]` with decimal seconds.

Checked 2026-12-06 in the image (FFmpeg 9.1, yt-dlp 2026.12.06): a remote HLS or DASH source can't make FFmpeg read local files. FFmpeg's http input passes its protocol whitelist (`http,https,tls,rtp,tcp,udp,crypto,httpproxy,data`) to nested opens, so `file:` segments are refused; the concat demuxer's `safe=1` refuses local and `..` paths; and the MPD parser doesn't expand external entities. yt-dlp itself refuses `file://` URLs without `--enable-file-urls`.

Verified for Phase 2 (2026-12-06): SponsorBlock removal works on audio-only jobs; `webm` merges fail on non-webm streams unless the sort is `ext:webm:webm`; YouTube Premium formats (such as 616, VP9) are separate format IDs that the default order favours by bitrate, and `vcodec:h264` rules them out, hence the MKV hint.

### Files and storage

| `saveToServer` | `downloadToBrowser` | After completion (the file is downloadable from the panel until the job expires) |
| --- | --- | --- |
| on | on | Published; the creating tab auto-downloads it. |
| on | off | Published; no auto-download. |
| off | on | Kept in staging until the job expires; the creating tab auto-downloads it. |
| off | off | Rejected with 400. |

- **Staging folder**: `<dataDir>/staging/<jobId>/`. yt-dlp writes there; deleted after publishing, on cancel, on delete, and when the job expires.
- **Expiry**: a sweep every minute drops jobs past `expiresAt` from memory, deletes their staging folders and sends `job-removed`.
- **Serving**: the file endpoint resolves the staged or saved path, checks containment and `stat`s it. Unknown or expired job: 404. A saved file the media server renamed or deleted: 410 `missing`.
- **Containment**: `filepath.EvalSymlinks` then `filepath.Rel` (`pathsafe.Within`) must stay inside the staging folder (for the reported path) and inside the save folder (for the destination), checked when publishing and again when serving.
- **Free space**: checked at `POST` only (a 507 then); a disk that fills during a run fails the job with yt-dlp's or the publish error.
- **Modes**: files are `0644` and folders `0755`, set explicitly with `chmod`, so the result does not depend on the process umask.

### Publish algorithm

The destination is the save folder joined with the file's path relative to the staging folder, so template subfolders carry over (created `0755` after a containment check). The staged file must be a regular file inside the staging folder, and the staging folder itself must not be a symlink. Publish opens it once through `os.OpenRoot` on the staging folder (the `Lstat` and the open handle must be the same file), copies from that handle, and before each `os.Link` checks with `Lstat` and `os.SameFile` that the path still names it, so a file swapped for a symlink is never published. Published files are `0644`; both modes are set explicitly, whatever the umask.

1. `os.Link(staged, dest)`. Success: remove `staged`, done. `EEXIST`: next suffix (`Title (2).mp3`), retry. `EXDEV` (normal with separate Docker mounts), or links refused (`EPERM`, `ENOTSUP`, `EOPNOTSUPP`, `EMLINK`, `ENOSYS`): go to 2. Suffixes stop at `(999)`; past that the publish fails.
2. Create `.<name>.<random>.yt-dlparr-tmp` in the destination folder with `O_CREATE|O_EXCL` (`os.CreateTemp`, so two jobs publishing the same name don't collide; `<name>` is cut to 200 bytes), copy in 8 MiB chunks, checking the context before each so a shutdown stops it, then `fsync`.
3. `os.Link(tmp, dest)`, incrementing the suffix on `EEXIST`. Then remove `tmp`, `fsync` the folder, remove `staged`.
4. If the filesystem refuses hard links (some SMB and FUSE mounts), create `dest` with `O_EXCL` as a reservation (next suffix if taken) and `rename(tmp, dest)` over it.
5. Any failure, a stopped copy included, removes `tmp` and fails the job with the error; the staged file stays until the job is removed or expires.

Media servers only see complete files under final names, and nothing is overwritten.

### Cookies

- **Format.** `cookies` is the text of a Netscape `cookies.txt`, at most 200 KiB, UTF-8, with no NUL bytes. Every non-blank line is either a comment (`#`, including `#HttpOnly_` prefixed entries) or 7 tab-separated fields. Anything else returns 400 with `fields.cookies`, and the message never echoes the content.
- **Per job.** The `POST /api/jobs` handler writes it to `<dataDir>/cookies/<jobId>.txt` (`0600`, `O_EXCL`; the folder `0700`) before returning, so a queued job never holds it in memory; it is never kept in the job map. The file sits outside the staging folder, so yt-dlp's output, publish and file serving never see it, and publish and serve also refuse any path under `<dataDir>/cookies/`. It is deleted when the yt-dlp run ends, or on cancel, delete or expiry if the job never ran; the startup sweep always deletes `<dataDir>/cookies/`, so cookies never outlive the process. yt-dlp's write-back goes to that copy and is discarded.
- **In the browser.** IndexedDB database `yt-dlparr-cookies`, store `cookies`, key `cookies`: `{text, savedAt, entryCount, domains}`. Loading cookies turns Use cookies on. The Sign-in tab shows the count, domains and date, never the values, with Replace and Remove; Remove shows a toast with Undo, which saves them back. A stored entry without this shape is deleted on load. Job records keep `useCookies` but never the text. Retry sends the browser's current cookies when the record had `useCookies`; if none are saved, Retry opens the Sign-in tab instead of posting.
- **Code.** Validation and the per-job files live in `internal/cookies`, which imports only `internal/pathsafe` (`Validate`, `Jar`); its user messages are `cookies.UserError`, the same shape as `ytdlp.UserError`. Text with no cookie entries is refused ("No cookies found. Export cookies.txt while signed in."). Validation matches yt-dlp's loader: no bare `\r`, and the expiry field is empty or ASCII digits. `cookies: ""` counts as absent. The handler and `jobs.Create` both validate: the handler so cookie errors arrive with the other field errors, `Create` as the domain boundary. Errors replace the cookies path with `<cookies>`. `Shutdown` sweeps `<dataDir>/cookies/` whatever the outcome.
- **Rotation.** YouTube rotates cookies for open sessions, so the dialog says to export from a private window and then close it without signing out. When a job fails with a sign-in error, the error is shown verbatim and the card suggests re-exporting.

### Persistence

- **Store pattern.** `jobs` declares the repository it relies on, record by record; callers never see files, snapshots or JSON:

  ```go
  type Store interface {
      Put(ctx context.Context, r Record) error           // insert or replace by ID
      Get(ctx context.Context, id string) (Record, error) // ErrNotFound
      List(ctx context.Context) ([]Record, error)         // newest first (createdAt, then ID, both descending)
      Delete(ctx context.Context, id string) error        // no error if absent
  }
  ```

  A `Record` is the durable part of a job: the [Job](#job) fields plus `attempts` and each file's staged path, never progress, cancel functions or cookies. The manager calls `Put` on every state or phase change and on file publish (never on progress), outside its lock; a per-job sequence number drops a stale write, and `Shutdown` waits for pending writes; and `Delete` on delete and expiry. Live state (progress, the running process) stays in the manager.
- **Implementations** (package `internal/jobstore`, concrete types, no interfaces of its own; it imports `jobs` for `Record` and `ErrNotFound`, and `jobs` never imports it):
  - `jobstore.Memory`: a map behind a mutex. Used in tests and wherever persistence isn't wanted.
  - `jobstore.JSONL`: the same map, persisted to `<dataDir>/jobs.jsonl`, one record per line. Each mutation rewrites the whole file atomically (write `jobs.jsonl.tmp`, `fsync`, rename, `fsync` the folder), so a reader sees the old or the new file, never a mix. Writes are serialised and coalesced (at most one pending); `Close` flushes. `Open(path)` loads the file: a missing file is empty; a corrupt line (not JSON, an `id` that isn't a canonical lowercase UUID, or a `state` that isn't one of the five) is skipped, the original is kept as `jobs.jsonl.corrupt-<time>` (never overwritten) and the file is rewritten clean. `Put` refuses an ID that isn't a canonical lowercase UUID with `ErrInvalidID`, so every record it stores survives the next `Open`. `Open` doesn't log: it returns a `LoadReport{SkippedLines, CorruptCopy}` that `app.Run` logs with line numbers only, never line content. After `Close`, `Put` and `Delete` return `ErrClosed`.
  - Both pass one shared conformance test suite, `jobstoretest.Run`, which uses UUID IDs; `JSONL` also runs it with every read going through a fresh `Open`. Stores take and return copies, so no record is shared with the manager.
- **Startup.** `app.Run` sweeps before the manager starts: the cookies folder, temp files, and staging folders no record owns. The manager then lists the store's records, and:
  - Drop jobs past `expiresAt`.
  - A queued or running record whose URL, options or kind no longer pass `ValidateURL` and `Options.Validate` (a tampered `/data`, or a save folder since removed) fails (`errorCode: interrupted`, "The saved job was invalid, so it didn't run. Retry from the browser.") without running.
  - `queued` jobs go back on the queue unchanged, in `createdAt` order.
  - A `running` record means a crash. If its phase was `saving`, it fails (`errorCode: interrupted`, "Interrupted while saving. Check the save folder.") instead of rerunning, so a file is never published twice. Otherwise `attempts` increments and it is requeued; the 3rd crash fails it (`errorCode: interrupted`, "Interrupted too many times."). Staging folders of requeued jobs are deleted, so they restart from the beginning.
  - A queued or requeued job with `useCookies` fails (`errorCode: cookies-lost`) with "Cookies aren't kept across restarts. Retry from the browser." (the browser's Retry sends them again).
  - Finished jobs keep their staged files until `expiresAt`.
- **Failure.** If a `Put` or `Delete` can't be persisted, the store keeps the change in memory and returns the error; the manager logs it and keeps going, and `/readyz` reports `[-]job-store` (503) until a write succeeds. `JSONL` records each rewrite's result under its write lock (`CheckWrites`), so the check follows the newest rewrite whatever order callers return in.

### Browser history

IndexedDB database `yt-dlparr-history`, store `jobs`, via `idb-keyval`, keyed by job ID. Each record: `id`, `url`, `kind`, `options`, final `state`, `error`, file `name`s, `savedPath`s and `size`s, `createdAt`, `finishedAt`, and `meta` once the server reports it (its known fields only), so an expired card keeps its title. Written on POST and on every `job` event for a job this browser submitted or already holds a record of. The client refetches `GET /api/jobs` on the stream's `open` event. The page keeps the newest version of each job: a create or cancel response that arrives after the job's own events never moves its state back. The panel shows server jobs (live) first, then local records the server doesn't hold, as Expired. Retry re-POSTs the record's `url` and `options` (when the record had `useCookies` and none are saved, it opens the Sign-in tab instead); Remove always calls `DELETE`, for live jobs and expired records alike, then deletes the record; a 409 or a network error keeps the card and shows a toast; Clear history deletes all records and shows a toast with Undo, which writes them back (no confirm dialogs). Records read back, and `job` and `progress` event payloads, are checked against the spec's zod schemas (`web/src/lib/record-schemas.ts`, loaded on first use so zod stays out of the main bundle; events wait for it, in order); a record that doesn't match is skipped, an event dropped.

## Security

**Trust boundary.** Anyone who can reach the port can start downloads; everything they send is untrusted input to a subprocess and the filesystem. Operator env vars are trusted but validated.

| Invariant | Where |
| --- | --- |
| Argv exactly as in [Argv](#argv): no shell, `--flag=value` validated by enum or pattern, `-- <url>` last, `http`/`https` only, minimal environment. Never `--exec`, `--batch-file`, `--load-info-json`, `--netrc-cmd`, `--cookies-from-browser`, `--config-locations`, `--ppa`, `--downloader-args`, `--use-postprocessor`, `--proxy`, `--enable-file-urls`, `--no-check-certificates` or `--legacy-server-connect` (a test runs every option combination against this list). | `internal/ytdlp` |
| Every reported, published and served path stays inside its staging or save folder after resolving symlinks. Job IDs are checked where they enter: the API's path parameters are UUIDs, the job store drops a line whose `id` isn't one, and staging and cookie paths are built with `pathsafe.Join`, which refuses a name that would leave its folder. | `internal/files`, `internal/pathsafe`, `internal/jobstore` |
| Request cookies are validated, written per job to `<dataDir>/cookies/<jobId>.txt` (outside staging) with mode `0600`, deleted when the yt-dlp run ends or the job ends without running, and never stored in the job, returned by any endpoint or event, logged, included in error text, or served (only the recorded file is). | `internal/cookies`, `internal/httpapi`, `internal/jobs` |
| Writes with a body need `Content-Type: application/json`; `http.CrossOriginProtection` wraps the mux, and tests pin a 403 for a foreign `Origin` on create, cancel and delete (which take no body); `Host` checked against the required `YTDLPARR_ALLOWED_HOSTS` (403 otherwise; `*` accepts any). | `internal/httpapi` |
| Server timeouts: `ReadHeaderTimeout` 10 s, `ReadTimeout` 30 s, `WriteTimeout` 60 s (cleared for SSE, which sets one per frame, and file downloads, which set one per write), `IdleTimeout` 120 s, `MaxHeaderBytes` 64 KiB. Limits ([Operation policy](#operation-policy)): 16 KiB bodies (256 KiB for `POST /api/jobs`), 2048-byte URLs, `ReadHeaderTimeout` 10 s, `WriteTimeout` 60 s (cleared for SSE and file downloads), queue cap, held-jobs cap (`MAX_JOBS`), free-space floor, optional max file size, job timeout, stall timeout. | `internal/httpapi`, `internal/jobs` |
| `YTDLPARR_PROXY` is a secret: passed in the child's environment, never its argv; never logged (yt-dlp's lines have the URL and its raw and decoded password replaced), never in an error, `/api/info` or an event. | `internal/config`, `internal/ytdlp` |
| Container: non-root 1000:1000, no added capabilities, `no-new-privileges` in the compose example. | `docker/Dockerfile`, `docker/compose.yaml` |
| Supply chain: every download is pinned by SHA-256; FFmpeg's tarball is also verified in every build, and by the release job, against its signature by the committed, SHA-256-pinned release key; base images are pinned by digest. FFmpeg and Debian fixes reach the image only through a version or digest bump (see [Risks](#risks)). | `docker/Dockerfile`, `docker/ffmpeg/verify-signature.sh`, `.github/workflows/image.yaml` |

**Response headers.** The outermost middleware sets these on every response: the UI, the API, files, SSE, probes and refusals.

```text
Content-Security-Policy: default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data:; font-src 'self'; connect-src 'self'; manifest-src 'self'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'; object-src 'none'
X-Content-Type-Options: nosniff
Referrer-Policy: no-referrer
X-Frame-Options: DENY
Cross-Origin-Opener-Policy: same-origin
Cross-Origin-Resource-Policy: same-origin
Permissions-Policy: accelerometer=(), browsing-topics=(), camera=(), display-capture=(), geolocation=(), gyroscope=(), hid=(), magnetometer=(), microphone=(), midi=(), payment=(), serial=(), usb=()
```

- `default-src 'none'` refuses anything a directive doesn't name. `script-src 'self'`: the bundle only, with no inline script and no `eval`. Cookies sit in IndexedDB, so an injected script is the main threat. `connect-src 'self'` keeps the API, SSE and `fetch` on the origin. `img-src 'self' data:` covers the icons and the `data:` images Vite or the CSS may inline. `font-src 'self'` covers the self-hosted Geist. `manifest-src 'self'` covers the web manifest.
- `style-src 'self'` allows the built stylesheet. `index.html` responses send `style-src 'self' 'nonce-<n>'` instead, with 128 random bits drawn per response (`Deps.NewNonce`). The server writes the nonce into `<meta property="csp-nonce" nonce>`, where `CSP_NONCE` stands in the build, and `web/src/lib/csp-nonce.ts` passes it to the code that adds `<style>` elements at run time. Radix's Select viewport gets it as a prop. react-remove-scroll's scroll lock for dialogs, sheets and selects writes the scrollbar width it measures, so a hash can't cover it; it reads the nonce through get-nonce's `__webpack_nonce__` fallback. Two libraries need changes instead. Sonner would inject its stylesheet: `web/plugins/sonner-styles.ts` drops that call from the build, failing if it can't find it, and `index.css` imports `sonner/dist/styles.css`. zod would compile schemas with `new Function`, and even its check for whether it may trips the policy: `web/src/lib/zod-jitless.ts` turns its JIT off before any schema is built. No `'unsafe-inline'`, no `'unsafe-eval'`. React's `style={}` goes through the CSSOM, which the policy allows.
- `base-uri 'none'`, `object-src 'none'`, `form-action 'self'` close the usual injection side doors. `frame-ancestors 'none'` and `X-Frame-Options: DENY` (for older browsers) stop clickjacking.
- `Referrer-Policy: no-referrer`: the "original page" links and the Licences link send no Referer. `Cross-Origin-Opener-Policy` and `Cross-Origin-Resource-Policy` `same-origin` keep other sites' windows away from ours and stop other origins embedding our files, the link-preview image included. Link-preview scrapers fetch from their servers, so CORP doesn't affect them. `Permissions-Policy` turns off powerful features the app never uses. It lists `browsing-topics`, not `interest-cohort`: Chrome logs an error for the retired FLoC name.
- No `Strict-Transport-Security`. The app is often served over plain HTTP on a LAN, and HSTS belongs to the reverse proxy that terminates TLS.
- Checks: a Go test asserts each header's exact value on every kind of response. Every Playwright spec against the built binary imports `test` from `web/e2e/csp.ts`, which fails a test on any `securitypolicyviolation` event or console CSP error, and `csp.spec.ts` shows it catches a planted inline script under the server's own policy. `just dev` sends no policy: Vite's dev server injects inline styles for hot reload, and a dev-only policy for that isn't worth its upkeep.

**Accepted risks**, each stated in the README:

- **No auth.** Anyone on the LAN can queue downloads and fill the disk up to the free-space floor. Jobs have no owner: anyone who can open the page sees every job's URL and title and can cancel, delete or download any job. One client can also hold all 64 event streams, so other pages get 503 until it lets go. Beyond the LAN, use a reverse proxy with auth.
- **Cookies.** Cookies sit in the browser's IndexedDB, where any script on the app's origin could read them; this is why XSS matters even without auth. They cross the network on every job that uses them, so beyond the LAN use HTTPS through the reverse proxy. The server keeps them only for the length of the job; other people on the LAN can't use your account. Each browser can use only the cookies it has loaded itself.
- **SSRF.** yt-dlp's generic extractor fetches any `http(s)` URL from inside the container's network (router pages, other containers, cloud metadata) and serves back what it gets. This is inherent to a yt-dlp front end; v1 doesn't block private ranges. The deploy guide shows the fence at the network: an `internal: true` Docker network whose only exit is a forward proxy that refuses private ranges (`YTDLPARR_PROXY`), or `DOCKER-USER` drop rules for the private and link-local ranges, naming the cloud metadata addresses `169.254.169.254` and `fd00:ec2::254`.
- **DNS rebinding** is blocked unless the operator sets `YTDLPARR_ALLOWED_HOSTS` to `*`; the README and the compose example say so.
- **SponsorBlock** sends video IDs to a third party when used.

## Design brief

Mockup (approved direction; Phase 2 builds to it): <https://claude.ai/artifact/HSxiHUXpPCyRacY3LM6QaR>.

| Area | Contents |
| --- | --- |
| Page | Dark only: near-black page (`#0f0f0f`) with a soft YouTube-red (`#ff0000`) radial glow behind the form, fading to the page colour. Header: app name, yt-dlparr and yt-dlp versions, and a "Downloads (n)" button whose count is active jobs. |
| Headline | None: the URL field is the focal point, centred in the glow. The Downloads panel and each job card show where a file was saved. |
| Form | Centred, max width about 680 px, no card. A visible "Video URL" label, then a pill-shaped URL field (placeholder: an example link, `https://www.youtube.com/watch?v=…`) with the Download button inside it on the right. Below it, a row of pills: Type (Video \| Audio only), then Quality and Format selects for video, or Format and Audio quality for audio (Audio quality disabled with a reason except for MP3 and M4A). An MP4 above 1080p shows a hint pointing to MKV. Then the "Save to server" and "Download to browser" switches, shown only when the kind has a save folder. The form runs on react-hook-form with its own field components in `fields.tsx` (shadcn's Field was considered and not adopted; same look). Its resolver loads the spec's zod schema on the first validation, so zod stays out of the main bundle. Errors show only on submit; `routeErrors` picks the tab and the focus. |
| Health banner | Names each failing `/readyz` check ([HTTP API](#http-api)) and clears on recovery. On wide, tall screens it floats under the header; on others it sits in the page and pushes the form down. |
| Advanced options | A centred "Advanced options" toggle under the form opens, on wide and tall screens (min-width 640px and min-height 600px), an in-place shadcn Popover below the toggle, no wider than the form's column (so it never reaches under the docked panel), whose Tab order follows the toggle (Tab past its last control moves to the next control on the page, or wraps to the first), and on phones and short screens a bottom Sheet, so the URL field never moves, with tabs (shadcn Tabs): Subtitles, Embed, SponsorBlock, Sign-in. One group shows at a time. Sign-in: the "Use cookies" switch (disabled with a reason until cookies are saved), a summary of the saved cookies (entry count, domains, date) with Replace and Remove, and a shadcn Dialog to load a `cookies.txt` by file picker or paste, with short export steps (private window, an extension that exports `cookies.txt`, close the window without signing out). A tab whose settings are not at their defaults shows a small note ("Cut", "On"). Subtitles is hidden for audio-only jobs. SponsorBlock: Off, Cut out or Mark as chapters (shadcn ToggleGroup, single), a line explaining the choice (Cut out and Mark add that the video's ID is sent to the SponsorBlock API), and category chips with tooltips when not Off. |
| Downloads panel | Toggled from the header button. At 1024 px and wider it docks on the right, open by default, and remembers open or closed (`yt-dlparr:panel-open`); it is resizable from its left edge (a separator: arrows ±16 px, with Shift ±64 px, Home and End, double-click resets), 320 px to min(720 px, 60vw), default 380 px, saved in `yt-dlparr:panel-width`. Below 1024 px it is a full-width shadcn Sheet, closed on load and opened once per page load by the first download the server accepts; that Sheet's close returns focus to the URL field. Cards per job ([Browser history](#browser-history)): the title from `meta` (else the file name, else the URL without its scheme), clamped to two lines with the full text in its tooltip and accessible name, and linked (the external-link icon sits beside the clamped text, never inside it, so it is never cut off) to the job's http(s) URL in a new tab with no referrer (the link's accessible name ends ", opens on YouTube" from `meta.site`, else the host without `www.`); under it, muted, "Site · Channel · 12:34" (`h:mm:ss` from an hour, missing parts dropped), ending " · from Playlist title" for an item of a playlist (no item count: a job downloads one item, so the playlist is only context); then the kind and quality line. No thumbnails ([Alternatives considered](#alternatives-considered)). Each card has a state badge: Queued; Downloading with progress bar, speed and ETA (past 99 hours it reads "99+ h", spoken "more than 99 hours"); Done (the one green badge, so success reads at a glance) with file name, saved path and Download link; Failed with yt-dlp's error text verbatim, Retry and Remove; Expired (server no longer holds it), with its saved path if it had one, and Retry. Every finished card has Remove. An empty state (an Inbox icon above its text), and a "Clear history" action. |

- Colour: YouTube red marks the one primary action. The glow behind the URL field is `#ff0000`, and the Download button is `#d90000` (white on `#ff0000` is only 4.0:1). Nothing else is red except the Failed badge: switches that are on, selected chips, progress bars and count badges use shadcn's neutral (not zinc) dark-theme tokens. The page is `#0f0f0f`: a cool, blue-leaning black turns muddy purple under a red glow (light-grey fill, dark thumb or text). Downloading and Queued badges are neutral.
- Type: Geist for text, Geist Mono for URLs and paths.
- Page metadata: the title `yt-dlparr`, a one-sentence description, `color-scheme` dark and a `#0f0f0f` `theme-color` for both schemes. The mark is a red (`#ff0000`) download arrow over a light tray in a near-black rounded square with a grey edge, so it reads on light and dark tab strips at 16 px: `favicon.svg` first, `favicon.ico` (16, 32 and 48 px) as the fallback, a full-bleed 180 px `apple-touch-icon.png`, and in `manifest.webmanifest` (standalone, `start_url` `/`) 192 and 512 px icons plus a maskable 512 whose glyph sits inside the middle 80%. OpenGraph and Twitter tags (`summary_large_image`) point at a 1200×630 `og-image.png`: the mark, the wordmark and the description on the page colour with the red glow. A self-hosted app can't know its own origin, so `og:image` is root-relative and scrapers that need an absolute URL skip the image; the server doesn't build one from `Host`.
- Components: shadcn Tabs, Input, Button, ToggleGroup, Select, Switch (every boolean option), Popover, Dialog, Sheet, Badge, Progress, Card, Sonner, Tooltip.
- Dark theme only in v1; a light theme is a v2 option.
- The tab title shows the active-download count: "(2) yt-dlparr", or "yt-dlparr" when nothing is active. Download is disabled with a spinner (`aria-busy`, same width, full opacity, progress cursor) from a submit that passes the local checks until the create request settles. Inline errors share their label's left edge.
- Labels in plain language; no yt-dlp flags in the UI. An info tooltip explains a control where it helps, in plain words (at most 25 words). Values set in Advanced options persist when it closes; a submit with an error inside it reopens it and focuses the first invalid field.
- Hidden when configuration rules a control out (no save folder); disabled with a reason when another choice does (thumbnail with WAV).
- UX goal: a first-time user gets an MP3 without opening Advanced options.

Accessibility target: WCAG 2.2 AA. The `ui-reviewer` and `ui-check` (axe) hold to these:

- Contrast: text at least 4.5:1, measured on the brightest point of the glow as well as on the page. Boundaries of inputs, selects, chips and pills, and their selected state, at least 3:1 (borders `#8f8f8f`, selected state a light fill, never only a slightly different dark grey).
- Visible focus on everything: a 2 px light ring via `:focus-visible`; the URL pill shows it with `:focus-within`, since the input itself has no outline.
- Structure: an `h1` (the app name), an `h2` for Downloads. Tabs, radio groups and toggle groups use the shadcn/Radix components, which bring roles and arrow-key navigation.
- Names: the URL field has a visible "Video URL" label above the pill (WCAG 3.3.2; the placeholder is not the label); selects have accessible names; the Downloads count reads "2 active"; icon-only buttons have `aria-label`.
- Tooltips (WCAG 1.4.13): open on hover and focus, stay open while the pointer is over them, and close on Escape. Use shadcn Tooltip.
- Status: job state changes and errors are announced politely: Sonner toasts (Queued on submit; Downloaded, Saved, Failed, Cancelled) and a visually hidden status line in the Downloads panel; the list itself is not live. Dialog errors use `role="alert"`. The progress bar has `aria-valuetext` ("62%, about 30 seconds left").
- Errors: URL validation errors show as text below the field, linked with `aria-describedby`, and set `aria-invalid`.
- Targets at least 24×24 px (WCAG 2.5.8); 44 px on touch layouts. Switches are clickable through their whole label.
- `prefers-reduced-motion` turns transitions off.

## Testing

Layers follow the testing trophy: static checks at the base, integration tests the largest layer, few e2e tests at the top. A test's layer is decided by what it touches:

| Layer | Rule | Where | Command |
| --- | --- | --- | --- |
| Static | No test runs: golangci-lint, govulncheck, actionlint, gitleaks, `go mod tidy -diff`, the generated-code drift check, tsc, Biome, markdownlint, shellcheck, `check-private.sh` | | `just lint` |
| Unit | One package, in-process; no subprocess, no listening socket (temporary folders allowed); includes the `internal/conventions` checks | beside the code (`*_test.go`; web `*.test.ts`) | `just test-unit` |
| Integration | Crosses a package boundary, runs a subprocess (the fake yt-dlp) or serves HTTP; black-box through exported APIs | test-only `integration/` folders beside the code; web `*.integ.test.tsx` (Testing Library) | `just test-integ` |
| E2E | The built binary as a process, fake yt-dlp first on `PATH`, temporary folders | `e2e/` (Go: startup, SIGTERM and restart recovery) and `web/e2e/` (Playwright, Chromium: user journeys) | `just test-e2e` |

E2E runs take a free port each, name their server folder (`yt-dlparr-e2e-<port>` under `TMPDIR`) and Playwright output (`web/test-results/e2e-<port>`) after it, never reuse a running server, and `test-e2e.sh` prunes folders over an hour old. `just test` runs unit and integration; `just check` runs lint, build and all three; the pre-commit hook runs lint and unit; CI runs lint, unit, integration and build as their own jobs, and e2e after build. The tooling tests (`scripts/test-tooling.sh`) run in the unit layer: they are tests, which the static layer never runs. A conventions check keeps subprocess and socket tests out of the unit layer: a `_test.go` file that calls `ytdlptest.Build`, `BuildFake` or `Main`, `exec.Command` or `CommandContext`, `httptest.NewServer` (or its TLS and unstarted forms) or `net.Listen` must sit under an `integration/` folder or `e2e/`. Vitest runs two projects, `unit` (Node) and `integ` (jsdom). Playwright starts the binary through `scripts/e2e-server.sh`, which builds the UI, the binary and the fake yt-dlp, recreates `YTDLPARR_E2E_DIR` (bin, data and save folders) and puts the fake first on `PATH`; a real `ffmpeg` or `deno` on `PATH` is kept, and a missing one is stood in for by the fake, which answers the startup checks' `-version`. Real yt-dlp never runs in automated tests.

- **Go, test first.** Table tests for options, argv, URLs and templates, one row per injection case (`-`-prefixed URLs, `ytsearch:`, values starting with `-`).
- **Fake yt-dlp.** `scripts/record-fixtures.sh` runs the pinned yt-dlp once per scenario and commits stdout, stderr (timed) and exit code under `internal/ytdlp/testdata/fixtures/`. Synthetic scenarios cover what recording can't: `hang` (its child records SIGTERM), `orphan` (exits while a child holds stdout), `destination-failure`, `second-file`, `progress-stderr`, `untagged-failure`, `no-file` (exit 101 with no file), `slow` (seconds of progress, for cancel and timeout), `slow-pp` (a post-processor silent for 2 s, for the stall timer's pause), `cookies-check` (fails unless `--cookies` names an existing file) and `cookies-warning` (prints yt-dlp's `WARNING: skipping cookie file entry` line, entry included, then exits 1 with no `ERROR:` line; the runner drops such lines from the error text). A small Go program replays the fixture named by the last path segment of the URL after `--` (`https://fixtures.invalid/<scenario>`; the runner's minimal environment would drop an env var) and writes the file its `YTDLPARR_F` line names, rendering `%(title)s`, `%(id)s` and `%(ext)s` of the `--output` template from the recorded name (other fields become `NA`); a scenario without a recording falls back to `synthetic-<scenario>.jsonl`; `TestMain` builds it, and the runner takes the binary path as a parameter. Recorded scenarios: `audio`, `video`, `failure`; the synthetic ones are listed above. The recorder replaces the uploader in the `YTDLPARR_M` line with `Test Uploader`, so no channel name is committed. The hang test asserts no process survives cancel.
- **Cookies.** Validation table tests; a test sends cookies with a sentinel value and asserts the value appears in no response, event, log line or error, and that `<dataDir>/cookies/<jobId>.txt` is gone after the run, after cancelling a queued job, and after a restart.
- **Files and jobs.** Publish tests cover `EEXIST` suffixes, `EXDEV` (simulated by an injected link function), containment escapes and the startup sweep; job tests cover TTL expiry with an injected clock; persistence tests cover the atomic snapshot, startup requeue with attempts, cookie jobs failing on restart, corrupt lines, and SIGTERM writing a final snapshot within the deadline.
- **Web.** Vitest + Testing Library with `fake-indexeddb`. MSW answers fetch from Orval-generated handlers (`*.msw.ts`, test-only; a build plugin rejects them, msw and faker in the bundle); fixtures come from the generated faker factories with a fixed per-test seed, and an unhandled request fails the test. SSE stays a hand-driven `FakeEventSource` so tests control event order. Covers: option mapping, the cookies dialog (load, parse summary, Remove, Retry without saved cookies), hidden and disabled states, auto-download only in the creating tab, SSE updates, history merge, Expired, retry, Clear history.
- **FFmpeg checks.** The image build runs `docker/ffmpeg/check.sh` on the target: `ffmpeg`'s encoders, decoders, muxers, demuxers, bitstream filters, protocols and filters must equal `capabilities.txt`, and 66 checks must pass on `docker/ffmpeg/fixtures/`: 51 commands shaped as yt-dlp builds them (audio extraction to every format; merges with yt-dlp's `-map 0:v:0 -map 1:a:0` of H.264, VP9 and AV1 with AAC or Opus to mp4, mkv and webm, and remuxes, AV1 included; HLS and DASH fixups with `aac_adtstoasc` and `setts`; WebVTT, SRT and ASS subtitles to `mov_text`; ffmetadata chapters; thumbnail conversion and embedding; SponsorBlock concat cuts of mp4, mkv, webm, mp3, m4a and opus; a local HLS playlist over `file:`) and 15 ffprobe or listing checks on what they produce. `check.sh --hardening` checks the binaries' ELF headers. `scripts/ffmpeg-fixtures.sh` makes the fixtures with Debian's full ffmpeg from the `testsrc` and `sine` test sources only, so they carry no third-party content; each stays under 200 KB. `test-tooling.sh` runs the capability diff and the hardening check against a fake `ffmpeg` and a fake `readelf` that print recorded listings, and `verify-signature.sh` against a fake `gpg` that writes recorded status lines (good, bad, another key, a subkey of another key, `ERRSIG`) and against a key file with the wrong SHA-256.
- **Mutation testing.** Manual, never in `just check` or CI: `just mutate [--min-efficacy N] [package...]` runs gremlins (pinned in `tools/go.mod`) on the root module, by default on `internal/jobs`, `jobstore`, `ytdlp`, `files`, `pathsafe`, `config` and `httpapi`, one run per package against that package's own tests, without `-race` and without its `integration/` folder; generated code, `testdata/` and `e2e/` are excluded. It lists the lived, not covered and timed-out mutants, then a table per package, and writes JSON to `.cache/mutate/`; it warns about untracked files that appear during the run, since a mutant that breaks path containment can write into the tree. Efficacy is killed over killed plus lived: a lived mutant is a change no test noticed, either a test gap or an equivalent mutant that can't change behaviour. `--min-efficacy N` exits 1 when a package falls below N percent; there is no default threshold yet.
- **Smoke.** `scripts/smoke.sh` runs the built image with temp save folders. Every run: the container turns healthy and `/livez` and `/readyz` return 200. Tags and manual dispatch (`--full`): the API downloads Wikimedia Commons `Big_Buck_Bunny_Trailer_400p.ogv` (webm) and, from YouTube (needs Deno), `almHxrDJeuE` as mp3 with its thumbnail, m4a, opus and mkv, Sintel (`eRsGyueVLvQ`) as mp4 with English subtitles, and Big Buck Bunny (`aqz-KE-bpKQ`) with its SponsorBlock outro cut, all CC BY; then it checks each file in the save folder (1000:1000, `0644`), through the file endpoint, and with `ffprobe` for the codec, container, subtitle track, cover or shortened duration the options promise. The run uses the compose example's hardening flags and sets `YTDLPARR_ALLOWED_HOSTS=127.0.0.1`; every run also checks that `/api/info` answers 200 for that host and 403 for another. Network failures block a release, not a merge.

## Documentation

- `README.md`: pitch, screenshot, security warning (no auth, reverse proxy, cookies, the required `YTDLPARR_ALLOWED_HOSTS`) on the first screen, quickstart with `docker/compose.yaml` (including editing its `YTDLPARR_ALLOWED_HOSTS` placeholder, and `user:` with `PUID`/`PGID` in place of linuxserver.io's variables), env var table, legal note (users are responsible for site terms, as with yt-dlp), "Built on" acknowledgements with each project's licence, the GPL notice for the image's components, a Development section that links `CONTRIBUTING.md`, the release how-to and `SECURITY.md` (never `AGENTS.md`, which a conventions test checks), and the 0BSD licence.
- The README also documents updating (`docker compose pull`), the licence notices in the image's `/usr/share/licenses/yt-dlparr/`, and the release's source and notices tarballs. A convention test checks that the first column of its settings table matches the env vars `config.Usage` prints, in that order (alphabetical by flag).
- `SECURITY.md`: private reporting through GitHub's vulnerability reporting, the latest release as the only supported version, and what counts as in scope given the accepted risks below. The bug form asks for the image tag, the yt-dlp version from the header, whether `docker run --rm --entrypoint yt-dlp <image> <url>` fails too, and logs at `debug`.
- `docs/how-to/deploy.md`: Docker Compose on a NAS, folder ownership (uid 1000, or `PUID`/`PGID` in `.env`; Synology, Unraid and TrueNAS notes), reverse proxy with auth and `YTDLPARR_ALLOWED_HOSTS`, updating by pulling a newer image, backups.
- `CONTRIBUTING.md`, for humans: prerequisites, `just setup`, the dev loop, test layers and `just check`, commit format and scopes, adding an option, recording fixtures, and review expectations. `AGENTS.md` links it instead of repeating it and keeps only what agents need.
- `docs/how-to/release.md`: Renovate PRs (yt-dlp with `just record-fixtures`, the Deno licence diff, FFmpeg with `scripts/pin-ffmpeg.sh`), the `CHANGELOG.md` entry, tagging `vX.Y.Z`, approving the `release` environment, publishing the draft release with its source and notices assets, and checking the published image.
- `docs/explanation/job-flow.md`: Mermaid `sequenceDiagram` from POST through queue, yt-dlp, publish, SSE and browser download, and a `stateDiagram-v2` of job states and phases.
- Notices: the image carries `/usr/share/licenses/yt-dlparr/` (our `LICENSE`, Go notices from `scripts/notices.sh` with go-licenses plus Go's own licence, web notices from rollup-plugin-license during `vite build`, yt-dlp's `LICENSE` from the release's `yt-dlp.tar.gz` and its `THIRD_PARTY_LICENSES.txt` from the per-architecture `yt-dlp_linux*.zip`, both pinned from the release's `SHA2-256SUMS`, and Deno's `LICENSE.md` fetched by tag with a checksum, FFmpeg's `COPYING.LGPLv2.1` and `LICENSE.md` from the built tarball, and `SOURCES` with exact Debian source versions and FFmpeg's tarball, signature URL and configure line, which the build checks are there). The UI header links the web notices at `/third-party-notices.txt`; under `just dev` that path serves `web/dist`'s copy if one has been built, else a note to run `just build`. Nothing generated is committed. Renovate updates the yt-dlp licence checksums with the binaries (one match string per checksum). No Deno release asset contains `LICENSE.md`, so a Deno bump that changes it fails the build until the reviewer reads the `LICENSE.md` diff between the two tags and pins the new SHA-256.

Docs follow [Diátaxis](https://diataxis.fr/).

## Tooling

- `justfile` (logic in `scripts/*.sh`): `setup` (also installs Playwright's Chromium outside CI), `dev` (Go server with the fake yt-dlp or a local one, plus Vite with a proxy to `/api`), `build`, `fmt`, `generate`, `lint`, `test-unit`, `test-integ`, `test-e2e`, `test` (unit + integration), `check` (lint + build + all three layers), `mutate` (gremlins, manual), `image`, `run-image`, `smoke`, `record-fixtures`.
- Lint and format:
  - golangci-lint v2 in `.golangci.yaml`, covering both modules: the standard set plus correctness, error, context, HTTP, testify (`testifylint`, `thelper`, `tparallel`, `usetesting`), `exhaustive`, `musttag`, `sloglint` and `nolintlint` (specific, explained) linters; `govet` with everything except `fieldalignment` and `shadow`; formatters `gofumpt` and `goimports` (module imports grouped). Generated code and `testdata/` are excluded. `testpackage` is not used: tests may use package internals.
  - `depguard` encodes the layering: `ytdlp` and `pathsafe` import no other `internal/` package; `files`, `config` and `cookies` import only `pathsafe`; `jobstore` imports only `jobs` (for `Record` and `ErrNotFound`); `jobs` imports none of `httpapi`, `jobstore` or the generated `api`; only `httpapi` imports `api`; only `cmd/` imports `internal/app`, the package that wires the others together; `*test` helper packages and `internal/testutil` are test-only. Each rule has a fixture in `scripts/testdata/lint/` that `test-tooling.sh` plants and lints, as does the `e2e/` scope of the `exec.CommandContext` exception below.
  - `gomoddirectives` (no `tool` directive in the root module) and `gomodguard_v2` (generators, govulncheck, actionlint and gitleaks stay in the tools modules; no `pkg/errors`, logrus, zap or zerolog). Both are scoped to the root module: the config excludes `tools/`, whose `go.mod` holds the tool directives by design.
  - `forbidigo`: no `fmt.Print*` (injected writer or logger), no `t.Error`/`t.Fatal`/`t.Fail` (testify), no `time.Sleep` in tests (`require.Eventually`; the fake yt-dlp is exempt; a conventions test also refuses a bare `<-time.After` or `<-time.Tick` wait outside a `select`, except tests listed with a reason in `internal/conventions/testdata/test_waits_allowlist.yaml`), `os.Getenv`/`os.LookupEnv` only in `internal/config` and `cmd/`, `exec.Command` never and `exec.CommandContext` only in `internal/ytdlp`, `internal/config` and the Go e2e tests in `e2e/`, which build and run the binary; `time.Now` and `crypto/rand` only in `cmd/yt-dlparr`, `internal/app` and the adapter packages, which wrap an OS or process boundary: `internal/config`, `internal/files`, `internal/jobstore` and `internal/ytdlp` (`jobs` and `httpapi` take `Deps.Now` and `Deps.NewID`; the UUID generator lives in `internal/app`); `context.Background`/`context.TODO` only in `cmd/` and tests (`jobs.New` and `config.Check` take the caller's context).
  - govulncheck on both modules; actionlint on `.github/workflows`; gitleaks on the working tree; `go mod tidy -diff` must be empty for every module. `scripts/lint.sh` takes step names (`golangci`, `tidy`, ...) to run a subset.
  - Convention tests in `internal/conventions` (no comments in Go code outside `testdata/go_comments_allowlist.yaml`; no `//nolint` for a boundary linter; generated headers only on `*.gen.go` and `web/src/api/gen/`; no cookie field in jobs, records, generated response and event types or spec responses and events, except the `useCookies` flag; the binary's dependencies; user messages; no `*.yml` outside `.github/ISSUE_TEMPLATE/`; no mention of `AGENTS.md` in `README.md`; spec hygiene; test placement by layer; no HTML or code sinks in `web/src` outside `api/gen` and tests: `innerHTML`, `outerHTML`, `insertAdjacentHTML`, `document.write`, `dangerouslySetInnerHTML`, `srcdoc`, `new Function` or `eval`). Each also runs against a `testdata/` fixture it must catch; so does every depguard and forbidigo rule we configure. A linter rule only switched on as shipped needs no fixture. User-facing messages are `UserError` values (`ytdlp`, `cookies` and `config` each declare the same string type implementing `error`); the check type-checks every package that uses the type and reads each message it builds. Spec hygiene exempts the `probes` tag from the problem+json rule, since probes answer in plain text.
  - Biome (pinned in `tools/package.json` and `web/package.json`): the root `biome.json` formats YAML, JSON and JSONC repo-wide except `web/`; `web/biome.json` is its own root (Biome 2.6.10 runs type-aware rules such as `noFloatingPromises` only in a root config), with the same formatter settings plus the recommended preset, the `react` and `test` domains and `nursery/noFloatingPromises`, generated client excluded from lint. `just lint` runs `biome ci` in both, and `just fmt` formats both; `test-tooling.sh` proves an unawaited promise fails lint. YAML files use the `.yaml` extension only; markdownlint-cli2 (`MD013` off); shellcheck.
- Hooks in `.githooks/`: pre-commit refuses a staged `api/openapi.yaml` unless the spec and its generated code have no unstaged changes and `scripts/generate.sh --check` passes, runs gitleaks from the tools module, and runs `just lint` and `just test-unit`; commit-msg runs commitlint.
- Commit scopes: `api`, `jobs`, `ytdlp`, `files`, `config`, `web`, `docker`, `ci`, `docs`, `plans`, `agents`, `tooling`, `deps`.
- Renovate (`.github/renovate.json`): Go modules, npm, Dockerfile base digests and GitHub Actions (pinned by digest and SHA). yt-dlp and Deno are regex managers on the `github-release-attachments` datasource: one `matchStrings` entry per checksum line, each capturing the shared version plus a `replaceString` covering only its own line, so the version and every checksum update together from the release's checksum files. The checksums come from the new release itself, so they prove the download is intact, not that the release is genuine: yt-dlp and Deno PRs wait 3 days (`minimumReleaseAge`) and need a human review. Every other update (npm, Go modules, GitHub Actions, Dockerfile digests) waits the same 3 days, so a compromised or pulled release can be caught first. yt-dlp (Dockerfile and recorder) and Deno get their own PRs; npm and Go minor and patch updates are grouped. A yt-dlp PR also needs `just record-fixtures`. FFmpeg is a regex manager on the `github-tags` datasource for `FFmpeg/FFmpeg`, taking only `n<major>.<minor>[.<patch>]` tags; it bumps `FFMPEG_VERSION` alone, so the build fails on the old checksum until someone runs `scripts/pin-ffmpeg.sh <version>` in the PR (it downloads the tarball and its `.asc`, runs `docker/ffmpeg/verify-signature.sh` against the committed key with gpg, because Debian's `sqv` rejects the key's SHA-1 binding, and prints the checksum to pin; every build then checks the signature again). FFmpeg minor and patch updates share a PR, majors get their own, both after 3 days. FFmpeg's security fixes now reach the image only this way, not through Debian. The QEMU binfmt and BuildKit images the workflow uses are pinned by tag and digest, with regex managers.

## Agents and skills

Files live in `.agents/agents/` and `.agents/skills/`; `.claude/agents` and `.claude/skills` are symlinks, and `.claude/CLAUDE.md` contains only `@../AGENTS.md`. They are written in Phase 0; this section only lists them.

| Agent | Purpose |
| --- | --- |
| `implementer` | One phase-plan task, test first. Done means: the Go options type and the web form stay in sync, tests never run real yt-dlp, `just check` is green, this design is updated in place. Reports in a fixed format. |
| `code-reviewer` | Correctness against the plan and contracts, robustness, concurrency, error paths, test quality; subprocess lifecycle (process-group kill, pipes drained, no orphans), SSE fan-out, React effects and `EventSource` cleanup. |
| `security-reviewer` | Argv construction (`--` before the URL, `--flag=value`, no exec, config or plugin flags), path containment for templates and file serving, cookies handling, CSRF and Host checks, request limits, container user and capabilities. |
| `docs-reviewer` | Diátaxis fit, design drift, current Mermaid job-flow diagram, README accuracy. |
| `ui-reviewer` | Reads the diff and `ui-check` screenshots: shadcn theme tokens only, loading, empty, error, hidden and disabled-with-reason states, keyboard and screen reader, copy; checks the design brief and the basic-path UX goal. |
| `researcher` | Read-only, with web access: verifies yt-dlp flags and behaviour at the pinned `YTDLP_VERSION`, and library and tool versions, before a phase plan pins them. Cited findings; never edits. |

| Skill | Purpose |
| --- | --- |
| `write-phase-plan` | Phase plan template: header with BASE sha, goal and done-when, owner decisions, tasks each with Files, API, Tests first, Verify, Out of scope. At most 4,000 words. |
| `end-of-phase` | Runs reviewers in tiers (code and security always, docs when Markdown changed, UI when `web/` changed), one fix pass, commit, then a retrospective proposing `AGENTS.md` edits. |
| `add-option` | One yt-dlp option end to end: researcher verifies the flag, then Go type, argv mapping, validation, UI field, tests, docs. |
| `add-convention` | Records a convention in `AGENTS.md` and wires its check. |
| `ui-check` | Runs the app on fake yt-dlp scenarios; Playwright screenshots of key states at 390×844 and 1280×900 (full page) and 844×390 (viewport only); axe check; screenshots go in the implementer report. |

## Phasing

Each phase starts with a plan from `write-phase-plan` and ends with `end-of-phase`.

| Phase | Scope | Done when |
| --- | --- | --- |
| 0 | Foundation: `AGENTS.md`, the agents and skills above, `.claude/` links, README skeleton, `.gitignore`, `.gitattributes`, `.editorconfig`, justfile and scripts, hooks, commitlint, markdownlint, `go.mod` (`go 1.27`, `ignore ./web/node_modules`), Vite + shadcn skeleton, `web/embed.go` with `web/dist/.gitkeep`, `check` workflow. | `just check` passes on a clean clone. |
| 1 | Thin end-to-end slice: researcher verifies the Argv list, `record-fixtures.sh` records real output, fake yt-dlp, minimal config, one option path (default audio MP3), runner, in-memory job map, publish algorithm, `POST`/`GET` jobs, file endpoint, security middleware, a bare form. | A test posts a URL; the fake yt-dlp runs; the file lands in the save folder and `GET /api/jobs/{jobId}/files/{fileId}` returns it. |
| 2 | Widen: every v1 option, queue limits, cancel, delete, startup and shutdown lifecycle, timeout, SSE, TTL expiry, free-space check, the persistent job store; IndexedDB history with retry and Clear history; UI built to the design brief. | Every API contract is covered by tests with the fake binary, and `ui-check` passes for every state in the brief. |
| 3 | Image and CI: Dockerfile, compose example, image workflow, smoke script, Renovate. | The `edge` image from ghcr downloads a real video into a mounted folder via `smoke.sh`. Delivered against the local image (`just smoke --full`); the ghcr `edge` run follows the owner's first push. |
| 4 | Docs and `v0.1.0` release for amd64 and arm64. | The README quickstart works from scratch on a clean host. |

## Risks

- **Upstream breakage.** Mitigation: Renovate on `YTDLP_VERSION`, quick patch releases, yt-dlp's errors shown verbatim.
- **YouTube bot checks and JS challenges.** Mitigation: Deno in the image, cookies, a JS-dependent smoke source.
- **Wrong assumptions about yt-dlp output.** Mitigation: the Argv verify list and recorded fixtures.
- **Disk use.** Mitigation: free-space floor, queue cap, held-jobs cap, optional max file size, TTL expiry.
- **Unpatched FFmpeg or runtime libraries.** FFmpeg's libav* are linked statically into our own build, so Debian's security updates never reach them: a fix arrives only when Renovate proposes the FFmpeg release, it waits out the 3-day release age, and someone runs the manual `scripts/pin-ffmpeg.sh` step and merges. The runtime's Debian libraries (OpenSSL, libxml2, LAME, Opus, zlib, glibc) update only when their layers rebuild, in practice when Renovate bumps the base image's digest, because scheduled rebuilds are on hold. Mitigation: review and merge these PRs promptly, and treat FFmpeg and base-image advisories as release triggers.
- **Legal.** Downloading may breach site terms (users are responsible, per the README); the image's FFmpeg is our own LGPL-2.1-or-later build (no `--enable-gpl` or `--enable-nonfree`) and the PyInstaller-bundled `yt-dlp_linux` is GPLv3+ as shipped, so the image carries notices (see Documentation) and each tag's draft release attaches FFmpeg's corresponding source, `ffmpeg-<version>.tar.xz` and its `.asc` (the tarball checked against the Dockerfile's pin, the signature by `verify-signature.sh`), with the configure line in the image's `SOURCES`, and `yt-dlparr-<version>-debian-sources.tar.gz` (about 236 MB for 49 source packages at 2026-12-06, down from about 600 MB with Debian's `ffmpeg`): the source, at exact versions, of every image package whose copyright file names a GPL, LGPL or AGPL licence or that has no copyright file, for both platforms, so no written offer is needed. One package that names GPL only for files not shipped, OpenSSL, is excluded, with its reason in `scripts/debian-sources.sh`; the other three exclusions (LLVM, flite, krb5) left with Debian's `ffmpeg`. The script takes `<image>@<platform>` pairs, falls back to snapshot.debian.org (checked by SHA-1) when a version has left the archive, and `scripts/release-draft.sh` makes re-runs refresh the draft and never touch a published release. yt-dlp's source is the pinned tag (GPLv3 §6(d)). Known gap: Deno ships only its `LICENSE.md`, without a list of the V8, ICU and Rust crates it embeds. This is the project's reading, not legal advice.

## Open questions

- v2: optional built-in auth (single user, password from env).
- v2: block private IP ranges and cloud metadata addresses, opt-out by env var?
- v2: playlists and channels: partial-failure state, item cap, "Download all".

## Glossary

- **Arr-style app**: self-hosted media tools such as Sonarr and Radarr, run in Docker on a home server or NAS.
- **Publish**: atomically moving a file from staging into a save folder.
- **Job**: one URL and its options, from `queued` to a terminal state, held by the server (in memory and in `jobs.jsonl`) until it expires.
- **History**: the browser's IndexedDB records of jobs it has seen.
- **Kind**: `video` or `audio`; picks the save folder and the template.
- **Staging folder**: `<dataDir>/staging/<jobId>/`, where yt-dlp writes before publishing.
- **Save folder**: `YTDLPARR_VIDEO_DIR` or `YTDLPARR_AUDIO_DIR`.
- **TTL** and **expired**: `YTDLPARR_STAGING_TTL` after it finishes, the server forgets a job and deletes its unsaved file; the browser's record then shows Expired, with its saved path if it had one.
