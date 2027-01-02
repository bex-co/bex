import type { TranslationEntry } from "@/i18n";

const enBuildSources: Record<string, TranslationEntry> = {
  "buildSources.pageTitle": {
    message: "Build Sources",
    description: "Title of the Build Sources list page",
  },
  "buildSources.pageDescription": {
    message:
      "Build once from a Git repository or Docker image and deploy the artifact across multiple services.",
    description: "Subtitle of the Build Sources list page",
  },
  "buildSources.resourceType": {
    message: "Build Source",
    description: "Singular resource type label shown in global search results",
  },
  "buildSources.newButton": {
    message: "New Build Source",
    description: "Primary CTA button to create a new Build Source",
  },
  "buildSources.backToList": {
    message: "Back to Build Sources",
    description: "Back button label returning to /build-sources",
  },
  "buildSources.viewAll": {
    message: "View all",
    description:
      "Link from Project Overview Build Sources section to /build-sources",
  },
  "buildSources.viewBuildSources": {
    message: "View Build Sources",
    description: "Button in partial-link alert navigating to /build-sources",
  },
  "buildSources.emptyTitle": {
    message: "No build sources yet",
    description: "Empty state heading when the workspace has no build sources",
  },
  "buildSources.emptyDescription": {
    message:
      "Create a build source to share a single Git build or Docker image across web services, private services, workers, and cron jobs.",
    description: "Empty state explanation on /build-sources",
  },
  "buildSources.refreshError": {
    message: "Couldn't refresh build sources. Showing cached results.",
    description:
      "Inline error banner when a background refresh fails over cached rows",
  },
  "buildSources.searchPlaceholder": {
    message: "Search by name, repository, image, or project…",
    description: "Placeholder for the /build-sources search input",
  },
  "buildSources.searchLabel": {
    message: "Search build sources",
    description: "Accessible label for the /build-sources search input",
  },
  "buildSources.resetFilters": {
    message: "Reset filters",
    description:
      "Button to clear active search and kind filters on /build-sources",
  },
  "buildSources.filterKindLabel": {
    message: "Filter by source kind",
    description: "Accessible label for the source-kind filter button group",
  },
  "buildSources.filterAll": {
    message: "All",
    description:
      "Filter button showing both Git and Docker image build sources",
  },
  "buildSources.kindGit": {
    message: "Git",
    description:
      "Source kind badge and filter label for Git-backed build sources",
  },
  "buildSources.kindImage": {
    message: "Docker image",
    description:
      "Source kind badge and filter label for Docker-image-backed build sources",
  },
  "buildSources.noMatchesTitle": {
    message: "No matching build sources",
    description:
      "Heading when search or kind filter matches zero build sources",
  },
  "buildSources.noMatchesDescription": {
    message:
      "Try adjusting your search query or clearing the source-kind filter.",
    description:
      "Body copy when search or kind filter matches zero build sources",
  },
  "buildSources.colName": {
    message: "Name",
    description: "Table column header for Build Source name",
  },
  "buildSources.colSource": {
    message: "Source",
    description: "Table column header for Git repo/branch or Docker image",
  },
  "buildSources.colLinkedServices": {
    message: "Linked Services",
    description: "Table column header for linked service count",
  },
  "buildSources.colProject": {
    message: "Project",
    description: "Table column header for optional project scope",
  },
  "buildSources.colUpdated": {
    message: "Updated",
    description: "Table column header for last updated timestamp",
  },
  "buildSources.copyId": {
    message: "Copy build source ID",
    description: "Accessible label for copying a bds- ID",
  },
  "buildSources.copied": {
    message: "Copied",
    description: "Copy button confirmation tooltip",
  },
  "buildSources.copyError": {
    message: "Couldn't copy",
    description: "Copy button failure tooltip",
  },
  "buildSources.linkedServicesCount_one": {
    message: "{count} service",
    description: "Singular count of services linked to a build source",
  },
  "buildSources.linkedServicesCount_other": {
    message: "{count} services",
    description: "Plural count of services linked to a build source",
  },
  "buildSources.workspaceScope": {
    message: "Workspace",
    description:
      "Label when a build source is workspace-wide (not scoped to a project)",
  },
  "buildSources.createTitle": {
    message: "New Build Source",
    description: "Page heading of /build-sources/new",
  },
  "buildSources.createDescription": {
    message:
      "Configure a shared Git repository build or Docker image that multiple services can deploy from.",
    description: "Subtitle of /build-sources/new",
  },
  "buildSources.createSubmit": {
    message: "Create Build Source",
    description: "Submit button label on /build-sources/new",
  },
  "buildSources.createSuccess": {
    message: 'Created build source "{name}"',
    description: "Toast shown after creating a Build Source",
  },
  "buildSources.createError": {
    message: "Couldn't create build source. Please try again.",
    description: "Fallback error toast when createBuildSource fails",
  },
  "buildSources.updateSuccess": {
    message: 'Updated build source "{name}"',
    description: "Toast shown after updating a Build Source",
  },
  "buildSources.updateError": {
    message: "Couldn't update build source. Please try again.",
    description: "Fallback error toast when updateBuildSource fails",
  },
  "buildSources.deleteSuccess": {
    message: 'Deleted build source "{name}"',
    description: "Toast shown after deleting a Build Source",
  },
  "buildSources.deleteError": {
    message: "Couldn't delete build source. Please try again.",
    description: "Fallback error toast when deleteBuildSource fails",
  },
  "buildSources.triggerBuildError": {
    message: "Couldn't trigger build. Please try again.",
    description: "Fallback error toast when triggerBuild fails",
  },
  "buildSources.createPermissionDenied": {
    message:
      "You need Developer or Admin permissions in this workspace to create a build source.",
    description:
      "Read-only notice shown on /build-sources/new when can_create is false",
  },
  "buildSources.createBlockedSource": {
    message: "Choose a Git repository or Docker image to continue.",
    description: "Action bar hint while no source is selected",
  },
  "buildSources.partiallyLinkedTitle": {
    message: "Build source created with partial service links",
    description:
      "Alert heading when createBuildSource returns 409 BUILD_SOURCE_PARTIALLY_LINKED",
  },
  "buildSources.partiallyLinkedDescription": {
    message:
      "Build source {id} was created, but not all selected services could be linked.",
    description:
      "Alert summary naming the newly created bds- ID on partial link conflict",
  },
  "buildSources.partiallyLinkedSucceeded": {
    message: "Linked: {services}",
    description:
      "List of services that were successfully linked before the conflict",
  },
  "buildSources.partiallyLinkedFailed": {
    message: "Failed to link: {service}",
    description: "The service whose link failed during create",
  },
  "buildSources.fieldSource": {
    message: "Source",
    description: "Create form label for Git repository vs Docker image picker",
  },
  "buildSources.fieldSourceDescription": {
    message:
      "Choose a connected GitHub repository, a public Git URL, or an existing Docker image.",
    description: "Help text for the source picker row on /build-sources/new",
  },
  "buildSources.fieldName": {
    message: "Name",
    description: "Create form label for Build Source name",
  },
  "buildSources.fieldNameDescription": {
    message: "Unique name within this workspace.",
    description: "Help text for Build Source name",
  },
  "buildSources.fieldNamePlaceholder": {
    message: "my-shared-api",
    description: "Placeholder for Build Source name input",
  },
  "buildSources.errorNameTaken": {
    message: 'A build source named "{name}" already exists in this workspace.',
    description: "Inline error when BUILD_SOURCE_NAME_TAKEN is returned",
  },
  "buildSources.errorNameRequired": {
    message: "Name is required",
    description:
      "New Build Source: under an empty Name once the create button was pressed, in Render's words",
  },
  "buildSources.errorBuildCommandRequired": {
    message: "Build command is required",
    description:
      "New Build Source: under an empty Build Command once the create button was pressed, in Render's words",
  },
  "buildSources.fieldProject": {
    message: "Project",
    description: "Create form label for optional Project scope",
  },
  "buildSources.fieldProjectDescription": {
    message: "Optionally scope this build source to a single project.",
    description: "Help text for optional Project selector",
  },
  "buildSources.fieldProjectNone": {
    message: "None (workspace-wide)",
    description: "Option leaving the build source unscoped at workspace level",
  },
  "buildSources.fieldRuntime": {
    message: "Runtime",
    description: "Create form label for Git build source runtime",
  },
  "buildSources.fieldRuntimeDescription": {
    message: "Choose a native runtime or Docker.",
    description: "Help text for Git build source runtime selector",
  },
  "buildSources.fieldBranch": {
    message: "Branch",
    description: "Create form label for Git branch",
  },
  "buildSources.fieldBranchDescription": {
    message:
      "The Git branch to build from. Defaults to the repository default branch.",
    description: "Help text for Git branch input",
  },
  "buildSources.fieldGitRegistryDescription": {
    message:
      "Optional credential for pulling private base images during Docker builds.",
    description:
      "Help text for registry credential on Docker Git build sources",
  },
  "buildSources.fieldEnvGroups": {
    message: "Build-time Environment Groups",
    description:
      "Label for selecting workspace env groups in build-time environment",
  },
  "buildSources.fieldEnvGroupsDescription": {
    message:
      "Link workspace-level environment groups into build time. Environment-scoped groups are not eligible.",
    description: "Help text for build-time env group checkboxes",
  },
  "buildSources.fieldEnvGroupsEmpty": {
    message: "No workspace-level environment groups available.",
    description: "Empty message when no workspace-level env groups exist",
  },
  "buildSources.linkServicesTitle": {
    message: "Link existing services",
    description: "Section heading for optional initial serviceIds linking",
  },
  "buildSources.linkServicesDescription": {
    message:
      "Optionally link existing web services, private services, background workers, or cron jobs. Static sites cannot use build sources.",
    description: "Section description for optional initial serviceIds linking",
  },
  "buildSources.linkServicesEmpty": {
    message: "No linkable services in this workspace yet.",
    description: "Empty message when workspace has no linkable services",
  },
  "buildSources.projectSectionTitle": {
    message: "Build Sources",
    description: "Heading of the Build Sources section on Project Overview",
  },
  "buildSources.projectLoadError": {
    message: "Couldn't load build sources for this project.",
    description: "Error text inside Project Overview Build Sources section",
  },
  "buildSources.projectEmptyDescription": {
    message: "No build sources are scoped to this project yet.",
    description:
      "Empty state text inside Project Overview Build Sources section",
  },
  "buildSources.viewBuildSource": {
    message: "Open Build Source",
    description:
      "Button navigating to a newly created Build Source detail page",
  },
  "buildSources.detailTabsLabel": {
    message: "Build source sections",
    description: "Accessible label for the Build Source detail tab navigation",
  },
  "buildSources.tabBuilds": {
    message: "Builds",
    description: "Tab label for Build Source build history",
  },
  "buildSources.tabServices": {
    message: "Services",
    description: "Tab label for Build Source linked services",
  },
  "buildSources.tabEnvironment": {
    message: "Environment",
    description: "Tab label for Build Source build-time environment",
  },
  "buildSources.tabSettings": {
    message: "Settings",
    description: "Tab label for Build Source settings and danger zone",
  },
  "buildSources.triggerResultSkippedTitle_one": {
    message: "{count} linked service skipped",
    description:
      "Singular alert heading when triggerBuild returns skippedServices",
  },
  "buildSources.triggerResultSkippedTitle_other": {
    message: "{count} linked services skipped",
    description:
      "Plural alert heading when triggerBuild returns skippedServices",
  },
  "buildSources.skippedReasonSuspended": {
    message: "Suspended",
    description:
      "Badge label when a service was skipped because it is suspended",
  },
  "buildSources.buildStatusSucceeded": {
    message: "Succeeded",
    description: "Build status badge for succeeded builds",
  },
  "buildSources.buildStatusFailed": {
    message: "Failed",
    description: "Build status badge for failed builds",
  },
  "buildSources.buildStatusCanceled": {
    message: "Canceled",
    description: "Build status badge for canceled builds",
  },
  "buildSources.buildStatusInProgress": {
    message: "Building",
    description: "Build status badge for in-progress builds",
  },
  "buildSources.buildStatusCreated": {
    message: "Queued",
    description: "Build status badge for newly queued builds",
  },
  "buildSources.buildStatusUnknown": {
    message: "Unknown",
    description: "Fallback build status badge",
  },
  "buildSources.buildsEmptyTitle": {
    message: "No builds yet",
    description: "Empty state heading on the Builds tab",
  },
  "buildSources.buildsEmptyGitDescription": {
    message:
      "Trigger a build manually or push to the tracked branch to create your first build artifact.",
    description: "Empty state description on Builds tab for Git build sources",
  },
  "buildSources.buildsEmptyImageDescription": {
    message:
      "Docker image build sources record image revisions when linked services deploy.",
    description:
      "Empty state description on Builds tab for image build sources",
  },
  "buildSources.buildsRefreshError": {
    message: "Couldn't refresh builds. Showing cached results.",
    description:
      "Inline error banner when polling builds fails over cached rows",
  },
  "buildSources.buildsLoadMore": {
    message: "Load more builds",
    description: "Pagination button loading older builds",
  },
  "buildSources.colBuildId": {
    message: "Build ID",
    description: "Table header for build ID column",
  },
  "buildSources.colStatus": {
    message: "Status",
    description: "Table header for build status column",
  },
  "buildSources.colArtifact": {
    message: "Commit / Image",
    description: "Table header for commit SHA or image digest column",
  },
  "buildSources.colDuration": {
    message: "Duration",
    description: "Table header for build duration column",
  },
  "buildSources.colDeploys": {
    message: "Deploys",
    description: "Table header for fan-out deploys count column",
  },
  "buildSources.colStarted": {
    message: "Started",
    description: "Table header for build start timestamp column",
  },
  "buildSources.buildDeploysCount_one": {
    message: "{count} deploy",
    description: "Singular badge count of fan-out deploys on a build",
  },
  "buildSources.buildDeploysCount_other": {
    message: "{count} deploys",
    description: "Plural badge count of fan-out deploys on a build",
  },
  "buildSources.buildSkippedCount_one": {
    message: "{count} skipped",
    description: "Singular badge count of skipped services on a build",
  },
  "buildSources.buildSkippedCount_other": {
    message: "{count} skipped",
    description: "Plural badge count of skipped services on a build",
  },
  "buildSources.backToBuilds": {
    message: "Back to Builds",
    description: "Back link from Build Detail to the Builds tab",
  },
  "buildSources.copyBuildId": {
    message: "Copy build ID",
    description: "Accessible label for copying a bld- ID",
  },
  "buildSources.buildDetailSubtitle": {
    message: "Build for {name}",
    description: "Subtitle under the bld- ID on Build Detail",
  },
  "buildSources.buildDetailRefreshError": {
    message: "Couldn't refresh build details. Showing last loaded state.",
    description: "Inline error banner when build detail polling fails",
  },
  "buildSources.factStarted": {
    message: "Started",
    description: "Fact label for build start timestamp",
  },
  "buildSources.factCommit": {
    message: "Commit",
    description: "Fact label for build commit SHA",
  },
  "buildSources.copyImageReference": {
    message: "Copy image reference",
    description: "Accessible name for copying the full built image reference",
  },
  "buildSources.factArtifact": {
    message: "Artifact",
    description: "Fact label for built image reference and digest",
  },
  "buildSources.imageBuildLogsNotice": {
    message:
      "Docker image build sources reuse an existing image and do not produce build logs.",
    description: "Notice shown on Build Detail for image-backed build sources",
  },
  "buildSources.servicesTabTitle": {
    message: "Linked Services",
    description: "Heading of the Linked Services tab",
  },
  "buildSources.servicesTabDescription": {
    message:
      "Services linked to this build source deploy artifacts produced by its builds.",
    description: "Description of the Linked Services tab",
  },
  "buildSources.servicesEmptyTitle": {
    message: "No linked services",
    description: "Empty state heading on Linked Services tab",
  },
  "buildSources.servicesEmptyDescription": {
    message:
      "Link existing web services, private services, background workers, or cron jobs to share builds from this source.",
    description: "Empty state description on Linked Services tab",
  },
  "buildSources.autoDeployOn": {
    message: "Auto-deploy on",
    description: "Badge indicating a linked service auto-deploys new builds",
  },
  "buildSources.autoDeployOff": {
    message: "Auto-deploy off",
    description: "Badge indicating a linked service requires manual deploys",
  },
  "buildSources.changeOrUnlinkSource": {
    message: "Change source",
    description:
      "Link to a service's settings page to switch or unlink its source",
  },
  "buildSources.envImageUnsupportedTitle": {
    message: "Build-time environment is not available for Docker image sources",
    description:
      "Fallback heading if an image build source visits /environment",
  },
  "buildSources.envImageUnsupportedBody": {
    message:
      "Only Git-backed build sources run builds with build-time environment variables and secret files.",
    description: "Fallback body if an image build source visits /environment",
  },
  "buildSources.envSaveNote": {
    message:
      "Save only applies changes on the next build. Save and rebuild starts one now.",
    description:
      "Top note on Build-time Environment tab: what its two save choices do (w1/m700)",
  },
  "buildSources.envVarsDescription": {
    message:
      "Available during builds of this build source. Changes take effect on the next build.",
    description:
      "Environment Variables card description on Build-time Environment tab",
  },
  "buildSources.envVarsEmptyBody": {
    message: "Add a variable for this build source's builds to use.",
    description:
      "Empty state of the Environment Variables card on Build-time Environment tab: a build source's builds use the variable, not a service",
  },
  "buildSources.envVarsForbiddenBody": {
    message:
      "You don't have permission to view this build source's environment variables.",
    description:
      "Environment Variables card on Build-time Environment tab when the caller may not read them (403)",
  },
  "buildSources.secretFilesEmptyBody": {
    message: "Add a file for this build source's builds to read.",
    description:
      "Empty state of the Secret Files card on Build-time Environment tab: a build source's builds read the file, not a service",
  },
  "buildSources.secretFilesForbiddenBody": {
    message:
      "You don't have permission to view this build source's secret files.",
    description:
      "Secret Files card on Build-time Environment tab when the caller may not read them (403)",
  },
  "buildSources.secretFileDialogDescription": {
    message:
      "This build source's builds can read this file at /etc/secrets, starting with the next build.",
    description:
      "Secret-file content dialog on Build-time Environment tab, native runtime: where a build finds the file and from when",
  },
  "buildSources.secretFileDialogDescriptionDocker": {
    message:
      "A Docker build finds this file in the root of its build context, starting with the next build. List it in .dockerignore to keep it out of your image.",
    description:
      "Secret-file content dialog on Build-time Environment tab, Docker runtime: where a build finds the file and from when",
  },
  "buildSources.envGroupsPanelDescription": {
    message:
      "Workspace-level environment groups linked into build time. Changes apply on the next build without deploying.",
    description:
      "Environment Groups card description on Build-time Environment tab",
  },
  "buildSources.envGroupsNoneLinked": {
    message: "No environment groups are linked to this build source.",
    description: "Empty state when no env groups are linked to a build source",
  },
  "buildSources.settingsIdentityTitle": {
    message: "Identity & Scope",
    description: "Heading of read-only identity card on Settings tab",
  },
  "buildSources.settingsIdentityDescription": {
    message: "Immutable identifiers and scope for this build source.",
    description: "Description of read-only identity card on Settings tab",
  },
  "buildSources.settingsFieldId": {
    message: "Build Source ID",
    description: "Label for read-only bds- ID field on Settings tab",
  },
  "buildSources.settingsConfigTitle": {
    message: "Build Configuration",
    description: "Heading of editable settings card on Settings tab",
  },
  "buildSources.settingsNoBuildNote": {
    message:
      "Saving settings updates this build source without starting a build.",
    description: "Inline note explaining Settings edits do not rebuild",
  },
  "buildSources.settingsFieldRepoUrl": {
    message: "Repository URL",
    description: "Input label for Git repository URL on Settings tab",
  },
  "buildSources.settingsInvalidRepoUrl": {
    message: "Enter a valid Git repository URL.",
    description: "Validation error for malformed repo URL on Settings tab",
  },
  "buildSources.settingsInvalidImageUrl": {
    message: "Enter a valid Docker image reference.",
    description: "Validation error for malformed image URL on Settings tab",
  },
  "buildSources.settingsSaveButton": {
    message: "Save changes",
    description: "Submit button label on Settings tab",
  },
  "buildSources.settingsSaving": {
    message: "Saving…",
    description: "Submit button label while updateBuildSource is in flight",
  },
  "buildSources.dangerZoneTitle": {
    message: "Danger Zone",
    description: "Heading of Delete Build Source card on Settings tab",
  },
  "buildSources.dangerZoneDescription": {
    message:
      "Permanently delete this build source and its build-time configuration. This action cannot be undone.",
    description: "Description of Delete Build Source card",
  },
  "buildSources.deleteBlockedTitle_one": {
    message: "Unlink {count} service before deleting",
    description:
      "Singular alert heading blocking delete when services remain linked",
  },
  "buildSources.deleteBlockedTitle_other": {
    message: "Unlink {count} services before deleting",
    description:
      "Plural alert heading blocking delete when services remain linked",
  },
  "buildSources.deleteBlockedDescription": {
    message:
      "A build source cannot be deleted while services still reference it. Switch each linked service to another source first:",
    description: "Explanation under delete-blocked alert",
  },
  "buildSources.deleteButton": {
    message: "Delete Build Source",
    description: "Destructive button opening the delete confirmation dialog",
  },
  "buildSources.deleteConfirmTitle": {
    message: 'Delete "{name}"?',
    description: "Title of Delete Build Source confirmation dialog",
  },
  "buildSources.deleteConfirmBody": {
    message:
      "This permanently deletes the build source and its build-time environment. Build history and linked configuration cannot be recovered.",
    description: "Body of Delete Build Source confirmation dialog",
  },
  "buildSources.deleteConfirmPrompt": {
    message: "Type {phrase} below to confirm.",
    description:
      "Sudo command prompt inside Delete Build Source confirmation dialog",
  },
  "buildSources.deleteConfirmButton": {
    message: "Delete Build Source",
    description:
      "Confirm action label inside Delete Build Source confirmation dialog",
  },
  "buildSources.rebuildAndDeploy": {
    message: "Rebuild and deploy",
    description:
      "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): the dialog's title, and the button on a failed build's deploy page that opens it",
  },
  "buildSources.rebuildDialogDescription": {
    message:
      "bex builds the latest commit of {name} once, then deploys it to each service you select.",
    description:
      "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): what the dialog does; {name} is the Build Source's name, shown in bold",
  },
  "buildSources.linkedServicesLoading": {
    message: "Loading linked services",
    description:
      "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): accessible name of the linked services table while its rows load",
  },
  "buildSources.linkedColumnBuild": {
    message: "Build",
    description:
      "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): column heading for the build each linked service runs now",
  },
  "buildSources.linkedThisService": {
    message: "This service",
    description:
      "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): badge beside the name of the service whose deploy page opened the dialog",
  },
  "buildSources.linkedBuildsBehind_one": {
    message: "{count} behind",
    description:
      "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): badge beside a linked service's running build, counting the Build Source's newer succeeded builds",
  },
  "buildSources.linkedBuildsBehind_other": {
    message: "{count} behind",
    description:
      "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): badge beside a linked service's running build, counting the Build Source's newer succeeded builds",
  },
  "buildSources.linkedSelectService": {
    message: "Deploy to {name}",
    description:
      "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): accessible name of a linked service's checkbox; {name} is the service's name",
  },
  "buildSources.deployResultStarting": {
    message: "Starting",
    description:
      "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): a selected service's status while the build and its deploys are being started",
  },
  "buildSources.deployResultStarted": {
    message: "Deploy started",
    description:
      "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): a service's status once its deploy was started",
  },
  "buildSources.deployResultNotStarted": {
    message: "Didn't start",
    description:
      "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): a service's status when its deploy was not started; the reason is in its tooltip",
  },
  "buildSources.deployResultQueued": {
    message: "Queued",
    description:
      "Build and deploy dialogs (w41/003, Render's BuildAndDeployLinkedServices): a service's status when its deploy waits behind one in progress; the reason is in its tooltip",
  },
  "buildSources.deployQueuedReason": {
    message:
      "This service has a deploy in progress. Your workspace's overlapping deploy policy is Wait, so this deploy starts when that one ends.",
    description:
      "Build and deploy dialogs (w41/003, Render's BuildAndDeployLinkedServices): tooltip on a queued service's status, why its deploy waits",
  },
  "buildSources.deployNotStartedSuspended": {
    message: "This service is suspended, so it didn't deploy.",
    description:
      "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): why a service's deploy did not start, when the build skipped it as suspended",
  },
  "buildSources.deployNotStartedShutOff": {
    message:
      "Deploys are shut off for this service right now, so it didn't deploy.",
    description:
      "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): why a service's deploy did not start, when its deploys are shut off (Render's DEPLOYS_SHUT_OFF)",
  },
  "buildSources.deployNotStartedUnknown": {
    message: "Couldn't start a deploy for this service.",
    description:
      "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): why a service's deploy did not start, when the answer gives no reason",
  },
  "buildSources.deployBlockedResumeService": {
    message: "Resume this service to deploy a build to it.",
    description:
      "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): tooltip on the disabled checkbox of a service its owner suspended",
  },
  "buildSources.deployBlockedResumeCronJob": {
    message: "Resume this cron job to deploy a build to it.",
    description:
      "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): tooltip on the disabled checkbox of a cron job its owner suspended",
  },
  "buildSources.deployBlockedByPlatformService": {
    message: "bex suspended this service, so a build can't deploy to it.",
    description:
      "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): tooltip on the disabled checkbox of a service bex suspended (billing or a crash loop)",
  },
  "buildSources.deployBlockedByPlatformCronJob": {
    message: "bex suspended this cron job, so a build can't deploy to it.",
    description:
      "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): tooltip on the disabled checkbox of a cron job bex suspended (billing or a crash loop)",
  },
  "buildSources.deployBlockedSuspendedService": {
    message: "This service is suspended, so a build can't deploy to it.",
    description:
      "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): tooltip on the disabled checkbox of a suspended service, when nothing says who suspended it",
  },
  "buildSources.deployBlockedSuspendedCronJob": {
    message: "This cron job is suspended, so a build can't deploy to it.",
    description:
      "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): tooltip on the disabled checkbox of a suspended cron job, when nothing says who suspended it",
  },
  "buildSources.rebuildBuildError": {
    message: "Couldn't start the build.",
    description:
      "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): inline error when the build could not be started and the server gave no reason worth showing",
  },
  "buildSources.rebuildNotStarted_one": {
    message: "{count} deploy didn't start.",
    description:
      "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): inline error counting the selected services whose deploy did not start",
  },
  "buildSources.rebuildNotStarted_other": {
    message: "{count} deploys didn't start.",
    description:
      "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): inline error counting the selected services whose deploy did not start",
  },
  "buildSources.linkedServicesLoadError": {
    message: "Couldn't load the services linked to this Build Source.",
    description:
      "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): inline error when the linked services could not be read, beside Try again",
  },
  "buildSources.linkedServicesGone": {
    message: "This Build Source no longer exists, or you can't view it.",
    description:
      "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): inline error when the Build Source was deleted or the member may not read it",
  },
  "buildSources.rebuildSubmitNone": {
    message: "Deploy services",
    description:
      "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): the disabled submit button when no service is selected",
  },
  "buildSources.rebuildSubmit_one": {
    message: "Deploy {count} service",
    description:
      "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): the submit button, counting the selected services whose deploy has not started",
  },
  "buildSources.rebuildSubmit_other": {
    message: "Deploy {count} services",
    description:
      "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): the submit button, counting the selected services whose deploy has not started",
  },
  "buildSources.rebuildSubmitting": {
    message: "Starting deploys",
    description:
      "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): the submit button while the build and its deploys are being started",
  },
  "buildSources.rebuildStarted_one": {
    message: "Started {count} deploy",
    description:
      "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): toast after every selected service's deploy started, counting them",
  },
  "buildSources.rebuildStarted_other": {
    message: "Started {count} deploys",
    description:
      "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): toast after every selected service's deploy started, counting them",
  },
  "buildSources.rebuildQueued_one": {
    message: "Queued {count} deploy behind a deploy in progress",
    description:
      "Build and deploy dialogs (w41/003, Render's toast): toast when every chosen deploy queued behind one in progress, counting them",
  },
  "buildSources.rebuildQueued_other": {
    message: "Queued {count} deploys behind deploys in progress",
    description:
      "Build and deploy dialogs (w41/003, Render's toast): toast when every chosen deploy queued behind one in progress, counting them",
  },
  "buildSources.rebuildStartedAndQueued_one": {
    message: "Started {started} and queued {count} behind a deploy in progress",
    description:
      "Build and deploy dialogs (w41/003, Render's toast): toast when some chosen deploys started and the rest queued behind one in progress; {started} is rebuildStartedCount, {count} the queued ones",
  },
  "buildSources.rebuildStartedAndQueued_other": {
    message: "Started {started} and queued {count} behind deploys in progress",
    description:
      "Build and deploy dialogs (w41/003, Render's toast): toast when some chosen deploys started and the rest queued behind one in progress; {started} is rebuildStartedCount, {count} the queued ones",
  },
  "buildSources.rebuildStartedCount_one": {
    message: "{count} deploy",
    description:
      "Build and deploy dialogs (w41/003, Render's toast): the started deploys inside rebuildStartedAndQueued, counting them; a language may carry its verb here so it agrees with the count",
  },
  "buildSources.rebuildStartedCount_other": {
    message: "{count} deploys",
    description:
      "Build and deploy dialogs (w41/003, Render's toast): the started deploys inside rebuildStartedAndQueued, counting them; a language may carry its verb here so it agrees with the count",
  },
  "buildSources.linkServices": {
    message: "Link services",
    description:
      "Button opening Render's multi-select Link services modal on the Build Source Services tab (w36/m838)",
  },
  "buildSources.linkCapReachedTooltip": {
    message: "A Build Source can have at most {max} linked services.",
    description:
      "Tooltip when a Build Source has reached Render's 150-linked-services limit",
  },
  "buildSources.linkServicesModalTitle": {
    message: "Link services",
    description: "Heading of the Build Source Link services modal",
  },
  "buildSources.linkServicesModalDescription": {
    message: 'Select services to link to "{name}".',
    description: "Description of the Build Source Link services modal",
  },
  "buildSources.linkServicesLoadError": {
    message: "Could not load workspace services.",
    description:
      "Error alert when the Link services modal fails to load workspace services",
  },
  "buildSources.linkServicesSearchPlaceholder": {
    message: "Search services…",
    description:
      "Search input placeholder in the Build Source Link services modal",
  },
  "buildSources.linkTableSelectAll": {
    message: "Select all eligible services",
    description:
      "Accessible label for the header checkbox in the Link services table",
  },
  "buildSources.linkTableSelectService": {
    message: "Select {name}",
    description:
      "Accessible label for a service row checkbox in the Link services table",
  },
  "buildSources.linkTableService": {
    message: "Service",
    description: "Service column header in the Link services modal table",
  },
  "buildSources.linkTableEnvironment": {
    message: "Environment",
    description: "Environment column header in the Link services modal table",
  },
  "buildSources.linkTableAutoDeploy": {
    message: "Auto-deploy",
    description: "Auto-deploy column header in the Link services modal table",
  },
  "buildSources.linkTableAutoDeployOn": {
    message: "On",
    description: "Auto-deploy enabled badge in the Link services modal table",
  },
  "buildSources.linkTableAutoDeployOff": {
    message: "Off",
    description: "Auto-deploy disabled badge in the Link services modal table",
  },
  "buildSources.linkServicesNoEligible": {
    message: "No eligible services to link.",
    description:
      "Empty state in the unsearched Link services modal when no eligible services exist",
  },
  "buildSources.linkServicesNoSearchResults": {
    message: "No matching services.",
    description:
      "Empty state when search matches no services in the Link services modal",
  },
  "buildSources.linkNotSeeingService": {
    message: "Not seeing a service? {summary}",
    description:
      "Summary sentence below the unsearched Link services table counting ineligible service reasons",
  },
  "buildSources.ineligibleAlreadyLinkedThis": {
    message: "Already linked to this Build Source",
    description:
      "Ineligibility reason when a service is already linked to the current Build Source",
  },
  "buildSources.ineligibleAlreadyLinkedOther": {
    message: "Already linked to a different Build Source",
    description:
      "Ineligibility reason when a service is already linked to another Build Source",
  },
  "buildSources.ineligibleDifferentProject": {
    message: "In a different project",
    description:
      "Ineligibility reason when a service belongs to a different project than a project-scoped Build Source",
  },
  "buildSources.ineligibleNotInProject": {
    message: "Not in a project",
    description:
      "Ineligibility reason when a service is not in any project while the Build Source is project-scoped",
  },
  "buildSources.ineligibleDifferentRuntime": {
    message: "Uses a different runtime than this Build Source",
    description:
      "Ineligibility reason when a service's runtime is incompatible with the Build Source's runtime",
  },
  "buildSources.ineligibleNoStartCommand": {
    message: "Has no start command",
    description:
      "Ineligibility reason when a service has no start command for a native Git Build Source",
  },
  "buildSources.ineligibleStaticSite": {
    message: "Static sites can't link to a Build Source",
    description:
      "Ineligibility reason for static site services in the Link services modal",
  },
  "buildSources.ineligibleNoPermission": {
    message: "You don't have permission to change this service",
    description:
      "Ineligibility reason when the caller lacks permission to modify a service (including non-Admins on a Protected Environment)",
  },
  "buildSources.linkProtectedEnvWarning": {
    message:
      "Build Sources sit outside Protected Environment controls. Anyone with access to this source can influence what deploys in {environments}.",
    description:
      "Inline warning banner in Link services modal when one or more selected services belong to a Protected Environment",
  },
  "buildSources.linkFooterDeploy_one": {
    message: "{count} service will deploy right away",
    description:
      "Footer status in Link services modal when 1 selected service will deploy immediately",
  },
  "buildSources.linkFooterDeploy_other": {
    message: "{count} services will deploy right away",
    description:
      "Footer status in Link services modal when multiple selected services will deploy immediately",
  },
  "buildSources.linkFooterDeployNone": {
    message: "No services will deploy right away",
    description:
      "Footer status in Link services modal when no selected service will deploy immediately",
  },
  "buildSources.linkServicesSubmit_one": {
    message: "Link {count} service",
    description:
      "Submit button label in Link services modal when 1 service is selected",
  },
  "buildSources.linkServicesSubmit_other": {
    message: "Link {count} services",
    description:
      "Submit button label in Link services modal when multiple services are selected",
  },
  "buildSources.linkBatchLinked_one": {
    message: "Linked {count} service",
    description: "Toast title after batch-linking 1 service to a Build Source",
  },
  "buildSources.linkBatchLinked_other": {
    message: "Linked {count} services",
    description:
      "Toast title after batch-linking multiple services to a Build Source",
  },
  "buildSources.linkBatchDeploying_one": {
    message: "{count} deploying",
    description:
      "Batch link summary clause when 1 linked service started deploying",
  },
  "buildSources.linkBatchDeploying_other": {
    message: "{count} deploying",
    description:
      "Batch link summary clause when multiple linked services started deploying",
  },
  "buildSources.linkBatchAutoDeployOff_one": {
    message: "{count} with auto-deploy off",
    description:
      "Batch link summary clause when 1 linked service has auto-deploy disabled",
  },
  "buildSources.linkBatchAutoDeployOff_other": {
    message: "{count} with auto-deploy off",
    description:
      "Batch link summary clause when multiple linked services have auto-deploy disabled",
  },
  "buildSources.linkBatchSuspended_one": {
    message: "{count} suspended",
    description: "Batch link summary clause when 1 linked service is suspended",
  },
  "buildSources.linkBatchSuspended_other": {
    message: "{count} suspended",
    description:
      "Batch link summary clause when multiple linked services are suspended",
  },
  "buildSources.linkBatchFailedTitle_one": {
    message: "{count} service could not be linked",
    description:
      "Inline error alert title when 1 service failed to link in a batch",
  },
  "buildSources.linkBatchFailedTitle_other": {
    message: "{count} services could not be linked",
    description:
      "Inline error alert title when multiple services failed to link in a batch",
  },
  "buildSources.manualBuild": {
    message: "Manual Build",
    description:
      "Manual Build menu (w2/m862, Render's Manual Build on a git Build Source): the menu button on a git Build Source's page",
  },
  "buildSources.buildLatestCommit": {
    message: "Build latest commit",
    description:
      "Manual Build menu (w2/m862, Render's Manual Build on a git Build Source): the entry that builds the branch's latest commit at once and deploys it to the linked services with Auto-Deploy on; also the Builds tab's empty-state button",
  },
  "buildSources.buildSpecificCommit": {
    message: "Build a specific commit",
    description:
      "Manual Build menu (w2/m862, Render's Manual Build on a git Build Source): the entry, and the title of its dialog, that builds a chosen commit",
  },
  "buildSources.clearCacheAndBuild": {
    message: "Clear build cache & build",
    description:
      "Manual Build menu (w2/m862, Render's Manual Build on a git Build Source): the entry, and the title of its dialog, that builds the latest commit without the build cache",
  },
  "buildSources.buildCommitDescription": {
    message:
      "Choose a commit from any branch. Then choose the linked services to deploy it to.",
    description:
      "Build a specific commit dialog (w2/m862, Render's): the commit step's description",
  },
  "buildSources.buildCommitClearCache": {
    message: "Clear build cache",
    description:
      "Build a specific commit dialog (w2/m862, Render's): the checkbox that builds the chosen commit without the build cache",
  },
  "buildSources.buildNext": {
    message: "Next",
    description:
      "Build a specific commit dialog (w2/m862, Render's): the button from the commit step to the linked services step",
  },
  "buildSources.buildBack": {
    message: "Back",
    description:
      "Build a specific commit dialog (w2/m862, Render's): the button from the linked services step back to the commit step",
  },
  "buildSources.buildCommitServicesDescription": {
    message:
      "bex builds commit {commit} of {name} once, then deploys it to each service you select.",
    description:
      "Build a specific commit dialog (w2/m862, Render's): the linked services step's description; {commit} is the chosen commit's short SHA, shown as code, and {name} the Build Source's name, shown in bold",
  },
  "buildSources.clearCacheServicesDescription": {
    message:
      "bex clears the build cache, builds the latest commit of {name} once, then deploys it to each service you select.",
    description:
      "Clear build cache & build dialog (w2/m862, Render's): the dialog's description; {name} is the Build Source's name, shown in bold",
  },
  "buildSources.buildAndDeploySubmit_one": {
    message: "Build and deploy to {count} service",
    description:
      "Build a specific commit and Clear build cache & build dialogs (w2/m862, Render's): the submit button, counting the selected services the build deploys to",
  },
  "buildSources.buildAndDeploySubmit_other": {
    message: "Build and deploy to {count} services",
    description:
      "Build a specific commit and Clear build cache & build dialogs (w2/m862, Render's): the submit button, counting the selected services the build deploys to",
  },
  "buildSources.buildCommitSubmit": {
    message: "Build commit",
    description:
      "Build a specific commit dialog (w2/m862, Render's): the submit button when no service is selected: the commit builds and deploys nowhere",
  },
  "buildSources.buildSubmit": {
    message: "Build",
    description:
      "Clear build cache & build dialog (w2/m862, Render's): the submit button when no service is selected: the build deploys nowhere",
  },
  "buildSources.buildSubmittingBuild": {
    message: "Starting build",
    description:
      "Build a specific commit and Clear build cache & build dialogs (w2/m862, Render's): the submit button while a build that deploys nowhere is starting",
  },
  "buildSources.commitsTitle": {
    message: "Commits",
    description:
      "Build page's Commits section (w2/m862, Render's Commits tab in a build's drawer): the section's heading",
  },
  "buildSources.commitsSearchPlaceholder": {
    message: "Search commits…",
    description:
      "Build page's Commits section (w2/m862, Render's Commits tab in a build's drawer): the search box's placeholder and accessible name",
  },
  "buildSources.commitsLoading": {
    message: "Loading commits",
    description:
      "Build page's Commits section (w2/m862, Render's Commits tab in a build's drawer): accessible name of the loading frame",
  },
  "buildSources.commitsLoadErrorTitle": {
    message: "Couldn't load commits",
    description:
      "Build page's Commits section (w2/m862, Render's Commits tab in a build's drawer): title when the commits could not be read",
  },
  "buildSources.commitsLoadErrorBody": {
    message: "Something went wrong. Please try again.",
    description:
      "Build page's Commits section (w2/m862, Render's Commits tab in a build's drawer): body when the read failed on the way to bex",
  },
  "buildSources.commitsProviderErrorBody": {
    message:
      "Commits on {branch} couldn't be fetched from your git provider. Please try again.",
    description:
      "Build page's Commits section (w2/m862, Render's Commits tab in a build's drawer): body when the git provider gave no commits; {branch} is the source's branch",
  },
  "buildSources.commitsEmptyTitle": {
    message: "No commits found",
    description:
      "Build page's Commits section (w2/m862, Render's Commits tab in a build's drawer): title when the branch has no commits",
  },
  "buildSources.commitsEmptyBody": {
    message: "Recent commits on {branch} will appear here.",
    description:
      "Build page's Commits section (w2/m862, Render's Commits tab in a build's drawer): body when the branch has no commits; {branch} is the source's branch",
  },
  "buildSources.linkedTitle": {
    message: "Linked Services",
    description:
      "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): the section's heading",
  },
  "buildSources.linkedSearchPlaceholder": {
    message: "Search services…",
    description:
      "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): the search box's placeholder and accessible name; it searches the services' names and triggers",
  },
  "buildSources.linkedColService": {
    message: "Service",
    description:
      "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): column heading: the service the build deployed to",
  },
  "buildSources.linkedColTrigger": {
    message: "Trigger",
    description:
      "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): column heading: what triggered the deploy",
  },
  "buildSources.linkedColDeployed": {
    message: "Deployed",
    description:
      "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): column heading: when the deploy was triggered",
  },
  "buildSources.linkedEmptyTitle": {
    message: "No linked services",
    description:
      "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): title when no service has deployed the build",
  },
  "buildSources.linkedEmptyBody": {
    message: "Services that deploy this build will appear here.",
    description:
      "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): body when no service has deployed the build",
  },
  "buildSources.linkedTriggerManual": {
    message: "Manual",
    description:
      "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a deploy a person started from the dashboard",
  },
  "buildSources.linkedTriggerAutoDeploy": {
    message: "Auto-Deploy",
    description:
      "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a deploy a new commit started (the Auto-Deploy setting's name)",
  },
  "buildSources.linkedTriggerApi": {
    message: "API",
    description:
      "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a deploy started through the API when its client is unknown (keep API as is)",
  },
  "buildSources.linkedTriggerDeployHook": {
    message: "Deploy Hook",
    description:
      "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a deploy the service's deploy hook started",
  },
  "buildSources.linkedTriggerFirstDeploy": {
    message: "First Deploy",
    description:
      "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a service's first deploy",
  },
  "buildSources.linkedTriggerRollback": {
    message: "Rollback",
    description:
      "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a rollback",
  },
  "buildSources.linkedTriggerEnvUpdated": {
    message: "Environment updated",
    description:
      "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a deploy an environment change started",
  },
  "buildSources.linkedTriggerConfigUpdated": {
    message: "Configuration updated",
    description:
      "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a deploy a settings change started",
  },
  "buildSources.linkedTriggerMaintenance": {
    message: "Maintenance",
    description:
      "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a deploy the platform started for maintenance",
  },
  "buildSources.linkedTriggerBlueprint": {
    message: "Blueprint",
    description:
      "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a deploy a Blueprint sync started",
  },
  "buildSources.linkedTriggerResumed": {
    message: "Resumed",
    description:
      "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a deploy resuming a suspended service started",
  },
  "buildSources.deployNoBuilds": {
    message: "This Build Source has no builds to deploy.",
    description:
      "Build Source Services tab row menu (w35/m1082, Render's bce): tooltip when the source has no builds yet",
  },
  "buildSources.deployLatestInProgress": {
    message: "The latest build is still in progress.",
    description:
      "Build Source Services tab row menu (w35/m1082, Render's xce): tooltip on Deploy latest build while the newest build is still running",
  },
  "buildSources.deployLatestUnavailable": {
    message:
      "The latest build can't be deployed. Deploy a specific build instead.",
    description:
      "Build Source Services tab row menu (w35/m1082, Render's xce): tooltip on Deploy latest build when the newest build failed or was canceled",
  },
  "buildSources.deployBuildToServiceBody": {
    message: "Deploy a specific build to {name}.",
    description:
      "Build Source Services tab Deploy a specific build dialog (w35/m1082, Render's xle): description naming the target service {name}",
  },
  "buildSources.deployingBuildToast": {
    message: "Deploying the build to {name}.",
    description:
      "Build Source Services tab row menu (w35/m1082, Render's nue): success toast after deploying a build to {name}",
  },
  "buildSources.deployingBuildView": {
    message: "View deploy",
    description:
      "Build Source Services tab row menu (w35/m1082, Render's nue): action button on the deployingBuildToast opening the new deploy",
  },
};

export default enBuildSources;
