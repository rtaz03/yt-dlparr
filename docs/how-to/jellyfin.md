# Show yt-dlparr videos in Jellyfin

This guide sets up a Jellyfin library for the videos yt-dlparr saves, so each one shows its title, description, upload date, channel and thumbnail with no plugin. It assumes yt-dlparr already saves to a folder Jellyfin can read; [Deploy yt-dlparr on a NAS or home server](deploy.md) covers that.

> **Not yet verified in a real Jellyfin.** Two details are still waiting on a hands-on test: whether Jellyfin reads the upload date from the `.nfo` in the format yt-dlparr writes (`YYYY-MM-DD`), and whether the embedded thumbnail shows as the poster. Until that test is done, treat both as unconfirmed. [Troubleshooting](#troubleshooting) says what to try if either is wrong.

## 1. Know what yt-dlparr saves

With Embed metadata on (it is by default), each video is saved with an `.nfo` file beside it, sharing its name:

```text
/media/video/Some Channel/Title [id].mp4
/media/video/Some Channel/Title [id].nfo
```

- The `.nfo` holds the title, description, upload date, channel (as the studio) and the site's video ID.
- Only videos get one. Audio files carry their tags inside the file, which Jellyfin's music libraries read.
- The folder is the video's channel, or `Unknown` when the site gives none. Set both templates to keep the flat layout; see [Folders and file names](deploy.md#folders-and-file-names).
- An existing `.nfo` is never replaced. A second download that gets the name `Title [id] (2).mp4` gets `Title [id] (2).nfo`.
- Turn Embed metadata off and no `.nfo` is written.

## 2. Add the library

1. In Jellyfin, open the dashboard and add a library. For videos, choose the type called Home Videos and Photos in the Jellyfin interface.
2. Point the library at the video save folder, such as `/media/video`, not at its parent. The parent holds `.yt-dlparr-staging`, where half-downloaded files sit; the [deploy guide](deploy.md#instant-saves-one-media-mount) explains the `.ignore` option if a library must cover the parent.
3. For audio, add a Music library on the audio save folder instead. Home Videos does not read audio tags.

## 3. Check the metadata settings

In the library's settings, look at the metadata reader and image sections. The setting names differ between Jellyfin versions, so check the setting's name in your Jellyfin version.

- The NFO reader is enabled by default for a new library. Leave it enabled, and put it first in the reader order if your version lets you order them.
- Keep Jellyfin from writing its own metadata back over the `.nfo`: check the setting's name in your Jellyfin version, and leave the option that saves metadata as NFO off.
- For the poster, enable the embedded image provider (`EmbeddedImageProvider`), so Jellyfin uses the cover embedded in the video.

Then scan the library.

## What to expect

After a scan, each video should show:

- The title and description from the `.nfo`.
- The upload date, as the premiere date.
- The channel, as the studio.
- The embedded thumbnail, as the poster, if the embedded image provider is on.

Keep a video and its `.nfo` together, with the same name, or Jellyfin cannot pair them. The Downloads panel's Download all button saves both files at once, and its Files list links each one. Your browser may ask you to allow several downloads the first time.

## Troubleshooting

- **The year is wrong, or the date reads like `20240131`.** The file was saved by a version before the date fix. Download it again, or edit its date in Jellyfin. If new files are wrong too, Jellyfin's date format setting may expect another format; this is the unconfirmed detail above.
- **There is no poster.** Check the embedded image provider is enabled for the library, then refresh the metadata. If it still shows nothing, the embedded thumbnail may not be read by your Jellyfin version; this is the other unconfirmed detail.
- **The title is the file name, or the description is missing.** Check the NFO reader is enabled and first, that the `.nfo` sits beside the video with the same name, and that Embed metadata was on for the download.
- **Videos stayed in the old layout after you changed the templates.** yt-dlparr never moves saved files. Move them yourself, then rescan the library.
- **Half-downloaded files show up.** The library covers the parent of the save folders. Point it at the video save folder, or add an `.ignore` file inside `.yt-dlparr-staging`.
