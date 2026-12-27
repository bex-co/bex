# w6 · m1093 — Postgres HA, failover, pooling and credential dialogs say what Render's say and what bex does

**Worker:** worker6 **Goal:** the four confirmations a paid Postgres shows warn of what really happens, in Render's words and with Render's buttons: enable HA, trigger a failover, turn pooling on or off, and create a credential. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [The Enable HA dialog warns of the restart, prices the standby with its storage, and says "Enable HA"](done/t001.md) — **DONE** | 45m | — |
| t002 | [The Trigger failover dialog says a failover almost never loses data, as Render's does](done/t002.md) — **DONE** | 20m | — |
| t003 | [The pooling dialogs stop promising a restart bex never performs](done/t003.md) — **DONE** | 45m | — |
| t004 | [+ New default credential opens Render's create dialog](done/t004.md) — **DONE** | 45m | w5/m1056/t003 |
| t005 | [Render parity](done/t005.md) — **DONE** | 30m | t001, t002, t003, t004 |
| t006 | [Simplify](done/t006.md) — **DONE** | 15m | t005 |
| t007 | [Test coverage](done/t007.md) — **DONE** | 30m | t005 |
| t008 | [Closeout](done/t008.md) — **DONE** | 10m | t006, t007 |

## Definition of done

- The Enable HA dialog says the database restarts and is briefly unavailable. Its standby price equals the standby line `plan-review.ts` computes for the same plan and storage. Its button reads "Enable HA".
- The Trigger failover dialog no longer says "no data is lost". Like Render's, it says a failover with a healthy primary almost never loses data, and that changes from the last few seconds could be lost.
- Neither pooling dialog mentions a restart, a failover or downtime, with HA on or off.
- ADR018 § Managed Postgres's pooler row says pooling applies with no restart. `docs/ADR018/bex-ahead-of-render.md` records that difference, marked pending the user's sign-off.
- "+ New default credential" opens a dialog with an optional username and a "Create Credential" button. Nothing is created until that button is clicked.
- Every changed string exists in all 8 locales, and `yarn lint && yarn test` pass in `dashboard/`.
- On production, the four dialogs read as above at 1440 px and 390 px, in `bex-canary` with a disposable paid HA Postgres (t005).

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w6` 2026-12-13, item 1, filed by the user's `/pm them to w6`. Researched at `3ff0f9d63f` and filed at `464493d68b`. It was found by reading in full four Render pages that `docs/render-artifacts/docs-pages.md` marked matched by citation only.
  - **Render** (read 2026-12-13):
    - [postgresql-high-availability](https://render.com/docs/postgresql-high-availability): "Enabling HA requires a database restart. Your database will be unavailable temporarily (usually for less than five minutes)." The confirmation's button is "Enable HA".
    - The same page: "Your standby instance always has the same compute plan and storage as your primary instance and is billed accordingly."
    - The same page, on manual failover: it "_almost never_ causes any loss of data. It's possible (but unlikely) that changes to your primary instance in the last few seconds before the failover will be lost."
    - [postgresql-connection-pooling](https://render.com/docs/postgresql-connection-pooling): "Render immediately triggers a database restart or HA failover to initialize the connection pool."
    - [postgresql-credentials](https://render.com/docs/postgresql-credentials): "Click + New default credential. The creation dialog appears. Optionally provide a username … Click Create Credential."
  - **bex at `464493d68b`** (`dashboard/src/features/databases/locales/en.ts`):
    - `databases.haEnableBody` (:1659) gives no restart warning. Yet adding the standby makes CNPG roll the existing instances once, primary last (`lego/operator/internal/controller/datastore_priority.go`, `clusterPodsRoll`).
    - `databases.haEnablePrice` is filled with `plan.monthlyUsd` alone (`ha-panel.tsx:245`).
    - `databases.haEnableConfirm` reads "Enable high availability".
    - `databases.haFailoverConfirmBody` (:1509) says "no data is lost".
    - `databases.poolerEnableBody`, `poolerEnableBodyHA`, `poolerDisableBody` and `poolerDisableBodyHA` (:1431–1452) promise a restart with "a few minutes of downtime", or a failover. bex restarts nothing: per ADR009's pooling row, "each replica's pooler, and the primary's, is created or deleted; no instance restarts".
    - The credentials username field is always shown, and the button creates at once (`access-control-panel.tsx`, Credentials section).
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first), and [ADR018 § Managed Postgres](../../../../docs/ADR018/managed-postgres.md), rows "HA · failover · read replicas" and "Access control (IP allowlist) · users · pooler".
- **Expected outcome:** a customer planning HA, pooling or credential changes is told the downtime that really comes. Today they are warned of downtime pooling never causes, and not warned of the restart enabling HA does cause.
- **Why now:** the copy is wrong in both directions, on paid plans. The ledger row repeats the pooling claim as a match. t004 follows w5/m1056 t003, which rewrites the same Credentials section and is waiting for a quiet push window.
- **Render parity task included (t005):** the milestone changes dashboard copy and a dashboard flow. REST, GraphQL and MCP carry no dialog copy, and t005 confirms they need no change.

## Progress

- **2026-12-14 (`/loopx w6`):** t001–t003 shipped. The Enable HA dialog warns of the restart, prices the standby with its storage as the plan review does, and says "Enable HA". The Trigger failover dialog carries Render's "almost never … last few seconds" caveat. Neither pooling dialog names a restart, downtime or failover, with HA on or off. ADR018's pooler row is corrected, and `bex-ahead-of-render.md` records the no-restart difference pending the user's sign-off. All 8 locales carry the strings, and `yarn lint && yarn test` pass.
- **Parked on w5/m1056.** t004 builds the Create Credential dialog on the Credentials section that w5/m1056 t003 rewrites (`onChanged()` after a rotation, `PermissionTooltip` on Add and Delete). That change is verified but sits in stash `loopx/w5/m1056` in another clone, waiting on `/unblock w5`. Writing t004 now would conflict with it. t005's walk of the four dialogs on production, and t006–t008, follow t004.
- **Already checked for t005:** REST `PATCH /v1/postgres/{id}`, GraphQL `updateDatabaseHighAvailability`, `updateDatabaseConnectionPool` and `failoverDatabase`, and MCP `update_postgres` and `failover_postgres` carry no dialog copy, and this milestone changed none of them.
- **2026-12-26 (`/pm unblock w6/m1093`, verified finding):** t004's gate has cleared. w5/m1056 is closed in `.pm/w5/done/m1056/`, and its closing commit `008db6b51d` is on `origin/main` (`git merge-base --is-ancestor`). The Credentials section it left in `access-control-panel.tsx` calls `onChanged()` after a new credential, and gates Add, the username field and Delete with `useCapabilityGate("canCreate")` and `adminOnly("manage_credentials")` behind `PermissionTooltip`. t004 builds Render's create dialog on that version and keeps all three. No gate remains: t004 next, then t005–t008.
- **2026-12-26 (`/loopx w6`):** t004 shipped. "+ New default credential" opens Render's New Default Credential dialog, read from Render's dashboard bundle: the Blueprint-sync warning, an optional username ("randomly generated unless specified"), Cancel and Create Credential. Nothing is created until Create Credential, and a username the list already holds is refused as Render refuses it. t006 found nothing to fix, and t007 confirmed a test for each behavior, with two revert spot-checks. t005 filed [w6/446](../../446.md) and [w6/447](../../447.md) for the credential differences that remain, and its production walk follows.
- **2026-12-26, parked on the deploy (`/loopx w6`).** t004 shipped at `4509726153`. t005 walked Enable HA and both pooling dialogs on production pin `774949a27ce0` at 1440 px and 390 px in `bex-canary`, and all three read as the definition of done says. Its disposable 1c-2g HA fixture never scheduled, because `bex-tenant-0` ran its 8-node maximum ([w6/143](../../blocked/143.md) leaves that capacity to the user). So Trigger failover and the pooling dialogs with a running standby are not walked yet. Neither is the New Default Credential dialog, which production does not run yet. The gate is ``pin must carry `4509726153` ``. Next, t005 walks the credential dialog on any Postgres there, and Trigger failover on a 1c-2g HA Postgres. If that still does not schedule, it parks on w6/143. Then t008.
- **2026-12-26 (`/pm unblock w6/m1093`, verified finding):** the pin gate has cleared. Production pin `3d61c8dcb608` carries `4509726153` (`git merge-base --is-ancestor 4509726153 3d61c8dcb608` succeeds), so production runs t004's New Default Credential dialog. It does not carry w6/m1096's `770ffe849d` yet, so the dialog there still opens from Info's Access control card; on `main` the Credentials section lives in `dashboard/src/features/databases/components/database-credentials-card.tsx` (Credential Rotation). The other half of the gate, a 1c-2g HA Postgres that schedules, is tried once more by t005 now. `bex-tenant-0` still runs 8 nodes. Raising that limit stays the user's decision in [w6/143](../../blocked/143.md), so a fixture that does not schedule within about 20 minutes is deleted and the failover walk parks on w6/143 again, with no retry loop.
- **2026-12-26, closed (`/loopx w6`).** The 1c-2g HA fixture scheduled this time, on `bex-tenant-0`'s `extra` nodes, healthy with its standby in 6 minutes, so the failover walk needed no capacity change. On production pin `3d61c8dcb608` t005 walked Trigger failover, both pooling dialogs with a running standby and the New Default Credential dialog at 1440 px and 390 px in `bex-canary`, and all read as the definition of done says. A failover and both pool changes were confirmed once each: the standby took over in seconds, and PgBouncer came and went with no instance restart. Nothing was created before Create Credential. The fixture lived 10 minutes for under $0.02 and is gone (`404`). t005 filed [w6/450](../../450.md), the High Availability card's "Status" label breaking at 390 px. Every definition-of-done line holds (t008).
