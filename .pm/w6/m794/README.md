# w6 · m794 — Autoscaling bounds enforcement & stuck-transition recovery

**Worker:** worker6 **Goal:** autoscaling policy bounds (`minInstances`/`maxInstances`) take effect immediately on the next reconcile — even inside a 5-minute scale-down window, during a metrics outage, or mid-transition — and an uncompletable `AutoscalingTransitionStarted` transition times out cleanly instead of deadlocking the autoscaler forever. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Enforce `autoscaleBounds` immediately in `applyAutoscaling` across lowered `maxInstances`, raised `minInstances`, and active transitions | 1h30m | — |
| [t002](t002.md) | Add bounded stall recovery for stuck `AutoscalingTransitionStarted` transitions | 1h | t001 |
| [t003](t003.md) | Add unit and envtest regressions for immediate bounds clamping, mid-transition edits, and unschedulable scale-up recovery | 1h | t002 |
| [t004](t004.md) | Render parity | 20m | t003 |
| [t005](t005.md) | Simplify | 15m | t004 |
| [t006](t006.md) | Test coverage | 30m | t004, t005 |
| [t007](t007.md) | Closeout | 10m | t006 |

Total: **7 tasks, about 4h45m**.

## Definition of done

1. Lowering `maxInstances` below the current running count scales down immediately on the next reconcile (bypassing `scaleDownStabilizationWindow`, clearing any pending scale-down stamp, and recording the transition); raising `minInstances` above the current running count scales up immediately even when `MetricsReader` fails or returns empty usage.
2. When `app.Status.Autoscaling.State == Started` and the user edits `minInstances`/`maxInstances` so `transition.ToReplicas` falls outside the new `[minR, maxR]` (or exceeds `clampReplicas`), `applyAutoscaling` ends the superseded transition and clamps immediately to the updated bounds (while preserving an in-bounds `Started` transition, keeping `TestTheSeedKeepsATransitionUnderWay` green).
3. When a `Started` autoscaling transition fails to converge (`dep.Status.ReadyReplicas < transition.ToReplicas`) past a bounded stall deadline, the operator ends the stalled transition cleanly so subsequent passes resume reading utilization metrics and can scale back down when load drops.
4. Unit and envtest suites under `lego/operator/internal/controller/` pass and fail with each fix reverted; `docs/ADR018/services-lifecycle.md` (Autoscaling config row) records the verified behavior and the operator's transition-stall deadline.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w6` 2026-12-05 (Service Scaling & Autoscaling, re-verified at `5a1dcf0bd9`), filed by `/pmx to w6`, item 2.
- **Verified code evidence (2026-12-05):**
  - `applyAutoscaling` (`lego/operator/internal/controller/autoscale.go:349-381`): lowering `maxInstances` below `current` clamps `want` to `maxR < current`, then enters the 5-minute `scaleDownStabilizationWindow` instead of enforcing the user's new ceiling immediately; raising `minInstances` while metrics fail or return empty (`autoscale.go:335-345`) returns `current` below `minR`.
  - `applyAutoscaling` (`autoscale.go:324-326`): while `app.Status.Autoscaling.State == Started`, returns `transition.ToReplicas, true` unconditionally without checking `autoscaleBounds(as)`, ignoring a lowered `maxInstances` or raised `minInstances` until all old-target pods become Ready.
  - `completeAutoscalingTransition` (`autoscale.go:556-560`): ends `Started` only when `replicas == ToReplicas && ready >= ToReplicas`. If an added pod stays Pending/unschedulable or CrashLoopBackOff, `applyAutoscaling` returns `ToReplicas, true` forever and never scales down when traffic disappears.
- **Recommendation recorded (not a user decision; ADR008 Render parity first):** Render documents `minInstances`/`maxInstances` as policy bounds and does not publish an exact stalled-transition timeout. Use a bounded operator stall timeout (e.g. matching rollout/pod readiness expectations, clearly documented in code and ADR018) so a failed scale-up never wedges autoscaling permanently.
- **Goal linkage:** [ADR008 § Render parity first](../../../docs/ADR008-vision.md#render-parity-first) — closes control-loop and billing-safety gaps on [docs/ADR018/services-lifecycle.md](../../../docs/ADR018/services-lifecycle.md) (**Autoscaling config**).
- **Expected outcome:** Users can cap runaway spend or raise baseline capacity immediately by editing autoscaling bounds, and transient scheduling or crash-loop failures during a scale-up never permanently freeze autoscaling.
- **Why now:** Directly protects tenant spend and availability whenever autoscaling bounds are edited under load or a scale-up hits capacity limits.
- **Render parity task included:** customer-facing autoscaling bounds and scaling transitions (`render.com/docs/scaling`).
