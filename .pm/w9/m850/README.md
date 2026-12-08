# w9 · m850 — A web service's edge cache outlives any one tier pod: restarts, evictions and drains keep its keys HIT, as Render's CDN does

**Worker:** worker9 **Goal:** a web service's edge cache is no longer tied to any one of its two tier pods: a proxy restart in place, a deleted or evicted tier pod, and a drained node keep every warmed key answering `CF-Cache-Status: HIT` without a request to the app, and a purge or successful deploy issued while a tier pod is down is still honored when it returns. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Amend ADR004 § Edge caching: the no-stale-entry invariant and the mechanism (emptyDir + handoff, not per-replica volumes) | 45m | — |
| [t002](t002.md) | A proxy restarted in place reloads its store, keeping only entries the current purge, revision and profile allow | 1h 30m | t001 |
| [t003](t003.md) | Hand every tier pod the current purge stamp, and give the tier a PodDisruptionBudget | 1h | t001 |
| [t004](t004.md) | A leaving replica hands its keys to the survivor, and an owner's miss reads a peer's copy before the app | 2h | t002 |
| [t005](t005.md) | Local drill: kill the proxy, delete a tier pod, drain its node; warmed keys stay HIT | 1h | t003, t004 |
| [t006](t006.md) | Production check on `bex-canary` and close ADR018 Edge caching difference (3) | 45m | t005 |
| [t007](t007.md) | Simplify | 20m | t006 |
| [t008](t008.md) | Test coverage | 45m | t006, t007 |
| [t009](t009.md) | Closeout | 15m | t008 |

## Definition of done

- On production, in `bex-canary`, a disposable paid web service with `origin-controlled-all` caching and N warmed keys keeps every key answering `CF-Cache-Status: HIT`, with zero new requests in the app's access log, after each of: (a) the proxy process in one tier pod is killed and restarts in place, (b) one tier pod is deleted, (c) the node under one tier pod is drained.
- A manual purge, and a successful deploy, issued while a tier pod is down or restarting, are honored when it returns: no entry filled before the purge or deploy is ever served again (`MISS` once, then `HIT`).
- The tier carries a PodDisruptionBudget (`maxUnavailable: 1`), so a drain never takes both replicas at once.
- `docs/ADR018/services-lifecycle.md`'s Edge caching row no longer lists difference (3), and `docs/ADR004-app-deployment.md` § Edge caching no longer says "A restarted proxy starts empty".

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w9` (2026-12-07; aspect: web-service edge caching), item 1, filed by `/pmx them to w9`, read against `origin/main@bef57ed39c`.
  - [ADR018 § Services & lifecycle](../../../docs/ADR018/services-lifecycle.md), Edge caching row: "(3) A tier pod that is restarted, evicted, OOM-killed or drained comes back empty, so the keys it owned miss and fill again; Render's CDN is not tied to a pod. (1) is `w4/742`; no item schedules (2) or (3)." It was the only parity difference in the whole ledger with no owner.
  - `lego/operator/internal/edgecache/edgecache.go:561` (`emptyDir`): "A process that restarts cannot know which purges it missed while it was down, so it starts empty". `New` calls it on every start (`edgecache.go:505`).
  - `lego/operator/internal/controller/edge_cache.go`: two replicas (`:83`), stores on an `emptyDir` (`:325`), preferred (not required) anti-affinity, and no PodDisruptionBudget. `annotateEdgeCacheTierPods` withholds the purge stamp from a pod created after the purge (`:439`). The operator has no `policy/poddisruptionbudgets` RBAC today.
  - Render: its edge cache is "powered by the same global CDN as Render static sites" ([web-service-caching](https://render.com/docs/web-service-caching), read 2026-12-07), and only a successful deploy, a manual purge and TTL expiry empty it.
- **Goal linkage:** [ADR008 § Render parity first](../../../docs/ADR008-vision.md#render-parity-first): every customer-facing behavior matches render.com, and a divergence stands only with the user's sign-off in ADR018. Difference (3) has none.
- **Expected outcome:** node maintenance, a MachineHealthCheck replacement, an eviction or a proxy crash no longer empties part of a service's cache. The app sees no burst of refills for keys the cache already held.
- **Why now:** it is the only unscheduled parity difference in the ledger. On 2026-11-19, 0 of 27 production Apps had caching on (ADR004 § Edge caching, Resources and cost), so the storage mechanism can change before any customer's cache depends on it.
- **Decision state:** the mechanism (keep the per-replica `emptyDir`, reload on restart, hand keys off between peers) is the `/pm-brainstorm` **recommendation**, not a user decision. It rests on ADR008 and on Hetzner's limit of 16 volumes per server ([ADR082](../../../docs/ADR082-persistent-disks.md), already consumed by Postgres, Key Value and service disks), which a per-replica volume would spend at two per caching service. t001 records persistent volumes as the alternative. Closing difference (3) is the parity default, so no sign-off is pending.
- **Render parity task:** omitted. The milestone changes the tier's internal storage and peering only. No REST, GraphQL, MCP or dashboard field, verb or copy changes, and t006 carries the ADR018 row update.
