# w6 · m1099 — A Postgres's, a read replica's and a Key Value's Info page carries the Log Stream override, as Render's do

**Worker:** worker6 **Goal:** the Log Stream section a service's Settings page has since w6/267 also sits on each Postgres (primary and read replica) and Key Value Info page, after Networking, where Render's dashboard draws the same component. A datastore's override can then be set, changed and reset from the dashboard, and the Observability page's Overrides list leads to it. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [The Log Stream section takes any resource, not only a service](t001.md) | 1h | — |
| t002 | [A Postgres's and a read replica's Info page show it after Networking](t002.md) | 1h | t001 |
| t003 | [A Key Value's Info page shows it after Networking](t003.md) | 45m | t001 |
| t004 | [Overrides rows lead to the section, and the captures stop calling it a non-goal](t004.md) | 45m | t002, t003 |
| t005 | [Render parity](t005.md) | 30m | t004 |
| t006 | [Simplify](t006.md) | 15m | t005 |
| t007 | [Test coverage](t007.md) | 30m | t005 |
| t008 | [Closeout](t008.md) | 10m | t006, t007 |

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
- **Goal linkage:** [ADR008 § Render parity first](../../../docs/ADR008-vision.md#render-parity-first); [ADR018 § Logs](../../../docs/ADR018/logs.md), row "Log streams (external drains)"; [ADR129](../../../docs/ADR129-telemetry-streams.md).
- **Expected outcome:** a Pro or Scale workspace drops or redirects a database's logs from the database's own page, as on Render, and the Overrides list leads somewhere it can act.
- **Why now:** the API and the shared component already exist (w6/m1004, w6/267, w22/m1041, w22/081). Only the dashboard placement is missing, and it was skipped solely because log streams were a non-goal until 2026-12-10. No gate blocks it. [m1096](../blocked/m1096/README.md) regroups the Postgres Info page. Place the section in its own block after the IP allow list, so that regrouping keeps it after Networking.
- **Render parity task included (t005):** dashboard only. REST and GraphQL already serve datastore overrides, and MCP has no log stream tools on either side.
