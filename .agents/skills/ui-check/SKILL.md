---
name: ui-check
description: Runs the yt-dlparr app against fake yt-dlp scenarios, takes Playwright screenshots of the key UI states at 390 px and 1280 px, and runs an axe accessibility check. Use after any change under web/, before ui-reviewer runs, and put the screenshots in the implementer report.
---

# UI check

Playwright and axe-core are dev dependencies installed in Phase 2, when there is UI to check. Before then, say "ui-check skipped: Playwright and axe are installed in Phase 2" in the report. Paths are relative to the repository root.

## Steps

1. **Run the app** with `just dev`, using the fake yt-dlp (never real yt-dlp) and temporary save folders in the scratchpad. Pick the scenario with `YTDLPARR_FAKE_SCENARIO` ([Testing](../../plans/2026-12-06-yt-dlparr-design.md#testing)): video, audio, slow (for progress), failure.
2. **Drive each key state** from the [Design brief](../../plans/2026-12-06-yt-dlparr-design.md#design-brief):
   - Empty form, and the form with no save folders (switches hidden).
   - Advanced options open on each tab; the cookies dialog; a control disabled with a reason (thumbnail with WAV).
   - A URL validation error.
   - Downloads panel: empty, queued, downloading with progress, done, failed with yt-dlp's error, expired.
3. **Screenshot** each state with Playwright at 390 px and 1280 px wide. Save them under `test-results/ui-check/` (ignored by git), named `<state>-<width>.png`.
4. **Keyboard pass**: tab through each state and confirm visible focus and that nothing is unreachable.
5. **axe check**: run axe-core with the WCAG 2.2 AA tags on every state. Any violation fails the check.
6. **Report**: add the screenshots (paths or images) and the axe result to the `implementer` report, so `ui-reviewer` can read them.
