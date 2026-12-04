# w2 · m768 — Support byte-`Range` requests and `206 Partial Content` edge caching

**Worker:** worker2 **Goal:** the edge cache honors Render's documented `206` default-cacheable status and serves byte-`Range` requests (`206 Partial Content`, `multipart/byteranges`, `416`, `If-Range`) directly from cached `200` disk/memory objects using `staticserver`'s shared Render-calibrated range parser, while streaming oversized (>128 MiB) or uncacheable range responses safely from origin. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Extract `staticserver`'s Render-calibrated `edgeRanges` parser into a shared internal package in `lego/operator/internal/` (no duplicated range logic) | 45m | — |
| [t002](t002.md) | Serve single-range and multi-range (`multipart/byteranges`) `206` / `416` / `If-Range` responses from cached `200` disk & memory entries (`CF-Cache-Status: HIT`, `Age`) | 1.25h | t001 |
| [t003](t003.md) | Handle `Range` cache misses safely: fill cacheable resources with full `GET` (answering the leader with its requested `206`), and pass through oversized (>128 MiB) / uncacheable / upstream `206` responses without breaking streaming | 1h | t002 |
| [t004](t004.md) | Update `docs/ADR004-app-deployment.md` § Edge caching and `docs/ADR018/services-lifecycle.md` L42; add multi-replica peer + Traefik-gzip interaction tests | 30m | t003 |
| [t005](t005.md) | Render parity | 20m | t004 |
| [t006](t006.md) | Simplify | 15m | t005 |
| [t007](t007.md) | Test coverage | 30m | t005 |
| [t008](t008.md) | Closeout | 10m | t006, t007 |

## Definition of done

- `staticserver` and `edgecache` share one `edgeRanges` implementation (`cd lego/operator && go test ./internal/staticserver/... ./internal/edgecache/...` passes).
- Unit tests verify: a cached `200` file answers `Range: bytes=0-9` with `206`, `Content-Range: bytes 0-9/<N>`, `Content-Length: 10`, `CF-Cache-Status: HIT`, `Age`, and zero origin hits; multi-range answers `multipart/byteranges`; unsatisfiable range answers `416` with `Content-Range: bytes */<N>`; invalid/overlapping/>499-spec `Range` falls back to `200`; `If-Range` (strong ETag / HTTP-date match vs mismatch) behaves per RFC 9110 §13.1.5.
- A `Range` request on a cold cacheable resource fills the full `200` once and answers the caller with its `206`; a `Range` request for an oversized (`> MaxObjectBytes`) or `Cache-Control: no-store` resource streams directly from origin without buffering or corrupting the response.
- `Range` against a stored `Content-Encoding`-encoded body never returns corrupted byte offsets; `docs/ADR004-app-deployment.md` § Edge caching and `docs/ADR018/services-lifecycle.md` L42 are updated; `make test` and `make lint` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w2` (2026-12-04, Web Service Edge Caching parity, item 3). Render's live `https://render.com/docs/web-service-caching.md` § Default-cacheable status codes explicitly lists `206` at 120 minutes, and `lego/operator/internal/edgecache/edgecache.go:117` already lists `http.StatusPartialContent` in `defaultTTL`, yet `edgecache.go:514` (`requestEligible`) unconditionally rejects any request with a `Range` header (`DYNAMIC`). Meanwhile, `w6/215` (2026-12-02) already captured Render/Cloudflare's exact byte-range parser in `lego/operator/internal/staticserver/ranges.go`.
- **Goal linkage:** ADR008 § Render parity first, [ADR018 § Services & lifecycle](../../../docs/ADR018/services-lifecycle.md) (`Edge caching (serviceDetails.cache.profile)`), and `w3/done/m488/README.md:32` (*"Range has little effect under today's 6 MiB object cap; revisit with `w3/m489`"*).
- **Evidence boundary:** Byte-range syntax, 499-spec cap, and `416`/fallback behavior come from `w6/215`'s live Render capture; serving `206` slices from a cached `200` object and filling misses with a full `GET` up to `MaxObjectBytes` follows Cloudflare's documented Range caching model.
- **Expected outcome:** Media players, PDF viewers, and resumable download clients receive fast `206 Partial Content` (`CF-Cache-Status: HIT`, `Age`, `Content-Range`, `Accept-Ranges: bytes`) straight from cached disk objects without hitting the web service, while >128 MiB or uncacheable ranges stream cleanly from origin.
- **Why now:** `w3/m489` raised the per-object limit 21× to 128 MiB on disk and `w6/215` already built the Render-calibrated range parser in `lego/operator` — sharing it removes the last reason `Range` was bypassed.
- **Render parity included:** aligns `Range` and `206` edge caching behavior with Render's documented `206` table and captured Cloudflare byte-range semantics, updating ADR004 and ADR018.
