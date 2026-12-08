# Deploy yt-dlparr on a NAS or home server

This guide runs yt-dlparr with Docker Compose on a NAS or home server, saving into the folders your media server already reads. It assumes Docker with the Compose plugin and a shell on the host. The README's quickstart covers a first run on any machine; the settings table there lists every option.

## 1. Make the folders

The container runs as uid 1000, gid 1000 unless you choose another user, with a read-only root filesystem. It writes to three places:

- `/data`: the job list (`jobs.jsonl`), staging folders (unless `YTDLPARR_STAGING_DIR` moves them, see [Instant saves](#instant-saves-one-media-mount)) and the yt-dlp and Deno caches. It must be a mounted folder, because the root is read-only.
- The video save folder, for example `/media/video`.
- The audio save folder, for example `/media/audio`.

Each must be writable by the uid the container runs as. If Docker creates a missing host folder itself, root owns it and startup fails naming the setting, so create them first:

```sh
mkdir -p /srv/yt-dlparr/data /srv/media/video /srv/media/audio
sudo chown -R 1000:1000 /srv/yt-dlparr/data /srv/media/video /srv/media/audio
```

Saved files are `0644` and folders `0755`, so a media server running as another user can still read them.

To run as another user, for example the one that owns your media share, put its uid and gid in a `.env` file beside `compose.yaml`; Compose fills them into the example's `user: "${PUID:-1000}:${PGID:-1000}"` line:

```sh
printf 'PUID=1026\nPGID=100\n' > /srv/yt-dlparr/.env
```

Or edit the `user:` line directly. Then `chown` the folders to that user instead of 1000:1000.

`PUID` and `PGID` set under `environment:`, as linuxserver.io images expect, are ignored: the image never starts as root, so nothing inside it could switch users. Only Compose's `user:` key, or `docker run --user`, picks the user.

### Synology

Put the project in a shared folder such as `/volume1/docker/yt-dlparr`, and use Container Manager's **Project** page with the `compose.yaml` below. Synology's own users start at uid 1026, so uid 1000 usually isn't a DSM user. Either `chown` the folders to `1000:1000` over SSH as above, or run as the DSM user that owns your media share: in `.env`, set `PUID` to that user's `id -u` (run `id -u <dsm-user>` over SSH) and `PGID=100`, the `users` group. Make the `data` folder writable by the same user.

### Unraid

Unraid's shares belong to `nobody:users` (99:100). The simplest choice is to run the container as that user, so saved files match everything else on the share: set `PUID=99` and `PGID=100` in `.env` and keep `data` under `/mnt/user/appdata/yt-dlparr`. Run the project with the Compose Manager plugin, or with `docker compose` from the terminal. Without Compose, in a Docker template, add this line to **Extra Parameters**:

```text
--user 99:100 --read-only --tmpfs /tmp:noexec,nosuid,mode=1777,size=64m --cap-drop=ALL --security-opt no-new-privileges:true
```

Two more settings matter on Unraid. Set **Settings > Docker > Docker stop timeout** to at least 15 seconds: Unraid stops containers with its own 10-second default, which overrides `--stop-timeout`, and yt-dlparr may need up to about 9 seconds to stop cleanly. Set `YTDLPARR_UMASK=002` to make saved files group-writable, or `000` to match Unraid's own `0666` files and `0777` folders.

### TrueNAS SCALE

TrueNAS apps run as the `apps` user, 568:568. In the custom app's settings, set **Custom User** to `568` and `568`, or to the owner of the dataset that holds your library, and give the same user write access to the `data`, video and audio datasets.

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

Set `YTDLPARR_ALLOWED_HOSTS` to every name and address you open yt-dlparr with, comma-separated, replacing the example's `nas.example.lan`; for example `localhost,nas.lan,192.168.1.20`. An entry without a port matches any port. The server refuses to start without the setting. `*` accepts any `Host`, which also turns off its protection against DNS rebinding.

### Instant saves: one media mount

yt-dlp downloads into a staging folder, and saving moves the file into the save folder with a hard link, which is instant. A hard link never crosses mounts, and every Docker volume is its own mount, even when the host folders sit on one disk. With the default layout, staging lives in `/data` and each save folder is a separate mount, so every save copies the whole file, which takes time and briefly needs twice the space. yt-dlparr logs a warning at startup naming the setting when that happens.

To save instantly, mount the parent of your library once and keep the staging folder on the same mount:

```yaml
    environment:
      YTDLPARR_VIDEO_DIR: /media/video
      YTDLPARR_AUDIO_DIR: /media/audio
      YTDLPARR_STAGING_DIR: /media/.yt-dlparr-staging
    volumes:
      - ./data:/data
      - /srv/media:/media
```

yt-dlparr creates `.yt-dlparr-staging` at startup and only ever deletes job folders inside it. It may not be a save folder, sit inside one or contain one. Keep your media server out of it, or it may list half-downloaded files: point Jellyfin's or Plex's libraries at `/srv/media/video` and `/srv/media/audio`, not at `/srv/media`. If a library must cover the parent, add a `.ignore` file inside `.yt-dlparr-staging` for Jellyfin, or a `.plexignore` in `/srv/media` that lists `.yt-dlparr-staging/*` for Plex.

Keep the rest: `read_only`, the small `noexec` `/tmp` tmpfs, `cap_drop`, `no-new-privileges` and `stop_grace_period: 15s`. To save only one kind, delete its mount and its `YTDLPARR_VIDEO_DIR` or `YTDLPARR_AUDIO_DIR` line; that kind can then only be downloaded to the browser.

If yt-dlp's traffic should go through a proxy, keep `YTDLPARR_PROXY` out of `compose.yaml`, since it may hold a password. Put it in a `proxy.env` file beside `compose.yaml` that only you can read, and uncomment the example's `env_file:` lines:

```sh
printf 'YTDLPARR_PROXY=socks5://user:password@proxy.example.lan:1080\n' >proxy.env
chmod 600 proxy.env
```

With a SOCKS proxy, live streams fail with "Live streams can't go through a SOCKS proxy.": yt-dlp hands them to FFmpeg, which ignores a SOCKS proxy and would connect from your server's own address.

The example's `/tmp` tmpfs is `noexec,nosuid` and 64 MiB. Nothing runs from it: the image's yt-dlp is a folder that unpacks nothing, so the size doesn't grow with `YTDLPARR_MAX_CONCURRENT`. It is only scratch space that FFmpeg or Deno may want.

Saved files get `0666` and new folders under a save folder get `0777`, minus `YTDLPARR_UMASK` (default `022`, so `0644` and `0755`). Use `002` for group-writable files. The staging folders, `jobs.jsonl` and folders that already exist keep their modes, so another account on a share can't swap a file in staging before it is saved; the staged file itself takes the saved file's mode just before it is saved.

The commented `mem_limit`, `pids_limit` and `cpus` lines cap what the container can take from the host; FFmpeg's merges and conversions use the most.

Pin a version instead of `latest` if you want to choose when to update: `ghcr.io/rtaz03/yt-dlparr:0.1` follows 0.1 releases, `:0.1.0` never changes.

### Folders and file names

By default each video is saved in a folder named after its channel, and each audio file in a folder named after its uploader, such as `/media/video/Some Channel/Title [id].mp4`. The folder is `Unknown` when the site gives neither. Each video has an `.nfo` file beside it; [Show yt-dlparr videos in Jellyfin](jellyfin.md) sets up a library for that layout.

To save every file straight into the save folder, without the channel folders, set both templates in `compose.yaml`:

```yaml
    environment:
      YTDLPARR_VIDEO_TEMPLATE: "%(title)s [%(id)s].%(ext)s"
      YTDLPARR_AUDIO_TEMPLATE: "%(title)s [%(id)s].%(ext)s"
```

A template may hold folders, but never an absolute path, `..`, `$` or a leading `~`; the server refuses to start with one.

## 3. Start it

```sh
docker compose up -d
docker compose logs -f
```

The log names any setting that fails, such as a folder that isn't writable or a missing `YTDLPARR_ALLOWED_HOSTS`. If a page answers "This host name isn't allowed", add the name in the browser's address bar to `YTDLPARR_ALLOWED_HOSTS`. For more detail, such as yt-dlp's own output for each job, set `YTDLPARR_LOG_LEVEL: debug`; cookies never appear in the log. To rerun a job's yt-dlp command by hand, see [Reproduce a job's yt-dlp command](#9-reproduce-a-jobs-yt-dlp-command). Once `docker compose ps` shows it healthy, open `http://<host>:8080`.

## 4. Put it behind a reverse proxy

yt-dlparr has no login. Anyone who can reach the port can start downloads and fill the disk down to `YTDLPARR_MIN_FREE_SPACE`. Unless you set up [signed-in users](#signed-in-users), jobs have no owner either: anyone who can open the page can see every job's URL and title, and cancel, delete or download any of them. On a trusted LAN that may be fine. Anywhere else, put a reverse proxy with authentication and HTTPS in front, and stop publishing the port to the network.

Docker's published ports bypass ufw and firewalld, so a host firewall rule doesn't hide the port. Publish on loopback instead:

```yaml
    ports:
      - "127.0.0.1:8080:8080"
```

Then set `YTDLPARR_ALLOWED_HOSTS` to the host name the proxy serves it under, so requests for any other `Host` are refused:

```yaml
    environment:
      YTDLPARR_ALLOWED_HOSTS: yt-dlparr.example.net
```

The proxy must pass the original `Host` header through, because both this check and the server's cross-origin protection compare against it.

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

### Signed-in users

If your proxy signs users in (Authelia, Authentik, oauth2-proxy and the like), yt-dlparr can show each user only their own jobs. The proxy sends the user's name in a header, and yt-dlparr believes that header only from the proxies you name.

Set both settings, naming the proxy by its Compose service name:

```yaml
    environment:
      YTDLPARR_TRUSTED_PROXIES: caddy
      YTDLPARR_USER_HEADER: Remote-User
```

- **Run the proxy in Docker, beside yt-dlparr.** A proxy installed on the host reaches yt-dlparr through a published port and arrives from the Docker gateway, and so would every other client. Signed-in users need the proxy in a container on yt-dlparr's network.
- **Name the proxy, not a network.** Address ranges and link-local addresses are refused, and a name that resolves to a loopback or link-local address isn't trusted. yt-dlparr looks the names up again every 30 seconds, so a recreated proxy container keeps working. If a name stops resolving for 5 minutes, its old addresses stop being trusted.
- **One Docker network, no `ports:`.** Put yt-dlparr and the proxy on the same network and give yt-dlparr no `ports:` section, so only the proxy can reach it. Give them a network of their own rather than one shared with other containers, since Docker may hand a removed proxy's address to the next container that joins.
- **Never bypass sign-in for `/api/`.** A route the proxy forwards without signing the user in sends no trusted name, and yt-dlparr answers it with 403.
- **Strip the header on every route.** The proxy must remove or overwrite the user header on every route it forwards, so a client can't send its own.

In Caddy, remove the header first, then let `forward_auth` copy the signed-in user back in. The `route` block keeps that order, which Caddy's default directive order would not. Take the `forward_auth` address and `uri` from your sign-in service's Caddy guide:

```caddyfile
yt-dlparr.example.net {
    route {
        request_header -Remote-User
        forward_auth authelia:9091 {
            uri /api/authz/forward-auth
            copy_headers Remote-User
        }
        reverse_proxy yt-dlparr:8080
    }
}
```

In nginx, set the header from the sign-in answer with `auth_request_set` and `proxy_set_header`. nginx drops inherited `proxy_set_header` lines in any `location` that sets one of its own, so repeat the `Remote-User` line in every such `location`, including one you add for `/api/events`:

```nginx
location / {
    auth_request /internal/authelia/authz;
    auth_request_set $user $upstream_http_remote_user;
    proxy_set_header Remote-User $user;
    proxy_set_header Host $http_host;
    proxy_pass http://yt-dlparr:8080;
}
```

The `auth_request` location itself comes from your sign-in service's nginx guide. In Traefik, ForwardAuth with `authResponseHeaders` replaces the header for you.

The header name depends on the sign-in service:

| Service | Header |
| --- | --- |
| Authelia | `Remote-User` (the default) |
| Authentik | `X-authentik-username` |
| oauth2-proxy, proxy mode | `X-Forwarded-User` |
| oauth2-proxy, `auth_request` with `--set-xauthrequest` | `X-Auth-Request-User` |

Check it from outside, twice. First without a session: a request that claims a user must get a login redirect or a 403, never the app:

```sh
curl -i -H 'Remote-User: probe' https://yt-dlparr.example.net/api/jobs
```

Then signed in. Copy your session cookie from the browser and claim someone else's name. `user` in the answer must still be your own name, or the request must be refused:

```sh
curl -s -b '<session cookie>' -H 'Remote-User: someone-else' https://yt-dlparr.example.net/api/info
```

Repeat the signed-in check on `/api/events` and on any other path your proxy configures separately.

What to expect:

- Each user sees only their own jobs, and the events and files that go with them. Another user's job answers as if it didn't exist.
- There is no admin. To act on someone else's job, unset `YTDLPARR_TRUSTED_PROXIES`, restart, act on it, then set it again and restart. While it is unset, every job is visible to everyone.
- Every request that doesn't come through a trusted proxy with a user gets 403, so opening yt-dlparr directly, such as `http://nas:8080`, stops working. The health checks `/livez` and `/readyz` still answer.
- Jobs made before you turn it on belong to no one. Nobody sees or cancels them; queued ones still run, and once finished they expire after `YTDLPARR_STAGING_TTL`.
- Limits stay global: the queue, the number of jobs kept, concurrency and free space are shared by all users, so one user can fill the queue for the others.
- The save folders are a shared library. This feature doesn't separate files on disk.
- When the proxy forwards a request without a user, the page shows a signed-out screen with a Reload button.

Use HTTPS whenever you use cookies: the browser sends them with every job that uses them.

yt-dlparr sends a strict Content-Security-Policy and the other security headers itself, but not `Strict-Transport-Security`, since it is often served over plain HTTP on a LAN. Once the proxy serves HTTPS, add HSTS there if you want it. Caddy's `header Strict-Transport-Security "max-age=31536000"` does it.

The proxy is now the only thing between yt-dlparr and the network, so keep it updated as you do the image.

## 5. Limit what yt-dlp can reach

yt-dlp fetches whatever URL it is given, from inside the container's network: your router's admin page, other containers, or a cloud host's metadata service at `169.254.169.254` (`fd00:ec2::254` over IPv6), which can hand out credentials. yt-dlparr doesn't block private addresses, so fence the container in at the network instead.

The simplest fence is an internal Docker network with an outbound proxy as its only way out. Put yt-dlparr on a network created with `internal: true`, run a forward proxy such as Squid or tinyproxy on that network and on one that can reach the internet, configure it to refuse private and link-local addresses, and set `YTDLPARR_PROXY` to it as above. yt-dlp's traffic then has no route except through the proxy's rules.

Without a proxy, block the ranges with host firewall rules in the `DOCKER-USER` chain, which Docker leaves for you and evaluates before its own rules. Replace `br-yt` with the bridge interface of yt-dlparr's network (`docker network inspect` shows its ID; the interface is `br-` and the first 12 characters):

```sh
sudo iptables -I DOCKER-USER -i br-yt -d 169.254.0.0/16 -j DROP
sudo iptables -I DOCKER-USER -i br-yt -d 10.0.0.0/8 -j DROP
sudo iptables -I DOCKER-USER -i br-yt -d 172.16.0.0/12 -j DROP
sudo iptables -I DOCKER-USER -i br-yt -d 192.168.0.0/16 -j DROP
sudo ip6tables -I DOCKER-USER -i br-yt -d fc00::/7 -j DROP
sudo ip6tables -I DOCKER-USER -i br-yt -d fe80::/10 -j DROP
```

`fc00::/7` covers `fd00:ec2::254`. These rules also stop the container from reaching your reverse proxy or DNS server if they sit on those ranges; allow those addresses first with `-j RETURN` rules inserted after the drops (`-I` puts each new rule at the top). Make the rules persistent the way your distribution does, for example with `iptables-persistent`.

## 6. Update

Pull the newer image and recreate the container:

```sh
docker compose pull
docker compose up -d
```

Docker sends SIGTERM and yt-dlparr stops within about 9 seconds. Running jobs go back on the queue and start again from the beginning after the update. Jobs that used cookies fail instead, because the server never keeps cookies across restarts; press Retry in the browser that sent them. Finished jobs stay listed until they expire.

The image bundles its own yt-dlp, so updating the image is also how you get a newer yt-dlp when a site changes.

## 7. Back up

Your save folders are part of your library; back them up with it.

`/data` holds nothing you can't lose. The yt-dlp and Deno caches refill themselves, staging folders only hold files that haven't been saved, and `jobs.jsonl` is the list of recent jobs, which expire after `YTDLPARR_STAGING_TTL` (24 hours by default). Cookies are never written there for longer than one job, or until the next start after a crash; leave `data/cookies` out of backups. If you back it up anyway, copying `jobs.jsonl` while the container runs is safe, because the server replaces it atomically.

## 8. Look inside the container

The image has no shell, package manager or everyday tools, so `docker exec <container> sh` fails. To look around, start a throwaway container from distroless's `:debug` image beside it. It shares the container's processes and network, sees its volumes read-only, and runs as the same user:

```sh
c="$(docker compose ps -q yt-dlparr)"
docker run --rm -it --pid "container:$c" --network "container:$c" \
  --volumes-from "$c:ro" --user 1000:1000 gcr.io/distroless/cc-debian13:debug
```

In its busybox shell, `ps` lists yt-dlparr and any yt-dlp, FFmpeg and Deno it runs, `wget -qO- 'http://127.0.0.1:8080/readyz?verbose'` shows each readiness check, and `ls /proc/1/root/` shows the container's own files. Leave with `exit`; the helper is removed and yt-dlparr keeps running.

Docker Desktop's `docker debug` gives a similar shell, but only Docker Desktop has it.

## 9. Reproduce a job's yt-dlp command

To run a failed job's yt-dlp by hand, log it as JSON at debug level. In `compose.yaml`:

```yaml
    environment:
      YTDLPARR_LOG_LEVEL: debug
      YTDLPARR_LOG_FORMAT: json
```

Run `docker compose up -d` to apply the settings, start a job, then print the command of its `yt-dlp argv` line:

```sh
docker compose logs --no-log-prefix yt-dlparr | jq -r 'select(.msg == "yt-dlp argv") | .command'
```

The command is quoted for a shell. The URL's query is hidden, so replace the last word with the job's URL from the page, inside single quotes, writing any `'` in it as `'\''`. The URL comes from whoever started the job, so never paste it unquoted: a crafted URL could run commands on your machine, and even an honest one with `&` breaks the command. The proxy and cookies aren't in it: add `--proxy` and `--cookies` yourself if the job needed them.
