# w37 · m924 — Host and Path filters and Group by host are Pro features, as on Render

**Worker:** worker37 **Goal:** Below the Pro plan, request metrics cannot be filtered by host or path or grouped by host, on every surface, as on Render; status-code filtering stays open on every plan. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Gate host and path filters and host grouping at Pro on REST, GraphQL and MCP](t001.md) | 60m | — |
| t002 | [Disable Host, Path and the host breakdown below Pro in the dashboard](t002.md) | 60m | t001 |
| t003 | [Amend ADR030 §9 and the metrics ledger](t003.md) | 20m | t001 |
| t004 | [Render parity](t004.md) | 30m | t001, t002, t003 |
| t005 | [Simplify](t005.md) | 20m | t004 |
| t006 | [Test coverage](t006.md) | 30m | t004 |
| t007 | [Closeout](t007.md) | 15m | t006 |

## Definition of done

- On a Hobby workspace every surface refuses host and path filters and host grouping with `PLAN_FEATURE_REQUIRED` `requestFilters`, and the dashboard shows the controls disabled with Render's hint; links that carry them still draw.
- Status-code filtering works on every plan, and Pro workspaces are unchanged.
- ADR030 §9, ADR018 and metrics-page.md describe the gate.

## Source + Goal linkage

- **Source:** /pm-brainstorm for w37 (one aspect of Render parity: Metrics), 2026-12-09, item 4. Render's [service-metrics](https://render.com/docs/service-metrics) page (read 2026-12-09) and its dashboard bundle (`docs/render-artifacts/metrics-page.md:396`). [w6/m870](../../w6/done/m870/README.md) left the gate for the user and filed nothing.
- **Goal linkage:** [ADR008 Render parity first](../../../docs/ADR008-vision.md#render-parity-first), [ADR006](../../../docs/ADR006-bex-api.md) (one Core, three adapters) and the [ADR018 Metrics rows](../../../docs/ADR018/metrics.md#metrics).
- **Expected outcome:** Hobby and Pro workspaces get the same request-metrics features they get on Render.
- **Why now:** AGENTS.md: never park parity work on an optional decision. No sign-off for the difference is recorded in ADR018, and the latency gate (ADR030 §9) is the pattern to follow.
- **Render parity:** Included (REST, GraphQL, MCP, dashboard).
- **Open decision (recommendation, not a user sign-off):** this removes host and path filtering and host grouping from Hobby workspaces, which have them today. Gating is `/pm-brainstorm`'s recommendation under [ADR008 Render parity first](../../../docs/ADR008-vision.md#render-parity-first) and AGENTS.md's rule against parking parity work on an optional decision; the user has not signed off either way. Keeping them open below Pro would be a divergence that stands only with the user's sign-off recorded in `docs/ADR018/metrics.md`.
