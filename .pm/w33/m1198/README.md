# w33 · m1198 — Follow Blueprint syncs started in another browser or by a push

**Worker:** worker33 **Goal:** A person watching Syncs or a waiting review sees work started elsewhere as it happens, including the outcome of each action. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Signal committed Blueprint sync changes | 40m | — |
| [t002](t002.md) | Route changes to watchers on each API instance | 45m | t001 |
| [t003](t003.md) | Deliver scoped live updates using existing Blueprint reads | 50m | t002 |
| [t004](t004.md) | Update open Syncs history without breaking older pages | 40m | t003 |
| [t005](t005.md) | Follow approval and each action to completion in the open review | 40m | t003 |
| [t006](t006.md) | Recover the view after missed changes and time-based expiry | 40m | t004, t005 |
| [t007](t007.md) | Render parity | 25m | t006 |
| [t008](t008.md) | Simplify | 15m | t007 |
| [t009](t009.md) | Test coverage | 50m | t007 |
| [t010](t010.md) | Closeout | 10m | t008, t009 |

10 tasks, about 5h55m including 4h15m of implementation.

## Definition of done

- With normal poll timers held in a controlled two-client check, a sync started elsewhere appears once at the top of an open Syncs list. A waiting plan that starts running retains its identity. Loading older pages still reaches every prior sync in order.
- The open review follows a remote approval through action changes to success or failure, including a failure after partial progress. A replaced or expired plan loses Approve and follows the existing unavailable state. Terminal detail views stop subscribing.
- After a dropped connection, hidden tab, missed event or API instance change, the visible page converges to the authorized stored state without duplicate cards, lost pages or a stale approval. Expiry works even without a database write.
- The dashboard continues to include its waiting plan. Public REST and MCP history retain their existing filters and cursors. No new notification exposes another Blueprint’s activity.

## Source + Goal linkage

- **Source:** Blueprint sync review, item 3, 2026-12-14. Independently checked against bex `29aeec6e94` and [Render’s public dashboard](https://dashboard.render.com/) bundle `index-DIMk472h.js` (SHA-256 prefix `05b1d24956d26063`). [Render’s Syncs and sync detail behavior](../../../docs/render-artifacts/blueprint-pages.md#L75) is visible in `TF` (prepend unseen execution IDs) and `CF` (subscribe to a nonterminal execution’s state and action states) in the current bundle. [Render REST](https://api-docs.render.com/reference/list-blueprint-syncs) excludes unapproved plans. The [operation census](../../../docs/render-artifacts/dashboard-operations.md) records capability coverage. The timing difference is documented in ADR018.
- **Current behavior:** `dashboard/src/features/blueprints/hooks/use-blueprint-syncs.ts` and `use-blueprint-sync.ts` poll at 25 seconds when idle or waiting and 3 seconds when applying. Approval refetches only its local client. `use-blueprint-sync.test.tsx` advances the idle timer before a replaced plan disappears. w3-routine/m678, w3-routine/136 and w36/m953 already supply history, action states and stale-plan handling. w36/m1148 covers general polling and render costs.
- **Goal linkage:** [ADR008, Render parity first](../../../docs/ADR008-vision.md#render-parity-first), [ADR018, Blueprint / `render.yaml` IaC](../../../docs/ADR018/deployment-sources-iac.md#L23) and [ADR049, Blueprint planning and approval](../../../docs/ADR049-render-yaml-parity.md).
- **Expected outcome:** A reviewer sees work started by another client before the next scheduled refresh, yet can still recover from a missed update.
- **Why now:** A quick sync can begin and end between polls, leaving the reviewer looking at a stale Approve action. The stored plan and per-action state already provide a reliable snapshot to refresh.
- **Scope:** The proposed live channel is a bex implementation choice. The goal is prompt cross-client updates, with no assumed Render latency guarantee.
- **Render parity:** Included because the dashboard’s history and detail update behavior changes.
