# w7 · m860 — Preserve disabled autoscaling target percentages and live `runningInstances` across GraphQL, MCP, and Compute UI

**Worker:** worker7 **Goal:** preserve turned-off CPU/Memory autoscaling percentages across GraphQL `setAutoscaling`, MCP `update_service(autoscaling:)`, and dashboard Compute → Autoscaling saves (matching Render and REST `w9/111`), and keep Compute's `runningInstances` count live after scaling/autoscaling mutations and while autoscaling runs. **Status:** todo

## Tasks (in order)

| id   | title                                                                                                       | est | depends_on |
| ---- | ----------------------------------------------------------------------------------------------------------- | --- | ---------- |
| t001 | Accept optional `disabledCPUPercent`/`disabledMemoryPercent` in GraphQL `setAutoscaling` and MCP `update_service(autoscaling:)` | 45m | —          |
| t002 | Thread `disabledCPUPercent`/`disabledMemoryPercent` through `autoscaling.graphql`, `use-autoscaling.ts`, and `AutoscalingSection` | 45m | t001       |
| t003 | Select `runningInstances` on `ScaleService` and refresh/poll `Server` on Compute while scaling/autoscaling converges | 1h  | t002       |
| t004 | Render parity                                                                                               | 30m | t003       |
| t005 | Simplify                                                                                                    | 20m | t004       |
| t006 | Test coverage                                                                                               | 30m | t004, t005 |
| t007 | Closeout                                                                                                    | 15m | t006       |

## Definition of done

- Toggling Target CPU or Target Memory off with a customized percentage (e.g., `75%`) and saving via GraphQL `setAutoscaling`, MCP `update_service(autoscaling:)`, or dashboard Compute → Autoscaling persists that disabled percentage and reloads `75%` instead of resetting to `60%`.
- `AutoscalingConfig` reads `disabledCPUPercent` and `disabledMemoryPercent` into `AutoscalingSection`, so a percentage previously saved via REST/Terraform also displays truthfully when disabled in the UI.
- Saving a manual scale (`ScaleService`) or autoscaling change (`SetAutoscaling` / `DisableAutoscaling`) refreshes `Service.runningInstances` on the Compute page without a full page reload, and Compute polls while autoscaling or scaling is converging so the live running instance count stays current.
- Backend GraphQL/MCP tests and dashboard Vitest suites pass, and `docs/ADR018/services-lifecycle.md` (Autoscaling row) is updated.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w7` (2026-12-07; verified against `origin/main@2133f907b6`), item 4.
  - `lego/backend/internal/apps/graphql.go:2225-2248` (`setAutoscaling`) and `lego/backend/internal/apps/mcp.go:1152-1159` (`update_service(autoscaling:)`) accept no `disabledCPUPercent`/`disabledMemoryPercent` arguments, so `keptPercent` (`service.go:7995-8000`) drops a customized active target's percentage when toggled off; `dashboard/src/features/services/api/autoscaling.graphql:5-37`, `use-autoscaling.ts:49-61,131-142`, and `autoscaling-section.tsx:251-272` omit both fields and reset disabled targets to `DEFAULT_TARGET_PERCENT` (60).
  - `dashboard/src/features/services/components/service-compute-page.tsx:48,103` runs `useServer(serviceId, { poll: false })`, `useAutoscaling` (`use-autoscaling.ts:94-96,116-118`) only refetches `AutoscalingConfigDocument`, and `scale.graphql:3-8` omits `runningInstances`, leaving `w10/m802`'s live count frozen on Compute.
- **Goal linkage:** Advances Pillars 1 & 3 (three-adapter consistency across REST/GraphQL/MCP/UI) and Render dashboard fidelity ([ADR018 services-lifecycle](../../../docs/ADR018/services-lifecycle.md)).
- **Expected outcome:** No lost slider percentages across saves on any surface, and a live, non-stale running instance count on Compute.
- **Why now:** Both backend CR storage (`w9/111`) and `Service.runningInstances` (`w10/m802`) already shipped — this finishes the remaining wiring gap across GraphQL, MCP, and Compute UI.
- **Render parity task:** included (`t004`) — aligns GraphQL, MCP, and dashboard UI with REST (`w9/111`) and Render's Compute → Autoscaling behavior.
