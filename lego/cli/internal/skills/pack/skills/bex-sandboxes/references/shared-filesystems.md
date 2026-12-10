# Shared filesystems (SFS, public alpha)

Shared filesystems are in **public alpha** for bex Sandboxes and available to all workspaces. bex lists and creates shared filesystems but does not mount one in a sandbox yet: a create that mounts one (`shared_filesystems`, `sharedFilesystems`, `--shared-filesystem`) is refused with a 400 saying shared filesystems are not available on bex yet. Create the sandbox without a mount. APIs and limits may change during the alpha. Avoid using shared filesystems for mission-critical workloads.

The examples target Python SDK 1.13.0, TypeScript SDK 1.14.0, and the bex CLI. The table below lists the minimum versions for each operation.

Follow the root documentation-retrieval workflow for [Shared Filesystems](https://render.com/docs/shared-filesystems.md) ([HTML](https://render.com/docs/shared-filesystems)).

## Setup, naming, and mounting

A shared filesystem (SFS) provides persistent storage mounted across multiple sandboxes in the same workspace and region (even across different sandbox groups). Changes become visible to other mounting sandboxes in near real-time and persist beyond any single sandbox's lifetime.

- **API key permission:** Requires **Shared filesystems** (`Read & write`) in addition to Sandbox lifecycle and execution permissions when using a manually created scoped [bex API key](https://render.com/docs/api-keys.md) ([HTML](https://render.com/docs/api-keys)).
- **Naming:** 1–63 lowercase letters, digits, or hyphens, starting and ending with a letter or digit, unique per workspace.
- **Idempotent creation:** Creating an SFS that already exists returns it unchanged (fails if it is in a different region).
- **Current public alpha constraints:**
  - Mount **only at sandbox creation** (cannot attach to an already-running sandbox).
  - **Maximum 1 SFS per sandbox** (any number of sandboxes can mount the same SFS).
  - **Oregon region only** and **sandboxes only** (other bex service types cannot mount an SFS).
  - **No delete API yet** — an SFS cannot currently be deleted.
  - **Mount shadowing:** Mounting over an existing local directory shows SFS contents while preserving hidden local files underneath (snapshots include hidden local files, not SFS contents).

| Operation | Python (`1.13.0+`) | TypeScript (`1.13.0+`) | bex CLI |
| --- | --- | --- | --- |
| Create standalone | `await RenderAsync(base_url="https://api.bex.co", token=os.environ["BEX_API_KEY"]).shared_filesystems.create("agent-data")` | `await new Render({ baseUrl: "https://api.bex.co", token: process.env.BEX_API_KEY }).sharedFilesystems.create({ name: "agent-data" })` | `bex shared-filesystems create --name agent-data` (alias `bex sfs`) |
| List workspace SFS | `await RenderAsync(base_url="https://api.bex.co", token=os.environ["BEX_API_KEY"]).shared_filesystems.list()` | `await new Render({ baseUrl: "https://api.bex.co", token: process.env.BEX_API_KEY }).sharedFilesystems.list()` | `bex shared-filesystems list --output json` (`bex sfs list`) |
| Mount on create (refused: bex does not mount one in a sandbox yet) | `sandboxes.create(shared_filesystems=[SharedFilesystemMount(name="agent-data", mount_path="/data")])` | `sandboxes.create({ sharedFilesystems: [{ name: "agent-data", mountPath: "/data" }] })` | `bex sandboxes create --shared-filesystem agent-data:/data --wait` |

Import `SharedFilesystemMount` from `render.sandbox` in Python. `mount_path` / `mountPath` must be an absolute path.

## Concurrency and locking

An SFS does **not** automatically lock files across sandboxes:

- **No uncoordinated concurrent appends:** Appending to the same file from multiple sandboxes—even with `O_APPEND`—can lose or corrupt data. Use a single writer per file or coordinate with an exclusive lock.
- **File locks & `flock`:** Tools using file-based locks (Git, SQLite's default rollback journal mode) work across sandboxes. For custom tooling, coordinate with `flock` using a lockfile **stored on the SFS itself** (local lockfiles are invisible to other sandboxes) and keep lockfiles in place while any sandbox may use them (do not delete/replace active lockfiles).
- **No shared-memory coordination:** Mechanisms that require shared memory across clients—such as **SQLite WAL mode**—are **not supported** and can corrupt data.
- **Notifications:** `inotify` reports only changes made by processes inside the same sandbox, not changes from other sandboxes.

## Snapshots, backups, and limits

- **Excluded from snapshots:** Neither `filesystem` nor `runtime` snapshots include SFS contents, and mounting an SFS on restore does not revert SFS data to snapshot time. To back up SFS data, mount it in a sandbox and copy files to separate storage.
- **Runtime snapshot restore rule:** When restoring from a `runtime` snapshot whose source sandbox mounted an SFS, the restored sandbox **must mount the exact same SFS at the exact same mount path**. If the source did not mount an SFS, the restored sandbox may mount one freely.
- **Public alpha limits & pricing:** Up to **100 GB per SFS** and **200 GB combined across all SFS in a workspace** (subject to change during public alpha). Shared filesystems are not currently billed during public alpha.

Sources: [Python SFS client](https://github.com/render-oss/sdk/tree/python/v1.13.0/python/render/shared_filesystem), [TypeScript SFS client](https://github.com/render-oss/sdk/tree/typescript/v1.14.0/typescript/src/sharedFilesystems).
