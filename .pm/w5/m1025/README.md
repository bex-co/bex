# w5 · m1025 — Commit service and one-off job usage together for each hour

**Worker:** worker5 **Goal:** All tiers of a service’s compute hour reach billing together, even after a failed write and retry. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Write each service’s compute tiers and health in one transaction | 40m | — |
| [t002](t002.md) | Preserve catch-up, source health and cron semantics | 35m | t001 |
| [t003](t003.md) | Render parity | 25m | t002 |
| [t004](t004.md) | Simplify | 15m | t003 |
| [t005](t005.md) | Test coverage | 35m | t003 |
| [t006](t006.md) | Closeout | 10m | t004, t005 |

## Definition of done

- Force an error after the first tier write against PostgreSQL. No partial quantity or source-health change commits, and the cursor stays at the previous hour.
- Retry the hour twice. The expected per-tier totals appear exactly once for both service and cron jobs. Other services’ streams and independent meters stay intact.

## Source + Goal linkage

- **Source:** One-off jobs proposal 4, independently checked at `697d153f2f` after [w6/m998](../../w6/done/m998/README.md). [Render’s one-off jobs guide](https://render.com/docs/one-off-jobs) specifies per-second billing on the selected plan. `usage/service.go` writes alternate tiers first and the base tier last. `store.LatestUsageWindow` advances on any tier. A fault injected after the Pro write left 90 Starter seconds missing after catch-up. The disk meter solved a related problem in w6/132.
- **Goal linkage:** [ADR008](../../../docs/ADR008-vision.md#render-parity-first), V0 goal 5 (usage metering) and [ADR018 billing](../../../docs/ADR018/billing-invoicing.md). [Render’s one-off jobs guide](https://render.com/docs/one-off-jobs) describes the customer contract. [ADR018](../../../docs/ADR018/services-lifecycle.md) tracks it under One-off jobs (run a command).
- **Expected outcome:** All tiers of a service’s compute hour reach billing together, even after a failed write and retry.
- **Why now:** Jobs now let an hour contain more than one tier. The earlier cursor invariant in w8-routine/m11 assumed a single committed row per service and meter.
- **Render parity included.** Compare accrued usage in the existing REST, GraphQL, MCP and Billing views with the job intervals at each plan.
- **Out of scope:** Price changes, historical invoice edits and unrelated meter redesign.
