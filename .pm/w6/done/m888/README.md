# w6 · m888 — Every workspace creates, lists and mounts shared filesystems in its sandboxes, as on Render's public alpha

**Worker:** worker6 **Goal:** bex serves Render's shared-filesystem contract in every workspace: `GET`/`POST /v1/shared-filesystems`, `sharedFilesystems` on a sandbox create, and the Shared filesystems API-key area. A read-write-many store under the sandbox pool's gVisor backs it, so the pinned Render CLI and SDK v1.13.0 work unmodified, as they do against Render. **Status:** done (2026-12-26: t008's second production walk passed the cross-sandbox `flock` line on gVisor `release-20261102.0-bex.1` and several mounts; t009–t013 done)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Pick the read-write-many backend and prove it under the sandbox pool's gVisor, file locks included](done/t001.md) — **DONE** | 2h | — |
| t002 | [Run the backend on the sandbox pool, one store per workspace, reachable only from that workspace's sandboxes](done/t002.md) — **DONE** | 2h | t001 |
| t003 | [`GET`/`POST /v1/shared-filesystems` and the Shared filesystems key area](done/t003.md) — **DONE** | 1h30m | t001 |
| t004 | [`sharedFilesystems` on a sandbox create mounts it, creates an unknown name, allows one, and authorizes first](done/t004.md) — **DONE** | 2h | t002, t003 |
| t005 | [The mount survives suspend and resume, outlives every sandbox, and no snapshot captures or reverts it](done/t005.md) — **DONE** | 1h30m | t004 |
| t006 | [100 GB per filesystem and 200 GB per workspace, no usage line, a gauge, and the workspace purge deletes the data](done/t006.md) — **DONE** | 1h15m | t004 |
| t007 | [The pinned CLI v2.41.1 and SDK v1.13.0 contracts serve shared filesystems instead of refusing them](done/t007.md) — **DONE** | 1h | t003, t004 |
| t008 | [Production walk with the unmodified Render CLI and SDK](done/t008.md) — **DONE** | 1h30m | t005, t006, t007 |
| t009 | [ADR104, the ADR018 rows, the CLI checklist and the docs-pages rows say what shipped](done/t009.md) — **DONE** | 45m | t008 |
| t010 | [Render parity](done/t010.md) — **DONE** | 45m | t009 |
| t011 | [Simplify](done/t011.md) — **DONE** | 20m | t010 |
| t012 | [Test coverage](done/t012.md) — **DONE** | 45m | t010 |
| t013 | [Closeout](done/t013.md) — **DONE** | 10m | t011, t012 |

## Definition of done

- With the pinned Render CLI (v2.41.1) and SDK v1.13.0, both unmodified, against production: `shared-filesystems create --name agent-data` answers 201, then 200 with the same `sfs-` id, and `shared-filesystems list` returns it.
- Two sandboxes in different groups created with `--shared-filesystem agent-data:/data` see each other's files. An unknown name is created on mount. Up to four mounts on one sandbox are accepted, as Render's create-sandbox now allows (w2/m1160, 2026-12-15); a fifth, a repeated filesystem and a mount path equal to or inside another are refused. The data outlives every sandbox. A filesystem snapshot excludes the mount, and a restore does not revert it. An exclusive `flock` held in one sandbox blocks the other.
- A Read key lists but cannot create (403). The 100 GB per-filesystem and 200 GB per-workspace caps are enforced. No usage line is billed. A workspace purge deletes the data.
- ADR104 § Out of scope, the ADR018 rows (`render-operation-omissions.md`, `identity-workspaces-account.md`), `docs/cli-compatibility-checklist.md`, and the `shared-filesystems`, `sandboxes-files`, `sandboxes-snapshots`, `api-keys`, `cli-reference` and both SDK rows of `docs/render-artifacts/docs-pages.md` say what shipped.

## Source + Goal linkage

- **Source:** Promoted from [w6/245](../245.md) on 2026-12-09 at `dde563d7a6` by `/loopx w6`. The note was found by [w6/m864](../m864/README.md) t003 that day.
  - **Render:** `render.com/docs/shared-filesystems` (hash `acd5fce2f552`), `sandboxes-files` (`ddb958d477fe`) and both sandbox SDK reference pages (`f06201832142`, `9a5bc14677cf`) now say "public alpha" with no step that admits a workspace first. Every Render workspace can use shared filesystems, and "Render does not bill for shared filesystems at this time".
  - **bex at `dde563d7a6`:** `lego/backend/internal/sandbox/notoffered.go:55-56` mounts both routes as `404 SHARED_FILESYSTEMS_UNSUPPORTED`, and `rest.go:79` refuses `sharedFilesystems` with a 400 before authorization (the `w34-routine/431` defect). `core/keygrant.go`'s `KeyPermissionCatalog` has no Shared filesystems area. Production has no read-write-many storage: Hetzner CSI is ReadWriteOnce only ([ADR082](../../../../docs/ADR082-persistent-disks.md)).
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first). [ADR104 § Out of scope](../../../../docs/ADR104-sandbox-render-parity.md#out-of-scope) kept shared filesystems outside the parity bar only while Render gated them by workspace. That was the proposal's recommendation, never a user sign-off, and its basis is gone.
- **Expected outcome:** an agent workflow that runs on Render's sandboxes with a shared filesystem runs on bex with only the endpoint changed. Several sandboxes share one workspace-scoped directory that outlives them and coordinate through file locks.
- **Why now:** Render opened the feature to every workspace on 2026-12-09. bex refuses it by name, so every pinned CLI and SDK call fails, and the API-key form lacks an area Render's has. The storage backend gates everything else, which is why it comes first (t001).
- **Folds in:** `w34-routine/431` (authorization runs after the create-field refusal). t004 moves both create-field checks after `s.Authorize`. Its worker names that commit in `notes`, so 431's own queue closes it as already fixed.
- **Render parity task included:** the milestone adds REST routes, a create field, a sandbox response field and an API-key area (the dashboard key form shows it). t010 also decides GraphQL, MCP and dashboard against what Render offers.
- **Alternative, not taken:** keep the refusal while Render calls the feature alpha. That needs the user's signed-off divergence in the ADR018 row (`docs/ADR018/render-operation-omissions.md`). Nobody has given one, so under ADR008 the work proceeds.

## Unblock record (2026-12-09)

- **Affected:** t002, t004 and every task after them.
- **Source:** verified finding. The parked gate was not external: the previous worker ran out of room after t001, t003 and part of t002/t004, and its handoff (t002's and t004's `## Progress`) names what is left. Nothing outside this repository gates the rest.
- **Decision:** resume with a fresh `/loopx w6` worker on the design already decided in [ADR104 § Shared filesystems](../../../../docs/ADR104-sandbox-render-parity.md#shared-filesystems-w6m888). No scope change.
- **Next:** t002's NFS store (the `sfs-store` image with the kernel's NFS server and the quota agent, its build workflow and pin, the StatefulSet, `csi-driver-nfs` and the `bex-sfs` StorageClass, the Cilium policy, the OpenSandbox server's right to create the claim, and the local proof), then t004 steps 2–5, t005–t007 and t008's production walk. Acceptance stays as each task states it.

## Park record (2026-12-10)

- **Shipped:** `53537dadfb` (t002's store: the agent, the NFS image and its workflow, `csi-driver-nfs` and `bex-sfs`, the claim admission, policies, alerts and the LUKS key script) and `fca62ef85a` (t004–t007: the mount, purge and sweep, and the contracts). The commit that parks this pins the NFS image `ghcr.io/bex-co/bex-sfs-store@sha256:2eb80ca7…` (`sfs-store-image.yml` run 48603621494). `sfs-agent-xfs.yml` run 48603621230 passed the quota syscalls on a real XFS.
- **Gate:** production's pin must carry `fca62ef85a`. Until then the operator image has no `/sfs-agent`, and adding the store to `config/prod` would crash-loop it for the hours until the next deploy. The same deploy mints `bex-sfs/data-sfs-store-0-luks` (`scripts/ops/sfs-store-secret.sh`).
- **Next, once the pin carries it:**
  1. Add `- ../sfs-store` to `lego/operator/config/prod/kustomization.yaml`, and set `BEX_SFS_AGENT_URL=http://sfs-store.bex-sfs.svc:8080` on bex-api in the same overlay. Ship both. Argo applies manifests from `main` within minutes, so no further pin is needed. Before then the purge and the sweep skip the store, and a mount answers 503.
  2. On production (`bash scripts/ops/fetch-app-kubeconfig.sh <path outside the repo>`), check:
     - the Secret exists;
     - `sfs-store-0` is Ready (the `nfsd` module loads, and XFS with `prjquota` mounts on the LUKS volume; the agent exits on a root without enforced project quotas);
     - the `csi-nfs-node` pods run on the sandbox pool;
     - a claim on `bex-sfs` binds.
  3. Walk t008. That walk includes t002's network check (a sandbox cannot reach `sfs-store:2049`) and t004's and t005's live acceptance lines. Then do t009–t013. t009 also covers the skill text `44bb6e4f0c` wrote ("say what bex refuses in its sandbox ports and mounts"), and t010 covers Render's new `snapshot_mount_mismatch` error code ([ADR018 § surface pins](../../../../docs/ADR018/surface-pins-and-corrections.md)).

## Unblock record (2026-12-10)

- **Affected:** t002, t004, t005 and every task after them.
- **Source:** verified finding. The newest `chore(deploy): pin platform images to f1bb378f3af3` (`452a68bef8`) carries `fca62ef85a` (`git merge-base --is-ancestor fca62ef85a f1bb378f3af3` holds). On production, `bex-operator`'s `controller` image is that pin's digest (`sha256:180d176f…`), the Secret `bex-sfs/data-sfs-store-0-luks` exists, and the `bex-sfs` and `bex-sfs-store` classes and the CSI controller and node pods run.
- **Decision:** none needed; the gate cleared by itself. No scope change.
- **Next:** the Park record's step 1 in two ships, the store first (`- ../sfs-store` in `lego/operator/config/prod`), then `BEX_SFS_AGENT_URL` on bex-api only once `sfs-store-0` is Ready on production. Then its step 2's checks and step 3's walk.

## Park record (2026-12-10, second)

- **Shipped:** `8badb7d7ca` (the store in `config/prod`, and this unblock), `2b346fc3ce` (the store's init container raises the platform node's inotify instances to 8192; at the default 128 its NFS daemons crash-looped), `ca092bef97` (the claim template's `apiVersion` and `kind`, so Argo CD sees the StatefulSet in sync) and `fdde25a38f` (`BEX_SFS_AGENT_URL` on bex-api, set once `sfs-store-0` was Ready).
- **Walked on production** ([t008](done/t008.md#production-walk-2026-12-10)), in a disposable workspace, with the unmodified CLI v2.43.0 and SDKs 1.14.0/1.15.0: every line of the definition of done passed but one. Create is idempotent and listed. Two sandboxes in different groups share files. An unknown name is created on mount. Two entries and system paths give 400. The data outlives every sandbox and survives suspend and resume. A snapshot neither captures nor reverts the mount. A Read key lists and gets 403 on create. Each SFS has a 100 GiB XFS limit, no usage line is billed, and the workspace purge deleted the data and the keys. t002, t004 and t005 are done.
- **Failed:** an exclusive `flock` in one sandbox did not block the other. The sandbox node runs gVisor `release-20260622.0-bex.3`, which keeps locks inside one sandbox; `-bex.4` (pinned in `sandbox-pool.yaml` by t002, live in `KubeadmConfigTemplate/bex-sandbox` since this run) mirrors them onto the host file.
- **Gate (needs the user):** the surge-first roll of the one sandbox node failed. The surge machine was refused with Hetzner's `shared core limit exceeded (resource_limit_exceeded)` for a cpx42 in fsn1, so it was withdrawn. The runbook (`infra/clusterapi/overlays/hetzner-caph/README.md`) forbids deleting the old machine first, and the node runs other workspaces' sandboxes. Either raise the Hetzner project's shared vCPU limit, or approve replacing `bex-sandbox-mzp4j-7mcj4` in place, which ends the sandboxes running on it.
- **Next, once a node can be added:** scale `MachineDeployment/bex-sandbox` to 2, check that the new node's sandboxes run `-bex.4`, cordon the old node, annotate its Machine `cluster.x-k8s.io/delete-machine=yes`, and scale back to 1. Then rerun t008 step 2's lock line in a disposable workspace (hold `flock -x` in one sandbox; `flock -n` must fail in the other), and do t009–t013.

## Unblock record (2026-12-26)

- **Affected:** t008 (its cross-sandbox `flock` line) and t009–t013.
- **Source:** verified finding, not a user decision. The gate asked for a sandbox pool on a gVisor build that mirrors file locks onto the host file, after Hetzner refused the surge roll to `-bex.4` on 2026-12-10. It cleared by another route: w9-routine/m1116/t003 rolled the sandbox pool on 2026-12-25, 02:08 to 02:44 UTC, onto `release-20261102.0-bex.1` (branch `bex/release-20261102.0` of `bex-co/gvisor`), which carries bex's shared-filesystem lock patch beside the terminal patches, with 0 sandboxes ended. `infra/clusterapi/overlays/hetzner-caph/sandbox-pool.yaml` says so in its gVisor comment ("w6/m888: and file locks on a shared mount reach the host file") and pins that archive on its `GVURL` line. Production read on 2026-12-26: the only sandbox node is `bex-sandbox-2rntg-6hhdw`, created 2026-12-25T02:09:04Z, the node that roll brought up.
- **Decision:** none needed, and no scope change. The Hetzner limit and the in-place replacement are no longer asked of the user.
- **Next:** rerun t008 step 2's lock line in a disposable workspace (hold `flock -x` in one sandbox; `flock -n` on the same file must fail in a sandbox of another group), then finish t008 and do t009–t013. If the lock line still fails on `-bex.1`, park again with the `runsc --version` the node reports and the probe's output.
- **Found by:** `/recap-fix-by-the-way` on 2026-12-26, from the w2/m322 watch check.

## Closeout (2026-12-26)

- **Walked:** t008's second production walk, in a disposable workspace at pin `774949a27ce0` with the unmodified Render CLI v2.46.1 and SDKs 1.17.0/1.18.0, passed the cross-sandbox `flock` line (and a POSIX `fcntl` lock) on gVisor `release-20261102.0-bex.1`, and w2/m1160's several mounts: four flags, two REST entries, a resume of both, a snapshot holding none, and the three refusals. Every line of the definition of done has passed on production.
- **Docs and pack:** t009 rewrote every record that said bex refuses shared filesystems, and the skills pack now teaches lock coordination as Render's does.
- **Parity:** t010 matched GraphQL, MCP and the dashboard to Render's (no mount on any of them) and filed [w6/444](../../blocked/444.md) for the runtime-snapshot restore rule, parked behind w2/m322.
- **Simplify and tests:** t011 applied eight cleanups; t012 added `TestASandboxFromASnapshotMountsOnlyWhatItsCreateNames` and recorded four spot-checks.
