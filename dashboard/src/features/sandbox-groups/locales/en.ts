import type { TranslationEntry } from "@/i18n";

const enSandboxGroups: Record<string, TranslationEntry> = {
  "sandboxGroups.createTitle": {
    message: "New Sandbox Group",
    description:
      "Title of the new-sandbox-group dialog and its entry in the + New menus",
  },
  "sandboxGroups.createDescription": {
    message:
      "A sandbox group caps how many of its sandboxes can be active at once. Group names must be unique within your workspace.",
    description: "New-sandbox-group dialog description",
  },
  "sandboxGroups.fieldName": {
    message: "Name",
    description: "New-sandbox-group dialog name field label",
  },
  "sandboxGroups.fieldNamePlaceholder": {
    message: "A unique name for your sandbox group",
    description: "Placeholder for the new sandbox group's name",
  },
  "sandboxGroups.projectAssignmentDescription": {
    message:
      "Add this sandbox group to a project and environment once it's created.",
    description:
      "Description for the Project/Environment selector on the New Sandbox Group page",
  },
  "sandboxGroups.createCancel": {
    message: "Cancel",
    description: "Cancel button of the new-sandbox-group page",
  },
  "sandboxGroups.createSubmit": {
    message: "Create Sandbox Group",
    description: "Submit button of the new-sandbox-group page",
  },
  "sandboxGroups.createError": {
    message: "Unable to create sandbox group. Try again?",
    description: "Error shown when creating a sandbox group fails",
  },
  "sandboxGroups.errorNameTaken": {
    message: "Name already in use",
    description:
      "Inline error under the name field when the group name is already taken",
  },
  "sandboxGroups.errorNameInvalid": {
    message:
      "A group name must be 1 to {max} characters, with no leading or trailing space and no control characters.",
    description: "Inline error under the name field when the name is refused",
  },
  "sandboxGroups.errorLimitReached_one": {
    message: "This workspace already has the maximum of {count} sandbox group.",
    description:
      "Inline alert when the workspace is at its sandbox group limit (singular)",
  },
  "sandboxGroups.errorLimitReached_other": {
    message:
      "This workspace already has the maximum of {count} sandbox groups.",
    description:
      "Inline alert when the workspace is at its sandbox group limit",
  },
  "sandboxGroups.errorLimitReachedGeneric": {
    message: "This workspace has reached its sandbox group limit.",
    description:
      "Inline alert for the sandbox group limit when the server names no number",
  },
  "sandboxGroups.errorLimitTitle": {
    message: "Sandbox group limit reached",
    description: "Heading of the inline sandbox-group-limit alert",
  },
  "sandboxGroups.errorPaymentTitle": {
    message: "Payment method required",
    description: "Heading of the inline payment-method-required alert",
  },
  "sandboxGroups.errorPaymentRequired": {
    message: "Add a payment method to this workspace to create sandboxes.",
    description:
      "Inline alert when creating a sandbox group requires a payment method",
  },
  "sandboxGroups.addPaymentMethodAction": {
    message: "Add payment method",
    description: "Link button to workspace billing to add a payment method",
  },
  "sandboxGroups.previewBadge": {
    message: "Preview",
    description: "Badge labeling the decorative sandbox group preview panel",
  },
  "sandboxGroups.createdTitle": {
    message: "Sandbox Group Created",
    description: "Toast shown once a sandbox group has been created",
  },
  "sandboxGroups.createdDescription": {
    message:
      "{name} is ready. Pass its ID as sandboxGroupId when you create a sandbox in it.",
    description: "Dialog description once a sandbox group has been created",
  },
  "sandboxGroups.createdDone": {
    message: "Done",
    description: "Button that closes the created-sandbox-group confirmation",
  },
  "sandboxGroups.fieldId": {
    message: "ID",
    description: "Label of the new sandbox group's ID in the confirmation",
  },
  "sandboxGroups.fieldDefault": {
    message: "Default group",
    description:
      "Label of the confirmation row that says whether the group is the workspace's default",
  },
  "sandboxGroups.defaultYes": {
    message: "Yes",
    description: "The created group is the workspace's default sandbox group",
  },
  "sandboxGroups.defaultNo": {
    message: "No",
    description:
      "The created group is not the workspace's default sandbox group",
  },
  "sandboxGroups.fieldConcurrencyLimit": {
    message: "Concurrency limit",
    description:
      "Label of the confirmation row with the most active sandboxes the group allows",
  },
  "sandboxGroups.copyId": {
    message: "Copy sandbox group ID",
    description: "Accessible label of the copy button next to the group's ID",
  },
  "sandboxGroups.copied": {
    message: "Sandbox group ID copied",
    description: "Toast after copying the sandbox group ID",
  },
  "sandboxGroups.copyError": {
    message: "Couldn't copy the sandbox group ID",
    description: "Toast when copying the sandbox group ID fails",
  },
  "sandboxGroups.environmentLoading": {
    message: "Loading environments",
    description:
      "Accessible name of the loading placeholder shown where the new-sandbox-group dialog's Environment select will appear",
  },
  "sandboxGroups.environmentsError": {
    message:
      "Couldn't load your environments. You can still create the group without one.",
    description:
      "Shown in the new-sandbox-group dialog when the workspace's environments could not be read; the group can still be created without one",
  },
  "sandboxGroups.errorEnvironmentGone": {
    message: "That environment no longer exists. Choose another or none.",
    description:
      "Inline error under the Environment select when the chosen environment was deleted before the group was created",
  },
  "sandboxGroups.pageTitle": {
    message: "Sandbox Groups",
    description: "Heading for the workspace sandbox groups page",
  },
  "sandboxGroups.pageDescription": {
    message:
      "Manage sandbox concurrency limits and outbound brokered credentials for each group.",
    description: "Subtitle for the workspace sandbox groups page",
  },
  "sandboxGroups.resourceType": {
    message: "Sandbox Group",
    description: "Singular resource type name for a sandbox group",
  },
  "sandboxGroups.backToList": {
    message: "Back to sandbox groups",
    description:
      "Accessible label of the back link on a sandbox group detail page",
  },
  "sandboxGroups.defaultBadge": {
    message: "Default",
    description: "Badge indicating the workspace default sandbox group",
  },
  "sandboxGroups.statusReady": {
    message: "Ready",
    description:
      "Status of a sandbox group row in a project environment's resource table; Render shows every group as Ready",
  },
  "sandboxGroups.listLoadError": {
    message: "Couldn't load sandbox groups. Please try again.",
    description: "Error state when loading sandbox groups fails",
  },
  "sandboxGroups.listEmptyTitle": {
    message: "No sandbox groups yet",
    description: "Empty state heading when the workspace has no sandbox groups",
  },
  "sandboxGroups.listEmptyDescription": {
    message:
      "Create a sandbox group to set concurrency limits and configure brokered outbound credentials.",
    description: "Empty state body when the workspace has no sandbox groups",
  },
  "sandboxGroups.manageCredentialsButton": {
    message: "Credentials",
    description:
      "Button on each sandbox group row linking to its detail and credentials",
  },
  "sandboxGroups.detailLoadError": {
    message: "Couldn't load this sandbox group. Please try again.",
    description: "Error state when loading a single sandbox group fails",
  },
  "sandboxGroups.credColActions": {
    message: "Actions",
    description: "Table column header for row actions",
  },
  "sandboxGroups.credPageDescription": {
    message:
      "Keep secrets safe. Credential brokering adds credentials to matching outbound requests from every sandbox in this group, so your sandbox code never sees them.",
    description:
      "Sentence under the Credentials page's heading (Render's Credential Brokering)",
  },
  "sandboxGroups.credRules": {
    message: "Rules",
    description: "Heading of the Credentials page's list of traffic rules",
  },
  "sandboxGroups.credAddRule": {
    message: "Add rule",
    description: "Button that starts a new traffic rule",
  },
  "sandboxGroups.credLimitReached": {
    message: "This group has reached the limit of {max} rules.",
    description: "Notice when a sandbox group has as many rules as it may hold",
  },
  "sandboxGroups.credSaved": {
    message: "Credential saved.",
    description: "Toast after a rule was saved",
  },
  "sandboxGroups.credRestored": {
    message: "Credential version restored.",
    description: "Toast after a credential version was restored",
  },
  "sandboxGroups.credDeleted": {
    message: "Credential deleted.",
    description: "Toast after a credential was deleted",
  },
  "sandboxGroups.credLoadError": {
    message: "Could not load credentials.",
    description: "Error when a sandbox group's credentials could not be read",
  },
  "sandboxGroups.credEmptyTitle": {
    message: "No rules yet",
    description:
      "Empty state heading when a sandbox group has no traffic rules",
  },
  "sandboxGroups.credEmptyAdmin": {
    message:
      "Add a rule to choose which outbound requests receive a credential.",
    description: "Empty state sentence for a caller who can add rules",
  },
  "sandboxGroups.credEmptyReadOnly": {
    message: "Ask a workspace admin to add a rule for this sandbox group.",
    description: "Empty state sentence for a caller who cannot add rules",
  },
  "sandboxGroups.credNoViewPermission": {
    message:
      "You do not have permission to view credentials for this sandbox group.",
    description:
      "Shown in place of the rules to a caller who may not read them",
  },
  "sandboxGroups.credDisabled": {
    message: "Disabled",
    description: "Badge on a rule that is turned off",
  },
  "sandboxGroups.credEnabled": {
    message: "Enabled",
    description:
      "Accessible name of the switch in Edit's side panel that turns a rule on",
  },
  "sandboxGroups.credAllMethods": {
    message: "All methods",
    description: "Badge shown when a credential matches all HTTP methods",
  },
  "sandboxGroups.credAllPaths": {
    message: "All paths",
    description: "Badge shown when a credential matches all request paths",
  },
  "sandboxGroups.credActionsLabel": {
    message: "Actions for {id}",
    description: "Accessible label of a rule's menu",
  },
  "sandboxGroups.credMenuHistory": {
    message: "Version history",
    description: "Rule menu item that opens its version history",
  },
  "sandboxGroups.credMenuEdit": {
    message: "Edit credential",
    description: "Rule menu item that opens Edit",
  },
  "sandboxGroups.credMenuDelete": {
    message: "Delete credential",
    description:
      "Rule menu item, and the confirm button, that delete a credential",
  },
  "sandboxGroups.credDeleteTitle": {
    message: "Delete credential?",
    description: "Title of the confirmation that deletes a credential",
  },
  "sandboxGroups.credDeleteBody": {
    message:
      "Matching requests will no longer receive this credential. Its retained versions will also be deleted.",
    description: "Body of the confirmation that deletes a credential",
  },
  "sandboxGroups.credDeleteError": {
    message: "Could not delete the credential. Try again.",
    description: "Fallback when deleting a credential fails",
  },
  "sandboxGroups.credNewRuleTitle": {
    message: "New rule",
    description:
      "Title of the rule dialog's first step, where a provider is chosen",
  },
  "sandboxGroups.credStepProviderHelp": {
    message: "What kind of credential is this?",
    description: "First step of New Traffic Rule: choosing a provider",
  },
  "sandboxGroups.credPresetCustom": {
    message: "Custom",
    description: "The provider choice for any other API",
  },
  "sandboxGroups.credStepBasics": {
    message: "Basics",
    description: "Step of the rule dialog: the credential's id and secret",
  },
  "sandboxGroups.credStepBasicsHelp": {
    message: "Name your credential and add its secret value.",
    description: "Sentence under the Basics step's heading",
  },
  "sandboxGroups.credStepMatching": {
    message: "Traffic Matching",
    description: "Step of the rule dialog: which requests the rule matches",
  },
  "sandboxGroups.credStepMatchingHelp": {
    message: "Choose the requests that should receive credentials.",
    description: "Sentence under the Traffic Matching step's heading",
  },
  "sandboxGroups.credStepInjection": {
    message: "Credential Injection",
    description:
      "Step of the rule dialog: how the secret is added to a request",
  },
  "sandboxGroups.credStepInjectionHelp": {
    message: "Select the values to be added into matching requests.",
    description: "Sentence under the Credential Injection step's heading",
  },
  "sandboxGroups.credStepReview": {
    message: "Summary",
    description: "Last step of New Traffic Rule",
  },
  "sandboxGroups.credStepReviewHelp": {
    message: "Review and create your traffic matching rule.",
    description: "Sentence under the Summary step's heading",
  },
  "sandboxGroups.credSetUpProvider": {
    message: "Set up {provider}",
    description: "Basics step heading after choosing a provider preset",
  },
  "sandboxGroups.credSetUpCustom": {
    message: "Set up credential",
    description: "Basics step heading after choosing Custom",
  },
  "sandboxGroups.credSetUpKeys": {
    message: "Go to the <a>{name}</a> and create an API key. Share it here.",
    description:
      "Basics' sentence after choosing a preset; <a> links to the page where the provider's keys are made, which {name} names",
  },
  "sandboxGroups.credKeysBex": {
    message: "bex account settings",
    description:
      "The page of bex's account settings where API keys are made, linked from the bex API preset",
  },
  "sandboxGroups.credKeysOpenAI": {
    message: "OpenAI dashboard",
    description:
      "OpenAI's page where API keys are made, linked from the ChatGPT preset",
  },
  "sandboxGroups.credKeysGoogle": {
    message: "Google AI Studio",
    description:
      "Google's page where API keys are made, linked from the Google preset",
  },
  "sandboxGroups.credKeysAnthropic": {
    message: "Claude Console",
    description:
      "Anthropic's page where API keys are made, linked from the Anthropic preset",
  },
  "sandboxGroups.credKeysGithub": {
    message: "GitHub token settings",
    description:
      "GitHub's page where tokens are made, linked from the GitHub preset",
  },
  "sandboxGroups.credFieldId": {
    message: "Credential ID",
    description: "Form label for credential ID",
  },
  "sandboxGroups.credRequired": {
    message: "Required",
    description: "Error under a required field left empty",
  },
  "sandboxGroups.credIdInvalid": {
    message: "Use URL-safe characters; IDs cannot start with rnd-.",
    description: "Error under an invalid credential id",
  },
  "sandboxGroups.credReplaceSecret": {
    message: "Replace secret value",
    description: "Checkbox in Edit that reveals a new secret value",
  },
  "sandboxGroups.credFieldSecret": {
    message: "Secret value",
    description: "Label of the write-only secret value",
  },
  "sandboxGroups.credSecretHelp": {
    message:
      "Values are write-only and cannot be retrieved. An empty value is allowed.",
    description: "Help under the secret value",
  },
  "sandboxGroups.credSecretInvalid": {
    message: "Use at most 5 KiB without line breaks or null characters.",
    description:
      "Error under a secret value that is too long or has line breaks",
  },
  "sandboxGroups.credHostName": {
    message: "Host name",
    description:
      "Label of the host a rule matches, and its Summary and version history row",
  },
  "sandboxGroups.credHostHelp": {
    message: "Exact public hostname, without a scheme, port, or wildcard.",
    description: "Help under the host name",
  },
  "sandboxGroups.credHostReadOnlyHelp": {
    message: "Changing the domain requires permission to manage secrets.",
    description:
      "Help under the read-only host name for a caller who cannot change it",
  },
  "sandboxGroups.credHostInvalid": {
    message: "Enter a hostname without a scheme, port, or wildcard.",
    description: "Error under an invalid host name",
  },
  "sandboxGroups.credAdditionalConditions": {
    message: "Additional conditions",
    description:
      "Heading over the methods and paths a rule matches, and the Summary section showing them",
  },
  "sandboxGroups.credMethodsLegend": {
    message: "HTTP methods",
    description: "Legend of the HTTP method checkboxes",
  },
  "sandboxGroups.credMethodsHelp": {
    message: "Choose which request methods can use this credential.",
    description: "Help under the HTTP methods legend",
  },
  "sandboxGroups.credPaths": {
    message: "Paths",
    description:
      "Label of the paths a rule matches, and its Summary and version history row",
  },
  "sandboxGroups.credPathsHelp": {
    message: "One path per line. Leave blank to allow all paths.",
    description: "Help under the paths",
  },
  "sandboxGroups.credPathsInvalid": {
    message:
      "Use paths starting with /, with wildcards to match one or more segments of the request path",
    description: "Error under paths that are not exact absolute paths",
  },
  "sandboxGroups.credPathExamples": {
    message: "Path examples",
    description:
      "Accessible name and title of the popover explaining path wildcards",
  },
  "sandboxGroups.credPathExamplesHelp": {
    message:
      "A path can use wildcards to match one or more segments of the request path.",
    description: "First sentence of the Path examples popover",
  },
  "sandboxGroups.credPathExamplesPath": {
    message: "Path",
    description: "Column header of the Path examples table: the path",
  },
  "sandboxGroups.credPathExamplesDescription": {
    message: "Description",
    description:
      "Column header of the Path examples table: what the path matches",
  },
  "sandboxGroups.credPathExampleExact": {
    message: "Matches requests to exactly the path <c>/user</c>.",
    description: "Path examples row; <c> marks a path, kept as it is",
  },
  "sandboxGroups.credPathExampleOne": {
    message:
      "Matches requests with exactly one segment between <c>/users</c> and <c>/repos</c> (e.g., <c>/users/example/repos</c>).",
    description: "Path examples row; <c> marks a path, kept as it is",
  },
  "sandboxGroups.credPathExampleMany": {
    message:
      "Matches requests with one or more segments between <c>/users</c> and <c>/repos</c>.",
    description: "Path examples row; <c> marks a path, kept as it is",
  },
  "sandboxGroups.credValues": {
    message: "Values",
    description:
      "Legend over the injection type, name and template, and the Summary section showing them",
  },
  "sandboxGroups.credValuesHelp": {
    message: "Use {token} where the secret goes, for example Bearer {token}.",
    description:
      "Sentence under the Values legend; {token} is the secret placeholder",
  },
  "sandboxGroups.credInjectionType": {
    message: "Injection type",
    description: "Hidden label of the injection type select",
  },
  "sandboxGroups.credInjectionHeader": {
    message: "Header",
    description: "Injection type: an HTTP header",
  },
  "sandboxGroups.credInjectionBasic": {
    message: "Basic auth",
    description: "Injection type: HTTP Basic authentication",
  },
  "sandboxGroups.credInjectionCookie": {
    message: "Cookie",
    description: "Injection type option for HTTP cookie",
  },
  "sandboxGroups.credInjectionQuery": {
    message: "Query parameter",
    description: "Injection type: a URL query parameter",
  },
  "sandboxGroups.credHeaderName": {
    message: "Header name",
    description:
      "Hidden label and placeholder of the header a Header injection sets",
  },
  "sandboxGroups.credCookieName": {
    message: "Cookie name",
    description:
      "Hidden label and placeholder of the cookie a Cookie injection sets",
  },
  "sandboxGroups.credQueryName": {
    message: "Query parameter name",
    description:
      "Hidden label and placeholder of the parameter a Query parameter injection sets",
  },
  "sandboxGroups.credTemplate": {
    message: "Value template",
    description:
      "Hidden label of the value template, and its version history row",
  },
  "sandboxGroups.credTemplateInvalid": {
    message: "Include {token} at most five times, without other substitutions.",
    description:
      "Error under an invalid value template; {token} is the secret placeholder",
  },
  "sandboxGroups.credCurrentSecret": {
    message: "Current secret value",
    description: "Note in Edit that the stored secret stays",
  },
  "sandboxGroups.credMethods": {
    message: "Methods",
    description:
      "Summary and version history row: the HTTP methods a rule matches",
  },
  "sandboxGroups.credRequestsMatching": {
    message: "Requests matching",
    description: "Summary section: the host a rule matches",
  },
  "sandboxGroups.credEdit": {
    message: "Edit",
    description: "Button on each Summary section that returns to its step",
  },
  "sandboxGroups.credEditRequestsMatching": {
    message: "Edit requests matching",
    description:
      "Accessible name of the Summary's Edit button for Requests matching",
  },
  "sandboxGroups.credEditAdditionalConditions": {
    message: "Edit additional conditions",
    description:
      "Accessible name of the Summary's Edit button for Additional conditions",
  },
  "sandboxGroups.credEditValues": {
    message: "Edit values",
    description: "Accessible name of the Summary's Edit button for Values",
  },
  "sandboxGroups.credBack": {
    message: "Back",
    description: "Button that returns to the previous step",
  },
  "sandboxGroups.credContinue": {
    message: "Continue",
    description: "Button that checks a step and opens the next",
  },
  "sandboxGroups.credCreateRule": {
    message: "Create rule",
    description: "Button on Summary that creates the rule",
  },
  "sandboxGroups.credSave": {
    message: "Save",
    description: "Button that saves an edited credential",
  },
  "sandboxGroups.credSaveError": {
    message:
      "Could not save the credential. Check the configuration and your permissions, then try again.",
    description: "Fallback when saving a credential fails",
  },
  "sandboxGroups.credDiscardTitle": {
    message: "Discard unsaved changes?",
    description: "Title asking before a dirty credential dialog closes",
  },
  "sandboxGroups.credDiscardBody": {
    message: "Your changes to this credential have not been saved.",
    description: "Body asking before a dirty credential dialog closes",
  },
  "sandboxGroups.credKeepEditing": {
    message: "Keep editing",
    description: "Button that returns to the credential dialog",
  },
  "sandboxGroups.credDiscard": {
    message: "Discard",
    description: "Button that closes the credential dialog without saving",
  },
  "sandboxGroups.credUnsavedLabel": {
    message: "credential",
    description:
      "What the page's unsaved-changes warning names while a credential dialog has changes",
  },
  "sandboxGroups.credUpdatedOn": {
    message: "Updated {date}",
    description:
      "Date the edited credential last changed, in Edit's side panel",
  },
  "sandboxGroups.credNoVersion": {
    message: "No version available",
    description: "Edit's side panel when the credential has no version",
  },
  "sandboxGroups.credSettingsNav": {
    message: "Credential settings",
    description: "Accessible name of Edit's step navigation",
  },
  "sandboxGroups.credHistoryLabel": {
    message: "History for {id}",
    description: "Accessible name of a credential's version history",
  },
  "sandboxGroups.credHistoryDescription": {
    message:
      "Credential configuration and version history. Secret values are never displayed.",
    description: "Sentence under the version history's title",
  },
  "sandboxGroups.credInjection": {
    message: "Injection",
    description: "Version history row: how a credential is injected",
  },
  "sandboxGroups.credHistoryError": {
    message: "Could not load version history.",
    description: "Version history when its versions could not be read",
  },
  "sandboxGroups.credVersionsHeading": {
    message: "Versions",
    description: "Heading of a credential's retained versions",
  },
  "sandboxGroups.credVersionsHelp": {
    message:
      "Restoring creates a new revision using the selected version's configuration and secret value.",
    description: "Sentence under the Versions heading",
  },
  "sandboxGroups.credNoVersions": {
    message: "No retained versions.",
    description: "Version history with no retained versions",
  },
  "sandboxGroups.credVersion": {
    message: "Version {version}",
    description: "A retained version",
  },
  "sandboxGroups.credVersionCurrent": {
    message: "Version {version} (current)",
    description: "The version a credential is on",
  },
  "sandboxGroups.credRestoreVersion": {
    message: "Restore version {version}",
    description: "Button that restores a version",
  },
  "sandboxGroups.credFingerprint": {
    message: "Fingerprint: {fingerprint}",
    description: "A version's fingerprint",
  },
  "sandboxGroups.credRestoredFrom": {
    message: "Restored from version {version}",
    description: "The version a restored version was copied from",
  },
  "sandboxGroups.credRestoreTitle": {
    message: "Restore version {version}?",
    description: "Title of the confirmation that restores a version",
  },
  "sandboxGroups.credRestoreBody": {
    message:
      "This replaces the current configuration and secret for {id}. Matching requests will use the restored credential.",
    description: "Body of the confirmation that restores a version",
  },
  "sandboxGroups.credRestoreConfirm": {
    message: "Restore version",
    description: "Button that confirms a restore",
  },
  "sandboxGroups.credRestoreError": {
    message:
      "Could not restore this version. It may no longer be retained. Close and reopen version history to refresh it.",
    description: "Fallback when restoring a version fails",
  },
  "sandboxGroups.credErrorExists": {
    message: 'A credential with ID "{id}" already exists in this group.',
    description: "Inline error when creating a duplicate credential ID",
  },
  "sandboxGroups.credErrorBusy": {
    message:
      "Another credential update is in progress for this group. Please retry shortly.",
    description:
      "Error when concurrent credential writes contend on the group lock",
  },
  "sandboxGroups.credErrorUnavailable": {
    message: "Credential storage is currently unavailable.",
    description:
      "Error when OpenBao credential storage is unconfigured or unreachable",
  },
  "sandboxGroups.credErrorVersionNotFound": {
    message: "That credential version is no longer retained.",
    description: "Error when restoring an evicted or unknown version",
  },
};

export default enSandboxGroups;
