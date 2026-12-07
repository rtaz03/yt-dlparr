---
name: add-convention
description: Records a new yt-dlparr convention in AGENTS.md and wires an automated check for it into just lint. Use when a retrospective, review or the owner decides on a rule that every future change must follow.
---

# Add a convention

A convention is only real when it is written down and checked. Paths are relative to the repository root.

## Steps

1. **Confirm.** The owner approves the convention (usually from an `end-of-phase` retrospective). Check that it does not contradict the design; if it changes a decision, update the design's Decisions table in place.
2. **Record it** in the right section of `AGENTS.md`, in one or two lines. Keep `AGENTS.md` short; link to the design for detail.
3. **Choose the check**, cheapest first:
   - A rule in an existing linter: `.golangci.yaml`, `biome.json`, `web/biome.json`, `.markdownlint-cli2.jsonc`, `tools/commitlint.config.mjs`.
   - Otherwise a script in `scripts/` (`#!/usr/bin/env bash`, `set -euo pipefail`, `cd` to the repo root by script location, shellcheck clean).
   - If it cannot be automated, add it to the matching reviewer's checklist in `.agents/agents/` and say so in `AGENTS.md`.
4. **Test the check first**: add a `testdata/` fixture with a violation the check must catch, see the check fail, then make it pass. Skip this only when the convention is a linter rule switched on as shipped (no custom settings); the tool's own tests cover it.
5. **Wire it into `just lint`** through `scripts/lint.sh`, so the pre-commit hook and CI run it.
6. Run `just check`, then report in the `implementer` format.
