# w7 · m873 — Replace in-use registry credentials from Workspace Settings

**Worker:** worker7 **Goal:** A workspace admin can replace a private registry credential across all services that use it and remove the old credential in one flow. **Status:** done (2026-12-29)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | List affected services and validate the replacement — **DONE** | 45m | — |
| [t002](done/t002.md) | Rebind services safely and make retries resume — **DONE** | 75m | t001 |
| [t003](done/t003.md) | Preserve private image pulls when retiring the old credential — **DONE** | 60m | t002 |
| [t004](done/t004.md) | Add replacement to the Workspace Settings Remove flow — **DONE** | 90m | t002, t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 30m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 45m | t005, t006 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t007 |

## Definition of done

- In a disposable workspace, an admin uses Workspace Settings to replace a shared registry credential on two services and remove the old one. Exercise both an existing compatible credential and a new one. The dashboard reports how many services moved, both services can deploy, and a fresh pull of a serving private image still succeeds after removal.
- An invalid replacement leaves the original bindings in place. A failed or interrupted rebind keeps the old credential available, and a retry finishes the move without duplicating credentials or overwriting a newer binding. Access checks deny cross-workspace use.
- The three GraphQL operations and the dashboard sequence match the captured Render flow. ADR018's registry-credentials row drops difference 7 and the three dashboard operation rows move from `gap` to `matched` after verification.

## Source + Goal linkage

- **Source:** Promoted [w1/264](../../../w1/done/264.md) into w7 on 2026-12-09. Render's current [Workspace Settings bundle](https://dashboard.render.com/assets/WorkspaceSettings-CAJN3IXD.js), read as text, lists services, validates the selected or new replacement, and calls `updateRegistryCredentialOnServices` before `deleteRegistryCredential`. The [Render docs](https://render.com/docs/deploying-an-image#managing-credentials) confirm the reassignment prerequisite. At `origin/main` `da581cc735`, bex's `registrycreds.Service.Delete` still returns `REGISTRY_CREDENTIAL_IN_USE` for a bound credential, and the focused deletion test passes. The three replacement operations are absent from bex's GraphQL code.
- **Goal linkage:** [ADR008 Render parity first](../../../../docs/ADR008-vision.md#render-parity-first) and [ADR018 Registry credentials (private images), difference 7](../../../../docs/ADR018/deployment-sources-iac.md). Render parity applies because the feature changes what workspace admins can do in the dashboard and through its GraphQL operations.
- **Expected outcome:** A workspace admin can replace a shared registry credential and retire the original from one dialog. Running services retain access to the images they already serve, and subsequent deploys use the replacement.
- **Why now:** The credential table and its Remove dialog shipped in [w1/222](../../../w1/done/222.md). Closing the remaining flow prevents a service from being missed when a shared token expires or is revoked.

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

## Live walk (2026-12-29)

**Where:** dev-7, so that the dev nodes' image caches could be emptied, against a registry on the public internet. dev-7 ran its own OpenFGA and OpenBao, which the base stack leaves out and a registry credential needs. The registry was zot, run as a Free web service in `bex-canary` (`srv-dcpn3qjl746c738q48pg`, disposable, about 18 minutes, $0; an earlier one with a wrong config, `srv-dcpn2tki8drs73an9ag0`, disposable, lived about 2). It held two private images, and two accounts could read them but not push (`403`). An anonymous read got `401`. bex accepted its `onbex.co` address as an external registry.

**The walk found a bug, fixed with this closeout.** Replace and remove failed every time for an image service, with "The service's registry credential changed during replacement". The rebind compares the saved source with the App's. The App's branch defaults to `main` in its CRD, but the row of an image service holds a blank, so the two never matched. The store test passed the row's own branch and the service test replaced the rebind with a stub, so neither saw it. `ReplaceAppRegistryCredential` now reads a blank as `main`, and `TestPGAppRowSettersReportWhetherTheyChanged` covers it (it fails without the fix).

**What was seen** in a disposable workspace, with two services sharing one credential:

- **Invalid replacement:** a new credential with a wrong token was refused in the dialog ("The replacement cannot pull images for", then both names). No credential was created and both bindings stayed.
- **Interrupted and retried:** the bug above stopped the move after the first service's new pull Secret was written. The old credential stayed and both services kept it. After the fix, the same dialog's button finished the move: "Removed _name_ and updated 2 services.", with no duplicate credential.
- **Existing credential:** after the removal the image was deleted from the nodes and each service's pod replaced. Both pulled it again, and the registry's log shows the replacement's account doing it. Then a manual deploy of each went live.
- **New credential:** the dialog sent list, validate, create, move, delete, in that order, and reported 2 services. The same cold pull worked with the new account, and a deploy of an image that no node had pulled before went live on both services.
- **Cross-workspace:** validating or moving to another workspace's credential answered `registry credential not found`. Deleting the credential while in use answered `REGISTRY_CREDENTIAL_IN_USE`.

**Not walked:** a real ECR or Google Artifact image, with or without a host. That was asked for only if the private images were there; it needs a cloud account.

Every service, credential, workspace and account made for the walk is deleted. Passwords were random and were never written to the repository or found in dev-7's logs.
