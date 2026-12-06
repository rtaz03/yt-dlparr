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
| 2026-12-06 | Save and browser delivery | Two toggles, both on by default. "Download to browser" controls only the auto-download, in the tab that created the job (IDs in `sessionStorage`). With no save folder for the kind, both switches are hidden and the file goes to the browser. See [Files and storage](#files-and-storage). |
| 2026-12-06 | Name collisions | Never overwrite: suffix `Title (2).mp3` up to `(999)`, published atomically ([Publish algorithm](#publish-algorithm)). |
| 2026-12-06 | Filename templates | Operator-only env vars per kind, subfolders allowed, validated at startup, every final path containment-checked. No UI field: one template per library suits media servers. |
| 2026-12-06 | Video quality | A preference, never a hard cap or re-encode ([Options](#options)). |
| 2026-12-06 | Server state | In memory only: a FIFO queue and a job map; finished jobs are kept for `YTDLPARR_STAGING_TTL`. A restart cancels and forgets every job; saved files are untouched. No database. |
| 2026-12-06 | History | Per browser, in IndexedDB via `idb-keyval`: records are small, keyed by job ID and listed in full, so Dexie's query layer isn't needed. Retry re-POSTs from the local record. |
| 2026-12-06 | IDs | UUID v4 from `crypto/rand`: path-safe, unguessable, no dependency. |
| 2026-12-06 | Output parsing | Sentinel-tagged `--print after_move:` and `--progress-template` lines, read from stdout and stderr, give the real final path and [Progress](#progress). |
| 2026-12-06 | Live updates | SSE: 15 s heartbeat, at most 2 progress events/s/job, bounded subscriber channels, deadline cleared via `http.ResponseController`, client refetches `GET /api/jobs` on every (re)connect. |
| 2026-12-06 | Process lifecycle | `Setpgid`; cancel, timeout and shutdown SIGTERM the group, SIGKILL after 5 s; tini is PID 1 to reap FFmpeg and Deno. |
| 2026-12-06 | CSRF and DNS rebinding | JSON content type on writes, `http.CrossOriginProtection`, optional `YTDLPARR_ALLOWED_HOSTS`. Cheap protection without auth. |
| 2026-12-06 | Auth | None in v1. Compose listens on all interfaces like other arr-style apps; the README's first screen says to put a reverse proxy with auth in front beyond the LAN. |
| 2026-12-06 | Cookies | Kept per browser, not on the server. The user exports a `cookies.txt` from their own browser and loads it in the Sign-in tab, which stores it in IndexedDB. A job created with "Use cookies" carries it in the `POST /api/jobs` body. The server writes it to the job's staging folder for that one run and never stores, returns or logs it. This replaces an operator cookies file: one path, a stateless server, and each browser uses its own account (for example YouTube Premium). See [Cookies](#cookies). |
| 2026-12-06 | Image | `debian:trixie-slim` by digest; FFmpeg and tini from apt (FFmpeg-Builds assets are rolling and can't be checksum-pinned); yt-dlp and Deno release binaries with checksums. Non-root 1000:1000; amd64 and arm64 from `v0.1.0`. |
| 2026-12-06 | yt-dlp version | `ARG YTDLP_VERSION`, bumped by Renovate and shipped as a patch release. No runtime self-update or binary override: the image is the release. |
| 2026-12-06 | UI embedding | `web/embed.go` with `//go:embed all:dist` and a committed `web/dist/.gitkeep`, so Go builds on a clean clone; `ignore ./web/node_modules` in `go.mod`. |
| 2026-12-06 | CI and release | `check` on every push and PR; `edge` image on `main`; SemVer images on `v*` tags to `ghcr.io/rtaz03/yt-dlparr`. |
| 2026-12-06 | Commits and hooks | One-line conventional commits with a required scope, no body (commitlint). Pre-commit: gitleaks and `just lint`. `just check` in CI and before a phase ends. |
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
- **Server-side SQLite history.** Rejected: the user wants a stateless backend; history is per browser.
- **linuxserver-style `PUID`/`PGID` with a root entrypoint.** Docker's `user:` key needs no root step; it doesn't chown volumes, so the README covers folder permissions.

## Versions and dependencies

Latest stable at scaffold time, pinned in `go.mod`, `package-lock.json` and the Dockerfile; the researcher agent checks versions before a phase plan pins them.

- Go (latest stable: 1.27 at scaffold time; at least 1.25 for the `ignore` directive and `http.CrossOriginProtection`), Node 24, React, Vite, Tailwind CSS v4, shadcn/ui CLI, Biome, Vitest, Testing Library, `idb-keyval`. Playwright and axe-core are dev-only, for the `ui-check` skill.
- Go modules: none beyond the standard library unless a phase plan justifies one.
- Image: `debian:trixie-slim` by digest; `ffmpeg` and `tini` from apt; yt-dlp assets `yt-dlp_linux` (amd64) and `yt-dlp_linux_aarch64` (arm64) checked against `SHA2-256SUMS`; Deno 2.x release binary with a pinned checksum.
- Dev tools (in `tools/`): commitlint, markdownlint-cli2; golangci-lint, shellcheck and gitleaks checked by `scripts/setup.sh`.

## Repository layout

| Path | Contents |
| --- | --- |
| `cmd/yt-dlparr/` | `main.go`: parse config, run startup checks, clear staging, start server. |
| `internal/config/` | Flags and env vars, validation, startup checks. |
| `internal/ytdlp/` | Option types and validation, argv builder, line parser, process runner. `testdata/`: fake binary and recorded fixtures. |
| `internal/jobs/` | In-memory job map, queue, worker pool, state machine, TTL expiry, event broadcaster. |
| `internal/files/` | Staging folders, publish algorithm, containment checks, TTL and orphan sweeps. |
| `internal/httpapi/` | Routes, middleware (security, limits), JSON handlers, SSE, file serving, static UI with SPA fallback. |
| `web/` | Vite app (including the IndexedDB history module); `web/embed.go` embeds `web/dist` as package `web`. |
| `Dockerfile`, `compose.yaml`, `.github/workflows/` | Image, example deployment, `check.yaml` and `image.yaml`. |
| `docs/` | `how-to/deploy.md`, `explanation/job-flow.md`. |
| `AGENTS.md`, `.agents/` | Agent entry point; `.agents/agents/`, `.agents/skills/`, `.agents/plans/`. |
| `.claude/` | `CLAUDE.md` containing only `@../AGENTS.md`; `agents` and `skills` are symlinks into `.agents/`. |
| `scripts/`, `tools/`, `.githooks/`, `justfile` | Dev tooling, including `record-fixtures.sh` and `smoke.sh`. |

## Contracts

### Configuration

Flags, then env vars, then defaults; no config file. Each flag is the env var without `YTDLPARR_`, lowercased, `_` as `-` (`--video-dir`).

| Env var | Default | Meaning |
| --- | --- | --- |
| `YTDLPARR_PORT` | `8080` | HTTP port, on all interfaces. |
| `YTDLPARR_VIDEO_DIR` | unset | Save folder for video. Unset disables saving video. |
| `YTDLPARR_AUDIO_DIR` | unset | Save folder for audio. Unset disables saving audio. |
| `YTDLPARR_DATA_DIR` | `/data` | Staging folders and the yt-dlp and Deno caches only; may be ephemeral. |
| `YTDLPARR_VIDEO_TEMPLATE` | `%(title)s [%(id)s].%(ext)s` | yt-dlp output template for video, relative to the save folder. |
| `YTDLPARR_AUDIO_TEMPLATE` | `%(title)s [%(id)s].%(ext)s` | Same, for audio. |
| `YTDLPARR_RESTRICT_FILENAMES` | `false` | Pass `--restrict-filenames` (ASCII, no spaces). |
| `YTDLPARR_MAX_CONCURRENT` | `2` | Jobs running at once. |
| `YTDLPARR_MAX_QUEUED` | `50` | Queued jobs before `POST /api/jobs` returns 429. |
| `YTDLPARR_JOB_TIMEOUT` | `6h` | Running time after which a job is killed and fails with "timed out". |
| `YTDLPARR_STAGING_TTL` | `24h` | How long a finished job, and its unsaved file, stay on the server. |
| `YTDLPARR_MIN_FREE_SPACE` | `1GiB` | New jobs are refused (507) when the data folder or the kind's save folder has less free space. |
| `YTDLPARR_MAX_FILESIZE` | unset | Passed as `--max-filesize=<v>`; pattern `^\d+[KMG]?$`. |
| `YTDLPARR_ALLOWED_HOSTS` | empty | Comma-separated `Host` values (with or without port) accepted; empty accepts any. |

Startup fails, naming the setting, unless: folders exist and are writable (probe file); templates are relative, have no `..` segment or `type:` prefix, and end in `.%(ext)s`; values parse; `yt-dlp`, `ffmpeg` and `deno` report versions.

### Container

| Item | Value |
| --- | --- |
| Port | 8080 |
| Volumes | Save folders such as `/media/video` and `/media/audio`. `/data` needs no volume; the compose example leaves it in the container. |
| User | 1000:1000; `/data` is created owned by it. Host folders must be writable by the uid the container runs as. |
| PID 1 | `tini -- yt-dlparr` |
| Environment | `HOME=/data/home`, `XDG_CACHE_HOME=/data/cache`, `DENO_DIR=/data/deno`, `LANG=C.UTF-8`; `/tmp` writable (the one-file yt-dlp extracts there). |
| Files written | umask `022` (`0644`/`0755`), readable by a media server running as another uid. |
| Platforms | `linux/amd64`, `linux/arm64` |

### HTTP API

Request and response bodies are JSON except file downloads and SSE. Errors are `{"error": "<message>"}`; validation errors (400) add `"fields": {"<field>": "<message>"}` with every invalid field. Request bodies are capped at 16 KiB, except `POST /api/jobs` at 256 KiB because it may carry cookies.

| Method and path | Purpose | Notable statuses |
| --- | --- | --- |
| `GET /api/info` | App and yt-dlp versions, configured save folders (`{video, audio}`, path or null). Drives what the UI enables. | |
| `POST /api/jobs` | Create a job from `{url, options, cookies?}` ([Cookies](#cookies)). Returns the job, which never includes cookies. Retry uses this too. | 201, 400, 429 queue full, 507 low disk |
| `GET /api/jobs` | Every job the server still holds (active and recently finished, from all clients), newest first. No pagination. | |
| `GET /api/jobs/{jobId}` | One job. | 404 |
| `POST /api/jobs/{jobId}/cancel` | Cancel a `queued` or `running` job. | 409 otherwise |
| `DELETE /api/jobs/{jobId}` | Drop a finished job early; deletes its staging folder, never a saved file. | 204, 404, 409 if not terminal |
| `GET /api/jobs/{jobId}/files/{fileId}` | The file via `http.ServeContent` (Range for free), `Content-Disposition: attachment` with RFC 5987 `filename*`. | 404 once the job is forgotten; 410 `missing` if a saved file was moved or deleted |
| `GET /api/events` | SSE stream ([Events](#events)). | |
| `GET /healthz` | 200 when startup checks passed. | 503 |

Routing: `GET /{$}` and an SPA fallback serve the UI; unknown `/api/` paths return a JSON 404, never the UI.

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
  "error": null,
  "createdAt": "2026-12-06T10:00:00Z",
  "startedAt": "…", "finishedAt": null,
  "expiresAt": null,
  "files": [{ "id": "…", "name": "Title [id].mp3", "size": 5242880,
              "savedPath": "Artist/Title [id].mp3" }]
}
```

`files` is empty until the job completes and holds one entry in v1. `expiresAt` is `finishedAt + YTDLPARR_STAGING_TTL` once the job is terminal, else null. `savedPath` is relative to the save folder for the job's kind, or null when not saved. `error` is yt-dlp's error text verbatim (lines starting `ERROR:`, else the last 5 untagged lines), or a yt-dlparr message such as "timed out".

States and transitions; anything else is a 409:

| From | To | Trigger |
| --- | --- | --- |
| `queued` | `running` | A worker is free. |
| `queued`, `running` | `cancelled` | Cancel. Running jobs are killed; their staging folder is deleted. |
| `running` | `completed` | Exit 0 (or the one-download cap, see Argv), one file reported, publish succeeded. |
| `running` | `failed` | Non-zero exit, timeout, publish error or a second file reported. |

`phase` (running only): `downloading`, `postprocessing` (merge, extraction, SponsorBlock cuts or chapters, embedding), `saving` (publish).

On SIGTERM: stop accepting jobs, signal every process group, SIGKILL after 5 s, exit (within Docker's 10 s). A restart cancels running and queued jobs and forgets all jobs. On startup the server deletes `<dataDir>/staging/`, `<dataDir>/cookies/` and any `.*.yt-dlparr-tmp` files in save folders; other files in save folders are untouched.

### Progress

yt-dlp progress templates (Argv) produce one JSON object per line. The runner turns them into:

```json
{ "jobId": "…", "phase": "downloading", "percent": 42.1, "downloadedBytes": 1048576,
  "totalBytes": 2490368, "speed": 524288, "eta": 3, "pass": 1 }
```

`percent` is `downloaded / (total ?? estimate)`, else fragment index over count, else null. `speed` (bytes/s), `eta` (s) and `totalBytes` may be null (`NA` parses as null). `pass` increments when `format_id` changes, so the bar can label video then audio instead of jumping back to zero.

### Events

`GET /api/events` sends `Cache-Control: no-cache` and `X-Accel-Buffering: no`.

| Event | Data | When |
| --- | --- | --- |
| `job` | Full job JSON | Created, state or phase change, file published. |
| `progress` | Progress JSON | At most 2 per second per job. |
| `job-removed` | `{"id": "…"}` | Deleted or expired from memory. |
| comment `: ping` | | Every 15 s. |

Each subscriber has a 64-event channel; one that falls behind is disconnected, then reconnects and refetches.

### Options

The Go type is normative; the UI form mirrors it field for field. Omitted fields take the default. Validation failures return 400 with `fields`.

| Field | Type / values | Default | argv | Rules |
| --- | --- | --- | --- | --- |
| `audioOnly` | bool | `false` | `-x` | Ignores every video field. |
| `videoQuality` | `best`, `2160`, `1440`, `1080`, `720`, `480` | `best` | `best`: none. `N`: `res:N` first in `--format-sort=` | Preference: largest at or below N, else the smallest above. |
| `videoContainer` | `mp4`, `mkv`, `webm` | `mp4` | `mp4`: `ext:mp4:m4a` in `--format-sort=`, `--merge-output-format=mp4 --remux-video=mp4`. `mkv`: `--merge-output-format=mkv --remux-video=mkv`. `webm`: `ext:webm` in `--format-sort=`, `--merge-output-format=webm` | Sort terms join into one `--format-sort=res:1080,ext:mp4:m4a`. |
| `audioFormat` | `mp3`, `m4a`, `opus`, `flac`, `wav`, `best` | `mp3` | `--audio-format=<v>`; `best` passes nothing (keeps the source codec) | |
| `audioQuality` | int 0–10 (0 best) | unset | `--audio-quality=<n>` | Only with `mp3`, `m4a`, `opus`. |
| `embedThumbnail` | bool | `true` where supported | `--embed-thumbnail` | Not with `wav` or `webm`. |
| `embedMetadata` | bool | `true` | `--embed-metadata` | |
| `embedChapters` | bool | `true` | `--embed-chapters` | |
| `subtitles` | bool | `false` | `--write-subs --embed-subs --sub-langs=<langs>` | Video only. No sidecar files. |
| `subtitleLangs` | `all` or up to 10 comma-separated codes matching `^[a-z]{2,3}(-[A-Za-z0-9]{2,8})*$` | `en` | `all` becomes `all,-live_chat` | |
| `sponsorblockMode` | `off`, `cut`, `mark` | `off` | `cut`: `--sponsorblock-remove=<csv>`; `mark`: `--sponsorblock-mark=<csv>` (segments become chapters, nothing removed); `off`: nothing | Sends the video ID to the SponsorBlock API unless `off`. YouTube only. |
| `sponsorblockCategories` | subset of `sponsor`, `intro`, `outro`, `selfpromo`, `preview`, `filler`, `interaction`, `music_offtopic`, `hook` | `["sponsor", "selfpromo"]` | the `<csv>` above; ignored when mode is `off`; empty with `cut`/`mark` is a 400 | |
| `useCookies` | bool | `false` | `--cookies=<dataDir>/cookies/<jobId>.txt` | 400 if true without `cookies` in the request, or with `cookies` while false. |
| `saveToServer` | bool | `true` if the kind has a save folder | none | 400 if true without a save folder. UI switch hidden when there is none. |
| `downloadToBrowser` | bool | `true` | none | 400 if both toggles are false. UI switch hidden (always on) when the kind has no save folder. |

H.264 ceiling: YouTube serves 1440p and 2160p only as VP9 or AV1, so `mp4` above 1080 holds VP9/AV1, which some Plex clients transcode; the UI hint says so. With `webm`, if the chosen streams can't merge into webm, yt-dlp's error is shown *(verify)*.

### Argv

The URL must parse with `net/url` as absolute `http` or `https`, at most 2048 bytes, no control characters. URLs detectable as playlists or channels are rejected: YouTube `/playlist`, `/channel/`, `/c/`, `/user/`, `/@handle` without a video, and `list=` without `v=`. Order:

```text
yt-dlp
  --ignore-config --no-plugin-dirs --no-exec
  --no-playlist --max-downloads=1
  --no-mtime --progress --newline --color=no_color
  --cache-dir=<dataDir>/cache/yt-dlp
  --js-runtimes=deno:/usr/local/bin/deno
  --paths=<dataDir>/staging/<jobId>
  --output=<template for the kind>
  [--restrict-filenames] [--max-filesize=<v>]
  --progress-template=download:YTDLPARR_P {"status":%(progress.status)j,"downloaded":%(progress.downloaded_bytes)j,"total":%(progress.total_bytes)j,"estimate":%(progress.total_bytes_estimate)j,"speed":%(progress.speed)j,"eta":%(progress.eta)j,"frag":%(progress.fragment_index)j,"frags":%(progress.fragment_count)j,"format":%(info.format_id)j}
  --progress-template=postprocess:YTDLPARR_PP {"status":%(progress.status)j,"pp":%(progress.postprocessor)j}
  --print=after_move:YTDLPARR_F %(filepath)j
  <option flags, in Options table order>
  -- <url>
```

The subprocess gets a minimal environment: `PATH`, `HOME`, `XDG_CACHE_HOME`, `DENO_DIR`, `LANG`, `TMPDIR`. The runner reads stdout and stderr concurrently and matches lines by sentinel prefix (`YTDLPARR_P`, `YTDLPARR_PP` or `YTDLPARR_F`, each followed by one space), not by stream. Untagged lines go to a 200-line ring buffer for `error`. A second `YTDLPARR_F` line fails the job.

To verify against the pinned binary (the Phase 1 plan confirms each with the researcher agent and records real output):

- `--print` implies `--quiet`, and `--progress` restores progress output; which stream each goes to.
- `%(progress.x)j` and `%(info.x)j` fields in progress templates, and the output for missing values.
- `--max-downloads=1` exit code (expected 101) when the cap is reached.
- `--color=no_color`, `--no-plugin-dirs` and `--js-runtimes` spelling at the pinned version; whether `yt-dlp_linux` bundles `yt-dlp-ejs`, so no `--remote-components` fetch is needed.
- `--embed-thumbnail` with `webm` and `wav`; `--embed-subs` with `-x`; `--merge-output-format=webm` with non-webm streams.
- yt-dlp writes the cookie jar back to the `--cookies` path on exit.
- Whether `--sponsorblock-mark` chapters end up in the file without `--embed-chapters`, and how both SponsorBlock modes behave on non-YouTube URLs and audio-only jobs.
- YouTube Premium: with a Premium account's cookies, whether yt-dlp lists the Premium formats (the higher-bitrate video streams and higher-quality audio), and whether the default format order already picks them, or `--format-sort=` needs a term for them.

### Files and storage

| `saveToServer` | `downloadToBrowser` | After completion (the file is downloadable from the panel until the job expires) |
| --- | --- | --- |
| on | on | Published; the creating tab auto-downloads it. |
| on | off | Published; no auto-download. |
| off | on | Kept in staging until the job expires; the creating tab auto-downloads it. |
| off | off | Rejected with 400. |

- **Staging folder**: `<dataDir>/staging/<jobId>/`. yt-dlp writes there; deleted after publishing, on cancel, on delete, and when the job expires.
- **Expiry**: a sweep every 10 minutes drops jobs past `expiresAt` from memory, deletes their staging folders and sends `job-removed`.
- **Serving**: the file endpoint resolves the staged or saved path, checks containment and `stat`s it. Unknown or expired job: 404. A saved file the media server renamed or deleted: 410 `missing`.
- **Containment**: `filepath.EvalSymlinks` then `filepath.Rel` must stay inside the staging folder (for the reported path) and inside the save folder (for the destination), checked when publishing and again when serving.
- **Free space**: checked at `POST` and when a job starts.

### Publish algorithm

The destination is the save folder joined with the file's path relative to the staging folder, so template subfolders carry over (created `0755` after a containment check).

1. `os.Link(staged, dest)`. Success: remove `staged`, done. `EEXIST`: next suffix (`Title (2).mp3`), retry. `EXDEV` (normal with separate Docker mounts): go to 2.
2. Create `.<name>.yt-dlparr-tmp` in the destination folder with `O_CREATE|O_EXCL`, copy, `fsync`.
3. `os.Link(tmp, dest)`, incrementing the suffix on `EEXIST`. Then remove `tmp`, `fsync` the folder, remove `staged`.
4. If the filesystem refuses hard links (some SMB and FUSE mounts), create `dest` with `O_EXCL` as a reservation and `rename(tmp, dest)` over it.
5. Any failure removes `tmp` and fails the job with the error; the staged file stays until the job is removed or expires.

Media servers only see complete files under final names, and nothing is overwritten.

### Cookies

- **Format.** `cookies` is the text of a Netscape `cookies.txt`, at most 200 KiB, UTF-8, with no NUL bytes. Every non-blank line is either a comment (`#`, including `#HttpOnly_` prefixed entries) or 7 tab-separated fields. Anything else returns 400 with `fields.cookies`, and the message never echoes the content.
- **Per job.** The `POST /api/jobs` handler writes it to `<dataDir>/cookies/<jobId>.txt` (`0600`, `O_EXCL`; the folder `0700`) before returning, so a queued job never holds it in memory; it is never kept in the job map. The file sits outside the staging folder, so yt-dlp's output, publish and file serving never see it, and publish and serve also refuse any path under `<dataDir>/cookies/`. It is deleted when the process exits, or on cancel, delete or expiry if the job never ran; the startup sweep deletes `<dataDir>/cookies/` with `staging/`. yt-dlp's write-back goes to that copy and is discarded.
- **In the browser.** IndexedDB key `cookies` (outside the `jobs` store): `{text, savedAt, entryCount, domains}`. The Sign-in tab shows the count, domains and date, never the values, with Replace and Remove. Job records keep `useCookies` but never the text. Retry sends the browser's current cookies when the record had `useCookies`; if none are saved, Retry opens the Sign-in tab instead of posting.
- **Rotation.** YouTube rotates cookies for open sessions, so the dialog says to export from a private window and then close it without signing out. When a job fails with a sign-in error, the error is shown verbatim and the card suggests re-exporting.

### Browser history

IndexedDB store `jobs` via `idb-keyval`, keyed by job ID. Each record: `id`, `url`, `kind`, `options`, final `state`, `error`, file `name`s, `savedPath`s and `size`s, `createdAt`, `finishedAt`. Written on POST and on every `job` event for a job this browser has seen. The panel shows server jobs (live) first, then local records the server doesn't hold, as Expired. Retry re-POSTs the record's `url` and `options`; Remove deletes the record (and calls `DELETE` if the server still holds the job); Clear history deletes all records.

## Security

**Trust boundary.** Anyone who can reach the port can start downloads; everything they send is untrusted input to a subprocess and the filesystem. Operator env vars are trusted but validated.

| Invariant | Where |
| --- | --- |
| Argv exactly as in [Argv](#argv): no shell, `--flag=value` validated by enum or pattern, `-- <url>` last, `http`/`https` only, minimal environment. Never `--exec`, `--batch-file`, `--load-info-json`, `--netrc-cmd`, `--cookies-from-browser`, `--config-locations`, `--ppa`, `--downloader-args` or `--use-postprocessor`. | `internal/ytdlp` |
| Every reported, published and served path stays inside its staging or save folder after resolving symlinks. | `internal/files` |
| Request cookies are validated, written per job to `<dataDir>/cookies/<jobId>.txt` (outside staging) with mode `0600`, deleted when the process exits or the job ends without running, and never stored in the job, returned by any endpoint or event, logged, included in error text, or served (only the recorded file is). | `internal/httpapi`, `internal/jobs` |
| Writes need `Content-Type: application/json`; `http.CrossOriginProtection` wraps the mux; `Host` checked against `YTDLPARR_ALLOWED_HOSTS` when set (403 otherwise). | `internal/httpapi` |
| Limits: 16 KiB bodies (256 KiB for `POST /api/jobs`), 2048-byte URLs, `ReadHeaderTimeout` 10 s, `WriteTimeout` 60 s (cleared for SSE and file downloads), queue cap, free-space floor, optional max file size, job timeout. | `internal/httpapi`, `internal/jobs` |
| Container: non-root 1000:1000, no added capabilities, `no-new-privileges` in the compose example. | `Dockerfile`, `compose.yaml` |

**Accepted risks**, each stated in the README:

- **No auth.** Anyone on the LAN can queue downloads and fill the disk up to the free-space floor. Beyond the LAN, use a reverse proxy with auth.
- **Cookies.** Cookies sit in the browser's IndexedDB, where any script on the app's origin could read them; this is why XSS matters even without auth. They cross the network on every job that uses them, so beyond the LAN use HTTPS through the reverse proxy. The server keeps them only for the length of the job; other people on the LAN can't use your account. Each browser can use only the cookies it has loaded itself.
- **SSRF.** yt-dlp's generic extractor fetches any `http(s)` URL from inside the container's network (router pages, other containers, cloud metadata) and serves back what it gets. This is inherent to a yt-dlp front end; v1 doesn't block private ranges.
- **DNS rebinding** is blocked only when `YTDLPARR_ALLOWED_HOSTS` is set; the README recommends setting it.
- **SponsorBlock** sends video IDs to a third party when used.

## Design brief

Mockup (approved direction; Phase 2 builds to it): <https://claude.ai/artifact/HSxiHUXpPCyRacY3LM6QaR>.

| Area | Contents |
| --- | --- |
| Page | Dark only: near-black page (`#0f0f0f`) with a soft YouTube-red (`#ff0000`) radial glow behind the form, fading to the page colour. Header: app name, yt-dlparr and yt-dlp versions, and a "Downloads (n)" button whose count is active jobs. |
| Headline | None: the URL field is the focal point, centred in the glow. The Downloads panel and each job card show where a file was saved. |
| Form | Centred, max width about 680 px, no card. A visible "Video URL" label, then a pill-shaped URL field (placeholder: an example link, `https://www.youtube.com/watch?v=…`) with the Download button inside it on the right. Below it, a row of pills: Type (Video \| Audio only), then Quality and Format selects for video or Format for audio. Then the "Save to server" and "Download to browser" switches, shown only when the kind has a save folder. |
| Advanced options | A centred "Advanced options" toggle under the form opens a translucent rounded panel with tabs (shadcn Tabs): Subtitles, Embed, SponsorBlock, Sign-in. One group shows at a time. Sign-in: the "Use cookies" switch (disabled with a reason until cookies are saved), a summary of the saved cookies (entry count, domains, date) with Replace and Remove, and a shadcn Dialog to load a `cookies.txt` by file picker or paste, with short export steps (private window, an extension that exports `cookies.txt`, close the window without signing out). A tab whose settings are not at their defaults shows a small note ("Cut", "On"). Subtitles is hidden for audio-only jobs. SponsorBlock: Off, Cut out or Mark as chapters (shadcn ToggleGroup, single), a line explaining the choice, and category chips with tooltips when not Off. |
| Downloads panel | Toggled from the header button: docked on the right on wide screens, a shadcn Sheet on narrow ones. Cards per job ([Browser history](#browser-history)) with a state badge: Queued; Downloading with progress bar, speed and ETA; Done with file name, saved path and Download link; Failed with yt-dlp's error text verbatim, Retry and Remove; Expired (server no longer holds it), with its saved path if it had one. Empty state, and a "Clear history" action. |

- Colour: YouTube red marks the one primary action. The glow behind the URL field is `#ff0000`, and the Download button is `#d90000` (white on `#ff0000` is only 4.0:1). Nothing else is red except the Failed badge: switches that are on, selected chips, progress bars and count badges use shadcn's neutral (not zinc) dark-theme tokens. The page is `#0f0f0f`: a cool, blue-leaning black turns muddy purple under a red glow (light-grey fill, dark thumb or text). Downloading and Queued badges are neutral.
- Type: Geist for text, Geist Mono for URLs, paths and flag hints.
- Components: shadcn Tabs, Input, Button, ToggleGroup, Select, Switch (every boolean option), Collapsible, Dialog, Sheet, Badge, Progress, Card, Sonner, Tooltip.
- Dark theme only in v1; a light theme is a v2 option.
- Labels in plain language, with the yt-dlp flag as a small hint (`--embed-thumbnail`).
- Hidden when configuration rules a control out (no save folder); disabled with a reason when another choice does (thumbnail with WAV).
- UX goal: a first-time user gets an MP3 without opening Advanced options.

Accessibility target: WCAG 2.2 AA. The `ui-reviewer` and `ui-check` (axe) hold to these:

- Contrast: text at least 4.5:1, measured on the brightest point of the glow as well as on the page. Boundaries of inputs, selects, chips and pills, and their selected state, at least 3:1 (borders `#8f8f8f`, selected state a light fill, never only a slightly different dark grey).
- Visible focus on everything: a 2 px light ring via `:focus-visible`; the URL pill shows it with `:focus-within`, since the input itself has no outline.
- Structure: an `h1` (the app name), an `h2` for Downloads. Tabs, radio groups and toggle groups use the shadcn/Radix components, which bring roles and arrow-key navigation.
- Names: the URL field has a visible "Video URL" label above the pill (WCAG 3.3.2; the placeholder is not the label); selects have accessible names; the Downloads count reads "2 active"; icon-only buttons have `aria-label`.
- Tooltips (WCAG 1.4.13): open on hover and focus, stay open while the pointer is over them, and close on Escape. Use shadcn Tooltip.
- Status: job state changes and errors are announced through a polite live region (Sonner toasts and the Downloads list). The progress bar has `aria-valuetext` ("62%, about 30 seconds left").
- Errors: URL validation errors show as text below the field, linked with `aria-describedby`, and set `aria-invalid`.
- Targets at least 24×24 px (WCAG 2.5.8); 44 px on touch layouts. Switches are clickable through their whole label.
- `prefers-reduced-motion` turns transitions off.

## Testing

- **Go, test first.** Table tests for options, argv, URLs and templates, one row per injection case (`-`-prefixed URLs, `ytsearch:`, values starting with `-`).
- **Fake yt-dlp.** `scripts/record-fixtures.sh` runs the pinned yt-dlp once per scenario and commits stdout, stderr (timed) and exit code under `internal/ytdlp/testdata/fixtures/`. A small Go program replays the fixture named by `YTDLPARR_FAKE_SCENARIO` and writes the file its `YTDLPARR_F` line names; `TestMain` builds it, and the runner takes the binary path as a parameter. Scenarios: video, audio, progress-on-stderr, failure, slow, hang (ignores SIGTERM and spawns a child), cookie write-back, second file. The hang test asserts no process survives cancel.
- **Cookies.** Validation table tests; a test sends cookies with a sentinel value and asserts the value appears in no response, event, log line or error, and that `<dataDir>/cookies/<jobId>.txt` is gone after the run, after cancelling a queued job, and after a restart.
- **Files and jobs.** Publish tests cover `EEXIST` suffixes, `EXDEV` (simulated by an injected link function), containment escapes and the startup sweep; job tests cover TTL expiry with an injected clock.
- **Web.** Vitest + Testing Library with `fake-indexeddb`: option mapping, the cookies dialog (load, parse summary, Remove, Retry without saved cookies), hidden and disabled states, auto-download only in the creating tab, SSE updates, history merge, Expired, retry, Clear history.
- **Smoke.** `scripts/smoke.sh` runs the built image with temp save folders. Every PR: `/healthz` is 200. Tags and manual dispatch: curl posts a permissively licensed video and a source needing the JS runtime, then checks the save folder and the file endpoint. Network failures block a release, not a merge.

## Documentation

- `README.md`: pitch, screenshot, security warning (no auth, reverse proxy, cookies, `YTDLPARR_ALLOWED_HOSTS`) on the first screen, quickstart with `compose.yaml`, env var table, legal note (users are responsible for site terms, as with yt-dlp), "Built on" acknowledgements with each project's licence, the GPL notice for the image's components, and the 0BSD licence.
- `docs/how-to/deploy.md`: Docker Compose on a NAS, folder permissions, updating by pulling a newer image.
- `docs/explanation/job-flow.md`: Mermaid `sequenceDiagram` from POST through publish and browser download.

Docs follow [Diátaxis](https://diataxis.fr/).

## Tooling

- `justfile` (logic in `scripts/*.sh`): `setup`, `dev` (Go server with the fake yt-dlp or a local one, plus Vite with a proxy to `/api`), `build`, `lint`, `test`, `check` (lint + test + build), `image`, `run-image`, `smoke`, `record-fixtures`.
- Lint and format: golangci-lint and `gofmt`; Biome with Tailwind directive parsing; markdownlint-cli2 (`MD013` off); shellcheck.
- Hooks in `.githooks/`: pre-commit runs gitleaks and `just lint`; commit-msg runs commitlint.
- Commit scopes: `api`, `jobs`, `ytdlp`, `files`, `config`, `web`, `docker`, `ci`, `docs`, `plans`, `agents`, `tooling`, `deps`.
- Renovate: Go modules, npm, Dockerfile base digest, `YTDLP_VERSION` (regex manager, loose versioning for CalVer) and Deno, GitHub Actions.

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
| `ui-check` | Runs the app on fake yt-dlp scenarios; Playwright screenshots of key states at 390 px and 1280 px; axe check; screenshots go in the implementer report. |

## Phasing

Each phase starts with a plan from `write-phase-plan` and ends with `end-of-phase`.

| Phase | Scope | Done when |
| --- | --- | --- |
| 0 | Foundation: `AGENTS.md`, the agents and skills above, `.claude/` links, README skeleton, `.gitignore`, `.gitattributes`, `.editorconfig`, justfile and scripts, hooks, commitlint, markdownlint, `go.mod` (`go 1.27`, `ignore ./web/node_modules`), Vite + shadcn skeleton, `web/embed.go` with `web/dist/.gitkeep`, `check` workflow. | `just check` passes on a clean clone. |
| 1 | Thin end-to-end slice: researcher verifies the Argv list, `record-fixtures.sh` records real output, fake yt-dlp, minimal config, one option path (default audio MP3), runner, in-memory job map, publish algorithm, `POST`/`GET` jobs, file endpoint, security middleware, a bare form. | A test posts a URL; the fake yt-dlp runs; the file lands in the save folder and `GET /api/jobs/{jobId}/files/{fileId}` returns it. |
| 2 | Widen: every v1 option, queue limits, cancel, delete, startup and shutdown lifecycle, timeout, SSE, TTL expiry, free-space check; IndexedDB history with retry and Clear history; UI built to the design brief. | Every API contract is covered by tests with the fake binary, and `ui-check` passes for every state in the brief. |
| 3 | Image and CI: Dockerfile, compose example, image workflow, smoke script, Renovate. | The `edge` image from ghcr downloads a real video into a mounted folder via `smoke.sh`. |
| 4 | Docs and `v0.1.0` release for amd64 and arm64. | The README quickstart works from scratch on a clean host. |

## Risks

- **Upstream breakage.** Mitigation: Renovate on `YTDLP_VERSION`, quick patch releases, yt-dlp's errors shown verbatim.
- **YouTube bot checks and JS challenges.** Mitigation: Deno in the image, cookies, a JS-dependent smoke source.
- **Wrong assumptions about yt-dlp output.** Mitigation: the Argv verify list and recorded fixtures.
- **Disk use.** Mitigation: free-space floor, queue cap, optional max file size, TTL expiry.
- **Legal.** Downloading may breach site terms (users are responsible, per the README); FFmpeg and the PyInstaller-bundled `yt-dlp_linux` (GPLv3+ as shipped) bring GPL notice duties. Phase 3 confirms whether Debian's `ffmpeg` build is GPL and what notices the image must carry.

## Open questions

- YouTube Premium formats via cookies: should the Sign-in tab mention them? Depends on the Argv check above (Phase 1 or 2).
- v2: optional built-in auth (single user, password from env).
- v2: block private IP ranges and cloud metadata addresses, opt-out by env var?
- v2: playlists and channels: partial-failure state, item cap, "Download all".

## Glossary

- **Arr-style app**: self-hosted media tools such as Sonarr and Radarr, run in Docker on a home server or NAS.
- **Publish**: atomically moving a file from staging into a save folder.
- **Job**: one URL and its options, from `queued` to a terminal state, held in server memory until it expires.
- **History**: the browser's IndexedDB records of jobs it has seen.
- **Kind**: `video` or `audio`; picks the save folder and the template.
- **Staging folder**: `<dataDir>/staging/<jobId>/`, where yt-dlp writes before publishing.
- **Save folder**: `YTDLPARR_VIDEO_DIR` or `YTDLPARR_AUDIO_DIR`.
- **TTL** and **expired**: `YTDLPARR_STAGING_TTL` after it finishes, the server forgets a job and deletes its unsaved file; the browser's record then shows Expired, with its saved path if it had one.
