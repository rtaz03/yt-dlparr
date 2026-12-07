# Phase 2: widen

| Field | Value |
| --- | --- |
| Design | [2026-12-06-yt-dlparr-design.md](../2026-12-06-yt-dlparr-design.md) |
| BASE | 3f0a5fda70117690b1ec320bc01018d39c7cecfe |
| Date | 2026-12-06 |

## Goal

Everything the [Phasing](../2026-12-06-yt-dlparr-design.md#phasing) row for Phase 2 lists: every v1 option, queue cap, cancel, delete, timeout, TTL expiry, free-space check, cookies end to end, SSE, the persistent JSONL job store with startup recovery and shutdown, IndexedDB history with retry and Clear history, and the UI built to the [Design brief](../2026-12-06-yt-dlparr-design.md#design-brief) and the approved mockup.

## Done when

1. Every HTTP API contract (statuses, problems, events) is covered by tests with the fake yt-dlp; every case in `api/testdata/requests.yaml` passes in the spec, zod and server layers, with no `since: 2` markers left.
2. A restart with a JSONL store requeues queued jobs, recovers crashed ones per [Persistence](../2026-12-06-yt-dlparr-design.md#persistence) and keeps finished jobs until they expire (integration tests with an injected clock).
3. `ui-check` passes (screenshots at 390 px and 1280 px, axe with no serious or critical violations) for every state in the brief: empty, form with Advanced open on each tab, cookies loaded, queued, downloading, done, failed, expired, panel empty, phone layout without save folders.
4. Playwright journeys cover: download with default options, a video download with options from every Advanced tab, cancel, retry from history, Clear history, cookies loaded and sent (the fake records that a cookies file was passed, never its text).
5. `just check` passes twice in a row and on a clean clone; reviewers have no open blocking findings; the design matches the code.

## Pinned versions

From the researcher on 2026-12-06 (yt-dlp 2026.12.06 run locally with ffmpeg and Deno; sources read at the tag).

| Tool | Version | Pinned in |
| --- | --- | --- |
| shadcn CLI | 4.24.1: `add tabs toggle-group select switch collapsible dialog sheet badge progress card sonner tooltip`; answer "n" to overwriting `button.tsx` | `web/src/components/ui/` |
| sonner | ^2.0.8 (`theme="dark"`, no `next-themes`) | `web/package.json` |
| idb-keyval | ^6.3.0 | `web/package.json` |
| fake-indexeddb | ^6.2.9 (dev) | `web/package.json` |
| @fontsource-variable/geist, @fontsource-variable/geist-mono | ^5.3.1 (self-hosted; not the `geist` package, which needs Next) | `web/package.json` |
| @axe-core/playwright | ^4.14.1 (dev) | `web/package.json` |
| Free space | `syscall.Statfs`, `Bavail * uint64(Bsize)` (`Frsize` on Linux when nonzero), `//go:build linux \|\| darwin` | `internal/files` |

## Owner decisions

The owner is away and pre-authorised autonomous phases; each row is the recommendation the plan follows, also logged for the final report.

| # | Question | Decision |
| --- | --- | --- |
| D1 | `mp4` argv: VP9 ranks above H.264 even at 1080. | Add `vcodec:h264` after `res:N` for `mp4`; mkv is the "best stream" choice (also for Premium format 616). Design updated. |
| D2 | `webm` argv: `ext:webm` picks m4a audio and the merge fails. | `ext:webm:webm`, no remux. Design updated. |
| D3 | Subtitles on audio m4a? | No: video only (other audio formats leave a sidecar and an info line). |
| D4 | `audioQuality` scope. | mp3 and m4a only (yt-dlp ignores it for opus, flac, wav). Validation and UI follow. |
| D5 | `--max-filesize` skips are silent (exit 101, no file). | Exit 0/101 with no file is `failed` (`ytdlp`) with the design's message; the HLS/DASH gap is documented. |
| D6 | Mention Premium in the Sign-in tab? | One line: "With YouTube Premium cookies, choose MKV for the highest-bitrate streams." |
| D7 | Where cookie text is validated and written. | New leaf package `internal/cookies` (validate, write `0600`/`O_EXCL`, remove, sweep); `jobs` declares the interface it uses. |
| D8 | Event fan-out owner. | `jobs` publishes events to a broadcaster in `jobs` (64-event subscriber channels, progress throttled to 2 per second per job); `httpapi` only streams them. |
| D9 | TTL expiry cadence. | A ticker every minute with an injected clock; expiry removes the record, the staging folder and emits `job-removed`. |
| D10 | Queue cap. | `MAX_QUEUED` counts `queued` jobs only. |
| D11 | Free-space check. | On `Create`: the data folder and the kind's save folder (when saving) must each have at least `MIN_FREE_SPACE`; 507 otherwise. |
| D12 | Go e2e lifecycle tests (stashed). | Still waiting on the owner's `forbidigo` decision; Phase 2 covers lifecycle in-process (integration tests driving `cmd`'s `run` with a fake runner path) and leaves the stash untouched. |

## Shared interfaces

Wave A tasks create these; wave B and C code against them exactly. Changing one means telling the coordinator.

### `internal/ytdlp` (T1)

- `Options.Validate` accepts every option (no "Not supported yet"); `audioQuality` only with mp3/m4a (D4); subtitles video only.
- `ArgvConfig` gains `CookiesFile string` (adds `--cookies=<path>` when set) and `MaxFilesize string` (adds `--max-filesize=<v>`).
- `Result` exposes enough to tell "no file reported" (`ErrNoFile`, alongside `ErrMultipleFiles`).

### `internal/jobstore` (T2)

`func Open(path string) (*JSONL, error)`; `(*JSONL).Put/Get/List/Delete` as `jobs.Store`; `Close() error` flushes; `ErrCorrupt` never returned to callers (bad lines are skipped and the file kept as `jobs.jsonl.corrupt-<time>`). Passes `jobstoretest.Run`.

### `internal/cookies` (T3)

`func Validate(text string) error` (returns a typed user message; never echoes content); `type Jar struct{ Dir string }` with `Path(jobID) string`, `Write(jobID, text string) error` (folder `0700`, file `0600`, `O_EXCL`), `Remove(jobID string) error` (absent is fine), `Sweep() error` (empties the folder).

### `internal/files` (T3)

`func FreeSpace(path string) (uint64, error)`.

### `internal/config` (T4)

`Config` gains `MaxQueued int`, `JobTimeout time.Duration`, `StagingTTL time.Duration`, `MinFreeSpace uint64` (parses `1GiB`, `500MB` style sizes, binary and decimal), `MaxFilesize string` (`^\d+[KMG]?$`), validated with the other settings.

### Spec (T5)

`POST /api/jobs/{jobId}/cancel` (200 job, 404, 409), `DELETE /api/jobs/{jobId}` (204, 404, 409), `GET /api/events` (`text/event-stream`, `x-ytdlparr-policy: {streaming: true}`), 429 and 507 on create, `Info.limits` (`maxFilesize: string|null`, `maxQueued: integer`), `cookies` accepted on create (validation per [Cookies](../2026-12-06-yt-dlparr-design.md#cookies)). Event payload schemas `Job`, `Progress`, `JobRemoved` already exist.

### `internal/jobs` (T7)

- `Create(ctx, url string, o ytdlp.Options, cookies string) (Job, error)`; errors `ErrQueueFull`, `ErrLowDisk`, `*ValidationError`, `ErrShuttingDown`.
- `Cancel(ctx, id) (Job, error)` and `Delete(ctx, id) error`; errors `ErrNotFound`, `ErrConflict`.
- `Subscribe() (<-chan Event, func())`; `type Event struct{ Kind EventKind; Job *Job; Progress *Progress; RemovedID string }`, kinds `EventJob`, `EventProgress`, `EventRemoved`. A subscriber that falls 64 events behind has its channel closed.
- `Deps` gains `Cookies CookieJar` (`Write`, `Remove`), `FreeSpace func(string) (uint64, error)`, `MinFreeSpace uint64`, `MaxQueued int`, `JobTimeout`, `StagingTTL time.Duration`, `MaxFilesize string`.
- `New` loads the store and runs startup recovery before returning; `Shutdown` requeues running jobs and flushes.

### Web (T6 owns the shell; T9 and T10 fill it)

- `web/src/App.tsx` (T6): page, header (`Header` with versions and a "Downloads (n)" button), `<DownloadForm />` slot (T9), `<DownloadsPanel open onOpenChange />` slot (T10), `<Toaster />`.
- `web/src/lib/cookies.ts` (T9): `loadCookies(): Promise<SavedCookies | undefined>`, `saveCookies(text)`, `removeCookies()`, `summarise(text): {entryCount, domains}`; IndexedDB key `cookies`.
- `web/src/lib/history.ts` (T10): `recordJob(job)`, `listHistory()`, `removeRecord(id)`, `clearHistory()`; store `jobs`.
- `web/src/lib/jobs-context.tsx` (T10): `useJobs()` returning `{jobs, activeCount, submit(request), cancel(id), remove(id), retry(record)}`; T9's form calls `submit`, so T10 publishes this file first as a stub with that signature.

## Tasks

Wave A: T1–T6 in parallel. Wave B: T7–T10 in parallel. Wave C: T11. Parallel implementers never edit the design; they report design text for the coordinator.

### T1: Every option, cookies and size limit in argv

**Files**: `internal/ytdlp/**` (not `integration/` tests owned elsewhere: none are), `scripts/record-fixtures.sh`, `internal/ytdlp/testdata/fixtures/**`, `api/testdata/requests.yaml` (only cases whose validity changes with D4).

**API**: as in Shared interfaces; argv per the design's [Options](../2026-12-06-yt-dlparr-design.md#options) and [Argv](../2026-12-06-yt-dlparr-design.md#argv) tables with D1–D5. Record a `video` fixture (default video options, mp4) with the pinned recorder, and add fake scenarios: `video`, `no-file` (exit 101 with no `YTDLPARR_F`), `slow` (progress for several seconds, for cancel and timeout tests), `cookies-check` (fails unless `--cookies` names an existing file).

**Tests first**: argv table rows for every option and combination the tables name (including `vcodec:h264`, `ext:webm:webm`, `all,-live_chat`, both SponsorBlock modes, `--no-embed-chapters`, `--cookies`, `--max-filesize`); validation rows for D3 and D4; `ErrNoFile`; the recorder drift test still passes.

**Verify**: `just test-unit`, `just test-integ`.

**Out of scope**: jobs, HTTP, web.

### T2: JSONL job store

**Files**: `internal/jobstore/{jsonl.go,jsonl_test.go}`, `internal/jobstore/integration/**` if needed.

**API**: as in Shared interfaces and [Persistence](../2026-12-06-yt-dlparr-design.md#persistence): whole-file atomic rewrite (temp, fsync, rename, fsync folder), writes serialised and coalesced, corrupt lines skipped and the original kept.

**Tests first**: the conformance suite against `JSONL`; reopen returns what was put; a torn last line and a garbage line are skipped and the corrupt copy exists; a failing rename leaves the old file intact and returns the error; concurrent `Put` under `-race`; `Close` flushes.

**Verify**: `go test -race ./internal/jobstore/...`.

**Out of scope**: recovery logic (T7).

### T3: Cookies jar and free space

**Files**: `internal/cookies/**`, `internal/files/{freespace.go,freespace_test.go}`, `.golangci.yaml` only to add a new `cookies-is-a-leaf` depguard rule like its peers (a new restriction, never a widened one).

**API**: as in Shared interfaces and [Cookies](../2026-12-06-yt-dlparr-design.md#cookies): at most 200 KiB, UTF-8, no NUL, each non-blank line a comment or 7 tab-separated fields.

**Tests first**: validation table (valid export, `#HttpOnly_` lines, 6 fields, NUL, invalid UTF-8, over 200 KiB) with a sentinel proving messages never contain the text; file and folder modes; `O_EXCL` refuses an existing file; `Sweep`; `FreeSpace` returns a positive number for a temp folder and an error for a missing one.

**Verify**: `just test-unit`.

**Out of scope**: wiring.

### T4: Remaining settings

**Files**: `internal/config/**`.

**API**: as in Shared interfaces and [Configuration](../2026-12-06-yt-dlparr-design.md#configuration); `Usage` lists them; errors reported with the others.

**Tests first**: parse and reject rows for each new setting (durations, `1GiB`, `500MB`, `0`, negative, bad `MAX_FILESIZE`).

**Verify**: `just test-unit`.

**Out of scope**: using them.

### T5: Spec for the Phase 2 endpoints

**Files**: `api/openapi.yaml`, regenerated `internal/httpapi/api/*.gen.go` and `web/src/api/gen/**`, `internal/httpapi/{strict.go,server.go}` (stub methods only, returning a 501 problem), `api/testdata/requests.yaml` (cookies cases), `tools/cmd/speccheck` if new cases need it.

**API**: as in Shared interfaces, following the spec rules (tightest constraints, concise descriptions, problem responses).

**Tests first**: speccheck and zod contract cases for cookies (valid, too long, NUL); the policy consistency test covers the new operations (429/507 declared; events streaming).

**Verify**: `just generate` leaves no diff; `just check`.

**Out of scope**: handler logic (T8).

### T6: UI foundation

**Files**: `web/package.json` and lockfile, `web/src/components/ui/**` (new shadcn components; keep our `button.tsx` and `input.tsx`), `web/src/index.css`, `web/src/main.tsx`, `web/src/App.tsx` (shell with slots), `web/src/components/header.tsx`, `web/e2e/ui-check.spec.ts`, `web/playwright.config.ts` (a `ui-check` project), `.agents/skills/ui-check/SKILL.md` (now that Playwright and axe exist).

**API**: brief's page, colour, type and accessibility rules: `#0f0f0f` page, red radial glow, Geist and Geist Mono, neutral tokens, `#8f8f8f` boundaries, 2 px light focus ring, reduced motion. The approved mockup is the visual reference (the coordinator gives its local copy). Slots render placeholders until T9 and T10 land.

**Tests first**: `ui-check.spec.ts` runs axe on the shell and fails on serious or critical violations; App test that the header shows versions from `/api/info` and the Downloads button names its count.

**Verify**: `just test-integ`, the ui-check project, `just check`.

**Out of scope**: form and panel behaviour.

### T7: Job manager lifecycle

**Files**: `internal/jobs/**`.

**API**: as in Shared interfaces, per [Job](../2026-12-06-yt-dlparr-design.md#job) (transitions, cancel as a request, D13 rules), [Persistence](../2026-12-06-yt-dlparr-design.md#persistence) (startup recovery: queued unchanged, crash recovery with cap 3, crashed while saving fails, cookies-lost, expired dropped), [Events](../2026-12-06-yt-dlparr-design.md#events), timeout (`errorCode: timeout`, "timed out"), TTL expiry (D9), queue cap (D10), free space (D11), cookies lifecycle (written on create, removed when the run ends or the job ends without running), D5 messages.

**Tests first**: each transition and its 409s; cancel while queued, running, saving (waits for publish), after completion (stands); delete removes staging, never saved files; timeout with an injected clock and the `slow` fake; TTL expiry emits `job-removed`; each recovery rule against a memory store seeded with records; queue full; low disk; cookies written `0600` and removed in every ending; broadcaster: order, throttle, slow subscriber closed; `-race` stress.

**Verify**: `just test-unit`, `just test-integ`.

**Out of scope**: HTTP and wiring.

### T8: HTTP handlers for Phase 2

**Files**: `internal/httpapi/**` (not `api/`), `api/testdata/requests.yaml` (remove `since: 2` markers).

**API**: cancel, delete, events (plain `(w, r)` override: `ResponseController` clears the deadline and flushes, `: ping` every 15 s with an injected ticker, client disconnect unsubscribes), 429, 507, cookies validation as `fields.cookies`, `Info.limits`, `/readyz/job-store` from an injected check; the `JobService` interface grows to match T7.

**Tests first**: handler unit tests with a fake `JobService` for every new status and problem; SSE: headers, event framing, heartbeat, disconnect; integration: every request case with the real manager; the cookie sentinel never appears in responses, events or logs.

**Verify**: `just test-unit`, `just test-integ`.

**Out of scope**: `cmd` wiring.

### T9: Download form and Advanced options

**Files**: `web/src/components/form/**`, `web/src/lib/cookies.ts`, `web/src/lib/options.ts` (form state ↔ `Options`), their tests.

**API**: the brief's Form and Advanced options rows: pill URL field with the button inside, Type pills, Quality/Format selects, save and browser switches (hidden without a save folder), Advanced toggle with Subtitles, Embed, SponsorBlock, Sign-in tabs, non-default notes on tabs, flag hints, hidden versus disabled-with-reason rules (thumbnail with WAV, audio quality with opus/flac/wav, Use cookies without saved cookies), the cookies Dialog (file picker or paste, summary, Replace, Remove, D6 line, export steps). Field-for-field with `ytdlp.Options` (a test compares the zod schema's keys with the form's).

**Tests first**: integration tests per tab and rule; options mapping unit tests; cookies summary and storage with `fake-indexeddb`; the request sent includes `cookies` only with `useCookies`.

**Verify**: `just test-unit`, `just test-integ`.

**Out of scope**: the panel and history.

### T10: Downloads panel, events and history

**Files**: `web/src/components/downloads/**`, `web/src/lib/{history,events,jobs-context}.ts*`, their tests.

**API**: the brief's Downloads panel row and [Browser history](../2026-12-06-yt-dlparr-design.md#browser-history): docked panel on wide screens, Sheet on narrow ones, cards with badges, progress bar with `aria-valuetext`, speed and ETA, Done with name, saved path and Download link, Failed with verbatim error, Retry and Remove, Expired, empty state, Clear history; `EventSource` with refetch on every (re)connect; auto-download only in the creating tab; Sonner toasts for state changes; Retry sends saved cookies when the record had `useCookies`, else opens the Sign-in tab.

**Tests first**: history merge (server first, then local as Expired), event handling (job, progress, removed, reconnect refetch), auto-download only in the creating tab, Retry with and without saved cookies, Clear history, progress `aria-valuetext`.

**Verify**: `just test-unit`, `just test-integ`.

**Out of scope**: the form.

### T11: Wiring, lifecycle and journeys (wave C)

**Files**: `cmd/yt-dlparr/**`, `internal/httpapi/integration/**` (lifecycle tests), `web/e2e/**`, `scripts/e2e-server.sh`, `README.md` (Configuration stays Phase 4; only Development notes), `AGENTS.md` if commands change.

**API**: `main` opens `jobstore.JSONL` at `<dataDir>/jobs.jsonl`, sweeps cookies and orphaned staging at startup, wires `cookies.Jar`, `files.FreeSpace` and the new settings, adds the `job-store` readiness check, and on SIGTERM flips readiness, calls `Shutdown`, closes the store.

**Tests first**: in-process lifecycle tests (`run` with temp folders and the fake): restart recovery across two runs on one data folder; SIGTERM requeue then restart completes the job; Playwright journeys from Done-when 4 and the ui-check states from Done-when 3.

**Verify**: `just check` twice, then the clean-clone run.

**Out of scope**: Docker (Phase 3).

## Integration and review

The coordinator integrates each wave, runs `just check`, and commits per task. Reviewers at the end: code, security, docs and UI (with ui-check screenshots). Planned commits:

- `feat(ytdlp): support every v1 option, cookies and the size limit`
- `feat(jobs): add the jsonl job store`
- `feat(files): add the cookies jar and free-space check`
- `feat(config): read queue, timeout, ttl, free-space and size settings`
- `feat(api): specify cancel, delete, events and cookies`
- `feat(web): build the ui shell, theme and ui-check`
- `feat(jobs): add cancel, delete, timeout, expiry, recovery and events`
- `feat(api): serve cancel, delete, events and cookies`
- `feat(web): add the full form and advanced options`
- `feat(web): add the downloads panel, live events and history`
- `feat(api): wire the persistent store and lifecycle`

## Out of scope

Docker image, compose, smoke script and Renovate (Phase 3); the README quickstart and configuration docs (Phase 4); the stashed Go e2e lifecycle tests (owner decision).
