# w37 · m1137 — Emit an immutable per-revision path manifest at publish time to eliminate blind S3 miss probes and oversized-GET aborts

**Worker:** worker37 **Goal:** emit a compact gzipped manifest (`<prefix>.encoded/manifest.json.gz`) alongside static-site revisions and consult it lazily in `static-server` so SPA deep links, pretty-URLs, `404.html` lookups, stored-variant checks, and `> 32 MiB` streaming decisions make zero wasted Wasabi S3 GETs while keeping full backward compatibility with pre-manifest revisions. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Add `identity.StaticManifestKey` and emit gzipped `<prefix>.encoded/manifest.json.gz` from `cmd/static-variants`](done/t001.md) — **DONE** | 1h30m | — |
| t002 | [Load, cache, and consult the per-revision manifest in `static-server` within bounded RAM and exact candidate precedence](done/t002.md) — **DONE** | 1h30m | w37/m1137/t001 |
| t003 | [Use `S3Origin.Head` for manifest-known `> 32 MiB` objects and stored variants while keeping legacy revisions on 1-RTT `GetObject`](done/t003.md) — **DONE** | 45m | w37/m1137/t002 |
| t004 | [Simplify](done/t004.md) — **DONE** | 15m | w37/m1137/t003 |
| t005 | [Test coverage](done/t005.md) — **DONE** | 30m | w37/m1137/t003 |
| t006 | [Closeout](done/t006.md) — **DONE** | 10m | w37/m1137/t004, w37/m1137/t005 |

## Definition of done

- `cmd/static-variants` writes `<prefix>.encoded/manifest.json.gz` (`identity.StaticManifestKey(revisionPrefix)`) recording every published regular file path with its byte size and every actually-written `br`/`gzip` stored variant with its byte size, decoupled from variant compression budget/deadline stops, skipping `.git` segments, staging atomically, and failing open (omitting the manifest) on any walk/stat/non-UTF-8/entry-cap/size-cap error; existing `publish.go` upload, `PurgeJob`, and `registry-migrate` handle it automatically with zero new S3 prefixes.
- `static-server` fetches the manifest lazily via `flights` + `admit` (optional sub-interface on `Origin`, preserving existing test fakes), keys it by `site.cacheKeyOf(manifestKey)`, enforces an uncompressed size cap via `io.LimitReader` on `gzip.NewReader`, accounts manifest heap bytes inside `DefaultCacheBytes`/`perSiteBudget` (`budget_test.go`, respecting `cacheBytes == 0`), caches an absent sentinel only on `ErrNotFound` or permanently invalid/oversized manifests, and fails open on transient S3 errors.
- With a warm manifest: SPA deep links perform **0 S3 GETs** (and create 0 negative cache entries) before resolving to the rewrite target; pretty-URL `/docs/intro` (`docs/intro.html` or `docs/intro/index.html`) performs **1 S3 GET** instead of 2–3; missing `404.html` performs **0 S3 GETs**; non-existent `storedVariant` probes perform **0 S3 GETs**; and manifest-known `> 32 MiB` files/variants use `S3Origin.Head` (plus bounded 64 KiB range sniff only when `identity && text/*` lacks a charset) instead of aborting an unbounded `GetObject`.
- Legacy revisions without a manifest continue on the existing 1-RTT `S3Origin.Get` and fallback probing paths with zero extra RTTs; `docs/ADR029-static-sites.md` documents the manifest key and fallback contract.

## Source + Goal linkage

- **Source:** `/pm-brainstorm` static-hosting performance diagnosis (`0f1c35c17efe`, agent-verified 2026-12-14): [identity.go](../../../../lego/operator/internal/identity/identity.go), [cmd/static-variants/main.go](../../../../lego/operator/cmd/static-variants/main.go), [publish.go](../../../../lego/operator/internal/publish/publish.go), [staticserver.go](../../../../lego/operator/internal/staticserver/staticserver.go), [encoding.go](../../../../lego/operator/internal/staticserver/encoding.go), [stream.go](../../../../lego/operator/internal/staticserver/stream.go), [s3origin.go](../../../../lego/operator/internal/staticserver/s3origin.go), [static-s3-read-policy.json](../../../../infra/wasabi/static-s3-read-policy.json).
- **Goal linkage:** [ADR008](../../../../docs/ADR008-vision.md) (fast SPA deep-link and pretty-URL serving) and [ADR029](../../../../docs/ADR029-static-sites.md) (minimizing Wasabi S3 round-trips and aborted large-object egress).
- **Expected outcome:** Cuts cold SPA deep-link latency by 3× Wasabi RTTs (eliminating `path`, `path.html`, and `path/index.html` 404 probes), cuts cold pretty-URL misses by 1–2 RTTs, removes negative-cache pollution from random-path 404 scans, and eliminates wasted `GetObject` starts on `> 32 MiB` files.
- **Why now:** Every static site publish already runs `cmd/static-variants` over `/out` and syncs `<prefix>.encoded/`, so emitting the manifest adds negligible publish time and zero new IAM/purge/migration surface.
- **Render parity:** Omitted — internal publish artifact and `static-server` origin-probe optimization; all Render URL resolution, rewrite, `404.html`, header, and streaming behaviors remain identical.

## Closeout (2026-12-22)

Every definition-of-done item holds in code and is pinned by tests, `-race` included:

- **Publish.** `cmd/static-variants` writes `<prefix>.encoded/manifest.gz` (`identity.StaticManifestKey`). It lists every regular non-`.git` file with its size, including after the byte or time budget stops the variants, and only the variants it wrote. It writes none, silently and leaving no partial file, for an unreadable directory, a non-UTF-8 path or a list past `maxManifestBytes` (`TestTheStepStopsCleanlyAtItsByteBudget`, `TestTheStepLeavesGitMetadataOut`, `TestTheStepWritesNoManifestItCannotBeSureOf`).
- **Server.** The static server reads the manifest lazily through the cache, `flights` and `admit`, keyed by `cacheKeyOf`. It reserves the size the gzip trailer records from the fetch byte budget before decompressing, and charges the manifest to its site's cache share, at most a quarter of it. It caches an absent sentinel only for a missing, unreadable or oversized manifest, serves without a manifest after a transient failure or a shed, and reads none with `cacheBytes == 0`.
- **Store requests.** With a warm manifest, an SPA deep link costs 0 store requests and 0 negative entries before its rewrite target, a pretty URL 1, a missing `404.html` 0 and an unlisted stored variant 0. A listed file or variant past 32 MiB is read by `HEAD`, plus one 64 KiB ranged `GET` for a charset-less identity `text/*` type.
- **Legacy revisions.** A revision without a manifest costs one manifest request per revision and replica, then is served as before. [ADR029 § Revision manifest](../../../../docs/ADR029-static-sites.md) documents the key, format and fallback.
- **Test strength.** 20 mutation spot-checks each failed a test, but one equivalent mutant: an overstating gzip trailer is also refused by the trailing read.

Deviations from the plan, each for a reason:

1. **Format.** `manifest.gz` holds NUL- and line-feed-separated records rather than JSON in `manifest.json.gz`. Reading 100,000 records takes about 4 ms against 31–73 ms with `encoding/json`, and the decompressed bytes are the index: two allocations and an exact charge. w37/m1138/t003's prefix-wide `.encoded/` copy carries it under either name.
2. **Package.** The codec lives in `internal/staticserver/manifest.go`, not a new `internal/staticmanifest`. A new package would be an eleventh one for `/staticserver` to link, and w37/m1136's `pin_test.go` holds it to ten; `cmd/static-variants` already links `internal/staticserver`.
3. **Caps.** One cap, `maxManifestBytes` (8 MiB of records and their 4-byte index), stands for the entry and size caps.
4. **Opt-in.** `Handler.UseManifests` turns manifests on, rather than an optional `Origin` sub-interface, and leaves the existing fakes untouched. `Head` is the optional `headOrigin`.
5. **Publish.** `publish.go` changed: the upload removes the revision's manifest before the site sync. Otherwise a manifest an earlier Job attempt stored, from a branch deploy whose ref moved, could outlive a failed variants sync and hide files.
6. **Per-request memo.** A request asks once for a manifest that failed, not once per lookup; a test found a deep link asking four times.

