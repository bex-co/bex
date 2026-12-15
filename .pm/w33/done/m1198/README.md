# w33 · m1198 — Follow Blueprint syncs started in another browser or by a push

**Worker:** worker33 **Goal:** A person watching Syncs or a waiting review sees work started elsewhere as it happens, including the outcome of each action. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Signal committed Blueprint sync changes — **DONE** | 40m | — |
| [t002](done/t002.md) | Route changes to watchers on each API instance — **DONE** | 45m | t001 |
| [t003](done/t003.md) | Deliver scoped live updates using existing Blueprint reads — **DONE** | 50m | t002 |
| [t004](done/t004.md) | Update open Syncs history without breaking older pages — **DONE** | 40m | t003 |
| [t005](done/t005.md) | Follow approval and each action to completion in the open review — **DONE** | 40m | t003 |
| [t006](done/t006.md) | Recover the view after missed changes and time-based expiry — **DONE** | 40m | t004, t005 |
| [t007](done/t007.md) | Render parity — **DONE** | 25m | t006 |
| [t008](done/t008.md) | Simplify — **DONE** | 15m | t007 |
| [t009](done/t009.md) | Test coverage — **DONE** | 50m | t007 |
| [t010](done/t010.md) | Closeout — **DONE** | 10m | t008, t009 |

10 tasks, about 5h55m including 4h15m of implementation.

## Definition of done

- With normal poll timers held in a controlled two-client check, a sync started elsewhere appears once at the top of an open Syncs list. A waiting plan that starts running retains its identity. Loading older pages still reaches every prior sync in order.
- The open review follows a remote approval through action changes to success or failure, including a failure after partial progress. A replaced or expired plan loses Approve and follows the existing unavailable state. Terminal detail views stop subscribing.
- After a dropped connection, hidden tab, missed event or API instance change, the visible page converges to the authorized stored state without duplicate cards, lost pages or a stale approval. Expiry works even without a database write.
- The dashboard continues to include its waiting plan. Public REST and MCP history retain their existing filters and cursors. No new notification exposes another Blueprint’s activity.

## Source + Goal linkage

- **Source:** Blueprint sync review, item 3, 2026-12-14. Independently checked against bex `29aeec6e94` and [Render’s public dashboard](https://dashboard.render.com/) bundle `index-DIMk472h.js` (SHA-256 prefix `05b1d24956d26063`). [Render’s Syncs and sync detail behavior](../../../../docs/render-artifacts/blueprint-pages.md#L75) is visible in `TF` (prepend unseen execution IDs) and `CF` (subscribe to a nonterminal execution’s state and action states) in the current bundle. [Render REST](https://api-docs.render.com/reference/list-blueprint-syncs) excludes unapproved plans. The [operation census](../../../../docs/render-artifacts/dashboard-operations.md) records capability coverage. The timing difference is documented in ADR018.
- **Current behavior:** `dashboard/src/features/blueprints/hooks/use-blueprint-syncs.ts` and `use-blueprint-sync.ts` poll at 25 seconds when idle or waiting and 3 seconds when applying. Approval refetches only its local client. `use-blueprint-sync.test.tsx` advances the idle timer before a replaced plan disappears. w3-routine/m678, w3-routine/136 and w36/m953 already supply history, action states and stale-plan handling. w36/m1148 covers general polling and render costs.
- **Goal linkage:** [ADR008, Render parity first](../../../../docs/ADR008-vision.md#render-parity-first), [ADR018, Blueprint / `render.yaml` IaC](../../../../docs/ADR018/deployment-sources-iac.md#L23) and [ADR049, Blueprint planning and approval](../../../../docs/ADR049-render-yaml-parity.md).
- **Expected outcome:** A reviewer sees work started by another client before the next scheduled refresh, yet can still recover from a missed update.
- **Why now:** A quick sync can begin and end between polls, leaving the reviewer looking at a stale Approve action. The stored plan and per-action state already provide a reliable snapshot to refresh.
- **Scope:** The proposed live channel is a bex implementation choice. The goal is prompt cross-client updates, with no assumed Render latency guarantee.
- **Render parity:** Included because the dashboard’s history and detail update behavior changes.

## Verification, 2026-12-15

- [Render comparison and local browser results](../../../../docs/render-artifacts/blueprint-pages.md#following-a-sync-started-elsewhere). We checked the public Render dashboard code and REST contract. We did not run a signed-in Render sync or deploy a hosted fixture.
- A new two-pool PostgreSQL test initially got HTTP 404. Migration 0427 now signals committed history changes, including manual and push admissions, approval under the same ID, a new plan, completion, abandonment and deletion. Action records wake only the matching review. The dashboard stream sends an empty refresh hint on connection, after listener recovery and on relevant writes. It rechecks workspace, key grant and current access. A rollback sent nothing. Wrong-owner, missing and superseded reviews were refused. Revoking access closed the active stream before it could receive a new hint.
- In local PostgreSQL 17, two streams used one listener on the reading replica. We closed that connection, received both catch-up signals and observed subsequent changes from the other pool. The routing test left one queued hint for 1,000 changes while unrelated scopes stayed quiet and the last cancellation stopped the listener. Nine routing and database tests passed three consecutive runs. The real planner and a simulated cluster exercised manual and push syncs, approval, a partial failure, failure messages, stale plans and REST, MCP and GraphQL history with cursors.
- With normal polling held, four Chromium views followed changes from a separate client at desktop and touch-emulated phone widths. The two 20-row histories preserved their boundary through insertion and reached all 44 unique cards. The waiting form kept its draft across a note update. Replacement removed Approve and started a blank form. Remote approval preserved the ID. Pausing the first two creates let us check the first success, second failure and unstarted third action. We repeated this after closing all four streams mid-apply. Each browser reopened once, fetched once and showed the stored failure. Both detail streams then closed.
- Six new hook tests first failed against polling alone. The browser and a page regression exposed the duplicate reason. Further failing tests caught lost pages after a failed read and approval state leaking into a new review. Tests cover a burst of 100 hints during a read with one follow-up request, visibility return, a gap over 20 rows, an in-flight older page, workspace change, both transport and GraphQL failure and expiry with a fake clock and no event.
- The reuse, quality and efficiency reviews led to shared visibility checks before projecting a detail, the common listener retry loop, one action error selector and separate first-page reads for Resources. History reconnects through the first overlap. Healthy streams retain the 25-second expiry check. A disconnected apply uses the existing one-minute fast polling window.
- Backend `go test ./...` and operator `make lint` passed. The 239 focused Blueprint tests passed. The first full dashboard run exposed a missing hook in route mocks, so we stopped that run, updated both mocks and verified all 100 tests in the two route suites. Dashboard `yarn lint` and the full `yarn test` rerun passed (17,938 tests).
