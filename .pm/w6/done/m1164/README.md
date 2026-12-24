# w6 · m1164 — A REST list takes `limit=0` as Render's does

**Worker:** worker6 **Goal:** every list Render answers a zero `limit` on answers it on bex too, with Render's answer for that list: `[]` on services and the audit logs, and every row on the others (a service's events up to 1000). The same zero reads the same on GraphQL and MCP. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | The gate admits a zero by a per-list table, and services and the audit logs answer it `[]` — **DONE** | 1h30m | — |
| [t002](done/t002.md) | A service's deploys answer a zero with every row, and its events with every row up to 1000 — **DONE** | 1h30m | t001 |
| [t003](done/t003.md) | A service's env vars, secret files, custom domains, jobs, routes and headers, and a build source's, answer every row — **DONE** | 1h30m | t001 |
| [t004](done/t004.md) | The workspace's own lists answer a zero with every row — **DONE** | 2h | t001 |
| [t005](done/t005.md) | `/logs/subscribe?limit=0` upgrades as Render's does — **DONE** | 45m | t001 |
| [t006](done/t006.md) | Render parity — **DONE** | 45m | t002, t003, t004, t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 20m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 45m | t006 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t007, t008 |

Total: **9 tasks, about 9h15m**.

## Definition of done

- Each pinned list Render takes a zero on answers `GET …?limit=0` with 200 and Render's answer for it, through the composed server: `[]` on `list-services`, `list-owner-audit-logs` and `list-organization-audit-logs`; every row, in the order the paged reads give them, on every other list t001's table names, and on `list-events` the first 1000 rows, with a row's `cursor` continuing to the next 1000. A `cursor` beside the zero reads from it the same way.
- `-0`, `00` and `+0` answer as `0` does, and a malformed `cursor` beside a zero is still refused first.
- The lists Render refuses a zero on keep their sentences: `/logs` and `/logs/values` `limit must be greater than 0`; the sandbox, execution and group lists `invalid limit: must be at least 1`; the sandbox image and snapshot lists `invalid limit "0": must be between 1 and 100`.
- `GET /v1/logs/subscribe?limit=0` goes on to the upgrade (426 without one), as Render's does, and serves t005's recorded backlog.
- GraphQL and MCP answer a zero `limit` as REST's list does on every list with a twin (`TestListFiltersMeanTheSameOnEverySurface` holds the census to t001's table, not to a blanket refusal).
- A test through the composed server pins each list's answer to `limit=0` against the read below, and fails with the change reverted.
- [ADR018 api-contract.md](../../../../docs/ADR018/api-contract.md) row "List `limit` refusals" is ✅ on REST, its **Open** line is gone, and the read and the rule are recorded.
- Amended 2026-12-24, under t002's allowance (a store read that needs a bound takes one of at least 1000): the histories that grow with use, a service's deploys and jobs, a build source's builds, a blueprint's syncs and a webhook's deliveries, read their first 1000 rows under a zero, as a service's events do, rather than every row; the cursor continues from the 1000th. Render's read showed every row up to 503, so no answer it gave differs.

## Render's answers, as the promoting worker read them

Read 2026-12-24, live and read-only, with the reference account's Render CLI login (`api.render.com/v1`). "Total" is the number of rows paging with `limit=100` reached; "default" the unpaged answer.

- **`[]`.** `GET /services` (46 services, default 20) answers `limit=0` with `[]`, and `-0` too. An owner's `/audit-logs` (81 rows, default 20) answers `[]`. The organization audit logs answer this plan `audit logs not available for this plan` whatever the limit, so they could not be read; t001 gives them the owner list's rule.
- **Every row.** A web service's `/deploys` answers `limit=0` with all 409 of its deploys in the paged order, and `limit=0&cursor=<the 100th>` the 309 after it; `limit=00` answers the 409 as well. Its `/env-vars` (30, default 20) answers all 30, `/jobs` (64) all 64, and another web service's `/custom-domains` (28) all 28. Nothing the account holds tells whether every row is capped past 409.
- **Every row up to 1000.** A web service's `/events` (1,864 events, default 20) answers `limit=0` with its first 1000 events, the same 1000 the paged reads give first, and `limit=0&cursor=<the 1000th>` answers the other 864. Render's 2026-12-23 read of another service answered all 837 of its events.
- **Their rows, too few to tell.** `/owners` (2), `/postgres` (3), `/projects` (4), and each project's `/environments` (1) answer `limit=0` with their rows, so they are not services' `[]`. Below 20 they cannot tell every row from the default page. `/maintenance`, which declares no `limit`, answers its 14 rows.
- **Nothing to read.** Key Value, `/redis`, env groups, blueprints, disks, registry credentials, webhooks, notification overrides, build sources, workflows, workflow versions and the log stream list hold no rows on the account, and so do every service's secret files and every static site's headers; one static site holds one route. They answer 200 `[]` to a zero. Blueprint syncs, webhook events and a build source's builds, env vars and secret files have no parent to read. t001's table gives each of them the every-row rule, the rule of every list here with more than 20 rows except services and the audit logs, and the worker reports that in `decisions:`.
- **Refused.** `/tasks` and `/flows` answer a zero with 400 `definition page limit must be positive`, and `/task-runs` and `/flow-runs` with `limit must be greater than 0`. Their other values answer the sentences every list does (`invalid limit: negative`, `invalid limit: too large`, `invalid limit: "abc"`). bex serves none of these four (they are omissions in `render_list_paging_test.go`), so they are recorded here and are not this milestone's work. `/logs`, `/logs/values` and the sandbox lists refuse a zero as w6/361 read.
- **Order.** `limit=0&cursor=x` answers `invalid cursor: "x"` on `/services` and `/owners`, so a malformed cursor is judged before the zero; that is [w6/376](../../376.md)'s.
- **The tail (t005's read, 2026-12-24).** A WebSocket opened on `/logs/subscribe` for a web service that logs every few seconds received the 100 lines stamped before it opened, about four minutes of them, and then the live lines, under `limit=0`, `1`, `5`, `50` and `100` and with no limit alike (100 or 101 lines before the open each time, the 101st a live line stamped just before it). A plain GET answers 426 `failed to upgrade http connection to websocket`, with or without the zero. So a zero reads as any limit does: the backlog does not follow it. bex's gate reads a zero there as an absent limit (`admitLogReadValues`), which serves what no limit serves. bex's Render-transport tail serves no backlog at all (w8/288), a difference this milestone does not change and files as its own note.
- **The re-read (t006, 2026-12-24).** A second web service's `/deploys` answered `limit=0` with all 503 of its deploys, the total paging with `limit=100` reached, and its `/events` with 1000; the first service's answered its 192 deploys and 837 events, all of them. `/services` answered `[]`.

## Source + Goal linkage

- **Source:** inbox note [w6/375](../375.md), filed by the w6/361 worker on 2026-12-23. `/loopx w6` promoted it on 2026-12-24 after the read above: Render's zero is per list, `[]` on two families and every row on the rest, with events capped at 1000. bex refuses it on every list (`renderLimitRefusal`, `lego/backend/internal/api/render_openapi.go`; the pinned schema's `minimum: 1`), and its handlers would clamp an admitted zero to a page of one (`core.PageParams`, `core.PageLimit`) or read it as absent (`core.PageLimitOrDefault`, `core.PageLimitOrAbsent`). Serving it touches about 20 handlers and their GraphQL and MCP twins.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)). bex-api's REST surface is Render's API ([ADR006](../../../../docs/ADR006-bex-api.md)), and a client that sends a zero reads a 400 on bex where Render answers 200.
- **Expected outcome:** a client written against Render's API, the Render CLI, an SDK or a script that sends `limit=0`, reads the same rows from bex as from Render.
- **Why now:** w6/361 put every other `limit` refusal in Render's words and left the zero as the last open line of the ADR018 row. Render parity is included because the change touches REST, GraphQL and MCP; the dashboard and the mobile app never send a zero.
