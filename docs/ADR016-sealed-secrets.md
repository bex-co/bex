# Sealed Secrets — infra credentials encrypted at rest

**Why this exists:** bex's _tenant_ secrets already have a home — OpenBao ([ADR013-secrets.md](ADR013-secrets.md)). But bex's own _platform_ credentials (the Hetzner API token, the Argo repo deploy key, the GHCR pull secret, the etcd-/openbao-backup S3 keys) are static, bex-operated, and today applied **imperatively** from CI secrets (`kubectl create secret …` in the deploy workflows). That works, but it means the cluster's secret state is not fully described by git: re-creating the cluster requires re-running CI with the right GitHub Actions secrets, and there is no versioned, reviewable record of _which_ secrets exist. Sealed Secrets closes that gap — encrypt each credential with the cluster controller's public key into a **SealedSecret** manifest that is safe to commit, and let Argo reconcile it like any other resource.

![Sealed Secrets flow: the operator seals a credential with scripts/seal-secret.sh (kubeseal and the public key) into a SealedSecret committed to git; Argo CD applies it; the sealed-secrets controller in kube-system decrypts it with a private key that never leaves the cluster into a real in-namespace Secret, which the consuming pod uses](assets/ADR016-sealed-secrets.svg)

> The public-key-in-git / private-key-out-of-band shape below is reused for the backup-encryption keypair in [ADR050-encrypted-platform-backups.md](ADR050-encrypted-platform-backups.md) §1 — there the private key never even lives in-cluster (unlike the sealed-secrets controller), since it must survive total in-cluster loss.

## Decision: Sealed Secrets, not SOPS

Two standard ways to keep encrypted secrets in a GitOps repo:

- **SOPS (age/KMS)** encrypts the values in an otherwise-normal YAML; Argo needs a decrypting plugin (`ksops`/`argocd-vault-plugin`) and the age private key mounted into the repo-server. Powerful, but it adds a plugin to the Argo install and puts the decryption key in the repo-server's namespace.
- **Sealed Secrets** (Bitnami) runs a controller that owns an asymmetric key pair. `kubeseal` encrypts with the **public** key (fetchable by anyone); only the controller's **private** key — which never leaves the cluster — decrypts, and only into the exact `namespace/name` the secret was sealed for (default "strict" scope). No Argo plugin, no key material in git or in the repo-server.

Sealed Secrets wins here for the same reason integrated-Raft won for OpenBao ([ADR013-secrets.md §2](ADR013-secrets.md)): fewer moving parts, self-contained, nothing extra bolted onto Argo. The controller is `deploy/gitops/base/sealed-secrets.yaml` (chart `2.19.1`, controller v0.38.4), installed into `kube-system` as name `sealed-secrets` so `kubeseal`'s default controller lookup resolves without flags.

## What gets sealed

The static, bex-operated credentials the deploy workflows currently create imperatively:

| credential | Secret (ns/name) | consumer |
| --- | --- | --- |
| Hetzner API token | `default/hetzner` | CAPH (app-cluster.yml) |
| Hetzner API token | `kube-system/hcloud` | Hetzner CCM + CSI (app-cluster.yml) |
| Argo repo deploy key | `argocd/bex-repo` | Argo CD (clone the private repo) |
| etcd backup S3 creds | `kube-system/etcd-backup-s3` | etcd-backup CronJob ([ADR011-etcd-backup-restore.md](ADR011-etcd-backup-restore.md)) |
| OpenBao backup S3 | `secrets/openbao-backup-s3` | openbao-backup CronJob ([ADR015-openbao-backup-restore.md](ADR015-openbao-backup-restore.md)) |

> Not sealed here: the Ory/OpenFGA auth secrets and the OpenBao unseal keys. Those are composed at deploy time from generated CNPG credentials (`scripts/ops/auth-secrets.sh`) or are the master-unseal material that by design lives only in `.env` ([ADR013-secrets.md §3](ADR013-secrets.md)) — sealing them buys nothing.

## Sealing a credential

```sh
# encrypt one credential against the LIVE cluster's controller and commit the result
scripts/seal-secret.sh default hetzner --env hcloud=HCLOUD_TOKEN \
  > deploy/gitops/base/sealed/hetzner.sealedsecret.yaml
git add deploy/gitops/base/sealed/hetzner.sealedsecret.yaml   # the plaintext is never on disk
```

`scripts/seal-secret.sh` builds the Secret in the shell (`scripts/ops/lib/secret-install.sh`) and pipes it straight into `kubeseal` — the plaintext value never touches disk, logs or a command line, provided it comes in as `--env KEY=VAR` (read from the environment variable `VAR`) rather than as a `KEY=VALUE` argument, which `ps` shows to every local user. Add the sealed manifest to the gitops base (a `sealed/` kustomize child) and drop the corresponding imperative `kubectl create secret` step from the workflow. A SealedSecret is **cluster-specific**: re-seal after a controller key rotation or a from-scratch cluster rebuild.

## Disaster recovery — back up the sealing key

The controller's private key is the one piece of DR-critical state it owns: **lose it and every committed SealedSecret is permanently undecryptable.** Back it up once, out-of-band, right after the controller first comes up (store it wherever `.env` / the GitHub Actions secrets live — same trust boundary):

```sh
(umask 077 && kubectl -n kube-system get secret \
  -l sealedsecrets.bitnami.com/sealed-secrets-key=active \
  -o yaml > sealed-secrets-key.backup.yaml)    # only you can read it; keep OFF git, alongside .env
```

To restore onto a fresh cluster: `kubectl apply` the backed-up key **before** the controller starts (it adopts an existing active key instead of generating a new one), and every previously-committed SealedSecret decrypts unchanged.
