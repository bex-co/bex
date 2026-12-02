# w6 · m737 — A static site serves files larger than 32 MiB instead of answering 413

**Worker:** worker6 **Goal:** a static site serves every published file whatever its size, as Render documents no per-file limit, and the static server streams a file above its in-memory bound from the object store, so its memory does not grow with file size. **Status:** blocked (t001–t004 and t006–t008 done; pin must carry `689068f4b2`, then t005 and t009)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Record Render's evidence and the streaming design — **DONE** | 30m | — |
| [t002](done/t002.md) | The origin streams an object above the in-memory bound — **DONE** | 1h | t001 |
| [t003](done/t003.md) | The handler serves a streamed object with the same headers, validators and ranges — **DONE** | 1h30m | t002 |
| [t004](done/t004.md) | Bandwidth metering and the edge cache count and pass a streamed body — **DONE** | 30m | t003 |
| [t005](t005.md) | Ship it and check a 100 MiB file on production | 45m | t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 30m | t006 |
| [t009](t009.md) | Closeout | 10m | t007, t008 |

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
