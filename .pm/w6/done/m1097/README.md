# w6 · m1097 — A Postgres with a Datadog API key reports to Datadog, as Render's does: `datadogAPIKey` and `datadogSite` on REST, GraphQL and MCP, and the agent

**Worker:** worker6 **Goal:** a paid Postgres given a Datadog API key runs a Datadog agent that reports the database's Postgres, disk, network and host metrics to the customer's Datadog site, tagged with the database id, as Render's Postgres monitoring does. Every API surface takes the key and site where Render's does, stores the key write-only and never reads it back. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Read Render's contract and design the agent: placement, egress, key storage, role](done/t001.md) — **DONE** | 1h15m | — |
| t002 | [REST, GraphQL and MCP take `datadogAPIKey` and `datadogSite`; `hasDatadogAPIKey` reads back; `datadog` is a reserved username](done/t002.md) — **DONE** | 2h | t001 |
| t003 | [The operator runs a Datadog agent beside the database and restarts it when the key changes](done/t003.md) — **DONE** | 3h | t001 |
| t004 | [A recovery copies the source's key and site unless told not to](done/t004.md) — **DONE** | 45m | t002 |
| t005 | [Walk it on dev-6 against a recording intake, with the unmodified Render CLI](done/t005.md) — **DONE** | 1h15m | t003, t004 |
| t006 | [Ledgers stop calling Postgres Datadog monitoring a non-goal](done/t006.md) — **DONE** | 40m | t005 |
| t007 | [w6/272's trial-key check covers the Postgres agent too](done/t007.md) — **DONE** | 10m | t005 |
| t008 | [Render parity](done/t008.md) — **DONE** | 30m | t006, t007 |
| t009 | [Simplify](done/t009.md) — **DONE** | 15m | t008 |
| t010 | [Test coverage](done/t010.md) — **DONE** | 30m | t008 |
| t011 | [Closeout](done/t011.md) — **DONE** | 10m | t009, t010 |

## Definition of done

- REST `POST` and `PATCH /v1/postgres` take `datadogAPIKey` and `datadogSite`, and `POST /v1/postgres/{id}/recovery` takes `datadogApiKey` and `datadogSite`, as Render's pinned OpenAPI spells them. GraphQL `createDatabase` and Render's `updateDatabaseDatadogAPIKey(id, datadogAPIKey, datadogSite)` take them, and so do MCP `create_postgres` and `update_postgres`. Each surface refuses a site Render does not offer with a named 400, and treats an empty key on update as removal.
- No read, log line, event or audit row carries the key. GraphQL `Database.hasDatadogAPIKey` says whether one is set.
- On dev-6, a paid Postgres given a key sends the agent's Postgres, disk and network integrations and `system.cpu.*` and `system.mem.*` to a recording intake, each tagged `database-id:<dpg-…>`. Removing the key stops them. Adding, changing or removing it restarts the database, as Render documents. The unmodified Render CLI's `postgres create` and `postgres update` pass with `--datadog-api-key` and `--datadog-site`.
- A new database cannot take the username `datadog`, as on Render.
- The ledgers named in t006 call the feature built, not a non-goal.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w6` 2026-12-13, item 1. The aspect was Render's observability integrations that the 2026-12-10 reopening of external log and metric drains (`.pm/DO_NOT_DO.md`) did not reach. The user verified the proposal and filed it, at `origin/main` `2fce26c595`.
  - **Render** (read 2026-12-13):
    - [datadog](https://render.com/docs/datadog): "Adding an API key enables a Datadog agent to run alongside your Render Postgres instance and report metrics to your Datadog account." Supported sites are US1, US3, US5 and EU1. It reports the Postgres, Disk and Network integrations plus `system.cpu.num_cores`, `system.cpu.system`, `system.cpu.user`, `system.mem.free`, `system.mem.total` and `system.mem.used`, filterable by the `database-id` tag. For an existing database, enabling "requires a restart of your Postgres instance, which causes brief downtime."
    - Pinned OpenAPI (`lego/backend/internal/api/openapi/render-public-api-1.json`): `postgresPOSTInput` and `postgresPATCHInput` carry `datadogAPIKey` and `datadogSite` ("Defaults to 'US1'"). The PATCH says "Pass empty string to remove. Restarts Postgres on change." `/postgres/{postgresId}/recovery` carries `datadogApiKey` and `datadogSite`, which default to the original database's, and "Use an empty string to prevent copying". No read schema carries either field.
    - Dashboard bundle (entry `index-CyDLP_q0.js`, read 2026-12-13): `database-*.js` has `mutation updateDatabaseDatadogAPIKey($id: String!, $datadogAPIKey: String!, $datadogSite: String)`, and its `DatabaseFields` fragment reads `hasDatadogAPIKey`. The dialog's site options come from the metrics stream provider list, with ids `US1`, `US3`, `US5` and `EU` (labelled "EU1 - datadoghq.eu"). `plan-picker-utils-*.js` refuses the usernames `postgres`, `datadog`, `primaryuser` and `render`. An error naming "invalid Datadog API key" links to Datadog's authentication docs.
  - **bex at `2fce26c595`:**
    - `lego/backend/internal/postgres/recovery.go:485-489` and the `rest.go` create and patch decoders refuse every Datadog field by name.
    - GraphQL and MCP have no Datadog field. [ADR009](../../../../docs/ADR009-postgresql-management.md) calls the refusal a "named 400 non-goal".
    - `docs/cli-compatibility-checklist.md` lines 297–298 and 313–314 grade the four CLI flags `[-] deliberate non-goal`.
    - `ReservedPostgresRoleNames` (`lego/types/v1alpha1/database_types.go:78`) does not hold `datadog`.
  - **Why the refusal has no standing:**
    - `docs/render-artifacts/render-changelog.md` (2023-08-18) and `docs/render-artifacts/dashboard-operations.md:393` ground it in the drains non-goal and in ADR018's "Metric streams (—)". The user reopened the first on 2026-12-10, and the second now reads ✅.
    - No ADR018 row records a user sign-off.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first); [ADR018 § Managed Postgres](../../../../docs/ADR018/managed-postgres.md), row "Postgres CRUD + connection-info", and [ADR129](../../../../docs/ADR129-telemetry-streams.md).
- **Expected outcome:** a customer who monitors Postgres in Datadog on Render keeps doing so on bex with the same key, site, metrics and tag. Render's CLI, dashboard flow and API calls for it stop failing with a 400.
- **Why now:** the refusal's only ground went on 2026-12-10. w6 already holds the telemetry code this builds on (m1002–m1006, the forwarder's public-only egress) and the Datadog key gate (w6/272), which t007 extends rather than duplicates. t003 changes `database_controller.go`, which m1094 and m1095 also change, so it belongs in the same serial queue.
- **Render parity task included (t008):** the milestone changes REST, GraphQL and MCP. The dashboard half is [m1098](../../blocked/m1098/README.md).

## Unblock record (2026-12-15)

- **Source:** verified evidence. `git merge-base --is-ancestor de2451a975 8332ebf9be91` holds. The newest `chore(deploy): pin platform images to 8332ebf9be91` (`24477b2f38`) names `bex-operator@sha256:82f2faa1…`, and production's `bex-api` and `bex-controller-manager` Pods run that digest, with the webhook `mpod-datadog-agent.bex.co` registered.
- **Next:** t008 step 3, the production check with the unmodified Render CLI v2.43.0 in `bex-canary`, then t011.

## Closeout (2026-12-15, `/loopx w6`)

- **Fields on every surface:** t002, and t008 steps 1 and 2 (`TestDatadogMonitoringOnEverySurface`): Render's spellings on REST, GraphQL and MCP, the same named 400 for an unsupported site, and an empty key on update removes the monitoring.
- **The key is never read back:** t005 on dev-6 (reads, CR, logs, events, audit rows) and t008 step 3 on production (CLI answers, REST, MCP, CR, Pod spec, events, `bex-api` and operator logs). `hasDatadogAPIKey` read `true` and then `false` on production.
- **The agent:** t005 on dev-6, against a recording intake: Postgres, disk and network series and `system.cpu.*`/`system.mem.*`, tagged `database-id:<dpg-…>`, stopping on removal, with a restart for each change. On production, t008 step 3: all five checks `[OK]`, Datadog's US1 intake reached, and removal restarted the database without the agent or its role. The unmodified CLI's `postgres create` and `postgres update` passed with `--datadog-api-key` and `--datadog-site` on both.
- **Reserved username `datadog`:** t002.
- **Ledgers:** t006.
- **Still apart, filed:** w6/289 (the CPU and memory series describe the node, not the plan) and w6/290 (Render's other reserved usernames).
