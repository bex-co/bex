# w22 · m1217 — The Postgres and Key Value SNI proxies share their admission, startup and watcher code

**Worker:** worker22 **Goal:** a fix to how a connection is admitted, or to how a proxy starts and tracks its routes, is made once and covers both public database front doors. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | One shared connection admission — **DONE** | 60m | — |
| [t002](done/t002.md) | One shared startup — **DONE** | 50m | t001 |
| [t003](done/t003.md) | One shared watcher and route health, with the domain normalized once — **DONE** | 50m | t001 |
| [t004](done/t004.md) | Simplify — **DONE** | 15m | t002, t003 |
| [t005](done/t005.md) | Test coverage — **DONE** | 30m | t002, t003 |
| [t006](done/t006.md) | Closeout — **DONE** | 10m | t004, t005 |

Total: **6 tasks, ~3h35m**.

## Definition of done

1. Admission, startup configuration, the watcher and domain normalization each exist once, in `internal/sniproxy`.
2. One admission test table runs against both proxies, and breaking the shared code fails for both.
3. Both proxies' existing suites pass with no changed assertion, and rejection metrics, log lines, environment names and defaults are unchanged.
4. The change ships in one push, so each DaemonSet rolls once, and both proxies serve external clients on production afterwards.

## What the measurement found (2026-12-22)

- Over 120 days, 28 commits changed the two `main.go` files, and 13 of them had to change both.
- This is the deferred [w1/059](../../../w1/done/059.md). Its trigger in [FUTURE-MAYBE](../../../FUTURE-MAYBE.md), a second drift bug of the same class, was met by PR #226 (`8df9fdcadb`).
- Never merge: pg's SSLRequest negotiation and hostname index, or Key Value's regional routing and refusal port.
- Risk: this is the unauthenticated path of two public front doors, so extract without reordering.

## Source + Goal linkage

- **Source:** `/pm-brainstorm quality improvement and simplification for ./lego` 2026-12-22, item 4, measured at `55909f43db` and re-measured at `1507067955`, filed at the user's request (`/pm them to w22`)
- **Goal linkage:** reliable external connections to Postgres and Key Value ([ADR008](../../../../docs/ADR008-vision.md)).
- **Expected outcome:** an admission fix covers both proxies in one change.
- **Why now:** the deferral's own trigger is met, and nearly half of the changes to these files are still made twice.
- **Render parity:** omitted: no REST, GraphQL, MCP or dashboard surface changes, and what a database client reads stays the same.

## Park (2026-12-22)

- **Shipped:** `226c23341e`, one push carrying both proxies' change, so each DaemonSet rolls once. Points 1 to 3 of the definition of done hold, with the evidence in [t005](done/t005.md).
- **Gate:** pin must carry `226c23341e`. Point 4 is a production check, and production runs no pin that carries it yet.
- **Then:** confirm that both `bex-pg-sni-proxy` and `bex-kv-sni-proxy` run images built from a pin carrying it, every pod Ready; that `bex_pg_proxy_healthy` and `bex_kv_proxy_healthy` read 1 on every pod; and that `bex_*_proxy_connections_rejected_total` shows no reason it did not show before the roll. Then connect from outside the cluster through each proxy: `psql` with `sslmode=require` to a bex-canary Postgres, and `valkey-cli --tls` to a bex-canary Key Value. Free plans cost nothing, so create each as a disposable fixture if bex-canary has none, and delete it once the check is done. Then t006 closes the milestone.

## Gate cleared and live check (2026-12-23)

- **Unblock (verified finding, `/pm unblock`):** pin `a55a8a10e691` (`7e820ba141`, 14:09Z) carries `226c23341e` (`git merge-base --is-ancestor`). Its image `bex-operator@sha256:ba6e5399685d…` is what both DaemonSets now run: `bex-kv-sni-proxy` rolled once to revision 4 at 14:13:06Z and `bex-pg-sni-proxy` once to revision 5 at 14:13:07Z. All six pods (three each) report that digest as their `imageID`, Ready, 0 restarts, containers started 14:13:23Z–14:13:55Z, each logging `routes loaded, accepting clients`. Checks below count from 14:13:55Z.
- **Gauges:** `bex_pg_proxy_healthy` and `bex_kv_proxy_healthy` read 1 on every pod, from each pod's own `/metrics` (kubectl port-forward) and in Prometheus.
- **Rejection reasons:** before the roll Prometheus held `tls_required` and `no_sni` for Postgres and `allowlist` for Key Value. From the roll to 14:26Z the only reason counted is one `tls_required`, from this walk's own plaintext `psql`. No `global`, `source`, `handshake` or `resource` reason appeared. Every `no route for SNI` / `no allowed route` line names a hostname with no Database or KeyValue behind it, or a domain other than `db.bex.co` / `kv.bex.co`.
- **External clients, from outside the cluster:** in bex-canary, a free Postgres `dpg-dclthjiporjs738cpr60` (disposable) and a free Key Value `red-dclthjkqga6c739q36tg` (disposable), oregon, each allowlisting only the walk's own /32, so a connection also proves the PROXY-protocol source reached the allowlist. `psql` with `sslmode=require` and with `verify-full` (system roots) connected over TLSv1.3 to Postgres 16.16; `sslmode=disable` got `FATAL: SSL/TLS required`. `redis-cli --tls` to `oregon-keyvalue.kv.bex.co:6379` answered `PING` with `PONG` and `INFO server` with Valkey 8.1.9; the per-store SNI `red-dclthjkqga6c739q36tg.kv.bex.co` also answered `PONG`; plaintext was closed. Egress bytes were metered for both. Clients: `psql` 18.6 and `redis-cli` 8.10.3 (`valkey-cli` is not installed here; it speaks the same protocol).
- **Fixtures:** both created 14:21:02Z, deleted 14:25:11Z (about 4 minutes) and checked `404`, plan free, list-price total $0. The walk's API key was revoked and its session logged out.
- **Definition of done:** points 1 to 3 hold as recorded in [t005](done/t005.md) (the one later change to these paths, `1fe7de4357`, touched only tests and is in the pin). Point 4 holds: one roll per DaemonSet, and both proxies serve external clients. t006 closes the milestone.
