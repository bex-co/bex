# w37 · m1137 — Emit an immutable per-revision path manifest at publish time to eliminate blind S3 miss probes and oversized-GET aborts

**Worker:** worker37 **Goal:** emit a compact gzipped manifest (`<prefix>.encoded/manifest.json.gz`) alongside static-site revisions and consult it lazily in `static-server` so SPA deep links, pretty-URLs, `404.html` lookups, stored-variant checks, and `> 32 MiB` streaming decisions make zero wasted Wasabi S3 GETs while keeping full backward compatibility with pre-manifest revisions. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Add `identity.StaticManifestKey` and emit gzipped `<prefix>.encoded/manifest.json.gz` from `cmd/static-variants`](t001.md) | 1h30m | — |
| t002 | [Load, cache, and consult the per-revision manifest in `static-server` within bounded RAM and exact candidate precedence](t002.md) | 1h30m | w37/m1137/t001 |
| t003 | [Use `S3Origin.Head` for manifest-known `> 32 MiB` objects and stored variants while keeping legacy revisions on 1-RTT `GetObject`](t003.md) | 45m | w37/m1137/t002 |
| t004 | [Simplify](t004.md) | 15m | w37/m1137/t003 |
| t005 | [Test coverage](t005.md) | 30m | w37/m1137/t003 |
| t006 | [Closeout](t006.md) | 10m | w37/m1137/t004, w37/m1137/t005 |

## Definition of done

- `cmd/static-variants` writes `<prefix>.encoded/manifest.json.gz` (`identity.StaticManifestKey(revisionPrefix)`) recording every published regular file path with its byte size and every actually-written `br`/`gzip` stored variant with its byte size, decoupled from variant compression budget/deadline stops, skipping `.git` segments, staging atomically, and failing open (omitting the manifest) on any walk/stat/non-UTF-8/entry-cap/size-cap error; existing `publish.go` upload, `PurgeJob`, and `registry-migrate` handle it automatically with zero new S3 prefixes.
- `static-server` fetches the manifest lazily via `flights` + `admit` (optional sub-interface on `Origin`, preserving existing test fakes), keys it by `site.cacheKeyOf(manifestKey)`, enforces an uncompressed size cap via `io.LimitReader` on `gzip.NewReader`, accounts manifest heap bytes inside `DefaultCacheBytes`/`perSiteBudget` (`budget_test.go`, respecting `cacheBytes == 0`), caches an absent sentinel only on `ErrNotFound` or permanently invalid/oversized manifests, and fails open on transient S3 errors.
- With a warm manifest: SPA deep links perform **0 S3 GETs** (and create 0 negative cache entries) before resolving to the rewrite target; pretty-URL `/docs/intro` (`docs/intro.html` or `docs/intro/index.html`) performs **1 S3 GET** instead of 2–3; missing `404.html` performs **0 S3 GETs**; non-existent `storedVariant` probes perform **0 S3 GETs**; and manifest-known `> 32 MiB` files/variants use `S3Origin.Head` (plus bounded 64 KiB range sniff only when `identity && text/*` lacks a charset) instead of aborting an unbounded `GetObject`.
- Legacy revisions without a manifest continue on the existing 1-RTT `S3Origin.Get` and fallback probing paths with zero extra RTTs; `docs/ADR029-static-sites.md` documents the manifest key and fallback contract.

## Source + Goal linkage

- **Source:** `/pm-brainstorm` static-hosting performance diagnosis (`0f1c35c17efe`, agent-verified 2026-12-14): [identity.go](../../../lego/operator/internal/identity/identity.go), [cmd/static-variants/main.go](../../../lego/operator/cmd/static-variants/main.go), [publish.go](../../../lego/operator/internal/publish/publish.go), [staticserver.go](../../../lego/operator/internal/staticserver/staticserver.go), [encoding.go](../../../lego/operator/internal/staticserver/encoding.go), [stream.go](../../../lego/operator/internal/staticserver/stream.go), [s3origin.go](../../../lego/operator/internal/staticserver/s3origin.go), [static-s3-read-policy.json](../../../infra/wasabi/static-s3-read-policy.json).
- **Goal linkage:** [ADR008](../../../docs/ADR008-vision.md) (fast SPA deep-link and pretty-URL serving) and [ADR029](../../../docs/ADR029-static-sites.md) (minimizing Wasabi S3 round-trips and aborted large-object egress).
- **Expected outcome:** Cuts cold SPA deep-link latency by 3× Wasabi RTTs (eliminating `path`, `path.html`, and `path/index.html` 404 probes), cuts cold pretty-URL misses by 1–2 RTTs, removes negative-cache pollution from random-path 404 scans, and eliminates wasted `GetObject` starts on `> 32 MiB` files.
- **Why now:** Every static site publish already runs `cmd/static-variants` over `/out` and syncs `<prefix>.encoded/`, so emitting the manifest adds negligible publish time and zero new IAM/purge/migration surface.
- **Render parity:** Omitted — internal publish artifact and `static-server` origin-probe optimization; all Render URL resolution, rewrite, `404.html`, header, and streaming behaviors remain identical.
