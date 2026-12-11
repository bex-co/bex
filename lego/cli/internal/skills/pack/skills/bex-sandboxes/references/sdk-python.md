# Python SDK (`render`)

Baseline: **`render` 1.13.0** (checked 2026-12-08). Construct the client with bex's API and key, as the examples do: without `base_url` the SDK calls Render's API. Requires **Python 3.11+ (`>=3.11,<4.0`)** in 1.9.0+ and uses `httpx2` for custom REST clients/transports. Inspect `pyproject.toml` / lockfiles before adapting examples, and pin the version when installing (the unversioned PyPI name once belonged to an unrelated package).

Follow the root documentation-retrieval workflow for the [Python SDK reference](https://render.com/docs/sandboxes-sdk-python.md) ([HTML](https://render.com/docs/sandboxes-sdk-python)). If docs and installed signatures disagree, inspect the installed package or matching release source.

## Imports and minimal lifecycle

Import from `render` and `render.sandbox` (`render.experimental.sandbox` emits a `DeprecationWarning` in 1.10.0+; `render_sdk` is a legacy shim).

```python
import asyncio
import os
import sys
from pathlib import Path
from tempfile import mkdtemp
from render import RenderAsync
from render.sandbox import SandboxExecExit, SandboxExecOutput


async def main():
    sandboxes = RenderAsync(base_url="https://api.bex.co", token=os.environ["BEX_API_KEY"]).sandboxes
    sandbox = await sandboxes.create(timeout_seconds=600, network_policy="deny-all")
    print(f"Sandbox ID: {sandbox.id}", file=sys.stderr)
    try:
        await sandboxes.wait_until_running(sandbox.id, timeout_seconds=120)
        exit_code = None
        command = "printf 'hello from bex\\n' > /tmp/result.txt && cat /tmp/result.txt"
        async for event in sandboxes.exec(sandbox.id, command):
            if isinstance(event, SandboxExecOutput):
                stream = sys.stderr if event.stream == "stderr" else sys.stdout
                print(event.data, end="", file=stream, flush=True)
            elif isinstance(event, SandboxExecExit):
                exit_code = event.exit_code
        if exit_code != 0:
            raise RuntimeError(f"Command did not succeed; exit code: {exit_code}")
        destination = Path(mkdtemp(prefix="bex-sandbox-")) / "result.txt"
        output = await sandboxes.copy_from(sandbox.id, "/tmp/result.txt", destination)
        if Path(output).read_text() != "hello from bex\n":
            raise RuntimeError("Unexpected output contents")
        print(f"Verified output: {output}")
    except BaseException:
        try:
            await asyncio.wait_for(sandboxes.terminate(sandbox.id), timeout=15)
        except Exception as cleanup_error:
            print(f"Cleanup failed for {sandbox.id}: {cleanup_error}", file=sys.stderr)
        raise
    else:
        try:
            await asyncio.wait_for(sandboxes.terminate(sandbox.id), timeout=15)
        except Exception as cleanup_error:
            raise RuntimeError(f"Cleanup failed for {sandbox.id}") from cleanup_error


if __name__ == "__main__":
    asyncio.run(main())
```

The 120-second wait bounds startup readiness (including per-request timeouts); `timeout_seconds=600` limits sandbox runtime. Cleanup has its own 15-second budget and reports the sandbox ID if termination is unconfirmed. A client timeout does not prove the remote operation stopped.

## File transfer, lookup, and pagination

| Operation | Python SDK (`RenderAsync(base_url="https://api.bex.co", token=os.environ["BEX_API_KEY"]).sandboxes`) |
| --- | --- |
| Upload file or directory | `await sandboxes.copy_to(id, local_path, remote_path)` (archives and extracts directories automatically) |
| Download file or directory | `await sandboxes.copy_from(id, remote_path, local_path)` (writes files or extracts directories locally with SDK extraction defenses) |
| Lookup | `await sandboxes.from_id(id)` |
| List groups | `await sandboxes.list_groups()` -> `.groups` |
| List sandboxes | `await sandboxes.list(...)` -> `.sandboxes` and `.next_cursor` (filter by `name`, `status`, `sandbox_group_id`) |

- Relative remote paths resolve under the sandbox home directory (or image `WORKDIR`), so use absolute paths.
- Download into a fresh staging directory outside the repository and home directory; `copy_from` can leave partial contents on failure. Enforce byte, expanded-size, file-count, and elapsed-time budgets for untrusted artifacts, and never follow extracted links or run downloaded code locally.
- **Listing caveat:** `Sandbox.exposed_ports` is always empty on items returned by `sandboxes.list()`; call `from_id(id)` or `ports.list(id)` to read public port URLs.

## Create options, helpers, and typed errors

- **Create inputs:** `name` (non-unique label, max 64 chars, cannot start with `sbx-`), `image` (ID or name of a ready imported image; replaces deprecated `build_id`/`build_name`), `snapshot_id`/`snapshot_name`, `sandbox_group_id` (deprecated `region` is ignored), `expose_ports` (up to 10 TCP ports), `shared_filesystems` (`[SharedFilesystemMount(name=..., mount_path=...)]`, max 1, public alpha; refused: bex does not mount one in a sandbox yet), `timeout_seconds` (`0` disables termination), `idle_timeout_seconds` (`0` disables suspension), `env`, and `network_policy` (accepts `NetworkPolicy` + `EgressRule` objects or string shorthands like `"deny-all"`, not plain dicts).
- **Readiness waits & cancellation:** Use `wait_until_running`, `snapshots.wait_until_available`, and `images.wait_until_ready` (1.13.0 polls every 100 ms for the first 2 seconds before backing off; readiness helpers do not wake suspended sandboxes). In 1.10.0+, canceling `create(wait=True)` automatically attempts to terminate the created sandbox; still set deadlines via `SandboxWaitOptions(timeout_seconds=...)` (or call `create()` then `wait_until_running()`) and inspect `SandboxCreateWaitError.sandbox_id` on wait failure.
- **Sub-clients & lifecycle:**
  - `suspend(id)` (1.11.0+): starts suspension and returns immediately; poll `from_id(id)` if confirmation is needed.
  - `images`: `import_`, `wait_until_ready`, `from_id`, `list`, `delete` ([custom images](custom-images.md)).
  - `credentials`: `create`, `from_id`, `list`, `update`, `delete`, `list_versions`, `restore` ([credential brokering](credential-brokering.md)).
  - `ports`: `expose`, `hide`, `list`, `get` ([networking and security](networking-and-security.md)).
  - `snapshots`: `create` (`ttl_seconds`), `wait_until_available`, `delete` ([snapshots](snapshots.md)).
  - `RenderAsync(base_url="https://api.bex.co", token=os.environ["BEX_API_KEY"]).shared_filesystems` (`1.13.0+`, public alpha): `create`, `list` ([shared filesystems](shared-filesystems.md)).
  - Groups: `create_group` (optional `environment_id`), `get_group`, `update_group`, `delete_group`, `set_default_group`, `set_group_environment`.
- **Typed `ClientError` subclasses (1.8.0+–1.12.0+):** `SandboxNotFoundError`, `SandboxEndedError` (`.sandbox_status`), `SandboxGroupSuspendedError`, `SandboxGroupDefaultNotDeletableError`, `ImageInUseError`, `CredentialNotFoundError`, `PortLimitExceededError`, `PortNotExposedError`.
- **Image import errors.** If `images.wait_until_ready` raises `ImageFailedError` (a `RenderError`), the import failed. Report its `.image_id` and any `.failure_reason`. If it raises `ImageWaitTimeoutError` (a `render.client.errors.TimeoutError`), the import continues after the wait expires. Keep `exc.image_id` and check its status later with `await sandboxes.images.from_id(sandbox_group_id=group_id, image_id=exc.image_id)`.

For an existing sandbox, skip creation and termination unless asked to dispose of it. In resumable applications, persist `sandbox.id` in a durable job record immediately after `create()` returns.

Sources: [Python async client](https://github.com/render-oss/sdk/blob/python/v1.13.0/python/render/sandbox/client.py), [Python sandbox types](https://github.com/render-oss/sdk/blob/python/v1.13.0/python/render/sandbox/types.py), [Python package](https://github.com/render-oss/sdk/blob/python/v1.13.0/python/pyproject.toml).
