# Security policy

## Supported versions

Only the latest release gets security fixes. Each release pins one yt-dlp, FFmpeg and Deno, so update to the newest image (`docker compose pull`) before reporting.

| Version | Supported |
| --- | --- |
| Latest release | Yes |
| Older releases and `edge` | No |

## Reporting a vulnerability

Report it privately through GitHub: open the repository's **Security** tab and choose **Report a vulnerability**. Please don't open a public issue, discussion or pull request for it.

Include the image tag, what an attacker needs (for example, network access to the port), the steps to reproduce, and what they gain. Leave out real cookies, tokens and personal data.

You can expect an acknowledgement within a week. Once a fix is released, the advisory is published with credit to you, unless you'd rather stay anonymous.

## Scope

yt-dlparr runs yt-dlp for anyone who can reach its port; the [README's security warning](README.md) lists what that accepts on purpose: no built-in authentication, fetching any `http(s)` URL from the container's network (SSRF), and `YTDLPARR_ALLOWED_HOSTS=*` turning off the `Host` check. Reports about those are welcome only if they get past the stated limits, for example:

- Running a command or a yt-dlp option the form doesn't offer.
- Reading or writing a file outside the data and save folders.
- Cookie text appearing in a response, event, log line, error or served file.
- Getting past the `Host` check, cross-origin protection or request limits.

Bugs in yt-dlp, FFmpeg or Deno themselves belong to those projects; tell us too if the image ships an affected version.
