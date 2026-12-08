# w2 · m854 — A Service Metrics view's filters and display choices work as on Render

**Worker:** worker2 **Goal:** a project's Service Metrics page filters, aggregates and groups as Render's page does, its saved views keep and apply those choices, and its empty states read as Render's. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | The page's toolbar: time range, Environment, Resource type and Region | 1h | w2/m853/t001 |
| [t002](t002.md) | Aggregation on Application Metrics, and Total Requests' Group by is Resource or Status code | 45m | t001 |
| [t003](t003.md) | Edit view's five METRICS fields; bex-api checks the display choices, and the page opens a view with them | 1h | t002 |
| [t004](t004.md) | Empty states and refusal reasons in Render's words | 45m | t001 |
| [t005](t005.md) | Render parity | 30m | t003, t004 |
| [t006](t006.md) | Simplify | 20m | t005 |
| [t007](t007.md) | Test coverage | 45m | t005, t006 |
| [t008](t008.md) | Closeout | 15m | t007 |

## Definition of done

- On dev-2, the page shows the time range, Environment (only with two or more environments), Resource type and Region; choosing Postgres hides the other sections.
- Application Metrics has Aggregation (None, Min, Average, Max); Total Requests' Group by offers Resource and Status code only.
- A view saved with Status code grouping, Aggregation Max and Last 7 days reopens drawn that way, and Edit view shows its five fields with those values.
- bex-api refuses a `display.aggregationMethod` or `display.requestGroupBy` outside Render's values with a `400` naming the field; other display keys still round-trip.
- Nothing to chart yet, No resources match the filters, No metrics yet and the region and too-many-resources reasons read as Render's, with their actions, in eight locales.
- ADR010, ADR018's Projects row and the capture name no unowned Service Metrics difference.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w2` (2026-12-07), item 3, filed by `/pmx them to w2`, read against `origin/main@e66ce89af2`.
  - Render's toolbar, controls and stored view: [project-observability.md § Service Metrics, once the gate left](../../../docs/render-artifacts/project-observability.md#service-metrics-once-the-gate-left-2026-12-07-w1257).
  - bex: no Environment or Resource type control on the page, no Aggregation, an extra "All requests" group-by, and `display` stored but never read (`lego/backend/internal/savedsearch/document.go:141`).
  - Absorbs the filter and stored-view half of [w1/275](../../w1/done/275.md) (filed by w1/257 after the brainstorm ran).
- **Goal linkage:** [ADR008 § Render parity first](../../../docs/ADR008-vision.md#render-parity-first); [ADR018 § Deployment sources & IaC](../../../docs/ADR018/deployment-sources-iac.md), Projects & environments (grouping) row (◐); ADR010 § The filter document.
- **Expected outcome:** a saved Service Metrics view behaves as on Render: it narrows, aggregates and groups as saved, and a user meets Render's words when nothing matches.
- **Why now:** it shares m853's page, so following it directly avoids reworking the same component twice.
- **Decision state:** removing "All requests" from the page is the parity default under ADR008; bex-api keeps accepting `NONE` on `projectMetrics` so existing callers do not break (the brainstorm's recommendation, not a user decision). No divergence is proposed, so no sign-off is pending.
- **Render parity task:** included: a dashboard page and GraphQL view validation change.
