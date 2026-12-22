# w8-routine · m986 — A shared filesystem can be deleted and mounted read-only, as on Render since CLI v2.46.0 and SDK 1.17.0/1.18.0

**Worker:** worker8 **Goal:** bex serves the two shared-filesystem behaviors Render shipped on 2026-12-22: `DELETE /v1/shared-filesystems/{sharedFilesystemId}` with Render's answers (204, a 404 for a filesystem the workspace does not have, a 409 `shared_filesystem_in_use` while a sandbox that has not ended mounts it), and a sandbox mount's `readOnly: true`. The unmodified Render CLI v2.46.0 (`render sfs delete`) and Render's SDKs (`sharedFilesystems.delete`, `readOnly` mounts) then work against bex. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | `DELETE /v1/shared-filesystems/{id}` deletes a filesystem the workspace has, frees its name at once and purges its data in the background; 404 and 409 as Render answers | 1h30m | — |
| [t002](t002.md) | A sandbox mount accepts `readOnly: true`, mounts that filesystem read-only, and reads it back | 1h | — |
| [t003](t003.md) | Blast radius: snapshots, the workspace purge and orphan sweep, API-key areas, the pinned contracts and the ledgers | 45m | t001, t002 |
| [t004](t004.md) | Render parity: REST, GraphQL, MCP and the dashboard | 30m | t003 |
| [t005](t005.md) | Simplify | 15m | t004 |
| [t006](t006.md) | Test coverage | 30m | t004, t005 |
| [t007](t007.md) | Closeout: production walk with the unmodified Render CLI v2.46.0 and a Render SDK | 30m | t006 |

Total: **7 tasks, about 5h**.

## Definition of done

On production, in `bex-canary`, as the QA user, with the unmodified Render CLI v2.46.0 pointed at bex (`RENDER_HOST=https://api.bex.co/v1/`, an isolated config) and Render's TypeScript SDK 1.18.0 or Python SDK 1.17.0:

1. `render sfs create --name qa-<date>-<nonce>-sfs` then `render sfs delete qa-<date>-<nonce>-sfs --confirm -o json` exits 0 with `meta.deleted: true`; `render sfs list -o json` no longer lists it; REST `DELETE` of the same id again answers `404`.
2. With a sandbox that has not ended (running, then suspended) mounting a filesystem, the delete answers `409` with `"code": "shared_filesystem_in_use"` and the CLI exits 1 naming the fix; after the sandbox is terminated the delete answers `204`.
3. A sandbox created with `sharedFilesystems: [{name, mountPath, readOnly: true}]` reads the filesystem, a write there fails (`EROFS`, "Read-only file system"), another sandbox mounting it read-write can still write, and the sandbox's read answers the mount with `readOnly: true`.
4. A mount created without `readOnly` stays writable, and its read answers `readOnly: false` or omits it as Render's client accepts.
5. Nothing is left behind: every fixture filesystem is deleted with the new route, and its data directory is gone from the store.

## Sweep evidence (2026-12-22, pin `96819d121ef8`)

Found by routine `cli-qa` sweep r-8e81, 01:06–01:55 UTC, QA user by device login, workspace `bex-canary`. Render CLI v2.46.0 (tag commit `b9cd95553564`, released 2026-12-22 00:53 UTC) built unmodified from its source, pointed at bex with an isolated copy of the sweep's config.

```sh
render sfs list -o json                        # exit 0: one filesystem (another session's SDK-compat fixture)
render sfs delete <that name> -o json          # exit 0: preview only, {"meta": {"deleted": false, "message": "re-run with --confirm to delete"}}
render sfs delete qa-nope-8e81 --confirm -o json   # exit 1: Error: shared filesystem not found in the active workspace: qa-nope-8e81 (client-side, no DELETE sent)
```

The `--confirm` delete of an existing filesystem was not sent: the only one in the workspace is not this sweep's, and a filesystem this sweep created could not have been deleted afterwards. bex's answer to the request the CLI would send, with a synthetic id:

```text
DELETE /v1/shared-filesystems/sfs-00000000000000000000            → 404 {"error":"not found","id":"not_found","message":"not found"}
DELETE /v1/shared-filesystems/sfs-00000000000000000000?ownerId=…  → 404, the same body
GET and PATCH of the same path                                     → 404, the same body
```

That is the mux's own miss: `lego/backend/internal/sandbox/sharedfs.go:174` and `:187` register only `GET` and `POST /v1/shared-filesystems`, so an existing filesystem's delete gets the same `404`. Render's clients read a `404` as "not found": the Go SDK's `Delete` (`go/pkg/render/sharedfilesystems.go:110-119` at `typescript/v1.18.0`) returns `ErrSharedFilesystemNotFound`, the TypeScript SDK throws `SharedFilesystemNotFoundError`, and the CLI prints the API error. A user is told a filesystem `sfs list` shows does not exist.

`readOnly` was not sent live: a sandbox create is not free, and a mount names a filesystem by name, which creates it if it is missing. From the code at the pin (`git show 96819d121ef8:…`): `SandboxSharedFilesystem` (`lego/backend/internal/sandbox/sharedfs_mount.go:53-56`) has only `name` and `mountPath`, and `POST /v1/sandboxes` decodes with `core.WithStrictJSONDecoding` (`sandbox/rest.go:72`), whose `DisallowUnknownFields` refuses the nested `readOnly` with a `400` before anything is created. Unverified live.

## Render

- **CLI v2.46.0** (`render-oss/cli` `1af42c6`, #1017; release notes "Alpha: `render shared-filesystems delete` (alias `render sfs delete`) to delete a shared filesystem by ID or name. It previews the filesystem by default; pass `--confirm` to delete"). The command's help: "Delete a shared filesystem in the active workspace and all of its data. This action is irreversible. The name can be used again right away: a sandbox that mounts it afterwards gets a new, empty filesystem. The data is removed in the background a few minutes later. Runtime snapshots of sandboxes that mounted the filesystem can no longer be restored. A filesystem that a sandbox still mounts can't be deleted, including by a suspended sandbox." The commit message: "The API has no single-filesystem GET, so the command finds the filesystem in the workspace's list, by ID first, then by name … A filesystem that a sandbox that has not ended still mounts fails with the API's 409 (shared_filesystem_in_use)". Its fake API (`internal/fakes/renderapi/sharedfilesystems.go:114-136`) answers `204`, `404` "shared filesystem not found", and `409` "shared filesystem is mounted by a sandbox that has not ended; terminate those sandboxes before deleting it" with code `shared_filesystem_in_use`.
- **Regenerated client** (`95c86b2`, #1013): adds `DELETE /shared-filesystems/{sharedFilesystemId}` (`delete-shared-filesystem`), the optional `sharedFilesystems/items/readOnly` on the `POST /sandboxes` request and on `GET /sandboxes`, `GET /sandboxes/{id}` and the create's `201`. The field's doc comment: "Whether the sandbox can only read the filesystem. Writes to a read-only mount fail. Other sandboxes can still mount the same filesystem read-write. Defaults to false."
- **SDKs** (`render-oss/sdk` typescript/v1.18.0 and python/v1.17.0, released 2026-12-22 00:54 UTC): "Alpha: `sharedFilesystems.delete({ sharedFilesystemId })` deletes a shared filesystem and its data. It throws `SharedFilesystemInUseError` while a sandbox still mounts it, or `SharedFilesystemNotFoundError` if it does not exist. Runtime snapshots that mounted a deleted filesystem can no longer be restored." and "Sandbox shared filesystem mounts accept `readOnly: true` to prevent writes from that sandbox. Existing mounts remain writable by default." The Python notes add that `SharedFilesystemMount` "preserves the access mode when reading sandbox mounts", and `ErrorCode` includes `shared_filesystem_in_use`.
- **Docs lag:** render.com/docs/shared-filesystems (read 2026-12-22) still says "It is not possible to delete an SFS" and does not mention `readOnly`. Render's own clients are newer than the page, so they set the target here, as an official template's code outranked a docs reading for [w8-routine/303](../done/303.md).

## Source + Goal linkage

- **Source:** routine `cli-qa` (`/qa-find-bugs-cli w8-routine`), sweep r-8e81, 2026-12-22, production pin `96819d121ef8`. The sweep built the newest Render CLI release, v2.46.0 (out about 12 minutes before the sweep began), and walked its changes against bex.
- **Goal linkage:** [ADR008 § Render parity first](../../../docs/ADR008-vision.md#render-parity-first) and [ADR104 § Shared filesystems](../../../docs/ADR104-sandbox-render-parity.md), which lists "no delete" among Render's contract (read 2026-12-09). That fact changed on 2026-12-22.
- **Expected outcome:** a Render user who runs `render sfs delete` or an SDK's delete against bex deletes the filesystem, and an agent that mounts a dataset read-only gets a read-only mount, instead of a misleading "not found" and a `400`.
- **Why now:** w41/m1 recorded `shared_filesystem_in_use` as having "no operation" because "neither the pin nor Render's clients carry that delete" ([w41/m1](../../w41/done/m1/README.md)); all three of Render's clients carry it since 2026-12-22. Until bex serves the delete, a filesystem made on bex can never be removed, so fixtures (another session's SDK-compat filesystem has lived in `bex-canary` since 2026-12-10) and users' test filesystems accumulate against the 200 GB per-workspace cap.
- **Related, not duplicated:** [w6/m888](../../w6/blocked/m888/README.md) built shared filesystems and is parked on the sandbox pool's gVisor roll (cross-sandbox `flock`); neither its tasks nor its DoD include a delete or `readOnly`, and this milestone does not need the roll. [w6/307](../../w6/done/307.md) bumps bex's own CLI pin; `bex sfs delete` arrives with a bump to v2.46.0 and needs t001's route to work.
- **Severity:** major (a documented Render operation answers a wrong 404, and a filesystem can never be removed).
- **Unverified:** Render's live answers (no Render API key on this host; the shapes above come from Render's CLI fake API and SDK code); whether Render's API-key areas gained a delete permission for shared filesystems (t004 reads Render's key dialog); the exact error text of a write to a read-only mount on Render (gVisor's and the kernel's `EROFS` read "Read-only file system").
