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
