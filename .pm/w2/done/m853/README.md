# w2 · m853 — A project's Service Metrics page charts Render's four sections

**Worker:** worker2 **Goal:** a project's Service Metrics page draws Render's Application, Network, Postgres and Key Value sections with Render's charts and series names, reading GraphQL `metrics` as Render's page does. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | The page reads each chart through `metrics(query:)` and draws Render's four sections — **DONE** | 1h30m | w2/m852/t004 |
| [t002](done/t002.md) | Series names as Render's — **DONE** | 40m | t001 |
| [t003](done/t003.md) | The page's new titles and labels in all eight locales — **DONE** | 30m | t001 |
| [t004](done/t004.md) | ADR010, ADR018's Projects row and the capture say what the page now draws — **DONE** | 20m | t002, t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 30m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 45m | t005, t006 |
| [t008](done/t008.md) | Closeout — **DONE** | 15m | t007 |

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
  - Render's page, read from its `ProjectMetrics` chunk once the `project_metrics` gate left: [project-observability.md § Service Metrics, once the gate left](../../../../docs/render-artifacts/project-observability.md#service-metrics-once-the-gate-left-2026-12-07-w1257).
  - bex's page was built from Render's docs while the gate hid Render's (w3-routine/m508), and recorded the chart set, the group-by's place and datastores as unverified. Read now: the group-by's place matches; the chart set and the datastores do not.
  - Absorbs the chart and section half of [w1/275](../../../w1/done/275.md) (filed by w1/257 after the brainstorm ran).
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first); [ADR018 § Deployment sources & IaC](../../../../docs/ADR018/deployment-sources-iac.md), Projects & environments (grouping) row (◐); [ADR010 § Project views: Service Metrics](../../../../docs/ADR010-observability.md#project-views-service-metrics-w3-routinem508-2026-11-19).
- **Expected outcome:** a user who moves from Render finds the same sections and charts on a project's Service Metrics page, and Postgres and Key Value get the connection and disk charts Render shows.
- **Why now:** every Render workspace now has this page; m852 supplies the read; m854 builds on this layout.
- **Decision state:** dropping Total Instances and the percentile picker is the parity default under ADR008 (w1/275 already says either stays only with the user's sign-off in `docs/ADR018/`). No sign-off to keep them is recorded, so the tasks remove them.
- **Render parity task:** included: a dashboard page changes.

## Closeout evidence (2026-12-08)

- **Shipped** (`dashboard/src/features/metrics/`): `components/project-metrics-view.tsx` draws Render's four sections from 13 `useProjectChart` reads (`hooks/use-project-metrics.ts`, GraphQL `metrics(query:)` with `PROJECT`, `REGION`, the section's `RESOURCE_TYPE` and the view's `filterDocument`, Render's names, aggregations and app/request steps). `hooks/use-project-metrics-resources.ts` joins the project's members, its environments and the workspace's service, Postgres and Key Value lists, and `lib/project-metrics.ts` holds Render's `Ot` (sections per region), `E` (a section's types the view keeps, either spelling), `We`/`Ge`/`qe` (series names) and the step ladder. Total Instances, the percentile picker, "All requests", the toggle legend and the `projectMetrics` read left the page; the dashboard's `ProjectMetrics` document, its cache policy and the legend row's class went with them. Total Requests draws stacked bars, as Render's. The page skeleton draws the new Application and Network charts. Three keys added in eight locales (`metrics.diskUsageTitle`, `metrics.postgresMetricsTitle`, `metrics.keyValueMetricsTitle`); six unused ones removed.
- **DoD, live on dev-2** (workspace `tea-dcc4ld1jg4r4ivg1pgrg` (disposable), Hobby, deleted afterwards; bex-api rebuilt from `228c57b0be`): a project with an image-backed web service `web` and a cron job in Production, Postgres `main-db` and `cache`, Key Value `cache` in Production and Key Value `web` in Staging showed Application Metrics (Memory, CPU, Disk Usage), Network Metrics (Total Requests, Response Times, Outbound Bandwidth), Postgres Metrics (Active Connections, Memory, CPU, Disk Usage) and Key Value Metrics (Active Connections, Memory, CPU), in that order, at 1440 and 390 px in English and German, with no Total Instances chart, no percentile picker and no page overflow. Postgres and Key Value lines drew only in their own sections. Response Times showed the upgrade prompt and its read was not sent. A project with only a cron job showed Application Metrics alone; one with only a static site, Network Metrics alone.
- **Series names, live:** `web (Production) · c67f5` and `web (Staging) · fcpmb` (a web service and a Key Value share `web` across environments), `cache (Postgres) · qdrtv` and `cache (Key Value) · viqvn` (two kinds share `cache` in Production), `main-db · i4rq6`, `nightly · fgmn3`: Render's `We` rule, re-read from its `ProjectMetrics` chunk on 2026-12-08, which adds the environment only across environments and the kind only within one (the brainstorm's `api (Production, Web Service)` is that rule with both shared). The capture now states it exactly.
- **Same numbers (t005):** over one 30-minute window the page's Postgres Memory read (`PROJECT` + `RESOURCE_TYPE: postgres`) and the database's own `datastoreMetrics` read returned the same points for `main-db`, and the page's Application Memory read and the service's own `RESOURCE` read the same points for `web`. Empty on dev-2 as on each resource's own page: Total Requests (dev-N ships no request lines), Active Connections and Key Value Memory (no exporter scrape), the services' Disk Usage (no disk).
- **Render parity (t005):** Render's bundle re-read 2026-12-08 (entry `index-DfExcyfK.js`; `ProjectMetrics-R3rPKPjf.js`, `project-metrics-config-Wtie0srt.js`, `metrics-C0iUpoGv.js`, `src-DBmJKMdw.js`): sections, order, titles, queries, steps, names and the Pro gate match the capture. Drift filed as [w2/089](../../done/089.md): Render's line charts name series only on hover and keep a series' hue by its key; bex's draw a legend and assign hues by position. Owned elsewhere: the Aggregation, Environment and Resource type controls and Render's empty-state words (`w2/m854`). No REST, GraphQL or MCP surface changed.
- **Simplify (t006):** `/simplify` computed each section's resource types once and dropped a wrapper element per section; after the walk the lines take the eight resource hues (`RESOURCE_STROKE_COLORS`), since the chart ladder's first two hues are both greens and two Postgres lines read as one, and the unavailable notice gained padding at 390 px.
- **Tests (t007):** `lib/__tests__/project-metrics.test.ts` (sections per kind and region, Resource Type in both spellings and under is not, a section's types, Render's names with environment and kind collisions, series names, the step ladder), `hooks/__tests__/use-project-metrics.test.ts` (the query sent, skips), `hooks/__tests__/use-project-metrics-resources.test.ts` (the join), `components/__tests__/project-metrics-view.test.tsx` (the 13 charts in order and their reads, cron-only, site-only, another region, the view's Resource Type, names in the legend, Group by, the Hobby prompt with no read, `too_many_resources`, empty, loading, a failed resource read).
- **Mutation spot-checks** (each flipped, a named test failed, then restored): Application admitting static sites; a static site not counting in every region; `IS_NOT` ignored; bex's spelling unknown; the environment on every name; the kind on every name; the whole instance id in a name; the 12-hour step boundary made exclusive; Hobby reading response times; no fallback on a failed resource read; reading before the resources are known (killed only once the test kept a partial list); `too_many_resources` ignored; an empty section read; no `REGION` filter; a datastore's environment from its own record only; the project's member ids ignored.
- **Checks:** `yarn lint` and `yarn test` in `dashboard/`, `bash scripts/docs-links-validate.sh`, `python3 scripts/pm-board-validate.py`.

