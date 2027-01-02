# Runbook — arm persistent-disk snapshots

Brings [ADR082](../ADR082-persistent-disks.md) D5's snapshot pipeline from shipped-but-inert to actually running. Until this is done, a tenant who attaches a disk gets **no backups**: the operator creates no CronJob, and `GET /v1/disks/{diskId}/snapshots` answers a coded `DISK_SNAPSHOTS_NOT_CONFIGURED` 503 that the dashboard renders as "Snapshots aren't set up".

That inertness is deliberate — a disk snapshot is a full copy of a tenant filesystem leaving the cluster, so bex takes none rather than an unencrypted one — but it means ADR018's disk row and ADR082 D5 describe a capability the running system does not yet have.

## What this creates

| Thing | Why it is separate |
| --- | --- |
| Bucket `bex-disk-snapshots` | **Dedicated.** Never `bex-tfstate` — that would put every tenant's filesystem beside the credentials that rebuild the platform. |
| IAM user `bex-disk-snapshot` | The **operator**: PUT/GET/DELETE, for backup, 7-day retention, and purge-on-detach. |
| IAM user `bex-disk-snapshot-read` | **bex-api**: LIST only. bex-api's S3 credential can never read, write or delete a tenant's backups. Its Kubernetes token is a different matter: see _What bex-api's Kubernetes token can read_ below. |
| Secret `bex-system/bex-disk-snapshot` | Operator's credential + the age **recipient** (public) key it encrypts to. Until disk Jobs use workspace keys, the script installs it in the apps namespace too, and the operator copies it from there into each disk-bearing App's namespace. |
| Secret `bex-system/bex-disk-snapshot-read` | bex-api's list-only credential. |
| Secret `bex-system/bex-disk-snapshot-age` | The age **private** key, in this namespace alone. The operator reads it to open the one snapshot a restore asks for, and gives the restore Job that snapshot's own key. |

The operator refuses a service or one-off job that names its Secret or the age Secret, both by the configured name and by the label `app.bex.co/protected-from-tenant-mount`, which the script and the operator put on every copy they install. Only the operator's own backup, restore and purge Jobs mount the S3 credential, and no Job mounts the age private key. An age Secret installed before the script set the label gets it at the next `provision` or `install`.

The age keypair is **dedicated to disks**, deliberately not ADR050's `AGE_BACKUP_*` platform key: a restore has to decrypt _inside_ the cluster, and ADR050 exists precisely to keep the platform key out of it.

## What bex-api's Kubernetes token can read

bex-api's ServiceAccount is bound to the ClusterRole `bex-tenant-api` (`deploy/gitops/base/tenant-namespace-clusterroles.yaml`) in the apps namespace and in each tenant namespace, and may read the Secrets there. It may not read the age private key in `bex-system`. So what the design puts in those namespaces is bounded by workspace:

- a restore's Secret (`dskrstkey-<app>`) opens the one snapshot being restored, and goes with its Job;
- with `BEX_DISK_SNAPSHOT_KEYS=workspace`, the S3 credential is the workspace's own, and reaches that workspace's snapshots alone.

`lego/operator/internal/controller/rbac_test.go` and `scripts/disk-snapshot-secret.test.sh` hold the script and the roles to it. Until the steps in _Moving to workspace keys_ have run, a deployment still has the shared S3 credential, and copies earlier versions made, in those namespaces: the residual ADR110 records as R25-14 ([w21/069](../../.pm/w21/blocked/069.md)).

## Prerequisites

- For `provision` and `rotate-s3`, which make the bucket, the IAM users and their keys: Wasabi's root key in `.env` as `WASABI_ROOT_ACCESS_KEY`/`WASABI_ROOT_SECRET_KEY`, or `AWS_ACCESS_KEY_ID`/`AWS_SECRET_ACCESS_KEY` exported in the environment. Not `TF_STATE_ACCESS_KEY`/`TF_STATE_SECRET_KEY`: that is an IAM user's key for Terraform state and `bex-tfstate`, which Wasabi refused `iam:ListPolicies` and `iam:CreatePolicy` (w22/m1174), and the script never reads it ([ADR019](../ADR019-infra-credentials.md)). `install`, `rotate`, `rotate-finish` and `retire-copies` need no Wasabi key of their own.
- `docker`, `jq`, `kubectl` on PATH, with `kubectl` pointing at the target cluster (or set `BEX_KUBE_CONTEXT`).
- The script takes the store's endpoint and region from `TF_STATE_*`; `BEX_DISK_SNAPSHOT_ENDPOINT` and `BEX_DISK_SNAPSHOT_REGION` in its environment override them. The operator and bex-api read theirs from their manifests (`lego/operator/config/manager/manager.yaml` and `lego/operator/config/api/deployment.yaml`), so another store is a change there too.

## Steps

```bash
# 1. Bucket, both IAM users, the age keypair, the two S3 keys in .env, and all
#    three Secrets.
#    Idempotent: re-running keeps an existing bucket, policy, and keypair.
scripts/disk-snapshot-secret.sh provision

# 2. Prove the separation actually holds against the live bucket.
scripts/disk-snapshot-secret.sh verify
```

`verify` asserts what the design depends on, not merely that credentials work:

- the operator can PUT under the prefix;
- bex-api can LIST;
- bex-api **cannot** read, write or delete a snapshot;
- neither identity can reach `bex-tfstate`, asked for at `TF_STATE_ENDPOINT` and `TF_STATE_REGION` when they are set.

A "cannot" passes only when S3 itself refuses the call. A `FAIL` that says "not proven" got no such answer (Docker, the network, a wrong endpoint): fix that and run it again.

Treat any `FAIL` as blocking. A read credential that can delete is worse than no snapshots at all.

Then let Argo apply the manifests (or `kubectl rollout restart deployment/bex-controller-manager deployment/bex-api -n bex-system`). Both read their coordinates from these Secrets with `optional: true`, so the Secrets may land before or after the env is live — whichever arrives second arms the feature.

## Verifying end to end

On a **scratch** service with a **scratch** disk — never a tenant's:

1. Attach a disk, write a known file under its mount path.
2. Confirm the CronJob exists: `kubectl -n <tenant-ns> get cronjob | grep disk-`.
3. Trigger it (`kubectl create job --from=cronjob/...`) and confirm exactly one object lands under `disks/<workspace>/<app>/`.
4. `GET /v1/disks/{diskId}/snapshots` lists it with a 24-hour `snapshotKey`.
5. Mutate the file, restore, and confirm the pre-snapshot content returns while the post-snapshot change is gone. **A restore is irreversible and scales the service down first.**
6. Delete the disk; confirm the purge Job leaves no objects under that prefix.

## Contract details the drill established

These are not obvious from the code and each one failed _late_ the first time — after a snapshot had been taken, or when a Job tried to start. They are now guarded by `scripts/disk-snapshot-secret.test.sh`.

- **The operator's Secret carries `AWS_ACCESS_KEY_ID` / `AWS_SECRET_ACCESS_KEY`**, not `BEX_DISK_SNAPSHOT_*`. The backup Job hands the whole Secret to the AWS SDK via `envFrom`; the wrong names fail at upload with the misleading `no EC2 IMDS role found`.
- **The S3 credential must exist in the App's namespace, and the operator puts it there.** The Job runs beside its App (ADR043 D8). With `BEX_DISK_SNAPSHOT_KEYS=workspace` it is a key minted for that workspace. Otherwise it is a copy of the shared credential in the **apps namespace** (`BEX_APPS_NAMESPACE`, default `default`; the script seeds it), refreshed when that one changes. A new workspace needs no script run either way. A credential that is missing shows as the `SnapshotCredentialUnavailable` disk condition rather than as a scheduled-but-doomed CronJob.
- **The age Secret holds the bare key**, not the file `age-keygen` writes. Its two comment lines make the restore fail with `parse identity: malformed secret key: mixed case` — discovered only when restoring a snapshot that had already been taken.
- **`restoreSnapshot` takes the full object key** — `<workspace>/<app>/<timestamp>.tar.gz.age` — not just the filename. A bare filename is refused by the prefix-confinement check that stops one disk restoring another's snapshot.
- **The restore Job is named per-App.** An unfinished one is left to end, and a request made meanwhile starts after it.
- **A restore can be refused before anything is touched.** When the operator cannot open the snapshot (it is not under the disk's own prefix, it was not written there, it is gone, or no private key in `bex-system` opens it), it creates no Job, leaves the service running and records the request as failed; the snapshot routes answer reason `DiskRestoreRefused`. The operator's log has the cause.
- **A snapshot restores only to the disk it was made from.** Its header names the object it was written as (ADR082 D5), so a copy under another prefix or another name is refused. To get files out of a snapshot for anything else, decrypt it yourself with the `age` CLI, on a machine that may hold the private key:

  ```bash
  (umask 077 && kubectl -n bex-system get secret bex-disk-snapshot-age -o jsonpath='{.data.private}' | base64 -d >disk-age.key)
  age -d -i disk-age.key <snapshot>.tar.gz.age | tar -xzf - -C <an empty directory>
  rm disk-age.key
  ```

The first **production** arming (w2/m86, 2026-09-02 — everything above came from the CAPD drill, whose `local-path` volumes are 777 hostPath directories) added four more, each also invisible until it failed late:

- **A first-ever `provision` used to die between minting and persisting the IAM keys.** The age-keypair probe (`kubectl get secret | jq`) exits non-zero on a cluster that has never held the Secret, and `set -o pipefail` aborted the whole run there — after Wasabi had shown the new access keys the one time it ever will. Recovery is the script's own message (delete the keys in Wasabi IAM, re-run); the probe now tolerates absence.
- **The operator's copy of `bex-disk-snapshot` must ALSO exist in `bex-system`, carrying `BEX_DISK_SNAPSHOT_AGE_PUBLIC_KEY`.** The manager manifest arms the recipient key through a `secretKeyRef` on that Secret, and the script previously installed it into tenant namespaces only, with the AWS keys only — so on any manifest-armed cluster `DiskSnapshots` never reported configured and **no backup CronJob was ever created**. The script now installs the bex-system copy with all three entries.
- **The snapshot Job must node-publish the claim read-write** (the container's bind stays read-only). A `ReadOnly` claim source becomes a direct `mount -o ro` of the LUKS mapper device, which the kernel refuses (`EBUSY`) while the service's pod holds the same device rw — a running app could never be backed up on the encrypted class.
- **The snapshot/restore container must run as root with `DAC_OVERRIDE`/`CHOWN`/`FOWNER`** (all PSS-baseline-allowed; the operator image itself is `USER 65532`). A real ext4 volume has a root-owned 0700 `lost+found` and tenant files carry arbitrary uids, so a non-root backup dies with `permission denied` on its first object — on **any** class, not just LUKS.

### If your object store is on a private network

Tenant namespaces carry an `allow-internet-egress` policy that permits `0.0.0.0/0` **except** RFC1918 ranges. Wasabi is public so production is unaffected, but a self-hosted MinIO on a private address is unreachable from the backup Job by design (ADR043). Either give the store a publicly-routable address or add an explicit egress allowance for it.

## Moving to workspace keys

Every step is a command a person runs, in this order. The first three put each workspace's own S3 key in its disk Jobs; the rest replace the shared keys and remove their copies. Each command says what it did without printing a key, and `DRY_RUN=1` shows what `provision tenant-policy`, `rotate`, `rotate-finish`, `rotate-s3` and `retire-copies` would do.

1. **Give each workspace its jobs key**: the change-over in ADR050 §3, **Two keys for each workspace**. Its first command publishes the policy that lets a workspace's key into `bex-disk-snapshots`, proves it on the live buckets and names it to the minter; before it, Wasabi refuses every backup made with one.

   ```bash
   scripts/backup-s3-credentials.sh provision tenant-minter
   ```

2. **Turn it on**: set `BEX_DISK_SNAPSHOT_KEYS=workspace` beside `BEX_TENANT_BACKUP_KEYS` in `lego/operator/config/prod/kustomization.yaml`, and ship it. The operator replaces the shared credential in each disk's namespace with the workspace's key, within a minute or two.
3. **Check the next day**: every disk has a snapshot from after the switch, `DiskSnapshotKeyPending` and the snapshot alerts are quiet, and a restore works on a test service.

Go on only after **one more operator release**. An operator from before these keys copies both Secrets out of the apps namespace, so a rollback to one would find nothing there once they are gone.

4. **Rotate the age key**, once every disk's schedule runs an operator image that names the disk in its snapshots (ADR082 D5, 2027-01-01). A snapshot made for the new key has to name its disk, or it never restores. Each schedule runs the operator's own image, so both commands print the same one, and its commit has to contain `bindingStanza` in `lego/operator/internal/disksnapshot/filekey.go`:

   ```bash
   kubectl -n bex-system get deployment bex-controller-manager -o jsonpath='{.spec.template.spec.containers[*].image}{"\n"}'
   kubectl get cronjobs -A -l app.bex.co/component=disk-backup -o jsonpath='{range .items[*]}{.spec.jobTemplate.spec.template.spec.containers[*].image}{"\n"}{end}' | sort | uniq -c
   ```

   `rotate` puts a new private key before the old one in `bex-system/bex-disk-snapshot-age`, installs the new recipient and restarts the operator. Both keys open snapshots until step 7. Do not roll the operator back past that image afterwards. If it stops halfway, run it again: it goes on with the key it made.

   ```bash
   scripts/disk-snapshot-secret.sh rotate
   ```

5. **Delete the copies** outside `bex-system`. A workspace's own key stays. A namespace with a disk Job running is skipped, and so is the S3 credential of the apps namespace while an App with a disk lives there; the command then exits 1, so run it again.

   ```bash
   DRY_RUN=1 scripts/disk-snapshot-secret.sh retire-copies
   scripts/disk-snapshot-secret.sh retire-copies
   ```

6. **Replace the shared S3 key.** `rotate-s3` makes a second one, checks that it writes, installs it in `bex-system` and revokes the old one. It refuses while the operator is not on workspace keys, and while a workspace still holds the old one.

   ```bash
   scripts/disk-snapshot-secret.sh rotate-s3
   ```

7. **Eight days later, drop the old age key.** `rotate-finish` refuses while a snapshot that may need it is left, or while a disk still encrypts to it. It also marks the Secret `app.bex.co/disk-snapshot-binding=required`: from then on the operator restores no snapshot that does not name its disk, for good. A self-hosted cluster that finishes a rotation can therefore no longer restore snapshots from before they did; one that never rotates still can.

   ```bash
   scripts/disk-snapshot-secret.sh rotate-finish
   ```

**The way back.** Until step 5, remove the variable and ship: the operator copies the shared credential over the workspace keys again. After step 5 the apps namespace no longer holds it, so right after shipping, install it there and restart the operator, which gives it to every disk at once:

```bash
scripts/disk-snapshot-secret.sh install
kubectl -n bex-system rollout restart deployment/bex-controller-manager
```

Snapshots need no way back: their place and format are the same in both modes.

## Rotation

Re-running `provision` keeps existing keys: it takes the age recipient from the installed key and refuses an S3 pair in `.env` that was replaced since. `install` refuses an age recipient that is not the newest installed key's.

- **A workspace's own key** is rotated by the operator, as a datastore's is (ADR050 §3).
- **The operator's shared S3 key**: `rotate-s3`. Before disk Jobs use workspace keys, delete the access key in Wasabi IAM, clear the matching `.env` values and re-run `provision` instead; that is also how bex-api's list-only key is rotated.
- **The age key**: `rotate`, then `rotate-finish` once the snapshots made before it have aged past the 7-day retention window. A snapshot can only be opened by the key it was encrypted to, so the old one must stay until then. Steps 4 and 7 of _Moving to workspace keys_ say what has to hold before each, workspace keys or not.

## If it goes wrong

Deleting `bex-system/bex-disk-snapshot` reverts to the fail-closed state: no CronJobs, snapshot routes 503, disks and their data untouched. That is a safe rollback — it stops new snapshots and changes nothing about the volumes themselves.
