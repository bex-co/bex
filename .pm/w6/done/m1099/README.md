# w6 · m1099 — A Postgres's, a read replica's and a Key Value's Info page carries the Log Stream override, as Render's do

**Worker:** worker6 **Goal:** the Log Stream section a service's Settings page has since w6/267 also sits on each Postgres (primary and read replica) and Key Value Info page, after Networking, where Render's dashboard draws the same component. A datastore's override can then be set, changed and reset from the dashboard, and the Observability page's Overrides list leads to it. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [The Log Stream section takes any resource, not only a service](done/t001.md) — **DONE** | 1h | — |
| t002 | [A Postgres's and a read replica's Info page show it after Networking](done/t002.md) — **DONE** | 1h | t001 |
| t003 | [A Key Value's Info page shows it after Networking](done/t003.md) — **DONE** | 45m | t001 |
| t004 | [Overrides rows lead to the section, and the captures stop calling it a non-goal](done/t004.md) — **DONE** | 45m | t002, t003 |
| t005 | [Render parity](done/t005.md) — **DONE** | 30m | t004 |
| t006 | [Simplify](done/t006.md) — **DONE** | 15m | t005 |
| t007 | [Test coverage](done/t007.md) — **DONE** | 30m | t005 |
| t008 | [Closeout](done/t008.md) — **DONE** | 10m | t006, t007 |

## Definition of done

- A Postgres primary's, a read replica's and a Key Value's Info page shows the Log Stream section after Networking, when the workspace's plan allows overrides (Pro and higher), as a service's Settings page does.
- Override (drop on Pro, another destination on Scale and higher), edit and Reset to default work there. They agree with GraphQL `logStreamSettings` both ways after a reload.
- A non-Admin sees the menu disabled with "This requires admin permissions". A Hobby workspace sees no section.
- Each datastore row in the Observability page's Overrides list links to that section.
- The captures named in t004 no longer call the datastore section a non-goal.
- `yarn lint && yarn test` pass in `dashboard/`, and the production walk in t005 is recorded.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w6` 2026-12-13, item 2, verified and filed by the user at `origin/main` `2fce26c595`.
  - **Render's dashboard bundle** (entry `index-CyDLP_q0.js`, read 2026-12-13): one component draws the "Log Stream" section (`id: service-log-stream`, "Forward Render service logs to your third-party logging provider.", the "Destination" row, the "Override service log stream" menu, "Override default log stream", and "Reset to default log stream"). Four places render it, each when `hasServiceLogStreams`:
    - a cron job's settings;
    - a service's settings;
    - the database page, after the Networking card (`updateDatabaseIPAllowList`) and before the PostgreSQL Configuration Overrides. Unlike Credentials and Networking, it is not limited to `role === PRIMARY`, so a read replica's page has it too;
    - the Key Value page, after its Networking card.
  - **Earlier captures:**
    - `docs/render-artifacts/postgres-dashboard.md:48` lists "a log stream override" on Render's Postgres Info page, and its line 90 left it out as a `DO_NOT_DO.md` non-goal.
    - `docs/render-artifacts/key-value.md:33` and `:75` did the same for Key Value.
    - w3-routine/m641's README excluded it for the same reason.
  - **bex at `2fce26c595`:**
    - `dashboard/src/features/observability/components/service-log-stream-section.tsx` is used only by `dashboard/src/routes/services.$serviceId.settings.tsx:489`.
    - Since w22/m1041 a Postgres, a read replica and a Key Value each take an override on REST and GraphQL.
    - Since w22/081 the Observability page names them and links them "to its own page". That page has no section to edit the override in, so the override can be read there but changed only through the API.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first); [ADR018 § Logs](../../../../docs/ADR018/logs.md), row "Log streams (external drains)"; [ADR129](../../../../docs/ADR129-telemetry-streams.md).
- **Expected outcome:** a Pro or Scale workspace drops or redirects a database's logs from the database's own page, as on Render, and the Overrides list leads somewhere it can act.
- **Why now:** the API and the shared component already exist (w6/m1004, w6/267, w22/m1041, w22/081). Only the dashboard placement is missing, and it was skipped solely because log streams were a non-goal until 2026-12-10. No gate blocks it. [m1096](../../blocked/m1096/README.md) regroups the Postgres Info page. Place the section in its own block after the IP allow list, so that regrouping keeps it after Networking.
- **Render parity task included (t005):** dashboard only. REST and GraphQL already serve datastore overrides, and MCP has no log stream tools on either side.

## Closeout (2026-12-15, `/loopx w6`)

- **Code from w2/m1102.** The same brainstorm item was filed to w2 as m1102, which shipped the component, the three placements, the Overrides links and the captures in `1402660f24`. That milestone stays parked on its dev-2 walk. This milestone added the Info pages' route tests for placement, plan and anchors, and the non-Admin reason test (t002, t003, t007). It also added the production walk that neither milestone had (t005).
- **Walked on production** (pin `8332ebf9be91`, `bex-canary`, Scale, an Admin, at 1440 and 390 px): a disposable Postgres, its read replica and a disposable Key Value each set, edited and reset an override from their sections. GraphQL agreed after each step, and a GraphQL write showed on the page after a reload. The Overrides rows link to each section. A Hobby Key Value has no section. Details are in [t005](done/t005.md).
- **Not reached live:** a Pro workspace and a non-Admin; both are covered by tests.
- **Still apart, filed:** [w6/301](../../301.md), a read replica's own dashboard page, where Render draws a replica's Log Stream section.
- **Skeleton:** not reserved, because the route-skeleton manifest reserves only always-present regions ([t002](done/t002.md)).
