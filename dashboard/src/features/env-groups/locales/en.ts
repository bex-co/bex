import type { TranslationEntry } from "@/i18n";

const enEnvGroups: Record<string, TranslationEntry> = {
  "envGroups.resourceType": {
    message: "Environment Group",
    description: "Environment Group resource type used in document titles",
  },
  "envGroups.pageTitle": {
    message: "Environment Groups",
    description: "Workspace env-groups page title",
  },
  "envGroups.pageDescription": {
    message: "Share environment variables and secret files across services.",
    description: "Workspace env-groups page subtitle",
  },
  "envGroups.newButton": {
    message: "New Environment Group",
    description: "Open the create env-group dialog",
  },
  "envGroups.createVarsTitle": {
    message: "Environment Variables",
    description: "Initial environment variables section title",
  },
  "envGroups.createVarsDescription": {
    message: "Set literal values or generate strong secrets during creation.",
    description: "Initial environment variables section description",
  },
  "envGroups.varKeyLabel": {
    message: "Key",
    description: "Initial environment variable key label",
  },
  "envGroups.varKeyPlaceholder": {
    message: "API_TOKEN",
    description: "Initial environment variable key placeholder",
  },
  "envGroups.varValueLabel": {
    message: "Value",
    description: "Initial environment variable value label",
  },
  "envGroups.varValuePlaceholder": {
    message: "Secret value",
    description: "Initial environment variable value placeholder",
  },
  "envGroups.generateValue": {
    message: "Generate",
    description: "Generate an initial environment variable value",
  },
  "envGroups.addInitialVar": {
    message: "Add Environment Variable",
    description: "Add an initial environment variable row",
  },
  "envGroups.importEnv": {
    message: "Import from .env",
    description:
      "Import initial environment variables from dotenv text or file",
  },
  "envGroups.createFilesTitle": {
    message: "Secret Files",
    description: "Initial secret files section title",
  },
  "envGroups.createFilesDescription": {
    message: "Files are encrypted and mounted under /etc/secrets.",
    description: "Initial secret files section description",
  },
  "envGroups.fileNameLabel": {
    message: "File name",
    description: "Initial secret file name label",
  },
  "envGroups.fileNamePlaceholder": {
    message: "credentials.json",
    description: "Initial secret file name placeholder",
  },
  "envGroups.fileContentLabel": {
    message: "Contents",
    description: "Initial secret file contents label",
  },
  "envGroups.fileContentPlaceholder": {
    message: "File contents",
    description: "Initial secret file contents placeholder",
  },
  "envGroups.addInitialFile": {
    message: "Add Secret File",
    description: "Add an initial secret file row",
  },
  "envGroups.servicesLoading": {
    message: "Loading workspace services…",
    description: "Initial service links loading state",
  },
  "envGroups.invalidInitialContents": {
    message:
      "Fix the variables and files marked above before creating the group.",
    description:
      "Invalid initial env-group contents message: a row above shows what is wrong",
  },
  "envGroups.nameLabel": {
    message: "Group name",
    description: "Env-group name field label",
  },
  "envGroups.namePlaceholder": {
    message: "shared-production",
    description: "Env-group name placeholder",
  },
  "envGroups.invalidName": {
    message: "Enter a group name.",
    description: "Invalid env-group name message",
  },
  "envGroups.cancel": {
    message: "Cancel",
    description: "Cancel an env-group dialog",
  },
  "envGroups.createSubmit": {
    message: "Create Environment Group",
    description: "Create env-group submit button",
  },
  "envGroups.emptyTitle": {
    message: "You have no environment groups.",
    description: "Workspace env-groups empty-state title",
  },
  "envGroups.emptyBody": {
    message:
      "Create a group to manage shared configuration before linking it to a service.",
    description: "Workspace env-groups empty-state body",
  },
  "envGroups.serviceCount_one": {
    message: "{count} linked service",
    description: "Env-group linked-service count (singular)",
  },
  "envGroups.serviceCount_other": {
    message: "{count} linked services",
    description: "Env-group linked-service count (plural)",
  },
  "envGroups.metadataTitle": {
    message: "Group Metadata",
    description: "Env-group metadata card title",
  },
  "envGroups.ownerLabel": {
    message: "Owner",
    description: "Env-group owner id label",
  },
  "envGroups.environmentLabel": {
    message: "Environment",
    description: "Environment Group scope label",
  },
  "envGroups.workspaceLabel": {
    message: "Workspace",
    description: "Destination workspace label",
  },
  "envGroups.workspaceScope": {
    message: "Workspace (no Environment)",
    description: "Standalone Environment Group scope",
  },
  "envGroups.environmentLookupLoading": {
    message: "Loading environment…",
    description:
      "Group metadata Environment value while the scope lookup is still loading",
  },
  "envGroups.environmentLookupFailed": {
    message: "Couldn't load environment",
    description:
      "Group metadata Environment value when the scope lookup request failed",
  },
  "envGroups.unknownEnvironment": {
    message: "Unknown Environment ({id})",
    description: "Deleted or inaccessible Environment fallback",
  },
  "envGroups.createdAtLabel": {
    message: "Created",
    description: "Env-group created timestamp label",
  },
  "envGroups.updatedAtLabel": {
    message: "Updated",
    description: "Env-group updated timestamp label",
  },
  "envGroups.availabilityLabel": {
    message: "Status",
    description: "Env-group availability label when busy or repair-required",
  },
  "envGroups.availabilityBusy": {
    message: "Save in progress — retry shortly",
    description: "Busy environment-group availability message",
  },
  "envGroups.availabilityRepairRequired": {
    message: "Recovery needed — {support} if this persists",
    description: "Repair-required environment-group availability message",
  },
  "envGroups.unavailableTitle": {
    message: "Environment groups unavailable",
    description: "Secret store unavailable state title",
  },
  "envGroups.unavailableBody": {
    message: "The secret store isn't configured for this deployment.",
    description: "Secret store unavailable state body",
  },
  "envGroups.forbiddenTitle": {
    message: "Not authorized",
    description: "Env-group forbidden state title",
  },
  "envGroups.forbiddenBody": {
    message: "You don't have permission to view or manage environment groups.",
    description: "Env-group forbidden state body",
  },
  "envGroups.genericTitle": {
    message: "Couldn't load environment groups",
    description: "Env-group generic query error title",
  },
  "envGroups.genericBody": {
    message: "Something went wrong. Please try again.",
    description: "Env-group generic query error body",
  },
  "envGroups.errorTitle": {
    message: "Couldn't load group contents",
    description: "Env-group editor error title",
  },
  "envGroups.errorBody": {
    message: "Something went wrong. Please try again.",
    description: "Env-group editor error body",
  },
  "envGroups.backToList": {
    message: "Back to environment groups",
    description: "Detail-page back button label",
  },
  "envGroups.renameButton": {
    message: "Rename",
    description: "Open rename env-group dialog",
  },
  "envGroups.manageButton": {
    message: "Manage",
    description: "Open Environment Group management menu",
  },
  "envGroups.moveButton": {
    message: "Move group",
    description: "Open Environment Group move dialog",
  },
  "envGroups.moveTitle": {
    message: "Move environment group",
    description: "Environment Group move dialog title",
  },
  "envGroups.moveDescription": {
    message:
      "Choose a compatible Environment or return this group to workspace scope.",
    description: "Environment Group move dialog description",
  },
  "envGroups.moveSubmit": {
    message: "Move group",
    description: "Submit Environment Group move",
  },
  "envGroups.moveSuccess": {
    message: "Environment group moved",
    description: "Environment Group move success toast fallback",
  },
  "envGroups.moveSuccessEnvironment": {
    message: "Moved {name} into the {environment} environment of {project}.",
    description:
      "Environment Group move success toast naming the destination environment and project",
  },
  "envGroups.moveSuccessWorkspace": {
    message: "Moved {name} to {workspace}.",
    description:
      "Environment Group move success toast naming the destination workspace",
  },
  "envGroups.moveError": {
    message: "Couldn't move the group",
    description: "Environment Group move error toast",
  },
  "envGroups.cloneButton": {
    message: "Clone group",
    description: "Open Environment Group clone dialog",
  },
  "envGroups.cloneEnvGroupButton": {
    message: "Clone Env Group",
    description: "Bottom-of-page button to clone an environment group",
  },
  "envGroups.cloneTitle": {
    message: "Clone environment group",
    description: "Environment Group clone dialog title",
  },
  "envGroups.cloneDescription": {
    message:
      "Copy variables and files to a new group. Service links are not copied.",
    description: "Environment Group clone dialog description",
  },
  "envGroups.cloneSubmit": {
    message: "Clone group",
    description: "Submit Environment Group clone",
  },
  "envGroups.cloneSuccess": {
    message: "Cloned {name}",
    description: "Environment Group clone success toast fallback",
  },
  "envGroups.cloneSuccessEnvironment": {
    message:
      "Cloned {name} into the {environment} environment of {project} as {cloneName}.",
    description:
      "Environment Group clone success toast naming the destination environment, project, and new group name",
  },
  "envGroups.cloneSuccessWorkspace": {
    message: "Cloned {name} to {workspace} as {cloneName}.",
    description:
      "Environment Group clone success toast naming the destination workspace and new group name",
  },
  "envGroups.cloneError": {
    message: "Couldn't clone the group",
    description: "Environment Group clone error toast",
  },
  "envGroups.environmentPlaceholder": {
    message: "Select an Environment",
    description: "Environment scope selector placeholder",
  },
  "envGroups.renameTitle": {
    message: "Rename environment group",
    description: "Rename env-group dialog title",
  },
  "envGroups.renameDescription": {
    message: "Renaming keeps the group's variables, files, and service links.",
    description: "Rename env-group dialog description",
  },
  "envGroups.renameSubmit": {
    message: "Save name",
    description: "Rename env-group submit button",
  },
  "envGroups.deleteButton": {
    message: "Delete group",
    description: "Open delete env-group dialog",
  },
  "envGroups.deleteTitle": {
    message: "Delete Environment Group",
    description: "Delete env-group dialog title",
  },
  "envGroups.deleteDescription": {
    message:
      "This action cannot be undone. Are you sure you want to delete this environment group?",
    description: "Delete env-group dialog warning (Render-style copy)",
  },
  "envGroups.deleteDescriptionLinked": {
    message:
      "This action cannot be undone. Deleting this group will result in all linked services losing access to this group. This will also trigger a deploy for linked services, if auto-deploy is enabled for those services. Are you sure you want to delete this environment group?",
    description:
      "Env-group delete dialog when the group has linked services: Render's text (w4/m740)",
  },
  "envGroups.deletePrompt": {
    message: "Type {phrase} below to confirm.",
    description:
      "Body prompt naming the exact 'sudo delete <name>' phrase (rendered bold by SudoCommandField)",
  },
  "envGroups.deleteConfirm": {
    message: "Delete Env Group",
    description: "Delete env-group confirm button",
  },
  "envGroups.varsTitle": {
    message: "Environment Variables",
    description: "Env-group variable editor title",
  },
  "envGroups.varsDescription": {
    message: "Values are encrypted and applied to every linked service.",
    description: "Env-group variable editor description",
  },
  "envGroups.varsEmptyTitle": {
    message: "No environment variables",
    description: "Env-group variable editor empty title",
  },
  "envGroups.varsEmptyBody": {
    message: "Add a variable now; the group doesn't need to be linked first.",
    description: "Env-group variable editor empty body",
  },
  "envGroups.varDeleteConfirmBody": {
    message:
      "Linked services redeploy without this variable, except a repo-backed service with auto-deploy off, which keeps serving its current release and picks the change up on its next deploy.",
    description: "Delete env-group variable warning",
  },
  "envGroups.filesTitle": {
    message: "Secret Files",
    description: "Env-group secret-file editor title",
  },
  "envGroups.filesDescription": {
    message:
      "Encrypted files are mounted into every linked service at /etc/secrets.",
    description: "Env-group secret-file editor description",
  },
  "envGroups.varsHiddenTitle": {
    message: "Environment variables are hidden",
    description:
      "Env-group variables card title for a member who may not read the group's values, over the reason (capabilities.*)",
  },
  "envGroups.filesHiddenTitle": {
    message: "Secret files are hidden",
    description:
      "Env-group secret files card title for a member who may not read the group's values, over the reason (capabilities.*)",
  },
  "envGroups.contentsHidden": {
    message: "Variables and secret files are hidden.",
    description:
      "In a service's or build source's linked-groups list, in place of a group's variables and files the member may not read; the reason (capabilities.*) follows it",
  },
  "envGroups.countHidden": {
    message: "Hidden",
    description:
      "Screen-reader name of the dash that stands for a group's variable or secret file count when they are hidden from the member",
  },
  "envGroups.filesEmptyTitle": {
    message: "No secret files",
    description: "Env-group secret-file editor empty title",
  },
  "envGroups.filesEmptyBody": {
    message: "Add a file now; the group doesn't need to be linked first.",
    description: "Env-group secret-file editor empty body",
  },
  "envGroups.fileDeleteConfirmBody": {
    message:
      "Linked services redeploy without this file, except a repo-backed service with auto-deploy off, which keeps serving its current release and picks the change up on its next deploy.",
    description: "Delete env-group secret-file warning",
  },
  "envGroups.servicesTitle": {
    message: "Linked Services",
    description: "Env-group linked-services card title",
  },
  "envGroups.servicesDescription": {
    message:
      "Linking or unlinking a service changes its configuration: a repo-backed service with auto-deploy off picks that up with its next deploy; every other service deploys it now.",
    description: "Env-group linked-services card description",
  },
  "envGroups.selectService": {
    message: "Select a service",
    description: "Link-service selector placeholder",
  },
  "envGroups.linkButton": {
    message: "Link Service",
    description: "Link selected service to env group",
  },
  "envGroups.unlinkButton": {
    message: "Unlink",
    description: "Unlink service from env group",
  },
  "envGroups.unlinkServiceAria": {
    message: "Unlink {name}",
    description:
      "Accessible name of a linked-service row's Unlink control, naming the service (w4/150)",
  },
  "envGroups.noLinkedServices": {
    message:
      "This group isn't linked to any services yet. It is still fully editable.",
    description: "No linked services state",
  },
  "envGroups.servicesLoadError": {
    message:
      "Couldn't load workspace services. Existing links remain available below.",
    description: "Linked-services inventory error",
  },
  "envGroups.incompatibleLink": {
    message: "Linked outside this group's Environment",
    description: "Warning on an existing incompatible Environment Group link",
  },
  "envGroups.searchPlaceholder": {
    message: "Search environment groups",
    description: "Environment Group list search placeholder",
  },
  "envGroups.searchLabel": {
    message: "Search environment groups by name or ID",
    description: "Accessible Environment Group search label",
  },
  "envGroups.resetSearch": {
    message: "Reset search",
    description: "Clear Environment Group search",
  },
  "envGroups.noMatchesTitle": {
    message: "No matching environment groups",
    description: "Environment Group search empty-state title",
  },
  "envGroups.noMatchesBody": {
    message: "Try another name or ID, or reset the search.",
    description: "Environment Group search empty-state body",
  },
  "envGroups.colName": {
    message: "Env Group Name",
    description: "Environment Group table name column",
  },
  "envGroups.colEnvironment": {
    message: "Environment",
    description: "Environment Group table Environment column",
  },
  "envGroups.colEnvVars": {
    message: "Env Vars",
    description: "Environment Group table variable-count column",
  },
  "envGroups.colSecretFiles": {
    message: "Secret Files",
    description: "Environment Group table secret-file-count column",
  },
  "envGroups.colUpdated": {
    message: "Updated",
    description: "Environment Group table updated-time column",
  },
  "envGroups.rolloutNote": {
    message:
      "Linked services are redeploying to apply the change, except a repo-backed service with auto-deploy off, which picks it up with its next deploy.",
    description: "Env-group write rollout toast detail",
  },
  "envGroups.linkChangeNote": {
    message:
      "The service's configuration changed. A repo-backed service with auto-deploy off picks it up with its next deploy; any other service deploys it now.",
    description: "Env-group link success toast detail",
  },
  "envGroups.unlinkChangeNote": {
    message:
      "The service's configuration changed. A repo-backed service with auto-deploy off picks it up with its next deploy; any other service deploys it now.",
    description: "Env-group unlink success toast detail",
  },
  "envGroups.createSuccess": {
    message: "Created {name}",
    description: "Env-group create success toast",
  },
  "envGroups.createError": {
    message: "Couldn't create {name}",
    description: "Env-group create error toast",
  },
  "envGroups.renameSuccess": {
    message: "Renamed to {name}",
    description: "Env-group rename success toast",
  },
  "envGroups.renameError": {
    message: "Couldn't rename the group",
    description: "Env-group rename error toast",
  },
  "envGroups.deleteSuccess": {
    message: "Deleted {name}.",
    description: "Env-group delete success toast",
  },
  "envGroups.deleteError": {
    message: "Couldn't delete the group",
    description: "Env-group delete error toast",
  },
  "envGroups.linkSuccess": {
    message: "Service linked",
    description: "Env-group link success toast",
  },
  "envGroups.linkError": {
    message: "Couldn't link the service",
    description: "Env-group link error toast",
  },
  "envGroups.unlinkSuccess": {
    message: "Service unlinked",
    description: "Env-group unlink success toast",
  },
  "envGroups.unlinkError": {
    message: "Couldn't unlink the service",
    description: "Env-group unlink error toast",
  },
  "envGroups.linkedToService": {
    message: "Linked {name} to this service.",
    description:
      "Toast after a link from the Environment page of a service whose type is unknown, Render's fallback; {name} is the group (w4/m740)",
  },
  "envGroups.linkedToWebService": {
    message: "Linked {name} to this web service.",
    description:
      "Toast after a link from a web service's Environment page, Render's; {name} is the group (w4/773)",
  },
  "envGroups.linkedToPrivateService": {
    message: "Linked {name} to this private service.",
    description:
      "Toast after a link from a private service's Environment page, Render's; {name} is the group (w4/773)",
  },
  "envGroups.linkedToBackgroundWorker": {
    message: "Linked {name} to this background worker.",
    description:
      "Toast after a link from a background worker's Environment page, Render's; {name} is the group (w4/773)",
  },
  "envGroups.linkedToCronJob": {
    message: "Linked {name} to this cron job.",
    description:
      "Toast after a link from a cron job's Environment page, Render's; {name} is the group (w4/773)",
  },
  "envGroups.linkedToStaticSite": {
    message: "Linked {name} to this static site.",
    description:
      "Toast after a link from a static site's Environment page, Render's; {name} is the group (w4/773)",
  },
  "envGroups.linkedToBuildSource": {
    message: "Linked {name} to this build source.",
    description:
      "Toast after a link from a build source's Environment tab, Render's; {name} is the group (w4/m740)",
  },
  "envGroups.unlinkedFromService": {
    message: "Unlinked {name} from this service.",
    description:
      "Toast after an unlink from the Environment page of a service whose type is unknown, Render's fallback; {name} is the group (w4/m740)",
  },
  "envGroups.unlinkedFromWebService": {
    message: "Unlinked {name} from this web service.",
    description:
      "Toast after an unlink from a web service's Environment page, Render's; {name} is the group (w4/773)",
  },
  "envGroups.unlinkedFromPrivateService": {
    message: "Unlinked {name} from this private service.",
    description:
      "Toast after an unlink from a private service's Environment page, Render's; {name} is the group (w4/773)",
  },
  "envGroups.unlinkedFromBackgroundWorker": {
    message: "Unlinked {name} from this background worker.",
    description:
      "Toast after an unlink from a background worker's Environment page, Render's; {name} is the group (w4/773)",
  },
  "envGroups.unlinkedFromCronJob": {
    message: "Unlinked {name} from this cron job.",
    description:
      "Toast after an unlink from a cron job's Environment page, Render's; {name} is the group (w4/773)",
  },
  "envGroups.unlinkedFromStaticSite": {
    message: "Unlinked {name} from this static site.",
    description:
      "Toast after an unlink from a static site's Environment page, Render's; {name} is the group (w4/773)",
  },
  "envGroups.unlinkedFromBuildSource": {
    message: "Unlinked {name} from this build source.",
    description:
      "Toast after an unlink from a build source's Environment tab, Render's; {name} is the group (w4/m740)",
  },
  "envGroups.triggeringDeploy": {
    message: "Triggering a deploy.",
    description:
      "Second line of a link or unlink toast when the choice deploys, Render's (w4/m740)",
  },
  "envGroups.triggeringBuild": {
    message: "Triggering a build.",
    description:
      "Second line of a link or unlink toast when the choice rebuilds, Render's (w4/m740)",
  },
  "envGroups.triggeringLinkedDeploys": {
    message: "Triggering a deploy for each linked resource.",
    description:
      "Second line of an environment group's save toast when the choice deploys and a deploy started, Render's (w4/801)",
  },
  "envGroups.linkRefused": {
    message:
      "We weren't able to link {name} to {service}. Refresh and try again?",
    description:
      "Warning after a link from the Environment page that did not happen, Render's; {name} is the group, {service} the service or build source (w4/777)",
  },
  "envGroups.unlinkRefused": {
    message:
      "We weren't able to unlink {name} from {service}. Refresh and try again?",
    description:
      "Warning after an unlink from the Environment page that did not happen, Render's; {name} is the group, {service} the service or build source (w4/777)",
  },
  "envGroups.deployNotTriggered": {
    message: "We weren't able to trigger a deploy. {reason}",
    description:
      "Second line of a link or unlink warning when the change stood but the deploy it asked for was refused, Render's; {reason} is bex-api's (w4/777)",
  },
  "envGroups.buildNotTriggered": {
    message: "We weren't able to trigger a build. {reason}",
    description:
      "Second line of a link or unlink warning when the change stood but the build it asked for was refused, Render's; {reason} is bex-api's (w4/777)",
  },
  "envGroups.linkedDeploysNotTriggered": {
    message: "We weren't able to trigger one or more deploys. {reason}",
    description:
      "Second line of an environment group's save warning when the save stood but a linked service's deploy was refused, Render's; {reason} is bex-api's (w4/801)",
  },
  "envGroups.varSaveSuccess": {
    message: "Saved {key}",
    description: "Env-group variable save success toast",
  },
  "envGroups.varsSaveSuccess": {
    message: "Environment variables saved",
    description: "Env-group replace-all variables success toast",
  },
  "envGroups.varsSaveError": {
    message: "Couldn't save environment variables",
    description: "Env-group replace-all variables error toast",
  },
  "envGroups.varSaveError": {
    message: "Couldn't save {key}",
    description: "Env-group variable save error toast",
  },
  "envGroups.varDeleteSuccess": {
    message: "Removed {key}",
    description: "Env-group variable delete success toast",
  },
  "envGroups.varDeleteError": {
    message: "Couldn't remove {key}",
    description: "Env-group variable delete error toast",
  },
};

export default enEnvGroups;
