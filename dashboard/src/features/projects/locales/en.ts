import type { TranslationEntry } from "@/i18n";

const enProjects: Record<string, TranslationEntry> = {
  "projects.overviewTitle": {
    message: "Overview",
    description: "Page title of the Overview page (workspace homepage)",
  },
  "projects.projectsHeading": {
    message: "Projects",
    description: "Section heading above the Overview page's project grid",
  },
  "projects.ungroupedHeading": {
    message: "Ungrouped Resources",
    description:
      "Section heading above the Overview page's ungrouped resource table",
  },
  "projects.allResourcesHeading": {
    message: "All resources",
    description:
      "Heading above a project page's full resource table, below the environments section",
  },
  "projects.filterTypeLabel": {
    message: "Resource type",
    description: "Accessible label for project environment type filters",
  },
  "projects.filterAll": {
    message: "All",
    description: "All project environment resource types",
  },
  "projects.filterServices": {
    message: "Services",
    description: "Service resource filter",
  },
  "projects.filterDatabases": {
    message: "Databases",
    description: "Database resource filter",
  },
  "projects.filterKeyValues": {
    message: "Key Values",
    description: "Key-value resource filter",
  },
  "projects.filterEnvGroups": {
    message: "Env Groups",
    description: "Environment-group resource filter",
  },
  "projects.searchLabel": {
    message: "Search resources in {environment}",
    description: "Accessible project environment resource-search label",
  },
  "projects.searchPlaceholder": {
    message: "Search resources in {environment}",
    description: "Project environment resource-search placeholder",
  },
  "projects.noMatchesTitle": {
    message: "No matching resources",
    description: "Project environment filtered no-results title",
  },
  "projects.noMatchesBody": {
    message: "Try a different search or resource type.",
    description: "Project environment filtered no-results body",
  },
  "projects.eyebrow": {
    message: "Project",
    description: "Small uppercase label above a project page's name heading",
  },
  "projects.cardEmpty": {
    message: "No resources yet",
    description: "Project card status line when the project has no resources",
  },
  "projects.cardHealthy": {
    message: "All resources running",
    description: "Project card status line when every resource is healthy",
  },
  "projects.cardInProgress_one": {
    message: "{count} resource in progress",
    description:
      "Project card status line when resources are provisioning or deploying without a failure (singular)",
  },
  "projects.cardInProgress_other": {
    message: "{count} resources in progress",
    description:
      "Project card status line when resources are provisioning or deploying without a failure (plural)",
  },
  "projects.cardUnhealthy_one": {
    message: "{count} resource needs attention",
    description: "Project card status line when one resource is unhealthy",
  },
  "projects.cardUnhealthy_other": {
    message: "{count} resources need attention",
    description:
      "Project card status line when more than one resource is unhealthy",
  },
  "projects.newProjectCard": {
    message: "Create new project",
    description:
      'The dashed "+ create project" tile at the end of the project grid',
  },
  "projects.errorTitle": {
    message: "Couldn't load resources",
    description: "Error state heading on the unified Projects page",
  },
  "projects.errorBody": {
    message: "Something went wrong loading your resources. Try again shortly.",
    description: "Error state body on the unified Projects page",
  },
  "projects.emptyTitle": {
    message: "No resources yet",
    description: "Empty state heading on the unified Projects page",
  },
  "projects.emptyBody": {
    message: "Create a service, database, or key value store to get started.",
    description: "Empty state body on the unified Projects page",
  },
  "projects.emptyCreateService": {
    message: "Create a service",
    description: "Primary action of the empty Projects page (ADR075 D1)",
  },
  "projects.newButton": {
    message: "New",
    description: "Button that opens the new-resource menu",
  },
  "projects.newDatabase": {
    message: "New Database",
    description: "New-resource menu item that opens the database create dialog",
  },
  "projects.newKeyValue": {
    message: "New Key Value",
    description: "New-resource menu item that starts the key value create form",
  },
  "projects.colServiceName": {
    message: "Service Name",
    description:
      "Merged resource table primary column header (Render's ServicesTable, w3/m721)",
  },
  "projects.blueprintBadge": {
    message: "Blueprint",
    description:
      "Inline badge beside Service Name when the resource is managed by a Blueprint (w3/m721)",
  },
  "projects.blueprintManagedTooltip": {
    message: "Managed by a Blueprint",
    description:
      "Tooltip for the Blueprint badge beside a Blueprint-managed resource's name (w3/m721)",
  },
  "projects.rowActionMetrics": {
    message: "Metrics",
    description:
      "Resource row menu item linking to the resource's Metrics page (w3/m721)",
  },
  "projects.rowActionSettings": {
    message: "Settings",
    description:
      "Resource row menu item linking to the resource's Settings page (w3/m721)",
  },
  "projects.rowActionSuspend": {
    message: "Suspend",
    description: "Resource row menu item that suspends the resource (w3/m721)",
  },
  "projects.rowActionResume": {
    message: "Resume",
    description: "Resource row menu item that resumes the resource (w3/m721)",
  },
  "projects.colType": {
    message: "Type",
    description: "Merged resource table column header",
  },
  "projects.colStatus": {
    message: "Status",
    description: "Merged resource table column header",
  },
  "projects.colRuntime": {
    message: "Runtime",
    description:
      "Authoritative runtime/product column in a Project resource table",
  },
  "projects.colRegion": {
    message: "Region",
    description:
      "Explicit installation placement column in a Project resource table",
  },
  "projects.colUpdated": {
    message: "Updated",
    description:
      "Authoritative resource update-time column in a Project resource table",
  },
  "projects.colActions": {
    message: "Actions",
    description: "Merged resource table column header (screen-reader only)",
  },
  "projects.typeService": {
    message: "Service",
    description: "Type badge for a service row in the merged resource table",
  },
  "projects.typeDatabase": {
    message: "Database",
    description: "Type badge for a database row in the merged resource table",
  },
  "projects.typeKeyValue": {
    message: "Key Value",
    description: "Type badge for a key value row in the merged resource table",
  },
  "projects.typeEnvGroup": {
    message: "Env Group",
    description: "Type badge for an environment-group row",
  },
  "projects.metadataNotApplicable": {
    message: "Not applicable",
    description:
      "Accessible label for a status, runtime or region cell on an environment group row, which has none of them (w4/549)",
  },
  "projects.metadataUnavailable": {
    message: "Not available",
    description:
      "Accessible label for an unavailable runtime, region, status, or timestamp",
  },
  "projects.selectAllVisible": {
    message: "Select all visible resources",
    description: "Accessible label for the Project table header checkbox",
  },
  "projects.selectResource": {
    message: "Select {name}",
    description: "Accessible label for one Project resource row checkbox",
  },
  "projects.selectedCount": {
    message: "Selected: {count}",
    description: "Bulk action toolbar selection count",
  },
  "projects.moveSelected": {
    message: "Move",
    description:
      "Bulk action that moves selected resources to another Environment",
  },
  "projects.bulkResume": {
    message: "Resume",
    description:
      "Selection toolbar action that resumes every selected suspended resource (Render's bulk Resume, w4/m550)",
  },
  "projects.bulkSuspend": {
    message: "Suspend",
    description:
      "Selection toolbar action that suspends every selected running resource (Render's bulk Suspend, w4/m550)",
  },
  "projects.bulkSuspendTitle": {
    message: "Suspend services",
    description: "Title of the bulk Suspend dialog",
  },
  "projects.bulkSuspendBody": {
    message:
      "The following services will be suspended and stop working immediately. This action can be undone by resuming the services.",
    description:
      "Body of the bulk Suspend dialog, above the list of resources it suspends",
  },
  "projects.bulkSuspendConfirm": {
    message: "Suspend services",
    description: "Confirm button of the bulk Suspend dialog",
  },
  "projects.bulkResumeTitle": {
    message: "Resume services",
    description: "Title of the bulk Resume dialog",
  },
  "projects.bulkResumeBody": {
    message: "The following services will be resumed:",
    description:
      "Body of the bulk Resume dialog, above the list of resources it resumes",
  },
  "projects.bulkResumeConfirm": {
    message: "Resume services",
    description: "Confirm button of the bulk Resume dialog",
  },
  "projects.bulkRetry": {
    message: "Retry",
    description:
      "Button on a bulk Suspend/Resume row whose call failed; runs that row again",
  },
  "projects.bulkRetryRow": {
    message: "Retry {name}",
    description:
      "Accessible label of a row's Retry button ({name} = the resource)",
  },
  "projects.bulkRowSuspending": {
    message: "Suspending",
    description:
      "Screen-reader state of a bulk Suspend row whose call is in flight",
  },
  "projects.bulkRowSuspended": {
    message: "Suspended",
    description: "Screen-reader state of a bulk Suspend row that succeeded",
  },
  "projects.bulkRowResuming": {
    message: "Resuming",
    description:
      "Screen-reader state of a bulk Resume row whose call is in flight",
  },
  "projects.bulkRowResumed": {
    message: "Resumed",
    description: "Screen-reader state of a bulk Resume row that succeeded",
  },
  "projects.bulkRowError": {
    message: "The request failed. Try again.",
    description:
      "Fallback reason on a bulk Suspend/Resume row whose call failed without a server reason",
  },
  "projects.newProjectButton": {
    message: "New Project",
    description: "Button that opens the new-project dialog",
  },
  "projects.createTitle": {
    message: "New Project",
    description: "New-project dialog title",
  },
  "projects.createDescription": {
    message:
      "Group services, databases, and key value stores together. Every project starts with an environment.",
    description: "New-project dialog description",
  },
  "projects.fieldName": {
    message: "Name",
    description: "New-project dialog name field label",
  },
  "projects.fieldFirstEnvironment": {
    message: "First environment name",
    description:
      "New-project dialog: name of the environment created with the project (w4/m264, Render parity)",
  },
  "projects.fieldNamePlaceholder": {
    message: "my-project",
    description: "New-project dialog name field placeholder",
  },
  "projects.createCancel": {
    message: "Cancel",
    description: "New-project dialog cancel button",
  },
  "projects.createSubmit": {
    message: "Create Project",
    description: "New-project dialog submit button",
  },
  "projects.createSuccess": {
    message: 'Project "{name}" created.',
    description: "Toast shown after a project is created",
  },
  "projects.createError": {
    message: 'Failed to create project "{name}".',
    description: "Toast shown when creating a project fails",
  },
  "projects.editNameButton": {
    message: "Edit",
    description:
      "Accessible label for the project page's inline pencil-edit button, and the Settings page's Project Name \"Edit\" button",
  },
  "projects.renameFieldLabel": {
    message: "Project name",
    description:
      'Accessible/visible label for the project rename field, on both the overview dialog and the Settings card. Deliberately more specific than projects.fieldName\'s bare "Name": these controls are identified by value alone otherwise (w4/134)',
  },
  "projects.renameTitle": {
    message: "Rename project",
    description: "Rename-project dialog title",
  },
  "projects.renameSubmit": {
    message: "Save",
    description: "Rename-project dialog submit button",
  },
  "projects.renameSuccess": {
    message: 'Project renamed to "{name}".',
    description: "Toast shown after a project is renamed",
  },
  "projects.renameRefreshFailed": {
    message:
      'Project renamed to "{name}", but this page couldn\'t refresh. Try again or reload to see the saved name.',
    description:
      "Warning after the rename saved but re-reading the project failed; the rename must not be retried or reported as failed (w4/m186)",
  },
  "projects.renameError": {
    message: 'Failed to rename project to "{name}".',
    description: "Toast shown when renaming a project fails",
  },
  "projects.settingsTitle": {
    message: "Project settings",
    description: "Project settings page heading",
  },
  "projects.nameCardTitle": {
    message: "Project Name",
    description: "Project settings page's name card title",
  },
  "projects.nameCardDescription": {
    message: "A unique name for your project",
    description: "Project settings page's name card description",
  },
  "projects.deleteCardTitle": {
    message: "Delete Project",
    description: "Project settings page's danger-zone card title",
  },
  "projects.deleteCardDescription": {
    message:
      "Its environments and all of their services, databases, key value stores, and non-default sandbox groups are deleted with it. Its environment groups become unassigned. This action cannot be undone.",
    description: "Project settings page's danger-zone card description",
  },
  "projects.deleteCardButton": {
    message: "Delete Project",
    description:
      "Project settings page's danger-zone card button, and the delete-confirmation dialog's confirm button",
  },
  "projects.deleteConfirmTitle": {
    message: 'Delete project "{name}"?',
    description: "Delete-project confirmation dialog title",
  },
  "projects.deleteConfirmBody": {
    message:
      "Its environments, their configuration, and any non-default sandbox groups in them are deleted. Its environment groups become unassigned, not deleted.",
    description: "Delete-project confirmation dialog body",
  },
  "projects.deleteConfirmBodyResources": {
    message:
      "Deleting this project deletes all of its environments and their services, databases, and key value stores: {resources}, plus any non-default sandbox groups in them. Its environment groups become unassigned, not deleted. This action cannot be undone.",
    description:
      "Delete-project confirmation body naming every service, database and key value store it deletes, as the environment delete does (w4/m264, w6/m290, w4/542, w22/044)",
  },
  "projects.deleteSuccess": {
    message: 'Project "{name}" deleted.',
    description: "Toast shown after a project is deleted",
  },
  "projects.deleteError": {
    message: 'Failed to delete project "{name}".',
    description: "Toast shown when deleting a project fails",
  },
  "projects.deleteDefaultSandboxGroupRefused": {
    message:
      "This project contains the default sandbox group. Make another group the default first.",
    description:
      "Toast shown when bex-api refuses deleting a project one of whose environments contains the workspace's default sandbox group (default_sandbox_group_not_deletable; Render's words, w22/030)",
  },
  "projects.moveToProject": {
    message: "Move",
    description:
      "Row menu submenu that moves a resource into one of a project's environments, or out of its project (Render's Move, w1/m764)",
  },
  "projects.moveMenuProjects": {
    message: "Projects",
    description:
      "Heading over the projects in a row menu's Move (Render's words, w1/m764)",
  },
  "projects.moveMenuEnvironments": {
    message: "Environments",
    description:
      "Heading over a project's environments in a row menu's Move (Render's words, w1/m764)",
  },
  "projects.moveMenuNoEnvironments": {
    message: "No environments",
    description:
      "A project with no environment to move a resource into, in a row menu's Move",
  },
  "projects.moveMenuLoading": {
    message: "Loading projects…",
    description:
      "A row menu's Move while the workspace's projects and environments load",
  },
  "projects.moveMenuUnavailable": {
    message: "Couldn't load projects.",
    description:
      "A row menu's Move when the workspace's projects and environments could not be read; a Try again item follows",
  },
  "projects.editProjectName": {
    message: "Edit project name",
    description:
      "Screen-reader text of the project page's name link, which opens Project Settings with the Name card editing (Render's words, w1/m682)",
  },
  "projects.addEnvironment": {
    message: "Add environment",
    description:
      "The project page header's button and the card under a project's only environment that open the new-environment dialog (Render's words, w1/m682)",
  },
  "projects.environmentLimitTitle": {
    message: "Get more environments with {plan}",
    description:
      "Title of the paywall Add environment opens at the plan's environments per project; {plan} is the plan name (Render's words, w1/m682)",
  },
  "projects.environmentLimitBody": {
    message:
      "Upgrade to get unlimited environments and all {plan} plan features.",
    description:
      "Body of the environments-per-project paywall; {plan} is the plan name (Render's words, w1/m682)",
  },
  "projects.moveMenuNoProject": {
    message: "No project",
    description: "Fallback workspace label in OverflowMove when the workspace name is unknown (Render's words, w2/m814)",
  },
  "projects.createNewProject": {
    message: "Create new project",
    description: "Action in OverflowMove Step 1 to create a new project and move selected resource(s) into it (Render's words, w2/m814)",
  },
  "projects.createNewEnvironment": {
    message: "Create new environment",
    description: "Action in OverflowMove Step 2 to create a new environment and move selected resource(s) into it (Render's words, w2/m814)",
  },
  "projects.projectLimitReached": {
    message: "Project limit reached",
    description: "Disabled label replacing Create new project in OverflowMove when the workspace is at its plan's project cap (Render's words, w2/m814)",
  },
  "projects.projectLimitDescription": {
    message: "Your current plan is limited to {limit} projects. Upgrade to create more.",
    description: "Plan-limit guidance under Project limit reached in OverflowMove (Render's words, w2/m814)",
  },
  "projects.environmentLimitReached": {
    message: "Environment limit reached",
    description: "Disabled label replacing Create new environment in OverflowMove when the project is at its plan's environment cap (Render's words, w2/m814)",
  },
  "projects.environmentLimitDescription": {
    message: "Your current plan is limited to {limit} environments. Upgrade to create more.",
    description: "Plan-limit guidance under Environment limit reached in OverflowMove (Render's words, w2/m814)",
  },
  "projects.moveService_one": {
    message: "Move service",
    description: "Primary confirm button in OverflowMove and protected Build Source confirmation for one resource (Render's words, w2/m814)",
  },
  "projects.moveService_other": {
    message: "Move {count} services",
    description: "Primary confirm button in OverflowMove and protected Build Source confirmation for multiple resources (Render's words, w2/m814)",
  },
  "projects.buildSourceProtectedMoveTitle": {
    message: "Move to protected environment",
    description: "Title of confirmation dialog before moving a Build-Source-linked service into a protected environment (w2/m814)",
  },
  "projects.buildSourceProtectedMoveDescription_one": {
    message: "The following service will be moved to the {environment} protected environment.",
    description: "Description of confirmation dialog for one Build-Source-linked service entering a protected environment (Render's words, w2/m814)",
  },
  "projects.buildSourceProtectedMoveDescription_other": {
    message: "The following services will be moved to the {environment} protected environment.",
    description: "Description of confirmation dialog for multiple Build-Source-linked services entering a protected environment (Render's words, w2/m814)",
  },
  "projects.buildSourceProtectedMoveWarning_one": {
    message: "This service can’t be fully protected because it’s using a Build Source.",
    description: "Warning callout in confirmation dialog for one Build-Source-linked service entering a protected environment (Render's words, w2/m814)",
  },
  "projects.buildSourceProtectedMoveWarning_other": {
    message: "These services can’t be fully protected because they’re using a Build Source.",
    description: "Warning callout in confirmation dialog for multiple Build-Source-linked services entering a protected environment (Render's words, w2/m814)",
  },
};

export default enProjects;
