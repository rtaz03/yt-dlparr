---
name: add-option
description: Adds one yt-dlp option to yt-dlparr end to end - the researcher verifies the flag at the pinned YTDLP_VERSION, then the Go type, argv mapping, validation, UI field, tests, and the design's Options table. Use when a new or changed download option is needed in the form and API.
---

# Add a yt-dlp option

One option, end to end. Paths are relative to the repository root. The design's [Options](../../plans/2026-12-06-yt-dlparr-design.md#options) table is normative, and no flag outside it may reach yt-dlp. Non-goals (a raw extra-arguments field, per-job templates, re-encoding) stay out.

## Steps

1. **Verify the flag.** Ask the `researcher` agent to confirm, at the pinned `YTDLP_VERSION`: the exact spelling, the `--flag=value` syntax, accepted values, interactions with other options (audio-only, containers), and that it cannot run commands, load config or plugins, or read arbitrary files ([Security](../../plans/2026-12-06-yt-dlparr-design.md#security)). Stop if it is unsafe or unconfirmed.
2. **Design first.** Add a row to the Options table: field, type and values, default, argv, rules. Keep the argv position in Options table order.
3. **Tests first**, and see them fail:
   - Validation table tests: defaults, every allowed value, every rejected value (400 with `fields.<field>`), values starting with `-`.
   - Argv table tests: the exact flags produced, `--flag=value` form, position before `--`.
   - Web tests: the field renders, maps to the request body, and is hidden or disabled-with-reason as the rules say.
4. **Go type** in `internal/ytdlp`: add the field with its JSON name and default.
5. **Argv mapping**: build the flag from the typed value only, never from raw input.
6. **Validation**: enum or pattern, cross-field rules, error messages in plain language.
7. **UI field** in `web/`: mirror the Go type field for field; plain label, no yt-dlp flag in visible text, and an info tooltip in plain words where the label alone is unclear; place it in the form or the right Advanced options tab per the [Design brief](../../plans/2026-12-06-yt-dlparr-design.md#design-brief).
8. **Check**: `just check`, then the `ui-check` skill for the new field's states.
9. Report in the `implementer` format, including the design edit.
