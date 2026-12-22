# w1 · m1202 — A standby drops a primary whose node died while the standby was still connecting, so CloudNativePG promotes it with nobody's help

**Worker:** worker1 **Goal:** the `primary_conninfo` CloudNativePG writes for every standby carries TCP keepalives, so a WAL receiver whose primary's node is gone ends within about 10 s at every stage of its connection, and the failover that waits for it goes ahead. **Status:** done (2026-12-22 UTC)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Runbook: recognise a failover held by a WAL receiver, and end that one process — **DONE** | 20m | — |
| [t002](done/t002.md) | Patch 0006: the instance manager writes keepalives into `primary_conninfo`, and into no connection its own Go code opens — **DONE** | 1h | — |
| [t003](done/t003.md) | Drill on a local multi-node cluster: the stall on `bex.7`, then an unaided promotion on the patched build — **DONE** | 1h30m | t002 |
| [t004](done/t004.md) | Publish build `bex.8`, qualify it as a candidate on both architectures, and pin it — **DONE** | 45m | t003 |
| [t005](done/t005.md) | Production: every standby streams with keepalives, with no PostgreSQL restart — **DONE** | 30m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t001, t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 20m | t006 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t007 |

Total: **8 tasks, ~4h50m**.

## Definition of done

1. `deploy/cnpg-operator/patches/0006-*.patch` applies to v1.30.1 after `0001`–`0005`. Its tests show the keepalive keywords in the `primary_conninfo` written for a standby and for a replica cluster's designated primary, and absent from the connection strings the manager's own Go code opens. They fail without the patch.
2. On a local cluster with the two instances on different nodes, a receiver held at `IDENTIFY_SYSTEM` when its primary's node is cut off:
   - on `bex.7`, stays in `pg_stat_wal_receiver` and holds the failover at "Waiting for all WAL receivers to be down" for at least 5 minutes;
   - on the patched build, ends within 10 s of the cut, and CloudNativePG promotes the standby with no manual step.
3. `cnpg-operator-qualify.yml` passes with `operator=candidate` on `bex.8` on arm64 and amd64, and production pins it.
4. On production, every standby's `pg_stat_wal_receiver.conninfo` shows the keepalives, and no PostgreSQL restarted for the roll.
5. A runbook under `docs/runbooks/` names the symptom, the cause and the manual recovery. ADR092 § The CloudNativePG build lists patch 0006.

## Cause (2026-12-21, `/loopx w1`; PostgreSQL 18.6 source, CloudNativePG v1.30.1 `2a35abb46`)

**Neither timeout covers a WAL receiver that is still setting up its connection.**

- **`wal_receiver_timeout` runs only in the streaming loop.** `WalReceiverMain` (`src/backend/replication/walreceiver.c`) checks it after `walrcv_startstreaming` succeeds. Before that come `walrcv_connect`, `walrcv_identify_system`, the timeline history and `START_REPLICATION`. They wait in `libpqsrv_connect_internal` and `libpqsrv_get_result` (`src/include/libpq/libpq-be-fe-helpers.h`), whose `WaitLatchOrSocket` calls have no timeout. libpq's `connect_timeout` is not applied there either.
- **`tcp_user_timeout` needs unacknowledged data or a keepalive probe.** Once the primary's kernel has acknowledged the receiver's query, nothing is outstanding. The first keepalive then waits for the pod's `tcp_keepalive_time`, 7200 s on production.
- **The view reads as if it were streaming.** `WalReceiverMain` sets `WALRCV_STREAMING` and `lastMsgReceiptTime = now` before it connects, and shows its row once the connection is authenticated. So "`streaming`, last message one second after the process started, nothing since" is a receiver that never got an answer to `IDENTIFY_SYSTEM`.
- **CloudNativePG then waits with no limit.** `AreWalReceiversDown` (`pkg/postgres/status.go:352`) holds the failover while any standby has a row in `pg_stat_wal_receiver`.

**It matches the outage.** The node was already failing at 12:39Z. The receiver started at 12:43:28Z, its last message reads 12:43:29Z, and it was still there 18 minutes later. The rebuild of 2026-12-18 replaced that cluster, so its logs were not read again: the match rests on those recorded values and on the reproduction.

**Reproduced locally** with two `postgres:18` containers and a TCP relay between them. The relay read the new receiver's `IDENTIFY_SYSTEM`, never answered it, and then left the network:

| `primary_conninfo` | after the relay is gone |
| --- | --- |
| `tcp_user_timeout=5000`, as CloudNativePG writes it | still `streaming` at 120 s, when the run ended; `last_msg_receipt_time` is its start time, wait event `LibpqwalreceiverReceive` |
| the same plus `keepalives_idle=5 keepalives_interval=1 keepalives_count=5` | ended after 7 s: `could not receive database system identifier and timeline ID from the primary server: … Connection timed out` |

**Exposed today:** production's `kratos-db`, `hydra-db` and `openfga-db` standbys carry `tcp_user_timeout=5000` and no keepalives (read 2026-12-21), and every tenant HA Postgres gets the same string. A read replica's designated primary takes its string from the operator's `libpqParameters` (`lego/operator/internal/controller/database_replicas.go`), which has neither, so it can keep serving stale rows the same way.

## Decision (2026-12-21, `/loopx w1`)

- **Keepalives in `primary_conninfo`, from bex's CloudNativePG build.** `primary_conninfo` is a fixed parameter a Cluster cannot set, and `STANDBY_TCP_USER_TIMEOUT` sets only the timeout that already fails to fire. A `net.ipv4.tcp_keepalive_time` pod sysctl through `spec.podSecurityContext` would also work, but it changes the Pod spec and so replaces every instance's Pod.
- **Written where the file is written, not in `GetPrimaryConnInfo`.** That function also feeds the manager's Go connections (`PrimaryConnectionPool`, `WaitForPrimaryAvailable`, the WAL archive check). `keepalives_idle` is a libpq keyword and not a server setting: pgx sends keywords it does not know to the server as settings, which refuses the connection (`tcp_user_timeout` passes only because PostgreSQL has a setting of that name). `UpdateReplicaConfiguration` (`pkg/management/postgres/configuration.go:259`) is the one place standbys, designated primaries, joins, restores and demotions all go through.
- **What this does not shorten.** A node whose processes are frozen while its kernel still answers acknowledges keepalives, so its receiver ends only once the node fence has powered the server off ([runbook](../../../../docs/runbooks/node-fence.md)). The time CloudNativePG takes to start a failover is [w6/m1094](../../../w6/blocked/m1094/README.md)'s question.

## Source + Goal linkage

- **Source:** promoted from inbox note [w1/289](../289.md), filed from [w1/m700](../m700/README.md)'s production walk (§ Production outage during the walk, 2026-12-15).
- **Goal linkage:** pillar 1 ([ADR008](../../../../docs/ADR008-vision.md)). Sign-in and authorization sit on these databases, and tenant HA Postgres is sold as surviving the loss of its primary's node.
- **Expected outcome:** losing the node under an HA primary costs the normal failover time and needs nobody.
- **Why now:** the next platform node loss can take sign-in down until a person kills a process by hand, and three platform databases are exposed.
- **Render parity omitted:** no REST, GraphQL, MCP or dashboard field, semantic or error shape changes.
