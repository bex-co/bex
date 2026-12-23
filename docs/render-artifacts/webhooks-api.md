# Render outbound webhooks API contract

Captured 2026-08-16 from Render's [webhook guide](https://render.com/docs/webhooks), [public OpenAPI document](https://api-docs.render.com/openapi/render-public-api-1.json), and the create/list/retrieve/update/delete/history references linked from the OpenAPI operations. The single-event retrieval contract was rechecked against the live official OpenAPI on 2026-08-17 for `w8-routine/m24`: the route, identifier pattern, required response fields, and error set were unchanged, while the event enum had added `artifact_fetch_failed` and `artifact_source_changed` to the repository's prior 65-value snapshot. Attempt-history behavior was rechecked on 2026-08-17 against the official guide and Render's official [Recent deliveries walkthrough](https://render.com/blog/light-up-your-builds-with-render-webhooks): the dashboard shows every send attempt, expands the JSON request and endpoint response, and offers Resend. An authenticated dashboard walk on 2026-08-17 separately captured 64 picker values; it must not be conflated with either the 67-value OpenAPI enum or the 62-value prose guide. `w4/m83` rechecked the live official sources plus the history operation on 2026-08-17: Render still publishes no queue-depth limit, overflow status, or cross-workspace scheduling order. This is the dated compatibility fixture for `w2/m70`, `w8-routine/m24`, `w8-routine/m25`, `w8-routine/m26`, and `w4/m83`.

## Wire contract

All management routes are under `/v1/webhooks`.

| Operation | Render request | Render success |
| --- | --- | --- |
| Create `POST /webhooks` | Required `ownerId`, unique non-empty `name`, public HTTPS `url`, `enabled`, and `eventFilter`. An empty `eventFilter` means every supported event. | `201` webhook object. |
| List `GET /webhooks` | Optional repeated `ownerId`, opaque `cursor`, and `limit` (default 20, range 1–100). | `[{webhook, cursor}]`. |
| Get `GET /webhooks/{id}` | Path id. | Webhook object. |
| Patch `PATCH /webhooks/{id}` | Any subset of `name`, `url`, `enabled`, and `eventFilter`; an explicitly empty filter still means all events. | Updated webhook object. |
| Delete `DELETE /webhooks/{id}` | Path id. | `204` with no body. |
| History `GET /webhooks/{id}/events` | Optional ISO-8601 `sentBefore`/`sentAfter`, opaque `cursor`, and `limit` (default 20, range 1–100). | `[{webhookEvent, cursor}]`. |

The Render webhook object requires `id`, `name`, `url`, `secret`, `enabled`, and `eventFilter`. A history item requires `id`, `eventId`, `eventType`, and `sentAt`, and can include `statusCode`, `responseBody`, or `error`. The list cursors are keyset tokens carried beside each object. Render's API schema returns `secret` on create, list, get, and patch because those operations share the same response schema.

Since w3-routine/m282 (2026-11-08) bex returns the stored `whsec_…` secret on create, list, get and patch, as Render does, to a caller who may manage the workspace's webhooks. Any other caller reads `"secret": ""` and the redacted origin in place of the exact destination: the secret forges deliveries, and Render's schema requires the string, which Render's Python SDK raises `KeyError` without (w22/094, 2026-12-14). What Render itself answers a member is unverified; a capture needs a member's Render API key (w10/blocked/002's gate). The earlier mint-once divergence (w1/m49/t006, 2026-07-17) is withdrawn under the parity-first rule (ADR008), since ADR018 recorded no signed-off divergence. GraphQL and MCP keep their native `eventTypes` spelling and return the secret by the same rule, calling the same core verbs.

Render's prose requires a publicly reachable HTTPS destination ("This must be a URL that's reachable over the public internet", [webhook guide](https://render.com/docs/webhooks), reread 2026-12-23). bex refuses any other destination when it is saved: REST create and PATCH, GraphQL `createWebhookEndpoint` and `updateWebhookEndpoint`, and MCP `create_webhook_endpoint` and `update_webhook_endpoint` answer one 400 `WEBHOOK_URL_INVALID` with params `field: url` and `reason: not_public` for a host that is, or resolves to, a loopback, private, link-local or otherwise non-public address, or that is a single-label name or ends in a local, internal or cluster suffix (`netutil.UnsafeOriginHost` and `UnsafeOriginIP`). A name that does not resolve at save is kept, and its sends fail in the delivery history. The dashboard shows the refusal beside the URL field. Render's OpenAPI documents only a generic 400 for create, and no capture of Render's own refusal exists, so the code and message are bex's. The delivery dialer still applies the same policy at every send.

A notification is a Standard Webhooks signed HTTPS `POST` with `webhook-id`, `webhook-timestamp`, and `webhook-signature`. Its thin JSON body is `{type, timestamp, data: {id, serviceId, serviceName, status?}}`; `data.status` is documented for `build_ended`, `deploy_ended`, `cron_job_run_ended`, and `job_run_ended`, with `succeeded`, `failed`, or `canceled` values.

### Concurrent edits

[Render's PATCH reference](https://api-docs.render.com/reference/update-webhook) lists four optional fields and defines an empty `eventFilter` as all events. Its [retry guide](https://render.com/docs/webhooks#delivery-failures-and-retries) describes automatic disable after exhaustion and re-enabling from Settings. Neither specifies how simultaneous edits are ordered.

On 2026-12-12 (w5/m1030), local PostgreSQL 17 tests paused one REST request at the store while another committed. In both orders, the last response and a fresh GET included the new name, destination, event filter and disabled state. A rename also preserved an automatic disable and its closed eligibility interval. Failure notices stayed suppressed until an actual re-enable. A delegated caller could repeat the current URL and received a redacted response. The same request after a concurrent destination change returned 403 without applying any fields.

`TestWebhookPatchFiltersAcrossAdapters` and `TestEveryEnabledStateAdapterShapesTheSameEligibility` exercised REST, GraphQL update and toggle, and MCP update. Omitting a filter kept the subscription. Empty lists and REST `eventFilter: null` from the Terraform provider selected all events. Dashboard Settings component and hook tests used mocked dependencies to verify that Save sends only edited fields and All events sends an empty list. These checks cover bex's implementation. No live Render race was attempted.

### Observed datastore names

[Render’s request fields](https://render.com/docs/webhooks#request-body) distinguish the name (`data.serviceName`), resource ID (`data.serviceId`) and event ID (`data.id`). Its [change history](https://render.com/docs/webhooks#history-of-webhook-event-changes) dates names on all event payloads to 2025-11-10. Render’s [Postgres events](https://render.com/docs/webhooks#render-postgres) include `postgres_backup_failed` for a failed export.

bex records the display name when it observes a Postgres or Key Value transition. A rename affects later events. A fact saved without a name uses its resource ID. The same feed supplies opted-in push text, while IDs determine the route. This timing, push behavior and the extra `serviceName` field on REST history are bex choices. The comparison covers Render’s published contract. We did not test a rename on Render.

On 2026-12-12, `TestDatastoreAlertNamesSurviveRenameAndDeletion` drove Kubernetes fixtures through the reconciler and PostgreSQL 17. A local HTTPS receiver checked signatures for both outages, both recoveries, a failed export and a legacy fact. Each event ID resolved through the REST endpoint in its workspace, and the store refused the other workspace’s lookup. After deleting the fixtures, six retries and one Resend kept the original bytes. REST, GraphQL and MCP history agreed with the receiver. Separate Activity component and push worker tests checked the label, ID fallback, opt-ins and links.

### Event hydration

The notification is deliberately thin. Its `webhook-id` and `data.id` are the same `evt-…` identity, which an authenticated receiver passes to `GET /v1/events/{eventId}` to retrieve the full event. Render's pinned path parameter matches `^evt-[0-9a-z]{20}$`. A successful response is the bare event object—not a cursor wrapper—and requires `id`, `timestamp`, `serviceId`, `type`, and `details`. The OpenAPI operation also declares 400, 401, 403, 404, 406, 410, 429, 500, and 503 responses. Bex additionally accepts optional `ownerId` on this read so a dashboard link can name a non-default selected workspace; the membership check and owner-safe 404 remain authoritative.

bex keeps that receiver workflow across all 53 event types it advertises, including datastore events that have no service-scoped activity-list home — both the audit-derived ones and, since w3-routine/m82, the observed `datastore_event_facts` rows (availability, backup, restore, major upgrade). The event index writes every managed-datastore fact under the same `fact:<source_key>` identity an App fact uses, and the by-id lookup joins both fact tables, so a `dpg-…`/`red-…` notification hydrates by the id it delivered instead of resolving to a not-found. The global lookup is indexed and owner-scoped: it authorizes the caller's effective workspace before fetching its event, returns the same safe not-found response for missing and foreign IDs, and returns 503 when the control-plane store is unwired. REST uses Render's route and object; GraphQL `serviceEvent(id:)` and MCP `get_service_event` are bex extensions over the same lookup. The signing secret authenticates the webhook body only—it is not a credential for the retrieval request.

The receiver must return 2xx within 15 seconds. Render makes **at most eight attempts total** per notification, emails after the third failure, uses exponential backoff with the last attempt about 33 hours after the first, and disables the webhook only after all attempts fail. “Eight attempts” is not an initial request plus eight retries.

### Immutable attempts and Resend

Render's history item is a **send attempt**, not a mutable notification summary. One source event fan-out creates one logical endpoint notification; its initial send and every automatic retry appear as separate rows with their own history `id` and `sentAt`. They retain the notification's `eventId` and byte-identical request body. `webhook-id` therefore stays equal to that `eventId`, while each send mints its own `webhook-timestamp` and signature. A failed HTTP exchange or transport error belongs under **Failed immediately**, even while the logical notification has another retry scheduled.

The public REST history envelope remains `[{webhookEvent,cursor}]`, with each immutable attempt projected onto Render's documented `id`, `eventId`, `eventType`, `sentAt`, `statusCode`, `responseBody`, and `error` fields. bex additionally accepts `status=delivered|failed` on that list as a documented query extension used by its dashboard; it does not change the item or cursor envelope.

Render documents Resend as a dashboard action but publishes no public REST, GraphQL, or MCP replay operation. bex labels all three replay adapters as extensions over one admin-authorized core verb:

- REST `POST /v1/webhooks/{endpointId}/events/{attemptId}/resend` requires `Idempotency-Key` and returns `202` with the queued attempt reservation.
- GraphQL `resendWebhookDelivery(endpointId:, attemptId:, ownerId:, idempotencyKey:)` returns the same `WebhookDelivery` reservation.
- MCP `resend_webhook_delivery` takes the same endpoint, attempt, and idempotency identities.

The richer GraphQL/MCP `WebhookDelivery` view carries `attemptNumber`, attempt `status`, `statusCode`/`transportError`, bounded `requestBody` and `responseBody`, `sentAt`, plus the logical parent's `parentStatus` and `nextAttemptAt`. It never carries the signing secret. Resend is endpoint- and workspace-scoped, refuses deleted/foreign/disabled targets safely, and deduplicates concurrent submission of the same idempotency key. It reuses the original source `eventId` and stored payload bytes but is signed at the actual new send time. A successful manual attempt closes the logical notification so its superseded automatic retry is not sent later.

The durable model mirrors that distinction: `webhook_deliveries` owns notification uniqueness, payload, retry schedule, and terminal state; append-only attempt evidence owns each exchange outcome. The migration preserves every legacy row as one logical notification and backfills its latest recorded exchange as one attempt. Endpoint deletion cascades through both levels. Retention deletes whole notification subtrees, so attempts and payloads cannot be orphaned.

### Changes during delivery

[Render's update API](https://api-docs.render.com/reference/update-webhook) accepts `enabled` and `url`. Its [webhook guide](https://render.com/docs/webhooks#delivery-failures-and-retries) describes automatic disable after a notification exhausts its attempts and re-enabling from Settings. Neither defines a cutoff for a batch that a worker has already claimed. No authenticated Render race was run.

bex makes that decision when a sender becomes available, before signing. A request that passes this check can finish. Disabling releases the leases on waiting attempts without recording a send or spending a retry. Re-enabling lets the next poll deliver them to the current URL. Deletion removes the reservations. Events that occur during a disabled interval remain ineligible ([ADR052](../ADR052-notifications.md)).

Verified locally on 2026-12-12 (w5/m1029) with PostgreSQL 17 and an HTTPS receiver. `TestWebhookChangesWhileWaitingForASendSlot` held eight requests out of 50. REST `PATCH`, GraphQL `setWebhookEndpointEnabled` and MCP `update_webhook_endpoint` each stopped the other 42. The dashboard's `webhookDeliveries` query returned eight rows while disabled and 50 after re-enable. Two workers sent each remaining event ID and body once. The same test covers a URL edit while enabled, deletion and automatic disable on the eighth failure. `TestWebhookAttemptLedgerAndResend` checks the manual reservation and its parked automatic retry. Dashboard Settings and Activity were exercised separately in component tests with mocked hooks.

### Bounded admission and fair scheduling (bex extension)

Render's public guide promises destination plan gates (one URL on Pro and up to 100 on Scale/Enterprise), the 15-second/eight-attempt retry contract, and the delivery-history behavior above. Its public API describes history as events that have actually been sent. Neither source exposes a notification-backlog quota, an overflow object/status, or a cross-workspace claim order. The exact implementation behind those boundaries is therefore not a capturable Render contract.

bex adds an operator-owned safety ceiling of 10,000 open logical notifications per workspace (`BEX_MAX_WEBHOOK_DELIVERIES_PER_WORKSPACE`; `0` disables) and round-robin workspace ranking for due attempts. This is a deliberate internal multi-tenant extension, not a customer-visible Render field or quota API. A capped projection advances the source-event watermark and leaves the source deploy/resource mutation's ordinary success response unchanged. Because no network send was reserved or attempted, no parent or attempt is exposed by REST, GraphQL, MCP, or the dashboard. This agrees with Render's sent-attempt history semantics rather than manufacturing a Failed row for an exchange that never happened. Admitted work retains the exact public attempt/history, signature, retry, and Resend behavior above; fair selection changes only which workspace receives the next worker slot.

## 2026-08-17 live 67-value API enum

The following list is generated from the 2026-08-17 live OpenAPI schema at `GET /events/{eventId}`. It is the fixture vocabulary, in the schema's order:

1. `artifact_fetch_failed`
2. `artifact_source_changed`
3. `autoscaling_config_changed`
4. `autoscaling_ended`
5. `autoscaling_started`
6. `branch_deleted`
7. `build_ended`
8. `build_started`
9. `commit_ignored`
10. `cron_job_run_ended`
11. `cron_job_run_started`
12. `deploy_ended`
13. `deploy_started`
14. `disk_created`
15. `disk_updated`
16. `disk_deleted`
17. `image_pull_failed`
18. `instance_count_changed`
19. `job_run_ended`
20. `maintenance_mode_enabled`
21. `maintenance_mode_uri_updated`
22. `maintenance_ended`
23. `maintenance_started`
24. `pipeline_minutes_exhausted`
25. `plan_changed`
26. `pre_deploy_ended`
27. `pre_deploy_started`
28. `server_available`
29. `server_failed`
30. `server_hardware_failure`
31. `server_restarted`
32. `service_resumed`
33. `service_suspended`
34. `zero_downtime_redeploy_ended`
35. `zero_downtime_redeploy_started`
36. `edge_cache_enabled`
37. `edge_cache_disabled`
38. `edge_cache_purged`
39. `auto_deploy_disabled`
40. `auto_deploy_enabled`
41. `postgres_available`
42. `postgres_backup_completed`
43. `postgres_backup_failed`
44. `postgres_backup_started`
45. `postgres_cluster_leader_changed`
46. `postgres_connection_pool_changed`
47. `postgres_connection_pool_enabled_changed`
48. `postgres_created`
49. `postgres_disk_size_changed`
50. `postgres_disk_autoscaling_enabled_changed`
51. `postgres_ha_status_changed`
52. `postgres_restarted`
53. `postgres_unavailable`
54. `postgres_upgrade_failed`
55. `postgres_upgrade_started`
56. `postgres_upgrade_succeeded`
57. `postgres_restore_failed`
58. `postgres_restore_succeeded`
59. `postgres_read_replicas_changed`
60. `postgres_pitr_checkpoint_started`
61. `postgres_pitr_checkpoint_failed`
62. `postgres_pitr_checkpoint_completed`
63. `postgres_read_replica_stale`
64. `postgres_wal_archive_failed`
65. `key_value_available`
66. `key_value_config_restart`
67. `key_value_unhealthy`

### Source drift inside Render's own contract

The captured Render prose guide listed 62 event types. It includes `postgres_credentials_created` and `postgres_credentials_deleted`, which are absent from the OpenAPI enum. bex keeps the two Postgres credential events as documented extensions backed by audited changes.

The 2026-08-17 authenticated dashboard picker captured 64 values. The OpenAPI values absent from that capture are `artifact_fetch_failed`, `artifact_source_changed`, `disk_snapshot_restored`, `edge_cache_disabled`, `edge_cache_enabled`, `edge_cache_purged`, `plan_changed`, and `workflow_version_ended`. The capture's picker-only values are `instance_type_changed`, `postgres_credentials_created`, and `postgres_credentials_deleted`. bex serves `plan_changed` and labels it “Plan Changed.” The edge-cache events are accepted and delivered by the API, and the picker labels them on existing API subscriptions. The picker offers `pipeline_minutes_exhausted` under Deploy. The December OpenAPI capture added `workflow_version_ended` to the stored filter vocabulary. Delivery depends on Render Workflows, which is outside bex's supported scope. See the [2026-12-10 normalized fixture](fixtures/render-webhook-vocabulary-2026-12-10.json).

`scripts/render-schema-drift.sh` checks the order and contents of all 69 OpenAPI values in the weekly schema drift workflow. The tests check the captured picker against its recorded 64 values and require a disposition for each supported or omitted event.

## 2026-08-16 bex diff, implementation, and disposition

The baseline was computed from `internal/webhooks.EventTypes`, not from prior ADR prose. Before m70, bex advertises 24 types: 21 overlap the API enum, 46 API values are missing, and three are absent from the API enum. The three are `branch_changed` (a bex extension) and the two prose-documented Postgres credential events above.

| Disposition | Exact types / behavior | Reason |
| --- | --- | --- | --- | --- |
| Implement now from existing durable facts (`t002`) | `branch_deleted`, `build_started`, `build_ended`, `pre_deploy_started`, `pre_deploy_ended`, `job_run_ended` | `service_event_facts` already stores these transitions and checked terminal outcomes; the outbound projector currently drops them. |
| Implement now from an existing discriminated audit row (`t002`) | `auto_deploy_enabled`, `auto_deploy_disabled` | `apps.SetAutoDeploy` already records the resulting boolean. One intent verb must project the correct outcome instead of inventing two verbs. |
| Correct the producer (`t003`) | `cron_job_run_started`, `cron_job_run_ended` | Already advertised, but currently derived from trigger/cancel intent. Reconcile observed `App.status.runs` so scheduled and manual runs both emit, cancellation emits only after terminal observation, and the ended payload has status. |
| Preserve truthful current coverage | `autoscaling_config_changed`, `autoscaling_started`, `autoscaling_ended`, `commit_ignored`, `deploy_started`, `deploy_ended`, `disk_created`, `disk_deleted`, `disk_updated`, `image_pull_failed`, `instance_count_changed`, `maintenance_mode_enabled`, `maintenance_mode_uri_updated`, `plan_changed`, `postgres_backup_started`, `postgres_created`, `postgres_restarted`, `server_available`, `server_failed`, `server_restarted`, `service_resumed`, `service_suspended` | Existing deploy, audit, or typed-fact sources. Persistent-disk create/update/delete (ADR082) project from `apps.AddDisk` / `apps.UpdateDisk` / `apps.DeleteDisk` under Render's spellings (w8-routine/m34). |
| Preserve explicit bex extension | `branch_changed` | bex has a durable Git branch-change fact; Render's public API has only branch deletion. |
| Preserve Render-prose/documented extensions | `postgres_credentials_created`, `postgres_credentials_deleted` | Truthful audited producers and still named in Render's webhook guide, despite omission from its OpenAPI enum. |
| Implement from discriminated audit rows (`w9-routine/m345`) | `edge_cache_enabled`, `edge_cache_disabled`, `edge_cache_purged` | Edge caching shipped in w5/m151. An `apps.SetCacheProfile` row records whether the save turned caching on or off as the operator runs it (`AppSpec.ServesEdgeCache`; `audit_events.edge_cache_enabled_to`, migration 0238), the `auto_deploy_enabled` pattern; a save that keeps caching on (`origin-controlled` ⇄ `origin-controlled-all`) records no toggle and is no event, as Render has none. `apps.PurgeCache` is `edge_cache_purged`. `details.trigger` is Render's `{manual, user, system}`: a caller's own save or purge is `manual: true`, `system: false`, `user` the caller. Since w9-routine/088 a plan change to Free that stops a saved profile's cache, or back to a paid plan that restarts it, is delivered as `edge_cache_disabled` / `edge_cache_enabled` from its own `apps.SetPlanEdgeCache` row, beside the change's `plan_changed`; its `data.id` hydrates to `manual: false`, `system: true`, `user` the member who changed the plan. This is bex's recommendation under ADR008 § Render parity first; Render documents only that free web services cannot cache, so its own behaviour is unverified. |
| Implement from an observed deploy-close fact (`w9-routine/m345`) | `pipeline_minutes_exhausted` | Pipeline minutes shipped in w6/m308: the operator refuses a build with `BuildMinutesExhausted` and the deploy closes `build_failed`. The control-plane reconciler, closing that deploy, records one `pipeline_minutes_exhausted` fact per refused deploy, dated when it first observes the refusal, before the close; `deploy_ended` (failed) is still delivered beside it. `details.buildId` is the deploy (bex's build is its deploy's own) and `details.trigger` that deploy's trigger. A pre-deploy run refused for minutes is not this event: Render's names a build. |
| Implement from an observed drain-guard handover (`w4/m504`) | `zero_downtime_redeploy_started`, `zero_downtime_redeploy_ended` | drain-guard (w1/m186, w1/m187) rolls each single-instance non-`Recreate` App off a node before a CAPI Machine deletion or a Cluster Autoscaler scale-down by setting `drain-guard.bex.co/evacuated-from`. The App reconciler records the transition on `App.status.platformRedeploy` (keyed by node + Deployment generation, trigger `node_replacement` or `node_consolidation` from the node's taints; ended when the rollout completes or the old pod is gone after hold expiry), and the control-plane reconciler writes idempotent `service_event_facts` rows (`zdr:<app>:<transition>:started\|ended`). `GET /v1/events/{id}` returns `{trigger}` on started (bex's trigger strings, unverified against Render) and `{}` on ended; disk-attached (`Recreate`) services record neither. |
| Implement from build-source links and pull failures (`w4/m510`) | `artifact_source_changed`, `artifact_fetch_failed` | Build Sources shipped in w2/m254 (ADR097). Every service build-source link change (attach, switch, or detach — via `PATCH /v1/services/{id}`, `POST /v1/build-sources` `serviceIds`, `SetSourceAndRegistryCredential` unlink, or Blueprint sync) writes one `apps.LinkBuildSource` audit row with `build_source_from`/`build_source_to` (migration 0306), projected as `artifact_source_changed` with `{fromBuildSourceId?, toBuildSourceId?}` (absent side omitted) instead of `source_changed`. A deploy (or served release) of a build-source build whose image cannot be pulled writes one idempotent `artifact_fetch_failed` fact carrying `{buildId, message}` instead of `image_pull_failed` (**unverified against Render** whether Render emits `artifact_fetch_failed` in place of or alongside `image_pull_failed`, `w10/blocked/002`). |
| Repository anti-goal; accept in filters, never advertise or fabricate | `maintenance_started`, `maintenance_ended` | Provider maintenance orchestration remains a rejected product surface in `.pm/DO_NOT_DO.md` (Maintenance runs). Since `w4/709` (2026-11-19), webhook `eventFilter` accepts, stores, and reads them back on REST, GraphQL, and MCP so Render configurations apply without 400, while `EventTypes` and the dashboard create picker never advertise them. (Persistent disks were reopened by ADR082; their Render event types moved to "Preserve truthful current coverage" in w8-routine/m34. `server_hardware_failure` was reopened by w5/m142, 2026-10-25, and is now produced for an instance lost with its node. Edge caching and cache purge were reopened by w5/m151 and their events added by w9-routine/m345. `zero_downtime_redeploy_*` moved to the drain-guard row in w4/m504 once drain-guard supplied a real platform handover source.) |
| Implement from typed datastore audit effects (`w3-routine/m82 t003`, `w5/m138`) | `postgres_ha_status_changed`, `postgres_connection_pool_enabled_changed`, `postgres_disk_size_changed`, `key_value_config_restart`; `postgres_read_replicas_changed`, `postgres_disk_autoscaling_enabled_changed` (w5/m138; the autoscaling row names only the database, as Render has no details for it) | Each is produced by a successful datastore PATCH that changed exactly that setting. Since w4/m379 `GET /v1/events/{id}` returns Render's `details` member for each: `postgres_connection_pool_enabled_changed {user, enabled}`, `postgres_disk_size_changed {user, fromDiskSize, toDiskSize}`, `postgres_ha_status_changed {fromStatus, toStatus}` (`enabled`/`disabled`), `postgres_read_replicas_changed {fromReplicas, toReplicas}`, and `key_value_config_restart {reason: "config_change", message}`, the message naming the persistence mode the instance restarted into. `postgres_created` and `postgres_restarted` carry `user`, and the `postgres_upgrade_*` facts `fromVersion`/`toVersion`. A row recorded before its from-value was carries only the to-side. `key_value_config_restart` was verified against the mechanism first: the operator folds `maxmemoryPolicy`/`persistenceMode` into the Valkey StatefulSet's container args, so changing either really does roll the pod. |
| Implement from observed datastore facts (`w3-routine/m82 t001`–`t004`, `w4/m511`) | `postgres_unavailable`, `postgres_available`, `key_value_unhealthy`, `key_value_available`; `postgres_backup_completed`, `postgres_backup_failed` (exports since w5/m141); `postgres_pitr_checkpoint_started`, `postgres_pitr_checkpoint_completed`, `postgres_pitr_checkpoint_failed`, `postgres_wal_archive_failed` (w5/m141: base backups and the WALArchiving condition); `postgres_restore_succeeded`, `postgres_restore_failed`; `postgres_upgrade_started`, `postgres_upgrade_succeeded`, `postgres_upgrade_failed`; `postgres_cluster_leader_changed` (w2/m171: a change of `Database.status.currentPrimary`, ordered by CNPG's promotion time; `details.leaderId` is the new primary); `postgres_read_replica_stale` (w4/m511: a ready read replica whose CNPG instance manager reports `!isWalReceiverActive |  | replayPaused`continuously for 2 minutes on`Database.status.readReplicaStatuses[]`, one fact per `(replica, syncStoppedAt)`episode with`details: {}`, re-armed on recovery) | The durable source these were waiting on now exists: `datastore_event_facts` (migration 0107) is the Database/KeyValue twin of `service_event_facts`, written by the control-plane reconciler from typed CR status against a per-datastore checkpoint, so a level-triggered resync records one edge rather than one per tick. Availability arms only after the first observed healthy state (provisioning is not an outage) and a suspended datastore is never reported unavailable. |
| No truthful producer; accept in filters, never advertise | `postgres_connection_pool_changed` | The underlying product exists, but bex's pooler is on/off only (covered by `postgres_connection_pool_enabled_changed`) and has no pool-parameter diff to report. Advertising it before such a source exists would make the contract untruthful; since `w4/709` (2026-11-19) webhook `eventFilter` still accepts, stores, and reads it back on REST, GraphQL, and MCP so Render configurations apply cleanly. |

After m70, the advertised vocabulary was 32 types; **w8-routine/m34** added Render's three persistent-disk types (`disk_created`/`disk_updated`/`disk_deleted`) now that ADR082 reopened disks, for 35. **w3-routine/m82** adds the fifteen managed-datastore types in the two rows above, for 53; **w5/m138** adds `postgres_read_replicas_changed` and `postgres_disk_autoscaling_enabled_changed` once a PATCH can change them, for **55** types: 49 overlap the pinned API enum, plus four bex extensions (`branch_changed`, `service_hibernated`, `service_woken`, `service_moved`) and the two Render-prose extensions (`postgres_credentials_created`, `postgres_credentials_deleted`). **w5/m141** adds the four point-in-time-recovery types and **w2/m171** adds `postgres_cluster_leader_changed`, for **61** types, 55 of them in the pinned API enum (the fixture's `bexSupported` list is the executable count). **w9-routine/m345** adds `edge_cache_enabled`, `edge_cache_disabled`, `edge_cache_purged` and `pipeline_minutes_exhausted`, **w4/m504** adds `zero_downtime_redeploy_started` and `zero_downtime_redeploy_ended`, **w4/m510** adds `artifact_source_changed` and `artifact_fetch_failed`, and **w4/m511** adds `postgres_read_replica_stale`; the fixture's `bexSupported` list (74 values on 2026-11-19) stays the executable count. Cron start/end come from observed durable run state, including scheduled runs; terminal payloads use the checked `succeeded`, `failed`, or `canceled` status. **Accepting a filter value is not advertising it (`w4/709`, 2026-11-19):** m70's truthfulness rule governs the advertised vocabulary (`EventTypes`, served on `GET /v1/webhooks/event-types`, GraphQL `webhookEventTypes`, MCP `list_webhook_endpoints.eventTypes`, and the dashboard create picker), not the set of filter values accepted on write. Webhook create and PATCH accept, store, and read back every value of Render's pinned 68-value OpenAPI enum (`maintenance_started`, `maintenance_ended`, `postgres_connection_pool_changed` included) in canonical sorted order across REST, GraphQL, and MCP, while values outside both the pinned enum and bex's extensions still answer `400 WEBHOOK_EVENT_FILTER_INVALID`. Unsupported families never appear in the dashboard create picker; when editing an endpoint that already stores one, the Settings picker shows it checked and preserves it on save.

## Final surface result

| Gap found on 2026-08-16/17 | Implemented result |
| --- | --- |
| Create omits required `enabled`, permits an empty/defaulted name, accepts HTTP, and rejects an empty all-events filter. PATCH cannot distinguish omitted from explicitly empty `eventFilter`. | REST create now requires `ownerId`, a unique non-empty name, explicit enabled state and filter, accepts HTTPS only, and stores empty as a future-inclusive all-events subscription. Sparse PATCH distinguishes omission from explicit empty on REST, GraphQL, and MCP. Stable coded refusals include `WEBHOOK_OWNER_REQUIRED`, `WEBHOOK_NAME_INVALID`, `WEBHOOK_NAME_CONFLICT`, and `WEBHOOK_URL_INVALID`. |
| List is unwrapped/unpaged, accepts one owner id, and get/patch expose bex-only fields while omitting Render's post-create secret. | REST returns the exact supported non-secret webhook fields in `[{webhook,cursor}]`, handles repeated `ownerId`, and pages on immutable `(created_at,id)`. The post-create secret omission is deliberately retained. |
| History uses `{delivery,cursor}` and bex field names, lacks time filters and response evidence. | REST returns `[{webhookEvent,cursor}]`, with one row per immutable send attempt, and exposes status/body/error evidence. Time and cursor predicates page stable `(sentAt,id)` values; the bex `status` extension filters attempt outcomes rather than terminal parent state. Request and response evidence is valid UTF-8 and bounded; GraphQL, MCP, and the dashboard retain the richer parent/retry diagnostics. |
| A receiver gets a thin `data.id`, but bex has no global retrieve-by-ID route; finding the full event requires a bounded service-list search and does not work for datastore events. | `GET /v1/events/{eventId}` resolves the unchanged ID through the owner-scoped event index and returns the same event projection as the list surface. GraphQL `serviceEvent(id:)` and MCP `get_service_event` share the lookup; missing and foreign IDs are indistinguishable. |
| The worker has eight backoff delays after the initial delivery, producing nine attempts. | The default has seven delays and exactly eight total attempts. The final attempt is 32h40m30s after the first; the third-failure and terminal-disable notices remain distinct; no ninth POST is possible. |
| Dashboard labels/counts and activity evidence consume the old contract; raw event keys leak in detail/list views. | Create and Settings preserve empty-filter all-events, creation can start disabled, known events use translated human labels, the destination and Settings status are links, creator subjects resolve through the authorized member read, and Activity exposes `sentAt`, status/response/error evidence plus server-side time/status predicates with matching cursor pages. |
| Create/Settings silently disable invalid forms, picker failures collapse into an unusable state, endpoint rows lack search/latest outcome, and mutation controls do not reflect capability. | Accessible field-local validation and coded refusals cover name/URL/event failures; the picker distinguishes loading/error/retry/empty; rows search human labels and show a batched latest immutable outcome with bounded chips; definitive non-managers get read-only list/create/Activity/Settings surfaces while server authorization remains authoritative. |
| “Render event vocabulary” is treated as one moving count despite the authenticated picker and public API disagreeing. | The dated fixture pins the exact 64 picker and 67 OpenAPI arrays plus the exact six API-only/three picker-only differences. The weekly official-schema check diffs the live 67-value enum, while a Go classification test proves every truthful Bex value and every omitted family has exactly one disposition. |
| ADR018 says Render manages webhooks only in the dashboard, marks full parity, calls the worker single-replica, and says endpoint count is unbounded. | ADR018 now records partial parity, current REST management/history, multi-replica-safe dispatch/claims, the endpoint cap (25 until w3-routine/056 raised it to the top plan's 100), and the remaining source/product boundaries. |

## Verification fixture

`TestRenderRESTCreateReadPatchDeleteAndMintOnceFixture`, `TestRenderRESTWebhookListEnvelopeMultiOwnerAndCursor`, and the attempt-history surface fixtures pin the supported Render REST fields, envelopes, filters, pagination, and deliberate create-only secret. Event lookup tests pin the three durable source families, unchanged derived IDs, owner-safe not-found behavior, and REST/GraphQL/MCP parity. Worker tests pin the full attempt clock, immutable retry evidence, manual reservation, and Standard Webhooks reference vector. Real-Postgres migration and two-worker tests verify deterministic backfill, disjoint claims, idempotent Resend, retention cascades, and one history row per signed exchange. `scripts/webhooks-verify.sh` is the executable live fixture: through a caller-supplied public HTTPS tunnel it captures a signed delivery, checks `webhook-id == data.id == retrieved.id`, compares the global result with the service-list event, proves auto-disable separately, then repairs a failing receiver and verifies an idempotent manual Resend with stable event/body identity and fresh signing metadata. It removes every endpoint and service through product APIs. The script still requires an actual run with a public receiver to constitute live evidence; production correctly rejects HTTP destinations and private/loopback SSRF targets.

The remaining product divergences are intentional or source-bound: bex exposes GraphQL/MCP management and retry diagnostics that Render does not, and does not advertise the unsupported families listed above. Destination counts follow Render's plan gates (one on Pro, up to 100 on Scale and Enterprise); the store's 100-endpoint abuse cap equals the top plan's limit, so a customer meets the plan refusal, never the cap (w3-routine/056).
