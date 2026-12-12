import type { TranslationEntry } from "@/i18n";

const enObservability: Record<string, TranslationEntry> = {
  "observability.pageTitle": {
    message: "Observability",
    description: "Integrations > Observability page title and sidebar label",
  },
  "observability.title": {
    message: "Log Streams",
    description: "Log Streams section card title",
  },
  "observability.description": {
    message:
      "Forward your bex service logs to a third-party logging provider. These settings apply to all services.",
    description: "Log Streams card description",
  },
  "observability.learnMore": {
    message: "Learn more.",
    description: "Link text after the Log Streams description",
  },
  "observability.defaultLabel": {
    message: "Default destination",
    description: "Row label of the workspace's default log destination",
  },
  "observability.defaultHelp": {
    message:
      "Services in the workspace will forward logs to this destination by default. You can override this per service.",
    description: "Help under the default destination label",
  },
  "observability.setDefault": {
    message: "Set default",
    description: "Button that sets the default log destination",
  },
  "observability.manage": {
    message: "Manage log stream",
    description: "aria-label of the default destination's overflow menu",
  },
  "observability.edit": {
    message: "Edit log stream",
    description: "Overflow menu item that edits the default log stream",
  },
  "observability.delete": {
    message: "Delete log stream",
    description: "Overflow menu item that deletes the default log stream",
  },
  "observability.adminOnly": {
    message: "This requires admin permissions",
    description: "Tooltip on a log stream control a non-admin cannot use",
  },
  "observability.overridesLabel": {
    message: "Overrides",
    description: "Row label of the per-service overrides",
  },
  "observability.overridesHelp": {
    message: "These services have log stream overrides configured.",
    description: "Help under the Overrides label",
  },
  "observability.overridesEmpty": {
    message: "No service overrides the default.",
    description: "Shown when no service overrides the default",
  },
  "observability.overridesNeedPro": {
    message:
      "Overriding a service's log stream needs a Pro or higher workspace.",
    description:
      "Shown to a Hobby workspace in place of the Add override button",
  },
  "observability.addOverride": {
    message: "Add override",
    description: "Button that adds a per-service log stream override",
  },
  "observability.searchOverrides": {
    message: "Search overrides",
    description: "Placeholder and label of the overrides search field",
  },
  "observability.colService": {
    message: "Service",
    description: "Overrides table column header",
  },
  "observability.colEndpoint": {
    message: "Log Endpoint",
    description: "Overrides table column header and default card label",
  },
  "observability.colActions": {
    message: "Actions",
    description: "Screen-reader header of the overrides table's actions column",
  },
  "observability.excluded": {
    message: "Excluded",
    description: "Badge on an override that forwards none of a service's logs",
  },
  "observability.rowActions": {
    message: "Actions for {name}",
    description:
      "aria-label of an override row's overflow menu; {name} is the service",
  },
  "observability.editOverride": {
    message: "Edit override",
    description: "Overflow menu item that edits an override",
  },
  "observability.resetToDefault": {
    message: "Reset to default",
    description: "Overflow menu item that removes an override",
  },
  "observability.tokenNone": {
    message: "None",
    description: "Default card's token line when none is stored",
  },
  "observability.fieldTokenShort": {
    message: "Token",
    description: "Default card's token label",
  },
  "observability.errorTitle": {
    message: "Couldn't load log streams",
    description: "Log Streams load failure title",
  },
  "observability.errorBody": {
    message: "Try again in a moment.",
    description: "Log Streams load failure body",
  },
  "observability.forbiddenTitle": {
    message: "You can't view log streams",
    description: "Log Streams forbidden title",
  },
  "observability.forbiddenBody": {
    message: "Ask a workspace admin for access.",
    description: "Log Streams forbidden body",
  },
  "observability.deleteTitle": {
    message: "Delete Log Stream",
    description: "Delete default log stream dialog title",
  },
  "observability.deleteBody": {
    message:
      "Services will stop forwarding logs to {endpoint}, unless a service overrides the default. This can't be undone.",
    description:
      "Delete default log stream dialog body; {endpoint} is the destination",
  },
  "observability.deleteConfirm": {
    message: "Delete log stream",
    description: "Delete default log stream confirm button",
  },
  "observability.resetTitle": {
    message: "Reset to default log stream",
    description: "Reset override dialog title",
  },
  "observability.resetBody": {
    message:
      "{name} will forward its logs to the workspace default, {endpoint}.",
    description:
      "Reset override dialog body; {name} is the service, {endpoint} the default destination",
  },
  "observability.resetBodyNoDefault": {
    message:
      "{name} will forward no logs, because the workspace has no default destination.",
    description:
      "Reset override dialog body when the workspace has no default; {name} is the service",
  },
  "observability.resetConfirm": {
    message: "Confirm and reset",
    description: "Reset override confirm button",
  },
  "observability.addTitle": {
    message: "Add Log Stream",
    description: "Add Log Stream dialog title",
  },
  "observability.editTitle": {
    message: "Edit Log Stream",
    description: "Edit Log Stream dialog title",
  },
  "observability.dialogDescription": {
    message:
      "Syslog endpoints (HOST:PORT) receive RFC 5424 lines over TLS-encrypted TCP. Datadog and Loggly HTTPS endpoints receive JSON over HTTPS.",
    description: "Add Log Stream dialog description",
  },
  "observability.fieldEndpoint": {
    message: "Log Endpoint",
    description: "Log endpoint field label",
  },
  "observability.fieldEndpointPlaceholder": {
    message: "e.g., logs.papertrailapp.com:34302",
    description: "Log endpoint field placeholder (Render's example)",
  },
  "observability.endpointInvalid": {
    message:
      "Value should be in host:port format (e.g., logs.papertrailapp.com:34302) or a full http(s):// URL",
    description: "Error under a malformed log endpoint (Render's wording)",
  },
  "observability.fieldToken": {
    message: "Token (Optional)",
    description: "Optional token field label",
  },
  "observability.fieldTokenPlaceholder": {
    message: "e.g., tok_123",
    description: "Token field placeholder",
  },
  "observability.fieldTokenStoredPlaceholder": {
    message: "•••••• (stored)",
    description: "Token field placeholder when one is stored",
  },
  "observability.fieldTokenHelp": {
    message: "bex sends the token with every log line, if you set one.",
    description: "Help under the token field",
  },
  "observability.fieldTokenKeep": {
    message: "A token is stored. Leave this blank to keep it.",
    description: "Help under the token field of a stream that has a token",
  },
  "observability.fieldTokenWillDrop": {
    message:
      "The stored token is removed when the endpoint changes. Enter a token to keep sending one.",
    description: "Help when the endpoint changed and no new token was typed",
  },
  "observability.docsLink": {
    message: "Learn more about tokens in our docs.",
    description: "Link to the log streams docs",
  },
  "observability.cancel": {
    message: "Cancel",
    description: "Cancel button of the log stream dialogs",
  },
  "observability.saveChanges": {
    message: "Save Changes",
    description: "Save button of the Edit Log Stream dialog",
  },
  "observability.addStream": {
    message: "Add Log Stream",
    description: "Submit button of the Add Log Stream dialog",
  },
  "observability.overrideTitle": {
    message: "Override default log stream",
    description: "Override dialog title",
  },
  "observability.overrideDescription": {
    message: "Choose a service, then where its logs go.",
    description: "Override dialog description",
  },
  "observability.overrideDescriptionFor": {
    message: "Choose where {name}'s logs go.",
    description:
      "Override dialog description for a known service; {name} is the service",
  },
  "observability.fieldService": {
    message: "Service",
    description: "Service picker label of the override dialog",
  },
  "observability.fieldServicePlaceholder": {
    message: "Select a service",
    description: "Service picker placeholder",
  },
  "observability.overrideChoice": {
    message: "Send to a new log stream or drop logs for this service",
    description: "Legend of the override dialog's choice",
  },
  "observability.choiceSend": {
    message: "Forward to a different destination",
    description: "Override choice that redirects a service's logs",
  },
  "observability.choiceSendHint": {
    message:
      "Forward service logs to a specified log stream, overriding the workspace default (if set).",
    description: "Hint of the redirect choice",
  },
  "observability.choiceDrop": {
    message: "Don't forward this service's logs",
    description: "Override choice that drops a service's logs",
  },
  "observability.choiceDropHint": {
    message:
      "Do not forward service logs to any log stream, overriding the workspace default (if set).",
    description: "Hint of the drop choice",
  },
  "observability.planScale": {
    message: "Scale",
    description: "Plan badge on the redirect choice",
  },
  "observability.planPro": {
    message: "Pro",
    description: "Plan badge on the drop choice",
  },
  "observability.saveOverride": {
    message: "Save override",
    description: "Save button of the override dialog",
  },
  "observability.defaultSaved": {
    message: "Log stream saved",
    description: "Toast after the default log stream is saved",
  },
  "observability.defaultSaveError": {
    message: "Couldn't save the log stream",
    description: "Fallback error when saving the default log stream fails",
  },
  "observability.defaultDeleted": {
    message: "Log stream deleted",
    description: "Toast after the default log stream is deleted",
  },
  "observability.defaultDeleteError": {
    message: "Couldn't delete the log stream",
    description: "Fallback error when deleting the default log stream fails",
  },
  "observability.overrideSaved": {
    message: "Override saved",
    description: "Toast after an override is saved",
  },
  "observability.overrideSaveError": {
    message: "Couldn't save the override",
    description: "Fallback error when saving an override fails",
  },
  "observability.overrideReset": {
    message: "Reset to the workspace default",
    description: "Toast after an override is reset",
  },
  "observability.overrideResetError": {
    message: "Couldn't reset the override",
    description: "Fallback error when resetting an override fails",
  },
  "observability.serviceTitle": {
    message: "Log Stream",
    description:
      "Service Settings section title (Log Stream) and its navigation entry",
  },
  "observability.serviceDescription": {
    message: "Forward bex service logs to your third-party logging provider.",
    description: "Service Settings Log Stream card description",
  },
  "observability.serviceDestinationLabel": {
    message: "Destination",
    description: "Row label of the service's log destination",
  },
  "observability.serviceDestinationHelp": {
    message:
      "Use your workspace's default log stream or override for this service.",
    description: "Help under the service's log destination label",
  },
  "observability.serviceEndpointLabel": {
    message: "Log endpoint",
    description: "Label of the endpoint on the service's log stream card",
  },
  "observability.serviceNoneExclude": {
    message: "None - Exclude logs",
    description: "Endpoint line of a service whose override forwards no logs",
  },
  "observability.serviceOverrides": {
    message: "Overrides workspace default",
    description:
      "Link under the card when the service overrides the workspace default",
  },
  "observability.serviceSetByDefault": {
    message: "Set by workspace default",
    description:
      "Link under the card when the workspace default sets the destination",
  },
  "observability.serviceUsingDefault": {
    message: "Using workspace default",
    description:
      "Link under the card when the service uses the workspace default and none is set",
  },
  "observability.serviceMenu": {
    message: "Override service log stream",
    description:
      "aria-label of the service log stream card's menu (Override service log stream)",
  },
  "observability.serviceOverride": {
    message: "Override",
    description: "Menu item that overrides the service's log stream",
  },
  "observability.metricsTitle": {
    message: "Metrics Stream",
    description: "Metrics Stream section card title",
  },
  "observability.metricsDescription": {
    message:
      "Push OpenTelemetry-formatted service metrics to your observability provider.",
    description: "Metrics Stream card description",
  },
  "observability.metricsDestinationLabel": {
    message: "Destination",
    description: "Row label of the metrics stream destination",
  },
  "observability.metricsDestinationHelp": {
    message: "Services in the workspace will push metrics to this destination.",
    description: "Help under the metrics stream destination label",
  },
  "observability.metricsAdd": {
    message: "Add destination",
    description: "Button that adds the metrics stream destination",
  },
  "observability.metricsManage": {
    message: "Manage metrics destination",
    description: "aria-label of the metrics destination card's menu",
  },
  "observability.metricsEdit": {
    message: "Edit destination",
    description: "Menu item that edits the metrics stream",
  },
  "observability.metricsDelete": {
    message: "Delete destination",
    description: "Menu item that deletes the metrics stream",
  },
  "observability.metricsEndpoint": {
    message: "Endpoint",
    description: "Metrics destination card's endpoint label",
  },
  "observability.metricsNeedPro": {
    message:
      "Push service metrics to your observability provider with the Professional plan.",
    description: "Notice on a Hobby workspace's Metrics Stream section",
  },
  "observability.metricsUpgrade": {
    message: "Upgrade",
    description: "Link to billing after the Metrics Stream plan notice",
  },
  "observability.metricsAddTitle": {
    message: "Add Metrics Stream",
    description: "Add metrics stream dialog title",
  },
  "observability.metricsEditTitle": {
    message: "Edit {provider} Metrics Stream",
    description:
      "Edit metrics stream dialog title; {provider} is the provider's name",
  },
  "observability.metricsDialogDescription": {
    message:
      "bex pushes your services' OpenTelemetry metrics to this destination within a couple of minutes.",
    description: "Add and edit metrics stream dialog description",
  },
  "observability.metricsProvider": {
    message: "Observability provider",
    description: "Label of the provider dropdown",
  },
  "observability.metricsProviderPlaceholder": {
    message: "Select a provider",
    description: "Placeholder of the provider dropdown",
  },
  "observability.metricsSelect": {
    message: "Select {field}",
    description:
      "Placeholder of a provider's dropdown field; {field} is the field's label",
  },
  "observability.metricsRequired": {
    message: "Required field",
    description: "Error under an empty metrics stream field",
  },
  "observability.metricsUrlInvalid": {
    message: "Not a valid URL",
    description: "Error under a metrics stream URL that is not a URL",
  },
  "observability.metricsTokenStoredPlaceholder": {
    message: "Leave blank to keep the stored token",
    description: "Token placeholder when editing a metrics stream",
  },
  "observability.metricsTokenKeep": {
    message: "A token is stored. Leave this blank to keep it.",
    description: "Help in the edit dialog's token field",
  },
  "observability.metricsAddConfirm": {
    message: "Add destination",
    description: "Add metrics stream dialog confirm button",
  },
  "observability.metricsDeleteTitle": {
    message: "Delete Metrics Stream",
    description: "Delete metrics stream dialog title",
  },
  "observability.metricsDeleteBody": {
    message:
      "Services will stop pushing metrics to {provider}. This can't be undone.",
    description:
      "Delete metrics stream dialog body; {provider} is the provider's name",
  },
  "observability.metricsDeleteConfirm": {
    message: "Delete metrics stream",
    description: "Delete metrics stream confirm button",
  },
  "observability.metricsAdded": {
    message:
      "Metrics stream added. Your observability provider will start receiving service metrics within a couple minutes.",
    description: "Toast after the metrics stream is added",
  },
  "observability.metricsUpdated": {
    message:
      "Metrics stream updated. Changes will take effect within a couple minutes.",
    description: "Toast after the metrics stream is edited",
  },
  "observability.metricsRemoved": {
    message:
      "Metrics stream removed. Changes will take effect within a couple minutes.",
    description: "Toast after the metrics stream is deleted",
  },
  "observability.metricsSaveError": {
    message: "Couldn't save the metrics stream.",
    description: "Fallback error when saving the metrics stream fails",
  },
  "observability.metricsDeleteError": {
    message: "Couldn't delete the metrics stream.",
    description: "Fallback error when deleting the metrics stream fails",
  },
};

export default enObservability;
