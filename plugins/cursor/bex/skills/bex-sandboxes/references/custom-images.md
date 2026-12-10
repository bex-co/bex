# Custom OCI images and storage

Baseline: Python SDK 1.13.0, TypeScript SDK 1.14.0, and the bex CLI, SDKs checked 2026-12-08, CLI checked 2026-12-09. SDKs `1.6.0+` and the bex CLI manage custom OCI images through `sandboxes.images` and `bex sandbox-groups images` (replacing the deprecated `builds` / `build_id` / `buildId` / `--build` interfaces of SDK `1.5.0` and older CLI releases).

## Image requirements and limits

- **Architecture & shell:** Images must target **`linux/amd64`** and include a shell and standard utilities (Debian- and Alpine-based images work; scratch and distroless images without a shell are rejected).
- **Dockerfile directives:** bex honors `WORKDIR` and `ENV` (create-time `env` overrides image `ENV`), and ignores `USER`, `ENTRYPOINT`, and `CMD`.
- **Private registries:** Pass `registry_credentials` / `registryCredentials` (or CLI `--registry-username` + `--registry-password-stdin`). Credentials are used only for that import and are never stored.
- **Deduplication & limits:** Re-importing the same name and digest is deduplicated. Group limits: **2 concurrent imports** per sandbox group, **30-minute** import timeout, and **40 GB** temporary import storage.

## Import, wait, launch, and delete

Import into the intended sandbox group, record the returned image ID, and wait with the built-in wait helper (10-minute default timeout; TypeScript `images.get` and `images.waitUntilReady` also accept `AbortSignal`). Then create a sandbox in that same group using `image=ready.id` (pin one digest) or `image="agent"` (latest succeeded version with that name). Do not combine an image source with a snapshot source.

| Step | Python async | TypeScript |
| --- | --- | --- |
| Import image | `image = await sandboxes.images.import_(sandbox_group_id=group_id, name="agent", source="python:3.13")` | `const image = await sandboxes.images.import({ sandboxGroupId, name: "agent", source: "python:3.13" })` |
| Wait until ready | `ready = await sandboxes.images.wait_until_ready(sandbox_group_id=group_id, image_id=image.id, timeout_seconds=600)` | `const ready = await sandboxes.images.waitUntilReady({ sandboxGroupId, imageId: image.id }, { timeoutMs: 600_000 })` |
| Check / list / delete | `images.from_id(...)`, `images.list(...)`, `images.delete(...)` | `images.get(...)`, `images.list(...)`, `images.delete(...)` |
| Create after success | `await sandboxes.create(sandbox_group_id=group_id, image=ready.id, timeout_seconds=600, network_policy="deny-all")` | `await sandboxes.create({ sandboxGroupId, image: ready.id, timeoutSeconds: 600, networkPolicy: { type: "deny-all" } })` |

- **Import failures:** `wait_until_ready` / `waitUntilReady` raises `ImageFailedError` / `SandboxImageFailedError` with `failure_reason` / `failureReason` (and `SandboxImage.failureCode` in TypeScript).
- **Wait timeout:** `ImageWaitTimeoutError` / `SandboxImageWaitTimeoutError` does not cancel the remote import; retain the image ID for recovery.
- **In-use deletion:** Deleting an image still referenced by sandboxes or snapshots raises `ImageInUseError` / `SandboxImageInUseError` naming the dependents.

These signatures are not complete sandbox readiness/cleanup loops; follow [Python SDK](sdk-python.md) or [TypeScript SDK](sdk-typescript.md) after creation. For legacy `1.5.0` clients without `sandboxes.images`, upgrade or fall back to the deprecated `builds` workflow (or a prepared [filesystem snapshot](snapshots.md)). For CLI commands, see [CLI operations](cli.md).

## Ephemeral storage

A sandbox's local filesystem lives and dies with the sandbox unless downloaded or snapshotted (snapshots create independent copies). For persistent storage shared across multiple sandboxes, Render offers [shared filesystems (public alpha)](shared-filesystems.md); bex lists and creates them but does not mount one in a sandbox yet.

Sources: [Python async client](https://github.com/render-oss/sdk/blob/python/v1.13.0/python/render/sandbox/client.py), [TypeScript sandbox client](https://github.com/render-oss/sdk/blob/typescript/v1.14.0/typescript/src/sandboxes/index.ts).
