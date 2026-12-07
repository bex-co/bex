# w2 · m767 — Honor `stale-while-revalidate`, `stale-if-error`, `must-revalidate`, and conditional origin revalidation (`REVALIDATED` / `STALE` / `UPDATING`)

**Worker:** worker2 **Goal:** the edge cache implements Render's documented revalidation directives (`stale-while-revalidate`, `stale-if-error`, `must-revalidate`) and conditional origin revalidation (`If-None-Match`/`If-Modified-Since` → upstream `304` → `CF-Cache-Status: REVALIDATED`), amending ADR004 § Edge caching to remove its inaccurate divergence claim. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Retain expired entries within their `stale-while-revalidate` / `stale-if-error` / validator grace windows under existing LRU byte & index bounds; enforce `must-revalidate` — **DONE** | 1h | w2/m766/t002 |
| [t002](done/t002.md) | Implement conditional origin revalidation (`If-None-Match` / `If-Modified-Since` on expired entries → upstream `304` refreshes metadata in place, `CF-Cache-Status: REVALIDATED`) — **DONE** | 1h | t001 |
| [t003](done/t003.md) | Implement coalesced asynchronous `stale-while-revalidate` background refresh (`CF-Cache-Status: UPDATING`/`STALE`, generation-checked so `Purge()` drops in-flight refreshes) — **DONE** | 1h | t002 |
| [t004](done/t004.md) | Implement `stale-if-error` fallback on upstream 5xx (`500`/`502`/`503`/`504`) and transport errors (`CF-Cache-Status: STALE`) — **DONE** | 45m | t002 |
| [t005](done/t005.md) | Amend `docs/ADR004-app-deployment.md` § Edge caching and `docs/ADR018/services-lifecycle.md` L42; verify in `edgecache` unit + two-replica peer tests — **DONE** | 45m | t003, t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 30m | t006 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t007, t008 |

## Render parity check (`t006`, 2026-12-04)

Verified against live `https://render.com/docs/web-service-caching.md` (§ Set revalidation behavior, § Inspecting cache behavior), RFC 5861, RFC 9111, RFC 9213, and Cloudflare `CF-Cache-Status` semantics:

| Clause | Render / Cloudflare / RFC behavior | bex (`edgecache`) | Status |
| --- | --- | --- | --- |
| `stale-while-revalidate=<N>` | Serves stale copy immediately past `expires` while coalescing one async origin refresh (`UPDATING`, or `STALE` if unable to start refresh); subsequent request after refresh sees `HIT` | `lookupForServe` serves stale immediately with accurate `Age` and `CF-Cache-Status: UPDATING` (or `STALE` when `fills` is saturated) and coalesces one detached 30 s-bounded background refresh via `flights` | Match |
| `stale-if-error=<N>` | Serves stale copy (`STALE`) when synchronous refresh hits `500`/`502`/`503`/`504` or transport error; does not trigger on `4xx`; propagates error and evicts once past `expires + stale-if-error` | `decide` returns sentinel `errServeStaleIfError` on `500`/`502`/`503`/`504`; `handleProxyError` serves `STALE` on 5xx and transport errors (settling concurrent waiters cleanly with `STALE`), preserves the entry on failed background SWR refreshes, propagates `4xx` and past-window errors, and evicts once past window | Match |
| `must-revalidate` / `proxy-revalidate` | Blocks stale serving on normal expiry; returns error on origin failure unless `stale-if-error` is explicitly present (RFC 5861 §4) | `canServeSWR` checks `!e.mustRevalidate`, forcing synchronous revalidation; `canServeSIE` still honors explicit `stale-if-error` on `500`/`502`/`503`/`504` and transport errors | Match |
| Combined example (`stale-while-revalidate=60, stale-if-error=3600, public, max-age=1200`) | Fresh `HIT` 0–1200 s; SWR `UPDATING` 1200–1260 s; SIE `STALE` on 5xx/transport error up to 4800 s | Parsed and enforced identically from both `Cache-Control` and `CDN-Cache-Control` | Match |
| `CDN-Cache-Control` vs `Cache-Control` (RFC 9213) | `CDN-Cache-Control` with opt-out or freshness overrides `Cache-Control` completely (including revalidation directives) | `responsePolicyAt` uses `cdn` exclusively when `cdn.hasControl()` (so browser `Cache-Control: max-age=0, must-revalidate` never blocks `CDN-Cache-Control: max-age=60, stale-while-revalidate=30`); revalidation-only `CDN-Cache-Control` merges onto `Cache-Control` while honoring `Cache-Control` opt-outs | Match |
| Conditional origin revalidation (`REVALIDATED`) | Expired entry with `ETag`/`Last-Modified` sends conditional headers to origin; upstream `304` merges headers in place without re-transferring body and returns `REVALIDATED` (or client `304 REVALIDATED`) | `runFlight` attaches stored `If-None-Match`/`If-Modified-Since` (never client's); `handleNotModified` merges RFC 9111 §3.2 headers, reuses the refcounted disk body file without rewriting it, evicts on `304` opt-out, and answers `200`/`304`/`HEAD` with `CF-Cache-Status: REVALIDATED` | Match |
| `Purge()` / `SetProfile()` / deploy invalidation | Empties fresh and stale entries immediately and prevents stale in-flight refreshes from re-populating | `Purge()` clears `entries` and `flights`, increments `generation`, drops in-flight refresh results, and unlinks refcounted disk body files cleanly with zero leaks | Match |
| Bounded retention under disk/index caps | Render/Cloudflare publish no exact validator-grace or background-refresh timeout; bex bounds cache capacity per service | 24-hour `validatorGraceWindow` for validator-only expired entries (still evicted freely under LRU pressure) and 30-second `bgRefreshTimeout` for background SWR refreshes | Bex bounded-cache choice (live paid Render capture gated on `w10/blocked/002`) |

Remaining adjacent Web Service Edge Caching parity items stay tracked separately: `Range`/`206` (`w2/m768`), multi-encoding (`w2/m769`), and dashboard Edge Caching UX (`w2/m770`).

## Definition of done

- Unit tests verify: `stale-while-revalidate=60` serves the stale body immediately after TTL expiry while firing exactly one background origin refresh (subsequent request sees fresh `HIT`); a `Purge()` mid-refresh discards the old entry and prevents the stale in-flight refresh from re-populating.
- `stale-if-error=3600` serves stale (`CF-Cache-Status: STALE`) when the origin returns `500`/`502`/`503`/`504` or resets the connection, and stops serving stale once the `stale-if-error` window expires.
- `must-revalidate` blocks stale serving past TTL (forces synchronous revalidation; returns upstream error if origin fails unless `stale-if-error` is explicitly present per RFC 5861 §4).
- An expired entry carrying `ETag` or `Last-Modified` sends conditional headers to the origin; upstream `304 Not Modified` refreshes TTL/headers without rewriting the body file and returns `CF-Cache-Status: REVALIDATED` (or client `304` when the client's validator also matches).
- `docs/ADR004-app-deployment.md` § Edge caching is amended to remove the inaccurate claim that `stale-while-revalidate` is undocumented for Render, `docs/ADR018/services-lifecycle.md` L42 is updated, and `cd lego/operator && make test && make lint` passes cleanly.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w2` (2026-12-04, Web Service Edge Caching parity, item 2). Live `https://render.com/docs/web-service-caching.md` § Set revalidation behavior explicitly documents: _"Include a combination of the `must-revalidate`, `stale-while-revalidate`, and `stale-if-error` directives. `Cache-Control: stale-while-revalidate=60, stale-if-error=3600, public, max-age=1200`."_ Yet `docs/ADR004-app-deployment.md:519` erroneously wrote _"neither [`Range` nor `stale-while-revalidate`] is documented for Render's edge cache"_, and `lego/operator/internal/edgecache/edgecache.go:621-650` deletes expired entries on lookup while `:725-726` strips validators on fills.
- **Goal linkage:** ADR008 § Render parity first (_"When an ADR, an earlier hardening decision or an existing design conflicts with parity, amend that ADR or design"_) and [ADR018 § Services & lifecycle](../../../../docs/ADR018/services-lifecycle.md) (`Edge caching (serviceDetails.cache.profile)`).
- **Evidence boundary:** Render documents all three directives verbatim and runs on Cloudflare (`CF-Cache-Status: REVALIDATED` / `UPDATING` / `STALE`, RFC 5861 / RFC 9111); the bounded stale-retention cap under LRU disk pressure is bex's bounded-cache choice (live paid Render web-service capture stays gated on `w10/blocked/002`).
- **Expected outcome:** Web services sending Render's documented `stale-while-revalidate` and `stale-if-error` directives serve instant stale hits during background refresh and stay resilient during upstream 5xx/outages; expired entries with validators revalidate cheaply via upstream `304` (`REVALIDATED`); `must-revalidate` prevents stale serving past expiry; and `Purge()`/deploy invalidation still discards stale entries immediately.
- **Why now:** `w3-routine/m488` explicitly deferred `stale-while-revalidate`/`stale-if-error` until after `w3-routine/m489`'s disk-backed per-service tier shipped; `w3-routine/m489` is now live and `w2/m766` lays down the structured directive parser.
- **Render parity included:** amends ADR004/ADR018 and implements Render's documented revalidation directives and `CF-Cache-Status` states (`REVALIDATED`, `STALE`, `UPDATING`).
