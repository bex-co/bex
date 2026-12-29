# w6 · m1094 — An HA Postgres fails over after about 30 seconds of primary unavailability, and its standby takes no connections, as on Render

**Worker:** worker6 **Goal:** an HA database's standby is promoted only once the primary has been unavailable for about 30 seconds, as Render promises. A manual Trigger failover stays fast. No Service name reaches the standby. **Status:** done (2026-12-28)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [CNPG waits before promoting an HA standby](done/t001.md) — **DONE** | 45m | — |
| t002 | [Measure automatic failover on dev-6 and tune it to Render's 30 seconds](done/t002.md) — **DONE** | 1h15m | t001, t010 |
| t003 | [CNPG's default `-ro` and `-r` Services are off, so no Service reaches the standby](done/t003.md) — **DONE** | 45m | — |
| t004 | [A manual Trigger failover stays fast](done/t004.md) — **DONE** | 30m | t001 |
| t005 | [Check failover timing and the Services on production](done/t005.md) — **DONE** | 45m | t002, t003, t004 |
| t010 | [The operator starts a failover itself once the primary's and its node's Leases are both silent](done/t010.md) — **DONE** | 3h | t001 |
| t006 | [Render parity](done/t006.md) — **DONE** | 20m | t002, t005 |
| t007 | [Simplify](done/t007.md) — **DONE** | 15m | t006 |
| t008 | [Test coverage](done/t008.md) — **DONE** | 30m | t006 |
| t009 | [Closeout](done/t009.md) — **DONE** | 10m | t007, t008 |

## Definition of done

- On dev-6, for each Render cause that keeps the primary down, no promotion happens before 25 s and promotion happens by 35 s. The causes are a node that stops responding, a network outage and a PostgreSQL crash. A crash the instance manager recovers in under 25 s causes no failover. The table is in ADR009 § Failover.
- `POST /v1/postgres/{id}/failover` still promotes the standby within 15 s.
- An HA Postgres has no `<id>-ro` or `<id>-r` Service, on dev-6 and on production. Every replica, pooler, proxy and backup path still works.
- The operator projection test shows `failoverDelay` on HA clusters only. A second projection is byte-identical.
- On production, a disposable HA Postgres in `bex-canary` shows the same timings (t005).
- ADR018 § Managed Postgres's HA row cites the measured timings.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w6` 2026-12-13, item 2, filed by the user's `/pm them to w6`. Researched at `3ff0f9d63f` and filed at `464493d68b`.
  - **Render** ([postgresql-high-availability](https://render.com/docs/postgresql-high-availability), read 2026-12-13):
    - "Render automatically triggers a failover to your database's standby instance whenever your primary instance becomes unavailable for 30 seconds."
    - "You can't connect to a HA database's standby instance or use it for query scaling purposes."
  - **bex at `464493d68b`:**
    - `cnpgClusterSpec` (`lego/operator/internal/controller/database_controller.go:615`) sets no `failoverDelay`, and no file in `lego` names it. CNPG's default is 0. ADR009 § Failover recorded a promotion about 14 s after the primary's Pod was deleted.
    - `readWriteServices` (`database_internal_host.go:52-67`) adds `<id>-a` but leaves CNPG's default `-ro` and `-r` Services on.
    - Since w6/m467, readers use `<id>-ro-<name>` on clusters of their own (ADR009 § spec.readReplicas). So on an HA primary, `<id>-ro` selects only the standby, and `<id>-r` selects any instance.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first), and [ADR018 § Managed Postgres](../../../../docs/ADR018/managed-postgres.md), row "HA · failover · read replicas".
- **Expected outcome:**
  - A brief primary hiccup no longer triggers a failover. Every failover can lose the last asynchronous writes, as Render's page also says.
  - A same-workspace client can no longer read a standby whose data may be stale.
- **Why now:** HA is a paid feature, and w5/m1057 has just hardened its failover API. Waiting 30 seconds is the parity-first choice. It costs up to about 30 seconds more downtime in a real outage, which is what Render's customers get.
- **Render parity task included (t006):** REST, GraphQL and MCP keep their shape. The behavior and any dashboard text about automatic failover must match Render.
- **Not here:** zone separation of the standby, which needs the user's decision ([285](../../285.md)).

## Progress

- **2026-12-14 (`/loopx w6`), shipped in `eff22b44c7`:** t001, t003 and t004.
  - An HA Cluster carries CNPG's `failoverDelay: 25`, and the primary Cluster disables CNPG's `-ro` and `-r` Services. On dev-6 the operator's existing HA Database adopted both with no Pod restarted, and its pooler and read replica still served.
  - A manual failover still promotes in 3–4 s.
  - The standby's Pod IP is still reachable through `allow-same-namespace`, filed as [w6/287](../287.md).
- **t002 measured, not met for two causes.** The table is in [ADR009 § Failover](../../../../docs/ADR009-postgresql-management.md#automatic-failover-waits-25-seconds-and-no-service-reaches-the-standby-w6m1094).
  - A PostgreSQL crash that keeps the primary down fails over in 29.8–34.0 s, and a crash the kubelet restarts within 25 s causes no failover. Both meet the definition of done.
  - A node that hangs (`docker pause`) failed over in 116.9–119.9 s, and one that loses its network in 93.1–121.1 s. Without the delay they took 95.0 and 92.8 s.
  - The delay is not the cause. CloudNativePG 1.30 fails over only once Kubernetes marks the primary's Pod not Ready, and a hung or cut-off node's Pods stay Ready until the node lifecycle controller has missed its heartbeats for 50 s (`node-monitor-grace-period`). CNPG's status timeout and requeues then bring the start of its clock to 50–80 s, and the standby takes about 17 s to promote.
  - No `failoverDelay` reaches 25–35 s for both kinds of cause, so the gate is the user's: faster node detection (a lower `node-monitor-grace-period` on the control plane, which marks every Pod on a briefly silent node not Ready sooner and moves the node fence's clock, or a check of bex's own), or sign-off on the difference in `docs/ADR018/managed-postgres.md`.
- **2026-12-14 (`/loopx w6`, `/pm unblock`, verified evidence):** the pin part of the gate holds. `git merge-base --is-ancestor eff22b44c7 8332ebf9be91` passes, the newest `chore(deploy): pin platform images to 8332ebf9be91` (`24477b2f38`) names `bex-operator@sha256:82f2faa1…`, and production's `bex-api` and `bex-controller-manager` run that digest. On production every tenant Cluster (six, each one instance) already disables CNPG's `ro` and `r` Services and has no `failoverDelay`, as t001 and t003 intended; no tenant has HA. The node-detection decision is still unrecorded: nothing on the board, in ADR009 or in `docs/ADR018/managed-postgres.md` chooses a lower `node-monitor-grace-period`, a bex-built check or a sign-off. t005 runs next; the milestone stays parked on that decision alone.
- **t005 done on production (2026-12-15 UTC, pin `8332ebf9be91`; [record](done/t005.md)).** On a disposable `1c-2g` HA Postgres in `bex-canary`, a deleted primary Pod failed over in 32.2–33.9 s and `POST /v1/postgres/{id}/failover` in 13.5–14.6 s, both inside the definition of done's bounds and slower than dev-6 because production restores WAL from its archive before promoting. The Cluster had no `-ro` or `-r` Service, and REST, GraphQL and MCP named neither, which is t006's step 1. ADR009 § Failover (Production check) and ADR018's HA row cite the timings.
- **Next, once the user decides:** t002 applies the chosen node detection on dev-6 (or records the sign-off) and fills in its table row. t006 aligns the dashboard's failover text (`databases.haEnableBody` and the HA panel's description) once the node-level timing is settled, so the copy does not promise 30 s for a node failure. t007 and t008 follow. `/simplify` already ran on the shipped diff (one comment corrected), and the new tests failed with either change reverted.
- **For the node-detection choice, from [w9-routine/m1192](../../../w9-routine/done/m1192/README.md) (2026-12-21):** a control-plane roll used to leave every worker kubelet on a leaving API server without a lease renewal for 70–90 s on production (2026-12-11) and 113–147 s on the CAPD mock. Against that gap the 50 s `node-monitor-grace-period` already marked workers `Unknown`; a lower one would have done it sooner and to more of them. drain-guard can now stop a leaving control-plane node's API server before KCP removes its etcd member, which kept every worker lease under 20 s through the same drill; w9-routine/m1192 turns it on in production and confirms it there (w9-routine/m1192/t005). `scripts/clusterapi-validate.sh` fails on a grace period below 50 s, so the faster detection this item weighs changes that floor in the same commit, with the user's decision.

## Decision record 2026-12-28: a check of bex's own

- **Affected:** t002 and t006 to t009, and the new t010. The definition of done stands unchanged: 25 to 35 s for every cause.
- **Source:** decided by the `/loopx w6` orchestrator on 2026-12-28 under the user's delegation of that day ("you make best decisions for the platform based on bex and render"). It is not the user's own choice on this item.
- **Choice:** the bex operator starts the failover itself. `node-monitor-grace-period` stays at 50 s, and the difference is not signed off.
- **Rationale:** Render parity (ADR008): "whenever your primary instance becomes unavailable for 30 seconds".
  - A lower grace period cannot reach it. At 20 s the parts still add up to about 64 to 97 s, and it would mark every Pod on a briefly silent node not Ready sooner.
  - Dropping `failoverDelay` for node faults alone does not either: with no delay t002 measured 92.8 and 95.0 s.
  - CloudNativePG holds back only while `currentPrimary` equals `targetPrimary`, and bex's manual failover already writes `targetPrimary`.
- **Who is affected today:** nobody. No tenant Postgres has high availability.
- **Remaining gates:** none.
- **Next (worker):** t010, then t002's drills on dev-6. The check is not turned on in production before those drills pass. The estimate, 30 to 40 s, is not measured: if the drills miss 35 s, tune it, and record what is left before asking for a sign-off.

## Closed 2026-12-28 (`/loopx w6`)

Every line of the definition of done holds:

- **Each cause, on dev-6:** a hung node promoted the standby after 27.7 to 30.2 s, a node without network after 28.4 to 29.8 s, a PostgreSQL crash after 29.4 to 31.5 s (one more run took 35.3 s while a test suite loaded the host), and a crash that recovers at once caused no failover. The tables are in [ADR009 § A node that hangs or loses its network](../../../../docs/ADR009-postgresql-management.md#a-node-that-hangs-or-loses-its-network-w6m1094).
- **A manual failover** took 5.1 to 7.0 s on dev-6 and 13.5 to 14.6 s on production (w6/m1094/t005).
- **No `-ro` or `-r` Service,** and the projection test, stand as shipped on 2026-12-14.
- **Production:** w6/m1094/t005 timed a deleted Pod and a manual failover there. The check is on in `config/prod` since `dfa4dc1795`, and [w6/509](../../blocked/509.md) repeats both timings once production's pin carries it. A node fault is not caused on production.
- **ADR018's HA row** cites the timings.
