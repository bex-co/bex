# w6 · m1002 — A workspace's logs stream to its own provider over TLS syslog, as Render's Log Streams do

**Worker:** worker6 **Goal:** a workspace sets a default log stream, an endpoint and an optional token, and its services' and datastores' logs reach that endpoint as RFC 5424 lines over TLS-encrypted TCP. A Pro workspace can stop one service's stream and a Scale workspace can send it elsewhere, through Render's `/logs/streams/*` API, as [render.com/docs/log-streams](https://render.com/docs/log-streams) describes. **Status:** blocked (t001–t005 and t007–t009 done; t006 was walked on production 2026-12-29 but for what only a receiver can read, and waits for a receiver outside the edge's port 443)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Record the 2026-12-10 reopening in a design record, ADR018, ADR030 and the docs ledger](done/t001.md) — **DONE** | 40m | — |
| t002 | [Log stream settings on REST and GraphQL, with Render's shapes and plan rules and a write-only token](done/t002.md) — **DONE** | 2h | t001 |
| t003 | [A forwarder sends each workspace's logs from Loki to its endpoint as RFC 5424 over TLS](done/t003.md) — **DONE** | 2h30m | t002 |
| t004 | [The forwarder reaches only public addresses, checked when it dials, and its traffic is not billed as bandwidth](done/t004.md) — **DONE** | 1h | t003 |
| t005 | [Delivery health per destination: errors, lag and drops, with alerts](done/t005.md) — **DONE** | 45m | t003 |
| t006 | [Walk on dev-6 and production with a TLS syslog receiver, then the ledgers say what shipped](t006.md) | 1h15m | t004, t005 |
| t007 | [Render parity](done/t007.md) — **DONE** | 45m | t006 |
| t008 | [Simplify](done/t008.md) — **DONE** | 20m | t007 |
| t009 | [Test coverage](done/t009.md) — **DONE** | 45m | t007 |
| t010 | [Closeout](t010.md) | 10m | t008, t009 |

## Definition of done

- On production, in a disposable workspace, `PUT /v1/logs/streams/owner/{ownerId}` with a TLS syslog endpoint makes the workspace's web service's and Postgres's log lines arrive there within minutes, as RFC 5424 lines carrying the service slug, its type and an instance, with Render's level mapping.
- `GET` returns the endpoint and `preview` but never the token.
- `PUT /v1/logs/streams/resource/{id}` with `setting: drop` stops that service's lines, on Pro and higher. `send` with another endpoint redirects them, on Scale and higher. Lower plans are refused with a named error, and `DELETE` resets to the default.
- An endpoint that is not a public address (private, cluster, loopback or link-local, including by DNS) is refused on write and never dialed. No line of another workspace ever reaches the endpoint.
- Static sites stream nothing, as on Render. A line the 6,000-lines-a-minute cap dropped is not streamed, as Render says of its log streams (ADR010).
- A destination that is down or slow loses lines only past a bounded buffer, counted in the forwarder's metrics, and other workspaces' streams keep flowing.
- `GraphQL`, REST and the audit log agree. `cd lego/backend && go test ./...` passes.
- ADR018 § Logs "Log streams (external drains)" reads ✅ for REST and GraphQL, with the dashboard left to [m1004](../../done/m1004/README.md).

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w6` 2026-12-10, item 1, verified and filed by the user's "verify if they are really valid and valueable to bex, if yes, /pm them to w6". Checked against `origin/main` at `2e21afd198`.
  - **Render:**
    - [log-streams](https://render.com/docs/log-streams): "Render streams logs over TLS-encrypted TCP" as RFC 5424 lines, with the example `<6>1 2021-03-31T16:00:00-08:00 test-service cron-12345 74440 cron-12345 - hello this is a test`.
    - Overrides: Pro can leave out a service, and "Forwarding to a different destination requires a *Scale* workspace or higher".
    - "Render does not emit logs for static sites". "Log streaming traffic does _not_ count against your workspace's outbound bandwidth usage".
    - [render.com/pricing](https://render.com/pricing) Monitoring table: "Log streams | ✓ | ✓ | ✓ | ✓", every plan, Hobby included.
    - Render's pinned OpenAPI (`lego/backend/internal/api/openapi/render-public-api-1.json`) has:
      - `/logs/streams/owner/{ownerId}` (GET, PUT, DELETE; body `endpoint`, `token`, required `preview: send|drop`);
      - `/logs/streams/resource` (GET);
      - `/logs/streams/resource/{resourceId}` (GET, PUT, DELETE; body `setting`, `endpoint`, `token`).
  - **bex at `2e21afd198`:**
    - [ADR018 § Logs](../../../../docs/ADR018/logs.md) "Log streams (external drains)" is `—`, "External log-drain integration — non-goal", with no reason and no user sign-off.
    - [render-operation-omissions.md](../../../../docs/ADR018/render-operation-omissions.md) "External telemetry streams" says "not implemented". No route serves `/logs/streams`.
    - w3-routine/003 was closed unbuilt on 2026-07-13 only because of the DO_NOT_DO entry.
    - The logs already exist per workspace: `deploy/gitops/base/log-shipper.yaml` (Alloy into Loki, labelled by namespace, app, type and level), and `lego/backend/internal/logs/service.go` already tails Loki live for `/v1/logs/subscribe`.
- **User decision (2026-12-10):** the proposal named filing it as the decision to reopen `.pm/DO_NOT_DO.md`'s "External log/metric drains" entry. The user asked to verify the items and file them if valid. The verification passed (Render offers both features, bex has no recorded user decision against them, nothing on the board duplicates them, and bex's Loki and Prometheus hold the data), and the filing commit amends DO_NOT_DO.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first). AGENTS.md: a divergence stands only with the user's sign-off in its ADR018 section file.
- **Expected outcome:** a team that ships its Render logs to Papertrail, Better Stack, New Relic or its own syslog keeps doing so on bex, on any plan, without running an agent in its services.
- **Why now:** Log streams are on every Render plan, Hobby included, so every migrating team that uses one hits this gap. [m1003](../../done/m1003/README.md) (metrics stream), [m1004](../../done/m1004/README.md) (the dashboard page, where Render's docs configure both) and [m1005](../../done/m1005/README.md) (Datadog and Loggly over HTTPS) build on this milestone's settings store and forwarder.
- **Security:** the forwarder sends tenant data to endpoints tenants choose.
  - It runs apart from bex-api, in its own namespace, with egress to the public internet only, and checks each resolved address when it dials (t004).
  - It reads each workspace's lines by that workspace's own labels, so lines never cross workspaces.
  - Tokens are encrypted at rest and never returned.
  - Changing a stream needs Admin, as Render's dashboard does. t002 checks the role against Render.
- **Render parity task included (t007):** the change is customer-facing on REST and GraphQL, and on the logs a customer receives.

## Decision record 2026-12-28: the receiver runs in `bex-canary`

- **Affected:** t006 and t010.
- **Source:** decided by the `/loopx w6` orchestrator on 2026-12-28 under the user's delegation of that day ("you make best decisions for the platform based on bex and render"). It is not the user's own choice on this item.
- **Choice:** a worker builds the TLS syslog receiver in `bex-canary`, behind the existing edge on port 443, and removes it the same day. Production may send that workspace's own lines to it.
- **Rationale:** the walk needs a public name with a trusted certificate, and `*.onbex.co` already has both. It takes no purchase, account, DNS change, certificate or open port. `bex-canary` is on Scale, so `send` can be walked too.
- **Render:** sends to any TLS syslog endpoint the customer names, so the receiver stands in for a customer's.
- **Remaining gates:** none. The steps and limits are in [t006](t006.md), § Unblock record 2026-12-28.
- **Outcome 2026-12-29:** the edge cannot carry the receiver on 443, since its wildcard HTTPS router for `*.onbex.co` comes before any TCP route. What else the walk proved, the bug it found and the two receivers that would work are in [t006](t006.md), § Walk 2026-12-29 and § Gate 2026-12-29.
