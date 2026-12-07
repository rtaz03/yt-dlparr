# Contributing to yt-dlparr

Thanks for helping. This guide covers setting up, the daily loop, tests, commits and review. The [design](.agents/plans/2026-12-06-yt-dlparr-design.md) is the source of truth for how yt-dlparr behaves: its contracts (HTTP API, options, the yt-dlp argv, files, cookies, security) are normative, so read the sections your change touches first, and update the design in the same change when a decision moves.

To report a security problem, follow [SECURITY.md](SECURITY.md) instead of opening an issue.

## Prerequisites

- Go 1.27 or later
- Node 24 (`.nvmrc`) with npm 11
- [just](https://just.systems/)
- golangci-lint v2.15
- shellcheck
- Docker with Buildx, only for `just image`, `just run-image` and `just smoke`

Every other tool (commitlint, markdownlint, Biome, oapi-codegen, govulncheck, actionlint, gitleaks) is pinned in `tools/` and runs from there; nothing is installed globally.

## Set up

```sh
just setup
```

It checks the tools above, installs the npm dependencies and Playwright's Chromium, and points git at the repository's hooks in `.githooks/`. The pre-commit hook runs gitleaks, `just lint` and `just test-unit`; the commit-msg hook runs commitlint.

## Daily loop

```sh
just dev
```

This runs the Go server on a fake yt-dlp with the Vite dev server in front. Paste `https://fixtures.invalid/audio` (or `video`, `failure`, `slow`) into the form; saved files land in a temporary folder the script prints. `YTDLPARR_DEV_REAL=1 just dev` uses the yt-dlp, ffmpeg and deno on your `PATH` instead.

Other commands:

| Command | What it does |
| --- | --- |
| `just fmt` | Formats Go (gofumpt, goimports) and JSON, YAML and the web app (Biome) in place. |
| `just lint` | Every static check: formatting, golangci-lint, `go mod tidy`, govulncheck, actionlint, gitleaks, the generated-code drift check, Biome, tsc, the translation catalogs (`lingui check sync`, `lingui compile --strict`), markdownlint, shellcheck and the private-path check. |
| `just generate` | Regenerates the Go server and the web client from `api/openapi.yaml`. Never edit generated files by hand. |
| `just build` | Builds the web app, then the binary into `bin/`. |
| `just image` | Builds the Docker image as `yt-dlparr:local` (`--platform linux/arm64` to build one platform; `--target debug` builds `yt-dlparr:debug`, the image plus busybox, for local debugging only). |
| `just run-image` | Runs the local image with the hardened flags on `127.0.0.1:8080`. |
| `just smoke` | Smoke-tests an image; `--full` also downloads real videos (needs the network). |
| `just mutate` | Mutation-tests the Go logic packages with gremlins; slow and manual (see Tests). |

## Tests

Write the test first and watch it fail, then write the code. Tests never run the real yt-dlp: they use the fake yt-dlp in `internal/ytdlp/ytdlptest/testdata/fakeytdlp`, which replays recorded fixtures.

| Layer | What goes there | Where | Command |
| --- | --- | --- | --- |
| Unit | One package, in-process: no subprocess, no listening socket | beside the code (`*_test.go`, web `*.test.ts`) | `just test-unit` |
| Integration | Crosses a package boundary, runs the fake yt-dlp, or serves HTTP | `integration/` folders, web `*.integ.test.tsx` | `just test-integ` |
| End to end | The built binary as a process, and Playwright journeys in Chromium | `e2e/`, `web/e2e/` | `just test-e2e` |

Go tests use testify, and goleak checks the concurrent packages for leaked goroutines in `TestMain`. Conventions are checked by tests in `internal/conventions` and by linters, each with a `testdata/` fixture it must catch.

Before you push, run:

```sh
just check
```

It runs lint, the build and all three test layers, the same as CI. E2E runs build into `bin/` and `web/dist`, so don't run two `just check` runs in one working tree at once; use a second worktree.

Mutation testing is manual and slow, so it is not part of `just check`. `just mutate` runs [gremlins](https://github.com/go-gremlins/gremlins) on the Go packages with real logic (or the package folders you name): it changes the code one small mutation at a time and runs that package's unit tests. A mutant that lives is a change no test caught; read each one and decide whether it is a missing test or an equivalent mutant that can't change behaviour. `--min-efficacy N` fails below N percent killed; reports land in `.cache/mutate/`.

## Commits

Commits are one line in the [Conventional Commits](https://www.conventionalcommits.org/) form, with a required scope and no body:

```text
feat(jobs): retry a failed job from the history panel
```

The allowed scopes are in `tools/commitlint.config.mjs`. commitlint rejects anything else, including a body or a `Co-Authored-By` trailer.

Commit with your GitHub no-reply address, and keep personal information out of the repository: no real names, other accounts or absolute paths from your machine. `scripts/check-private.sh` catches home-directory paths in files and commit messages.

## Adding a download option

Every flag that reaches yt-dlp comes from one typed allowlist; there is no raw "extra arguments" field, by design. To add an option:

1. Confirm the flag's exact spelling and behaviour at the pinned yt-dlp version, and that it can't run commands, load config or plugins, or read arbitrary files.
2. Add its row to the design's [Options](.agents/plans/2026-12-06-yt-dlparr-design.md#options) table, and its place in the [Argv](.agents/plans/2026-12-06-yt-dlparr-design.md#argv) order.
3. Add it to `api/openapi.yaml` and run `just generate`.
4. Write the validation, argv and web form tests, then the Go type field in `internal/ytdlp`, its argv mapping and validation, and the form field in `web/src`. The Go options type and the web form stay in sync, field for field.

## Adding a user message

A message the server sends a user is a code with an English template. Add the code and its template to `internal/ytdlp/messages.go` and the code to the `MessageCode` enum in `api/openapi.yaml`, then run `just generate`. Templates are one or two sentences, at most 25 words, ending with a period; their `{name}` params never hold cookies, paths or URLs. See the design's [User messages](.agents/plans/2026-12-06-yt-dlparr-design.md#user-messages).

After a new code, run `npm run extract --prefix web` (below) so the catalogs carry it; the web app shows it through `messageFor`.

## Adding a string

Every piece of text the web app shows goes through [Lingui](https://lingui.dev/), so it can be translated:

- In a component, take `t` from `useLingui()` (`import { useLingui } from "@lingui/react/macro"`) and write ``{t`Save cookies`}``, also for `aria-label`, `title`, `placeholder` and `alt`. Biome's `noJsxLiterals` refuses bare text in JSX, and a conventions test refuses literal text in those attributes and in toasts.
- Outside a component, write ``i18n._(msg`Cleared the history.`)`` with `msg` from `@lingui/core/macro` and `i18n` from `@/i18n/i18n.ts`, inside a function so it reads the active language each time.
- Counts use `plural`: ``t`${plural(count, { one: "# file", other: "# files" })}` ``. Numbers, sizes, dates and durations go through `Intl` with `i18n.locale` (see `web/src/components/downloads/format.ts`).
- Product and format names (yt-dlp, YouTube, SponsorBlock, MP4) stay as plain strings.
- Use logical classes (`ps-4`, `me-1`, `start-0`, `border-s`), never `pl`, `mr`, `left` or `border-l`, so a right-to-left language lays out without rework.

Then run:

```sh
npm run extract --prefix web
```

It adds the new message to every catalog in `web/src/locales/`, with an empty translation outside English. `just lint` fails until the catalogs match the code.

## Adding a language

1. Add the locale to `LOCALES` in `web/src/i18n/locales.ts`, named in its own language, with `machineTranslated` and its direction.
2. Teach `matchLocale` in `web/src/i18n/detect.ts` any browser tags that should pick it, with a test in `detect.test.ts`.
3. Run `npm run extract --prefix web` to create `web/src/locales/<locale>/messages.po`, then fill in every `msgstr`, keeping `{placeholders}` and plural forms intact.
4. Check it with the pseudo-locales: `ui-check` runs `en-XA` (about 40% longer) and `ar-XB` (right to left), and the real `de` and `ja`, at 390 and 1280 px and fails on a control whose text overflows. A unit test (`web/plugins/catalog-check.test.ts`) fails on a missing message, a dropped or renamed placeholder, or plural forms the locale doesn't use.

## Fixtures

The fake yt-dlp replays `internal/ytdlp/ytdlptest/testdata/fixtures/`: recorded scenarios (`audio`, `video`, `failure`) and hand-written `synthetic-*.jsonl` ones. Its [README](internal/ytdlp/ytdlptest/testdata/fixtures/README.md) describes the format and each scenario.

`just record-fixtures` re-records the recorded ones with the pinned yt-dlp. It needs the network and a local `ffmpeg` and `deno`, and never runs in CI. Re-record when yt-dlp is bumped or the argv changes, and review the diff: the recorder refuses output with home-directory paths, temporary folders or names from the video's metadata, but a human still reads it. A scenario that can't be recorded, such as a hang or a second file, gets a synthetic fixture.

## Review

Open a pull request against `main`. Before asking for review:

- `just check` passes.
- New behaviour has tests that were seen failing first.
- The design, README and docs match what you built. User-facing docs follow [Diátaxis](https://diataxis.fr/): how-to guides in `docs/how-to/`, explanations in `docs/explanation/`.
- Cookies never reach jobs, responses, events, logs, errors or served files.

Reviewers look at correctness against the design's contracts, security (argv, path containment, cookies, the `Host` check), test quality, and, for the web app, accessibility to WCAG 2.2 AA. Releases are covered in [How to release yt-dlparr](docs/how-to/release.md).
