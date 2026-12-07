# Changelog

All notable changes to yt-dlparr are documented here. The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the project uses [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

- The interface can be translated: a language menu in the header, the browser's language picked on the first visit, the choice remembered, and dates, numbers, sizes and durations written the local way. English is complete; Spanish, German, French, Brazilian Portuguese, Simplified Chinese and Japanese are machine-translated drafts, marked as such in the menu, and corrections are welcome. Server messages are shown in the chosen language by their `code`. Sizes now read "1.5 kB", "999 bytes" and times left "2m 30s".
- Every message the server sends a user now has a stable `code` and named `params` beside its English `detail`, ready for translation. Problem responses carry them, validation problems add `fieldMessages`, and jobs add `errorMessage`; existing fields are unchanged.
- With Embed metadata on, each video now gets an `.nfo` file beside it, with the same name and the same `(2)` suffix, so Jellyfin shows its title, description, upload date and channel. An existing `.nfo` is never replaced. Jobs list it in `files` after the video, and each file now has a `role` (`main` or `nfo`).
- A done card with two files has a Download all button and a Files list that links each one. [Show yt-dlparr videos in Jellyfin](docs/how-to/jellyfin.md) sets up the library.
- `YTDLPARR_LOG_LEVEL` (`debug`, `info`, `warn` or `error`; default `info`). At `debug` the log carries yt-dlp's output for each job, never cookies.
- The log now has one line per request (route, status, bytes, time) and one per job event (created, started, each phase, completed, failed, cancelled, expired), and startup logs the versions and the effective settings, never the proxy. Each response carries an `X-Request-Id`, and error responses repeat it as `requestId`, so a user's error can be matched to its log lines. Job URLs appear only as their host; at `debug`, with the query hidden.
- `YTDLPARR_LOG_FORMAT` (`text` or `json`; default `text`) writes the log as JSON lines for log collectors.
- The example `compose.yaml` takes its user from `PUID` and `PGID` in the shell or a `.env` file, defaulting to 1000:1000.
- A stall timeout: a download that shows no progress for `YTDLPARR_STALL_TIMEOUT` (default `10m`) is stopped and fails with "The download stopped making progress." (`errorCode: stalled`). Silent post-processing doesn't count. Left unset with a `YTDLPARR_JOB_TIMEOUT` of `10m` or less, it is off.
- `YTDLPARR_SOCKET_TIMEOUT` (default `20s`) and `YTDLPARR_RETRIES` (default `10`) tune yt-dlp's own retries, which now wait 1 s, doubling up to 30 s, between tries.
- `YTDLPARR_PROXY` sends yt-dlp's traffic through a proxy; it never appears in the log, errors or `/api/info`. `YTDLPARR_LIMIT_RATE` caps each download's speed.
- `YTDLPARR_MAX_JOBS` (default 10 × `YTDLPARR_MAX_QUEUED`) caps the jobs the server holds, finished ones included. When it is full, a new job drops the oldest finished one early; only when every held job is still queued or running is it refused.
- `YTDLPARR_STAGING_DIR` (default `<data dir>/staging`) moves the folder yt-dlp downloads into. Put it on the same mount as the save folders, such as `/media/.yt-dlparr-staging` with one `/media` mount, and saving becomes an instant hard link instead of a copy; the deploy guide and the example `compose.yaml` show the layout. At startup the log warns, naming the setting, when a save would copy. The startup sweep now removes only job folders from the staging folder.
- `/api/info` reports `eventsRetryMs`, the wait before the page reopens a dropped event stream.
- Each download card shows the video's title, site, channel and length (and the playlist it came from) as soon as yt-dlp reads the page, and keeps them in the browser's history. Jobs carry them as `meta` in the API.
- Each download card names the step it is on ("Merging video and audio", "Embedding thumbnail", "Saving to server") with its own bar, determinate when it can be measured, adds "Retrying (2/3)" while yt-dlp retries, and sums up the finished steps ("Downloaded 7 GB · merged"). Screen readers hear each new step, never percentages. The running badge reads Processing instead of Converting.
- Progress goes on after the download: events carry the current `step` (downloading video or audio, merging, extracting audio, embedding the thumbnail, metadata or subtitles, SponsorBlock, converting, saving) with its own `stepPercent`, plus the finished steps and bytes. Merging and the other FFmpeg copies estimate their progress from the growing output file; a copy to the save folder reports real bytes.
- Progress events carry yt-dlp's latest retry of a dropped or stalled connection as `retry` (`{"attempt": 2, "max": 10}`). yt-dlp's own messages now reach the log at `debug`, never a job's error text.
- A favicon and app icons, a web manifest so the page can be installed as an app, and link-preview tags with a preview image. Some link-preview services skip the image, because a self-hosted page can only give its path.

### Security

- **Breaking** for templates that contain `$` or start with `~`: the server refuses to start, since yt-dlp expands them. A filename template's folders can no longer lead outside a job's folder. A folder value that is only dots and punctuation, such as a channel named `..`, becomes `_`; a file that still lands outside fails the job and is deleted.
- With 66 fewer Debian packages, image scanners report far fewer known vulnerabilities (Trivy: 65, was 214).
- Every response carries a strict Content-Security-Policy (no inline scripts or styles, no `eval`), plus `Referrer-Policy: no-referrer`, `X-Frame-Options: DENY`, `Cross-Origin-Opener-Policy`, `Cross-Origin-Resource-Policy` and a `Permissions-Policy` that turns off features the app never uses. HSTS is left to your reverse proxy.
- `YTDLPARR_PROXY` reaches yt-dlp in its environment instead of its command line, where any user on the host could read it. With a proxy set, downloads use yt-dlp's own downloader, so FFmpeg no longer fetches around a SOCKS proxy.
- A URL with a user name or password is refused, since every client sees every job's URL.
- Jobs loaded from `jobs.jsonl` are checked again: a line with an unknown state is skipped, and a queued job whose URL or options are no longer valid fails instead of running.
- Publishing copies the staged file it checked, never a symlink swapped in after the check, and a job's file is served only from its own staging folder.
- yt-dlp's error text in a job is cleaned of control and bidi characters and cut to 2 KiB.
- API responses carry `Cache-Control: no-store`, so job URLs and titles stay out of browser and proxy caches.
- The page checks job events and the records it reads back from the browser's storage against the API's schemas, and drops any that don't match. A test keeps HTML and code sinks such as `innerHTML` and `eval` out of the web code.
- Each release attaches an SPDX SBOM per platform, listing yt-dlp, Deno and FFmpeg with their versions, and attests it against the image; verify it with `gh attestation verify --predicate-type https://spdx.dev/Document/v2.3`. Release images build without the CI cache, and the Dockerfile's syntax frontend is pinned by digest.
- The deploy guide shows how to limit what yt-dlp can reach (an internal network with an outbound proxy, or `DOCKER-USER` rules covering cloud metadata addresses), how to keep the proxy setting in a private `env_file`, and how to size `/tmp` and cap the container's memory, processes and CPU. The README states that jobs have no owner.
- File downloads are capped at 64 at once (503 beyond that), and a download whose reader stops for a minute is dropped. Request headers are capped at 64 KiB.

### Changed

- **Breaking:** new downloads are saved in a folder per channel (video) or uploader (audio), such as `Some Channel/Title [id].mp4`; existing files are not moved. Set `YTDLPARR_VIDEO_TEMPLATE` and `YTDLPARR_AUDIO_TEMPLATE` to `%(title)s [%(id)s].%(ext)s` to keep the flat layout. Long channel and uploader names are cut to 80 bytes for the folder.
- **Breaking:** `YTDLPARR_ALLOWED_HOSTS` is required. The server refuses to start without it; set it to the host names you open yt-dlparr with, or to `*` to accept any host as before.
- **Breaking** for anyone who runs commands inside the container: the image now runs on Google's distroless `cc-debian13` instead of `debian:trixie-slim`, with no shell or package manager, so `docker exec <container> sh` no longer works. The deploy guide shows a debug container to use instead. The image is about 109 MB compressed (was about 290 MB in 0.1.0) and holds 18 Debian packages (was 84): it builds a minimal LGPL FFmpeg from the signed release tarball in place of Debian's full FFmpeg, and checks it against the commands yt-dlp runs. Each release attaches FFmpeg's tarball and signature, and the Debian source bundle shrinks from 49 source packages to 8.
- **Breaking** if a setting is out of range: the server refuses to start when `YTDLPARR_RETRIES`, `YTDLPARR_SOCKET_TIMEOUT` or `YTDLPARR_STALL_TIMEOUT` is invalid, naming the setting. A stall timeout must be from `1m` to the job timeout, and longer than the time yt-dlp's silent retries can take.
- A download no longer shows "Converting" from its start: filling in the upload date runs before the download and left the job in post-processing.
- With a SOCKS proxy, live streams fail with "Live streams can't go through a SOCKS proxy." instead of being fetched by FFmpeg around the proxy, from the server's own address.
- Saved files carry their upload date as `YYYY-MM-DD`, which Jellyfin reads as the release date (it took yt-dlp's `20240131` for a year), and audio without an album takes the channel's name as its album, so music libraries group it.
- A download with a fragment that can't be fetched now fails, where yt-dlp used to skip it and leave a gap in the file.
- `DELETE /api/jobs/{jobId}` answers 204 for an unknown or already deleted job, and 404 for an ID that isn't a UUID, like every other job route. Remove in the page now always asks the server, so a job the page took for expired is deleted there too.
- Clear history and Remove (saved cookies) show a toast with Undo.
- The SponsorBlock help says the video's ID is sent to the SponsorBlock API.
- A download card's external-link icon no longer gets cut off when a long title is clamped to two lines.

## [0.1.0] - 2026-12-06

The first release: a self-hosted web UI and Docker image around yt-dlp that downloads one video or audio file per job.

### Added

- A web form: paste a URL, choose video or audio, and download. Advanced options cover video quality (best, or 2160p down to 480p), container (MP4, MKV, WebM), audio format (MP3, M4A, Opus, FLAC, WAV or the source's own) and quality, embedded thumbnails, metadata, chapters and subtitles, and SponsorBlock (cut or mark segments, by category).
- Save folders: mount one folder for video and one for audio, and finished files are published there under an operator-set filename template, so Plex, Jellyfin or Navidrome picks them up. Files are never overwritten; a name already taken gets a numbered suffix. Each job can also send the file to the browser, or both.
- Live progress over server-sent events, with a queue, a concurrency limit, cancel and delete.
- Cookies for sites that need a sign-in: load a `cookies.txt` export in the browser; the server keeps a job's copy only while its download runs.
- Download history kept in the browser, with retry, remove and Clear history.
- Jobs survive restarts: queued jobs resume, except jobs that used cookies, which ask for a retry; interrupted ones restart or fail clearly; and finished files stay available until they expire.
- Guards for a shared server: a job timeout, a queue cap, a free-space floor, an optional maximum file size, an allowed-hosts list, and expiry of finished jobs.
- A Docker image for `linux/amd64` and `linux/arm64` with yt-dlp 2026.12.06, Debian's FFmpeg and Deno, running as uid 1000 with a healthcheck, plus a `compose.yaml` example with a read-only root, no capabilities and no-new-privileges.
- Licence notices for every bundled component in `/usr/share/licenses/yt-dlparr/` in the image, and the corresponding source of the image's GPL-licensed Debian packages attached to each release.

[Unreleased]: https://github.com/rtaz03/yt-dlparr/compare/v0.1.0...HEAD
[0.1.0]: https://github.com/rtaz03/yt-dlparr/releases/tag/v0.1.0
