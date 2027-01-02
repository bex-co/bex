# Static-site S3 credential rotation

This runbook rotates the two bucket-scoped static-site identities without putting credential values in Git, shell arguments, logs, or evidence. It assumes `bex-static` already exists and Wasabi's root key is in the gitignored `.env` as `WASABI_ROOT_ACCESS_KEY`/`WASABI_ROOT_SECRET_KEY` (or exported as `AWS_ACCESS_KEY_ID`/`AWS_SECRET_ACCESS_KEY`): every step of `scripts/static-s3-credentials.sh` runs as it. `TF_STATE_*` is not it: that is an IAM user's key, which Wasabi refused `iam:ListPolicies` and `iam:CreatePolicy`, and the script never reads it ([ADR019](../ADR019-infra-credentials.md)). Provider users are `bex-static-reader` and `bex-static-publisher`; Kubernetes consumers are `bex-system/bex-static-read-s3` and `bex-build/bex-static-publish-s3`.

The Terraform-state credential is not a runtime fallback. It remains in out-of-band custody because Terraform keeps its state in `bex-tfstate` with it, but after this migration no static workload mounts its old `static-s3` copy.

## Add and verify

Use a mode-0600 production kubeconfig outside the repository. The helper inherits secrets into the pinned AWS CLI container and sends Kubernetes Secret values over stdin; it prints names and allow/deny results only.

```sh
KUBECONFIG=/secure/path/app.kubeconfig scripts/static-s3-credentials.sh provision
KUBECONFIG=/secure/path/app.kubeconfig scripts/static-s3-credentials.sh verify
```

The verification must show:

- publisher put/read/delete on `bex-static`: allowed;
- reader list/read on `bex-static`: allowed;
- reader put/delete: denied;
- both identities listing `bex-tfstate` (the etcd/OpenBao/CNPG backup bucket): denied;
- both identities listing an unrelated account bucket: denied.

Stop if any expected denial succeeds. Do not deploy a broader policy to make the test pass.

## Deploy and prove

Ship through the normal signed `deploy (bex via Argo)` workflow. It rolls the operator and static-server to the contracts in [ADR029](../ADR029-static-sites.md):

- manager `BEX_STATIC_PUBLISH_S3_SECRET=bex-static-publish-s3` in `bex-build`;
- static-server `envFrom.secretRef=bex-static-read-s3` in `bex-system`;
- static-server startup list check and pre-Job publisher-Secret validation.

During rollout, the already-published revision stays in the private bucket. If the new reader cannot start, restore the previous deployment digest and its `static-s3` reference before touching the old Secret. If the manager reports `PublishBlocked`, restore its prior digest/config and leave the new identities active but unused.

After both workloads are Ready:

1. Fetch an existing `https://<site>.onbex.co` and record only status/byte count.
2. Trigger a fresh static deploy and wait for a new revision to reach `Running`.
3. Fetch the new revision through the same public hostname.
4. Create a disposable static site, publish it, then delete it; prove only that App/revision prefix disappears while the original site remains readable.
5. Run `scripts/verify-static-site-security.sh live` and the S3 matrix again.

Never capture deploy-hook tokens, request authorization headers, Secret payloads, access-key ids, kubeconfig content, pod environment, or command traces with `set -x`.

## Workspace publishing keys

With `BEX_STATIC_PUBLISH_KEYS=workspace` the operator gives each workspace a publishing key of its own, which it mints from `bex-system/bex-static-publish-minter` ([ADR029](../ADR029-static-sites.md#workspace-publishing-keys)). Install the minter before the setting goes on: without it every static deploy waits for a key that does not come.

### Install the minter

1. Print what will be made. This needs no key and makes no request:

   ```sh
   scripts/static-s3-credentials.sh provision minter --dry-run
   ```

2. Sign in to the Wasabi console with the root account and make a temporary administrator ([ADR019](../ADR019-infra-credentials.md#temporary-wasabi-administrator)). Its policy allows the IAM calls that the header of `scripts/static-s3-credentials.sh` lists, on the user and the policy named there, and nothing else. Replace `<account>` with the account's 12-digit number:

   ```json
   {
     "Version": "2012-10-17",
     "Statement": [
       { "Effect": "Allow", "Action": "iam:ListPolicies", "Resource": "*" },
       {
         "Effect": "Allow",
         "Action": ["iam:CreatePolicy", "iam:GetPolicyVersion"],
         "Resource": "arn:aws:iam::<account>:policy/bex-static-publish-workspace"
       },
       {
         "Effect": "Allow",
         "Action": [
           "iam:GetUser",
           "iam:CreateUser",
           "iam:PutUserPolicy",
           "iam:ListUserPolicies",
           "iam:ListAttachedUserPolicies",
           "iam:ListGroupsForUser",
           "iam:ListAccessKeys",
           "iam:CreateAccessKey",
           "iam:DeleteAccessKey"
         ],
         "Resource": "arn:aws:iam::<account>:user/bex-static-publish-minter"
       }
     ]
   }
   ```

3. Put its key pair in the environment as `WASABI_ROOT_ACCESS_KEY` and `WASABI_ROOT_SECRET_KEY`, never in `.env`, and run:

   ```sh
   KUBECONFIG=/secure/path/app.kubeconfig scripts/static-s3-credentials.sh provision minter
   ```

   It proves the new key both ways before it installs it. If a check fails, it deletes the key and leaves the cluster as it was.

4. Delete the temporary user and its policy in the console, and check that Wasabi answers its key `InvalidAccessKeyId`.

5. Check the installed minter. This needs the cluster and no Wasabi administrator, so it can be run again at any time:

   ```sh
   KUBECONFIG=/secure/path/app.kubeconfig scripts/static-s3-credentials.sh verify minter
   ```

Every line of both commands reads `PASS`. Run `provision minter` again to rotate the minter's key.

### Turn the keys on

1. Production has to run an operator with this code. `bex_static_publish_minter_ready` is exported only once the setting is on.
2. Set `BEX_STATIC_PUBLISH_KEYS=workspace` on the manager. The operator restarts, mints a key for each workspace with a static site, and moves each site's files to its workspace's own root.
3. Watch `bex_static_sites_to_move` go to 0, which takes an hour after the last site has moved. The operator's `static-moves` log lines name a site that cannot be moved and say why; its next look, a minute later, goes on with it.
4. Check that sites from before answer with the same status and size, and prove a first deploy, a second one, a rollback to a revision from before and a deletion with a disposable site.

To go back, remove the setting. The shared key has to be there still, and it reaches every file wherever it lies.

## Revoke the legacy static-plane copy

The helper refuses removal while any Pod, Deployment, StatefulSet, DaemonSet, Job, or CronJob still references `static-s3`, and re-runs the permission matrix first:

```sh
KUBECONFIG=/secure/path/app.kubeconfig scripts/static-s3-credentials.sh revoke-legacy
```

It deletes only the legacy Kubernetes Secrets from `bex-system`, `bex-build`, and `default`. That is the revocation boundary: the Terraform/backup key is no longer obtainable by a compromised static component. That key itself must not be disabled until every Terraform and backup consumer has separately rotated.

Confirm absence without reading payloads:

```sh
kubectl get secret -A --field-selector metadata.name=static-s3
kubectl get pods,deployments,statefulsets,daemonsets,jobs,cronjobs -A -o json \
  | jq -e '.. | objects | select(.secretRef?.name == "static-s3" or .secret?.secretName == "static-s3")'
```

Both commands should find nothing (the second exits non-zero). Re-run the public static fetch and S3 matrix after removal.

## Later rotations

Wasabi permits two active keys per IAM user, which provides the rollback window:

1. create a second key for one IAM user;
2. apply it to only that user's namespace-local Secret without logging it;
3. roll only that consumer and repeat its positive/negative matrix;
4. deactivate, verify, then delete the previous provider key;
5. repeat for the other user.

Never rotate reader and publisher simultaneously. A reader rollback must not grant write; a publisher rollback must not restore access to `bex-tfstate`.
