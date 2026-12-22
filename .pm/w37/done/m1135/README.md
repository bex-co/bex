# w37 · m1135 — Expand `static-server` origin cache with bounded disk-backed LRU and rendezvous peer affinity

**Worker:** worker37 **Goal:** raise per-replica static-site cache capacity from 256 MiB RAM to a bounded node-local disk store (4 GiB default, `<= 32 MiB` objects + variants) with O(1) eviction and coalesce cross-replica cache hits via headless-service rendezvous peer routing so the 2-replica pool acts as one ~8 GiB cache with zero Wasabi double-fetching. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Measure live `bex-platform` node disk headroom and pin the `emptyDir` cache budget](done/t001.md) — **DONE** | 30m | — |
| t002 | [Add O(1) per-site and global disk-backed LRU cache for `<= 32 MiB` objects and variants](done/t002.md) — **DONE** | 2h | w37/m1135/t001 |
| t003 | [Add headless peer Service (`bex-static-server-peers`) and rendezvous peer forwarding with safe header/deadline/drain handling](done/t003.md) — **DONE** | 2h15m | w37/m1135/t002 |
| t004 | [Simplify](done/t004.md) — **DONE** | 15m | w37/m1135/t003 |
| t005 | [Test coverage](done/t005.md) — **DONE** | 45m | w37/m1135/t003 |
| t006 | [Closeout](done/t006.md) — **DONE** | 10m | w37/m1135/t004, w37/m1135/t005 |

## Definition of done

- Live `bex-platform` (`cx33` 80 GB root SSD) disk headroom is measured and recorded in `## Evidence`; `config/staticserver/deployment.yaml` mounts a bounded `emptyDir` at `/var/cache/bex-static` (`readOnlyRootFilesystem: true` preserved) sized from that evidence (default `4 GiB` cache cap, `emptyDir.sizeLimit: 5376Mi`, `limits.ephemeral-storage: 5632Mi`, `requests.ephemeral-storage: 256Mi`).
- `static-server` stores `<= 32 MiB` objects and compressed variants in the bounded disk-backed LRU (with O(1) per-site and global eviction, 4 KiB block accounting, POSIX open-before-unlink reader safety, and an explicit in-RAM index byte cap accounted inside `budget_test.go`'s 50% cgroup ceiling), while negative miss entries remain strictly in RAM (zero disk/inode churn on 404 floods) and `> 32 MiB` streaming objects stay uncached.
- A second headless Service (`static-server-peers` → `bex-static-server-peers`, leaving `bex-static-server`'s immutable ClusterIP untouched) enables rendezvous forwarding keyed by `site.Incarnation + "\x00" + site.Revision + "\x00" + requestPath` with `X-Bex-Static-Hop` peer-verified loop protection, per-write `SetWriteDeadline` extension, no duplicate `CF-Cache-Status`, preserved `Host`/`True-Client-IP`/`X-Bex-No-Accept-Encoding`/`X-Forwarded-Proto`, `DisableCompression: true`, `FlushInterval: -1`, local fallback on peer errors, and graceful drain (`terminationGracePeriodSeconds: 40`, `RollingUpdate maxUnavailable: 0, maxSurge: 1`).
- Multi-replica test confirms 2 replicas fetch each URL from Wasabi once across alternating client hits; `go test -race ./internal/staticserver/... ./cmd/staticserver/...` and `bash scripts/gitops-validate.sh` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm` static-hosting performance diagnosis (`0f1c35c17efe`, agent-verified 2026-12-14, split cleanly from image-pin decoupling in [w37/m1136](../../blocked/m1136/README.md)): [cache.go](../../../../lego/operator/internal/staticserver/cache.go), [staticserver.go](../../../../lego/operator/internal/staticserver/staticserver.go), [encoding.go](../../../../lego/operator/internal/staticserver/encoding.go), [stream.go](../../../../lego/operator/internal/staticserver/stream.go), [proxy.go](../../../../lego/operator/internal/staticserver/proxy.go), [budget_test.go](../../../../lego/operator/internal/staticserver/budget_test.go), [main.go](../../../../lego/operator/cmd/staticserver/main.go), [deployment.yaml](../../../../lego/operator/config/staticserver/deployment.yaml), [service.yaml](../../../../lego/operator/config/staticserver/service.yaml), [network-policies.yaml](../../../../deploy/gitops/base/network-policies.yaml).
- **Goal linkage:** [ADR008](../../../../docs/ADR008-vision.md) (Render-grade static-site serving speed) and [ADR029](../../../../docs/ADR029-static-sites.md) (bounded Wasabi egress and predictable origin cache hit ratio).
- **Expected outcome:** ~16× per-replica cache capacity (256 MiB → 4 GiB) and ~32× effective pool capacity across 2 replicas (~8 GiB without duplicate cold fetches), sharply cutting Wasabi GET rate, egress, and tail TTFB.
- **Why now:** Each `static-server` pod currently holds only 256 MiB total (32 MiB per site) in Go heap across 2 independent replicas (`proxy` traffic splits 50/50), causing frequent evictions and double origin fetches; decoupling image rollouts so this disk cache survives non-staticserver deploys is tracked separately in [w37/m1136](../../blocked/m1136/README.md).
- **Render parity:** Omitted — internal `static-server` cache tiering and replica-to-replica routing with no REST, GraphQL, MCP, or dashboard surface change; all HTTP response semantics and headers remain identical to Render.

## Evidence

- **Platform node disk headroom (t001, 2026-12-21):** read from each `bex-platform` node's kubelet summary and `configz` (`kubectl get --raw /api/v1/nodes/<node>/proxy/stats/summary` and `…/proxy/configz`, kubeconfig from `scripts/ops/fetch-app-kubeconfig.sh` outside the repository, deleted after the read). Three `cx33` platform nodes, none under `DiskPressure`, each 74.8 GiB root filesystem (`ephemeral-storage` allocatable 67.3 GiB): 25.8, 19.4 and 32.6 GiB used, so 45.9, 52.3 and 39.1 GiB available (images 15.8, 12.4 and 20.7 GiB of it, pod ephemeral storage at most 2.1 GiB), with 4.6 to 4.8 million of 4.9 million inodes free. Kubelet evicts at `nodefs.available<10%` and `imagefs.available<15%` (11.2 GiB) and starts image GC at 85% used. The tightest node keeps 27.9 GiB above the eviction floor, so a full cache (5.25 GiB) leaves it 22.6 GiB; the two `static-server` pods run on different nodes, so no node holds two caches.
- **Pinned budget:** `BEX_STATIC_CACHE_DISK_BYTES=4294967296` (4 GiB) under `emptyDir.sizeLimit: 5376Mi`, `requests.ephemeral-storage: 256Mi`, `limits.ephemeral-storage: 5632Mi`, the defaults this milestone proposed: the headroom does not call for less.

## Closeout (2026-12-21)

Every task is done and the definition of done holds in the code, its tests and the manifests:

- **Disk cache (t002):** `internal/staticserver/cache.go` files every buffered object and variant (`<= 32 MiB`) under `BEX_STATIC_CACHE_DIR` within `BEX_STATIC_CACHE_DISK_BYTES`, charged by 4 KiB blocks, with the index in memory within `BEX_STATIC_CACHE_INDEX_BYTES` (128 MiB, inside the 50% ceiling in `budget_test.go`, which also reads the Deployment's limits). Eviction is least recently used through intrusive lists, O(1) for the cache and for a site (512 MiB on disk, 32 MiB of index). Negative entries and streamed metadata stay in memory. `TestADiskCacheAnswersAsTheMemoryCache` replays 256 requests (eight paths, GET and HEAD, eight header sets, miss and hit) against both caches and gets the same status, headers and bytes; `TestADiskCacheFilesBodiesOnly` makes 1,000 misses and a 33 MiB stream create no file; `TestConcurrentReadsSurviveEvictions` runs 16 goroutines against an eight-block budget under `-race` with no failed read and no descriptor left open.
- **Peer routing (t003):** `config/staticserver/service-peers.yaml` adds the headless `bex-static-server-peers`; `bex-static-server` is unchanged. `internal/staticserver/peers.go` forwards each live site's GET and HEAD to its rendezvous owner (`edgecache.Rendezvous`, the web services' cache tier's), with `DisableCompression`, `FlushInterval: -1`, the visitor's forwarding headers and address, a hop marker trusted only from a peer's IP, a write deadline extended at each write, and local serving when the owner does not answer. `TestAPoolFetchesEachPathOnce` alternates 24 paths over two replicas in four codings: one store GET each, one `CF-Cache-Status`, the same headers from either replica.
- **Drain:** `terminationGracePeriodSeconds: 40`, `RollingUpdate` with `maxUnavailable: 0, maxSurge: 1`, a 10 s drain window and 25 s shutdown grace (`TestTheDeploymentGivesTheDrainItsBound`, `TestServeDrainsBeforeItStops`).
- **Checks:** `go test -race ./internal/staticserver/... ./cmd/staticserver/... ./internal/edgecache/...`, `make lint` and `scripts/gitops-validate.sh` pass (locally without `promtool test rules`, which this change does not touch and which ran past 20 minutes here; `gitops.yml` runs it whole).

Deviations from the tasks as written, each for the reason given:

- **One level of 256 shard directories** (`<dir>/<xx>/<file>`), not `<xx>/<yy>`: a second level adds up to 65,536 directories whose blocks (up to 256 MiB) the block charges cannot see.
- **No temp file and rename:** each file gets a new name, and its entry is listed only once the file is written and closed, so no reader can find a partial one; a restart empties the directory.
- **Readers hold the file, not only its descriptor:** an entry evicted while a response reads its file keeps the file and its charge until the last reader closes it, so eviction never fails a reader and files never outgrow their budget, which open-before-unlink alone left uncounted.
- **The owner key is `Site.cacheKey(requestPath)`**: the App's UID, its revision prefix and the path, the identity the DoD names (UID, revision, path, no coding), shared with the cache's own key.
- **No `/readyz` flip:** readiness stays the TCP probe `scripts/gitops-validate.sh` pins (w4/m162), and Kubernetes withdraws a terminating pod from both Services by itself, as `cmd/activator` relies on.
- **The egress policy needed a peer rule:** `deploy/gitops/base/static-server-egress.yaml` default-denies pod destinations, so it now admits the static-server pods on 8080 alone, a shape `scripts/gitops-validate.sh` holds.
