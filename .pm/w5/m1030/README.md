# w5 · m1030 — Concurrent webhook edits preserve omitted fields

**Worker:** worker5 **Goal:** A rename leaves a concurrent disable, destination change and filter edit intact. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Apply only the submitted fields to the current row | 40m | — |
| [t002](t002.md) | Preserve endpoint state and destination permissions across edits | 40m | t001 |
| [t003](t003.md) | Render parity | 25m | t002 |
| [t004](t004.md) | Simplify | 15m | t003 |
| [t005](t005.md) | Test coverage | 35m | t003 |
| [t006](t006.md) | Closeout | 10m | t004, t005 |

## Definition of done

- Pause a name-only REST PATCH after reading the endpoint. Commit a second PATCH that changes URL, filters and enabled state, then finish the rename. Both return 200. A fresh read shows the new name, new URL, new filter and disabled state.
- A rename racing automatic disable preserves the reason and closed eligibility interval. An unrelated edit cannot reset failure-notice suppression. Explicit re-enable still works.
- The destination-change authorization check applies to the actual change. Preserve workspace scoping, response redaction, duplicate-name errors and the existing distinction between omitted and explicit all-event filters.

## Source + Goal linkage

- **Source:** w5 brainstorm round 19, item 3, verified 2026-12-11 on webhook code matching `f299f25fa3`. With PostgreSQL 17, paused the rename on entry to `UpdateWebhookEndpoint`, then disabled and changed URL and filter with another REST PATCH. A read confirmed all three changes. The rename returned 200 and restored the old URL, all events and enabled state. `Service.Update` merges the old row into every omitted field before replacing all four columns.
- **Goal linkage:** [ADR008](../../../docs/ADR008-vision.md#render-parity-first), pillars 1 and 3. [ADR018](../../../docs/ADR018/platform-events-integrations.md), Outbound event webhooks.
- **Expected outcome:** A dashboard user and an automation can edit separate settings without undoing each other’s work.
- **Why now:** The dashboard sends only changed fields. A routine rename can restart traffic to a destination the team just retired.
- **Render parity included.** [Render’s PATCH operation](https://api-docs.render.com/reference/update-webhook) makes name, URL, enabled state and event filter independently optional. It specifies an empty list for all events. Preserving disjoint writes concurrently is a bex consistency requirement. Render does not describe its locking strategy.
- **Scope boundary:** [w34-routine/106](../../w34-routine/106.md) owns timestamps on empty or identical updates. This work concerns competing writes to different fields. Leave registry credentials and policy changes out.
