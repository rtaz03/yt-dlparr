# Phase 8: Jellyfin-ready output

| Field | Value |
| --- | --- |
| Design | [2026-12-06-yt-dlparr-design.md](2026-12-06-yt-dlparr-design.md) |
| BASE | 7fd3f32395e19a81c66d774c48ea3f6145c8085d |
| Date | 2026-12-07 |

## Goal

Files saved by yt-dlparr appear correctly in a Jellyfin Home Videos library with no plugin: the right title, overview, premiere date, studio (channel) and poster, grouped by channel. The browser gets the same set of files through a "Download all" button. Phase 6 T12 already fixed the embedded date (`YYYY-MM-DD`) and the audio album.

## Done when

1. With `embedMetadata` on, every video job writes `<basename>.nfo` next to the main file, in staging and in the save folder, with the same collision suffix as the main file.
2. Default video and audio templates group files by channel; a user-set template still wins; existing files are never moved.
3. `files[]` entries carry a `role` (`main`, `nfo`); the main file is first.
4. Each terminal job card shows "Download all" when there is more than one file, plus a link per file; the main file still downloads automatically.
5. `info.json` is never written, served or published (a convention or argv test proves it).
6. `docs/how-to/jellyfin.md` explains the Home Videos setup; the README links it; CHANGELOG notes the template change and the new `.nfo` files.
7. `just check` passes twice and on a clean clone; `just smoke` passes; the owner tests in a real Jellyfin from the checklist in the report.

## Owner decisions

| # | Question | Decision |
| --- | --- | --- |
| D1 | Opt-in? | No: part of `embedMetadata` (owner). |
| D2 | Library type | Home Videos (owner). |
| D3 | Browser delivery | Main file automatic; "Download all" plus per-file links (owner). |
| D4 | Real Jellyfin check | Owner tests by hand; no scripted check (owner). |
| D5 | Sidecar image | None; cover stays embedded unless the owner's test shows Jellyfin ignores it (coordinator). |
| D6 | NFO root element | `<movie>` (Home Videos reads movie NFOs; `<episodedetails>` would need a Shows library) (coordinator, from research). |
| D7 | Audio NFO | None: Jellyfin music libraries read embedded tags (coordinator). |
| D8 | NFO date format | `premiered` as `YYYY-MM-DD`; Jellyfin's `ReleaseDateFormat` default is unverified, so the owner's manual test confirms it (coordinator). |

## Shared interfaces

- `FileRole` enum in `api/openapi.yaml`: `main`, `nfo`. T1 owns the API change; T2 and T3 consume it.
- NFO fields come from the existing `YTDLPARR_M` metadata print, extended by T1 with `id`, `extractor_key`, `upload_date` and `description` (JSON-escaped, `%(description)j`, capped at 20,000 characters after control and bidi stripping).

## Tasks

### T1: Metadata fields, NFO writer and file roles (Go)

**Files**: `internal/ytdlp` (meta print and parser, argv golden), a new `internal/nfo` package (pure: `Render(Meta) []byte`), `internal/jobs` (write NFO into the job's staging folder after the main file is known; publish moves sidecars with the main file's final suffixed basename, `O_EXCL`, skip an existing sidecar with a warning log), `api/openapi.yaml` plus `just generate`, `internal/httpapi` mapping, fixtures, design (Job, Files and storage, Publish algorithm, Argv, Options `embedMetadata`).

**API**: NFO is UTF-8 XML via `encoding/xml` (escaping guaranteed): `<movie><title/><plot/><premiered>YYYY-MM-DD</premiered><studio/><uniqueid type="youtube" default="true"/></movie>`; `uniqueid type` is the lowercased extractor key; empty fields are omitted. An NFO failure logs a warning with `job_id` and never fails the job. Video jobs only. `files[]` gains `role`; served and published identically to the main file; TTL and cleanup unchanged. `--write-info-json` stays forbidden (add a forbidigo or convention assertion if none exists).

**Tests first**: `nfo.Render` golden files including escaping (`<`, `&`, quotes, emoji, RTL text stripped upstream); parser with the new fields (description with newlines, quotes, oversize); publish with collisions (`Title (2).mkv` gets `Title (2).nfo`; an existing NFO is skipped, not overwritten); NFO write failure leaves the job done with a warning; audio jobs and `embedMetadata` off write no NFO; the API returns roles with `main` first.

### T2: Jellyfin-ready default templates

**Files**: `internal/config` defaults, `internal/ytdlp` argv, the web form's template placeholders, README settings table, design (Configuration, Options), `CHANGELOG.md`.

**API**: video default `%(channel,uploader|Unknown)s/%(title)s [%(id)s].%(ext)s`; audio default `%(uploader|Unknown)s/%(title)s [%(id)s].%(ext)s`. Containment comes from Phase 6 T14 (one `_` folder per template `/` in `--paths`, dot-only folder values rewritten to `_`, strays outside the job folder fail the job); add end-to-end tests with the new default for channels named `..`, `.`, `...` and `a/b`. Staging keeps the flat layout; only the published path gets the folder. Browser downloads use the basename only.

**Tests first**: argv goldens; the hostile channel names above through the fake and publish; publish creates the channel folder 0755 under the save folder root (`os.Root`); a user template overrides the default.

### T3: Web "Download all" and per-file links

**Files**: `web/src/components/downloads/*`, `web/src/lib/*` for the auto-download, MSW handlers and faker factories, ui-check states, design (Design brief Downloads panel).

**API**: the automatic browser download stays the `main` file only. When `files.length > 1`, the card shows a "Download all" button (starts each file from the same click, main first) and a disclosure listing each file with its role in words ("Video", "Metadata for Jellyfin") and size. Help text: "Keep the files together with the same names so Jellyfin can pair them."

**Tests first**: integration tests for the button and links (each `<a download>` points at the right URL); auto-download unchanged; a11y via axe; ui-check at 390 and 1280.

## Integration and review

T1 first (API), then T2 and T3 in parallel (disjoint files). Reviewers: code, security (XML, path containment with channel folders), docs, UI. Commits: `feat(jobs): write a jellyfin nfo beside each video`, `feat(config): group saved files by channel by default`, `feat(web): offer every file of a job for download`, `docs(docs): add a jellyfin setup guide`.

## Out of scope

A sidecar poster image, `tvshow.nfo`, Shows libraries, music NFOs, Plex-specific files, moving existing files.
