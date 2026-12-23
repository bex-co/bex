# w22 · m1217 — The Postgres and Key Value SNI proxies share their admission, startup and watcher code

**Worker:** worker22 **Goal:** a fix to how a connection is admitted, or to how a proxy starts and tracks its routes, is made once and covers both public database front doors. **Status:** todo (t001–t005 done)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | One shared connection admission — **DONE** | 60m | — |
| [t002](done/t002.md) | One shared startup — **DONE** | 50m | t001 |
| [t003](done/t003.md) | One shared watcher and route health, with the domain normalized once — **DONE** | 50m | t001 |
| [t004](done/t004.md) | Simplify — **DONE** | 15m | t002, t003 |
| [t005](done/t005.md) | Test coverage — **DONE** | 30m | t002, t003 |
| [t006](t006.md) | Closeout | 10m | t004, t005 |

Total: **6 tasks, ~3h35m**.

## Definition of done

1. Admission, startup configuration, the watcher and domain normalization each exist once, in `internal/sniproxy`.
2. One admission test table runs against both proxies, and breaking the shared code fails for both.
3. Both proxies' existing suites pass with no changed assertion, and rejection metrics, log lines, environment names and defaults are unchanged.
4. The change ships in one push, so each DaemonSet rolls once, and both proxies serve external clients on production afterwards.

## What the measurement found (2026-12-22)

- Over 120 days, 28 commits changed the two `main.go` files, and 13 of them had to change both.
- This is the deferred [w1/059](../../w1/done/059.md). Its trigger in [FUTURE-MAYBE](../../FUTURE-MAYBE.md), a second drift bug of the same class, was met by PR #226 (`8df9fdcadb`).
- Never merge: pg's SSLRequest negotiation and hostname index, or Key Value's regional routing and refusal port.
- Risk: this is the unauthenticated path of two public front doors, so extract without reordering.

## Source + Goal linkage

- **Source:** `/pm-brainstorm quality improvement and simplification for ./lego` 2026-12-22, item 4, measured at `55909f43db` and re-measured at `1507067955`, filed at the user's request (`/pm them to w22`)
- **Goal linkage:** reliable external connections to Postgres and Key Value ([ADR008](../../../docs/ADR008-vision.md)).
- **Expected outcome:** an admission fix covers both proxies in one change.
- **Why now:** the deferral's own trigger is met, and nearly half of the changes to these files are still made twice.
- **Render parity:** omitted: no REST, GraphQL, MCP or dashboard surface changes, and what a database client reads stays the same.
