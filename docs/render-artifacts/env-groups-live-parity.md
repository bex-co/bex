# Environment Groups live parity — 2026-08-17

This note records the authenticated Render reference walk and the post-fix Bex acceptance for w2/m73. It intentionally contains no environment value, secret-file content, session cookie, token, kubeconfig, or reusable credential. Random values were compared only in memory and were discarded with the synthetic resources.

## Environments

- **Render reference:** authenticated `dashboard.render.com/env-groups` walk on 2026-08-17, earlier in the same implementation session. The populated list, create/edit/move/import/export/clone/search/delete surfaces supplied the product reference for this milestone.
- **Bex acceptance:** production dashboard build from base `dc30786fafce` plus the m73 working tree, exercised at 19:45 PDT against the local CAPD application cluster. The browser used a real Ory registration/session and the real bex-api, PostgreSQL control plane, Kubernetes projections, and an ephemeral OpenBao KV-v2 instance. Local authorization used the repository's explicit insecure-development checker, so authorization enforcement itself is covered by permanent Core/adapter tests rather than claimed as production evidence.
- **Transport note:** the production dashboard CSP correctly rejects cross-origin plain-HTTP services. The isolated Playwright context bypassed CSP only so the unchanged production bundle could reach localhost port forwards; application authentication and server-side secret custody were not bypassed.

## Behavior matrix

| workflow | Render reference | Bex post-fix result | non-secret request/evidence |
| --- | --- | --- | --- |
| Empty and populated list | Search plus Name, Environment, Env Vars, Secret Files, and Updated columns; distinct empty/no-match states | Pass. The table, scope labels, counts, timestamp, search/reset, and both empty states rendered correctly | `EnvGroups(ownerId)` plus one batched `EnvGroupScopeIndex(ownerId)` query; no per-project Environment reads |
| Create and dotenv import | Create accepts staged variables and `.env` import | Pass. Imported key and secret-file name appeared masked after create | `CreateEnvGroup`; the ordinary response was recursively checked to contain no `value` field |
| Generated value | Generate stores a non-empty masked value | Pass. Existing-group staged Generate saved, remained masked, and a fresh single-key reveal proved it was non-empty | `PatchEnvGroupEnvironment(generateValue: true)` followed by explicit `EnvGroupVarValue`; no ordinary response carried plaintext |
| Duplicate name | Exact workspace duplicate is rejected | Pass. The second create returned `ENV_GROUP_NAME_EXISTS`; no second row was created. Since [w3-routine/402](../../.pm/w3-routine/done/402.md) the Name field of a new, renamed or cloned group says so, in Render's words | Workspace/name CAS claim plus legacy metadata sweep; concurrent-winner coverage is permanent |
| Staged edit and Cancel | Several variable/file changes stay local until Save; Cancel discards them | Pass. Cancel caused no write. One later save atomically renamed a key and file and added a generated key | One revision-bearing `PatchEnvGroupEnvironment` mutation with `save_only`; stale/compensation paths are covered by Core repetition/race tests |
| Scope and Move | Group shows Environment scope and can move to a compatible target | Pass. Workspace → Environment A persisted; moving to Environment B while linked to an A service was refused atomically | `MoveEnvGroup`; unrelated Environment membership remained intact |
| Link candidates | Only services compatible with the group's Environment are offered | Pass. Environment B service was absent from the selector; the A service linked successfully. A direct incompatible move remained server-rejected | Dashboard uses the workspace scope index; Core revalidates service and group scope |
| Per-value and bulk export | A named value can be copied; all vars can be copied/downloaded | Pass. One fresh reveal populated the clipboard. Bulk copy/download contained every saved key in stable dotenv form | Fresh `EnvGroupVarValue` calls only; the fail-closed exporter emitted nothing unless every reveal succeeded |
| Clone | Variables/files copy to the chosen workspace/Environment; links do not | Pass. Server-side clone into Environment B had the same secret contents, zero service links, and no values in the response/client cache | `CloneEnvGroup`; equality was checked through explicit reveals after creation |
| Delete | Deleted row disappears immediately | Pass. Clone and source disappeared without reload; final server count and rendered row count were both zero, and the empty state replaced the list | `DeleteEnvGroup`, Apollo eviction, and collection navigation; intentional eviction no longer races the dead-id redirect |
| Bex extensions retained | Render does not expose group-side pre-linking/MCP management in the observed UI | Pass. Create-time service linking and detail-side link/unlink remained available | Bex REST/GraphQL/MCP extensions remain documented and secret-safe |

## Cross-surface contract

The browser uses GraphQL. REST and MCP are thin translations over the same Core verbs and are covered by adapter regressions for the changed shapes:

- literal-or-generated single and batch values reject both-set/neither-set input with the same coded error;
- REST `PATCH /v1/env-groups/{id}/contents`, GraphQL `patchEnvGroupEnvironment`, and MCP `patch_env_group_environment` accept the same sparse patch, opaque revision, and `save_only | deploy | rebuild` modes;
- REST `PATCH .../environment`, GraphQL `moveEnvGroup`, and MCP `move_env_group` share atomic scope validation;
- REST `POST .../clone`, GraphQL `cloneEnvGroup`, and MCP `clone_env_group` clone only on the server and return metadata/names, never values;
- `ENV_GROUP_NAME_EXISTS`, `ENV_GROUP_NAME_AMBIGUOUS`, `ENV_GROUP_METADATA_CONFLICT`, revision conflicts, restoration outcomes, and optional `availability` (`busy` / `repair_required`) map consistently across adapters.

Render has no official env-group MCP tools in the observed/documented surface. Bex's MCP tools are deliberate API extensions, not a claim about Render wire compatibility.

## Metadata concurrency repair (w4/m97, 2026-09-08)

Source review plus deterministic Core tests (not a fresh authenticated Render walk). Render's docs establish shared configuration, membership, scope, and rollout; they do not document multi-replica metadata CAS. Bex evidence:

| interleaving | expected | coverage |
| --- | --- | --- |
| Content save paused on revision read vs rename | Rename survives; content lands | `TestContentSavePreservesConcurrentRename` |
| Failing content save vs rename | Compensation restores env/files only; rename survives | `TestContentCompensationPreservesConcurrentRename` |
| Two concurrent links | Both service ids in meta; both Apps keep Secret refs | `TestConcurrentLinksPreserveBothMemberships` |
| Stale-link prune vs new link | Stale id removed; new link kept | `TestPruneStaleLinksPreservesConcurrentLink` |
| Delete then delayed meta writer | `ErrNotFound`; no resurrection | `TestDelayedMetaMutationDoesNotResurrectDeletedGroup` |
| Two concurrent renames | One committed name; losing name claim free | `TestConcurrentRenamesLeaveOneCommittedName` |

Dashboard surfaces unchanged (names-only reads, save modes). Live OpenBao/Kubernetes drill notes: [docs/drills/2026-09-08-env-group-metadata-cas.md](../drills/2026-09-08-env-group-metadata-cas.md).

## Interrupted-save recovery (w4/m98, 2026-09-09)

Source review plus deterministic Core tests (not a fresh authenticated Render walk). Render documents shared configuration and rollout; process-death recovery of an in-flight group save is a Bex reliability guarantee:

| interleaving | expected | coverage |
| --- | --- | --- |
| Patch admitted then lease expired | Prior maps restored; group idle | `TestRecoverExpiredPatchRestoresAdmittedOperation` |
| Patch files_written then lease expired | New maps finalized; group idle | `TestRecoverExpiredPatchFinalizesCommittedMaps` |
| Active lease | Recovery refused; concurrent writer conflicts | `TestActiveLeaseRejectsConcurrentWriter` |
| One busy peer in list | Healthy peers returned; busy peer carries `availability` | `TestListEnvGroupsSurfacesBusyWithoutFailingHealthyPeers` |
| Interrupted clone source lock | Source unlocked without content mutation | `TestRecoverExpiredCloneReleasesSourceLock` |

REST JSON and GraphQL `EnvGroup.availability` expose `busy` / `repair_required`. Dashboard list/detail query the field and show a status row when set. Live kill/restart drill notes: [docs/drills/2026-09-09-env-group-save-recovery.md](../drills/2026-09-09-env-group-save-recovery.md).

## Cleanup

The acceptance runner deleted each source/clone group, both synthetic services and their App projections, both Environments, the Project, Workspace, Ory identity, and generated tenant namespaces in a `finally` path. A post-run cluster check found no `tea-da1*` namespace. The test-only OpenBao Helm release and `secrets` namespace were removed, its short-lived JWT/config files were deleted, and `bex-controller-manager` was restored and verified at `1/1` Ready. No screenshots or browser profile were retained because the matrix and network assertions are sufficient and carry less secret-handling risk.

The CAPD recovery performed during the pass replaced unhealthy worker Machines; any local-path volumes formerly tied to those disposable workers are not production evidence and were not treated as durable state.

## Link, unlink and delete (read 2026-12-01, w4/m740)

Read from Render's public dashboard bundle on 2026-12-01 without signing in (`https://dashboard.render.com/assets/<chunk>`). Chunk hashes change with every Render deploy; the names before the hash do not.

| chunk | sha256 | what it holds |
| --- | --- | --- |
| `index-cUtRrPdm.js` | `ce0b1c4ed64b8bc9e67cdda36386bd3e19d792f088f15c68a782aa8ee0454259` | the Link control (`wpe`, `Epe`) and the Unlink dialog (`Ope`) |
| `VariablesActionButtons-YFeL-feZ.js` | `f26135460cf8388b46c1256684517d2f4628751be966486c893d80f8c4a81704` | the choice builder `xt`, its relabeling `At`/`jt`, the default `St`, the mode map `Dt`, the toast verb `bt`, the split button `Mt` |
| `envgroup-Cad5OroS.js` | `988d2a3c8945c12c4db7f27f4d9e4cee57eee7352ac123155c817fe89cd3769b` | the `addEnvGroupToServiceV2` and `removeEnvGroupFromServiceV2` mutations |
| `EditableEnvGroup-D6WQZnOj.js` | `5d8990d2f647c20c4b5cb0777bf07733a650f05246211ac8ff7d68cc479f658a` | the group delete dialog |
| `evcommon-BwBiWP9Y.js` | `b3e0bc24b370f174a31c03bd69068a29dd8316e0ff2c7a5c3ba692385f030047` | the kind noun the toasts use |
| `envs-BxsWq9h_.js` | `2bbca4b2299e51745232e0578b062b438dbfeff6c57400324daff96dbc5b6c98` | the static (`p`) and image (`v`) runtime tests `xt` reads |

### The choices (`xt`, relabeled by `At`)

`xt({service, allowDeployOnSave})` builds the save button's choices; the Link control calls `At({service, allowDeployOnSave, verb: "Link"})` and the Unlink dialog `At({…, verb: "Unlink"})`, which replace the leading `Save` of each label with the verb (`jt`). `allowDeployOnSave` is `!(state === "Suspended")` (`Ot`).

| kind | choices (id: label) |
| --- | --- |
| suspended service | none: one plain `Link` / `Unlink` button |
| build source (`ArtifactSource`) | `deploy`: Link and rebuild · `no-deploy`: Link only |
| static site (`env` static) | `deploy`: Link and deploy · `no-deploy`: Link only |
| cron job | `deploy`: Link, rebuild, and apply on next run (only when buildable) · `deploy-no-build`: Link and apply on next run · `no-deploy`: Link only |
| any other service | `deploy`: Link, rebuild, and deploy (only when buildable) · `deploy-no-build`: Link and deploy · `no-deploy`: Link only |

Buildable is not image-backed (`env` image) and no `artifactSourceID`. A workflow's "Link, rebuild, and register" is left out: `.pm/DO_NOT_DO.md` rules workflows out.

### The default and the mode

`St`: `autoDeploy ? choices[0].id : "no-deploy"`, with `autoDeploy: "autoDeploy" in service && service.autoDeploy === true`; a build source's fragment has no `autoDeploy`, so it starts on Link only, as a suspended service (no choices) does. `Dt` maps `deploy` → `BUILD_AND_DEPLOY`, `deploy-no-build` → `DEPLOY_ONLY`, `no-deploy` → `NO_DEPLOY`, sent as `deployMode` on `addEnvGroupToServiceV2` / `removeEnvGroupFromServiceV2` (and the `…ArtifactSourceV2` pair). The split button (`Mt`) runs the selected choice from its face and any other at once from its menu.

### The Unlink dialog and the toasts

Unlink is a `critical-ghost` button that opens a modal: title `Unlink Environment Group`, body `Are you sure you want to unlink <strong>name</strong>?`, footer `Cancel` and the critical split button. After a link: `Linked <name> to this <kind>.` then `Triggering a <deploy|build>.` when the chosen label says deploy or build (`bt`); after an unlink `Unlinked <name> from this <kind>.`. The kind is the service type lowercased (`web service`, `cron job`, …) or `build source`. A deploy the server refuses after the link: `We weren't able to trigger a <deploy|build>. <reason>`.

### Where the page lands (read 2026-12-02, w4/773)

The same `index-cUtRrPdm.js` (sha256 unchanged) and `urls-Lsir2KI9.js` (`95a45c09f41924a068ede935071d512f2b4938e5258a683fc5b3e98f46641316`). The link (`b` in `Epe`) and the unlink (`C` in `Ope`) call `captureStartPath()` before the mutation, toast, and then, only if `isSamePath()`, call `JO` with what the mutation answered (`addEnvGroupToServiceV2 { build deploy envGroup }`, `removeEnvGroupFromServiceV2 { build deploy removed }`):

| `__typename` | lands on |
| --- | --- |
| `Server` (web, private, worker, static) | `/<userFacingTypeSlug>/<id>/deploys/<deploy.id>` when a deploy came back |
| `CronJob` | `/cron/<id>/builds/<build.id>` only when the choice was `deploy` (the rebuild) and a build came back |
| `ArtifactSource` | `/build-sources/<id>/builds?build=<artifact.id>`, or `/build-sources/<id>` for a build with no artifact yet |

The kind noun (`j` in `evcommon-BwBiWP9Y.js`): the service type's display name lowercased, `service` for one it has no name for, `build source` for an `ArtifactSource`.

### When a link, an unlink or its deploy is refused (read 2026-12-02, w4/777)

The same `index-cUtRrPdm.js` and `VariablesActionButtons-YFeL-feZ.js` (both sha256 unchanged). In the link (`b` in `Epe`) and the unlink (`C` in `Ope`):

| what came back | the toast |
| --- | --- |
| an answer with `envGroup` (`removed` for an unlink) | the success toast above, then `JO` |
| an answer without it, or an error `qp` cannot read | warning, kept until dismissed: `We weren’t able to link <group> to <service name>. Refresh and try again?` (`unlink <group> from <service name>`), both names bold |
| an error `qp` reads | the control resets and the linked groups are read again; warning, kept until dismissed: `Linked <group> to this <kind>. We weren’t able to trigger a <deploy\|build>. <reason>` (`Unlinked <group> from this <kind>. …`); the noun is `bt`'s, `deploy` when the label names neither |

`qp` is `Et`, which reads only four GitHub refusals and gives Render's own reason for each: `not found: https://api.github.com/repositories/` → `Render can’t find the GitHub repository. It may have been deleted, or Render may have lost access to it.`; `git repository is empty` → `The Git repository is empty. Make a commit, then deploy.`; `failed to fetch commit or branch` → `Render can’t fetch the branch from GitHub. Check that it still exists.`; `access to the git repository was denied` → `Render can’t access the Git repository. Try disconnecting and reconnecting your GitHub account.`. The Unlink dialog closes whatever the outcome (`o(!1)` after the `try`). The group page's Linked Services list (`EditableEnvGroup-D6WQZnOj.js`) only lists services and links none.

bex: GraphQL's link and unlink answer a rebuild refused after the change stood as `rolloutError` beside it, and the dashboard shows the second warning with that refusal as the reason. bex-api names its own refusals (billing, a deploy in flight, a missing build), so every refusal with a public message is read, not only the four. A refusal with no public message stays the call's error and reads as the first warning, as `qp`'s miss does. The first warning carries bex-api's reason beneath it when there is one. REST and MCP answer the refusal as the call's error.

### The delete dialog

`This action cannot be undone.` then, only when the group has linked services, `Deleting this group will result in all linked services losing access to this group. This will also trigger a deploy for linked services, if auto-deploy is enabled for those services.`, then `Are you sure you want to delete this environment group?`. Render's docs say the same ("Render kicks off a new deploy for every linked service that has autodeploys enabled", render.com/docs/configure-environment-variables, read 2026-12-01).

### Unverified

- What Render's REST link and unlink deploy: `POST`/`DELETE /env-groups/{envGroupId}/services/{serviceId}` take no body and no mode in the public OpenAPI (`render-public-api-1.json`, fetched 2026-12-01), and the docs say nothing. bex applies the dashboard's default there.
- What `autoDeploy` Render stores for an image-backed service, which decides its dashboard default. bex treats an image-backed service as Auto-Deploy on (its `false` is a default for want of a branch), so it starts on `Link and deploy`. A service built from a build source is not treated so: it has no repository either, but its Auto-Deploy is its owner's choice, which its build source's builds honor (ADR097), so with it off the Link control starts on `Link only` (fixed after w1/m700's production walk).
- A group's "Save, rebuild, and deploy" on an Auto-Deploy-off service rests on the docs' sentence above, not on an observed Render save.

### What bex does (w4/m740)

- REST, GraphQL `linkEnvGroup`/`unlinkEnvGroup(deployMode: DeployMode)` and MCP `link_env_group`/`unlink_env_group` (`deployMode`) apply the mode; REST and an omitted mode take the dashboard's default for the service. `NO_DEPLOY` stages the change for the next deploy, `DEPLOY_ONLY` rolls the served build, `BUILD_AND_DEPLOY` stages it and starts a rebuild (a build of a build source) whose release carries it. A create with `serviceIds` links each service in its default mode.
- The service Environment page and the build source's Environment tab show the split button with Render's choices and default, and Unlink asks first with the same choices. The toasts name the kind of service as Render's do (w4/773).
- GraphQL `linkEnvGroup`/`unlinkEnvGroup` answer `{deployId, buildId}`: the deploy a `DEPLOY_ONLY` roll or a rebuild opened, or a build source's build. The page opens it as `JO` does, while the owner is still on it: `/services/<id>/deploys/<dep>` (a static site's under `/static`), a cron job's only for its rebuild, `/build-sources/<id>/builds/<bld>` for a build source (bex's page for Render's `?build=`). A cron job's build is its deploy row, as w3-routine/m554 maps `/cron/<id>/builds/<dep>`. REST and MCP answer as before.
- A group's "Save, rebuild, and deploy" no longer rebuilds an Auto-Deploy-off service; it is listed in `pendingServiceIds`.
- The delete dialog carries Render's text, the linked-services sentence only when the group has links.

## Environment group pages parity (read 2026-12-14, w35/m1086)

Read from Render's public dashboard bundle on 2026-12-14 without signing in (`https://dashboard.render.com/assets/<chunk>`), plus `render.com/docs/configure-environment-variables`:

| chunk | sha256 | what it holds |
| --- | --- | --- |
| `EditableEnvGroup-C-LM2y10.js` | `649be8b35b129ace21cc9c3feb348ff7c9246d9e1dbdea91606d6c90f96a85e4` | delete modal (`Xe`), move/clone modal and destination toast (`qe`, `Ie`), Linked Services rows (`Qe`), Manage menu gating (`nt`, `projects.length > 0`) |
| `EnvGroupsForUser-CW1xYACF.js` | `85ec41ac6a37a4c8d1ccd1c66f2615881744dfd619eb6e0f0ea0cbbf6fc78973` | list search keys (`["name", isId ? "id" : null]`), `keyboardNavigation: true`, empty state `"You have no environment groups."` |
| `datatableFilter-CQb3DLL6.js` | — | `ArrowDown`/`ArrowUp` wrapping selection, `Enter` (and `Cmd`/`Ctrl+Enter`) link activation, blur/focus restoration |
| `ConfirmDeleteModal-DyA-o-sg.js` | — | whitespace-normalized sudo command check (`trim().replace(/\s+/g, " ")`) |
| `strings-Bzt0w2ym.js` | — | resource ID prefix list (`evg-`, …) |
| `urls-DQzPu9ya.js` | — | `/project/<projectId>/environment/<environmentId>/settings` (`vn`) and `/env-groups` (`tt`) |

### What bex does (w35/m1086)

- **Delete dialog and landing:** requires `sudo delete <name>` (checked with shared `sudoCommandMatches`), titled `Delete Environment Group`, confirm button `Delete Env Group`, and toasts `Deleted <name>.`. Deleting an environment-scoped group evicts cached `environments` and navigates to `/project/<projectId>/environment/<environmentId>/settings` (shipped by `w1/m683`); a workspace-level group (or one whose project is not resolved) navigates to `/env-groups`.
- **Move and clone toasts:** `Moved <name> into the <environment> environment of <project>.` / `Moved <name> to <workspace>.`, and `Cloned <name> into the <environment> environment of <project> as <cloneName>.` / `Cloned <name> to <workspace> as <cloneName>.`.
- **Linked Services rows:** each linked service row displays its type icon (`ResourceTypeIcon`), name link (canonical `/static/$serviceId` for static sites), runtime badge, and repository link + branch (or configured `imagePath` for image-backed services, added to the dashboard's `Services` query; REST, GraphQL schema, and MCP are unchanged).
- **Environment Groups list:** search matches group name always and matches group ID when the query starts with `evg-` (case-insensitive); `ArrowDown`/`ArrowUp` wrap through the sorted rendered rows with `Enter` opening the highlighted link (`Cmd`/`Ctrl+Enter` in a new tab); an empty workspace reads `You have no environment groups.`.
- **Manage → Move group:** hidden for a workspace-level group when the workspace has no projects (`render.com/docs/configure-environment-variables`).
- **Detail actions parity ([w35/007](../../.pm/w35/done/007.md), 2026-12-14):** `Manage` labels its destructive item `Delete group` across all 8 locales; below `Linked Services`, the group detail page renders bottom-of-page `Delete Env Group` (destructive) and `Clone Env Group` (outline) buttons gated by the same `envGroupActions` permissions (`delete` and `view_env_vars`) and reserved in `EnvGroupDetailContentSkeleton`; moving or cloning into a project environment navigates to `/project/<projectId>/environment/<environmentId>/settings` (evicting cached `environments` on clone as well as move), while moving to workspace scope stays on `/env-groups/<id>` and cloning to workspace scope navigates to `/env-groups/<cloneId>`; and when a workspace has no projects (`projects.length === 0` for a workspace-level group, once scope has loaded cleanly), clicking `Manage → Clone group` or `Clone Env Group` reveals the group's variables and secret files fail-closed (`fetchPolicy: "no-cache"`) and navigates to `/new/env-group` with them in navigation state (`newEnvGroupWith`), matching Render's `E` in `nt` (`EditableEnvGroup-C-LM2y10.js` sha256 `649be8b35b129ace…`, `NewEnvGroup-B4-1_ogl.js` sha256 `57c9478e3690e354…`, `urls-DQzPu9ya.js` sha256 `8725a792d65f00aa…`). Cross-workspace cloning remains available in the Clone dialog whenever the workspace has projects, and across REST, GraphQL, and MCP.
