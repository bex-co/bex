import type { TranslationEntry } from "@/i18n";

const enBlueprints: Record<string, TranslationEntry> = {
  "blueprints.resourceType": {
    message: "Blueprint",
    description: "Blueprint resource type used in document titles",
  },
  // --- List page ---
  "blueprints.pageTitle": {
    message: "Blueprints",
    description: "Blueprints list page heading and document title",
  },
  "blueprints.cardTitle": {
    message: "Blueprints",
    description: "Blueprints table card title",
  },
  "blueprints.colName": {
    message: "Name",
    description:
      "Blueprints table column header — blueprint name (derived from repo)",
  },
  "blueprints.colRepo": {
    message: "Repository",
    description: "Blueprints table column header — source repo URL",
  },
  "blueprints.colBranch": {
    message: "Branch",
    description: "Blueprints table column header — tracked branch",
  },
  "blueprints.colStatus": {
    message: "Status",
    description: "Blueprints table column header",
  },
  "blueprints.colUpdated": {
    message: "Last Updated",
    description: "Blueprints table column header — updatedAt relative age",
  },
  // --- Create action ---
  "blueprints.createButton": {
    message: "New Blueprint Instance",
    description: "Button label that opens the New Blueprint dialog",
  },
  "blueprints.createTitle": {
    message: "New Blueprint Instance",
    description: "New Blueprint page title",
  },
  "blueprints.createDescription": {
    message:
      "Connect a repository containing a render.yaml Blueprint to create and sync a full stack of services.",
    description: "New Blueprint page subtitle under the title",
  },
  "blueprints.createSourceTitle": {
    message: "Connect a repository",
    description:
      "New Blueprint page — heading above the GitHub/Public Git source tabs (Render parity)",
  },
  "blueprints.createBranchLabel": {
    message: "Branch",
    description: "New Blueprint page — branch combobox label",
  },
  "blueprints.createBranchPlaceholder": {
    message: "main",
    description: "New Blueprint page — branch combobox placeholder",
  },
  "blueprints.createBranchHint": {
    message: "The repository branch with the render.yaml file.",
    description: "New Blueprint page — branch field helper text",
  },
  "blueprints.createPathLabel": {
    message: "Blueprint Path",
    description: "New Blueprint page — render.yaml path input label",
  },
  "blueprints.createNamePlaceholder": {
    message: "my-stack",
    description: "New Blueprint page — blueprint name placeholder",
  },
  "blueprints.createPathPlaceholder": {
    message: "render.yaml",
    description: "New Blueprint page — manifest path placeholder",
  },
  "blueprints.createPathHint": {
    message:
      "The path to the Blueprint file in your repo — any .yaml/.yml file works (e.g. infra/bex/stack.yaml). Defaults to render.yaml at the root of your repository.",
    description: "New Blueprint page — manifest path helper text",
  },
  "blueprints.createNameLabel": {
    message: "Blueprint Name",
    description: "New Blueprint page — name input label",
  },
  "blueprints.createNameTaken": {
    message:
      "A Blueprint named {name} already exists in this workspace. Choose another name.",
    description:
      "New Blueprint page — shown under the name field when Deploy was refused because an approved Blueprint already has the name (w8/250)",
  },
  "blueprints.createAction": {
    message: "Deploy Blueprint",
    description: "New Blueprint dialog submit button label",
  },
  "blueprints.createCancel": {
    message: "Cancel",
    description: "New Blueprint dialog cancel button label",
  },
  "blueprints.createSuccess": {
    message: "Blueprint created",
    description: "Toast shown after a successful createBlueprint call",
  },
  "blueprints.createError": {
    message: "Blueprint creation failed",
    description: "Toast shown when createBlueprint returns an error",
  },
  // --- Pre-create review (Render's "Review Blueprint configurations") ---
  "blueprints.previewTitle": {
    message: "Review Blueprint configuration",
    description:
      "New Blueprint page — heading of the pre-create fetch + validate section",
  },
  "blueprints.previewSelectSource": {
    message:
      "Select a repository and branch to review its Blueprint file before deploying.",
    description: "Review section placeholder before a source is chosen",
  },
  "blueprints.previewLoading": {
    message: "Fetching {path} from your repository…",
    description: "Review section loading text while the manifest is fetched",
  },
  "blueprints.previewNotFoundTitle": {
    message: "Blueprint file not found",
    description: "Review section error title when the manifest fetch fails",
  },
  "blueprints.previewNotFoundBody": {
    message: "Blueprint file {path} not found on {branch} branch.",
    description:
      "Review section fallback error body when the backend returns no message",
  },
  "blueprints.previewFileNotFoundTitle": {
    message: "Blueprint file not found",
    description:
      "Preview failure title: the repo and branch resolved, the file did not",
  },
  "blueprints.previewFileNotFoundBody": {
    message:
      "{path} does not exist on branch {branch}. Check the path, or commit the file to that branch.",
    description: "Preview failure body for file_not_found",
  },
  "blueprints.previewFileTooLargeTitle": {
    message: "Blueprint file too large",
    description: "Preview failure title for file_too_large",
  },
  "blueprints.previewFileTooLargeBody": {
    message:
      "{path} is larger than the 1 MiB Blueprint size limit. Shrink it below the limit and try again.",
    description: "Preview failure body for file_too_large",
  },
  "blueprints.previewBranchNotFoundTitle": {
    message: "Branch not found",
    description: "Preview failure title for branch_not_found",
  },
  "blueprints.previewBranchNotFoundBody": {
    message: "Branch {branch} does not exist in this repository.",
    description: "Preview failure body for branch_not_found",
  },
  "blueprints.previewRepoNotFoundTitle": {
    message: "Repository not found",
    description: "Preview failure title for repo_not_found_or_no_access",
  },
  "blueprints.previewRepoNotFoundBody": {
    message:
      "This repository does not exist, or bex's GitHub app cannot access it. Check the repository and the app's repository access.",
    description: "Preview failure body for repo_not_found_or_no_access",
  },
  "blueprints.previewAccessDeniedTitle": {
    message: "Access denied",
    description: "Preview failure title for access_denied",
  },
  "blueprints.previewAccessDeniedBody": {
    message:
      "bex's GitHub app is not authorized to read this repository. Re-check the installation and the repositories it is granted.",
    description: "Preview failure body for access_denied",
  },
  "blueprints.previewPublicRepoNotFoundBody": {
    message:
      "This repository does not exist on {host}, or it is not public. bex reads a Blueprint there from a public repository.",
    description:
      "Preview failure body for repo_not_found_or_no_access on gitlab.com or bitbucket.org, read anonymously; {host} is that host",
  },
  "blueprints.previewPublicAccessDeniedBody": {
    message:
      "{host} did not let bex read this repository. bex reads a Blueprint there from a public repository.",
    description:
      "Preview failure body for access_denied on gitlab.com or bitbucket.org, read anonymously; {host} is that host",
  },
  "blueprints.previewHostUnsupportedTitle": {
    message: "Git host not supported",
    description:
      "Preview failure title for a repository on a Git host bex reads no Blueprint from",
  },
  "blueprints.previewHostUnsupportedBody": {
    message:
      "bex reads a Blueprint from a public repository on github.com, gitlab.com or bitbucket.org, as Render does. {host} is not one of them.",
    description:
      "Preview failure body for a repository on a Git host bex reads no Blueprint from; {host} is that host",
  },
  "blueprints.previewRateLimitedTitle": {
    message: "{host} is rate-limiting bex",
    description:
      "Preview failure title for rate_limited; {host} is GitHub or the repository's host",
  },
  "blueprints.previewRateLimitedBody": {
    message:
      "Too many requests to {host} right now. Try again in a few minutes.",
    description:
      "Preview failure body for rate_limited; {host} is GitHub or the repository's host",
  },
  "blueprints.previewAmbiguousTitle": {
    message: "Two Blueprint files",
    description: "Preview failure title for ambiguous_filename",
  },
  "blueprints.previewAmbiguousBody": {
    message:
      "This repository has both render.yaml and bex.yml on branch {branch}. Remove one, or name the file explicitly above.",
    description: "Preview failure body for ambiguous_filename",
  },
  "blueprints.previewUnavailableTitle": {
    message: "Could not reach {host}",
    description:
      "Preview failure title for unavailable; {host} is GitHub or the repository's host",
  },
  "blueprints.previewUnavailableBody": {
    message:
      "bex could not read the Blueprint file from {host}. Try again in a few minutes.",
    description:
      "Preview failure body for unavailable; {host} is GitHub or the repository's host",
  },
  "blueprints.previewInvalidPathExtension": {
    message: "The Blueprint path must be a .yaml or .yml file.",
    description: "Inline path-field error for invalid_path, wrong extension",
  },
  "blueprints.previewInvalidPathShape": {
    message:
      "The Blueprint path must be a clean, repository-relative path (no leading slash, no ..).",
    description: "Inline path-field error for invalid_path, bad shape",
  },
  "blueprints.previewRetry": {
    message: "Retry",
    description: "Review section retry button after a failed manifest fetch",
  },
  "blueprints.takeoverResourceTitle": {
    message: "Take over “{name}”?",
    description:
      "Takeover dialog title when a resource is managed by another Blueprint (BLUEPRINT_RESOURCE_CONFLICT)",
  },
  "blueprints.takeoverResourceBody": {
    message:
      "{kind} “{name}” is managed by Blueprint {owner}. Continuing transfers it to this Blueprint. Type the command below to continue.",
    description: "Takeover dialog body for a Blueprint resource conflict",
  },
  "blueprints.takeoverResourceBodyOtherOwner": {
    message:
      "{kind} “{name}” is managed by another Blueprint. Continuing transfers it to this Blueprint. Type the command below to continue.",
    description:
      "Takeover dialog body for a Blueprint resource conflict whose owning Blueprint bex-api could not name",
  },
  "blueprints.previewConflictBody": {
    message:
      "Another Blueprint already manages some of these resources. Deploying transfers them to this Blueprint; you'll confirm exactly what is taken over on the next step.",
    description:
      "Preview alert body on /blueprint/new when the only problem is a takeover conflict (replaces the raw API message)",
  },
  "blueprints.previewConflict": {
    message: "Already managed — deploying will take it over",
    description:
      "Alert title on /blueprint/new when the only preview problem is a resource another Blueprint manages, which an explicit takeover confirmation resolves (w4/m125)",
  },
  "blueprints.previewMatchTitle": {
    message: "Matches existing resources",
    description:
      "Notice title on /blueprint/new when the Blueprint file names resources that already exist in the workspace (w8/m153, Render parity)",
  },
  "blueprints.previewMatchBody": {
    message:
      "This Blueprint matches resources that already exist in your workspace. New resources will be created with the suffix “-{suffix}” added to each name. The existing resources are not changed.",
    description:
      "Notice body on /blueprint/new for matched resources; {suffix} is the four-character resource name suffix, shown after a hyphen as it appears in a name",
  },
  "blueprints.previewMatchListLabel": {
    message: "Already in your workspace:",
    description:
      "Notice on /blueprint/new — label above the list of existing resources the Blueprint file matches",
  },
  "blueprints.previewInvalid": {
    message: "Blueprint file has errors",
    description:
      "Review section error title when the fetched manifest fails validation",
  },
  "blueprints.fileWarnings": {
    message: "Blueprint file has warnings",
    description:
      "Title above the warnings of a file that applies, such as a key that does nothing, each with its line: on /blueprint/new and on a sync's page",
  },
  "blueprints.previewValid_one": {
    message:
      "Blueprint file parsed successfully — {count} resource will change.",
    description:
      "Review section success line, with the plan's total resource count (singular)",
  },
  "blueprints.previewValid_other": {
    message:
      "Blueprint file parsed successfully — {count} resources will change.",
    description:
      "Review section success line, with the plan's total resource count (plural)",
  },
  "blueprints.previewValidEnvironments_one": {
    message:
      "Blueprint file parsed successfully — {count} environment will change.",
    description:
      "Review section success line when only environments change (w9/095, singular)",
  },
  "blueprints.previewValidEnvironments_other": {
    message:
      "Blueprint file parsed successfully — {count} environments will change.",
    description:
      "Review section success line when only environments change (w9/095, plural)",
  },
  "blueprints.previewValidWithEnvironments_one": {
    message:
      "Blueprint file parsed successfully — {count} resource and {environments} will change.",
    description:
      "Review section success line: changing resources (singular) and blueprints.previewEnvironmentCount (w9/095)",
  },
  "blueprints.previewValidWithEnvironments_other": {
    message:
      "Blueprint file parsed successfully — {count} resources and {environments} will change.",
    description:
      "Review section success line: changing resources (plural) and blueprints.previewEnvironmentCount (w9/095)",
  },
  "blueprints.previewEnvironmentCount_one": {
    message: "{count} environment",
    description:
      "The changing environments inside blueprints.previewValidWithEnvironments (singular)",
  },
  "blueprints.previewEnvironmentCount_other": {
    message: "{count} environments",
    description:
      "The changing environments inside blueprints.previewValidWithEnvironments (plural)",
  },
  "blueprints.errorAtLineColumn": {
    message: "line {line}, column {column}",
    description: "Source location beside a Blueprint validation error (w4/151)",
  },
  "blueprints.errorAtLine": {
    message: "line {line}",
    description:
      "Source location beside a Blueprint validation error when only the line is known (w4/151)",
  },
  "blueprints.previewNoChanges": {
    message:
      "Blueprint file parsed successfully — no changes. Every resource already matches this file.",
    description:
      "Review section success line when every planned action is a no-op (w4/m138)",
  },
  "blueprints.previewOpCreate": {
    message: "Create",
    description:
      "Plan row badge: the resource does not exist yet and will be created",
  },
  "blueprints.previewOpUpdate": {
    message: "Update",
    description: "Plan row badge: an existing resource will be changed",
  },
  "blueprints.previewOpAssociate": {
    message: "Associate",
    description:
      "Plan row badge: an existing resource no Blueprint manages will be associated with this one (w36/m950)",
  },
  "blueprints.previewOpNoop": {
    message: "No change",
    description: "Plan row badge: the resource already matches the file",
  },
  "blueprints.previewOpError": {
    message: "Can't apply",
    description:
      "Plan row badge: the planner refused this resource (reason below)",
  },
  "blueprints.previewChangedFields": {
    message: "Changes: {fields}",
    description:
      "Plan row detail for an update: the changed field paths (never values)",
  },
  "blueprints.previewRenameDisk": {
    message: "Rename disk on {resource} from {from} to {to}",
    description:
      "Plan row detail: a service's disk gets another name, beside the lines for its size and mount path (w34-routine/628)",
  },
  "blueprints.previewKindService": {
    message: "Service",
    description: "Plan row resource kind",
  },
  "blueprints.previewKindPostgres": {
    message: "Postgres",
    description: "Plan row resource kind",
  },
  "blueprints.previewKindKeyValue": {
    message: "Key Value",
    description: "Plan row resource kind",
  },
  "blueprints.previewKindEnvGroup": {
    message: "Environment group",
    description: "Plan row resource kind",
  },
  "blueprints.previewKindBuildSource": {
    message: "Build source",
    description: "Plan row resource kind",
  },
  "blueprints.previewKindEnvironment": {
    message: "Environment",
    description: "Plan row resource kind: a projects[].environments[] entry",
  },
  "blueprints.previewServices": {
    message: "Services",
    description: "Review section plan group label — services in the manifest",
  },
  "blueprints.previewDatabases": {
    message: "Databases",
    description: "Review section plan group label — databases in the manifest",
  },
  "blueprints.previewKeyValue": {
    message: "Key Value",
    description:
      "Review section plan group label — key-value instances in the manifest",
  },
  "blueprints.previewEnvGroups": {
    message: "Environment Groups",
    description: "Review section plan group label — env groups in the manifest",
  },
  "blueprints.previewManualSyncNote": {
    message:
      "bex doesn't receive this repo's pushes, so later changes to your Blueprint file won't sync automatically. Sync the Blueprint after each change, or connect the repo through the GitHub app.",
    description:
      "Review section note for a repo whose pushes can't reach bex (the preview's autoSync is false): the Blueprint is created without auto-sync",
  },
  "blueprints.regionsDataCenter_one": {
    message:
      "{regions} in this file runs in bex's data center in {dataCenter}.",
    description:
      "Blueprint plan (the new Blueprint review, a sync waiting for approval): says once where the resources run whose Render region the file names. {regions} is the region slugs in code style, the first written `region: <slug>`; {dataCenter} is the data center's name (w10/m1021, ADR128) (one region)",
  },
  "blueprints.regionsDataCenter_other": {
    message: "{regions} in this file run in bex's data center in {dataCenter}.",
    description:
      "Blueprint plan (the new Blueprint review, a sync waiting for approval): says once where the resources run whose Render region the file names. {regions} is the region slugs in code style, the first written `region: <slug>`; {dataCenter} is the data center's name (w10/m1021, ADR128) (several regions)",
  },
  "blueprints.previewAutoSyncNote": {
    message:
      "All future updates to your Blueprint file on this branch will be synced automatically. You can pause auto-sync after creation.",
    description:
      "Review section note about auto-sync being enabled by default (Render parity)",
  },
  "blueprints.previewError": {
    message: "Couldn't load the Blueprint preview.",
    description:
      "Review section error shown when the preview query itself fails (network)",
  },
  // --- sync:false secret prompts (w8/m21, Render's create-time prompt) ---
  "blueprints.promptTitle": {
    message: "Secret values",
    description:
      "Review section — heading for the sync:false env var prompt inputs",
  },
  "blueprints.promptServiceGroup": {
    message: "{service} secret values",
    description:
      "Accessible fieldset label grouping one service's sync:false env var inputs under its create row",
  },
  "blueprints.promptHint": {
    message:
      "This Blueprint declares environment variables with sync: false — their values live only in bex, never in the repo. Set them now; they are seeded once and later syncs never overwrite them.",
    description: "sync:false prompt section helper text",
  },
  "blueprints.promptEmptyWarning": {
    message:
      "Blank values deploy as unset — the service may fail until you set them in its Environment tab.",
    description:
      "Warning below the sync:false inputs when at least one is blank",
  },
  "blueprints.promptGenerate": {
    message: "Generate",
    description:
      "Button beside an empty sync:false input to populate a random secret value (w6/196)",
  },
  "blueprints.promptGenerateFor": {
    message: "Generate value for {key}",
    description:
      "Accessible name of the Generate button beside an empty sync:false input; includes the visible Generate text (w6/196)",
  },
  "blueprints.promptShowValue": {
    message: "Show {key}",
    description:
      "Accessible name of the toggle button that reveals a masked sync:false input value (w6/196)",
  },
  "blueprints.promptHideValue": {
    message: "Hide {key}",
    description:
      "Accessible name of the toggle button that masks a revealed sync:false input value (w6/196)",
  },
  // --- Estimated pricing (Render's Blueprint pricing panel, w8/m18) ---
  "blueprints.pricingTitle": {
    message: "Estimated pricing",
    description: "Review section — estimated-pricing panel heading",
  },
  "blueprints.pricingSubtitle": {
    message:
      "Compute costs are prorated by the second. Billing occurs at the start of the month.",
    description:
      "Estimated-pricing panel subtitle explaining billing semantics (Render parity)",
  },
  "blueprints.pricingLineAmount": {
    message: "({tier}) ${amount} / month",
    description:
      "Estimated-pricing row amount — plan label + monthly dollar cost",
  },
  "blueprints.pricingLineBreakdown": {
    message: "Instance ${instance} + Disk ({gb} GB) ${storage}",
    description:
      "Estimated-pricing datastore row sub-line — instance vs provisioned-storage cost breakdown",
  },
  "blueprints.pricingVariable": {
    message: "Variable",
    description:
      "Estimated-pricing row amount for resources whose cost depends on runtime behavior",
  },
  "blueprints.pricingReasonAutoscaling": {
    message: "Autoscaling",
    description:
      "Estimated-pricing variable-row badge — service has autoscaling enabled",
  },
  "blueprints.pricingReasonMultiInstance": {
    message: "Multiple instances",
    description:
      "Estimated-pricing variable-row badge — service declares numInstances > 1",
  },
  "blueprints.pricingReasonCron": {
    message: "Cron job",
    description:
      "Estimated-pricing variable-row badge — cron jobs bill only while runs execute",
  },
  "blueprints.pricingTotalLabel": {
    message: "Total",
    description: "Estimated-pricing panel total row label",
  },
  "blueprints.pricingTotalAmount": {
    message: "${amount}{marker} per month",
    description:
      "Estimated-pricing panel total amount; marker is an asterisk when variable costs are excluded",
  },
  "blueprints.pricingExclusions": {
    message: "* Excluding {items}.",
    description:
      "Estimated-pricing footnote listing the variable costs excluded from the total",
  },
  "blueprints.pricingExcludeAutoscaling": {
    message: "autoscaling",
    description: "Excluded-cost phrase in the estimated-pricing footnote",
  },
  "blueprints.pricingExcludeMultiInstance": {
    message: "additional fixed instances",
    description: "Excluded-cost phrase in the estimated-pricing footnote",
  },
  "blueprints.pricingExcludeCron": {
    message: "cron jobs",
    description: "Excluded-cost phrase in the estimated-pricing footnote",
  },
  "blueprints.pricingEstimateNote": {
    message:
      "Estimate only — storage is priced on provisioned size; your invoice meters actual usage.",
    description:
      "Estimated-pricing disclaimer: forward estimate is an upper bound of metered billing",
  },
  "blueprints.generateButton": {
    message: "Generate Blueprint",
    description:
      "Generate Blueprint: the selection bar's, a resource row menu's and a project environment menu's entry that opens the Create Blueprint page (w3/m681)",
  },
  "blueprints.generatePageTitle": {
    message: "Create a new Blueprint from your services",
    description:
      "Create Blueprint page title and document title, opened from a selection bar or a resource row's menu (w3/m681)",
  },
  "blueprints.generatePageTitleEnvironment": {
    message: "Create a new Blueprint from {project} / {environment}",
    description:
      "Create Blueprint page title and document title, opened from a project environment's menu: the project and environment names",
  },
  "blueprints.generateBreadcrumb": {
    message: "Create Blueprint",
    description:
      "Topbar breadcrumb of the Create Blueprint page (/blueprint/generate)",
  },
  "blueprints.generateStepDownload": {
    message: "Download generated render.yaml",
    description: "Create Blueprint page: step 1 title",
  },
  "blueprints.generateIncludes_one": {
    message: "Includes {count} service:",
    description:
      "Create Blueprint page: step 1 sentence before the list of exported resource names (services, databases and Key Value all count)",
  },
  "blueprints.generateIncludes_other": {
    message: "Includes {count} services:",
    description:
      "Create Blueprint page: step 1 sentence before the list of exported resource names (services, databases and Key Value all count)",
  },
  "blueprints.generating": {
    message: "Generating render.yaml...",
    description: "Create Blueprint page: step 1 while render.yaml is generated",
  },
  "blueprints.generateCopiedLabel": {
    message: "Copied!",
    description:
      "Create Blueprint page: the Copy button's label for 2 seconds after copying render.yaml",
  },
  "blueprints.generateStepCommit": {
    message: "Add render.yaml to Git",
    description: "Create Blueprint page: step 2 title",
  },
  "blueprints.generateStepCommitBody": {
    message:
      "Commit render.yaml to the root directory of your repository and push to your Git provider.",
    description: "Create Blueprint page: step 2 text above the git commands",
  },
  "blueprints.generateStepConnect": {
    message: "Connect your new Blueprint",
    description: "Create Blueprint page: step 3 title",
  },
  "blueprints.generateStepConnectBody": {
    message: "Create a new Blueprint instance and connect your repository.",
    description: "Create Blueprint page: step 3 text, followed by a docs link",
  },
  "blueprints.generateSeeDocs": {
    message: "See the docs.",
    description: "Create Blueprint page: step 3 link to the Blueprint docs",
  },
  "blueprints.generateConnect": {
    message: "Connect a new Blueprint",
    description:
      "Create Blueprint page: step 3 button, opens the New Blueprint Instance page in a new tab",
  },
  "blueprints.generateHelpfulResources": {
    message: "Helpful Resources",
    description:
      "Create Blueprint page: heading of the links card beside the steps",
  },
  "blueprints.generateLearnBlueprints": {
    message: "Learn about Blueprints",
    description:
      "Create Blueprint page: link to the Blueprint docs in the Helpful Resources card",
  },
  "blueprints.snippetCopyFailed": {
    message: "Failed to copy",
    description:
      "Code snippet copy button tooltip for 2 seconds when clipboard write fails (Render CodeSnippet, w3/145)",
  },
  "blueprints.snippetExpand": {
    message: "Expand code snippet",
    description:
      "Accessible name of the button that opens a code snippet full height in a dialog (Render CodeSnippet, w3/145)",
  },
  "blueprints.snippetExpandedTitle": {
    message: "Code snippet",
    description:
      "Fallback dialog title when expanding a code snippet without a filename (w3/145)",
  },
  "blueprints.generateCopy": {
    message: "Copy",
    description: "Generate dialog — copy the yaml to the clipboard",
  },
  "blueprints.generateCopyFailed": {
    message:
      "Couldn't copy render.yaml. Allow clipboard access and try again, or download it.",
    description:
      "Toast when the browser refuses to copy the generated manifest to the clipboard",
  },
  "blueprints.generateDownload": {
    message: "Download render.yaml",
    description: "Generate dialog — download the manifest file",
  },
  "blueprints.generateError": {
    message: "Couldn't generate the Blueprint",
    description: "Toast when the generate query fails",
  },
  // --- Empty state ---
  "blueprints.emptyTitle": {
    message: "You haven't created any Blueprint instances yet.",
    description: "Blueprints list empty-state heading",
  },
  "blueprints.emptyBody": {
    message:
      "Blueprints auto-register whenever you deploy a repo-backed render.yaml. Once deployed, your stack appears here and you can sync or validate it.",
    description:
      "Blueprints list empty-state body explaining auto-registration",
  },
  // --- Loading / error ---
  "blueprints.errorTitle": {
    message: "We couldn't load your Blueprints",
    description:
      "Title in place of the Blueprints list when it could not be read; Render's words (w6/478)",
  },
  // --- Status badges ---
  "blueprints.statusActive": {
    message: "Active",
    description: "Blueprint status badge — row is active",
  },
  "blueprints.statusInSync": {
    message: "In Sync",
    description: "Blueprint status badge — git-connected and in sync",
  },
  "blueprints.statusSyncing": {
    message: "Syncing",
    description: "Blueprint status badge — sync in progress",
  },
  "blueprints.statusError": {
    message: "Error",
    description: "Blueprint status badge — last sync failed",
  },
  "blueprints.statusPaused": {
    message: "Paused",
    description: "Blueprint status badge — auto-sync paused",
  },
  "blueprints.statusUnknown": {
    message: "{status}",
    description: "Blueprint status badge fallback — raw status value",
  },
  "blueprints.resourceSuffixLabel": {
    message: "Resource name suffix",
    description:
      "Tooltip and screen-reader label of the suffix shown beside a Blueprint's name in the list and on its detail page (w8/m153)",
  },
  // --- Detail page ---
  "blueprints.metaRepo": {
    message: "Repository",
    description: "Blueprint detail metadata label",
  },
  "blueprints.metaCreated": {
    message: "Created",
    description: "Blueprint detail metadata label",
  },
  "blueprints.metaUpdated": {
    message: "Last synced",
    description: "Blueprint detail metadata label",
  },
  "blueprints.detailsTitle": {
    message: "Details",
    description:
      "Blueprint Settings page: title of bex's card of read-only facts (repository, created, last synced) under Render's Settings card (w3/m679)",
  },
  "blueprints.settingsNameHint": {
    message: "A unique name for your Blueprint.",
    description:
      "Blueprint Settings card: help under Blueprint Name (Render's copy, w3/m679)",
  },
  "blueprints.settingsRequired": {
    message: "Required",
    description:
      "Blueprint Settings card: shown under a row left empty (Render's copy, w3/m679)",
  },
  "blueprints.settingsNameTaken": {
    message: "Name already in use",
    description:
      "Blueprint Settings card: shown under Blueprint Name when another Blueprint of the workspace has the name (Render's copy, w3/m679)",
  },
  "blueprints.settingsAutoSync": {
    message: "Auto Sync",
    description:
      "Blueprint Settings card: the Auto Sync row's label (Render's copy, w3/m679)",
  },
  "blueprints.settingsAutoSyncHint": {
    message:
      'Automatically sync changes to your Blueprint file? Select "No" to handle syncs manually.',
    description:
      "Blueprint Settings card: help under Auto Sync; quotes the No option (Render's copy, w3/m679)",
  },
  "blueprints.settingsYes": {
    message: "Yes",
    description:
      "Blueprint Settings card: Auto Sync option, on (Render's copy, w3/m679)",
  },
  "blueprints.settingsNo": {
    message: "No",
    description:
      "Blueprint Settings card: Auto Sync option, off (Render's copy, w3/m679)",
  },
  "blueprints.settingsBranch": {
    message: "Branch",
    description: "Blueprint Settings card: the Branch row's label (w3/m679)",
  },
  "blueprints.settingsBranchHint": {
    message: "The Git branch to build and deploy.",
    description:
      "Blueprint Settings card: help under Branch (Render's copy, w3/m679)",
  },
  "blueprints.settingsBranchNotFound": {
    message: "Branch not found in this repository. Choose another branch.",
    description:
      "Blueprint Settings card: shown under Branch when the repository has no such branch (Render's copy, w3/m679)",
  },
  "blueprints.settingsPath": {
    message: "Blueprint Path",
    description:
      "Blueprint Settings card: the Blueprint Path row's label (Render's copy, w3/m679)",
  },
  "blueprints.settingsPathHint": {
    message:
      "The path to the Blueprint file in your repo (e.g., infra/render.yaml). Defaults to render.yaml at the root of your repository.",
    description:
      "Blueprint Settings card: help under Blueprint Path (Render's copy, w3/m679)",
  },
  "blueprints.settingsFileNotFound": {
    message:
      'Blueprint file "{path}" not found on "{branch}" branch. Please check that the file exists on this branch.',
    description:
      "Blueprint Settings card: shown under Branch or Blueprint Path when the Blueprint file is not at that path on that branch (Render's copy, w3/m679)",
  },
  "blueprints.settingsUpdateFailed": {
    message: "Failed to update Blueprint. Please try again.",
    description:
      "Blueprint Settings card: shown under a row whose save failed with no reason from the server (Render's copy, w3/m679)",
  },
  "blueprints.disconnectNoSync": {
    message:
      "Resources will no longer sync automatically from your Blueprint file.",
    description:
      "Disconnect Blueprint modal: first sentence (Render's copy, w3/m679)",
  },
  "blueprints.disconnectKeeps": {
    message:
      "This will not delete the file itself. This will not delete the managed resources. You can always connect your file later from the Blueprint page.",
    description:
      "Disconnect Blueprint modal: second sentence (Render's copy, w3/m679)",
  },
  "blueprints.managedWarningTitle": {
    message: "This resource is managed by a Blueprint",
    description:
      "Title of the warning in the delete dialog of a resource a Blueprint manages (Render's copy, w1/294)",
  },
  "blueprints.managedWarningBody": {
    message:
      "To prevent this resource from being recreated after deletion, first remove it from Blueprint {blueprint} or disconnect the Blueprint entirely.",
    description:
      "Body of that warning; {blueprint} is a link to the Blueprint, by its name",
  },
  "blueprints.managedWarningProjectTitle": {
    message: "Some of these resources are managed by a Blueprint",
    description:
      "Title of the same warning in a project's delete dialog, once for each Blueprint that manages something in it (w6/522)",
  },
  "blueprints.managedWarningProjectBody": {
    message:
      "To prevent these resources from being recreated after deletion, first remove them from Blueprint {blueprint} or disconnect the Blueprint entirely.",
    description:
      "Body of that warning (Render's words, w6/522); {blueprint} is a link to the Blueprint, by its name",
  },
  "blueprints.disconnectConfirm": {
    message: "Are you sure you want to disconnect your Blueprint spec {name}?",
    description:
      "Disconnect Blueprint modal: the question, with the Blueprint's name in bold (Render's copy, w3/m679)",
  },
  "blueprints.resourcesEmpty": {
    message: "No resources managed by this Blueprint",
    description:
      "A Blueprint's Resources page when it manages nothing, Render's words (w3/m680)",
  },
  "blueprints.resourcesRepoInaccessibleHeading": {
    message: "bex cannot access the following repo:",
    description:
      "A Blueprint's Resources page when its newest sync failed because the repository is gone or unreadable (Render's 'Render cannot access the following repo:', w3/143)",
  },
  "blueprints.resourcesRepoInaccessibleBody": {
    message:
      "Please make sure the repository exists, or if this is a private repository, connect your Git provider to bex.",
    description:
      "A Blueprint's Resources page when its newest sync failed because the repository is gone or unreadable, below the repository URL (Render's copy, w3/143)",
  },
  "blueprints.resourcesFileProblems_one": {
    message: "There was a problem syncing with your Blueprint file:",
    description:
      "A Blueprint's Resources page when its newest sync failed on its file: the line above the file's errors, Render's 'There was a problem' / 'There were a few problems' (w3/m680)",
  },
  "blueprints.resourcesFileProblems_other": {
    message: "There were a few problems syncing with your Blueprint file:",
    description:
      "A Blueprint's Resources page when its newest sync failed on its file: the line above the file's errors, Render's 'There was a problem' / 'There were a few problems' (w3/m680)",
  },
  "blueprints.colBuildSourceName": {
    message: "Build Source Name",
    description:
      "A Blueprint's Resources page: the Build Sources table's name column, Render's 'Build Source Name' (w3/m680)",
  },
  "blueprints.colBuildSourceLatestBuild": {
    message: "Latest build",
    description:
      "A Blueprint's Resources page: the Build Sources table's latest build column, Render's 'Latest build' (w3/142)",
  },
  "blueprints.buildSourceUnlinked": {
    message: "Unlinked",
    description:
      "A Blueprint's Build Sources table: badge on a build source no service builds from, Render's 'Unlinked' (w3/m680)",
  },
  "blueprints.buildSourcesUngrouped": {
    message: "Ungrouped",
    description:
      "A Blueprint's Build Sources table: the row over the build sources in no project, Render's 'Ungrouped' (w3/m680)",
  },
  // --- Syncs (w3/m678) ---
  "blueprints.syncHistoryEmpty": {
    message: "No syncs yet.",
    description: "Syncs page: no syncs yet, Render's wording (w3/m678)",
  },
  "blueprints.detachPreviewTitle": {
    message: "Resources will stop being managed",
    description: "Blueprint resource detachment notice.",
  },
  "blueprints.detachEstimateNote": {
    message: "Their costs are not included in the estimate below.",
    description:
      "Detached resources are outside the proposed manifest estimate.",
  },
  "blueprints.detachWarning": {
    message:
      "These resources remain running and may continue to incur charges. This Blueprint will no longer manage them.",
    description: "Blueprint resource detachment notice.",
  },
  "blueprints.manifestTitle": {
    message: "render.yaml manifest",
    description: "Blueprint detail section heading for the stored manifest",
  },
  // --- A sync's page (w3/m678) ---
  "blueprints.plannedActions": {
    message: "Planned changes",
    description:
      "A sync's page: accessible label of its list of planned actions (w3/m678)",
  },
  "blueprints.plannedManualEnvVars": {
    message:
      "These values are not in the Blueprint file (sync: false). Enter them to approve.",
    description:
      "A waiting sync's page: intro to the fields for the sync: false values approving it needs (w3/m678)",
  },
  "blueprints.plannedManualEnvVarLabel": {
    message: "{service}: {key}",
    description:
      "A waiting sync's page: label of one sync: false value's field (w3/m678)",
  },
  "blueprints.plannedApprove": {
    message: "Approve",
    description:
      "A waiting sync's page: the button that applies the planned sync, Render's Approve (w3/m678)",
  },
  "blueprints.plannedChanged": {
    message:
      "Someone planned this Blueprint again. Review the newest plan, then approve it.",
    description:
      "A sync's page: inline alert when the plan on screen was replaced before it was approved (BLUEPRINT_PLAN_CHANGED)",
  },
  "blueprints.plannedReplanFailed": {
    message: "Could not plan a new sync",
    description:
      "Sync Error banner: Manual sync could not plan a sync and the server gave no reason (w3/m678)",
  },
  // --- Sync action ---
  "blueprints.syncButton": {
    message: "Manual sync",
    description:
      "The Blueprint header's one action, Render's Manual sync: plans a sync and opens its page (w3/m678)",
  },
  // --- Update action ---
  "blueprints.editField": {
    message: "Edit {field}",
    description: "Aria label for the inline-edit pencil button",
  },
  "blueprints.pathInvalid": {
    message:
      "Must be a clean repository-relative .yaml or .yml path (no leading slash, no '..').",
    description: "Inline path editor client-side validation message",
  },
  "blueprints.updateSuccess": {
    message: "Blueprint updated",
    description: "Toast shown after a successful updateBlueprint call",
  },
  // --- Disconnect action ---
  "blueprints.disconnectButton": {
    message: "Disconnect Blueprint",
    description:
      "Blueprint Settings page: the critical button that opens the Disconnect Blueprint modal (Render's copy, w3/m679)",
  },
  "blueprints.disconnectTitle": {
    message: "Disconnect Blueprint",
    description: "Disconnect Blueprint modal title (Render's copy, w3/m679)",
  },
  "blueprints.disconnectAction": {
    message: "Disconnect Blueprint",
    description:
      "Disconnect Blueprint modal: the critical confirm button (Render's copy, w3/m679)",
  },
  "blueprints.disconnectCancel": {
    message: "Cancel",
    description: "Disconnect confirm dialog cancel button label",
  },
  "blueprints.disconnectSuccess": {
    message: "Blueprint disconnected",
    description: "Toast shown after a successful disconnectBlueprint call",
  },
  "blueprints.disconnectError": {
    message: "Disconnect failed",
    description: "Toast shown when disconnectBlueprint returns an error",
  },
  "blueprints.disconnectBusy": {
    message: "A sync is currently applying — retry disconnect after it settles",
    description:
      "Toast shown when disconnectBlueprint refuses with BLUEPRINT_SYNC_BUSY",
  },
  // --- Validate action ---
  "blueprints.validateTitle": {
    message: "Validate",
    description: "Validate panel section heading",
  },
  "blueprints.validateRun": {
    message: "Run validate",
    description: "Validate panel button label",
  },
  "blueprints.validateValid": {
    message: "Manifest is valid — no errors found.",
    description: "Validate result: manifest parsed successfully",
  },
  "blueprints.validateInvalid": {
    message: "Manifest has errors:",
    description:
      "Validate result: manifest has parse errors — followed by the error list",
  },
  "blueprints.validateNoResult": {
    message: "No result yet.",
    description: "Validate panel placeholder before first run",
  },
  "blueprints.stateCreated": {
    message: "Awaiting approval",
    description:
      "Sync state (and Blueprint status) created: a planned sync waiting for approval (w2/m256); never a queued run.",
  },
  "blueprints.stateRunning": {
    message: "Running",
    description: "Sync-run state: the run is in progress.",
  },
  "blueprints.stateSuccess": {
    message: "Success",
    description: "Sync-run state: the run completed successfully.",
  },
  "blueprints.createNameDescription": {
    message: "A unique name for this Blueprint instance.",
    description: "Create-Blueprint Name row description",
  },
  "blueprints.createBlockedSource": {
    message: "Choose a repository to continue.",
    description:
      "Create-Blueprint action bar: why Deploy is held while no repository is chosen",
  },
  "blueprints.createBlockedBranch": {
    message: "Enter a branch to continue.",
    description:
      "Create-Blueprint action bar: why Deploy is held while the branch is empty",
  },
  "blueprints.createBlockedReviewing": {
    message: "Reviewing the Blueprint file…",
    description:
      "Create-Blueprint action bar: why Deploy is held while the Blueprint file is being reviewed",
  },
  "blueprints.createBlockedReview": {
    message: "Resolve the problems the review found to continue.",
    description:
      "Create-Blueprint action bar: why Deploy is held while the review found problems in the Blueprint file",
  },
  "blueprints.navResources": {
    message: "Resources",
    description:
      "Blueprint sidebar entry and page heading for the resources the Blueprint manages (Render's Resources, /blueprints/<id>/resources, w3/m677)",
  },
  "blueprints.navSyncs": {
    message: "Syncs",
    description:
      "Blueprint sidebar entry and page heading for the Blueprint's syncs (Render's Syncs, /blueprints/<id>/syncs, w3/m677)",
  },
  "blueprints.navSettings": {
    message: "Settings",
    description:
      "Blueprint sidebar entry and page heading for the Blueprint's settings (Render's Settings, /blueprints/<id>/settings, w3/m677)",
  },
  "blueprints.resourcesViewSyncs": {
    message: "Go to Syncs",
    description:
      "Link from a Blueprint's empty Resources page to its Syncs page, where the waiting plan or the failed sync is (w3/m677)",
  },
  "blueprints.syncViewDetails": {
    message: "View details",
    description:
      "Sync card: link to the sync's own page (Render's View details, w3/m678)",
  },
  "blueprints.syncsLoadMore": {
    message: "Load more",
    description:
      "Syncs page: button reading the next page of older syncs (w3/m678)",
  },
  "blueprints.syncsLoadMoreError": {
    message: "Couldn't load older syncs.",
    description:
      "Syncs page: toast when reading an older page of syncs fails (w3/m678)",
  },
  "blueprints.syncPageTitle": {
    message: "Sync: {sha}",
    description:
      "A sync's page heading, Render's 'Sync: <short commit id>'; {sha} is the 7-character commit id (w3/m678)",
  },
  "blueprints.syncPageTitleNoCommit": {
    message: "Sync",
    description:
      "A sync's page heading when the sync read no commit, Render's 'Sync' (w3/m678)",
  },
  "blueprints.syncDocumentTitle": {
    message: "Sync",
    description:
      "Document title's page name on a sync's page: 'Sync ・ <name> ・ Blueprint' (w3/m678)",
  },
  "blueprints.syncUpToDate": {
    message: "Resources already up to date",
    description:
      "A sync's page when its plan has no actions, Render's wording (w3/m678)",
  },
  "blueprints.syncNotFullySynced": {
    message: "We weren't able to fully sync these resources.",
    description:
      "A failed sync's page with no actions and no errors, Render's critical line (w3/m678)",
  },
  "blueprints.syncNotFullySyncedBody": {
    message: "If you continue to see this error, {support}.",
    description:
      "Under blueprints.syncNotFullySynced: what to do if it keeps happening (w3/m678)",
  },
  "blueprints.syncActionsNotRecorded": {
    message:
      "This sync was recorded before syncs kept their actions, so they can't be shown.",
    description:
      "A sync's page for a sync recorded before every sync kept its actions (w3/m678)",
  },
  "blueprints.syncActionCreate": {
    message: "Create {kind} {name}",
    description:
      "A sync's planned action: create a resource; {kind} is its kind label, {name} its name, drawn bold (w3/m678)",
  },
  "blueprints.syncActionUpdate": {
    message: "Update {kind} {name}",
    description:
      "A sync's planned action: change a resource; {kind} is its kind label, {name} its name (w3/m678)",
  },
  "blueprints.syncActionDetach": {
    message: "Stop managing {kind} {name}",
    description:
      "A sync's planned action: stop managing a resource the file no longer names; {kind}, {name} (w3/m678)",
  },
  "blueprints.syncActionAssociate": {
    message: "Associate {kind} {name} with this Blueprint",
    description:
      "A sync's planned action: bring an existing resource no Blueprint manages under this one, Render's Capture* sentence; {kind} is its kind label, {name} its name (w36/m950)",
  },
  "blueprints.syncActionError": {
    message: "Can't apply {kind} {name}",
    description:
      "A sync's planned action the planner refused; {kind}, {name}; the reason follows (w3/m678)",
  },
  "blueprints.syncActionDetachNote": {
    message: "It keeps running and may incur charges.",
    description:
      "Under a 'stop managing' action: the resource is not deleted (w3/m678)",
  },
  "blueprints.syncActionNotApplied": {
    message: "Not applied",
    description:
      "Accessible name of the state icon of an action a failed sync ended before reaching (w8-routine/m1000)",
  },
  "blueprints.syncActionStateUnknown": {
    message: "State unknown",
    description:
      "Accessible name of a planned action's state icon when bex can't say which state it reached (a failed sync's actions, w3/m678)",
  },
  "blueprints.syncApproveFailed": {
    message: "Couldn't approve this sync. Try again.",
    description:
      "A sync's page: inline alert when Approve fails without the server's reason, Render's wording (w3/m678)",
  },
  "blueprints.syncNotFound": {
    message:
      "This sync doesn't exist. A planned sync is deleted once a newer plan replaces it, or if it isn't approved within 24 hours.",
    description:
      "A sync's page for an id that is not one of this Blueprint's syncs, e.g. a plan a newer plan replaced or one deleted after 24 hours (w3/m678, w34-routine/245)",
  },
  "blueprints.syncErrorBannerTitle": {
    message: "Sync Error",
    description:
      "Title of Render's dismissible banner when Manual sync could not plan a sync (w3/m678)",
  },
  "blueprints.syncErrorBannerDismiss": {
    message: "Dismiss",
    description:
      "Accessible name of the Sync Error banner's close button (w3/m678)",
  },
  "blueprints.syncErrorsIntro_one": {
    message: "There was a problem syncing with your Blueprint:",
    description:
      "A sync's page: the line above its errors, Render's 'There was a problem' / 'There were a few problems' (w3/m678)",
  },
  "blueprints.syncErrorsIntro_other": {
    message: "There were a few problems syncing with your Blueprint:",
    description:
      "A sync's page: the line above its errors, Render's 'There was a problem' / 'There were a few problems' (w3/m678)",
  },

  // --- Sync action sentences, inline file errors & scroll (w3/m719) ---
  "blueprints.syncTypeWebService": {
    message: "web service",
    description:
      "Sync action sentence: service type label for web_service (Render lowercase, w3/m719)",
  },
  "blueprints.syncTypePrivateService": {
    message: "private service",
    description:
      "Sync action sentence: service type label for private_service (Render lowercase, w3/m719)",
  },
  "blueprints.syncTypeBackgroundWorker": {
    message: "background worker",
    description:
      "Sync action sentence: service type label for background_worker (Render lowercase, w3/m719)",
  },
  "blueprints.syncTypeCronJob": {
    message: "cron job",
    description:
      "Sync action sentence: service type label for cron_job (Render lowercase, w3/m719)",
  },
  "blueprints.syncTypeStaticSite": {
    message: "static site",
    description:
      "Sync action sentence: service type label for static_site (Render lowercase, w3/m719)",
  },
  "blueprints.syncTypeService": {
    message: "service",
    description:
      "Sync action sentence: fallback service type label when serviceType is unknown (w3/m719)",
  },
  "blueprints.syncTypePostgres": {
    message: "database",
    description:
      "Sync action sentence: resource kind label for Postgres (Render's 'database', w3/m719)",
  },
  "blueprints.syncTypeBuildSource": {
    message: "build source",
    description:
      "Sync action sentence: resource kind label for build source (w3/m719)",
  },
  "blueprints.syncTypeEnvGroup": {
    message: "environment group",
    description:
      "Sync action sentence: resource kind label for environment group (w3/m719)",
  },
  "blueprints.syncTypeEnvironment": {
    message: "environment",
    description:
      "Sync action sentence: resource kind label for environment (w3/m719)",
  },
  "blueprints.syncActionCreateWithBuildSource": {
    message: "Create {resource} using build source {buildSource}",
    description:
      "Sync action sentence: create a service linked to a build source (Render JL, w3/m719)",
  },
  "blueprints.syncActionUpdateFieldTo": {
    message: "Update {resource} {field} to {value}",
    description:
      "Sync action sentence: update a resource field to a non-secret value (Render _L, w3/m719)",
  },
  "blueprints.syncActionUpdateField": {
    message: "Update {resource} {field}",
    description:
      "Sync action sentence: update a resource field without a target value (Render WR / pre-t002 fallback, w3/m719)",
  },
  "blueprints.syncActionRemoveReplica": {
    message: "Remove read replica {replica} from {database}",
    description: "Remove a named Postgres read replica during a Blueprint sync",
  },
  "blueprints.syncActionAddReplica": {
    message: "Add read replica {replica} to {database}",
    description: "Add a named Postgres read replica during a Blueprint sync",
  },
  "blueprints.syncActionUpdateDiskSize": {
    message: "Update {resource} disk size from {from} GB to {to} GB",
    description:
      "Sync action sentence: grow Postgres disk size from X GB to Y GB (Render PL, w3/m719); the plan review also shows it for a service's disk",
  },
  "blueprints.syncActionEnableSetting": {
    message: "Enable {setting} on {resource}",
    description:
      "Sync action sentence: enable a boolean feature on a resource (Render NL/RL/zL/gR/hR, w3/m719)",
  },
  "blueprints.syncActionDisableSetting": {
    message: "Disable {setting} on {resource}",
    description:
      "Sync action sentence: disable a boolean feature on a resource (Render NL/RL/zL/gR/hR, w3/m719)",
  },
  "blueprints.syncActionDefaultMaintenancePage": {
    message: "Use the default maintenance page for {resource}",
    description:
      "Blueprint sync action shown when a service returns to the default maintenance page",
  },
  "blueprints.syncActionUpdateMaintenanceUri": {
    message: "Update maintenance mode URI on {resource} to {value}",
    description:
      "Sync action sentence: update maintenance mode URI (Render _R, w3/m719)",
  },
  "blueprints.syncActionAddDisk": {
    message: "Add disk to {resource} mounted at {value}",
    description:
      "Sync action sentence: add disk mounted at path (Render bR, w3/m719)",
  },
  "blueprints.syncActionUpdateDisk": {
    message: "Update disk on {resource} to be mounted at {value}",
    description:
      "Sync action sentence: update disk mount path (Render xR, w3/m719)",
  },
  "blueprints.syncActionAddAutoscaling": {
    message: "Add autoscaling to {resource} · {value}",
    description:
      "Sync action sentence: add autoscaling policy (Render ER, w3/m719)",
  },
  "blueprints.syncActionUpdateAutoscaling": {
    message: "Update autoscaling for {resource} · {value}",
    description:
      "Sync action sentence: update autoscaling policy (Render DR, w3/m719)",
  },
  "blueprints.syncActionRemoveAutoscaling": {
    message: "Remove autoscaling from {resource}",
    description:
      "Sync action sentence: remove autoscaling policy (Render DR, w3/m719)",
  },
  "blueprints.syncActionAddBuildFilter": {
    message: "Add build filter to {resource}",
    description: "Sync action sentence: add build filter (Render CR, w3/m719)",
  },
  "blueprints.syncActionUpdateBuildFilter": {
    message: "Update build filter for {resource}",
    description:
      "Sync action sentence: update build filter (Render wR, w3/m719)",
  },
  "blueprints.syncActionRemoveBuildFilter": {
    message: "Remove build filter from {resource}",
    description:
      "Sync action sentence: remove build filter (Render wR, w3/m719)",
  },
  "blueprints.syncActionUpdateBuildSource": {
    message: "Update {resource} build source to {buildSource}",
    description:
      "Sync action sentence: link service to build source (Render SL, w3/m719)",
  },
  "blueprints.syncActionRemoveBuildSource": {
    message: "Remove build source {buildSource} from {resource}",
    description:
      "Sync action sentence: detach build source from service (Render CL, w3/m719)",
  },
  "blueprints.syncActionUpdateImageFromTo": {
    message: "Update image for {resource} from {from} to {to}",
    description:
      "Sync action sentence: update service image from before to after (Render UpdateServiceImage, w3/m719)",
  },
  "blueprints.syncActionUpdateImageTo": {
    message: "Update image for {resource} to {to}",
    description:
      "Sync action sentence: update service image to target URL (Render UpdateServiceImage, w3/m719)",
  },
  "blueprints.syncActionRemoveImage": {
    message: "Remove image from {resource}",
    description:
      "Sync action sentence: remove image from service (Render UpdateServiceImage, w3/m719)",
  },
  "blueprints.syncActionUpdateBuildFromTo": {
    message: "Update build for {resource} from {from} to {to}",
    description:
      "Sync action sentence: the sync deploys another build of the service's build source than the one a rollback runs; from and to are build ids (w34-routine/644)",
  },
  "blueprints.syncActionUpdateCommitFromTo": {
    message:
      "Update commit for {resource} from {from} to the latest on {branch}",
    description:
      "Sync action sentence: the sync builds the latest commit on the service's branch, ending a rollback; from is the short id of the commit the rollback runs, branch a Git branch (w34-routine/650)",
  },
  "blueprints.syncActionAddEnvGroup": {
    message: "Add environment group {group} to {resource}",
    description: "Service environment change in a Blueprint sync review",
  },
  "blueprints.syncActionCreateEnvVar": {
    message: "Create environment variable with key {key} for {resource}",
    description: "Service environment change in a Blueprint sync review",
  },
  "blueprints.syncActionUpdateEnvVar": {
    message: "Update environment variable with key {key} for {resource}",
    description: "Service environment change in a Blueprint sync review",
  },
  "blueprints.syncActionReleaseEnvVar": {
    message: "Stop managing {key} and keep it on {resource}",
    description: "Service environment change in a Blueprint sync review",
  },
  "blueprints.syncActionPossibleEnvChanges": {
    message: "Environment variables may change for {resource}",
    description: "Service environment change in a Blueprint sync review",
  },
  "blueprints.syncActionUpdateEnvVars": {
    message: "Update environment variables for {resource}",
    description:
      "Sync action sentence: update environment variables without revealing values (w3/m719)",
  },
  "blueprints.syncActionAddEnvironment": {
    message: "Add {resource} to the {to} environment",
    description:
      "Sync action sentence: add resource to an environment (Render kL, w3/m719)",
  },
  "blueprints.syncActionUpdateEnvironment": {
    message: "Update {resource} environment from {from} to {to}",
    description:
      "Sync action sentence: move resource between environments (Render kL, w3/m719)",
  },
  "blueprints.syncActionRemoveEnvironment": {
    message: "Remove {resource} from the {from} environment",
    description:
      "Sync action sentence: remove resource from its environment (Render kL, w3/m719)",
  },
  "blueprints.syncActionUpdateState": {
    message: "Update {resource} to {value}",
    description:
      "Sync action sentence: update environment state to isolated/unisolated/protected/unprotected (Render FR/IR, w3/m719)",
  },
  "blueprints.syncActionRename": {
    message: "Rename {resource} from {from} to {to}",
    description:
      "Sync action sentence: restore a renamed env group back to its declared name (w3/m719)",
  },
  "blueprints.syncSecondsValue": {
    message: "{seconds} seconds",
    description:
      "Sync action inline value: max shutdown delay in seconds (Render vR, w3/m719)",
  },
  "blueprints.syncEmptyValue": {
    message: "<empty>",
    description:
      "Sync action inline value: empty string marker (Render _L, w3/m719)",
  },
  "blueprints.syncSettingHighAvailability": {
    message: "high availability",
    description:
      "Sync action toggle setting name: high availability (Render NL, w3/m719)",
  },
  "blueprints.syncSettingStorageAutoscaling": {
    message: "storage autoscaling",
    description:
      "Sync action toggle setting name: storage autoscaling (Render RL, w3/m719)",
  },
  "blueprints.syncSettingConnectionPooling": {
    message: "connection pooling",
    description:
      "Sync action toggle setting name: connection pooling (Render zL, w3/m719)",
  },
  "blueprints.syncSettingSubdomain": {
    message: "default subdomain",
    description:
      "Sync action toggle setting name: default subdomain (Render hR equivalent, w3/m719)",
  },
  "blueprints.syncSettingMaintenanceMode": {
    message: "maintenance mode",
    description:
      "Sync action toggle setting name: maintenance mode (Render gR, w3/m719)",
  },
  "blueprints.syncFieldPlan": {
    message: "plan",
    description: "Sync action field label: plan (w3/m719)",
  },
  "blueprints.syncFieldRuntime": {
    message: "runtime",
    description: "Sync action field label: runtime (w3/m719)",
  },
  "blueprints.syncFieldRepo": {
    message: "repo",
    description: "Sync action field label: repo (w3/m719)",
  },
  "blueprints.syncFieldBranch": {
    message: "branch",
    description: "Sync action field label: branch (w3/m719)",
  },
  "blueprints.syncFieldBuilder": {
    message: "builder",
    description: "Sync action field label: builder (w3/m719)",
  },
  "blueprints.syncFieldRootDir": {
    message: "root directory",
    description: "Sync action field label: root directory (w3/m719)",
  },
  "blueprints.syncFieldBuildCommand": {
    message: "build command",
    description: "Sync action field label: build command (w3/m719)",
  },
  "blueprints.syncFieldStartCommand": {
    message: "start command",
    description: "Sync action field label: start command (w3/m719)",
  },
  "blueprints.syncFieldPreDeployCommand": {
    message: "pre-deploy command",
    description: "Sync action field label: pre-deploy command (w3/m719)",
  },
  "blueprints.syncFieldDockerCommand": {
    message: "Docker command",
    description: "Sync action field label: Docker command (w3/m719)",
  },
  "blueprints.syncFieldDockerfilePath": {
    message: "Dockerfile path",
    description: "Sync action field label: Dockerfile path (w3/m719)",
  },
  "blueprints.syncFieldDockerContext": {
    message: "base directory",
    description:
      "Sync action field label: base directory / Docker context (w3/m719)",
  },
  "blueprints.syncFieldRegistryCredential": {
    message: "registry credential",
    description: "Sync action field label: registry credential (w3/m719)",
  },
  "blueprints.syncFieldSchedule": {
    message: "schedule",
    description: "Sync action field label: schedule (w3/m719)",
  },
  "blueprints.syncFieldHealthCheckPath": {
    message: "health check path",
    description: "Sync action field label: health check path (w3/m719)",
  },
  "blueprints.syncFieldStaticPublishPath": {
    message: "static publish path",
    description: "Sync action field label: static publish path (w3/m719)",
  },
  "blueprints.syncFieldNumInstances": {
    message: "number of instances",
    description: "Sync action field label: number of instances (w3/m719)",
  },
  "blueprints.syncFieldMaxShutdownDelay": {
    message: "max shutdown delay",
    description: "Sync action field label: max shutdown delay (w3/m719)",
  },
  "blueprints.syncFieldAutoDeploy": {
    message: "auto-deploy setting",
    description: "Sync action field label: auto-deploy setting (w3/m719)",
  },
  "blueprints.syncFieldAutoDeployTrigger": {
    message: "auto-deploy-trigger setting",
    description:
      "Sync action field label: auto-deploy-trigger setting (Render WR, w3/m719)",
  },
  "blueprints.syncFieldInitialDeployHook": {
    message: "initial deploy hook",
    description: "Sync action field label: initial deploy hook (w3/m719)",
  },
  "blueprints.syncFieldPostgresVersion": {
    message: "Postgres version",
    description: "Sync action field label: Postgres major version (w3/m719)",
  },
  "blueprints.syncFieldMaxmemoryPolicy": {
    message: "maxmemory policy",
    description: "Sync action field label: maxmemory policy (w3/m719)",
  },
  "blueprints.syncFieldPersistenceMode": {
    message: "persistence mode",
    description: "Sync action field label: persistence mode (w3/m719)",
  },
  "blueprints.syncFieldDiskSize": {
    message: "disk size",
    description: "Sync action field label: disk size (w3/m719)",
  },
  "blueprints.syncFieldDisk": {
    message: "disk",
    description: "Sync action field label: disk (w3/m719)",
  },
  "blueprints.syncFieldAutoscaling": {
    message: "autoscaling",
    description: "Sync action field label: autoscaling (w3/m719)",
  },
  "blueprints.syncFieldRoutes": {
    message: "routes",
    description: "Sync action field label: routes (w3/m719)",
  },
  "blueprints.syncFieldHeaders": {
    message: "headers",
    description: "Sync action field label: headers (w3/m719)",
  },
  "blueprints.syncFieldIpAllowList": {
    message: "IP allowlist",
    description: "Sync action field label: IP allowlist (w3/m719)",
  },
  "blueprints.syncFieldDomains": {
    message: "domains",
    description: "Sync action field label: domains (w3/m719)",
  },
  "blueprints.syncFieldReadReplicas": {
    message: "read replicas",
    description: "Sync action field label: read replicas (w3/m719)",
  },
  "blueprints.syncFieldServiceType": {
    message: "service type",
    description: "Sync action field label: service type (w3/m719)",
  },
  "blueprints.syncFieldImage": {
    message: "image",
    description: "Sync action field label: image (w3/m719)",
  },
  "blueprints.syncFieldBuildSource": {
    message: "build source",
    description: "Sync action field label: build source (w3/m719)",
  },
  "blueprints.syncFieldEnvironment": {
    message: "environment",
    description: "Sync action field label: environment (w3/m719)",
  },
  "blueprints.syncFieldNetworkIsolation": {
    message: "network isolation",
    description: "Sync action field label: network isolation (w3/m719)",
  },
  "blueprints.errorFileLineSrError": {
    message: "Error:",
    description:
      "Screen-reader prefix before an inline error message on a YAML line (Render CodeSnippet, w3/m719)",
  },
  "blueprints.errorFileRegionLabel": {
    message: "Blueprint file with highlighted errors",
    description:
      "Accessible label for the Blueprint file inline error viewer (w3/m719)",
  },
  "blueprints.syncsLoadingMore": {
    message: "Loading older syncs…",
    description:
      "Syncs page: status text while infinite scroll fetches older syncs (w3/m719)",
  },
};

export default enBlueprints;
