# w37 · m1138 — Cut static-site build, publish, and rollback deploy latency via slim publish-only OCI stages, concurrent Go S3 uploads, and server-side S3 `CopyObject` rollbacks

**Worker:** worker37 **Goal:** shrink native static-site publish-carrier OCI images from full ~200–700 MB Node/toolchain roots down to a ~5 MB `busybox` + `$PUBLISH_PATH` final stage, replace the slow `aws-cli` S3 sync with a concurrent Go `/static-publish` binary + parallel variant encoder, and replace full download-and-reupload rollbacks with server-side S3 `CopyObject`. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Emit a slim `busybox` publish-only final OCI stage for native static sites in `nativeDockerfile` and fix `xdgBuildctl` base extraction](done/t001.md) — **DONE** | 1h45m | — |
| t002 | [Replace `aws s3 sync` with a concurrent Go `/static-publish` binary (with canonical bare-MIME parity) and parallelize `cmd/static-variants`](done/t002.md) — **DONE** | 2h | — |
| t003 | [Replace `fetchContainer` download-and-reupload rollbacks with server-side S3 `CopyObject` inside `bex-build-job-shape` admission](done/t003.md) — **DONE** | 1h15m | w37/m1138/t002 |
| t004 | [Measure live before/after deploy and rollback latency on a disposable Node static site in `bex-canary` and update `ADR029`](done/t004.md) — **DONE** | 30m | w37/m1138/t001, w37/m1138/t003 |
| t005 | [Simplify](done/t005.md) — **DONE** | 15m | w37/m1138/t001, w37/m1138/t003 |
| t006 | [Test coverage](done/t006.md) — **DONE** | 40m | w37/m1138/t001, w37/m1138/t003 |
| t007 | [Closeout](done/t007.md) — **DONE** | 15m | w37/m1138/t004, w37/m1138/t005, w37/m1138/t006 |

## Definition of done

- Native static-site builds emit a multi-stage `Dockerfile` (`AS bex-static-build` → final `FROM <nativePreparerImage>` `busybox:1.37.0@sha256:...` carrying only `$PUBLISH_PATH` staged after `nativeSecretFileUnlinks`); `xdgBuildctl` extracts the build stage's base image (preserving XDG/dependency caching), donor stages and `rewriteNativeBase`/`afterNativeBase`/`prependNativeRuntimeStage` preserve the `AS` alias, `NativeBaseAnnotations` omit misleading `bex-cnb-run` metadata on slim static images, and direct-CR `PublishPath` edits invalidate stale slim-image reuse.
- A concurrent Go `/static-publish` binary in `lego/Dockerfile` replaces `aws s3 sync` (keeping `extract`/`clone` credential-free, running `UID 0` matching `variants` with `ReadOnlyRootFilesystem: true` and `Capabilities.Drop: ["ALL"]`), uploads `/out` and `/variants/encoded` with 32–64 workers and Wasabi checksum flags (`RequestChecksumCalculationWhenRequired`, `ResponseChecksumValidationWhenRequired`), matches Python 3.12 / Render bare-MIME parity on distroless (including `.md`, `.webm`, and stripping `; charset=...` so `S3Origin.declareUTF8Text` stays authoritative), handles retry-safe stale-key pruning, and parallelizes `cmd/static-variants` inside its 512 MiB memory limit.
- Retained-prefix rollbacks/restarts use server-side S3 `CopyObject` (with `UploadPartCopy` for `> 5 GiB`, `MetadataDirective: COPY`, per-segment URL-encoded `CopySource`, best-effort `.encoded/` variant/manifest copy, and a minimal `emptyDir` volume satisfying `bex-build-job-shape` admission), eliminating the full download-to-`emptyDir`-and-reupload cycle while preserving exact empty-source and S3-fault termination messages.
- Live before/after check on a disposable Node static site in `bex-canary` confirms Zot image size `<= 25 MB` + site output and materially faster push/pull/publish/rollback times, recorded in `## Evidence` and `docs/ADR029-static-sites.md`.

## Source + Goal linkage

- **Source:** `/pm-brainstorm` static-hosting performance diagnosis (`0f1c35c17efe`, agent-verified 2026-12-14): [native.go](../../../lego/operator/internal/build/native.go), [nativeresolve.go](../../../lego/operator/internal/build/nativeresolve.go), [nativebases.go](../../../lego/operator/internal/build/nativebases.go), [xdgcache.go](../../../lego/operator/internal/build/xdgcache.go), [nativebase_meta.go](../../../lego/operator/internal/build/nativebase_meta.go), [release_identity.go](../../../lego/operator/internal/controller/release_identity.go), [publish.go](../../../lego/operator/internal/publish/publish.go), [cmd/static-variants/main.go](../../../lego/operator/cmd/static-variants/main.go), [s3client.go](../../../lego/backend/internal/s3client/s3client.go), [Dockerfile](../../../lego/Dockerfile), [operator-workload-admission.yaml](../../../deploy/gitops/base/operator-workload-admission.yaml).
- **Goal linkage:** [ADR008](../../../docs/ADR008-vision.md) (fast developer deploy/rollback cycle matching Render) and [ADR029](../../../docs/ADR029-static-sites.md) (credential-free extract, Wasabi S3 static publishing, and retained rollback semantics).
- **Expected outcome:** Cuts typical Node/Vite/Next static-site deploy push+pull+upload time from tens of seconds down to a few seconds (10–30× smaller Zot carrier image, ~5–10× faster S3 upload for multi-hundred-file bundles, and near-instant server-side rollbacks without Wasabi egress round-trips).
- **Why now:** Every static-site deploy currently exports and pulls the entire Node/Python/Hugo build image (~200–700 MB) through Zot just to copy `dist/`, uploads files via Python `aws-cli` at default concurrency 10, encodes `> 8 MiB` variants serially, and downloads every byte back from Wasabi on rollback.
- **Render parity:** Omitted — internal build/publish/rollback pipeline optimization with zero REST, GraphQL, MCP, or dashboard surface change; all MIME types, `Last-Modified` rollback timestamps (`w6/208`), and tenant-safe error messages remain identical.

## Production before figures (2026-12-21, routine `cli-qa` sweep r-efa2)

For t004's comparison. Taken on pin `0d34442c686a` in `bex-canary` with the free static site `qa-20261221-efa2-static` (`srv-dckf0n671iis738ci2sg`) (disposable, deleted, `GET` 404). It was built from `render-examples/express-hello-world@039c347` with a two-file build command (`out/index.html`, `out/data.txt`; 30 bytes in all) and publish directory `out`. Times are from `bex logs -r <srv> --type build --direction forward`:

| deploy | deploy row → build command | build command → `Build successful` | `Uploaded in` | `Build successful` → `Your site is live` | deploy total |
| --- | --- | --- | --- | --- | --- |
| first, cold (`dep-dckf0n671iis738ci2t0`) | 67 s (52 s of it silent after the Node version lines) | 82.7 s | `76.7s. Compression took 4.5s` | 20.6 s | 2 min 50 s |
| redeploy, cache hit (`dep-dckf3oe71iis738ci32g`) | 49 s (`Downloaded 988MB in 8s. Extraction took 24s.`) | 14.9 s | `13.6s. Compression took 0.2s` | 41.7 s | 1 min 46 s |

Render, from a public build log (1kz-ma1/HINANEX#373, 2026-11-16): the build command ended at 01:58:28 UTC, and the site was live at 01:58:32 UTC. That is 4 s from the end of the command to live, against bex's 56–103 s.

## Blocked (2026-12-22)

t001–t003 shipped in `f330631eb8` (the uploader and the in-store copy) and `1c94c84937` (the carrier). t004 measures them in production, so it waits for a pin carrying both. When it does: create a disposable Node static site in `bex-canary` (free) with a multi-file build into `dist`, deploy it, redeploy it, roll back to the first deploy, and record against the before figures above: the build's push and the publish's pull (the carrier's compressed size in Zot, `<= 25 MB` plus the site), `Build successful` → `Your site is live`, the publish Job's and the rollback Job's durations, live `Content-Type` of `.html`, `.js`, `.css`, `.md`, and the rollback's `Last-Modified` and variants. Delete the site (`GET` 404), then t007 closes the milestone.

## Unblocked (2026-12-22)

- **Items:** w37/m1138/t004, w37/m1138/t007.
- **Source:** verified finding. Production's pin `ef22e67e8d9f` (pin commit `c4a373050d`) carries `f330631eb8` and `1c94c84937`: `git merge-base --is-ancestor` succeeds for both.
- **Remaining gates:** none. t004 runs its live check as the paragraph above says, in `bex-canary` with a free static site marked (disposable), and t007 closes the milestone.

## Evidence (2026-12-22, pin `ef22e67e8d9f`)

Taken in `bex-canary` with two free static sites from `render-examples/express-hello-world@039c347`, created and deleted by this run through the QA user's API key (revoked after it). Both cost $0 (free plan). Deploy rows and times are from REST, step times from the Jobs' own container times (whole seconds), and the carrier from its Zot manifest.

- **A:** `qa-20261222-m1138-static` (`srv-dclgejdnglic73a4sgs0`) (disposable): free, lived 11 min (23:27–23:38 UTC), deleted, `GET` 404 and its host 404. A Node build wrote nine files into `dist`: `index.html`, `app.js`, `style.css`, `notes.md`, `data.json`, a 312,040-byte `assets/lib.js`, an 11,000,040-byte `big.js`, a 35,663,929-byte random `huge.bin` and `files/hello world+ü.txt`, each stamped with its build, so every byte changes between deploys.
- **B:** `qa-20261222-m1138-small` (`srv-dclgjt5nglic73a4sh60`) (disposable): free, lived 5.5 min (23:38–23:44 UTC), deleted, `GET` 404 and its host 404. Two files and 30 bytes into `out`, the shape of the before figures.

**The carrier.** A's gen-1 image in Zot is `busybox` 1.37.0's 2,211,514-byte layer, a 142-byte layer (the working directory), the site's 35,668,386-byte zstd layer and a 927-byte config. That is 2.2 MB beside the site, against the bar of 25 MB. Its history is `BusyBox 1.37.0`, `WORKDIR /opt/render/project/src` and `COPY /opt/bex/static-out/ /`, and its only label is `org.opencontainers.image.revision`, with no `bex-cnb-run` metadata. BuildKit's export of the image took 0.6 s (`export image`), and its layers' compression took 0.2 s.

**Latency against the before figures.** B is the like-for-like row. A's site is 45 MiB.

| deploy | deploy row → build command | build command → `Build successful` | `Uploaded in` | `Build successful` → `Your site is live` | deploy total |
| --- | --- | --- | --- | --- | --- |
| before, first, cold | 67 s | 82.7 s | `76.7s. Compression took 4.5s` | 20.6 s | 2 min 50 s |
| B, first, cold (`dep-dclgjt5nglic73a4sh6g`) | 77.3 s | 19.0 s | `18.9s. Compression took 0.1s` | 15.0 s | 1 min 51 s |
| A, first, cold (`dep-dclgejdnglic73a4sgsg`) | 78.9 s | 29.2 s | `28.9s. Compression took 0.2s` | 27.1 s | 2 min 15 s |
| before, redeploy, cache hit | 49 s | 14.9 s | `13.6s. Compression took 0.2s` | 41.7 s | 1 min 46 s |
| B, redeploy, cache hit (`dep-dclglaoc7uic73c1se00`) | 62.5 s | 1.2 s | `1.2s. Compression took 0.0s` | 19.4 s | 1 min 23 s |
| A, redeploy, cache hit (`dep-dclgha8c7uic73c1sdmg`) | 61.7 s | 3.6 s | `3.2s. Compression took 0.2s` | 11.8 s | 1 min 17 s |

- **Push.** The carrier cut the upload from 76.7 s to 18.9 s cold and from 13.6 s to 1.2 s cached. A cold push is no longer bound by bytes. Zot's log shows B's 2.2 MB going up in about 20 sequential requests (`HEAD`, `POST`, `PATCH` and `PUT` per blob, the `busybox` layer among them, then the manifest), 0.3–1 s apart. A's redeploy pushed a new 35.7 MB site layer in 3.2 s.
- **Publish Job** (`Build successful` → live). From created to complete it took 12 s, 8 s, 8 s and 14 s (A1, A2, B1, B2). Extract started 1–6 s after the Job, which is the pod start and the carrier's pull. Extract and variants took under a second each. The upload took 1 s for A's 45 MiB both times, 1 s for B's first and 9 s for B's redeploy. That container printed nothing and did not restart, so the 9 s is the store's own latency. The rest of the interval is 1–9 s from the push to the Job (A1's 9.4 s is the outlier) and 2–6 s from the Job to live.
- **Still slow.** The deploy row → build command stretch is the build image's preparation, not this milestone's work: 61 s cold (`prepare total`, its pull and unpack overlapping), and a cache download of 995 MB–1.1 GB in 8–10 s with 28–30 s of extraction cached. Render's public log goes live 4 s after the command ends. bex now takes 20.6 s from the end of the command (B, cached) and 34 s cold.

**Rollback (server-side copy).** A was rolled back to its first deploy after a redeploy that changed every file (`dep-dclgif0c7uic73c1sdpg`). The Job ran one `fetch` step, `/static-publish copy -source …/rev-1/ -prefix …/rev-3/`, from bex's helper image. The step took 2 s (23:35:24–26), the Job 5 s, and the deploy went live 6.7 s after its row (23:35:24.25 → 23:35:30.97). The step printed nothing, so the variants copy did not fail. B's rollback (`dep-dclgmadnglic73a4shd0`) took 1 s in its step and went live 6.5 s after its row. The README has no before figure for a rollback, which downloaded the prefix and uploaded it again.

- **In the store** (listed and read with `HeadObject`): `rev-3/` held the same nine objects as `rev-1/`, each with `rev-1`'s ETag and `rev-2`'s differing. That covers `huge.bin` `…-5` (`UploadPartCopy`, five 8 MiB parts), `big.js` `…-2` (two parts) and the single-part MD5s of the small files (`CopyObject`), `files/hello world+ü.txt` included. Each kept its stored type (`text/javascript`, `text/html`, `text/plain`, `application/octet-stream`), and each `LastModified` is the copy's (23:35:25). `rev-3.encoded/` held `br/big.js` (130 bytes), `gzip/big.js` (26,779 bytes) and `manifest.gz` with `rev-1.encoded/`'s ETags, the manifest written last (23:35:27).
- **Served** (`https://qa-20261222-m1138-static.onbex.co`, every path in identity, plus gzip and br for `index.html`, `assets/lib.js`, `big.js` and `huge.bin`): each answer after the rollback has the first deploy's status, `Content-Type`, `Content-Encoding`, length, sha256 and ETag, 0 mismatches in 19 rows, and the redeploy's differed in every file. `big.js` answered br (130 bytes) and gzip (26,779 bytes), which over 8 MiB only a stored variant serves. `huge.bin` streams, so its served tag (`"x3MkwHi-mX8Y1cd1Hfl9-w"`) derives from its store ETag. `Last-Modified` moved from the first deploy's `23:29:16 UTC` to the copy's `23:35:25 UTC`.

**Types (live).** `.html` `text/html; charset=utf-8`, `.js` `application/javascript`, `.css` `text/css; charset=utf-8`, `.md` `text/markdown; charset=utf-8`, `.json` `application/json`, `.txt` `text/plain; charset=utf-8`, `.bin` `application/octet-stream`. These are the types ADR029 § Text charsets and its Render captures name.

**Not exercised live:** an object of 5 GiB or more, which a single `CopyObject` cannot copy. The multipart copy that covers it ran here from 8 MiB up.
