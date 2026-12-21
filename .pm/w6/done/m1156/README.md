# w6 · m1156 — A 256 MB Postgres holds the plan's 100 connections: its container has room for bex's own overhead above the plan's RAM

**Worker:** worker6 **Goal:** a new `free` or `basic-256mb` Postgres holds 100 concurrent tenant sessions over TLS with no restart, as Render's `basic_256mb` sells "Max 100 connections", instead of being `OOMKilled` at about 95. PostgreSQL keeps the plan's 256 MB for its own settings (`shared_buffers` 64 MB, `duckdb.max_memory`), every surface still states 256 MB, and the container gets the room bex's own instance manager, extension preloads and per-connection kernel memory need above it, as a Free Key Value's container already does (`tiers.ValkeyTier.ContainerMemory`). **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | `tiers` carries a Postgres plan's container memory beside its RAM — **DONE** | 30m | — |
| [t002](done/t002.md) | A new Cluster runs in the container memory; a running one keeps its resources until a restart it takes anyway — **DONE** | 1h15m | t001 |
| [t003](done/t003.md) | A Postgres's `memory_limit` still reads the plan's RAM on REST, GraphQL, MCP and the dashboard — **DONE** | 45m | t001 |
| [t004](done/t004.md) | Walk it on dev-6: a new `basic-256mb` holds 100 tenant sessions for 60 s, and an existing one keeps its Pod — **DONE** | 45m | t002 |
| [t005](done/t005.md) | ADR009 records the cause and the fix — **DONE** | 20m | t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 30m | t003, t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 30m | t006 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t007, t008 |

## Definition of done

- `cd lego/types && go test ./tiers/...`, `cd lego/operator && make test` and `cd lego/backend && go test ./internal/metrics/...` pass. The tests pin:
  - the container memory of `free` and `basic-256mb` above their 256Mi, and every other plan's equal to its RAM;
  - a new Cluster's `resources` at the container memory, with `shared_buffers` and `duckdb.max_memory` still from the plan's RAM;
  - an existing Cluster's `resources` unchanged while nothing else rolls its Pods, and the container memory once its image, instances, plan or the restart verb rolls them;
  - a Postgres's `memory_limit` series at the plan's RAM when the container's limit is the container memory.
- On dev-6, with this milestone's operator:
  - a new `basic-256mb` on 103 holds 100 concurrent tenant sessions over TLS (`select pg_sleep(60)`, launched 50 ms apart) for 60 s with no restart (same `pg_postmaster_start_time()`, restart count 0, `oom_kill` 0), and the other 10 read SQLSTATE 53300;
  - a `basic-256mb` created before the rollout keeps its Pod UID and start time through it.
- The database's Memory chart, REST `/v1/metrics/memory-limit` and MCP `get_metrics` `memory_limit` read 256 MB for a `basic-256mb`, as Render's API does.
- ADR009 records the cause, the measurements and the fix.

## Source + Goal linkage

- **Source:** promoted from [w6/303](../303.md) by `/loopx w6` on 2026-12-21, from w6/m1152 t005 (2026-12-15).
- **Cause, measured on dev-6 on 2026-12-21** (CNPG 1.30.1, bex's 18.7 operand `f52e1cb7cf`, the Cluster spec `cnpgClusterSpec` builds for a new `basic-256mb`, run as a standalone Cluster in the `dev-6` namespace and deleted afterwards). Each figure is the container cgroup's `memory.current` and `memory.stat`:
  - **Each tenant session costs about 1.9 MiB that cannot be reclaimed:** 1,636 KiB anonymous (the backend's heap and memory contexts, about 1.3 MB of contexts), 228 KiB of page tables and about 95 KiB of slab. Measured with 40 sessions over TLS.
  - **The extension preloads are not the cause.** The same image with only `pg_stat_statements` preloaded and no `local_preload_libraries` cost 1,820 KiB a session, 147 KiB less, and 26 MiB less idle. Each preloaded library adds 4–8 KiB of private pages to a backend. TLS adds about 180 KiB a session (1,798 KiB without it).
  - **The fixed part outgrows what is left of 256 Mi.** CNPG's instance manager is 17.6 MiB anonymous plus about 43 MiB of its own binary's pages. Once `shared_buffers` is warm, shared memory is 78 MiB. With 100 tenant sessions, anonymous, shared and kernel memory reached 186 + 78 + 38 = 302 MiB, before any page cache. So no set of preloads fits 100 sessions in 256 Mi: with `pg_stat_statements` alone, the estimate is still about 290 MiB.
  - **What holds them.** With warm buffers and 110 sessions for 60 s, a 512 Mi container held 100, peaking at 406 MiB, with no restart and `oom_kill` 0. The other 9 read `remaining connection slots are reserved for roles with the SUPERUSER attribute` and 1 read `sorry, too many clients already`, both SQLSTATE 53300. A 384 Mi container was not `OOMKilled`, but the kernel reclaimed the page cache under the 100 m CPU, so 26 of the 110 timed out connecting after 30 s and only 84 connected.
- **Render:** `GET /v1/metrics/memory-limit` reads 268,435,460 bytes (256 MiB) for the reference `basic_256mb` (`dpg-…`, PostgreSQL 17, 1 GB, the database of [postgres-wal-settings.md](../../../../docs/render-artifacts/postgres-wal-settings.md)), and `/v1/metrics/memory` read 155–163 MB with at most 1 active connection (read-only, 2026-12-21, with the Render CLI's login). Render's dashboard draws the database's Memory chart against "Plan limit" ([postgres-connection-limit.md](../../../../docs/render-artifacts/postgres-connection-limit.md)). What Render's container allows beyond 256 MiB is not observable. Render runs no CNPG instance manager inside it, and its plan sells "Max 100 connections" ([compute-plans](https://render.com/docs/compute-plans)).
- **The choice:**
  - Parity-sufficient: give the 256 Mi plans (`free`, `basic-256mb`) a `containerMemory` of 512Mi, exactly as a Free Key Value's 25Mi plan runs in a 64Mi container (`tiers.ValkeyTier.ContainerMemory`, `guaranteedResources(plan.CPU, plan.ServerMemory())` in `keyvalue_controller.go`), whose `memory_limit` reads the plan's 25Mi (`logicalMemoryLimitSeries`, w5/m855). Requests equal limits, so the Pod stays Guaranteed like every datastore.
  - What it costs: 256 Mi more of node memory per small database, and no quota change, since datastore Pods run under `bex-datastore`, which the workspace compute quota does not charge (w2/m247), and the datastore quota room counts no memory (`store/datastore_quota.go`).
  - Rejected: fewer preloads on the smallest plans (measured above: not enough), and a `shared_buffers` below Render's 64 MB (a divergence from the capture).
  - Variants a worker may file, not wait for: a request at the plan's RAM with only the limit raised (Burstable, packs like today), and a figure between 384 and 512 Mi measured the same way.
- **Restarts:** a change to a Cluster's `resources` makes CNPG roll its instances (`clusterPodsRoll`), so writing 512Mi into every running `free` and `basic-256mb` would restart them all at the operator rollout. t002 holds the live `resources` the way w6/m1152 holds `max_connections` (`holdServerConnections`): a running database takes the new container memory with the restart it takes anyway (a new operand digest, a plan change, an added instance, the restart verb, a resume). bex does not schedule maintenance for it ([ADR018 § Maintenance runs](../../../../docs/ADR018/platform-events-integrations.md), signed-off divergence). Read replicas copy the live primary's `resources` (`readReplicaClusterSpec`), so they follow it.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first); the "Datastore connection limits by plan" row of [ADR018](../../../../docs/ADR018/other-datastores-storage.md). [w6/m1152](../../blocked/m1152/README.md) t005 step 3 and t006's probe wait for it.
- **Expected outcome:** an application whose pool is sized to Render's 100 connections on a `basic-256mb` keeps running, instead of every session dropping when the kernel kills PostgreSQL at about its 95th.
- **Why now:** it is the last gate on w6/m1152, whose code is on production since pin `0d34442c686a`. Every new `free` and `basic-256mb` is `OOMKilled` below the plan's limit today.
- **Render parity:** included (t006). No field changes, but the memory limit is shown on every surface, and t006 checks it still reads the plan's 256 MB, as Render's does.
