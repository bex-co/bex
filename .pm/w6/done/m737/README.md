# w6 · m737 — A static site serves files larger than 32 MiB instead of answering 413

**Worker:** worker6 **Goal:** a static site serves every published file whatever its size, as Render documents no per-file limit, and the static server streams a file above its in-memory bound from the object store, so its memory does not grow with file size. **Status:** done (2026-12-02: on production pin `40fa363c7696` a 100 MiB file answered 200 with its sha256, `HEAD`, 206, 304 and 416, with a small file's headers, and 10 concurrent downloads left the static server's RSS flat)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Record Render's evidence and the streaming design — **DONE** | 30m | — |
| [t002](done/t002.md) | The origin streams an object above the in-memory bound — **DONE** | 1h | t001 |
| [t003](done/t003.md) | The handler serves a streamed object with the same headers, validators and ranges — **DONE** | 1h30m | t002 |
| [t004](done/t004.md) | Bandwidth metering and the edge cache count and pass a streamed body — **DONE** | 30m | t003 |
| [t005](done/t005.md) | Ship it and check a 100 MiB file on production — **DONE** | 45m | t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 30m | t006 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t007, t008 |

Total: **9 tasks, about 5h30m**.

## Definition of done

1. A published file over 32 MiB answers `200` with its full bytes (its sha256 matches the upload); a `Range` request answers `206` with the requested bytes; `HEAD` answers its length; a matching `If-None-Match` answers `304`. Its `Content-Type`, `Cache-Control` and the site's header rules are the same as a small file's.
2. No response of the static server is `413` because of an object's size.
3. A bounded test shows the static server's resident memory does not grow with object size while many large downloads run, and on production 10 concurrent downloads of a 100 MiB file keep the static-server pod's memory within its usual range.
4. ADR029, the Static site row of ADR018 services-lifecycle and a capture artifact record the behavior and Render's evidence.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w6` 2026-12-01 (static site responses, checked against Render's live sites), item 2, re-verified at `0139ec9665` and filed by `/pm`.
- **Render:** [static-sites](https://render.com/docs/static-sites) and [redirects-rewrites](https://render.com/docs/redirects-rewrites) (read 2026-12-01) name no per-file size limit, and neither does `llms-full.txt`. Not captured: how Render answers a file over 32 MiB. The largest file found on a public Render static site was 5.3 MB, so t001 looks for a larger one.
- **bex today:**
  - `maxOriginObjectBytes = 32 << 20` (`lego/operator/internal/staticserver/staticserver.go:74`) bounds an object read into memory.
  - `S3Origin.Get` refuses a larger one with `ErrObjectTooLarge` before reading it (`s3origin.go:107-109`), and `serveOriginError` answers `413 object too large` (`staticserver.go:564-570`).
  - The bound came from a security review (codex-security #10, [w1/m65 t008](../../../w1/done/m65/done/t008.md) F12): a cache miss buffered a whole object with no aggregate budget. That task's step 2 already says "stream/spill large objects where feasible". Streaming keeps the review's point, never buffer a whole object, and drops the refusal.
  - ADR018 does not record the 413 as a divergence.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)); [ADR029](../../../../docs/ADR029-static-sites.md).
- **Expected outcome:** a static site with a video, a WebAssembly bundle, a dataset or a large archive works on bex as published, instead of answering 413 for those files.
- **Why now:** it is the one place where a bex static site refuses content Render serves, and nothing records or owns it. w6's other open items are all parked on the user, Stripe or Hetzner, so the queue has room. The work is confined to the static server.
- **Recommendations, not user decisions:** no bex-specific per-file limit (Render documents none), and no compression of a streamed body unless t001 finds Render compresses large files.
- **Render parity task:** included (t006). No REST, GraphQL, MCP or dashboard field changes, but every request to a static site's hosts is tenant-facing, and the Static site row of ADR018 has to say what bex serves.

## Parked 2026-12-01

- **Shipped:** `689068f4b2` streams every file over 32 MiB from the object store and drops the 413 (t001–t004, t006–t008). The handler, origin, concurrency and memory tests and the operator suite passed; the evidence is in ADR029 § Files above the in-memory bound and [static-site-large-files](../../../../docs/render-artifacts/static-site-large-files.md).
- **Gate:** pin must carry `689068f4b2`. Nothing is needed from the user.
- **Next:** run t005 on production as the QA user in `bex-canary` with a disposable static site, including the bandwidth read t004 moved there. Delete the site, then run t009.

## Unblocked 2026-12-02

- **Affected:** t005, then t009.
- **Source:** verified evidence. Production's pin `40fa363c7696` (`chore(deploy): pin platform images to 40fa363c7696`, `c8bba19706`) carries `689068f4b2`: `git merge-base --is-ancestor 689068f4b2 40fa363c7696` succeeds. The gate needed nothing from the user.
- **Also on that pin:** w6/m744 (`b110f20cc7`) writes br and gzip variants of a compressible file over 8 MiB at publish time and streams them above 32 MiB, and w6/206–209 (HSTS, root rewrites, `Last-Modified` and `If-Range`, `binary/octet-stream`). So t005 checks identity bytes, sha256 and ranges on an incompressible file, or with `Accept-Encoding: identity`, and only notes what it sees for a compressed one: that check is m744's t004.
- **Next:** t005 on production as the QA user in `bex-canary` with a disposable static site, the hour's bandwidth included; delete the site; then t009.

## Production check (t005, 2026-12-02)

- **Where.** Production pin `40fa363c7696` (static server `bex-operator@sha256:7f05d271b228…`, rolled at 10:08Z). The QA user in `bex-canary` created the static site `m737-large-1796206111` (`srv-dc7us889nn6s73b7m3ag`, disposable) from `bex-co/bex` with root directory `examples/static-site`, publish directory `out` and a build command that writes `index.html`, a 104,857,600-byte `big.bin` (AES-256-CTR keystream of zeros, key 32×`07`, IV 16×`03`: incompressible), a 4,096-byte `small.bin` from the same keystream and a 45,696,101-byte `data.json`. A header rule set `X-M737-Check: on` on `/*`. The same Node script run locally gives the sha256s compared below. The site was deleted at 10:20Z (REST 404, host 404), and the QA session logged out.
- **DoD 1.** `GET /big.bin` answered 200 with 104,857,600 bytes, sha256 `d482ae9b…b3fc` as built, `application/octet-stream`, `public, max-age=0, s-maxage=300`, `X-M737-Check: on`, a strong `ETag`, `Accept-Ranges: bytes`, `CF-Cache-Status: MISS` and then `HIT`. `small.bin` carried the same type, cache control and rule. `HEAD` gave its length and no body. `Range: bytes=50000000-50000999` answered 206, `Content-Range: bytes 50000000-50000999/104857600`, 1,000 bytes with the local slice's sha256 (`eeb99bb3…c185`). The `ETag` in `If-None-Match` answered 304 with the rule and the cache control. A matching `If-Range` answered 206, a stale one 200 with the whole body, a range past the end 416 (`bytes */104857600`), and a multi-range request 200 with the whole body.
- **DoD 2.** Every response was 200, 206, 304 or 416. Prometheus held no 413 series for the site's router, and the static-server service had no 413 in the 24 hours before.
- **DoD 3.** Ten concurrent `GET`s of `big.bin` (10:13:43–10:14:41Z) all answered 200 with the right sha256, in 28–58 s each. `container_memory_rss` stayed at 11→13 MiB on one pod and 23 MiB on the other, inside the pods' 7-day range (up to 23.7 MiB). `container_memory_working_set_bytes` went 12→41.6→14 MiB and 34→66.6→26 MiB. The 7-day per-pod range was 12.5–43.1 MiB, so one pod passed its maximum by 23.5 MiB for about 30 s. A control of ten identity downloads of the 45.7 MB `data.json` (also streamed) reached 39 and 79 MiB, as far as files more than twice its size, with RSS flat again. So the rise follows open connections and not file size: it is kernel memory charged to the pod (working set less RSS and page cache), consistent with the sockets' buffers. A buffered path would have held 1 GiB for the same downloads. The pods' limit is 2 GiB. The bounded test is t003's `TestStreamsKeepTheHeapFlatWhateverTheFileSize`.
- **Bandwidth (t004's read).** Traefik's `traefik_router_responses_bytes_total` for the site's router summed 2,021,327,656 bytes, within 3.6 KB of the 2,021,324,023 body bytes downloaded, so a streamed body is counted like any response. REST `GET /v1/metrics/bandwidth` summed 1,739,906,475 bytes for 10:00–11:00Z (`bandwidth-sources`: 1659.3 MB). The gap is the chart's per-step `increase()`, the accepted behavior in [metrics-page.md § Bandwidth decision](../../../../docs/render-artifacts/metrics-page.md): the 10:15 bucket is exactly 1,048,576,000 × 4/3, the control run's growth fell mostly across a bucket seam, and the first download on each Traefik pod was a new series' first sample (209.7 MB). Billing reads its own window and counts a new series from zero (w6/m455).
- **Compressed case, noted for w6/m744 (not its check).** `data.json` (45.7 MB, streamed) answered br with 1,516,177 bytes and the strong tag, gzip with 3,446,728 bytes and identity with 45,696,101 bytes, both with the weak tag. All three decode to the built sha256, and an identity range answered 200 with the whole body.
