# w37 · m924 — Host and Path filters and Group by host are Pro features, as on Render

**Worker:** worker37 **Goal:** Below the Pro plan, request metrics cannot be filtered by host or path or grouped by host, on every surface, as on Render; status-code filtering stays open on every plan. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Gate host and path filters and host grouping at Pro on REST, GraphQL and MCP](done/t001.md) — **DONE** | 60m | — |
| t002 | [Disable Host, Path and the host breakdown below Pro in the dashboard](done/t002.md) — **DONE** | 60m | t001 |
| t003 | [Amend ADR030 §9 and the metrics ledger](done/t003.md) — **DONE** | 20m | t001 |
| t004 | [Render parity](done/t004.md) — **DONE** | 30m | t001, t002, t003 |
| t005 | [Simplify](done/t005.md) — **DONE** | 20m | t004 |
| t006 | [Test coverage](done/t006.md) — **DONE** | 30m | t004 |
| t007 | [Closeout](done/t007.md) — **DONE** | 15m | t006 |

## Definition of done

- On a Hobby workspace every surface refuses host and path filters and host grouping with `PLAN_FEATURE_REQUIRED` `requestFilters`, and the dashboard shows the controls disabled with Render's hint; links that carry them still draw.
- Status-code filtering works on every plan, and Pro workspaces are unchanged.
- ADR030 §9, ADR018 and metrics-page.md describe the gate.

## Source + Goal linkage

- **Source:** /pm-brainstorm for w37 (one aspect of Render parity: Metrics), 2026-12-09, item 4. Render's [service-metrics](https://render.com/docs/service-metrics) page (read 2026-12-09) and its dashboard bundle (`docs/render-artifacts/metrics-page.md:396`). [w6/m870](../../../w6/done/m870/README.md) left the gate for the user and filed nothing.
- **Goal linkage:** [ADR008 Render parity first](../../../../docs/ADR008-vision.md#render-parity-first), [ADR006](../../../../docs/ADR006-bex-api.md) (one Core, three adapters) and the [ADR018 Metrics rows](../../../../docs/ADR018/metrics.md#metrics).
- **Expected outcome:** Hobby and Pro workspaces get the same request-metrics features they get on Render.
- **Why now:** AGENTS.md: never park parity work on an optional decision. No sign-off for the difference is recorded in ADR018, and the latency gate (ADR030 §9) is the pattern to follow.
- **Render parity:** Included (REST, GraphQL, MCP, dashboard).
- **Open decision (recommendation, not a user sign-off):** this removes host and path filtering and host grouping from Hobby workspaces, which have them today. Gating is `/pm-brainstorm`'s recommendation under [ADR008 Render parity first](../../../../docs/ADR008-vision.md#render-parity-first) and AGENTS.md's rule against parking parity work on an optional decision; the user has not signed off either way. Keeping them open below Pro would be a divergence that stands only with the user's sign-off recorded in `docs/ADR018/metrics.md`.

## Outcome

Shipped 2026-12-10. Below Pro, every surface refuses a host or path filter on request metrics and the host breakdown with `PLAN_FEATURE_REQUIRED` `requestFilters` (`core.FeatureRequestFilters`, `metrics.Service.requireRequestFilters`). That holds for REST `/v1/metrics/http-requests` and `/v1/metrics/http-latency`, GraphQL `metrics` and MCP `get_metrics`, whether the read names the service, a project holding it or an empty project. A Hobby latency read is refused for latency first, so MCP keeps its empty `http_latency` series (w37/m897). Status-code filters, the status and method breakdowns and the filter-value reads stay open, and Pro is unchanged. A Hobby service's Metrics page shows Host, Path and Group by's Host disabled, each with Render's "Requires a Pro plan or higher." and "Upgrade your plan" (`ProPlanLock`, Render's bundle re-read 2026-12-10). A link or saved view carrying `h`, `p` or `r=host` draws its charts without them. ADR030 §9, the ADR018 Metrics row and `metrics-page.md` record the gate and its evidence. Gating Hobby is a recommendation under ADR008 Render parity first, not a user sign-off.

- **Deviations:** `metrics/project.go` is unchanged, because a project's Service Metrics reads take no host or path and group by resource or status code only. t002's "showing that they were set aside" follows Render instead: Render's page drops `h`, `p` and `r=host` without a word, so bex's disabled controls read All. Total Requests shows a plan notice only if bex-api refuses the filters anyway (a plan changed elsewhere). MCP's scoped read now applies the gate before reading any resource, as w37/m927 does for arguments; its latency plan check stays w34-routine/033's.
- **Tests:** `lego/backend/internal/metrics/request_filters_plan_test.go` (every surface and scope, Hobby and Pro, the coded refusal, MCP's latency series) and the "below Pro" cases in `dashboard/src/features/metrics/components/__tests__/network-metrics-card.test.tsx`. Both fail with the gate turned off.
