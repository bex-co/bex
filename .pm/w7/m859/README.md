# w7 · m859 — Close backend scaling, autoscaling eligibility, no-op, and target-metric contract gaps

**Worker:** worker7 **Goal:** close four verified backend scaling and autoscaling contract gaps so delinquent workspaces can scale down during dunning, exact no-op `Scale`/`SetAutoscaling` calls do not write or bump `updatedAt`, `enabled: false` autoscaling is refused on `cron_job`/`static_site` on `POST`/`PUT`, and `cpu_target`/`memory_target` metrics return empty series for Free-running or ineligible services. **Status:** todo

## Tasks (in order)

| id   | title                                                                                                           | est | depends_on       |
| ---- | --------------------------------------------------------------------------------------------------------------- | --- | ---------------- |
| t001 | Allow scale-down during dunning in `Service.Scale` and short-circuit exact no-op `Scale`/`SetAutoscaling` writes | 45m | —                |
| t002 | Reject `enabled: false` autoscaling on `POST /v1/services` and `PUT .../autoscaling` for `cron_job` and `static_site` after authz | 45m | —                |
| t003 | Suppress `cpu_target`/`memory_target` in `metrics.autoscaleTargetMetric` for Free-running or ineligible services | 30m | —                |
| t004 | Add REST, GraphQL, and MCP contract tests and update ADR018 rows                                                | 45m | t001, t002, t003 |
| t005 | Render parity                                                                                                   | 30m | t004             |
| t006 | Simplify                                                                                                        | 20m | t005             |
| t007 | Test coverage                                                                                                   | 30m | t005, t006       |
| t008 | Closeout                                                                                                        | 15m | t007             |

## Definition of done

- A billing-enforced (delinquent) workspace can scale a service down (`replicas <= a.Spec.Replicas`) across REST, GraphQL, and MCP, while scaling up (`replicas > a.Spec.Replicas`) still returns `409 BILLING_ENFORCED`.
- Exact no-op `Service.Scale` (`replicas == a.Spec.Replicas && a.ActiveReleaseConfig() == nil`) and exact no-op `Service.SetAutoscaling` (`from != nil && reflect.DeepEqual(*from, as)`) perform no store/CR write and leave `updatedAt` unchanged.
- `POST /v1/services` with `serviceDetails.autoscaling` (even `enabled: false`) and `PUT /v1/services/{id}/autoscaling` with `enabled: false` on `cron_job` or `static_site` return `400` naming the ineligible type after authorization, while `DELETE /v1/services/{id}/autoscaling` retains its safe idempotent cleanup of legacy stale CRs.
- `cpu-target` and `memory-target` return empty series across REST, GraphQL, and MCP whenever `app.RunningTier()` is Free (`tiers.Compute.InstanceCap == 1`) or the service type is ineligible (`cron_job`, `static_site`).
- Cross-adapter tests pass under `-race`, and `docs/ADR018/services-lifecycle.md` and `docs/ADR018/metrics.md` are updated.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w7` (2026-12-07; verified against `origin/main@2133f907b6`), item 3.
  - `lego/backend/internal/apps/service.go:5618-5620` calls `RequireBillingMutation` unconditionally in `Scale` before comparing `replicas` to `a.Spec.Replicas`; `service.go:5627-5643` and `:7918-7928` unconditionally call `writeThroughStoreFetched`/`patchFetched` (`resourcemeta.Touch` at `:7301`) on exact no-ops.
  - `lego/backend/internal/apps/rest.go:728-740` drops `serviceDetails.autoscaling: {"enabled": false}` on `cron_job`/`static_site` (returning `201`), and `rest.go:1545-1555` returns `200` for `PUT .../autoscaling` with `enabled: false` on `cron_job`/`static_site` — contradicting Render's OpenAPI (`cronJobDetailsPOST`/`staticSiteDetailsPOST` exclude `autoscaling`) and `w6/m796`.
  - `lego/backend/internal/metrics/service.go:1253-1270` (`autoscaleTargetMetric`) checks only `as != nil && as.Enabled`, emitting target lines for Free-running services (inactive per `w6/m795`) and ineligible types.
- **Goal linkage:** Advances Pillars 1 & 3 (consistent REST/GraphQL/MCP contracts) and billing-recovery safety.
- **Expected outcome:** Uniform, truthful scaling/autoscaling admission, idempotent no-ops, dunning-safe scale-downs, and accurate target metrics across all adapters.
- **Why now:** Directly finishes the `w6/m795`–`m796` scaling eligibility and save-only plan hardening wave while the code paths are uncontested.
- **Render parity task:** included (`t005`) — touches REST, GraphQL, and MCP scaling/autoscaling writes and metrics reads.
