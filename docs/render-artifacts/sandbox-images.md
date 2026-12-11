# Render sandbox images (sandbox builds): the contract bex serves

Captured 2026-11-12 for w2/m358 from the pinned Render OpenAPI (`lego/backend/internal/api/openapi/render-public-api-1.json`, round-6 drift of 2026-11-08) and the pinned Render CLI v2.36 (`render-oss/cli` at `4fd34231b637`). Render's public docs do not describe imported images yet (render.com/docs/sandboxes-creating and /docs/sandboxes, read 2026-11-12), so these two are the contract. The design bex chose is [ADR104 § Images](../ADR104-sandbox-render-parity.md#images-w2m358).

## Operations

| Operation | Route | Success |
| --- | --- | --- |
| `create-sandbox-build` | `POST /v1/sandbox-groups/{sandboxGroupId}/builds` | `201` build |
| `list-sandbox-builds` | `GET /v1/sandbox-groups/{sandboxGroupId}/builds` | `200` `[{build, cursor}]`, newest first |
| `retrieve-sandbox-build` | `GET /v1/sandbox-groups/{sandboxGroupId}/builds/{buildId}` | `200` build |

### Create request

| Field | Type | Notes |
| --- | --- | --- |
| `name` | string, 1–255, required | "Names the image. Every build of an image shares it." |
| `sourceImage` | string, required | "The image to convert, by tag or digest." Example `python:3.13`. |
| `registryCredential` | `{username, password}`, optional | "Pulls `sourceImage` from a private registry. Used for this build only and never stored." |

Create "starts converting an OCI image into a sandbox image, and returns the build without waiting for it. Poll the build until it `succeeded` or `failed`, then pass its ID as `buildId` to create a sandbox. A request for a name and image digest the group already has, or is building, returns that build."

### Build

| Field | Type | Notes |
| --- | --- | --- |
| `id` | string, `^sbb-[0-9a-v]{20}$` |  |
| `sandboxGroupId` | string, `^sbg-[0-9a-v]{20}$` |  |
| `name` | string |  |
| `source` | `{repository, image, reference}` | The CLI prints `repository/image:reference`, or `@reference` when the reference is a digest. |
| `sourceDigest` | string | "The image digest the build converts." Required, so the reference resolves before create answers. |
| `status` | `pending` · `running` · `succeeded` · `failed` |  |
| `failureReason` | string, nullable | "Null unless `failed`." |
| `createdAt` | date-time |  |
| `finishedAt` | date-time, nullable | "When the build succeeded or failed." |

### List query

`cursor`, `limit` (1–100, default 20), `name` ("Return only builds of the image with this name"), `status` (array of the four statuses).

### Errors

- Create: `400 invalid_sandbox_group_id` for a malformed group id, or a message when "the image is invalid or its registry can't serve it"; `409 sandbox_group_suspended`; `429` when "the group already has as many builds pending or running as its limit allows. The message includes the limit." render.com/docs/sandboxes-limits § Image import limits (read 2026-12-10) puts that limit at 2 concurrent imports per group, and its `429` carries a `Retry-After: 30` header.
- List: `400 invalid_sandbox_group_id`, `invalid_status`, `invalid_cursor`, `invalid_limit`.
- Retrieve: `404 build_not_found` when the build "doesn't exist or belongs to another sandbox group"; `400 invalid_sandbox_group_id`, or `invalid build ID` for a malformed `sbb-` id.

## Image requirements

Render's [sandboxes-creating](https://render.com/docs/sandboxes-creating) § Image requirements, added after this file was first captured (read 2026-12-03 by `w3-routine/m746`, page hash `b4cf31dd961b`; re-read unchanged 2026-12-05 for `w22/m785`):

- Platform: "`linux/amd64`".
- "Custom images must include the following:" `/bin/sh`, `cat`, `mkdir`, `mount`, `pivot_root`, `umount`.
- "Most common Debian- and Alpine-based images include the required shell and utilities."
- "To use a minimal ("distroless") image, ensure that it includes the shell and utilities listed above."

The page does not say when these are checked or what a failed import reads. The build's `failureCode` (the pinned OpenAPI: "A machine-readable reason the build failed. Null unless the status is `failed`. See `sandboxBuildFailureCode` for known codes. Treat unrecognized codes as `internal_error`") takes its values from Render's generated Go clients (`render-oss/sdk` `go/pkg/render/internal/client/sandboxes/sandboxes_gen.go`, `render-oss/cli` `pkg/client/sandboxes/sandboxes_gen.go`): `deadline_exceeded`, `image_access_denied`, `image_not_found`, `image_pull_failed`, `internal_error`, `invalid_image`, `missing_boot_tools`, `unsupported_platform`. bex records each one; [ADR104 § Images](../ADR104-sandbox-render-parity.md#images-w2m358) "Failure codes" says when.

## CLI v2.36

- `render sandbox-groups images import <source> --name <n> [--group <sbg>] [--registry-username <u> --registry-password-stdin] [--wait]`. "Uses the active workspace's default sandbox group unless --group is provided. Registry credentials are used for this import only and never stored." `--wait` polls until `succeeded`.
- `render sandbox-groups images get <sbb-id> [--group <sbg>]`. "An image that belongs to another sandbox group is reported as not found."
- `render sandboxes create --image <IMAGE_ID_OR_NAME>`: "Start from an imported image instead of the base image, by image ID or name. A name uses the newest succeeded image with that name in the sandbox group." An `sbb-` value is sent as `buildId`, anything else as `buildName`. `--build` is a deprecated alias; `--image` conflicts with `--from` and `--snapshot-id`.

## What bex answers where Render is silent

- `sandbox_group_suspended` is never produced: bex has no suspended sandbox groups.
- `invalid_cursor` and `invalid_limit` (w22/004 and w22/016): a limit outside 1 to 100 or not a number is `400 invalid_limit`, and a cursor that is not an `sbb-` id (the pin says "malformed") is `400 invalid_cursor`; a well-formed cursor naming no build is an empty page, Render's end of list. GraphQL `sandboxImages` and MCP `list_sandbox_images` answer both refusals alike, because the Service verb checks the cursor, and the MCP tool returns the next page's `cursor`, none on the last ([w2/m1009](../../.pm/w2/done/m1009/README.md)).
- A refused image (a manifest that cannot be read, a blob bex would not hold) is a `400 SANDBOX_IMAGE_INVALID` with no build; an unreachable source is `400 SANDBOX_IMAGE_UNAVAILABLE`; the in-flight limit (2, w8-routine/438) is `429 SANDBOX_BUILD_LIMIT` with `Retry-After: 30`.
- An import that needs more than Render's 40 GB of temporary storage per import (render.com/docs/sandboxes-limits § Image import limits, read 2026-12-10: "An image import fails if it requires more temporary storage than this limit") is accepted and its build fails `internal_error`, the SDK enum's catch-all, since Render names no code for it: an image over 40 GB compressed before anything is copied, or one whose files unpack past 40 GB once the copy is checked (w5/214; until then bex refused an image over 10 GB compressed with a 400).
- A source with no linux/amd64 image, without the six tools, or whose config or layers cannot be read is accepted (`201`, `pending`) and its build fails with `unsupported_platform`, `missing_boot_tools` or `invalid_image` and a `failureReason` naming the problem (w22/m785). Whether Render refuses some sources with no linux/amd64 image at the request instead is not established; see ADR104 § Images.
