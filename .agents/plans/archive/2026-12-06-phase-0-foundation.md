# Phase 0: repository foundation

| Field | Value |
| --- | --- |
| Design | [2026-12-06-yt-dlparr-design.md](../2026-12-06-yt-dlparr-design.md) |
| BASE | none: `main` has no commits yet; the design doc is the only file |
| Date | 2026-12-06 |

## Goal

Lay the repository foundation from the design's [Phasing](../2026-12-06-yt-dlparr-design.md#phasing) row 0, with no product code. After this phase every later phase can start with `write-phase-plan`, implement test first, lint and test with one command, and end with `end-of-phase`.

## Done when

1. On a clean clone `just setup && just check` exits 0. Before the first commit, "clean clone" means: `git ls-files -co --exclude-standard` copied into a fresh temporary directory, `git init` there, then the two commands.
2. After `just check`, `git status --porcelain` is the same as before (the build leaves no tracked change, `web/dist/.gitkeep` included).
3. `scripts/check-private.sh` passes, the owner's local identity check (in the gitignored `CLAUDE.local.md`) passes, and `git config user.email` is a GitHub no-reply address.
4. The reviewers (code, security, docs, ui) have no open blocking findings.
5. Nothing is committed, pushed or published until the owner says so.

## Pinned versions

From the researcher on 2026-12-06. Each version is pinned exactly in its lockfile; `package.json` uses `^` ranges at these versions.

| Tool | Version | Pinned in |
| --- | --- | --- |
| Go | 1.27.4 (`go 1.27`, `toolchain go1.27.4`) | `go.mod`, CI via `go-version-file` |
| Node | 24.23.0 (LTS) | `.nvmrc`; `engines` `>=24 <25` in `web/` and `tools/` |
| Vite, @vitejs/plugin-react | 8.4.1, 6.3.1 | `web/` |
| React, react-dom, @types/react, @types/react-dom | 19.3.1, 19.3.1, 19.3.3, 19.3.0 | `web/` |
| TypeScript | 7.0.2 (see D6) | `web/` |
| tailwindcss, @tailwindcss/vite | 4.3.5, 4.3.5 | `web/` |
| shadcn CLI | 4.24.1 (run via `npx shadcn@4.24.1`, not a dependency) | `web/components.json` |
| @biomejs/biome | 2.6.10 (`css.parser.tailwindDirectives`) | `web/` |
| Vitest, jsdom | 5.1.2, 31.0.1 | `web/` |
| @testing-library/react, dom, jest-dom, user-event | 16.3.3, 10.x, 8.0.0, 14.6.14 | `web/` (jest-dom 8 needs `@testing-library/dom` as a peer) |
| @types/node | 24.19.4 (`^24`) | `web/` |
| @commitlint/cli, config-conventional | 21.3.0, 21.3.0 | `tools/` |
| markdownlint-cli2 | 0.24.2 | `tools/` |
| golangci-lint | v2.15.0 | `.golangci.yml` (`version: "2"`), CI action input |
| gitleaks, shellcheck, just | 8.30.1, 0.12.0, 1.59.0 | `setup.sh` checks presence (minimum versions are advisory) |
| actions/checkout | v7.0.1 `3d3c42e5aac5ba805825da76410c181273ba90b1` | `check.yaml` |
| actions/setup-go | v7.1.0 `d8cbb8045d7f43706b9177cceb36c1f91a6644d5` | `check.yaml` |
| actions/setup-node | v7.2.0 `8fccf151e3ba8038c300f83b40c8fd1e94f9c5ce` | `check.yaml` |
| golangci/golangci-lint-action | v9.3.0 `ba0d7d2ec06a0ea1cb5fa41b2e4a3ab91d21278a` | `check.yaml` |
| taiki-e/install-action (installs just) | v2.90.16 `ba5e746c23a7afe3397118297613968c6e2d46e6` | `check.yaml`; preferred over `extractions/setup-just`, whose only release is a moving `v4` tag |

`idb-keyval` 6.3.0 and `fake-indexeddb` 6.2.9 are noted for Phase 2 and not installed now.

## Owner decisions

Recommended defaults; the plan assumes each one unless the owner overrides it.

| # | Question | Recommendation |
| --- | --- | --- |
| D1 | The Phasing row says `go 1.25`; the Decisions table says the latest stable Go. | `go 1.27` in `go.mod` (the latest stable). The `ignore` directive and `http.CrossOriginProtection` need at least 1.25, so both readings work. |
| D2 | Licence (open question in the design). | Owner decided: the most permissive licence, so 0BSD in `LICENSE`. The README credits the projects it is built on, with their licences. |
| D3 | Private-data check. Personal names can't be listed in a repo file without breaking the rule they enforce. | `scripts/check-private.sh` in `just lint` fails on home-directory paths (macOS, Linux and Windows user-folder prefixes followed by a name) in tracked files. Names are covered by the rule in `AGENTS.md`, by reviewers, and by the owner's local identity check, kept in the gitignored `CLAUDE.local.md` because it isn't a repo tool. |
| D4 | shadcn components in Phase 0. | `init` plus `Button` only, to prove the pipeline works. Phase 2 adds the rest of the design brief's list. |
| D5 | Playwright and axe for `ui-check`. | The skill is written now; the packages are installed in Phase 2, when there is UI to check. |
| D6 | TypeScript 7.0 (the Go-native compiler) is the latest stable. Tool support is new. | Use 7.0.2. If `tsc -b`, Vite or Biome break with it, T4 falls back to the latest 6.x and records why in the design's Decisions table. |
| D7 | shadcn 4.x has no `--base-color` flag; the colour comes from a prompt or a preset. | `npx shadcn@4.24.1 init -t vite -b radix -y`, then set `tailwind.baseColor: "neutral"` in `components.json` and use the neutral dark tokens, as the design brief requires. |

## Shared interfaces

Tasks run in parallel on disjoint files. These names are the contract between them.

| Command | Owner task | Does |
| --- | --- | --- |
| `npm run build` in `web/` | T4 | `tsc -b && vite build` into `web/dist`, then recreates `web/dist/.gitkeep` |
| `npm run lint` in `web/` | T4 | `biome ci .` plus `tsc -b --noEmit` |
| `npm run test` in `web/` | T4 | `vitest run` |
| `npm run lint:md` in `tools/` | T2 | `markdownlint-cli2` over the repo's Markdown, run from the repo root |
| `npx --prefix tools commitlint --edit <file>` | T2 | Commit-message check, used by the hook |
| `go build ./...`, `go test ./...` | T3 | Builds and tests the Go module, with `web/dist` embedded |
| `golangci-lint run` | T3 config, T2 calls it | Go lint using `.golangci.yml` |

`just` recipes (T2): `setup`, `dev`, `build`, `lint`, `test`, `check`, plus `image`, `run-image`, `smoke` and `record-fixtures`. The last four print "not yet: Phase N" and exit 1. Logic lives in `scripts/*.sh`; the justfile only calls scripts.

## Tasks

### T1: Agent entry point, agents and skills

**Files**: `AGENTS.md`; `.agents/agents/{implementer,code-reviewer,security-reviewer,docs-reviewer,ui-reviewer,researcher}.md`; `.agents/skills/{write-phase-plan,end-of-phase,add-option,add-convention,ui-check}/SKILL.md`; `.claude/CLAUDE.md` (exactly `@../AGENTS.md`); symlinks `.claude/agents -> ../.agents/agents` and `.claude/skills -> ../.agents/skills`.

**API**: Agents are Claude Code subagent files with frontmatter `name`, `description` and `tools`. `researcher` gets read-only tools plus web search and fetch. The reviewers get read-only tools plus `Bash` for running checks. Skills are `SKILL.md` with frontmatter `name` and `description`. Every purpose and rule comes from the design's [Agents and skills](../2026-12-06-yt-dlparr-design.md#agents-and-skills) tables; nothing is added. `implementer` defines a fixed report format: task, files changed, tests added (written to fail first), commands run with their results, design edits, open questions.

`AGENTS.md` sections:

- What the project is, with a link to the design.
- Commands (`just …`).
- Repository layout (the design's table, by reference).
- Conventions: test first; Go standard library only; never run real yt-dlp in tests; the design is updated in place.
- Commits: one-line conventional with a required scope from the design's list; no body; no `Co-Authored-By` trailer; never commit, push, create repos or publish images without the owner's go-ahead.
- Personal information: don't commit real names, other accounts or absolute paths from your machine; commit with a GitHub no-reply address; developer-specific checks live in a gitignored `CLAUDE.local.md`.
- Process: phase plan, then implementers, then `end-of-phase`.

**Tests first**: none (Markdown only). `just lint` covers it through markdownlint and `check-private.sh`.

**Verify**: `just lint` passes; `readlink .claude/agents` prints `../.agents/agents`; every agent and skill listed in the design exists, and none that isn't.

**Out of scope**: editing the design doc; Claude Code settings or permissions files.

### T2: Repo hygiene, justfile, scripts, hooks, dev tools

**Files**: `.gitignore`, `.gitattributes`, `.editorconfig`, `.nvmrc`, `justfile`, `scripts/{setup,dev,build,lint,test,check,check-private,not-yet}.sh`, `.githooks/{pre-commit,commit-msg}`, `tools/package.json`, `tools/package-lock.json`, `tools/commitlint.config.mjs`, `.markdownlint-cli2.jsonc`.

**API**:

- `setup.sh`:
  - Checks the major versions of `go`, `node` and `npm`, plus the presence of `golangci-lint` and `shellcheck`, and `gitleaks` unless `CI=true`. Each missing tool fails with an install hint.
  - Runs `npm ci` in `web/` and `tools/`.
  - Sets `git config core.hooksPath .githooks`, a repo-local setting that is skipped when `CI=true`.
- `lint.sh`:
  - `gofmt -l` must print nothing, then `golangci-lint run`.
  - `npm run lint` in `web/` and `npm run lint:md` in `tools/`.
  - `shellcheck` over `scripts/*.sh` and `.githooks/*`.
  - `check-private.sh`.
- `test.sh`: `go test -race ./...`, then `npm run test` in `web/`.
- `build.sh`: the web build, then `go build -o bin/yt-dlparr ./cmd/yt-dlparr`.
- `check.sh`: lint, test and build, stopping at the first failure.
- `dev.sh`: Vite dev server only for now, with a note that the Go server comes in Phase 1.
- All scripts start with `#!/usr/bin/env bash` and `set -euo pipefail`, and `cd` to the repo root by script location, never by an absolute path.
- Commitlint config:
  - `type-enum`: feat, fix, refactor, docs, test, chore, ci, build, perf, revert.
  - `scope-empty: never` and `scope-enum` from the design's list.
  - `body-empty: always` and `footer-empty: always`.
  - `trailer-exists` is not used. A custom rule rejects `Co-Authored-By`.
- markdownlint: `MD013` off; ignores `**/node_modules/**` and `web/dist/**`.
- `.gitignore`: `node_modules/`, `web/dist/*` with `!web/dist/.gitkeep`, `bin/`, `coverage/`, `.env*`, `.claude/settings.local.json`, `test-results/`, `playwright-report/`.
- `.gitattributes`: `* text=auto eol=lf`, with lockfiles marked `-diff linguist-generated`.
- `.editorconfig`: UTF-8 and LF; tabs for Go and the justfile; two spaces for everything else.

**Tests first**:

- `check-private.sh` fails on a planted home-directory path (built at test time, so no literal path is committed) and passes without it. The script writes its own pattern so that it doesn't match itself (for example `/Use[r]s/`), with no allowlist.
- commitlint accepts `chore(tooling): add justfile`.
- commitlint rejects:
  - `chore: no scope`
  - `feat(nope): bad scope`
  - a message with a body
  - a message with a `Co-Authored-By` line

**Verify**: `just lint` (after T3 and T4 land); the commitlint cases above run against message files in the scratchpad; `shellcheck` is clean.

**Out of scope**: `image`, `run-image`, `smoke` and `record-fixtures` logic (stubs only); Renovate (Phase 3).

### T3: Go module skeleton

**Files**: `go.mod`, `cmd/yt-dlparr/main.go`, `cmd/yt-dlparr/main_test.go`, `web/embed.go`, `web/embed_test.go`, `web/dist/.gitkeep`, `.golangci.yml`.

**API**:

- `go.mod`: `module github.com/rtaz03/yt-dlparr`, the `go` line per D1, `ignore ./web/node_modules`. No requires.
- `web/embed.go`: `package web`; `//go:embed all:dist`; `var Dist embed.FS`; `func FS() fs.FS`, which returns `fs.Sub(Dist, "dist")`.
- `main.go`:
  - `var version = "dev"`, which ldflags will set later.
  - `--version` prints `yt-dlparr <version>`.
  - With no flag it prints "not implemented yet" to stderr and exits 2.
  - It imports `web` so the embed is compiled in.
  - Phase 1 replaces this.
- `.golangci.yml` (`version: "2"`):
  - `default: standard`, plus `gosec`, `errorlint`, `bodyclose`, `noctx`, `misspell`, `revive`, `unparam`.
  - Formatters: `gofmt` and `goimports`.

**Tests first**:

- `web/embed_test.go`: `FS()` opens `.gitkeep` on a clean clone, and serves `index.html` once a build has run (skipped when it is missing).
- `main_test.go`: `run([]string{"--version"}, &out)` writes `yt-dlparr dev`; `run(nil, …)` returns exit code 2.

**Verify**: `go build ./... && go test -race ./... && golangci-lint run`, run both in a fresh copy with an empty `web/dist` and after a web build.

**Out of scope**: config, HTTP server, any `internal/` package.

### T4: Web skeleton (Vite, React, Tailwind v4, shadcn)

**Files**: `web/package.json`, `web/package-lock.json`, `web/index.html`, `web/vite.config.ts`, `web/tsconfig*.json`, `web/biome.json`, `web/components.json`, `web/src/{main.tsx,App.tsx,App.test.tsx,index.css,test-setup.ts}`, `web/src/lib/utils.ts`, `web/src/components/ui/button.tsx`. Not `web/embed.go` or `web/dist/` (T3).

**API**:

- `package.json`: `private`, `type: module`, `engines.node` set to `>=24 <25`, and scripts `dev`, `build`, `lint`, `format`, `test`, `typecheck`.
- `vite.config.ts`:
  - React and `@tailwindcss/vite` plugins, `@` aliased to `src`.
  - `server.proxy` sends `/api` and `/healthz` to `http://localhost:8080`.
  - `build.outDir` is `dist` with `emptyOutDir: true`; the build script recreates `.gitkeep`.
  - Vitest `test` block: `jsdom`, `setupFiles`, globals off.
- shadcn: run non-interactively per D7, with CSS variables. Vitest 5's config shape is checked against its migration guide; the researcher could not confirm it. `index.css` keeps the dark theme only: the `.dark` tokens on `:root`, the page at `#0f0f0f`, and Geist is deferred to Phase 2.
- `biome.json`: recommended rules; the formatter uses two spaces and double quotes; the CSS parser has Tailwind directives on; `src/components/ui/**` is excluded from lint but kept in format. Generated shadcn code stays close to upstream.
- `App.tsx`: renders `<h1>yt-dlparr</h1>` and a disabled shadcn `Button` labelled "Download". It is a placeholder only.

**Tests first**: `App.test.tsx` (Testing Library) finds the heading by its role `heading` at level 1, named "yt-dlparr", and a button named "Download".

**Verify**:

- `npm ci && npm run lint && npm run test && npm run build` in `web/`.
- `git status` still shows `web/dist/.gitkeep` unchanged.
- A screenshot of the page isn't needed in Phase 0.

**Out of scope**: `idb-keyval`, `fake-indexeddb`, Playwright, axe and any real form (Phase 2); fonts.

### T5: README skeleton and CI

**Files**: `README.md`, `.github/workflows/check.yaml`.

**API**:

- `README.md`:
  - One-line pitch.
  - A "Status: under construction, not usable yet" note.
  - The security warning on the first screen (no auth; reverse proxy beyond the LAN; cookies; `YTDLPARR_ALLOWED_HOSTS`), worded from the design's [Security](../2026-12-06-yt-dlparr-design.md#security).
  - Development: `just setup`, `just check`.
  - Placeholder headings for Quickstart, Configuration and Legal, marked "Phase 4".
  - "Licence: to be decided".
  - No names other than `rtaz03` and `ghcr.io/rtaz03/yt-dlparr`.
- `check.yaml`:
  - Runs on `push` and `pull_request`, with `permissions: contents: read`.
  - One `ubuntu-latest` job, with concurrency that cancels superseded runs.
  - Steps:
    1. checkout with `persist-credentials: false`
    2. setup-go (`go-version-file: go.mod`)
    3. setup-node (`node-version-file: .nvmrc`, npm cache on both lockfiles)
    4. install just
    5. golangci-lint at the pinned version, `install-only`
    6. `CI=true just setup`
    7. `just check`
  - Every action pinned by commit SHA.

**Tests first**: none. CI is checked by running the same `just` commands locally; `actionlint` runs if it's installed, and is skipped with a note otherwise.

**Verify**: `just lint` (markdownlint covers the README); the workflow YAML parses; a human reads the README's first screen.

**Out of scope**: `image.yaml`, Renovate, `docs/` pages (Phases 3 and 4), branch protection, and anything on GitHub itself.

## Integration and review (orchestrator)

1. Run T1 through T5 in parallel, one implementer each. They share no files; T2's scripts depend on the interfaces above, not on the other tasks' files.
2. Integrate:
   - Run `just setup && just check` in the working tree.
   - Then run the clean-clone procedure in done-when 1 in the scratchpad.
   - Then run `scripts/check-private.sh` and the owner's local identity check.
   - Fix integration failures myself, or send each back to its task's implementer.
3. Review: `code-reviewer` and `security-reviewer` always; `docs-reviewer` (Markdown changed); `ui-reviewer` (`web/` changed). Each runs as a general-purpose agent briefed with the matching `.agents/agents/*.md`, because Claude Code loads new agent files only in a new session. Then one fix pass, then `just check` again.
4. Report to the owner and wait for approval before the first commit. Planned commits, one per task, each scope from the design's list:
   - `chore(agents): add agents, skills and AGENTS.md`
   - `chore(tooling): add justfile, scripts, hooks and lint config`
   - `chore(tooling): add go module skeleton with embedded ui`
   - `feat(web): scaffold vite, react, tailwind and shadcn`
   - `ci(ci): add check workflow`
   - `docs(docs): add readme`
   - `docs(plans): add design and phase 0 plan`

## Out of scope for Phase 0

Product code (`internal/`), the HTTP server, the Dockerfile and image workflow, Renovate, the `docs/` pages, the GitHub repository's creation or settings, and pushing.

## Carried to Phase 2

From the Phase 0 UI review; the design brief already requires each:

- Focus ring: `--ring` is `#737373` at 50% (1.9:1 on the page). Use a light ring at full opacity, 2 px, plus `:focus-within` on the URL pill.
- Boundaries: `--border` and `--input` are 1.3:1 and 1.5:1. Use `#8f8f8f` or an equivalent token (3:1).
- A `prefers-reduced-motion: reduce` base rule covering transitions and animations.
- Drop or neutralise the unused sidebar and chart tokens (`--sidebar-primary` is blue).
- `<meta name="color-scheme" content="dark">`, `theme-color` and a favicon.
