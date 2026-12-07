# w22 · m785 — A sandbox image import that Render fails with `unsupported_platform`, `missing_boot_tools` or `invalid_image` answers 201 and then fails with that code, as on Render

**Worker:** worker22 **Goal:** an import of an image that cannot run as a sandbox answers as Render's does. The import is accepted (201, `pending`), and the build then reads `failed` with Render's `failureCode` (`unsupported_platform`, `missing_boot_tools` or `invalid_image`) and a `failureReason` that names the problem. Render's SDK `waitUntilReady()` then raises `SandboxImageFailedError` / `ImageFailedError`, where today bex refuses an image with no linux/amd64 variant with a 400 (a plain `ClientError` at `import()`), and imports an image with no `/bin/sh` as `succeeded` so that it fails only when a sandbox starts from it. **Status:** done (t001–t003 and t005–t007 shipped in `6123a49016`, t009 in `d454ce6413`; t004 seen on production pins `4216b9728a2c` and `03b4d9db9a16`; closed 2026-12-06)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | An image with no linux/amd64 variant is imported (201) and then fails with `unsupported_platform` — **DONE** | 1h | — |
| [t002](done/t002.md) | An image without Render's six boot tools fails with `missing_boot_tools`, and one whose layers or config cannot be read fails with `invalid_image` — **DONE** | 2h | t001 |
| [t003](done/t003.md) | ADR104 § Images, the sandbox-images artifact, ADR018, the SDK checklist and the MCP tool's description say what ships — **DONE** | 30m | t001, t002 |
| [t009](done/t009.md) | The check reads a large layer to its end across the sandbox registry's 60 s write timeout — **DONE** | 1h | t007 |
| [t004](done/t004.md) | On production: an arm64-only image and a distroless image fail with their codes through the pinned CLI and both SDKs — **DONE** | 40m | t003, t009 |
| [t005](done/t005.md) | Render parity — **DONE** | 25m | t003 |
| [t006](done/t006.md) | Simplify — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 40m | t005, t006 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t004, t007, t009 |

Total: **9 tasks, about 6h45m**.

## Definition of done

1. **`unsupported_platform`.** An import whose source has no linux/amd64 image (an index with no such child, or a single image whose config names another platform) answers 201 with `sourceDigest` and status `pending` on REST, GraphQL and MCP. The build then reads `failed` with `failureCode: unsupported_platform` and a `failureReason` naming the platform(s) the source has. No 400 `SANDBOX_IMAGE_INVALID` mentioning linux/amd64 remains.
2. **`missing_boot_tools`.** An import of a linux/amd64 image whose flattened filesystem lacks any of Render's six required tools, `/bin/sh`, `cat`, `mkdir`, `mount`, `pivot_root` and `umount`, ends `failed` with `failureCode: missing_boot_tools`, and its `failureReason` names each missing one. Symlinks (`/bin/sh` → `busybox` or `dash`, a merged-usr `/bin` → `usr/bin`) and whiteouts from later layers are followed. Nothing stays in the sandbox registry for that build. `alpine`, `debian:bookworm-slim`, `python:3.13` and `ubuntu:24.04` still import `succeeded` (checked once against the real images and recorded here; the unit tests use built images).
3. **`invalid_image`.** An import whose layers cannot be decompressed or read as tar, or whose config is not an image config, ends `failed` with `failureCode: invalid_image` and a `failureReason` saying what could not be read.
4. **What stays a 400.** A malformed reference, a reference the registry cannot resolve (Render's documented "the image registry cannot serve it"), a source in the sandbox registry itself, a blob bex would not hold and the size cap still answer 400 before any build exists, as today.
5. **SDK replay.** `lego/backend/internal/sandbox/sdk_compat_test.go` has a router test per code: the import answers 201, the build settles `failed` with that code, and the code is one of `image.failureCode.values` in `testdata/sdk-v1.10.0-contract.json`. The test that checks bex records only codes from that vocabulary still passes.
6. **Tested.** Each of lines 1 to 3 has a test that fails without its change (each mutation recorded in t007).
7. **Documented.** ADR104 § Images ("Resolve now, copy later", "What an image needs", "Failure codes") states the new behavior and drops "bex records none of those three". `docs/render-artifacts/sandbox-images.md` quotes Render's § Image requirements. The ADR018 `buildId`/`buildName` row and the SDK v1.10.0 typed-errors row (`docs/ADR018/render-operation-omissions.md`) and the `SandboxImage.failureCode` row of `docs/cli-compatibility-checklist.md` name this milestone instead of `w22/032`.
8. **Seen on production** (t004): through the pinned Render CLI's `sandbox-groups images import --wait` and both SDKs' `images.import()` plus `waitUntilReady()`, as the QA user in `bex-canary`, an arm64-only image fails with `unsupported_platform` and a distroless image with `missing_boot_tools`, and the SDKs raise their image-failed error naming the reason.

## What triage found (2026-12-05, `/loopx w22`, at `bd140b8c4d`)

The note's premise holds at `origin/main` `bd140b8c4d`:

- `resolveSource` refuses a source with no linux/amd64 image while the request waits, with 400 `SANDBOX_IMAGE_INVALID` (`lego/backend/internal/sandbox/images.go:495` for an index with no such child, `:507` for a single image of another platform), and `TestImportRefusesImagesASandboxCannotRun` (`images_test.go:243`) pins that 400.
- `buildFailureCode` (`images.go:986`) records only `deadline_exceeded`, `image_access_denied`, `image_not_found`, `image_pull_failed` and `internal_error` (the constants at `images.go:961-968`). Nothing reads an imported image's filesystem, so an image with no `/bin/sh` imports `succeeded` and its sandbox fails to start (ADR104 § Images, "What an image needs").

**What Render says, read 2026-12-05.** The note's open question, whether Render checks the platform while the import request waits, is still not answered by anything public. bex has no Render account to import an arm64-only or a distroless image on Render (the gate of w32/039 and w32/085).

- [render.com/docs/sandboxes-creating](https://render.com/docs/sandboxes-creating) § Image requirements (hash `b4cf31dd961b`, unchanged since w3-routine/m746 read it on 2026-12-03): the image must be `linux/amd64`, and "Custom images must include the following": `/bin/sh`, `cat`, `mkdir`, `mount`, `pivot_root`, `umount`. "Most common Debian- and Alpine-based images include the required shell and utilities." "To use a minimal ("distroless") image, ensure that it includes the shell and utilities listed above." The page does not say when these are checked, or what a failed import reads.
- Render's public OpenAPI (`https://api-docs.render.com/openapi/render-public-api-1.json`, fetched 2026-12-05) is unchanged on this point from the pinned copy. `create-sandbox-build`: "New builds run asynchronously", and its 400 is "`invalid_sandbox_group_id`" or "The image is invalid or the image registry cannot serve it. The error message explains the problem." A build's `failureCode` is "A machine-readable reason the build failed. Null unless the status is `failed`. See `sandboxBuildFailureCode` for known codes. Treat unrecognized codes as `internal_error`", and `failureReason` is the detail to show under the message `failureCode` selects. The public spec carries no `sandboxBuildFailureCode` enum.
- The enum is in Render's generated Go clients, unchanged at the newest commits of 2026-12-04: `render-oss/sdk` `go/pkg/render/internal/client/sandboxes/sandboxes_gen.go` and `render-oss/cli` `pkg/client/sandboxes/sandboxes_gen.go`, eight values, `deadline_exceeded`, `image_access_denied`, `image_not_found`, `image_pull_failed`, `internal_error`, `invalid_image`, `missing_boot_tools`, `unsupported_platform` ("New codes may be added over time"). No SDK or CLI code treats any one of them specially. The TypeScript SDK's `readyImage` raises `SandboxImageFailedError` with the `failureReason` for any `failed` build, and CLI `images import --wait` "reports why in its failure reason".
- **Basis for the choice.** A code in `sandboxBuildFailureCode` is something a build reads after its 201; a refusal at the request has no build to carry it. So Render fails these three after the 201. `missing_boot_tools` can only be known after reading the layers, which no request waits for. Whether Render also refuses some no-amd64 sources at the request (for example an index whose children it can read there) is **not established**. Failing all of them after the 201 is the one rule the vocabulary supports. If a live check on Render later shows a 400 for some of them, that case moves back.

## Choices this milestone makes, for the workers to confirm and report

- **Render's six tools, nothing more.** The import requires exactly Render's list. bex's entrypoint today also needs `sleep`, so until [w3-routine/m765](../../../w3-routine/blocked/m765/README.md) lands, an image with the six and no `sleep` imports `succeeded` and still fails to start, as it does today. w3-routine/m765's stashed change makes such an image start. Requiring `sleep` here as well would refuse an image Render accepts. Report it in `decisions:`.
- **Where the tools are looked for.** `/bin/sh` at that path; the other five on the image's `PATH` (its config's `Env`), or the standard `PATH` (`/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin`) when it names none. Render does not say how it looks. Report it in `decisions:`.
- **Where the check runs.** In the background import, after the 201, from the image bex copies. `mutate.Extract` (go-containerregistry, already in the module) flattens the layers with their whiteouts. A failed check deletes what the copy wrote, as the `!settled` path does.

## Parked (2026-12-05, `/loopx w22`)

The code shipped in `6123a49016` (t001–t003, t005–t007; the dashboard test of the three reason forms in the commit after it). t004 is a production walk, so the milestone waits for a deploy whose pin carries `6123a49016`, then runs t004 and t008.

- **Evidence found while working:** bex's dashboard already words a failed build from Render's reason texts (`imageFailureKey`, from Render's dashboard bundle via w1/m658): `source image is <platform>; only linux/amd64 is supported`, `image lacks <what>, which sandbox boot requires`, `read image tar…`. Render's dashboard wording a *build's* `failureReason` this way supports the triage's basis that Render fails these after the 201, and bex's reasons now start with the same texts.
- **The choices above, as shipped:** Render's six tools only (no `sleep`); `/bin/sh` at its path and the other five on the config's `PATH` or the default one; the check reads the copy back from the sandbox registry after the write. An index's platforms are comma-separated with no space in the reason, so both dashboards read them as one platform field.

## Unblocked (2026-12-05, `/loopx w22`)

- **IDs:** w22/m785 t004 and t008.
- **Source:** verified evidence. Production's pin `4216b9728a2c` (`d4544d820c`, `chore(deploy): pin platform images to 4216b9728a2c`, 17:39 UTC) carries `6123a49016`: `git merge-base --is-ancestor 6123a49016 4216b9728a2c` succeeds. The pin before it, `5d12d65a8c7e`, does not.
- **Gate:** none left. The parked gate, ``pin must carry `6123a49016` ``, holds.
- **Next:** t004 on production as the QA user in `bex-canary` (an arm64-only image and a distroless image through the pinned CLI and both SDKs, read on REST, GraphQL and MCP; `python:3.13` imports and starts a sandbox; everything made is deleted), then t008.

## Production walk (t004, 2026-12-05, `/loopx w22`)

Run on production pin `4216b9728a2c` from 17:49 to 18:06 UTC, as the QA user in `bex-canary`'s Default group (`sbg-dbpugr7bq3ic73c0acmg`), with a run-minted API key (revoked afterwards). The clients were the pinned Render CLI v2.41.1 through a checkout build of `bex`, and the unmodified Render SDKs `render-sdk==1.13.0` and `@renderinc/sdk@1.13.0` (the newest pin, `scripts/render-sdk-compat.sh`).

- **Sources, confirmed first with `crane`:**
  - `docker.io/arm64v8/alpine:3.21` (`sha256:d9f0c4bf…`) is an OCI index with a `linux/arm64/v8` child and an `unknown/unknown` attestation.
  - `gcr.io/distroless/static-debian12` (`sha256:d75cdd72…`) has a linux/amd64 child whose `/bin`, `/sbin`, `/usr/bin` and `/usr/sbin` are empty.
- **CLI** (`bex sandbox-groups images import <ref> --name … --group … --wait -o json`):
  - The arm64 image exits 1 after 1 s. It prints the build `failed` / `unsupported_platform`, and stderr reads `Error: image sbb-… failed to import: source image is linux/arm64/v8; only linux/amd64 is supported`.
  - The distroless image exits 1 after 9 s with `failed` / `missing_boot_tools`, and stderr reads `image lacks /bin/sh, cat, mkdir, mount, pivot_root and umount, which sandbox boot requires; sandbox images must include /bin/sh, and cat, mkdir, mount, pivot_root and umount on their PATH (this image's: /usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin)`.
- **Python SDK:** `images.import_()` answered `pending` with each source's digest. `wait_until_ready()` raised `ImageFailedError: image sbb-… failed to import: <the reason above>`, with `failure_reason` set, for both images. Its `Image` carries no `failure_code` field (the SDK's own model).
- **TypeScript SDK:** `images.import()` answered `pending` with the digest. `waitUntilReady()` raised `SandboxImageFailedError` (`instanceof` true) with the same message and `failureReason` for both images. `images.get()` read `failureCode` `unsupported_platform` and `missing_boot_tools`.
- **REST, GraphQL and MCP:**
  - An import of each image on each surface answered at once with `status: pending`, the `sourceDigest`, and null `failureCode`/`failureReason`. REST answered `201`, GraphQL `importSandboxImage` 200, and MCP `import_sandbox_image` 200.
  - All twelve builds of this run (two images × CLI, both SDKs, REST, GraphQL and MCP) then read `failed` with the same code and the same `failureReason` on `GET /v1/sandbox-groups/{id}/builds/{id}`, GraphQL `sandboxImage` and MCP `get_sandbox_image`: `unsupported_platform` for the arm64 image and `missing_boot_tools` for the distroless one.
- **What stays a 400:** an unresolvable `docker.io/library/qa-m785-no-such-image-x9:none` answered `400` with `the registry could not serve …`, and `bad ref` answered `400` with `… is not an image reference`. Neither left a build.
- **`python:3.13` regressed (t009).**
  - The first CLI import failed after 2 min 6 s with `internal_error`, `the image could not be imported: read the imported image's layers: reading the sandbox registry: unexpected EOF`. Zot's log shows the check's read of the 243 MB layer cut at exactly `1m0s`, its `writeTimeout`.
  - A second import succeeded in 1 min 29 s, reading the same layer in 39 s. A sandbox started from it (`1c-2g`, deny-all) ran `python3 --version` → `Python 3.13.18`, and `command -v` found all six tools under `/usr/bin` and `/usr/sbin`. It was then terminated.
  - t009 makes the check resume a cut read. Until production runs it, the DoD's line 2 does not hold for `python:3.13`.
- **Cleanup:** all fourteen builds were deleted (`204` each) and the sandbox reads `terminated`. The group lists the same four builds it had before the run. The key was revoked and the session logged out.
- **Left for t004:** once the pin carries t009, import `python:3.13` through the CLI with `--wait` at least three times. Each must read `succeeded`. Zot's log shows a second GET of a layer's blob wherever an answer was cut. Then start a sandbox from one of them and delete everything.

## Parked again (2026-12-05, `/loopx w22`)

t009 shipped in `d454ce6413`. What remains of t004 is the `python:3.13` imports, which need production to run the check's resume. So the milestone waits for a pin that carries `d454ce6413`. Then t004 imports `python:3.13` through the CLI with `--wait` at least three times, sees `succeeded` each time, starts a sandbox from one and deletes everything, and t008 closes the milestone. A layer too large for the copy itself is w22/047, not this milestone.

## Unblocked again (2026-12-06, `/loopx w22`)

- **IDs:** w22/m785 t004 (its `python:3.13` leg) and t008.
- **Source:** verified evidence. Production's pin `03b4d9db9a16` (`e95d07769d`, `chore(deploy): pin platform images to 03b4d9db9a16`, 2026-12-06 00:20 UTC) carries `d454ce6413`: `git merge-base --is-ancestor d454ce6413 03b4d9db9a16` succeeds. bex-api on production runs `bex-operator@sha256:ffd48441…`, the digest that pin names, and its rollout is complete (two pods, 12 to 13 minutes old at 00:38 UTC).
- **Gate:** none left. The parked gate, ``pin must carry `d454ce6413` ``, holds.
- **Next:** import `python:3.13` through the pinned CLI with `--wait` at least three times as the QA user in `bex-canary`, see `succeeded` each time and Zot's log for a second GET wherever a layer read was cut, start a sandbox from one, delete everything; then t008. The anaconda3 walk is w22/047's, not this milestone's.

## Production walk, `python:3.13` (t004, 2026-12-06, `/loopx w22`)

Run on production pin `03b4d9db9a16` from 00:40 to 00:47 UTC, as the QA user in `bex-canary`'s Default group (`sbg-dbpugr7bq3ic73c0acmg`), with a run-minted API key (revoked afterwards). The client was the pinned Render CLI (`render-oss/cli` `3b196c743abf`) through a checkout build of `bex`. Every import resolved `python:3.13` to `sha256:def32d6e9780…`, whose largest layer (`54a0408b6d3e…`) is 242,937,372 bytes.

| Import (`--wait`) | Exit | Wall time | Build reads | The check's read of the 243 MB layer (Zot's log) |
| --- | --- | --- | --- | --- |
| 1 | 0 | 79 s | `succeeded` | one `GET`, `200`, 36 s, whole |
| 2 | 0 | 138 s | `succeeded` | `GET` `200` cut at `1m0s` after 227,840,673 bytes, then `GET` `Range: bytes=227840673-242937371` → `206`, 15,096,699 bytes in 5 s |
| 3 | 0 | 81 s | `succeeded` | one `GET`, `200`, 36 s, whole |

- **t009 seen working.** Import 2 met exactly the cut that failed an import on pin `4216b9728a2c` (Zot's 60 s `writeTimeout`), and the check resumed it from the byte it had reached instead of failing `internal_error`. Every other blob was read once, whole.
- **A sandbox starts.** `bex sandboxes create --image <import 2's build> --plan 1c-2g --network-policy deny-all` answered `running` in 7 s; `python3 --version` printed `Python 3.13.18`, and `command -v` found `/usr/bin/sh`, `cat`, `mkdir`, `mount` and `umount` under `/usr/bin` and `pivot_root` under `/usr/sbin`.
- **Cleanup.** The sandbox was stopped and reads `terminated`; the three builds were deleted and each reads `404`. The group lists the same four builds it had before the run, and `sandboxes list` is empty. The key was revoked and the session logged out.

With this, DoD line 2 holds for `python:3.13` on production and line 8 holds as recorded in **Production walk** above.

## Coordination

- **w3-routine/m765** (blocked; its code is in a stash in another checkout) changes the same import: it writes the stored image with its config's `User` emptied (`copy`) and reads the config in `resolveSource`. Whichever of the two lands second rebases onto the other. Neither depends on the other to be correct.
- **w3-routine/195 and w3-routine/196** read the image's `WORKDIR` from the same config at the import.

## Source + Goal linkage

- **Source:** promoted from inbox note [w22/032](../../done/032.md) (found by w22/m445 t007, 2026-11-23, from Render's SDK v1.10.0 `failureCode` vocabulary) on 2026-12-05 by `/loopx w22`.
- **Goal linkage:** Render parity is the top product principle ([ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first)). [ADR104 § Images](../../../../docs/ADR104-sandbox-render-parity.md#images-w2m358) grades bex's imported images against Render's contract, and D9's SDK fixture names the three codes bex never records.
- **Expected outcome:** code written for Render's SDKs that imports an image and waits for it gets the same error, at the same call, on bex: `SandboxImageFailedError` / `ImageFailedError` from `waitUntilReady()` with Render's code, never a `ClientError` from `import()` for the platform, and never a sandbox that fails to start because its image had no shell. The dashboard's image list shows the failed build and its reason, as it does for other failed imports.
- **Why now:** Render announced custom base images on 2026-11-25 (render.com/changelog, "Use custom base images with Render Sandboxes") and its § Image requirements went up on 2026-12-03, so users now import their own images following Render's docs. An arm64 image built on an Apple Silicon laptop is the most common way to hit `unsupported_platform`.
- **Render parity task:** included (t005). The import is served on REST, GraphQL (`importSandboxImage`) and MCP (`import_sandbox_image`), all through `Service.ImportImage`, and read on the dashboard's image pages (`dashboard/src/features/sandbox-group-pages/components/images-page.tsx`, which shows `failureReason`).
