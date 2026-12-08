# w9 · m851 — Edge caching stores responses up to 512 MB, as Cloudflare (Render's CDN) does, and ADR018 records retention as Cloudflare's LRU

**Worker:** worker9 **Goal:** a web service's edge cache stores any cache-eligible response up to 512 MiB, the cacheable size Cloudflare documents for the plans Render's CDN runs on (today bex stores up to 128 MiB). ADR018 describes the store's bounded LRU retention as Cloudflare's own policy, leaving only the store's absolute size as a recorded difference. **Status:** blocked (t001–t004, t006 and t007 done in `f8a8a78045`; t005 waits for production's pin to carry it)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Measure production nodes' ephemeral-storage headroom and size the per-replica store and fill concurrency — **DONE** | 45m | — |
| [t002](done/t002.md) | Raise the object cap to 512 MiB and resize the tier's `emptyDir`, ephemeral-storage limit and fill accounting — **DONE** | 1h 30m | t001 |
| [t003](done/t003.md) | Large objects end to end: a ranged cold miss fills once, a HEAD miss completes, anything over the cap passes through unstored — **DONE** | 1h | t002 |
| [t004](done/t004.md) | Rewrite ADR018 difference (2) and ADR004 § Capacity: Cloudflare's object cap and LRU retention — **DONE** | 45m | t003 |
| [t005](t005.md) | Production check on `bex-canary`: a 300 MB file is HIT on its second GET, a 600 MB file passes through, no tier pod is evicted | 30m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 30m | t005, t006 |
| [t008](t008.md) | Closeout | 15m | t007 |

## Definition of done

- On production, in `bex-canary`, a disposable paid web service with `origin-controlled-all` serving a 300 MB file answers its first GET `MISS` and its second `HIT`, and the app logs exactly one request for it.
- A 600 MB file from the same service passes through, never stored and never filled twice in parallel.
- No tier pod is evicted for ephemeral storage during the check.
- `docs/ADR018/services-lifecycle.md`'s Edge caching difference (2) no longer cites a 128 MiB object cap. It records Cloudflare's 512 MB cacheable limit and Cloudflare's LRU retention, and keeps only the absolute store size as an open difference.
- `docs/ADR004-app-deployment.md` § Capacity states the new bounds.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w9` (2026-12-07; aspect: web-service edge caching), item 2, filed by `/pmx them to w9`, read against `origin/main@bef57ed39c`.
  - ADR018 Edge caching row, difference (2): "a response over 128 MiB passes through uncached, and a service keeps at most 2 GiB (1 GiB per replica, least recently used first out), where Render documents no cap and Cloudflare's default cacheable object limit is 512 MB … no item schedules (2) or (3)".
  - `lego/operator/internal/controller/edge_cache.go:90-93`: `edgeCacheMaxBytes = 1 << 30`, `edgeCacheMaxObjectBytes = 128 << 20`, `edgeCacheFills = 4`, and the `emptyDir` size limit derived from them. The container's ephemeral-storage limit is `2Gi` (`:283`).
  - Cloudflare ([default-cache-behavior](https://developers.cloudflare.com/cache/concepts/default-cache-behavior/), read 2026-12-07): "Free, Pro and Business customers have a limit of 512 MB." ([retention-vs-freshness](https://developers.cloudflare.com/cache/concepts/retention-vs-freshness/)): "Cloudflare uses a Least Recently Used (LRU) algorithm to decide which objects to evict when the cache is full", and retention "is not configurable".
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first). Render's edge cache runs on Cloudflare ([web-service-caching](https://render.com/docs/web-service-caching): "powered by the same global CDN as Render static sites"), so Cloudflare's documented limits are the observable behavior.
- **Expected outcome:** large downloads (installers, media, archives) between 128 MiB and 512 MiB are cached as they are on Render, and the ledger's description of retention matches Cloudflare's own.
- **Why now:** difference (2) is one of the two parity differences in the ledger with no owner (w9/m850 takes the other). It follows w9/m850 because the store size chosen here must fit that milestone's handoff budget.
- **Decision state:** the cap is 512 MiB (binary), not 512,000,000 bytes. This is the `/pm-brainstorm` **recommendation**, following [ADR030 §14](../../../../docs/ADR030-pricing.md)'s precedent of erring toward the larger reading, not a user decision. The store's absolute size (Cloudflare's cache is far larger than one service's tier) stays an open difference in ADR018, unsigned. It needs the user's sign-off or a CDN (`w4/742`).
- **Render parity task:** omitted. The milestone changes the tier's internal bounds only. No REST, GraphQL, MCP or dashboard field, verb or copy changes (the dashboard states no size limit), and t004 carries the ADR018 update.

## Triage (2026-12-07)

**Work.** The premise held on `origin/main` `7dd4b86a0c`. `edge_cache.go:93-96` gave each replica a 1 GiB store, a 128 MiB object cap and four fills, the `emptyDir` 1792 MiB and the container a 2 GiB ephemeral-storage limit, and ADR018's Edge caching difference (2) still cited the 128 MiB cap. No `DO_NOT_DO.md` entry touches it. t001–t004, t006 and t007 are implementable here. t005 needs production's pin to carry the commits, so the milestone parks on it once they ship, as w9/m850 did.

## Measurements and sizing (t001, 2026-12-07)

Read only, through `scripts/fetch-app-kubeconfig.sh`: node capacity and allocatable, the kubelet's `stats/summary` and `configz` per node, and the node image lists against the pods each node runs.

- **Caching Apps:** 0 of 40 production Apps have a cache profile, and no tier Deployment exists (0 of 27 on 2026-11-19).
- **Tenant nodes:** seven `tenant-0` `cx33` nodes take tenant pods; the burst and `lg` nodes carry `bex.co/build-only`. Each has 74.8 GiB of disk and 67.3 GiB of allocatable ephemeral storage. Image filesystem and node filesystem share the disk. The kubelet evicts at `imagefs.available` < 15% (11.2 GiB free) and garbage-collects images from 85% use, the same point, so it reclaims unused images before it evicts a pod.
- **Headroom per node** (GiB; "unused images" is a lower bound, since a node lists at most 50 images):

| node | free | above the eviction threshold | unused images | with them |
| --- | --: | --: | --: | --: |
| `…dmcc2` | 55.3 | 44.1 | 1.6 | 45.7 |
| `…lqd5f` | 40.7 | 29.5 | 5.0 | 34.5 |
| `…mshzd` | 31.1 | 19.9 | 10.1 | 30.0 |
| `…phvvn` | 17.1 | 5.9 | 18.0 | 23.9 |
| `…rlzts` | 44.7 | 33.5 | 5.1 | 38.6 |
| `…wcxvm` | 35.9 | 24.7 | 6.7 | 31.4 |
| `…xlwgw` | 21.6 | 10.4 | 10.4 | 20.8 |

- **Chosen bounds** (`edgecache.Tier*`, projected by `projectEdgeCacheTier`):
  - store per replica **4 GiB** (`TierMaxBytes`), so one 512 MiB object is an eighth of it and 8 GiB per service;
  - fill budget **1 GiB** (`TierMaxFillBytes`): one object at the cap beside the four 128 MiB fills the tier had room for, with the four fill slots kept. A fill reserves its announced length up front, or its bytes as they arrive, and one without room passes through uncached;
  - `emptyDir` `sizeLimit` 4096 + 1024 + 256 (purge headroom, unchanged) = **5376 MiB**;
  - ephemeral storage: limit 5376 + 256 (logs, as before) = **5632 MiB**; request **256 MiB**, unchanged. The scheduler counts requests, not images, so a larger request would not protect the disk. Under node pressure the kubelet evicts the pods furthest over their requests, so a full tier pod goes before an app instance, and its keys refill;
  - in-memory index **32 MiB** (`TierMaxIndexBytes`, set explicitly). The default, a thirty-second of the store, would grow to 128 MiB inside a 192 MiB limit with `GOMEMLIMIT` 150 MiB. 32 MiB is what the 1 GiB store had, so memory stays as it is.
- **Fit:** two caching services' full tier pods on one node take 2 × 5.25 = 10.5 GiB. Above the eviction threshold alone, five of the seven nodes hold them with 1.9× to 4.2× margin. `…xlwgw` (10.4) and `…phvvn` (5.9) hold them once the unused images, which the kubelet reclaims before it evicts any pod, are counted. Every node then has at least 20.8 GiB, about twice what they need. One service's two replicas spread across nodes (preferred anti-affinity), so two tier pods on a node belong to two services.
- **Handoff (w9/m850):** a leaving replica pushes hottest first for its 30-second window, so a full 4 GiB store need not move whole, and what it does not reach refills. A pushed page takes its size from the receiver's fill budget while it arrives, and goes in only where it fits without evicting the receiver's own pages. So the handoff never takes the volume past its limit.

## Implementation (t002–t003, 2026-12-07)

- `internal/edgecache`: `Config.MaxFillBytes` and a byte budget beside the fill slots. A fill reserves its announced `Content-Length` in `decide` before its first byte. With no length announced, `fill.Write` reserves its bytes as they arrive. No room: the announced response is a `MISS` that is not kept, and a fill already streaming discards its copy, as at the cap. A ranged leader then proxies its own `Range` as a `MISS`, not `DYNAMIC`. `receive` (a push or a peek) reserves the record's size, and its callers release it once the entry is stored or dropped. Nothing waits for room. Fills with no announced length that find the budget full at the same moment can all drop out together; their clients still get the whole body, and the next requests fill. The tier's bounds are `TierMaxBytes`, `TierMaxObjectBytes`, `TierMaxFillBytes` and `TierMaxIndexBytes`.
- `internal/controller/edge_cache.go`: the tier pod gets those four as `BEX_EDGE_CACHE_MAX_*_BYTES`, the 5376 MiB `emptyDir` and the 5632 MiB ephemeral-storage limit. The template change rolls each caching service's tier once, onto the operator's image, so the new bounds never run on an old binary (`edgeCacheTierImage`). Production has no caching service.
- `cmd/edge-cache`: reads `BEX_EDGE_CACHE_MAX_FILL_BYTES`.
- **Large objects (t003):** `edgecache_large_test.go` runs the tier's own bounds over bodies generated on the fly and checked byte by byte, never held whole in the test. For 400 MiB, a GET, a cold `Range` and a HEAD miss each reach the app once, store the body, and answer the next request `HIT`. A 600 MiB body passes through on GET, `Range` (the client's own `Range` goes to the app, and the full body is not read) and HEAD (no body is read). Two concurrent clients share one fill at 400 MiB and pass through at 600 MiB. The GET, ranged and HEAD fills each allocate under 64 MiB. A mutant that keeps fills in memory allocates 1280 MiB and fails.
- **No path needed a fix at these sizes.** The fill, the ranged fill and the HEAD fill copy into the temp file through 32 KiB buffers. `cmd/edge-cache` sets no `ReadTimeout`/`WriteTimeout`, and neither the upstream transport nor the peer forwarder sets a response or body timeout, so a large body to a slow client is not cut. Its fill holds its slot and its share of the budget for as long as the client reads, and its waiters are answered from the store once it ends. A peek must arrive within `peekTimeout` (10 s, about 51 MiB/s at the cap) or the owner fills from the app instead. That costs one app request, never a second stored copy. The in-cluster rate was not measured here.

## Docs (t004, 2026-12-07)

ADR018's Edge caching row: difference (2) now records the matched 512 MB cap and LRU retention, quoting both Cloudflare sentences with the read date and the 512 MiB reading as the brainstorm's recommendation. It keeps only the store's absolute size (8 GiB per service) as an unsigned residual, owned by the user's sign-off or `w4/742`. The row's tier and w2/m768 sentences carry the new numbers. ADR004 § Edge caching, Capacity, Resources and Tests, states the bounds, the byte-budgeted fills, the volume and memory arithmetic, the eviction order under node pressure and the t001 headroom.

## Simplify and test coverage (t006, t007, 2026-12-07)

Both ran before t005, which waits for production, as in w9/m850. `/simplify` over the diff dropped a redundant guard from the fill-budget default and kept the hand-written byte budget over `golang.org/x/sync/semaphore`, whose use the tests cannot read. The coverage audit found one test that depended on timing: with no length announced, how many of eight concurrent fills are kept varies, so only the announced case asserts exactly two.

Boundary cases, each killed by a mutant run against the suite:

| case | test | mutant that fails it |
| --- | --- | --- |
| 400 MiB stored, `HIT` next, one app request | `TestTheTierStoresA400MiBResponseOnDiskAndServesItsHitsFromThere` | cap back to 128 MiB; fills kept in memory (1280 MiB allocated) |
| exactly 512 MiB stored, 512 MiB + 1 not (announced and not) | `TestTheTierStoresUpToTheCapAndNotOneByteMore` | cap back to 128 MiB |
| large `Range`, HEAD and concurrent paths at 400 and 600 MiB | `TestALargeRangeMiss…`, `TestALargeHeadMiss…`, `TestConcurrentClientsOfALargeBody…` | cap back to 128 MiB; no release at a flight's end |
| no room: passes through at once as a `MISS`, ranged or not, and fills later | `TestAFillWithNoRoomInTheBudgetPassesThroughWithoutWaiting` | budget never refuses; no up-front reservation; a ranged leader over budget reported `DYNAMIC` |
| concurrent fills hold no more than the budget | `TestConcurrentFillsNeverHoldMoreThanTheBudget` | budget never refuses; no up-front reservation |
| a push with no room is refused, and its share is returned | `TestATransferWithNoRoomInTheBudgetIsRefused` | `receive` reserves nothing; a push releases nothing |
| the tier pod's volume and ephemeral limit hold the store and fills | `TestTheTierIsTwoReplicasOfBexsOwnProxyBesideTheService`, envtest "caches a paid web service in its own tier" | (asserts the projected bounds and their sum) |

The large tests skip under `-short`. In full they add about 4 seconds to `internal/edgecache` locally, and they pass under `-race`.

