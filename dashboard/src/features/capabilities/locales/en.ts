import type { TranslationEntry } from "@/i18n";

// Role-reason copy shown on controls the caller's workspace role can't use
// (w9/m84). Disable-with-reason, never hide: naming the missing capability
// teaches the role model instead of leaving a control that 403s on save.
const enCapabilities: Record<string, TranslationEntry> = {
  "capabilities.reasonCanCreate": {
    message: "Your role can’t make this change. Ask a workspace admin.",
    description:
      "Tooltip/hint on a create-gated service, environment, or datastore control for a member without can_create",
  },
  "capabilities.reasonCanOperate": {
    message:
      "Your role can only view this service. Ask a workspace admin to make changes.",
    description:
      "Tooltip/hint on an operate-gated lifecycle control (e.g. a service restart) for a viewer without can_operate",
  },
  "capabilities.reasonCanViewSensitive": {
    message: "Your role can’t reveal secret values. Ask a workspace admin.",
    description:
      "Tooltip on a reveal control (connection string, env value) for a member without can_view_sensitive",
  },
  "capabilities.reasonCanManageBilling": {
    message:
      "Your role can’t manage billing. Ask a workspace admin or billing member.",
    description:
      "Tooltip on a billing control for a member without can_manage_billing",
  },
  "capabilities.reasonCanViewBilling": {
    message: "Your role can’t view billing details. Ask a workspace admin.",
    description:
      "Why a member without can_view_billing (a Contributor or a Viewer, as on Render) sees no billing page, nav entry or figures",
  },
  "capabilities.reasonCanViewActivity": {
    message:
      "Your role can’t view service events, deploys or metrics. Ask a workspace admin.",
    description:
      "Why a member without can_view_activity (a Billing member, as on Render) sees no service events, deploys or metrics: the reason on those pages and panels, whose nav entries are hidden",
  },
  "capabilities.reasonCanViewLogs": {
    message: "Your role can’t view logs. Ask a workspace admin.",
    description:
      "Why a member without can_view_logs (a Viewer or a Billing member, as on Render) sees no logs: the reason on the Logs pages and panels, whose nav entries are hidden",
  },
  "capabilities.roleDeniedTitle": {
    message: "Not available to your role",
    description:
      "Title above the role's reason (capabilities.reasonCanViewActivity or capabilities.reasonCanViewLogs) where a page or panel of service events, deploys, metrics or logs would be",
  },
  "capabilities.reasonCanManage": {
    message: "Your role can’t manage members. Ask a workspace admin.",
    description:
      "Tooltip on a member-management control for a member without can_manage",
  },
  "capabilities.actionDenied": {
    message: "Your role can’t perform this action. Ask a workspace admin.",
    description:
      "Tooltip on a service/deploy action refused by the server action decision",
  },
  "capabilities.actionAdminOnly": {
    message: "This action is limited to admins.",
    description:
      "Tooltip on an action refused to a non-admin in a protected environment: Suspend or Resume, per resource and in bulk (Render's copy, w4/m578); a datastore's connection-info reveal and IP rules, and an environment group's variables, secret files, links and Delete (w4/m594); a sandbox group's Name row, which only an Admin edits (w2/143); a Blueprint's Branch, Blueprint Path and Auto Sync while it is off, when it manages a resource in a protected environment",
  },
  "capabilities.actionPrimaryOnly": {
    message:
      "This action applies to the primary database, not to a read replica.",
    description:
      "Tooltip on a read replica row's Suspend, Resume, Delete, credentials or IP-rules action: the verb applies to the primary Postgres only (primary_only, POSTGRES_REPLICA_PRIMARY_ONLY)",
  },
  "capabilities.actionUnavailable": {
    message: "The server could not confirm this action right now. Try again.",
    description:
      "Tooltip when an action projection is unavailable or returned an unknown outcome",
  },
  "capabilities.actionChecking": {
    message: "Checking whether you can perform this action…",
    description:
      "Tooltip while a service/deploy action decision is still loading",
  },
  "capabilities.blockedProtectedConfirmation": {
    message:
      "This protected resource needs an extra confirmation before this action can run.",
    description: "Blocked reason for protected_confirmation_required",
  },
  "capabilities.blockedSuspended": {
    message: "Unavailable while the service is suspended. Resume it first.",
    description: "Blocked reason for suspended precondition",
  },
  "capabilities.blockedNotSuspended": {
    message: "This resource is already running, so there is nothing to resume.",
    description: "Blocked reason for not_suspended precondition",
  },
  "capabilities.blockedNoActiveDeploy": {
    message: "There is no active deploy to cancel right now.",
    description: "Blocked reason for no_active_deploy",
  },
  "capabilities.blockedNoActiveRun": {
    message: "There is no active run to cancel right now.",
    description: "Blocked reason for no_active_run",
  },
  "capabilities.blockedNoEligibleRollbackTarget": {
    message: "No earlier deploy is eligible as a rollback target.",
    description: "Blocked reason for no_eligible_rollback_target",
  },
  "capabilities.blockedBillingBlocked": {
    message:
      "Billing needs attention before this action can run. Resolve it in Billing.",
    description: "Blocked reason for billing_blocked",
  },
  "capabilities.blockedExpired": {
    message:
      "The free plan expired, so this resource stays suspended. Upgrade to a paid plan to resume it.",
    description: "Blocked reason for expired precondition",
  },
  "capabilities.blockedRecoveryFailed": {
    message:
      "This database's recovery failed, so it stays in this state until it is deleted. Delete it and start a new recovery.",
    description: "Blocked reason for recovery_failed precondition",
  },
  "capabilities.blockedFreeHoursExhausted": {
    message:
      "This workspace used its monthly Free instance hours, so this service stays suspended. Free services resume next month, or upgrade to a paid plan to run it now.",
    description: "Blocked reason for free_hours_exhausted precondition",
  },
  "capabilities.blockedBandwidthExhausted": {
    message:
      "This workspace used its monthly included bandwidth, so this service stays suspended. Services resume next month, or add a payment method to run them now.",
    description: "Blocked reason for bandwidth_exhausted precondition",
  },
  "capabilities.blockedHighEgress": {
    message:
      "This Free web service sent an unusually high volume of traffic to the public internet, so it stays suspended. Upgrade its compute plan to run it.",
    description: "Blocked reason for high_egress precondition",
  },
  "capabilities.blockedPaidPlanRequired": {
    message:
      "Shell access needs a paid compute plan. Free services have no SSH or shell.",
    description: "Blocked reason for paid_plan_required precondition",
  },
  "capabilities.blockedScalePlanRequired": {
    message:
      "Inbound IP rules for web services and static sites need the Scale plan or higher.",
    description: "Blocked reason for scale_plan_required precondition",
  },
  "capabilities.blockedNoRunningInstance": {
    message:
      "This service has no live deploy yet. Deploy it first, or wait for a running deploy to go live.",
    description: "Blocked reason for no_running_instance precondition",
  },
  "capabilities.blockedNoSuccessfulBuild": {
    message:
      "No successful build detected yet. Wait for the first deploy to go live.",
    description: "Blocked reason for no_successful_build precondition",
  },
  "capabilities.blockedBuildSourceNotBuilt": {
    message: "This service's build source has not built yet. Build it first.",
    description: "Blocked reason for build_source_not_built precondition",
  },
  "capabilities.blockedDiskAttached": {
    message: "This service already has a disk. A service can have only one.",
    description: "Blocked reason for disk_attached precondition",
  },
  "capabilities.blockedMultipleInstances": {
    message:
      "Services with a persistent disk can only run a single instance. Scale down to 1 instance before adding a disk.",
    description: "Blocked reason for multiple_instances precondition",
  },
  "capabilities.blockedAutoscalingEnabled": {
    message:
      "Services with a persistent disk cannot use autoscaling. Disable autoscaling before adding a disk.",
    description: "Blocked reason for autoscaling_enabled precondition",
  },
  "capabilities.blockedDiskRestoreInProgress": {
    message:
      "A snapshot is already being restored to this disk. Wait for that restore to finish.",
    description: "Blocked reason for disk_restore_in_progress precondition",
  },
  "capabilities.blockedUnavailable": {
    message: "The server could not confirm this action right now. Try again.",
    description: "Blocked reason for unavailable precondition",
  },
  "capabilities.blockedGeneric": {
    message: "The server is not allowing this action right now. Try again.",
    description: "Fallback blocked reason",
  },
  "capabilities.grantUnavailable": {
    message:
      "Permissions could not be refreshed. Try again — this is not a role change.",
    description:
      "Recovery copy when a capability grant check fails or is stale (m144)",
  },
  "capabilities.grantStale": {
    message: "Permissions need a refresh before this action can run.",
    description:
      "Copy when a capability answer is older than the freshness bound",
  },
};

export default enCapabilities;
