# w6 · m795 — Save-only compute plan parity for scaling, instance caps, and Free downgrades

**Worker:** worker6 **Goal:** autoscaling utilization math, plan instance caps, and paid-only autoscaler execution evaluate `App.RunningTier()` (matching `w6/m609` and `w2/m770`), closing the save-only Free multi-instance bypass and refusing Free downgrades while autoscaling is enabled (including `1..1`). **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Switch operator `autoscaleDesired`, `clampReplicas`, and `autoscalingEnabled` to `App.RunningTier()` | 1h | — |
| [t002](t002.md) | Refuse Free downgrade with active autoscaling (including `1..1`), align backend scaling/autoscaling admission with `RunningTier()`, and wire `runningPlan` on `ServiceComputePage` | 1h | t001 |
| [t003](t003.md) | Add operator, backend, and dashboard tests for save-only plan utilization math, Free bypass prevention, and `1..1` Free downgrade refusal | 1h | t002 |
| [t004](t004.md) | Render parity | 20m | t003 |
| [t005](t005.md) | Simplify | 15m | t004 |
| [t006](t006.md) | Test coverage | 30m | t004, t005 |
| [t007](t007.md) | Closeout | 10m | t006 |

Total: **7 tasks, about 4h15m**.

## Definition of done

1. `autoscaleDesired` (`lego/operator/internal/controller/autoscale.go`) divides pod utilization by `app.RunningTier()` limits rather than `app.Spec.Tier`, so a save-only plan upgrade or downgrade (`w6/m609`) never inverts utilization percentages before the deploy applies the new tier.
2. `clampReplicas` (`lego/operator/internal/controller/app_controller.go`) enforces `tiers.Compute.InstanceCap(app.RunningTier())`, and the autoscaler skips metrics polling when `app.RunningTier()` is Free (`""` or `"free"`), so a `free`-running service with a saved-only paid `spec.tier` never runs >1 Free pod at `$0/sec` before the deploy applies the paid tier.
3. `planDowngradeError` (`lego/backend/internal/apps/service.go`) refuses downgrading to `free` while `autoscalingOn(a.Spec.Autoscaling)` is true — including `min: 1, max: 1` — on REST, GraphQL, MCP, Blueprint, and `SetPlanDryRun`, matching `autoscalingSpec`'s paid-only rule (`w4/365`).
4. `ServiceComputePage` / scaling cards honor `runningPlan` consistently when a save-only plan change is pending deploy (mirroring `w2/m770` for Edge Caching), and operator, backend, and dashboard suites pass with `docs/ADR018/services-lifecycle.md` updated.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w6` 2026-12-05 (Service Scaling & Autoscaling, re-verified at `5a1dcf0bd9`), filed by `/pmx to w6`, item 3.
- **Verified code evidence (2026-12-05):**
  - `autoscale.go:342`: `want, skip := autoscaleDesired(as, usage, app.Spec.Tier)` reads `app.Spec.Tier` instead of `app.RunningTier()`. Since `w6/m609`, REST `PATCH /v1/services/{id}` and MCP `update_service` save a new plan to `spec.tier` without deploying while pods and billing stay on `status.servedTier`.
  - `app_controller.go:7148`: `clampReplicas` reads `tiers.Compute.InstanceCap(app.Spec.Tier)` instead of `app.RunningTier()`. Saving `PATCH plan: starter` on a `free`-running service (metered `$0/sec` via `usage/service.go:1403`) then calling `POST /scale {numInstances: 5}` immediately launches 5 Free pods at `$0/sec`.
  - `service.go:5435-5451`: `planDowngradeError` only checks `current > cap` (`1 > 1` is false), allowing a paid service with `autoscaling: {enabled: true, min: 1, max: 1}` to downgrade to `free` with `spec.autoscaling.enabled = true`, contradicting `autoscalingSpec` (`service.go:7586`, `w4/365`). And `autoscalingEnabled` (`autoscale.go:546`) does not gate on paid `RunningTier()`, running the 30s metrics loop on a Free-running App.
- **Goal linkage:** [ADR008 § Render parity first](../../../docs/ADR008-vision.md#render-parity-first) — completes `w6/m609` save-only plan consistency for **Manual scale (instance count)** and **Autoscaling config** ([docs/ADR018/services-lifecycle.md](../../../docs/ADR018/services-lifecycle.md#L40-L42)).
- **Expected outcome:** Scaling, autoscaling utilization math, and Free-tier single-instance enforcement match the compute plan the pods actually run, closing both wrong-tier scaling math and the save-only Free compute bypass.
- **Why now:** `usage`, `freehours`, `highegress`, and `edge_cache` (`w2/m770`) already read `App.RunningTier()`; scaling/autoscaling is the last subsystem still reading `spec.tier` during a save-only plan change.
- **Render parity task included:** touches operator runtime, backend REST/GraphQL/MCP/Blueprint admission, and the dashboard Compute page (`render.com/docs/compute-plans`, `render.com/docs/scaling`).
