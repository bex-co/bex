# w33 · m750 — Emit Render's `initial_deploy_hook_started` and `initial_deploy_hook_ended` service events across REST, GraphQL, and MCP

**Worker:** worker33 **Goal:** record and serve Render's `initial_deploy_hook_started` and `initial_deploy_hook_ended` service events whenever an App runs `spec.initialDeployHook`, carrying Render's required `details.deployId` across REST, GraphQL, and MCP. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Add `initial_deploy_hook_started` / `initial_deploy_hook_ended` fact types, Postgres CHECK migration, and reconciler status observation from `App.Status.InitialDeployHook` | 1h30m | — |
| [t002](t002.md) | Project both event types with Render's required `details.deployId` across REST (`list-events`, `retrieve-event`), GraphQL (`serviceEvents`, `serviceEvent`), and MCP (`list_events`, `get_service_event`) | 1h | t001 |
| [t003](t003.md) | Render parity | 30m | t002 |
| [t004](t004.md) | Simplify | 15m | t003 |
| [t005](t005.md) | Test coverage | 45m | t003 |
| [t006](t006.md) | Closeout | 20m | t004, t005 |

Total: **6 tasks, about 4h20m**.

## Definition of done

1. When an App runs `spec.initialDeployHook` (`App.Status.InitialDeployHook` transitions through `Running` → `Succeeded`/`Failed`), the control-plane reconciler writes idempotent `deploy:<deployId>:initial_deploy_hook_started` and `deploy:<deployId>:initial_deploy_hook_ended` rows into `service_event_facts` using `StartedAt`/`FinishedAt`, and the watch-kick guard treats `InitialDeployHook` as an observed event source.
2. `GET /v1/services/{id}/events?type=initial_deploy_hook_started,initial_deploy_hook_ended`, `GET /v1/events/{eventId}`, GraphQL `serviceEvents`/`serviceEvent`, and MCP `list_events`/`get_service_event` return both events with `details.deployId` matching Render's pinned OpenAPI `Initial Deploy Hook Started` / `Initial Deploy Hook Ended` schemas with zero missing required fields.
3. Repeated reconcile passes never duplicate facts; `webhooks.EventTypes` remains unchanged (matching Render's 68-value webhook `eventFilter` enum, which excludes both types).
4. All backend unit/Postgres suites, OpenAPI member-schema tests, and `make lint` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm` audit (2026-11-23) of `lego/backend/internal/api/openapi/render-public-api-1.json` (`eventTypeParam`, `retrieve-event`) vs `docs/ADR018/deployment-sources-iac.md` (which records "no event is recorded" for `initialDeployHook`), filed via `/pm them to w33`.
- **Goal linkage:** Render parity first ([ADR008](../../../docs/ADR008-vision.md#render-parity-first)) and Blueprint lifecycle observability ([ADR004](../../../docs/ADR004-app-deployment.md#initial-deploy-hook-once-after-the-first-release-is-live--w33m435)).
- **Expected outcome:** Blueprint users and automation filtering Render's `initial_deploy_hook_started`/`_ended` event types observe real hook execution rather than empty results.
- **Why now:** `w33/m435` already wired `App.Status.InitialDeployHook` (`Job`, `Generation`, `StartedAt`, `FinishedAt`, `Status`) in the operator; closing the event gap is purely backend work with zero operator changes.
- **Render parity task included:** Adds two customer-facing Render service event types across REST, GraphQL, and MCP.
