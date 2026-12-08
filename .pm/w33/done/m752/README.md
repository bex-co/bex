# w33 · m752 — Record and emit `autoscaling_started` CPU and memory utilization telemetry (`currentCPU`, `targetCPU`, `currentMemory`, `targetMemory`)

**Worker:** worker33 **Goal:** carry the autoscaler's observed CPU and memory utilization percentages and configured targets from the operator's `App.Status.Autoscaling` through `service_event_facts` onto `autoscaling_started` events across REST, GraphQL, MCP, and webhook hydration. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Add optional `CurrentCPU`, `TargetCPU`, `CurrentMemory`, `TargetMemory` (`*int32`) to `appv1alpha1.AutoscalingStatus` (+ CRD codegen) and populate them from `autoscaleDesired` in `startAutoscalingTransition` — **DONE** | 1h | — |
| [t002](done/t002.md) | Persist utilization fields on `service_event_facts` (Postgres migration + `Reconciler.recordAutoscalingFacts` + `PGStore` batch attach) — **DONE** | 1h | t001 |
| [t003](done/t003.md) | Project `currentCPU`, `targetCPU`, `currentMemory`, and `targetMemory` on `autoscaling_started` across REST, GraphQL (`ServiceEventDetails`), and MCP — **DONE** | 45m | t002 |
| [t004](done/t004.md) | Render parity — **DONE** | 30m | t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 45m | t004 |
| [t007](done/t007.md) | Closeout — **DONE** | 20m | t005, t006 |

Total: **7 tasks, about 4h35m**.

## Definition of done

1. When the operator triggers an autoscaling transition, `App.Status.Autoscaling` records rounded integer utilization percentages (`currentCPU`/`targetCPU` when CPU target is configured, `currentMemory`/`targetMemory` when memory target is configured; omitted otherwise), with CRD manifests and deepcopy codegen up to date.
2. `GET /v1/services/{id}/events`, `GET /v1/events/{eventId}` (including hydrated `autoscaling_started` webhooks), GraphQL `serviceEvents`/`serviceEvent`, and MCP `list_events`/`get_service_event` emit Render's `currentCPU`, `targetCPU`, `currentMemory`, and `targetMemory` integers on `autoscaling_started` and omit them on `autoscaling_ended` and pre-migration facts.
3. `TestRenderEventDetailsMatchTheirMember` validates a populated `autoscaling_started` event against `retrieve-event` with zero violations.
4. `make test` (operator), `cd lego/backend && go test ./...`, and `make lint` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm` audit (2026-11-23) of `lego/operator/internal/controller/autoscale.go:250-260, 392-410` and `lego/backend/internal/events/rest.go:464-466` against Render's `Autoscaling Started` OpenAPI schema, filed via `/pm them to w33`.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)) and autoscaling observability ([ADR018](../../../../docs/ADR018/services-lifecycle.md#L41)).
- **Expected outcome:** Engineers and webhook receivers immediately see *why* a service scaled (CPU vs memory pressure and exact percentage vs target) directly from the `autoscaling_started` event payload.
- **Why now:** The operator already computes `avgCPU`/`targetCPU` and `avgMem`/`targetMem` on every autoscaling decision and simply discards them before stamping `App.Status.Autoscaling`.
- **Render parity task included:** Populates four Render OpenAPI fields on `autoscaling_started` across REST, GraphQL, MCP, and webhook hydration.
