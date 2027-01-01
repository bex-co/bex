import type { TranslationEntry } from "@/i18n";

const enNotifications: Record<string, TranslationEntry> = {
  "notifications.pageDescription": {
    message:
      "Choose which events reach you, and where: email, the bex mobile app, or this browser.",
    description: "Notifications page header description",
  },
  "notifications.emailTitle": {
    message: "Email",
    description:
      "Notifications page: email preferences card title and section link",
  },
  "notifications.sectionNavigation": {
    message: "Notification sections",
    description: "Accessible name of the Notifications page section navigation",
  },
  "notifications.title": {
    message: "Notifications",
    description: "Settings Notifications section card title",
  },
  "notifications.description": {
    message:
      "Get emailed when a deploy of one of your services fails, and when something fails at runtime. These are your own preferences — every workspace member sets theirs independently.",
    description: "Settings Notifications section card description",
  },
  "notifications.deployFailed": {
    message: "Failures",
    description: "Toggle label",
  },
  "notifications.deployFailedHint": {
    message:
      "Email me when a deploy fails, a service becomes unhealthy, a cron run fails, an image pull fails, or a Blueprint sync fails.",
    description: "Toggle hint",
  },
  "notifications.errorTitle": {
    message: "Couldn't load notification settings",
    description: "Generic error title",
  },
  "notifications.errorBody": {
    message: "Something went wrong. Please try again.",
    description: "Generic error body",
  },
  "notifications.updateError": {
    message: "Couldn't save your preference",
    description: "Toast on a failed update",
  },
  "notifications.pushTitle": {
    message: "Mobile push",
    description: "Push settings card title",
  },
  "notifications.bexExtension": {
    message: "bex extension",
    description: "Badge distinguishing native push from Render parity",
  },
  "notifications.pushDescription": {
    message:
      "Control bex mobile alerts, urgency, delivery hours, and exact service exceptions. Email preferences above are unchanged.",
    description: "Push settings description",
  },
  "notifications.pushEnabled": {
    message: "Enable mobile push",
    description: "Push enabled toggle",
  },
  "notifications.pushEnabledHint": {
    message: "Send alerts to your registered bex mobile devices.",
    description: "Push enabled hint",
  },
  "notifications.pushUnavailable": {
    message: "Push delivery is not configured on this bex server",
    description: "Disabled server status",
  },
  "notifications.pushUnavailableHint": {
    message:
      "You can prepare and save policy now, but registered devices cannot receive notifications until an operator configures the push provider.",
    description: "Disabled server status hint",
  },
  "notifications.webPushTitle": {
    message: "Browser notifications",
    description: "Web push settings card title",
  },
  "notifications.webPushDescription": {
    message:
      "Get the same alerts in this browser. Event filters and quiet hours are the ones you set under Mobile push — there is no second policy.",
    description: "Web push settings description",
  },
  "notifications.webPushUnsupported": {
    message: "This browser does not support web push.",
    description: "Unsupported browser",
  },
  "notifications.webPushUnconfigured": {
    message: "This bex server has not enabled browser push.",
    description: "Server VAPID unset",
  },
  "notifications.webPushDenied": {
    message:
      "Notifications are blocked for this site. Allow them in the browser settings, then try again.",
    description: "Permission denied",
  },
  "notifications.webPushError": {
    message: "Couldn't update browser notifications. Try again.",
    description: "Subscribe error",
  },
  "notifications.webPushResumeRefused": {
    message: "Browser notifications didn't turn back on when you signed in.",
    description:
      "Toast after sign-in when the browser wants a click to turn alerts back on; its button is webPushEnable",
  },
  "notifications.webPushOn": {
    message: "This browser gets this workspace's alerts.",
    description: "Subscribed state",
  },
  "notifications.webPushOff": {
    message: "This browser doesn't get this workspace's alerts.",
    description: "Unsubscribed state",
  },
  "notifications.webPushEnable": {
    message: "Enable in this browser",
    description: "Subscribe button",
  },
  "notifications.webPushDisable": {
    message: "Disable in this browser",
    description: "Unsubscribe button",
  },
  "notifications.pushEvents": {
    message: "Event filters",
    description: "Push event section",
  },
  "notifications.pushEventsHint": {
    message:
      "Only selected event types at or above the Minimum urgency can produce a push notification.",
    description: "Push events hint",
  },
  "notifications.pushEventNotSentYet": {
    message: "Not sent yet: nothing sends this event today.",
    description:
      "Under a push event that no part of bex emits yet (it is reserved for an upcoming feature); selecting it is kept but has no effect",
  },
  "notifications.pushEventNotSentYetShort": {
    message: "Not sent yet",
    description:
      "Compact form of the not-sent-yet note, under a push event in a per-service override's event grid",
  },
  "notifications.pushEventFiltered": {
    message: "Not pushed while Minimum urgency is {minimum}.",
    description:
      "Under a selected push event whose urgency is below the minimum ({minimum} = urgency name, e.g. 'Important')",
  },
  "notifications.pushFilteredTitle": {
    message: "Some selected events won't be pushed",
    description:
      "Heading of the save-area summary listing selected push events the minimum urgency drops",
  },
  "notifications.pushFilteredEvent": {
    message:
      "{event} is {urgency} and won't be pushed while Minimum urgency is {minimum}.",
    description:
      "One summary line ({event} = event name, {urgency} = its urgency, {minimum} = the minimum urgency)",
  },
  "notifications.pushFilteredServiceEvent": {
    message:
      "{service}: {event} is {urgency} and won't be pushed while this service's Minimum urgency is {minimum}.",
    description:
      "One summary line for a service override ({service} = service name; others as pushFilteredEvent)",
  },
  "notifications.pushOverrideFiltered_one": {
    message:
      "{count} selected event won't be pushed for this service while its Minimum urgency is {minimum}.",
    description:
      "Under a service override whose own policy drops selected events ({minimum} = urgency name)",
  },
  "notifications.pushOverrideFiltered_other": {
    message:
      "{count} selected events won't be pushed for this service while its Minimum urgency is {minimum}.",
    description:
      "Under a service override whose own policy drops selected events ({minimum} = urgency name)",
  },
  "notifications.pushEventDeployFailed": {
    message: "Deploy failed",
    description: "Push event",
  },
  "notifications.pushEventServerFailed": {
    message: "Service crashed",
    description: "Push event",
  },
  "notifications.pushEventCronFailed": {
    message: "Cron run failed",
    description: "Push event",
  },
  "notifications.pushEventDeployStarted": {
    message: "Deploy started",
    description: "Push event",
  },
  "notifications.pushEventDeploySucceeded": {
    message: "Deploy succeeded",
    description: "Push event",
  },
  "notifications.pushEventServerAvailable": {
    message: "Service recovered",
    description: "Push event",
  },
  "notifications.pushEventServiceSuspended": {
    message: "Service suspended",
    description: "Push event",
  },
  "notifications.pushEventServiceResumed": {
    message: "Service resumed",
    description: "Push event",
  },
  "notifications.pushEventAgentNeedsDecision": {
    message: "Agent needs a decision",
    description: "Push event",
  },
  "notifications.pushEventAgentPrReady": {
    message: "Agent PR ready",
    description: "Push event",
  },
  "notifications.pushEventAgentFailed": {
    message: "Agent session failed",
    description: "Push event",
  },
  "notifications.pushEventAgentAutomationPaused": {
    message: "Automation paused",
    description: "Push event: the platform paused an agent automation",
  },
  "notifications.pushEventPostgresUnavailable": {
    message: "Database unavailable",
    description: "Push event",
  },
  "notifications.pushEventPostgresAvailable": {
    message: "Database recovered",
    description: "Push event",
  },
  "notifications.pushEventKeyValueUnhealthy": {
    message: "Key Value unhealthy",
    description: "Push event",
  },
  "notifications.pushEventKeyValueAvailable": {
    message: "Key Value recovered",
    description: "Push event",
  },
  "notifications.pushEventPostgresBackupFailed": {
    message: "Database backup failed",
    description: "Push event",
  },
  "notifications.pushEventPostgresRestoreFailed": {
    message: "Database restore failed",
    description: "Push event",
  },
  "notifications.pushEventPostgresUpgradeFailed": {
    message: "Database upgrade failed",
    description: "Push event",
  },
  "notifications.pushMinimumUrgency": {
    message: "Minimum urgency",
    description: "Urgency field",
  },
  "notifications.pushUrgencyRoutine": {
    message: "Routine",
    description: "Urgency option",
  },
  "notifications.pushUrgencyImportant": {
    message: "Important",
    description: "Urgency option",
  },
  "notifications.pushUrgencyCritical": {
    message: "Critical",
    description: "Urgency option",
  },
  "notifications.pushTimezone": {
    message: "IANA timezone",
    description: "Timezone field",
  },
  "notifications.pushTimezonePlaceholder": {
    message: "America/Los_Angeles",
    description: "Timezone placeholder",
  },
  "notifications.pushMaxDeferral": {
    message: "Max deferral (hours)",
    description: "Deferral field",
  },
  "notifications.pushWorkingHours": {
    message: "Working hours",
    description: "Working hours heading",
  },
  "notifications.pushWorkingHoursHint": {
    message: "When set, non-critical alerts wait until one of these ranges.",
    description: "Working hours hint",
  },
  "notifications.pushQuietHours": {
    message: "Quiet hours",
    description: "Quiet hours heading",
  },
  "notifications.pushQuietHoursHint": {
    message: "Non-critical alerts wait while a quiet range is active.",
    description: "Quiet hours hint",
  },
  "notifications.weekdayMonday": {
    message: "Mon",
    description: "Weekday abbreviation",
  },
  "notifications.weekdayTuesday": {
    message: "Tue",
    description: "Weekday abbreviation",
  },
  "notifications.weekdayWednesday": {
    message: "Wed",
    description: "Weekday abbreviation",
  },
  "notifications.weekdayThursday": {
    message: "Thu",
    description: "Weekday abbreviation",
  },
  "notifications.weekdayFriday": {
    message: "Fri",
    description: "Weekday abbreviation",
  },
  "notifications.weekdaySaturday": {
    message: "Sat",
    description: "Weekday abbreviation",
  },
  "notifications.weekdaySunday": {
    message: "Sun",
    description: "Weekday abbreviation",
  },
  "notifications.pushRangeStart": {
    message: "Range start",
    description: "Accessible time input label",
  },
  "notifications.pushRangeEnd": {
    message: "Range end",
    description: "Accessible time input label",
  },
  "notifications.pushRemoveRange": {
    message: "Remove time range",
    description: "Accessible remove button label",
  },
  "notifications.pushAddRange": {
    message: "Add time range",
    description: "Add range button",
  },
  "notifications.pushOverrides": {
    message: "Per-service overrides",
    description: "Overrides heading",
  },
  "notifications.pushOverridesHint": {
    message:
      "Omitted fields inherit the settings above; an exact empty event list mutes that service.",
    description: "Override semantics hint",
  },
  "notifications.pushRemoveOverride": {
    message: "Remove service override",
    description: "Accessible remove override label",
  },
  "notifications.pushOverrideEnabled": {
    message: "Delivery",
    description: "Override enabled field",
  },
  "notifications.pushInherit": {
    message: "Inherit",
    description: "Override option",
  },
  "notifications.pushOn": { message: "On", description: "Override option" },
  "notifications.pushOff": { message: "Off", description: "Override option" },
  "notifications.pushExactEvents": {
    message: "Override with an exact event list",
    description: "Exact event filter toggle",
  },
  "notifications.pushAddOverride": {
    message: "Add a service override…",
    description: "Add override selector",
  },
  "notifications.pushSave": {
    message: "Save push settings",
    description: "Save button",
  },
  "notifications.pushUnsaved": {
    message: "Unsaved changes",
    description:
      "Hint beside Save push settings while the push form differs from the saved settings (w4/435)",
  },
  "notifications.pushDiscardTitle": {
    message: "Discard push setting changes?",
    description:
      "Navigation guard title when the push form has unsaved changes (w4/435)",
  },
  "notifications.pushDiscardBody": {
    message: "These changes haven't been saved and will be lost if you leave.",
    description: "Navigation guard explanation for unsaved push settings",
  },
  "notifications.pushKeepEditing": {
    message: "Keep editing",
    description: "Cancel the navigation and stay on the push form",
  },
  "notifications.pushDiscard": {
    message: "Discard and leave",
    description: "Confirm leaving and dropping unsaved push settings",
  },
  "notifications.pushSaved": {
    message: "Push settings saved",
    description: "Success toast",
  },
  "notifications.pushUpdateError": {
    message: "Couldn't save push settings",
    description: "Failure toast",
  },
  "notifications.pushErrorTitle": {
    message: "Couldn't load push settings",
    description: "Push load error title",
  },
  "notifications.pushInvalidTimezone": {
    message: "Enter a valid IANA timezone such as America/Los_Angeles.",
    description: "Timezone validation",
  },
  "notifications.pushInvalidDeferral": {
    message: "Maximum deferral must be between 0.5 and 168 hours.",
    description: "Deferral validation",
  },
  "notifications.pushInvalidEvents": {
    message: "The event filter contains an unsupported value.",
    description: "Event validation",
  },
  "notifications.pushInvalidUrgency": {
    message: "Select a valid urgency.",
    description: "Urgency validation",
  },
  "notifications.pushInvalidRange": {
    message:
      "Every time range needs weekdays, valid start/end times, and different endpoints.",
    description: "Range validation",
  },
  "notifications.pushTooManyRules": {
    message: "There are too many schedule ranges or service overrides.",
    description: "Rule count validation",
  },
  "notifications.pushInvalidService": {
    message: "Service overrides must be unique and reference a valid service.",
    description: "Service validation",
  },
  "notifications.pushEmptyOverride": {
    message: "Each service override must change delivery, urgency, or events.",
    description: "Empty override validation",
  },
  "notifications.workspaceTitle": {
    message: "Notifications",
    description:
      "Workspace Settings → Notifications card title (the workspace notification policy)",
  },
  "notifications.workspaceDescription": {
    message:
      "Defaults for every service. A service can override them in its Settings.",
    description: "Workspace Settings → Notifications card description",
  },
  "notifications.workspaceReadOnly": {
    message: "Only workspace admins can change these defaults.",
    description: "Workspace notification policy: read-only note for non-admins",
  },
  "notifications.workspaceEmailLabel": {
    message: "Email notifications",
    description: "Workspace notification policy: email destination switch",
  },
  "notifications.workspaceEmailHint": {
    message:
      "Off sends no notification email, whatever a service's setting says.",
    description: "Workspace notification policy: email destination hint",
  },
  "notifications.slackLabel": {
    message: "Slack",
    description: "Workspace notification policy: Slack destination row title",
  },
  "notifications.slackHint": {
    message: "Post this workspace's notifications to a Slack channel.",
    description:
      "Workspace notification policy: Slack destination hint before it is connected",
  },
  "notifications.slackConnectedHint": {
    message: "Posting to #{channel} in {team}.",
    description:
      "Workspace notification policy: Slack destination hint once connected; {team} is the Slack workspace and {channel} the channel without #",
  },
  "notifications.slackBrokenHint": {
    message:
      "Slack refused the last message to #{channel} in {team}. Reconnect to resume.",
    description:
      "Workspace notification policy: Slack destination hint when Slack refused a post; {team} and {channel} as above",
  },
  "notifications.slackConnect": {
    message: "Connect Slack",
    description: "Workspace notification policy: Connect Slack button",
  },
  "notifications.slackReconnect": {
    message: "Reconnect",
    description: "Workspace notification policy: Reconnect Slack button",
  },
  "notifications.slackDisconnect": {
    message: "Disconnect",
    description:
      "Workspace notification policy: Disconnect Slack button and confirm label",
  },
  "notifications.slackDisconnectTitle": {
    message: "Disconnect Slack?",
    description:
      "Workspace notification policy: Disconnect Slack confirm title",
  },
  "notifications.slackDisconnectBody": {
    message:
      "Notifications stop posting to #{channel}, and bex deletes the stored webhook.",
    description:
      "Workspace notification policy: Disconnect Slack confirm body; {channel} is the channel without #",
  },
  "notifications.slackDisconnectCancel": {
    message: "Cancel",
    description:
      "Workspace notification policy: Disconnect Slack confirm cancel",
  },
  "notifications.slackDisconnected": {
    message: "Slack disconnected",
    description: "Workspace notification policy: Slack disconnected toast",
  },
  "notifications.slackConnectFailed": {
    message: "Could not start the Slack connection. Try again.",
    description: "Workspace notification policy: Slack connect failed alert",
  },
  "notifications.slackDisconnectFailed": {
    message: "Could not disconnect Slack. Try again.",
    description: "Workspace notification policy: Slack disconnect failed alert",
  },
  "notifications.slackResultConnected": {
    message: "Slack is connected.",
    description:
      "Workspace notification policy: shown after Slack's callback succeeded",
  },
  "notifications.slackResultDismiss": {
    message: "Dismiss",
    description:
      "Workspace notification policy: dismiss the Slack callback result",
  },
  "notifications.slackErrorRestart": {
    message:
      "This Slack link expired, was already used or was started by another user. Start again with Connect Slack.",
    description:
      "Workspace notification policy: Slack callback state expired, replayed or another user's",
  },
  "notifications.slackErrorNotAdmin": {
    message: "Only workspace admins can connect Slack.",
    description: "Workspace notification policy: Slack callback by a non-admin",
  },
  "notifications.slackErrorLoginRequired": {
    message:
      "Sign in to bex again with a sign-in method this workspace allows, then start again with Connect Slack.",
    description:
      "Workspace notification policy: Slack callback refused because the browser's sign-in is missing or no longer one the workspace allows",
  },
  "notifications.slackErrorDeclined": {
    message: "Slack did not complete the authorization.",
    description:
      "Workspace notification policy: Slack did not complete the authorization",
  },
  "notifications.slackErrorFailed": {
    message: "Slack could not be connected. Try again.",
    description:
      "Workspace notification policy: Slack callback failed for another reason",
  },
  "notifications.workspaceLevelLabel": {
    message: "Default service notifications",
    description: "Workspace notification policy: level radio group label",
  },
  "notifications.workspaceLevelHint": {
    message: "What services on the workspace default send.",
    description: "Workspace notification policy: level radio group hint",
  },
  "notifications.levelAll": {
    message: "All notifications",
    description: "Notification level: every notification",
  },
  "notifications.levelAllHint": {
    message: "Failures, plus deploys starting and going live, and recoveries.",
    description: "Notification level hint: all",
  },
  "notifications.levelFailure": {
    message: "Only failure notifications",
    description: "Notification level: failures only (Render's default)",
  },
  "notifications.levelFailureHint": {
    message:
      "Failed deploys, unhealthy services, failed cron runs, full disks.",
    description: "Notification level hint: failure",
  },
  "notifications.levelNone": {
    message: "None",
    description: "Notification level: nothing",
  },
  "notifications.levelNoneHint": {
    message: "Send no notifications for these services.",
    description: "Notification level hint: none",
  },
  "notifications.workspaceSave": {
    message: "Save",
    description: "Workspace notification policy: save button",
  },
  "notifications.workspaceSaved": {
    message: "Notification defaults saved",
    description: "Workspace notification policy: success toast",
  },
  "notifications.workspaceSaveFailed": {
    message: "Couldn't save the notification defaults. Try again.",
    description: "Workspace notification policy: save error",
  },
  "notifications.workspaceLoadFailed": {
    message: "Couldn't load the workspace notification defaults.",
    description: "Workspace notification policy: load error",
  },
  "notifications.workspaceRetry": {
    message: "Retry",
    description: "Workspace notification policy: retry button",
  },
  "notifications.overridesTitle": {
    message: "Notification Overrides",
    description:
      "Workspace notifications: overrides list title (Render's label)",
  },
  "notifications.overridesDescription": {
    message:
      "Services with their own notification setting, used instead of the workspace default.",
    description: "Workspace notifications: overrides list description",
  },
  "notifications.overridesEmpty": {
    message: "No service overrides the workspace default.",
    description: "Workspace notifications: no overrides",
  },
  "notifications.overridesError": {
    message: "Couldn't load the services that override the default.",
    description: "Workspace notifications: overrides failed to load",
  },
};

export default enNotifications;
