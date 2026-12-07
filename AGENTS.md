# AGENTS.md

yt-dlparr is a self-hosted web UI and Docker image around yt-dlp: paste a URL, pick a few options, get the file in the browser, in a save folder, or both. A Go server runs yt-dlp as a subprocess and embeds a Vite + React UI. The living design is [.agents/plans/2026-12-06-yt-dlparr-design.md](.agents/plans/2026-12-06-yt-dlparr-design.md); read it before changing anything, and treat its contracts as normative.

## Commands

```sh
just setup       # check tools, install npm deps and Playwright's Chromium, set the repo's hooks path
just dev         # Go server on the fake yt-dlp plus Vite; paste https://fixtures.invalid/audio
just build       # build the UI, then the Go binary into bin/
just fmt         # Biome (JSON, YAML, web) and gofumpt/goimports, in place
just lint        # gofmt, golangci-lint, go mod tidy, govulncheck, actionlint, gitleaks, drift check, Biome, tsc, markdownlint, shellcheck, check-private.sh
just test-unit   # tooling tests, Go unit tests (-race), Vitest unit project
just test-integ  # Go tests in integration/ folders (-race), Vitest integ project
just test-e2e    # Go e2e/ (startup, SIGTERM, restart) and Playwright journeys against the built binary
just test        # test-unit, then test-integ
just check       # lint, build, then all three layers; must pass before a phase ends
just generate    # regenerate the Go server and web client from api/openapi.yaml
just image       # build linux/amd64 and linux/arm64 as yt-dlparr:local (--platform to narrow)
just run-image   # run the local image read-only on 127.0.0.1:8080, folders in .cache/run-image/
just smoke       # smoke-test an image: health and probes; --full also downloads (network)
just record-fixtures  # re-record the yt-dlp fixtures with the pinned yt-dlp (network, ffmpeg, deno)
```

E2E runs take a free port and their own temporary folders, but every `build` writes the same `bin/` and `web/dist`, so don't run two `check` (or `test-e2e`) runs in one working tree at once; use a separate worktree. `just setup` sets the repo-relative `core.hooksPath=.githooks`, so each worktree runs its own hooks; the tooling skips nested checkouts such as `.claude/worktrees/`.

## Repository layout

See the design's [Repository layout](.agents/plans/2026-12-06-yt-dlparr-design.md#repository-layout). Agents live in `.agents/agents/`, skills in `.agents/skills/`, plans in `.agents/plans/` (finished phase plans move to `.agents/plans/archive/`); `.claude/agents` and `.claude/skills` are symlinks to them.

## Conventions

- Test first: write the test, watch it fail, then write the code.
- Dependency injection with consumer-declared interfaces: a package that calls another declares, in its own package, the small interface it relies on (only the methods it calls). Producers return concrete types and never declare interfaces for their callers. `internal/app`, which only `cmd/` may import, wires the concrete types; `cmd/yt-dlparr/main.go` stays a thin main. Pure functions are called directly; OS boundaries may be injected as function fields.
- Go production code uses the standard library plus the generated API's runtime modules, unless a phase plan justifies another module. The HTTP contract lives in `api/openapi.yaml`; never hand-edit generated code, run `just generate`. Go code generation runs only through `//go:generate` directives beside the generated files (`go generate ./...`; generated files carry the `// Code generated ... DO NOT EDIT.` header). Go tools live in the separate `tools/go.mod` module (run with `go -C tools tool <tool>`); the root `go.mod` lists only what the code imports. Tests use testify: `require` for preconditions and anything after which the test can't continue, `assert` otherwise. Pass a message only when the assertion would be unclear without one. Helpers several packages' tests share live in `internal/testutil`, which production code never imports.
- Tests live in the repo; never leave a test only in a scratch folder. Layers follow the testing trophy (design's Testing section): unit beside the code, integration in `integration/` folders (web `*.integ.test.tsx`), e2e in `e2e/` and `web/e2e/` against the built binary.
- Conventions are enforced by tests in `internal/conventions` and by linters, never by prose alone. Each check we write or configure (convention tests, depguard and forbidigo rules, custom scripts) also runs against a `testdata/` fixture it must catch. A linter rule we only switch on as shipped (a Biome or golangci-lint rule with its default behaviour) needs no fixture; the tool's own tests cover it.
- No comments in Go code except compiler directives and `//nolint:<linter> // <reason>`. Names, tests and the design carry the explanation; a rare exception goes in the conventions allowlist with a reason. Boundary linters (`depguard`, `gomoddirectives`, `gomodguard_v2`, `nolintlint`, `forbidigo`) are never silenced.
- Time, randomness and IDs are injected (`Deps.Now`, `Deps.NewID`); only `cmd/yt-dlparr`, `internal/app` and adapters call `time.Now` or `crypto/rand`. `context.Background()` appears only in `main` and tests.
- `api/openapi.yaml` has no comments. A `description` appears only where it tells a client something the names and schema can't, in one short sentence; never restate a name, type, enum or default the schema already gives.
- User-facing messages are typed values, not Go error strings: at most 25 words, one or two sentences, ending with a period.
- Tests never run real yt-dlp; they use the fake yt-dlp and recorded fixtures.
- The yt-dlp argv comes only from the typed allowlist in the design's [Argv](.agents/plans/2026-12-06-yt-dlparr-design.md#argv) section.
- The Go options type and the web form stay in sync, field for field.
- Cookies never appear in jobs, the job map, responses, events, logs, errors, served or published files, or browser job records (see the design's Cookies section).
- Builds and checks must not depend on per-user git or npm config (global gitignore, `save-exact` and the like). Where a global setting would change the result, override it in the repo and say why in a comment.
- The design is updated in place when a decision changes; git is the history. Phase plans are disposable.

## Commits

- One-line conventional commits: `type(scope): description`. The scope is required and comes from the design's list in [Tooling](.agents/plans/2026-12-06-yt-dlparr-design.md#tooling): `api`, `jobs`, `ytdlp`, `files`, `config`, `web`, `docker`, `ci`, `docs`, `plans`, `agents`, `tooling`, `deps`.
- No body and no `Co-Authored-By` trailer. commitlint enforces both.
- Never commit, push, create the GitHub repository or publish images without the owner's explicit go-ahead.

## Personal information

- Don't commit personal information: real names, other accounts, or absolute paths from your machine. Use repo-relative paths.
- Commit with your GitHub no-reply address.
- `scripts/check-private.sh` (part of `just lint` and the commit-msg hook) catches home-directory paths in files and commit messages.
- A gitignored `CLAUDE.local.md` may add a developer's own checks; follow it when present.

## Process

1. Each phase starts with a plan from the `write-phase-plan` skill, which the owner approves.
2. Implementers (`implementer` agent) take one task each, test first, and report in its fixed format.
3. The phase ends with the `end-of-phase` skill: reviewers, one fix pass, `just check` (twice, and on a clean clone), privacy checks, a commit with the owner's go-ahead, and a retrospective.
4. When implementers run in parallel, only the coordinator edits the design; implementers report the design text they need.

Agents: `implementer`, `code-reviewer`, `security-reviewer`, `docs-reviewer`, `ui-reviewer`, `researcher`. Skills: `write-phase-plan`, `end-of-phase`, `add-option`, `add-convention`, `ui-check`.
