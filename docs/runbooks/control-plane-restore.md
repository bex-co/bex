# Runbook: control-plane database restore cutover

**What it is:** bex-api reads and writes the CNPG `bex-db` Cluster in `bex-system` (`BEX_CP_DB_URI`), and projects it into the cluster: every `apps` row becomes an `App` CR, every `tenants` row its `<ws>` and `<ws>-sandbox` namespaces. [ADR031 § bex-db restore](../ADR031-platform-data-backup.md#bex-db-restore) builds a recovered Cluster from the backups. This runbook is the step after it: pointing bex-api at that Cluster without deleting anyone's service. Design: [ADR003 § Deleting only what the database deleted](../ADR003-control-plane.md#deleting-only-what-the-database-deleted-w10m778). Board: `w10/m778`.

## What bex-api does by itself

bex-api's two prunes delete an App CR or a tenant namespace only when the database it reads recorded deleting that service or workspace (a row in `projection_tombstones`, written by a trigger on every delete). Pointed at an empty, restored or foreign database, they delete nothing. Every owned object they keep is counted in `bex_controlplane_prune_refused_total{kind,reason}` and named once in bex-api's log, and `BexControlPlanePruneRefused` fires. Nobody's service stops because of a restore.

A restore still changes these things, and this runbook covers each:

- **Services and workspaces created after the restore point** have no row in the recovered database. Their objects keep running, unbilled and unmanaged (no deploys, no settings), as kept orphans (`reason="no_tombstone"`). Someone decides each one (step 4).
- **Services and workspaces deleted after the restore point** have their rows again. The projector creates their App CRs and namespaces again, and their owners are billed for them. Delete those rows before the cutover (step 2).
- **Imported sandbox images and sandbox snapshots** are listed again, but their images are on the registry's volume, not in the database. Without the old volume no sandbox can start from them, so fail them ([step 3](#imported-images-and-sandbox-snapshots)).
- **The Managed OIDC signing keys are the backup's again.** Whoever could read that backup can sign with them. Rotate them right after the cutover (step 3).
- **Everything else written after the restore point** is lost: deploys, settings, members, keys. That is ADR031's recovery point, not this runbook's. It includes which usage was already sent to Stripe, so billing stays off until step 6 has chosen where it resumes.

## When to use it

- Any cutover of bex-api to a recovered or replaced `bex-db` (ADR031's "full cutover after verification").
- `BexControlPlanePruneRefused` fires with `reason="no_tombstone"` and nobody is restoring anything: bex-api is reading the wrong database, or `bex-db` was re-created empty. Check `BEX_CP_DB_URI` (`kubectl -n bex-system get deploy bex-api -o yaml`, the `bex-db-app` Secret it names) and the `bex-db` Cluster's age (`kubectl -n bex-system get cluster bex-db`) first. If bex-api is simply pointed at the wrong database, point it back and stop here: the kept objects match their rows again on the next pass.

## 1. Pause the prunes

`BEX_CP_PRUNE_PAUSED=true` makes both prunes delete nothing, while creates and updates continue. Each object they would have deleted counts as `reason="paused"`, so the alert keeps firing until the switch is turned off again; that is deliberate.

One reviewed commit to `lego/operator/config/prod/kustomization.yaml`, in the patch targeting the `bex-api` Deployment. Argo CD syncs production from that overlay with `selfHeal`, so `kubectl set env` is reverted within minutes and is not a switch.

```yaml
- op: add
  path: /spec/template/spec/containers/0/env/-
  value:
    name: BEX_CP_PRUNE_PAUSED
    value: "true"
```

Merge to `main` and let Argo sync `bex-operator` (refresh the Application to hurry it). Confirm every replica runs with it before going on:

```bash
kubectl -n bex-system rollout status deploy/bex-api
kubectl -n bex-system logs -l app.kubernetes.io/name=bex-api --tail=-1 | grep 'BEX_CP_PRUNE_PAUSED is set'   # one line per replica
```

Any other value than `true` or `false` refuses startup, so a typo fails the rollout instead of leaving the prunes running.

## 2. Delete again, in the recovered database, what was deleted after the restore point

While bex-api still reads the old database, list the deletions it recorded after the restore point. If the old database is unreadable (it is what failed), skip to the note at the end of this step.

```sql
-- on the CURRENT bex-db, before the cutover
SELECT kind, id, deleted_at FROM projection_tombstones
WHERE deleted_at >= '<restore point, RFC3339>' ORDER BY deleted_at;
```

Then, on the **recovered** Cluster, before bex-api is pointed at it, delete those rows. Their objects, secrets and billing were already torn down when the delete first ran, so only the rows are left. The triggers record each delete again.

```sql
-- on the RECOVERED Cluster
BEGIN;
DELETE FROM tenants WHERE id = ANY('{<workspace ids>}');
DELETE FROM apps WHERE id = ANY('{<app ids>}');   -- those not already gone with their workspace
COMMIT;
```

Without the old database, these services come back after the cutover. Find them from the other side: their owners report them, or the workspace's audit log (which ends at the restore point) shows no delete for a service its admins remember deleting. Delete each again through the dashboard or the API once bex-api runs on the recovered database.

## 3. Cut over

**First keep bex-api from billing twice.** The recovered database reads usage sent after the restore point as unsent, and bex-api would send it again on its first pass. Before it starts on that database, remove the `bex-stripe` Secret, or raise `BEX_STRIPE_EPOCH` in `lego/operator/config/prod/api-settings.yaml` as [step 6](#6-billing-choose-the-export-floor-and-settle-the-gap) says and wait until Argo CD has deployed it. On a rebuilt cluster the Secret is not there yet; the epoch Git holds is the one from before the restore.

Then follow ADR031: point the GitOps Cluster and connection Secret at the recovered authority. bex-api restarts on the new `BEX_CP_DB_URI` and runs its migrations. Then watch what the prunes keep:

```bash
kubectl -n bex-system logs -l app.kubernetes.io/name=bex-api --tail=-1 | grep 'controlplane: keeping'
```

and in Grafana (bex-api + gateways, "Control-plane prunes kept instead of deleted") or Prometheus:

```promql
sum by (kind, reason) (increase(bex_controlplane_prune_refused_total[10m]))
```

Each log line names one kept object once per replica process: `keeping app <namespace>/<name> (<reason>)` or `keeping namespace /<name> (<reason>)`.

### Rotate the Managed OIDC signing key

The recovered database brings back the key set of the restore point, and bex-api signs with it and publishes it again. Replace it as soon as bex-api runs on the recovered database. The dry run writes nothing and shows which keys came back, each with its `createdAt`:

```bash
kubectl -n bex-system exec deploy/bex-api -c api -- /api oidc-rotate-key
```

- **The backup may have been read by anyone who should not hold the key**, or you cannot rule it out: the [emergency rotation](oidc-key-rotation.md#3b-emergency-rotation), with its restart of bex-api. Services that use Managed OIDC fail to authenticate until their next token refresh.
- **Otherwise:** the [normal rotation](oidc-key-rotation.md#3a-normal-rotation), which interrupts nobody.

Then [confirm it](oidc-key-rotation.md#4-confirm). There is nothing to rotate when every key's `createdAt` is later than the cutover: the backup held no key and bex-api made one.

### Sandboxes, and a rotation of their tenant keys

A sandbox is an OpenSandbox object in the cluster's etcd, and a suspended one's files are an image on Zot's volume. A restore of `bex-db` brings back neither. On its first pass bex-api ends every sandbox its OpenSandbox no longer lists: the record reads terminated, metering stops, and the image, if the registry still has it, is deleted. To recover suspended sandboxes from an old registry, copy its volume before bex-api starts.

bex-api finds a workspace's sandboxes through its row in `sandbox_tenant_keys`, and takes a workspace without one for a workspace that never had a sandbox: no sweep looks at it until its next sandbox call mints a key. So when the rebuild rotates credentials, **give each row a new key and never delete or truncate them**:

```sql
UPDATE sandbox_tenant_keys SET api_key = 'osk-' || replace(gen_random_uuid()::text || gen_random_uuid()::text, '-', '');
```

Nothing else holds these keys: OpenSandbox asks bex-api which workspace a key names and keeps the answer for a minute, so a replaced key stops working within that.

Example, 2026-12-18: the table was truncated. A workspace that made no sandbox call afterwards kept two suspended sandboxes metered for ten days although neither they nor their images existed any more. Such a sandbox now ends at its deadline, 30 days after its suspension, without a key (w6/493), which is still later than the first pass would have ended it.

### Imported images and sandbox snapshots

An imported sandbox image and a sandbox snapshot are rows of `bex-db` whose images lie on Zot's volume. When the new registry started without the old volume, the rows come back alone. An image still reads `succeeded` and a snapshot `available`, a sandbox from either fails, and the snapshot's storage is metered until it expires. bex-api fails a lost image only when it asks the registry for it, which most creates do not, and never a lost snapshot ([ADR104 § Images](../ADR104-sandbox-render-parity.md#images-w2m358), "A lost image"). So fail them all here, on the recovered Cluster, before bex-api starts on it.

**Nothing undoes this, so copy first whatever you still mean to copy.** That holds without this step too: once bex-api runs, it fails an image by itself as soon as someone asks for it and the registry answers that it does not know it. A volume, or single repositories, you want back must be in the new registry before then.

1. List what the new registry holds:

   ```bash
   kubectl -n bex-registry port-forward svc/zot 15000:5000 >/dev/null &
   sleep 3
   reader() { kubectl -n bex-registry get secret bex-sandbox-registry -o jsonpath="{.data.reader-$1}" | base64 -d; }
   date -u +%FT%TZ   # <listed at>
   printf 'user = "%s:%s"\n' "$(reader username)" "$(reader password)" |
     curl -fsS --config - http://127.0.0.1:15000/v2/_catalog |
     jq -r '"\(.repositories | length) repositories; held: " + ([.repositories[] | capture("/(images|snapshots)/(?<id>(sbb|snp)-[0-9a-v]{20})$").id] | join(","))'
   kill %1
   ```

   What follows `held:` is `<held>` below, empty when the registry holds none of them. No line at all means the registry did not answer: stop there, because an empty list would fail every image and snapshot.

2. Fail the rest. `<old registry stopped>` is when the old registry last ran: the customer pays for a snapshot's storage until then.

   ```sql
   -- on the RECOVERED Cluster
   BEGIN;
   UPDATE sandbox_builds
   SET status = 'failed', size_bytes = NULL, failure_code = 'internal_error', updated_at = now(),
       failure_reason = 'the stored image was lost because of an error on bex''s side; import it again'
   WHERE status = 'succeeded' AND deleted_at IS NULL
     AND finished_at < '<listed at>' AND id <> ALL('{<held>}');
   WITH lost AS (
     UPDATE sandbox_snapshots
     SET status = 'failed', error = 'the stored snapshot was lost because of an error on bex''s side'
     WHERE status = 'available' AND deleted_at IS NULL
       AND captured_at < '<listed at>' AND id <> ALL('{<held>}')
     RETURNING workspace_id, id)
   UPDATE sandbox_storage_objects o
   SET ended_at = greatest(o.started_at, date_trunc('second', timestamptz '<old registry stopped>'))
   FROM lost
   WHERE o.workspace_id = lost.workspace_id AND o.object_id = lost.id AND o.kind = 'snapshot' AND o.ended_at IS NULL;
   COMMIT;
   ```

   Before `COMMIT`, check the two row counts `psql` prints, the images and then the snapshots, against what the database held less what the registry holds. An import or a capture that was still running needs nothing: bex-api fails it itself, after 5 and 20 minutes.

If bex-api has already run on the recovered database, the step is the same: `<listed at>` leaves out what was imported or captured since. The snapshot hours it metered meanwhile stay in `usage_hourly`.

A customer then reads the image as `failed`, with a reason that says to import it again, and the same name and digest is a new import. A snapshot reads `failed` too, and a sandbox from either answers Render's `409`.

Example, 2026-12-18: the rebuild started with an empty registry and nobody ran such a step. Eleven days later an imported image from before still read `succeeded` and could start nothing (w3-routine/313).

## 4. Decide each kept object

**`reason="paused"`**: the recovered database recorded deleting it. Its prune runs when you unpause (step 5). Nothing to decide.

**`reason="no_tombstone"`**: an object with no row and no recorded delete, almost always one created after the restore point. Find whose it is:

```bash
kubectl -n <namespace> get app <name> -o jsonpath='{.metadata.labels}'   # bex.co/app-id, bex.co/tenant
kubectl get namespace <name> -o jsonpath='{.metadata.labels}'             # app.bex.co/workspace
```

Then decide, one object at a time:

- **Keep it, with its row.** Re-insert the row under the object's own id, so the projector adopts the object on its next pass instead of creating a second one. The source is the old database when it is readable (copy the `apps` or `tenants` row, and the rows that reference it, as they stood); without it, the App CR's spec carries the service's image, plan, commands and env-from Secret. A workspace's row comes before its services' rows. Tell the workspace's admins what was restored and what was lost.
- **Delete it by hand.** For an App: `kubectl -n <namespace> delete app <name>`; the operator's finalizer removes its Deployment, Service, routes and build artifacts. For a namespace: back up first. `kubectl delete namespace <name>` deletes every App, Secret and managed datastore in it, volumes included, and nothing brings them back. Before deleting a namespace, export its datastores (ADR031's Managed-Database recovery) unless its owner confirmed they are not wanted.

A service its owner re-creates through the dashboard gets a new id. The old CR stays a kept orphan until you delete it by hand.

**`reason="breaker"`**: one pass would have deleted in more than max(3, 10%) of the owned workspaces, so it deleted nothing. Either a legitimate bulk delete (an account deleted with many workspaces) or a bug that deleted rows in bulk. Compare the recorded deletes with what users did (`SELECT kind, id, deleted_at FROM projection_tombstones ORDER BY deleted_at DESC LIMIT 50`, the audit log). For a legitimate one, delete the objects by hand as above. The hold persists every pass until the pending deletes shrink back within the bound, so keep going until the counter shows the rest landing: waiting alone clears nothing.

## 5. Unpause

When every kept `no_tombstone` object is decided and the counter shows only `paused`, revert the step 1 commit. After the rollout, the alert clears within ten minutes once nothing is kept:

```bash
kubectl -n bex-system logs -l app.kubernetes.io/name=bex-api --tail=-1 | grep -c 'BEX_CP_PRUNE_PAUSED is set'   # 0
```

```promql
sum by (kind, reason) (increase(bex_controlplane_prune_refused_total[10m]))   # empty
```

## 6. Billing: choose the export floor and settle the gap

bex-api sends each `usage_hourly` row to Stripe once, about two days after its hour (`agent_model_cost_microusd` after about an hour), and marks it `emitted`. A recovered database has forgotten every mark made after the restore point, so rows Stripe already holds read `pending` again. Stripe refuses a repeated event only for 24 hours; after that, sending such a row again bills it twice. `BEX_STRIPE_EPOCH` is what prevents it: bex-api never sends an hour before it.

**Keep billing off until the floor is chosen.** Without the `bex-stripe` Secret bex-api still meters and sends nothing, and rows wait up to 34 days. The payment-method gate is off for that time too, and bex-api logs so. Set the floor first: `BEX_STRIPE_EPOCH` in `lego/operator/config/prod/api-settings.yaml`, shipped and deployed. Install the Secret last (`scripts/stripe-billing-secret.sh`, [Stripe setup §4](stripe-billing-setup.md#4-verify-test-mode-behavior)): with `DRY_RUN=1` it prints the `epoch=` the running bex-api has, which has to be the new floor.

**Write down three times while the old cluster can still tell you:**

| time | how to read it |
| --- | --- |
| **R**, the first hour the recovered database has not seen sent | `SELECT max(window_start) + interval '1 hour' FROM usage_hourly WHERE billing_export_state = 'emitted' AND kind <> 'agent_model_cost_microusd';` on the recovered Cluster, before the new bex-api sends anything |
| **S**, when the old bex-api last could send | when you scaled it to 0 or revoked its Stripe key, whichever came first. Do one of them before you start the new bex-api, and record the time: nothing else shows it once the old cluster is gone |
| **P**, the start of the open billing period | the current period's start on any live bex Subscription in the Stripe Dashboard |

**Choose the floor: the later of S − 48 h, rounded up to the hour, and P.**

- Hours from R to S − 48 h may already be in Stripe. They stay below the floor.
- Hours from S − 48 h on were never sent by the old cluster, except `agent_model_cost_microusd`, which it sent until about S − 1 h. Compare that meter in Stripe first when its rows in the recovered database reach past the floor.
- Hours before P belong to the previous invoice. Once it is final, Stripe adds a late event to no invoice, so sending them bills nothing and only makes the meter summary wrong. While it is still a draft (up to 72 hours after P with the [grace rule](stripe-billing-setup.md#invoice-finalization-grace-rule)), S − 48 h alone decides.
- The 48 h is the export seal ([ADR040 §3](../ADR040-billing-metronome.md)). If bex-api sends sooner than that by the time you read this, use its shortest delay instead.
- If S is unknown, read it from the old cluster's Prometheus data: the last increase of `bex_billing_operations_total{operation="meter_event",result="accepted"}`. Without that data, use the hour the new bex-api started, and treat everything from R on as possibly sent.

The floor is also where a new Subscription starts (`BackdateStartDate`), so it sets the day new customers are billed on. A floor equal to P keeps them on everyone else's day; any other floor gives workspaces that join later a billing day of their own.

**Settle what is left below the floor.** `BillingUsageBelowFloor` fires while such rows exist, for up to 34 days. Size them before deciding, because most are usually worth nothing:

```sql
SELECT window_start >= '<P>' AS open_period, kind, resource_kind, tier,
       count(*) AS rows, count(DISTINCT workspace_id) AS workspaces, sum(quantity) AS quantity
FROM usage_hourly u JOIN tenants t ON t.id = u.workspace_id
WHERE NOT t.billing_excluded AND billing_export_state = 'pending' AND NOT unbilled AND quantity > 0
  AND window_start >= now() - interval '34 days' AND window_start < '<BEX_STRIPE_EPOCH>'
GROUP BY 1, 2, 3, 4 ORDER BY 1, 2, 3, 4;
```

- The new cluster writes the hours between the restore point and its own start from an empty Prometheus. Service compute, egress and build rows there read 0 whatever ran, and datastore hours, and hours more than 48 h before its start, have no row at all. Only provisioned disks and sandbox snapshots carry a real quantity. That usage cannot be billed from the database.
- For possibly sent hours, only Stripe can tell. With a live key that may read billing meters, `BEX_STRIPE_ALLOW_LIVE=1 scripts/stripe-billing-reconcile.sh report <workspace> <start> <end>` compares each meter's rows with Stripe's summary: a Stripe total above the `emitted` rows is what the old cluster sent.
- The account owner decides what happens to each group: lower the floor for hours nobody sent in the open period (change only `BEX_STRIPE_EPOCH`, before that period ends), charge by hand on the next invoice, or write off. The default for a closed period is no retroactive charge ([ADR040 §3](../ADR040-billing-metronome.md)).

To write rows off, mark them `unbilled`: the usage page then shows them at $0, they are never sent whatever the floor becomes, and the alert ends. Leave out rows Stripe is shown to hold, which were billed; they drop out of the alert at 34 days. Compare the row count with the one the owner decided on before committing, and record the decision and the count in the restore's own record.

```sql
BEGIN;
UPDATE usage_hourly u SET unbilled = true
FROM tenants t
WHERE t.id = u.workspace_id AND NOT t.billing_excluded
  AND u.billing_export_state = 'pending' AND u.billing_export_attempted_at IS NULL
  AND u.window_start >= '<from>' AND u.window_start < '<to, at most BEX_STRIPE_EPOCH>';
COMMIT;
```

Example, 2026-12-18: the database came back as of 2026-12-15 09:24 UTC, the old cluster was still serving on 2026-12-17 at 06:33 UTC, and the floor was set to the rebuild, 2026-12-18 08:00 UTC. Of 12,689 rows below it, 592 worth $0.58 in all lay in the open period; the rest were zero, or in a closed period. The old cluster's metrics later showed S as 2026-12-17 22:30 UTC, so it had sent every hour up to 2026-12-15 22:00, and P, 2026-12-16 00:00, was the right floor (w9-routine/165).

## 7. Logs: put the last 30 days back

A new cluster's Loki starts empty, so every workspace reads only what was logged since the rebuild. This step is independent of the others, and there is no hurry: Loki takes in new lines meanwhile, and the restore adds the old ones beside them. It works from the backup described in [ADR031 § Log store restore](../ADR031-platform-data-backup.md#log-store-restore).

1. Once `monitoring/loki-0` runs, with `KUBECONFIG` on the new cluster, and the log store's reader key and `AGE_BACKUP_PRIVATE_KEY` in `.env`:

   ```bash
   bash scripts/ops/restore-loki.sh --pod monitoring/loki-0
   ```

   It restarts Loki when it is done, for about a minute, and exits 1 if an object could not be restored, naming it. Run it again to try those again. The last hours before the old cluster stopped are missing: up to four and a half.

2. Check in the dashboard that a service which existed before the rebuild shows log lines from before it.

3. The new cluster needs its own `monitoring/loki-backup-s3` before its backups run ([ADR031 § Log store](../ADR031-platform-data-backup.md#log-store)). It carries on in the same bucket: what the old cluster wrote stays until it is 30 days old.

## 8. Protect the log and metrics volumes

Do this as soon as Loki and Prometheus run, whether or not step 7 can: a new volume has no delete protection, and its PersistentVolume's reclaim policy is `Delete`, so removing the claim would destroy the logs, or the metrics, with it. With `HCLOUD_TOKEN` set:

```bash
for claim in storage-loki-0 prometheus-server; do
  hcloud volume list -l "pvc-namespace=monitoring,pvc-name=$claim" -o noheader -o columns=id,name,server,protection
done
hcloud volume enable-protection <id> delete   # for each volume attached to a server of the new cluster
```

List them again: the last column of both now reads `delete`. The volume can still move to another node and grow.

- **A planned removal** lifts it first, with `hcloud volume disable-protection <id> delete`.
- **Before you delete any volume, the old cluster's included**, ask which ones nobody uses. The script only reads, and reads `HCLOUD_TOKEN` from `.env` when it is unset:

  ```bash
  KUBECONFIG=<the new cluster's kubeconfig> python3 scripts/ops/hcloud_volumes.py
  ```

  - Delete only what it calls `unused`, and look for each id on the board first: `git grep <id> -- .pm`. Neither the script nor the protection knows who still needs what is on it.
  - `unsure`: no PersistentVolume has the volume, but its labels name a customer's claim or a claim of this cluster, or a server has it attached. Right after a rebuild, that is every disk not restored yet. Find out what is on it first; the line says where to start.
  - `released`: its PersistentVolume is kept on purpose. Whoever kept it decides.
  - No list: it could not read Hetzner or the cluster in full. Delete nothing until it can.
  - Do not judge by hand. A volume on no server may be a suspended service's disk, and ids alone do not match: most disks' PersistentVolumes name the volume `bounded-ext4-v1:<id>`.
  - Example, 2026-12-28: the old cluster's metrics volume was deleted with its other volumes while two items still relied on it, and the last 70 minutes of the old cluster's metrics, which nobody had copied, went with it.

## A backup, or an installation, older than 2026-12-14

bex-api once moved old data to its current shape in passes that ran at every start. The finished ones were deleted by `w27/m1140` (commit `53700fc778`) when production had nothing left for them, and the backups `bex-db` keeps (7 days) are all newer. Two cases still need them: restoring a database backup taken before 2026-12-14, and upgrading a self-hosted bex that last ran a build older than that.

Run the bex-api built from commit `1528a8dd18`, which still has every pass, against that database and cluster first. One start is enough: the passes finish within minutes, and one that fails logs `retrying next start`, so read the log (`kubectl -n bex-system logs deploy/bex-api | grep -iE 'backfill|compaction|spin-down window|retrying next start'`) and restart it until none does. Then deploy the current build.

| Data written before | Without its pass |
| --- | --- |
| 2026-08-08 | A deploy hook created earlier answers 404 until someone opens it on the service's Settings page |
| 2026-09-17 | An API key is listed as a workspace member |
| 2026-10-25 | An agent session's transcript is stored one row per chunk: it replays the same, from many more rows |
| 2026-11-05 | A workspace's own model key is stored but its agent sessions do not use it |
| 2026-11-08 | A skill version written by migration 0210 keeps the YAML that SQL rendered |
| 2026-11-18 | An API key stays a Developer whatever its creator's role is, and never follows it |
| 2026-11-22 | A workspace that turned models off reads as "Allow all models", and a model added to the catalog later is on there |
| 2026-12-11 | A resource created without a region records none; it reads back `oregon` either way |
| 2026-12-14 | A Free web service keeps a spin-down window other than 15 minutes |

The operator's part of the same clean-up is [registry-static-identity-migration](registry-static-identity-migration.md).

## Protection that does not depend on this runbook

- The `bex-db` Cluster carries `argocd.argoproj.io/sync-options: Delete=false` (`deploy/gitops/charts/bex-postgres/cluster.yaml`, pinned by `scripts/gitops-validate.sh`): Argo CD never deletes it on a prune or with its Application, because a re-created Cluster bootstraps through `initdb`, empty.
- Tombstones are kept 30 days (`store.ProjectionTombstoneRetention`), swept daily by bex-api's retention loop. A tombstone that ages out while its object still stands makes the object a kept orphan, never a surprise delete.
