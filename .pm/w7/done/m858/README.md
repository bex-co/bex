# w7 · m858 — Fix operator autoscaling transition and scale-down stabilization bugs

**Worker:** worker7 **Goal:** eliminate three operator autoscaling state-machine bugs in `autoscale.go` so initial deploys emit no spurious `autoscaling_started`/`autoscaling_ended` events, rollouts/metrics outages/partial samples reset pending scale-down stabilization windows, and superseding an in-flight transition via a bounds edit never drops `autoscaling_ended`. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | Suppress `startAutoscalingTransition` in `seedAutoscaler` during initial creation — **DONE** | 30m | — |
| t002 | Clear pending scale-down stabilization annotations on non-evaluating interruptions in `applyAutoscaling` — **DONE** | 45m | — |
| t003 | Persist superseded transition `Ended` state before starting replacement transition in `reconcileActiveAutoscalingTransition` — **DONE** | 1h | — |
| t004 | Add operator/reconciler regression tests and update ADR018 Autoscaling row — **DONE** | 45m | t001, t002, t003 |
| t005 | Render parity — **DONE** | 30m | t004 |
| t006 | Simplify — **DONE** | 20m | t005 |
| t007 | Test coverage — **DONE** | 30m | t005, t006 |
| t008 | Closeout — **DONE** | 15m | t007 |

## Definition of done

- Creating a new autoscaled service with `minInstances > 1` starts at `minInstances` with zero `autoscaling_started` or `autoscaling_ended` events/webhooks emitted, while enabling autoscaling on an already-running Deployment whose replica count is outside `[minInstances, maxInstances]` still records its transition.
- Interrupting a pending scale-down stabilization window with an active rolling deploy, platform redeploy, metrics-server read failure, pod-list failure, or partial pod-sample skip clears `annotAutoscaleScaleDown` and `annotAutoscaleScaleDownTo` so scaling down always requires a fresh continuous 5-minute window.
- Editing `minInstances`/`maxInstances` while a `Started` autoscaling transition is in flight so `clamped != transition.ToReplicas && clamped != from` persists `State = Ended` for the superseded `TransitionID` so `store/reconciler.go` records its `autoscaling_ended` event before starting the replacement transition.
- All regression tests in `lego/operator/internal/controller` and `lego/backend/internal/store` fail against pre-fix code and pass under `-race`; `docs/ADR018/services-lifecycle.md` (Autoscaling row) is updated.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w7` (2026-12-07; verified against `origin/main@2133f907b6`), item 2.
  - `lego/operator/internal/controller/app_controller.go:3803` calls `applyAutoscaling` when `obs.dep == nil`; `autoscaleStart` (`autoscale.go:637-645`) returns `configured = 1`, and `seedAutoscaler` (`autoscale.go:660-673`) calls `startAutoscalingTransition(app, 1, minInstances, now)` on initial deploy.
  - `lego/operator/internal/controller/autoscale.go:538-559` returns `(current, true)` on four non-evaluating skip paths without clearing `annotAutoscaleScaleDown`/`annotAutoscaleScaleDownTo`, violating `skipAutoscaling`'s own stabilization rule (`:720-725`) and [render.com/docs/scaling](https://render.com/docs/scaling).
  - `lego/operator/internal/controller/autoscale.go:447-460` calls `endAutoscalingTransition` then overwrites `app.Status.Autoscaling` via `startAutoscalingTransition` in the same reconcile before `Status().Update`, so `store/reconciler.go:3247-3275` (`recordAutoscalingFacts`) never observes the superseded transition's `Ended` state.
- **Goal linkage:** Advances Pillar 2 (agent-readable deterministic state) and Render parity for service events, webhooks, and autoscaling cadence ([ADR018 services-lifecycle](../../../../docs/ADR018/services-lifecycle.md)).
- **Expected outcome:** Clean, paired `autoscaling_started`/`autoscaling_ended` events and webhooks and reliable 5-minute scale-down stabilization across deploys and metrics hiccups.
- **Why now:** `w33/m752` is adding CPU/memory telemetry to `autoscaling_started`; fixing transition lifecycle integrity prevents building telemetry on top of bogus or orphaned transitions.
- **Render parity task:** included (`t005`) — directly governs customer-facing `autoscaling_started`/`autoscaling_ended` events and webhooks across REST, GraphQL, MCP, and the dashboard Events tab.

## Verification — 2026-12-08

- The operator's focused race run covered initial sizing, re-enabling on an existing Deployment, interrupted stabilization, a metadata write conflict, and a failed status write before a superseding resize. The old and replacement edges survive successive bounds edits and a relist. Focused store race tests covered insertion retries and acknowledgment of the completed transitions.
- Disabling initial-event suppression, window resets, or retention of the old transition each failed its corresponding operator test. Dropping the pending history from the control plane's observation failed the store replay test.
- Status holds a bounded history for projected Apps. The control plane acknowledges stored events, and the operator can then free those entries on a subsequent transition. A full history defers resizing until pending events are recorded.
- The Kubernetes reconcile tests covered an initial deployment starting at two instances with no autoscaling status and an already-running two-instance Deployment keeping its count while metrics were refused. Recovery resumed scaling.
- The event parity test matched instance counts and telemetry on started and ended records across REST, GraphQL, MCP, and webhook hydration. The store relist test covered multiple supersessions before the control plane observed the App.
- Operator `make test` and `make lint` passed. The backend Store and Events race suites and GitOps validation passed. The Store run used a fresh test database after four webhook replay tests encountered retired fixture epochs in a reused database.
