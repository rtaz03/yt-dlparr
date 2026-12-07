# Phase 1: thin end-to-end slice

| Field | Value |
| --- | --- |
| Design | [2026-12-06-yt-dlparr-design.md](../2026-12-06-yt-dlparr-design.md) |
| BASE | `bb18b48738448084500aeeb5e51d85333d8a3648` |
| Date | 2026-12-06 |

## Goal

One complete path through the system, per the design's [Phasing](../2026-12-06-yt-dlparr-design.md#phasing) row 1: a URL posted to the API becomes an audio-only MP3 job; yt-dlp (the fake in tests) runs with the design's [Argv](../2026-12-06-yt-dlparr-design.md#argv); the file is published into the audio save folder by the [Publish algorithm](../2026-12-06-yt-dlparr-design.md#publish-algorithm) and served by the file endpoint, behind the security middleware, from a bare form. Every later option, SSE, cancel, queue limits and the UI brief are Phase 2.

## Done when

1. A Playwright test against the built binary (fake yt-dlp first on `PATH`) pastes a fixture URL, submits, sees the job complete and receives the MP3 download; the MP3 also lands in the audio save folder under the configured template. A Go e2e test covers the binary's lifecycle (ready, bad config, SIGTERM).
2. `scripts/record-fixtures.sh` has recorded the audio and failure fixtures with the pinned yt-dlp, and the committed fixtures contain no home-directory paths or personal names.
3. Security invariants have table tests: argv injection cases, URL rules and playlist rejection, path containment escapes, JSON content type, cross-origin and Host checks, body limit.
4. `just dev` serves the bare form against the fake yt-dlp, and a job completes in the browser.
5. `just check` passes on a clean clone; reviewers have no open blocking findings; the design is updated wherever the implementation settled a detail.

## Pinned versions

From the researcher on 2026-12-06 (yt-dlp source at the tag plus real runs on macOS).

| Tool | Version | Pinned in |
| --- | --- | --- |
| yt-dlp | `2026.12.06` (see D1); `yt-dlp_macos` SHA-256 `4cc85940e10e5d7f8705d1461dba87fda6d9f703fc3ea3de978349c4492c1417`, `yt-dlp_linux` `babeaad74de6d6457ea026b3934fff8de57e0d65a353d93895957af07c427046`, `yt-dlp_linux_aarch64` `08f4e51c5b8ed97db1a9ee4b0a30d4865472223f8ebb8684dc343f726e2cac31` | `scripts/record-fixtures.sh` (moves to the Dockerfile `ARG` in Phase 3) |
| Deno | `2.9.8`; `deno-aarch64-apple-darwin.zip` SHA-256 `9f0bf660393da2eaff044cdc7444cb08c73f235849b61d224d825a194ce7c98e` (Linux sums recorded for Phase 3) | Recording uses the developer's local Deno 2.x; the image pins it in Phase 3 |
| FFmpeg | local install for recording (9.1 here) | not pinned (apt in Phase 3) |
| shadcn `input` component | from shadcn CLI 4.24.1 | `web/src/components/ui/` |
| testify | v1.12.1 (test only) | `go.mod` |
| oapi-codegen | v2.9.0, runtime v1.10.0 (`oapi-codegen/runtime`, `google/uuid`, `go-jsonmerge` in the binary) | `tools/go.mod` (`tool` directive); runtime in `go.mod` |
| Orval | 8.52.0 (dev only; `fetch` client, no runtime dependencies) | `web/package.json` |
| OpenAPI | 3.1.1 | `api/openapi.yaml` |

Fixture source: `https://www.youtube.com/watch?v=almHxrDJeuE` (15 s, Creative Commons Attribution, per yt-dlp's `license` field). Fallback: the Wikimedia Commons Big Buck Bunny trailer (`.ogv`, CC BY 3.0), audio only.

## Owner decisions

Recommended defaults; the plan assumes each one unless the owner overrides it.

| # | Question | Recommendation |
| --- | --- | --- |
| D1 | yt-dlp 2026.12.06 was released today; pin it or 2026.11.23? | Pin 2026.12.06: every fact in the design was verified against it, and Renovate will move it anyway. |
| D2 | How the server finds `yt-dlp`, `ffmpeg` and `deno`. The design rules out a binary override setting; it hard-codes `deno:/usr/local/bin/deno`. | Look all three up on `PATH` at startup (`exec.LookPath`), fail startup naming any that is missing, and pass Deno's resolved absolute path to `--js-runtimes`. Tests give the runner a binary path directly; `just dev` puts the fake first on `PATH`. Update the design's Argv line to "Deno's resolved path". |
| D3 | How the fake yt-dlp picks a scenario. The design says `YTDLPARR_FAKE_SCENARIO`, but the runner passes a minimal environment, so the variable never reaches it in an end-to-end run. | The fake takes the scenario from the URL after `--`: the last path segment of `https://fixtures.invalid/<scenario>` (`.invalid` never resolves). Update the design's Testing line. |
| D4 | Fixture hygiene. Real output contains the recording machine's staging path, and the video's metadata names its uploader. | The recorder rewrites the staging folder to `{{STAGING}}`, keeps only stdout and stderr lines, and fails if a home-directory path remains. The fake substitutes its `--paths` value. The uploader's name must not appear in any fixture (stdout and stderr carry only sentinel lines under `--print`, which makes this hold; the recorder checks it). |
| D5 | How much of [Options](../2026-12-06-yt-dlparr-design.md#options) Phase 1 accepts. | Define the full `Options` type now, with every field, JSON name and default, so the form and type never diverge. Phase 1 validation accepts only the audio-MP3 path (`audioOnly: true`, `audioFormat: "mp3"`, the three embed switches, the two delivery toggles). Any other non-default value gets a 400 field error "Not supported yet." |
| D6 | Which configuration Phase 1 reads. | `PORT`, `DATA_DIR`, `VIDEO_DIR`, `AUDIO_DIR`, both templates, `RESTRICT_FILENAMES`, `MAX_CONCURRENT`, `ALLOWED_HOSTS`. The rest (`MAX_QUEUED`, `JOB_TIMEOUT`, `STAGING_TTL`, `MIN_FREE_SPACE`, `MAX_FILESIZE`) arrive in Phase 2 with their behaviour. |
| D7 | Live updates in the bare form, before SSE exists. | Poll `GET /api/jobs/{jobId}` every second until the job is terminal. Phase 2 replaces this with SSE. |
| D8 | Which fake scenarios Phase 1 needs. | Recorded: `audio`, `failure` (a removed or private video). Synthetic in the fake: `second-file` (prints two `YTDLPARR_F` lines) and `hang` (ignores SIGTERM and spawns a child) to test process-group kill. The other scenarios in the design come in Phase 2. |
| D9 | Owner decided: testify in tests. | Add `github.com/stretchr/testify` v1.12.1 after wave 1, convert wave-1 Go tests in one mechanical pass (no behaviour change), and write waves 2 and 3 with it. |
| D10 | Owner decided: dependency injection with consumer-declared interfaces. | A package that calls another declares the small interface it relies on, in its own package, with only the methods it calls; producers return concrete types and never declare interfaces for their callers. `main` wires the concrete types. Pure functions (argv building, URL and options validation) are called directly, and OS boundaries may be injected as function fields (`config.Check`, `files.Publisher.Link`). Wave 1 already complies; T6 and T7 follow it. |
| D11 | Owner decided: spec-first API with oapi-codegen (latest, strict server) and Orval (latest), on the latest OpenAPI both handle. | OpenAPI 3.1.1, oapi-codegen v2.9.0, Orval 8.52.0, per the researcher's spike. New task T9. |
| D12 | Owner decided: persistent JSONL job store behind a store pattern. | Phase 1 builds the `jobs.Store` interface and `jobstore.Memory` with a conformance suite (T6); the `JSONL` store and startup recovery are Phase 2; T6 already has the shutdown requeue. |
| D13 | Owner decided: adopt the River review (R1–R8). | Crash-only attempts (cap 3), cancel as a request that waits out `saving`, no rerun after a crash while saving, `errorCode` in the v1 API, documented `startedAt`, UI duplicate guard, recorded non-goals. Phase 1: T6's shutdown requeue keeps `attempts` (fixed in T10); T11 adds nullable `errorCode` to the spec; T7 renames its `publish` value to `storage`, which covers staging-folder and save-folder failures. The rest is Phase 2. |

## Shared interfaces

Tasks build in three waves. Names below are the contract; the owning task writes them, others code against them.

Wave 1 packages (`ytdlp`, `files`, `config`, fixtures) are built; read their exported APIs.

### `internal/jobstore` and `internal/jobs` (T6, wave 2)

- `jobs` declares what it relies on (D10): `Runner { Run(ctx, argv []string, on func(ytdlp.Event)) ytdlp.Result }`, `Stager { Create(jobID string) (string, error); Remove(jobID string) error }`, `Publisher { Publish(staged, stagingDir, saveDir string) (string, error) }`, and `Store { Put(ctx, Record) error; Get(ctx, id string) (Record, error); List(ctx) ([]Record, error); Delete(ctx, id string) error }` with `ErrNotFound` (the design's [Persistence](../2026-12-06-yt-dlparr-design.md#persistence) store pattern).
- `jobs.Job` is the domain job (the design's [Job](../2026-12-06-yt-dlparr-design.md#job) fields as Go types, `Phase` and `Progress` nil when not running); `jobs.Record` is its durable part plus `Attempts`.
- `type Manager`; `func New(ctx, d Deps) *Manager` (`Deps`: the four interfaces above, config values, `Now func() time.Time`, `NewID func() string`); methods `Create(ctx, url string, o ytdlp.Options) (Job, error)` (validation errors as `ytdlp.FieldErrors`), `List(ctx) []Job` (newest first), `Get(ctx, id) (Job, error)`, `FilePath(ctx, jobID, fileID string) (string, error)` (`ErrNotFound`, `ErrMissing`), `Shutdown(ctx) error`.
- `internal/jobstore`: `Memory` (`NewMemory() *Memory`), which imports `jobs` for `Record` and satisfies `jobs.Store`, and `jobstoretest.Run(t, func(*testing.T) Store)`, a conformance suite the Phase 2 `JSONL` store will also pass. `jobstore` declares its own copy of the four-method interface for the suite only.

### Spec and generated code (T9, wave 2)

- `api/openapi.yaml`, OpenAPI 3.1.1 (D11), covering the Phase 1 endpoints plus `/livez`, `/readyz` and problem responses, written to the design's spec rules.
- Go: `internal/httpapi/api/` (package `api`): `generate.go` with `//go:generate go -C ../../../tools tool oapi-codegen …` (paths relative to `tools/`; `-modfile` cannot run a tool that lives in the tools module), the spike's `oapi-codegen.yaml` (`models`, `std-http-server`, `strict-server`, `skip-prune`), and `api.gen.go`. oapi-codegen v2.9.0 and `policygen` are tools in the separate `tools/go.mod` module; the main `go.mod` has no `tool` directive.
- Web: `web/orval.config.ts` (the spike's config), generated `web/src/api/gen/`, and `web/src/api/client.ts`, a thin hand-written layer that turns generated non-2xx results into a `ProblemError` (`status`, `detail`, `fields`) for the form. `web/src/api.ts` is removed.
- `tools/cmd/policygen` (the design's [Operation policy](../2026-12-06-yt-dlparr-design.md#operation-policy)) writes `internal/httpapi/api/policy.gen.go`: `type Policy struct { MaxBodyBytes int64; Streaming, Probe, RequiresReady bool; ContentTypes []string }` and `var Policies map[string]Policy`, keyed by `ServeMux` pattern.
- `just generate` (`scripts/generate.sh`) runs `go generate ./...` (both Go generators run only via `//go:generate` in `internal/httpapi/api/generate.go`) and then Orval; `just lint` regenerates into a temp folder and fails if the committed output differs.

### `internal/httpapi` (T7, wave 3)

- `func New(d Deps) http.Handler`, `Deps { Jobs JobService; Info api.Info; UI fs.FS; AllowedHosts []string; Ready ReadyChecks }`. `httpapi` declares `JobService` (`Create`, `List`, `Get`, `FilePath`), satisfied by `*jobs.Manager`, and `ReadyChecks` (named check functions).
- A `strictServer` implements the generated `StrictServerInterface` for the JSON endpoints; `type server struct { api.ServerInterface; ... }` wraps `api.NewStrictHandlerWithOptions(...)` and overrides `GetJobFile(w, r, jobID, fileID)` with `http.ServeContent`. Phase 2 overrides the SSE method the same way.
- `mapping.go` converts between generated and domain types (`api.Options` to and from `ytdlp.Options`, `jobs.Job` to `api.Job`); `mapping_test.go` fails when a generated field is not mapped (reflection over the generated structs).
- All three generator error hooks, unknown `/api/` paths and middleware rejections return problem+json.

### Web (T8 done; T9 migrates it)

`App.tsx` calls the generated `createJob` and `getJob` through `client.ts`.

### Commands

`just record-fixtures` runs `scripts/record-fixtures.sh` (T3). `just dev` runs the Go server on the fake plus Vite (T7 rewrites `scripts/dev.sh`; `YTDLPARR_DEV_REAL=1` uses the yt-dlp on `PATH`).

## Tasks

Wave 1 (T1–T5, T8) and wave 2 (T6, T9) are done; their detail is in the code, tests and design. Wave 2: T6 and T9 in parallel. Then T10 (lint hardening and convention tests), then T11 (spec constraints and zod), then T7, then T12 (test layers and browser e2e).

### T6: Job store and job manager (wave 2)

**Files**: `internal/jobstore/{doc,memory}.go`, `internal/jobstore/jobstoretest/suite.go`, `internal/jobstore/memory_test.go`; `internal/jobs/{doc,job,store,manager,worker}.go` and tests.

**API**: As in Shared interfaces.

- The manager keeps live state (progress, cancel functions) in memory and calls `Store.Put` on every state or phase change and on publish, never on progress.
- FIFO queue with `MaxConcurrent` workers; transitions per the design's Job table.
- Running a job:
  - Create staging.
  - `BuildArgv` with the kind's template and Deno's path.
  - Run, and update phase and progress from events.
  - Publish when `saveToServer`.
  - Record `id`, `name`, `size`, `savedPath`, `finishedAt`.
- IDs are UUID v4 strings, which fit `files.Staging`'s rule.
- `Shutdown` cancels running jobs and waits.

**Tests first**:

- The `jobstoretest` suite against `Memory`: put/get/list order/replace/delete/not found/concurrent use.
- Manager with small fakes for `Runner`, `Stager`, `Publisher` and the memory store: state sequence, `Store.Put` on each transition but not on progress, failure and `second-file` results, `saveToServer: false`, `ErrMissing`, `MaxConcurrent`, list order, `-race` under concurrent `Create`/`List`.
- One integration test with the real `ytdlp.Runner` on the fake binary and real `files` types.

**Verify**: `go test -race ./internal/jobs/... ./internal/jobstore/...`.

**Out of scope**: the `JSONL` store and startup recovery (Phase 2), cancel, delete, TTL, queue cap, timeout, events.

### T9: OpenAPI spec, code generation and web client (wave 2)

**Files**: `api/openapi.yaml`; `internal/httpapi/api/{generate.go,oapi-codegen.yaml,api.gen.go,policy.gen.go}`; `tools/go.mod`, `tools/go.sum`, `tools/cmd/policygen/{main.go,main_test.go}`; root `go.mod`/`go.sum` (runtime modules only); `web/package.json` and lockfile (`orval@8.52.0` dev dependency); `web/orval.config.ts`; `web/src/api/gen/**`; `web/src/api/client.ts` and test; `web/src/App.tsx` and test (migrated); `web/src/api.ts` and `api.test.ts` (removed); `web/biome.json` (lint excludes `src/api/gen/**`); `web/vite.config.ts` (proxy `/livez`, `/readyz` instead of `/healthz`); `scripts/generate.sh`, `scripts/lint.sh` (drift check), `justfile` (`generate`).

**API**: As in Shared interfaces. The spec follows the design's HTTP API, Job, Options and Progress sections and its spec rules; every Options enum, pattern and range is in the schema. Only `api.gen.go` and `src/api/gen/` are generated; nothing generated is hand-edited.

**Tests first**: `policygen` table tests (defaults, every field, unknown key fails, non-integer `maxBodyBytes` fails, patterns built from method and path); the drift check (it fails when a committed generated file is edited, in `test-tooling.sh`); `client.test.ts` (problem+json on 400 with `fields`, 404, a non-JSON 502); the existing `App.test.tsx` cases still pass against the generated client; a Go test that `api.gen.go` builds and the spec parses (compile is enough).

**Verify**: `just generate` leaves no diff; `just check`; the generated Go imports only the standard library plus the three accepted runtime modules (`go list -deps`).

**Out of scope**: handlers (T7), SSE schemas beyond the `job`/`progress`/`job-removed` components (Phase 2).

### T10: Lint hardening and convention tests (after wave 2)

**Files**: `.golangci.yaml`; `tools/go.mod`, `tools/go.sum` (govulncheck, actionlint, gitleaks as tools); `scripts/{setup,lint,test}.sh`, `scripts/test-tooling.sh`; `.githooks/pre-commit`; `.github/workflows/check.yaml` (gitleaks and actionlint from the tools module; drop the downloaded gitleaks binary); `.gitattributes`; `biome.json` (root, new), `web/biome.json` (extends root), `tools/package.json`, `scripts/fmt.sh`, `justfile` (`fmt`); `README.md` (prerequisites); `internal/conventions/**` (new); `internal/ytdlp/usermsg.go` or similar for the typed user message; every Go or TypeScript file the new rules flag; the `doc.go` files (removed).

**API**:

- The design's [Tooling](../2026-12-06-yt-dlparr-design.md#tooling) lint list, as written.
- `internal/conventions` (package `conventions_test`, standard library plus testify): each check runs over the repo and over a `testdata/` fixture it must catch.
  - **Comments**: Go code has no comments except compiler directives and `//nolint:<linter> // <reason>`; exceptions live in `testdata/go_comments_allowlist.yaml`, each with a reason, and stale entries fail. Facts now in comments move to test names or the design.
  - **Boundary linters**: no `//nolint` for `depguard`, `gomoddirectives`, `gomodguard`, `gomodguard_v2`, `nolintlint`, `forbidigo`, `all`, or bare `//nolint`.
  - **Generated code**: a Go file has the generated header if and only if it is named `*.gen.go`; every file in `web/src/api/gen/` has Orval's header and none outside does.
  - **Cookies**: reflection over `jobs.Job`, `jobs.Record`, the generated response and event types finds no field matching `(?i)cookie`; no response or event schema in `api/openapi.yaml` has a `cookies` property.
  - **Binary dependencies**: `go list -deps ./cmd/yt-dlparr` contains no `*test` package and no testify, and only the standard library, this module and the three accepted runtime modules.
  - **User messages**: every field error and problem `detail` string is at most 25 words, one or two sentences, ending with a period.
  - **YAML extension**: no tracked `*.yml` file.
  - **Spec hygiene**: `api/openapi.yaml` has no YAML comments; no `description` exceeds 25 words; every operation has an `operationId` and a tag; every 4xx and 5xx response is `application/problem+json`.
- User-facing messages become a small typed error carrying the message (no capitalised `errors.New` and no `nolint` for them).
- `forbidigo` also forbids `time.Now` and `crypto/rand` outside `cmd/yt-dlparr` and adapter packages, and `context.Background`/`context.TODO` outside `main` and tests.
- Fixes are mechanical: no behaviour change.

**Tests first**: each convention check's fixture test fails before the check exists; `test-tooling.sh` cases: a root `go.mod` `tool` directive fails lint; an untidy `go.mod` fails lint; a staged spec change without regenerated code is refused by the pre-commit hook; a `depguard` violation fails lint.

**Verify**: `just check`; Go and Vitest test counts equal those before the task (plus the new convention tests); `go -C tools tool govulncheck ./...` and from the root clean.

**Out of scope**: new features; changing tests' meaning; converting tests to black-box packages.

### T11: Spec constraints, contract examples and zod schemas (after T10)

**Files**: `api/openapi.yaml`; `api/testdata/requests.yaml`; `tools/cmd/speccheck/` (tests only, kin-openapi); `web/orval.config.ts` (second target, `client: 'zod'`, into `web/src/api/gen/zod/`); `web/package.json` and lockfile (`zod`, the major Orval 8.52 supports); `web/src/api/gen/**` (regenerated); `web/src/App.tsx` and test; `web/src/api/contract.test.ts`; `internal/httpapi/api/*.gen.go` (regenerated).

**API**:

- The design's spec rules: every value carries the tightest true constraint. At least: path and body job IDs `format: uuid`; `url` `format: uri`, `^https?://`, 1–2048; `cookies` `maxLength`; `additionalProperties: false` on `CreateJobRequest` and `Options`; SponsorBlock categories `uniqueItems`, `minItems: 1`; `minimum` on sizes, speed, ETA and `pass`; problem `status` 400–599 and `type` `format: uri-reference`; `Retry-After` `minimum: 1`.
- `Job.errorCode`: nullable enum (`ytdlp`, `timeout`, `storage`, `interrupted`, `cookies-lost`) per the design's Job section; the manager sets `ytdlp` or `storage` in Phase 1.
- `api/testdata/requests.yaml`: `CreateJobRequest` cases, each `valid: true` or `valid: false` with the expected JSON field; at least one of each per constraint, including the cross-field rules the schema can't express (marked `schema: false`, checked only by the server).
- The form validates with the generated zod schema before submitting and shows the same inline field errors as a server 400; the server stays the authority.

**Tests first**: `speccheck` validates every schema-checkable case against the spec; `contract.test.ts` runs every schema-checkable case through the zod schema; both agree with `valid` and the field. App tests: an invalid URL shows the field error without a request.

**Verify**: `just generate` leaves no diff; `just check`.

**Out of scope**: handlers and the server-side contract test (T7).

### T7: HTTP API, middleware, main and end-to-end test (wave 3)

**Files**: `internal/httpapi/{server,strict,mapping,middleware,problem,probes,files,static}.go` and unit tests, `internal/httpapi/integration/` (tests against the real manager), `e2e/` (test-only package, lifecycle tests); `cmd/yt-dlparr/main.go` and `main_test.go` (rewritten); `scripts/dev.sh`; the `just dev` line in `AGENTS.md` and `README.md`.

**API**:

- As in Shared interfaces; statuses and problems per the design's HTTP API.
- Middleware: `http.CrossOriginProtection`, then the policy middleware driven by `api.Policies` (`Host` check when `ALLOWED_HOSTS` is set, 403, unless `probe`; content type from the spec, 415; body limit, 413; `requiresReady`, 503; `streaming`). No route-specific rule is hard-coded.
- File override: containment re-check, `http.ServeContent`, `Content-Disposition: attachment` with RFC 5987 `filename*`, 404 and 410 `/problems/missing`.
- Probes: `/livez` always `ok`; `/readyz` runs the injected checks (startup done, not shutting down, folders writable every 30 s) with `?verbose` and `/readyz/<name>`.
- Static UI from `web.FS()` with SPA fallback.
- `main` wires concrete types (config, `Check`, `Sweep`, `ytdlp.Runner`, `files`, `jobstore.Memory`, `jobs.Manager`, `httpapi`), serves with `ReadHeaderTimeout` 10 s and `WriteTimeout` 60 s (cleared for file downloads), and on SIGTERM flips readiness, calls `Shutdown`, and exits.
- `dev.sh`: builds the fake with `ytdlptest.Build`, puts it first on `PATH` (unless `YTDLPARR_DEV_REAL=1`), runs the server with temporary save folders plus Vite, and stops both on Ctrl-C.

**Tests first**:

- Handler tests through `httptest` with a fake `JobService`: every Phase 1 status and problem body, including generator decode errors as problem+json.
- Mapping completeness.
- Contract: every case in `api/testdata/requests.yaml` (T11) gets 201 or a 400 naming the same field; unknown JSON fields are a 400.
- Policy consistency: every spec operation has a registered route and a policy entry; body-limited operations declare 413; `requiresReady` operations declare 503.
- Middleware: 415, cross-origin refusal, 403 `Host`, 413, unknown `/api/x` problem 404.
- Probes: `/livez` 200; `/readyz` 503 with `Retry-After` before startup, after shutdown starts and when a folder becomes unwritable; `?verbose`; `HEAD`.
- File endpoint: non-ASCII `Content-Disposition`, `Range` 206, 410.
- Integration: a job through the real manager, memory store and fake yt-dlp over `httptest`, ending in the file download.
- E2E (`e2e/`, `TestMain` builds the binary once): ready on `/readyz`; bad config exits non-zero listing every error; missing `ffmpeg` fails the startup checks; SIGTERM turns `/readyz` 503 and exits in time.

**Verify**: `go test -race ./...`; `just dev` and a job completing in the browser; optional `YTDLPARR_DEV_REAL=1 just dev`.

**Out of scope**: SSE, cancel, delete, queue cap, free space, TTL, persistence (Phase 2).

### T12: Test layers and browser e2e (after T7)

**Files**: `justfile`, `scripts/test-{unit,integ,e2e}.sh` (replacing `test.sh`), `scripts/check.sh`, `.githooks/pre-commit`, `.github/workflows/check.yaml` (a job per layer, e2e after build); existing integration tests moved into `integration/` folders; `web/vitest.config.ts` (projects `unit`, `integ`); `web/src/**/*.integ.test.tsx` (renamed component tests); `web/package.json` (`@playwright/test`, version from the researcher); `web/playwright.config.ts`; `web/e2e/*.spec.ts`; `scripts/e2e-server.sh`; `internal/conventions` (placement check); `README.md`, `AGENTS.md` commands.

**API**: the design's [Testing](../2026-12-06-yt-dlparr-design.md#testing) layers. Playwright (Chromium only) starts the binary through `scripts/e2e-server.sh` (builds the fake and the binary, temporary data and save folders, fake first on `PATH`). Journeys: download completes and the file arrives (name and bytes) and is in the save folder; an invalid URL shows the field error without a request; the `failure` fixture shows the failed job with yt-dlp's text.

**Tests first**: the placement check's fixture (a unit test file that calls `ytdlptest.BuildFake` fails); the three journeys fail before the recipes and server script exist.

**Verify**: `just test-unit`, `just test-integ`, `just test-e2e`, `just check`; test counts per layer add up to the total before the move.

**Out of scope**: ui-check screenshots and axe (Phase 2).

## Integration and review

1. Wave 1 in parallel. When T1 lands, T3 swaps its hand-written argv for the T1 golden output. T2 switches from synthetic to recorded fixtures once T3 has recorded them. I check both swaps at integration.
2. Wave 2 (T6), then wave 3 (T7). Each runs `just check` before reporting.
3. Integration: `just setup && just check` in the tree and on a clean clone; `scripts/check-private.sh`; the owner's local identity check; `just dev` by hand.
4. `end-of-phase`: `code-reviewer` and `security-reviewer` (this phase is the bulk of the trust boundary), `docs-reviewer` (design, plan and README edits), `ui-reviewer` (bare form), one fix pass, `just check`.
5. Planned commits, after the owner's go-ahead:
   - `chore(agents): apply phase 0 retrospective and phase 1 conventions`
   - `docs(plans): verify yt-dlp argv, record phase 1 decisions and plan`
   - `feat(ytdlp): add options, url rules and argv builder`
   - `feat(ytdlp): add output parser, runner and fake yt-dlp`
   - `test(ytdlp): record audio and failure fixtures`
   - `feat(files): add staging, containment and publish`
   - `feat(config): add configuration and startup checks`
   - `test(tooling): use testify in go tests`
   - `feat(api): add openapi spec and generated server and client`
   - `feat(jobs): add job store and in-memory job manager`
   - `chore(tooling): harden linting and add convention tests`
   - `feat(api): tighten spec constraints and add zod schemas`
   - `feat(api): add http api, security middleware and server`
   - `feat(web): add bare download form`
   - `test(tooling): split unit, integration and e2e layers and add browser e2e`

## Out of scope

Every option beyond the audio-MP3 path, cookies, SSE and the broadcaster, cancel and delete, queue cap, timeout, TTL expiry, free-space checks, the shutdown deadline beyond a basic cancel-and-wait, the design-brief UI, IndexedDB history, the Dockerfile, image workflow and Renovate.
