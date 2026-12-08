# yt-dlparr

A self-hosted web UI and Docker image around [yt-dlp](https://github.com/yt-dlp/yt-dlp). Paste a URL, pick a few options, and get the file in your browser, in a save folder for Plex, Jellyfin or Navidrome, or both.

![The yt-dlparr form, with the Downloads panel open beside it showing one video downloading at 62%](docs/images/screenshot.png)

> [!WARNING]
> **Security: read before you run it.**
>
> - **No authentication.** Anyone who can reach the port can start downloads and fill the disk up to the free-space floor. Jobs have no owner: anyone can see every job's URL and title, and cancel, delete or download it, unless a sign-in proxy you trust names the user and yt-dlparr [scopes jobs per user](docs/how-to/deploy.md#signed-in-users). That separates jobs, not files in the save folders. Beyond your LAN, put a reverse proxy with authentication and HTTPS in front.
> - **Firewalls don't cover it.** Docker's published ports bypass ufw and firewalld rules. To keep it off the network, publish on `127.0.0.1` behind the proxy.
> - **`YTDLPARR_ALLOWED_HOSTS` is required.** List the host names you open yt-dlparr with; requests with any other `Host` are refused, which blocks DNS rebinding. `*` accepts any host and turns that off.
> - **Cookies.** Sign-in cookies are kept in your browser and sent with every job that uses them, so beyond your LAN use HTTPS through the reverse proxy. The server keeps them only while the job runs. In the browser they are stored in IndexedDB for this site, so any script on this site could read them; remove them in the Sign-in tab on a shared computer.
> - **SSRF.** yt-dlp will fetch any `http(s)` URL from inside the container's network (router pages, other containers, cloud metadata) and serve back what it gets. Private address ranges are not blocked; [limit what yt-dlp can reach](docs/how-to/deploy.md#5-limit-what-yt-dlp-can-reach) with an internal network and a proxy, or firewall rules.
> - **SponsorBlock.** When you use it, the video's ID is sent to the SponsorBlock API.

## Quickstart

You need Docker with Compose. The container runs as user 1000:1000, so the folders it writes to must belong to that user.

```sh
mkdir yt-dlparr && cd yt-dlparr
curl -fsSLO https://raw.githubusercontent.com/rtaz03/yt-dlparr/main/docker/compose.yaml
mkdir -p data media/video media/audio
sudo chown -R 1000:1000 data media
```

In `compose.yaml`, replace `nas.example.lan` in `YTDLPARR_ALLOWED_HOSTS` with the name or IP address you will open yt-dlparr with from other machines; `localhost` is already there. The server refuses to start without the setting. Then start it:

```sh
docker compose up -d
```

Open <http://localhost:8080> and paste a URL. Saved files appear in `media/video` and `media/audio`; edit the volumes in `compose.yaml` to point them at your library.

On Docker Desktop (macOS and Windows) skip the `chown`: Desktop maps file ownership for you.

To run as another user, put `PUID` and `PGID` in a `.env` file beside `compose.yaml`, not under `environment:`; [Make the folders](docs/how-to/deploy.md#1-make-the-folders) explains why and covers Synology, Unraid and TrueNAS.

For a NAS, a reverse proxy, and folder permissions, see [Deploy yt-dlparr on a NAS or home server](docs/how-to/deploy.md). For what happens to a job from the moment you press Download, see [How a download moves through yt-dlparr](docs/explanation/job-flow.md).

With Embed metadata on, an `.nfo` file is written beside each video. To show your videos in Jellyfin, see [Show yt-dlparr videos in Jellyfin](docs/how-to/jellyfin.md).

## Settings

Set these as environment variables in `compose.yaml`. Each one is also a flag: drop `YTDLPARR_`, lowercase it and use `-` for `_` (`--video-dir`). `yt-dlparr --help` prints the same list.

| Env var | Default | Meaning |
| --- | --- | --- |
| `YTDLPARR_ALLOWED_HOSTS` | required | Comma-separated `Host` values, with or without a port, the server answers, or `*` for any host. The server won't start without it. |
| `YTDLPARR_AUDIO_DIR` | unset | Save folder for audio; unset disables saving audio. |
| `YTDLPARR_AUDIO_TEMPLATE` | `%(uploader\|Unknown).80B/%(title)s [%(id)s].%(ext)s` | yt-dlp output template for audio, relative to the save folder. The default saves into a folder per uploader. |
| `YTDLPARR_DATA_DIR` | `/data` | Job list, staging folders and the yt-dlp and Deno caches. Mount it so jobs survive restarts. |
| `YTDLPARR_JOB_TIMEOUT` | `6h` | Running time after which a job is stopped and fails. |
| `YTDLPARR_LIMIT_RATE` | unset | Download speed limit per job in bytes per second, such as `500K` or `5M`; unset sets no limit. |
| `YTDLPARR_LOG_FORMAT` | `text` | `text`, or `json` for log collectors. Each request's line and any error it returns carry the same request ID, also sent as `X-Request-Id`. |
| `YTDLPARR_LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error`. `debug` adds yt-dlp's output and a command to paste for each job; cookies never appear in the log. |
| `YTDLPARR_MAX_CONCURRENT` | `2` | Jobs running at once. The `/tmp` tmpfs stays small at any value, since yt-dlp unpacks nothing there. |
| `YTDLPARR_MAX_FILESIZE` | unset | Largest file yt-dlp downloads, such as `500M` or `2G`; unset sets no limit. HLS and DASH downloads ignore it. |
| `YTDLPARR_MAX_JOBS` | 10 × `MAX_QUEUED` | Jobs the server holds, finished ones included. When it is full, a new job drops the oldest finished one early; only when every held job is queued or running is it refused. At least `MAX_QUEUED` + `MAX_CONCURRENT`. |
| `YTDLPARR_MAX_QUEUED` | `50` | Queued jobs before new ones are refused. |
| `YTDLPARR_MIN_FREE_SPACE` | `1GiB` | New jobs are refused when the data, staging or save folder has less free space; `0` turns the check off. |
| `YTDLPARR_PORT` | `8080` | HTTP port, on all interfaces. |
| `YTDLPARR_PROXY` | unset | Proxy for yt-dlp's traffic, such as `http://host:3128` or `socks5://user:password@host:1080`. It is never logged or shown, and reaches yt-dlp in its environment, not its command line. Downloads then use yt-dlp's own downloader, so FFmpeg doesn't fetch around the proxy. With a SOCKS proxy, live streams are refused, because FFmpeg would fetch them around it. |
| `YTDLPARR_RESTRICT_FILENAMES` | `false` | Keep file names to ASCII with no spaces. |
| `YTDLPARR_RETRIES` | `10` | How often yt-dlp retries a failed request or fragment, from `0` to `100`, waiting 1 s, then 2 s, 4 s and so on up to 30 s between tries. |
| `YTDLPARR_SOCKET_TIMEOUT` | `20s` | How long yt-dlp waits on a silent connection before it retries, from `1s` to `10m`. |
| `YTDLPARR_STAGING_DIR` | `<data dir>/staging` | Where yt-dlp downloads before a file is saved. On the same mount as the save folders, saves are instant hard links instead of copies; see [Instant saves](docs/how-to/deploy.md#instant-saves-one-media-mount). It may not be, contain or sit inside a save folder. |
| `YTDLPARR_STAGING_TTL` | `24h` | How long a finished job, and a file that wasn't saved, stay on the server. |
| `YTDLPARR_STALL_TIMEOUT` | `10m` | A job that shows no progress for this long is stopped and fails. From `1m` to the job timeout, and longer than yt-dlp's retries can take: (retries + 1) × (socket timeout + 30 s). Post-processing, such as converting audio, doesn't count. Left unset with a job timeout of `10m` or less, it is off, since the job timeout already stops the job. |
| `YTDLPARR_TRUSTED_PROXIES` | unset | Comma-separated host names (such as the Compose service `caddy`) or single IP addresses of the sign-in proxies yt-dlparr trusts to name the user; no address ranges. When set, each user sees only their own jobs, and any request that doesn't come from one of these proxies with a valid user is refused with 403, so direct access to the port stops working. Names are looked up again every 30 s. |
| `YTDLPARR_UMASK` | `022` | Permissions of saved files and of the folders created for them: files get `0666` and folders `0777` minus this mask. Three octal digits starting with `0`, such as `002` for group-writable; `0002` is accepted too. Staging, existing folders and the data folder keep their modes. |
| `YTDLPARR_USER_HEADER` | `Remote-User` | The header the trusted proxies put the signed-in user in, such as `X-authentik-username` or `X-Forwarded-User`. Needs `YTDLPARR_TRUSTED_PROXIES`; names with `_` are refused. |
| `YTDLPARR_VIDEO_DIR` | unset | Save folder for video; unset disables saving video. |
| `YTDLPARR_VIDEO_TEMPLATE` | `%(channel,uploader\|Unknown).80B/%(title)s [%(id)s].%(ext)s` | yt-dlp output template for video, relative to the save folder. The default saves into a folder per channel. |

The server checks every setting at startup and exits, naming the setting, if one is wrong or a folder isn't writable.

## Updating

```sh
docker compose pull
docker compose up -d
```

Jobs and caches live in `data`, so they survive the update. Each image pins one yt-dlp release; when sites change, update to a newer image. [Update](docs/how-to/deploy.md#6-update) in the deploy guide says what happens to running jobs.

## Languages

The interface is in English, Spanish, German, French, Brazilian Portuguese, Simplified Chinese and Japanese. The first visit follows the browser's language; the language menu in the header changes it, and the choice is saved in the browser. Every language but English is machine-translated, and the menu says so. Corrections from native speakers are welcome: each language is one `messages.po` file, described in [Adding a language](CONTRIBUTING.md#adding-a-language).

## Legal

You are responsible for following the terms of the sites you download from, as with yt-dlp.

## Built on

yt-dlparr is a thin front end. The real work is done by these projects, each under its own licence:

| Project | What it does here | Licence |
| --- | --- | --- |
| [yt-dlp](https://github.com/yt-dlp/yt-dlp) | Downloads and post-processes every file; yt-dlparr runs it as a subprocess | yt-dlp's source is under the [Unlicense](https://github.com/yt-dlp/yt-dlp/blob/master/LICENSE). The image ships yt-dlp's `yt-dlp_linux` (or `_aarch64`) build, a folder with its own Python that bundles GPLv3+ code, so that build is [GPLv3+](https://www.gnu.org/licenses/gpl-3.0.html) as shipped; see yt-dlp's [third-party licences](https://github.com/yt-dlp/yt-dlp/blob/master/THIRD_PARTY_LICENSES.txt) |
| [FFmpeg](https://ffmpeg.org/) | Merging, audio extraction, remuxing and embedding | [LGPL-2.1-or-later](https://www.gnu.org/licenses/old-licenses/lgpl-2.1.html): the image builds a minimal FFmpeg from the signed release tarball, with only what yt-dlp needs for yt-dlparr's options, linking LAME, Opus, libxml2, OpenSSL and zlib from Debian |
| [Deno](https://deno.com/) | JavaScript runtime yt-dlp uses for YouTube's challenges | [MIT](https://github.com/denoland/deno/blob/main/LICENSE.md) |
| [tini](https://github.com/krallin/tini) | PID 1 in the container | [MIT](https://github.com/krallin/tini/blob/master/LICENSE) |
| [distroless](https://github.com/GoogleContainerTools/distroless) and [Debian](https://www.debian.org/) | The image's base: glibc, OpenSSL, CA certificates and time zones from Debian trixie, with no shell or package manager; tini and FFmpeg's other libraries are Debian's packages too | Each Debian package under its own licence, listed in `/usr/share/doc/*/copyright`; distroless's build files under [Apache-2.0](https://github.com/GoogleContainerTools/distroless/blob/main/LICENSE) |
| [Go](https://go.dev/) and the server's modules | The server | [BSD-3-Clause](https://go.dev/LICENSE), Apache-2.0 and MIT |
| [React](https://react.dev/), [Vite](https://vite.dev/), [Tailwind CSS](https://tailwindcss.com/), [shadcn/ui](https://ui.shadcn.com/), [Radix](https://www.radix-ui.com/) and the [Geist](https://vercel.com/font) fonts | The web UI | MIT, ISC, Apache-2.0 and 0BSD; the fonts under OFL-1.1 |

### Licence notices and source code

yt-dlparr's own licence covers only its own code. The Docker image also contains the programs above, each under its own licence, and the GPL components keep their GPL terms.

- **In the image**, `/usr/share/licenses/yt-dlparr/` holds yt-dlparr's licence, the notices for the Go server's modules (`THIRD_PARTY_NOTICES.go.txt`) and the web UI (`third-party-notices.web.txt`), yt-dlp's, Deno's and FFmpeg's licence files, and `SOURCES`, which lists every Debian package's exact source version, the yt-dlp and Deno releases, and FFmpeg's release tarball with the configure line it was built with. Debian's own notices are in `/usr/share/doc/*/copyright`. The image has no shell, so copy them out to read them:

  ```sh
  id="$(docker create ghcr.io/rtaz03/yt-dlparr)"
  docker cp "$id:/usr/share/licenses/yt-dlparr" ./yt-dlparr-licences
  docker rm "$id"
  ```

- **In the UI**, the Licences link in the header opens the web UI's notices.
- **With each GitHub release**, `yt-dlparr-<version>-debian-sources.tar.gz` holds the complete source of the image's GPL-family (GPL, LGPL, AGPL) Debian packages, `ffmpeg-<version>.tar.xz` and its `.asc` signature are FFmpeg's source (built with the configure line in `SOURCES`), and `yt-dlparr-<version>-notices.tar.gz` holds the notices above. yt-dlp's and Deno's source is at the release tags `SOURCES` names.

## Development

See [CONTRIBUTING.md](CONTRIBUTING.md) to set up, run the tests and send a change, and the [design](.agents/plans/2026-12-06-yt-dlparr-design.md) for the contracts. Releases follow [How to release yt-dlparr](docs/how-to/release.md); security reports follow [SECURITY.md](SECURITY.md). In short:

```sh
just setup   # tools, dependencies and git hooks
just dev     # the server on a fake yt-dlp, with the Vite dev server
just check   # lint, build and every test layer
```

## Licence

yt-dlparr's own code is released under the [BSD Zero Clause License (0BSD)](LICENSE): use, copy, modify and distribute it for any purpose, with or without a fee and without attribution.
