# w9 · m851 — Edge caching stores responses up to 512 MB, as Cloudflare (Render's CDN) does, and ADR018 records retention as Cloudflare's LRU

**Worker:** worker9 **Goal:** a web service's edge cache stores any cache-eligible response up to 512 MiB, the cacheable size Cloudflare documents for the plans Render's CDN runs on (today bex stores up to 128 MiB). ADR018 describes the store's bounded LRU retention as Cloudflare's own policy, leaving only the store's absolute size as a recorded difference. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Measure production nodes' ephemeral-storage headroom and size the per-replica store and fill concurrency | 45m | — |
| [t002](t002.md) | Raise the object cap to 512 MiB and resize the tier's `emptyDir`, ephemeral-storage limit and fill accounting | 1h 30m | t001 |
| [t003](t003.md) | Large objects end to end: a ranged cold miss fills once, a HEAD miss completes, anything over the cap passes through unstored | 1h | t002 |
| [t004](t004.md) | Rewrite ADR018 difference (2) and ADR004 § Capacity: Cloudflare's object cap and LRU retention | 45m | t003 |
| [t005](t005.md) | Production check on `bex-canary`: a 300 MB file is HIT on its second GET, a 600 MB file passes through, no tier pod is evicted | 30m | t004 |
| [t006](t006.md) | Simplify | 20m | t005 |
| [t007](t007.md) | Test coverage | 30m | t005, t006 |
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
- **Goal linkage:** [ADR008 § Render parity first](../../../docs/ADR008-vision.md#render-parity-first). Render's edge cache runs on Cloudflare ([web-service-caching](https://render.com/docs/web-service-caching): "powered by the same global CDN as Render static sites"), so Cloudflare's documented limits are the observable behavior.
- **Expected outcome:** large downloads (installers, media, archives) between 128 MiB and 512 MiB are cached as they are on Render, and the ledger's description of retention matches Cloudflare's own.
- **Why now:** difference (2) is one of the two parity differences in the ledger with no owner (w9/m850 takes the other). It follows w9/m850 because the store size chosen here must fit that milestone's handoff budget.
- **Decision state:** the cap is 512 MiB (binary), not 512,000,000 bytes. This is the `/pm-brainstorm` **recommendation**, following [ADR030 §14](../../../docs/ADR030-pricing.md)'s precedent of erring toward the larger reading, not a user decision. The store's absolute size (Cloudflare's cache is far larger than one service's tier) stays an open difference in ADR018, unsigned. It needs the user's sign-off or a CDN (`w4/742`).
- **Render parity task:** omitted. The milestone changes the tier's internal bounds only. No REST, GraphQL, MCP or dashboard field, verb or copy changes (the dashboard states no size limit), and t004 carries the ADR018 update.
