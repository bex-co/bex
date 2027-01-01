# etcd backup & restore

**Why this exists:** on the single-node prod cluster, App CRs are the only state not reproducible from git — the platform itself is reconciled by Argo, but `kubectl get apps.app.bex.co` lives only in the control-plane node's etcd, on local disk, with no HA. A node rebuild loses every user deployment. Until the control-plane Postgres ([ADR003-control-plane.md](ADR003-control-plane.md), w1/m2) becomes the source of truth, a nightly etcd snapshot shipped off-node is the recovery story.

> This snapshot's encryption and credential scoping (Tier A of [ADR050-encrypted-platform-backups.md](ADR050-encrypted-platform-backups.md)) are specified there, not here.

Only Argo CD and etcd are long-running; the backup itself is a pod that exists for a few seconds a night, the Secret is inert config it reads, and recovery is operator-triggered through `scripts/ops/restore-etcd.sh` — nothing is deployed for it until a human runs the script:

![Architecture: in the Hetzner app cluster, Argo CD creates the etcd-backup CronJob from git; its nightly 03:15 UTC pod on the control-plane node runs etcdctl snapshot save against the etcd static pod, reads credentials from the inert Secret etcd-backup-s3, and uploads to external Hetzner Object Storage (etcd-snapshots/), pruning to keep 7; for disaster recovery a human operator fetches a snapshot into a throwaway etcd container on any docker host and kubectl-applies the extracted App CRs after the CAPI and Argo rebuild](assets/ADR011-etcd-backup-restore.svg)

## What runs

A CronJob `kube-system/etcd-backup` (Argo app `etcd-backup` in the gitops base — every non-disposable cluster gets it; the local overlay excludes it. Manifest in [`deploy/gitops/charts/etcd-backup/`](../deploy/gitops/charts/etcd-backup/cronjob.yaml)):

| step | container | what it does |
| --- | --- | --- |
| snapshot | `registry.k8s.io/etcd` (same image kubeadm already runs) | `etcdctl snapshot save` against `https://127.0.0.1:2379` (hostNetwork, on the control-plane node) using kubeadm's etcd health-check client certificate and key and the etcd CA certificate, mounted as three read-only `hostPath` files from `/etc/kubernetes/pki/etcd` (never the directory, which also holds the CA's signing key; `scripts/gitops-validate.sh` enforces it) |
| compress | `busybox` | `gzip -9` (neither the etcd nor aws-cli image ships gzip) |
| encrypt | `alpine` + checksum-pinned `age` | age-encrypt to `kube-system/bex-backup-age`'s `AGE_PUBLIC_KEY` ([ADR050](ADR050-encrypted-platform-backups.md) §1) |
| upload + prune | `amazon/aws-cli` (pinned < 2.23 — newer CLIs send CRC64 checksums S3-compatibles reject) | upload `etcd-<UTC timestamp>.db.gz.age` (`.db.gz` when not encrypted) to `s3://$S3_BUCKET/etcd-snapshots/`, then delete all but the newest 7 |

Schedule: **03:15 UTC daily**. Retention: **7 snapshots**, pruned by the job itself — no bucket lifecycle rule needed, nothing to configure out-of-band on Hetzner Object Storage.

## One-time setup per cluster

Argo syncs the CronJob from git, but the credentials Secret, `kube-system/etcd-backup-s3`, is created out-of-band (never in git). It holds a key of this store's own, which writes under `etcd-snapshots/` and reads nothing ([ADR050](ADR050-encrypted-platform-backups.md) §3, [who can make it](ADR031-platform-data-backup.md#one-time-setup-per-cluster)):

```sh
bash scripts/backup-s3-credentials.sh provision etcd   # then move the reader's lines into .env
bash scripts/backup-s3-credentials.sh verify etcd
```

The snapshot is encrypted before upload when `kube-system` has the `bex-backup-age` ConfigMap. Without it the Job fails on production, and elsewhere uploads the snapshot as it is. Production's is in Git (`deploy/gitops/overlays/prod/backup-age-key.yaml`) and needs no step here. On another cluster, create it from the key file `age-keygen` wrote ([ADR050](ADR050-encrypted-platform-backups.md) §1). An empty key counts as none, so nothing is created when the file cannot be read:

```sh
recipient="$(age-keygen -y path/to/age-key.txt)" &&
  kubectl -n kube-system create configmap bex-backup-age --from-literal=AGE_PUBLIC_KEY="$recipient"
```

Verify a backup landed (or trigger one now). Manual one-shot Job creation is break-glass since codex-security round-9 #2 (cluster-wide `jobs:create` is unconstrained pod-template authoring, so the routine operator credential no longer holds it) — use the admin kubeconfig from `fetch-app-kubeconfig.sh` here, not `scripts/operator-kubeconfig.sh`:

```sh
kubectl -n kube-system create job --from=cronjob/etcd-backup etcd-backup-now
kubectl -n kube-system logs job/etcd-backup-now -c upload -f
. scripts/ops/lib/env-file.sh && bex_load_env ./.env
AWS_ACCESS_KEY_ID="$BEX_BACKUP_READER_ETCD_ACCESS_KEY_ID" AWS_SECRET_ACCESS_KEY="$BEX_BACKUP_READER_ETCD_SECRET_ACCESS_KEY" \
  aws --endpoint-url "$TF_STATE_ENDPOINT" s3 ls "s3://$TF_STATE_BUCKET/etcd-snapshots/"
```

## Restore

Two paths. Prefer A — everything except App CRs is better rebuilt from git than restored from a snapshot.

### A. Selective re-apply onto a fresh cluster (recommended, tested)

Reprovision the cluster the normal way (Cluster API + Argo bootstrap — the platform converges from git), then run the executable Path A:

```sh
DRY_RUN=1 scripts/ops/restore-etcd.sh
scripts/ops/restore-etcd.sh --output-dir /secure/recovered-crs
```

The script selects the latest snapshot by default, checks gzip and `etcdutl snapshot status`, restores it into an ephemeral local Docker etcd with no network, extracts App/Database/KeyValue values, removes Kubernetes server metadata/finalizers/status, and emits one reviewable JSON manifest per CR, readable only by the user who ran the script. Its cleanup trap removes the container and the Docker volume that holds the restored data. `DRY_RUN=1` still performs those read-only/local checks so it can list the actual extractable resources; it never writes Kubernetes or S3.

Applying the reviewed manifests is a separate gate. The target kube context must begin `restore-`, and the confirmation token must repeat it:

```sh
scripts/ops/restore-etcd.sh --apply-dir /secure/recovered-crs \
  --target-context restore-new-cluster --confirm APPLY-restore-new-cluster
```

The operator reconciles each re-applied App back to Running (build-from-git Apps rebuild; `spec.image` Apps redeploy directly). `scripts/ops/restore-etcd.sh --help` documents snapshot/image/prefix selection. The production scripted drill and timing are in [the 2026-07-31 all-store record](drills/2026-07-31-scripted-restore-e2e.md).

### B. Full etcd restore in place

This rare, node-identity-dependent path remains prose-only: `restore-etcd.sh` explicitly rejects it. For same-node recovery (disk wipe, etcd corruption) where `/etc/kubernetes/pki` still exists — a full restore brings back **all** cluster state, so only do this when the node identity/PKI is unchanged:

```sh
# on the control-plane node
etcdutl snapshot restore /root/<latest>.db --data-dir /var/lib/etcd-restored
mv /etc/kubernetes/manifests/etcd.yaml /root/          # stop etcd (kubelet removes the pod)
mv /var/lib/etcd /var/lib/etcd-old && mv /var/lib/etcd-restored /var/lib/etcd
mv /root/etcd.yaml /etc/kubernetes/manifests/          # restart etcd
kubectl get apps.app.bex.co -A                         # verify
```

## What was tested

**2026-07-05, local CAPD cluster (single-node, pre-m19):** The full chain ran against a real kubeadm cluster with the real bucket: the Job scheduled onto the control-plane node (nodeSelector + toleration), snapshotted live etcd over hostNetwork with the hostPath certs, uploaded, and pruned 10 objects down to the newest 7. Path A then recovered `/registry/app.bex.co/apps/default/beancount-cms` from the downloaded snapshot via a throwaway etcd. Test objects were removed from the bucket afterwards.

**2026-07-14, CAPD 2-node mock cluster (w7/m29 drill):** Path A re-executed against the multi-node CAPD topology (1 control-plane + 1 worker, kubeadm-provisioned via CAPI). Snapshot taken via `registry.k8s.io/etcd:3.6.8-0` reaching etcd over the container's IP (not hostNetwork, since CAPD nodes are Docker containers). Restored with `etcdutl snapshot restore` using the same image. The `drill-test-app` App CR (`bex.co/drill: w7-m29-2026-07-14`) extracted cleanly via `--print-value-only | jq` and verified in the throwaway etcd. Duration: ~8 min including image pull. Key finding: the runbook pinned `3.5.15-0` for both snapshot and restore steps, but `etcdutl` (needed for restore) ships only in `3.6.x+` images — runbook corrected to use the cluster's actual etcd image. Full record in [ADR031-platform-data-backup.md](ADR031-platform-data-backup.md) §Drill records.
