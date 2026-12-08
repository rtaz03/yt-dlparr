# yt-dlp fixtures

The fake yt-dlp (`internal/ytdlp/ytdlptest/testdata/fakeytdlp`) replays these files in tests. It picks one by the last path segment of the URL after `--` (`https://fixtures.invalid/<scenario>`).

## Format

One JSON object per line: `{"ms": <offset since start>, "fd": 1|2, "line": "<text>"}`, then a final `{"exit": <code>}`. `{{STAGING}}` stands for the staging folder (`--paths`); the fake substitutes its own.

## Recorded

`just record-fixtures` (`scripts/record-fixtures.sh`) records these with yt-dlp **2026.12.06** (the pinned official binary, SHA-256 checked), running the default job's argv for the scenario's kind under the server's minimal environment: audio is `-x --audio-format=mp3 --embed-thumbnail --embed-metadata --embed-chapters`, video is `--format-sort=vcodec:h264,ext:mp4:m4a --merge-output-format=mp4 --remux-video=mp4 --embed-thumbnail --embed-metadata --embed-chapters`. Both also pass the `--parse-metadata` rules that come with `--embed-metadata`, and every run passes `--no-quiet`, so the recordings hold yt-dlp's own messages (`[youtube]`, `[info]`, `[download] Destination:`, `[Merger]` and so on) beside the tagged lines. Recording needs the network, a local `ffmpeg` and `deno`, and never runs in CI. The recorder replaces the uploader in the `YTDLPARR_M` metadata line with `Test Uploader` and its description with `Test description.`, and replaces the album that `--parse-metadata` reports parsing from the channel with `Test Uploader`, then refuses output that contains a home-directory path, the temporary folder, or any uploader or channel name from the video's metadata.

| Scenario | Source URL | Licence | Outcome |
| --- | --- | --- | --- |
| `audio` | `https://www.youtube.com/watch?v=almHxrDJeuE` (15 s test video) | Creative Commons Attribution (CC BY), per yt-dlp's `license` field | One MP3, exit 101 |
| `video` | the same video | the same | Formats 299 (1080p H.264) and 140 (m4a) merged into one MP4, exit 101 |
| `failure` | `https://www.youtube.com/watch?v=yTdLpArR000` (well-formed, no such video) | n/a | `ERROR:` line on stderr, exit 1 |

Only yt-dlp's stdout and stderr are kept; the downloaded media is not.

## Synthetic

`synthetic-*.jsonl` files are written by hand for scenarios that can't be recorded (see the design's [Testing](../../../../../.agents/plans/2026-12-06-yt-dlparr-design.md#testing) section):

| Scenario | Outcome |
| --- | --- |
| `destination-failure` | An untagged error naming a staging path, exit 1 |
| `second-file` | Two `YTDLPARR_F` lines |
| `progress-stderr` | Progress on stderr, one file, exit 0 |
| `untagged-failure` | Untagged lines only, exit 2 |
| `no-file` | A metadata line and no file, exit 101 (as a `--max-filesize` skip, which comes after `before_dl`) |
| `live-skipped` | yt-dlp's `[download] <title> does not pass filter (!is_live), skipping ..` line and no file, exit 0 (as `--match-filter=!is_live` skipping a live stream) |
| `retry` | yt-dlp's messages, two `Retrying (n/m)` lines (one for a fragment) each followed by `Sleeping N seconds ...`, then one MP3, exit 101 |
| `chatter-failure` | yt-dlp's messages around two untagged lines, exit 1 with no `ERROR:` line (the messages stay out of the error text) |
| `sponsorblock` | A `SponsorBlock` post-processor before the first progress line, then one download and `ModifyChapters`, one MP3, exit 101 (for the phase staying `downloading` until the download starts) |
| `slow` | A metadata line, 30 progress lines over about 6 seconds of replay, then one MP3, exit 101 (for cancel and timeout tests) |

## Built into the fake

These scenarios are code in `fakeytdlp/main.go`, not fixtures:

| Scenario | Behaviour |
| --- | --- |
| `hang` | Ignores SIGTERM and spawns a child that records SIGTERM in the staging folder |
| `orphan` | Exits 0 while a child holds stdout |
| `slow-pp` | One finished progress line, then a post-processor that prints nothing for 2 seconds between `started` and `finished`, then one MP3, exit 101 (for the stall timeout's pause) |
| `slow-merge` | Writes a 400 KiB video and a 100 KiB audio input, prints both downloads as finished and the merge as started, grows `Slow Merge [slowmerge].temp.mp4` by 50 KiB every 150 ms to 500 KiB, then finishes the merge and prints one MP4, exit 101 (for the merge's size estimate) |
| `cookies-check` | Fails (exit 1) unless `--cookies` names an existing file; otherwise appends a line to it, as yt-dlp writes the jar back, and replays `video` (or `audio` with `-x`). It never prints the file's contents |
| `cookies-warning` | Prints yt-dlp's `WARNING: skipping cookie file entry` line, with the entry itself, for each cookie in `--cookies`, then one untagged line and exit 1 with no `ERROR:` line |
| `echo-url` | Prints the URL back the way yt-dlp's generic extractor can: whole, cut at its last `.`, one query pair per line and the fragment alone, then an `ERROR:` line quoting it, exit 1 (for log redaction) |
| `escape` | Writes `Escaped [escape].mp3` (or `.mp4` without `-x`) one folder above `--paths`, as a template folder named `..` would, prints it as the file and exits 101 |
| `huge-meta` | Prints one `YTDLPARR_M` line over 1 MiB whose description starts with a sentinel, nothing else, and exits 1 (for dropping a tagged line that doesn't parse) |

## What the fake simplifies

The fake is close enough for the runner, the jobs and the publish tests, not a second yt-dlp:

- It creates the `--paths` folder only when it writes a file there, as yt-dlp does, so a run that fails first leaves no folder.
- A recorded file name of the form `<title> [<id>].<ext>` is rendered again through `--output`. Only `%(a,b|default)s` and `%(a,b|default).<n>B` fields are understood (`B` cuts the value to `n` bytes at a character boundary, before sanitising, as yt-dlp does); other conversions, `&` replacements and format specs are left as written.
- A field's value comes from the recording (`title`, `id`, `ext`), else from the URL's query string (`?channel=a%2Fb&uploader=Up`); an empty value falls to the next alternative, then the default, then `NA`.
- Only `/` (to `⧸`) and `:` (to `：`) are sanitised; yt-dlp replaces more characters.
- Only `--parse-metadata=_%(<field>)s:^(?P<<field>>_)...` rules are applied, by matching `_<value>` against the rule's pattern; other `--parse-metadata` and every `--replace-in-metadata` are ignored.
- Every other flag is ignored, so a test can't rely on the fake to reject a flag yt-dlp would refuse; the argv golden and boundary tests cover that.
