# w6 · m744 — A compressible static file over 8 MiB is served br or gzip, as on Render

**Worker:** worker6 **Goal:** a static site's compressible file of any size answers a br client with br and a gzip client with gzip, with Render's weak identity tag and no ranges, while the shared static server spends no encode CPU on it and holds no more memory than today. **Status:** blocked (t001–t003, t006 and t007 done in `b110f20cc7`; pin must carry `b110f20cc7` before t004 checks production)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [One contract names which files get publish-time variants and where they live](done/t001.md) — **DONE** | 45m | — |
| t002 | [The publish Job writes a br and a gzip variant of each such file beside the revision](done/t002.md) — **DONE** | 1h30m | t001 |
| t003 | [The static server serves the stored variant for a file over 8 MiB, buffered or streamed](done/t003.md) — **DONE** | 2h | t001 |
| t004 | [On production, a 20 MiB JSON file and a 60 MiB `.wasm` answer as Render's do](t004.md) | 45m | t002, t003 |
| t005 | [Render parity](t005.md) | 20m | t004 |
| t006 | [Simplify](done/t006.md) — **DONE** | 20m | t005 |
| t007 | [Test coverage](done/t007.md) — **DONE** | 30m | t005 |
| t008 | [Closeout](t008.md) | 10m | t006, t007 |

## Definition of done

- On production, a disposable static site in `bex-canary` publishes a compressible file of 8–32 MiB (JSON) and one over 32 MiB (`.wasm`), and each answers as Render's `WebBuild.wasm` and 15 MB JSON file do in [static-site-large-files](../../../../docs/render-artifacts/static-site-large-files.md#a-compressible-file-over-32-mib): `Accept-Encoding: br, gzip` gets `Content-Encoding: br` and the strong ETag, `gzip` gets `gzip` and the weak ETag, identity gets the weak ETag, a `Range` (also one past the end) gets the whole body with 200 in every coding, and `If-None-Match` gets a 304 with the strong ETag. Each body decodes to the published file's sha256.
- A `.mp4` over 32 MiB on the same site keeps one representation: strong ETag, `Accept-Ranges`, 206 and 416, as before.
- The static server encodes nothing above `maxBrotliBytes` at request time. While 20 concurrent br downloads of the `.wasm` run, the static-server pods stay within their 500m CPU and 2 GiB memory limits, with no throttling beyond today's baseline for the same number of identity downloads.
- A site published before this ships, or a file a header rule retypes as compressible, still answers 200 in identity with the weak tag, never an error.
- ADR029 (§ Automatic Brotli, § Brotli bounds, § Files above the in-memory bound) and the Static site row of `docs/ADR018/services-lifecycle.md` state the behavior and the publish-time encode, and the "Difference, filed as w6/210" sentence is gone.

## Source + Goal linkage

- **Source:** promoted from [w6/210](../../done/210.md) 2026-12-01 by `/loopx w6` (filed by w6/m737 t006). Render captures: [static-site-large-files](../../../../docs/render-artifacts/static-site-large-files.md) (2026-12-02 UTC).
- **bex today (read at `308bda1d13`):**
  - `encodingCandidate` (`lego/operator/internal/staticserver/encoding.go`) returns `uncompressed` for a body over `maxBrotliBytes` (8 MiB), so such a file is identity with a strong tag and ranges.
  - Since w6/m737, a file over `maxOriginObjectBytes` (32 MiB) streams from the store (`stream.go`), always identity, with `streamETag`'s strong tag and ranges.
  - Parked in the same server until the pin carries them: w6/206 (HSTS, `094cc95624`), w6/207 (root rewrites, `809bb5a932`), w6/208 (`Last-Modified` and `If-Range`, `bb8e156440`), w6/209 (`binary/octet-stream`, `301f96eb10`). This milestone must keep their behavior.
- **Why the encode moves to publish time (recommendation, not a user decision):**
  - Measured 2026-12-01 on one Apple-silicon core with the server's own encoder settings, over 59 MB of synthetic JSON: br quality 5 took 4.3 s (13.8 MB/s), br quality 1 took 1.0 s, gzip level 6 took 2.6 s. The static server's whole pod has a 500m CPU limit (`lego/operator/config/staticserver/deployment.yaml`), so one such encode would use the pod's entire quota for at least 8–9 s and throttle every other site on that replica. That cost would repeat per replica, per restart and per cache eviction.
  - Memory: `encodeLease` for a 32 MiB body is about 89 MiB of the 256 MiB live-body budget. `budget_test.go` holds two encodes to half that budget, so raising `maxBrotliBytes` to 32 MiB would break it. A body over 32 MiB is never in memory at all.
  - The server's store identity is read-only (`bex-static-read-s3`, `lego/operator/AGENTS.md`), so it cannot write a variant it encodes back to the store.
  - The site's own publish Job already holds write credentials, 1 CPU and 512 Mi (`modestResources`, `internal/publish/publish.go`). Encoding there costs a few seconds once per deploy. The server then reads a variant like any other object: buffered and cached up to 32 MiB, streamed above. Encode CPU at request time drops to zero above 8 MiB.
  - At or below 8 MiB nothing changes: the server keeps encoding once per key into its cache.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)). A visitor downloads about a quarter of the bytes of such a file on Render, and Unity and Godot web builds ship `.wasm` and `.data` files of tens of MB.
- **Expected outcome:** large `.wasm`, JSON, JS and text files arrive br-encoded, about 4× smaller, with the same tags and ranges Render sends. Static-server CPU and memory stay flat.
- **Why now:** m737 made files over 32 MiB servable, so a large compressible file now reaches visitors at full size where it used to fail. The capture showing Render compresses it was taken this week, and the static-server files are fresh in the board's context.
- **Render parity:** included. The static site's HTTP answers are tenant-facing. No REST, GraphQL, MCP or dashboard field changes; t005 checks the captures row by row and the deploy log.

## Recommendations, not user decisions

- **Variants are written at publish time** (above). The other options the note listed, encoding into the store from the server or into the server's cache, are refused for CPU, memory and credentials.
- **Encoder settings:** br quality 5 with a 1 MiB window and gzip level 6, the same as the server's (`brotliQuality`, `brotliWindowBits`, `gzipLevel`). A higher br quality would make the publish slower for a small gain.
- **Old sites:** a revision published before t002 ships has no variants, so it keeps identity, now with the weak tag and no ranges that Render's identity body carries, until its next deploy. No backfill.
