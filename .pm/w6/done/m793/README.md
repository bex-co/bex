# w6 · m793 — Autoscaling pod sampling & rollout-safe evaluation

**Worker:** worker6 **Goal:** autoscaling evaluates only Ready, non-terminating serving Deployment pods, pauses utilization-driven scaling while a Deployment rollout or platform zero-downtime redeploy is in flight, and computes desired replicas from the active serving count instead of raw `len(usage)`. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Restrict autoscaler metrics sampling to Ready, non-terminating serving Deployment pods — **DONE** | 1h30m | — |
| [t002](done/t002.md) | Pause utilization scaling during active Deployment rollouts and platform redeploys and use the active replica count — **DONE** | 1h | t001 |
| [t003](done/t003.md) | Add unit and envtest regressions for pre-deploy spikes, rolling-deploy surge/draining pods, and partial samples — **DONE** | 1h | t002 |
| [t004](done/t004.md) | Render parity — **DONE** | 20m | t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 30m | t004, t005 |
| [t007](done/t007.md) | Closeout — **DONE** | 10m | t006 |

Total: **7 tasks, about 4h45m**.

## Definition of done

1. `NewMetricsServerReader` (`lego/operator/internal/controller/autoscale.go`) selects only serving runtime pods (`labelApp=<app>,labelAppID`), excluding pre-deploy and initial-deploy hook Job pods in the App's namespace, and `applyAutoscaling` filters sampled pod metrics to Ready, non-terminating Deployment pods.
2. While `obs.dep` has an in-progress rollout (`!deploymentRolloutReady`) or an active platform zero-downtime redeploy (`status.platformRedeploy.state == Started`), `applyAutoscaling` holds `current` without reading utilization metrics, starting a scale transition, or advancing a scale-down window (extending `w4/571`'s held-release guard to all rollouts).
3. `autoscaleDesired` computes desired replicas from the active serving replica count rather than raw `len(usage)`, holding steady when metrics-server omits one or more Ready serving pods during startup.
4. Unit and envtest suites under `lego/operator/internal/controller/` pass and fail with each fix reverted; `docs/ADR018/services-lifecycle.md` (Autoscaling config row) records the verified behavior.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w6` 2026-12-05 (Service Scaling & Autoscaling, re-verified at `5a1dcf0bd9`), filed by `/pmx to w6`, item 1.
- **Verified code evidence (2026-12-05):**
  - `NewMetricsServerReader` (`lego/operator/internal/controller/autoscale.go:110-121`) queries `metrics.k8s.io/v1beta1/namespaces/{ns}/pods?labelSelector=app={app}`. Pre-deploy Jobs (`stepJobOptions`, `app_controller.go:8552`) and initial-deploy hook Jobs (`initial_deploy_hook.go:216`) run in `app.Namespace` with `LabelApp: app.Name` and no `LabelAppID` (`predeploy.go:262`, `execution/security.go:118`), whereas serving pods carry both (`appPodLabels`, `deployment_projection.go:338`).
  - `applyAutoscaling` (`autoscale.go:328-334`) only skips metrics reads for `webImageReleaseHeld(app)` (`w4/571`), not for normal rolling deploys (`maxSurge: 25%`, `maxUnavailable: 0` from `w6/m633`) or zero-downtime platform redeploys, and `metrics.k8s.io` returns surging and draining (`maxShutdownDelaySeconds`) pods alongside live pods.
  - `autoscaleDesired` (`autoscale.go:226-260`) computes `current := int32(len(usage))`, multiplying `ceil(current * avg/target)` by the inflated surging/draining pod count or shrinking on a partial sample.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first) — closes runtime autoscaling accuracy gaps on [docs/ADR018/services-lifecycle.md](../../../../docs/ADR018/services-lifecycle.md) (**Autoscaling config**).
- **Expected outcome:** Deploys, pre-deploy commands, and graceful drains on autoscaled web services, private services, and background workers no longer trigger spurious `autoscaling_started` events or mid-rollout replica churn.
- **Why now:** Every rolling deploy with `maxSurge` (`w6/m633`) or pre-deploy command on an autoscaled service hits this path today.
- **Render parity task included:** customer-facing autoscaling behavior on web services, private services, and background workers (`render.com/docs/scaling`).

## Closeout (2026-12-06)

- **DoD 1 (serving-pod-only sampling):** `NewMetricsServerReader` (`lego/operator/internal/controller/autoscale.go`) now queries `labelSelector=app=<app>,app.bex.co/app-id`, excluding pre-deploy and initial-deploy hook Job pods at the query layer. `filterServingPodUsage` filters returned `[]PodUsage` to live Ready, non-terminating pods carrying `app.bex.co/app-id` and matching the Deployment's current `app.bex.co/revision` when present (preserving inconclusive-empty behavior when no Pod objects exist in fake-client or pod-less envtest fixtures).
- **DoD 2 (rollout & platform-redeploy pause):** `applyAutoscaling` receives `obs.dep` from `desiredReplicas` (`lego/operator/internal/controller/app_controller.go`) and holds `current` without reading metrics, starting a transition, or advancing a scale-down window while `webImageReleaseHeld(app)`, `platformRedeployInProgress(app)`, or `dep != nil && !deploymentRolloutReady(dep, current)` holds — covering web services, private services, and background workers.
- **DoD 3 (active replica count & partial-sample hold):** `autoscaleDesired` takes `current` explicitly instead of `int32(len(usage))`, divides utilization by `len(usage)` and multiplies by `current`, and holds steady (`skip = true`) when `current <= 0` or `len(usage) < int(current)`.
- **DoD 4 (tests, revert verification, Render parity, ADR018):** `cd lego/operator && make lint` passed with 0 issues across all 4 Go modules; `cd lego/operator && make test` passed across all packages (`internal/controller` 89.1% overall; `NewMetricsServerReader`, `filterServingPodUsage`, and `autoscaleDesired` 100%, `applyAutoscaling` 97.9%). All four targeted revert checks (selector, pod filter, rollout pause, partial-sample guard) failed their corresponding tests when reverted. Verified `bex-api`'s metrics-server fallback (`lego/backend/internal/metrics/service.go` via `OwnAppPods`, covered by `disk_holder_test.go`) already excludes `app.bex.co/component` Job pods. Updated [docs/ADR018/services-lifecycle.md](../../../../docs/ADR018/services-lifecycle.md) (**Autoscaling config** row).
