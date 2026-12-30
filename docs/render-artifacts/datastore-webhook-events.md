# Render datastore outbound-webhook events

Captured 2026-07-15 from Render's public [Webhook documentation](https://render.com/docs/webhooks). This artifact pins the datastore portion of the outbound-webhook vocabulary used by bex.

## Payload contract

Every event uses Render's thin envelope:

```json
{
  "type": "postgres_created",
  "timestamp": "2026-07-15T12:00:00Z",
  "data": {
    "id": "evt-…",
    "serviceId": "dpg-…",
    "serviceName": "orders"
  }
}
```

`data.status` appears only on the documented ended events that define it. None of the datastore events implemented here carries status.

## Official vocabulary

Render documents these Postgres-specific types:

- `postgres_available`
- `postgres_backup_completed`
- `postgres_backup_failed`
- `postgres_backup_started`
- `postgres_cluster_leader_changed`
- `postgres_connection_pool_changed`
- `postgres_connection_pool_enabled_changed`
- `postgres_created`
- `postgres_credentials_created`
- `postgres_credentials_deleted`
- `postgres_disk_size_changed`
- `postgres_ha_status_changed`
- `postgres_pitr_checkpoint_completed`
- `postgres_pitr_checkpoint_failed`
- `postgres_pitr_checkpoint_started`
- `postgres_restarted`
- `postgres_restore_failed`
- `postgres_restore_succeeded`
- `postgres_unavailable`
- `postgres_upgrade_failed`
- `postgres_upgrade_started`
- `postgres_upgrade_succeeded`
- `postgres_read_replica_stale`
- `postgres_read_replicas_changed`
- `postgres_wal_archive_failed`
- `postgres_disk_autoscaling_enabled_changed`

Render documents only these Key Value-specific types:

- `key_value_available`
- `key_value_config_restart`
- `key_value_unhealthy`

Render separately documents the generic `plan_changed` type for an instance-type change. It does not publish a datastore-specific plan-change name; bex applies that exact generic type when a managed datastore's plan changes. This is an inference from the shared thin `serviceId` payload and instance-type semantics, recorded explicitly rather than presented as a datastore-specific promise in Render's prose.

The official list contains no managed-datastore suspend, resume, or delete event type, and no Key Value create event type. bex does not invent names for those lifecycle writes.

## Sourceable bex mapping

| Render type | Durable bex source |
| --- | --- |
| `postgres_created` | Successful Postgres CR creation |
| `postgres_restarted` | Successful Postgres restart-request write |
| `postgres_credentials_created` | Successful managed-role creation |
| `postgres_credentials_deleted` | Successful managed-role deletion |
| `postgres_backup_started` | Successful export/backup-request write |
| `plan_changed` | Successful changed plan write for a service, Postgres, or KV |
| `postgres_ha_status_changed` | Successful PATCH that changed high availability (w3-routine/m82) |
| `postgres_connection_pool_enabled_changed` | Successful PATCH that toggled the PgBouncer pooler (w3-routine/m82) |
| `postgres_disk_size_changed` | Successful PATCH that changed the disk size (w3-routine/m82) |
| `postgres_read_replicas_changed` | Successful PATCH that changed the read replica set (w5/m138) |
| `postgres_disk_autoscaling_enabled_changed` | Successful PATCH that toggled disk autoscaling (w5/m138) |
| `key_value_config_restart` | Successful PATCH of `persistenceMode`, which the operator folds into the Valkey StatefulSet's args and therefore rolls the pod (w3-routine/m82). A `maxmemoryPolicy` change alone is applied with `CONFIG SET`, restarts nothing, and is no config restart (w4/m330) |

Each successful write records one fixed, typed audit effect after the Kubernetes mutation succeeds. The existing durable webhook worker projects that row, so the delivery queue, retry behavior, and signing path remain shared with service events. The payload's `serviceId` is the immutable `dpg-…` or `red-…` resource id; `serviceName` is captured in the same audit row so a later rename cannot rewrite historical deliveries. The four w3-routine/m82 configuration events additionally carry the value the field was set **to** in `GET /v1/events/{id}`'s `details`.

## Observed datastore facts (w3-routine/m82)

The status-transition types below are no longer omitted. `datastore_event_facts` (migration 0107) is the Database/KeyValue twin of `service_event_facts`: the control-plane reconciler derives a small typed snapshot from `Database`/`KeyValue` status on each pass and records only the edges it crossed, against a per-datastore checkpoint. That is what makes a level-triggered 30-second poll emit one event per transition rather than one per tick, and it keeps the operator mechanism-only — bex-api observes the CR, the operator never writes to the control plane.

| Render type | Durable bex source |
| --- | --- |
| `postgres_unavailable` / `postgres_available` | Ready-condition availability edge on a `Database`, latched through the checkpoint |
| `key_value_unhealthy` / `key_value_available` | The same edge on a `KeyValue`, under Render's own asymmetric spelling |
| `postgres_backup_completed` / `postgres_backup_failed` | A logical export reaching `available` / `failed` in `Database.status.exports[]` (w5/m141). Render defines these as "a manually triggered export"; before w5/m141 bex emitted them for CNPG base backups |
| `postgres_pitr_checkpoint_started` / `_completed` / `_failed` | A CNPG base backup — nightly or the post-upgrade one — starting (`Database.status.activeBackup`) and finishing (`status.lastBackup`), w5/m141. Every checkpoint reports its start: a backup that starts and ends between two control-plane passes (seconds on a small database) gets its start from `status.lastBackup.startedAt` ahead of its outcome |
| `postgres_wal_archive_failed` | The `WALArchiving` condition (mirroring CNPG's `ContinuousArchiving`, or reason `WALArchiveStalled` when the operator sees segments waiting with nothing archived for 15 minutes — a hung archive CNPG still reports as working, w5/175) turning False on a backup-enabled database; once per failure, re-armed on recovery, silent while suspended, upgrading or restoring (w5/m141), and for the first 90 s of a failure that begins with a failover, which by itself stops archiving for a second or two (w6/516) |
| `postgres_restore_succeeded` / `postgres_restore_failed` | Terminal outcome of a `Database` created as a recovery target |
| `postgres_upgrade_started` / `postgres_upgrade_succeeded` / `postgres_upgrade_failed` | Major-version transition between `spec.version` and the observed current version |
| `postgres_cluster_leader_changed` | `Database.status.currentPrimary` moving to another instance — an automatic failover or the `failover` verb's switchover (w2/m171). One event per promotion: the first primary a database reports (its creation) records nothing, a resync or an unrelated status change records nothing, and the operator's projection of CNPG's `currentPrimaryTimestamp` orders observations, so an older read committed late by another bex-api replica cannot record a change back. `details.leaderId` is the new primary instance (Render's only detail field for this type) |
| `postgres_read_replica_stale` | A named read replica's `Database.status.readReplicaStatuses[]` entry flipping `syncing: false` after its CNPG instance manager (`/pg/status`) reports `!isWalReceiverActive \|\| replayPaused` continuously for 2 minutes (w4/m511, ADR009 § Stale read-replica detection). One event per `(replica, syncStoppedAt)` episode with `details: {}` (Render's empty member); recovery records nothing and re-arms the latch for a subsequent episode. Initial sync, suspension, and brief failover dips (< 2 minutes) record nothing |

Two rules keep availability truthful rather than noisy. A datastore that has never reported Ready is **provisioning, not down** — the outage edge arms only after the first healthy observation, because a CNPG cluster with zero ready instances reports the same phase whether it is being created or has just lost its only instance. And a **suspended** datastore is intentional downtime: it is observed availability-empty, never unavailable.

## Honest omissions

`postgres_connection_pool_changed` (bex's pooler is on/off only, and that toggle has its own event) still requires a feature bex does not yet implement. It is not approximated by request acceptance.
