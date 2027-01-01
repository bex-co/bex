# w4 · m714 — Managed Postgres, Key Value and registry image volumes are encrypted at rest, as Render's are

**Worker:** worker4 **Goal:** every Postgres instance (primary, HA standby, read replica), every persistent Key Value instance and the registry that holds every service's OCI images keep their data on a LUKS-encrypted volume with its own passphrase, new ones from the start and existing ones after a migration, and ADR018 says so, as Render promises AES-256 at rest for all three. **Status:** done (t005 and t006 abandoned: no such volume was left after the 2026-12-18 rebuild)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | An encrypted StorageClass and a per-volume passphrase for datastore volumes — **DONE** | 1h | — |
| [t002](done/t002.md) | A new Postgres's volumes are encrypted: primary, standby, read replicas, restores — **DONE** | 1h15m | t001 |
| [t003](done/t003.md) | A new Key Value's volume is encrypted — **DONE** | 45m | t001 |
| [t004](done/t004.md) | The registry's images move to an encrypted volume — **DONE** | 1h15m | t001 |
| [t005](done/t005.md) | Existing Postgres volumes move to the encrypted class, one switchover each (since w6/m729: the bounded Postgres class) — **ABANDONED** (2026-12-27: no such volume is left) | 1h30m | t002 |
| [t006](done/t006.md) | Existing Key Value volumes move to the encrypted class — **ABANDONED** (2026-12-27: no such volume is left) | 1h | t003 |
| [t007](done/t007.md) | ADR018, ADR009, ADR021 and ADR082 state encryption at rest — **DONE** | 30m | t002, t003, t004 |
| [t008](done/t008.md) | Live: on production, every datastore and registry volume is encrypted — **DONE** | 40m | t004, t007 |
| [t009](done/t009.md) | Simplify — **DONE** | 15m | t008 |
| [t010](done/t010.md) | Test coverage — **DONE** | 30m | t008, t009 |
| [t011](done/t011.md) | Closeout — **DONE** | 10m | t010 |

Total: **11 tasks, about 8h50m**.

## Definition of done

- **New Postgres:** a new database's every PVC (the primary, an HA standby, each read-replica cluster, a restore-to-new or PITR recovery, and an instance CNPG adds later to replace one) is on an encrypted StorageClass, and its passphrase Secret exists before the instance pod mounts. The node shows a `crypt` mapping under the mount (`lsblk -o NAME,TYPE,MOUNTPOINT`).
- **New Key Value:** a new paid instance's `data-<name>-0` PVC is on the encrypted class with its passphrase Secret. A grow still applies online (`allowVolumeExpansion`).
- **Passphrases:** one random passphrase per volume, in the datastore's own namespace, as [ADR082](../../../../docs/ADR082-persistent-disks.md) D3 does for service disks. The operator never rewrites one, and never deletes one while its PVC exists. A missing or empty key fails closed, as `ensureDiskPassphrase` does (`lego/operator/internal/controller/disk.go:366`).
- **Registry:** the Zot PVC in `bex-registry` is on the encrypted class, every image that existed before the move still pulls, and a new build pushes and deploys.
- **Existing volumes:** on production no Database or KeyValue PVC and no registry PVC is left on plain `hcloud-volumes`. Each Postgres moved with at most one CNPG switchover of downtime and no data loss. Each Key Value kept its keys.
- **Local:** the CAPD mock and every `dev-N` still create Postgres and Key Value instances (the class there may alias `local-path`, which cannot encrypt). `scripts/gitops-validate.sh` pins production to the encrypted class.
- **Docs:** [ADR018 § Managed Postgres](../../../../docs/ADR018/managed-postgres.md) and [ADR018 § Other datastores & storage](../../../../docs/ADR018/other-datastores-storage.md) state AES-256 encryption at rest for Postgres (primary, replicas, backups), Key Value and OCI images, with Render's citations. The `hipaa-best-practices` row in [docs-pages.md](../../../../docs/render-artifacts/docs-pages.md) no longer lists encryption at rest as a gap.

## Source + Goal linkage

- **Source:** promoted from [w4/747](../747.md) on 2026-11-28 by `/loopx w4`. That note came from w4/m688 t002, a full read of Render's hipaa-best-practices page on 2026-11-27.
- **Render (read 2026-11-28):**
  - [hipaa-best-practices](https://render.com/docs/hipaa-best-practices): "Render provides minimum AES-256 encryption at rest for database systems and OCI images", and "minimum AES-256 encryption for databases, backups, and secrets".
  - [postgresql-creating-connecting](https://render.com/docs/postgresql-creating-connecting): "Render Postgres databases are encrypted at rest using AES-256 data encryption. This encryption applies to both primary and replica instances, along with all backups."
  - [key-value](https://render.com/docs/key-value): persisted data "is encrypted at rest using AES-256 encryption", and "Data persistence is not available for free Key Value instances".
- **Evidence (`origin/main` `ff123f31b6`):**
  - `dbStorageClass = "hcloud-volumes"` (`lego/operator/internal/controller/database_controller.go:76`) is every CNPG Cluster's `storage.storageClass` (`cnpgClusterSpec`, line 529).
  - `kvStorageClass = "hcloud-volumes"` (`lego/operator/internal/controller/keyvalue_controller.go:60`) is the Valkey StatefulSet's claim class (line 913), set once at create.
  - `deploy/gitops/base/disk-storageclass.yaml` says "Hetzner Cloud volumes are not encrypted by the provider" and gives LUKS only to service disks (`hcloud-volumes-luks`, `${pvc.name}-luks`); production disks use `hcloud-volumes-luks-bounded` (`lego/operator/config/prod/kustomization.yaml:131`).
  - The Zot chart values in `deploy/gitops/base/zot.yaml` set `persistence: true` and `pvc.storage: 100Gi` with no class, so the registry takes the cluster default, plain `hcloud-volumes`.
  - `scripts/dev-env/hcloud-volumes-storageclass.yaml` aliases `hcloud-volumes` onto `local-path` for dev-N, and `scripts/dev-env.test.sh:556` asserts both operator constants equal that alias.
  - No ADR018 row states encryption at rest for Postgres, Key Value or images. [docs-pages.md](../../../../docs/render-artifacts/docs-pages.md)'s `hipaa-best-practices` row lists it as the gap `w4/747`.
- **Goal linkage:** Render parity (managed data and security), [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first).
- **Expected outcome:** a tenant's database rows, cached keys and built images rest on encrypted volumes in every workspace, as on Render, and a stolen or mis-recycled Hetzner volume yields ciphertext.
- **Why now:** Render's security and HIPAA pages promise it, bex's service disks and backups already have it, and every new database created before this ships adds a volume the migration must move later.
- **Render parity task omitted:** the change has no REST, GraphQL, MCP or dashboard surface. Render's API and dashboard show no encryption state either, so there is nothing to compare there. The parity record is t007's ADR018 rows.

## Notes for the worker

- **CNPG's PVC names change.** CNPG names an instance's PVC `<cluster>-<serial>`, and the serial grows when it replaces an instance or adds a standby, so a class templated on `${pvc.name}-luks` needs a Secret for a name the operator cannot know at Cluster create. Two ways out, for t001 to pick and record: mint `<pvc>-luks` when a PVC labelled `cnpg.io/cluster` appears (the kubelet retries the mount until the Secret exists), or a datastore class whose node-publish secret name is `${pvc.annotations['<key>']}` (external-provisioner templates PVC annotations for node-publish secrets), set through the Cluster's `inheritedMetadata`. Either way one passphrase per volume, never shared across tenants.
- **Existing Clusters.** The operator reapplies each Cluster's spec on every reconcile. Check whether CNPG accepts a changed `storage.storageClass` on an existing Cluster and applies it only to new PVCs, before flipping the class for all of them (t002).
- **No maintenance scheduling.** Render's `/maintenance` runs are a recorded non-goal ([ADR018 gap backlog](../../../../docs/ADR018/gap-backlog.md)), so t005 and t006 are platform operations: one database or instance at a time, bex's own fixture workspaces (`scripts/lib/first_party_workspaces.txt`) first.
- **Out of scope:** the platform's own volumes (`deploy/gitops/charts/bex-postgres`, `auth-dbs`, OpenBao, Loki). They are not tenant datastores; file them separately if wanted.

## Parked 2026-11-28 (`/loopx w4`)

- **New volumes ship encrypted (t001–t003).** Production's operator sets `BEX_DATASTORE_STORAGE_CLASS=hcloud-volumes-luks` (`lego/operator/config/prod/kustomization.yaml`). Every CNPG Cluster's `storage.storageClass` and every new Key Value claim template name it, and each claim gets its own `<pvc>-luks` passphrase (`lego/operator/internal/controller/volume_key.go`). The w2/m86 drill read that class's volumes as LUKS1 `aes-xts-plain64` with a 512-bit key, which is AES-256 in XTS mode. The CSI image's `cryptsetup --help` agrees: `LUKS: aes-xts-plain64, Key: 256 bits` and "Default keysize with XTS mode (two internal keys) will be doubled".
- **How a CNPG claim finds its Secret (t001's choice).** The operator mints `<pvc>-luks` as soon as a claim appears, with the PVC as its only owner (`DatastoreVolumeKeyReconciler`). It does not use a `${pvc.annotations[...]}` template. The class and its `${pvc.name}-luks` template stay the disks' own, already proven on production, and each volume gets its own passphrase. An annotation set through `inheritedMetadata` would give every instance of a Cluster the same one. Datastores keep the whole-volume class, not the disks' bounded one, so a database's filesystem stays the size of its provider volume, as on `hcloud-volumes`.
- **Existing Clusters (t002 step 3).** CloudNativePG 1.30.1's webhook refuses only a storage shrink (`validateStorageConfigurationChange`). Its claim reconciler updates only the size and the VolumeAttributesClass of an existing claim (`pkg/reconciler/persistentvolumeclaim/existing.go`), and it reads the class only when it builds a new claim (`build.go`). So every Cluster's spec flips to the new class, and only claims made after that take it: an existing database's next standby, replacement or replica is encrypted, and its live volumes stay on `hcloud-volumes`.
- **Not done: moving volumes made before the pin (t004–t006).** A claim's class is immutable, and the hcloud driver formats LUKS only on a new volume, so every existing volume would have to be rebuilt:
  - each Postgres: one more instance on the new class, a switchover to it, then CNPG destroys the old instance's claim (t005);
  - each Key Value: a snapshot, a StatefulSet recreated on a new claim, and a restore, with the store down meanwhile (t006);
  - the Zot registry in `bex-registry`: a push freeze, a copy onto a new claim, a swap of its StatefulSet, and a restart that every kubelet pull depends on (t004). `zot.yaml` cannot name the class until that swap runs, because the StatefulSet's claim template is immutable and Argo would fail the sync.

  Each move ends by deleting or detaching a live customer volume, and the Key Value and registry moves need customer-facing downtime. Render's `/maintenance` scheduling is a recorded non-goal. No migration code is written yet. This worker could not count the affected volumes either: this checkout has no `.env`, so `scripts/ops/fetch-app-kubeconfig.sh` had no `HCLOUD_TOKEN`.
- **Docs (t007, half done).** [ADR018 § Managed Postgres](../../../../docs/ADR018/managed-postgres.md) and [§ Other datastores & storage](../../../../docs/ADR018/other-datastores-storage.md) each have an "Encryption at rest" row, ◐ on every surface. Each row cites Render and names the code that encrypts new volumes. ADR009 § Security floor, ADR021 § 5 and ADR082 D3 state the mechanism. The `hipaa-best-practices` row of [docs-pages.md](../../../../docs/render-artifacts/docs-pages.md) names this milestone for what is left. t007 turns both rows ✅ once t004–t006 have moved the old volumes.
- **Shipped in `050aa6bdb2`.**
- **Gate (the user, `/unblock w4`):** sign off on moving the volumes made before production carries this change, with the downtime each move costs, or have ADR018 record those volumes as a divergence. After that a worker builds t005 and t006, runs t004 and both of them on bex's own fixtures first, then on every other volume, then runs t007–t011.
  - Postgres: one CNPG switchover per database, a few seconds of writes refused and connections dropped.
  - Key Value: a restart with a restore, its length measured on dev-4 before the run.
  - The registry: a push freeze and a Zot restart.

  The pin part of the gate (`pin must carry`) has the next worker check new volumes on production first (t008 step 1): a disposable HA Postgres with a read replica and a paid Key Value in `bex-canary`, each claim on `hcloud-volumes-luks` with its Secret, and a `crypt` mapping on the node. That worker then parks the item again on the user's part alone.

## Unblock + live check + re-park 2026-11-29 (`/loopx w4`)

- **Affected:** `w4/m714`, `w4/m714/t008` (step 1).
- **Source:** verified evidence. Production runs pin `a55c5c8850e2` (`1fa5985cc2`, operator `sha256:3e342854ab28899701859edfa31b44e22eabe00c2df10fbdeacc09d6cf44dd9e`, `BEX_DATASTORE_STORAGE_CLASS=hcloud-volumes-luks`), and `git merge-base --is-ancestor 050aa6bdb2 a55c5c8850e2` holds. The pin gate cleared.
- **t008 step 1 passed on production (`bex-canary`, disposable):** created a disposable HA Postgres with a read replica (`w4-m714-pg-luks` / `dpg-dc5r2tm2v89s739cbo3g`, `enableHighAvailability: true`, replica `w4-m714-pg-luks-r1`) and a disposable paid Key Value (`w4-m714-kv-luks` / `red-dc5r2tq15rps73a1f71g`, `starter`). All four PVCs bound on `hcloud-volumes-luks` (primary, HA standby, read replica, Key Value), each had its own distinct 32-byte `<pvc>-luks` Secret, and `cryptsetup status` on each pod's node confirmed an active `LUKS1` `aes-xts-plain64` `512 [bits]` device-mapper crypt volume backing each mount. Read/write verified across primary → standby + read replica and on Key Value. Both resources were deleted (`204`, then `404`), and all four PVCs, `<pvc>-luks` Secrets, and PVs were removed cleanly. Full evidence in [t008](done/t008.md).
- **Pre-pin plain `hcloud-volumes` inventory on production (counted 2026-11-29):**
  - **Postgres:** 5 PVCs (4 in `bex`, 1 in `tian-personal`; **0 in customer workspaces**).
  - **Key Value:** 3 PVCs (2 in `bex`, 1 in `bex-canary`; **0 in customer workspaces**).
  - **Registry (`bex-registry`):** 1 PVC (`zot-pvc-zot-0`, `100Gi`).
- **Remaining gate (the user, `/unblock w4`):** sign off on migrating those 9 pre-pin volumes (5 first-party Postgres PVCs via one CNPG switchover each in t005; 3 first-party Key Value PVCs via snapshot + StatefulSet recreate + restore in t006; and the `bex-registry` Zot PVC via push freeze + copy + swap in t004), or decide to record pre-pin volumes / registry as a signed-off divergence in ADR018.
- **Next steps once the user decides:** if migrating, build t005 and t006, run t004/t005/t006 on first-party volumes (and registry), verify zero datastore/registry PVCs left on `hcloud-volumes` (t008 steps 2–3), flip ADR018 rows to ✅ (t007), and close with t009–t011. If recording as a divergence, update ADR018/docs (t007), verify t008 against the signed-off scope, and close with t009–t011.

## Bounded Postgres class (w6/m729, 2026-11-30)

- **Affected:** `w4/m714/t005`; the gate above is unchanged.
- **Change:** [w6/m729](../../../w6/done/m729/README.md) puts new Postgres Clusters on the disks' bounded LUKS class `hcloud-volumes-luks-bounded` (`BEX_POSTGRES_STORAGE_CLASS`), so a 1 GB or 5 GB database's filesystem is its size, as on Render. A Cluster made before keeps its whole-volume class for every new instance (`clusterStorageClass`).
- **For t005:** its switchover moves each pre-pin Postgres volume onto the bounded class, so one switchover covers encryption and size and no second migration is planned. "Pre-pin" now also covers the whole-volume `hcloud-volumes-luks` claims made before m729's pin. A database whose data exceeds its size needs a storage increase before it can move. t005's objective, steps and acceptance say so.

## 复核记录 2026-12-27（复核证据，`/unblock w4`）

- **涉及：** w4/m714，t004、t005、t006、t008。**核查版本：** `origin/main` `787664896c`，生产 pin `462788f51039`。
- **前提变了：** 生产集群在 2026-12-18 重建。只读统计：租户 Postgres 7 个卷都在 `hcloud-volumes-luks-bounded`，租户 Key Value 4 个卷都在 `hcloud-volumes-luks`。上文 2026-11-29 的 “9 pre-pin volumes” 不再成立。
- **t005、t006 放弃：** 没有可迁移的卷。完成定义里 “Existing volumes” 的 Postgres 与 Key Value 部分已由现状满足；“Registry” 部分不变。t010 里 “a migration interrupted mid-way” 一条只对 t004 的步骤还有意义。
- **仍受阻：** 只剩 t004。`bex-registry` 的 `zot-pvc-zot-0` 仍在 `hcloud-volumes`，现在是 200Gi，已用约 59 GiB（t004 写的 100Gi 是旧值）。`auth`、`bex-system`、`monitoring`、`secrets`、`opensandbox-system` 的平台卷不在本 milestone 范围内。
- **对标：** Render 写明 OCI images 至少 AES-256 静态加密（hipaa-best-practices），所以方向是迁移，不是记录偏离。需要用户接受的只有迁移时的短暂停顿。

## 解阻记录 2026-12-27（用户决定，`/unblock w4` D2）

- **涉及：** t004，以及其后的 t007–t011。**来源：** 用户决定，选择“接受，低峰期迁移”。
- **采用：** 把 `zot-pvc-zot-0` 迁到加密 class，与 Render 写明的 OCI images 静态加密一致。
- **用户接受的代价：** 一次短暂停顿。运行中的服务不受影响；新构建等待推送，恰好重启的实例等仓库恢复后才能拉镜像。
- **范围：** 只含镜像仓库这一个卷，不含其他平台卷。
- **剩余条件：** 无。
- **worker 下一步：** 先实测约 59 GiB 的复制耗时；尽量在线预拷贝，把停推窗口压到最后一次增量；选低峰期执行；旧卷保留到 t008 通过。实测停顿若明显超过几分钟，先停下来告诉用户。
- **验收：** t004 与 t008 原有标准不变。

## Parked for the quiet hour 2026-12-28 (`/loopx w4`)

- **Affected:** t004 (all but the cutover done), t007 (the Postgres and Key Value half done). **Gate:** a time, not a person: `date gate: 2026-12-29T13:00Z`.
- **What "low traffic" means on production** (read 2026-12-29 03:15–03:40Z): 13:00–14:00 UTC, 05:00–06:00 PST.
  - Deploys, 42 days: 8 created from 12:00 to 14:00 UTC, on 8 different days. The hour this run started in, 03:00 UTC, is the busiest of the day (30), and three deploys were building, so no cutover was tried.
  - Registry pushes, 10 days: a mean of 1.9 manifests in the 13:00 UTC hour, the lowest of the day, and the fewest image pulls. Sandbox and environment image builds, 14 days: none from 12:00 to 17:00 UTC.
- **On production now,** with Zot untouched (same pod, no restart):
  - Secret `bex-registry/zot-pvc-zot-0-luks`, minted once.
  - Claim `bex-registry/zot-volume-copy`, 200Gi on `hcloud-volumes-luks`, volume `pvc-89eb68c7-be83-4baa-9788-23c57ce7f95a`, reclaim policy `Retain`: LUKS1 `aes-xts-plain64`, 512-bit. It holds a full copy of the images as of 2026-12-29 03:48Z; the comparison found no difference.
  - The live claim `zot-pvc-zot-0` is still the plain volume `pvc-2eb19e08-eb8f-468d-a33d-d23e696de451`, reclaim policy `Delete`. **The runbook sets it to `Retain` before the claim is deleted; check that it reads back.**
  - No copy pod is running, so nothing ties Zot to a node.
  - `zot.yaml` names the class since `cbf91e73dc`. Argo CD took it at 04:23Z: the `zot` Application is `Synced`, and the StatefulSet (generation 4) and its pod are as they were.
- **Measured:** the first copy 974 s for 60.9 GB at 60 MiB/s, online. The pause's parts add up to about a minute, inside the "few minutes" the user accepted.
- **Next worker, between 13:00 and 14:00 UTC only:** [runbook](../../../../docs/runbooks/registry-volume-encryption.md) step 4 (copy pod, one more online `rsync`, every go/no-go check, the cutover), then step 5. Resumed outside that hour, or with the checks still failing at 14:00 UTC: do not cut over; park again with the next day's `date gate: …T13:00Z`. If the pause passes five minutes, roll back and give the user the measurement, as the 2026-12-27 record asks.
- **The old volume** stays until every other check of t008 has passed; t008 step 3 is its delete. Nothing else is deleted.
- **Then:** the image half of t007 (ADR018 § Other datastores & storage to ✅, docs-pages), drop `/spec/volumeClaimTemplates/0/spec/storageClassName` from `zot.yaml`'s `ignoreDifferences` once the StatefulSet is recreated, and t008–t011. For t010, `scripts/ops/volume-secrets.test.sh` already covers a passphrase rewritten, replaced or minted twice, and `scripts/gitops-checks/datastore-luks-class-contract.sh` the class and the Secret's name drifting (each refused when mutated).

## Unblocked for the quiet hour 2026-12-29 (`/loopx w4`)

- **Affected:** t004's cutover, then t007–t011. **Source:** verified evidence: the gate `date gate: 2026-12-29T13:00Z` passed, and the user's 2026-12-27 decision (§ 解阻记录 2026-12-27) stands: one short pause, this one volume.
- **Checked at 13:01 UTC:** the preparation is as § Parked for the quiet hour describes. `zot-volume-copy` is bound to `pvc-89eb68c7-be83-4baa-9788-23c57ce7f95a` on `hcloud-volumes-luks`, `Retain`, with the Secret `zot-pvc-zot-0-luks`; the live claim is still on the plain volume, `Delete`; Zot had not restarted.
- **Next:** the runbook's step 4 between 13:00 and 14:00 UTC, every go/no-go check first, then step 5 and the open tasks.

## Cut over and parked 2026-12-29 (`/loopx w4`)

- **The registry's images are on an encrypted volume** since 13:23:50 UTC, after a pause of 31 seconds. [t004](done/t004.md) has the evidence: the LUKS mapping, every earlier tag at its digest, a pull and a push.
- **Done with it:** t007, t009, t010, and t008's steps 1–2.
- **Gate (the user, `/unblock w4`):** agree to delete the registry's old plain volume, or say how long to keep it.
  - It is a full copy of every service's images up to the move, unencrypted, on a detached 200 GiB Hetzner volume that is billed until it goes.
  - Deleting it cannot be undone. Rolling the registry back to it would lose every image pushed since the move, so its use as a way back shrinks with each deploy.
- **Next worker, once the user agrees:** t008 step 3 (the delete, then the ADR018 row to ✅ and the docs-pages clause), then t011.

## 解阻记录 2026-12-31（用户决定，`/unblock w4` D1）

涉及 t008、t011。

- **来源：** 用户决定。原话：“如果确认可以正常加密解密，就可以现在删除”。
- **采用：** 先在生产上证明新卷 `pvc-89eb68c7-be83-4baa-9788-23c57ce7f95a` 能正常加密、解密，通过后立即删除旧卷 `pvc-2eb19e08-eb8f-468d-a33d-d23e696de451`，不必再问用户。任何一项不通过就保留旧卷，把结果写进 t008 并重新停放。
- **理由与对标：** Render 对 OCI 镜像承诺 AES-256 静态加密（[hipaa-best-practices](https://render.com/docs/hipaa-best-practices)），留着一份明文副本就达不到。用户接受的代价是删除不可恢复：删除后不能再退回旧卷。旧卷每月约 $15。
- **核查（2026-12-31，只读，`465edab843`）：** `zot-0` 自 2026-12-29T13:23:40Z 起运行，0 次重启；迁移后的日志有 2237 个 2xx、20 个 4xx，没有 error。这只说明读写正常，**还没有证明**这个卷关闭后能用保存的口令重新打开。
- **剩余 gate：** 无。
- **worker 下一步：** t008 第 3 步，然后 t011。

## Done 2027-01-01 (`/loopx w4`)

- **The registry's encrypted volume locks and unlocks on production,** and the old plain one is deleted: [t008](done/t008.md) has the four checks and the delete. Zot was down for 33 seconds, from 13:07:09 UTC.
- **ADR018's** "Encryption at rest (Key Value data, OCI images)" row is ✅, and the runbook's step 6 says how to prove the volume before the delete.
