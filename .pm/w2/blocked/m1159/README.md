# w2 · m1159 — Render SDK TypeScript v1.16.0 and Python v1.15.0: adopt them, with `connectHost` so the first exec reuses a warm connection

**Worker:** worker2 **Goal:** Render's Python SDK 1.15.0 and TypeScript SDK 1.16.0 run unmodified against bex and pass; a sandbox's create and retrieve answer `connectHost`, the host of its connect URIs, which answers the SDKs' `GET /warmup`; and the SDKs' new error metadata reads bex's headers. **Status:** blocked

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Bump the SDK compat pins to Python 1.15.0 and TypeScript 1.16.0 — **DONE** | 30m | — |
| [t002](done/t002.md) | A sandbox answers `connectHost`, and that host answers `GET /warmup` — **DONE** | 1h | t001 |
| t003 | [The scenarios assert the SDKs' new behaviour against bex](t003.md) | 1h15m | t002 |
| t004 | [The ledgers say what the SDKs drove](t004.md) | 30m | t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 30m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 40m | t005 |
| t008 | [Closeout](t008.md) | 10m | t003, t004, t006, t007 |

Total: **8 tasks, ~4h55m**.

## Definition of done

1. `scripts/render-sdk-compat.sh` pins Python 1.15.0 and TypeScript 1.16.0, both suites pass on production at a recorded pin, and `bash scripts/render-schema-drift.sh` reports no SDK release drift.
2. REST create and retrieve of a sandbox carry `connectHost`, the host of its connect URIs, and `GET https://<connectHost>/warmup` answers 204 without a credential.
3. In both suites, an SDK error from bex carries `requestId` (from `rndr-id`), and a 429 carries `retryAfter` and `rateLimit`.
4. The first-exec timings with and without the warm-up are recorded.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w2` (2026-12-14), item 4, filed by `/pm them for w2`. render-oss/sdk releases `typescript/v1.16.0` and `python/v1.15.0` (2026-12-14) and their commits named in t001.
- **Goal linkage:** [ADR104](../../../docs/ADR104-sandbox-render-parity.md): Render's unmodified SDKs drive bex sandboxes; [ADR008 § Render parity first](../../../docs/ADR008-vision.md#render-parity-first).
- **Expected outcome:** the SDKs' faster first exec works on bex, and their typed errors carry bex's request id and rate-limit state.
- **Why now:** the drift script fails on SDK releases past the pins; without `connectHost` bex silently loses Render's latency improvement; and the regenerated clients read the REST answers w2/m1156 changes.
- **Render parity task included** (t005): REST gains a sandbox field and an unauthenticated path.
- **Not here:** several shared filesystems per sandbox (w2/m1160); the ports error codes (w2/m1156 t002).
