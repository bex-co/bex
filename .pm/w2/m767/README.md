# w2 · m767 — Honor `stale-while-revalidate`, `stale-if-error`, `must-revalidate`, and conditional origin revalidation (`REVALIDATED` / `STALE` / `UPDATING`)

**Worker:** worker2 **Goal:** the edge cache implements Render's documented revalidation directives (`stale-while-revalidate`, `stale-if-error`, `must-revalidate`) and conditional origin revalidation (`If-None-Match`/`If-Modified-Since` → upstream `304` → `CF-Cache-Status: REVALIDATED`), amending ADR004 § Edge caching to remove its inaccurate divergence claim. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Retain expired entries within their `stale-while-revalidate` / `stale-if-error` / validator grace windows under existing LRU byte & index bounds; enforce `must-revalidate` | 1h | w2/m766/t002 |
| [t002](t002.md) | Implement conditional origin revalidation (`If-None-Match` / `If-Modified-Since` on expired entries → upstream `304` refreshes metadata in place, `CF-Cache-Status: REVALIDATED`) | 1h | t001 |
| [t003](t003.md) | Implement coalesced asynchronous `stale-while-revalidate` background refresh (`CF-Cache-Status: UPDATING`/`STALE`, generation-checked so `Purge()` drops in-flight refreshes) | 1h | t002 |
| [t004](t004.md) | Implement `stale-if-error` fallback on upstream 5xx (`500`/`502`/`503`/`504`) and transport errors (`CF-Cache-Status: STALE`) | 45m | t002 |
| [t005](t005.md) | Amend `docs/ADR004-app-deployment.md` § Edge caching and `docs/ADR018/services-lifecycle.md` L42; verify in `edgecache` unit + two-replica peer tests | 45m | t003, t004 |
| [t006](t006.md) | Render parity | 20m | t005 |
| [t007](t007.md) | Simplify | 15m | t006 |
| [t008](t008.md) | Test coverage | 30m | t006 |
| [t009](t009.md) | Closeout | 10m | t007, t008 |

## Definition of done

- Unit tests verify: `stale-while-revalidate=60` serves the stale body immediately after TTL expiry while firing exactly one background origin refresh (subsequent request sees fresh `HIT`); a `Purge()` mid-refresh discards the old entry and prevents the stale in-flight refresh from re-populating.
- `stale-if-error=3600` serves stale (`CF-Cache-Status: STALE`) when the origin returns `500`/`502`/`503`/`504` or resets the connection, and stops serving stale once the `stale-if-error` window expires.
- `must-revalidate` blocks stale serving past TTL (forces synchronous revalidation; returns upstream error if origin fails unless `stale-if-error` is explicitly present per RFC 5861 §4).
- An expired entry carrying `ETag` or `Last-Modified` sends conditional headers to the origin; upstream `304 Not Modified` refreshes TTL/headers without rewriting the body file and returns `CF-Cache-Status: REVALIDATED` (or client `304` when the client's validator also matches).
- `docs/ADR004-app-deployment.md` § Edge caching is amended to remove the inaccurate claim that `stale-while-revalidate` is undocumented for Render, `docs/ADR018/services-lifecycle.md` L42 is updated, and `cd lego/operator && make test && make lint` passes cleanly.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w2` (2026-12-04, Web Service Edge Caching parity, item 2). Live `https://render.com/docs/web-service-caching.md` § Set revalidation behavior explicitly documents: *"Include a combination of the `must-revalidate`, `stale-while-revalidate`, and `stale-if-error` directives. `Cache-Control: stale-while-revalidate=60, stale-if-error=3600, public, max-age=1200`."* Yet `docs/ADR004-app-deployment.md:519` erroneously wrote *"neither [`Range` nor `stale-while-revalidate`] is documented for Render's edge cache"*, and `lego/operator/internal/edgecache/edgecache.go:621-650` deletes expired entries on lookup while `:725-726` strips validators on fills.
- **Goal linkage:** ADR008 § Render parity first (*"When an ADR, an earlier hardening decision or an existing design conflicts with parity, amend that ADR or design"*) and [ADR018 § Services & lifecycle](../../../docs/ADR018/services-lifecycle.md) (`Edge caching (serviceDetails.cache.profile)`).
- **Evidence boundary:** Render documents all three directives verbatim and runs on Cloudflare (`CF-Cache-Status: REVALIDATED` / `UPDATING` / `STALE`, RFC 5861 / RFC 9111); the bounded stale-retention cap under LRU disk pressure is bex's bounded-cache choice (live paid Render web-service capture stays gated on `w10/blocked/002`).
- **Expected outcome:** Web services sending Render's documented `stale-while-revalidate` and `stale-if-error` directives serve instant stale hits during background refresh and stay resilient during upstream 5xx/outages; expired entries with validators revalidate cheaply via upstream `304` (`REVALIDATED`); `must-revalidate` prevents stale serving past expiry; and `Purge()`/deploy invalidation still discards stale entries immediately.
- **Why now:** `w3/m488` explicitly deferred `stale-while-revalidate`/`stale-if-error` until after `w3/m489`'s disk-backed per-service tier shipped; `w3/m489` is now live and `w2/m766` lays down the structured directive parser.
- **Render parity included:** amends ADR004/ADR018 and implements Render's documented revalidation directives and `CF-Cache-Status` states (`REVALIDATED`, `STALE`, `UPDATING`).
