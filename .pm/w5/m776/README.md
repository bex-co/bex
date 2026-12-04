# w5 · m776 — Suspenders work as a set, and REST suspend and resume answer as Render's API does

**Worker:** worker5 **Goal:** a service's suspension is held by a set of suspenders that `suspenders` lists in full on REST, GraphQL and MCP; a user's hold survives the platform lifting its own; REST suspend answers 200 when `user` already holds it and 202 otherwise; REST resume answers 400 unless `user` is a suspender, and with `user` plus `billing` accepts the call while the service stays suspended, as Render's API does. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Store a user's suspension apart from the platform's holds, migrating today's suspensions | 1h | — |
| [t002](t002.md) | `suspenders` lists every holder on REST, GraphQL and MCP | 30m | t001 |
| [t003](t003.md) | Suspend adds `user` beside a platform hold and answers 200 when `user` already holds it | 1h | t002 |
| [t004](t004.md) | REST resume answers 400 unless `user` holds a suspension, and leaves `billing` in place | 1h | t003 |
| [t005](t005.md) | The dashboard's banner and bulk actions read the whole set | 45m | t004 |
| [t006](t006.md) | One `suspender_added` / `suspender_removed` event per holder that changes, none for a call that changes nothing | 30m | t004 |
| [t007](t007.md) | Production check | 30m | t005, t006 |
| [t008](t008.md) | Render parity | 20m | t007 |
| [t009](t009.md) | Simplify | 15m | t008 |
| [t010](t010.md) | Test coverage | 30m | t008, t009 |
| [t011](t011.md) | Closeout | 10m | t010 |

Total: **11 tasks, about 6h30m**.

## Definition of done

1. A user-suspended service that the platform also suspended stays suspended after the platform lifts its hold (month turn, upgrade, payment).
2. `suspenders` lists every holder on REST, GraphQL and MCP.
3. On production REST: suspend 202 then 200; resume of a running service 400; crash-loop-only 400; user 202; user + billing 202 and still suspended.
4. GraphQL and the dashboard still resume a crash-looped service; the banner and bulk actions read the whole set.
5. One event per holder change, none for a no-op.
6. `cd lego/backend && go test ./...`, `make lint` and `dashboard` `yarn test` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w5` (2026-12-04, item 4), verified the same day against `render-oss/render-mcp-server@e293e857` (#291, 2026-12-03): its commit message and `resumeBlocked` comment describe Render's REST suspend and resume, as read from Render's API source `f9b84d6ff5` (not observed live). bex: `core.SuspendersFor` (`lego/backend/internal/core/base.go:425`) returns one suspender; `apps/rest.go:1050-1051` always answer 202; `apps/service.go:6541` treats a no-op as 202; `apps/free_hours.go:146` `resumeFromBilling` clears the bool a user's suspension shares.
- **Goal linkage:** [ADR008 § Render parity first](../../../docs/ADR008-vision.md#render-parity-first).
- **Expected outcome:** a user who suspends a service keeps it suspended until they resume it, whatever the platform does; REST clients written against Render see Render's codes.
- **Why now:** #291 made Render's API semantics public on 2026-12-03; `w5/m774`'s MCP refusals read the same set; [w31/075](../../w31/075.md) (duplicate events) is the same code path.
- **Recommendations recorded (not user decisions):** the user hold is stored as a marker beside the platform markers with `spec.suspended` as the effective flag; GraphQL and the dashboard keep resuming a crash-looped service because Render's dashboard does (its MCP explanation says the user resumes it there). Keeping REST's crash-loop resume, which bex allows today, would be a divergence needing the user's sign-off in ADR018; these tasks follow Render (ADR008 Render parity first).
- **Render parity:** included (t008): REST, GraphQL, MCP and the dashboard.
