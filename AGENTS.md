# AGENTS.md

yt-dlparr is a self-hosted web UI and Docker image around yt-dlp: paste a URL, pick a few options, get the file in the browser, in a save folder, or both. A Go server runs yt-dlp as a subprocess and embeds a Vite + React UI. The living design is [.agents/plans/2026-12-06-yt-dlparr-design.md](.agents/plans/2026-12-06-yt-dlparr-design.md); read it before changing anything, and treat its contracts as normative.

[CONTRIBUTING.md](CONTRIBUTING.md) is the human guide: prerequisites, setup, the dev loop, test layers, commit format, adding an option and fixtures. [docs/how-to/release.md](docs/how-to/release.md) covers releases and the yt-dlp, Deno and FFmpeg bumps. This file adds what agents need on top.

## Commands

CONTRIBUTING lists every `just` recipe. The ones agents run most: `just check` (lint, build and all three test layers; must pass before a phase ends), `just lint`, `just test-unit`, `just test-integ`, `just test-e2e`, `just generate` (after any `api/openapi.yaml` change), `just image --platform linux/arm64` with `just smoke` for image changes, and `just mutate` (gremlins mutation testing; slow and manual, not part of `check`).

E2E runs take a free port and their own temporary folders, but every `build` writes the same `bin/` and `web/dist`, so don't run two `check` (or `test-e2e`) runs in one working tree at once; use a separate worktree. `just setup` sets the repo-relative `core.hooksPath=.githooks`, so each worktree runs its own hooks; the tooling skips nested checkouts such as `.claude/worktrees/`.

## Repository layout

See the design's [Repository layout](.agents/plans/2026-12-06-yt-dlparr-design.md#repository-layout). Agents live in `.agents/agents/`, skills in `.agents/skills/`, plans in `.agents/plans/` (finished phase plans move to `.agents/plans/archive/`); `.claude/agents` and `.claude/skills` are symlinks to them.

## Conventions

- Test first: write the test, watch it fail, then write the code.
- Dependency injection with consumer-declared interfaces: a package that calls another declares, in its own package, the small interface it relies on (only the methods it calls). Producers return concrete types and never declare interfaces for their callers. `internal/app`, which only `cmd/` may import, wires the concrete types; `cmd/yt-dlparr/main.go` stays a thin main. Pure functions are called directly; OS boundaries may be injected as function fields.
- Go production code uses the standard library plus the generated API's runtime modules, unless a phase plan justifies another module. The HTTP contract lives in `api/openapi.yaml`; never hand-edit generated code, run `just generate`. Go code generation runs only through `//go:generate` directives beside the generated files (`go generate ./...`; generated files carry the `// Code generated ... DO NOT EDIT.` header). Go tools live in the separate `tools/go.mod` module (run with `go -C tools tool <tool>`); the root `go.mod` lists only what the code imports. Tests use testify and goleak (leak checks in `TestMain` of concurrent packages): `require` for preconditions and anything after which the test can't continue, `assert` otherwise. Pass a message only when the assertion would be unclear without one. Helpers several packages' tests share live in `internal/testutil`, which production code never imports.
- Tests live in the repo; never leave a test only in a scratch folder. Layers follow the testing trophy (design's Testing section; summarised in CONTRIBUTING).
- Conventions are enforced by tests in `internal/conventions` and by linters, never by prose alone. Each check we write or configure (convention tests, depguard and forbidigo rules, custom scripts) also runs against a `testdata/` fixture it must catch. A linter rule we only switch on as shipped (a Biome or golangci-lint rule with its default behaviour) needs no fixture; the tool's own tests cover it.
- No comments in any language we write (Go, TypeScript and CSS, shell, justfile, Dockerfile, YAML, JSON, config files) except tool directives (`//go:`, `//nolint:<linter> // <reason>`, `// biome-ignore <rule>: <reason>`, `# shellcheck`, `# syntax=`, `# renovate:`), shebangs and generated headers. Names, tests, the design and `docs/explanation/implementation-notes.md` carry the explanation; a rare exception, such as a file users copy and edit, goes in `internal/conventions/testdata/comments_allowlist.yaml` with a reason. Boundary linters (`depguard`, `gomoddirectives`, `gomodguard_v2`, `nolintlint`, `forbidigo`) are never silenced.
- Time, randomness and IDs are injected (`Deps.Now`, `Deps.NewID`); forbidigo keeps `time.Now`, `crypto/rand` and `context.Background()` to the places the design's Tooling section lists.
- In `api/openapi.yaml` a `description` appears only where it tells a client something the names and schema can't, in one short sentence; never restate a name, type, enum or default the schema already gives.
- User-facing messages are typed values, not Go error strings: at most 25 words, one or two sentences, ending with a period.
- Tests never run real yt-dlp; they use the fake yt-dlp and recorded fixtures.
- The yt-dlp argv comes only from the typed allowlist in the design's [Argv](.agents/plans/2026-12-06-yt-dlparr-design.md#argv) section.
- The Go options type and the web form stay in sync, field for field.
- The web code never writes HTML or code from strings: a conventions test lists the sinks it refuses.
- `README.md` is for people running the image and never mentions `AGENTS.md`; it links CONTRIBUTING and the docs (convention test). This file may link the README, CONTRIBUTING or docs.
- Cookies never appear in jobs, the job map, responses, events, logs, errors, served or published files, or browser job records (see the design's Cookies section).
- Builds and checks must not depend on per-user git or npm config (global gitignore, `save-exact` and the like). Where a global setting would change the result, override it in the repo and say why in `docs/explanation/implementation-notes.md`.
- The design is updated in place when a decision changes; git is the history. Phase plans are disposable.

## Commits

- Format and scopes are in CONTRIBUTING: one line, `type(scope): description`, no body and no `Co-Authored-By` trailer (commitlint enforces it).
- Never commit, push, create the GitHub repository or publish images without the owner's explicit go-ahead.

## Personal information

- Don't commit personal information: real names, other accounts, or absolute paths from your machine. Use repo-relative paths.
- Commit with your GitHub no-reply address.
- `scripts/check-private.sh` (part of `just lint` and the commit-msg hook) catches home-directory paths in files and commit messages.
- A gitignored `CLAUDE.local.md` may add a developer's own checks; follow it when present.

## Process

1. Each phase starts with a plan from the `write-phase-plan` skill, which the owner approves.
2. Implementers (`implementer` agent) take one task each, test first, and report in its fixed format. The coordinator sends back a report missing any of its sections instead of accepting it.
3. The phase ends with the `end-of-phase` skill: reviewers, one fix pass, `just check` (twice, and on a clean clone), privacy checks, a commit with the owner's go-ahead, and a retrospective.
4. When implementers run in parallel, only the coordinator edits the design; implementers report the design text they need. The coordinator checks every behaviour claim against the code before writing it into the design.

Agents: `implementer`, `code-reviewer`, `security-reviewer`, `docs-reviewer`, `ui-reviewer`, `researcher`. Skills: `write-phase-plan`, `end-of-phase`, `add-option`, `add-convention`, `ui-check`.
