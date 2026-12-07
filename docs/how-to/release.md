# Release yt-dlparr

This guide takes yt-dlparr from merged changes to a published release: bringing in dependency updates, writing the changelog, tagging, approving the image, and publishing the draft GitHub release. It assumes you can push tags to `rtaz03/yt-dlparr`, are a required reviewer of its `release` environment, and have the tools from [CONTRIBUTING.md](../../CONTRIBUTING.md), plus Docker, `gh`, `curl` and `gpg`.

A release is an image: each one pins a yt-dlp, an FFmpeg, a Deno and a Debian base (Google's distroless `cc-debian13`, plus a few Debian packages from trixie). Versions follow [Semantic Versioning](https://semver.org/). A yt-dlp, Deno or FFmpeg update on its own is a patch release.

## 1. Merge the dependency updates

Renovate opens pull requests for Go modules, npm packages, GitHub Actions, base image digests, and the binaries the image downloads. Most need only a green `check` and a read of the changelog they link. Three need a hand step before they can pass.

yt-dlp, Deno and FFmpeg PRs open only after a release is 3 days old. Renovate takes their checksums from the new release itself, which proves the download is intact but not that the release is genuine, so read each one's release notes before merging.

### yt-dlp

Renovate bumps `YTDLP_VERSION` and its checksums in `docker/Dockerfile` and `scripts/record-fixtures.sh` in one PR. Check out its branch and re-record the fixtures with the new version:

```sh
gh pr checkout <number>
just record-fixtures
```

This needs the network and a local `ffmpeg` and `deno`. Read the diff of `internal/ytdlp/ytdlptest/testdata/fixtures/`: progress lines, the `YTDLPARR_M` and `YTDLPARR_F` lines and the error text should keep their shape. If yt-dlp changed its output, fix the parser in the same PR. Update the yt-dlp version named in the fixtures' README and the design's Argv section, run `just check`, push, and merge once CI passes.

### Deno

Renovate bumps `DENO_VERSION` and the binaries' checksums. Deno's `LICENSE.md` is in no release asset, so its checksum, `DENO_LICENSE_SHA256`, stays behind. If the licence changed between the two tags, the image build fails at the `deno-licence` stage. Then:

1. Read the change: `https://github.com/denoland/deno/compare/v<old>...v<new>` with the file filter set to `LICENSE.md`, or diff the two raw files.
2. If the new terms are acceptable for the image, pin the new file's checksum:

   ```sh
   curl -fsSL "https://raw.githubusercontent.com/denoland/deno/v<new>/LICENSE.md" | sha256sum
   ```

3. Set `DENO_LICENSE_SHA256` in `docker/Dockerfile` to it, and push to the PR.

If the licence is unchanged, the PR passes on its own.

### FFmpeg

Renovate bumps `FFMPEG_VERSION` alone, so the build fails on the old `FFMPEG_SHA256` until you pin the new one. On the PR's branch:

```sh
scripts/pin-ffmpeg.sh <version>
```

It downloads the tarball and its signature, checks the signature against FFmpeg's committed release key, and prints the checksum. Set `FFMPEG_SHA256` in `docker/Dockerfile` to it and push. The build then runs the FFmpeg checks; if a component list changed, `docker/ffmpeg/capabilities.txt` shows which. Treat FFmpeg and base-image security advisories as reasons to release soon.

### Debian base images

Renovate bumps the digests of `gcr.io/distroless/cc-debian13` (the runtime's base), its `:debug` variant (which `just smoke` runs as a helper, since the image has no shell) and `debian:trixie-slim` (where the build takes tini, LAME, Opus, libxml2 and liblzma from, and where the source bundle is fetched) together, in one PR. These bring Debian's security fixes into the image, so merge them once `check` is green. Renovate can't see when a distroless digest was published, so it holds that PR on the Dependency Dashboard until you tick it there; that keeps the 3-day wait from being skipped. The image's `SOURCES` and the release's source bundle follow the new versions on their own.

## 2. Update the changelog

In `CHANGELOG.md`, rename `## [Unreleased]` to the new version and today's date, and start an empty `Unreleased` section above it:

```markdown
## [Unreleased]

## [0.2.0] - 2026-12-20
```

Keep its `Added`, `Changed`, `Fixed` and `Security` sections, written for people running the image; mark anything that needs them to change their setup **Breaking**. Update the comparison links at the bottom:

```markdown
[Unreleased]: https://github.com/rtaz03/yt-dlparr/compare/v0.2.0...HEAD
[0.2.0]: https://github.com/rtaz03/yt-dlparr/compare/v0.1.0...v0.2.0
```

The first release has no earlier tag to compare with, so its link points at the tag itself, `[0.1.0]: https://github.com/rtaz03/yt-dlparr/releases/tag/v0.1.0`, and `[Unreleased]` compares from `v0.1.0`.

The release job copies this section into the release notes and fails if the version has no entry. Commit it as `docs(docs): release 0.2.0` and merge it to `main`.

## 3. Smoke-test the release commit

CI smoke-tests only the probes, because YouTube often refuses GitHub's runners as bots. Run the downloads on your own machine, on the commit you are about to tag, for both platforms:

```sh
git switch main && git pull
just image --platform linux/arm64 && just smoke --full
just image --platform linux/amd64 && just smoke --full
```

The second platform runs under emulation, so it is slower. Every check must print `ok`; if a site is down or refuses you, try again later rather than tagging around it.

## 4. Tag the release

From the same `main`, with a passing `check`:

```sh
git tag v0.2.0
git push origin v0.2.0
```

The `image` workflow then builds both platforms once, pushes them by digest, and smoke-tests that digest's probes: health, `/livez`, `/readyz`, the host check, the user and the licence files.

## 5. Approve the image

The `publish` job waits for the `release` environment. In the workflow run on GitHub, check that `smoke` passed, then choose **Review deployments**, select `release`, and approve. The job adds the `0.2.0`, `0.2` and `latest` tags to the smoke-tested digest and attests it.

## 6. Publish the draft release

The `release` job then creates a draft GitHub release for the tag, with the changelog section as its notes and these assets:

- `yt-dlparr-<version>-debian-sources.tar.gz`: the source of the image's GPL-family Debian packages, for both platforms. `scripts/debian-sources.sh` reads the package list from the image's `/var/lib/dpkg/status.d` and fetches the sources in the pinned `trixie-slim`; to try it locally, run `scripts/debian-sources.sh /tmp/sources.tar.gz yt-dlparr:local@linux/arm64`.
- `ffmpeg-<ffmpeg-version>.tar.xz` and its `.asc`: FFmpeg's source, checked against the Dockerfile's pin and the release key.
- `yt-dlparr-<version>-notices.tar.gz`: the image's licence notices, for both platforms.
- `yt-dlparr-<version>-linux-amd64.spdx.json` and `yt-dlparr-<version>-linux-arm64.spdx.json`: SPDX SBOMs from Syft, with yt-dlp, Deno and FFmpeg listed at their pinned versions. Each is also attested against the image digest.

Open the draft under **Releases**, check that the notes read well and all six assets are attached, then publish it. If you fix the changelog after tagging, re-run the `release` job: it refreshes a draft and never touches a published release.

## 7. Check the published image

```sh
docker pull ghcr.io/rtaz03/yt-dlparr:0.2.0
gh attestation verify oci://ghcr.io/rtaz03/yt-dlparr:0.2.0 --owner rtaz03
gh attestation verify oci://ghcr.io/rtaz03/yt-dlparr:0.2.0 --owner rtaz03 \
  --predicate-type https://spdx.dev/Document/v2.3
just smoke ghcr.io/rtaz03/yt-dlparr:0.2.0
```

The smoke run should pass, and the page header of a running container should show the new version and yt-dlp's. Finally, run the [README](../../README.md)'s quickstart on a clean host whenever it or `docker/compose.yaml` changed.
