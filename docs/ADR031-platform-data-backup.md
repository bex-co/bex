# Platform data-backup policy

**Why this exists:** bex has seven platform stores plus tenant datastores holding state that is not recoverable from git alone: etcd, OpenBao, the control-plane database, the three auth databases, the log store, tenant Postgres, and managed Key Value. High availability protects a database from a node failure, not correlated storage loss. This document is the consolidated policy and restore runbook — the single place to check when something is on fire.

> Encryption-at-rest and per-store credential scoping for everything below are specified in [ADR050-encrypted-platform-backups.md](ADR050-encrypted-platform-backups.md); it modifies this policy without restating it.

| store | what it holds | backup mechanism | schedule | retention | restore mechanism | last verified |
| --- | --- | --- | --- | --- | --- | --- |
| **etcd** | App/Database/KeyValue CRs (user deployments) | CronJob `kube-system/etcd-backup` → `etcd-snapshots/` in `bex-tfstate` | 03:15 UTC daily | 7 snapshots (rolling) | `scripts/ops/restore-etcd.sh` → local throwaway etcd → sanitized CR manifests | 2026-08-04 (production decrypt + scripted extraction; CI key custody re-proven 2026-08-26 against the shared Tier-A recipient) |
| **OpenBao** | All tenant env-var secrets | CronJob `secrets/openbao-backup` → `openbao-snapshots/` in `bex-tfstate` | 03:45 UTC daily | 7 snapshots (rolling) | `scripts/ops/restore-openbao.sh` → force-restore into a new isolated Raft target | 2026-08-26 (production encrypted-snapshot scripted restore, run `33007385050`) |
| **paid KeyValue** | Tenant Valkey data for every non-Free managed Key Value | Operator-owned `kvbak-<id>` CronJob → `keyvalue/<id>/<RFC3339-UTC>.rdb.gz` in `bex-tfstate` | One stable per-id slot from 03:20–03:39 UTC daily | 7 snapshots (rolling) | `scripts/ops/restore-keyvalue.sh` → fresh PVC, AOF-safe seed/rewrite/restart | 2026-12-31 (production scheduled encrypted-snapshot scripted restore; [drill](#paid-keyvalue-restore-with-the-stores-own-reader--2026-12-31-production)) |
| **tenant Postgres** | Tenant-managed relational data | Barman Cloud plugin → ObjectStore `default/bex-tenant-postgres`, one `serverName` per Database/major + continuous WAL | Daily base backup per backed-up Database; WAL continuous | 30 days of base backups + WAL | `scripts/ops/restore-postgres.sh` → cloned ObjectStore contract and new recovery Cluster | 2026-07-31 (production scripted restore, PostgreSQL 16, w7/m69) |
| **tenant disks** | Persistent service disks ([ADR082](ADR082-persistent-disks.md), paid plans) | Operator-owned `dskbak-<app>` CronJob (one per disk): file-level, encrypted snapshot to the disk-snapshot object store (`scripts/disk-snapshot-secret.sh`) | One stable per-App slot 02:00–02:59 UTC daily | 7 snapshots (`diskBackupRetention`) | `POST /v1/disks/{id}/snapshots/restore` → restore Job wipes and extracts into the volume | never drilled as a store (ADR082 D5 verified the mechanism) |
| **bex-db** | Workspaces, members, audit log, usage, API keys, deploy history | Barman Cloud plugin → ObjectStore `bex-system/bex-db` → `bex-db/` in `bex-tfstate` + continuous WAL | 04:00 UTC daily (full base backup via plugin `ScheduledBackup`); WAL archiving is continuous | 7 days of base backups + WAL (ObjectStore retention) | `scripts/ops/restore-postgres.sh` → new recovery Cluster | 2027-01-02 (production scripted PITR restore, every table's row count equal; [drill](drills/2027-01-02-bex-db-restore.md)) |
| **kratos-db** | User identities, credentials, verification/recovery state | Barman Cloud plugin → ObjectStore `auth/auth-dbs`, server `kratos-db-pg18-r20261218` → `auth-dbs/kratos-db-pg18-r20261218/` + continuous WAL | 04:15 UTC daily base backup; WAL continuous | 7 days of base backups + WAL | `scripts/ops/restore-postgres.sh` → new recovery Cluster | 2026-08-25 (production scripted aggregate restore, verification drill) |
| **hydra-db** | OAuth clients, grants, consent, access/refresh-token state | Barman Cloud plugin → ObjectStore `auth/auth-dbs`, server `hydra-db-pg18-r20261218` → `auth-dbs/hydra-db-pg18-r20261218/` + continuous WAL | 04:30 UTC daily base backup; WAL continuous | 7 days of base backups + WAL | `scripts/ops/restore-postgres.sh`, same parameter shape as Kratos | 2026-07-31 (production backup + WAL verification, w7/m67) |
| **log store** (Loki) | Every workspace's application, request, build and datastore log lines, for the 30 days Scale reads ([ADR010](ADR010-observability.md#durability--retention)) | CronJob `monitoring/loki-backup` → `loki-logs/` in `bex-tfstate`: the files Loki wrote since the last run. Its writer is minted by hand ([setup](#log-store)) | every 2 hours, at 20 past | 30 days, by the age of the lines | `scripts/ops/restore-loki.sh` → a new cluster's running Loki, or a local directory | 2026-12-31 (production's bucket, 76,821 files; [drill](#log-store-restore-from-productions-bucket--2026-12-31)) |
| **openfga-db** | Authorization stores, models, and tuples | Barman Cloud plugin → ObjectStore `auth/auth-dbs`, server `openfga-db-pg18-r20261218` → `auth-dbs/openfga-db-pg18-r20261218/` + continuous WAL | 04:45 UTC daily base backup; WAL continuous | 7 days of base backups + WAL | `scripts/ops/restore-postgres.sh`, same parameter shape as Kratos | 2026-07-31 (production backup + WAL verification, w7/m67) |

The platform stores and paid KeyValue backups use the same Wasabi/Hetzner Object Storage bucket (`bex-tfstate`) under separate store/server prefixes. Credentials come from out-of-band Secrets (never in git), following the same pattern as `etcd-backup-s3` / `openbao-backup-s3`. Free KeyValue instances are deliberately PVC-only and have no off-cluster recovery point.

**Loki's and Prometheus's production volumes are delete-protected at Hetzner** (since 2026-12-29; the claims `monitoring/storage-loki-0` and `monitoring/prometheus-server`). Each store's first backup ran on 2026-12-30, and until then its volume held the only copy. The PersistentVolumes' reclaim policy is `Delete`. The protection refuses a deletion, by hand or with the claim, and nothing else. Lift it before a planned removal with `hcloud volume disable-protection <id> delete`. A new cluster's volumes start without it, so [a rebuild sets it again](runbooks/control-plane-restore.md#8-protect-the-log-and-metrics-volumes).

## Encryption + credential scoping (ADR050)

[ADR050-encrypted-platform-backups.md](ADR050-encrypted-platform-backups.md) adds two orthogonal protections over everything above; both are **opt-in** (unset ⇒ byte-identical to the pre-ADR050 behavior described in this doc), except that production requires Tier A's key:

- **Tier A — client-side `age` encryption** for the three pipelines bex controls directly (etcd, OpenBao, paid KeyValue). Each backup Job gains an `encrypt` step between `compress` and `upload`, age-encrypting to a committed **public** key so the S3 object (`*.gz.age`) is unreadable without the out-of-band private key. Enable per pipeline:
  - etcd / OpenBao / Prometheus (static CronJobs): the `bex-backup-age` ConfigMap (key `AGE_PUBLIC_KEY`) in `kube-system`, `secrets` and `monitoring` respectively. Production's are in Git (`deploy/gitops/overlays/prod/backup-age-key.yaml`), so Argo CD restores them on a rebuild and reverts a `kubectl` edit, and its overlay sets `AGE_REQUIRED`, so without a key the Job fails before the upload. On another cluster, create them; without one the backup is uploaded unencrypted.
  - paid KeyValue (operator-templated Job): set the operator env `BEX_BACKUP_AGE_PUBLIC_KEY`.
  - The private half is `AGE_BACKUP_PRIVATE_KEY` in `.env`/GitHub Actions (custodied like the OpenBao unseal keys); `scripts/ops/restore-*.sh` source it to decrypt. With it set, a backup without the `.age` suffix is still restored, and a warning names the object. OpenBao's Raft snapshot is already encrypted at rest, so its `age` layer is transport-only — a full OpenBao restore chains three secrets in order: reader S3 credential → `AGE_BACKUP_PRIVATE_KEY` → original `BAO_UNSEAL_KEY_1/2/3`.
- **Tier B — provider SSE** (`encryption: AES256`) on the three Barman `ObjectStore` CRs, since bex does not control that upload pipeline. This is explicitly weaker (SSE decrypts transparently on an authenticated `GetObject`), and Barman's own key must read what it wrote to apply retention, so a leaked Postgres backup key reads that one store's backups.
- **Write-only, per-store credentials** replace the shared `TF_STATE_*` key in every backup Secret. `scripts/backup-s3-credentials.sh` (`provision`/`verify`/`revoke-legacy`/`retire-shared`, mirroring `static-s3-credentials.sh`) mints a `<store>-backup-writer` IAM identity (Put/Delete/List, **no** Get but for the Postgres stores) per prefix for the Jobs, and a `<store>-backup-reader` (Get/List) recorded in `.env` and used **only** by the restore scripts. `restore-postgres.sh` gives the recovery Cluster the store's reader when its `BEX_BACKUP_READER_<STORE>_*` lines are exported, and otherwise a copy of the source's own key, which can read. Its plan says which, and it does not read `.env`. Policies live in `infra/wasabi/backup-{writer,readwrite,reader}-policy.json`.

## Barman Cloud plugin

The supported CNPG-I backup path is the [Barman Cloud Plugin](https://cloudnative-pg.io/plugin-barman-cloud/docs/intro/). bex vendors the exact upstream `v0.13.0` installation manifest (SHA-256 pinned in `deploy/gitops/charts/barman-cloud-plugin/README.md`) and installs it beside the CloudNativePG operator in `cnpg-system`; cert-manager supplies the client/server TLS certificates. The plugin controller runs on the platform pool, while its data-plane sidecar follows each CNPG instance pod's existing placement.

Three GitOps-managed `ObjectStore` resources preserve the transport contracts without containing credential bytes:

| ObjectStore | destination | retention | credential reference |
| --- | --- | --- | --- |
| `bex-system/bex-db` | `s3://bex-tfstate/bex-db` | 7d | `bex-system/bex-db-backup-s3` |
| `default/bex-tenant-postgres` | `s3://bex-tfstate/postgres` | 30d | `bex-db-backup-s3` beside the operator's copy of it in each workspace's namespace |
| `auth/auth-dbs` | `s3://bex-tfstate/auth-dbs` | 7d | `auth/auth-dbs-backup-s3` |

All three references require only `AWS_ACCESS_KEY_ID` and `AWS_SECRET_ACCESS_KEY`; those Secrets remain provisioned out of band, and a workspace's by the operator ([ADR050 §3](ADR050-encrypted-platform-backups.md#3-write-only-per-store-credentials-replace-the-shared-tf-state-credential)). Tenant and auth clusters share transport definitions but pass immutable per-database/per-major archive identities as the plugin's `serverName` parameter. This keeps one credential/config surface per retention/custody policy while preserving archive isolation.

New platform database archives use `serverName: <cluster>-pg<major>` (for example, `kratos-db-pg18`). A PostgreSQL major upgrade creates a new system identifier and WAL history, so the upgrade must atomically advance this suffix rather than append incompatible WAL to the old archive identity. `bex-db` retains the older plain `serverName: bex-db` because that production archive predates the convention; changing it without a major upgrade would strand its current PITR history.

**Since the 2026-12-18 rebuild, all four production archives carry the suffix `-r20261218`** (`bex-db-r20261218`, `kratos-db-pg18-r20261218` and so on), because a rebuilt cluster is a new WAL history too. The archives under the names without it end at the rebuild and are kept as evidence, so a restore that names one brings back the data of before it. Read the name from the running Cluster, as the [restore runbook](#bex-db-restore) does, or from its chart in `deploy/gitops/charts/`.

The migration was deliberately staged: the plugin and ObjectStores landed first, then tenant Clusters and `bex-db` switched atomically to `barman-cloud.cloudnative-pg.io`. Fresh backup/PITR/restore drills passed for both paths on 2026-07-28, after which the native implementation and compatibility checks were removed. The three auth Clusters joined the same plugin path on 2026-07-31; all three completed fresh backups and a representative Kratos restore passed. Current manifests, validation, alerts, and runbook examples use only the plugin contract; the 2026-07-14 drill record below retains the former field names solely as historical evidence of what that drill exercised.

![Architecture: in the Hetzner app cluster, the etcd-backup CronJob (03:15 UTC), openbao-backup CronJob (03:45 UTC), paid KeyValue CronJobs (03:20–03:39 UTC), ScheduledBackup bex-db-nightly (04:00 UTC plus continuous WAL) and the auth DB ScheduledBackups (04:15, 04:30 and 04:45 UTC plus continuous WAL) write to the bex-tfstate bucket under etcd-snapshots/, openbao-snapshots/, keyvalue/<id>/, bex-db/ and auth-dbs/; a human operator fetches a snapshot or backup and restores with scripts/ops/restore-*.sh](assets/ADR031-platform-data-backup.svg)

## One-time setup per cluster

Every store's backup key is made by `scripts/backup-s3-credentials.sh provision <store>`, which installs the writer in the cluster and leaves the reader in `.backup-reader-creds.env`: move its lines into `.env` and delete that file. `verify <store>` then proves both. The Terraform state key (`TF_STATE_*`) is not a backup key: Wasabi refuses it every backup, and `scripts/backup-key-docs-validate.sh` fails a document that installs it as one.

`provision` needs a Wasabi key that may administer IAM: the account's root key, or a temporary user's ([ADR019](ADR019-infra-credentials.md#temporary-wasabi-administrator)).

### etcd

See [ADR011-etcd-backup-restore.md](ADR011-etcd-backup-restore.md) §One-time setup. The `etcd-backup-s3` Secret in `kube-system` holds the object-store credentials.

### OpenBao

See [ADR015-openbao-backup-restore.md](ADR015-openbao-backup-restore.md) §One-time setup. The `openbao-backup-s3` Secret in `secrets` holds the object-store credentials.

### bex-db

The same trust boundary as etcd/openbao:

1. **Create the `bex-system/bex-db-backup-s3` Secret**:

   ```sh
   bash scripts/backup-s3-credentials.sh provision bex-db   # then move the reader's lines into .env
   bash scripts/backup-s3-credentials.sh verify bex-db
   ```

2. **Verify WAL archiving has started** (CNPG starts archiving immediately once the Secret exists and the cluster reaches `Ready`):

   ```sh
   kubectl -n bex-system exec bex-db-1 -- psql -U postgres -c "SELECT * FROM pg_stat_archiver;"
   # last_archived_wal should be non-null and last_archived_time recent
   ```

3. **Trigger an on-demand full base backup** (optional — the ScheduledBackup fires at 04:00 UTC; trigger now to confirm end-to-end):

   ```sh
   kubectl -n bex-system apply -f - <<'EOF'
   apiVersion: postgresql.cnpg.io/v1
   kind: Backup
   metadata:
     name: bex-db-initial
     namespace: bex-system
   spec:
     method: plugin
     pluginConfiguration:
       name: barman-cloud.cloudnative-pg.io
     cluster:
       name: bex-db
   EOF
   kubectl -n bex-system get backup bex-db-initial -w
   # phase → completed
   ```

4. **Confirm the backup artifact landed in object storage**:

   ```sh
   . scripts/ops/lib/env-file.sh && bex_load_env ./.env
   # Barman nests artifacts under <destinationPath>/<serverName>/ (serverName = cluster name "bex-db")
   AWS_ACCESS_KEY_ID="$BEX_BACKUP_READER_BEX_DB_ACCESS_KEY_ID" AWS_SECRET_ACCESS_KEY="$BEX_BACKUP_READER_BEX_DB_SECRET_ACCESS_KEY" \
     aws --endpoint-url "$TF_STATE_ENDPOINT" s3 ls "s3://$TF_STATE_BUCKET/bex-db/bex-db/" --recursive | head -10
   # Expect: base/YYYYMMDDTHHMMSS/backup.info, base/.../data.tar.gz, wals/.../*.gz
   ```

**Note on `endpointURL`:** `deploy/gitops/charts/barman-cloud-objectstores/bex-db.yaml` has `endpointURL: https://s3.eu-central-2.wasabisys.com`. Update the ObjectStore to match `$TF_STATE_ENDPOINT` if the cluster uses a different provider (Hetzner: `https://fsn1.your-objectstorage.com`).

### Auth databases

The shared `auth/auth-dbs` ObjectStore references one out-of-band Secret, `auth/auth-dbs-backup-s3`:

```sh
bash scripts/backup-s3-credentials.sh provision auth-dbs   # then move the reader's lines into .env
bash scripts/backup-s3-credentials.sh verify auth-dbs
```

After Argo syncs `barman-cloud-objectstores` and `auth-dbs`, verify all three Clusters report `ContinuousArchiving=True` and each nightly schedule exists:

```sh
kubectl -n auth get cluster kratos-db hydra-db openfga-db
kubectl -n auth get scheduledbackup kratos-db-nightly hydra-db-nightly openfga-db-nightly
kubectl -n auth get backup
```

Artifacts live under `s3://bex-tfstate/auth-dbs/<cluster>-pg<major>/{base,wals}/`. The production clusters were PostgreSQL 18 when this policy shipped, so the server names were `kratos-db-pg18`, `hydra-db-pg18`, and `openfga-db-pg18`; since the 2026-12-18 rebuild each ends in `-r20261218`.

### Paid KeyValue

The production operator config sets the non-secret `BEX_KV_BACKUP_DESTINATION=s3://bex-tfstate/keyvalue`, Wasabi endpoint, and Secret name `bex-kv-backup-s3`. There the operator gives each workspace its own writer, so `provision keyvalue` installs nothing and only the reader is yours to make ([ADR050 §3](ADR050-encrypted-platform-backups.md#3-write-only-per-store-credentials-replace-the-shared-tf-state-credential), **Retiring the two shared keys**). On a cluster without workspace keys, provision the writer in the apps namespace too. No command prints a key:

```sh
bash scripts/backup-s3-credentials.sh provision keyvalue          # the writer alone, where workspaces share one
bash scripts/backup-s3-credentials.sh provision-reader keyvalue   # then move its lines into .env
bash scripts/backup-s3-credentials.sh verify keyvalue
```

All three settings are required. With any unset, the operator adds no backup CronJob or finalizer to new KeyValue resources. With the contract complete, every non-Free instance gets `kvbak-<id>`; Free receives none. Verify names and schedules without reading either Secret value:

```sh
kubectl get cronjob -A -l app.bex.co/component=keyvalue-backup
```

### Log store

`loki-backup` needs the Secret `monitoring/loki-backup-s3`, and the age public key in `monitoring/bex-backup-age`, which production has in Git. Unlike the other backups it never uploads unencrypted: these are customers' log lines, so without the key its Job fails.

```sh
bash scripts/backup-s3-credentials.sh provision loki   # then move the reader's lines into .env
bash scripts/backup-s3-credentials.sh verify loki
kubectl -n monitoring create job --from=cronjob/loki-backup loki-backup-first
```

Production's keys were made on 2026-12-30, and its CronJob was suspended until then. The first run there took 9 minutes 17 seconds: 70,273 files in 291 objects, 1.00 GB, every one encrypted. On a cluster without the Secret every run fails, and `BackupCronJobStale` fires 26 hours after the CronJob was created.

**How a run works.** `pack.py` in the chart says it in full. In short:

- **What it takes.** Loki never changes a file under its name: a chunk is named after its stream, its times and its checksum, and an index file after when it was made. So a run takes the files written since the last run that finished, about 445 chunks and 7 MB, and packs them by the hour of their newest line, because nine in ten are under 20 KB.
- **Why a copy taken while Loki writes can be read.** Loki writes a chunk before the index file that names it, and Loki's search passes over a chunk it does not find. A chunk written in the last minute waits for the next run, because Loki writes in place. An index file does not wait, since the one it replaced is gone; its own checksum shows whether it is whole.
- **When an object goes.** When its hour began 30 days ago, whichever cluster wrote it. Loki removes a chunk two hours after its newest line is 30 days old, so no line stays in the bucket longer than in Loki.
- **What it asks of the node.** The pack step may use one CPU and 256 MiB beside Loki. A first run over a 30-day store (160,030 files, 2.4 GB, 720 objects) took it 75 seconds in a local container with those limits. One run stages at most 4 GiB on the node's disk, which had 34 GB free on 2026-12-28, and a larger backlog takes more runs.

## Restore runbooks

The four `scripts/ops/restore-*.sh` programs are the executable recovery truth; the prose here explains why each step exists. They share one contract:

- `DRY_RUN=1` may read the backup inventory, download and integrity-check a snapshot, inspect a local throwaway, and render the intended Kubernetes objects, but it never mutates Kubernetes or object storage.
- Kubernetes recovery targets must be new namespaces named `restore-*`. A real run requires `--confirm <that-exact-namespace>`; teardown verifies the namespace carries `bex.co/restore-target=true` before deleting it and waits for its absence.
- No script has an in-place/live restore mode, except the [log store's](#log-store-restore), which adds files to a running Loki and replaces none. Production cutover is a separate, human-reviewed incident step after the recovered target is verified.
- Credential values come from environment, gitignored `.env`, or copied Secret streams; they never appear in output or argv. Verification query/path/key results are suppressed.
- A script change must re-earn a live drill record. CI supplies the complementary hermetic gate: ShellCheck plus PATH-shimmed `DRY_RUN`, corrupt-input, latest-selection, and bad-parameter tests.

ADR031 already owns the platform data-protection topic, so w7/m69 amended this ADR instead of creating a duplicate restore ADR. The all-store production evidence is [the 2026-07-31 scripted restore drill](drills/2026-07-31-scripted-restore-e2e.md).

Recovery remains deliberately human-initiated—there is no automatic disaster failover or cutover—but it is no longer prose-transcribed. Snapshot selection, integrity checks, isolated target construction, data verification, and teardown are committed and tested code.

### etcd restore

Run ADR011 Path A through the script. The default is read-only against S3 and uses only an ephemeral local Docker etcd; persisting manifests is explicit. Applying them requires a separately provisioned kube context whose name begins `restore-` and a second confirmation token:

```sh
DRY_RUN=1 scripts/ops/restore-etcd.sh
scripts/ops/restore-etcd.sh --output-dir /secure/recovered-crs
# After reviewing the files and provisioning a fresh cluster/context:
scripts/ops/restore-etcd.sh --apply-dir /secure/recovered-crs \
  --target-context restore-new-cluster --confirm APPLY-restore-new-cluster
```

See [ADR011-etcd-backup-restore.md](ADR011-etcd-backup-restore.md) §Restore for why selective CR re-apply is preferred over full node-state recovery. ADR011 Path B remains an unscripted, node-identity-dependent emergency procedure.

A re-applied CR gets a fresh `metadata.creationTimestamp`: the script has to drop the field, because the API server sets it. No customer-facing time reads it. A service's, Postgres's or Key Value's `createdAt`, its `createdBefore`/`createdAfter` filters, the floor of its `updatedAt`, a free database's 30-day clock and the usage meters' expected start all come from `core.CreatedAt`, the earlier of the CR's creation and the second its public id (`srv-`, `crn-`, `dpg-`, `red-`) was minted. So a restored resource keeps the creation time Render would show (w8-routine/467). Its `updatedAt` is the `app.bex.co/updated-at` annotation, which a re-applied manifest carries. An App the store projector creates again from its `apps` row, as the 2026-12-18 rebuild did, has no manifest: it takes the row's last change, or its newest deploy when that is later (w34-routine/584). That can be earlier than the time it read before the restore, when its last change was one the row does not hold, such as a verified domain. The free databases the 2026-12-18 rebuild re-created keep the expiry they read after it ([ADR009 § Free-plan expiry](ADR009-postgresql-management.md#free-plan-expiry-w8-routinem126)).

### OpenBao restore

OpenBao's original Shamir keys live only in the masked GitHub secrets, so production uses the manual workflow; local/custodied-key operators can invoke the same script directly:

```sh
gh workflow run openbao-restore-drill.yml \
  -f target_namespace=restore-bao-incident \
  -f confirm=restore-bao-incident

# Equivalent direct preview/run when the four BAO_* values are in env/.env:
DRY_RUN=1 scripts/ops/restore-openbao.sh \
  --target-namespace restore-bao-incident --verify-path tenants/data/<known-path>
scripts/ops/restore-openbao.sh \
  --target-namespace restore-bao-incident --verify-path tenants/data/<known-path> \
  --confirm restore-bao-incident --teardown-on-success
```

The script creates a new one-member Raft target, initializes only that target, uses the target token for `snapshot-force`, restarts, unseals with the **original** keys, verifies a known `tenants/` path without printing it, and optionally tears down. It rejects `--live`/same-instance requests. See [ADR015](ADR015-openbao-backup-restore.md) for the master-key explanation.

### bex-db restore

CNPG recovery for `bex-db`, tenant Databases, and auth databases is one parameterized script. It clones the source ObjectStore into a new namespace, with the store's reader when that is exported and otherwise a copy of the source's own key (the plan's `archive key:` line says which), creates a one-instance recovery Cluster without a backup/WAL-writer plugin, waits for Ready, runs a suppressed verification query, and optionally tears down:

```sh
# The archive the running Cluster writes to. An older name is an older archive.
server_name="$(kubectl -n bex-system get clusters.postgresql.cnpg.io bex-db \
  -o jsonpath='{.spec.plugins[0].parameters.serverName}')"

DRY_RUN=1 scripts/ops/restore-postgres.sh \
  --source-namespace bex-system --source-cluster bex-db \
  --object-store bex-db --server-name "$server_name" \
  --target-namespace restore-pg-bex-db \
  --database bex --query 'SELECT count(*) FROM schema_migrations' --expect 1

scripts/ops/restore-postgres.sh \
  --source-namespace bex-system --source-cluster bex-db \
  --object-store bex-db --server-name "$server_name" \
  --target-namespace restore-pg-bex-db \
  --database bex --query '<known-row count query>' --expect 1 \
  --confirm restore-pg-bex-db --teardown-on-success
```

Add `--target-time <RFC3339>` for PITR; the script renders CNPG's `bootstrap.recovery.recoveryTarget.targetTime`. Never put personal data in the query or drill record. For a full cutover after verification, deliberately update the GitOps Cluster/connection Secret to the recovered authority; the restore script never performs cutover. Do the cutover with [the control-plane restore runbook](runbooks/control-plane-restore.md) (w10/m778): it pauses bex-api's prunes first, deletes again in the recovered database what was deleted after the restore point, and walks every service and workspace created after it, which bex-api keeps running and alerts on instead of deleting. It also chooses where billing resumes, because the recovered database has forgotten which usage Stripe already holds (step 6, w9-routine/165).

### Auth database restore

Use the same script with `--source-namespace auth`, `--object-store auth-dbs`, and the server name the running Cluster archives under:

```sh
server_name="$(kubectl -n auth get clusters.postgresql.cnpg.io kratos-db \
  -o jsonpath='{.spec.plugins[0].parameters.serverName}')"

scripts/ops/restore-postgres.sh \
  --source-namespace auth --source-cluster kratos-db \
  --object-store auth-dbs --server-name "$server_name" \
  --target-namespace restore-pg-kratos \
  --database kratos --query 'SELECT count(*) FROM identities' --expect <captured-count> \
  --confirm restore-pg-kratos --teardown-on-success
```

The same shape covers Hydra and OpenFGA. It deliberately omits a backup plugin on the recovery Cluster, so the throwaway cannot write to the source archive identity.

### KeyValue restore

The KeyValue script selects the lexicographically newest RFC3339 RDB by default, checks gzip plus `valkey-check-rdb`, requires a new PVC, refuses surviving AOF paths, boots with AOF off, verifies a known key, enables/rewrites AOF, rolls the target, and verifies again:

```sh
DRY_RUN=1 scripts/ops/restore-keyvalue.sh \
  --id red-<id> --target-namespace restore-kv-incident \
  --verify-key '<known-key>' --expect '<known-value>'

scripts/ops/restore-keyvalue.sh \
  --id red-<id> --target-namespace restore-kv-incident \
  --verify-key '<known-key>' --expect '<known-value>' \
  --confirm restore-kv-incident --teardown-on-success
```

KeyValue backups are snapshots, not PITR. Valkey prefers an existing AOF over `dump.rdb`; the script's fresh-volume rule is therefore a safety invariant, not cleanup advice. [ADR021](ADR021-keyvalue-management.md) owns the mechanism details.

### Log store restore

A new cluster's Loki starts at once and takes in new lines, so the restore adds the old files beside them, through a pod on Loki's node:

```sh
scripts/ops/restore-loki.sh --pod monitoring/loki-0   # into a cluster's running Loki, which it restarts
scripts/ops/restore-loki.sh /tmp/loki-drill           # into a directory, for a throwaway Loki
```

It needs the reader's lines in `.env` and `AGE_BACKUP_PRIVATE_KEY`. It replaces and deletes nothing in the target, so a run that was cut off can be run again. It names every object it could not restore and then exits 1. The step in a rebuild is [control-plane-restore.md § 7](runbooks/control-plane-restore.md#7-logs-put-the-last-30-days-back).

> **CNPG 1.31+ readiness:** PASS. The active Clusters, ScheduledBackups, on-demand Backup example, and recovery examples use the Barman Cloud plugin. The 2026-07-28 production drill restored tenant and control-plane data at explicit PITR targets, and the 2026-07-31 production drill restored Kratos from its new auth archive. The historical 2026-07-14 drill below used CNPG's former fields; do not copy that record as a current manifest.

## Drill records

### bex-db restore — 2027-01-02 (production)

`restore-postgres.sh` recovered `bex-db` to a chosen second in a throwaway namespace, after the script's 2026-12-31 change. All 178 tables held as many rows as the source did at that second, 2,431,645 together. The recovery Cluster was Ready in 3 minutes 37 seconds, and the teardown took 19 seconds. The drill also found that this document still named the archives of before the 2026-12-18 rebuild. See [2027-01-02-bex-db-restore.md](drills/2027-01-02-bex-db-restore.md).

### Paid KeyValue restore with the store's own reader — 2026-12-31 (production)

The first Key Value restore since the 2026-12-18 rebuild, and the first that reads with `bex-backup-reader-keyvalue` instead of the shared `TF_STATE_*` key, which can no longer read any backup. It ran `restore-keyvalue.sh` on an operator's machine with that checkout's `.env`, not the workflow.

- **Source.** The scheduled snapshot of 03:37:35Z that day, `.rdb.gz.age`, of `red-dbpf5q5me2kc73f2l0og` in `bex-canary`. The live store held a marker key already.
- **Result.** The snapshot was decrypted and checksum-validated, and the marker read back with AOF off and again after the AOF rewrite and restart. That took 65 seconds. `restore-kv-20261230` was deleted, and the source stayed `Ready`.
- **Every reader works.** `scripts/backup-s3-credentials.sh verify` passed for `etcd`, `openbao`, `keyvalue`, `bex-db`, `auth-dbs`, `prometheus` and `loki` the same day, writer and reader: 19 checks each.

### Metrics store restore from production's bucket — 2026-12-31 (w7/m1096)

`restore-prometheus.sh` put production's blocks into an empty directory on an operator's machine, with the store's reader and `AGE_BACKUP_PRIVATE_KEY`. Production's Prometheus image (v3.13.5) then started on that directory with no scrape target.

- **Restore.** 16 blocks, none failed, in 12 minutes 35 seconds over that machine's own connection: 14 GB on disk. The bucket's 17th object ended more than 30 days before, so the script left it out. The server was ready 5 seconds after it started, with 16 blocks loaded.
- **How far back.** `prometheus_tsdb_lowest_timestamp_seconds` was 1796061600 (2026-11-30T18:00:00Z), the oldest block's `minTime` to the second, and the same as production's.
- **Same samples.** At 12 moments from 2026-11-30 to 2026-12-30, `count(container_cpu_usage_seconds_total)` and `sum(container_memory_working_set_bytes)` answered the same in both. So did a count of every series at one of them, 120,409.

The directory was deleted afterwards: it holds every workspace's metrics.

### Log store restore from production's bucket — 2026-12-31

`restore-loki.sh` put production's backup into an empty directory on an operator's machine, with the store's reader and `AGE_BACKUP_PRIVATE_KEY`. Production's Loki image (3.6.7) and configuration then started on that directory, with retention off, and answered beside production's own.

- **Restore.** 76,821 files from 320 objects, none failed, in 3 minutes 20 seconds: 1.3 GB on disk. Loki was ready 17 seconds after it started.
- **Same lines.** Twelve hours picked between 2026-12-18 and 2026-12-29 held the same number of lines in both, 712,552 together. In a minute after each of them, every line, its time and its labels were the same by hash.
- **What was missing.** The hour from 02:00Z to 03:00Z on the day of the drill held 202,332 of production's 203,046 lines. The rest had not reached the bucket yet, within the 4.5 hours below.
- **Not covered.** `--pod` into a running Loki, which the 2026-12-28 drill did, and lines from before 2026-12-18, which production does not have either.

The files hold customers' log lines, so the directory was deleted as soon as the two had been compared.

### Log store restore — 2026-12-28 (local cluster)

A private kind cluster ran production's Loki chart (3.6.7) and values, with shorter flush and compaction times, and the backup CronJob itself against MinIO holding the two Wasabi policies.

- **Backup.** The first run copied 244 files in 8 objects, the second none, the third the 60 that were new. The writer could not read an object back.
- **Restore.** 12,120 lines in five batches, from 150 hours to 36 minutes old, were read and hashed with their streams and times. Loki's claim was deleted, and every range answered nothing. `restore-loki.sh --pod` put 430 files back in a few seconds, and every range answered the same lines as before. In another round, lines the new store had taken in before the restore stayed.
- **Loki has to be restarted.** A Loki that was running during the restore still answered nothing for the old days minutes later, so the script restarts it.
- **Not covered:** production's own bucket, and `AGE_BACKUP_PRIVATE_KEY`. The 2026-12-31 drill above covers both.

### Paid KeyValue protection restored — 2026-08-26 through 2026-09-01 (w8-routine/m30, production)

The `0644` ciphertext fix, migration-delete backup-preservation annotation, deliverable Alertmanager receiver, and OpenBao workflow decrypt-key fix shipped in `4fa97ce0`. A later successful descendant deployment rolled the production operator; both surviving paid-KeyValue CronJobs reference a rolled descendant containing that encrypt-stage fix.

OpenBao workflow run `33007385050` (2026-08-26) minted a fresh encrypted snapshot, decrypted it with the CI-custodied Tier-A key, force-restored and unsealed an isolated Raft target, verified the marker, removed the target namespace and live marker, and finished with the source StatefulSet 3/3. The 2026-08-25 recipient comparison had already proved etcd, OpenBao, and KeyValue encrypt to the same public recipient, so this also re-proved custody of the private half used by etcd; etcd's last full decrypt-and-extract restore remains the 2026-08-04 run.

By 2026-09-01 both paid KeyValues still in the estate had four consecutive scheduled successes (2026-08-29 through 2026-09-01), exactly seven retained `.rdb.gz.age` objects each, and no firing `BackupCronJobStale`. The third instance present during the incident was normally deleted after successful runs on 2026-08-28 and 2026-08-29; its CronJob and backup prefix were correctly purged, so it no longer belongs to the live paid estate. Provider telemetry also showed four 2026-08-31 `PlatformDatabaseBackupStale` notifications delivered to the operator inbox, proving the shared critical-alert route reaches a human-visible mailbox.

For the restore re-drill, a non-sensitive marker was written before the scheduled 2026-09-01 run. CronJob-owned Job `kvbak-red-da4086iii7bs73drbqh0-29803898` completed at `03:41:57Z` and uploaded `2026-09-01T03:39:20Z.rdb.gz.age`. CI-custodied workflow run `33467191581` selected that object, passed the dry run, decrypted and checksum-validated it, verified the marker with `aof_enabled:0`, enabled and rewrote AOF, restarted and verified it with `aof_enabled:1`, and deleted `restore-kv-m30-20260901`. The source marker was then removed and both production KeyValues remained `Ready`. See the [verification record](drills/2026-08-25-backup-verification.md#follow-up-resolution--2026-08-26-to-2026-09-01).

### Backup verification + KeyValue backup incident — 2026-08-25 (production)

A full-estate verification (hermetic gates, freshness, `DRY_RUN=1` sweep, live `bex-db` + Kratos scripted restores with teardown) passed for the CNPG estate, etcd, and OpenBao backup freshness — and found **paid KeyValue protection broken**: the 2026-08-21/22 namespace cutover's CR deletes purged the shared per-id prefixes (destroying all pre-cutover recovery points), and w7/m85's `/backup-encrypt` wrote `0600` ciphertext the capability-dropped upload stage cannot read, failing every scheduled kvbak Job from 2026-08-23. `BackupCronJobStale` fired correctly but went unactioned for 2 days. Fresh recovery points were minted same-session for all three instances via corrected one-off Jobs; the completed follow-up is [w8-routine/m30](../.pm/w8-routine/done/m30/README.md). See [2026-08-25-backup-verification.md](drills/2026-08-25-backup-verification.md).

### ADR050 Tier A encryption enable + restore — 2026-08-04 (w5/m63, production)

Enabled [ADR050](ADR050-encrypted-platform-backups.md) Tier A age encryption for etcd + OpenBao in prod (out-of-band `bex-backup-age` ConfigMap; private key in `.env`/CI). Manual `etcd-backup` and `openbao-backup` runs both completed on the prod nodes — the `encrypt` step (`apk add age` + `age -r`) exited 0 — and uploaded `etcd-…​.db.gz.age` / `openbao-…​.snap.gz.age`. A real `scripts/ops/restore-etcd.sh` run then fetched the fresh `.age` object from Wasabi, decrypted it with the out-of-band private key, passed `etcdutl` status, restored into a throwaway etcd, and extracted 9 CRs (7 App, 1 Database, 1 KeyValue). Tier B SSE (`encryption: AES256`) confirmed live on all three `ObjectStore`s with backups still `completed`. KV encrypt step reconciled into the live `kvbak` CronJob. The pre-existing snapshot-connectivity issue is **closed** ([`.pm/w5/done/039.md`](../.pm/w5/done/039.md)): nightly `kvbak-red-…` Jobs have succeeded since 2026-08-17. The write-only per-store credential rotation (§3) remains built-but-not-enabled.

### Scripted all-store restore — 2026-07-31 (w7/m69, production)

Fresh backups and `scripts/ops/restore-*.sh` passed for etcd, OpenBao, `bex-db`, a PostgreSQL 16 tenant Database, Kratos, and a paid Valkey 8 KeyValue. Marker-based freshness passed for `bex-db`, tenant Postgres, OpenBao, and KeyValue; auth verification used only an aggregate count. Every recovery target was new, every target/source drill resource was removed, the tenant Postgres and KeyValue object prefixes were empty after source finalization, and the platform ended healthy. See [2026-07-31-scripted-restore-e2e.md](drills/2026-07-31-scripted-restore-e2e.md).

### Paid KeyValue backup, AOF-aware restore, and delete purge — 2026-07-31 (w7/m68, production)

A paid throwaway KeyValue captured a marker through eight manually triggered CronJob runs. The eighth run deleted exactly the oldest object, the bucket retained the newest seven, and the newest RDB passed Valkey checksum validation. A fresh-PVC restore loaded the marker with AOF disabled for the seed; after AOF was enabled and rewritten, the marker survived a workload restart. Deleting the source removed its CronJob, backup/purge Jobs and Pods, StatefulSet, PVC/PV, Secrets, and complete `keyvalue/<id>/` prefix. See [2026-07-31-keyvalue-restore.md](drills/2026-07-31-keyvalue-restore.md).

### Auth database Barman Cloud restore — 2026-07-31 (w7/m67, production)

All three auth clusters completed plugin base backups and continuously archived WAL under unique `*-pg18` server names. `kratos-db` restored from the bucket alone into a new one-instance Cluster in 62 seconds; a known identity was present exactly once, 35 total identities were present, and all throwaway compute/storage resources were deleted. Kratos, Hydra, OpenFGA, and all three source clusters stayed fully Ready. See [2026-07-31-auth-dbs-restore.md](drills/2026-07-31-auth-dbs-restore.md).

### Barman Cloud plugin PITR — 2026-07-28 (w1/m56, production)

Fresh plugin backups and explicit point-in-time restores passed for both a disposable tenant Database and `bex-db`. Each new restore contained a pre-target marker and excluded a later marker; the `bex-db` restore also retained the expected control-plane schema and row counts. Sources stayed healthy and all throwaway compute/storage resources were removed. See the credential-free evidence record: [2026-07-28-barman-plugin-pitr.md](drills/2026-07-28-barman-plugin-pitr.md).

### etcd restore — 2026-07-14 (w7/m29, CAPD 2-node mock cluster)

**Date:** 2026-07-14 · **Environment:** CAPI CAPD cluster (2 nodes: 1 control-plane + 1 worker, kindest/node:v1.36.1, kubeadm etcd 3.6.8-0) · **Duration:** ~8 min · **Outcome:** ✅ pass

**Steps executed:**

1. Applied test App CR (`drill-test-app`, label `bex.co/drill: w7-m29-2026-07-14`) to the CAPD cluster.
2. Took an etcd snapshot using `registry.k8s.io/etcd:3.6.8-0` reaching etcd via the control-plane container's IP (192.168.158.4:2379) with TLS certs copied from the node. Snapshot: 5.4 MB uncompressed, 550 KB gzipped.
3. Ran `etcdutl snapshot restore` (same image) → started throwaway `etcd` container from the restored data dir.
4. Ran `etcdctl get /registry/app.bex.co/apps/default/drill-test-app --print-value-only | jq ...` — the App CR including the drill label was present and the `jq` pipeline produced clean JSON ready for `kubectl apply`.
5. Cleaned up.

**Deviations from runbook (corrected in [ADR011](ADR011-etcd-backup-restore.md)):**

- _Image version_: The CronJob pinned `registry.k8s.io/etcd:3.5.15-0` but the CAPD cluster runs `3.6.8-0`. More critically, `etcdutl` (required for `snapshot restore`) is **not** in `3.5.15-0` — only in `3.6.x+`. Runbook updated to use the cluster's actual image. CronJob image pinned to `3.6.8-0`.
- _CAPD vs prod_: On prod, the CronJob runs on the node itself via `hostNetwork` + `hostPath` certs. On CAPD (Docker-in-Docker), etcd is in a container, so the snapshot was taken by reaching the container IP directly. This difference is CAPD-specific; prod is unaffected.
- _`etcdctl` path_: In the `registry.k8s.io/etcd` image, `etcdctl` and `etcd` are at `/usr/local/bin/` — must use `--entrypoint /usr/local/bin/etcdutl` (or `etcd`) with `docker run` since the default entrypoint doesn't resolve them from PATH in `docker run --rm image <cmd>` without explicit entrypoint.

**`jq` pipeline:** Works exactly as documented — `--print-value-only` output IS valid JSON in etcd 3.6.x.

---

### OpenBao restore — 2026-07-14 (w7/m29, local Docker containers)

**Date:** 2026-07-14 · **Environment:** Two local `openbao/openbao:2.5.5` Docker containers (source + fresh restore target) · **Duration:** ~12 min · **Outcome:** ✅ pass (fresh-node path)

**Steps executed:**

1. Started "source" OpenBao container; initialized (1 unseal key, 1 threshold for simplicity); enabled KV v2 at `tenants/`; wrote test secret `tenants/default/drill-test-app/DATABASE_URL` with `drill_marker: w7-m29-2026-07-14`.
2. Took a Raft snapshot via `bao operator raft snapshot save` using root token.
3. Started a FRESH "restore" OpenBao container (different master key after its own init + unseal).
4. Ran `bao operator raft snapshot restore <snap>` → **FAILED** with `could not verify hash file... use the snapshot-force API to bypass`.
5. Ran `bao operator raft snapshot restore -force <snap>` with the FRESH instance's root token → success (no output = success for this command).
6. Restarted the container so Raft reloads from the restored log.
7. Unsealed with the ORIGINAL unseal key → instance came up active.
8. Read `tenants/default/drill-test-app/DATABASE_URL` with the ORIGINAL root token → `drill_marker: w7-m29-2026-07-14` and `value: postgres://drilltest:secret@db:5432/bex` confirmed present.

**Deviations from runbook (corrected in [ADR015](ADR015-openbao-backup-restore.md)):**

- _`--force` flag required for fresh-node restore_: The existing runbook step 3 (`bao operator raft snapshot restore <snap>`) works ONLY when restoring to the same running instance (same master key). For a fresh node (new init, different master key), `--force` is mandatory. The "from-scratch rebuild" section was ambiguous; it now has an explicit fresh-node path.
- _Restart required after force restore_: After `snapshot restore -force`, the Raft state isn't reloaded until the process restarts. The runbook omitted this step.
- _Unseal key confusion_: After force restore + restart, unseal with the ORIGINAL `.env` keys (the restored master key). The fresh instance's keys no longer work. Documented explicitly.
- _Secret path_: The planned drill steps said `bao kv get secret/<some-path>` but the actual production path mount is `tenants/` (KV v2 at `tenants/`). Corrected in the drill record.
- _`bao-init.sh` warning_: The from-scratch note previously suggested running `bao-init.sh` first; doing so would generate NEW keys and make the old snapshot unrestorable. Clarified: do NOT run `bao-init.sh` before a fresh-node restore.

---

### bex-db restore — 2026-07-14 (w7/m29, kind cluster + CNPG + minio)

**Date:** 2026-07-14 · **Environment:** Single-node kind cluster (kindest/node:v1.36.1), CNPG 1.30.0, local minio as S3 target · **Duration:** ~18 min · **Outcome:** ✅ pass

**Steps executed:**

1. Deployed CNPG 1.30.0 on a fresh kind cluster + minio (S3 target at `http://192.168.158.8:9000`).
2. Created `bex-drill/bex-db` CNPG Cluster with `spec.backup.barmanObjectStore` pointing to `s3://bex-tfstate/bex-db` on minio.
3. Verified WAL archiving started (`last_archived_wal: 000000010000000000000001`, `last_archived_time` non-null).
4. Created test schema: `CREATE TABLE workspaces (id UUID PRIMARY KEY ..., name TEXT ...)` + inserted `('drill-workspace-w7m29')` → recorded UUID `f8b8e049-0201-4580-ac0e-6f128541db0d`.
5. Triggered on-demand `Backup` CR → phase `completed` in ~10 s. Artifacts in minio: `bex-db/bex-db/base/20260714T230242/` + WAL segments under `bex-db/bex-db/wals/`.
6. Applied `bex-db-recover` Cluster with `bootstrap.recovery.source: bex-db` + `externalClusters` barman reference → phase `Cluster in healthy state` in ~40 s.
7. Verified: `SELECT id, name FROM workspaces WHERE id = 'f8b8e049-...';` → row present in the recovered cluster.
8. Deleted recovery cluster + kind cluster.

**Deviations from runbook (corrected below):**

- _Object storage path_: The runbook says to look for `.catalog.json` at `s3://$TF_STATE_BUCKET/bex-db/`. Actual barman structure has the server name as an extra subdirectory: `s3://bex-tfstate/bex-db/bex-db/`. Artifacts are `base/YYYYMMDDTHHMMSS/backup.info` (not `.catalog.json`) and WAL segments under `wals/` (not `data/wal/`).
- _psql authentication_: The runbook uses `psql -U bex -d bex` inside the pod, but peer authentication is not configured for the `bex` role within the pod's Unix socket. Use `psql -U postgres -d bex` (superuser) instead.
- _nodeSelector/tolerations_: The recovery YAML includes `bex.co/pool: platform` selectors. On the mock cluster these nodes don't exist and would prevent scheduling. Omit for drills; keep for prod.
- _CNPG 1.30.0 deprecation warning_: Both `spec.backup.barmanObjectStore` and `spec.externalClusters[*].barmanObjectStore` emit a deprecation warning in CNPG 1.30.0: "Native support for Barman Cloud backups and recovery is deprecated and will be completely removed in CloudNativePG 1.31.0." Migration to the Barman Cloud Plugin is required before upgrading CNPG to 1.31+.

## Alerting

- **`BackupCronJobStale`** (prometheus.yaml `bex` group): fires if active `etcd-backup`, `openbao-backup`, `loki-backup`, `kvbak-*`, or `dskbak-*` (tenant disks, added by w3-routine/m174) CronJobs have no success in >26h, including never-successful CronJobs older than 26h. Suspended CronJobs are excluded, such as a KeyValue's by choice. Severity: critical.
- **`PlatformDatabaseBackupStale`** (prometheus.yaml `bex` group): one alert instance per `bex-db`, `kratos-db`, `hydra-db`, or `openfga-db` if its Barman Cloud plugin-backed WAL archiver (`cnpg_pg_stat_archiver_last_archived_time` from the primary-only `cnpg-platform-db` scrape) has not archived in >26h. The scrape stamps namespace and cluster labels from Kubernetes discovery. Debugging starts with `pg_stat_archiver`, the cluster's ObjectStore, the `barman-cloud` deployment and instance-sidecar logs; credential presence is checked without printing Secret data. Severity: critical.
- **`PlatformDatabaseBackupTargetMissing`**: an expected platform database has no successfully scraped primary for 10m. Severity: warning.
- **`PlatformDatabaseBackupTelemetryMissing`**: a primary scrape succeeds but its archiver timestamp is missing for 10m. Severity: warning.

- **`PostgresBaseBackupStale`** (critical) / **`TenantPostgresBaseBackupStale`** (warning): the newest completed CNPG `Backup` for a platform / existing tenant cluster is more than 26h old (w3-routine/m174). See [Base-backup age](#base-backup-age).

### Base-backup age

WAL archiving and base backups fail independently: the Barman Cloud plugin can keep archiving WAL while every nightly base backup fails, which keeps PITR possible but makes each restore replay ever more WAL. `PlatformDatabaseBackupStale` only reads archiver time, so base backups have their own signal. kube-state-metrics exports every CNPG `Backup` object as `bex_cnpg_backup_stopped_at_seconds{namespace, cnpg_io_cluster, phase}` and every `Cluster` as `bex_cnpg_cluster_info{namespace, cnpg_io_cluster, uid, …}`, with `hibernation="on"` while it is suspended (custom-resource-state in `deploy/gitops/base/prometheus.yaml`).

- **Platform clusters** (`bex:platform_database_backup_expected`): critical when the newest `phase="completed"` Backup is older than 26h **or none is visible at all** — so a broken export or an RBAC regression pages instead of reading healthy.
- **Tenant clusters**: warning when a cluster that still exists has completed backups before and none in 26h. Clusters without backups (Free) have no Backup objects and never alert; Backup objects outliving a deleted Cluster (CNPG's default `backupOwnerReference: none`) are excluded by the `bex_cnpg_cluster_info` join.
  - **A suspended database is quiet** while suspended and for 26h after it resumes: CloudNativePG fails every backup of a hibernated cluster ("cannot backup a hibernated cluster"), and its next nightly backup comes within a day of the resume.
  - **This alert could not fire before 2026-12-20 (w27/003).** kube-state-metrics sends no sample for an `Info` metric without a label of its own, so `bex_cnpg_cluster_info` was empty from the day it was added. `uid` is that label, and `scripts/test_platform_metrics.py` fails an `Info` that has none.

First checks: `kubectl -n <ns> get backups.postgresql.cnpg.io -l cnpg.io/cluster=<cluster> --sort-by=.status.stoppedAt` (the newest Backup's `status.error`), `kubectl -n <ns> get scheduledbackups`, then the plugin sidecar logs on the primary. A manual on-demand backup (`docs/ADR031-platform-data-backup.md` §bex-db) proves the path once the cause is fixed.

### Missing backup telemetry

The independent expectation `bex:platform_database_backup_expected` names `bex-system/bex-db` and `auth/{kratos-db,hydra-db,openfga-db}`, including when every target disappears. The current timestamp record joins the raw metric to successful `up` on namespace, cluster, **pod and instance** before aggregation; a cached old-primary sample cannot hide missing telemetry on the new primary. Both absence alerts use stable namespace/cluster labels and a 10m persistence window. A primary switch that restores coverage within that window remains quiet; sustained loss warns and recovery clears it. Ten minutes is a chosen operational grace, not a measured failover bound, and warning delivery follows [ADR010's digest route](ADR010-observability.md#three-tiers-critical-pages-warning-is-a-daily-digest-info-never-pages).

In Grafana's **Data plane** dashboard, first distinguish DOWN/MISSING target coverage from METRIC MISSING with an UP exporter. The independent coverage tiles retain all four clusters, while the age chart shows UNKNOWN when it has no current evidence. CNPG reports `last_archived_time=-1` when no segment has been archived; this is a **present value**, like an explicit zero timestamp, and the unchanged `time() - timestamp > 26h` staleness rule treats it as old evidence. The age chart's `-1` fallback is different: it is an unavailable computed age, not a raw timestamp.

**Deployed coverage (2026-09-29 05:24:52 UTC, `782bcba36`):** all four independent expectations, primary targets and archiver timestamp records were present; both absence alerts and the unchanged stale rule were loaded, healthy and inactive. The loaded rule configuration and Data plane panels 4/10/11 matched that revision. No database was interrupted; failure, failover and recovery behavior was exercised in isolated promtool fixtures.

Start with the named database and its current primary, without changing database state:

```sh
backup_ns=auth
backup_cluster=kratos-db # substitute the namespace/cluster named in the alert
kubectl -n "$backup_ns" get cluster.postgresql.cnpg.io "$backup_cluster"
kubectl -n "$backup_ns" get pods -l "cnpg.io/cluster=$backup_cluster" -L role
backup_primary="$(kubectl -n "$backup_ns" get cluster.postgresql.cnpg.io "$backup_cluster" -o jsonpath='{.status.currentPrimary}')"
kubectl -n "$backup_ns" logs "$backup_primary" -c postgres --since=30m
kubectl -n "$backup_ns" exec "$backup_primary" -c postgres -- \
  psql -U postgres -d postgres -c \
  'SELECT archived_count, last_archived_time, failed_count, last_failed_time FROM pg_stat_archiver;'
kubectl -n "$backup_ns" port-forward "pod/$backup_primary" 19187:9187
# In another terminal, inspect the raw exporter response:
curl --fail --silent http://127.0.0.1:19187/metrics | rg '^cnpg_pg_stat_archiver_'
```

For a missing target, compare the primary pod's `role=primary` and `cnpg.io/cluster` labels with Prometheus's `cnpg-platform-db` discovery and target error; check network reachability and the exporter listener. For an UP target missing the metric, compare the raw response above with the scrape keep-list and inspect the instance manager's collector errors, SQL access and configured query. A failing `pg_stat_wal` collector does **not** establish that `pg_stat_archiver` is missing: inspect the named archiver metric and query separately. The archiver collector also exists on a primary with archiving disabled, where its never-archived value remains evidence rather than absence.

Only after establishing stale or failed archiving should diagnosis follow the backup path: `pg_stat_archiver` failures, the Cluster's Barman ObjectStore, plugin controller and instance-sidecar logs, and referenced Secret existence without printing its contents. Do not reset WAL statistics, force failover, upgrade CNPG or change retention to make an absence alert disappear. Missing telemetry is not proof that stored backups are absent or corrupt; fresh timestamps are not restore proof either. Deployed target/rule/revision observations, isolated absence/failover fixtures and actual recovery drills answer different questions and must be recorded separately. A whole-Prometheus outage remains outside these rules' detection ability.

## Recovery objectives (RPO/RTO)

What bex actually promises per store — internal engineering objectives, not customer SLAs. Recovery is deliberately human-initiated (no automatic failover or cutover), so total time-to-recovery = detection + operator engagement + script execution + deliberate cutover. The **RTO objective** below covers only the scripted part: from an operator with `.env` credential custody starting a `scripts/ops/restore-*.sh` run to a verified recovery target. The **observed** column is the evidence from the drill records above.

| store | RPO objective (max data loss) | basis | RTO objective (script → verified target) | observed |
| --- | --- | --- | --- | --- |
| **etcd** (App/Database/KeyValue CRs) | ≤ 24 h | daily 03:15 UTC snapshot, 7 rolling | ≤ 1 h to re-applied CR manifests on a healthy cluster (cluster rebuild itself is a separate procedure) | minutes — scripted extraction of 9 CRs from a fresh production snapshot (2026-07-31; decrypt-then-restore re-proven 2026-08-04) |
| **OpenBao** (tenant env-var secrets) | ≤ 24 h | daily 03:45 UTC Raft snapshot, 7 rolling | ≤ 1 h to a restored, unsealed, verified instance | 2m44s workflow job for fresh snapshot, decrypt, scripted restore/unseal, verification, and teardown (2026-08-26) |
| **paid KeyValue** | ≤ 24 h — nightly snapshot only, **no PITR** | per-id RDB slot 03:20–03:39 UTC, keep 7 | ≤ 1 h to a verified fresh-PVC instance | 65 s from an operator's machine (2026-12-31); 32 s restore/AOF transition, 2m44s workflow job including setup and teardown (2026-09-01) |
| **Free KeyValue** | **unbounded — PVC-only, data loss on volume loss is accepted** | no off-cluster copy by design | none | — |
| **tenant Postgres** | ≤ ~5 min of unarchived WAL (CNPG `archive_timeout`); **PITR within 30 d** | continuous WAL + daily base backup | ≤ 1 h to a verified recovery Cluster | minutes — explicit-PITR marker restore (2026-07-28), scripted PostgreSQL 16 restore (2026-07-31) |
| **bex-db** | ≤ ~5 min of unarchived WAL; **PITR within 7 d** | continuous WAL + 04:00 UTC base backup | ≤ 1 h to a verified recovery Cluster | minutes — PITR restore with schema/row verification (2026-07-28), scripted marker restore (2026-07-31); 217 s to a Ready recovery Cluster from a 2.2 GB database (2027-01-02) |
| **auth DBs** (kratos/hydra/openfga) | ≤ ~5 min of unarchived WAL; **PITR within 7 d** | continuous WAL + 04:15/04:30/04:45 UTC base backups | ≤ 1 h to a verified recovery Cluster | 62 s to a Ready recovery Cluster (Kratos, 2026-07-31) |
| **log store** (Loki) | ≤ ~4.5 h | every 2 hours, plus the 2 h Loki may keep a chunk in memory and 15 min for its index | ≤ 1 h into a running Loki | 3m20s for 76,821 files into a directory (2026-12-31); seconds for 430 files into a running Loki (2026-12-28, local) |

The nightly-snapshot RPOs hold when last night's job succeeded; `BackupCronJobStale` and `PlatformDatabaseBackupStale` detect reported backup/WAL ages above 26h. These thresholds require a working monitoring and notification path, so they are not unconditional detection bounds. The WAL-based RPOs assume archiving is healthy; the two platform-database absence warnings separately report when that evidence is unavailable.

## Managed-Database recovery drill

`lego/backend/internal/postgres/recovery_drill_test.go` is an opt-in live verifier for the **bex `Database.spec.recovery` path**. The generic `restore-postgres.sh` driver creates a CNPG recovery Cluster directly, so its green does not prove the operator's source-archive projection. Keep both checks: a completed Backup row alone is not restore evidence.

Run against an existing workspace namespace with quota and node/storage headroom for **two disposable basic-256mb PostgreSQL 16 databases**:

```bash
BEX_PG_DRILL_NAMESPACE="tea-<workspace-id>" \
KUBECONFIG=/path/to/app-cluster.kubeconfig \
go -C lego/backend test -tags=e2e ./internal/postgres \
  -run '^TestManagedPostgresRecoveryDrill$' -count=1 -v -timeout=40m
```

This command creates new source and target resource IDs through the canonical backend id package; it never restores over an existing database. It checks source Ready, the connection Secret, delegated Barman Role, ObjectStore, referenced backup credential, and quota charge. It writes one marker into the disposable source, takes a fresh plugin backup, then creates a second managed Database using **only `sourceDatabase`**, deliberately omitting the explicit archive-generation override that masked the original restore bug. Passing requires the exact marker to be read from the recovered database.

Cleanup runs after success or failure. It requests deletion with UID preconditions for both created Databases, waits for the operator's archive-purge finalizers, and verifies their CNPG Clusters and PVCs disappear. Cleanup errors fail the drill and identify the disposable IDs for follow-up. Existing tenant databases and shared namespace backup Secrets/ObjectStores are not modified. The process allows 24 minutes for the drill and a separate 12-minute cleanup window; the outer Go timeout must exceed both. No database passwords, kubeconfig contents, or tenant records are printed.

Repeat this verifier on the tenant-Postgres cadence below and after changing Database recovery projection, backup RBAC, or the Barman plugin. The archive restore and exact-marker check are the completion criteria; provisioning alone is insufficient.

## Re-drill cadence

**Owner:** the platform operator. **Next scheduled all-store re-drill: 2027-07-31** (annual anniversary of the scripted baseline). When that date arrives — or when any per-store trigger below fires earlier — file a `.pm` inbox note to schedule the drill; a drill that deviates from the scripts re-earns its record here.

| store | last drilled | next drill trigger | reason |
| --- | --- | --- | --- |
| etcd | 2026-08-04 | Annually or after any control-plane topology/script change | Encrypted production snapshot decrypted and extracted through scripted Path A; shared CI key custody re-proven 2026-08-26. **Due:** the script changed on 2026-12-31 |
| OpenBao | 2026-08-26 | Annually or after an OpenBao/image/script change | Encrypted fresh snapshot restored into isolated Raft, unsealed with original keys, verified, and torn down |
| paid KeyValue | 2026-12-31 | Annually or after Valkey major/image, snapshot-job, or restore-script changes | Scheduled encrypted snapshot restored with AOF off, rewritten/restarted with AOF on, verified, and torn down |
| tenant Postgres | 2026-09-05 | Annually or after CNPG/plugin, recovery projection, backup RBAC, or restore-script changes | [Managed Database exact-marker recovery passed twice](drills/2026-09-05-managed-postgres-recovery.md), including provisioning and cleanup |
| log store | 2026-12-31 | Annually or after a Loki major, schema, backup-job, or restore-script change | Production's backup restored into a throwaway Loki, which answered the same lines as production |
| metrics store | 2026-12-31 | Annually or after a Prometheus major, backup-job, or restore-script change | Production's blocks restored into a throwaway server, which answered the same samples as production |
| bex-db/auth DBs | 2027-01-02 | Annually or after a CNPG/plugin major, backup-transport, or restore-script change | [`bex-db`'s production archive recovered to a chosen second](drills/2027-01-02-bex-db-restore.md) through the generic driver; an auth database was last restored on 2026-08-25 |

Once [ADR050](ADR050-encrypted-platform-backups.md) encryption/credential-scoping is enabled, every Tier A (etcd/OpenBao/KeyValue) re-drill must prove **decrypt-then-restore** (not just restore), and every store's re-drill must run against its **write-only writer credential** for the backup and its **read-only reader credential** for the restore — enabling either is itself a re-drill trigger.
