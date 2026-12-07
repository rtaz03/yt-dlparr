---
name: end-of-phase
description: Closes a yt-dlparr phase - runs reviewers in tiers (code and security always, docs when Markdown changed, UI when web/ changed), one fix pass, just check, privacy checks, a commit only with the owner's go-ahead, then a retrospective proposing AGENTS.md edits. Use when every task in a phase plan is implemented and integrated.
---

# End of phase

Run this when every task in the current phase plan is implemented and `just check` passes in the working tree. Paths are relative to the repository root.

## Steps

1. **Scope the diff.** Take `BASE` from the plan header and list changed files with `git diff --name-only <BASE>` plus untracked files (`git status --porcelain`); with no commits yet, the whole tree is the diff.
2. **Review in tiers**, in parallel, each reviewer briefed with its `.agents/agents/*.md` file, the plan and the diff:
   - `code-reviewer` and `security-reviewer`: always.
   - `docs-reviewer`: when any Markdown file changed.
   - `ui-reviewer`: when anything under `web/` changed, with the `ui-check` screenshots.
3. **One fix pass.** Fix every blocking and should-fix finding, or send it back to the task's implementer. Record nits you decline, with the reason. Do not start a second review round unless a fix changed a contract; then re-run only the affected reviewer.
4. **Check.** Run `just check`. It must pass, and `git status --porcelain` must be the same before and after it.
5. **Privacy checks**, all must pass:
   - `scripts/check-private.sh`.
   - `git config user.email` prints a GitHub no-reply address.
   - Any identity check the owner's gitignored `CLAUDE.local.md` defines.
6. **Report to the owner**: what changed, review findings and how each was resolved, check results, and the planned one-line commits (`type(scope): description`, scope from the design's list, no body, no `Co-Authored-By`).
7. **Commit only with the owner's go-ahead.** Never push, create the GitHub repository or publish images unless the owner says so separately.
8. **Retrospective.** Write a short list for the owner: what slowed the phase, what reviewers caught that a convention or check could have prevented, and proposed `AGENTS.md` edits (or `add-convention` runs). Apply only the edits the owner approves.
9. **Archive the plan.** Once the phase is committed and its retrospective applied, `git mv` the plan to `.agents/plans/archive/`, change its design links to `../2026-12-06-yt-dlparr-design.md`, and commit it as `docs(plans): archive phase <n> plan`.
