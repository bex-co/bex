# w7 · m873 — Replace in-use registry credentials from Workspace Settings

**Worker:** worker7 **Goal:** A workspace admin can replace a private registry credential across all services that use it and remove the old credential in one flow. **Status:** todo (t001–t006 done; t007, the live private-image walk, is next, then t008)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | List affected services and validate the replacement — **DONE** | 45m | — |
| [t002](done/t002.md) | Rebind services safely and make retries resume — **DONE** | 75m | t001 |
| [t003](done/t003.md) | Preserve private image pulls when retiring the old credential — **DONE** | 60m | t002 |
| [t004](done/t004.md) | Add replacement to the Workspace Settings Remove flow — **DONE** | 90m | t002, t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 30m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 20m | t005 |
| [t007](t007.md) | Test coverage | 45m | t005, t006 |
| [t008](t008.md) | Closeout | 10m | t007 |

## Definition of done

- In a disposable workspace, an admin uses Workspace Settings to replace a shared registry credential on two services and remove the old one. Exercise both an existing compatible credential and a new one. The dashboard reports how many services moved, both services can deploy, and a fresh pull of a serving private image still succeeds after removal.
- An invalid replacement leaves the original bindings in place. A failed or interrupted rebind keeps the old credential available, and a retry finishes the move without duplicating credentials or overwriting a newer binding. Access checks deny cross-workspace use.
- The three GraphQL operations and the dashboard sequence match the captured Render flow. ADR018's registry-credentials row drops difference 7 and the three dashboard operation rows move from `gap` to `matched` after verification.

## Source + Goal linkage

- **Source:** Promoted [w1/264](../../w1/done/264.md) into w7 on 2026-12-09. Render's current [Workspace Settings bundle](https://dashboard.render.com/assets/WorkspaceSettings-CAJN3IXD.js), read as text, lists services, validates the selected or new replacement, and calls `updateRegistryCredentialOnServices` before `deleteRegistryCredential`. The [Render docs](https://render.com/docs/deploying-an-image#managing-credentials) confirm the reassignment prerequisite. At `origin/main` `da581cc735`, bex's `registrycreds.Service.Delete` still returns `REGISTRY_CREDENTIAL_IN_USE` for a bound credential, and the focused deletion test passes. The three replacement operations are absent from bex's GraphQL code.
- **Goal linkage:** [ADR008 Render parity first](../../../docs/ADR008-vision.md#render-parity-first) and [ADR018 Registry credentials (private images), difference 7](../../../docs/ADR018/deployment-sources-iac.md). Render parity applies because the feature changes what workspace admins can do in the dashboard and through its GraphQL operations.
- **Expected outcome:** A workspace admin can replace a shared registry credential and retire the original from one dialog. Running services retain access to the images they already serve, and subsequent deploys use the replacement.
- **Why now:** The credential table and its Remove dialog shipped in [w1/222](../../w1/done/222.md). Closing the remaining flow prevents a service from being missed when a shared token expires or is revoked.

## Progress (2026-12-09)

- Render's public bundle (`index-x-HV1IxE.js`) confirmed the exact three operation names, their arguments and the service list and validation selections. The dashboard validates an existing or new credential, updates the affected services and then calls the existing delete mutation.
- bex reuses the normal source setter, compares the saved source and credential before rebinding it, and leaves a pending marker until the Secrets the serving release references have been updated. A retry resumes those updates. The old credential stays undeletable while a service still uses it or has an interrupted replacement.
- The workspace's Admin relation is checked again before writing pull Secrets. Scoped keys also need the relevant Services grant. The API picks candidates that authenticate to the same canonical host, which supports self-hosted registries as well as hosted registries. Since w27/m1136 a Google Artifact or ECR credential can name no host, and then only the registry has to match.
- A credential also used by a build source requires changing the build source's credential before the service replacement. The service workflow keeps the existing build-source dependency check and identifies it before any service binding changes.
- The local mock cluster API recovered and authenticated Zot answered 401 anonymously and 200 with its own builder credentials. Zot is an internal build registry. The external image checks deny its host, so it cannot exercise the customer private-image path. Workstream acceptance still needs a reachable external private image and two test credentials. The authenticated in-process registry and dashboard tests exercise the replacement and retry paths before this live walk.
- **For the live walk (from w27/m1136, 2026-12-23):** if the private images are on ECR or Google Artifact Registry, also walk a credential created without a host. Replace it with another one without a host, then pull images of two regions or locations with the replacement. No real ECR or Google image has been pulled with one yet.

## 复核结论（2026-12-28，`/unblock w7`）

- **来源：** 复核证据，不是用户决定。这一项不需要用户提供资源。
- **路径：** worker 在 `bex-canary` 把一个要求密码的临时镜像仓库部署成 Web 服务，用它的公网 HTTPS 地址当外部仓库，并在其中建两组只读账号。这条路没有试过；若 bex 拒绝这个地址，写明原文，换一个 worker 自己能建的外部仓库，仍不行再停放。
- **注意：** 密码随机生成，不写进仓库、board 或日志。只动自己新建的资源，走查后全部删除。
- **下一步：** 做 t007 的走查（替换、重新部署、删除旧凭据后重新拉取镜像），再由 t008 关闭。
