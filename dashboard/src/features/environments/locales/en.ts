import type { TranslationEntry } from "@/i18n";

const enEnvironments: Record<string, TranslationEntry> = {
  "environments.heading": {
    message: "Environments",
    description: "Section heading above a project page's environments list",
  },
  "environments.selectorLabel": {
    message: "Selected environment",
    description:
      "Accessible label for the Project overview Environment selector",
  },
  "environments.newButton": {
    message: "New Environment",
    description: "Button that opens the new-environment dialog",
  },
  "environments.emptyBody": {
    message:
      "No environments yet. Create one (e.g. staging or production) to group this project's resources.",
    description: "Empty state shown when a project has no environments",
  },
  "environments.errorBody": {
    message: "Something went wrong loading environments. Try again shortly.",
    description: "Error state shown when the environments query fails",
  },
  "environments.refreshErrorBody": {
    message: "Couldn't refresh environments. Showing the last loaded data.",
    description:
      "Inline notice when a background refresh of environments fails while the previously loaded environments stay on screen",
  },
  "environments.resourceCount_one": {
    message: "{count} resource",
    description:
      "Count of visible services+databases+key-value instances assigned to an environment, next to its name (singular)",
  },
  "environments.resourceCount_other": {
    message: "{count} resources",
    description:
      "Count of visible services+databases+key-value instances assigned to an environment, next to its name (plural)",
  },
  "environments.moreActions": {
    message: "More actions",
    description:
      "Accessible label for an environment card's overflow (•••) menu",
  },
  "environments.cardEmpty": {
    message: "No resources in this environment yet.",
    description:
      "Shown inside an environment card when it has no assigned resources",
  },
  "environments.createTitle": {
    message: "New Environment",
    description: "New-environment dialog title",
  },
  "environments.createDescription": {
    message:
      "Group a subset of this project's resources under a name, like staging or production.",
    description: "New-environment dialog description",
  },
  "environments.fieldName": {
    message: "Name",
    description: "New-environment dialog name field label",
  },
  "environments.fieldNamePlaceholder": {
    message: "staging",
    description: "New-environment dialog name field placeholder",
  },
  "environments.cancel": {
    message: "Cancel",
    description: "Cancel button shared by the environment dialogs",
  },
  "environments.createSubmit": {
    message: "Create Environment",
    description: "New-environment dialog submit button",
  },
  "environments.createSuccess": {
    message: 'Environment "{name}" created.',
    description: "Toast shown after an environment is created",
  },
  "environments.createRefreshFailed": {
    message:
      'Environment "{name}" created, but the list couldn\'t refresh. Try again or reload to see it.',
    description:
      "Warning after the environment was created but re-reading the list failed; creation must not be retried or reported as failed (w4/231)",
  },
  "environments.createError": {
    message: 'Failed to create environment "{name}".',
    description: "Toast shown when creating an environment fails",
  },
  "environments.deleteSuccess": {
    message: "Deleted environment {name} successfully.",
    description:
      "Toast shown after an environment is deleted (Render's words, w1/m683)",
  },
  "environments.deleteRefreshFailed": {
    message:
      'Environment "{name}" deleted, but the list couldn\'t refresh. Try again or reload to update it.',
    description:
      "Warning after the environment was deleted but re-reading the list failed; deletion must not be retried or reported as failed (w4/290)",
  },
  "environments.moveServicesTitle": {
    message: "Move Services",
    description: "Move Services modal title (Render's words, w1/m685)",
  },
  "environments.moveServicesDescription": {
    message: "Move the following services into my {environment} environment.",
    description:
      "Move Services modal description; {environment} = the environment's name as a chip that links to it",
  },
  "environments.moveServicesLabel": {
    message: "Services",
    description: "Move Services modal field label",
  },
  "environments.moveServicesSearch": {
    message: "Search services to move…",
    description: "Placeholder of the Move Services modal's search",
  },
  "environments.moveServicesUngroupedHeading": {
    message: "Ungrouped services",
    description:
      "Move Services modal: heading over the resources that are in no project",
  },
  "environments.moveServicesFrom": {
    message: "From {project} / {environment}",
    description:
      "Tooltip of a resource chosen in the Move Services modal: where it is now",
  },
  "environments.moveServicesUngrouped": {
    message: "Ungrouped",
    description:
      "Tooltip of a resource chosen in the Move Services modal that is in no project",
  },
  "environments.moveServicesNone": {
    message: "No available services",
    description: "Move Services modal: nothing is left to choose",
  },
  "environments.moveServicesNoMatch": {
    message: 'No services matching "{query}"',
    description:
      "Move Services modal: the search matches nothing; {query} = the text searched for",
  },
  "environments.moveServicesRemove": {
    message: "Remove {name}",
    description:
      "Accessible name of the button that takes a chosen resource back out of the Move Services modal's field",
  },
  "environments.moveServicesUnavailable": {
    message: "Some resources couldn't load, so they can't be moved right now.",
    description:
      "Move Services modal: a list it offers resources from failed to load; offers Try again",
  },
  "environments.moveServicesSubmit": {
    message: "Move service",
    description: "Move Services modal button with none or one resource chosen",
  },
  "environments.moveServicesSubmitCount_one": {
    message: "Move {count} service",
    description:
      "Move Services modal button with two or more resources chosen; {count} = how many",
  },
  "environments.moveServicesSubmitCount_other": {
    message: "Move {count} services",
    description:
      "Move Services modal button with two or more resources chosen; {count} = how many",
  },
  "environments.moveErrorTitle": {
    message: "An error occurred.",
    description: "Move Services modal: title of the error box",
  },
  "environments.moveError": {
    message: "Error: {message}",
    description:
      "Move Services modal: why nothing could be moved, under the error box's title",
  },
  "environments.moveRefused": {
    message: "{name}: {reason}",
    description:
      "Move Services modal: one line per resource that did not move; {name} = the resource, {reason} = why",
  },
  "environments.moveFailed_one": {
    message: "Couldn't move service. Please try again in a bit. Sorry!",
    description:
      "Why a move failed when bex-api gives no reason (Render's words); the plural is for several resources",
  },
  "environments.moveFailed_other": {
    message: "Couldn't move services. Please try again in a bit. Sorry!",
    description:
      "Why a move failed when bex-api gives no reason (Render's words); the plural is for several resources",
  },
  "environments.moveNeedsAdmin": {
    message: "Only an admin can move it out of {environment}.",
    description:
      "Why a resource could not move: the environment it is in is isolated or restricts inbound IPs, so an admin has to move it out",
  },
  "environments.moveRefreshFailed": {
    message:
      "Couldn't refresh where the services are now. Try again or reload before moving them again.",
    description:
      "Warning after a move whose result could not be read back; its action reads again, it never moves again",
  },
  "environments.movedServiceInto": {
    message: "Moved {name} into the {environment} environment of {project}.",
    description:
      "Toast after one resource moved into an environment; {name} and {project} link to their pages",
  },
  "environments.movedServicesInto_one": {
    message:
      "Moved {count} service into the {environment} environment of {project}.",
    description:
      "Toast after several resources moved into an environment; {project} links to its page",
  },
  "environments.movedServicesInto_other": {
    message:
      "Moved {count} services into the {environment} environment of {project}.",
    description:
      "Toast after several resources moved into an environment; {project} links to its page",
  },
  "environments.movedServiceOut": {
    message: "Moved {name} out of {project}.",
    description:
      "Toast after one resource left its project; {name} and {project} link to their pages",
  },
  "environments.movedServicesOut_one": {
    message: "Moved {count} service out of {project}.",
    description:
      "Toast after several resources left their project; {project} links to its page",
  },
  "environments.movedServicesOut_other": {
    message: "Moved {count} services out of {project}.",
    description:
      "Toast after several resources left their project; {project} links to its page",
  },
  "environments.settingsAction": {
    message: "All settings",
    description: "Environment overflow-menu action opening ACL settings",
  },
  "environments.protectedBadge": {
    message: "Protected",
    description: "Badge shown beside a protected environment name",
  },
  "environments.ipAllowListLabel": {
    message: "Inbound IP restrictions",
    description: "Environment inbound-IP allowlist heading",
  },
  "environments.ipAllowListHint": {
    message:
      "Only the listed CIDR ranges can reach this environment's public services, static sites, and datastores. A source must also pass each resource's own IP rules.",
    description: "Environment inbound-IP allowlist explanation",
  },
  "environments.ipAllowListOpen": {
    message:
      "No rules — public members of this environment will DENY all traffic. Add 0.0.0.0/0 and ::/0 to allow everything.",
    description: "Empty environment inbound-IP allowlist state (deny-all)",
  },
  "environments.ipAllowListRemove": {
    message: "Remove {cidr}",
    description: "Accessible label for an inbound-IP rule remove button",
  },
  "environments.ipAllowListRuleCIDR": {
    message: "CIDR block for rule {number}",
    description: "Accessible label for an existing inbound-IP rule CIDR",
  },
  "environments.ipAllowListRuleDescription": {
    message: "Description for rule {number}",
    description: "Accessible label for an existing inbound-IP rule description",
  },
  "environments.ipAllowListNewCIDR": {
    message: "New CIDR block",
    description: "Accessible label for a new inbound-IP rule CIDR",
  },
  "environments.ipAllowListNewDescription": {
    message: "New rule description",
    description: "Accessible label for a new inbound-IP rule description",
  },
  "environments.ipAllowListDescriptionPlaceholder": {
    message: "Description (optional)",
    description: "Placeholder for an inbound-IP rule description",
  },
  "environments.ipAllowListScalePlanOnly": {
    message:
      "Inbound IP rules for environments require the Scale plan or higher. Rules already set stay enforced and can be reset.",
    description:
      "Hint replacing the editable IP rules below the Scale plan (w8/m137)",
  },
  "environments.ipAllowListResetAllowAll": {
    message: "Reset to allow all",
    description:
      "Button resetting an environment's inbound IP rules to allow-all below the Scale plan (w8/m137)",
  },
  "environments.ipAllowListInvalid": {
    message: "Enter unique, valid IPv4 or IPv6 CIDR blocks.",
    description:
      "Inline validation when an environment allow list block is not a unique, valid CIDR",
  },
  "environments.ipAllowListAdd": {
    message: "Add source",
    description: "Button adding an inbound-IP CIDR rule",
  },
  "environments.resourceCountLoading": {
    message: "Counting…",
    description:
      "Environment card header while its resource lists are still loading, instead of a count",
  },
  "environments.resourceCountUnknown": {
    message: "Count unavailable",
    description:
      "Environment card header when a resource list has not answered, instead of a count",
  },
  "environments.resourcesUnavailable": {
    message:
      "Some resources couldn't load, so this environment may be incomplete or out of date.",
    description:
      "Inline alert on a Project environment card when a resource list failed to load; offers Try again",
  },
  "environments.resourcesLoading": {
    message: "Loading resources…",
    description:
      "Environment card line while its resource lists are still loading, instead of the empty message",
  },
  "environments.assignmentTitle": {
    message: "Project",
    description: "Shared create-form Project/Environment selector heading",
  },
  "environments.assignmentProject": {
    message: "Project",
    description: "Accessible label for a create-form Project selector",
  },
  "environments.assignmentProjectNone": {
    message: "No project",
    description: "Unassigned Project selector option",
  },
  "environments.assignmentEnvironment": {
    message: "Environment",
    description: "Accessible label for a create-form Environment selector",
  },
  "environments.assignmentEnvironmentNone": {
    message: "No environment",
    description: "Unassigned Environment selector option",
  },
  "environments.assignmentSelectedLoading": {
    message: "Loading…",
    description:
      "Label for a kept Project/Environment selection while its list is still loading",
  },
  "environments.assignmentSelectedUnavailable": {
    message: "Selected (name unavailable)",
    description:
      "Label for a kept Project/Environment selection whose list failed to load",
  },
  "environments.assignmentReadError": {
    message:
      "Couldn't load projects or environments. Try again; any selection you made is kept.",
    description:
      "Inline alert when the create form's Project or Environment list fails to load; the selection is kept",
  },
  "environments.assignmentHint": {
    message:
      "When creating a resource, selecting a Project filters its Environments. Choose an Environment to add the resource to that Project. Leaving No environment selected creates the resource outside any Project. If the Project has no Environment yet, create one from the Project's page first.",
    description: "Shared create-form Environment-assignment hint",
  },
  "environments.protectedPlacementAdminOnly": {
    message:
      "Only an admin can create resources in a protected environment or move them into or out of it.",
    description:
      "Why a create or move control that targets (or leaves) a protected environment is disabled for a non-admin, and the message for the same server refusal (w3/m281)",
  },
  "environments.moveLinkedEnvGroups": {
    message:
      "Cannot move service with linked environment groups. Consider creating a new service instead.",
    description:
      "Render's words for bex-api's refusal to move a service out of an environment while an env group there links it (SERVICE_MOVE_LINKED_ENV_GROUPS, w1/191)",
  },
  "environments.envGroupMoveLinkedServices": {
    message:
      "Cannot move environment group since it has linked services in this environment. Consider cloning the environment group into the environment instead.",
    description:
      "Render's words for bex-api's refusal to move an env group out of its environment while a service there links it (ENV_GROUP_MOVE_LINKED_SERVICES, w1/191)",
  },
  "environments.protectedOptionAdminOnly": {
    message: "{environment} (admins only)",
    description:
      "A protected environment in a create or move picker that a non-admin cannot choose ({environment} = its name)",
  },
  "environments.assignmentDescription": {
    message: "Add it to a project and environment once it's created.",
    description: "Shared create-form Project row description",
  },
  "environments.assignmentNoEnvironments": {
    message:
      "This project has no environments yet. Create one from the project's page first.",
    description:
      "Shared create-form note when the chosen Project has no Environment to add the resource to",
  },
  "environments.assignmentPickEnvironment": {
    message:
      "Choose an environment to add the resource to this project. With No environment selected, it is created outside any project.",
    description:
      "Shared create-form note when a Project is chosen but No environment is: only an Environment adds the resource to the Project",
  },
  "environments.assignmentEnvironmentPickProject": {
    message: "Choose a project first",
    description:
      "Shared create-form Environment select while no Project is chosen (it is disabled until one is)",
  },
  "environments.protectedDescription": {
    message: "Protected environment",
    description:
      "Line under a protected environment's section heading on the project page (Render's words, w1/m682); also the title of the Web Shell's permission block in a protected environment (w1/253)",
  },
  "environments.emptyTitle": {
    message: "{name} is empty",
    description:
      "Heading of an environment section with no services, Postgres or Key Value; {name} is the environment (Render's words, w1/m682)",
  },
  "environments.emptyBodyCreate": {
    message: "Kickstart your environment by creating a new service.",
    description:
      "An empty environment's sentence when the workspace has nothing to move into it (Render's words, w1/m682)",
  },
  "environments.emptyBodyCreateOrMove": {
    message:
      "Kickstart your environment by creating a new service or by moving an existing one.",
    description:
      "An empty environment's sentence when the workspace has resources that could move into it (Render's words, w1/m682)",
  },
  "environments.createNewService": {
    message: "Create new service",
    description:
      "An empty environment's button to the create flow with the project and environment chosen (Render's words, w1/m682)",
  },
  "environments.moveExistingServices": {
    message: "Move existing services",
    description:
      "An empty environment's button that moves existing resources into it (Render's words, w1/m682)",
  },
  "environments.noEnvGroups": {
    message: "This environment has no env groups.",
    description:
      "An environment section's Env Groups view when the environment has none (Render's words, w1/m682)",
  },
  "environments.settingsPageTitle": {
    message: "Environment settings",
    description:
      "Heading of an environment's settings page, /project/<id>/environment/<envId>/settings (Render's words, w1/m683)",
  },
  "environments.settingsNavigation": {
    message: "Environment settings sections",
    description:
      "Accessible name of the environment settings page's section navigation (w1/m683)",
  },
  "environments.settingsEdit": {
    message: "Edit",
    description:
      "Button on an environment settings card that makes its field editable (Render's words, w1/m683)",
  },
  "environments.settingsCardSave": {
    message: "Save",
    description:
      "Button that saves an environment settings card's change (Render's words, w1/m683)",
  },
  "environments.settingsUpdateError": {
    message:
      "An error occurred while updating the environment. Please try again.",
    description:
      "Inline error on an environment settings card when the save failed for a reason the server did not name (Render's words, w1/m683)",
  },
  "environments.nameCardTitle": {
    message: "Name",
    description:
      "Title of the environment settings page's Name card, and its navigation entry (Render's words, w1/m683)",
  },
  "environments.nameCardDescription": {
    message: "A unique name for your environment",
    description:
      "Description of the environment settings page's Name card (Render's words, w1/m683)",
  },
  "environments.nameFieldLabel": {
    message: "Environment name",
    description:
      "Accessible label of the Name card's field (Render's words, w1/m683)",
  },
  "environments.nameRequired": {
    message: "Environment name is required",
    description:
      "Error under the Name card's field when it is saved empty (Render's words, w1/m683)",
  },
  "environments.nameInUse": {
    message: "Name is already used by another environment in this project",
    description:
      "Error under the Name card's field when another environment of the project has the name (Render's words, w1/m683)",
  },
  "environments.permissionsCardTitle": {
    message: "Permissions",
    description:
      "Title of the environment settings page's Permissions card, and its navigation entry (Render's words, w1/m683)",
  },
  "environments.permissionsDefaultBody": {
    message:
      "By default, all team members can delete and suspend resources, move services, and manage database networking.",
    description:
      "First paragraph of the Permissions card (Render's words, w1/m683)",
  },
  "environments.permissionsProtectedBody": {
    message:
      "If marked as a {protectedEnvironment}, only admins can delete and suspend resources, move services, and manage database networking.",
    description:
      "Second paragraph of the Permissions card; {protectedEnvironment} is a link whose text is environments.permissionsProtectedLink (Render's words, w1/m683)",
  },
  "environments.permissionsProtectedLink": {
    message: "protected environment",
    description:
      "Link text inside environments.permissionsProtectedBody, to the projects and environments docs (Render's words, w1/m683)",
  },
  "environments.permissionsLegend": {
    message: "Environment permissions",
    description:
      "Accessible name of the Permissions card's Default / Protected choice (Render's words, w1/m683)",
  },
  "environments.permissionsDefault": {
    message: "Default",
    description:
      "The Permissions card's option for an unprotected environment (Render's words, w1/m683)",
  },
  "environments.permissionsDefaultHint": {
    message: "For staging and development",
    description:
      "Line under the Permissions card's Default option (Render's words, w1/m683)",
  },
  "environments.permissionsProtected": {
    message: "Protected",
    description:
      "The Permissions card's option for a protected environment (Render's words, w1/m683)",
  },
  "environments.permissionsProtectedHint": {
    message: "Best for production",
    description:
      "Line under the Permissions card's Protected option (Render's words, w1/m683)",
  },
  "environments.removeRestrictionsTitle": {
    message: "Remove restrictions",
    description:
      "Title of the dialog that confirms unprotecting an environment, or allowing its cross-environment connections again (Render's words, w1/m683)",
  },
  "environments.removeProtectionBody": {
    message:
      "Removing restrictions for the {name} environment will allow all team members to perform destructive actions. Are you sure you want to do this?",
    description:
      "Body of the dialog that confirms unprotecting an environment; {name} is the environment (Render's words, w1/m683)",
  },
  "environments.removeRestrictionsConfirm": {
    message: "Yes, remove restrictions",
    description:
      "Confirm button that unprotects an environment, or allows its cross-environment connections again (Render's words, w1/m683)",
  },
  "environments.connectionsNavLabel": {
    message: "Connections",
    description:
      "Navigation entry of the environment settings page's Cross-Environment Connections card (Render's words, w1/m683)",
  },
  "environments.connectionsCardTitle": {
    message: "Cross-Environment Connections",
    description:
      "Title of the environment settings page's connections card (Render's words, w1/m683)",
  },
  "environments.connectionsBody": {
    message:
      "Prevent private network traffic from crossing the environment boundary, while allowing traffic between services in this environment.",
    description:
      "First paragraph of the Cross-Environment Connections card (Render's words, w1/m683)",
  },
  "environments.connectionsBodyOutside": {
    message:
      "Services in this environment will not be able to communicate with bex services outside of it.",
    description:
      "Second paragraph of the Cross-Environment Connections card (Render's words, with bex for Render, w1/m683)",
  },
  "environments.connectionsLegend": {
    message: "Cross-environment connections",
    description:
      "Accessible name of the Cross-Environment Connections card's Allowed / Blocked choice (w1/m683)",
  },
  "environments.connectionsAllowed": {
    message: "Allowed",
    description:
      "The Cross-Environment Connections card's option for an environment whose private traffic may cross its boundary (Render's words, w1/m683)",
  },
  "environments.connectionsAllowedHint": {
    message: "Default for new environments",
    description:
      "Line under the Cross-Environment Connections card's Allowed option (Render's words, w1/m683)",
  },
  "environments.connectionsBlocked": {
    message: "Blocked",
    description:
      "The Cross-Environment Connections card's option for an isolated environment (Render's words, w1/m683)",
  },
  "environments.connectionsBlockedHint": {
    message: "Recommended for production environments",
    description:
      "Line under the Cross-Environment Connections card's Blocked option (Render's words, w1/m683)",
  },
  "environments.connectionsPaywall": {
    message:
      "Block cross-environment connections by upgrading to the {plan} plan.",
    description:
      "Notice on the Cross-Environment Connections card below Pro; {plan} is the Pro plan's name (Render's words, w1/m683)",
  },
  "environments.permissionsPaywall": {
    message:
      "Protected environments and team collaboration are available on the {plan} plan.",
    description:
      "Notice on the Permissions card below Pro, unless the environment is already protected; {plan} is the Pro plan's name (Render's words, w41/m3)",
  },
  "environments.upgrade": {
    message: "Upgrade",
    description:
      "Button or link that opens Render's plan page from an environment's plan gate (Render's words, w1/m683, w3/m708)",
  },
  "environments.isolateTitle": {
    message: "Restrict connections",
    description:
      "Title of the dialog that confirms blocking an environment's cross-environment connections, and its confirm button (Render's words, w1/m683)",
  },
  "environments.isolateDescription": {
    message: "Confirm you want to isolate connections for {environment}",
    description:
      "Description of the dialog that confirms blocking or allowing an environment's cross-environment connections; {environment} is <project> / <environment> (Render's words, w1/m683)",
  },
  "environments.isolateRestrictBody": {
    message:
      "Block private network traffic to and from your bex services outside this environment. This may disrupt services that rely on cross-boundary traffic.",
    description:
      "First paragraph of the dialog that confirms blocking cross-environment connections (Render's words, with bex for Render, w1/m683)",
  },
  "environments.isolateRestrictRestart": {
    message:
      "Existing open network connections will not be affected. Restart services in this environment to ensure all existing connections are closed.",
    description:
      "Second paragraph of the dialog that confirms blocking cross-environment connections (Render's words, w1/m683)",
  },
  "environments.isolateRemoveBody": {
    message:
      "Private network traffic to and from your bex services outside this environment will no longer be blocked.",
    description:
      "Body of the dialog that confirms allowing cross-environment connections again (Render's words, with bex for Render, w1/m683)",
  },
  "environments.isolateQuestion": {
    message: "Are you sure you want to do this?",
    description:
      "Last line of the dialog that confirms blocking or allowing cross-environment connections (Render's words, w1/m683)",
  },
  "environments.isolationBlockedToast": {
    message: "Cross-environment connections blocked for {name}.",
    description:
      "Toast after the section menu's toggle blocks an environment's cross-environment connections (Render's words, w1/m683)",
  },
  "environments.isolationAllowedToast": {
    message: "Cross-environment connections allowed for {name}.",
    description:
      "Toast after the section menu's toggle allows an environment's cross-environment connections again (Render's words, w1/m683)",
  },
  "environments.menuBlockConnections": {
    message: "Block cross-environment connections",
    description:
      "The environment section's ••• menu toggle that isolates the environment (Render's words, w1/m683)",
  },
  "environments.menuBlockConnectionsHint": {
    message:
      "Prevent private network traffic from crossing the environment boundary.",
    description:
      "Line under the ••• menu's Block cross-environment connections toggle (Render's words, w1/m683)",
  },
  "environments.menuUpgradeToUnlock": {
    message: "{upgrade} to unlock this feature",
    description:
      "The ••• menu's plan gate on Block cross-environment connections below Pro; {upgrade} is a link whose text is environments.upgrade (Render's words, w1/m683)",
  },
  "environments.envGroupsCardTitle": {
    message: "Environment Groups",
    description:
      "Title of the environment settings page's Environment Groups card, and its navigation entry (Render's words, w1/m683)",
  },
  "environments.envGroupsNew": {
    message: "New Env Group",
    description:
      "Button on the Environment Groups card that creates an env group in the environment (Render's words, w1/m683)",
  },
  "environments.envGroupsSearch": {
    message: "Search Environment Groups",
    description:
      "Placeholder and accessible name of the Environment Groups card's search (Render's words, w1/m683)",
  },
  "environments.envGroupsNone": {
    message: "No environment groups found",
    description:
      "The Environment Groups card when the environment has no env groups (Render's words, w1/m683)",
  },
  "environments.networkingCardTitle": {
    message: "Networking",
    description:
      "Title of the environment settings page's Networking card (inbound IP rules), and its navigation entry (Render's words, w1/m683)",
  },
  "environments.ipAllowListMoveUp": {
    message: "Move {cidr} up",
    description:
      "Accessible name of an environment IP rule's move-up button; {cidr} is the rule's CIDR block",
  },
  "environments.ipAllowListMoveDown": {
    message: "Move {cidr} down",
    description:
      "Accessible name of an environment IP rule's move-down button; {cidr} is the rule's CIDR block",
  },
  "environments.ipAllowListAllowsAll": {
    message: "Open to all source IPs",
    description:
      "The Networking card below Scale when the environment's rules are the allow-all pair",
  },
  "environments.ipAllowListSaved": {
    message: "Inbound IP rules for {name} saved.",
    description:
      "Toast after the Networking card saves an environment's inbound IP rules",
  },
  "environments.deleteCardTitle": {
    message: "Delete Environment",
    description:
      "Title of the environment settings page's delete card, and its navigation entry (Render's words, w1/m683)",
  },
  "environments.deleteCardDescription": {
    message:
      "This environment, including its services, will be permanently deleted. This action cannot be undone.",
    description:
      "Description of the Delete Environment card (Render's words, w1/m683)",
  },
  "environments.deleteLastEnvironment": {
    message:
      "This environment cannot be deleted as projects require at least one environment. Consider deleting the {project} instead.",
    description:
      "Notice on the Delete Environment card for a project's only environment; {project} is a link whose text is environments.deleteLastEnvironmentProject (Render's words, w1/m683)",
  },
  "environments.deleteLastEnvironmentProject": {
    message: "project",
    description:
      "Link text inside environments.deleteLastEnvironment, to the project's settings (Render's words, w1/m683)",
  },
  "environments.deleteButton": {
    message: "Delete environment",
    description:
      "The Delete Environment card's button, the confirmation dialog's title and its confirm button (Render's words, w1/m683)",
  },
  "environments.deleteDialogBody": {
    message:
      "This environment will be permanently deleted, along with all of its services. To keep any services, please move them out of the environment first.",
    description:
      "Body of the dialog that confirms deleting an environment (Render's words, w1/m683)",
  },
  "environments.deleteDialogEnvGroupsKept": {
    message:
      "Its environment groups are kept but become unassigned: they no longer belong to this environment or project, and stay under Environment Groups.",
    description:
      "Added to the delete dialog's body when the environment holds env groups, which bex keeps (w1/m683)",
  },
  "environments.deleteFailed": {
    message: "Couldn't delete environment. Please try again in a bit. Sorry!",
    description:
      "Error in the delete dialog when the delete failed for a reason the server did not name (Render's words, w1/m683)",
  },
  "environments.deleteLastEnvironmentRefused": {
    message:
      "Cannot delete the last environment in a project. You can still delete the entire project.",
    description:
      "Error in the delete dialog when bex-api refuses deleting a project's only environment (LAST_ENVIRONMENT), as after another tab deleted its other one (Render's words, w1/181)",
  },
  "environments.deleteDefaultSandboxGroupRefused": {
    message:
      "This environment contains the default sandbox group. Make another group the default first.",
    description:
      "Error in the delete dialog when bex-api refuses deleting an environment that contains the workspace's default sandbox group (default_sandbox_group_not_deletable; Render's words, w22/030)",
  },
  "environments.deleteCardDenied": {
    message: "Environment Deletion",
    description:
      "Title of the card that replaces Delete Environment for a member who may not delete the environment (Render's words, w1/m683)",
  },
  "environments.protectedDeleteAdminOnly": {
    message:
      "Only an admin can delete a protected environment, or one with network isolation or inbound IP rules.",
    description:
      "Why a non-Admin cannot delete an environment that is protected, isolated or has inbound IP rules (w1/m683)",
  },
  "environments.newMenuTrigger": {
    message: "New",
    description:
      "The full-width row under an environment section's resource table that opens Render's New menu (Render's words, w1/m684)",
  },
  "environments.newMenuCreateNew": {
    message: "Create new",
    description:
      "Header over the create items of an environment section's New menu (Render's words, w1/m684)",
  },
  "environments.newMenuEnvGroup": {
    message: "Env Group",
    description:
      "An environment section's New menu item that opens the New Environment Group page in that environment (Render's words, w1/m684)",
  },
  "environments.serviceLimitTitle": {
    message: "Create more services with a Pro plan",
    description:
      "Title of the paywall an environment's New row opens at the plan's services per workspace (Render's words, w1/m684)",
  },
  "environments.serviceLimitBody": {
    message: "Upgrade to create unlimited services and all Pro plan features.",
    description:
      "Body of the services-per-workspace paywall (Render's words, naming bex's Pro plan, w1/m684)",
  },
  "environments.noEnvGroupsBody": {
    message:
      "Environment groups are collections of environment variables and secret files that you can share across multiple services within {name}.",
    description:
      "Under an environment's 'This environment has no env groups.'; {name} is the environment, drawn in bold (Render's words, w1/m684)",
  },
  "environments.chooserTitle": {
    message: "Create a new {type}",
    description:
      "Heading of an environment's service-type chooser; {type} is 'Service' or the type under the pointer (Render's words, w1/m684)",
  },
  "environments.chooserTypeService": {
    message: "Service",
    description:
      "The chooser heading's {type} before the pointer is on a type (Render's words, w1/m684)",
  },
  "environments.chooserDescription": {
    message: "Select the type of service you'd like to create",
    description:
      "Line under the service-type chooser's heading (Render's words, w1/m684)",
  },
  "environments.chooserPageTitle": {
    message: "Add new service",
    description:
      "The chooser's document title, before ' / <project> / <environment>' (Render's words, w1/m684)",
  },
  "environments.chooserCard.static_site.title": {
    message: "Static Sites",
    description:
      "Title of the chooser's static_site card (Render's words, w1/m684)",
  },
  "environments.chooserCard.static_site.description": {
    message:
      "Static content served over a global CDN. Ideal for frontend, blogs, and content sites.",
    description:
      "Description on the chooser's static_site card (Render's words, w1/m684)",
  },
  "environments.chooserCard.web_service.title": {
    message: "Web Services",
    description:
      "Title of the chooser's web_service card (Render's words, w1/m684)",
  },
  "environments.chooserCard.web_service.description": {
    message:
      "Dynamic web app. Ideal for full-stack apps, API servers, and mobile backends.",
    description:
      "Description on the chooser's web_service card (Render's words, w1/m684)",
  },
  "environments.chooserCard.private_service.title": {
    message: "Private Services",
    description:
      "Title of the chooser's private_service card (Render's words, w1/m684)",
  },
  "environments.chooserCard.private_service.description": {
    message:
      "Web app hosted on a private network, accessible only from your other bex services.",
    description:
      "Description on the chooser's private_service card (Render's words, w1/m684)",
  },
  "environments.chooserCard.background_worker.title": {
    message: "Background Workers",
    description:
      "Title of the chooser's background_worker card (Render's words, w1/m684)",
  },
  "environments.chooserCard.background_worker.description": {
    message:
      "Long-lived services that process async tasks, usually from a job queue.",
    description:
      "Description on the chooser's background_worker card (Render's words, w1/m684)",
  },
  "environments.chooserCard.background_worker.link": {
    message: "New Worker",
    description:
      "Link on the chooser's background_worker card, apart from the create page's heading (Render's words, w1/183)",
  },
  "environments.chooserCard.background_worker.type": {
    message: "Worker",
    description:
      "The chooser heading's {type} with the pointer on the background_worker card: its link's words after 'New' (Render's words, w1/183)",
  },
  "environments.chooserCard.cron_job.title": {
    message: "Cron Jobs",
    description:
      "Title of the chooser's cron_job card (Render's words, w1/m684)",
  },
  "environments.chooserCard.cron_job.description": {
    message: "Short-lived tasks that run on a periodic schedule.",
    description:
      "Description on the chooser's cron_job card (Render's words, w1/m684)",
  },
  "environments.chooserCard.postgres.title": {
    message: "Postgres",
    description:
      "Title of the chooser's postgres card (Render's words, w1/m684)",
  },
  "environments.chooserCard.postgres.description": {
    message:
      "Relational data storage. Supports point-in-time recovery, read replicas, and high availability.",
    description:
      "Description on the chooser's postgres card (Render's words, w1/m684)",
  },
  "environments.chooserCard.keyvalue.title": {
    message: "Key Value",
    description:
      "Title of the chooser's keyvalue card (Render's words, w1/m684)",
  },
  "environments.chooserCard.keyvalue.description": {
    message:
      "Managed Redis®-compatible storage. Ideal for use as a shared cache, message broker, or job queue.",
    description:
      "Description on the chooser's keyvalue card (Render's words, w1/m684)",
  },
  "environments.chooserCard.keyvalue.link": {
    message: "New Key Value Instance",
    description:
      "Link on the chooser's keyvalue card, apart from the create page's heading (Render's words, w1/183)",
  },
  "environments.chooserCard.keyvalue.type": {
    message: "Key Value Instance",
    description:
      "The chooser heading's {type} with the pointer on the keyvalue card: its link's words after 'New' (Render's words, w1/183)",
  },
  "environments.chooserCard.sandbox-group.title": {
    message: "Sandbox Group",
    description:
      "Title of the chooser's sandbox-group card (Render's words, w1/m684)",
  },
  "environments.chooserCard.sandbox-group.description": {
    message:
      "Isolated, ephemeral compute environments for running untrusted code.",
    description:
      "Description on the chooser's sandbox-group card (Render's words, w1/m684)",
  },
  "environments.movedServiceUngrouped": {
    message: "Moved {name} to be ungrouped.",
    description: "Toast after one resource left an unknown project (Render's words, w2/m814)",
  },
  "environments.movedServicesUngrouped_one": {
    message: "Moved {count} service to be ungrouped.",
    description: "Toast after one resource left an unknown project in bulk (Render's words, w2/m814)",
  },
  "environments.movedServicesUngrouped_other": {
    message: "Moved {count} services to be ungrouped.",
    description: "Toast after several resources left an unknown project in bulk (Render's words, w2/m814)",
  },
  "environments.movedServiceIntoNewProject": {
    message: "Moved {name} into a new project, {project}.",
    description: "Toast after one resource moved into an inline-created project (Render's words, w2/m814)",
  },
  "environments.movedServicesIntoNewProject_one": {
    message: "Moved {count} service into a new project, {project}.",
    description: "Toast after one resource moved into an inline-created project in bulk (Render's words, w2/m814)",
  },
  "environments.movedServicesIntoNewProject_other": {
    message: "Moved {count} services into a new project, {project}.",
    description: "Toast after several resources moved into an inline-created project in bulk (Render's words, w2/m814)",
  },
  "environments.movedServiceIntoNewEnvironment": {
    message: "Moved {name} into a new environment, {environment}.",
    description: "Toast after one resource moved into an inline-created environment (Render's words, w2/m814)",
  },
  "environments.movedServicesIntoNewEnvironment_one": {
    message: "Moved {count} service into a new environment, {environment}.",
    description: "Toast after one resource moved into an inline-created environment in bulk (Render's words, w2/m814)",
  },
  "environments.movedServicesIntoNewEnvironment_other": {
    message: "Moved {count} services into a new environment, {environment}.",
    description: "Toast after several resources moved into an inline-created environment in bulk (Render's words, w2/m814)",
  },
};

export default enEnvironments;
