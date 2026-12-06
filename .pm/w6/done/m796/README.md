# w6 · m796 — Refuse manual scale and `numInstances` on non-scalable service types

**Worker:** worker6 **Goal:** `Service.Scale` (`POST /v1/services/{id}/scale`, GraphQL `scaleService`, MCP `scale_service`) and explicit create-time `numInstances`/`replicas` refuse `cron_job`, `static_site`, and `build_source` with a named `400` before any write or `instance_count_changed` audit/webhook event. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Reject `cron_job`, `static_site`, and `build_source` in `Service.Scale` and explicit `numInstances`/`replicas` in `validateTypeSpecificCreate` with a named `400` — **DONE** | 1h30m | — |
| [t002](done/t002.md) | Add REST, GraphQL, MCP, and create contract tests verifying `400` refusal and zero `instance_count_changed` events — **DONE** | 1h | t001 |
| [t003](done/t003.md) | Render parity — **DONE** | 20m | t002 |
| [t004](done/t004.md) | Simplify — **DONE** | 15m | t003 |
| [t005](done/t005.md) | Test coverage — **DONE** | 30m | t003, t004 |
| [t006](done/t006.md) | Closeout — **DONE** | 10m | t005 |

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
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first) — closes type-eligibility parity on [docs/ADR018/services-lifecycle.md](../../../../docs/ADR018/services-lifecycle.md#L40) (**Manual scale (instance count)**), matching `w4/m101` (autoscaling type gate) and `w8-routine/040` (cron restart refusal).
- **Expected outcome:** Non-scalable service types cannot accept manual scale writes or emit phantom `instance_count_changed` events/webhooks on any API surface.
- **Why now:** Clean cross-surface contract bug with zero external dependencies.
- **Render parity task included:** touches REST `POST /v1/services/{id}/scale`, `POST /v1/services`, GraphQL `scaleService`/`createService`, and MCP `scale_service`/`create_*` (`render.com/docs/scaling`, `docs/render-artifacts/manual-scaling.md`).

## Closeout (2026-12-06)

- **DoD 1 (`Service.Scale` type gate):** `Service.Scale` (`lego/backend/internal/apps/service.go`) checks `!autoscalingEligible(a.Spec.Type)` immediately after `AuthorizeApp` (preserving authorization-first `403` and ADR097 `404` carrier isolation on service surfaces) and returns `refuseScaleType(a.Spec.Type)` (`400`: `a <type> cannot be scaled; manual scaling is supported on web services, private services and background workers`) before any disk, billing, store/CR write, or `instance_count_changed` audit/webhook event. Verified across REST (`POST /v1/services/{id}/scale`), GraphQL (`scaleService`), MCP (`scale_service`), and `core.WithBuildSources` for `numInstances` 1 and 3.
- **DoD 2 (explicit create-time `numInstances`/`replicas` gate):** `validateTypeSpecificCreate` (`lego/backend/internal/apps/service.go`) refuses explicit `req.Replicas != 0` on `cron_job`, `static_site`, and `build_source` (including build-source carriers) with `refuseScaleType`, while omitting it (`req.Replicas == 0`) continues creating cleanly across REST (dry run included), GraphQL `createService`, MCP (`create_web_service` / `create_cron_job` / `create_static_site`), Blueprint (`render.yaml.json` also rejects `numInstances` on `cron`/`static`; `blueprintErrorField` maps `scaleTypeRefusal` to `.numInstances`), and build-source carrier create.
- **DoD 3 (tests, revert check, ADR018, full suites):** `lego/backend/internal/apps/scale_type_eligibility_test.go` covers all non-scalable types, all scalable types (`""`, `web_service`, `private_service`, `background_worker`), and authorization-first `403`. Reverting the `t001` guards failed the REST/GraphQL/MCP `Scale` and `Create` and `build_source` subtests as expected. `docs/ADR018/services-lifecycle.md` (Manual scale row) records the verified behavior and notes that Render's exact `400` refusal wording is unverified. `cd lego/backend && go test ./...` and `cd lego/operator && make lint` (0 issues) pass.
