# w8-routine · m986 — A shared filesystem can be deleted and mounted read-only, as on Render since CLI v2.46.0 and SDK 1.17.0/1.18.0

**Worker:** worker8 **Goal:** bex serves the two shared-filesystem behaviors Render shipped on 2026-12-22: `DELETE /v1/shared-filesystems/{sharedFilesystemId}` with Render's answers (204, a 404 for a filesystem the workspace does not have, a 409 `shared_filesystem_in_use` while a sandbox that has not ended mounts it), and a sandbox mount's `readOnly: true`. The unmodified Render CLI v2.46.0 (`render sfs delete`) and Render's SDKs (`sharedFilesystems.delete`, `readOnly` mounts) then work against bex. **Status:** done (t001–t007 done; production walk passed 2026-12-23)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | `DELETE /v1/shared-filesystems/{id}` deletes a filesystem the workspace has, frees its name at once and purges its data in the background; 404 and 409 as Render answers — **DONE** | 1h30m | — |
| [t002](done/t002.md) | A sandbox mount accepts `readOnly: true`, mounts that filesystem read-only, and reads it back — **DONE** | 1h | — |
| [t003](done/t003.md) | Blast radius: snapshots, the workspace purge and orphan sweep, API-key areas, the pinned contracts and the ledgers — **DONE** | 45m | t001, t002 |
| [t004](done/t004.md) | Render parity: REST, GraphQL, MCP and the dashboard — **DONE** | 30m | t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 30m | t004, t005 |
| [t007](done/t007.md) | Closeout: production walk with the unmodified Render CLI v2.46.0 and a Render SDK — **DONE** | 30m | t006 |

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
- **Docs lag:** render.com/docs/shared-filesystems (read 2026-12-22) still says "It is not possible to delete an SFS" and does not mention `readOnly`. Render's own clients are newer than the page, so they set the target here, as an official template's code outranked a docs reading for [w8-routine/303](../../done/303.md).

## Source + Goal linkage

- **Source:** routine `cli-qa` (`/qa-find-bugs-cli w8-routine`), sweep r-8e81, 2026-12-22, production pin `96819d121ef8`. The sweep built the newest Render CLI release, v2.46.0 (out about 12 minutes before the sweep began), and walked its changes against bex.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first) and [ADR104 § Shared filesystems](../../../../docs/ADR104-sandbox-render-parity.md), which lists "no delete" among Render's contract (read 2026-12-09). That fact changed on 2026-12-22.
- **Expected outcome:** a Render user who runs `render sfs delete` or an SDK's delete against bex deletes the filesystem, and an agent that mounts a dataset read-only gets a read-only mount, instead of a misleading "not found" and a `400`.
- **Why now:** w41/m1 recorded `shared_filesystem_in_use` as having "no operation" because "neither the pin nor Render's clients carry that delete" ([w41/m1](../../../w41/done/m1/README.md)); all three of Render's clients carry it since 2026-12-22. Until bex serves the delete, a filesystem made on bex can never be removed, so fixtures (another session's SDK-compat filesystem has lived in `bex-canary` since 2026-12-10) and users' test filesystems accumulate against the 200 GB per-workspace cap.
- **Related, not duplicated:** [w6/m888](../../../w6/blocked/m888/README.md) built shared filesystems and is parked on the sandbox pool's gVisor roll (cross-sandbox `flock`); neither its tasks nor its DoD include a delete or `readOnly`, and this milestone does not need the roll. [w6/307](../../../w6/done/307.md) bumps bex's own CLI pin; `bex sfs delete` arrives with a bump to v2.46.0 and needs t001's route to work.
- **Severity:** major (a documented Render operation answers a wrong 404, and a filesystem can never be removed).
- **Unverified:** Render's live answers (no Render API key on this host; the shapes above come from Render's CLI fake API and SDK code); whether Render's API-key areas gained a delete permission for shared filesystems (t004 reads Render's key dialog); the exact error text of a write to a read-only mount on Render (gVisor's and the kernel's `EROFS` read "Read-only file system").

## Triage and implementation (2026-12-22, `/loopx w8-routine`)

**Verdict: work.** At `origin/main` `0915e5ea64` the premise held: `sandbox/sharedfs.go` registered only `GET` and `POST /v1/shared-filesystems`, and `SandboxSharedFilesystem` had only `name` and `mountPath` under the strict create decoder. No `.pm/DO_NOT_DO.md` rule touches it, and nothing outside production gates t001–t006. t007 needs a production pin that carries the code.

Shipped in `b89da5de25` and `836a743400` (the events guard's excuse for the delete, which records its `sfs-` id):

- **t001.** `DELETE /v1/shared-filesystems/{sharedFilesystemId}` answers `204` with no body; `404` "shared filesystem not found" (code `SHARED_FILESYSTEM_NOT_FOUND`, Render's carries none) for an id the caller's workspaces do not have, another workspace's included (`ScopeByVisibleID`); and `409 shared_filesystem_in_use` with Render's message while a sandbox that has not ended mounts it: a create in flight, a running or a suspended sandbox. `store.DeleteSharedFilesystem` locks the row, reads the mounts and deletes in one transaction, and `RecordSandbox` reads a live record's filesystems under a share lock, so a create racing a delete is recorded first (the delete answers `409`) or refused itself (`409 SHARED_FILESYSTEM_DELETED`). The name is free at once. The agent's new `DELETE /v1/workspaces/{ws}/filesystems/{sfs}` clears the quota, removes the directory and rebalances the workspace; bex-api calls it after the answer with three retries (5 s, 30 s, 2 min). Key action `sharedfilesystems.delete` ("Delete shared filesystems") at Shared filesystems Read & write; `can_create`; audited with the id. Deviation: the CLI check ran against bex-api's composed server in a test harness, not a dev-8 stack, which this host cannot run (inotify limits, as for w8-routine/m161 and w8-routine/m160): the unmodified Render CLI v2.46.0 (built from tag `b9cd95553564`) ran `sfs create`, `sandboxes create --shared-filesystem`, `sfs delete` (preview), `sfs delete --confirm` while mounted (exit 1, `received response code 409 (shared_filesystem_in_use): …`), `sfs delete --confirm` (exit 0, `meta.deleted: true`), `sfs list` (`[]`) and a last `sfs delete --confirm` (exit 1, `shared filesystem not found in the active workspace`).
- **t002.** A mount's `readOnly` is decoded, recorded in the sandbox record's JSON (no migration), answered on create, get and list only when true (Render's clients omit it when false), and sent to OpenSandbox as the mount's `readOnly`. A read-only mount of a missing name creates the filesystem. A resume rebuilds the pod from the BatchSandbox spec, which keeps the bit. The request gate needed nothing: the pinned create-sandbox schema has no `sharedFilesystems` and no `additionalProperties: false`. OpenSandbox 0.2.2 refuses two mounts of one claim with different `readOnly` (`volume_helper.py` `ensure_shared_pvc_read_only_policy`), and every bex mount is a subPath of the one `shared-filesystems` claim, so `deploy/opensandbox/patches/server-shared-claim-read-only.py` makes the claim's pod volume read-only only when every mount of it is, and keeps each mount's own `readOnly`; its build check fails on the unpatched server. Render's Python SDK 1.17.0 against the composed server: a `read_only=True` mount read back `read_only=True` on create and on `from_id`, a second sandbox's mount `read_only=False`, `delete` while mounted raised `SharedFilesystemInUseError`, then deleted, then raised `SharedFilesystemNotFoundError`.
- **t003.** Snapshots: bex captures no runtime snapshot (ADR104 D4, `CodeSnapshotRuntimeUnsupported`), and a filesystem snapshot's restore inherits no mounts (`inheritFromSnapshot`), so no restore depends on a deleted filesystem and there is nothing to refuse; the acceptance test cannot exist until runtime snapshots do (w2/m322). The orphan sweep (`OrphanSweeper.Filesystems`, wired in `cmd/api/main.go`) deletes the directory of each filesystem of an existing workspace whose row is gone, reading the store before the rows; the agent's gauge drops what the directory held. The key areas, scope matrix, rate classes, by-id guard, write census, cross-workspace matrix and swept-verb count cover the route. `shared_filesystem_in_use` moved to `emittedRenderErrorCodes`. ADR104 § Shared filesystems, ADR018 (`render-operation-omissions.md`, `surface-pins-and-corrections.md`), `render-client-operations.md`, `render-client-vocabulary.md` and `dashboard-operations.md` record the delete and `readOnly`. The client-operations rows for the shared-filesystem routes stay `omitted`: `renderCLIOperationsOutsideSpec` may hold only what the pinned CLI (v2.44.0) sends, so the delete's row can turn `served` with [w6/m1159](../../../w6/m1159/README.md)'s pin bump. `lego/cli/testdata/sandbox-not-offered-contract.json` and the SDK v1.16.0 contract record the pinned clients, which send no delete; they gain it with those pins.
- **t004.** The table below.
- **t005.** `/simplify` ran over the diff: the store's delete returns only an error (its row went unused), and the agent's two deletes share one call. Every test still passes.
- **t006.** New tests, each seen failing on the pre-milestone code (they do not compile there, and the mutation checks below fail them): `TestDeleteSharedFilesystemPG` (every record shape that has not ended holds the filesystem; fails with the in-use check removed), `TestSandboxRecordAndSharedFilesystemDeleteRacePG` (both lock orders; fails with the share-locked read removed), `TestSharedFilesystemDeleteWaitsForItsSandboxesPG` (running, suspended, terminated, purge, name reuse, the read-only mount read back from Postgres), `TestSharedFilesystemDeleteAnswersAsRenders`, `TestSharedFilesystemDeleteInUseIsRenders409`, `TestSharedFilesystemDeleteStaysInTheCallersWorkspaces`, `TestSandboxMountsASharedFilesystemReadOnly` (fails with the bit not passed to the volume), `TestSharedFilesystemDeletePurgesItsDataAfterTheAnswer` (a failed purge is retried), `TestSandboxCreateRacingADeleteOfItsFilesystemIsRefused`, `TestOrphanSweepDeletesTheDataOfDeletedSharedFilesystems`, the delete's key-permission legs in `TestSharedFilesystemsNeedTheirOwnKeyPermission`, and in `lego/operator/internal/sfsstore` `TestDeleteFilesystemRemovesOneSFSAndFreesItsShare`, `TestHTTPDeletesOneFilesystem` and the refused-id cases. `go test ./...` passes in `lego/backend` and the ship gate ran the operator tests the push reaches.

## Render parity (t004, 2026-12-22)

| Surface | bex | Render |
| --- | --- | --- |
| REST `DELETE /shared-filesystems/{id}` | `204`; `404` "shared filesystem not found"; `409 shared_filesystem_in_use` while a sandbox that has not ended mounts it | The same (CLI v2.46.0 fake API, SDK error mapping) |
| REST `POST /sandboxes` `sharedFilesystems[].readOnly` | Accepted; the mount is read-only; reads answer it when true | Accepted, `readOnly *bool` with `omitempty` on create and reads ("Defaults to false") |
| GraphQL | No shared-filesystem verb or field, as before | Render's dashboard creates none and offered no delete (read 2026-12-07) |
| MCP | No shared-filesystem tool, as before | `render-oss/render-mcp-server` (`main` at `7466dedd`, 2026-12-17) has no shared-filesystem or sandbox tool |
| Dashboard | No Shared filesystems view; the API-key dialog lists "Delete shared filesystems" under Shared filesystems Read & write (from the served catalog) | Shows CLI and SDK commands only (2026-12-07); render.com/docs/api-keys (2026-12-22) lists List and Create, no delete |
| bex CLI | `bex sfs delete` arrives with [w6/m1159](../../../w6/m1159/README.md)'s bump to v2.46.0 | `render sfs delete` |

Not verified against Render's live API: no Render API key on this host, so its shapes come from its CLI's fake API and its SDKs' code. Render's key dialog may yet show a delete permission at another level.

## Unblock (2026-12-23, `/loopx w8-routine`)

The gate cleared by itself: production's pin `c021b2d71208` (`f367d6a6a3 chore(deploy): pin platform images to c021b2d71208`, the newest on `origin/main` at `0eb3fd7c45`) carries `836a743400` and `b89da5de25` (`git merge-base --is-ancestor`). Source: verified evidence. Next: t007's production walk in `bex-canary` as the QA user with the unmodified Render CLI v2.46.0 and Render's Python SDK 1.17.0, including t002's `EROFS` check, then the closeout. The walk also deletes `qa-20261222-3c46-sfs` (`sfs-dckv6r3ru4pc738249ug`, disposable), which w6/m1159's walk left for this milestone ([docs/cli-compatibility-checklist.md](../../../../docs/cli-compatibility-checklist.md)).

## Production walk (t007, 2026-12-23 23:19:53–23:22:51 UTC, pin `c021b2d71208`)

**Verified: every line of the definition of done holds on production.**

**Setup.** `bex-canary`, as the QA user by a headless device login (`scripts/qa-login.sh`) into an isolated config. Render CLI v2.46.0 is the `cli_2.46.0_linux_arm64.zip` release binary, checked against the release's `cli_2.46.0_SHA256SUMS` and run unmodified with `RENDER_HOST=https://api.bex.co/v1/`. Render's Python SDK is `render-sdk==1.17.0` from PyPI in a fresh virtualenv, used as `Render(base_url="https://api.bex.co")` with the CLI's token as `RENDER_API_KEY`. The REST probes sent the same token.

1. **Create, delete, list, delete again.**
   - `render sfs create --name qa-20261223-5ada-sfs -o json` exited 0 (`sfs-dcm5e6est30c739qn490`).
   - `render sfs delete qa-20261223-5ada-sfs -o json` previewed it (`meta.deleted: false`, "re-run with --confirm to delete").
   - `render sfs delete qa-20261223-5ada-sfs --confirm -o json` exited 0 with `meta.deleted: true`, and `render sfs list -o json` no longer listed it.
   - A REST `DELETE /v1/shared-filesystems/sfs-dcm5e6est30c739qn490` then answered `404` "shared filesystem not found" (code `SHARED_FILESYSTEM_NOT_FOUND`, `params.id` the id). A third CLI delete exited 1 with "shared filesystem not found in the active workspace: qa-20261223-5ada-sfs".
   - The name was free at once: `sfs create` with the same name 6 s later made `sfs-dcm5e9est30c739qn4ag`. `render sfs delete sfs-dcm5e9est30c739qn4ag --confirm -o text` deleted it by id and printed "Deleted shared filesystem qa-20261223-5ada-sfs (sfs-dcm5e9est30c739qn4ag)". The next REST `DELETE` answered `404`.
2. **In use while running and while suspended, then deleted.**
   - `render sandboxes create --name qa-20261223-5ada-sbx1 --plan 1c-2g --network-policy deny-all --timeout 1800 --idle-timeout 900 --shared-filesystem qa-20261223-5ada-m2-sfs:/data --wait --confirm -o json` was running in 10 s. The mount created the filesystem (`sfs-dcm5ed99qj3c73bdpekg`), and `sandboxes exec` wrote `/data/probe.txt` to it.
   - While the sandbox ran, `render sfs delete qa-20261223-5ada-m2-sfs --confirm -o json` exited 1 with `Error: received response code 409 (shared_filesystem_in_use): shared filesystem is mounted by a sandbox that has not ended; terminate those sandboxes before deleting it`. A REST `DELETE` answered `409` with `"code": "shared_filesystem_in_use"` and the same message.
   - `render sandboxes suspend` returned, and the sandbox read `suspended` 5 s later. The CLI and REST deletes both answered the same `409` again.
   - `render sandboxes stop` ended it, and the sandbox read `terminated` 2 s later. `render sfs delete … --confirm -o json` then exited 0 with `meta.deleted: true`, and a REST `DELETE` answered `404`.
3. **A read-only mount (SDK).**
   - Sandbox `qa-20261223-5ada-rw` mounted `qa-20261223-5ada-m3-sfs` at `/data` with no `read_only`, which created the filesystem, and wrote `/data/probe.txt`.
   - Sandbox `qa-20261223-5ada-ro` mounted the same filesystem with `SharedFilesystemMount(…, read_only=True)` at `/data`, and `qa-20261223-5ada-m4-sfs` read-write at `/scratch`, so one sandbox held both modes, through the carried OpenSandbox patch. Its `/proc/mounts` read `/data ro` and `/scratch rw`.
   - It read the other sandbox's file. `echo … > /data/ro.txt` exited 1 with `bash: line 1: /data/ro.txt: Read-only file system`, and `touch /data/ro2.txt` failed with "Read-only file system" (`EROFS`). A write to `/scratch` passed.
   - The read-write sandbox then wrote `/data/second.txt`, and the read-only sandbox read it.
   - `sandboxes.from_id` and `sandboxes.list` answered the read-only sandbox's mounts as `read_only=True` for `/data` and `read_only=False` for `/scratch`. REST `GET /v1/sandboxes/{id}` answered `"readOnly": true` on `/data` and no `readOnly` on `/scratch`.
   - While both sandboxes ran, `shared_filesystems.delete` raised `SharedFilesystemInUseError` ("delete shared filesystem failed: shared filesystem is mounted by a sandbox that has not ended; terminate those sandboxes before deleting it"). Once both were terminated, `delete` returned for each filesystem, and a second `delete` raised `SharedFilesystemNotFoundError` ("shared filesystem sfs-… not found").
4. **A mount without `readOnly`.** The read-write sandbox wrote twice, its mount read back `read_only=False` through `from_id` and `list`, and REST answered it with no `readOnly` key, which Render's clients read as false.
5. **Nothing left.**
   - The store's directory for `bex-canary` (`/srv/sfs/data/tea-daif693dqjvc73e7as3g-sandbox/` in `sfs-store-0`, read with a production kubeconfig from `scripts/ops/fetch-app-kubeconfig.sh`) held `sfs-dcm5ed99qj3c73bdpekg/probe.txt` before that filesystem's delete. 14 s after the delete, the directory was gone.
   - After the SDK leg, only `sfs-dcdfl9hu7klc73ar1i30` was left there. That is `sdk-compat-sfs`, the SDK compatibility harness's fixture, which this walk did not touch. The filesystems only `sfs create` made were never mounted, so they never had a directory: the store makes one on a sandbox's first mount.
   - Last, `qa-20261222-3c46-sfs` (`sfs-dckv6r3ru4pc738249ug`, disposable), which w6/m1159's walk left for this milestone, was deleted with a REST `DELETE`: `204` with an empty body, then `404`.
   - Afterwards, `render sfs list` listed only `sdk-compat-sfs`, `render sandboxes list` listed none of the walk's sandboxes, and each of them read `terminated`. The two QA sessions were logged out, and their cookie jars and the kubeconfig were removed.

**Fixtures** (all disposable, `bex-canary`). Shared filesystems are not billed. The sandboxes ran 66 s of `1c-2g` in all, at most $0.002 at list price ($0.084 per CPU-hour, $0.0133 per GiB-hour).

| Fixture | Plan | Lived | After |
| --- | --- | --- | --- |
| Shared filesystem `sfs-dcm5e6est30c739qn490` (disposable) | not billed | 6 s | `404` |
| Shared filesystem `sfs-dcm5e9est30c739qn4ag` (disposable) | not billed | 4 s | `404` |
| Sandbox `sbx-dcm5ed99qj3c73bdpek0` (disposable) | 1c-2g | 40 s | `terminated` |
| Shared filesystem `sfs-dcm5ed99qj3c73bdpekg` (disposable) | not billed | 48 s | `404`, directory gone |
| Sandbox `sbx-dcm5fcmst30c739qn4ig` (disposable), read-write | 1c-2g | 15 s | `terminated` |
| Sandbox `sbx-dcm5fdh9qj3c73bdpf10` (disposable), read-only | 1c-2g | 11 s | `terminated` |
| Shared filesystem `sfs-dcm5fcmst30c739qn4j0` (disposable) | not billed | 16 s | `404`, directory gone |
| Shared filesystem `sfs-dcm5fdh9qj3c73bdpf20` (disposable) | not billed | 12 s | `404`, directory gone |
| Shared filesystem `sfs-dckv6r3ru4pc738249ug` (disposable), w6/m1159's | not billed | since 2026-12-22 | `404` |

**Still not verified:** Render's live answers. There is no Render API key on this host, so the reference is still Render's CLI fake API and its SDKs' code.
