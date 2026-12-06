# w6 · m729 — A 1 GB or 5 GB Postgres holds no more than its storage size, as on Render

**Worker:** worker6 **Goal:** a managed Postgres's filesystem is the storage size it was sold (`diskSizeGB`), not the Hetzner volume under it, so a Free 1 GB database fills at 1 GB and a 5 GB one at 5 GB, and disk autoscaling and the storage reads measure against that size. **Status:** done (2026-12-01; shipped in `6e493fc8aa`, verified on production pin `284ce7dce4ca`)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Record Render's rule and amend ADR009 and ADR082](done/t001.md) — **DONE** | 30m | — |
| t002 | [New Postgres volumes get the bounded class and their filesystem size](done/t002.md) — **DONE** | 1h30m | t001 |
| t003 | [A storage increase raises the bound first; autoscaling measures the database's size](done/t003.md) — **DONE** | 45m | t002 |
| t004 | [Existing Postgres volumes ride w4/m714 t005 onto the bounded class](done/t004.md) — **DONE** | 30m | t002 |
| t005 | [Production check in a disposable QA workspace](done/t005.md) — **DONE** | 45m | t003, t004 |
| t006 | [Render parity](done/t006.md) — **DONE** | 30m | t005 |
| t007 | [Simplify](done/t007.md) — **DONE** | 20m | t006 |
| t008 | [Test coverage](done/t008.md) — **DONE** | 45m | t006 |
| t009 | [Closeout](done/t009.md) — **DONE** | 10m | t007, t008 |

## Definition of done

- On production, in a disposable QA workspace (dev-N cannot show it: the datastore class is unset there and aliases onto `local-path`):
  - a new Free (1 GB) and a new paid 5 GB Postgres read about 1 GB and 5 GB in `df -kP` on the data directory, not ~10 GB;
  - a write past the size fails with `No space left on device`;
  - a storage increase from 5 to 10 GB grows the filesystem online to ~10 GB;
  - with disk autoscaling on, a 5 GB database grows when it is 90% full of 5 GB, not of the volume.
- A new HA standby, replacement instance or read replica of such a database gets the same bound.
- ADR009 and ADR082 say Postgres uses the bounded class; ADR082's "Datastores keep this whole-volume class" is gone; ADR018's storage row records the behavior and the pre-pin residual.
- `w4/blocked/m714`'s t005 moves each pre-pin Postgres volume onto the bounded class, so no database needs a second switchover.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w6` 2026-11-30 (Managed Postgres storage and recovery, read at `767930bf76`, re-verified at `18692bcc19`), item 1, filed by `/pmx them all to w6`.
- **Render** ([free](https://render.com/docs/free), [postgresql-creating-connecting](https://render.com/docs/postgresql-creating-connecting), read 2026-11-30): "Free Render Postgres databases have a fixed storage capacity of 1 GB"; "You can specify 1 GB or any multiple of 5 GB"; "If your database exceeds its storage limit, it becomes unhealthy"; "Render detects when your database is 90% full and permanently increases its storage by 50%".
- **bex today:**
  - `cnpgClusterSpec` (`lego/operator/internal/controller/database_controller.go`, ~line 546) asks for `<storageGB>Gi` on the datastore class, which production sets to the whole-volume `hcloud-volumes-luks` (`lego/operator/config/prod/kustomization.yaml:151`). Hetzner's smallest volume is 10 GB, so a 1 GB or 5 GB database's filesystem is ~10 GB. [ADR082](../../../../docs/ADR082-persistent-disks.md) line 195 says so.
  - Disk autoscaling divides used bytes by the volume's capacity (`database_autoscale.go:72-77`), so a 5 GB database grows at ~9 GB used.
  - The dashboard's almost-full warning divides by the logical size (`lego/backend/internal/postgres/storage_usage.go:100`), so a small database can read more than 100% used while autoscaling has not acted.
  - Nothing else bounds a database's size.
- **The mechanism exists:** service disks run on `hcloud-volumes-luks-bounded` (w8-routine/m144): the bex hcloud-CSI derivative bounds ext4 at the `filesystemSizeBytes` in the claim's `<pvc>-luks` Secret (`disk.go:384`), grown online on production in ~4 s (ADR082, w6/m557 t003). The datastore Secret (`volume_key.go:82`) carries no size. w8-routine/m144 stays blocked on disk lifecycle evidence, not on the CSI mechanism.
- **Recommendations, not user decisions** (ADR008 Render parity first):
  - Key Value keeps the whole-volume class: Render sells Key Value by memory, so nothing customer-facing changes.
  - Existing databases move only through [w4/m714](../../../w4/blocked/m714/README.md) t005's switchover, which still waits for the user's sign-off on the migration downtime. Until then a database created before this ships keeps its ~10 GB filesystem, and ADR018 records that residual.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)); ADR009's plan and storage model; ADR030 bills storage at the requested size.
- **Expected outcome:** a Free database stops holding ten times Render's 1 GB, and storage reads, the almost-full warning and autoscaling agree on one size.
- **Why now:** m714 t005 will move every pre-pin Postgres volume through a switchover once the user signs off. If this lands first, the same switchover moves them onto the bounded class; afterwards each database would need a second one. w6/m730 needs the database's own size as its threshold.
- **Render parity:** included — storage size and usage are tenant-visible on REST, GraphQL and MCP (`diskSizeGB`, the Disk metrics) and in the dashboard (Disk chart, almost-full warning).

## Parked 2026-11-30 (`/loopx w6`)

- **Shipped in `6e493fc8aa` (t001–t004).** New Postgres Clusters claim `BEX_POSTGRES_STORAGE_CLASS`, production's `hcloud-volumes-luks-bounded`; each bounded claim's `<pvc>-luks` Secret is created with its bound (the claim's admitted request) beside the passphrase; a storage increase raises every live claim's bound before the Cluster grows; disk autoscaling measures used bytes against the smaller of the kubelet capacity and the database's size; a Cluster made on the whole-volume class keeps it until [w4/m714](../../../w4/blocked/m714/README.md) t005 moves it. ADR009, ADR082 and ADR018's "Storage capacity" row record it. `make test` and `make lint` passed, and each new test failed with its fix reverted.
- **Configuration choice (t001):** a Postgres-only setting rather than the shared one plus a Key Value override, because Postgres is the one datastore sold by size; the reason is in [ADR082](../../../../docs/ADR082-persistent-disks.md).
- **Deviation (t002):** the bound comes from the claim's own request, which CloudNativePG copies from the Cluster's size, so mapping the claim to its Database was not needed.
- **Gate:** `pin must carry 6e493fc8aa`. dev-N cannot show the bound: the datastore class is unset there and aliases onto `local-path`.
- **Next, once production carries it (no user action):** run t005 as the QA user in a disposable workspace (new Free and 5 GB databases, `df -kP`, a full write, a 5→10 GB grow, autoscaling at 90% of 5 GB, and the WAL headroom check added as its step 6), then t006 (Render parity), t007 and t008 for whatever t006 changes (their progress notes list what is already covered), and t009.

## Unblocked 2026-12-01 (`/loopx w6`)

- **Affected:** w6/m729 t005–t009.
- **Source:** verified evidence. The newest deploy pin on `origin/main`, `eb7d7c3bab` (`chore(deploy): pin platform images to 284ce7dce4ca`), carries `6e493fc8aa`: `git merge-base --is-ancestor 6e493fc8aa 284ce7dce4ca` succeeds. The `pin must carry` gate has cleared; no user decision was needed or taken.
- **Not on production yet:** w6/m730 (`f825315d57`) and w6/m731 (`e41a214ab5`) shipped after this milestone and pin `284ce7dce4ca` does not carry them, so t005 does not expect storage-full suspension or the recovery statuses.
- **Next:** t005 as the QA user in a disposable workspace (steps 1–7), then t006 (Render parity), t007 and t008 for whatever t006 changes, and t009.

## Closed 2026-12-01 (`/loopx w6`)

- **Verified on production pin `284ce7dce4ca`** ([t005](done/t005.md)) in `bex-canary` with four databases (disposable), each deleted afterwards: new Free and paid 1 GB databases read 996,780 KiB in `df -kP` on a 10 GB volume and 5 GB ones 5,074,592 KiB; a write past the size failed with `No space left on device`; a 5→10 GB increase grew the filesystem to 10,230,620 KiB online in 52 s; disk autoscaling grew a 5 GB database to 10 GB at 92.6% of its 5 GB filesystem; a read replica of the grown database was bounded at 10 GB. An HA standby and a replacement instance were not exercised live; their tests cover them.
- **Render parity** ([t006](done/t006.md)): REST, GraphQL, MCP, the Disk metrics and the dashboard answer the database's size, now the filesystem's. Two stale code comments were fixed.
- **Filed:** [w6/198](../198.md), WAL retention takes about half of a 1 GB database (`pg_wal` 480 MB, writes fail at about 400 MB of data, one run PANICked); [w6/199](../199.md), a database whose WAL filled its disk does not take a storage increase, because CloudNativePG 1.30.1 skips the claim's resize while PostgreSQL cannot start.
