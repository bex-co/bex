# w8-routine · m781 — An HA logical-replication publisher on PostgreSQL 13–16 keeps its slots through a failover

**Worker:** worker8 **Goal:** on PostgreSQL 13–16, an enabled publisher with a standby keeps every logical replication slot through a failover or switchover through `pg_failover_slots`, which bex's operands already carry from CloudNativePG's base, so a subscriber continues without being re-created, as it does on 17 and later. **Status:** blocked (t001–t007 done; the user OK'd one paid HA PostgreSQL 16 fixture on 2026-12-14 within the $1 rule, and t008 waits for production cluster access from this host after the 2026-12-18 rebuild, then t009)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Operator: an HA publisher on 13–16 loads `pg_failover_slots` and synchronizes its logical slots — DONE | 1h | — |
| [t002](done/t002.md) | Real PostgreSQL 16 and 13: slots survive a promotion as CloudNativePG configures `pg_failover_slots` — DONE | 45m | t001 |
| [t003](done/t003.md) | bex-api: the enable answer says 13–16 HA publishers keep their slots, and what the enable costs — DONE | 35m | t001 |
| [t004](done/t004.md) | Docs: ADR009 § Lifecycle, ADR092 § Consequences, the ADR018 row and the runbook — DONE | 30m | t002, t003 |
| [t005](done/t005.md) | Render parity — DONE | 20m | t004 |
| [t006](done/t006.md) | Simplify — DONE | 15m | t005 |
| [t007](done/t007.md) | Test coverage — DONE | 45m | t005, t006 |
| [t008](t008.md) | Production replay: a paid HA publisher on 16 fails over with an outside subscriber | 45m | t007 |
| [t009](t009.md) | Closeout | 10m | t008 |

Total: **9 tasks, about 5h05m**.

## Definition of done

1. On a paid HA publisher on PostgreSQL 16 (disposable) in `bex-canary`, enabled through the logical-replication verb with an outside subscriber, `POST /v1/postgres/{id}/failover` in the middle of a write stream keeps the subscription's slot. The subscriber continues without being re-created and loses and duplicates no row (row count and an `md5` over every row equal on both sides).
2. The operator projects the `pg_failover_slots` settings only for an HA publisher running 13–16, and withdraws them cleanly. A tenant parameter cannot set or lift them. 17 and later keep `sync_replication_slots` exactly as before (envtest).
3. A real PostgreSQL 16 primary with a streaming standby, set up as CloudNativePG sets it up with `pg_failover_slots` preloaded, keeps a subscriber's slot through a promotion with every row exactly once. The same holds on 13, or the result on 13 is recorded.
4. The enable answer's 13–16 HA warning no longer says the slots are lost. It says what the enable costs (one restart, a held stream while the standby is down). The runbook, ADR009 § Lifecycle, ADR092 § Consequences and the ADR018 "Logical replication (lifecycle)" row say the same, and no file still claims that bex's image lacks `pg_failover_slots`.

## Source + Goal linkage

- **Source:** inbox note [w8-routine/420](../../done/420.md), moved out of w8-routine/m92 when it closed on 2026-12-04, and promoted by `/loopx w8-routine` the same day.
- **Triage evidence (2026-12-04, `a7d62b70bc`):**
  - **The gap holds.** `syncsLogicalSlots` (`lego/operator/internal/controller/database_publication.go:80`) turns slot synchronization on only from `appv1alpha1.LogicalSlotsCarriedMajor` (17). `failoverWarnings` (`lego/backend/internal/postgres/logical_replication.go:578`) tells an HA publisher on 13–16 that a failover loses every slot.
  - **The image is not the gap.** CloudNativePG's `standard` and `system` images install `postgresql-<major>-pg-failover-slots` on every major up to 18 (`cloudnative-pg/postgres-containers` `docker-bake.hcl`, `extensions` and `extensionsMaxMajor`). The pinned 15.20 base (`ghcr.io/cloudnative-pg/postgresql:15.20-system-bookworm@sha256:457b7cb2…`) carries `/usr/lib/postgresql/15/lib/pg_failover_slots.so` from `postgresql-15-pg-failover-slots 1.2.1-2.pgdg12+2` (read locally with `docker run` on 2026-12-04). `deploy/pg-operand/Dockerfile` builds `FROM ${BASE_IMAGE}` and deletes only TimescaleDB's TSL module. So no new operand digest is needed, and ADR092 D4's fleet-wide restart is not involved.
  - **What CloudNativePG needs (v1.30.1):**
    - Below 17, the webhook refuses `replicationSlots.highAvailability.synchronizeLogicalDecoding` unless a `pg_failover_slots.*` parameter is set (`internal/webhook/v1/cluster_webhook.go` `validateSynchronizeLogicalDecoding`). With one set, it also requires `hot_standby_feedback` and HA replication slots (`validatePgFailoverSlots`).
    - A `pg_failover_slots.*` parameter makes CloudNativePG add the library to `shared_preload_libraries` (`pkg/postgres/configuration.go` `ManagedExtensions`). It then sets `pg_failover_slots.standby_slot_names` to the standbys' HA slots (`CreatePostgresqlConfiguration`). `pg_failover_slots.primary_dsn` and `standby_slot_names` are fixed parameters.
    - `docs/src/postgresql_conf.md` § Enabling `pg_failover_slots` asks for a `pg_hba` rule per database that holds slots. The standby's worker connects to the primary as `streaming_replica` with `dbname=<the slot's database>` (`pg_failover_slots.c` `wait_for_primary_slot_catchup`). CloudNativePG's fixed rules admit `streaming_replica` only to `postgres` and `replication`.
  - **Sizing:** an operator projection with its `pg_hba` rule, a real-PostgreSQL check, the verb's warning, four documents, the closing tasks and a production replay after a pin move. That is about 5h across 9 tasks, more than one sitting.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first). Render documents failover for every paid Postgres ([render.com/docs/postgresql-high-availability](https://render.com/docs/postgresql-high-availability)), and ADR018 holds "Logical replication (lifecycle)" at ◐ because of this gap. The requirement is [ADR009 § Lifecycle](../../../../docs/ADR009-postgresql-management.md#lifecycle-w34m543) (w34-routine/m543); [ADR092 § Consequences](../../../../docs/ADR092-postgres-extension-supply.md#consequences) names this item as its owner.
- **Expected outcome:** a customer publishing from an HA database on 13–16 keeps its subscribers through a failover or switchover, without re-creating each subscription and copying every table again.
- **Why now:** w8-routine/m92 closed on 2026-12-04 without it, and this item now owns the gap. Each HA 13–16 publisher's next failover still forces a full resync, and nothing else depends on this work.
- **Render parity task included:** a failover is requested through REST, GraphQL, MCP and the dashboard, and the subscriber's experience after it is customer-facing. Render's own behavior on failover is still uncaptured ([w34-routine/001](../../../w34-routine/blocked/001.md)).

## Results (2026-12-04)

### t001 — the projection

- **The rule.** `syncsSlotsWithModule` (`lego/operator/internal/controller/database_publication.go`) holds for an HA publisher whose running major and data major are both 13–16. It sets `hot_standby_feedback: on`, `pg_failover_slots.synchronize_slot_names: name_like:%` and `replicationSlots.highAvailability.synchronizeLogicalDecoding: true`, and adds `hostssl all streaming_replica all cert map=cnpg_streaming_replica` to `postgresql.pg_hba`. 17 and later keep `sync_replication_slots` as before. `LogicalSlotsCarriedMajor` became `SyncReplicationSlotsMajor` (failover) and `PgUpgradeLogicalSlotsMajor` (`pg_upgrade`), both 17.
- **Tenant values and read replicas.** Every `pg_failover_slots.*` parameter, in any spelling, is operator-managed on every database (`logicalReplicationParameter`): a tenant value can neither enable the module nor lift the projection's. A read replica's Cluster drops them from the parameters it copies from the primary.
- **CloudNativePG v1.30.1, run from its source** against the projected Clusters. Its admission webhook accepted, at create, an HA publisher on 16 and on 13 (the module), on 18 (native), a 16 one disabled, and a 16 → 17 upgrade before and after `pg_upgrade`. It accepted each update between them: enable, disable, the upgrade's start and its `pg_upgrade` step. It refused the 16 Cluster without the module parameter (`pg_failover_slots extension must be enabled to use synchronizeLogicalDecoding`) and without `hot_standby_feedback`. Its configuration code (`CreatePostgresqlConfiguration`, `pg_hba` rendering) put `pg_failover_slots` last in `shared_preload_libraries`, set `pg_failover_slots.standby_slot_names` to the standby's HA slot, and added the `pg_hba` line after CloudNativePG's fixed rules. The 18 and disabled Clusters rendered neither.
- **Production, read-only on 2026-12-04:** 6 tenant `Database` objects, none with `spec.highAvailability` and none with `spec.logicalReplication`. So no customer database restarts when this rolls out.

### t002 — real PostgreSQL 16.16 and 13.22

- **Setup.** bex's 16 and 13 operand images (the digests in `bexOperandImages`) as two instances, set up as CloudNativePG 1.30.1 renders the projection: the module preloaded, `synchronize_slot_names = 'name_like:%'`, `standby_slot_names` naming the standby's physical slot, `hot_standby_feedback`, `wal_sender_timeout` and `wal_receiver_timeout` 5 s, TLS, `streaming_replica` by client certificate under CloudNativePG's fixed rules plus the added one. A network alias stood in for the `-rw` Service. After each promotion the new primary got the old instance's HA slot and named it in `standby_slot_names`, as CloudNativePG's `reconcilePrimaryHAReplicationSlots` does. An outside `postgres:16-alpine` subscribed `FOR ALL TABLES` without `failover`, and a writer inserted every 20 ms throughout.
- **To reproduce:** the scripts are not kept on the board. Build the two-instance pair from the operand image with `initdb`, `pg_basebackup -S <slot>`, `standby.signal` and the settings above, then run the sequence below with `docker exec … psql`.
- **Results, each the same on 16 and 13:**
  - **The pg_hba rule is needed.** Without it, the standby's worker exited (exit code 1) at its first connection to the slot's database `app`, and no slot reached the standby.
  - **A new slot reaches the standby after 62–63 s**, listed with `active = f`. It shows `active = t` while the worker waits for the primary's slot to pass the standby's position.
  - **A stopped standby holds every subscriber.** For 30 s the subscriber stayed at the same row count while the primary went on (16: 1,646 rows against 2,320). The primary logged `terminating walsender process due to pg_failover_slots.standby_slot_names replication timeout` 6 times, once per `wal_sender_timeout`, and the subscriber reconnected each time. The subscriber moved again 1–2 s after the standby returned.
  - **A clean switchover, then the old primary rejoining without `pg_rewind`.** The subscriber reconnected to the new primary on the same slot. The rejoined instance kept its own copy of `sub` at the position it stopped. On 16 that copy was ahead of the new primary's, and the worker logged `not synchronizing slot sub; synchronization would move it backward` once. It moved the copy to the new primary's position within 60 s on 16 and within 30 s on 13. Nothing needs dropping, so bex-api's standby sweep stays 17+ (`dropStaleSlots` in `standby_slots.go` returns below 17).
  - **A failover by killing the primary, then the old one rejoining through `pg_rewind`.** The promoted instance had `sub`, and the subscriber resumed on it. For the 20 s until the former primary rejoined as the standby, the subscriber received nothing: the new primary waits on the former primary's HA slot. It moved again within 1 s of the rejoin.
  - **Every row exactly once** after the writer stopped: 5,936 rows on 16 and 6,504 on 13, row count and `md5` over every row equal on both sides, the same subscription OID, and no re-created slot.
  - **A PostgreSQL 17 subscriber asking for `failover = true`** against the 16 publisher failed with `could not create replication slot "sub17": ERROR: unrecognized option: failover`, and succeeded without it.

### t003 — the enable answer

- `failoverWarnings`' 13–16 branch now says the standby keeps every slot with no subscription option, that a 13–16 publisher refuses `failover = true`, that publishing from an HA database restarts it once, that a new slot reaches the standby within a minute or two, and that every subscriber waits while the standby is down, and after a failover until the former primary is back. 17+, subscriber and non-HA answers are unchanged.
- An enable whose preload restarts the database can outlast the verb's two-minute wait. It then exits 3 with the change written, and a rerun reads it (the runbook says so).

### t004 — docs

- ADR009 § Failover and switchover (the 13–16 bullet: the rule, the major, the `pg_hba` rule, the costs, the rejoin, tenants and read replicas, the local check), ADR092 § Consequences, the ADR018 "Logical replication (lifecycle)" row (◐ stays for t008 and w34-routine/001) and the runbook's 13–16 bullet. The `bex-postgres` skill in `lego/cli/internal/skills/pack/` and its five plugin copies said a 13–16 failover loses the slots. They now say every subscription keeps its place without `failover`, and the plugin manifests were regenerated (`go run ./hack/plugins`).

### t005 — Render parity

- **Every surface reaches one path.** REST `POST /v1/postgres/{id}/failover` (`rest.go`), GraphQL `failoverDatabase` (`graphql.go`), MCP (`mcp.go`) and the dashboard's HA panel (through `failoverDatabase`) all call `Service.Failover`, which stamps `spec.failoverAt`. The operator's switchover then keeps the slots on 13–16 the same way whichever surface asked. No surface's copy mentions logical slots. The only customer-facing text that said 13–16 slots are lost was the verb's warning and the `bex-postgres` skill, both corrected.
- **Render, re-read 2026-12-04.** [postgresql-high-availability](https://render.com/docs/postgresql-high-availability): the standby "asynchronously replicates", a failover takes "a few seconds", "When the degraded instance becomes healthy again, it becomes the new standby", and "Enabling HA requires a database restart". [postgresql-logical-replication](https://render.com/docs/postgresql-logical-replication) still says nothing about failover, standbys or slots. No drift to file: Render's own failover behavior for slots stays uncaptured under [w34-routine/001](../../../w34-routine/blocked/001.md).

### t006 — simplify

- `/simplify` over the changed operator, types and backend code found no reuse or efficiency issue. It reflowed one comment in `standby_slots.go`.
- `make lint`'s gocyclo then put `cnpgClusterSpec` at 31, over its limit of 30. `logicalSlotSync` now checks the rule itself and returns the `pg_hba` rule its module needs, so `cnpgClusterSpec` has one branch fewer.

### t007 — tests

- **Revert checks, each watched failing:** the 13–16 rule returning false fails `TestLogicalSlotSyncOnlyForHAPublishers`, `TestLogicalSlotSyncWithdraws` and `TestReadReplicaLeavesFailoverSlotsWithThePrimary`. Dropping the `pg_hba` rule, or the data-major condition, fails `TestLogicalSlotSyncOnlyForHAPublishers`. Letting tenant `pg_failover_slots.*` values through fails `TestDeclaredFailoverSlotsSettingsAreDropped`, and copying them to a read replica fails `TestReadReplicaLeavesFailoverSlotsWithThePrimary`. The old 13–16 warning fails `TestFailoverWarnings`.
- **No qualify test.** `scripts/cnpg-operator-qualify.sh` makes a one-node kind cluster, and bex's HA projection asks for `podAntiAffinityType: required`, so a second instance never schedules there. A multi-node qualify cluster is a harness change of its own, so t002 (real PostgreSQL, both majors) and t008 (production) cover the behavior.
- `make test` (operator, envtest included), `make lint` and `go test ./internal/skills/...` (cli) pass. The backend suite runs in the ship gates.

## Unblock record (2026-12-04, `/loopx w8-routine`)

- **Affected:** t008, then t009.
- **Source:** verified evidence. The pin half of the gate cleared; the user's OK has not been given.
- **The pin holds.** Production's newest pin is `34931b9411e2` (`d5946b6034`), and `git merge-base --is-ancestor 2599c4498a 34931b9411e2` holds. `bex-controller-manager` and `bex-api` run the digest that pin set (`sha256:3e23c632…`).
- **Production, read-only.** No tenant `Database` has `spec.highAvailability` or `spec.logicalReplication`, every tenant Cluster has one instance, and no Cluster carries a `pg_failover_slots.*` parameter. The only two-instance Clusters are platform ones on 18, which bex's projection does not manage. So the rollout restarted no database, as t001 expected.
- **Remaining gate:** the user's OK, through `/unblock w8-routine`, to create one paid HA PostgreSQL 16 database of at least 10 GB in `bex-canary` (disposable) for t008. No worker creates it before then.
- **Next, once the OK is recorded:** run t008 as written, then t009.

## Unblock (2026-12-14, `/pm`): the user's paid-walk decision

- **Affected:** t008, then t009.
- **Source:** explicit user decision, 2026-12-14, answering `/pm-brainstorm one aspect of render parity` item 1 ("同意，上限 $1"): a worker may create disposable paid resources for a production walk only in `bex-canary`, at most $1 in all at list price per walk (a cron job's minimum month charge included), deleted within 2 hours and each checked gone (`404`), with no workspace plan or payment-method change. [w4/850](../../../w4/done/850.md) writes the rule into `.claude/skills/loopx/worker.md`.
- **Chosen:** one disposable HA PostgreSQL 16 database of at least 10 GB in `bex-canary`, as t008 describes, deleted as soon as the check is read. Before creating it, the worker totals the HA plan's and storage's list price for the walk's length; if it would pass $1 or 2 hours, it stops and asks.
- **Remaining gates:** none that needs a person; production already carries `2599c4498a`.
- **Next:** the worker runs the walk as written, records each fixture's id marked `(disposable)`, its plan, the minutes it lived and the list-price total under the public-board rules, and closes the milestone when its definition of done holds.

## Park (2026-12-21, `/loopx w8-routine`): production access after the rebuild

- **Affected:** t008, then t009. **Source:** verified evidence. The user's paid-walk decision of 2026-12-14 still stands; what is missing is access.
- **The pin holds.** Production's newest pin is `0d34442c686a` (`c7f5635c2a`, 2026-12-21T07:09Z), and `git merge-base --is-ancestor 2599c4498a 0d34442c686a` holds. On `main` (`3d4fc893af`), `syncsSlotsWithModule` (`lego/operator/internal/controller/database_publication.go:116`) and the 13–16 warning (`lego/backend/internal/postgres/logical_replication.go:610`) are unchanged.
- **Why the walk cannot run from this host.** t008 enables the publisher with the `:8091` verb, which only `kubectl -n bex-system exec deploy/bex-api` reaches (no tenant surface has it). It reads the Cluster's projection and the standby's `pg_replication_slots` through the cluster as well. `bash scripts/ops/fetch-app-kubeconfig.sh` fails: this checkout's `.env` has no `HCLOUD_TOKEN`. With a token the Hetzner API accepts, the rebuilt control-plane nodes are found and their pinned host keys verify, but each one refuses this host's `bex` SSH key (`Permission denied (publickey)`): the 2026-12-18 rebuild replaced that key. w9-routine/m1170 and w10/m1179 wait on the same access.
- **No fixture was created.** Without the enable, the walk could not be finished, so the paid database was not created and nothing was spent.
- **The walk's price, already worked out.** HA needs at least 1 CPU, so the cheapest HA plan is `1c-2g` at $28.00 a month for each of the two instances. 10 GB of storage on each instance is $0.21 per GB-month, so $4.20 a month for both. In all that is $60.20 a month, about $0.083 an hour, or $0.17 for the full two hours (`lego/backend/internal/pricing/pricing.yaml`). That is within the $1 rule.
- **Remaining gate:** your action, through `/unblock w8-routine`: production cluster access from this host with the credentials issued after the rebuild. Put a `HCLOUD_TOKEN` the Hetzner API accepts in this checkout's `.env` (mode 0600). Install the rebuilt cluster's `bex` SSH private key as `~/.ssh/bex`, or name it in `BEX_SSH_PRIVATE_KEY_FILE`. Pin the control-plane host key on this host, through `BEX_SSH_KNOWN_HOSTS` or a `BEX_SSH_KNOWN_HOSTS_FILE` that exists here.
- **Next, once `fetch-app-kubeconfig.sh` succeeds:** run t008 as written on a `1c-2g` HA PostgreSQL 16 with 10 GB in `bex-canary`, marked `(disposable)`, then t009.
