# w2 · m853 — A project's Service Metrics page charts Render's four sections

**Worker:** worker2 **Goal:** a project's Service Metrics page draws Render's Application, Network, Postgres and Key Value sections with Render's charts and series names, reading GraphQL `metrics` as Render's page does. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | The page reads each chart through `metrics(query:)` and draws Render's four sections | 1h30m | w2/m852/t004 |
| [t002](t002.md) | Series names as Render's | 40m | t001 |
| [t003](t003.md) | The page's new titles and labels in all eight locales | 30m | t001 |
| [t004](t004.md) | ADR010, ADR018's Projects row and the capture say what the page now draws | 20m | t002, t003 |
| [t005](t005.md) | Render parity | 30m | t004 |
| [t006](t006.md) | Simplify | 20m | t005 |
| [t007](t007.md) | Test coverage | 45m | t005, t006 |
| [t008](t008.md) | Closeout | 15m | t007 |

## Definition of done

- On dev-2, a project with a web service, a cron job, a Postgres and a Key Value shows Application Metrics (Memory, CPU, Disk Usage), Network Metrics (Total Requests, Response Times, Outbound Bandwidth), Postgres Metrics (Active Connections, Memory, CPU, Disk Usage) and Key Value Metrics (Active Connections, Memory, CPU), in that order.
- No Total Instances chart and no percentile picker; datastores appear only in their own sections.
- A project with only a cron job shows Application Metrics alone; one with only a static site shows Network Metrics alone.
- On a Hobby workspace, Response Times shows the upgrade prompt.
- Series are named as Render's page names them.
- Every new string exists in eight locales, and `yarn lint && yarn test` pass.
- ADR010, ADR018's Projects row and the capture no longer list the chart set or sections as a difference.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w2` (2026-12-07), item 2, filed by `/pmx them to w2`, read against `origin/main@e66ce89af2`.
  - Render's page, read from its `ProjectMetrics` chunk once the `project_metrics` gate left: [project-observability.md § Service Metrics, once the gate left](../../../docs/render-artifacts/project-observability.md#service-metrics-once-the-gate-left-2026-12-07-w1257).
  - bex's page was built from Render's docs while the gate hid Render's (w3-routine/m508), and recorded the chart set, the group-by's place and datastores as unverified. Read now: the group-by's place matches; the chart set and the datastores do not.
  - Absorbs the chart and section half of [w1/275](../../w1/done/275.md) (filed by w1/257 after the brainstorm ran).
- **Goal linkage:** [ADR008 § Render parity first](../../../docs/ADR008-vision.md#render-parity-first); [ADR018 § Deployment sources & IaC](../../../docs/ADR018/deployment-sources-iac.md), Projects & environments (grouping) row (◐); [ADR010 § Project views: Service Metrics](../../../docs/ADR010-observability.md#project-views-service-metrics-w3-routinem508-2026-11-19).
- **Expected outcome:** a user who moves from Render finds the same sections and charts on a project's Service Metrics page, and Postgres and Key Value get the connection and disk charts Render shows.
- **Why now:** every Render workspace now has this page; m852 supplies the read; m854 builds on this layout.
- **Decision state:** dropping Total Instances and the percentile picker is the parity default under ADR008 (w1/275 already says either stays only with the user's sign-off in `docs/ADR018/`). No sign-off to keep them is recorded, so the tasks remove them.
- **Render parity task:** included: a dashboard page changes.
