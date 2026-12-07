# yt-dlparr

A self-hosted web UI and Docker image around [yt-dlp](https://github.com/yt-dlp/yt-dlp): paste a URL, pick options, get the file, and optionally publish it into save folders for Plex, Jellyfin or Navidrome.

Status: Phase 3 (Docker image, compose example and CI). Build it locally with `just image`; it is not yet published to `ghcr.io/rtaz03/yt-dlparr`.

> [!WARNING]
> **Security: read before you run it.**
>
> - **No authentication.** Anyone who can reach the port can start downloads and fill the disk up to the free-space floor. Beyond your LAN, put a reverse proxy with authentication and HTTPS in front.
> - **Firewalls don't cover it.** Docker's published ports bypass ufw and firewalld rules. To keep it off the network, publish on `127.0.0.1` behind the proxy.
> - **Set `YTDLPARR_ALLOWED_HOSTS`.** Requests with any other `Host` are refused, which blocks DNS rebinding. When it is empty, any host is accepted.
> - **Cookies.** Sign-in cookies are kept in your browser and sent with every job that uses them, so beyond your LAN use HTTPS through the reverse proxy. The server keeps them only while the job runs. In the browser they are stored in IndexedDB for this site; remove them in the Sign-in tab on a shared computer.
> - **SSRF.** yt-dlp will fetch any `http(s)` URL from inside the container's network (router pages, other containers, cloud metadata) and serve back what it gets. Private address ranges are not blocked.

## Quickstart

Coming in Phase 4.

## Configuration

Coming in Phase 4.

## Development

Prerequisites:

- Go 1.27
- Node 24
- just
- golangci-lint v2.15
- shellcheck

gitleaks, actionlint, govulncheck and the code generators run from the Go tools modules in `tools/`, and Biome, commitlint and markdownlint from `tools/package.json`, so nothing else needs a global install.

Install dependencies and the git hooks, then lint, test and build everything:

```sh
just setup
just check
```

Format JSON, YAML, the web app and Go in place with `just fmt`.

Tests come in three layers, per the design's Testing section; none of them runs the real yt-dlp:

- `just test-unit`: tooling tests, Go unit tests and the web's `*.test.ts`. The pre-commit hook runs it after `just lint`.
- `just test-integ`: Go tests in `integration/` folders, which run the fake yt-dlp or serve HTTP, and the web's `*.integ.test.tsx` component tests.
- `just test-e2e`: Playwright (Chromium, installed by `just setup`) drives the built binary, with the fake yt-dlp first on `PATH`, through `scripts/e2e-server.sh`.

`just test` runs the first two; `just check` runs all three after lint and build.

Run the Go server on the fake yt-dlp, with the Vite dev server in front of it, then open <http://localhost:5173> and paste `https://fixtures.invalid/audio` (or `/failure`). `YTDLPARR_DEV_REAL=1 just dev` uses the `yt-dlp`, `ffmpeg` and `deno` on your `PATH` instead:

```sh
just dev
```

## Legal

Users are responsible for complying with the terms of the sites they download from, as with yt-dlp.

## Built on

yt-dlparr is a thin front end. The real work is done by these projects, each under its own licence:

| Project | What it does here | Licence |
| --- | --- | --- |
| [yt-dlp](https://github.com/yt-dlp/yt-dlp) | Downloads and post-processes every file; yt-dlparr runs it as a subprocess | [Unlicense](https://github.com/yt-dlp/yt-dlp/blob/master/LICENSE). The standalone `yt-dlp_linux` binaries in the image bundle GPLv3+ code, so that binary as shipped is [GPLv3+](https://www.gnu.org/licenses/gpl-3.0.html); see yt-dlp's [third-party licences](https://github.com/yt-dlp/yt-dlp/blob/master/THIRD_PARTY_LICENSES.txt) |
| [FFmpeg](https://ffmpeg.org/) | Merging, audio extraction, remuxing and embedding | [LGPL-2.1-or-later, with optional GPL parts](https://ffmpeg.org/legal.html); the image uses Debian's build |
| [Deno](https://deno.com/) | JavaScript runtime yt-dlp uses for YouTube's challenges | [MIT](https://github.com/denoland/deno/blob/main/LICENSE.md) |
| [tini](https://github.com/krallin/tini) | PID 1 in the container | [MIT](https://github.com/krallin/tini/blob/master/LICENSE) |
| [Go](https://go.dev/) | The server | [BSD-3-Clause](https://go.dev/LICENSE) |
| [React](https://react.dev/), [Vite](https://vite.dev/), [Tailwind CSS](https://tailwindcss.com/), [shadcn/ui](https://ui.shadcn.com/) and [Radix](https://www.radix-ui.com/) | The web UI | MIT |

yt-dlparr's own licence covers only its own code. The Docker image also contains the programs above, and each stays under its own licence; GPL components keep their GPL obligations.

## Licence

yt-dlparr's own code is released under the [BSD Zero Clause License (0BSD)](LICENSE): use, copy, modify and distribute it for any purpose, with or without a fee and without attribution.
