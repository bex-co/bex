# Runbook: control-plane database restore cutover

**What it is:** bex-api reads and writes the CNPG `bex-db` Cluster in `bex-system` (`BEX_CP_DB_URI`), and projects it into the cluster: every `apps` row becomes an `App` CR, every `tenants` row its `<ws>` and `<ws>-sandbox` namespaces. [ADR031 § bex-db restore](../ADR031-platform-data-backup.md#bex-db-restore) builds a recovered Cluster from the backups. This runbook is the step after it: pointing bex-api at that Cluster without deleting anyone's service. Design: [ADR003 § Deleting only what the database deleted](../ADR003-control-plane.md#deleting-only-what-the-database-deleted-w10m778). Board: `w10/m778`.

## What bex-api does by itself

bex-api's two prunes delete an App CR or a tenant namespace only when the database it reads recorded deleting that service or workspace (a row in `projection_tombstones`, written by a trigger on every delete). Pointed at an empty, restored or foreign database, they delete nothing. Every owned object they keep is counted in `bex_controlplane_prune_refused_total{kind,reason}` and named once in bex-api's log, and `BexControlPlanePruneRefused` fires. Nobody's service stops because of a restore.

A restore still changes three things, and this runbook covers each:

- **Services and workspaces created after the restore point** have no row in the recovered database. Their objects keep running, unbilled and unmanaged (no deploys, no settings), as kept orphans (`reason="no_tombstone"`). Someone decides each one (step 4).
- **Services and workspaces deleted after the restore point** have their rows again. The projector creates their App CRs and namespaces again, and their owners are billed for them. Delete those rows before the cutover (step 2).
- **Everything else written after the restore point** is lost: deploys, settings, members, keys. That is ADR031's recovery point, not this runbook's.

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

Follow ADR031: point the GitOps Cluster and connection Secret at the recovered authority. bex-api restarts on the new `BEX_CP_DB_URI` and runs its migrations. Then watch what the prunes keep:

```bash
kubectl -n bex-system logs -l app.kubernetes.io/name=bex-api --tail=-1 | grep 'controlplane: keeping'
```

and in Grafana (bex-api + gateways, "Control-plane prunes kept instead of deleted") or Prometheus:

```promql
sum by (kind, reason) (increase(bex_controlplane_prune_refused_total[10m]))
```

Each log line names one kept object once per replica process: `keeping app <namespace>/<name> (<reason>)` or `keeping namespace /<name> (<reason>)`.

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

## Protection that does not depend on this runbook

- The `bex-db` Cluster carries `argocd.argoproj.io/sync-options: Delete=false` (`deploy/gitops/charts/bex-postgres/cluster.yaml`, pinned by `scripts/gitops-validate.sh`): Argo CD never deletes it on a prune or with its Application, because a re-created Cluster bootstraps through `initdb`, empty.
- Tombstones are kept 30 days (`store.ProjectionTombstoneRetention`), swept daily by bex-api's retention loop. A tombstone that ages out while its object still stands makes the object a kept orphan, never a surprise delete.
