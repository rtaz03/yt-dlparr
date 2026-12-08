# Phase 11: Job owners behind a sign-in proxy

| Field | Value |
| --- | --- |
| Design | [2026-12-06-yt-dlparr-design.md](../2026-12-06-yt-dlparr-design.md) |
| BASE | 1f42d847d9a1396f0b1ad04b00f9283012948ea4 |
| Date | 2026-12-08 |

## Goal

Behind a forward-auth proxy (Authelia, Authentik, oauth2-proxy), yt-dlparr reads the signed-in user from a header it accepts only from named proxies, records that user as each job's owner, and shows each user only their own jobs. There is no admin role. With the feature off (the default), nothing a client can see changes. yt-dlparr still has no login, passwords or sessions of its own; it trusts an identity the proxy has already established, which narrows the [Non-goals (v1)](../2026-12-06-yt-dlparr-design.md#non-goals-v1) "Authentication and user accounts" entry and the Auth decision. Source: a field report on v0.1.0; owner decisions 2026-12-07. Reviewed on 2026-12-07; the findings are applied.

## Done when

1. With `YTDLPARR_TRUSTED_PROXIES` unset: no `user` attribute in any log, `/api/info` `user` is null, and every status code and job response matches Phase 10.
2. With it set, every Host-checked request except the static UI, from a trusted peer with exactly one valid user header, acts as that user; any other is a 403 problem with code `sign_in_required`; probes and the static UI are exempt.
3. A user sees and acts on only their own jobs: list, get, cancel, delete, file download and the event stream. Another user's job is a 404 (cancel included, whatever its state; the file route before any 410), and `DELETE` stays a 204 that leaves the job alone.
4. The owner is stored in `jobs.jsonl` and survives a restart; a record without one is visible to no one while the feature is on, and expires through `STAGING_TTL`.
5. Every job log line and every `request` line carries `user` when there is one; refusals log `request refused` with `reason=user`, a sub-reason and the peer address, never the header value.
6. The UI shows a signed-out screen, and stops its event stream, when the API answers `sign_in_required`.
7. Docs per T4; the design is updated (Integration).
8. `just check` passes twice and on a clean clone; `just smoke` passes.

## Pinned versions

No new dependency (`net`, `net/netip`, `net/http`). Researcher, 2026-12-07: Authelia sends `Remote-User`; Authentik `X-authentik-username`; oauth2-proxy `X-Forwarded-User` (proxy mode) or `X-Auth-Request-User` (auth_request with `--set-xauthrequest`). RFC 9110 lets intermediaries merge repeated fields into one comma-separated line.

## Owner decisions

| # | Question | Decision |
| --- | --- | --- |
| D1 | Scope | Record and limit; no admin role (owner). To act on another user's job, the operator unsets `TRUSTED_PROXIES`, restarts, acts and sets it again. |
| D2 | Naming the proxy | `YTDLPARR_TRUSTED_PROXIES`: comma-separated host names (such as the Compose service `caddy`) or single IP literals; no ranges (owner, option 1). Names resolve through the injected resolver at startup and every 30 s (`config.Timings.ProxyResolve`), so a recreated proxy container keeps working; a failed lookup keeps the last addresses for at most 10 failed refreshes in a row, then drops them (changed in the review fix pass; owner confirmed 2026-12-08, with a loopback literal still accepted for a proxy sharing the network namespace), and logs `trusted proxy lookup failed` (warn) once per change; lookups are rooted, bounded by 5 s, and drop loopback, unspecified, multicast and link-local answers; a name never resolved trusts nothing. Startup refuses CIDR notation, IPv4-mapped IPv6, unspecified and multicast addresses, and a set-but-empty value. |
| D3 | Header setting | `YTDLPARR_USER_HEADER`, default `Remote-User` applied after validation, so setting it without `TRUSTED_PROXIES` fails startup. Refused: names with `_` (nginx drops them), and `Host`, `Cookie`, `Authorization`, `Connection`, `Content-Length`, `Content-Type`, `Transfer-Encoding`. The `starting` line prints both settings. |
| D4 | No valid user when on | 403 `sign_in_required`, "Sign in through your proxy to use yt-dlparr.", decided from the route's `ServeMux` pattern straight after the Host check and before content-type, size and readiness checks. Exempt: probes (`Policy.Probe`) and the static UI. No anonymous bucket. |
| D5 | Header value | Exactly one field value; no `,`; 1–256 bytes of valid UTF-8; every rune `unicode.IsPrint`, with space allowed only inside. No case or Unicode normalisation; comparison is exact. Fixed now: changing it later changes who owns existing jobs. |
| D6 | Jobs with no owner | Visible to no one while on; expire through `STAGING_TTL`; stored queued jobs still run. A downgrade to v0.1.0 drops `owner` from `jobs.jsonl` (CHANGELOG). |
| D7 | Limits | Global: `MAX_QUEUED`, `MAX_JOBS` eviction, `MAX_CONCURRENT`, free space, 64 downloads, 64 streams. Aggregate signals (429, 507, queue timing) are accepted leaks. |
| D8 | API surface | No `owner` on `Job`: every job a user sees is theirs, and the field would expose past users' names if the feature were turned off. `/api/info` adds `user` (string, or null when off), which describes the request, not the configuration (owner). |
| D9 | UI when refused | The signed-out screen replaces the app when `/api/info` or any later API call answers 403 `sign_in_required`; no event stream is opened or reopened. A proxy's own 302 or 401 on an expired session is the proxy's to handle (owner). |
| D10 | Logging | `user` on every job line (from the record, omitted when empty) and on `request` lines. `request refused` `reason=user` adds `peer` (IP) and `detail`: `untrusted_peer`, `missing`, `multiple` or `invalid`; at warn, like Host refusals, with no rate limit. Never the header value. |
| D11 | Browser history | Unchanged and per browser. |

## Shared interfaces

- `jobs.Viewer{User string; all bool}`, `jobs.Anyone` (`all: true`), `Viewer.Sees(owner string) bool`: `Anyone` sees all; otherwise `owner != "" && owner == User`. The zero value sees nothing. T1.
- `Record.Owner string` (`json:"owner,omitempty"`), set in the `Create` record literal before `putLocked` and `logCreated`, never changed; requeue and recovery keep it. `Event.Owner`, stamped by `putLocked`, `removeLocked` and the progress publish from the record. T1.
- Manager methods take the viewer: `Create(ctx, Viewer, …)`, `List(ctx, Viewer)`, `Get(ctx, Viewer, id)`, `Cancel(ctx, Viewer, id)`, `Delete(ctx, Viewer, id)`, `FilePath(ctx, Viewer, id, fileID)`, `Subscribe(Viewer)`. Unseen is `ErrNotFound` (a no-op for `Delete`). T1, which also updates `httpapi.JobService` and every caller to pass `jobs.Anyone`.
- `logattr.User = "user"` (T1); `logattr.Peer`, `logattr.Detail` if absent (T2).
- Settings `YTDLPARR_TRUSTED_PROXIES`, `YTDLPARR_USER_HEADER`; `Config.TrustedProxies []string`, `Config.UserHeader string`; `config.Timings.ProxyResolve`. Message code `sign_in_required`; `Info.user`. T2.

## Tasks

### T1: Owner and viewer in the job manager

**Files**: `internal/jobs/**` (including `integration/`), `internal/jobstore/jobstoretest/suite.go`, `internal/jobstore/*_test.go`, `internal/logattr/logattr.go`, and the mechanical caller updates: `internal/httpapi/server.go` (`JobService`), `strict.go`, `files.go`, `events.go`, `helpers_test.go` and other `internal/httpapi` tests, `internal/httpapi/integration/`, `internal/app/app.go`.

**API**: Shared interfaces; [Persistence](../2026-12-06-yt-dlparr-design.md#persistence), [Events](../2026-12-06-yt-dlparr-design.md#events). One `visibleLocked(v, id)` helper serves every lookup and runs first: `Cancel` checks visibility before its state switch, `FilePath` before any missing-file result. `List` filters under the lock. The broadcaster keeps each subscriber's viewer and filters in `publish`, so unseen events never fill a stream's buffer. `jobAttrs` adds `user` from `Owner` when non-empty. A test helper wraps `Create` for the existing test calls.

**Tests first**: viewer table (`Anyone`, `Viewer{}`, owner, other user, empty owner); each method against another user's job, including cancel of a finished job (`ErrNotFound`, not a conflict) and delete leaving job and staging folder; `List` order and filtering; the broadcaster sends job, progress and `job-removed` events only to viewers who see the job, and a stream isn't dropped for events it can't see; an ownerless record expires through the TTL; `user` on job lines only when set; the conformance suite's `FullRecord` round-trips `Owner`; a stored line without `owner` loads as `""`.

**Verify**: `just test-unit && just test-integ` (the tree compiles with `Anyone` everywhere).

**Out of scope**: settings, the identity check, the spec.

### T2: Identity, settings, API and wiring

**Files**: `internal/config/config.go`, `timings.go` and tests; `api/openapi.yaml`, `api/testdata/requests.yaml` if an example changes, generated files (`just generate`); `internal/ytdlp/messages.go`; `web/src/locales/*/messages.po` (the new code, drafted translations marked machine-translated as in Phase 9); `internal/httpapi/middleware.go`, `observe.go`, `problem.go`, `strict.go`, `files.go`, `events.go`, `server.go`, a new `internal/httpapi/proxies.go`, their tests and `integration/`; `internal/app/app.go` and `integration/`; `README.md` settings rows in `config.Usage` order.

**API**: D2–D5, D8, D10; [Configuration](../2026-12-06-yt-dlparr-design.md#configuration), [Operation policy](../2026-12-06-yt-dlparr-design.md#operation-policy), [HTTP API](../2026-12-06-yt-dlparr-design.md#http-api), [User messages](../2026-12-06-yt-dlparr-design.md#user-messages), [Security](../2026-12-06-yt-dlparr-design.md#security). `proxies.go`: a set of trusted addresses with `Contains(netip.Addr)` and `Refresh(ctx)`, using an injected `LookupNetIP`; `app.Run` refreshes it on the injected ticker. The policy middleware takes the peer from `netip.ParseAddrPort(r.RemoteAddr)` then `Addr().Unmap()`, applies D4 and D5, and stores the viewer (`jobs.Anyone` when off) in the request context; `viewerFrom(ctx)` in handlers returns a 500 problem when it is missing, never a default. `observe` puts an identity holder in the context that the middleware fills, so `logAccess` adds `user`. `errSignInRequired` sits beside `errHostNotAllowed`. `GetInfo` returns `user`.

**Tests first**: config (names, IPv4 and IPv6 literals accepted; CIDR, `::ffff:` mapped, unspecified, multicast, set-but-empty refused; header with `_` or a reserved name refused; header without proxies refused); proxy set (refresh picks up a new address; a failed lookup keeps the old ones; never resolved trusts nothing); middleware table (untrusted peer, trusted without header, two fields, `remote-user` plus `Remote-User`, `Remote_User` only, a comma, 257 bytes, a control and a bidi character, IPv4-mapped peer; probe and static exempt; a refusal carries the security headers and `requestId`, logs peer and detail and never the value); integration "another user's job is not found on every route", modelled on `TestMalformedJobIDsAreNotFoundOnEveryRoute` (get 404, cancel of running and finished 404, `DELETE` 204 with the job still held, file 404 including a missing file), list filtering, an event stream that never shows another user's job; `/api/info` `user`; `user` on the `request` line; msgcodes convention; feature-off checks per Done when 1; `TestPlantedSecretsNeverReachTheLog`.

**Verify**: `just generate && just lint && just test-unit && just test-integ`.

**Out of scope**: per-user limits, OIDC or any login of our own, a header-secret alternative.

### T3: Web signed-out screen

**Files**: `web/src/api/client.ts` (where `getInfo` lives) and `client.test.ts`, `web/src/lib/use-load-once.ts` (how `App.tsx` loads `/api/info`), `web/src/lib/jobs-context.tsx`, `web/src/lib/events.ts` and tests, a new `web/src/components/signed-out.tsx` and its integration test, `web/src/App.tsx`, `web/src/test-fakes.ts`, `web/src/test-msw.ts`, `web/src/App.integ.test.tsx`, `web/e2e/ui-check.spec.ts`, `web/src/locales/*/messages.po` (new strings).

**API**: D9. A `refusal` state (named apart from the existing `signInRequest`) set from `/api/info`'s 403 or from any `ProblemError` with code `sign_in_required`, including the list refetch, which today drops non-200s. While set, the app renders `SignedOut` (the message, and a Reload button) and the event stream is closed and not reopened.

**Tests first**: MSW answers `/api/info` 403: the screen shows and no `FakeEventSource` is created; a refetch 403 mid-session closes the stream and shows the screen; feature off renders as today; axe; ui-check at 390 and 1280.

**Verify**: `just test-unit`, `just test-e2e`, `ui-check`.

**Out of scope**: showing the user name, handling a proxy's 302 or 401.

### T4: Docs

**Files**: `docs/how-to/deploy.md`, `README.md` (accepted-risk text, a link), `CHANGELOG.md`, `docs/explanation/implementation-notes.md`.

**API**: a "Signed-in users" section: name the proxy service in `TRUSTED_PROXIES`, never an address range or the Docker gateway; one Docker network and no `ports:` for yt-dlparr; never bypass sign-in for `/api/`; the proxy strips the user header on every route (Caddy `forward_auth` with `copy_headers`, nginx `auth_request`, Traefik `authResponseHeaders`); Authelia, Authentik and oauth2-proxy header names; a check that `curl -H 'Remote-User: probe'` through the proxy without a session gets a login redirect or 403; turning the feature off shows every job to everyone (D1); limits stay global; the save folders are a shared library. Implementation notes: why 404 not 403, why no anonymous bucket, why names not ranges.

**Tests first**: none (docs); markdownlint and the README settings convention.

**Verify**: `just lint`; docs-reviewer.

**Out of scope**: Phase 10's docs; an Unraid template.

## Integration and review

T1 first (it changes signatures across packages and keeps the tree green with `Anyone`); T2 after T1; T3 after T2 (it shares `messages.po` with T2 and needs the code); T4 last. The coordinator then updates the design: [Non-goals (v1)](../2026-12-06-yt-dlparr-design.md#non-goals-v1), [Decisions](../2026-12-06-yt-dlparr-design.md#decisions) (Auth, Operation policy), [Configuration](../2026-12-06-yt-dlparr-design.md#configuration), [Operation policy](../2026-12-06-yt-dlparr-design.md#operation-policy), [HTTP API](../2026-12-06-yt-dlparr-design.md#http-api), [Events](../2026-12-06-yt-dlparr-design.md#events), [Persistence](../2026-12-06-yt-dlparr-design.md#persistence), [Browser history](../2026-12-06-yt-dlparr-design.md#browser-history), [Logging](../2026-12-06-yt-dlparr-design.md#logging), [Security](../2026-12-06-yt-dlparr-design.md#security) (a header-trust invariant; the accepted risks), [Documentation](../2026-12-06-yt-dlparr-design.md#documentation), [Open questions](../2026-12-06-yt-dlparr-design.md#open-questions). Reviewers: code, security (header trust, name resolution, 404 discipline, event filtering), docs, UI. Commits: `feat(jobs): scope jobs to the viewer`, `feat(api): trust a user header from named proxies`, `feat(web): show a signed-out screen`, `docs(docs): document forward-auth users`.

## Out of scope

An admin role or groups; per-user limits or eviction order; OIDC or a login page; address ranges in `TRUSTED_PROXIES`; a shared-secret header; storing owners in browser history; a maximum event-stream lifetime.
