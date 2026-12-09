# w2 · m879 — GraphQL errors' `extensions.code` is Render's HTTP status

**Worker:** worker2 **Goal:** A client built against Render's dashboard API tells bex's forbidden, not found, rate-limited and unavailable GraphQL errors apart by `extensions.code`, as it does Render's, while bex's dashboard and mobile app show every refusal as they do today. **Status:** blocked (t001, t002 done; t003 waits for the owner's mobile release)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [`t001`](done/t001.md) | The dashboard reads a GraphQL error's code from `errorCode` — **DONE** | 1h | — |
| [`t002`](done/t002.md) | The mobile app reads a GraphQL error's code from `errorCode` — **DONE** | 45m | — |
| [`t003`](t003.md) | A released mobile build reads `errorCode` | 15m | `t002` |
| [`t004`](t004.md) | bex-api answers `extensions.code` as the error's HTTP status | 2h | `t001`, `t003` |
| [`t005`](t005.md) | Render parity | 45m | `t004` |
| [`t006`](t006.md) | Simplify | 20m | `t005` |
| [`t007`](t007.md) | Test coverage | 40m | `t005` |
| [`t008`](t008.md) | Closeout | 15m | `t006`, `t007` |

## Definition of done

On production, a forbidden GraphQL read answers `extensions.code: 403` with `errorCode: "FORBIDDEN"`, a missing one `404` with `"NOT_FOUND"`, and a rate-limited request `429` with `"rate_limited"`; every other coded GraphQL error answers its `core.ErrorStatus` status under `code` and its string under `errorCode`. bex's dashboard and the released mobile app show each refusal as before (join hint, not found, plan limit, invite states, throttling), with tests on both sides. REST bodies and MCP text are unchanged. ADR018 § API contract records `code` as matching Render.

## Source + Goal linkage

- **Source.** [w2/094](../../done/094.md), found by [w2/087](../../done/087.md)'s Render parity check on 2026-12-08 and promoted by `/loopx w2` on 2026-12-09. Render's evidence: its public dashboard bundle (`errors-DdfrP68_.js`, read without sign-in on 2026-12-08), recorded in [ADR018 § API contract](../../../../docs/ADR018/api-contract.md) and [resource-not-found.md](../../../../docs/render-artifacts/resource-not-found.md).
- **Goal linkage.** [Render parity first](../../../../docs/ADR008-vision.md#render-parity-first) for the GraphQL error shape. Render parity is included: the change is on GraphQL and the dashboard and mobile app read it.
- **Expected outcome.** `extensions.code` is a number on every coded GraphQL error, as on Render, and `errorCode` carries the string bex's own clients read.
- **Why now.** w2/087 added `errorCode` beside `code`, so the clients can move to it first. Installed mobile builds (`bex-mobile/v0.3.1`, 2026-10-06, TestFlight and the Play internal track) read the string from `code`, so the server change waits for a mobile release that reads `errorCode`; the dashboard ships with bex and only needs to move first.

## Parked 2026-12-09

- **Shipped:** t001 in `98aa972352` (the dashboard reads the code from `errorCode` through `graphQLErrorCode`; ESLint refuses a direct `extensions.code` read) and t002 in `bf75b4b705` (the mobile classifiers read `errorCode` first). Both read today's string `code` and Render's shape alike, so nothing changes until t004.
- **Gate (t003):** no `bex-mobile/*` tag contains `bf75b4b705` (`git tag --contains bf75b4b705 -l 'bex-mobile/*'` is empty; the newest is `v0.3.1`, 2026-10-06), and a worker does not cut a mobile release unasked. The owner runs `/release mobile` from a commit containing `cf3d61dbb0`, not only `bf75b4b705`: w2/095 respelled the payment refusal's `errorCode` (`payment_info_required`) and moved the mobile cron screen's reader with it, so a build between the two misreads it. Then t003 names the tag and its green `release (bex mobile)` run, and t004 to t008 follow in order.
- **Partly done:** t007's dashboard and mobile halves (see t007).
