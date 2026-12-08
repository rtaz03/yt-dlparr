# How a download moves through yt-dlparr

A download in yt-dlparr is a job: a record on the server that goes from queued, through a yt-dlp run, to a finished state, while every open browser tab watches it change. This page explains that path and why it is shaped that way; the design holds the exact contracts. With `YTDLPARR_TRUSTED_PROXIES` set, every request must first carry a user named by a trusted proxy, and each job and its events belong to that user (see [Signed-in users](../how-to/deploy.md#signed-in-users)).

## From the form to a file

```mermaid
sequenceDiagram
    autonumber
    actor User
    participant Tab as Browser tab
    participant API as yt-dlparr server
    participant Q as Job queue
    participant Y as yt-dlp
    participant Save as Save folder

    Tab->>API: GET /api/events (SSE)
    API-->>Tab: stream open
    Tab->>API: GET /api/jobs (refetch on every open)
    User->>Tab: paste a URL, pick options, Download
    Tab->>API: POST /api/jobs {url, options, cookies?}
    API->>API: validate, check queue cap and free space
    API->>Q: add job (queued)
    API-->>Tab: 201 job
    API-->>Tab: event job (queued)
    Q->>Y: a worker is free: run yt-dlp into staging
    API-->>Tab: event job (running, downloading)
    loop while yt-dlp runs
        Y-->>API: progress line
        API-->>Tab: event progress (step, at most 2 per second)
    end
    Y-->>API: postprocessing, then exit with one file
    API-->>Tab: event job (postprocessing)
    opt saveToServer
        API-->>Tab: event job (saving)
        API->>Save: publish under a free name
    end
    API-->>Tab: event job (completed, files)
    opt downloadToBrowser, in the tab that created the job
        Tab->>API: GET /api/jobs/{id}/files/{fileId}
        API-->>Tab: the file, as an attachment
    end
```

### Submitting

The form posts the URL and the options. The server checks them against the same allowlist that builds yt-dlp's arguments, so an option the server doesn't know can never reach the command line. It then refuses the job if too many are queued or every job the server holds is still active (429), or if the data, staging or save folder is low on space (507). Otherwise the job is created as `queued` and returned at once; the download itself has not started.

If the job uses sign-in cookies, the server writes them to a per-job file before replying and never keeps them in the job. The job record, its events and the browser's history only carry `useCookies`.

### Queueing and running

A fixed number of workers (`YTDLPARR_MAX_CONCURRENT`, two by default) take jobs in order. Each run gets its own staging folder, under the data folder unless `YTDLPARR_STAGING_DIR` moves them, and yt-dlp writes only there. yt-dlp runs without a shell, and its progress arrives as JSON lines.

While yt-dlp runs, the job's phase moves between `downloading` and `postprocessing`. Merging video and audio, extracting audio, cutting SponsorBlock segments and embedding metadata are all postprocessing. A video often downloads in two passes, video then audio; progress carries a pass number so the bar doesn't jump back to zero.

A run that takes longer than `YTDLPARR_JOB_TIMEOUT` is killed and fails with `errorCode: timeout`.

yt-dlp retries dropped connections and failed fragments itself, quietly, up to `YTDLPARR_RETRIES` times. If it prints nothing at all for `YTDLPARR_STALL_TIMEOUT` (ten minutes by default), the run is killed and fails with `errorCode: stalled`. The stall clock stops while a post-processor such as FFmpeg runs, since those print nothing until they finish.

### Publishing

When yt-dlp exits successfully having reported exactly one file, the server checks that the file really is inside the staging folder. If the job asked to save to the server, the job enters `saving` and the file is published into the save folder for its kind:

- It keeps the subfolders from the output template.
- It never overwrites: a taken name becomes `Title (2).mp3`.
- It appears under its final name only once complete, using a hard link or a hidden temporary file in the same folder. The hard link is instant but only works when staging and the save folder are on one mount; otherwise the file is copied.

A media server watching that folder therefore never sees half a file. A job that saves to the server has no staging copy left once it completes.

If the job only downloads to the browser, the file stays in staging until the job expires.

### Watching

Every tab keeps one Server-Sent Events stream open. The server sends a `job` event with the full job whenever its state or phase changes or its file is published, and `progress` events, throttled to two per second per job, while it downloads. Progress is never written to disk.

Each time the stream opens, including after a reconnect, the tab refetches `GET /api/jobs` and merges the result into what it shows. A subscriber too slow to keep up is disconnected on purpose; it reconnects and refetches. The page also keeps the newest version of each job, so a late reply to a cancel never moves a job back to an earlier state.

All tabs see all jobs, but only the tab that created a job downloads its file automatically. It does this when the `completed` event arrives, by following the file's URL as an ordinary browser download. Any tab can download the file again from the Downloads panel until the job expires.

## Job states

```mermaid
stateDiagram-v2
    [*] --> queued: POST /api/jobs
    queued --> running: a worker is free
    queued --> cancelled: cancel
    queued --> failed: cookies lost at restart
    state running {
        [*] --> downloading
        downloading --> postprocessing
        postprocessing --> downloading: next pass
        downloading --> saving: saveToServer
        postprocessing --> saving: saveToServer
    }
    running --> completed: one file, published if asked
    running --> failed: yt-dlp error, timeout, stall, storage error or interrupted
    running --> cancelled: yt-dlp stopped after a cancel request
    running --> queued: clean shutdown
    completed --> [*]: expired or deleted
    failed --> [*]: expired or deleted
    cancelled --> [*]: expired or deleted
```

`completed`, `failed` and `cancelled` are final. A failed job carries an `errorCode`: `ytdlp`, `timeout`, `stalled`, `storage`, `interrupted` or `cookies-lost`. The interface chooses its hint from the code and shows yt-dlp's own error text as it is.

### Cancel is a request

Cancelling a queued job takes effect at once. Cancelling a running job only asks: the server signals yt-dlp's process group and replies with the job still `running`. The job becomes `cancelled` when yt-dlp has exited, and its staging folder is deleted.

A cancel wins until `saving` starts, even if yt-dlp has already finished. Once the file is being published, the cancel waits for the publish and the job completes, so a file in the save folder is never half there. A job that has already reached `completed` or `failed` stays that way.

### Restarts

Finished and queued jobs are kept in `jobs.jsonl` in the data folder, so they survive a restart or an image update. On a clean stop, running jobs go back to `queued` and start again from the beginning.

A `running` record found at startup means the server crashed. Such a job is requeued after a first or second crash; the third fails it with `interrupted`. If the crash came during `saving`, the job fails at once instead, because running it again could publish the file twice. Cookies are never kept across a restart, so a requeued job that used them fails with `cookies-lost`; Retry in the browser sends them again.

### Expiry

A finished job stays on the server for `YTDLPARR_STAGING_TTL` (24 hours by default), shown as its `expiresAt`. A sweep every minute then forgets it, deletes any staged file and sends `job-removed`. Deleting a finished job does the same early. Neither ever touches a file in a save folder.

The browser keeps its own history of the jobs it has seen, so an expired job still appears in the Downloads panel, marked Expired, with Retry.
