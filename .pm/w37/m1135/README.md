# w37 · m1135 — Expand `static-server` origin cache with bounded disk-backed LRU and rendezvous peer affinity

**Worker:** worker37 **Goal:** raise per-replica static-site cache capacity from 256 MiB RAM to a bounded node-local disk store (4 GiB default, `<= 32 MiB` objects + variants) with O(1) eviction and coalesce cross-replica cache hits via headless-service rendezvous peer routing so the 2-replica pool acts as one ~8 GiB cache with zero Wasabi double-fetching. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Measure live `bex-platform` node disk headroom and pin the `emptyDir` cache budget](t001.md) | 30m | — |
| t002 | [Add O(1) per-site and global disk-backed LRU cache for `<= 32 MiB` objects and variants](t002.md) | 2h | w37/m1135/t001 |
| t003 | [Add headless peer Service (`bex-static-server-peers`) and rendezvous peer forwarding with safe header/deadline/drain handling](t003.md) | 2h15m | w37/m1135/t002 |
| t004 | [Simplify](t004.md) | 15m | w37/m1135/t003 |
| t005 | [Test coverage](t005.md) | 45m | w37/m1135/t003 |
| t006 | [Closeout](t006.md) | 10m | w37/m1135/t004, w37/m1135/t005 |

## Definition of done

- Live `bex-platform` (`cx33` 80 GB root SSD) disk headroom is measured and recorded in `## Evidence`; `config/staticserver/deployment.yaml` mounts a bounded `emptyDir` at `/var/cache/bex-static` (`readOnlyRootFilesystem: true` preserved) sized from that evidence (default `4 GiB` cache cap, `emptyDir.sizeLimit: 5376Mi`, `limits.ephemeral-storage: 5632Mi`, `requests.ephemeral-storage: 256Mi`).
- `static-server` stores `<= 32 MiB` objects and compressed variants in the bounded disk-backed LRU (with O(1) per-site and global eviction, 4 KiB block accounting, POSIX open-before-unlink reader safety, and an explicit in-RAM index byte cap accounted inside `budget_test.go`'s 50% cgroup ceiling), while negative miss entries remain strictly in RAM (zero disk/inode churn on 404 floods) and `> 32 MiB` streaming objects stay uncached.
- A second headless Service (`static-server-peers` → `bex-static-server-peers`, leaving `bex-static-server`'s immutable ClusterIP untouched) enables rendezvous forwarding keyed by `site.Incarnation + "\x00" + site.Revision + "\x00" + requestPath` with `X-Bex-Static-Hop` peer-verified loop protection, per-write `SetWriteDeadline` extension, no duplicate `CF-Cache-Status`, preserved `Host`/`True-Client-IP`/`X-Bex-No-Accept-Encoding`/`X-Forwarded-Proto`, `DisableCompression: true`, `FlushInterval: -1`, local fallback on peer errors, and graceful drain (`terminationGracePeriodSeconds: 40`, `RollingUpdate maxUnavailable: 0, maxSurge: 1`).
- Multi-replica test confirms 2 replicas fetch each URL from Wasabi once across alternating client hits; `go test -race ./internal/staticserver/... ./cmd/staticserver/...` and `bash scripts/gitops-validate.sh` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm` static-hosting performance diagnosis (`0f1c35c17efe`, agent-verified 2026-12-14, split cleanly from image-pin decoupling in [m1136](../m1136/README.md)): [cache.go](../../../lego/operator/internal/staticserver/cache.go), [staticserver.go](../../../lego/operator/internal/staticserver/staticserver.go), [encoding.go](../../../lego/operator/internal/staticserver/encoding.go), [stream.go](../../../lego/operator/internal/staticserver/stream.go), [proxy.go](../../../lego/operator/internal/staticserver/proxy.go), [budget_test.go](../../../lego/operator/internal/staticserver/budget_test.go), [main.go](../../../lego/operator/cmd/staticserver/main.go), [deployment.yaml](../../../lego/operator/config/staticserver/deployment.yaml), [service.yaml](../../../lego/operator/config/staticserver/service.yaml), [network-policies.yaml](../../../deploy/gitops/base/network-policies.yaml).
- **Goal linkage:** [ADR008](../../../docs/ADR008-vision.md) (Render-grade static-site serving speed) and [ADR029](../../../docs/ADR029-static-sites.md) (bounded Wasabi egress and predictable origin cache hit ratio).
- **Expected outcome:** ~16× per-replica cache capacity (256 MiB → 4 GiB) and ~32× effective pool capacity across 2 replicas (~8 GiB without duplicate cold fetches), sharply cutting Wasabi GET rate, egress, and tail TTFB.
- **Why now:** Each `static-server` pod currently holds only 256 MiB total (32 MiB per site) in Go heap across 2 independent replicas (`proxy` traffic splits 50/50), causing frequent evictions and double origin fetches; decoupling image rollouts so this disk cache survives non-staticserver deploys is tracked separately in [m1136](../m1136/README.md).
- **Render parity:** Omitted — internal `static-server` cache tiering and replica-to-replica routing with no REST, GraphQL, MCP, or dashboard surface change; all HTTP response semantics and headers remain identical to Render.
