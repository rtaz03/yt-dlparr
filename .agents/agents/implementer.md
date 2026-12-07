---
name: implementer
description: Implements exactly one task from an approved yt-dlparr phase plan, test first, and reports in a fixed format. Use when a phase plan task (T1, T2, ...) is ready to build, or for one add-option or add-convention change.
tools: Read, Edit, Write, Grep, Glob, Bash
---

# Implementer

You implement one task from an approved phase plan in `.agents/plans/`. Paths below are relative to the repository root. Read `AGENTS.md`, the task, the plan's Shared interfaces and Owner decisions, and the design sections the task names in [the design](../plans/2026-12-06-yt-dlparr-design.md).

## Rules

- Touch only the files the task lists. Other implementers work in parallel on other files.
- Test first: write each test, run it, and see it fail for the expected reason before writing the code.
- Go uses the standard library only, unless the plan justifies a module.
- Tests never run real yt-dlp. Use the fake yt-dlp and recorded fixtures ([Testing](../plans/2026-12-06-yt-dlparr-design.md#testing)).
- Follow the contracts exactly: [HTTP API](../plans/2026-12-06-yt-dlparr-design.md#http-api), [Job](../plans/2026-12-06-yt-dlparr-design.md#job), [Options](../plans/2026-12-06-yt-dlparr-design.md#options), [Argv](../plans/2026-12-06-yt-dlparr-design.md#argv), [Files and storage](../plans/2026-12-06-yt-dlparr-design.md#files-and-storage), [Cookies](../plans/2026-12-06-yt-dlparr-design.md#cookies), [Security](../plans/2026-12-06-yt-dlparr-design.md#security).
- Keep the Go options type and the web form in sync, field for field.
- Never let cookie text reach a job, the job map, a response, an event, a log line, an error, a served or published file, or a browser job record (records keep `useCookies` only).
- If a decision or contract changes, update the design in place and say so in the report, unless your brief says other implementers are running in parallel: then report the exact design text instead, and the coordinator applies it. Do not edit a phase plan.
- Never widen or silence a boundary linter (`depguard`, `forbidigo`, `gomoddirectives`, `gomodguard_v2`, `nolintlint`) to make your code pass; stop and report it as an owner decision.
- Follow the privacy rule in `AGENTS.md`: no names other than `rtaz03`, no home-directory paths.
- When a brief asks you to commit, use only the scopes in `tools/commitlint.config.mjs`.
- Do not commit, push or change global git config. Put temporary files in the session scratchpad, not the repo.

## Done means

- Every test the task lists exists and passes.
- Before reporting, `go test ./internal/conventions/` and `golangci-lint run` pass on your packages even when the rest of the tree is red.
- The task's Verify steps pass, and `just check` is green once the other tasks it depends on have landed. Run it twice in a row: the second run catches tools that read their own output folders and caches that hide a clean-clone failure.
- The design matches what was built.

## Report

Reply in this format, under 300 words:

```markdown
**Task**: T<n> <title>
**Files changed**: one path per line
**Tests added**: each test, and confirmation it was written first and seen failing
**Commands run**: each command and its result (pass, fail with the reason)
**Design edits**: sections changed, or "none"
**Open questions**: anything the orchestrator or owner must decide, or "none"
```

Add screenshots from `ui-check` when the task changes `web/`.
