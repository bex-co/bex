import type { TranslationEntry } from "@/i18n";

const enKeyValue: Record<string, TranslationEntry> = {
  "keyvalue.resourceType": {
    message: "Key Value",
    description: "Key Value resource type used in document titles",
  },
  // --- List page stat tiles ---
  "keyvalue.statTotal": {
    message: "Total Key Value stores",
    description: "Key Value page stat card label",
  },
  "keyvalue.statAvailable": {
    message: "Available",
    description: "Key Value page stat card label (healthy stores)",
  },
  "keyvalue.statCreating": {
    message: "Creating",
    description: "Key Value page stat card label (provisioning stores)",
  },
  // --- List table ---
  "keyvalue.cardTitle": {
    message: "Key Value",
    description: "Key Value table card title",
  },
  "keyvalue.colName": {
    message: "Name",
    description: "Key Value table column header",
  },
  "keyvalue.colStatus": {
    message: "Status",
    description: "Key Value table column header",
  },
  "keyvalue.colPlan": {
    message: "Compute plan",
    description: "Key Value table column header (plan / tier)",
  },
  "keyvalue.colVersion": {
    message: "Version",
    description: "Key Value table column header (Valkey version)",
  },
  "keyvalue.colCreated": {
    message: "Created",
    description: "Key Value table column header (relative age from createdAt)",
  },
  "keyvalue.colActions": {
    message: "Actions",
    description: "Key Value table actions column header (screen-reader only)",
  },
  // --- Status badges ---
  "keyvalue.statusAvailable": {
    message: "Available",
    description: "Key Value status badge (Valkey instance healthy)",
  },
  "keyvalue.statusCreating": {
    message: "Creating",
    description: "Key Value status badge (provisioning)",
  },
  "keyvalue.statusRestarting": {
    message: "Restarting",
    description:
      "Key Value status badge (Render's config_restart: an established store restarting after a config change, restart, or resume — not a first provision)",
  },
  "keyvalue.statusUnavailable": {
    message: "Unavailable",
    description: "Key Value status badge (provisioning failed)",
  },
  "keyvalue.statusSuspended": {
    message: "Suspended",
    description:
      "Key Value status badge (hibernated; suspension wins over the status enum)",
  },
  "keyvalue.statusUnknown": {
    message: "Unknown",
    description: "Key Value status badge for an unrecognized status",
  },
  "keyvalue.statusReasonStatefulSetReadFailed": {
    message: "The Key Value's workload status could not be checked.",
    description:
      "Why an unavailable Key Value is unavailable: the operator's StatefulSetReadFailed Ready reason (bex-api statusReasonCode)",
  },
  "keyvalue.statusReasonStatefulSetFailed": {
    message:
      "The Key Value's workload could not be updated, so the latest change was not applied.",
    description:
      "Why an unavailable Key Value is unavailable: the operator's StatefulSetFailed Ready reason (bex-api statusReasonCode)",
  },
  "keyvalue.statusReasonPVCReadFailed": {
    message: "The storage volume's status could not be checked.",
    description:
      "Why an unavailable Key Value is unavailable: the operator's PVCReadFailed Ready reason (bex-api statusReasonCode)",
  },
  "keyvalue.statusReasonPVCResizeFailed": {
    message: "The Key Value's storage volume could not be resized.",
    description:
      "Why an unavailable Key Value is unavailable: the operator's PVCResizeFailed Ready reason (bex-api statusReasonCode)",
  },
  "keyvalue.statusReasonSecretFailed": {
    message: "The Key Value's connection details could not be saved.",
    description:
      "Why an unavailable Key Value is unavailable: the operator's SecretFailed Ready reason (bex-api statusReasonCode)",
  },
  "keyvalue.statusReasonCredentialSecretFailed": {
    message: "The Key Value's credentials could not be saved.",
    description:
      "Why an unavailable Key Value is unavailable: the operator's CredentialSecretFailed Ready reason (bex-api statusReasonCode)",
  },
  "keyvalue.statusReasonSecretRecreateFailed": {
    message: "The Key Value's connection details could not be rebuilt.",
    description:
      "Why an unavailable Key Value is unavailable: the operator's SecretRecreateFailed Ready reason (bex-api statusReasonCode)",
  },
  "keyvalue.statusReasonServiceFailed": {
    message: "The Key Value's internal address could not be set up.",
    description:
      "Why an unavailable Key Value is unavailable: the operator's ServiceFailed Ready reason (bex-api statusReasonCode)",
  },
  "keyvalue.statusReasonNetworkPolicyFailed": {
    message: "The Key Value's network policy could not be applied.",
    description:
      "Why an unavailable Key Value is unavailable: the operator's NetworkPolicyFailed Ready reason (bex-api statusReasonCode)",
  },
  "keyvalue.statusReasonBackupNetworkPolicyFailed": {
    message: "The backup job's network policy could not be applied.",
    description:
      "Why an unavailable Key Value is unavailable: the operator's BackupNetworkPolicyFailed Ready reason (bex-api statusReasonCode)",
  },
  "keyvalue.statusReasonBackupCronJobFailed": {
    message: "The daily backup schedule could not be updated.",
    description:
      "Why an unavailable Key Value is unavailable: the operator's BackupCronJobFailed Ready reason (bex-api statusReasonCode)",
  },
  "keyvalue.statusReasonTLSIssuerMissing": {
    message:
      "Public access can't be enabled: no certificate issuer is configured.",
    description:
      "Why an unavailable Key Value is unavailable: the operator's TLSIssuerMissing Ready reason (bex-api statusReasonCode)",
  },
  "keyvalue.statusReasonCertificateFailed": {
    message: "The certificate for public access could not be issued.",
    description:
      "Why an unavailable Key Value is unavailable: the operator's CertificateFailed Ready reason (bex-api statusReasonCode)",
  },
  "keyvalue.statusReasonCertificateCleanupFailed": {
    message: "The certificate for public access could not be removed.",
    description:
      "Why an unavailable Key Value is unavailable: the operator's CertificateCleanupFailed Ready reason (bex-api statusReasonCode)",
  },
  "keyvalue.statusReasonStorageClassMissing": {
    message: "The storage volume has no storage class, so it cannot grow.",
    description:
      "Why an unavailable Key Value is unavailable: the operator's StorageClassMissing Ready reason (bex-api statusReasonCode)",
  },
  "keyvalue.statusReasonStorageClassNotFound": {
    message:
      "The storage volume's storage class was not found, so it cannot grow.",
    description:
      "Why an unavailable Key Value is unavailable: the operator's StorageClassNotFound Ready reason (bex-api statusReasonCode)",
  },
  "keyvalue.statusReasonStorageClassNotExpandable": {
    message: "The storage volume's storage class does not allow it to grow.",
    description:
      "Why an unavailable Key Value is unavailable: the operator's StorageClassNotExpandable Ready reason (bex-api statusReasonCode)",
  },
  "keyvalue.statusReasonStorageBlockedByQuota": {
    message:
      "The storage volume can't grow: the workspace's storage quota has no room for it.",
    description:
      "Why an unavailable Key Value is unavailable: the operator's StorageBlockedByQuota Ready reason (bex-api statusReasonCode)",
  },
  "keyvalue.statusReasonPersistenceTransitionFailed": {
    message:
      "Preparing the stored data for startup failed; the data is kept and this will retry.",
    description:
      "Why an unavailable Key Value is unavailable: the operator's PersistenceTransitionFailed Ready reason (bex-api statusReasonCode)",
  },
  "keyvalue.statusReasonPersistenceSourceUnknown": {
    message:
      "The stored data's persistence mode is unknown, so the Key Value can't start until a platform operator confirms it. No data was changed.",
    description:
      "Why an unavailable Key Value is unavailable: the operator's PersistenceSourceUnknown Ready reason (bex-api statusReasonCode)",
  },
  "keyvalue.statusReasonStorageShrinkRejected": {
    message:
      "Key Value storage is grow-only: the volume can't be made smaller than its current size.",
    description:
      "Why an unavailable Key Value is unavailable: the operator's StorageShrinkRejected Ready reason (bex-api statusReasonCode)",
  },
  // --- List states ---
  "keyvalue.errorTitle": {
    message: "Couldn't load Key Value stores",
    description: "Key Value list error card title",
  },
  "keyvalue.errorBody": {
    message: "The request to bex-api failed. Check your connection and retry.",
    description: "Key Value list error card body",
  },
  "keyvalue.emptyTitle": {
    message: "No Key Value stores yet",
    description: "Key Value list empty state title",
  },
  "keyvalue.emptyBody": {
    message:
      "Create your first managed Key Value store and it'll show up here.",
    description: "Key Value list empty state body",
  },
  // --- Row actions / delete ---
  "keyvalue.actionsMenu": {
    message: "Actions for {name}",
    description: "Accessible label for the per-row actions trigger",
  },
  "keyvalue.actionDelete": {
    message: "Delete",
    description: "Row action: permanently delete the Key Value store",
  },
  "keyvalue.deleteConfirmTitle": {
    message: "Delete Key Value Instance",
    description: "Delete-confirmation dialog title",
  },
  "keyvalue.deleteConfirmBody": {
    message:
      "This action cannot be undone. Are you sure you want to delete this Key Value instance?",
    description:
      "Delete-confirmation dialog body (verbatim Render copy, docs/render-artifacts/key-value.md)",
  },
  "keyvalue.deleteConfirmPrompt": {
    message: "Type {phrase} below to confirm.",
    description:
      "Body prompt naming Render's exact sudo delete phrase (rendered bold by SudoCommandField)",
  },
  "keyvalue.deleteCancel": {
    message: "Cancel",
    description: "Delete-confirmation dialog cancel button",
  },
  "keyvalue.deleteConfirm": {
    message: "Delete Key Value Instance",
    description: "Delete-confirmation dialog confirm button",
  },
  "keyvalue.deleteSuccess": {
    message: "Deleting {name}…",
    description: "Toast after a delete request is accepted",
  },
  "keyvalue.deleteError": {
    message: "Couldn't delete {name}. Please try again.",
    description: "Toast when a delete request fails",
  },
  // --- Create form ---
  "keyvalue.createButton": {
    message: "New Key Value",
    description: "Button that navigates to the create-Key-Value page",
  },
  "keyvalue.createTitle": {
    message: "New Key Value",
    description: "Create-Key-Value page title",
  },
  "keyvalue.createDescription": {
    message: "Provision a managed Valkey (Redis-compatible) instance.",
    description: "Create-Key-Value page description",
  },
  "keyvalue.fieldName": {
    message: "Name",
    description: "Create-Key-Value form field label (store name)",
  },
  "keyvalue.fieldNamePlaceholder": {
    message: "example-key-value-name",
    description: "Create-Key-Value name input placeholder",
  },
  "keyvalue.fieldNameError": {
    message:
      "Enter a name of up to 100 characters, without line breaks or control characters.",
    description: "Create-Key-Value name validation message",
  },
  "keyvalue.fieldPlan": {
    message: "Compute Plan",
    description: "Create-Key-Value form field label (plan / tier)",
  },
  "keyvalue.fieldMaxmemoryPolicy": {
    message: "Maxmemory Policy",
    description: "Create-Key-Value form field label (eviction policy)",
  },
  "keyvalue.fieldMaxmemoryRecommended": {
    message: "(recommended for caches)",
    description:
      "Suffix on the recommended maxmemory policy option (allkeys-lru)",
  },
  "keyvalue.fieldMaxmemoryPolicyHint": {
    message: "How keys are evicted once the store reaches its memory limit.",
    description: "Create-Key-Value maxmemory policy helper text",
  },
  "keyvalue.fieldPersistenceMode": {
    message: "Persistence Mode",
    description: "Create-Key-Value form field label (persistence)",
  },
  "keyvalue.fieldPersistenceModeHint": {
    message: "How data is persisted to disk so it survives a restart.",
    description: "Create-Key-Value persistence mode helper text",
  },
  "keyvalue.persistenceJournalSnapshot": {
    message: "Journal + Snapshot",
    description: "Persistence mode option: AOF journal plus RDB snapshots",
  },
  "keyvalue.persistenceSnapshot": {
    message: "Snapshot only",
    description: "Persistence mode option: RDB snapshots only",
  },
  "keyvalue.persistenceOff": {
    message: "Off",
    description: "Persistence mode option: no persistence",
  },
  "keyvalue.fieldPublic": {
    message: "Public Access",
    description: "Create-Key-Value form field label (external endpoint toggle)",
  },
  "keyvalue.fieldPublicHint": {
    message: "Allow connections from outside your private network over TLS.",
    description: "Create-Key-Value public toggle helper text",
  },
  "keyvalue.createCancel": {
    message: "Cancel",
    description: "Create-Key-Value page cancel button",
  },
  "keyvalue.createSubmit": {
    message: "Create Key Value Instance",
    description: "Create-Key-Value page submit button",
  },
  "keyvalue.createSuccess": {
    message: "Creating {name}…",
    description:
      "Toast after a create request is accepted (provisioning is async)",
  },
  "keyvalue.createError": {
    message: "Couldn't create {name}. Please try again.",
    description: "Toast when a create request fails",
  },
  "keyvalue.capLimitTitle": {
    message: "Key-value limit reached",
    description:
      "Alert title when the workspace's KV creation cap is hit (w7/m9)",
  },
  "keyvalue.capLimitUpgrade": {
    message: "Upgrade plan",
    description: "Upgrade CTA button inside the KV cap-limit Alert (w7/m9)",
  },
  // --- Detail metadata ---
  "keyvalue.metaTitle": {
    message: "Details",
    description: "Key Value detail metadata card title",
  },
  "keyvalue.metaId": {
    message: "ID",
    description: "Key Value detail metadata row label (immutable red- id)",
  },
  "keyvalue.metaStatus": {
    message: "Status",
    description: "Key Value detail metadata row label",
  },
  "keyvalue.metaPlan": {
    message: "Compute plan",
    description: "Key Value detail metadata row label",
  },
  "keyvalue.metaConnectionLimit": {
    message: "Connection limit",
    description:
      "Key Value detail Details card row label: the plan's client connection limit, as Render's Key Value Instance card shows it",
  },
  "keyvalue.metaVersion": {
    message: "Version",
    description: "Key Value detail metadata row label",
  },
  "keyvalue.metaPublic": {
    message: "Public access",
    description: "Key Value detail metadata row label (external endpoint)",
  },
  "keyvalue.metaExternalHost": {
    message: "External host",
    description: "Key Value detail metadata row label (SNI hostname)",
  },
  "keyvalue.metaRegion": {
    message: "Region",
    description: "Key Value detail metadata row label (platform placement)",
  },
  "keyvalue.metaCreated": {
    message: "Created",
    description: "Key Value detail metadata row label (relative age)",
  },
  "keyvalue.yes": {
    message: "Yes",
    description: "Metadata value for a true boolean field",
  },
  "keyvalue.publicPending": {
    message: "Yes (external endpoint opening: certificate pending)",
    description:
      "Details value for Public access while the store's certificate is pending, so it does not read as reachable (w4/m357)",
  },
  "keyvalue.publicFailed": {
    message: "Yes (not reachable yet: certificate issuance failed)",
    description:
      "Details value for Public access when the store's certificate failed to issue (w4/m357)",
  },
  "keyvalue.no": {
    message: "No",
    description: "Metadata value for a false boolean field",
  },
  // --- Connection info panel ---
  "keyvalue.connTitle": {
    message: "Connections",
    description: "Connection-info panel card title",
  },
  "keyvalue.connDescription": {
    message:
      "Connection strings for this Key Value store. Revealed only when you ask — never shown automatically.",
    description: "Connection-info panel card description",
  },
  "keyvalue.internalAuthOff": {
    message: "Internal connections don't require a password.",
    description: "Connections panel: internal auth off",
  },
  "keyvalue.internalAuthOn": {
    message: "Internal connections require the password.",
    description: "Connections panel: internal auth on",
  },
  "keyvalue.internalAuthEnable": {
    message: "Enable Internal Authentication",
    description: "Button and confirm label (Render's wording)",
  },
  "keyvalue.internalAuthConfirmTitle": {
    message: "Enable internal authentication?",
    description: "Confirm dialog title",
  },
  "keyvalue.internalAuthConfirmBody": {
    message:
      "Every internal connection will need the password. Existing connections that use the unauthenticated URL will break, and linked services pick up the new URL on their next deploy; update them to the URL shown in the connection info. This can't be undone.",
    description: "Confirm dialog body",
  },
  "keyvalue.internalAuthEnabled": {
    message: "Internal authentication enabled for {name}.",
    description: "Toast after enabling",
  },
  "keyvalue.internalAuthError": {
    message: "Couldn't enable internal authentication. Please try again.",
    description: "Toast when enabling fails",
  },
  "keyvalue.connReveal": {
    message: "Reveal connection info",
    description: "Button that fetches the connection info on demand",
  },
  "keyvalue.connHide": {
    message: "Hide connection info",
    description: "Button that clears the revealed connection info",
  },
  "keyvalue.connInternal": {
    message: "Internal Key Value URL",
    description: "Connection-info field label (in-cluster redis:// URL)",
  },
  "keyvalue.connExternal": {
    message: "External Key Value URL",
    description: "Connection-info field label (public rediss:// URL)",
  },
  "keyvalue.connExternalPending": {
    message:
      "External access is being enabled: a publicly trusted certificate is being issued (usually a few minutes). The external URL and the CLI command connect once the store accepts TLS connections; until then it is reachable only from your services, with the internal URL. Hide and reveal again to refresh.",
    description:
      "Shown under the external URL while a public store's TLS listener is still opening (w9/m521)",
  },
  "keyvalue.connExternalFailed": {
    message:
      "The external URL and the CLI command do not connect yet: issuing this store's publicly trusted certificate failed, and bex retries it automatically. Until it succeeds the store is reachable only from your services, with the internal URL.",
    description:
      "Shown under the external URL when a public store's certificate failed to issue (w4/m357, w9/m521)",
  },
  "keyvalue.connExternalUnavailable": {
    message:
      "Not public. Add an inbound IP rule under Networking to enable external access.",
    description:
      "Shown instead of the external URL and the CLI command when the store isn't public (w9/134)",
  },
  "keyvalue.connCli": {
    message: "Valkey CLI command",
    description:
      "Connection-info field label (ready-to-run valkey-cli command)",
  },
  "keyvalue.connErrorTitle": {
    message: "Couldn't load connection info",
    description: "Connection-info panel error title",
  },
  "keyvalue.connErrorBody": {
    message:
      "The store may still be provisioning, or you may not have permission to view its credentials.",
    description: "Connection-info panel error body",
  },
  "keyvalue.copied": {
    message: "Copied to clipboard",
    description: "Toast after copying a connection field",
  },
  "keyvalue.copyError": {
    message: "Couldn't copy to clipboard",
    description: "Toast when clipboard copy fails",
  },
  // --- Suspend / resume ---
  "keyvalue.dangerDelete": {
    message: "Delete Key Value Instance",
    description: "Discoverable delete action at the bottom of Key Value Info",
  },
  "keyvalue.actionSuspend": {
    message: "Suspend Key Value Instance",
    description: "Suspend action button label",
  },
  "keyvalue.actionResume": {
    message: "Resume Key Value Instance",
    description: "Resume action button label",
  },
  "keyvalue.confirmSuspendTitle": {
    message: "Suspend Key Value Instance",
    description: "Suspend-confirmation dialog title",
  },
  "keyvalue.confirmSuspendBody": {
    message: "Are you sure you want to suspend this Key Value instance?",
    description: "Suspend-confirmation dialog description",
  },
  "keyvalue.confirmSuspendDetail": {
    message:
      "Please confirm you would like to suspend {name}. Active connections will be dropped, and you can resume it at any time. Data retention follows the persistence mode: Off loses all data; Snapshot only keeps data up to the last snapshot; Journal + Snapshot keeps writes up to about the last second.",
    description: "Suspend-confirmation consequences and named instance",
  },
  "keyvalue.confirmSuspendPrompt": {
    message: "Type {phrase} below to confirm.",
    description:
      "Body prompt naming Render's exact Key Value suspend phrase (rendered bold by SudoCommandField)",
  },
  "keyvalue.confirmCancel": {
    message: "Cancel",
    description: "Suspend-confirmation dialog cancel button",
  },
  "keyvalue.toastSuspendSuccess": {
    message: "Suspending {name}…",
    description: "Toast after a suspend request is accepted",
  },
  "keyvalue.toastSuspendError": {
    message: "Couldn't suspend {name}. Please try again.",
    description: "Toast when a suspend request fails",
  },
  "keyvalue.toastResumeSuccess": {
    message: "Resuming {name}…",
    description: "Toast after a resume request is accepted",
  },
  "keyvalue.toastResumeError": {
    message: "Couldn't resume {name}. Please try again.",
    description: "Toast when a resume request fails",
  },
  // --- Plan section (m16) ---
  "keyvalue.planTitle": {
    message: "Compute plan",
    description: "Key Value detail plan-picker card title",
  },
  "keyvalue.planDescription": {
    message:
      "Move to a larger compute plan; a Key Value instance can't move to a smaller one. Changing it restarts the store, which is unavailable for a minute or two. Data survives according to the persistence mode; a store with Persistence Off loses every key.",
    description: "Key Value detail plan-picker card description",
  },
  "keyvalue.planDowngradeUnavailable": {
    message:
      "A Key Value instance can't move to a smaller compute plan. Create a new instance on this one and move your data to it.",
    description:
      "Tooltip on a disabled plan card smaller than the store's current plan: Render does not downgrade a Key Value instance (w8/249)",
  },
  "keyvalue.planPausedReason": {
    message:
      'Key Value plan "{name}" is temporarily unavailable; choose {largest} or a smaller plan.',
    description:
      "A paused Key Value plan's tooltip and screen-reader reason, composed in the dashboard's language; matches bex-api's English unavailableReason (w4/552)",
  },
  "keyvalue.planPickerSave": {
    message: "Save",
    description: "Key Value plan-picker save button",
  },
  "keyvalue.planPickerCancel": {
    message: "Cancel",
    description: "Key Value plan-picker cancel / reset button",
  },
  "keyvalue.reviewComputeLead": {
    message: "Review your compute selection.",
    description:
      "Key Value plan review: the lead of a compute plan change's review (Render's copy)",
  },
  "keyvalue.reviewUnavailable": {
    message: "Your Key Value instance will be unavailable while updating.",
    description:
      "Key Value plan review warning: the store restarts to apply the plan (Render's copy); the data-loss sentence follows it when persistence is Off",
  },
  "keyvalue.freePlanNote": {
    message:
      "Free instances are not backed by a persistent disk. Whenever an instance restarts, all of its data is lost. Only one free Key Value instance can be active for any workspace.",
    description:
      "Render's Free Key Value plan note (render.com/docs/free), under the plan list where Free is the plan: the create page with Free chosen, an in-memory Free store's Compute section (w4/m726)",
  },
  "keyvalue.reviewFreeDataLoss": {
    message:
      "Free instances have no persistence, so all existing data will be deleted.",
    description:
      "Key Value plan review: Render's data-loss sentence after the unavailable warning when an in-memory Free store upgrades (w4/m726)",
  },
  "keyvalue.persistenceFreeHint": {
    message:
      "Free instances aren't backed by a persistent disk, so persistence is Off.",
    description:
      "Key Value persistence helper text where Free locks persistence at Off: the create page with Free chosen, an in-memory Free store's Persistence Mode card (w4/m726)",
  },
  "keyvalue.reviewUpgradeCompute": {
    message: "Upgrade compute",
    description:
      "Key Value plan review: the button that applies a plan change (Render's copy; Key Value plans only go up)",
  },
  "keyvalue.restartConfirmDataLoss": {
    message:
      "Persistence is Off, so the restart deletes every key in {name}. This cannot be undone.",
    description:
      "Restart confirm (plan change): a Persistence Off store loses all data on the restart (w4/m263)",
  },
  "keyvalue.restartConfirmDataLossUnknown": {
    message:
      "This store's persistence mode is unknown. If it is Off, the restart deletes every key in {name}. This cannot be undone.",
    description:
      "Restart confirm when the persistence mode could not be read: the typed phrase is still required",
  },
  "keyvalue.planPickerSuccess": {
    message: "Updating plan to {name}…",
    description: "Toast after a plan update is accepted",
  },
  "keyvalue.planPickerError": {
    message: "Couldn't update the plan. Please try again.",
    description: "Toast when a plan update fails",
  },
  // --- Maxmemory (eviction) policy section (w7/007) ---
  "keyvalue.maxmemoryTitle": {
    message: "Maxmemory Policy",
    description: "Key Value detail eviction-policy card title",
  },
  "keyvalue.maxmemoryDescription": {
    message:
      "Change how keys are evicted once the store reaches its memory limit. The new policy applies to the running store without a restart.",
    description: "Key Value detail eviction-policy card description",
  },
  "keyvalue.maxmemoryLabel": {
    message: "Maxmemory policy",
    description: "Accessible label for the eviction-policy select",
  },
  "keyvalue.maxmemoryEdit": {
    message: "Edit maxmemory policy",
    description:
      "Accessible label for the maxmemory-policy edit-in-place pencil",
  },
  "keyvalue.maxmemorySuccess": {
    message: "Updating maxmemory policy to {policy}…",
    description: "Toast after an eviction-policy update is accepted",
  },
  "keyvalue.maxmemoryError": {
    message: "Couldn't update the maxmemory policy. Please try again.",
    description: "Toast when an eviction-policy update fails",
  },
  // --- Persistence mode section (w4/066) ---
  "keyvalue.persistenceTitle": {
    message: "Persistence Mode",
    description: "Key Value detail persistence-mode card title",
  },
  "keyvalue.persistenceDescription": {
    message:
      "Changing modes restarts the store and interrupts connections while data is prepared. Switching between Journal + Snapshot and Snapshot only preserves data. Switching to or from Off discards all data.",
    description: "Key Value detail persistence-mode card description",
  },
  "keyvalue.persistenceLabel": {
    message: "Persistence mode",
    description: "Accessible label for the persistence-mode select",
  },
  "keyvalue.persistenceEdit": {
    message: "Edit persistence mode",
    description:
      "Accessible label for the persistence-mode edit-in-place pencil",
  },
  "keyvalue.persistenceSuccess": {
    message: "Updating persistence mode to {mode}…",
    description: "Toast after a persistence-mode update is accepted",
  },
  "keyvalue.persistenceConfirmTitle": {
    message: "Delete all data and change persistence?",
    description: "Destructive persistence-mode confirmation title",
  },
  "keyvalue.persistenceConfirmDescription": {
    message:
      "Switching to or from Off deletes all data in {name} and restarts the store. This cannot be undone.",
    description: "Destructive persistence-mode confirmation description",
  },
  "keyvalue.persistenceConfirmAction": {
    message: "Delete data and change mode",
    description: "Destructive persistence-mode confirmation action",
  },
  "keyvalue.persistenceError": {
    message: "Couldn't update the persistence mode. Please try again.",
    description: "Toast when a persistence-mode update fails",
  },
  // --- Networking (external-endpoint IP allowlist) ---
  "keyvalue.networkingTitle": {
    message: "Networking",
    description: "Detail-page Networking card title (IP allowlist)",
  },
  "keyvalue.networkingDescription": {
    message: "Restrict which source IPs can reach the external endpoint.",
    description: "Networking card subtitle",
  },
  "keyvalue.networkingHint": {
    message:
      "Saving CIDR rules enables external access for matching source IPs. Saving an empty list blocks external connections. Internal access is unchanged.",
    description: "Networking IP allowlist helper text",
  },
  "keyvalue.networkingHintRestart": {
    message:
      "Saving CIDR rules enables external access for matching source IPs. This store has never had external access, so the first save restarts it and connections drop for up to a minute. Saving an empty list blocks external connections.",
    description:
      "Networking IP allowlist helper text when enabling external access restarts the store (its first enable)",
  },
  "keyvalue.networkingRestartConfirmTitle": {
    message: "Delete all data and enable external access?",
    description:
      "Confirmation title when a first external-access enable restarts a persistence-Off store",
  },
  "keyvalue.networkingRestartConfirmDescription": {
    message:
      "Enabling external access restarts {name} for the first time. Its persistence mode is Off, so the restart deletes all data. This cannot be undone.",
    description:
      "Confirmation description when a first external-access enable restarts a persistence-Off store",
  },
  "keyvalue.networkingRestartConfirmAction": {
    message: "Delete data and save rules",
    description:
      "Confirmation action when a first external-access enable restarts a persistence-Off store",
  },
  "keyvalue.networkingInternalOnly": {
    message:
      "External connections are disabled. Save one or more IP rules to enable access.",
    description: "External access is disabled; saving rules enables it",
  },
  "keyvalue.networkingEmpty": {
    message: "No IP rules. Save an empty list to block external connections.",
    description: "Empty datastore allowlist draft and the effect of saving it",
  },
  "keyvalue.networkingAdd": {
    message: "Add",
    description: "Networking button to add a CIDR to the draft allowlist",
  },
  "keyvalue.networkingEntryDescription": {
    message: "Description (optional)",
    description:
      "Placeholder for the optional per-entry allowlist description input",
  },
  "keyvalue.networkingCIDR": {
    message: "New CIDR block",
    description: "Accessible label for the add-row CIDR input",
  },
  "keyvalue.networkingCIDRRule": {
    message: "CIDR block for rule {number}",
    description: "Accessible label for an existing allowlist CIDR row",
  },
  "keyvalue.networkingDescriptionLabel": {
    message: "New rule description",
    description: "Accessible label for the add-row description input",
  },
  "keyvalue.networkingDescriptionRule": {
    message: "Description for rule {number}",
    description: "Accessible label for an existing allowlist description row",
  },
  "keyvalue.networkingRemove": {
    message: "Remove {cidr}",
    description: "Accessible label to remove a CIDR chip",
  },
  "keyvalue.networkingMoveUp": {
    message: "Move {cidr} up",
    description: "Accessible label to move an allowlist entry earlier",
  },
  "keyvalue.networkingMoveDown": {
    message: "Move {cidr} down",
    description: "Accessible label to move an allowlist entry later",
  },
  "keyvalue.networkingInvalid": {
    message: "Enter unique, valid IPv4 or IPv6 CIDR blocks.",
    description: "Validation error for Key Value allowlist entries",
  },
  "keyvalue.networkingSave": {
    message: "Save allowlist",
    description: "Networking button to persist the allowlist",
  },
  "keyvalue.networkingSaved": {
    message: "Allowlist updated.",
    description: "Toast after saving the IP allowlist",
  },
  "keyvalue.networkingError": {
    message: "Couldn't save the allowlist. Please try again.",
    description: "Toast when saving the allowlist fails",
  },
  // --- Name row (rename control; edit-in-place w5/m55) ---
  "keyvalue.nameEdit": {
    message: "Edit Key Value name",
    description: "Accessible label for the Key Value name edit-in-place pencil",
  },
  "keyvalue.nameDescription": {
    message:
      "Change the display name. The Key Value ID and all connection details stay the same.",
    description: "Key Value detail rename row description",
  },
  "keyvalue.nameSuccess": {
    message: "Renamed Key Value store to {name}.",
    description: "Toast after a Key Value rename succeeds",
  },
  "keyvalue.nameError": {
    message: "Couldn't rename the Key Value store. Please try again.",
    description: "Toast when a Key Value rename fails unexpectedly",
  },
  "keyvalue.nameConflict": {
    message:
      "A Key Value store with that name already exists in this workspace.",
    description: "Toast when a Key Value rename collides with another name",
  },
  "keyvalue.nameInvalid": {
    message:
      "Enter a name of up to 100 characters, without line breaks or control characters.",
    description: "Key Value rename validation message",
  },
  // --- Sidebar and page headings (w3/m649) ---
  "keyvalue.navInfo": {
    message: "Info",
    description:
      "Key Value sidebar entry and page heading: the instance's Info page (general details, plan, connections, networking)",
  },
  "keyvalue.navLogs": {
    message: "Logs",
    description:
      "Key Value sidebar entry and page heading: the instance's Logs page",
  },
  "keyvalue.navMetrics": {
    message: "Metrics",
    description:
      "Key Value sidebar entry and page heading: the instance's Metrics page",
  },
  // --- Logs viewer ---
  "keyvalue.logsRangeLabel": {
    message: "Time range",
    description: "Accessible label for the log time-range select",
  },
  "keyvalue.logsAllInstances": {
    message: "All instances",
    description: "Default option in the instance filter (no filter applied)",
  },
  "keyvalue.logsSearchPlaceholder": {
    message: "Search logs…",
    description: "Placeholder for the log text-search input",
  },
  "keyvalue.logsLoading": {
    message: "Loading logs…",
    description: "Loading state message while fetching logs",
  },
  "keyvalue.logsEmptyTitle": {
    message: "No log lines",
    description: "Empty state title when no log lines are returned",
  },
  "keyvalue.logsEmptyBody": {
    message:
      "No log lines in this time range. Valkey logs key-space events, slow queries, and startup messages.",
    description: "Empty state body when no log lines and no filters active",
  },
  "keyvalue.logsUnavailableTitle": {
    message: "Logs not available",
    description: "Empty state title when the logs source is not configured",
  },
  "keyvalue.logsUnavailableBody": {
    message:
      "The platform's log source is not configured. Contact your platform admin to enable BEX_LOKI_URL.",
    description: "Empty state body when BEX_LOKI_URL is not set",
  },
  "keyvalue.logsUnauthorizedTitle": {
    message: "Access denied",
    description: "Empty state title when the caller lacks can_view_logs",
  },
  "keyvalue.logsUnauthorizedBody": {
    message: "You don't have permission to view logs for this Key Value store.",
    description: "Empty state body for a 403 on the logs query",
  },
  "keyvalue.fieldNameDescription": {
    message: "A unique name for your Key Value instance.",
    description: "Create-Key-Value Name row description",
  },
  "keyvalue.fieldPlanDescription": {
    message: "Determines the instance's available RAM and connection limit.",
    description:
      "Create-Key-Value plan row description (Render: the plan determines RAM and connection limit)",
  },
  "keyvalue.connectInternalTitle": {
    message: "Internal Redis URL",
    description:
      "Header Connect menu, Internal tab: the private-network URL's title (Render's copy, which names Key Value by its type name Redis, w3/m675)",
  },
  "keyvalue.connectExternalTitle": {
    message: "External Redis URL",
    description:
      "Header Connect menu, External tab: the public URL's title (Render's copy, w3/m675)",
  },
  "keyvalue.connectCliTitle": {
    message: "Redis CLI Command",
    description:
      "Header Connect menu, External tab: the `bex kv-cli <id>` command's title (Render's copy, w3/m675)",
  },
};

export default enKeyValue;
