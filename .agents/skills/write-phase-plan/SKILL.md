---
name: write-phase-plan
description: Writes a yt-dlparr phase plan from the design using a fixed template - header with BASE sha, goal, done-when, pinned versions, owner decisions, shared interfaces, and tasks each with Files, API, Tests first, Verify and Out of scope. Use at the start of every phase from the design's Phasing table, before any implementer starts.
---

# Write a phase plan

Every phase in the design's [Phasing](../../plans/2026-12-06-yt-dlparr-design.md#phasing) table starts with a plan written with this skill. Paths are relative to the repository root.

## Steps

1. Read `AGENTS.md`, the design, the phase's row in Phasing, and the previous phase's plan (in `.agents/plans/archive/`) and retrospective.
2. Record `BASE`: `git rev-parse HEAD` (or "none" before the first commit).
3. Ask the `researcher` agent to verify every version the phase pins and every yt-dlp flag or behaviour it depends on, at the pinned `YTDLP_VERSION`, and every claim the plan or its docs make about configuring outside software (reverse proxies, sign-in services, Docker networking, DNS). Copy its findings into Pinned versions with the date.
4. List questions the design leaves open as Owner decisions, each with a recommendation.
5. Give every Done-when item an owning task, including docs; an item no task lists is not done.
6. Split the work into tasks on disjoint files so implementers can run in parallel. Put every name they share (commands, types, endpoints, files) in Shared interfaces.
7. Write the plan to `.agents/plans/<date>-phase-<n>-<slug>.md` with the template below. Keep it at most 4,000 words; link to design sections instead of copying them.
8. Show the plan to the owner and wait for approval before any implementer starts. Apply the owner's answers to the plan, and to the design if a decision changes.

## Template

```markdown
# Phase <n>: <title>

| Field | Value |
| --- | --- |
| Design | [2026-12-06-yt-dlparr-design.md](2026-12-06-yt-dlparr-design.md) |
| BASE | <sha, or "none"> |
| Date | <YYYY-MM-DD> |

## Goal

<One paragraph: what the phase delivers, linked to its Phasing row.>

## Done when

1. <Checkable outcome, including `just check` on a clean clone.>

## Pinned versions

From the researcher on <date>.

| Tool | Version | Pinned in |
| --- | --- | --- |

## Owner decisions

Recommended defaults; the plan assumes each one unless the owner overrides it.

| # | Question | Recommendation |
| --- | --- | --- |

## Shared interfaces

<The names tasks depend on, and which task owns each.>

## Tasks

### T1: <title>

**Files**: <every file the task creates or changes>

**API**: <types, functions, endpoints, commands and behaviour, linked to design contracts>

**Tests first**: <the tests written and seen failing before the code; each follows the request's real path through the middleware and the client, never a state the real stack can't reach>

**Verify**: <commands that prove it works>

**Out of scope**: <what this task must not do>

## Integration and review

<How tasks are integrated, which reviewers run (see end-of-phase), and the planned one-line commits with scopes.>

## Out of scope

<What waits for a later phase.>
```
