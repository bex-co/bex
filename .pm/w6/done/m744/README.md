# w6 · m744 — A compressible static file over 8 MiB is served br or gzip, as on Render

**Worker:** worker6 **Goal:** a static site's compressible file of any size answers a br client with br and a gzip client with gzip, with Render's weak identity tag and no ranges, while the shared static server spends no encode CPU on it and holds no more memory than today. **Status:** done (2026-12-02: on production pin `40fa363c7696` a 20 MiB JSON file and a 60 MiB `.wasm` answered br, gzip and identity with Render's tags, no ranges and 304s, each decoding to its sha256, and 20 concurrent br downloads left the static server unthrottled)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [One contract names which files get publish-time variants and where they live](done/t001.md) — **DONE** | 45m | — |
| t002 | [The publish Job writes a br and a gzip variant of each such file beside the revision](done/t002.md) — **DONE** | 1h30m | t001 |
| t003 | [The static server serves the stored variant for a file over 8 MiB, buffered or streamed](done/t003.md) — **DONE** | 2h | t001 |
| t004 | [On production, a 20 MiB JSON file and a 60 MiB `.wasm` answer as Render's do](done/t004.md) — **DONE** | 45m | t002, t003 |
| t005 | [Render parity](done/t005.md) — **DONE** | 20m | t004 |
| t006 | [Simplify](done/t006.md) — **DONE** | 20m | t005 |
| t007 | [Test coverage](done/t007.md) — **DONE** | 30m | t005 |
| t008 | [Closeout](done/t008.md) — **DONE** | 10m | t006, t007 |

## Definition of done

- On production, a disposable static site in `bex-canary` publishes a compressible file of 8–32 MiB (JSON) and one over 32 MiB (`.wasm`), and each answers as Render's `WebBuild.wasm` and 15 MB JSON file do in [static-site-large-files](../../../../docs/render-artifacts/static-site-large-files.md#a-compressible-file-over-32-mib): `Accept-Encoding: br, gzip` gets `Content-Encoding: br` and the strong ETag, `gzip` gets `gzip` and the weak ETag, identity gets the weak ETag, a `Range` (also one past the end) gets the whole body with 200 in every coding, and `If-None-Match` gets a 304 with the strong ETag. Each body decodes to the published file's sha256.
- A `.mp4` over 32 MiB on the same site keeps one representation: strong ETag, `Accept-Ranges`, 206 and 416, as before.
- The static server encodes nothing above `maxBrotliBytes` at request time. While 20 concurrent br downloads of the `.wasm` run, the static-server pods stay within their 500m CPU and 2 GiB memory limits, with no throttling beyond today's baseline for the same number of identity downloads.
- A site published before this ships, or a file a header rule retypes as compressible, still answers 200 in identity with the weak tag, never an error.
- ADR029 (§ Automatic Brotli, § Brotli bounds, § Files above the in-memory bound) and the Static site row of `docs/ADR018/services-lifecycle.md` state the behavior and the publish-time encode, and the "Difference, filed as w6/210" sentence is gone.

## Source + Goal linkage

- **Source:** promoted from [w6/210](../210.md) 2026-12-01 by `/loopx w6` (filed by w6/m737 t006). Render captures: [static-site-large-files](../../../../docs/render-artifacts/static-site-large-files.md) (2026-12-02 UTC).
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

## Unblocked 2026-12-02

- **Affected:** t004, then t005 and t008.
- **Source:** verified evidence. Production's pin `40fa363c7696` (`chore(deploy): pin platform images to 40fa363c7696`, `c8bba19706`) carries `b110f20cc7`: `git merge-base --is-ancestor b110f20cc7 40fa363c7696` succeeds. The static server, and the controller manager whose image the publish Job's `variants` step runs, have run `bex-operator@sha256:7f05d271b228…` since 10:07Z. The gate needed nothing from the user.
- **Next:** t004 on production as the QA user in `bex-canary` with a disposable static site (the capture's matrix on a 20 MiB JSON file and a 60 MiB `.wasm`, a 40 MiB `.mp4` control, 20 concurrent br downloads against 20 identity ones, the publish Job's duration), delete the site, then t005 and t008. The baseline is w6/m737's production read on the same pin: ten concurrent identity downloads took the static-server pods' working set to 41.6 and 66.6 MiB against a 7-day maximum of 43.1 MiB, with RSS flat.

## Production check (t004, 2026-12-02)

- **Where.** Production pin `40fa363c7696`: the static server and the controller manager (whose image runs the publish Job's `variants` step) on `bex-operator@sha256:7f05d271b228…` since 10:07Z. The QA user in `bex-canary` created the static site `m744-variants-1796207433` (`srv-dc7v6ivv20uc73ec1l70`, disposable) from `bex-co/bex` with root directory `examples/static-site`, publish directory `out`, header rules `X-M744-Check: on` on `/*` and `Content-Type: application/json` on `/retyped.bin`, and a `node -e` build command. It writes `index.html`, a 20,971,520-byte `data.json` and a 62,914,560-byte `Build/WebBuild.wasm` of JSON lines (`{"id":i,"sku":…,"hash":…}`, the hex from SHA-256 of a seed and `i`, so about 3.6× compressible), a 10,485,760-byte `retyped.bin` of the same lines, and a 41,943,040-byte `clip.mp4` (AES-256-CTR keystream of zeros, key 32×`07`, IV 16×`03`: incompressible). With `M744_NOENC` set it names the JSON and `.wasm` files `*.raw`, which get no variant. The same script run locally gives the sha256s compared below. The site was deleted at 10:52Z (REST 404, host 404, App CR gone). The API key minted for the run was revoked and the QA session logged out.
- **Publish Job.** Deploy 1 (`M744_NOENC=1`, rev-3): Job 24 s, of which 13 s waited for the pod to start; extract 1 s, `variants` under 1 s (nothing selected), upload 5 s, so 8 s from extract to the upload's end. Deploy 2 (the real names, rev-4): Job 23 s; extract under 1 s, `variants` 9 s (br and gzip of both files), upload 6 s, so 17 s. The step adds about 10 s per 80 MiB of compressible files, inside its 2-minute bound. The deploy's log through REST has the 11 lines a static deploy prints, from `==> Build queued` to `==> Your site is live 🎉`, and none from the step (its container log is empty).
- **The matrix (DoD 1).** Status, coding, ETag, `Accept-Ranges` and bytes, through the public host:

  | Request | `data.json` (20 MiB, buffered) | `Build/WebBuild.wasm` (60 MiB, streamed identity) |
  | --- | --- | --- |
  | `GET`, `br, gzip` | 200 br, strong, no ranges, 5,793,463 | 200 br, strong, no ranges, 17,294,178 |
  | `GET`, `gzip` | 200 gzip, weak, 5,568,527 | 200 gzip, weak, 16,608,555 |
  | `GET`, identity | 200, weak, no ranges, 20,971,520 | 200, weak, no ranges, 62,914,560 |
  | `HEAD` identity / `br, gzip` | 200, weak / br and strong, no body | the same |
  | `Range: bytes=1000000-1000999` in identity, `br, gzip` and `gzip` | 200 with the whole body in that coding, no `Content-Range` | the same |
  | `Range:` past the end, identity and `br, gzip` | 200 with the whole body | the same |
  | `If-None-Match:` weak or strong tag, identity or `br, gzip` | 304 with the strong tag | the same |

  Every body decoded to the built sha256 (`839dad93…5de31` and `83775926…d5a5d`), and every answer carried `Vary: Accept-Encoding`. The same rows asked of the static server through a port-forward (no edge in between) answered the same, with the same sizes and tags.
- **The `.mp4` control (DoD 2).** `clip.mp4` answered identity and `br, gzip` alike: 200, strong tag, `Accept-Ranges: bytes`, sha256 `b26f16c6…3b413`. A range got 206 with `Content-Range: bytes 1000000-1000999/41943040` and the local slice's 1,000 bytes (`0c6ede76…`), a range past the end 416 with `bytes */41943040`, and its tag 304.
- **No variant (DoD 4).** bex-canary held no static site published before the pin (its static-site list was empty), so the old-site case was read through `retyped.bin`. The header rule makes the server class it compressible, and the publisher, which reads extensions only, stored no variant for it, which is the same missing-variant path an old revision takes. It answered `br, gzip`, `gzip` and identity with 200 identity, the weak tag, no ranges and `application/json`, and a range with the whole body.
- **Load (DoD 3).** Prometheus, the two static-server pods (limits 500m CPU, 2 GiB), 15-second samples:

  | Run (UTC) | Result | CPU, 30 s rate | New throttled CFS periods | Working set peak |
  | --- | --- | --- | --- | --- |
  | 20 concurrent br, 10:43:59–10:44:20 | 20/20 whole, 8–21 s each | ≤ 0.010 cores | 0 and 0 | 60 and 126 MiB |
  | 20 concurrent identity, 10:44:33–10:45:41 | 20/20 whole, 24–67 s each | ≤ 0.030 cores | 0 and 3 (of about 500) | 85 and 181 MiB |
  | 20 clients × 5 br, from 10:45:54 | 99/100 whole | ≤ 0.010 cores | 0 and 0 | 49 and 113 MiB |

  One pod already held the matrix's buffered objects and variants in its cache before the runs (working set 125 MiB, RSS 118 MiB). It fell back to 62 MiB, RSS 56 MiB, as the cache's live bodies were released. A br download is served from the cached variant: the store saw no request for the br runs after each pod's first fetch, while every identity download streamed from it. An encode of the `.wasm` would take the pod's whole quota for seconds, and no sample shows one. The 100th download of the sustained run got no answer: its TCP connection kept 343 unacknowledged bytes in its send queue until curl gave up at 10:50:37, and neither Traefik nor the static server logged the request. Requests made meanwhile were answered at once, so this was a fault on the network path, not in the server. Against w6/m737's identity baseline on the same pin (working set 41.6 and 66.6 MiB at 10 downloads), 20 downloads in either coding stay far inside the limits.

