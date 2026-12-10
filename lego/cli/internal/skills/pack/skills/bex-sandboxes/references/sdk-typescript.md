# TypeScript SDK (`@renderinc/sdk`)

Baseline: **`@renderinc/sdk` 1.14.0** (checked 2026-12-08). Construct the client with bex's API and key, as the example does: without `baseUrl` the SDK calls Render's API. Inspect `package.json` / lockfiles before adapting examples and use the project's existing package manager.

Follow the root documentation-retrieval workflow for the [TypeScript SDK reference](https://render.com/docs/sandboxes-sdk-typescript.md) ([HTML](https://render.com/docs/sandboxes-sdk-typescript)). If docs and installed signatures disagree, inspect the installed package or matching release source.

## Minimal lifecycle and `exec()`

`waitUntilRunning` bounds both polling and individual status requests. `terminate` has no abort-signal parameter in 1.14.0; enforce a caller-process deadline if cleanup needs a strict wall-clock bound and retain the ID when termination is unconfirmed.

In 1.11.0+, `exec()` returns a `SandboxExecPromise` with `.result()` (`const { stdout, stderr, exitCode } = await sandboxes.exec(id, cmd).result()`) for non-streaming commands, while awaiting it returns the `SandboxExecution` event stream shown below. A stream can be consumed only once, so calling `.result()` after iterating throws.

```typescript
import { mkdtemp, readFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { Render } from "@renderinc/sdk";

const sandboxes = new Render({ baseUrl: "https://api.bex.co", token: process.env.BEX_API_KEY }).sandboxes;

async function main() {
  const sandbox = await sandboxes.create({
    timeoutSeconds: 600,
    networkPolicy: { type: "deny-all" },
  });
  console.error(`Sandbox ID: ${sandbox.id}`);
  try {
    await sandboxes.waitUntilRunning(sandbox.id, { timeoutMs: 120_000 });
    let exitCode: number | undefined;
    const command = "printf 'hello from bex\\n' > /tmp/result.txt && cat /tmp/result.txt";
    for await (const event of await sandboxes.exec(sandbox.id, command)) {
      if (event.type === "output") {
        (event.stream === "stderr" ? process.stderr : process.stdout).write(event.data);
      } else if (event.type === "exit") {
        exitCode = event.exit_code;
      }
    }
    if (exitCode !== 0) throw new Error(`Command did not succeed; exit code: ${exitCode}`);
    const destination = join(await mkdtemp(join(tmpdir(), "bex-sandbox-")), "result.txt");
    await sandboxes.copyFrom(sandbox.id, {
      remotePath: "/tmp/result.txt",
      localPath: destination,
      maxSizeBytes: 1024 * 1024,
    });
    if ((await readFile(destination, "utf8")) !== "hello from bex\n") {
      throw new Error("Unexpected output contents");
    }
    console.log(`Verified output: ${destination}`);
  } catch (error) {
    try {
      await sandboxes.terminate(sandbox.id);
    } catch (cleanupError) {
      console.error(`Cleanup failed for ${sandbox.id}`, cleanupError);
    }
    throw error;
  }
  try {
    await sandboxes.terminate(sandbox.id);
  } catch (cleanupError) {
    throw new Error(`Cleanup failed for ${sandbox.id}`, { cause: cleanupError });
  }
}

main().catch((error) => {
  console.error(error);
  process.exitCode = 1;
});
```

An empty file can copy successfully. The example reads the downloaded file and checks for the exact greeting, including the trailing newline, before reporting success.

## File transfer, lookup, and pagination

| Operation | TypeScript SDK (`new Render({ baseUrl: "https://api.bex.co", token: process.env.BEX_API_KEY }).sandboxes`) |
| --- | --- |
| Upload single file | `await sandboxes.copyTo(id, { localPath, remotePath })` (1.9.0+ streaming, **regular files only**) or `upload(id, remotePath, bytes)` |
| Upload directory | `copyTo` rejects directories; archive as tar and call `upload(id, remotePath, tarBytesOrStream, undefined, { contentType: "application/x-tar" })` |
| Download single file | `await sandboxes.copyFrom(id, { remotePath, localPath, maxSizeBytes })` (1.9.0+ streaming, **regular files only**) or `download(id, path, undefined, { maxSizeBytes })` (buffered `{ data, size, contentType }`) |
| Download directory | `copyFrom` rejects directories; use `download` and extract with path-containment, expanded-size, and file-count limits |
| Lookup | `await sandboxes.get(id)` |
| List groups | `await sandboxes.listGroups()` -> entries with `.sandboxGroup` |
| List sandboxes | `await sandboxes.list(...)` -> array of `{ sandbox, cursor }` (filter by `name`, `status`, `sandboxGroupId`); trailing cursor pages forward |

- Relative remote paths resolve under the sandbox home directory (or image `WORKDIR`), so use absolute paths. TypeScript `1.5.0+` normalizes transfer paths.
- **Memory & archive safety:**
  - In `1.8.0+`, `download()` buffers into memory and stops at **256 MiB by default**, throwing `SandboxDownloadTooLargeError`; pass `{ maxSizeBytes, signal }` for a tighter receive-time cap.
  - In `1.9.0+`, prefer `copyFrom(id, { remotePath, localPath, maxSizeBytes })` to stream large or untrusted single files directly to disk without buffering—`copyFrom` defaults to **unlimited**, so always pass `maxSizeBytes` for untrusted artifacts (`SandboxDownloadError` on local write failure).
  - For legacy `<1.8.0`, enforce limits via a verified streaming path or an OS-memory-limited disposable process/container (Node worker threads and V8 heap limits do not cap external buffers).
  - TypeScript leaves tar extraction to you: extract into fresh staging outside the repo/home directory with an extractor that rejects absolute paths, `..` traversal, escaping symlinks, and special files, while enforcing expanded-byte and file-count budgets. Never trust guest-reported sizes or HTTP headers alone.

## Create options, version pitfalls, and typed errors

- **Create inputs:** `name` (non-unique label, max 64 chars, cannot start with `sbx-`), `image` (ID or name of a ready imported image; replaces deprecated `buildId`/`buildName`), `snapshotId`/`snapshotName`, `sandboxGroupId` (deprecated `region` is ignored), `exposePorts` (refused: bex does not offer exposed public ports yet), `sharedFilesystems` (`[{ name, mountPath }]`, max 1, public alpha; refused: bex does not mount one in a sandbox yet), `timeoutSeconds` (`0` disables termination), `idleTimeoutSeconds` (`0` disables suspension), `env`, and `networkPolicy` (`{ type, rules }` — not older `default` or `allowedDomains` shapes).
- **1.4.0 `idleTimeoutSeconds` bug:** `@renderinc/sdk` `1.4.0` did not serialize `idleTimeoutSeconds` on high-level `create()`; casting with `as any` never fixed it. Upgrade to `1.5.0+` (`1.14.0`) and compare `sandbox.idleTimeoutSeconds` against the requested value—a mismatch is unresolved even if create succeeded.
- **Readiness waits & `AbortSignal`:** Use `waitUntilRunning`, `snapshots.waitUntilAvailable`, and `images.waitUntilReady` (`1.13.0+` polls every 100 ms for the first 2 seconds before backing off; readiness helpers do not wake suspended sandboxes). Both `images.get` and `images.waitUntilReady` accept `AbortSignal`. Record the created ID before waiting; on combined wait failure, inspect `SandboxCreateWaitError.sandboxId`.
- **Sub-clients & lifecycle:**
  - `suspend(id)` (1.11.0+): starts suspension and returns immediately; poll `get(id)` if confirmation is needed.
  - `images`: `import`, `waitUntilReady`, `get`, `list`, `delete` ([custom images](custom-images.md)).
  - `credentials`: `create`, `get`, `list`, `update`, `delete`, `listVersions`, `restore` ([credential brokering](credential-brokering.md)).
  - `ports`: `expose`, `hide`, `list`, `get`, which answer `404 SANDBOX_PORTS_UNSUPPORTED` while bex does not offer exposed public ports ([networking and security](networking-and-security.md)).
  - `snapshots`: `create` (`ttlSeconds`), `waitUntilAvailable`, `delete` ([snapshots](snapshots.md)).
  - `new Render({ baseUrl: "https://api.bex.co", token: process.env.BEX_API_KEY }).sharedFilesystems` (`1.13.0+`, public alpha): `create`, `list` ([shared filesystems](shared-filesystems.md)).
  - Groups: `createGroup` (optional `environmentId`), `getGroup`, `updateGroup`, `deleteGroup`, `setDefaultGroup`, `setGroupEnvironment`.
- **Typed `RenderError` subclasses (1.8.0+–1.12.0+):** `SandboxNotFoundError`, `SandboxEndedError` (`.sandboxStatus`), `SandboxGroupSuspendedError`, `SandboxGroupDefaultNotDeletableError`, `SandboxImageInUseError`, `SandboxImageFailedError` (`.failureReason`; `SandboxImage.failureCode`), `SandboxImageWaitTimeoutError`, `SandboxCredentialNotFoundError`, `SandboxPortLimitExceededError`, `SandboxPortNotExposedError`, `SandboxDownloadTooLargeError`, `SandboxDownloadError`.

For an existing sandbox, skip creation and termination unless asked to dispose of it. In resumable applications, persist `sandbox.id` in a durable job record immediately after `create()` returns.

Sources: [TypeScript sandbox client](https://github.com/render-oss/sdk/blob/typescript/v1.14.0/typescript/src/sandboxes/index.ts).
