# AGENTS.md

yt-dlparr is a self-hosted web UI and Docker image around yt-dlp: paste a URL, pick a few options, get the file in the browser, in a save folder, or both. A Go server runs yt-dlp as a subprocess and embeds a Vite + React UI. The living design is [.agents/plans/2026-12-06-yt-dlparr-design.md](.agents/plans/2026-12-06-yt-dlparr-design.md); read it before changing anything, and treat its contracts as normative.

## Commands

```sh
just setup   # check tools, install npm deps, set the repo's hooks path
just dev     # Vite dev server (the Go server joins in Phase 1)
just build   # build the UI, then the Go binary into bin/
just lint    # gofmt, golangci-lint, Biome, tsc, markdownlint, shellcheck, check-private.sh
just test    # tooling tests, go test -race, then Vitest
just check   # lint, test and build; must pass before a phase ends
```

## Repository layout

See the design's [Repository layout](.agents/plans/2026-12-06-yt-dlparr-design.md#repository-layout). Agents live in `.agents/agents/`, skills in `.agents/skills/`, plans in `.agents/plans/`; `.claude/agents` and `.claude/skills` are symlinks to them.

## Conventions

- Test first: write the test, watch it fail, then write the code.
- Go uses the standard library only, unless a phase plan justifies a module.
- Tests never run real yt-dlp; they use the fake yt-dlp and recorded fixtures.
- The yt-dlp argv comes only from the typed allowlist in the design's [Argv](.agents/plans/2026-12-06-yt-dlparr-design.md#argv) section.
- The Go options type and the web form stay in sync, field for field.
- Cookies never appear in jobs, the job map, responses, events, logs, errors, served or published files, or browser job records (see the design's Cookies section).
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
3. The phase ends with the `end-of-phase` skill: reviewers, one fix pass, `just check`, privacy checks, a commit with the owner's go-ahead, and a retrospective.

Agents: `implementer`, `code-reviewer`, `security-reviewer`, `docs-reviewer`, `ui-reviewer`, `researcher`. Skills: `write-phase-plan`, `end-of-phase`, `add-option`, `add-convention`, `ui-check`.
