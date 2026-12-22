# w9-routine · m1170 — The registry holds no sandbox image whose sandbox is gone, and the Zot volume has headroom again

**Worker:** worker9 **Goal:** every repository under the sandbox registry prefix `snapshots/` belongs to something that still exists. The path that left 33 rootfs images with no owner is closed where it starts. The sweep that already deletes a deleted workspace's images also finds the images of gone sandboxes, in report mode first. A new ADR says who owns and who deletes each kind of registry content. Zot's volume is back under its 60–65% operating target, so build and deploy pushes do not start failing with 500. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Delete the rootfs images whose sandbox is gone, and confirm GC gives the space back](done/t001.md) — **DONE** | 45m | — |
| t002 | [Grow Zot's volume to 200Gi online and record the size in `zot.yaml`](done/t002.md) — **DONE** | 30m | — |
| t003 | [Find the path that leaves a sandbox's rootfs image with no owner](done/t003.md) — **DONE** | 1h | — |
| t004 | [Close that path: a sandbox that ends along it leaves no image](done/t004.md) — **DONE** | 2h | t003 |
| t005 | [ADR130: every registry repository has an owner, and the registry's size is forecast](done/t005.md) — **DONE** | 1h30m | t003 |
| t006 | [`OrphanSweeper` also finds the images of gone sandboxes in existing workspaces, in report mode](done/t006.md) — **DONE** | 3h | t005 |
| t007 | [Every byte under `snapshots/` is attributed, and unowned bytes alert](done/t007.md) — **DONE** | 1h30m | t006 |
| t008 | [Production: the space is back, the closed path leaves nothing, and the sweep's report reads clean](done/t008.md) — **DONE** | 45m | t001, t002, t004, t007 |
| t009 | [Simplify](done/t009.md) — **DONE** | 15m | t008 |
| t010 | [Test coverage](done/t010.md) — **DONE** | 45m | t008 |
| t011 | [Closeout](done/t011.md) — **DONE** | 10m | t010 |

## Definition of done

- On production, `zot-pvc-zot-0` is 200Gi and under 50% used (kubelet stats summary), and none of the rootfs repositories t001 listed are in Zot's catalog.
- The path t003 names no longer leaves an image. On production, a disposable sandbox ended along that path has no `snapshots/<ws>-sandbox/<id>-sandbox` repository once the grace has passed.
- The sweep runs in report mode on production. `bex_sandbox_registry_bytes{owner_state="unowned"}` reads under 1 GiB, and the sweep names no repository that has an owner.
- ADR130 (registry storage ownership and capacity, written by t005) is accepted. [ADR060](../../../../docs/ADR060-build-worker-reliability-and-performance.md) D4, [ADR104](../../../../docs/ADR104-sandbox-render-parity.md) D11 and [ADR023](../../../../docs/ADR023-usage-metering.md) § Sandbox snapshot storage each point at it.

## Source + Goal linkage

- **Source:** item 1 of this session's `/recap-fix-by-the-way` (2026-12-14), the read-only investigation that followed, and the user's `/pm them to w9-routine, including writing ADR`, which filed the plan from that investigation. [m1171](../../blocked/m1171/README.md) holds the rest of the plan.
- **Measured on production 2026-12-14.** All reads were read-only: the kubelet stats summary, Zot's catalog and manifests through a loopback port-forward (the build-plane push credential was held in memory only), and `SELECT`s on the bex database. No repository, sandbox or workspace name is recorded here.
  - **Volume:** 72.7 of 98.3 GiB used (73.9%). It was 41.2 GiB on 2026-11-18. Reachable content, deduplicated, is 69.8 GiB, so GC is reclaiming what is unreferenced: the space is held by content that something still references.
  - **By kind** (each blob shared across repositories is split between them):
    - app builds kept 30 (Scale and Enterprise): 32.0 GiB in 13 repositories
    - `snapshots/`: 22.6 GiB in 48 repositories
    - app builds kept 5: 5.6 GiB
    - build cache: 4.5 GiB
    - other (builder, Build Source, unlabeled): 3.5 GiB
    - app builds kept 15: 1.7 GiB
    - In total, 63.5 GiB belongs to bex's own workspaces.
  - **The leak:** 33 of the 36 `snapshots/<ws>-sandbox/<id>-sandbox` repositories (suspended sandboxes' rootfs images) hold 27.0 GiB of layers, about 21 GiB deduplicated. None has an owner:
    - no `BatchSandbox` or `SandboxSnapshot` names the id;
    - no row in `sandbox_records`, `agent_sessions`, `agent_session_sandboxes` or `sandbox_storage_objects` names it.
    - Their images were created between 2026-11-10 and 2026-12-14. 13 of them, 25 GiB, are from 2026-12-06 and 2026-12-07, and 4 more appeared on 2026-12-14, so the leak is still open.
    - The four largest are under bex's own workspaces.
    - No row means nothing deletes them. The storage meter's reaper (`Meter.reapImages`, `lego/backend/internal/sandbox/meter.go:445`) works from rows. `OrphanSweeper` (`orphan_sweep.go`, w22/017) reads the catalog but deletes only under workspaces that no longer exist. Zot's retention keeps a repository's newest tags, and each of these repositories holds one.
  - **Alerts:** `ZotRegistryFillingUp` (over 70%, `deploy/gitops/base/rules/alerting_rules.yml:486`) should have been firing since about 2026-12-07, and no board item owned it. This is unverified: the Alertmanager read through the API-server proxy timed out.
- **The same class of fault, fixed one path at a time:**
  - a runaway rebuild loop filled the 10 GiB volume (2026-07-12, `alerting_rules.yml:482`);
  - large builds filled the 40 GiB volume (`deploy/gitops/base/zot.yaml:46`);
  - GC leaked blobs over missing repository metadata (w7/m158);
  - the `live-` retention rule could never match (w8-routine/m156);
  - deleted workspaces left their images behind (w22/017).
  - t005's ADR states the rule all of these break: every repository has an owner that deletes it, and the registry's size is forecast instead of grown when an alert fires.
- **Goal linkage:** a full registry fails every build and deploy push with 500 in every workspace ([ADR060](../../../../docs/ADR060-build-worker-reliability-and-performance.md) D4). Retention is not the lever: Render keeps 5, 15 or 30 builds by plan for rollbacks (render.com/docs/rollbacks, ADR060 D4). This milestone frees space by deleting what nobody owns, and adds the capacity the kept builds need.
- **Expected outcome:** after t001 and t002 the volume is at roughly (72.7 − 21) / 200 ≈ 26%. Any later leak is named by the sweep within one round, and alerts while it holds over 1 GiB.
- **Why now:** at about 1.2 GiB a day, the volume reaches `ZotRegistryAlmostFull` (85%, critical) around 2026-12-23. Even without the leak, 100 GiB is too small: projected forward, the app repositories that have not yet reached their plan's count reach about 150 GiB (an upper bound, since later builds share base layers). That is why t002 grows the volume.
- **Render parity is omitted:** nothing changes on REST, GraphQL, MCP or the dashboard. The builds each plan keeps stay as Render's.
- **Decision state:**
  - t001 and t002 are production writes. They were scheduled by the user's `/pm them to w9-routine` (2026-12-14), which filed them together with the rest of the plan.
  - Whether an agent session's retained image is billed stays as [w22/005](../../../w22/done/005.md) decided (absorbed). t004 and t006 change only whether it is deleted.

## Unblock record and parked again (2026-12-20)

- **Affected:** w9-routine/m1170 t008, then t011.
- **Source:** verified evidence, `/loopx w9-routine` dispatch. The parked gate cleared: `git merge-base --is-ancestor a3c9a90efe b30b6c89aab8` holds, and `b30b6c89aab8` is production's newest pin (`9d6e17e042`, 2026-12-21T00:03Z).
- **New gate: no production read from this checkout.** At 2026-12-20T22:32Z (14:32 Pacific), `bash scripts/ops/fetch-app-kubeconfig.sh <path outside the repo>` exited 56. The Hetzner API answers `.env`'s `HCLOUD_TOKEN` with HTTP 401 (checked with the token on curl's stdin, not on a command line). The 2026-12-18 incident rebuild (`24bac13c94`) rotated credentials out of band. The saved `hetzner-prod` and `~/.kube/bex-prod.kubeconfig` contexts both time out against the old API endpoint. Zot's catalog, `bex_sandbox_registry_bytes` and the sweep's log are reachable only inside the cluster. `cluster-diagnose.yml` reads only one service's pods and writes a public log, so it cannot stand in. This is the same gate as w10/m1179, w10/m1181–w10/m1183 and w5/m988.
- **Decision:** none. The milestone's scope and definition of done are unchanged.
- **Remaining gate (the user's, `/unblock w9-routine`):** the production read credentials issued after the rebuild, so that `scripts/ops/fetch-app-kubeconfig.sh` works. That means a `HCLOUD_TOKEN` the Hetzner API accepts, in this checkout's `.env` (mode 0600). If the rebuild replaced the `bex` SSH key or the control-plane host key, it also means that key and its pin (`~/.ssh/bex_cp_host_ed25519.pub` or a verified `BEX_SSH_KNOWN_HOSTS_FILE`).
- **Next:** t008 reads step 1 again, because the rebuild may have restored Zot's volume and catalog from before 2026-12-15. It then runs steps 2–4 on production as written: a disposable `bex-canary` sandbox goes suspend → resume within one meter poll → terminate and leaves no tagged repository, and one report-mode round reads `owner_state="unowned"` under 1 GiB and names no repository that has an owner. t011 then closes.

## Unblock record and close (2026-12-22 UTC)

- **Affected:** w9-routine/m1170 t008 and t011.
- **Source:** verified evidence, `/loopx w9-routine` dispatch. The gate of 2026-12-20 cleared: `scripts/ops/fetch-app-kubeconfig.sh` exits 0, production's API answers with 20 nodes Ready, and pin `96819d121ef8` carries `a3c9a90efe`.
- **Decision:** none. The scope and the definition of done are unchanged.
- **Outcome:** t008 ran on production and every line of the definition of done holds ([its evidence](done/t008.md)). The sweep's report mode is verified on 2026-12-22, and w9-routine/m1171/t001 counts its week from that date.
