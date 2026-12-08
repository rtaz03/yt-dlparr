# Changelog

All notable changes to yt-dlparr are documented here. The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the project uses [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.2.0] - 2026-12-08

### Added

- `YTDLPARR_TRUSTED_PROXIES` names the sign-in proxies (host names or single IP addresses) whose user header yt-dlparr trusts, and `YTDLPARR_USER_HEADER` sets that header (default `Remote-User`). See [Signed-in users](docs/how-to/deploy.md#signed-in-users).
- With those set, each user sees only their own jobs, events and files. Requests without a user are refused with 403, and `/api/info` reports the user.
- The web UI shows a signed-out screen when the proxy forwards a request without a user.
- `YTDLPARR_UMASK` sets the permissions of saved files and of the folders created for them (default `022`). Staging, `jobs.jsonl` and existing folders keep their modes.
- At `debug`, the `yt-dlp argv` log line carries a `command` to paste into a shell. The URL's query and the proxy are hidden, and cookies are a placeholder.
- The deploy guide gives Unraid's Extra Parameters line, its stop timeout and umask settings, and how to reproduce a job's command.

### Changed

- Downgrading to 0.1.0 drops the job owners from `jobs.jsonl`, so every job then shows to everyone.
- The image ships yt-dlp's onedir build, so it unpacks nothing at run time. The `/tmp` tmpfs is now `noexec,nosuid` and 64 MiB at any `YTDLPARR_MAX_CONCURRENT`, instead of executable and 512 MiB. Update your `compose.yaml` or Extra Parameters to match.
- yt-dlp starts faster: about 0.15 seconds instead of 0.37.

### Fixed

- A SIGTERM during startup now logs `stopped during startup` and exits 0, instead of reporting `context canceled` as a failed check.
- A job's step and bar stay on "Downloading" until the first download line, even when SponsorBlock runs before the download.
- A killed job no longer leaks about 90 MiB of `/tmp`.

## [0.1.0] - 2026-12-07

The first release: a self-hosted web UI and Docker image around yt-dlp that downloads one video or audio file per job.

### Added

#### Web UI

- A form: paste a URL, choose video or audio, and download. Advanced options cover video quality (best, or 2160p down to 480p), container (MP4, MKV, WebM), audio format (MP3, M4A, Opus, FLAC, WAV or the source's own) and quality, subtitles, embedded thumbnail, metadata and chapters, SponsorBlock (cut or mark segments, by category) and sign-in cookies.
- A Downloads panel with live progress over server-sent events, a queue, Cancel and Remove. Each card shows the video's title, site, channel and length (and the playlist it came from) as soon as yt-dlp reads the page.
- Each card names the step it is on, such as "Merging video and audio", "Embedding thumbnail" or "Saving to server", with its own bar, shows "Retrying (2/3)" while yt-dlp retries, and sums up the finished steps ("Downloaded 7 GB · merged"). Screen readers hear each new step, never percentages.
- Download history kept in the browser, with Retry, Remove and Clear history. Clear history and removing saved cookies show a toast with Undo.
- A health banner when the server can't save its job list, a folder can't be written to, or yt-dlp is old.
- A favicon and app icons, a web manifest so the page can be installed as an app, and link-preview tags. Some link-preview services skip the preview image, because a self-hosted page can only give its path.

#### Downloads and files

- Save folders: mount one folder for video and one for audio, and finished files are saved there so Plex, Jellyfin or Navidrome picks them up. Each job can also send the file to the browser, or both.
- Files are saved in a folder per channel (video) or uploader (audio), such as `Some Channel/Title [id].mp4`. The templates are settings; long names are cut to 80 bytes for the folder.
- Files are never overwritten: a name already taken gets a numbered suffix, such as `Title [id] (2).mp4`. A file appears under its final name only once complete.
- Saved files carry their upload date as `YYYY-MM-DD`, and audio without an album takes the channel's name as its album, so music libraries group it.
- A download with a fragment that can't be fetched fails, rather than leaving a gap in the file.
- Jobs survive restarts: queued jobs resume, interrupted ones restart or fail clearly, and finished files stay available until they expire. Jobs that used cookies ask for a retry, since cookies are never kept across a restart.
- Guards for a shared server: a job timeout, a stall timeout, a queue cap, a cap on jobs held, a free-space floor, an optional maximum file size and speed limit, and expiry of finished jobs.

#### Jellyfin

- With Embed metadata on, each video gets an `.nfo` file beside it, with the same name and suffix, so Jellyfin shows its title, description, upload date and channel. An existing `.nfo` is never replaced.
- A done card with two files has a Download all button and a Files list that links each one. [Show yt-dlparr videos in Jellyfin](docs/how-to/jellyfin.md) sets up the library.

#### Languages

- The interface is in English, Spanish, German, French, Brazilian Portuguese, Simplified Chinese and Japanese. The first visit follows the browser's language, the language menu in the header changes it, and dates, numbers, sizes and durations are written the local way.
- Every language but English is a machine-translated draft, marked as such in the menu; corrections are welcome.
- Every message the server sends has a stable `code` and named `params` beside its English `detail`, so the page shows it in the chosen language.

#### Configuration

- Every setting is an environment variable and a flag, checked at startup: the server exits, naming the setting, if one is wrong or a folder isn't writable. The README lists them all.
- `YTDLPARR_ALLOWED_HOSTS` is required: the host names you open yt-dlparr with, or `*` for any host.
- `YTDLPARR_STAGING_DIR` moves the folder yt-dlp downloads into. On the same mount as the save folders, saving is an instant hard link instead of a copy, and startup warns when a save would copy.
- `YTDLPARR_STALL_TIMEOUT` (default `10m`) stops a download that shows no progress, failing with "The download stopped making progress." Post-processing doesn't count.
- `YTDLPARR_SOCKET_TIMEOUT` and `YTDLPARR_RETRIES` tune yt-dlp's own retries, which wait 1 s, doubling up to 30 s, between tries.
- `YTDLPARR_PROXY` sends yt-dlp's traffic through a proxy, and `YTDLPARR_LIMIT_RATE` caps each download's speed.
- `YTDLPARR_MAX_JOBS` caps the jobs the server holds, finished ones included; when it is full, a new job drops the oldest finished one early.
- The example `compose.yaml` takes its user from `PUID` and `PGID` in the shell or a `.env` file, defaulting to 1000:1000.

#### Logging

- One log line per request (route, status, bytes, time) and one per job event, and a startup line with the versions and the effective settings.
- `YTDLPARR_LOG_LEVEL` (`debug`, `info`, `warn` or `error`). At `debug` the log carries yt-dlp's output for each job.
- `YTDLPARR_LOG_FORMAT` (`text` or `json`) writes JSON lines for log collectors.
- Each response carries an `X-Request-Id`, and error responses repeat it as `requestId`, so a user's error can be matched to its log lines.

#### Image and supply chain

- A Docker image for `linux/amd64` and `linux/arm64` on Google's distroless `cc-debian13`, with no shell or package manager, running as uid 1000 with tini and a healthcheck. It is about 110 MB compressed.
- yt-dlp 2026.12.06, Deno, and a minimal LGPL FFmpeg built from the signed release tarball and checked against the commands yt-dlp runs.
- A `compose.yaml` example with a read-only root, no capabilities and no-new-privileges. The deploy guide shows a debug container for looking inside.
- Licence notices for every bundled component in `/usr/share/licenses/yt-dlparr/` in the image. Each release attaches FFmpeg's source tarball and signature, the source of the image's GPL-family Debian packages, and the notices.
- Each release attaches an SPDX SBOM per platform, listing yt-dlp, Deno and FFmpeg with their versions, and attests it against the image; verify it with `gh attestation verify --predicate-type https://spdx.dev/Document/v2.3`. Release images build without the CI cache, and the Dockerfile's syntax frontend is pinned by digest.

### Security

- Every response carries a strict Content-Security-Policy (no inline scripts or styles, no `eval`), plus `Referrer-Policy: no-referrer`, `X-Frame-Options: DENY`, `Cross-Origin-Opener-Policy`, `Cross-Origin-Resource-Policy` and a `Permissions-Policy` that turns off features the app never uses. HSTS is left to your reverse proxy.
- API responses carry `Cache-Control: no-store`, so job URLs and titles stay out of browser and proxy caches.
- Cookies stay in the browser; the server keeps a job's copy only while its download runs, and never logs, returns or stores them in a job.
- Job URLs appear in the log only as their host; at `debug`, with the query hidden. The proxy never appears in the log, errors or `/api/info`.
- `YTDLPARR_PROXY` reaches yt-dlp in its environment, not its command line. With a proxy set, downloads use yt-dlp's own downloader, and live streams through a SOCKS proxy are refused, so FFmpeg never fetches around the proxy.
- A URL with a user name or password is refused, since every client sees every job's URL.
- Filename templates that contain `$` or start with `~` are refused at startup, since yt-dlp expands them. A template's folders can't lead outside a job's folder, a folder value that is only dots and punctuation, such as a channel named `..`, becomes `_`, and a file that still lands outside fails the job and is deleted.
- Saving copies the staged file that was checked, never a symlink swapped in after the check, and a job's file is served only from its own staging folder.
- Jobs loaded from `jobs.jsonl` are checked again: a line with an unknown state is skipped, and a queued job whose URL or options are no longer valid fails instead of running.
- yt-dlp's error text in a job is cleaned of control and bidi characters and cut to 2 KiB.
- File downloads and event streams are capped at 64 at once each, a download whose reader stops for a minute is dropped, and request headers are capped at 64 KiB.
- The page checks job events and the records it reads back from the browser's storage against the API's schemas, and drops any that don't match. A test keeps HTML and code sinks such as `innerHTML` and `eval` out of the web code.
- The deploy guide shows how to put yt-dlparr behind a reverse proxy, limit what yt-dlp can reach, keep the proxy setting in a private `env_file`, and cap the container's memory, processes and CPU. The README states that jobs have no owner.

[Unreleased]: https://github.com/rtaz03/yt-dlparr/compare/v0.2.0...HEAD
[0.2.0]: https://github.com/rtaz03/yt-dlparr/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/rtaz03/yt-dlparr/releases/tag/v0.1.0
