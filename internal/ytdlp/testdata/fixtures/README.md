# yt-dlp fixtures

The fake yt-dlp (`internal/ytdlp/testdata/fakeytdlp`) replays these files in tests. It picks one by the last path segment of the URL after `--` (`https://fixtures.invalid/<scenario>`).

## Format

One JSON object per line: `{"ms": <offset since start>, "fd": 1|2, "line": "<text>"}`, then a final `{"exit": <code>}`. `{{STAGING}}` stands for the staging folder (`--paths`); the fake substitutes its own.

## Recorded

`just record-fixtures` (`scripts/record-fixtures.sh`) records these with yt-dlp **2026.12.06** (the pinned official binary, SHA-256 checked), running the default audio job's argv (`-x --audio-format=mp3 --embed-thumbnail --embed-metadata --embed-chapters`) under the server's minimal environment. Recording needs the network, a local `ffmpeg` and `deno`, and never runs in CI. The recorder refuses output that contains a home-directory path, the temporary folder, or any uploader or channel name from the video's metadata.

| Scenario | Source URL | Licence | Outcome |
| --- | --- | --- | --- |
| `audio` | `https://www.youtube.com/watch?v=almHxrDJeuE` (15 s test video) | Creative Commons Attribution (CC BY), per yt-dlp's `license` field | One MP3, exit 101 |
| `failure` | `https://www.youtube.com/watch?v=yTdLpArR000` (well-formed, no such video) | n/a | `ERROR:` line on stderr, exit 1 |

Only yt-dlp's stdout and stderr are kept; the downloaded media is not.

## Synthetic

`synthetic-*.jsonl` files are written by hand for scenarios that can't be recorded (see the design's [Testing](../../../../.agents/plans/2026-12-06-yt-dlparr-design.md#testing) section).
