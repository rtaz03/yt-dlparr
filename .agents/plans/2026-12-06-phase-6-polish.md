# Phase 6: polish from the comparison review

| Field | Value |
| --- | --- |
| Design | [2026-12-06-yt-dlparr-design.md](2026-12-06-yt-dlparr-design.md) |
| BASE | 754a8d3ace1ab3b0e5d4d2779c4f5a55a5141639 |
| Date | 2026-12-06 |

## Goal

Apply what the owner picked from the Radarr, Sonarr, Jellyfin and linuxserver.io comparison, and move the download form to react-hook-form. Scheduled rebuilds and a `UMASK` setting are on hold.

## Done when

1. The server refuses to start without `YTDLPARR_ALLOWED_HOSTS`, with a clear message; `*` accepts any host on purpose. The quickstart, `docker/compose.yaml`, smoke, e2e and docs set it.
2. `YTDLPARR_LOG_LEVEL` (`debug`, `info`, `warn`, `error`; default `info`) controls the slog level; debug logs carry yt-dlp's stderr lines.
3. The UI shows a banner while `/readyz` reports a problem, and a hint when the bundled yt-dlp is 60 or more days old.
4. `SECURITY.md`, `CONTRIBUTING.md`, `docs/how-to/release.md` and issue forms exist; the README never references `AGENTS.md` (convention test); the image workflow no longer pushes `sha-<short>` tags; the README says `user:` replaces `PUID`/`PGID`; the design records why there is no built-in auth and why Orval's query hooks were not adopted.
5. The download form runs on react-hook-form with zod still loaded on demand, and every existing form behaviour test still passes.
6. `just check` passes twice and on a clean clone; code, security, docs and UI reviewers have no open blocking findings.

## Owner decisions

Taken by the owner in conversation on 2026-12-06; the rest are recommendations, applied and logged.

| # | Question | Decision |
| --- | --- | --- |
| D1 | Required allowed hosts | Owner: yes, with `*` to opt out. Empty or unset fails startup; the message names the variable and the `*` opt-out. Probes stay exempt. |
| D2 | Health banner source | Poll `/readyz?verbose` every 30 s with `useInterval` (usehooks-ts) while the tab is visible; show failing checks' names in plain words. `/readyz` is in the spec but filtered out of the Orval client; add a `probes` tag client or a small typed fetch. |
| D3 | yt-dlp age | From `/api/info`'s `ytdlpVersion` (`YYYY.MM.DD`) with date-fns `parse` and `differenceInCalendarDays`; 60 days; text: "yt-dlp is N days old. If downloads fail, update the image." No network call. |
| D4 | Log level | Env var and flag per the Configuration convention; the README settings table and its convention test include it. |
| D5 | SECURITY.md | Points to GitHub's private vulnerability reporting (the owner enables it after the push); supported versions: the latest release. |
| D6 | Issue forms | Bug form asks for the image tag, the yt-dlp version from the header, whether `docker run --rm --entrypoint yt-dlp <image> <url>` fails too, and logs at `debug`; a feature form; `config.yml` turns off blank issues and links SECURITY.md. |
| D7 | react-hook-form | Owner: adopt. Controllers through shadcn's Field components; server 400 fields through `setError`; a custom resolver imports the zod schema on first validation; `routeErrors` stays for the closed popover. |
| D8 | Tab title | Already done. |

## Tasks

T1, T2, T3 and T5 run in parallel; T1 and T5 both touch `README.md` (T1 the settings table and quickstart, T5 the Development section), so T5 edits only its section. T4 (react-hook-form) runs after T3, since both edit the web app.

### T1: Required allowed hosts and log level (Go)

**Files**: `internal/config/*`, `internal/httpapi` host middleware if the `*` rule lives there, `internal/app/*`, `cmd/yt-dlparr/main.go`, `e2e/`, `scripts/smoke.sh`, `scripts/run-image.sh`, `docker/compose.yaml`, `web/e2e` server setup, `README.md` settings table and quickstart, `docs/how-to/deploy.md`.

**Tests first**: config refuses empty and accepts `*` and a list; middleware accepts any host with `*`; log level parsing and the debug stderr lines; the README table test fails until the row exists.

### T2: Repo hygiene and CI tags

**Files**: `SECURITY.md`, `.github/ISSUE_TEMPLATE/{bug.yml,feature.yml,config.yml}`, `.github/workflows/image.yaml` (drop `type=sha`), `scripts/test-tooling.sh` if a test pins the tag list, the design (Tags, Security, Decisions: no auth, rejected Orval query hooks).

**Verify**: actionlint; `just lint`.

### T5: Contributor and release docs

**Files**: `CONTRIBUTING.md` (new), `docs/how-to/release.md` (new), `README.md` (Development section), `AGENTS.md` (link to both where it would otherwise repeat them), `internal/conventions/readme_test.go` and its fixture, `.github/ISSUE_TEMPLATE/config.yml` link if T2 lands first.

**API**: `CONTRIBUTING.md` is for humans: prerequisites, `just setup`, the dev loop (`just dev`), the test layers and `just check`, commit format and scopes, how to add an option (pointing at the design's Options and Argv), how fixtures are recorded, and the review expectations. `docs/how-to/release.md` is a how-to: Renovate PRs (yt-dlp with `just record-fixtures`, Deno licence diff, FFmpeg with `scripts/pin-ffmpeg.sh`), updating `CHANGELOG.md`, tagging `vX.Y.Z`, approving the `release` environment, reviewing and publishing the draft release with its source and notices assets, and checking the published image. The README links CONTRIBUTING and the docs, and never `AGENTS.md`; AGENTS.md may link the README, CONTRIBUTING or docs.

**Tests first**: a convention check that `README.md` contains no link to or mention of `AGENTS.md`, with a fixture README that does.

### T6: Job metadata (title, channel, duration, site)

**Files**: `internal/ytdlp` (argv, parse), `internal/jobs` (Job.meta), `internal/jobstore` round-trip, `api/openapi.yaml` + `just generate`, `scripts/record-fixtures.sh` and re-recorded fixtures, the job card in `web/src`, the design (Argv, Job, Events), conventions if the argv allowlist test needs the new print.

**API**: one more fixed argv entry, `--print=before_dl:YTDLPARR_M %(.{title,uploader,duration,extractor_key,playlist_title,playlist_count})j`, verified by the researcher at the pinned yt-dlp. The runner parses `YTDLPARR_M` lines into an optional `meta` {title, uploader, durationSeconds, site, playlistTitle, playlistCount}; strings are length-capped and control characters stripped. The first item sets `meta`; for playlists the card shows playlistTitle and "N items". The manager stores `meta` on the job and publishes a `job` event; the store persists it. No thumbnails (third-party image requests and CSP; rejected in Alternatives). The card: title (two-line clamp) on top, muted "Site · Channel · 12:34", then the existing kind/quality line; falls back to the URL until meta arrives or when the job fails before extraction.

**Tests first**: argv allowlist; parser (valid, missing fields, oversized, control chars, non-JSON); manager publishes meta once; store round-trip of meta and of jobs without it; httpapi response schema; web card with and without meta, playlist, long title clamp (MSW + faker); ui-check states.

**Order**: after T1 (shares `internal/ytdlp/run.go`) and alongside or after T4 (shares the card's folder).

### T7: Timeouts and retries in one place, stall timeout, yt-dlp network flags

**Files**: `internal/config` (one `Timings`/limits struct with every duration and retry count, defaults, env parsing, validation), `internal/app` (wires values into each package), `internal/ytdlp/argv.go` and `run.go`, `internal/jobs` (stall timer in the worker), `internal/httpapi` (ping interval, Retry-After), `/api/info` (`eventsRetryMs` or similar, so the web reconnect delay comes from the server), `web/src/lib/events.ts`, `internal/conventions` (no duration literals in production Go outside `internal/config`, with a fixture), README settings table, `docker/compose.yaml` comments, the design (Configuration, Argv, Job, Decisions, Alternatives), `CHANGELOG.md`.

**API** (from the researcher's notes, 2026-12-06, yt-dlp 2026.12.06):

- Every time value is a Go duration; yt-dlp gets seconds via `strconv.FormatFloat(d.Seconds(), 'f', -1, 64)`.
- New env vars: `YTDLPARR_SOCKET_TIMEOUT` `20s` (1s–10m), `YTDLPARR_RETRIES` `10` (0–100; used for both `--retries` and `--fragment-retries`), `YTDLPARR_STALL_TIMEOUT` `10m` (1m to `JOB_TIMEOUT`, and greater than `(retries+1) × (socket timeout + 30s retry sleep max)`), `YTDLPARR_PROXY` (optional; a secret: never in logs, errors, `/api/info`, events or debug argv logging), `YTDLPARR_LIMIT_RATE` (optional, yt-dlp rate syntax validated like `MAX_FILESIZE`). Retry sleep (exp 1s to 30s) and concurrent fragments (1) are fixed named defaults in the config struct, not env vars (owner: smaller surface; yt-dlp owns transient retries, the user owns the rest via Retry; no Go-side reruns; `--no-quiet` is the next step if stalls confuse users).
- Fixed argv additions in the allowlist: `--socket-timeout`, `--retries`, `--fragment-retries`, `--extractor-retries=3`, `--file-access-retries=3`, `--retry-sleep=http:exp=S:M`, `fragment:` and `extractor:` (omitted when sleep is 0), `--concurrent-fragments`, `--abort-on-unavailable-fragments` (owner: a missing fragment fails the job), `--limit-rate` and `--proxy` only when set.
- Stall timeout: any stdout or stderr line resets it; it pauses between a `YTDLPARR_PP` started and finished (the job timeout bounds FFmpeg). Firing kills the group like the job timeout and fails with `errorCode: stalled`, "The download stopped making progress." Uses the injected clock.
- Fixed internal values (kill grace 5s, shutdown 9s, HTTP server timeouts, ping 15s, progress throttle 500ms, folder check 30s, healthcheck 3s, version check 30s, crash attempts 3, extractor and file-access retries 3, web reconnect 3s) live in the same struct as named defaults; only the env vars above are user-settable.
- No per-job network options; `--no-quiet` not adopted (owner; revisit if users report confusing stalls).

**Tests first**: config parsing and every range and the stall-vs-retry validation; proxy redaction (config error, logs, info); argv golden for defaults, sleep 0, proxy and limit-rate; stall fires on silence, resets on a line, pauses during post-processing (fake yt-dlp `hang` and a new `slow-pp` scenario); `stalled` error code in OpenAPI and the web error copy; the duration-literal convention with its fixture; web reconnect delay from info.

**Order**: after the concurrency fix pass (shares `internal/app`, `internal/jobs`, `internal/ytdlp`), before T6.

### T9: Progress through every stage

**Files**: `internal/ytdlp` (parse the `YTDLPARR_PP` postprocessor name into a step), `internal/jobs` (step tracking, size-based estimate, saving bytes), `internal/files` (copy progress callback), `api/openapi.yaml` + `just generate`, the job card in `web/src`, the design (Events, Job, Design brief), fake yt-dlp scenarios.

**API**:

- Progress gains `step`: an enum (`download-video`, `download-audio`, `download`, `merge`, `extract-audio`, `embed-thumbnail`, `embed-metadata`, `sponsorblock`, `embed-subtitles`, `convert`, `save`, `other`) mapped from yt-dlp's postprocessor names (`Merger`, `FFmpegExtractAudio`, `EmbedThumbnail`, `FFmpegMetadata`, `SponsorBlock`/`ModifyChapters`, `FFmpegEmbedSubtitle`, `FFmpegVideoRemuxer`/`FFmpegVideoConvertor`; unknown names become `other`, never echoed raw), plus `stepPercent` (0–100 or null when it can't be measured).
- Download passes keep their real percent; with two passes the step says video or audio from the format's `vcodec`/`acodec` when the progress line carries it, else plain `download`.
- FFmpeg copy steps (`merge`, `embed-thumbnail`, `embed-metadata`, `sponsorblock`, remux) estimate `stepPercent` from the growing output file's size against the inputs' total, sampled every second on the injected ticker inside the job's staging folder only, capped at 99 until the step finishes. Transcodes (`extract-audio`, `convert`) have no estimate (indeterminate).
- `save` reports real bytes during the cross-device copy; a link is instant.
- Throttled like other progress (500 ms).
- `--no-quiet` joins the fixed argv (owner, after an isolated test on 2026-12-06 with yt-dlp 2026.12.06 against a stalling and a dropping local server, `/private/tmp/claude-501/s/322962837497/scratchpad/noquiet/`): retries print `[download] Got error: <reason>. Retrying (n/m)...` and `Sleeping N seconds ...` on stdout; tagged lines keep their format (post-processing moves from stderr to stdout, harmless since both streams are read); errors stay `ERROR:` lines; exit codes are unchanged. Parse `Retrying (n/m)` (and `Retrying fragment N (n/m)`) into progress `retry: {attempt, max}` cleared by the next progress line; every such line resets the stall timer. Filter yt-dlp's informational chatter (`[generic]`, `[info]`, `[download] Destination:`, `Aborting remaining downloads`, `Sleeping`) out of the untagged-line error fallback and keep it at debug in the log. The card shows "Retrying (2/3)" in the stage line. Update the design's Argv list and remove `--no-quiet` from Alternatives; re-record fixtures (or add the lines in the recorder's format) and add a fake yt-dlp `retry` scenario.

**Web**: the card shows the current step in words ("Merging video and audio", "Embedding thumbnail", "Saving to server") with a determinate bar when `stepPercent` is set and an indeterminate shadcn-style bar otherwise (respecting `prefers-reduced-motion`); finished steps collapse into a muted line ("Downloaded 7.0 GB · merged"). Screen readers get the step name change politely, never every percent.

**Tests first**: postprocessor name mapping including unknown; size estimate with an injected file-size function and ticker (grows, caps at 99, stops on finish, ignores files outside staging); saving progress from the copy; OpenAPI schema; web card for each step type, indeterminate with reduced motion, announcements; ui-check states for merge-with-percent and extract-audio-indeterminate.

**Order**: after T6 (shares the runner, progress events and the card), before T8.

### T11: Remove always deletes on the server

**Files**: `api/openapi.yaml` + `just generate`, `internal/httpapi` (delete handler), `internal/jobs` if `Delete` reports not-found, `web/src/lib/jobs-context.tsx`, tests, the design's HTTP API row.

**API**: `DELETE /api/jobs/{jobId}` is idempotent: an unknown or already-removed ID returns 204 and does nothing (owner: "if the backend can't find anything, it can just no-op"); 409 stays for a job that isn't terminal; the response never says whether the ID existed. The web's Remove always calls DELETE, for live jobs and for expired history records alike, then removes the local record; a 409 or network error keeps the card and toasts, as today.

**Tests first**: handler returns 204 for an unknown UUID and for a second delete; still 409 for a running job; still 400 for a malformed ID; web Remove calls DELETE for an expired record (MSW) and removes it on 204.

**Order**: right after T6 (both touch the spec and generated code).

### T10: Staging folder setting for instant saves

**Files**: `internal/config` (new setting and validation), `internal/app` (wiring, startup device check), `internal/files` (staging root parameter, sweep), `internal/jobs` if it builds staging paths, `docker/compose.yaml`, `docs/how-to/deploy.md`, README settings table, the design (Configuration, Publish algorithm, Container, Persistence), `CHANGELOG.md`, smoke if it asserts paths.

**API**:

- `YTDLPARR_STAGING_DIR`, default `<data dir>/staging` (today's path). Validated with the save folders: writable, resolved through symlinks, never equal to, inside or containing a save folder or the data folder's job store; may sit beside the save folders on the same mount (for example `/media/.yt-dlparr-staging`).
- At startup, compare the device IDs (`stat` `Dev`) of staging and each save folder; when they differ, log one warning naming the settings, never the paths' contents: "Saving to the video folder will copy files. Put YTDLPARR_STAGING_DIR on the same mount for instant saves." Not a failure, not a readiness check.
- The startup sweep and TTL expiry use the configured staging root; the job store stays in the data folder.
- `docker/compose.yaml`: keep today's layout as the default, with a commented alternative that mounts one media parent (`/srv/media:/media`) and sets video, audio and staging under it.
- Deploy guide: why separate mounts force a copy (hard links never cross mounts, even on one disk), the one-mount layout, and telling media servers (Jellyfin, Plex) to ignore the hidden staging folder.

**Tests first**: config defaults, validation (inside, containing, equal, unwritable), the device-mismatch warning with an injected stat, sweep and expiry under a custom root, an integration test that a same-mount layout publishes by link (no copy) and a split one copies.

**Order**: after T6, before T9.

### T12: Jellyfin-readable dates and audio album

**Files**: `internal/ytdlp/argv.go` and tests, recorded fixtures if the argv golden needs them, the design (Argv, Options `embedMetadata`), `CHANGELOG.md`.

**API**: when `embedMetadata` is on, add fixed argv `--parse-metadata=%(upload_date>%Y-%m-%d|)s:%(meta_date)s` (Jellyfin parses `date` as a year and a DateTime; `20240131` became year 20240131 with no premiere date), and for audio jobs `--parse-metadata=%(album,channel,uploader|)s:%(meta_album)s` (a real album is kept). Verified by the researcher on 2026-12-06 at yt-dlp 2026.12.06: the `|` default prevents a literal `NA`; a missing upload date writes nothing.

**Tests first**: argv golden with and without `embedMetadata`, video and audio; a fake-yt-dlp or recorded-fixture check is not needed since the values never reach our parser. Optional: an image-level smoke step that ffprobes `date=YYYY-MM-DD` on the `--full` download.

**Order**: with T10 (small, touches argv only). Also in this batch: when the proxy is SOCKS, add the fixed `--match-filter=!is_live` so live streams (which yt-dlp hands to FFmpeg, bypassing a SOCKS proxy) are refused with the user message "Live streams can't go through a SOCKS proxy." instead of leaking the real IP (coordinator decision, conservative; owner may relax).

### T13: Logging and observability audit

**Files**: every non-generated Go package that logs (`internal/app`, `jobs`, `jobstore`, `ytdlp`, `files`, `httpapi`, `config`, `cmd/yt-dlparr`), a new small `internal/logattr` (or constants in an existing leaf package) for the key vocabulary, `internal/conventions`, the design (a new Logging section), README settings table, `CHANGELOG.md`.

**API**: audit first, then fix. The audit is a table of every lifecycle event and whether it is logged, at which level, with which attributes. Target events:

- Startup: version, commit, Go version, tool versions, the effective non-secret settings (one line), listen address; config errors.
- Shutdown: each step with its duration (readiness off, manager drain, server drain, store close) and anything cut short.
- HTTP: one access line per request at info for writes and errors, debug for reads, probes and static files: method, route pattern (not the raw path), status, bytes, duration, request ID; SSE connect and disconnect with stream count; refused Host or CSRF with the reason; recovered panics with stack.
- Jobs: created, started, phase changes, retries (from `--no-quiet` once T9 lands), stall, timeout, cancel, completed (duration, bytes, file count, publish mode link or copy), failed (errorCode, exit code), expired, evicted, recovered on startup; queue depth on change at debug.
- Store and files: write failures and recoveries, corrupt lines, sweep results, free-space refusals, readiness transitions (log once per change, not per probe).

Attribute vocabulary, fixed keys defined once: `job_id`, `request_id`, `route`, `status`, `duration_ms`, `bytes`, `phase`, `state`, `error_code`, `exit_code`, `attempt`, `component`, `url_host` (the URL's host only at info; the full URL never at info, since queries can carry tokens; at debug the URL with its query redacted). Cookies, the proxy and cookie file paths never appear (existing rule).

Request IDs: generate one per request (injected `Deps.NewID`), put it in the context and the slog handler, return it as `X-Request-Id`, and include it in problem responses so a user's error can be matched to a log line; jobs log the request ID that created them.

Format: `YTDLPARR_LOG_FORMAT` `text` (default) or `json` for log collectors.

Metrics: none for now (owner, 2026-12-07); record in Alternatives.

**Tests first**: a test handler captures records; each lifecycle event emits exactly one record with the required keys; a convention test fails on log calls using string-literal keys outside the vocabulary (fixture); a planted cookie, proxy secret and URL query token never reach any record; access log routes are patterns; request ID round-trips into the header, the problem body and the job's log lines.

**Order**: after T9 (retry lines) and before T8 (T8's comment and redundancy audit should see the final logging code).

### T14: Contain template directory parts

**Problem** (researcher, 2026-12-07, run against yt-dlp 2026.12.06 in the image): `sanitize_filename` leaves a field value of exactly `..` or `.` unchanged when it forms a whole directory part, so `-o "%(uploader)s/%(title)s.%(ext)s"` with uploader `..` writes `<job staging>/../T.mp4`, outside the job folder. `/` and `\` become fullwidth lookalikes, so each template directory part climbs at most one level. Publish's containment check rejects the file, but yt-dlp already wrote it (and its `.part` files) into the staging root, where the job-ID-only sweep never removes it. Templates are operator-only, but `%(uploader)s/` is common and Phase 8 makes channel folders the default.

**Fix**: the coordinator recommends a fixed argv rule that rewrites hostile values before filenames are prepared, for example `--replace-in-metadata` with an anchored pattern `^\.{1,2}$` on every field the configured templates use (parsed at startup from the validated template), plus Go-side defence in depth: after the job, any path yt-dlp reported outside the job folder fails the job with a typed message and is removed through the staging root. If yt-dlp offers something better (check `--windows-filenames`, which collapses `..` in `_sanitize_path_parts`, and its side effects on names), use that instead and say why. Verify every behaviour in the image at 2026.12.06. The fix must hold for any operator template; Phase 8 will default to `%(channel,uploader|Unknown)s/...`.

**Tests first**: argv goldens; a fake yt-dlp scenario whose after_move path escapes the job folder; recorded or image checks for `..`, `.`, `...`, `a/b` and `../x` as uploader; the sweep or the job cleanup removes nothing outside staging.

**Order**: after T13, before T8. Commit: `fix(ytdlp): keep template folders inside the job folder`.

### T15: Test cache tracks the fake yt-dlp's fixtures

**Problem** (coordinator, 2026-12-07): the fake yt-dlp is a subprocess that reads fixture files, so Go's test cache doesn't see them. A fixture change left `TestNoFileIsSilent` red while cached runs of `just check` passed.

**Fix**: make cached results for packages that exec the fake depend on the fixtures, preferably by having the test process itself open or hash the fixture files (so plain `go test` is right too), else `-count=1` for those packages in `just check` and CI. Add a tooling or convention check, with a fixture it must catch, that would have caught it.

**Tests first**: the new check against its fixture; a changed fixture invalidates the cached result.

**Order**: with T14. Commit: `test(ytdlp): track the fake's fixtures in the test cache` or a `chore(...)` equivalent.

### T8: Remove redundant checks and prose

**Files**: `scripts/test-tooling.sh` and `scripts/testdata/`, `internal/conventions/` and its `testdata/`, `AGENTS.md`, `CONTRIBUTING.md`, the agents and skills in `.agents/`, the design's Tooling and Testing sections, `.golangci.yaml`, `web/biome.json`, `.markdownlint-cli2.jsonc`.

**API**: an audit, then deletions; no new behaviour. For each check or sentence, keep it only if nothing else enforces it. Remove:

- tooling-test cases that only re-test a linter rule switched on as shipped (AGENTS.md's fixture rule exempts those);
- convention tests that duplicate a configured linter rule (depguard, forbidigo, Biome, markdownlint), keeping whichever is simpler, with its fixture;
- prose in AGENTS.md, CONTRIBUTING, agent and skill files, and the design that only restates a rule a test or linter already enforces, replacing it with nothing or a short pointer to the check where a reader would otherwise not know the rule exists;
- dead fixtures, allowlist entries no file needs, and stale exemptions.

Keep anything that encodes a decision only prose explains (why, not what). Report a table of every removal with what enforces it instead.

**Comments (owner: zero comments where possible, self-documenting code)**: extend the Go rule to every language we write. Audit comments in `web/src` and `web/*.ts` configs, `scripts/*.sh`, `.githooks/`, `justfile`, `docker/` (Dockerfile, `ffmpeg/*.sh`), workflows and repo config files (Go comment lines are already zero by convention). For each comment: delete it if the code already says it; otherwise make the code say it (rename, extract a named function or constant, a `usage()` function printing help instead of a header comment, a named build stage or `ARG`) and delete it; move a genuine "why" into the design or the relevant doc. Keep only: tool directives (`//go:`, `// biome-ignore <rule>: <reason>`, `# shellcheck disable=... # reason`, `# syntax=` in the Dockerfile, `/// <reference ...>`), shebangs, generated-file headers, licence headers a licence requires, and user-facing comments in files users copy and edit (`docker/compose.yaml`, any `.env` example), which are documentation. Enforce it: a convention check per language (TS/TSX via a small Go or script scan with comment-aware parsing for strings and regex literals, shell, Dockerfile, YAML except user-facing files, justfile) with an allowlist file carrying a reason per entry and a `testdata/` fixture each check must catch; the Go allowlist and new ones share one format. Report counts before and after per area.

**Tests first**: none new; after each deletion, plant the old violation once to show the remaining check still catches it, then revert.

**Order**: last implementation task of the phase, after T6, T7, goleak and gremlins land (they touch the same files).

### T3: Health banner and yt-dlp age hint (web)

**Files**: `web/src/components/` new `health-banner.tsx` and `ytdlp-age.tsx` (or one `status-banner`), `web/src/App.tsx`, `web/src/api/client.ts` and `web/orval.config.ts` if the probes tag is added, tests, `web/e2e/ui-check.spec.ts` states.

**Tests first**: MSW handlers for a failing `/readyz`; the banner appears, names the check, clears on recovery; the age hint at 59 and 60 days with a fixed clock.

### T4: react-hook-form (web), after T3

**Files**: `web/src/components/form/*`, `web/src/lib/form-errors.ts`, `web/package.json`.

**Tests first**: the existing form tests stay green; new tests for the lazy resolver (zod chunk not loaded before the first validation) and server `setError` routing.

## Integration and review

Coordinator merges, updates the design, runs `end-of-phase` with all four reviewers. Planned commits: `feat(config): require allowed hosts and add a log level`, `docs(docs): add a security policy and issue forms`, `ci(ci): stop publishing sha tags`, `docs(docs): add contributing and release guides`, `feat(jobs): show the title, channel and duration of each download`, `feat(web): show health problems and an old yt-dlp hint`, `refactor(web): run the download form on react-hook-form`.

## Out of scope

Scheduled rebuilds, `UMASK`, webhooks, API keys, pushing or any GitHub setting.
