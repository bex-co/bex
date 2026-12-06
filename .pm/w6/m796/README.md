# w6 · m796 — Refuse manual scale and `numInstances` on non-scalable service types

**Worker:** worker6 **Goal:** `Service.Scale` (`POST /v1/services/{id}/scale`, GraphQL `scaleService`, MCP `scale_service`) and explicit create-time `numInstances`/`replicas` refuse `cron_job`, `static_site`, and `build_source` with a named `400` before any write or `instance_count_changed` audit/webhook event. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Reject `cron_job`, `static_site`, and `build_source` in `Service.Scale` and explicit `numInstances`/`replicas` in `validateTypeSpecificCreate` with a named `400` | 1h30m | — |
| [t002](t002.md) | Add REST, GraphQL, MCP, and create contract tests verifying `400` refusal and zero `instance_count_changed` events | 1h | t001 |
| [t003](t003.md) | Render parity | 20m | t002 |
| [t004](t004.md) | Simplify | 15m | t003 |
| [t005](t005.md) | Test coverage | 30m | t003, t004 |
| [t006](t006.md) | Closeout | 10m | t005 |

Total: **6 tasks, about 3h45m**.

## Definition of done

1. `POST /v1/services/{id}/scale`, GraphQL `scaleService`, and MCP `scale_service` on a `cron_job`, `static_site`, or `build_source` return `400` naming the service type (matching `refuseAutoscalingType`'s shape) before any Postgres/CR write, audit row, or outbound webhook (`instance_count_changed`).
2. Creating a `cron_job`, `static_site`, or `build_source` with an explicit `numInstances`/`replicas` (via REST, GraphQL `createService`, MCP, or Blueprint) returns a named `400` before any write, while omitting it still defaults cleanly.
3. Cross-surface tests in `lego/backend/internal/apps/` prove the refusal on every surface and fail with the fix reverted; `docs/ADR018/services-lifecycle.md` (Manual scale row) records the verified behavior and notes that Render's exact refusal wording is unverified.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w6` 2026-12-05 (Service Scaling & Autoscaling, re-verified at `5a1dcf0bd9`), filed by `/pmx to w6`, item 4.
- **Verified code evidence (2026-12-05):**
  - `Service.Scale` (`lego/backend/internal/apps/service.go:5469-5515`) checks authorization, attached disk, billing mutation, `validateInstanceCount`, and `checkInstanceCap`, but never checks `autoscalingEligible(a.Spec.Type)`. Calling `POST /v1/services/{id}/scale` (or GraphQL `scaleService` / MCP `scale_service`) on a `cron_job`, `static_site`, or `build_source` returns `202 Accepted`, writes `spec.replicas`, and emits a bogus `instance_count_changed` audit row and outbound webhook.
  - `validateTypeSpecificCreate` (`lego/backend/internal/apps/service.go:4123-4170`) never refuses an explicit `req.Replicas` (`numInstances`/`replicas`) on `cron_job`, `static_site`, or `build_source`.
- **Goal linkage:** [ADR008 § Render parity first](../../../docs/ADR008-vision.md#render-parity-first) — closes type-eligibility parity on [docs/ADR018/services-lifecycle.md](../../../docs/ADR018/services-lifecycle.md#L40) (**Manual scale (instance count)**), matching `w4/m101` (autoscaling type gate) and `w8/040` (cron restart refusal).
- **Expected outcome:** Non-scalable service types cannot accept manual scale writes or emit phantom `instance_count_changed` events/webhooks on any API surface.
- **Why now:** Clean cross-surface contract bug with zero external dependencies.
- **Render parity task included:** touches REST `POST /v1/services/{id}/scale`, `POST /v1/services`, GraphQL `scaleService`/`createService`, and MCP `scale_service`/`create_*` (`render.com/docs/scaling`, `docs/render-artifacts/manual-scaling.md`).
