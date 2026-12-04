# w2 · m766 — Fix `ResponseTTL` `Cache-Control` / `CDN-Cache-Control` / `Expires` directive parsing and `BYPASS` vs `DYNAMIC` eligibility

**Worker:** worker2 **Goal:** `edgecache.ResponseTTL` (and its shared `staticserver/cachestatus.go` caller) matches Render's documented cache-eligibility flowchart and `BYPASS` rules: legacy `Expires: 0`/past-date responses are never cached for 120 minutes, `CDN-Cache-Control` overrides `Cache-Control` without silently falling through to default TTL, non-default status codes report `BYPASS` when uncached and honor explicit `Cache-Control` TTLs on RFC-cacheable statuses, and malformed `max-age`/`s-maxage` values follow RFC 9111 §1.2.2. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Replace ad-hoc `Cache-Control` split with a structured RFC 9111 / RFC 9213 directive parser (`Cache-Control`, `CDN-Cache-Control`, `Expires`) — **DONE** | 1h | — |
| [t002](done/t002.md) | Fix non-default status eligibility (`BYPASS` when uncached; explicit `Cache-Control` TTL on RFC-cacheable non-default statuses; 5xx always uncacheable) — **DONE** | 1h | t001 |
| [t003](done/t003.md) | Verify and align shared `staticserver/cachestatus.go` behavior and unit tests against the updated `ResponseTTL` — **DONE** | 45m | t002 |
| [t004](done/t004.md) | Update `docs/ADR004-app-deployment.md` § Edge caching and `docs/ADR018/services-lifecycle.md` L42 — **DONE** | 30m | t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 20m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 30m | t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t006, t007 |

## Render parity check (`t005`, 2026-12-04)

Verified against live `https://render.com/docs/web-service-caching.md`:

| Clause | Render documented behavior | bex (`edgecache` + `staticserver`) | Status |
| --- | --- | --- | --- |
| Request method & file type | Only `GET`/`HEAD` on matching file types; others `DYNAMIC` | `requestEligible` returns `false` → `CF-Cache-Status: DYNAMIC` | Match |
| `Set-Cookie` & `Vary` | `Set-Cookie` disables caching (`BYPASS`) | `Set-Cookie` and `Vary` beyond `Accept-Encoding` → `(0, "BYPASS")` | Match |
| `CDN-Cache-Control` > `Cache-Control` | `CDN-Cache-Control` takes precedence over `Cache-Control`; `s-maxage` over `max-age` | Active when `CDN-Cache-Control` carries opt-out or freshness; TTL-less/malformed `CDN-Cache-Control` (`public`) falls back to `Cache-Control` | Match |
| `Cache-Control` opt-out | `no-store`, `private`, `no-cache`, `max-age=0`, `s-maxage=0` → `BYPASS` | Structured RFC 9111 §5.2 parser handles quoted params with commas, ignores malformed/negative delta-seconds, clamps overflow to `2^31-1` s | Match |
| `Expires` fallback | RFC 9111 §5.3 (`Expires: 0`/past uncached; future `Expires - Date`) | Honored when neither `s-maxage` nor `max-age` is set; `Expires: 0`/past/`<= Date` → `(0, "BYPASS")`; future → `Expires - Date` (handler clock if `Date` absent) | Match |
| Default-cacheable statuses | `200, 206, 301` (120 m); `302, 303` (20 m); `404, 410` (3 m) | `defaultTTL` matches table verbatim | Match |
| Non-default statuses | Without caching `Cache-Control` → `BYPASS`; with caching `Cache-Control` → eligible | Non-default without explicit freshness → `(0, "BYPASS")`; RFC-cacheable (`203, 204, 300, 307, 308, 405, 414`) cache on explicit positive TTL (`204` hits omit `Content-Length`); other non-5xx excluding `304`/`401` require `public` + TTL; `1xx`/`5xx`/`304`/`401` always `(0, "BYPASS")` | Match |
| `DYNAMIC` vs `BYPASS` | `DYNAMIC` for request-ineligible; `BYPASS` for response opt-out / non-default uncached status / `Set-Cookie` | `decide` preserves `ResponseTTL`'s status (`BYPASS` vs `DYNAMIC` for `text/event-stream`), falling back to `DYNAMIC` only when `status == ""` (e.g., `Content-Length > MaxObjectBytes`) | Match |
| Shared `staticserver` caller | Static-site files keep `MISS`/`HIT`/`BYPASS` (`w4/m703`) | `fileCacheStatus` shares `ResponseTTL(200, hdr)`; default `s-maxage=300` beats bare `Expires: 0`, while `Expires: 0` without `s-maxage`/`max-age` and `CDN-Cache-Control` rules report `BYPASS`/`HIT` accurately | Match |

Bounded follow-ups already tracked separately: revalidation directives (`w2/m767`), `Range`/`206` (`w2/m768`), content encodings (`w2/m769`), dashboard UX (`w2/m770`), and live paid Render capture (`w10/blocked/002`).

## Definition of done

- `ResponseTTL` unit tests cover: `Expires: 0` and past `Expires` → `(0, "BYPASS")`; future `Expires` with `Date` → `Expires - Date`; `CDN-Cache-Control: max-age=60` overrides `Cache-Control: no-store`; `CDN-Cache-Control: public` with `Cache-Control: no-store` does not fall through to 120 minutes; `307`/`308`/`203`/`204` without `Cache-Control` → `(0, "BYPASS")` (not `DYNAMIC`) and with `Cache-Control: public, max-age=60` → `(60s, ...)`; `500`/`502`/`503`/`504` with `Cache-Control: public, max-age=600` → `(0, "BYPASS")` and never cached; malformed/negative `max-age` ignored per RFC 9111 §1.2.2; overflow clamped to `2^31-1` seconds.
- `cd lego/operator && go test ./internal/edgecache/... ./internal/staticserver/...` and `make lint` pass with zero regressions in static-site `CF-Cache-Status` behavior.
- `docs/ADR004-app-deployment.md` § Edge caching and `docs/ADR018/services-lifecycle.md` L42 record the updated response eligibility rules.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w2` (2026-12-04, Web Service Edge Caching parity, item 1). Verified on `origin/main` `18ad748480`: `lego/operator/internal/edgecache/edgecache.go:860-902` (`ResponseTTL`) and `lego/operator/internal/staticserver/cachestatus.go:54` diverge from live `https://render.com/docs/web-service-caching.md` § Cache eligibility, § Setting `Cache-Control` headers, and § Inspecting cache behavior (`BYPASS`).
- **Goal linkage:** ADR008 § Render parity first and [ADR018 § Services & lifecycle](../../../../docs/ADR018/services-lifecycle.md) (`Edge caching (serviceDetails.cache.profile)`).
- **Evidence boundary:** Render's flowchart, default-TTL table, `CDN-Cache-Control` / `s-maxage` precedence, and `BYPASS` rules come verbatim from `render.com/docs/web-service-caching.md`; edge cases on malformed delta-seconds and `Expires: 0` follow RFC 9111 / RFC 9213 (a live paid Render web-service capture stays gated on `w10/blocked/002`).
- **Expected outcome:** Legacy `Expires: 0` / past-date responses are never accidentally cached for two hours; `CDN-Cache-Control` overrides `Cache-Control` cleanly without silently falling through to 120 minutes; non-default status codes report `BYPASS` when uncached and honor explicit `Cache-Control` TTLs on RFC-cacheable statuses; and structured directive parsing gives `w2/m767` a clean foundation.
- **Why now:** Active correctness and stale-content risk for any `origin-controlled-all` web service emitting `Expires: 0`, `CDN-Cache-Control`, or `307`/`308` redirects, and the parser foundation `w2/m767` builds on.
- **Render parity included:** changes tenant-facing HTTP caching eligibility and `CF-Cache-Status` values (`BYPASS` vs `DYNAMIC`) against Render's documented web-service caching rules and its shared `staticserver` caller.
