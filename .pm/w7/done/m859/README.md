# w7 · m859 — Close backend scaling, autoscaling eligibility, no-op, and target-metric contract gaps

**Worker:** worker7 **Goal:** close four verified backend scaling and autoscaling contract gaps so delinquent workspaces can scale down during dunning, exact no-op `Scale`/`SetAutoscaling` calls do not write or bump `updatedAt`, `enabled: false` autoscaling is refused on `cron_job`/`static_site` on `POST`/`PUT`, and `cpu_target`/`memory_target` metrics return empty series for Free-running or ineligible services. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | Allow scale-down during dunning in `Service.Scale` and short-circuit exact no-op `Scale`/`SetAutoscaling` writes — **DONE** | 45m | — |
| t002 | Reject `enabled: false` autoscaling on `POST /v1/services` and `PUT .../autoscaling` for `cron_job` and `static_site` after authz — **DONE** | 45m | — |
| t003 | Suppress `cpu_target`/`memory_target` in `metrics.autoscaleTargetMetric` for Free-running or ineligible services — **DONE** | 30m | — |
| t004 | Add REST, GraphQL, and MCP contract tests and update ADR018 rows — **DONE** | 45m | t001, t002, t003 |
| t005 | Render parity — **DONE** | 30m | t004 |
| t006 | Simplify — **DONE** | 20m | t005 |
| t007 | Test coverage — **DONE** | 30m | t005, t006 |
| t008 | Closeout — **DONE** | 15m | t007 |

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

## Triage — 2026-12-08

Work. `Service.Scale` still checks billing before comparing replica counts, and both setters reach the write path on exact repeats. REST drops the disabled payload on create and uses the legacy cleanup path on PUT. `autoscaleTargetMetric` checks the stored policy without consulting the service type or running tier.

## Verification — 2026-12-08

- REST, GraphQL, and MCP exercised a reduction, an exact repeat, and a refused increase in the same billing-enforced workspace. Exact autoscaling repeats preserved the App resource version and `updatedAt`. A changed kept percentage persisted without an autoscaling event. The rollback test confirmed that a same-count scale still overrides the selected historical count.
- A real Postgres test left the App at five instances after the authoritative row had reached two. A request for three was refused under enforcement. Repeating two repaired the App without changing the saved row timestamp or emitting a duplicate scaling event, and reducing to one updated the row.
- Tests checked authorized and unauthorized create and update on cron jobs and static sites, idempotent legacy cleanup, and positive create and disable behavior for web services. Both target metrics returned non-null empty arrays on ineligible types and on Free during a saved paid upgrade. Paid running services still returned target points. The type and plan checks follow [Render’s scaling documentation](https://render.com/docs/scaling) and the pinned OpenAPI properties for service creation.
- Temporarily removing the billing, no-op, saved-count, eligibility, or metric checks triggered the corresponding failures. The complete Apps and Metrics packages passed under the race detector with local dependencies. A concurrency test in API auditing passed after its authorization fixture stopped recording shared mutable state.
- The local serial API race run reported only the existing `TestGraphQLBatchValidationIsBounded` timing failure. Its two subcases took about 2.5 and 3.9 seconds under instrumentation, and the unchanged `origin/main` produced the same results. The standard API suite passed. The complete Store race suite and `make lint` passed.
