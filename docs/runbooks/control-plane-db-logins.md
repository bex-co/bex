# Database logins of the programs beside bex-api

bex-api owns the control plane's database, `bex-db`, and connects with the Secret CloudNativePG writes, `bex-db-app`. Three programs read the same database and need only a part of it. Each can have a login of its own:

| Program | Postgres role | Secret (`bex-system`, key `uri`) | What it may do |
| --- | --- | --- | --- |
| `bex-ssh-gateway` ([ADR035](../ADR035-ssh.md)) | `bex_ssh_gateway` | `bex-db-ssh-gateway` | [`ssh-gateway.sql`](../../lego/backend/internal/dbrole/ssh-gateway.sql) |
| `bex-s3gw` ([ADR112](../ADR112-object-storage.md)) | `bex_s3gw` | `bex-db-s3gw` | [`s3gw.sql`](../../lego/backend/internal/dbrole/s3gw.sql) |
| `bex-log-forwarder` ([ADR129](../ADR129-telemetry-streams.md)) | `bex_log_forwarder` | `bex-db-log-forwarder` | [`log-forwarder.sql`](../../lego/backend/internal/dbrole/log-forwarder.sql) |

The SSH gateway always connects with its own. In `lego/operator/config/s3gw` and `lego/operator/config/logforwarder` the other two connect with `bex-db-app`, so an install works without the steps below. Production (`lego/operator/config/prod`) gives both their own, and `scripts/gitops-checks/bex-db-readers-roll-beside-bex-api.sh` holds that bex-api alone connects as the owner there.

## Turn a login on

1. **Make the role and its Secret.** With a kubeconfig of the cluster, from a checkout of the release that runs:

   ```sh
   bash scripts/ops/control-plane-db-role.sh s3gw
   bash scripts/ops/control-plane-db-role.sh log-forwarder
   ```

   It prints no password and restarts nothing: neither Deployment names the Secret yet.

2. **Name the Secret in your overlay,** without `optional`, so a Secret that is missing stops the new pod instead of starting it with no database:

   ```yaml
   patches:
     - target:
         group: apps
         version: v1
         kind: Deployment
         name: bex-s3gw # and the same for bex-log-forwarder, with bex-db-log-forwarder
       patch: |-
         apiVersion: apps/v1
         kind: Deployment
         metadata:
           name: bex-s3gw
         spec:
           template:
             spec:
               containers:
                 - name: s3gw
                   env:
                     - name: BEX_CP_DB_URI
                       valueFrom:
                         secretKeyRef:
                           name: bex-db-s3gw
                           key: uri
                           optional: false
   ```

3. **Check it.** The new pods are Ready, and their logs hold no `permission denied`:

   ```sh
   kubectl -n bex-system rollout status deploy/bex-s3gw --timeout=300s
   kubectl -n bex-system logs deploy/bex-s3gw --all-pods | grep -c 'permission denied'
   ```

The S3 gateway's old pods finish their streams for up to 35 minutes beside the new ones. The log forwarder has one pod, so its lines of the few seconds between the two are not sent, as at each release (ADR129 D5).

## Go back

Remove the patch of step 2 and apply. The pods roll onto `bex-db-app` again. The role and its Secret can stay: nothing uses them, and the next attempt starts at step 2.

## What a release does

bex-api grants each role that exists what the release's `.sql` adds, right after its migrations, and says so in its log. `deploy.yml` then applies the exact list, which also takes back what the release dropped (`GRANTS_ONLY=1`). It passes over the S3 gateway's and the log forwarder's role where an install has none. An install without that workflow runs the same after an update:

```sh
GRANTS_ONLY=1 bash scripts/ops/control-plane-db-role.sh s3gw
```

A new pod checks its login before it serves. While a migration or a grant is missing, `/readyz` answers 503 and the log says what it waits for:

- the SSH gateway and the S3 gateway take no request until then, and the old pods go on serving;
- the log forwarder goes on forwarding, because its old pod is already gone, and only what needs the missing grant fails.

A change that makes one of the programs read another table or column needs a `GRANT` in its `.sql`. The tests of `lego/backend/internal/dbrole` and `lego/backend/internal/s3gw` run under these logins and fail without it, and they fail on a grant that nothing uses.

## Rotate a password

Run step 1 again. It sets a new password, writes the Secret and restarts the Deployment that connects with it. Pods that still drain hold the old password: their open connections go on, and a new one is refused.
