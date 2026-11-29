# w6 · m716 — An image that runs as a non-root user writes to its disk from the first deploy, as on Render

**Worker:** worker6 **Goal:** a service whose image runs as a non-root user (a numeric uid such as `65532`, a `uid:gid` such as `1000:0`, or a name such as `www-data`, `nobody` or `rabbitmq`) can create files at its disk's mount path on its first deploy, as Render's `minio`, `wordpress`, `elasticsearch`, `prometheus` and `rabbitmq` templates do on Render, while an existing disk keeps every file's owner and mode. **Status:** blocked (pin must carry `8429bbcbe5`)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Decide how a new disk becomes writable for the image's user, and record it in ADR082](done/t001.md) — **DONE** | 45m | — |
| t002 | [Give a new disk's mount root to the service's runtime user before its first start](done/t002.md) — **DONE** | 2h | t001 |
| t003 | [Leave an existing disk's files and its service's pod template as they are](done/t003.md) — **DONE** | 45m | t002 |
| t004 | [Production check: the five templates go live unchanged](t004.md) | 1h15m | t003 |
| t005 | [Render parity](t005.md) | 20m | t004 |
| t006 | [Simplify](t006.md) | 20m | t005 |
| t007 | [Test coverage](t007.md) | 45m | t005 |
| t008 | [Closeout](t008.md) | 10m | t006, t007 |

## Definition of done

1. On a production pin the result page names, `bash scripts/render-examples-live.sh <template>` prints `live` for `minio`, `wordpress`, `elasticsearch`, `prometheus` and `rabbitmq`, each deployed unchanged in `bex-canary`, and their rows in [render-examples-live.md](../../../../docs/render-artifacts/render-examples-live.md) say so.
2. A disk that existed before the change keeps every file's uid, gid and mode across the change's rollout, a deploy and a restart. Nothing chowns or chmods an existing disk's files recursively, and a test with files of several owners proves it.
3. Tests cover a numeric uid, a `uid:gid` with gid 0, a named user, an image with no shell (Chainguard or distroless), a root image (behavior unchanged), and both a Docker-built and a prebuilt image.
4. ADR082 states the ownership rule and the evidence it rests on. ADR018's "Persistent disks" row cites it.
5. After the checks, `bex-canary` holds none of the resources they created.

## Source + Goal linkage

- **Source:** promoted from [w6/186](../../done/186.md) on 2026-11-26 by `/pm promote w6/186`. This is item 1 of `/pm-brainstorm one aspect of render parity for w6` (the sixth run that day), re-verified against `origin/main` `68561888fd` before filing.
  - w6/m644 t003 filed the note for `minio` (user `65532`) and `wordpress` (`www-data`).
  - w6/m653 t003 then failed `elasticsearch` (`1000:0`), `prometheus` (`nobody`), `rabbitmq` (`rabbitmq`) and `temporal`'s `temporal-elasticsearch` the same way ([render-examples-live.md](../../../../docs/render-artifacts/render-examples-live.md)).
- **Goal linkage:** ADR008 § Render parity first: a Render template that deploys with one click on Render must deploy unchanged on bex. The ledger row is ADR018 [`other-datastores-storage.md`](../../../../docs/ADR018/other-datastores-storage.md), "Persistent disks", and the design record is [ADR082](../../../../docs/ADR082-persistent-disks.md).
- **Expected outcome:**
  - Five of the nine bex-side failures among the 69 no-value templates go live, so 51 of 69 run instead of 46.
  - `temporal` loses its second blocker; [w6/189](../../189.md) is the first.
- **Why now:**
  - It is the largest single cause in the measured template set.
  - The note's 1h–1h30m estimate is too small. A named user must be resolved against the image's `/etc/passwd`, and an image with no shell cannot run an init `chown`. The rule for existing disks must also be proven without walking every file.
- **Facts at filing, not decisions:**
  - The operator mounts the disk's PVC with no `fsGroup` and no ownership step. A fresh ext4 root is `root:root` 0755, with `lost+found` 0700.
  - `disk_backup.go` (the backup Job's security context) rejects `fsGroup` because kubelet would recursively chown and chmod the tenant's files. Managed Valkey uses `fsGroup` with `FSGroupChangePolicy: OnRootMismatch` (`keyvalue_controller.go`). That policy skips the walk only once the root already matches, so on an existing disk it still walks every file once.
  - render-v1 pods may run in a user namespace with idmapped volumes (`appHostUsers`, `BEX_RENDER_V1_USER_NAMESPACES`), and tenant namespaces enforce PSS baseline. The chosen step must work both with and without the user namespace.
  - The operator does not read an image's configured user today.
  - The local kind/CAPD volumes are `local-path` 0777 host directories, which hid the backup bug (the `disk_backup.go` comment). A check of this fix needs a real block volume.
- **Render:**
  - The minio template's PR #21 (2026-08-08) "was tested on a Render Starter service with a 10 GB persistent disk", and the image runs as `65532`. Render's [disk docs](https://render.com/docs/disks) say nothing about ownership.
  - The outcome is observable from the templates: the image's user can write to a fresh disk.
  - Exactly how Render does it (an owner change on the mount root, or a group) can only be measured with a Render account, which is the gate of [w32/039](../../../w32/blocked/039.md). This milestone does not wait for that account. t001 records which reading it chose and why.
- **Render parity task included:** the fix changes what a tenant's service can do. t005 checks that the deploy log, events and disk settings on REST, GraphQL, MCP and the dashboard show nothing Render does not.

## Parked (2026-11-29)

**Gate:** pin must carry `8429bbcbe5`. Nothing is needed from the user. t001–t003 landed in `8429bbcbe5` (ADR082 § D3, ADR018, `/disk-chown` non-recursive init container, OCI `USER` resolution with fail-closed `image_user_unknown` deploy reason, admission policy for `bex-disk-chown`, and preservation of pre-existing disks' files and pod templates). Once production runs a pin carrying `8429bbcbe5`, a worker runs [t004](t004.md) (`minio`, `wordpress`, `elasticsearch`, `prometheus` and `rabbitmq` live in `bex-canary`, then cleanup), followed by t005–t008.
