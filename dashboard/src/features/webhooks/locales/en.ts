import type { TranslationEntry } from "@/i18n";

const enWebhooks: Record<string, TranslationEntry> = {
  "webhooks.title": {
    message: "Webhooks",
    description: "Settings Integrations Webhooks section card title",
  },
  "webhooks.description": {
    message:
      "Push signed event notifications (deploys, suspends, restarts, scaling) to your own endpoints — no polling. Each webhook's signing secret is in its settings.",
    description: "Settings Webhooks section card description",
  },
  "webhooks.colEndpoint": {
    message: "Endpoint",
    description: "Webhooks table column header — name + endpoint URL",
  },
  "webhooks.colEvents": {
    message: "Events",
    description: "Webhooks table column header — subscribed event types",
  },
  "webhooks.colEnabled": {
    message: "Enabled",
    description: "Webhooks table column header — the enable/disable switch",
  },
  "webhooks.colLatest": {
    message: "Latest delivery",
    description: "Webhooks table column header — newest immutable attempt",
  },
  "webhooks.searchEndpoints": {
    message: "Search webhooks",
    description: "Endpoint list search label and placeholder",
  },
  "webhooks.searchEndpointsHelp": {
    message: "Search by name, destination, or event",
    description: "Endpoint list search helper text",
  },
  "webhooks.searchEndpointsEmpty": {
    message: "No webhooks match your search.",
    description: "Endpoint list empty state after local search",
  },
  "webhooks.emptyTitle": {
    message: "No webhooks",
    description: "Webhooks empty-state title",
  },
  "webhooks.emptyBody": {
    message:
      "Add an endpoint to get notified when your services deploy, restart, or scale.",
    description: "Webhooks empty-state body",
  },
  "webhooks.forbiddenTitle": {
    message: "Not authorized",
    description: "Webhooks state when the caller lacks permission (403)",
  },
  "webhooks.forbiddenBody": {
    message: "You don't have permission to view this workspace's webhooks.",
    description: "Webhooks forbidden-state body",
  },
  "webhooks.errorTitle": {
    message: "Couldn't load webhooks",
    description: "Webhooks generic error title",
  },
  "webhooks.errorBody": {
    message: "Something went wrong. Please try again.",
    description: "Webhooks generic error body",
  },
  "webhooks.proOnly": {
    message:
      "Webhooks require the Pro plan or higher. Existing endpoints keep delivering.",
    description: "Webhooks card description on a Hobby workspace (w8/m138)",
  },
  "webhooks.create": {
    message: "Add webhook",
    description: "Button that opens the create dialog",
  },
  "webhooks.createTitle": {
    message: "Add a webhook",
    description: "Create dialog title",
  },
  "webhooks.createDescription": {
    message:
      "bex will POST a signed JSON payload to this URL whenever a subscribed event happens.",
    description: "Create dialog description",
  },
  "webhooks.createEnabledHelp": {
    message:
      "Start delivering immediately. You can enable it later from Settings.",
    description: "Create page initial enabled-state helper copy",
  },
  "webhooks.fieldName": {
    message: "Name",
    description: "Create dialog name field label",
  },
  "webhooks.fieldNamePlaceholder": {
    message: "e.g. deploy-alerts-slack-bot",
    description: "Create dialog name field placeholder",
  },
  "webhooks.fieldUrl": {
    message: "Endpoint URL",
    description: "Create dialog URL field label",
  },
  "webhooks.fieldEvents": {
    message: "Events to send",
    description: "Create dialog event-type checklist label",
  },
  "webhooks.eventsLoading": {
    message: "Loading event types…",
    description: "Create dialog while the event-type vocabulary loads",
  },
  "webhooks.eventsLoadError": {
    message: "Event types couldn't be loaded. Retry before saving.",
    description: "Actionable event-catalog query failure",
  },
  "webhooks.eventsRetry": {
    message: "Retry event types",
    description: "Retry button for the event-catalog query",
  },
  "webhooks.eventsEmpty": {
    message: "No subscribable event types are available right now.",
    description: "Event picker state when the served catalog is empty",
  },
  "webhooks.formUnavailableEvents": {
    message: "Create is unavailable until event types are loaded.",
    description:
      "Create submit disabled reason while the catalog is unavailable",
  },
  "webhooks.formErrorsSummary": {
    message: "Fix the highlighted fields and try again.",
    description: "Accessible webhook form validation summary",
  },
  "webhooks.validation.nameRequired": {
    message: "Enter a webhook name.",
    description: "Field-local required-name validation",
  },
  "webhooks.validation.nameDuplicate": {
    message: "A webhook with this name already exists.",
    description: "Field-local duplicate-name validation",
  },
  "webhooks.validation.urlRequired": {
    message: "Enter an endpoint URL.",
    description: "Field-local required URL validation",
  },
  "webhooks.validation.urlHTTPS": {
    message: "Enter an absolute HTTPS URL without embedded credentials.",
    description: "Field-local webhook URL validation",
  },
  "webhooks.validation.urlPublic": {
    message:
      "Enter a URL that's reachable over the public internet. Private, loopback and link-local addresses can't receive webhooks.",
    description:
      "Server-coded refusal of a destination host that is not a public address (WEBHOOK_URL_INVALID, reason not_public)",
  },
  "webhooks.validation.eventsRequired": {
    message: "Select at least one event.",
    description: "Field-local event selection validation",
  },
  "webhooks.validation.eventsInvalid": {
    message:
      "The event selection changed. Reload the catalog and choose again.",
    description: "Server-coded stale/invalid event filter",
  },
  "webhooks.errors.planLimit": {
    message:
      "Webhooks are available on the Pro plan and higher. This workspace is on Hobby, so it can't add an endpoint.",
    description:
      "Server-coded plan refusal of a webhook create on a Hobby workspace (WEBHOOK_PLAN_LIMIT, w4/425)",
  },
  "webhooks.planGate": {
    message:
      "Webhooks are available on the Pro plan and higher. Upgrade this workspace to add an endpoint.",
    description:
      "Notice in place of the create form and the empty list on a Hobby workspace (w4/425)",
  },
  "webhooks.errors.planFull": {
    message:
      "This workspace has reached the webhook limit for {plan} ({limit}). Delete an endpoint to add another.",
    description:
      "Webhook creation refused because the workspace reached its plan limit",
  },
  "webhooks.errors.endpointLimit": {
    message: "This workspace has reached its webhook endpoint limit.",
    description: "Server-coded endpoint quota refusal",
  },
  "webhooks.errors.endpointDisabled": {
    message: "Enable this endpoint before resending a delivery.",
    description: "Server-coded resend refusal for a disabled endpoint",
  },
  "webhooks.errors.deliveryPending": {
    message: "A delivery attempt is already queued. Wait for it to finish.",
    description: "Server-coded duplicate pending resend refusal",
  },
  "webhooks.errors.staleState": {
    message: "This webhook changed or was removed. Refresh and try again.",
    description: "Safe stale endpoint/attempt refusal",
  },
  "webhooks.manageRequired": {
    message:
      "You can inspect this webhook, but only workspace managers can change it.",
    description: "Read-only member notice on webhook management surfaces",
  },
  "webhooks.latestNever": {
    message: "Never sent",
    description: "Endpoint with no completed delivery attempt",
  },
  "webhooks.latestDelivered": {
    message: "Successful",
    description: "Latest endpoint attempt succeeded",
  },
  "webhooks.latestFailed": {
    message: "Failed",
    description: "Latest endpoint attempt failed terminally",
  },
  "webhooks.latestRetrying": {
    message: "Retrying",
    description: "Latest endpoint attempt failed with a retry pending",
  },
  "webhooks.createCancel": {
    message: "Cancel",
    description: "Create dialog cancel button",
  },
  "webhooks.createSubmit": {
    message: "Create webhook",
    description: "Create page submit button (Render: 'Create Webhook')",
  },
  "webhooks.createSuccess": {
    message: "Webhook created",
    description: "Toast after a successful create",
  },
  "webhooks.createError": {
    message: "Couldn't create the webhook",
    description: "Toast after a failed create",
  },
  "webhooks.copy": {
    message: "Copy signing secret",
    description: "Copy-secret button label",
  },
  "webhooks.copied": {
    message: "Secret copied to clipboard",
    description: "Toast after copying the secret",
  },
  "webhooks.copyError": {
    message: "Couldn't copy — select the text and copy it manually",
    description: "Toast when clipboard write fails",
  },
  "webhooks.toggle": {
    message: "Enabled",
    description: "Accessible label of the per-endpoint enable/disable switch",
  },
  "webhooks.enableSuccess": {
    message: "{name} enabled",
    description: "Toast after enabling an endpoint",
  },
  "webhooks.disableSuccess": {
    message: "{name} disabled",
    description: "Toast after disabling an endpoint",
  },
  "webhooks.toggleError": {
    message: "Couldn't update {name}",
    description: "Toast after a failed enable/disable",
  },
  "webhooks.delete": {
    message: "Delete",
    description: "Delete action label (icon button + confirm button)",
  },
  "webhooks.deleteConfirmTitle": {
    message: "Delete {name}?",
    description: "Delete confirmation dialog title",
  },
  "webhooks.deleteConfirmBody": {
    message:
      "No further events will be sent to this endpoint, and its delivery history will be removed.",
    description: "Delete confirmation dialog body",
  },
  "webhooks.deleteCancel": {
    message: "Cancel",
    description: "Delete confirmation cancel button",
  },
  "webhooks.deleteSuccess": {
    message: "{name} deleted",
    description: "Toast after a successful delete",
  },
  "webhooks.deleteError": {
    message: "Couldn't delete {name}",
    description: "Toast after a failed delete",
  },
  "webhooks.history": {
    message: "Delivery history",
    description: "Accessible label of the per-endpoint history button",
  },
  "webhooks.historyTitle": {
    message: "Deliveries — {name}",
    description: "Delivery-history dialog title",
  },
  "webhooks.historyBody": {
    message:
      "Each event sent to this endpoint, newest first. Failed deliveries retry on an exponential backoff; repeated failure disables the endpoint.",
    description: "Delivery-history dialog description",
  },
  "webhooks.historyEmptyTitle": {
    message: "No deliveries yet",
    description: "Delivery-history empty-state title",
  },
  "webhooks.historyEmptyBody": {
    message:
      "Trigger a subscribed event — a deploy, for example — to see it here.",
    description: "Delivery-history empty-state body",
  },
  "webhooks.historyFilteredEmptySuccessfulTitle": {
    message: "No successful deliveries",
    description:
      "Delivery-history state when the Successful tab (and any date range) matches nothing (w4/146)",
  },
  "webhooks.historyFilteredEmptyFailedTitle": {
    message: "No failed deliveries",
    description:
      "Delivery-history state when the Failed tab (and any date range) matches nothing (w4/146)",
  },
  "webhooks.historyFilteredEmptyRangeTitle": {
    message: "No deliveries in this range",
    description:
      "Delivery-history state when the Sent after/before range matches nothing (w4/146)",
  },
  "webhooks.historyFilteredEmptyBody": {
    message: "Other deliveries may match a different status or time range.",
    description: "Body under a filtered-empty delivery history (w4/146)",
  },
  "webhooks.historyClearFilters": {
    message: "Clear filters",
    description:
      "Resets the delivery-history status tab and date range (w4/146)",
  },
  "webhooks.historyErrorTitle": {
    message: "Couldn't load deliveries",
    description: "Delivery-history error-state title",
  },
  "webhooks.historyErrorBody": {
    message: "Something went wrong. Please try again.",
    description: "Delivery-history error-state body",
  },
  "webhooks.colEvent": {
    message: "Event",
    description: "Delivery-history table column header",
  },
  "webhooks.colService": {
    message: "Service",
    description: "Delivery-history table column header",
  },
  "webhooks.serviceDeleted": {
    message: "(deleted)",
    description:
      "Marker beside a delivery's recorded service name when that service no longer exists, so the name cannot be linked",
  },
  "webhooks.colStatus": {
    message: "Status",
    description: "Delivery-history table column header",
  },
  "webhooks.colAttempts": {
    message: "Attempt",
    description:
      "Delivery-history table column header — one-based attempt number",
  },
  "webhooks.colResponse": {
    message: "Response",
    description: "Delivery-history table column header — last HTTP status",
  },
  "webhooks.colWhen": {
    message: "When",
    description:
      "Delivery-history table column header — relative and exact send time",
  },
  "webhooks.colActions": {
    message: "Actions",
    description: "Accessible delivery-history table actions column header",
  },
  "webhooks.status.pending": {
    message: "Pending",
    description: "Delivery status badge — queued or between retries",
  },
  "webhooks.status.delivered": {
    message: "Delivered",
    description: "Delivery status badge — endpoint answered 2xx",
  },
  "webhooks.status.failed": {
    message: "Failed",
    description: "Delivery status badge — this individual attempt failed",
  },
  "webhooks.httpStatus": {
    message: "HTTP {status}",
    description: "Delivery attempt HTTP status summary",
  },
  "webhooks.openSourceEvent": {
    message: "{label} — open source event {id}",
    description:
      "Accessible label for the event hydration link; it starts with the link's visible text, the event type (WCAG 2.5.3)",
  },
  "webhooks.requestPayload": {
    message: "Request payload",
    description: "Expanded delivery-attempt request evidence heading",
  },
  "webhooks.endpointResponse": {
    message: "Endpoint response",
    description: "Expanded delivery-attempt response evidence heading",
  },
  "webhooks.noRequestEvidence": {
    message: "No request evidence is available.",
    description: "Expanded attempt with no retained request body",
  },
  "webhooks.noResponseEvidence": {
    message: "No response was recorded.",
    description: "Expanded pending/transport attempt with no endpoint body",
  },
  "webhooks.attemptIdentity": {
    message: "Attempt {attemptId} · source event {eventId}",
    description: "Immutable attempt and stable source-event identity",
  },
  "webhooks.parentDeliveryStatus": {
    message: "Notification state: {status}",
    description:
      "Logical notification state shown separately from attempt outcome",
  },
  "webhooks.retryScheduled": {
    message: "Next automatic attempt: {date}",
    description: "Parent notification retry schedule",
  },
  "webhooks.resend": {
    message: "Resend",
    description: "Manual resend action for a failed attempt",
  },
  "webhooks.resending": {
    message: "Resending…",
    description: "Manual resend action in progress",
  },
  "webhooks.resendConfirmTitle": {
    message: "Resend this webhook?",
    description: "Manual resend confirmation title",
  },
  "webhooks.resendConfirmBody": {
    message:
      "This queues a new signed attempt with the same source event and request payload.",
    description: "Manual resend confirmation consequence",
  },
  "webhooks.resendCancel": {
    message: "Cancel",
    description: "Manual resend confirmation cancel action",
  },
  "webhooks.resendSuccess": {
    message: "Webhook resend queued",
    description: "Toast after a manual resend reservation succeeds",
  },
  "webhooks.resendError": {
    message: "Couldn't resend this webhook",
    description: "Toast after a manual resend is refused or fails",
  },
  "webhooks.loadMore": {
    message: "Load more",
    description: "Delivery-history pagination button",
  },
  // --- event picker (w1/m49/t002) ---
  "webhooks.selectedCount_one": {
    message: "{count} event selected",
    description: "Event-picker live selection counter (singular)",
  },
  "webhooks.selectedCount_other": {
    message: "{count} events selected",
    description: "Event-picker live selection counter (plural)",
  },
  "webhooks.searchEvents": {
    message: "Search for events",
    description: "Event-picker search box placeholder + accessible label",
  },
  "webhooks.searchNoMatches": {
    message: "No events match your search",
    description:
      "Event-picker empty state while a search filters everything out",
  },
  "webhooks.allEvents": {
    message: "All events",
    description: "Event-picker tri-state master checkbox label",
  },
  "webhooks.groupToggle": {
    message: "Toggle {group} events",
    description: "Accessible label of a group's expand/collapse chevron",
  },
  "webhooks.group.deploy": {
    message: "Deploy",
    description: "Event-picker group — deploy lifecycle events",
  },
  "webhooks.group.autoDeploy": {
    message: "Auto-Deploy",
    description: "Event-picker group — automatic deploy setting events",
  },
  "webhooks.group.serviceAvailability": {
    message: "Service Availability",
    description: "Event-picker group — observed service availability events",
  },
  "webhooks.group.scaling": {
    message: "Scaling",
    description: "Event-picker group — service scaling events",
  },
  "webhooks.group.cronJobRun": {
    message: "Cron Job Run",
    description: "Event-picker group — cron job run events",
  },
  "webhooks.group.maintenance": {
    message: "Maintenance",
    description:
      "Event-picker group — Render maintenance events (shown only when already stored on an edited webhook, w4/709)",
  },
  "webhooks.group.maintenanceMode": {
    message: "Maintenance Mode",
    description: "Event-picker group — maintenance mode events",
  },
  "webhooks.group.disk": {
    message: "Disk",
    description: "Event-picker group — persistent disk events",
  },
  "webhooks.group.postgres": {
    message: "Postgres",
    description: "Event-picker group — managed Postgres events",
  },
  "webhooks.group.keyValue": {
    message: "Key Value",
    description: "Event-picker group — managed Key Value events",
  },
  "webhooks.group.suspension": {
    message: "Suspension",
    description: "Event-picker group — suspend/resume events",
  },
  "webhooks.group.agentSession": {
    message: "Cloud Agents",
    description: "Event-picker group — cloud coding agent session events",
  },
  "webhooks.group.other": {
    message: "Other",
    description:
      "Event-picker fallback group for served keys the catalog doesn't know yet",
  },
  "webhooks.event.deploy_started": {
    message: "Deploy Started",
    description: "Event label — deploy_started",
  },
  "webhooks.event.branch_deleted": {
    message: "Branch Deleted",
    description: "Webhook event label",
  },
  "webhooks.event.build_started": {
    message: "Build Started",
    description: "Webhook event label",
  },
  "webhooks.event.build_ended": {
    message: "Build Ended",
    description: "Webhook event label",
  },
  "webhooks.event.pre_deploy_started": {
    message: "Pre-Deploy Started",
    description: "Webhook event label",
  },
  "webhooks.event.pre_deploy_ended": {
    message: "Pre-Deploy Ended",
    description: "Webhook event label",
  },
  "webhooks.event.job_run_ended": {
    message: "Job Run Ended",
    description: "Webhook event label",
  },
  "webhooks.event.auto_deploy_enabled": {
    message: "Auto-Deploy Enabled",
    description: "Webhook event label",
  },
  "webhooks.event.auto_deploy_disabled": {
    message: "Auto-Deploy Disabled",
    description: "Webhook event label",
  },
  "webhooks.event.deploy_ended": {
    message: "Deploy Ended",
    description: "Event label — deploy_ended",
  },
  "webhooks.event.zero_downtime_redeploy_started": {
    message: "Zero-Downtime Redeploy Started",
    description:
      "Event label — zero_downtime_redeploy_started: a Bex-initiated zero-downtime deploy started for a service",
  },
  "webhooks.event.zero_downtime_redeploy_ended": {
    message: "Zero-Downtime Redeploy Ended",
    description:
      "Event label — zero_downtime_redeploy_ended: a Bex-initiated zero-downtime deploy completed for a service",
  },
  "webhooks.event.image_pull_failed": {
    message: "Image Pull Failed",
    description: "Event label — image_pull_failed",
  },
  "webhooks.event.artifact_fetch_failed": {
    message: "Artifact Fetch Failed",
    description:
      "Event label — artifact_fetch_failed: a build published by a build source could not be fetched",
  },
  "webhooks.event.artifact_source_changed": {
    message: "Artifact Source Changed",
    description:
      "Event label — artifact_source_changed: a service's linked build source changed",
  },
  "webhooks.event.pipeline_minutes_exhausted": {
    message: "Pipeline Minutes Exhausted",
    description: "Event label — pipeline_minutes_exhausted",
  },
  "webhooks.event.edge_cache_enabled": {
    message: "Edge Cache Enabled",
    description:
      "Event label — edge_cache_enabled (API-only on Render; shown on subscriptions and deliveries, not in the picker)",
  },
  "webhooks.event.edge_cache_disabled": {
    message: "Edge Cache Disabled",
    description:
      "Event label — edge_cache_disabled (API-only on Render; shown on subscriptions and deliveries, not in the picker)",
  },
  "webhooks.event.edge_cache_purged": {
    message: "Edge Cache Purged",
    description:
      "Event label — edge_cache_purged (API-only on Render; shown on subscriptions and deliveries, not in the picker)",
  },
  "webhooks.event.commit_ignored": {
    message: "Commit Ignored",
    description: "Event label — commit_ignored",
  },
  "webhooks.event.server_failed": {
    message: "Server Failed",
    description: "Event label — server_failed",
  },
  "webhooks.event.server_hardware_failure": {
    message: "Server Hardware Failure",
    description: "Event label — server_hardware_failure",
  },
  "webhooks.event.server_available": {
    message: "Server Available",
    description: "Event label — server_available",
  },
  "webhooks.event.autoscaling_started": {
    message: "Autoscaling Started",
    description: "Event label — autoscaling_started",
  },
  "webhooks.event.autoscaling_ended": {
    message: "Autoscaling Ended",
    description: "Event label — autoscaling_ended",
  },
  "webhooks.event.branch_changed": {
    message: "Branch Changed",
    description: "Event label — branch_changed bex extension",
  },
  "webhooks.event.cron_job_run_started": {
    message: "Cron Job Run Started",
    description: "Event label — cron_job_run_started",
  },
  "webhooks.event.cron_job_run_ended": {
    message: "Cron Job Run Ended",
    description: "Event label — cron_job_run_ended",
  },
  "webhooks.event.maintenance_started": {
    message: "Maintenance Started",
    description:
      "Event label — maintenance_started (Render enum value accepted for compatibility, never emitted by bex, w4/709)",
  },
  "webhooks.event.maintenance_ended": {
    message: "Maintenance Ended",
    description:
      "Event label — maintenance_ended (Render enum value accepted for compatibility, never emitted by bex, w4/709)",
  },
  "webhooks.event.maintenance_mode_enabled": {
    message: "Maintenance Mode Enabled",
    description: "Event label — maintenance_mode_enabled",
  },
  "webhooks.event.maintenance_mode_uri_updated": {
    message: "Maintenance Mode URI Updated",
    description: "Event label — maintenance_mode_uri_updated",
  },
  "webhooks.event.disk_created": {
    message: "Disk Created",
    description: "Event label — disk_created",
  },
  "webhooks.event.disk_updated": {
    message: "Disk Updated",
    description: "Event label — disk_updated",
  },
  "webhooks.event.disk_deleted": {
    message: "Disk Deleted",
    description: "Event label — disk_deleted",
  },
  "webhooks.event.disk_snapshot_restored": {
    message: "Disk Snapshot Restored",
    description: "Event label — disk_snapshot_restored",
  },
  "webhooks.event.postgres_created": {
    message: "Postgres Created",
    description: "Event label — postgres_created",
  },
  "webhooks.event.postgres_restarted": {
    message: "Postgres Restarted",
    description: "Event label — postgres_restarted",
  },
  "webhooks.event.postgres_credentials_created": {
    message: "Postgres Credentials Created",
    description: "Event label — postgres_credentials_created",
  },
  "webhooks.event.postgres_credentials_deleted": {
    message: "Postgres Credentials Deleted",
    description: "Event label — postgres_credentials_deleted",
  },
  "webhooks.event.postgres_backup_started": {
    message: "Postgres Backup Started",
    description: "Event label — postgres_backup_started",
  },
  "webhooks.event.postgres_available": {
    message: "Postgres Available",
    description: "Event label — postgres_available",
  },
  "webhooks.event.postgres_unavailable": {
    message: "Postgres Unavailable",
    description: "Event label — postgres_unavailable",
  },
  "webhooks.event.postgres_ha_status_changed": {
    message: "Postgres High Availability Changed",
    description: "Event label — postgres_ha_status_changed",
  },
  "webhooks.event.postgres_cluster_leader_changed": {
    message: "Postgres Cluster Leader Changed",
    description: "Event label — postgres_cluster_leader_changed",
  },
  "webhooks.event.workflow_version_ended": {
    message: "Workflow version ended",
    description: "Label for a stored Render workflow version event filter",
  },
  "webhooks.event.postgres_connection_pool_changed": {
    message: "Postgres Connection Pool Config Changed",
    description:
      "Event label — postgres_connection_pool_changed (Render enum value accepted for compatibility, never emitted by bex, w4/709)",
  },
  "webhooks.event.postgres_connection_pool_enabled_changed": {
    message: "Postgres Connection Pool Changed",
    description: "Event label — postgres_connection_pool_enabled_changed",
  },
  "webhooks.event.postgres_disk_size_changed": {
    message: "Postgres Disk Size Changed",
    description: "Event label — postgres_disk_size_changed",
  },
  "webhooks.event.postgres_disk_autoscaling_enabled_changed": {
    message: "Postgres Disk Autoscaling Changed",
    description: "Event label — postgres_disk_autoscaling_enabled_changed",
  },
  "webhooks.event.postgres_read_replicas_changed": {
    message: "Postgres Read Replicas Changed",
    description: "Event label — postgres_read_replicas_changed",
  },
  "webhooks.event.postgres_read_replica_stale": {
    message: "Postgres Read Replica Stale",
    description: "Event label — postgres_read_replica_stale",
  },
  "webhooks.event.postgres_backup_completed": {
    message: "Postgres Backup Completed",
    description: "Event label — postgres_backup_completed",
  },
  "webhooks.event.postgres_backup_failed": {
    message: "Postgres Backup Failed",
    description: "Event label — postgres_backup_failed",
  },
  "webhooks.event.postgres_pitr_checkpoint_started": {
    message: "Postgres PITR Checkpoint Started",
    description: "Event label — postgres_pitr_checkpoint_started",
  },
  "webhooks.event.postgres_pitr_checkpoint_completed": {
    message: "Postgres PITR Checkpoint Completed",
    description: "Event label — postgres_pitr_checkpoint_completed",
  },
  "webhooks.event.postgres_pitr_checkpoint_failed": {
    message: "Postgres PITR Checkpoint Failed",
    description: "Event label — postgres_pitr_checkpoint_failed",
  },
  "webhooks.event.postgres_wal_archive_failed": {
    message: "Postgres WAL Archive Failed",
    description: "Event label — postgres_wal_archive_failed",
  },
  "webhooks.event.postgres_restore_succeeded": {
    message: "Postgres Restore Succeeded",
    description: "Event label — postgres_restore_succeeded",
  },
  "webhooks.event.postgres_restore_failed": {
    message: "Postgres Restore Failed",
    description: "Event label — postgres_restore_failed",
  },
  "webhooks.event.postgres_upgrade_started": {
    message: "Postgres Upgrade Started",
    description: "Event label — postgres_upgrade_started",
  },
  "webhooks.event.postgres_upgrade_succeeded": {
    message: "Postgres Upgrade Succeeded",
    description: "Event label — postgres_upgrade_succeeded",
  },
  "webhooks.event.postgres_upgrade_failed": {
    message: "Postgres Upgrade Failed",
    description: "Event label — postgres_upgrade_failed",
  },
  "webhooks.event.key_value_available": {
    message: "Key Value Available",
    description: "Event label — key_value_available",
  },
  "webhooks.event.key_value_unhealthy": {
    message: "Key Value Unhealthy",
    description: "Event label — key_value_unhealthy",
  },
  "webhooks.event.key_value_config_restart": {
    message: "Key Value Restarted By Config Change",
    description: "Event label — key_value_config_restart",
  },
  "webhooks.event.service_suspended": {
    message: "Service Suspended",
    description: "Event label — service_suspended",
  },
  "webhooks.event.service_resumed": {
    message: "Service Resumed",
    description: "Event label — service_resumed",
  },
  "webhooks.event.service_hibernated": {
    message: "Service Went To Sleep",
    description: "Event label — service_hibernated",
  },
  "webhooks.event.service_woken": {
    message: "Service Woke Up",
    description: "Event label — service_woken",
  },
  "webhooks.event.agent_session_turn_succeeded": {
    message: "Agent Session Turn Succeeded",
    description: "Event label — agent_session_turn_succeeded",
  },
  "webhooks.event.agent_session_turn_failed": {
    message: "Agent Session Turn Failed",
    description: "Event label — agent_session_turn_failed",
  },
  "webhooks.event.agent_session_needs_input": {
    message: "Agent Session Needs Input",
    description: "Event label — agent_session_needs_input",
  },
  "webhooks.event.service_moved": {
    message: "Service Moved",
    description:
      "Event label — service_moved (bex extension: project/environment placement change)",
  },
  "webhooks.event.server_restarted": {
    message: "Server Restarted",
    description: "Event label — server_restarted",
  },
  "webhooks.event.instance_count_changed": {
    message: "Instance Count Changed",
    description: "Event label — instance_count_changed",
  },
  "webhooks.event.autoscaling_config_changed": {
    message: "Autoscaling Config Changed",
    description: "Event label — autoscaling_config_changed",
  },
  "webhooks.event.plan_changed": {
    message: "Plan Changed",
    description:
      "Event label — plan_changed (bex's slot for Render's Instance Type Changed)",
  },
  // --- /webhooks/new create page (w1/m49/t003) ---
  "webhooks.newTitle": {
    message: "Create a new webhook",
    description: "Create page heading (Render: 'Create a new Webhook')",
  },
  "webhooks.newMenuLabel": {
    message: "New Webhook",
    description:
      "+ New menu entry; worded like the other entries, unlike the create page heading",
  },
  "webhooks.backToList": {
    message: "Back to webhooks",
    description: "Accessible label of the create/detail pages' back link",
  },
  "webhooks.fieldNameHelp": {
    message: "A unique name for this webhook.",
    description: "Create page name-field helper copy",
  },
  "webhooks.fieldUrlHelp": {
    message: "bex sends each notification to this URL as a POST request.",
    description: "Create page URL-field helper copy",
  },
  "webhooks.fieldUrlPlaceholder": {
    message: "https://example.com/webhooks/bex",
    description: "Create page URL-field placeholder",
  },
  "webhooks.fieldEventsHelp": {
    message:
      "Choose which events in your workspace will trigger a webhook notification.",
    description: "Create page events-field helper copy",
  },
  // --- /webhook/$id detail page (w1/m49/t004) ---
  "webhooks.detailKicker": {
    message: "Webhook",
    description: "Detail page header kicker above the endpoint name",
  },
  "webhooks.idLabel": {
    message: "Webhook ID:",
    description: "Detail header id row label",
  },
  "webhooks.copyId": {
    message: "Copy webhook ID",
    description: "Accessible label of the header id copy button",
  },
  "webhooks.copyUrl": {
    message: "Copy endpoint URL",
    description: "Accessible label of the header URL copy button",
  },
  "webhooks.copiedGeneric": {
    message: "Copied to clipboard",
    description: "Toast after copying the id or URL",
  },
  "webhooks.showMore": {
    message: "Show {count} more",
    description: "Event-chip expander on the detail header",
  },
  "webhooks.showLess": {
    message: "Show less",
    description: "Event-chip collapser on the detail header",
  },
  "webhooks.createdByOn": {
    message: "Created by {creator} on {date}",
    description: "Detail header provenance line when the creator is known",
  },
  "webhooks.createdOn": {
    message: "Created on {date}",
    description: "Detail header provenance line without a creator",
  },
  "webhooks.tabActivity": {
    message: "Activity",
    description: "Detail page tab — delivery history",
  },
  "webhooks.tabSettings": {
    message: "Settings",
    description: "Detail page tab — edit + delete",
  },
  "webhooks.recentDeliveries": {
    message: "Recent deliveries",
    description: "Activity tab heading",
  },
  "webhooks.recentDeliveriesHint": {
    message:
      "Each row is one delivery attempt. New attempts appear automatically while this tab is visible.",
    description: "Activity tab heading hint for immutable attempts + polling",
  },
  "webhooks.refresh": {
    message: "Refresh",
    description: "Accessible label of the Activity refresh button",
  },
  "webhooks.filterAll": {
    message: "All",
    description: "Activity delivery filter tab",
  },
  "webhooks.filterSuccessful": {
    message: "Successful",
    description: "Activity delivery filter tab — delivered only",
  },
  "webhooks.filterFailed": {
    message: "Failed",
    description: "Activity delivery filter tab — failed only",
  },
  "webhooks.sentAfter": {
    message: "Sent after",
    description: "Activity delivery-history lower timestamp bound",
  },
  "webhooks.sentBefore": {
    message: "Sent before",
    description: "Activity delivery-history upper timestamp bound",
  },
  "webhooks.destinationBlocked": {
    message: "Destination not allowed",
    description:
      "Delivery result label when bex refused to dial the destination: it resolves to a loopback, private, link-local or cluster-internal address (w21/046)",
  },
  "webhooks.destinationUnreachableNotice": {
    message:
      "This address is not reachable from the internet, so every delivery to it will fail. Use a public HTTPS address.",
    description:
      "Non-blocking notice under the webhook Endpoint URL when its host is a loopback, private, link-local or cluster-internal address (w21/046)",
  },
  "webhooks.transportError": {
    message: "Transport error",
    description: "Delivery evidence label when no HTTP response was received",
  },
  "webhooks.enabledBadge": {
    message: "Enabled",
    description: "Detail header status badge while enabled",
  },
  "webhooks.disabledBadge": {
    message: "Disabled",
    description: "Detail header status badge while disabled",
  },
  "webhooks.view": {
    message: "View webhook",
    description: "Accessible label of the list row's open-detail link",
  },
  // --- Settings tab (w1/m49/t005 + t006) ---
  "webhooks.settingsGeneral": {
    message: "General",
    description: "Settings tab first section heading",
  },
  "webhooks.disabledReasonAuto": {
    message: "Disabled automatically after repeated delivery failures.",
    description:
      "Reason shown beside a webhook the platform disabled after repeated delivery failures",
  },
  "webhooks.settingsStatus": {
    message: "Status",
    description: "Settings status-toggle label",
  },
  "webhooks.settingsStatusHelp": {
    message: "Webhooks do not send any notifications while disabled.",
    description: "Settings status-toggle helper copy",
  },
  "webhooks.settingsEvents": {
    message: "Subscribed events",
    description: "Settings events section heading",
  },
  "webhooks.saveChanges": {
    message: "Save changes",
    description: "Settings submit button (disabled until dirty)",
  },
  "webhooks.updateSuccess": {
    message: "Webhook updated",
    description: "Toast after a successful settings save",
  },
  "webhooks.updateError": {
    message: "Couldn't update the webhook",
    description: "Toast after a failed settings save",
  },
  "webhooks.secretLabel": {
    message: "Signing secret",
    description: "Settings signing-secret row label",
  },
  "webhooks.secretHelp": {
    message:
      "A token used to sign and verify request payloads. Only workspace admins can view it.",
    description: "Settings signing-secret row help (Render's wording)",
  },
  "webhooks.secretShow": {
    message: "Show secret",
    description: "Settings button that reveals the masked signing secret",
  },
  "webhooks.secretHide": {
    message: "Hide secret",
    description: "Settings button that masks the revealed signing secret",
  },
  "webhooks.secretLoadError": {
    message: "Couldn't load the signing secret.",
    description: "Settings signing-secret row read error",
  },
  "webhooks.deleteSection": {
    message: "Delete webhook",
    description: "Settings danger-zone heading",
  },
  "webhooks.deleteTypeToConfirm": {
    message: "Type {command} below to confirm.",
    description: "Type-to-confirm instruction in the delete dialog",
  },
  "webhooks.deleteCommandLabel": {
    message: "Confirmation",
    description: "Accessible label of the type-to-confirm input",
  },
};

export default enWebhooks;
