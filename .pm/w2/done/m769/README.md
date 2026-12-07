# w2 · m769 — Preserve origin `br` / `zstd` / `gzip` content encodings without cross-encoding cache poisoning

**Worker:** worker2 **Goal:** the edge cache negotiates and keys canonical content encodings (`br`, `zstd`, `gzip`, `identity`) instead of collapsing every request to a binary `gzip` boolean, stops stripping `br`/`zstd` from browser fills, prevents cross-encoding cache poisoning, and preserves single-fill unencoded sharing (`w3-routine/075`, `w3-routine/077`). **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Replace binary `acceptsGzip` keying with canonical `Accept-Encoding` negotiation (`br`, `zstd`, `gzip`, `identity`, respecting `q=0` refusals and `resourceKey` peer affinity) — **DONE** | 1h | — |
| [t002](done/t002.md) | Guard `decide` and lookup against cross-encoding poisoning: verify stored `Content-Encoding` is accepted by the client and never serve an unaccepted coding — **DONE** | 45m | t001 |
| [t003](done/t003.md) | Extend `unencodedVariant` lookup across all encoding buckets while preserving `w3-routine/075` / `w3-routine/077` bare-`HEAD` and bare-`GET` single-fill behavior — **DONE** | 45m | t002 |
| [t004](done/t004.md) | Add multi-encoding, `q=0`, poisoning-guard, and two-replica peer tests; update `docs/ADR004-app-deployment.md` § Edge caching — **DONE** | 30m | t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 30m | t004 |
| [t007](done/t007.md) | Closeout — **DONE** | 10m | t005, t006 |

## Definition of done

- Unit tests verify: a `br`-capable origin serves `Content-Encoding: br` (`HIT` on repeat) to `Accept-Encoding: gzip, deflate, br` clients, `gzip` to `gzip`-only clients, `zstd` to `zstd`-accepting clients (when origin sends `zstd`), and `identity` to clients without `Accept-Encoding` or with `br;q=0, gzip;q=0`.
- Poisoning regression test: an origin that unconditionally replies `Content-Encoding: br` (or `zstd`) never poisons a `gzip`-only or `identity` client's response.
- An unencoded asset (e.g., `.png` or uncompressed `.css`) filled by a `br, gzip` client is answered `HIT` to a `gzip`-only client, a bare `HEAD`, and a bare `GET` with one origin request total (all existing `w3-routine/075` and `w3-routine/077` tests remain green).
- Multi-replica peer test confirms all encoding variants of a URL hash to the same owner via `resourceKey`.
- `docs/ADR004-app-deployment.md` § Edge caching is updated and `cd lego/operator && make test && make lint` passes cleanly.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w2` (2026-12-04, Web Service Edge Caching parity, item 4). Verified on `origin/main` `18ad748480`: `lego/operator/internal/edgecache/edgecache.go:572-578` keys only on `acceptsGzip`, `:727-731` rewrites upstream `Accept-Encoding` to `"gzip"` or `"identity"` (stripping `br`/`zstd`), and `:745-760` (`decide`) never verifies `Content-Encoding` matches the client/key bucket — allowing an origin returning `Content-Encoding: br` to poison `gzip`-only clients. Meanwhile `lego/operator/internal/controller/edge_compression.go:46-55` passes already-encoded origin responses (`br`/`zstd`/`gzip`) through Traefik untouched.
- **Goal linkage:** ADR008 § Render parity first (Render's CDN preserves Brotli/gzip negotiation and never serves an unaccepted `Content-Encoding`; RFC 9110 §12.5.3) and bandwidth efficiency (customer egress above included plan allowance is billed).
- **Expected outcome:** Modern frameworks (Next.js, Caddy, nginx-brotli, Fastify, Vite) keep serving Brotli/Zstd through the edge cache instead of silently downgrading to gzip, unencoded assets still fill once across all clients, and cross-encoding cache poisoning is impossible.
- **Why now:** Directly complements `w2/m768` (`Range` on encoded vs unencoded representations) and prevents silent compression regressions and corrupt responses when web services enable edge caching.
- **Render parity omitted:** no REST, GraphQL, MCP, or dashboard field, value, or copy changes; this is purely HTTP content-negotiation correctness inside `lego/operator/internal/edgecache/` (with `ADR004` updated in `t004`).
