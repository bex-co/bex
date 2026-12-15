# w1 · m1124 — A Free web service spins down after 15 minutes without traffic on every surface, as on Render

**Worker:** worker1 **Goal:** no surface lets a caller change a Free web service's spin-down window: it is Render's fixed 15 minutes, the Settings page has no Idle timeout row, and no production service keeps a longer window. **Status:** blocked (t001, t002, t004–t006, t008 and t009 done in `04c26564f8`; t003's production check and t007's walk wait until production's pin carries that commit, then t010 closes out)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Count production Free web services with a positive `idleTTLSeconds`, read-only and hashed — **DONE** | 30m | — |
| [t002](done/t002.md) | bex-api refuses a positive `idleTTLSeconds` on REST, GraphQL and MCP; `0` stays accepted — **DONE** | 45m | t001 |
| [t003](t003.md) | Reset stored positive windows to `0`, with one audit row per service | 1h | t002 |
| [t004](done/t004.md) | Render-shaped REST and MCP bodies drop `idleTTLSeconds`; GraphQL `setIdleTimeout` and the field are deprecated — **DONE** | 45m | t002 |
| [t005](done/t005.md) | Settings drops the Idle timeout row and its loading-frame row — **DONE** | 30m | t004 |
| [t006](done/t006.md) | ADR018 records the Free spin-down window, and the `free` docs-pages row points at it — **DONE** | 20m | t005 |
| [t007](t007.md) | Render parity | 20m | t006 |
| [t008](done/t008.md) | Simplify — **DONE** | 15m | t007 |
| [t009](done/t009.md) | Test coverage — **DONE** | 30m | t007 |
| [t010](t010.md) | Closeout | 10m | t008, t009 |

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
  - [w1/m4.5](../../done/m4.5/README.md) (2026-07-09) shipped it as a "deliberate bex extension … recorded as divergences, not parity", but no ADR018 section file records it or the user's sign-off (`docs/ADR018/bex-ahead-of-render.md` has no entry). [w6/m116](../../../w6/done/m116/README.md) fixed `0` to mean the 15-minute default; [w34-routine/085](../../../w34-routine/done/085.md) limited it to Free web services.
- **Recommendation recorded in place of an open decision (not a user decision):** retire the setting, under [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first): a divergence stands only with the user's sign-off in ADR018, and none exists. The alternative, keeping the window as a recorded "bex ahead of Render" feature, needs the user's sign-off in `docs/ADR018/bex-ahead-of-render.md`; if the user gives it before t002 ships, this milestone becomes t006's row alone.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first); the Free tier's cost model ([ADR030](../../../../docs/ADR030-pricing.md)) assumes a Free service sleeps after 15 idle minutes.
- **Expected outcome:** a Free web service behaves as Render's does on every surface, and no Free service holds compute for up to a week without traffic.
- **Why now:** it is a customer-facing divergence with no sign-off, open to every Free service on four surfaces, and the Settings page is being reworked by [w1/m1125](../../m1125/README.md)–[w1/m1128](../../m1128/README.md).
- **Render parity:** included: REST, GraphQL, MCP and the dashboard change.
