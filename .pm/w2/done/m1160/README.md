# w2 · m1160 — A sandbox mounts up to four shared filesystems, as Render's create-sandbox allows

**Worker:** worker2 **Goal:** a sandbox create takes up to four `sharedFilesystems`, each filesystem at most once and no mount path equal to or inside another, as Render's create-sandbox schema and CLI v2.44.0 now allow; every mount is mounted, prepared on resume and left out of snapshots; and w6/m888's acceptance says so. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [`sharedFilesystems` takes up to four, with Render's rules](done/t001.md) — **DONE** | 45m | — |
| t002 | [The sandbox pod mounts every filesystem, and a resume prepares each](done/t002.md) — **DONE** | 1h30m | t001 |
| t003 | [Snapshots leave out every mount, and reads list every mount](done/t003.md) — **DONE** | 45m | t002 |
| t004 | [Walk it, and amend w6/m888's acceptance](done/t004.md) — **DONE** | 30m | t003 |
| t005 | [Render parity](done/t005.md) — **DONE** | 30m | t004 |
| t006 | [Simplify](done/t006.md) — **DONE** | 20m | t005 |
| t007 | [Test coverage](done/t007.md) — **DONE** | 40m | t005 |
| t008 | [Closeout](done/t008.md) — **DONE** | 10m | t006, t007 |

Total: **8 tasks, ~5h10m**.

## Definition of done

1. `POST /v1/sandboxes` accepts two to four `sharedFilesystems` and refuses a fifth, a repeated filesystem, and a mount path equal to or inside another, with `SHARED_FILESYSTEM_MOUNT_INVALID` (tests).
2. A sandbox with several mounts gets each as its own subPath mount of the namespace's claim, the admission policy admits it, a resume prepares each directory, and a snapshot excludes each mount (tests).
3. A sandbox created with the single-id metadata still resumes (test).
4. w6/m888's definition of done and t008, ADR104 and the docs-pages row state Render's rule; `go test ./...` in `lego/backend` and `bash scripts/gitops-validate.sh` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w2` (2026-12-14), item 5, filed by `/pm them for w2`. render-oss/sdk `1f8af44` and `6771608`, and render-oss/cli `ef9e0dc`, all released 2026-12-14.
- **Goal linkage:** [ADR104 § Shared filesystems](../../../../docs/ADR104-sandbox-render-parity.md#shared-filesystems-w6m888); [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first).
- **Expected outcome:** an agent workflow that mounts, say, a shared data directory and a shared cache in one sandbox runs on bex as on Render.
- **Why now:** Render CLI v2.44.0 and both SDKs send several mounts, and bex answers 400; and w6/m888's production walk would otherwise certify the old one-mount rule.
- **Coordination:** w6/m888 is blocked on the user's Hetzner decision. This milestone changes its shipped code (`sharedfs_mount.go`, `creating.go`, the admission policy) but not its open tasks t008–t013, which then walk the new rule. A worker who prefers w6 can move this work there with `/pm`.
- **Render parity task included** (t005): REST changes.
- **Not here:** GraphQL, MCP and dashboard inputs and `snapshot_mount_mismatch` (w6/m888 t010); the production store (w6/m888's gate).


## Results (2026-12-15)

- **Shipped:** `maxSharedFilesystemMounts` is 4; a repeated filesystem name and a mount path equal to or inside another (after cleaning) answer `400 SHARED_FILESYSTEM_MOUNT_INVALID`. Each mount is its own volume and `sfs-<id>` subPath of the namespace claim; ids are stamped under `bex.co/shared-filesystem` (first, so a sandbox created before still resumes) and `bex.co/shared-filesystem-2` to `-4`, and a resume prepares each directory. The admission policy already admitted any number of distinct `sfs-` subPaths of the claim (its CEL has no count); only its wording changed. Tests: `sharedfs_mount_test.go` (`TestSharedFilesystemMountsUpToFour`, `TestSandboxMountsSeveralSharedFilesystems`, `TestMountedSharedFilesystemIDsReadsTheSingleIDForm`, the extended refusal table), which fail with the limit at 1.
- **Snapshots and reads:** a snapshot commits the rootfs only, so no mount is captured, however many; reads list every mount in request order from the record's JSON array. Nothing needed changing (w6/m888 t005's production result holds per mount).
- **Walk (t004):** dev-2 has no shared-filesystem store, so the live walk with TypeScript SDK 1.16.0 or Render CLI v2.44.0 moves to w6/m888 t008, whose acceptance now names several mounts. Not run: `TestSandboxMountReadsBackPG` needs a database and skipped here.
- **Render parity (t005), against render-oss/sdk `1f8af44` and CLI v2.44.0:** limit, once-only and no-nesting rules match. REST create and detail carry the field. GraphQL, MCP and the dashboard take no shared filesystems and stay with w6/m888 t010. No drift found. `SHARED_FILESYSTEM_MOUNT_INVALID` is bex's code; Render documents none.
- **Simplify (t006):** the single-id and multi-id readers are one pair (`stampSharedFilesystems`, `mountedSharedFilesystemIDs`); nothing left. **Test coverage (t007):** each definition-of-done line has a test; reverting the limit fails two of them.
