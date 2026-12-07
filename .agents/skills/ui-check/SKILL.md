---
name: ui-check
description: Runs the yt-dlparr app against fake yt-dlp scenarios, takes Playwright screenshots of the key UI states at 390, 844 and 1280 px, and runs an axe accessibility check. Use after any change under web/, before ui-reviewer runs, and put the screenshots in the implementer report.
---

# UI check

The check is the Playwright project `ui-check` (`web/e2e/ui-check.spec.ts`), with `@axe-core/playwright`. Paths are relative to the repository root.

## Run it

```sh
cd web && npx playwright test --project ui-check
```

Playwright starts the built binary through `scripts/e2e-server.sh`: it builds the UI, the binary and the fake yt-dlp, and serves from fresh temporary folders, so real yt-dlp never runs. `just test-e2e` (and so `just check`) runs the project too, beside the journeys.

Each state is loaded at 390×844, 844×390 and 1280×900 (a state may pick its own sizes, such as 1024×768 with the docked panel). For each, the spec:

1. Saves a screenshot (full page, but only the viewport at 844×390) to `web/test-results/ui-check/<state>-<width>.png` (ignored by git).
2. Runs axe with the tags `wcag2a`, `wcag2aa`, `wcag21a`, `wcag21aa` and `wcag22aa`, and fails on any serious or critical violation, listing each rule and its targets.

## Add states

Every state in the [Design brief](../../plans/2026-12-06-yt-dlparr-design.md#design-brief) needs a `check(page, "<state>", steps)` call, where `steps` drives the page there. Pick a fake scenario with the URL `https://fixtures.invalid/<scenario>` ([Testing](../../plans/2026-12-06-yt-dlparr-design.md#testing)): `video`, `audio`, `slow` (progress), `failure`. Use `page.route` to stand in for server answers a scenario can't give (no save folders in `/api/info`, an expired job). The states:

- Empty form, and the phone layout with no save folders (switches hidden).
- Advanced options open on each tab; cookies loaded; the cookies dialog; a control disabled with a reason (thumbnail with WAV).
- A URL validation error.
- Downloads panel: empty, queued, downloading with progress, merging with an estimate, extracting audio (indeterminate), retrying, done, failed with yt-dlp's error, expired.
- Locales, at 390 and 1280: the pseudo-locales `en-XA` (accented, about 40% longer) and `ar-XB` (right to left), and the real `de` (usually the longest) and `ja`, on the form, the open panel, and Advanced options on SponsorBlock and Sign-in (`<locale>-<state>-<width>.png`). These steps find controls by role and position, not by English name, and fail on a control whose text overflows it; in `ar-XB` they also check that the Files chevron mirrors. Look at the screenshots for clipped or overlapping text and for anything that stays left-to-right.

## Then

1. **Look at the screenshots** against the approved mockup: layout, spacing, colours, copy.
2. **Keyboard pass**: tab through each state and confirm visible focus (the 2 px light ring) and that nothing is unreachable. The spec checks the ring on the Downloads button; extend it when a state adds controls.
3. **Contrast on the glow**: axe can't measure text over a gradient (it reports it as incomplete, not a violation). Measure new text and boundary colours against the glow's brightest point, `#650a0a`, as well as the page, `#0f0f0f`.
4. **Report**: add the screenshot paths (or images) and the axe result to the `implementer` report, so `ui-reviewer` can read them.
