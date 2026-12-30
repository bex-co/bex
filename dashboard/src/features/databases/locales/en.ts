import type { TranslationEntry } from "@/i18n";

const enDatabases: Record<string, TranslationEntry> = {
  "databases.resourceType": {
    message: "Database",
    description: "Managed Postgres resource type used in document titles",
  },
  "databases.headerType": {
    message: "PostgreSQL",
    description:
      "Small-caps resource type eyebrow above the database name in the header (Render's POSTGRESQL, w3/133)",
  },
  // --- Status badges ---
  "databases.statusAvailable": {
    message: "Available",
    description: "Database status badge (CNPG cluster healthy)",
  },
  "databases.statusCreating": {
    message: "Creating",
    description: "Database status badge (provisioning)",
  },
  "databases.statusRecovering": {
    message: "Recovery In Progress",
    description:
      "Database status badge (Render's recovery_in_progress: a point-in-time recovery's new database while its backup is restored, before Creating; w6/m731)",
  },
  "databases.statusRecoveryFailed": {
    message: "Recovery Failed",
    description:
      "Database status badge (Render's recovery_failed: a point-in-time recovery whose restore failed; it never becomes available and is deleted to try again; w6/m731)",
  },
  "databases.statusRestarting": {
    message: "Restarting",
    description:
      "Database status badge (Render's config_restart: an established store restarting after a config change, restart, or resume — not a first provision)",
  },
  "databases.statusUpgrading": {
    message: "Upgrading",
    description: "Database status badge (offline PostgreSQL major upgrade)",
  },
  "databases.statusUnavailable": {
    message: "Unavailable",
    description: "Database status badge (provisioning failed)",
  },
  "databases.statusSuspended": {
    message: "Suspended",
    description:
      "Database status badge (hibernated; suspension wins over the status enum)",
  },
  "databases.statusUnknown": {
    message: "Unknown",
    description: "Database status badge for an unrecognized status",
  },
  // --- Row actions / delete ---
  "databases.actionsMenu": {
    message: "Actions for {name}",
    description: "Accessible label for the per-row actions trigger",
  },
  "databases.deleteConfirmTitle": {
    message: "Delete {name}?",
    description: "Delete-confirmation dialog title",
  },
  "databases.deleteConfirmBody": {
    message:
      "This action cannot be undone. Are you sure you want to delete this Postgres instance?",
    description: "Delete-confirmation dialog body (Render-style copy)",
  },
  "databases.deleteConfirmPrompt": {
    message: "Type {phrase} below to confirm.",
    description:
      "Prompt of a database page's typed confirmations; {phrase} is the exact command, such as 'sudo delete postgres <name>' (rendered bold by SudoCommandField)",
  },
  "databases.deleteCancel": {
    message: "Cancel",
    description: "Delete-confirmation dialog cancel button",
  },
  "databases.deleteConfirm": {
    message: "Delete database",
    description: "Delete-confirmation dialog confirm button",
  },
  "databases.deleteSuccess": {
    message: "Deleting {name}…",
    description: "Toast after a delete request is accepted",
  },
  "databases.deleteError": {
    message: "Couldn't delete {name}. Please try again.",
    description: "Toast when a delete request fails",
  },
  // --- Create dialog ---
  "databases.createTitle": {
    message: "New Postgres",
    description: "Create-database dialog title",
  },
  "databases.createDescription": {
    message: "Provision a managed PostgreSQL instance.",
    description: "Create-database dialog description",
  },
  "databases.fieldName": {
    message: "Name",
    description: "Create-database form field label (database name)",
  },
  "databases.fieldNamePlaceholder": {
    message: "my-database",
    description: "Create-database name input placeholder",
  },
  "databases.fieldDatabaseName": {
    message: "Database",
    description: "Create-database physical PostgreSQL database label",
  },
  "databases.fieldDatabaseNamePlaceholder": {
    message: "orders_data",
    description: "Create-database physical PostgreSQL database placeholder",
  },
  "databases.fieldDatabaseUser": {
    message: "User",
    description: "Create-database physical PostgreSQL owner-role label",
  },
  "databases.fieldDatabaseUserPlaceholder": {
    message: "orders_owner",
    description: "Create-database physical PostgreSQL owner-role placeholder",
  },
  "databases.fieldPhysicalNameReserved": {
    message: "“{name}” is reserved by PostgreSQL. Choose another name.",
    description:
      "Create-database / add-user validation for a name the managed PostgreSQL service reserves (postgres, template0/1, streaming_replica, public, none, pg_*, cnpg_*)",
  },
  "databases.fieldRoleReservedForDatadog": {
    message:
      "“{name}” is reserved for Datadog monitoring. Choose another name.",
    description:
      "Create-database / add-user validation for datadog, the role Datadog monitoring's agent reads the database as (w6/m1097, w6/290)",
  },
  "databases.fieldRoleReservedByPlatform": {
    message: "“{name}” is reserved by the platform. Choose another name.",
    description:
      "Add-user validation for primaryuser and render, which Render's add-user form refuses for a new credential (w6/290)",
  },
  "databases.fieldPhysicalNameError": {
    message:
      "Use up to 63 lowercase letters, digits, and underscores; start with a letter or underscore.",
    description: "Create-database physical PostgreSQL identifier validation",
  },
  "databases.fieldPlan": {
    message: "Compute Plan",
    description: "Create-database form field label (plan / tier)",
  },
  "databases.fieldVersion": {
    message: "PostgreSQL Version",
    description: "Create-database form field label (major version)",
  },
  "databases.fieldDisk": {
    message: "Storage",
    description: "Create-database form field label (storage size)",
  },
  "databases.fieldDiskFixed": {
    message:
      "This plan includes a fixed {size} GB disk. Choose a larger plan to set storage yourself.",
    description:
      "Create-database hint under a plan's fixed disk size, e.g. Free (w4/376)",
  },
  "databases.fieldDiskError": {
    message: "Enter a whole number between {min} and {max} GB.",
    description:
      "Create-database validation message when the disk size is below 1 GB or above the volume cap",
  },
  "databases.fieldPublic": {
    message: "Public Access",
    description: "Create-database form field label (external endpoint toggle)",
  },
  "databases.fieldPublicHint": {
    message:
      "Accepts connections with valid credentials from any IP address until you restrict them under Networking.",
    description:
      "Create-database public toggle helper text; the toggle starts on, as a Render database is reachable by default (w4/553)",
  },
  "databases.fieldPublicHintOff": {
    message:
      "External connections are blocked. Services on the private network can still connect.",
    description:
      "Create-database public toggle helper text once switched off: the database is created private (w4/553)",
  },
  "databases.monthlyTotalTitle": {
    message: "Monthly Total",
    description:
      "New Postgres: the form's last row, listing what the database costs a month (Render's copy, w3-routine/286)",
  },
  "databases.monthlyTotalDescription": {
    message: "Databases are billed and prorated by the second.",
    description: "New Postgres: under Monthly Total (Render's copy)",
  },
  "databases.monthlyTotalCompute": {
    message: "Compute",
    description:
      "New Postgres's Monthly Total: the compute plan's line, before the plan's name and its price",
  },
  "databases.monthlyTotalStorageInstances": {
    message: "{size} GB (x{instances})",
    description:
      "New Postgres's Monthly Total: the Storage line's figure while high availability bills the size on two instances (Render's copy)",
  },
  "databases.createStorageFigure": {
    message: "{size} GB Storage",
    description:
      "New Postgres's action bar: the storage chosen, after the plan's CPU and RAM; a button that goes to the storage field (Render's copy)",
  },
  "databases.fieldHighAvailability": {
    message: "High Availability",
    description: "Create-database high availability toggle label (w2/m171)",
  },
  "databases.fieldHighAvailabilityHint": {
    message:
      "Run a standby on another node that takes over if the primary fails. The standby is billed like the primary.",
    description:
      "Create-database HA toggle helper text on a plan that offers HA",
  },
  "databases.fieldHighAvailabilityPlanUnsupported": {
    message:
      "{name} does not offer high availability. Choose a plan with at least 1 CPU.",
    description:
      "Create-database HA toggle helper text when the selected plan is below 1 CPU (Render's rule)",
  },
  "databases.fieldDiskAutoscalingPlanUnsupported": {
    message: "{name} does not support disk autoscaling. Choose a paid plan.",
    description:
      "Create-database disk autoscaling toggle helper text when the selected plan's storage is fixed",
  },
  "databases.createCancel": {
    message: "Cancel",
    description: "Create-database dialog cancel button",
  },
  "databases.createSubmit": {
    message: "Create database",
    description: "Create-database dialog submit button",
  },
  "databases.createSuccess": {
    message: "Creating {name}…",
    description:
      "Toast after a create request is accepted (provisioning is async)",
  },
  "databases.createError": {
    message: "Couldn't create {name}. Please try again.",
    description: "Toast when a create request fails",
  },
  "databases.capLimitTitle": {
    message: "Postgres limit reached",
    description:
      "Alert title when the workspace's Postgres creation cap is hit (w7/m9)",
  },
  "databases.capLimitUpgrade": {
    message: "Upgrade plan",
    description:
      "Upgrade CTA button inside the Postgres cap-limit Alert (w7/m9)",
  },
  // --- Detail metadata ---
  "databases.metaTitle": {
    message: "General",
    description: "Info page's General card title (Render's General, w6/m1096)",
  },
  "databases.statusReasonClusterFailed": {
    message:
      "The database cluster rejected its configuration, so the latest change could not be applied.",
    description:
      "Why an unavailable database is unavailable: the operator's ClusterFailed Ready reason (bex-api statusReasonCode)",
  },
  "databases.statusReasonClusterReadFailed": {
    message: "The database cluster's state could not be read.",
    description:
      "Why an unavailable database is unavailable: the operator's ClusterReadFailed Ready reason (bex-api statusReasonCode)",
  },
  "databases.statusReasonNetworkPolicyFailed": {
    message: "The database's network policy could not be applied.",
    description:
      "Why an unavailable database is unavailable: the operator's NetworkPolicyFailed Ready reason (bex-api statusReasonCode)",
  },
  "databases.statusReasonDiskAutoscalingFailed": {
    message: "Disk autoscaling could not be applied.",
    description:
      "Why an unavailable database is unavailable: the operator's DiskAutoscalingFailed Ready reason (bex-api statusReasonCode)",
  },
  "databases.statusReasonExportFailed": {
    message: "A database export could not be started.",
    description:
      "Why an unavailable database is unavailable: the operator's ExportFailed Ready reason (bex-api statusReasonCode)",
  },
  "databases.statusReasonPoolerFailed": {
    message: "The connection pooler could not be provisioned.",
    description:
      "Why an unavailable database is unavailable: the operator's PoolerFailed Ready reason (bex-api statusReasonCode)",
  },
  "databases.statusReasonExtensionsFailed": {
    message:
      "The database's managed extensions could not be installed, so it is not available yet.",
    description:
      "Why an unavailable database is unavailable: the operator's ExtensionsFailed Ready reason (bex-api statusReasonCode)",
  },
  "databases.statusReasonPostUpgradeBackupFailed": {
    message: "The backup after the version upgrade could not be taken.",
    description:
      "Why an unavailable database is unavailable: the operator's PostUpgradeBackupFailed Ready reason (bex-api statusReasonCode)",
  },
  "databases.statusReasonMajorVersionUpgradeFailed": {
    message:
      "The major version upgrade failed; the database stays on its current version.",
    description:
      "Why an unavailable database is unavailable: the operator's MajorVersionUpgradeFailed Ready reason (bex-api statusReasonCode)",
  },
  "databases.statusReasonStorageShrinkRejected": {
    message:
      "Postgres storage only grows: the disk can't go below its allocated {size} GB.",
    description:
      "Why an unavailable database is unavailable: the operator's StorageShrinkRejected Ready reason (bex-api statusReasonCode)",
  },
  "databases.statusReasonRecoveryUnavailable": {
    message: "The database can't be restored: no backup store is configured.",
    description:
      "Why an unavailable database is unavailable: the operator's RecoveryUnavailable Ready reason (bex-api statusReasonCode)",
  },
  "databases.statusReasonRecoveryFailed": {
    message:
      "Restoring the source database's backup failed, so this database never became available. Delete it and start a new recovery.",
    description:
      "Why a failed recovery failed: the operator's RecoveryFailed Ready reason (bex-api statusReasonCode, w6/m731)",
  },
  "databases.statusReasonBackupStoreUnavailable": {
    message: "The database's backup storage could not be set up.",
    description:
      "Why an unavailable database is unavailable: the operator's BackupStoreUnavailable Ready reason (bex-api statusReasonCode)",
  },
  "databases.statusReasonScheduledBackupFailed": {
    message: "The daily backup could not be scheduled.",
    description:
      "Why an unavailable database is unavailable: the operator's ScheduledBackupFailed Ready reason (bex-api statusReasonCode)",
  },
  "databases.statusReasonScheduledBackupCleanupFailed": {
    message: "The daily backup schedule could not be removed.",
    description:
      "Why an unavailable database is unavailable: the operator's ScheduledBackupCleanupFailed Ready reason (bex-api statusReasonCode)",
  },
  "databases.metaStatus": {
    message: "Status",
    description: "Database detail metadata row label",
  },
  "databases.metaPlan": {
    message: "Compute plan",
    description: "Database detail metadata row label",
  },
  "databases.metaVersion": {
    message: "Version",
    description: "Database detail metadata row label",
  },
  "databases.versionLabel": {
    message: "PostgreSQL {version}",
    description: "Formatted PostgreSQL major version label",
  },
  "databases.versionUpgradeDowntime": {
    message:
      "The database and any replicas will be temporarily unavailable during the upgrade.",
    description:
      "Version upgrade page: first sentence of the downtime notice under Upgrade this database",
  },
  "databases.versionUpgradeConfirm": {
    message: "Upgrade to PostgreSQL {version}",
    description:
      "Version upgrade page: the button that starts the upgrade of this database",
  },
  "databases.versionUpgradeAccepted": {
    message: "Starting upgrade to PostgreSQL {version}",
    description: "Toast after a PostgreSQL major-version upgrade is accepted",
  },
  "databases.versionUpgradeError": {
    message: "Couldn't start the PostgreSQL upgrade. Please try again.",
    description: "Fallback error when the PostgreSQL upgrade mutation fails",
  },
  "databases.versionUpgradeDowntimeDetail": {
    message:
      "This typically takes less than an hour. Your database and replicas will be unavailable until the upgrade finishes.",
    description: "Version upgrade page: second sentence of the downtime notice",
  },
  "databases.versionUpgradeHeading": {
    message: "Postgres Version Upgrades",
    description:
      "Version upgrade page title and document title (Render: Postgres Version Upgrades)",
  },
  "databases.versionUpgradeCurrent": {
    message: "Current version: PostgreSQL {version}",
    description:
      "Version upgrade page: badge naming the database's current major version",
  },
  "databases.versionUpgradeLatest": {
    message:
      "This database is running the latest supported version of PostgreSQL.",
    description:
      "Version upgrade page: shown when the database already runs the latest major",
  },
  "databases.versionUpgradeStepsTitle": {
    message: "Steps to upgrade",
    description: "Version upgrade page: heading over the upgrade steps",
  },
  "databases.versionUpgradeStepsDocs": {
    message: "{docs} for more details on upgrading.",
    description:
      "Version upgrade page: sentence after the steps heading; {docs} is the See the docs link",
  },
  "databases.versionUpgradeDocsLink": {
    message: "See the docs",
    description: "Version upgrade page: link to the upgrade documentation",
  },
  "databases.versionUpgradeChangesTitle": {
    message:
      "Upgrading makes these changes to your database, which can't be undone:",
    description:
      "Version upgrade page: title of the list of changes an upgrade makes for good",
  },
  "databases.versionUpgradeChangePitr": {
    message:
      "Point-in-Time Recovery starts again from the upgrade: the database can't be recovered to a time before it.",
    description:
      "Version upgrade page: irreversible change — point-in-time recovery restarts at the upgrade",
  },
  "databases.versionUpgradeChangeExtensions": {
    message: "Installed extensions are updated with ALTER EXTENSION UPDATE.",
    description:
      "Version upgrade page: irreversible change — installed extensions are updated with ALTER EXTENSION UPDATE",
  },
  "databases.versionUpgradeChangeNoDowngrade": {
    message: "The database can't return to PostgreSQL {version}.",
    description:
      "Version upgrade page: irreversible change — no return to the current major",
  },
  "databases.versionUpgradeBlockedTitle": {
    message: "Extensions block upgrading",
    description:
      "Version upgrade page: title of the notice listing extensions that block the upgrade",
  },
  "databases.versionUpgradeBlockedBody": {
    message:
      "A database with these extensions enabled can't be upgraded. Drop them (DROP EXTENSION) first:",
    description:
      "Version upgrade page: explanation above the list of blocking extensions",
  },
  "databases.versionUpgradeStepsLabel": {
    message: "Upgrade steps",
    description:
      "Version upgrade page: accessible name of the ordered list of upgrade steps",
  },
  "databases.versionUpgradeCloneStep": {
    message: "Upgrade a clone of this database (recommended)",
    description:
      "Version upgrade page: title of the first step (Render: Upgrade a clone of this database (recommended))",
  },
  "databases.versionUpgradeCloneBody": {
    message:
      "Perform a test upgrade on a disposable copy to confirm that it completes successfully.",
    description: "Version upgrade page: why to clone first",
  },
  "databases.versionUpgradeCloneBilling": {
    message:
      "Clones are billed identically to any other database with the same specs. Make sure to delete the clone when you're done testing.",
    description: "Version upgrade page: clone billing reminder",
  },
  "databases.versionUpgradeCloneAction": {
    message: "Clone this database",
    description:
      "Version upgrade page: button that creates the point-in-time clone",
  },
  "databases.versionUpgradeClonePitr": {
    message: "You can clone the database when Point-in-Time Recovery is ready.",
    description:
      "Version upgrade page: tooltip while the clone button waits for point-in-time recovery",
  },
  "databases.versionUpgradeCloneCreated": {
    message: "A clone database has been created: {name}.",
    description:
      "Version upgrade page: toast after the clone is created; {name} is the clone",
  },
  "databases.versionUpgradeCloneView": {
    message: "View Postgres clone",
    description: "Version upgrade page: link to the clone's own upgrade page",
  },
  "databases.versionUpgradeCloneError": {
    message: "Couldn't create the clone. Please try again.",
    description:
      "Version upgrade page: fallback error when the clone cannot be created",
  },
  "databases.versionUpgradeThisStep": {
    message: "Upgrade this database",
    description:
      "Version upgrade page: title of the step that upgrades this database",
  },
  "databases.versionUpgradeRunning": {
    message: "Upgrading...",
    description:
      "Version upgrade page: upgrade button label while the upgrade runs",
  },
  "databases.versionUpgradeNotReady": {
    message:
      "Upgrading will be available once the database is available and Point-in-Time Recovery is initialized.",
    description:
      "Version upgrade page: tooltip while the upgrade button waits for the database and point-in-time recovery",
  },
  "databases.versionUpgradeReleaseNotes": {
    message: "Read release notes",
    description:
      "Version upgrade page: link to PostgreSQL's release notes for the target major",
  },
  "databases.versionUpgradeStatusLabel": {
    message: "Upgrade status and logs",
    description:
      "Version upgrade page: accessible name of a run's status and logs section",
  },
  "databases.versionUpgradeStateInProgress": {
    message: "in progress",
    description: "Version upgrade page: run state badge",
  },
  "databases.versionUpgradeStateSucceeded": {
    message: "succeeded",
    description: "Version upgrade page: run state badge",
  },
  "databases.versionUpgradeStateFailed": {
    message: "failed",
    description: "Version upgrade page: run state badge",
  },
  "databases.versionUpgradeLogsEmpty": {
    message: "Logs that match your search parameters will appear here.",
    description:
      "Version upgrade page: empty logs explanation for a finished run",
  },
  "databases.versionUpgradeLogsEmptyRunning": {
    message:
      "Logs that match your search parameters will appear here. It can take a few minutes for logs to appear after the upgrade starts.",
    description:
      "Version upgrade page: empty logs explanation while the run is in progress",
  },
  "databases.versionUpgradeLastAttempt": {
    message: "Last Upgrade Attempt",
    description:
      "Version upgrade page: title of the card holding the last finished run",
  },
  "databases.versionUpgradeSucceededTitle": {
    message: "Upgrade succeeded",
    description: "Toast title when an upgrade the page watched succeeds",
  },
  "databases.versionUpgradeSucceededBody": {
    message: "Your database was updated to Postgres {version}.",
    description: "Toast body when an upgrade the page watched succeeds",
  },
  "databases.versionUpgradeFailedTitle": {
    message: "Upgrade failed",
    description: "Toast title when an upgrade the page watched fails",
  },
  "databases.versionUpgradeFailedBannerTitle": {
    message: "Upgrade failed.",
    description:
      "Banner title on Info and the upgrade page for a failed upgrade nobody dismissed",
  },
  "databases.versionUpgradeFailedBody": {
    message:
      "Your database is still running on its current version. Review the upgrade logs, resolve the issue, then try again.",
    description: "Banner and toast body for a failed upgrade",
  },
  "databases.versionUpgradeDismiss": {
    message: "Dismiss error",
    description:
      "Button that acknowledges a failed upgrade (Render: Dismiss error)",
  },
  "databases.versionUpgradeDismissError": {
    message: "Couldn't dismiss the error. Please try again.",
    description: "Fallback error when acknowledging a failed upgrade fails",
  },
  "databases.versionUpgradeAvailableTitle": {
    message: "PostgreSQL {version} is available.",
    description: "Info banner title when a newer PostgreSQL major is available",
  },
  "databases.versionUpgradeAvailableBody": {
    message: "Upgrade for improved performance and additional features.",
    description: "Info banner body when a newer PostgreSQL major is available",
  },
  "databases.versionUpgradeViewOptions": {
    message: "View upgrade options",
    description: "Info banner button that opens the version upgrade page",
  },
  "databases.versionUpgradeAvailableDismiss": {
    message: "Dismiss",
    description:
      "Accessible name of the button that dismisses the newer-major banner",
  },
  "databases.versionUpgradeLink": {
    message: "Upgrade version",
    description:
      "Info Version row link when a newer major is available (Render: Upgrade version)",
  },
  "databases.versionUpgradeViewLink": {
    message: "View upgrade",
    description:
      "Info Version row link while an upgrade runs (Render: View upgrade)",
  },
  "databases.versionUpgradeReviewLink": {
    message: "Review version details",
    description:
      "Info Version row link on the latest major (Render: Review version details)",
  },
  "databases.versionUpgradeCloneOf": {
    message: "This database is a clone of {name}.",
    description:
      "Banner title on a clone made for a test upgrade; {name} is its source database",
  },
  "databases.versionUpgradeCloneOfBody": {
    message:
      "Clones are billed identically to any other database with the same specs. Make sure to delete this clone when you're done testing.",
    description: "Banner body on a clone made for a test upgrade",
  },
  "databases.versionUpgradeDeleteClone": {
    message: "Delete this clone",
    description: "Clone banner button that opens the clone's delete action",
  },
  "databases.versionUpgradeGoToOriginal": {
    message: "Go to original database",
    description: "Clone banner link to the source database's upgrade page",
  },
  "databases.metaDatabaseName": {
    message: "Database",
    description: "Database detail metadata row label (the normalized db name)",
  },
  "databases.metaDatabaseUser": {
    message: "User",
    description: "Database detail metadata row label (owner role)",
  },
  "databases.metaStorage": {
    message: "Storage",
    description: "Database detail metadata row label (disk size)",
  },
  "databases.diskAutoscalingLabel": {
    message: "Disk autoscaling",
    description: "Label beside the database disk-usage chart toggle",
  },
  "databases.diskAutoscalingSize": {
    message: "{current} GB current · {cap} GB max",
    description: "Current and maximum Postgres disk size beside autoscaling",
  },
  "databases.diskAutoscalingHint": {
    message:
      "At 90% full, storage grows by 50%, rounded up to 5 GB. Increases are permanent and limited to once every 6 hours.",
    description:
      "What disk autoscaling does, under its row on the Plan page and in New Postgres; a Learn more link follows",
  },
  "databases.diskAutoscalingCurrentSize": {
    message: "{current} GB current",
    description: "Current disk size while plan limits are unavailable",
  },
  "databases.diskAutoscalingPlanUnsupported": {
    message:
      "This plan does not support disk autoscaling. An existing setting can be turned off.",
    description: "Plan restriction beside the disk autoscaling switch",
  },
  "databases.diskAutoscalingEnabled": {
    message: "Disk autoscaling enabled.",
    description: "Toast after enabling Postgres disk autoscaling",
  },
  "databases.diskAutoscalingDisabled": {
    message: "Disk autoscaling disabled.",
    description: "Toast after disabling Postgres disk autoscaling",
  },
  "databases.diskAutoscalingError": {
    message: "Couldn't update disk autoscaling. Please try again.",
    description: "Toast when the disk-autoscaling mutation fails",
  },
  "databases.metaHighAvailability": {
    message: "High availability",
    description:
      "Database detail metadata row label (HA — single-instance MVP is No)",
  },
  "databases.metaPublic": {
    message: "Public access",
    description: "Database detail metadata row label (external endpoint)",
  },
  "databases.metaExternalHost": {
    message: "External host",
    description: "Database detail metadata row label (SNI hostname)",
  },
  "databases.metaCreated": {
    message: "Created",
    description: "Database detail metadata row label (relative age)",
  },
  "databases.metaExpires": {
    message: "Expires",
    description:
      "Details row: when a free database expires (Render's expiresAt, w8/m126)",
  },
  "databases.expirySoon": {
    message:
      "This free database expires on {expiresAt} and then stops serving.",
    description: "Warning within 7 days of a free database's expiry",
  },
  "databases.expiryExpired": {
    message:
      "This free database has expired and is suspended. It and its data will be deleted on {deleteAt}.",
    description:
      "Warning on an expired free database during its 14-day grace period",
  },
  "databases.expiryUpgrade": {
    message: "Upgrade to a paid plan",
    description: "Link from the expiry warning to the Plan section",
  },
  "databases.expiryHintSoon": {
    message: "Expires soon",
    description: "List-row hint on a free database within 7 days of expiry",
  },
  "databases.expiryHintExpired": {
    message: "Expired",
    description: "List-row hint on an expired free database",
  },
  "databases.statusReasonFreeExpired": {
    message:
      "This free database has expired. Upgrade it to a paid plan to restore it.",
    description:
      "Why a suspended database is suspended: its free plan expired (bex-api statusReasonCode POSTGRES_FREE_EXPIRED, w8/m126)",
  },
  "databases.statusReasonStorageFull": {
    message:
      "This database exceeded its storage limit, so it was suspended to prevent data loss. Resume it, then increase its storage within 30 minutes, or it will be suspended again.",
    description:
      "Why a suspended database is suspended: its storage was full (bex-api statusReasonCode POSTGRES_STORAGE_FULL, w6/m730). The window is the operator's 30-minute grace after a resume",
  },
  "databases.statusReasonStorageFullUnavailable": {
    message:
      "This database ran out of storage and cannot start. Increase its storage, or it will be suspended to prevent data loss.",
    description:
      "Why a database is unavailable: the operator found its storage full and it is down, typically after Resume Database while CloudNativePG cannot start PostgreSQL without a free WAL segment (bex-api statusReasonCode POSTGRES_STORAGE_FULL_UNAVAILABLE, w6/m730 t005)",
  },
  "databases.yes": {
    message: "Yes",
    description: "Metadata value for a true boolean field",
  },
  "databases.no": {
    message: "No",
    description: "Metadata value for a false boolean field",
  },
  // --- Connection info panel ---
  "databases.connTitle": {
    message: "Connections",
    description: "Connection-info panel card title",
  },
  "databases.connDescription": {
    message:
      "Connection strings and the database password. Revealed only when you ask — never shown automatically.",
    description: "Connection-info panel card description",
  },
  "databases.connReveal": {
    message: "Reveal connection info",
    description: "Button that fetches the connection info on demand",
  },
  "databases.connHide": {
    message: "Hide connection info",
    description: "Button that clears the revealed connection info",
  },
  "databases.connLogicalReplicationTitle": {
    message: "Logical replication",
    description:
      "Heading of the logical-replication note on the Connections card",
  },
  "databases.connLogicalReplicationBody": {
    message:
      "Off by default. On a Pro workspace or higher, a database with at least 10 GB of storage can publish its changes to subscribers inside or outside bex. To enable it, {support} with this database's ID, the credential subscribers connect as, the schemas they read, and whether to publish all tables. Then create publications with CREATE PUBLICATION … FOR TABLE as this database's user, and connect subscribers to the external URL, never the pooled one. It can also subscribe to another database inside or outside bex: ask the same way, naming the credential that creates subscriptions, then run CREATE SUBSCRIPTION once the tables exist (a subscriber needs PostgreSQL 16 or later, so upgrade an older database first).",
    description:
      "Logical-replication note on the Connections card: off by default, enabled on request (Render's rules)",
  },
  "databases.logicalReplicationRequestSubject": {
    message: "Enable logical replication for {id}",
    description:
      "Subject of the mail to bex's support that the logical-replication note's link opens; {id} is the database's dpg- id (w2/m1124)",
  },
  "databases.logicalReplicationRequestBody": {
    message:
      "Please enable logical replication on this database.\n\nDatabase ID: {id}\nPublisher, subscriber or both:\nRole that subscribers connect as (or that creates subscriptions):\nSchemas that subscribers read:\nPublish all tables? (yes or no; if no, which):\n",
    description:
      "Body of that mail: the four inputs Render's support asks for when a logical-replication request is made, as blanks to fill; {id} is the database's dpg- id (w2/m1124)",
  },
  "databases.connPassword": {
    message: "Password",
    description: "Connection-info field label (database password)",
  },
  "databases.connShowPassword": {
    message: "Show password",
    description: "Accessible label to unmask the password",
  },
  "databases.connHidePassword": {
    message: "Hide password",
    description: "Accessible label to re-mask the password",
  },
  "databases.connInternal": {
    message: "Internal connection string",
    description: "Connection-info field label (in-cluster URL)",
  },
  "databases.connExternal": {
    message: "External connection string",
    description: "Connection-info field label (public URL, TLS)",
  },
  "databases.connReplicaInternal": {
    message: "Internal connection string, read replica {name}",
    description:
      "Connection-info field label for a read replica's in-cluster URL (w5/m1055)",
  },
  "databases.connReplicaExternal": {
    message: "External connection string, read replica {name}",
    description:
      "Connection-info field label for a read replica's public URL (w5/m1055)",
  },
  "databases.connPsql": {
    message: "psql command",
    description: "Connection-info field label (ready-to-run psql command)",
  },
  "databases.connCaLabel": {
    message: "Server CA certificate",
    description: "Connection-info field label (private server CA bundle)",
  },
  "databases.connCaDownload": {
    message: "Download CA certificate",
    description: "Button downloading the server CA PEM file",
  },
  "databases.connCaHelp": {
    message:
      "External connections verify this database's certificate against its private server CA (sslmode=verify-full stays required). Download {file}, then point your client at the saved file — for the psql command or the external connection string, prefix it with:",
    description:
      "Explanation above the PGSSLROOTCERT example; {file} is the downloaded CA filename",
  },
  "databases.connCaSnippet": {
    message: "Example environment prefix pointing at the downloaded CA",
    description:
      "Accessible label for the copyable PGSSLROOTCERT example snippet",
  },
  "databases.connCertPendingTitle": {
    message: "Publicly trusted certificate is being issued",
    description:
      "Connections card note title while a public database's Let's Encrypt certificate is still pending (w4/m357)",
  },
  "databases.connCertPendingBody": {
    message:
      "A publicly trusted certificate is being issued (usually a few minutes). Until then, connect with the CA below or sslmode=require. Once it is issued, the external URL needs no CA, as on Render; hide and reveal again to refresh.",
    description:
      "Connections card note body while the public database certificate is pending",
  },
  "databases.connCertFailedTitle": {
    message: "Publicly trusted certificate not issued yet",
    description:
      "Connections card note title when issuing a public database's certificate failed (w4/m357)",
  },
  "databases.connCertFailedBody": {
    message:
      "Issuing this database's publicly trusted certificate failed, and bex retries it automatically. The CA path works meanwhile: connect with the CA below or sslmode=require.",
    description:
      "Connections card note body when the public database certificate failed to issue",
  },
  "databases.connErrorTitle": {
    message: "Couldn't load connection info",
    description: "Connection-info panel error title",
  },
  "databases.connErrorBody": {
    message:
      "The database may still be provisioning, or you may not have permission to view its credentials.",
    description: "Connection-info panel error body",
  },
  "databases.copied": {
    message: "Copied to clipboard",
    description: "Toast after copying a connection field",
  },
  "databases.copyError": {
    message: "Couldn't copy to clipboard",
    description: "Toast when clipboard copy fails",
  },
  "databases.loading": {
    message: "Loading…",
    description: "Generic loading placeholder in a detail panel",
  },
  // --- Bottom action row (Render parity: Info page footer buttons) ---
  "databases.dangerDelete": {
    message: "Delete Database",
    description: "Detail-page bottom action: permanently delete the database",
  },
  "databases.dangerRestart": {
    message: "Restart Database",
    description: "Detail-page bottom action: rolling restart of the primary",
  },
  "databases.dangerSuspend": {
    message: "Suspend Database",
    description:
      "Detail-page bottom action: hibernate the database (stop compute, keep data)",
  },
  "databases.dangerResume": {
    message: "Resume Database",
    description: "Detail-page bottom action: wake a suspended database",
  },
  // --- Lifecycle actions (suspend / resume / restart) ---
  "databases.actionSuspend": {
    message: "Suspend",
    description: "Row action: hibernate the database (stop compute, keep data)",
  },
  "databases.actionResume": {
    message: "Resume",
    description: "Row action: wake a suspended database",
  },
  "databases.actionRestart": {
    message: "Restart",
    description: "Row action: rolling restart of the primary",
  },
  "databases.suspendConfirmBody": {
    message: "Are you sure you want to suspend this database?",
    description:
      "Suspend Database dialog: its first line (Render's words, w6/491)",
  },
  "databases.suspendConfirmDetail": {
    message:
      "Please confirm you would like to suspend {name}. Compute stops and the database becomes unreachable, but its data is preserved. Resume it any time to bring it back.",
    description:
      "Suspend Database dialog: Render's sentence, {name} being the database's name in bold, then what a suspend does on bex (w6/491)",
  },
  "databases.suspendConfirmReplicas_one": {
    message: "This action will also suspend the associated read replica.",
    description:
      "Suspend Database dialog, a database with one read replica (Render's words, w6/491)",
  },
  "databases.suspendConfirmReplicas_other": {
    message: "This action will also suspend the associated read replicas.",
    description:
      "Suspend Database dialog, a database with several read replicas (Render's words, w6/491)",
  },
  "databases.restartConfirmTitle": {
    message: "Restart {name}?",
    description: "Restart-confirmation dialog title",
  },
  "databases.restartConfirmBody": {
    message:
      "The primary is restarted. Connections drop briefly while it comes back.",
    description: "Restart-confirmation dialog body",
  },
  "databases.toastSuspendSuccess": {
    message: "Suspending {name}…",
    description: "Toast after a suspend request is accepted",
  },
  "databases.toastResumeSuccess": {
    message: "Resuming {name}…",
    description: "Toast after a resume request is accepted",
  },
  "databases.toastRestartSuccess": {
    message: "Restarting {name}…",
    description: "Toast after a restart request is accepted",
  },
  "databases.toastLifecycleError": {
    message: "Couldn't complete the action on {name}. Please try again.",
    description: "Toast when a lifecycle verb fails",
  },
  // --- Recovery panel ---
  "databases.recoveryDescription": {
    message:
      "Point-in-time recovery and backups. Restore always creates a new database — this one is never modified.",
    description: "Recovery panel card description",
  },
  "databases.recoveryDisabled": {
    message:
      "Backups aren't enabled for this plan, so recovery isn't available. Upgrade to a plan with backups to enable point-in-time recovery.",
    description: "Recovery panel state when the plan has no backups",
  },
  "databases.recoveryStoreUnavailable": {
    message:
      "Backups are unavailable because this database's backup storage could not be set up, so recovery isn't available right now.",
    description:
      "Recovery panel state when the plan includes backups but the database's backup storage could not be set up (statusReasonCode BackupStoreUnavailable, w6/305)",
  },
  "databases.recoveryUnavailable": {
    message: "Could not read recovery information. Please try again.",
    description: "Recovery panel state when backup metadata could not be read",
  },
  "databases.recoveryEarliest": {
    message: "Earliest restore point",
    description: "Recovery panel field (earliest recoverable time)",
  },
  "databases.recoveryWindowRange": {
    message: "You can restore to any time from then until ten minutes ago.",
    description:
      "Recovery panel text under the earliest restore point: how late a restore can go (ten minutes before now, w7/m453)",
  },
  "databases.recoveryWindowNotEstablished": {
    message: "Not established yet",
    description: "Recovery panel value before the PITR window is established",
  },
  "databases.recoveryRestore": {
    message: "Restore to new instance",
    description: "Recovery panel button that opens the restore dialog",
  },
  "databases.recoveryRestoreUnavailable": {
    message:
      "Restore becomes available once the first recoverability point is established.",
    description: "Reason restore is disabled before the PITR window opens",
  },
  "databases.recoveryCreateExport": {
    message: "Create export",
    description: "Recovery panel button that triggers an on-demand export",
  },
  "databases.recoveryBackups": {
    message: "Backups",
    description: "Recovery panel backup-list heading",
  },
  "databases.recoveryNoBackups": {
    message: "No backups yet.",
    description: "Recovery panel empty backup list",
  },
  "databases.recoveryBackupStatusPending": {
    message: "Pending",
    description: "Postgres backup status",
  },
  "databases.recoveryBackupStatusRunning": {
    message: "Running",
    description: "Postgres backup status",
  },
  "databases.recoveryBackupStatusCompleted": {
    message: "Completed",
    description: "Postgres backup status",
  },
  "databases.recoveryBackupStatusFailed": {
    message: "Failed",
    description: "Postgres backup status",
  },
  "databases.recoveryExportScope": {
    message:
      "An export contains the database {database} only. Other databases created in this instance are not included.",
    description:
      "Recovery panel note naming the one database a logical export contains (w8/258)",
  },
  "databases.recoveryExports": {
    message: "Exports",
    description: "Recovery panel export-list heading",
  },
  "databases.recoveryNoExports": {
    message: "No exports yet.",
    description: "Recovery panel empty export list",
  },
  "databases.recoveryDownloadExport": {
    message: "Download",
    description: "Download an available logical database export",
  },
  "databases.recoveryDownloadUnavailable": {
    message: "This export is no longer available for download.",
    description: "Toast when Download finds the export is no longer available",
  },
  "databases.recoveryDownloadError": {
    message: "Couldn't get the download link. Please try again.",
    description: "Toast when the download link of an export cannot be fetched",
  },
  "databases.recoveryExportInProgress": {
    message: "An export is already in progress.",
    description: "Reason the create-export button is disabled",
  },
  "databases.recoveryExportSuspended": {
    message: "This database is suspended. Resume it to create an export.",
    description:
      "Reason the create-export button is disabled while the database is suspended",
  },
  "databases.recoveryExportNotAvailable": {
    message:
      "The database has to be available before you can create an export.",
    description:
      "Reason the create-export button is disabled while the database is neither available nor suspended, such as one being created, restarted or upgraded",
  },
  "databases.recoveryExportTooLarge": {
    message: "Exports are disabled for databases exceeding 1TB disk used.",
    description:
      "Render's tooltip when Create export is disabled because the database uses more than 1 TiB of disk (w3/130)",
  },
  "databases.recoveryExportPreparing": {
    message: "The export is still being prepared.",
    description: "Reason an in-progress export cannot be downloaded",
  },
  "databases.recoveryExportExpired": {
    message: "This export has expired and its artifact was removed.",
    description: "Reason an expired export cannot be downloaded",
  },
  "databases.recoveryExportUnavailable": {
    message: "This export isn't available for download.",
    description: "Fallback reason an export cannot be downloaded",
  },
  "databases.recoveryExportFailure": {
    message: "Export failed: {reason}",
    description: "Logical export failure reason",
  },
  "databases.recoveryExportStatusCreated": {
    message: "Created",
    description: "Logical export status",
  },
  "databases.recoveryExportStatusRunning": {
    message: "Running",
    description: "Logical export status",
  },
  "databases.recoveryExportStatusAvailable": {
    message: "Available",
    description: "Logical export status",
  },
  "databases.recoveryExportStatusFailed": {
    message: "Failed",
    description: "Logical export status",
  },
  "databases.recoveryExportStatusExpiring": {
    message: "Expiring",
    description: "Logical export status",
  },
  "databases.recoveryExportStatusExpired": {
    message: "Expired",
    description: "Logical export status",
  },
  "databases.recoveryRestoreTitle": {
    message: "Restore to a new database",
    description: "Restore dialog title",
  },
  "databases.recoveryRestoreBody": {
    message:
      "Provision a new database restored from this one's backups. The source is left untouched.",
    description: "Restore dialog body",
  },
  "databases.recoveryRestoreName": {
    message: "New database name",
    description: "Restore dialog field label",
  },
  "databases.recoveryRestoreTime": {
    message: "Point in time (optional)",
    description: "Restore dialog target-time field label",
  },
  "databases.recoveryRestoreTimeHint": {
    message: "Leave empty to restore the latest available point.",
    description: "Restore dialog target-time helper text",
  },
  "databases.recoveryRestoreTimeZone": {
    message: "Times are in your local time zone ({zone}).",
    description: "Restore dialog target-time zone note",
  },
  "databases.recoveryRestoreTimeOutOfWindow": {
    message:
      "Pick a time between the earliest restore point and ten minutes ago.",
    description:
      "Restore dialog target-time out-of-window error (the window ends ten minutes before now, w7/m453)",
  },
  "databases.recoveryRetentionWindow_one": {
    message:
      "{plan} workspaces can restore to any point in the past {count} day.",
    description:
      "Recovery panel hint: how far back the workspace plan may restore a Postgres (w7/m453, from bex-api databaseRecoveryInfo.retention)",
  },
  "databases.recoveryRetentionWindow_other": {
    message:
      "{plan} workspaces can restore to any point in the past {count} days.",
    description:
      "Recovery panel hint: how far back the workspace plan may restore a Postgres (w7/m453, from bex-api databaseRecoveryInfo.retention)",
  },
  "databases.recoveryRetentionUpgrade_one": {
    message: "{plan} keeps {count} day.",
    description:
      "Recovery panel hint: the cheapest plan that restores further back, and its days (w7/m453)",
  },
  "databases.recoveryRetentionUpgrade_other": {
    message: "{plan} keeps {count} days.",
    description:
      "Recovery panel hint: the cheapest plan that restores further back, and its days (w7/m453)",
  },
  "databases.recoveryRestoreConfirm": {
    message: "Start recovery",
    description:
      "Restore dialog confirm button (Render's Start Recovery, w6/m732)",
  },
  "databases.recoveryCopySettings": {
    message: "Copy existing settings?",
    description:
      "Restore dialog question (Render's Copy Existing Settings, w6/m732)",
  },
  "databases.recoveryCopySettingsYes": {
    message: "Yes",
    description: "Restore dialog Copy Existing Settings answer",
  },
  "databases.recoveryCopySettingsYesHint": {
    message: "The new database uses this database's plan and environment.",
    description:
      "Restore dialog: what Yes to Copy Existing Settings does (w6/m732)",
  },
  "databases.recoveryCopySettingsNo": {
    message: "No",
    description: "Restore dialog Copy Existing Settings answer",
  },
  "databases.recoveryCopySettingsNoHint": {
    message: "Choose a plan and environment for the new database.",
    description:
      "Restore dialog: what No to Copy Existing Settings does (w6/m732)",
  },
  "databases.recoveryAllowListCopied": {
    message: "The IP allow list is always copied from this database.",
    description:
      "Restore dialog note: Render always copies the source's IP allow list to a recovery (w6/m732)",
  },
  "databases.recoveryCustomize": {
    message: "Customize recovery",
    description:
      "Restore dialog button after No, and the title of the step it opens (Render's Customize Recovery, w6/m732)",
  },
  "databases.recoveryCustomizeBody": {
    message:
      "Choose the new database's plan and environment. Plans below this database's are not offered.",
    description:
      "Customize Recovery description: plan and environment, never a plan below the source's (w6/m732)",
  },
  "databases.recoveryCustomizePlan": {
    message: "Plan",
    description: "Customize Recovery plan list label",
  },
  "databases.recoveryCustomizeEnvironmentPick": {
    message: "Choose an environment",
    description: "Customize Recovery environment select placeholder",
  },
  "databases.recoveryCustomizeProjectPick": {
    message: "Choose a project",
    description: "Customize Recovery project select placeholder",
  },
  "databases.recoveryCustomizeBack": {
    message: "Back",
    description:
      "Customize Recovery button back to the restore dialog's first step",
  },
  "databases.recoveryCustomizeSourceUnavailable": {
    message: "Couldn't read this database's settings.",
    description:
      "Customize Recovery error when the source database's plan and placement cannot be read",
  },
  "databases.recoveryExportStarted": {
    message: "Export started.",
    description: "Toast after an export is triggered",
  },
  "databases.recoveryExportError": {
    message: "Couldn't start the export. Please try again.",
    description: "Toast when an export request fails",
  },
  "databases.recoveryRestoreStarted": {
    message: "Restoring into {name}…",
    description: "Toast after a restore request is accepted",
  },
  "databases.recoveryRestoreError": {
    message: "Couldn't restore. Please try again.",
    description: "Toast when a restore request fails",
  },
  // --- Credential Rotation and Networking cards (w6/m1096) ---
  "databases.credentialsTitle": {
    message: "Credential Rotation",
    description:
      "Title of the Info page's credentials card, Render's own (w6/m1096)",
  },
  "databases.credentialsDescription": {
    message: "Create new {credentials} and delete the old ones when ready.",
    description:
      "Description of the Info page's Credential Rotation card, Render's own (w6/m1096); {credentials} is databases.credentialsDescriptionLink",
  },
  "databases.credentialsDescriptionLink": {
    message: "default credentials",
    description:
      "The {credentials} of databases.credentialsDescription, linking bex's docs on credentials, as Render's links its own (w6/449)",
  },
  "databases.credentialsUnusableTitle": {
    message: "Credentials",
    description:
      "Title of the Info page's credentials card while the database is not available or the member may not manage credentials, Render's own (w6/448)",
  },
  "databases.credentialsUntilReady": {
    message: "Unavailable until database is ready",
    description:
      "All the Info page's Credentials card says while the database is not available, a suspended one included (Render's words, w6/448)",
  },
  "databases.credentialsUnread": {
    message:
      "We're sorry, we weren't able to load these credentials. Please refresh to try again.",
    description:
      "Warning in the Credential Rotation card, in place of the list, when the credentials could not be read (Render's words, w6/448)",
  },
  "databases.networkingTitle": {
    message: "Networking",
    description:
      "Title of the Info page's IP allow list card, Render's own; also the link text of \"Add IP addresses in the {link} section.\" in the Connect menu and on the Connections card (w6/m1096)",
  },
  "databases.accessAllowListHint": {
    message:
      "Saving CIDR rules enables external access for matching source IPs. Saving an empty list blocks external connections. Internal access is unchanged. The rules also apply to queries through the MCP server: a refused query names the address to add.",
    description:
      "Access panel IP allowlist helper text. The last sentence: an MCP query to a database whose rules do not admit the MCP server is refused, and the refusal names the entry to add",
  },
  "databases.accessAllowListInternalOnly": {
    message:
      "External connections are disabled. Save one or more IP rules to enable access.",
    description: "External access is disabled; saving rules enables it",
  },
  "databases.accessAllowListEmpty": {
    message: "No IP rules. Save an empty list to block external connections.",
    description: "Empty datastore allowlist draft and the effect of saving it",
  },
  "databases.accessAllowListAdd": {
    message: "Add",
    description: "Access panel button to add a CIDR to the draft allowlist",
  },
  "databases.accessAllowListDescription": {
    message: "Description (optional)",
    description:
      "Placeholder for the optional per-entry allowlist description input",
  },
  "databases.accessAllowListCIDR": {
    message: "New CIDR block",
    description: "Accessible label for the add-row CIDR input",
  },
  "databases.accessAllowListCIDRRule": {
    message: "CIDR block for rule {number}",
    description: "Accessible label for an existing allowlist CIDR row",
  },
  "databases.accessAllowListDescriptionLabel": {
    message: "New rule description",
    description: "Accessible label for the add-row description input",
  },
  "databases.accessAllowListDescriptionRule": {
    message: "Description for rule {number}",
    description: "Accessible label for an existing allowlist description row",
  },
  "databases.accessAllowListRemove": {
    message: "Remove {cidr}",
    description: "Accessible label to remove a CIDR chip",
  },
  "databases.accessAllowListMoveUp": {
    message: "Move {cidr} up",
    description: "Accessible label to move an allowlist entry earlier",
  },
  "databases.accessAllowListMoveDown": {
    message: "Move {cidr} down",
    description: "Accessible label to move an allowlist entry later",
  },
  "databases.accessAllowListInvalid": {
    message: "Enter unique, valid IPv4 or IPv6 CIDR blocks.",
    description: "Validation error for database allowlist entries",
  },
  "databases.accessAllowListSave": {
    message: "Save allowlist",
    description: "Access panel button to persist the allowlist",
  },
  "databases.accessAllowListSaved": {
    message: "Allowlist updated.",
    description: "Toast after saving the IP allowlist",
  },
  "databases.accessAllowListError": {
    message: "Couldn't save the allowlist. Please try again.",
    description: "Toast when saving the allowlist fails",
  },
  "databases.accessCredentialDefault": {
    message: "Default",
    description: "Badge on the database's default credential",
  },
  "databases.accessCredentialAdd": {
    message: "New default credential",
    description:
      'Access panel button that opens the New Default Credential dialog, Render\'s "+ New default credential" (w6/m1093)',
  },
  "databases.accessCredentialName": {
    message: "Username",
    description:
      "Accessible label of the username field in the New Default Credential dialog (Render's hidden label, w6/m1093), and the credentials table's first column (w6/470)",
  },
  "databases.accessCredentialNamePlaceholder": {
    message: "randomly generated unless specified",
    description:
      "Placeholder of the New Default Credential dialog's username field, Render's own: it may stay blank, and a username is generated (w6/197, w6/m1093)",
  },
  "databases.accessCredentialNameTooLong": {
    message: "Username cannot be more than {max} characters.",
    description:
      "Add-user validation: Render's add-user form takes a username of at most {max} (50) characters (w6/290)",
  },
  "databases.accessCredentialNameInvalid": {
    message:
      "Use only lowercase letters, digits, and underscores; start with a letter or underscore.",
    description:
      "New Default Credential validation: the typed username breaks the character rule Render's add-user form checks (w6/446)",
  },
  "databases.accessCredentialNameTaken": {
    message: "Username already exists.",
    description:
      "New Default Credential validation, Render's own: the typed username is already one of the database's credentials (w6/m1093)",
  },
  "databases.accessCredentialCreateTitle": {
    message: "New Default Credential",
    description:
      'Title of the dialog "New default credential" opens, Render\'s own (w6/m1093)',
  },
  "databases.accessCredentialCreateWarning": {
    message:
      "Blueprint-managed services that reference this database's connection string will update to use the new default credential after their Blueprint's next sync.",
    description:
      "Warning in the New Default Credential dialog, Render's own: Blueprint-managed services switch to the new credential on their Blueprint's next sync (w6/m1093)",
  },
  "databases.accessCredentialCreateBody": {
    message:
      "Give your credential a unique username, like {example}. This is optional.",
    description:
      "Text of the New Default Credential dialog, Render's own; {example} is the example username database_user, shown as code (w6/m1093)",
  },
  "databases.accessCredentialCreateConfirm": {
    message: "Create Credential",
    description:
      "Button of the New Default Credential dialog that creates the credential, Render's own (w6/m1093)",
  },
  "databases.accessCredentialDelete": {
    message: "Delete {name}",
    description:
      "Deletes the database credential {name}: the row button's accessible label, and the title and confirm button of the confirmation it opens (Render's words, w6/447)",
  },
  "databases.accessCredentialDeleteBody": {
    message: "This credential will be {deleted}.",
    description:
      "Credential delete confirmation body; {deleted} is databases.accessCredentialDeleteBodyDeleted, in bold (Render's words, w6/447)",
  },
  "databases.accessCredentialDeleteBodyDeleted": {
    message: "permanently deleted",
    description:
      "The bold end of databases.accessCredentialDeleteBody (Render's words, w6/447)",
  },
  "databases.accessCredentialDeleteImpact": {
    message:
      "Any services using this credential may not be able to connect to your database and may experience interruptions.",
    description:
      "Second paragraph of the credential delete confirmation (Render's words, w6/447)",
  },
  "databases.credentialOpenConnections": {
    message: "Open Connections",
    description:
      "Credential Rotation table column: how many connections use the credential now, Render's own (w6/470)",
  },
  "databases.credentialCreated": {
    message: "Created",
    description:
      "Credential Rotation table column: when the credential was created, Render's own (w6/470)",
  },
  "databases.credentialPasswordDefault": {
    message: "You can find this password in the {section} section.",
    description:
      "Credential Rotation table: tooltip on the default credential's hidden password (Render's words, w6/470); {section} is databases.connTitle, in bold",
  },
  "databases.credentialPasswordOther": {
    message: "This password can't be shown.",
    description:
      "Credential Rotation table: tooltip on the hidden password of a credential that is not the default; bex keeps it but shows it nowhere (w6/470)",
  },
  "databases.accessCredentialError": {
    message:
      "We weren't able to create this credential. Refresh and try again?",
    description:
      "Shown in the New Default Credential dialog when creating the credential fails and bex-api gives no reason, Render's own sentence (w6/446)",
  },
  "databases.accessCredentialDeleted": {
    message: "Revocation requested for {name}.",
    description:
      "Toast after deleting a credential: the login is retired asynchronously on the next reconcile, so this confirms accepted intent, not a completed revocation",
  },
  "databases.accessCredentialDeleteError": {
    message:
      "We weren't able to delete this credential {name}. Refresh and try again?",
    description:
      "Toast when deleting a credential fails and bex-api gives no reason, Render's own sentence (w6/447)",
  },
  "databases.connPooledInternal": {
    message: "Internal pooled connection",
    description:
      "Connections card: the pooled-string label (in-cluster, w6/m1096)",
  },
  "databases.poolerPlanUnsupported": {
    message:
      "This plan does not support connection pooling. Choose a plan that supports it before enabling a pooler.",
    description:
      "General card: under the Connection Pool switch on a plan that cannot pool (w6/m1096)",
  },
  "databases.connPooledExternal": {
    message: "External pooled connection",
    description: "Connections card: the pooled-string label (public, w6/m1096)",
  },
  "databases.connPooledReplicaInternal": {
    message: "Internal pooled connection, read replica {name}",
    description:
      "Connections card: a read replica's in-cluster pooled-string label (w6/m458, w6/m1096)",
  },
  "databases.connPooledReplicaExternal": {
    message: "External pooled connection, read replica {name}",
    description:
      "Connections card: a read replica's public pooled-string label (w6/m458, w6/m1096)",
  },
  "databases.connPoolerStarting": {
    message:
      "Connection pooling is starting. Once PgBouncer is ready, reveal the connection info again to get the pooled connection strings.",
    description:
      "Connections card, after a reveal, when pooling is on but the operator has not published the pooler hosts yet (w2/m307, w6/m1096)",
  },
  "databases.poolerToggleLabel": {
    message: "Connection pool",
    description:
      "General card: the Connection Pool switch's label (Render's Info > General > Connection Pool, w2/m307, w6/m1096)",
  },
  "databases.poolerHint": {
    message:
      "Run a connection pool (PgBouncer) alongside your instance. Its pooled connection strings are under Connections.",
    description:
      "General card: help under the Connection Pool switch's label, Render's 'Run a connection pool alongside your instance.' (w6/m1096)",
  },
  "databases.poolerEnableBody": {
    message:
      "Direct connections are unaffected, and existing clients keep using them until you switch them to a pooled connection string. The pooled connection strings appear under Connections once PgBouncer is ready.",
    description:
      "Connection-pool enable confirmation body. bex creates PgBouncer and restarts nothing, where Render restarts or fails over (docs/ADR018/bex-ahead-of-render.md, w6/m1093); the pooled strings are on the Connections card (w6/m1096)",
  },
  "databases.poolerDisableBody": {
    message:
      "Direct connections are unaffected. The pooled connection strings stop working, so switch any client that uses them to a direct connection string first.",
    description:
      "Connection-pool disable confirmation body. bex deletes PgBouncer and restarts nothing (w6/m1093)",
  },
  "databases.poolerEnableConfirm": {
    message: "Enable connection pool",
    description:
      "Connection-pool enable confirmation: its title and its button (Render's words, w6/491)",
  },
  "databases.poolerDisableConfirm": {
    message: "Disable connection pool",
    description:
      "Connection-pool disable confirmation: its title and its button (Render's words, w6/491)",
  },
  "databases.poolerEnableSuccess": {
    message: "Connection pooling is being enabled for {name}.",
    description: "Toast after the connection-pool enable was accepted",
  },
  "databases.poolerDisableSuccess": {
    message: "Connection pooling is being disabled for {name}.",
    description: "Toast after the connection-pool disable was accepted",
  },
  "databases.poolerEnableError": {
    message: "Couldn't enable connection pooling for {name}.",
    description: "Fallback toast when enabling the connection pool fails",
  },
  "databases.poolerDisableError": {
    message: "Couldn't disable connection pooling for {name}.",
    description: "Fallback toast when disabling the connection pool fails",
  },
  // --- HA panel (w1/m22) ---
  "databases.haTitle": {
    message: "High Availability",
    description: "HA panel card title",
  },
  "databases.haDescription": {
    message:
      "Replicated cluster with automatic failover. When enabled, a standby takes over once the primary has been unavailable for 30 seconds.",
    description:
      "HA panel card description; Render fails over once the primary has been unavailable for 30 seconds (w6/m1094)",
  },
  "databases.haStatus": {
    message: "Status",
    description: "HA panel status row label",
  },
  "databases.haEnabled": {
    message: "Enabled",
    description: "HA panel status value when HA is active",
  },
  "databases.haDisabled": {
    message: "Disabled",
    description: "HA panel status value when HA is off",
  },
  "databases.haFailover": {
    message: "Trigger failover",
    description: "HA panel button to initiate a planned switchover",
  },
  "databases.haFailoverConfirmTitle": {
    message: "Trigger failover on {name}?",
    description: "Failover-confirmation dialog title",
  },
  "databases.haFailoverConfirmBody": {
    message:
      "This promotes a standby to primary. Connections drop briefly during the switchover. A failover with a healthy primary almost never loses data, but changes made to the primary in the last few seconds before the failover could be lost.",
    description:
      "Failover-confirmation dialog body; Render's caveat that a failover almost never loses data (w6/m1093)",
  },
  "databases.haFailoverCancel": {
    message: "Cancel",
    description: "Failover-confirmation dialog cancel button",
  },
  "databases.haFailoverConfirm": {
    message: "Trigger failover",
    description: "Failover-confirmation dialog confirm button",
  },
  "databases.haFailoverSuccess": {
    message: "Failover triggered on {name}.",
    description: "Toast after a failover request is accepted",
  },
  "databases.haFailoverError": {
    message: "Couldn't trigger failover on {name}. Please try again.",
    description: "Toast when a failover request fails",
  },
  "databases.haReadReplicas": {
    message: "Read replicas",
    description: "HA panel section heading for named read replicas",
  },
  "databases.haReadReplicasEmpty": {
    message: "No named read replicas.",
    description: "HA panel empty state for read replicas",
  },
  "databases.haReplicaInternal": {
    message: "Internal",
    description: "HA panel replica connection label (in-cluster host)",
  },
  "databases.haReplicaExternal": {
    message: "External",
    description: "HA panel replica connection label (public SNI host)",
  },
  "databases.haAddReplica": {
    message: "Add read replica",
    description:
      "HA panel button that opens the add-read-replica dialog (w5/m138)",
  },
  "databases.haAddReplicaTitle": {
    message: "Add a read replica",
    description: "Add-read-replica dialog title",
  },
  "databases.haAddReplicaBody": {
    message:
      "A read replica is a separate, billed instance that streams from the primary and serves read-only queries at its own address.",
    description: "Add-read-replica dialog description",
  },
  "databases.haReplicaNameLabel": {
    message: "Name",
    description: "Add-read-replica dialog name field label",
  },
  "databases.haReplicaNameHint": {
    message:
      "Lowercase letters, digits and hyphens, up to {max} characters. It becomes part of the replica's hostname.",
    description: "Add-read-replica name hint; max is the API's length limit",
  },
  "databases.haReplicaNameInvalid": {
    message:
      "Use 1–{max} lowercase letters, digits or hyphens, starting and ending with a letter or digit.",
    description:
      "Add-read-replica name error; mirrors the API's POSTGRES_READ_REPLICA_NAME_INVALID",
  },
  "databases.haReplicaNameDuplicate": {
    message: "This database already has a read replica named {name}.",
    description: "Add-read-replica name error for a name already in use",
  },
  "databases.haAddReplicaSubmit": {
    message: "Add replica",
    description: "Add-read-replica dialog submit button",
  },
  "databases.haAddReplicaSuccess": {
    message: "Read replica {name} is being created.",
    description: "Toast after a read replica is added",
  },
  "databases.haAddReplicaError": {
    message: "Couldn't add read replica {name}.",
    description: "Toast when adding a read replica fails",
  },
  "databases.haRemoveReplica": {
    message: "Remove",
    description: "HA panel per-replica remove button",
  },
  "databases.haRemoveReplicaTitle": {
    message: "Remove read replica {name}?",
    description: "Remove-read-replica confirmation title",
  },
  "databases.haRemoveReplicaBody": {
    message:
      "Its instance is deleted and its connection strings stop working. The primary is unaffected.",
    description: "Remove-read-replica confirmation body",
  },
  "databases.haRemoveReplicaConfirm": {
    message: "Remove replica",
    description: "Remove-read-replica confirm button",
  },
  "databases.haRemoveReplicaSuccess": {
    message: "Read replica {name} is being removed.",
    description: "Toast after a read replica is removed",
  },
  "databases.haRemoveReplicaError": {
    message: "Couldn't remove read replica {name}.",
    description: "Toast when removing a read replica fails",
  },
  "databases.haReplicaPlanUnsupported": {
    message: "Read replicas aren't available on this database's plan.",
    description: "Why Add read replica is disabled: the plan allows none",
  },
  "databases.haReplicaLimitReached": {
    message: "This database has the maximum of {max} read replicas.",
    description:
      "Why Add read replica is disabled: the plan's replica limit is reached",
  },
  "databases.haReplicaStorageTooSmall": {
    message:
      "Read replicas need at least {min} GB of storage; this database has {current} GB.",
    description:
      "Why Add read replica is disabled: storage is below the replica minimum",
  },
  "databases.haNotEnabled": {
    message: "High availability is not enabled for this database.",
    description: "HA panel line when HA is off on a plan that offers it",
  },
  "databases.haPlanUnsupported": {
    message:
      "High availability requires a plan with at least 1 CPU. This database's plan does not offer it.",
    description:
      "HA panel state when HA is off and the current plan is below 1 CPU (w8/m43, Render's rule)",
  },
  "databases.haToggleLabel": {
    message: "High availability",
    description: "Accessible name of the HA panel's on/off switch (w2/m171)",
  },
  "databases.haStarting": {
    message:
      "A standby is starting on another node. Failover is available once it is ready.",
    description:
      "HA panel line while HA is on but the standby is not ready yet",
  },
  "databases.haStopping": {
    message: "High availability is turning off. The standby is being removed.",
    description: "HA panel line while HA is off but the standby still runs",
  },
  "databases.haEnableTitle": {
    message: "Enable high availability on {name}?",
    description: "HA enable confirmation title",
  },
  "databases.haEnableBody": {
    message:
      "Enabling HA requires a database restart. Your database will be unavailable temporarily (usually for less than five minutes). The standby then runs in the same data center as the primary, on another node. It has the same compute plan and storage as the primary, takes over automatically once the primary has been unavailable for 30 seconds, and is billed like the primary.",
    description:
      "HA enable confirmation body: Render's restart warning, then where the standby runs (w6/285), its plan and storage (w6/m1093) and when it takes over (w6/m1094)",
  },
  "databases.haEnablePrice": {
    message: "The standby adds {price}.",
    description:
      "HA enable confirmation price note; {price} is a formatted monthly price: the standby's plan plus its own storage, as the plan review prices it (w6/m1093)",
  },
  "databases.haEnableConfirm": {
    message: "Enable HA",
    description: "HA enable confirmation button (Render's label)",
  },
  "databases.haDisableTitle": {
    message: "Disable high availability on {name}?",
    description: "HA disable confirmation title",
  },
  "databases.haDisableBody": {
    message:
      "The standby is removed. If the primary fails, the database is unavailable until it recovers.",
    description: "HA disable confirmation body",
  },
  "databases.haDisableConfirm": {
    message: "Disable high availability",
    description: "HA disable confirmation button",
  },
  "databases.haEnableSuccess": {
    message: "High availability is being enabled on {name}.",
    description: "Toast after HA was enabled",
  },
  "databases.haDisableSuccess": {
    message: "High availability is being disabled on {name}.",
    description: "Toast after HA was disabled",
  },
  "databases.haEnableError": {
    message: "Couldn't enable high availability on {name}.",
    description: "Fallback toast when enabling HA fails",
  },
  "databases.haDisableError": {
    message: "Couldn't disable high availability on {name}.",
    description: "Fallback toast when disabling HA fails",
  },
  "databases.planPickerHAUnsupported": {
    message:
      "{name} does not support high availability (it requires at least 1 CPU). Disable high availability first.",
    description:
      "Plan picker refusal when an HA database selects a plan below 1 CPU; mirrors the API message (w8/m43)",
  },
  "databases.planPickerStorageUnsupported": {
    message:
      "{name} allows up to {max} GB of storage. This database has {current} GB, which cannot be reduced. Choose a plan with enough storage.",
    description: "Plan change blocked by the database's existing storage",
  },
  "databases.planPickerReplicasUnsupported": {
    message:
      "Read replica limit for {name}: {max}. This database has {current}.",
    description: "Plan change blocked by the database's read replicas",
  },
  "databases.planPickerAutoscalingUnsupported": {
    message:
      "{name} does not support disk autoscaling. Turn off disk autoscaling first.",
    description: "Plan change blocked while disk autoscaling is enabled",
  },
  "databases.planPickerPoolerUnsupported": {
    message:
      "{name} does not support connection pooling. Disable the pooler first.",
    description: "Plan change blocked while a connection pooler is enabled",
  },
  // --- Plan section (m16) ---
  "databases.planTitle": {
    message: "Compute plan",
    description: "Database detail plan-picker card title",
  },
  "databases.planDescription": {
    message:
      "Change the compute plan. A database without a standby restarts to apply it and is unavailable for a minute or two. Your data is kept.",
    description: "Database detail plan-picker card description",
  },
  "databases.planPickerSave": {
    message: "Save",
    description: "Database plan-picker save button",
  },
  "databases.planPickerCancel": {
    message: "Cancel",
    description: "Database plan-picker cancel / reset button",
  },
  "databases.reviewComputeLead": {
    message: "Review your compute and storage selections.",
    description:
      "Postgres plan review: the lead of a compute plan change's review (Render's copy)",
  },
  "databases.reviewStorageLead": {
    message: "Review your storage selection.",
    description:
      "Postgres plan review: the lead of a storage change's review (Render's copy)",
  },
  "databases.reviewEditHighAvailability": {
    message: "Edit high availability",
    description:
      "Postgres plan review: accessible name of the High availability line's Edit button, which goes to the High Availability section",
  },
  "databases.reviewReplicaCount_one": {
    message: "{count} replica",
    description:
      "Postgres plan review: the Read replicas line's figure, the database's replica count",
  },
  "databases.reviewReplicaCount_other": {
    message: "{count} replicas",
    description:
      "Postgres plan review: the Read replicas line's figure, the database's replica count",
  },
  "databases.reviewStorageInstances_one": {
    message: "{size} GB (x{count} instance)",
    description:
      'Postgres plan review: the Storage line\'s figure when the size is billed on several instances (primary, HA standby, read replicas); Render writes "GB (x3 instances)"',
  },
  "databases.reviewStorageInstances_other": {
    message: "{size} GB (x{count} instances)",
    description:
      'Postgres plan review: the Storage line\'s figure when the size is billed on several instances (primary, HA standby, read replicas); Render writes "GB (x3 instances)"',
  },
  "databases.reviewUnavailableSeconds": {
    message:
      "Your database will be unavailable for a few seconds while updating.",
    description:
      "Postgres plan review warning: a database with high availability fails over to its standby, so the outage is seconds (Render's copy)",
  },
  "databases.reviewUnavailableMinutes": {
    message:
      "Your database will be unavailable for a few minutes while updating.",
    description:
      "Postgres plan review warning: a database without high availability restarts its only instance, so the outage is minutes (Render's copy)",
  },
  "databases.reviewUnavailableReplicasSeconds": {
    message:
      "Your database and its replicas will be unavailable for a few seconds while updating.",
    description:
      "Postgres plan review warning: as reviewUnavailableSeconds, for a database with read replicas, which restart too (Render's copy)",
  },
  "databases.reviewUnavailableReplicasMinutes": {
    message:
      "Your database and its replicas will be unavailable for a few minutes while updating.",
    description:
      "Postgres plan review warning: as reviewUnavailableMinutes, for a database with read replicas, which restart too (Render's copy)",
  },
  "databases.reviewUpdateCompute": {
    message: "Update compute",
    description:
      "Postgres plan review: the button that applies a compute plan change (Render's copy)",
  },
  "databases.reviewUpdateStorage": {
    message: "Update storage",
    description:
      "Postgres plan review: the button that applies a storage change (Render's copy)",
  },
  "databases.planPickerSuccess": {
    message: "Updating plan to {name}…",
    description: "Toast after a plan update is accepted",
  },
  "databases.planPickerError": {
    message: "Couldn't update the plan. Please try again.",
    description: "Toast when a plan update fails",
  },
  "databases.storageTitle": {
    message: "Storage",
    description:
      "Plan section Storage row heading (Render's Plan page Storage section, w2/m307)",
  },
  "databases.storageSize": {
    message: "{size} GB",
    description: "Plan section Storage row: the allocated storage",
  },
  "databases.storageFixed": {
    message:
      "Free databases have fixed storage. Upgrade to a paid plan to add storage.",
    description:
      "Why the Storage Edit button is disabled on a free database (bex-api POSTGRES_STORAGE_PLAN_UNSUPPORTED)",
  },
  "databases.storageAlmostFull": {
    message:
      "Your database is almost full. This may lead to errors reading from or writing to your database and can prevent automated backups. Consider clearing some space in your database or {action}.",
    description:
      "Render's almost-full warning at the top of a Postgres database's Info, Plan and Recovery pages (w3/m656): more than 80% of its storage used and less than 5 GiB left. {action} is databases.storageAlmostFullIncrease or databases.storageAlmostFullUpgrade, drawn as a link to the Plan page, or databases.storageAlmostFullSupport",
  },
  "databases.storageAlmostFullIncrease": {
    message: "increase its storage",
    description:
      "The almost-full warning's ending for storage that can grow: a link to the Plan page's Storage control (Render's copy)",
  },
  "databases.storageAlmostFullUpgrade": {
    message: "upgrade to a compute plan with more storage",
    description:
      "The almost-full warning's ending for a plan whose storage is fixed: a link to the Plan page's plan picker (Render's copy)",
  },
  "databases.storageAlmostFullSupport": {
    message: "{support} to create a custom compute plan",
    description:
      "The almost-full warning's ending for storage already at its plan's maximum, which no plan grows further (Render's copy); plain text",
  },
  "databases.storageFullUpgrade": {
    message: "upgrade to a paid plan and increase its storage",
    description:
      "The {action} of databases.storageFullSuspended and databases.storageFullUnavailable for a Free database, whose storage is fixed: a link to the Plan page, which holds both controls. Two steps, since a plan change adds no storage (w3-routine/298)",
  },
  "databases.storageFullTitle": {
    message: "Database suspended: storage full",
    description:
      "Title of the notice at the top of a database's Info page when bex suspended it because its storage was full (w6/m730)",
  },
  "databases.storageFullSuspended": {
    message:
      "Your database exceeded its storage limit, so it was suspended to prevent data loss. Click {resume} at the bottom of this page, then {action} within 30 minutes, or it will be suspended again.",
    description:
      "Body of that notice: Render's 'Running out of storage' steps. {resume} is databases.dangerResume, drawn as a link to the danger zone's button at the bottom of the page; {action} is databases.storageAlmostFullIncrease or databases.storageFullUpgrade, drawn as a link to the Plan page, or databases.storageAlmostFullSupport",
  },
  "databases.storageFullUnavailableTitle": {
    message: "Database unavailable: storage full",
    description:
      "Title of the notice at the top of a database's Info page while it is unavailable because its storage is full (w6/m730 t005)",
  },
  "databases.storageFullUnavailable": {
    message:
      "Your database ran out of storage and cannot start. To keep it from being suspended, {action}.",
    description:
      "Body of that notice: Render's 'becomes unhealthy' until storage is added. {action} is databases.storageAlmostFullIncrease or databases.storageFullUpgrade, drawn as a link to the Plan page, or databases.storageAlmostFullSupport",
  },
  "databases.recoveryFailedTitle": {
    message: "Recovery failed",
    description:
      "Title of the notice at the top of a failed point-in-time recovery's Info page (w6/m731)",
  },
  "databases.recoveryFailedDelete": {
    message:
      "{delete} is at the bottom of this page. The source database and its backups are unchanged.",
    description:
      "Last line of that notice. {delete} is databases.dangerDelete, drawn as a link to the danger zone's button at the bottom of the page",
  },
  "databases.storageEdit": {
    message: "Edit",
    description:
      "Plan section Storage row button that opens the storage dialog",
  },
  "databases.storageEditAria": {
    message: "Edit storage",
    description: "Accessible name of the Storage row's Edit button",
  },
  "databases.storageEditTitle": {
    message: "Edit storage for {name}",
    description: "Storage dialog title; {name} is the database",
  },
  "databases.storageEditBody": {
    message:
      "Enter any multiple of {step} GB greater than the current {current} GB. Storage can't be reduced once it grows.",
    description:
      "Storage dialog description (Render: storage only grows, in 5 GB steps)",
  },
  "databases.storageEditLabel": {
    message: "Storage (GB)",
    description: "Storage dialog size field label",
  },
  "databases.storageCooldownLead": {
    message: "Storage was increased recently and can grow again",
    description:
      'Plan page note while the server\'s 6-hour storage cooldown runs; a relative time ("in 3 hours") follows the sentence',
  },
  "databases.storageEditStep": {
    message: "Enter a whole multiple of {step} GB.",
    description: "Storage dialog validation: not a whole multiple of 5 GB",
  },
  "databases.storageEditNotGreater": {
    message:
      "Enter more than the current {current} GB. Storage can't be reduced.",
    description:
      "Storage dialog validation: the size is not above the current storage",
  },
  "databases.storageEditTooLarge": {
    message: "{name} allows up to {max} GB of storage.",
    description:
      "Storage dialog validation: the size is above the plan's maximum; {name} is the plan",
  },
  "databases.storageEditSave": {
    message: "Save",
    description: "Storage dialog submit button",
  },
  "databases.storageEditSuccess": {
    message: "Increasing storage to {size} GB…",
    description: "Toast after a storage increase is accepted",
  },
  "databases.storageEditError": {
    message: "Couldn't update storage. Please try again.",
    description:
      "Storage dialog fallback error when the server gives no reason",
  },
  // --- Name row (w9/m3; edit-in-place w5/m55) ---
  "databases.nameEdit": {
    message: "Edit database name",
    description: "Accessible label for the database-name edit-in-place pencil",
  },
  "databases.nameDescription": {
    message:
      "Change the display name. The database ID and all connection details stay the same.",
    description: "Database detail rename row description",
  },
  "databases.nameSuccess": {
    message: "Renamed database to {name}.",
    description: "Toast after a database rename succeeds",
  },
  "databases.nameError": {
    message: "Couldn't rename the database. Please try again.",
    description: "Toast when a database rename fails unexpectedly",
  },
  "databases.nameConflict": {
    message: "A database with that name already exists in this workspace.",
    description: "Toast when a database rename collides with another name",
  },
  "databases.nameInvalid": {
    message:
      "Enter a name of up to 100 characters, without line breaks or control characters.",
    description: "Database rename validation message",
  },
  "databases.replicaNameDescription": {
    message: "A unique name for your database.",
    description:
      "Render's helper under a read replica's Name on its Info (w6/m1160)",
  },
  "databases.replicaNameConflict": {
    message: "A read replica with that name already exists on this Postgres.",
    description:
      "Inline error when a read replica rename collides with another replica of the same Postgres",
  },
  // --- Insights panel (w2/m25) ---
  "databases.insightsTitle": {
    message: "Insights",
    description: "Database insights panel card title",
  },
  "databases.insightsDescription": {
    message:
      "Live introspection into processes, query performance, storage, and configuration.",
    description: "Database insights panel card description",
  },
  "databases.insightsRefresh": {
    message: "Refresh insights",
    description: "Accessible label for the insights refresh button",
  },
  "databases.insightsUnavailable": {
    message: "Unavailable — this data could not be read.",
    description:
      "Insights sub-section error state: the read failed although the database should answer",
  },
  "databases.insightsSuspended": {
    message: "This database is suspended. Resume it to see its insights.",
    description: "Insights notice while the database is suspended",
  },
  "databases.insightsCreating": {
    message:
      "This database is still being created. Insights appear once it is Available.",
    description: "Insights notice while the database is being created",
  },
  "databases.insightsRecovering": {
    message:
      "This database is still being recovered. Insights appear once it is Available.",
    description:
      "Insights notice while a point-in-time recovery restores its backup",
  },
  "databases.insightsRecoveryFailed": {
    message:
      "This database's recovery failed, so it has no insights. Delete it and start a new recovery from the source database.",
    description:
      "Insights notice on a failed point-in-time recovery, which stays failed until it is deleted",
  },
  "databases.insightsUpgrading": {
    message:
      "An offline PostgreSQL upgrade is running. Insights return once the database is Available.",
    description: "Insights notice while the database is upgrading offline",
  },
  "databases.insightsRestarting": {
    message:
      "This database is restarting. Insights appear once it is Available.",
    description:
      "Insights notice while the database is restarting, which includes a resume",
  },
  "databases.insightsSizeTitle": {
    message: "Storage",
    description: "Insights panel — database/table sizes sub-section heading",
  },
  "databases.insightsNoSizes": {
    message: "No size data yet.",
    description: "Insights storage empty state",
  },
  "databases.insightsProcessesTitle": {
    message: "Active processes",
    description: "Insights panel — pg_stat_activity sub-section heading",
  },
  "databases.insightsNoProcesses": {
    message: "No active processes.",
    description: "Insights processes empty state",
  },
  "databases.insightsTopQueriesTitle": {
    message: "Top queries",
    description: "Insights panel — pg_stat_statements sub-section heading",
  },
  "databases.insightsNoTopQueries": {
    message:
      "No queries yet. Statements your application and the SQL console run will appear here.",
    description:
      "Insights top-queries empty state: the read succeeded and nothing the owner ran is in the list. A failed read, including a missing pg_stat_statements, shows insightsUnavailable instead, so this text must not blame the extension",
  },
  "databases.insightsQueryHidden": {
    message: "Hidden",
    description:
      "Insights — query cell for a row whose SQL PostgreSQL hides from the reading role",
  },
  "databases.insightsMaskedNote": {
    message:
      "Some rows belong to other database roles, so PostgreSQL hides their SQL from this view. Everything else on the row is real.",
    description:
      "Insights — explanation shown when at least one process or top-query row has masked SQL",
  },
  "databases.insightsTableScansTitle": {
    message: "Table scans",
    description: "Insights panel — pg_stat_user_tables sub-section heading",
  },
  "databases.insightsNoTableScans": {
    message: "No user tables with scan stats yet.",
    description: "Insights table-scans empty state",
  },
  "databases.insightsParamsDeclaredValue": {
    message: "Declared value",
    description: "Declared PostgreSQL parameter observation diagnostic.",
  },
  "databases.insightsParamsObservedValue": {
    message: "Observed setting",
    description: "Declared PostgreSQL parameter observation diagnostic.",
  },
  "databases.insightsParamsObservedHint": {
    message:
      "Live setting; this does not confirm the requested value was applied.",
    description: "Declared PostgreSQL parameter observation diagnostic.",
  },
  "databases.insightsParamsNotObserved": {
    message: "Requested override not observed. It may be pending or invalid.",
    description: "Declared PostgreSQL parameter observation diagnostic.",
  },
  "databases.insightsParamsObservationUnavailable": {
    message: "Cannot verify this override right now.",
    description: "Declared PostgreSQL parameter observation diagnostic.",
  },
  "databases.insightsParamsTitle": {
    message: "Parameter overrides",
    description:
      "Insights panel — heading for the parameters this database declares (read-only)",
  },
  "databases.insightsParamsDescription": {
    message:
      "Settings this database declared before parameter overrides were retired. They still apply but can no longer be changed here; set session defaults with ALTER DATABASE … SET in the SQL console.",
    description:
      "Explains that the declared parameters are read-only legacy settings that still apply, and how to set session defaults instead",
  },
  "databases.insightsEffectiveParamsTitle": {
    message: "Non-default parameters",
    description: "Insights panel — pg_settings sub-section heading",
  },
  "databases.insightsEffectiveParamsDescription": {
    message:
      "Every setting currently in effect that is not at its default, including the ones the platform manages. Read-only.",
    description:
      "Explains that the pg_settings table is observed configuration, mostly platform-owned, and cannot be edited",
  },
  "databases.insightsNoParams": {
    message: "All parameters are at their defaults.",
    description: "Insights parameter-overrides empty state",
  },
  // Table column headers shared across insight sub-sections
  "databases.insightsColTable": {
    message: "Table",
    description: "Insights table column header (table name)",
  },
  "databases.insightsColRelation": {
    message: "Table or index",
    description:
      "Insights sizes column header (a table's or an index's name; tables and indexes are listed together)",
  },
  "databases.insightsIndexOn": {
    message: "index on {table}",
    description:
      "Insights sizes: suffix naming the table an index row belongs to; {table} is the quoted schema-qualified table name",
  },
  "databases.insightsColSize": {
    message: "Size",
    description: "Insights table column header (relation size)",
  },
  "databases.insightsColUser": {
    message: "User",
    description: "Insights processes column header (pg role)",
  },
  "databases.insightsColState": {
    message: "State",
    description: "Insights processes column header (active/idle/…)",
  },
  "databases.insightsColDuration": {
    message: "Duration",
    description: "Insights processes column header (seconds since query start)",
  },
  "databases.insightsColQuery": {
    message: "Query",
    description: "Insights column header (SQL text, truncated)",
  },
  "databases.insightsColCalls": {
    message: "Calls",
    description: "Insights top-queries column header (invocation count)",
  },
  "databases.insightsColTotalTime": {
    message: "Total time",
    description: "Insights top-queries column header (total exec time)",
  },
  "databases.insightsColMeanTime": {
    message: "Mean time",
    description: "Insights top-queries column header (mean exec time per call)",
  },
  "databases.insightsColSeqScans": {
    message: "Seq scans",
    description: "Insights table-scans column header (sequential scan count)",
  },
  "databases.insightsColIdxScans": {
    message: "Index scans",
    description: "Insights table-scans column header (index scan count)",
  },
  "databases.insightsColLiveRows": {
    message: "Live rows",
    description:
      "Insights table-scans column header (estimated live row count)",
  },
  "databases.insightsColParam": {
    message: "Parameter",
    description:
      "Insights parameter-overrides column header (pg_settings.name)",
  },
  "databases.insightsColSetting": {
    message: "Setting",
    description:
      "Insights parameter-overrides column header (pg_settings.setting)",
  },
  "databases.insightsColSource": {
    message: "Source",
    description:
      "Insights parameter-overrides column header (pg_settings.source)",
  },
  "databases.sqlTitle": {
    message: "SQL console",
    description: "Database detail SQL console card title",
  },
  "databases.sqlDescription": {
    message:
      "Run a single SQL statement against this database. Results are limited to 500 rows and queries time out after 10 seconds.",
    description: "Database SQL console safety summary",
  },
  "databases.sqlEditorLabel": {
    message: "SQL query",
    description: "Accessible label for the SQL editor",
  },
  "databases.sqlShortcut": {
    message: "Press Ctrl+Enter or ⌘+Enter to run",
    description: "SQL console keyboard shortcut hint",
  },
  "databases.sqlCreating": {
    message:
      "This database is still being created. SQL runs once it is Available; your query and history are kept.",
    description: "SQL console notice while the database is creating (w4/177)",
  },
  "databases.sqlRecovering": {
    message:
      "This database is still being recovered. SQL runs once it is Available; your query and history are kept.",
    description:
      "SQL console notice while a point-in-time recovery restores its backup (w6/m731)",
  },
  "databases.sqlRecoveryFailed": {
    message:
      "This database's recovery failed, so it cannot run SQL. Delete it and start a new recovery from the source database.",
    description:
      "SQL console notice on a failed point-in-time recovery, which stays failed until it is deleted (w6/203)",
  },
  "databases.sqlUpgrading": {
    message:
      "An offline PostgreSQL upgrade is running. SQL runs again once the database is Available; your query and history are kept.",
    description: "SQL console notice while the database is upgrading (w4/177)",
  },
  "databases.sqlRestarting": {
    message:
      "This database is restarting. Wait until it is Available to run SQL; your query and history are kept.",
    description: "SQL console notice while the database is restarting (w4/177)",
  },
  "databases.sqlSuspended": {
    message:
      "This database is suspended. Resume it to run SQL; your query and history are kept.",
    description: "SQL console notice while the database is suspended",
  },
  "databases.sqlRun": {
    message: "Run query",
    description: "SQL console run button",
  },
  "databases.sqlRunning": {
    message: "Running…",
    description: "SQL console run button while a query is executing",
  },
  "databases.sqlUnknownError": {
    message: "Couldn't run the query. Please try again.",
    description: "SQL console fallback error",
  },
  "databases.sqlReturnedRows_one": {
    message: "{count} row returned",
    description: "SQL console SELECT result count (singular)",
  },
  "databases.sqlReturnedRows_other": {
    message: "{count} rows returned",
    description: "SQL console SELECT result count (plural)",
  },
  "databases.sqlAffectedRows_one": {
    message: "{count} row affected",
    description: "SQL console write result count (singular)",
  },
  "databases.sqlAffectedRows_other": {
    message: "{count} rows affected",
    description: "SQL console write result count (plural)",
  },
  "databases.sqlTruncated": {
    message: "Result capped at {limit} rows",
    description: "SQL console backend row-cap notice",
  },
  "databases.sqlNull": {
    message: "NULL",
    description: "SQL console null cell value",
  },
  "databases.sqlNullLabel": {
    message: "SQL NULL (no value)",
    description:
      "SQL console accessible meaning of a null cell, distinct from the literal text NULL",
  },
  "databases.sqlNoRows": {
    message: "The query returned no rows.",
    description: "SQL console empty result message",
  },
  "databases.sqlPrevious": {
    message: "Previous",
    description: "SQL result pagination previous button",
  },
  "databases.sqlNext": {
    message: "Next",
    description: "SQL result pagination next button",
  },
  "databases.sqlPage": {
    message: "Page {page} of {pages}",
    description: "SQL result pagination position",
  },
  "databases.sqlHistory": {
    message: "Query history",
    description: "SQL console session history heading",
  },
  "databases.sqlClearHistory": {
    message: "Clear",
    description: "SQL console clear-history button",
  },
  "databases.sqlNoHistory": {
    message: "Queries run in this browser session appear here.",
    description: "SQL console empty history message",
  },
  "databases.sqlConfirmTitle": {
    message: "Run a statement that can modify data?",
    description: "SQL console write confirmation title",
  },
  "databases.sqlConfirmDescription": {
    message:
      "This statement is not recognized as read-only. It can change or delete database data and cannot be undone by bex.",
    description: "SQL console write confirmation warning",
  },
  "databases.sqlConfirmCancel": {
    message: "Cancel",
    description: "SQL console write confirmation cancel button",
  },
  "databases.sqlConfirmRun": {
    message: "Run statement",
    description: "SQL console confirmed write action",
  },
  // --- Sidebar and page headings (w3/m641) ---
  "databases.navInfo": {
    message: "Info",
    description:
      "Postgres sidebar entry and page heading: the database's Info page (general details, connections, access, SQL console)",
  },
  "databases.navLogs": {
    message: "Logs",
    description:
      "Postgres sidebar entry and page heading: the database's Logs page",
  },
  "databases.navMetrics": {
    message: "Metrics",
    description:
      "Postgres sidebar entry and page heading: the database's Metrics page",
  },
  "databases.navPlan": {
    message: "Plan",
    description:
      "Postgres sidebar entry and page heading: the database's Plan page (compute plan, storage, high availability)",
  },
  "databases.navApps": {
    message: "Apps",
    description:
      "Postgres sidebar entry and page heading: the database's Apps page (pgAdmin, PgHero)",
  },
  "databases.navRecovery": {
    message: "Recovery",
    description:
      "Postgres sidebar entry and page heading: the database's Recovery page (point-in-time recovery, exports)",
  },
  "databases.logsRangeLabel": {
    message: "Time range",
    description: "Managed Postgres log range filter label",
  },
  "databases.logsLoading": {
    message: "Loading database logs…",
    description: "Managed Postgres logs loading state",
  },
  "databases.logsEmptyTitle": {
    message: "No database logs yet",
    description: "Managed Postgres logs empty-state title",
  },
  "databases.logsEmptyBody": {
    message: "Postgres output in this time range will appear here.",
    description: "Managed Postgres logs empty-state body",
  },
  "databases.fieldNameDescription": {
    message: "A unique name for your Postgres instance.",
    description: "Create-Postgres Name row description",
  },
  "databases.fieldDatabaseNameDescription": {
    message:
      "The Postgres dbname, set only at creation. Leave blank to generate one.",
    description:
      "Create-Postgres Database row description: the physical dbname, create-time only",
  },
  "databases.fieldDatabaseUserDescription": {
    message:
      "The Postgres user that owns the database, set only at creation. Leave blank to generate one.",
    description:
      "Create-Postgres User row description: the physical owner role, create-time only",
  },
  "databases.fieldPlanDescription": {
    message: "Set your database's RAM and CPU. You can change compute later.",
    description: "Create-Postgres plan row description (Render's Compute)",
  },
  "databases.planPaymentAddTitle": {
    message: "Add a payment method",
    description:
      "Title of the payment-method warning above the plan rows of a database billing alone holds suspended, in a workspace with no valid card (Render's database Plan page (`eT`, w37/068))",
  },
  "databases.planPaymentUpdateTitle": {
    message: "Update your payment method",
    description:
      "Title of the payment-method warning above the plan rows of a database billing alone holds suspended, in a workspace whose card is not valid (Render's database Plan page (`eT`, w37/068))",
  },
  "databases.planPaymentAddToUpgradeTitle": {
    message: "Add a payment method to upgrade",
    description:
      "Title of the payment-method warning above the plan rows while the workspace has no card a paid upgrade needs (Render's database Plan page (`eT`, w37/068))",
  },
  "databases.planPaymentUpdateToUpgradeTitle": {
    message: "Update your payment method to upgrade",
    description:
      "Title of the payment-method warning above the plan rows while the workspace's card is not valid (Render's database Plan page (`eT`, w37/068))",
  },
  "databases.planPaymentHeldMessage": {
    message:
      "This database stays suspended until your workspace has a valid card.",
    description:
      "Payment-method warning sentence for a database billing alone holds suspended (Render's database Plan page (`eT`, w37/068))",
  },
  "databases.planPaymentInvalidMessage": {
    message: "Your workspace's card isn't valid.",
    description:
      "Payment-method warning sentence while the workspace's card is not valid (Render's database Plan page (`eT`, w37/068))",
  },
  "databases.planPaymentResumeMessage": {
    message: "Upgrading resumes this database.",
    description:
      "Payment-method warning sentence for an expired free database an upgrade resumes (Render's database Plan page (`eT`, w37/068))",
  },
  "databases.planPaymentAddCard": {
    message: "Add card",
    description:
      "Payment-method warning button: adds the workspace's card (Render's database Plan page (`eT`, w37/068))",
  },
  "databases.planPaymentUpdateCard": {
    message: "Update card",
    description:
      "Payment-method warning button: replaces the workspace's card that is not valid (Render's database Plan page (`eT`, w37/068))",
  },
  "databases.planPickerAddCardAndSave": {
    message: "Add card and save",
    description:
      "Database Plan page save button with a paid plan chosen while the workspace has no card a paid upgrade needs; it asks for the card before the review (Render's database Plan page `saveLabel` (`eT`, w37/079))",
  },
  "databases.planPickerUpdateCardAndSave": {
    message: "Update card and save",
    description:
      "Database Plan page save button with a paid plan chosen while the workspace's card is not valid; it asks for a new card before the review (Render's database Plan page `saveLabel` (`eT`, w37/079))",
  },
  "databases.planCardStepAddTitle": {
    message: "Add a card to upgrade",
    description:
      "Title of the step before the plan review that asks a workspace with no card for one (Render's add-card modal on the database Plan page (`eT`, w37/079))",
  },
  "databases.planCardStepUpdateTitle": {
    message: "Update your card to upgrade",
    description:
      "Title of the step before the plan review that asks a workspace whose card is not valid for a new one (Render's add-card modal on the database Plan page (`eT`, w37/079))",
  },
  "databases.planCardStepDescription": {
    message: "{name} is a paid plan. Next, you'll review the new price.",
    description:
      "Line of the card step before the plan review; {name} is the chosen plan (Render's add-card modal on the database Plan page (`eT`, w37/079))",
  },
  "databases.planCardStepWaiting": {
    message:
      "Finish in the new tab. The review opens here once your card is saved.",
    description:
      "Card step status after its button opened the hosted card form in a new tab: the plan review takes the step's place when the card is bound (w37/079)",
  },
  "databases.planPickerFree": {
    message:
      "Free databases expire after 30 days and are intended for testing and prototyping.",
    description:
      "Render's Free note on the Postgres plan pickers (its `freePlanNotice` for Postgres), above the plan list while Free is selected, on the create page and on a database's Plan page (w4/m727, w37/056)",
  },
  "databases.fieldDiskDescription": {
    message:
      "Your database's capacity, in GB. You can increase storage later, but you can't decrease it.",
    description:
      "Create-Postgres Storage row description (Render: storage only grows)",
  },
  "databases.fieldDiskUnit": {
    message: "GB",
    description: "Unit after the create-Postgres storage input",
  },
  "databases.fieldVersionDescription": {
    message: "The PostgreSQL major version the database runs.",
    description: "Create-Postgres version row description",
  },
  // --- Apps: admin apps (Render's Postgres Apps page, w4/m551) ---
  "databases.adminAppsDescription": {
    message:
      "Deploy an admin app as a web service in this database's environment, connected to it over the private network.",
    description:
      "Database page Apps section description; names no region, which in bex places nothing (ADR128 D7, w10/064)",
  },
  "databases.adminAppsErrorTitle": {
    message: "Couldn't load apps",
    description: "Database Apps section load error title",
  },
  "databases.adminAppsErrorBody": {
    message:
      "Something went wrong loading this database's apps. Try again in a moment.",
    description: "Database Apps section load error body",
  },
  "databases.adminAppPgAdminDescription": {
    message:
      "General-purpose PostgreSQL administration. Manage schemas, tables, and indexes. Run one-off queries and view their query plans.",
    description: "pgAdmin card description (Render's copy)",
  },
  "databases.adminAppPgHeroDescription": {
    message:
      "A performance dashboard for your database. Monitor resource usage, analyze active connections, and inspect recent queries to identify bottlenecks.",
    description: "PgHero card description (Render's copy)",
  },
  "databases.adminAppDocs": {
    message: "Read the docs",
    description: "Admin app card link to the app's documentation",
  },
  "databases.adminAppDeploy": {
    message: "Deploy app",
    description: "Admin app card button that opens the deploy dialog",
  },
  "databases.adminAppOpen": {
    message: "Open app",
    description:
      "Deployed admin app card button that opens the app in a new tab",
  },
  "databases.adminAppManage": {
    message: "Manage",
    description: "Deployed admin app card link to its service page",
  },
  "databases.adminAppDialogTitle": {
    message: "Create a {app} app",
    description: "Admin app deploy dialog title; {app} is pgAdmin or PgHero",
  },
  "databases.adminAppDialogDescription": {
    message:
      "This will deploy a new web service to the same environment as your database. You can configure it like any other web service.",
    description:
      "Admin app deploy dialog body: Render's sentence without the word region, which in bex places nothing (ADR128 D7, w10/064)",
  },
  "databases.adminAppAuthentication": {
    message: "Authentication",
    description: "Admin app deploy dialog login section heading",
  },
  "databases.adminAppAuthenticationHint": {
    message:
      "We've automatically generated a username and password for your {app} instance. You can customize these below.",
    description:
      "Admin app deploy dialog login section text; {app} is the app name",
  },
  "databases.adminAppUsername": {
    message: "Username",
    description: "Admin app deploy dialog username field label",
  },
  "databases.adminAppPassword": {
    message: "Password",
    description: "Admin app deploy dialog password field label",
  },
  "databases.adminAppShow": {
    message: "Show {field}",
    description:
      "Accessible label of the button that unmasks a login field; {field} is its label",
  },
  "databases.adminAppHide": {
    message: "Hide {field}",
    description:
      "Accessible label of the button that masks a login field; {field} is its label",
  },
  "databases.adminAppMonthlyCharges": {
    message: "Monthly charges",
    description: "Admin app deploy dialog billing section heading",
  },
  "databases.adminAppMonthlyChargesHint": {
    message:
      "Web service instances are billed and prorated by the second. The charges below only reflect the charges for {app}.",
    description:
      "Admin app deploy dialog billing section text; {app} is the app name",
  },
  "databases.adminAppBillingStarter": {
    message: "Web service - Starter instance",
    description:
      "Admin app deploy dialog billing line for a Starter web service",
  },
  "databases.adminAppBillingFree": {
    message: "Web service - Free instance",
    description: "Admin app deploy dialog billing line for a Free web service",
  },
  "databases.adminAppBillingDisk": {
    message: "Disk - {size}GB",
    description:
      "Admin app deploy dialog billing line for its disk; {size} is in GB",
  },
  "databases.adminAppBillingPrice": {
    message: "${usd} / month",
    description:
      "Admin app deploy dialog billing line price; {usd} is a dollar amount",
  },
  "databases.adminAppDeploySubmit": {
    message: "Deploy {app}",
    description: "Admin app deploy dialog submit button; {app} is the app name",
  },
  "databases.adminAppDeployed": {
    message: "{app} deployed to {service}.",
    description:
      "Toast after an admin app deploys; {service} is its new service's name",
  },
  "databases.adminAppDeployError": {
    message: "Unable to create the app. Try again?",
    description: "Admin app deploy dialog generic failure",
  },
  "databases.adminAppPaymentRequired": {
    message: "Add a payment method to this workspace to deploy {app}.",
    description:
      "Admin app deploy dialog message when billing onboarding was closed without a payment method",
  },
  "databases.adminAppErrorTitle": {
    message: "Error",
    description: "Admin app deploy dialog error title",
  },
  "databases.connectInternalTitle": {
    message: "Internal Database URL",
    description:
      "Header Connect menu, Internal tab: the private-network URL's title (Render's copy, w3/m675)",
  },
  "databases.connectExternalTitle": {
    message: "External Database URL",
    description:
      "Header Connect menu, External tab: the public URL's title (Render's copy, w3/m675)",
  },
  "databases.connectCliTitle": {
    message: "PSQL Command",
    description:
      "Header Connect menu, External tab: the `bex psql <id>` command's title (Render's copy, w3/m675)",
  },
  "databases.connectCertPendingBody": {
    message:
      "A publicly trusted certificate is being issued (usually a few minutes). Until then, connect with the CA on Info's {link} card or sslmode=require. Once it is issued, the external URL needs no CA, as on Render; reopen Connect to refresh.",
    description:
      "Header Connect menu, External tab: the note above the external URL while the public database's certificate is pending (w3-routine/247); {link} is databases.connTitle, linking Info's Connections card, where the CA is",
  },
  "databases.connectCertFailedBody": {
    message:
      "Issuing this database's publicly trusted certificate failed, and bex retries it automatically. The CA path works meanwhile: connect with the CA on Info's {link} card or sslmode=require.",
    description:
      "Header Connect menu, External tab: the note above the external URL when the public database's certificate failed to issue (w3-routine/247); {link} is databases.connTitle, linking Info's Connections card, where the CA is",
  },
  "databases.datadogKeyLabel": {
    message: "Datadog API Key",
    description:
      "Datadog API Key field label on the create form, the Add Datadog API Key dialog, Info's General row and Customize recovery (Render's words, w6/m1098)",
  },
  "databases.datadogKeyHelp": {
    message:
      "The API key to use for sending metrics to Datadog. Setting this will enable Datadog monitoring.",
    description:
      "Help under the Datadog API Key field on the create form and Customize recovery (Render's words, w6/m1098)",
  },
  "databases.datadogSiteLabel": {
    message: "Datadog Region",
    description:
      "Datadog site select label on the create form, the Add Datadog API Key dialog and Customize recovery (Render's words, w6/m1098)",
  },
  "databases.datadogSiteHelp": {
    message: "The region key to use for sending metrics to Datadog.",
    description:
      "Help under the Datadog Region select on the create form and Customize recovery (Render's words, w6/m1098)",
  },
  "databases.datadogSiteDefault": {
    message: "{site} (default)",
    description:
      "The default Datadog site's option; {site} is its id, US1 (Render's \"US1 (default)\", w6/m1098)",
  },
  "databases.datadogRecoveryHint": {
    message: "Leave empty to copy this database's Datadog API key and region.",
    description:
      "Customize recovery hint: an empty Datadog API key copies the source's key and region (w6/m1098)",
  },
  "databases.datadogConfigured": {
    message: "Configured",
    description:
      "Info › General's Datadog API Key toggle when a key is set (Render's words, w6/m1098)",
  },
  "databases.datadogNotConfigured": {
    message: "Not configured",
    description:
      "Info › General's Datadog API Key toggle when no key is set (Render's words, w6/m1098)",
  },
  "databases.datadogAddTitle": {
    message: "Add Datadog API Key",
    description:
      "Title of the dialog the Datadog API Key toggle opens (Render's words, w6/m1098)",
  },
  "databases.datadogAddBody": {
    message:
      "Enabling the Datadog integration will provide you with more metrics related to the Postgres instances host and disk.",
    description:
      "Add Datadog API Key dialog body, before its Read the docs link (Render's words, w6/m1098)",
  },
  "databases.datadogReadDocs": {
    message: "Read the docs",
    description:
      "Add Datadog API Key dialog link to the Datadog docs (Render's words, w6/m1098)",
  },
  "databases.datadogKeyRequired": {
    message: "An API key is required",
    description:
      "Add Datadog API Key dialog: submitted without a key (Render's words, w6/m1098)",
  },
  "databases.datadogKeyTooLong": {
    message: "datadogAPIKey must be at most {max} characters",
    description:
      "Add Datadog API Key dialog: the key is longer than {max} characters (Render's words, naming its form field datadogAPIKey, which is not translated; w6/322)",
  },
  "databases.datadogAddErrorTitle": {
    message: "Error:",
    description:
      "Add Datadog API Key dialog: the title before the server's refusal (Render's words, w6/m1098)",
  },
  "databases.datadogAddError": {
    message: "An error occurred while adding the Datadog API key.",
    description:
      "Add Datadog API Key dialog: the fallback when the server's refusal has no message (w6/m1098)",
  },
  "databases.datadogAddWarning": {
    message:
      "Enabling Datadog requires a restart of your Postgres instance and will result in some brief downtime. Replicas will also be restarted.",
    description:
      "Add Datadog API Key dialog warning about the restart (Render's words, w6/m1098)",
  },
  "databases.datadogAddSubmit": {
    message: "Enable Datadog",
    description:
      "Add Datadog API Key dialog submit button (Render's words, w6/m1098)",
  },
  "databases.datadogRemoveTitle": {
    message: "Remove Datadog API key",
    description:
      "Title and confirm button of the confirmation the Datadog API Key toggle opens when a key is set (Render's words, w6/m1098)",
  },
  "databases.datadogRemoveBody": {
    message: "Removing the Datadog API key will {restart}.",
    description:
      "Remove Datadog API key confirmation body; {restart} is databases.datadogRemoveRestart, in bold (Render's words, w6/m1098)",
  },
  "databases.datadogRemoveRestart": {
    message: "restart the database",
    description:
      "The bold end of databases.datadogRemoveBody (Render's words, w6/m1098)",
  },
  "databases.datadogRemoved": {
    message: "Datadog API key removed.",
    description:
      "Toast after the Datadog API key is removed (Render's words, w6/m1098)",
  },
  "databases.datadogRemoveError": {
    message: "An error occurred while removing the Datadog API key.",
    description:
      "Toast when removing the Datadog API key fails (Render's words, w6/m1098)",
  },
  "databases.replicaPrimary": {
    message: "Primary",
    description:
      "A read replica's General card: the label of the field linking its Postgres's Info, Render's 'Primary' (w6/m1158)",
  },
  "databases.replicaPoolTooltip": {
    message:
      "Replicas mirror the primary database's setting. Change the primary to change this replica.",
    description:
      "A read replica's General card: the tooltip on its disabled Connection Pool switch, Render's words (w6/m1158)",
  },
  "databases.replicaInstanceTitle": {
    message: "Postgres Instance",
    description:
      "A read replica's Info: the title of the card showing its compute plan, Render's 'Postgres Instance' (w6/m1158)",
  },
  "databases.replicaComputePlan": {
    message: "Compute Plan",
    description:
      "A read replica's Postgres Instance card: the label of its compute plan row, Render's 'Compute Plan' (w6/m1158)",
  },
  "databases.replicaComputePlanNote": {
    message:
      "Replicas track their primary database's compute plan. If you want to upgrade a replica, upgrade the primary.",
    description:
      "A read replica's Postgres Instance card: why its plan cannot change there, Render's words (w6/m1158)",
  },
  "databases.replicaPlanNotice": {
    message:
      "Replicas track their primary database's plan. To upgrade a replica's plan, {link}.",
    description:
      "A read replica's Plan page: Render's one line for a replica; {link} is databases.replicaPlanNoticeLink, linking the primary's Plan (w6/m1158)",
  },
  "databases.replicaPlanNoticeLink": {
    message: "upgrade the primary's plan",
    description:
      "A read replica's Plan page: the link text in databases.replicaPlanNotice, opening the primary's Plan (w6/m1158)",
  },
  "databases.replicaRecoveryNotice": {
    message: "Backups are only taken for primary databases.",
    description:
      "A read replica's Recovery page: Render's one line for a replica (w6/m1158)",
  },
  "databases.replicaDelete": {
    message: "Delete Replica",
    description:
      "A read replica's Info: the button deleting the replica, and its dialog's confirm button, Render's 'Delete Replica' (w6/m1158)",
  },
  "databases.replicaDeleteTitle": {
    message: "Delete read replica {name}?",
    description:
      "A read replica's Info: the title of the dialog confirming Delete Replica (w6/m1158)",
  },
  "databases.replicaRestart": {
    message: "Restart Replica",
    description:
      "A read replica's Info: the button restarting the replica alone, Render's 'Restart Replica' (w6/m1158)",
  },
  "databases.replicaRestartBody": {
    message:
      "Your replica will be unavailable for a few minutes while it restarts.",
    description:
      "A read replica's Info: Restart Replica's confirmation body, Render's words (w6/m1158)",
  },
};

export default enDatabases;
