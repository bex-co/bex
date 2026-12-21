# w6 · m1152 — A Postgres tenant gets the 100 connections Render sells: the server runs `max_connections` 103, from each database's next restart

**Worker:** worker6 **Goal:** each Postgres runs Render's configured `max_connections`, the plan's connection limit plus PostgreSQL's three superuser-reserved slots (103 on every current plan), so a tenant holds the plan's 100 less only bex's own sessions, not 96. A running database takes the new figure only at a restart it already takes. **Status:** done (2026-12-21: on production a new `basic-256mb` probe read `max_connections` 103 and held 100 concurrent tenant sessions, the rest reading SQLSTATE 53300; every surface still states the plan's 100)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | `tiers` carries the server figure, the plan's limit plus PostgreSQL's 3 reserved slots, beside the plan's limit — **DONE** | 30m | — |
| [t002](done/t002.md) | A new database, its HA standby and its read replicas start with 103 — **DONE** | 40m | t001 |
| [t003](done/t003.md) | A running database keeps its figure until a restart it already takes, and no read replica runs a lower figure than its primary — **DONE** | 1h | t002 |
| [t004](done/t004.md) | ADR009, ADR018 and the connection-limit capture cite Render's 103 — **DONE** | 20m | t001 |
| [t005](done/t005.md) | Walk it on dev-6: new, existing, plan change and read replica — **DONE** | 45m | t003 |
| [t006](done/t006.md) | Check it on production with a disposable probe in `bex-canary` — **DONE** | 30m | t005 |
| [t007](done/t007.md) | Render parity — **DONE** | 30m | t004, t006 |
| [t008](done/t008.md) | Simplify — **DONE** | 15m | t007 |
| [t009](done/t009.md) | Test coverage — **DONE** | 30m | t007 |
| [t010](done/t010.md) | Closeout — **DONE** | 10m | t008, t009 |

## Definition of done

- `cd lego/types && go test ./tiers/...` and `cd lego/operator && make test` pass. The tests pin:
  - the server figure as the plan's limit plus 3 for every tier and alias;
  - 103 on a new Cluster;
  - an existing Cluster's figure unchanged while its image, resources and instances are unchanged, and 103 once one of them changes;
  - no read-replica Cluster with a lower figure than its primary's.
- On dev-6:
  - a new `basic-256mb` database reads `SHOW max_connections` 103;
  - of 110 concurrent sessions as the tenant role, at least 99 connect and the rest read SQLSTATE 53300;
  - an existing database reads 100 with the same `pg_postmaster_start_time()` after the operator rolled out, and 103 after a plan change;
  - its read replica follows without pausing replay.
- On production, once its pin carries t003, a disposable `basic-256mb` probe in `bex-canary` holds at least 99 concurrent tenant sessions, then is deleted.
- Every surface that states the limit still states the plan's 100, as Render's do: the Active Connections chart, GraphQL `databaseInstanceTypes.maxConnections` and the metrics stream's `render.postgres.connection.limit`.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w6` 2026-12-14 (PostgreSQL server settings), item 2, filed by `/pm them to w6`, checked against `origin/main` `aa2212fc1e`.
  - **Render:** the read-only capture of 2026-12-01 ([postgres-wal-settings.md](../../../../docs/render-artifacts/postgres-wal-settings.md)) reads `max_connections` 103 from Render's configuration file on a `basic_256mb` database (PostgreSQL 17.9), a plan Render sells with 100 connections ([compute-plans](https://render.com/docs/compute-plans): "Max 100 connections"). 103 is 100 plus PostgreSQL's default `superuser_reserved_connections` of 3, so a Render tenant can hold the plan's 100. Render's figure for the 200- and 400-connection plans is unread; the plus-3 rule is inferred from this one database. [w6/296](../296.md) read `superuser_reserved_connections` 3 and `reserved_connections` 0 on the same database on 2026-12-21, so the server figure stands.
  - **bex:** `cnpgClusterSpec` sets `max_connections` to the plan's limit (`lego/operator/internal/controller/database_controller.go:765`, from `tiers.PostgresTier.MaxConnections`, w6/134). On production on 2026-11-17 a tenant held 96 sessions on a `basic-256mb` database and the next read `FATAL: remaining connection slots are reserved for roles with the SUPERUSER attribute` ([w6/m457](../m457/README.md); [ADR009 § External connection admission](../../../../docs/ADR009-postgresql-management.md#external-connection-admission-w6m457-2026-11-17)). The capture that shows 103 has been in the repository since 2026-12-01 without a change.
  - **Restarts:** `max_connections` needs a restart, and CloudNativePG restarts a database by itself once `pending_restart` turns true ([ADR009 § Server connection limit](../../../../docs/ADR009-postgresql-management.md#server-connection-limit-w6134-2026-11-17)). So t003 follows the pattern ADR092 D4 already uses for settings that wait for a restart (`holdConnectionPreload`, `lego/operator/internal/controller/database_operand.go:141`). A running database takes 103 with a restart it takes anyway: a new operand digest, a plan change, a resume or the restart verb. bex does not schedule maintenance for it ([ADR018 § Maintenance runs](../../../../docs/ADR018/platform-events-integrations.md), signed-off divergence).
  - **Replicas:** a hot standby must run a `max_connections` no lower than its primary's or it pauses replay. CloudNativePG restarts a Cluster's standbys before its primary. A read replica is its own Cluster that copies the live primary's parameters (`database_replicas.go:215`), so t003 must keep it from ever running below its primary.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first); the "Datastore connection limits by plan" row of [ADR018](../../../../docs/ADR018/other-datastores-storage.md).
- **Expected outcome:** an application whose pool is sized to Render's 100 connections keeps working on bex, instead of failing at its 97th connection.
- **Why now:** the evidence is already in the repository and unacted. [w6/m332](../../blocked/m332/README.md)'s larger plans would copy the same off-by-three. Landing t003 before the next operand digest lets every database take 103 with a restart it takes anyway.
- **Render parity:** included (t007). No REST, GraphQL, MCP or dashboard field changes, but the connection count is customer-facing, and t007 checks that every surface still states the plan's 100, as Render's do.

## Unblock record (2026-12-21)

- **Affected:** w6/m1152 t006 step 3.
- **Source:** verified evidence. The newest `chore(deploy): pin platform images to 0d34442c686a` (`c7f5635c2a`) carries `a68cfa5802`: `git merge-base --is-ancestor a68cfa5802 0d34442c686a` succeeds. Deploy run 50739943273 put the operator on that pin, its `operator-pins.sh operator` step passing at 07:17Z.
- **Gate cleared:** `pin must carry a68cfa5802`. t006 step 3 then passed (recorded in [t006](done/t006.md)): no existing database restarted for the rollout.
- **Parked again (2026-12-21):** t005 step 3 and t006 steps 1, 2 and 4 still need a `basic-256mb` that holds 100 tenant sessions. Remaining gate: [w6/m1156](../m1156/README.md) done (worker6). Then walk t005 step 3 on dev-6 and t006's `bex-canary` probe, t007 records the live readings, and t010 closes.

## Unblock record (2026-12-21, w6/m1156)

- **Affected:** w6/m1152 t005 step 3, t006 steps 1, 2 and 4.
- **Source:** verified evidence. [w6/m1156](../m1156/README.md) is done: a new `free` or `basic-256mb` runs in a 512 Mi container (`tiers.PostgresTier.ContainerMemory`) with `shared_buffers` still 64MB, and a running one keeps 256 Mi until a restart it takes anyway. On dev-6 on 2026-12-21 a new `basic-256mb` on 103, with warm `shared_buffers`, held 100 of 110 tenant TLS sessions for 60 s with no restart and `oom_kill` 0, and the other 10 read SQLSTATE 53300 ([w6/m1156/t004](../m1156/done/t004.md)).
- **Remaining gate:** pin must carry `86270fa815`, w6/m1156's operator commit, for t006's `bex-canary` probe on a new `basic-256mb`. t005 step 3 may cite w6/m1156/t004, which walked it on dev-6 with this milestone's code.
- **Next:** record t005 step 3, run t006 steps 1, 2 and 4 on production once the pin carries the commit, then t007 and t010.

## Unblock record (2026-12-21, pin `c7652b19a3c4`)

- **Affected:** w6/m1152 t005 step 3, t006 steps 1, 2 and 4, t007's live readings, t010.
- **Source:** verified evidence. The newest `chore(deploy): pin platform images to c7652b19a3c4` (`e12e77282f`) carries `86270fa815`: `git merge-base --is-ancestor 86270fa815 c7652b19a3c4` succeeds. Deploy run 50807914013 built that pin, and its `operator-pins.sh operator` step read `bex-controller-manager` on the pinned operator image at 14:00:41Z.
- **Gate cleared:** `pin must carry 86270fa815`. A new `basic-256mb` on production now runs in 512 Mi on `max_connections` 103.
- **Next:** t005 step 3 cites [w6/m1156/t004](../m1156/done/t004.md), walked on dev-6 from `4fc5b27b46`, which carries this milestone's `a68cfa5802`. Then t006 steps 1, 2 and 4 on a disposable `basic-256mb` in `bex-canary`, t007's live readings, and t010.
