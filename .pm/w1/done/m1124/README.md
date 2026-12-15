# w1 · m1124 — A Free web service spins down after 15 minutes without traffic on every surface, as on Render

**Worker:** worker1 **Goal:** no surface lets a caller change a Free web service's spin-down window: it is Render's fixed 15 minutes, the Settings page has no Idle timeout row, and no production service keeps a longer window. **Status:** done (2026-12-15: t001, t002, t004–t006, t008 and t009 shipped in `04c26564f8`; t003, t007 and t010 checked it on production pin `8332ebf9be91`)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Count production Free web services with a positive `idleTTLSeconds`, read-only and hashed — **DONE** | 30m | — |
| [t002](done/t002.md) | bex-api refuses a positive `idleTTLSeconds` on REST, GraphQL and MCP; `0` stays accepted — **DONE** | 45m | t001 |
| [t003](done/t003.md) | Reset stored positive windows to `0`, with one audit row per service — **DONE** | 1h | t002 |
| [t004](done/t004.md) | Render-shaped REST and MCP bodies drop `idleTTLSeconds`; GraphQL `setIdleTimeout` and the field are deprecated — **DONE** | 45m | t002 |
| [t005](done/t005.md) | Settings drops the Idle timeout row and its loading-frame row — **DONE** | 30m | t004 |
| [t006](done/t006.md) | ADR018 records the Free spin-down window, and the `free` docs-pages row points at it — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Render parity — **DONE** | 20m | t006 |
| [t008](done/t008.md) | Simplify — **DONE** | 15m | t007 |
| [t009](done/t009.md) | Test coverage — **DONE** | 30m | t007 |
| [t010](done/t010.md) | Closeout — **DONE** | 10m | t008, t009 |

Total: **10 tasks, about 5h05m**.

## Definition of done

1. REST `PATCH /v1/services/{id}`, GraphQL `setIdleTimeout` and MCP `update_service` refuse a positive `idleTTLSeconds` with the same 400 and accept `0`; no Render-shaped REST or MCP body carries the field.
2. On production, no App has a positive `idleTTLSeconds`, and each service the reset changed has one audit row for it.
3. A Free web service's Settings → General has no Idle timeout row, in all eight locales, and its loading frame matches the page at 1440 and 390 px.
4. On production, a disposable Free web service in `bex-canary` spins down 15 minutes after its last request.
5. ADR018 § Services & lifecycle has the Free spin-down row.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w1` (2026-12-14: a service's Settings page), verified against Render's bundle and docs and bex's `main` at `39c9e63788`, filed by `/pmx them to w1`. Item 1.
- **Evidence (2026-12-14):**
  - Render: "Render spins down a Free web service that goes 15 minutes without receiving any inbound traffic" ([render.com/docs/free](https://render.com/docs/free) § Spinning down on idle). Render's API, Blueprint spec and dashboard bundle have no field or control for it.
  - bex: `SetIdleTTL` accepts up to `MaxIdleTTLSeconds` = 7 days (`lego/backend/internal/apps/service.go:6242-6247`) on REST `PATCH` (`idleTTLSeconds`, top level and `serviceDetails`), GraphQL `setIdleTimeout`, MCP `update_service` and the Settings Idle timeout row (presets up to 2 h). The code calls it a "bex extension".
  - [w1/m4.5](../m4.5/README.md) (2026-07-09) shipped it as a "deliberate bex extension … recorded as divergences, not parity", but no ADR018 section file records it or the user's sign-off (`docs/ADR018/bex-ahead-of-render.md` has no entry). [w6/m116](../../../w6/done/m116/README.md) fixed `0` to mean the 15-minute default; [w34-routine/085](../../../w34-routine/done/085.md) limited it to Free web services.
- **Recommendation recorded in place of an open decision (not a user decision):** retire the setting, under [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first): a divergence stands only with the user's sign-off in ADR018, and none exists. The alternative, keeping the window as a recorded "bex ahead of Render" feature, needs the user's sign-off in `docs/ADR018/bex-ahead-of-render.md`; if the user gives it before t002 ships, this milestone becomes t006's row alone.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first); the Free tier's cost model ([ADR030](../../../../docs/ADR030-pricing.md)) assumes a Free service sleeps after 15 idle minutes.
- **Expected outcome:** a Free web service behaves as Render's does on every surface, and no Free service holds compute for up to a week without traffic.
- **Why now:** it is a customer-facing divergence with no sign-off, open to every Free service on four surfaces, and the Settings page is being reworked by [w1/m1125](../../blocked/m1125/README.md)–[w1/m1128](../../m1128/README.md).
- **Render parity:** included: REST, GraphQL, MCP and the dashboard change.

## Unblocked 2026-12-15 (`/loopx w1`)

- **Affected:** t003, t007 and t010. **Source:** verified evidence. The gate cleared by itself: production's newest pin `24477b2f38` (`chore(deploy): pin platform images to 8332ebf9be91`, 03:11Z) carries `04c26564f8` (`git merge-base --is-ancestor 04c26564f8 8332ebf9be91` holds), and production's `bex-system/bex-api` (2 replicas) and `bex-controller-manager` run that pin's `bex-operator@sha256:82f2faa1…`, and the dashboard its `bex-dashboard@sha256:5db92efd…`.
- **Next:** t003 re-runs t001's read-only count and checks the reset's audit rows; t007 walks DoD 1, 3 and 4 on production as the QA user in `bex-canary`; then t010 closes the milestone.

## Closed 2026-12-15 (`/loopx w1`)

Every item of the definition of done holds. Production pin `8332ebf9be91` carries `04c26564f8`, and production's `bex-api`, `bex-controller-manager` and dashboard run that pin's images.

1. **Every surface refuses a window.** On production, REST `PATCH /v1/services/{id}` (900 at the top level, 3600 under `serviceDetails`, 604800 in a dry run), GraphQL `setIdleTimeout` (900 and 604800) and MCP `update_service` (3600) answered the same message, "bad request: idleTTLSeconds must be 0: a free web service spins down after 15 minutes without inbound traffic, as on Render, and the window cannot be changed", and each accepted `0`. REST `GET` and the list, and MCP `get_service`, `list_services` and `update_service`'s result carry no `idleTTLSeconds` ([t007](done/t007.md)). `TestIdleTTLRefusalIsTheSameOnRESTGraphQLAndMCP` and `TestIdleTTLIsFixedOnEveryServiceTypeAndPlan` pin it ([t009](done/t009.md)).
2. **No stored window.** On production, read-only: 0 of 42 `apps` rows and 0 of 43 App CRs have a positive `idleTTLSeconds`. The reset changed no service, so there is no `idle-ttl-reset` audit row and no `spin-down window reset` log line ([t003](done/t003.md)).
3. **Settings → General.** In all eight locales at 1440 and 390 px, a Free web service's General card has four rows and no Idle timeout row, and the loading frame drawn once the service is known matches it row for row and in height ([t007](done/t007.md)). The frame drawn before the service has loaded still lacks the Data center row, which predates this milestone: [w1/284](../../284.md).
4. **Spin-down.** A disposable Free web service in `bex-canary` got one request at 04:16:07Z and was spun down at 04:32:00Z with `service_hibernated` and `idle ≥900s on free tier`: 900 s after the operator's traffic read placed the request at the end of its one-minute counter window, 04:17:00Z ([t007](done/t007.md)).
5. **ADR018.** [ADR018 § Services & lifecycle](../../../../docs/ADR018/services-lifecycle.md) has the Free web service spin-down window row, now with this walk.
