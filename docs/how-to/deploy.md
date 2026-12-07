# Deploy yt-dlparr on a NAS or home server

This guide runs yt-dlparr with Docker Compose on a NAS or home server, saving into the folders your media server already reads. It assumes Docker with the Compose plugin and a shell on the host. The README's quickstart covers a first run on any machine; the settings table there lists every option.

## 1. Make the folders

The container runs as uid 1000, gid 1000, with a read-only root filesystem. It writes to three places:

- `/data`: the job list (`jobs.jsonl`), staging folders and the yt-dlp and Deno caches. It must be a mounted folder, because the root is read-only.
- The video save folder, for example `/media/video`.
- The audio save folder, for example `/media/audio`.

Each must be writable by the uid the container runs as. If Docker creates a missing host folder itself, root owns it and startup fails naming the setting, so create them first:

```sh
mkdir -p /srv/yt-dlparr/data /srv/media/video /srv/media/audio
sudo chown -R 1000:1000 /srv/yt-dlparr/data /srv/media/video /srv/media/audio
```

Saved files are `0644` and folders `0755`, so a media server running as another user can still read them.

### Synology

Put the project in a shared folder such as `/volume1/docker/yt-dlparr`, and use Container Manager's **Project** page with the `compose.yaml` below. Synology's own users start at uid 1026, so uid 1000 usually isn't a DSM user. Either `chown` the folders to `1000:1000` over SSH as above, or set `user:` in `compose.yaml` to the uid and gid that own your media share (`id <dsm-user>` shows them). Make the `data` folder writable by the same user.

### Unraid

Unraid's shares belong to `nobody:users` (99:100). The simplest choice is to run the container as that user, so saved files match everything else on the share: set `user: "99:100"` and keep `data` under `/mnt/user/appdata/yt-dlparr`. Run the project with the Compose Manager plugin, or with `docker compose` from the terminal.

## 2. Write compose.yaml

Download the example next to your `data` folder:

```sh
cd /srv/yt-dlparr
curl -fsSLO https://raw.githubusercontent.com/rtaz03/yt-dlparr/main/docker/compose.yaml
```

Change the save folder mounts to your library, keeping the paths inside the container as they are:

```yaml
    volumes:
      - ./data:/data
      - /srv/media/video:/media/video
      - /srv/media/audio:/media/audio
```

Keep the rest: `read_only`, the executable `/tmp` tmpfs (yt-dlp unpacks itself there), `cap_drop`, `no-new-privileges` and `stop_grace_period: 15s`. To save only one kind, delete its mount and its `YTDLPARR_VIDEO_DIR` or `YTDLPARR_AUDIO_DIR` line; that kind can then only be downloaded to the browser.

Pin a version instead of `latest` if you want to choose when to update: `ghcr.io/rtaz03/yt-dlparr:0.1` follows 0.1 releases, `:0.1.0` never changes.

## 3. Start it

```sh
docker compose up -d
docker compose logs -f
```

The log names any setting that fails, such as a folder that isn't writable. Once `docker compose ps` shows it healthy, open `http://<host>:8080`.

## 4. Put it behind a reverse proxy

yt-dlparr has no login. Anyone who can reach the port can start downloads and fill the disk down to `YTDLPARR_MIN_FREE_SPACE`. On a trusted LAN that may be fine. Anywhere else, put a reverse proxy with authentication and HTTPS in front, and stop publishing the port to the network.

Docker's published ports bypass ufw and firewalld, so a host firewall rule doesn't hide the port. Publish on loopback instead:

```yaml
    ports:
      - "127.0.0.1:8080:8080"
```

Then tell yt-dlparr the host name it is served under, so requests for any other `Host` are refused. This blocks DNS rebinding:

```yaml
    environment:
      YTDLPARR_ALLOWED_HOSTS: yt-dlparr.example.net
```

An entry without a port matches any port. The proxy must pass the original `Host` header through, because both this check and the server's cross-origin protection compare against it.

A Caddy site with basic authentication (create the hash with `caddy hash-password`):

```caddyfile
yt-dlparr.example.net {
    basic_auth {
        admin <hash>
    }
    reverse_proxy 127.0.0.1:8080
}
```

If the proxy runs in Docker too, put both containers on one Docker network, proxy to `yt-dlparr:8080` instead of `127.0.0.1:8080`, and remove the `ports:` section, so nothing but the proxy can reach yt-dlparr.

With nginx, set up authentication with its own `auth_basic` and `auth_basic_user_file`, and add `proxy_set_header Host $http_host;` so the `Host` check sees the name and port the browser used. The default timeouts are enough: the event stream sends a keep-alive every 15 seconds, and yt-dlparr already sends `X-Accel-Buffering: no` on it.

Use HTTPS whenever you use cookies: the browser sends them with every job that uses them.

## 5. Update

Pull the newer image and recreate the container:

```sh
docker compose pull
docker compose up -d
```

Docker sends SIGTERM and yt-dlparr stops within about 9 seconds. Running jobs go back on the queue and start again from the beginning after the update. Jobs that used cookies fail instead, because the server never keeps cookies across restarts; press Retry in the browser that sent them. Finished jobs stay listed until they expire.

The image bundles its own yt-dlp, so updating the image is also how you get a newer yt-dlp when a site changes.

## 6. Back up

Your save folders are part of your library; back them up with it.

`/data` holds nothing you can't lose. The yt-dlp and Deno caches refill themselves, staging folders only hold files that haven't been saved, and `jobs.jsonl` is the list of recent jobs, which expire after `YTDLPARR_STAGING_TTL` (24 hours by default). Cookies are never written there for longer than one job, or until the next start after a crash; leave `data/cookies` out of backups. If you back it up anyway, copying `jobs.jsonl` while the container runs is safe, because the server replaces it atomically.
