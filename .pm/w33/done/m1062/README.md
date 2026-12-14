# w33 · m1062 — Prevent orphaned failed sandbox images and bound OCI layer inspection inside `bex-api`

**Worker:** worker33 **Goal:** ensure failed and stale sandbox image builds never permanently leak Zot registry tags during cleanup or reaping, and bound tar-entry counts, retained `fileTree` memory, and inspection duration in `sandbox.readFiles` alongside Render's 40 GB unpacked-storage limit. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Include `status = 'failed'` builds in `PGStore.SandboxBuildIDs` and reap Zot tags when `FailStaleSandboxBuilds` fails stalled imports — **DONE** | 30m | — |
| [t002](done/t002.md) | Cap tar entries, retained path/link bytes, and inspection duration in `sandbox.readFiles` alongside Render's 40 GB unpacked-byte limit — **DONE** | 40m | — |
| [t003](done/t003.md) | Surface deterministic `buildFailure` reasons on exceeded inspection bounds while preserving Render's 40 GB storage message and merged-`/usr` boot-tool checks — **DONE** | 20m | t001, t002 |
| [t004](done/t004.md) | Render parity — verify `create-sandbox-build` / `get-sandbox-build` failure codes, 40 GB storage messaging, and group delete cleanup across REST, GraphQL, and MCP — **DONE** | 20m | t001, t002, t003 |
| [t005](done/t005.md) | Simplify — `/simplify` over changed code — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Test coverage — failed-build Zot cleanup, stale-build reaping, zero-byte tar-entry bomb bounds, and merged-`/usr` boot-tool checks — **DONE** | 30m | t004, t005 |
| [t007](done/t007.md) | Closeout — verify DoD, move tasks and milestone to `done/`, rewrite inbound links — **DONE** | 15m | t006 |

## Definition of done

- `PGStore.SandboxBuildIDs` includes `status = 'failed'` builds so `finishGroupDelete` and `WorkspacePurger` retry deleting Zot tags orphaned by transient post-copy cleanup errors, `FailGroupSandboxBuilds`, or replica crashes; stale-build reaping (`FailStaleSandboxBuilds`) also attempts best-effort Zot tag cleanup for builds it transitions to `failed`.
- A small gzipped OCI layer containing 500,000+ zero-byte tar entries (where regular-file `unpacked == 0`) fails fast as a `failed` sandbox build with bounded memory inside `bex-api` instead of OOM-killing or pinning an import worker for 30 minutes.
- Valid OCI images (including merged-`/usr` images with `/bin -> usr/bin` symlinks) still pass boot-tool inspection, and images unpacking past Render's 40 GB limit still fail with `importStorageExceeded`.
- `cd lego/backend && go test ./internal/sandbox/... ./internal/store/...` and `cd lego/operator && make lint` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w33` (2026-12-12, Render Sandboxes, item 4), double-checked against `origin/main` `4e80ab24e5` and Render's `sandboxes-limits` docs; absorbs [`w34-routine/502`](../../../w34-routine/done/502.md) (refined: `images.run` at `images.go:1101-1106` already does best-effort `deleteImported` on `checkImported` failure, while `SandboxBuildIDs` excludes `status = 'failed'` so transient cleanup failures, `FailGroupSandboxBuilds`, and `FailStaleSandboxBuilds` permanently orphan Zot tags) and the remaining open tar-entry / `fileTree` / sub-timeout half of [`w34-routine/509`](../../../w34-routine/done/509.md) (`w5/214` already added Render's 40 GB regular-file `unpacked` cap at `image_check.go:191-196`).
- **Goal linkage:** [Render parity first](../../../../docs/ADR008-vision.md#render-parity-first), [ADR104 § Images](../../../../docs/ADR104-sandbox-render-parity.md), and [ADR018 § Render operation omissions](../../../../docs/ADR018/render-operation-omissions.md) (*Image import limits* and *Platform budget on imported sandbox images*).
- **Expected outcome:** Failed sandbox image imports can no longer permanently leak Zot's shared 100 Gi volume, and untrusted OCI image inspection cannot OOM-kill multi-tenant `bex-api` via zero-byte tar-entry floods.
- **Why now:** Post-copy OCI inspection (`w22/m785`) and the 40 GB unpacked limit (`w5/214`) are live on production's shared 100 Gi Zot volume and 200m-CPU `bex-api` pods.
- **Render parity task:** included (`t004`) because `create-sandbox-build` / `get-sandbox-build` failure states and `delete-sandbox-group` cleanup are tenant-facing across REST, GraphQL, and MCP.
