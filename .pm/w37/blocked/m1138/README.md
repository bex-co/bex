# w37 · m1138 — Cut static-site build, publish, and rollback deploy latency via slim publish-only OCI stages, concurrent Go S3 uploads, and server-side S3 `CopyObject` rollbacks

**Worker:** worker37 **Goal:** shrink native static-site publish-carrier OCI images from full ~200–700 MB Node/toolchain roots down to a ~5 MB `busybox` + `$PUBLISH_PATH` final stage, replace the slow `aws-cli` S3 sync with a concurrent Go `/static-publish` binary + parallel variant encoder, and replace full download-and-reupload rollbacks with server-side S3 `CopyObject`. **Status:** blocked (t001, t002, t003, t005 and t006 done; t004's live check waits for production to run them)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Emit a slim `busybox` publish-only final OCI stage for native static sites in `nativeDockerfile` and fix `xdgBuildctl` base extraction](done/t001.md) — **DONE** | 1h45m | — |
| t002 | [Replace `aws s3 sync` with a concurrent Go `/static-publish` binary (with canonical bare-MIME parity) and parallelize `cmd/static-variants`](done/t002.md) — **DONE** | 2h | — |
| t003 | [Replace `fetchContainer` download-and-reupload rollbacks with server-side S3 `CopyObject` inside `bex-build-job-shape` admission](done/t003.md) — **DONE** | 1h15m | w37/m1138/t002 |
| t004 | [Measure live before/after deploy and rollback latency on a disposable Node static site in `bex-canary` and update `ADR029`](t004.md) | 30m | w37/m1138/t001, w37/m1138/t003 |
| t005 | [Simplify](done/t005.md) — **DONE** | 15m | w37/m1138/t001, w37/m1138/t003 |
| t006 | [Test coverage](done/t006.md) — **DONE** | 40m | w37/m1138/t001, w37/m1138/t003 |
| t007 | [Closeout](t007.md) | 15m | w37/m1138/t004, w37/m1138/t005, w37/m1138/t006 |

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

