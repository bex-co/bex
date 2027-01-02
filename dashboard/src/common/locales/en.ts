import type { TranslationEntry } from "@/i18n";

const enCommon: Record<string, TranslationEntry> = {
  "common.navRouter": {
    message: "Router",
    description: "Router navigation item",
  },
  "common.protectedConfirmationTitle": {
    message: "Protected environment confirmation required",
    description:
      "Title for the retry dialog shown after a protected environment blocks a destructive action",
  },
  "common.protectedConfirmationBody": {
    message:
      "{name} belongs to a protected environment. Type the exact command below to continue.",
    description:
      "Resource-neutral explanation for a protected environment confirmation gate",
  },
  "common.protectedConfirmationPrompt": {
    message: "Type {phrase} below to confirm.",
    description:
      "Prompt naming the server-issued protected environment confirmation phrase",
  },
  "common.confirmPhrasePrompt": {
    message: "To continue, type {phrase}",
    description:
      "Label above the typed-confirmation input in a phrase-gated confirm dialog.",
  },
  "common.close": {
    message: "Close",
    description:
      "Accessible name of the shared dialog's built-in close (X) button.",
  },
  "common.clearSearch": {
    message: "Clear search",
    description: "Accessible name of a search box's clear (X) button.",
  },
  "common.sidebarTitle": {
    message: "Sidebar",
    description: "Screen-reader title of the mobile navigation drawer.",
  },
  "common.sidebarMobileDescription": {
    message: "Displays the mobile sidebar.",
    description: "Screen-reader description of the mobile navigation drawer.",
  },
  "common.sidebarNavigation": {
    message: "Main menu",
    description:
      "Screen-reader name of the sidebar's navigation landmark. The screen reader adds its own word for navigation, so leave it out.",
  },
  "common.skipToMainContent": {
    message: "Skip to main content",
    description:
      "Label of the first-tab skip link that moves keyboard focus past the sidebar and header to the page content.",
  },
  "common.sidebarToggle": {
    message: "Toggle Sidebar",
    description:
      "Accessible name of the button that opens or collapses the navigation sidebar.",
  },
  "common.sidebarResize": {
    message: "Resize sidebar",
    description: "Accessible name of the sidebar's draggable resize separator.",
  },
  "common.sidebarDragHint": {
    message: "Drag to resize",
    description:
      "Tooltip on the edge of the expanded sidebar, first line: dragging the edge changes the sidebar's width.",
  },
  "common.sidebarCollapseHint": {
    message: "Click to collapse",
    description:
      "Tooltip on the edge of the expanded sidebar, second line; the shortcut key [ is drawn after it.",
  },
  "common.sidebarExpandHint": {
    message: "Expand sidebar",
    description:
      "Accessible name and tooltip of the edge of the collapsed sidebar; the shortcut key [ is drawn after it.",
  },
  "common.sidebarCollapse": {
    message: "Collapse",
    description:
      "Button at the foot of the sidebar that narrows the sidebar to its icons.",
  },
  "common.sidebarExpand": {
    message: "Expand",
    description:
      "Button at the foot of the collapsed sidebar that widens it again; in its tooltip the shortcut key [ is drawn after it.",
  },
  "common.commandSuggestions": {
    message: "Suggestions",
    description:
      "Accessible name of a search or picker results list (the command menu's listbox).",
  },
  "common.comboboxPlaceholder": {
    message: "Select an option",
    description:
      "Fallback placeholder of a searchable picker when its caller supplies none.",
  },
  "common.comboboxEmpty": {
    message: "No results found",
    description:
      "Fallback text when a searchable picker's filter matches no option.",
  },
  "common.comboboxUseCustom": {
    message: 'Press Enter to use "{value}"',
    description:
      "Hint under a picker's empty results: Enter keeps the typed value as entered. {value} is the typed text.",
  },
  "common.comboboxClear": {
    message: "Clear input",
    description: "Accessible name of a searchable picker's clear (X) button.",
  },
  "common.cancel": {
    message: "Cancel",
    description:
      "Generic Cancel button — dismisses a dialog or an inline form without saving.",
  },
  "common.pricePerRunMinute": {
    message: "${price}/min of run time",
    description:
      "A cron job's USD price per minute of run time, on a Change Compute Plan card (w4/546): it is billed per second only while a run executes; price is an API-supplied decimal without the currency symbol",
  },
  "common.pricePerMinute": {
    message: "${price}/min",
    description:
      "A cron job's USD price per minute of run time on a create-form plan card, short to fit beside the plan name; the form's hint says it is billed only while a run executes (w4/546). price is an API-supplied decimal without the currency symbol",
  },
  "common.pricePerMonth": {
    message: "${price}/month",
    description:
      "Monthly USD price shown on a resource plan card; price is an API-supplied decimal without the currency symbol",
  },
  "common.reviewChangesTitle": {
    message: "Apply changes?",
    description:
      "Title of Render's plan review dialog, shown before a compute or storage change applies (w3/m674)",
  },
  "common.reviewChangesTotal": {
    message: "Total",
    description:
      "Plan review dialog: the label of the monthly total under the priced lines",
  },
  "common.reviewEditComputePlan": {
    message: "Edit compute plan",
    description:
      "Plan review dialog: accessible name of the Compute plan line's Edit button, which returns to the plan picker",
  },
  "common.planUnavailable": {
    message: "Unavailable",
    description:
      "Shown in place of the price on a disabled plan card whose compute plan is paused (it cannot be selected for now); the server's full reason is the card's tooltip",
  },
  "common.planConnections_one": {
    message: "{formatted} connection",
    description:
      "A plan card's connection-limit line, under its RAM: the client connections the plan accepts (Render's Key Value cards read \"50 Connections\"); {formatted} is the locale-formatted count",
  },
  "common.planConnections_other": {
    message: "{formatted} connections",
    description:
      "A plan card's connection-limit line, under its RAM: the client connections the plan accepts (Render's Key Value cards read \"50 Connections\"); {formatted} is the locale-formatted count",
  },
  "common.protectedConfirmationRetry": {
    message: "Confirm and save",
    description:
      "Confirm button in the protected environment retry dialog raised by a settings save",
  },
  "common.protectedConfirmationCancel": {
    message: "Cancel",
    description:
      "Cancel button in the protected environment confirmation dialog",
  },
  "common.navEnvGroups": {
    message: "Environment Groups",
    description: "Workspace sidebar link to environment groups",
  },
  "common.navBuildSources": {
    message: "Build Sources",
    description: "Workspace sidebar link to build sources",
  },
  "common.navSandboxGroups": {
    message: "Sandbox Groups",
    description: "Workspace sidebar link to sandbox groups",
  },
  "common.appName": {
    message: "bex",
    description: "Product name shown in the dashboard chrome",
  },
  "common.headDescription": {
    message:
      "Deploy and operate applications on infrastructure you control with bex, the open-source, AI-native Render alternative.",
    description:
      "Generic dashboard description used in description, Open Graph, and Twitter metadata",
  },
  "common.headImageAlt": {
    message: "bex Dashboard logo",
    description: "Alternative text for the dashboard's generic social image",
  },
  "common.loading": {
    message: "Loading…",
    description: "Generic loading state label",
  },
  "common.topbarBreadcrumbs": {
    message: "Breadcrumbs",
    description: "Accessible label for the dashboard topbar hierarchy",
  },
  "common.topbarSearch": {
    message: "Search",
    description: "Open the workspace-wide topbar search",
  },
  "common.copy": {
    message: "Copy",
    description:
      "Accessible name and tooltip of Render's copy control, as on the Shell's SSH command (w1/250)",
  },
  "common.copied": {
    message: "Copied!",
    description:
      "Tooltip of Render's copy control for 2 s after a click (w1/250)",
  },
  "common.copyCode": {
    message: "Copy code",
    description: "Accessible name of the copy button on a code block",
  },
  "common.topbarSearchPlaceholder": {
    message: "Search pages and resources…",
    description: "Placeholder in the workspace-wide topbar command search",
  },
  "common.topbarSearchDescription": {
    message: "Search dashboard pages and workspace resources.",
    description: "Accessible description for the topbar command search",
  },
  "common.someResourcesUnloaded": {
    message: "Some resources couldn't be loaded.",
    description:
      "Line in the search palette and on the Overview when one or more resource lists failed to load, so rows may be missing",
  },
  "common.topbarSearchEmpty": {
    message: "No matching pages or resources.",
    description: "Empty state in the workspace-wide topbar command search",
  },
  "common.copyField": {
    message: "Copy {field}",
    description:
      "Accessible name for a copy control when the caller only has a field label (m101/t014)",
  },
  "common.topbarShortcuts": {
    message: "Shortcuts",
    description:
      "Heading of the page links in the workspace-wide topbar search",
  },
  "common.topbarServices": {
    message: "Services",
    description:
      "Heading of the services, databases and Key Value instances in the topbar search",
  },
  "common.topbarSearchRecent": {
    message: "Recent searches",
    description:
      "Heading of the results opened last, in the topbar search before anything is typed",
  },
  "common.topbarSearchClearRecent": {
    message: "Clear recent",
    description:
      "Button that empties the topbar search's list of recent searches",
  },
  "common.topbarSearchForget": {
    message: "Remove {name} from recent searches",
    description:
      "Accessible name of the × beside one recent search; {name} is the search",
  },
  "common.topbarSearchAnything": {
    message: "Search for anything",
    description:
      "Placeholder in the topbar search before anything is typed, when there are no recent searches",
  },
  "common.topbarSearchShowAll": {
    message: "Show all {total} {kind}",
    description:
      "Button under a topbar search heading that lists only its best matches; {kind} is the heading in lower case, as in 'Show all 73 environment groups'",
  },
  "common.topbarSearchFilter": {
    message: "Filter results by kind",
    description:
      "Accessible name of the tabs above the topbar search results: All, then one per heading",
  },
  "common.topbarSearchUngrouped": {
    message: "Ungrouped services",
    description:
      "Where a service or datastore in no project lives, in a topbar search result",
  },
  "common.topbarSearchNever": {
    message: "Never",
    description:
      "When a project with no services last changed, in a topbar search result",
  },
  "common.topbarSearchServiceCount_one": {
    message: "{count} service",
    description: "How much a project holds, in a topbar search result (one)",
  },
  "common.topbarSearchServiceCount_other": {
    message: "{count} services",
    description: "How much a project holds, in a topbar search result",
  },
  "common.topbarNew": {
    message: "New",
    description: "Persistent topbar menu for creating a resource",
  },
  "common.topbarHelp": {
    message: "Help and resources",
    description: "Accessible label for the topbar help menu",
  },
  "common.topbarDocumentation": {
    message: "Documentation",
    description: "Topbar help-menu link to bex documentation",
  },
  "common.topbarApiReference": {
    message: "API reference",
    description: "Topbar help-menu link to the bex API reference",
  },
  "common.topbarMcpServer": {
    message: "MCP Server",
    description: "Topbar help-menu link to the bex MCP server docs",
  },
  "common.topbarCommunity": {
    message: "Community",
    description: "Topbar help-menu link to the bex community (Discord)",
  },
  "common.topbarFeedback": {
    message: "Feedback",
    description: "Topbar help-menu link to file feedback as a GitHub issue",
  },
  "common.topbarWorkspaceSettings": {
    message: "Workspace Settings",
    description: "Workspace-settings label in topbar navigation and search",
  },
  "common.searchShortcutEnvVarsDocs": {
    message: "Environment variables",
    description:
      "Search shortcut to the docs page on environment variables and secrets (Render's 'Environment variables' shortcut)",
  },
  "common.searchShortcutEnvVarsDocsDescription": {
    message: "Set environment variables and secrets for a service",
    description:
      "One-line description beside the environment variables docs search shortcut",
  },
  "common.searchShortcutCustomDomainsDocs": {
    message: "Custom domains",
    description: "Search shortcut to the custom domains docs page",
  },
  "common.searchShortcutCustomDomainsDocsDescription": {
    message: "Add a custom domain to a service",
    description:
      "One-line description beside the custom domains docs search shortcut",
  },
  "common.searchShortcutGitCredentials": {
    message: "Git credentials",
    description:
      "Search shortcut to Account Settings → Integrations, where GitHub is connected",
  },
  "common.searchShortcutGitCredentialsDescription": {
    message: "Connect GitHub",
    description:
      "One-line description beside the Git credentials search shortcut; bex connects GitHub only",
  },
  "common.searchShortcutDocuments": {
    message: "Compliance and documents",
    description:
      "Help-menu entry and search shortcut that open the Compliance and Documents page, as on Render",
  },
  "common.searchShortcutDocumentsDescription": {
    message: "View compliance and documents",
    description:
      "One-line description beside the Compliance and documents search shortcut",
  },
  "common.searchShortcutAuditLogs": {
    message: "Audit Logs",
    description: "Search shortcut to Workspace Settings → Audit Logs",
  },
  "common.searchShortcutAuditLogsDescription": {
    message: "Export audit logs",
    description: "One-line description beside the Audit Logs search shortcut",
  },
  "common.searchShortcutMetricsStreamDescription": {
    message: "Manage metrics in Observability",
    description:
      "One-line description beside the Metrics Stream search shortcut",
  },
  "common.searchShortcutLogStreamsDescription": {
    message: "Manage log streams in Observability",
    description: "One-line description beside the Log Streams search shortcut",
  },
  "common.searchShortcutOpenSandbox": {
    message: "Open sandbox",
    description:
      "One-line description beside a sandbox id pasted into the topbar search",
  },
  "common.searchShortcutOpenSnapshot": {
    message: "Open snapshot",
    description:
      "One-line description beside a sandbox snapshot id pasted into the topbar search",
  },
  "common.searchShortcutApiKeys": {
    message: "API Keys",
    description: "Search shortcut to Account Settings → API Keys",
  },
  "common.searchShortcutApiKeysDescription": {
    message: "Provision API keys",
    description: "One-line description beside the API Keys search shortcut",
  },
  "common.searchShortcutSshKeys": {
    message: "SSH Keys",
    description: "Search shortcut to Account Settings → SSH Public Keys",
  },
  "common.searchShortcutSshKeysDescription": {
    message: "Provision SSH public keys",
    description: "One-line description beside the SSH Keys search shortcut",
  },
  "common.searchShortcutCliTokens": {
    message: "CLI Tokens",
    description:
      "Search shortcut to Account Settings → Connected agents, which lists the CLI's tokens",
  },
  "common.searchShortcutCliTokensDescription": {
    message: "Review and revoke CLI tokens",
    description: "One-line description beside the CLI Tokens search shortcut",
  },
  "common.searchShortcutRegistryCredentials": {
    message: "Container Registry Credentials",
    description: "Search shortcut to Workspace Settings → Registry Credentials",
  },
  "common.searchShortcutRegistryCredentialsDescription": {
    message: "Manage credentials for external images",
    description:
      "One-line description beside the container registry credentials search shortcut",
  },
  "common.searchShortcutMcpServer": {
    message: "MCP Server",
    description: "Search shortcut to the MCP server docs page",
  },
  "common.searchShortcutMcpServerDescription": {
    message: "Manage your bex services from AI apps",
    description: "One-line description beside the MCP Server search shortcut",
  },
  "common.searchShortcutBuildSourcesDocs": {
    message: "Build Sources docs",
    description: "Search shortcut to the Build Sources docs page",
  },
  "common.searchShortcutBuildSourcesDocsDescription": {
    message: "Reuse builds across services",
    description:
      "One-line description beside the Build Sources docs search shortcut",
  },
  "common.topbarSwitchProject": {
    message: "Switch project",
    description: "Heading in a project breadcrumb dropdown",
  },
  "common.topbarSwitchEnvironment": {
    message: "Switch environment",
    description: "Heading in an environment breadcrumb dropdown",
  },
  "common.topbarSwitchService": {
    message: "Switch service",
    description: "Heading in a service breadcrumb dropdown",
  },
  "common.topbarSwitchSandboxGroup": {
    message: "Switch sandbox group",
    description: "Heading in a sandbox group breadcrumb dropdown",
  },
  "common.topbarSwitchWebhook": {
    message: "Switch webhook",
    description: "Heading in a webhook breadcrumb dropdown",
  },
  "common.topbarSwitchEnvGroup": {
    message: "Switch environment groups",
    description: "Heading in an environment group breadcrumb dropdown",
  },
  "common.topbarSwitchBlueprint": {
    message: "Switch Blueprint",
    description: "Heading in a Blueprint breadcrumb dropdown",
  },
  "common.topbarSwitchPage": {
    message: "Switch page",
    description:
      "Heading in the breadcrumb dropdown of a resource's own pages (Logs, Metrics, Settings, ...)",
  },
  "common.topbarSwitchDeploy": {
    message: "Switch deploy",
    description: "Heading in a deploy breadcrumb dropdown (w1/165)",
  },
  "common.topbarAllDeploys": {
    message: "All deploys",
    description: "Deploy breadcrumb menu link to the service's deploy list",
  },
  "common.topbarDeploysLoadError": {
    message: "Couldn't load deploys. Close and reopen to retry.",
    description:
      "Row in the deploy breadcrumb menu when the service's recent deploys could not be read; reopening the menu reads them again",
  },
  "common.topbarResourcesLoadError": {
    message: "Couldn't load some resources. Close and reopen to retry.",
    description:
      "Row in a breadcrumb menu (services, sandbox groups, webhooks, environment groups) when part of its list could not be read; reopening the menu reads it again",
  },
  "common.topbarAllResources": {
    message: "All resources",
    description: "Service breadcrumb menu link back to workspace resources",
  },
  "common.topbarProjectResource": {
    message: "Project",
    description: "Project kind label in workspace-wide search results",
  },
  "common.topbarServiceResource": {
    message: "Service",
    description: "Service kind label in workspace-wide search results",
  },
  "common.sudoCommandLabel": {
    message: "Sudo Command",
    description:
      "Input label on Render-style destructive type-to-confirm gates (live capture: docs/render-artifacts/workspace-lifecycle.md)",
  },
  "common.navIntegrationsGroup": {
    message: "Integrations",
    description:
      "Sidebar nav section label (webhooks, notifications) — Render's grouping",
  },
  "common.navNetworkingGroup": {
    message: "Networking",
    description:
      "Sidebar nav section label (network access) — Render's grouping (w3/155)",
  },
  "common.navNetworkAccess": {
    message: "Network Access",
    description:
      "Sidebar nav link to the workspace Network Access page (/network-access, w3/155)",
  },
  "common.navWorkspaceGroup": {
    message: "Workspace",
    description:
      "Sidebar nav section label (usage, settings) — Render's grouping",
  },
  "common.navMonitorGroup": {
    message: "Monitor",
    description:
      "Service sidebar section label (logs, metrics) — Render's grouping",
  },
  "common.navObservability": {
    message: "Observability",
    description: "Sidebar nav link to the Integrations > Observability page",
  },
  "common.navWebhooks": {
    message: "Webhooks",
    description: "Sidebar nav link to the outbound event webhooks page",
  },
  "common.labelInvalid": {
    message:
      "Enter a name of up to 100 characters, without line breaks or control characters.",
    description:
      "Inline validation under a free-form name field (project, environment, group, webhook, credential, Blueprint)",
  },
  "common.nameRequired": {
    message: "Enter a name.",
    description:
      "Inline validation when a service, Postgres or Key Value name is empty",
  },
  "common.navNotifications": {
    message: "Notifications",
    description: "Sidebar nav link to the notification settings page",
  },
  "common.navProjects": {
    message: "Projects",
    description:
      "Sidebar nav link to the unified projects page (services, databases, key value grouped together)",
  },
  "common.navUsage": {
    message: "Billing",
    description:
      "Sidebar nav link to the workspace billing page (/billing, renamed from Usage in w5/m70; key kept to avoid churn)",
  },
  "common.navBlueprints": {
    message: "Blueprints",
    description:
      "Sidebar nav link to the blueprints management page (IaC stacks auto-registered on deploy)",
  },
  "common.navAgents": {
    message: "Agents",
    description:
      "Sidebar nav link to the cloud coding-agent sessions page (/agents)",
  },
  "common.navAutomations": {
    message: "Automations",
    description:
      "Sidebar nav link to the scheduled agent automations page (/automations)",
  },
  "common.navSettings": {
    message: "Settings",
    description:
      "Sidebar nav link to the workspace settings page (the sidebar is workspace-scoped; account settings hang off the user menu)",
  },
  "common.navBackToDashboard": {
    message: "Dashboard",
    description:
      "Contextual project sidebar's back link label, shown on a project's Overview page (links up to the workspace Overview)",
  },
  "common.navBackToProject": {
    message: "Project",
    description:
      "Contextual project sidebar's back link label, shown on a project's Settings page (links up to the project's Overview)",
  },
  "common.navBackToEnvironment": {
    message: "Environment",
    description:
      "Contextual project sidebar's back link label, shown on an environment's settings page (links up to the environment's section on the project page, Render's words, w1/m683)",
  },
  "common.navProjectOverview": {
    message: "Overview",
    description:
      "Contextual project sidebar nav link to the project's own Overview page",
  },
  "common.navObservabilityGroup": {
    message: "Observability",
    description:
      "Contextual project sidebar section label above the project's log views (Render's OBSERVABILITY group, w3/m505)",
  },
  "common.navManageGroup": {
    message: "Manage",
    description: "Contextual project sidebar section label above Settings",
  },
  "common.changeLanguage": {
    message: "Change language",
    description: "Accessible label for the language switcher button",
  },
  "common.userMenuSettings": {
    message: "Account Settings",
    description:
      "User menu item that navigates to account settings (/settings)",
  },
  "common.userMenuTheme": {
    message: "Theme",
    description: "User menu submenu label for theme selection",
  },
  "common.userMenuLanguage": {
    message: "Language",
    description: "User menu submenu label for language selection",
  },
  "common.userMenuThemeLight": {
    message: "Light",
    description: "Light theme option label",
  },
  "common.userMenuThemeDark": {
    message: "Dark",
    description: "Dark theme option label",
  },
  "common.userMenuThemeSystem": {
    message: "System",
    description: "System theme option label",
  },
  "common.themeNotSaved": {
    message: "Your theme wasn't saved. The previous theme is back.",
    description:
      "Toast when a theme change could not be saved to the account (w3/m531); the previous theme is put back",
  },
  "common.userMenuLogOut": {
    message: "Log out",
    description: "User menu item that signs the user out",
  },
  "common.userMenuOpen": {
    message: "Account menu",
    description:
      "Accessible name of the avatar button that opens the account menu (w4/407)",
  },
  "common.userMenuOpenFor": {
    message: "Account menu for {name}",
    description:
      "Accessible name of the avatar button that opens the account menu, naming the signed-in identity (w4/407)",
  },
  "common.goHome": {
    message: "Go home",
    description: "Button label that navigates back to the home page",
  },
  "common.goBack": {
    message: "Go back",
    description: "Button label that navigates to the previous page",
  },
  "common.planCatalogUnavailable": {
    message:
      "Plans couldn't load, so none can be chosen yet. Your other entries are kept.",
    description:
      "A plan picker whose catalog read failed or returned no plans; shown with a Try again button that re-reads only the catalog (w4/m218)",
  },
  "common.refreshError": {
    message: "Couldn't refresh this page. Showing the last loaded details.",
    description:
      "Inline notice when a page's background refresh fails while the details already loaded stay on screen",
  },
  "common.tryAgain": {
    message: "Try again",
    description: "Button label that retries after an error",
  },
  "common.notFoundTitle": {
    message: "Page not found",
    description: "404 page heading",
  },
  "common.notFoundDescription": {
    message: "The page you're looking for doesn't exist or has been moved.",
    description: "404 page explanatory text",
  },
  "common.errorTitle": {
    message: "Something went wrong",
    description: "Generic error page heading",
  },
  "common.errorDefaultMessage": {
    message: "Something went wrong.",
    description: "Fallback error message when none is provided",
  },
  "common.unavailableTitle": {
    message: "We couldn't load this page",
    description:
      "Error page heading when the sign-in check or bex-api failed or did not answer in time; shown with a Try again button (w39/m3)",
  },
  "common.unavailableMessage": {
    message:
      "bex is having trouble loading this page. Try again in a few minutes.",
    description:
      "Error page text when the sign-in check or bex-api failed or did not answer in time (w39/m3)",
  },
  "common.listForbiddenBody": {
    message: "You don't have permission to view this workspace's resources.",
    description:
      "Under a list's We couldn't load your … title when the read was refused; Render's words (w6/478)",
  },
  "common.listRateLimitedBody": {
    message: "Too many requests. Wait a moment, then try again.",
    description:
      "Under a list's We couldn't load your … title when the read was throttled; Render's words (w6/478)",
  },
  "common.listOfflineBody": {
    message: "Check your internet connection, then try again.",
    description:
      "Under a list's We couldn't load your … title when the request got no answer; Render's words (w6/478)",
  },
  "common.listFailedBody": {
    message:
      "Something went wrong on our end. Try again, and {support} if it keeps happening.",
    description:
      "Under a list's We couldn't load your … title for any other failure; Render's words. {support} is a link reading common.contactSupport (w6/478)",
  },
  "common.outcomeUnknownTitle": {
    message: "Couldn't confirm this change",
    description:
      'Heading in place of "Couldn\'t …" over common.outcomeUnknown: a change got no answer in time, so nobody knows whether it was made',
  },
  "common.outcomeUnknown": {
    message:
      "No answer came back in time. This may still have gone through, so refresh the page to check before you try again.",
    description:
      "Error of a change that got no answer in time and may have been made (WRITE_OUTCOME_UNKNOWN, or a Save in Account Settings); it must not say that the change failed",
  },
  "common.loadErrorRetry": {
    message:
      "Something went wrong while loading. Refresh the page to try again.",
    description:
      "Body of a panel whose read failed with no server reason to show (a network failure or throttling)",
  },
  "common.serviceNotFoundTitle": {
    message: "Service not found",
    description:
      "Title of a service page whose id leads nowhere (Render's ResourceNotFound, w3/m706)",
  },
  "common.serviceDeletedTitle": {
    message: "Service deleted",
    description:
      "Title of a service page whose service the dashboard had read and is now gone (w3/m706)",
  },
  "common.cronJobNotFoundTitle": {
    message: "Cron job not found",
    description: "Title of a cron job page whose id leads nowhere (w3/m706)",
  },
  "common.cronJobDeletedTitle": {
    message: "Cron job deleted",
    description:
      "Title of a cron job page whose cron job the dashboard had read and is now gone (w3/m706)",
  },
  "common.sandboxGroupNotFoundTitle": {
    message: "Sandbox group not found",
    description:
      "Title of a sandbox group page whose id leads nowhere (w3/m706)",
  },
  "common.sandboxGroupDeletedTitle": {
    message: "Sandbox group deleted",
    description:
      "Title of a sandbox group page whose group the dashboard had read and is now gone (w3/m706)",
  },
  "common.deployNotFoundTitle": {
    message: "Deploy not found",
    description:
      "Title of a deploy page whose deploy id leads nowhere under a live service (w3/m706)",
  },
  "common.buildNotFoundTitle": {
    message: "Build not found",
    description:
      "Title of a build page whose build id leads nowhere under a live build source (w3/m706)",
  },
  "common.databaseNotFoundTitle": {
    message: "Database not found",
    description:
      "Title of /resource/<dpg-id> whose database id leads nowhere (Render's ResourceRedirector, w3/159)",
  },
  "common.keyValueNotFoundTitle": {
    message: "Key Value instance not found",
    description:
      "Title of /resource/<red-id> whose Key Value id leads nowhere (Render's ResourceRedirector, w3/159)",
  },
  "common.envGroupNotFoundTitle": {
    message: "Environment group not found",
    description:
      "Title of /resource/<evg-id> whose environment group id leads nowhere (Render's ResourceRedirector, w3/159)",
  },
  "common.sandboxNotFoundTitle": {
    message: "Sandbox not found",
    description:
      "Title of /resource/<sbx-id> whose sandbox id leads nowhere (Render's ResourceRedirector, w3/159)",
  },
  "common.buildSourceNotFoundTitle": {
    message: "Build source not found",
    description:
      "Title of /resource/<bds-id> whose build source id leads nowhere (Render's ResourceRedirector, w6/282)",
  },
  "common.sandboxSnapshotNotFoundTitle": {
    message: "Sandbox snapshot not found",
    description:
      "Title of /resource/<snp-id> whose sandbox snapshot id leads nowhere (Render's ResourceRedirector, w3/159)",
  },
  "common.blueprintNotFoundTitle": {
    message: "Blueprint not found",
    description:
      "Title of /resource/<exs-id> whose Blueprint id leads nowhere (Render's ResourceRedirector, w3/159)",
  },
  "common.webhookNotFoundTitle": {
    message: "Webhook not found",
    description:
      "Title of /resource/<whk-id> whose webhook id leads nowhere (Render's ResourceRedirector, w3/159)",
  },
  "common.resourceNotFoundTitle": {
    message: "Resource not found",
    description:
      "Fallback title of /resource/<id> when no type-specific label applies (Render's ResourceRedirector, w3/159)",
  },
  "common.resourceNotFoundBody": {
    message:
      "We couldn’t find {id}. It may have been deleted, or the link may be incorrect.",
    description:
      "Body of a resource page whose id leads nowhere; {id} is the id, drawn as a code chip (w3/m706)",
  },
  "common.resourceDeletedBody": {
    message: "{name} ({id}) was deleted.",
    description:
      "Body of a resource page whose resource the dashboard had read and is now gone; {name} is its name, {id} its id (w3/m706)",
  },
  "common.resourceNotFoundForBody": {
    message: "We couldn’t find {id} for {parent}. The link may be incorrect.",
    description:
      "Body of a deploy or build page whose id leads nowhere; {id} is the id, {parent} the service or build source it was opened under (w3/m706)",
  },
  "common.goToProject": {
    message: "Go to project",
    description:
      "Button on a missing resource's page that opens the project it was in (w3/m706)",
  },
  "common.returnHome": {
    message: "Return home",
    description:
      "Button on a missing, denied or failed resource's page that opens the home page (w3/m706)",
  },
  "common.viewDeploys": {
    message: "View deploys",
    description:
      "Button on a missing deploy's page that opens its service's deploys (w3/m706)",
  },
  "common.viewBuilds": {
    message: "View builds",
    description:
      "Button on a missing build's page that opens its build source's builds (w3/m706)",
  },
  "common.goToWebhooks": {
    message: "Go to Webhooks",
    description:
      "Button on a missing or denied webhook's page that opens the webhooks list (w3/m706)",
  },
  "common.resourceDoesNotExist": {
    message: "{id} doesn’t exist.",
    description:
      "Body of the Page not found state a resource page draws for a dead id; {id} is the id (w3/m706)",
  },
  "common.accessDeniedTitle": {
    message: "Access denied",
    description: "Title of a resource page whose read was refused (w3/m706)",
  },
  "common.accessDeniedBody": {
    message: "You don’t have access to {id}.",
    description:
      "Body of a resource page whose read was refused; {id} is the id (w3/m706)",
  },
  "common.accessDeniedBodyNoId": {
    message: "You don’t have access to this resource.",
    description: "Body of a refused page that names no id (w3/m706)",
  },
  "common.accessDeniedJoinPublic": {
    message:
      "It belongs to {workspace}, a workspace in {organization} that you can join.",
    description:
      "Second paragraph on Access denied when the refused resource belongs to a public workspace in one of the caller's organizations (w3/158)",
  },
  "common.accessDeniedJoinPrivate": {
    message:
      "It belongs to {workspace}, a private workspace in {organization}. Ask an admin for an invite.",
    description:
      "Second paragraph on Access denied when the refused resource belongs to an invite-only workspace in one of the caller's organizations (w3/158)",
  },
  "common.accessDeniedJoinWorkspace": {
    message: "Join workspace",
    description:
      "Primary button on Access denied that joins the public org workspace holding the refused resource (w3/158)",
  },
  "common.accessDeniedJoinError": {
    message: "We weren’t able to add you to this workspace. Try again?",
    description:
      "Error toast when Join workspace from Access denied fails (w3/158)",
  },
  "common.resourceLoadFailedTitle": {
    message: "An error occurred",
    description: "Title of a resource page whose read failed (w3/m706)",
  },
  "common.resourceLoadFailedBody": {
    message: "{id} could not be loaded.",
    description:
      "Body of a resource page whose read failed; {id} is the id (w3/m706)",
  },
  "common.copyId": {
    message: "Copy ID",
    description:
      "Accessible name of the copy button beside an id in a resource state (w3/m706)",
  },
  "common.copyIdError": {
    message: "Couldn't copy the ID",
    description:
      "Toast when copying an id from a resource state fails (w3/m706)",
  },
  "common.resourceErrorBody": {
    message: "The resource couldn't be loaded. Check the API and try again.",
    description:
      "Body text of a detail page's inline error state when the resource query failed",
  },
  "common.sessionExpiredTitle": {
    message: "Your session has expired",
    description:
      "Heading of the inline state shown when a resource query fails with a 401 (expired session)",
  },
  "common.sessionExpiredBody": {
    message:
      "Sign in again to keep going — you'll come right back to this page.",
    description:
      "Body text of the expired-session inline state, reassuring the user their place is preserved",
  },
  "common.signIn": {
    message: "Sign in",
    description:
      "Button label that sends an expired session back to the login page",
  },
  "common.colActions": {
    message: "Actions",
    description:
      "Screen-reader-only header for a table's trailing row-actions column",
  },
  "common.scrollableTable": {
    message: "Scrollable table",
    description:
      "Screen-reader name of the box around a table too wide for the page, which the arrow keys scroll sideways",
  },
  "common.rowCount_one": {
    message: "{count} total row",
    description:
      "Screen-reader words for the row count beside a table's first header (Render's DataTable, w4/857); {count} is the number of rows",
  },
  "common.rowCount_other": {
    message: "{count} total rows",
    description:
      "Screen-reader words for the row count beside a table's first header (Render's DataTable, w4/857); {count} is the number of rows",
  },
  "common.justNow": {
    message: "just now",
    description:
      'Elapsed-time text for an instant under a minute old ("Deployed just now")',
  },
  "common.timeLocal": {
    message: "Local",
    description:
      "Timestamp tooltip: label of the row showing the instant in the viewer's local timezone",
  },
  "common.timeUtc": {
    message: "UTC",
    description:
      "Timestamp tooltip: label of the row showing the instant in UTC",
  },
  "common.timeUnix": {
    message: "Timestamp",
    description:
      "Timestamp tooltip: label of the row showing the instant as Unix milliseconds",
  },
  "common.timeFromPrevious": {
    message: "From previous",
    description:
      "Timestamp tooltip (w4/716): label of a log line's row showing the time since the line before it, Render's 'From previous'",
  },
  "common.timeFromStart": {
    message: "From start",
    description:
      "Timestamp tooltip (w4/716): label of a deploy log line's row showing the time since the deploy began, Render's 'From start'",
  },
  "common.timeRowLabel": {
    message: "{label}:",
    description:
      "Timestamp tooltip (w4/716): a row's label followed by Render's colon; {label} is the zone ('PST'), UTC, Timestamp, From previous or From start",
  },
  "common.timeCopyFailed": {
    message: "Couldn't copy the time",
    description:
      "Timestamp tooltip (w4/716): toast when the clipboard refused a row's value",
  },
  "common.ipAllowListProxiedTitle_one": {
    message: "The allowlist can't see clients on {count} custom domain",
    description:
      "Title of the warning shown under an inbound IP allowlist when one of the custom domains it covers is proxied by Cloudflare (w1/m171)",
  },
  "common.ipAllowListProxiedTitle_other": {
    message: "The allowlist can't see clients on {count} custom domains",
    description:
      "Title of the warning shown under an inbound IP allowlist when several custom domains it covers are proxied by Cloudflare (w1/m171)",
  },
  "common.ipAllowListProxiedBody_one": {
    message:
      "This domain is proxied by Cloudflare, so the allowlist matches Cloudflare's address there, not the visitor's. The list is saved, but on this domain it will block visitors you meant to allow:",
    description:
      "Body of the Cloudflare-proxied allowlist warning, followed by the one proxied hostname (w1/m171)",
  },
  "common.ipAllowListProxiedBody_other": {
    message:
      "These domains are proxied by Cloudflare, so the allowlist matches Cloudflare's address there, not the visitor's. The list is saved, but on these domains it will block visitors you meant to allow:",
    description:
      "Body of the Cloudflare-proxied allowlist warning, followed by the list of proxied hostnames (w1/m171)",
  },
  "common.ipAllowListProxiedFix": {
    message:
      "To filter real client addresses, set the DNS record to DNS only (grey cloud) in Cloudflare.",
    description:
      "How to fix the Cloudflare-proxied allowlist warning: switch the record from proxied (orange cloud) to DNS only (w1/m171)",
  },
  "common.ipAllowListUseMyIp": {
    message: "Use my IP address",
    description:
      "Inline button inside an inbound IP rules editor's add CIDR field that fills in the viewer's own IPv4 address as /32 (Render's, w4/759)",
  },
  "common.inboundIpAllowedRanges_one": {
    message: "IP range is allowed from outside of your private network.",
    description:
      "Status line of a Networking panel after a count badge (Render's, w4/m710): how many IPv4 ranges every level of inbound IP rules (workspace, environment, the resource's own) allows together",
  },
  "common.inboundIpAllowedRanges_other": {
    message: "IP ranges are allowed from outside of your private network.",
    description:
      "Status line of a Networking panel after a count badge (Render's, w4/m710): how many IPv4 ranges every level of inbound IP rules (workspace, environment, the resource's own) allows together",
  },
  "common.inboundIpValidateLabel": {
    message: "Validate IP address",
    description:
      "Label of the Networking panel's address check field (Render's Validate IP address, w4/m710)",
  },
  "common.inboundIpCheckEmpty": {
    message: "Enter an IP address",
    description:
      "Validate IP address field, nothing typed yet (Render's tooltip, w4/m710)",
  },
  "common.inboundIpCheckInvalid": {
    message: "This IP address is not valid",
    description:
      "Validate IP address field: the text is not an IPv4 address (Render's, w4/m710)",
  },
  "common.inboundIpCheckAllowed": {
    message: "Access is allowed for this IP address",
    description:
      "Validate IP address field: every level of inbound IP rules admits the address (Render's, w4/m710)",
  },
  "common.inboundIpRefusedWorkspace": {
    message:
      "Access is not allowed for this IP address based on your Workspace Inbound IP Rules.",
    description:
      "Validate IP address field: the workspace's inbound IP rules refuse the address (Render's, w4/m710)",
  },
  "common.inboundIpRefusedEnvironment": {
    message:
      "Access is not allowed for this IP address based on your Environment Inbound IP Rules.",
    description:
      "Validate IP address field: the environment's inbound IP rules refuse the address (Render's, w4/m710)",
  },
  "common.inboundIpRefusedOwn": {
    message:
      "Access is not allowed for this IP address based on your {type} Inbound IP Rules.",
    description:
      "Validate IP address field: the resource's own (unsaved) inbound IP rules refuse the address; {type} is its type, e.g. Web Service, PostgreSQL, Key Value, Environment (Render's, w4/m710)",
  },
  "common.inboundIpAffectedBy": {
    message: "Affected by:",
    description:
      "Label before the breadcrumb of a higher level of inbound IP rules that also applies to this resource (Render's 'Affected by:', w4/m710)",
  },
  "common.inboundIpLevelWorkspace": {
    message: "Workspace",
    description:
      "Breadcrumb item naming the workspace level of inbound IP rules (Render's, w4/m710)",
  },
  "common.inboundIpLevelEnvironment": {
    message: "Environment",
    description:
      "Breadcrumb item naming the environment level of inbound IP rules, and an environment's type in the own-rules heading and refusal (Render's, w4/m710)",
  },
  "common.inboundIpViewRules": {
    message: "View rules",
    description:
      "Link, opening in a new tab, to where a higher level of inbound IP rules is edited (Render's View rules, w4/m710)",
  },
  "common.inboundIpSource": {
    message: "Source",
    description:
      "Column header of a read-only inbound IP rules table: the CIDR range (Render's Source, w4/m710)",
  },
  "common.inboundIpDescription": {
    message: "Description",
    description:
      "Column header of a read-only inbound IP rules table: the rule's description (Render's, w4/m710)",
  },
  "common.inboundIpBlockedWorkspace": {
    message: "All internet traffic is blocked by Workspace inbound IP rules.",
    description:
      "Warning in place of the table when the workspace has no inbound IP rule (Render's, w4/m710)",
  },
  "common.inboundIpBlockedEnvironment": {
    message: "All internet traffic is blocked by Environment inbound IP rules.",
    description:
      "Warning in place of the table when the environment has no inbound IP rule (Render's, w4/m710)",
  },
  "common.inboundIpOwnRules": {
    message: "{type} Inbound IP Rules",
    description:
      "Heading above a resource's own editable inbound IP rules; {type} is its type, e.g. Web Service, PostgreSQL, Key Value, Environment (Render's, w4/m710)",
  },
  "common.inboundIpTypePostgres": {
    message: "PostgreSQL",
    description:
      "A Postgres database's type as the inbound IP rules heading and refusal name it (Render's userFacingType, w4/m710)",
  },
  "common.inboundIpBlockAllTitle": {
    message: "Block All Inbound IPs",
    description:
      "Title and confirm button of the dialog that asks before a list of inbound IP rules is saved with no rule (Render's, w3-routine/316)",
  },
  "common.inboundIpBlockAllBody": {
    message: "This {type} will not be reachable over the public internet.",
    description:
      "The dialog's sentence; {type} is what the rules guard: Web Service, Static Site, PostgreSQL, Key Value, Environment or Workspace (Render's, w3-routine/316)",
  },
  "common.inboundIpLoadError": {
    message:
      "Couldn't load the workspace and environment inbound IP rules that also apply. Refresh to try again.",
    description:
      "Shown in place of the workspace and environment inbound IP rules when one of them could not be read (w4/m710)",
  },
  "common.relativeAgeNow": {
    message: "now",
    description: "Compact relative age under one minute (w4/m188)",
  },
  "common.relativeAgeMinutes": {
    message: "{n}m",
    description: "Compact relative age in whole minutes, e.g. 4m (w4/m188)",
  },
  "common.relativeAgeHours": {
    message: "{n}h",
    description: "Compact relative age in whole hours, e.g. 3h (w4/m188)",
  },
  "common.relativeAgeDays": {
    message: "{n}d",
    description: "Compact relative age in whole days, e.g. 5d (w4/m188)",
  },
  "common.relativeAgeMonths": {
    message: "{n}mo",
    description: "Compact relative age in 30-day months, e.g. 2mo (w4/m188)",
  },
  "common.relativeAgeYears": {
    message: "{n}y",
    description: "Compact relative age in 365-day years, e.g. 1y (w4/m188)",
  },
  "common.relativeUntilNow": {
    message: "now",
    description:
      "Countdown to a future instant less than one minute away (w4/m188)",
  },
  "common.relativeUntilMinutes": {
    message: "in {n}m",
    description: "Compact countdown in whole minutes, e.g. in 5m (w4/m188)",
  },
  "common.relativeUntilHours": {
    message: "in {n}h",
    description: "Compact countdown in whole hours, e.g. in 3h (w4/m188)",
  },
  "common.relativeUntilDays": {
    message: "in {n}d",
    description: "Compact countdown in whole days, e.g. in 83d (w4/m188)",
  },
  "common.openBilling": {
    message: "Open Billing",
    description:
      "Link from a plan notice (a Pro-and-higher feature on Hobby) to the Billing page (w8/m138)",
  },
  "common.billingSettlingTitle": {
    message: "Finalizing final usage…",
    description:
      "Title while a deletion waits for the workspace's final usage to be charged (BILLING_SETTLING); retried automatically",
  },
  "common.billingSettlingDescription": {
    message:
      "bex is charging the final usage first. This can take a minute or two; it retries automatically, so keep this page open.",
    description:
      "Body while a deletion, or the removal of the workspace's card, waits for the final usage to be charged (BILLING_SETTLING)",
  },
  "common.billingSettlingTimeout": {
    message:
      "The final usage is still being processed. Try again in a few minutes.",
    description:
      "Error after BILLING_SETTLING retries ran out (about three minutes)",
  },
  "common.balanceDueTitle": {
    message: "Unpaid balance",
    description:
      "Title of the alert when a deletion is refused because the workspace has an unpaid balance (BILLING_BALANCE_DUE)",
  },
  "common.balanceDueAmount": {
    message:
      "This workspace has an unpaid balance of {amount}. Pay the invoice, then try again.",
    description:
      "Balance-due refusal of a workspace's deletion, or of removing its card, with the amount",
  },
  "common.balanceDue": {
    message:
      "This workspace has an unpaid balance. Pay the invoice, then try again.",
    description:
      "Balance-due refusal of a workspace's deletion, or of removing its card, without an amount",
  },
  "common.balanceDueNamedAmount": {
    message:
      "The workspace {name} has an unpaid balance of {amount}. Pay the invoice, then delete your account again.",
    description:
      "Account-deletion refusal naming the workspace with the unpaid balance and its amount",
  },
  "common.balanceDueNamed": {
    message:
      "The workspace {name} has an unpaid balance. Pay the invoice, then delete your account again.",
    description:
      "Account-deletion refusal naming the workspace with the unpaid balance",
  },
  "common.balanceDuePay": {
    message: "Pay invoice",
    description: "Link to Stripe's hosted invoice page, opens in a new tab",
  },
  "common.dataCenterLabel": {
    message: "Data center",
    description:
      "Label of the row or column naming the data center a resource runs in, where Render shows its Region (w10/m1021, ADR128)",
  },
  "common.dataCenterFsn1": {
    message: "Falkenstein, Germany",
    description:
      "Display name of bex's data center `fsn1` (Hetzner, Falkenstein, Germany), shown where a resource's data center is read (w10/m1021, ADR128)",
  },
  "common.dataCenterCreateDescription": {
    message:
      "Every bex resource runs here. A region set by a Blueprint, the API or the CLI is accepted and maps to this data center.",
    description:
      "Description of the create pages' Data center row, which states where the new resource will run; they offer no region (w10/m1021, ADR128)",
  },
  "common.createOptional": {
    message: "Optional",
    description:
      "Mark beside a create-page row label whose field may be left blank (Render's 'Optional')",
  },
  "common.createAdvanced": {
    message: "Advanced",
    description: "Heading of the collapsed Advanced card on a create page",
  },
  "common.planListShowAll": {
    message: "Show all plans",
    description: "Button under a create page's plan list that shows every plan",
  },
  "common.planListShowFewer": {
    message: "Show fewer plans",
    description:
      "Button under an expanded plan list that folds it back to the first plans",
  },
  "common.createBlockedName": {
    message: "Enter a name to continue.",
    description:
      "Create page action bar: why Submit is held while the name is empty or invalid",
  },
  "common.createBlockedFields": {
    message: "Complete or fix the fields above to continue.",
    description:
      "Create page action bar: why Submit is held while a field is missing or invalid",
  },
  "common.createTypePostgres": {
    message: "Postgres",
    description:
      "Postgres in the New menu and a create page's type switcher (Render's product name)",
  },
  "common.createTypeSwitcher": {
    message: "Choose a service type",
    description:
      "Heading in a create page's breadcrumb dropdown, which switches to another resource type",
  },
  "common.createTypeProject": {
    message: "Project",
    description: "Project in the New menu (Render's bare 'Project')",
  },
  "common.createTypeBlueprint": {
    message: "Blueprint",
    description: "Blueprint in the New menu (Render's bare 'Blueprint')",
  },
  "common.createTypeBuildSource": {
    message: "Build Source",
    description: "Build Source in the New menu",
  },
  "common.createTypeSandboxGroup": {
    message: "Sandbox Group",
    description:
      "Sandbox Group in the New menu (Render's bare 'Sandbox Group')",
  },
  "common.createTypeWebhook": {
    message: "Webhook",
    description:
      "Webhook in the New menu (bex's own create, after Render's entries)",
  },
  "common.createBlockedNameTaken": {
    message: "Choose a name that isn't in use to continue.",
    description:
      "Create page action bar: why Submit is held while the name is already in use",
  },
  "common.createRequired": {
    message: "Required",
    description:
      "Mark beside a create-page row label whose field must be filled before Submit",
  },
  "common.createBlockedLoadingPlans": {
    message: "Loading plans…",
    description:
      "Create page action bar: Submit waits only for the plan catalog to load (not the user's fault)",
  },
  "common.datastoreServiceId": {
    message: "Service ID:",
    description:
      "A Postgres's or Key Value's header metadata label for its immutable resource id (Render's Service ID row, w3/133)",
  },
  "common.datastoreCopyServiceId": {
    message: "Copy service ID",
    description:
      "Accessible label for a Postgres's or Key Value's header Service ID copy button (w3/133)",
  },
  "common.datastoreUpgradeInstance": {
    message: "Upgrade your instance",
    description:
      "Free-plan highlight link beside the plan badge in a Postgres's or Key Value's header (Render's Upgrade your instance, w3/133)",
  },
  "common.datastoreViewDocs": {
    message: "View docs",
    description:
      "A link to bex's Postgres or Key Value docs, opening in a new tab: in a datastore's header (Render's View docs, w3/m675) and in the New Postgres and New Key Value title bars (w37/067)",
  },
  "common.datastoreConnect": {
    message: "Connect",
    description:
      "A Postgres's or Key Value's header button opening its connection strings (Render's Connect, w3/m675)",
  },
  "common.datastoreConnectInternal": {
    message: "Internal",
    description:
      "Connect menu tab: the private-network URL (Render's Internal tab)",
  },
  "common.datastoreConnectExternal": {
    message: "External",
    description:
      "Connect menu tab: the public URL and the CLI command (Render's External tab)",
  },
  "common.datastoreConnectInternalBody": {
    message:
      "All of your bex services in this workspace can {link} over their private network, unless an environment blocks traffic across its boundary.",
    description:
      "Connect menu's Internal line: Render's line with bex's network scope in place of 'in the same region' (one private network per workspace; an environment that blocks traffic across its boundary is its own, ADR128 D5, w10/064); {link} is common.datastoreConnectInternalLink, linking the docs",
  },
  "common.datastoreConnectInternalLink": {
    message: "communicate internally",
    description: "Linked words inside common.datastoreConnectInternalBody",
  },
  "common.datastoreConnectExternalBody": {
    message: "Connect from {link} of bex.",
    description:
      "Connect menu's External line once an IP rule admits traffic; {link} is common.datastoreConnectExternalLink, linking the docs",
  },
  "common.datastoreConnectExternalLink": {
    message: "services outside",
    description: "Linked words inside common.datastoreConnectExternalBody",
  },
  "common.datastoreConnectExternalClosed": {
    message:
      "External traffic not allowed. Add IP addresses in the {link} section.",
    description:
      "Connect menu's External tab, and a Postgres's external strings on Info's Connections card, while no IP rule admits traffic (Render's note); {link} is the Info card holding the IP rules, named as that card is",
  },
  "common.datastoreConnectCliBody": {
    message: "Connect using the {link}",
    description:
      "Connect menu's line above the CLI command; {link} is common.datastoreConnectCliLink, linking the CLI docs",
  },
  "common.datastoreConnectCliLink": {
    message: "bex CLI",
    description:
      "Linked words inside common.datastoreConnectCliBody: the bex command-line tool",
  },
  "common.datastoreConnectRetry": {
    message: "Loading failed. Try again?",
    description:
      "Accessible name and tooltip of the retry button on a Connect menu value that failed to load",
  },
  "common.unsavedChangesTitle": {
    message: "Discard unsaved changes?",
    description:
      "Title of the dialog that holds a navigation away from an edited, unsaved settings row (Render's Discard unsaved changes?, w3/118)",
  },
  "common.unsavedChangesBody": {
    message:
      "You've edited {fields} but haven't saved your changes. If you leave now, your changes will be lost.",
    description:
      "That dialog's sentence; {fields} is common.unsavedChangesFields, in bold, naming the edited rows",
  },
  "common.unsavedChangesFields_one": {
    message: "the {list} field",
    description:
      'The edited rows that dialog names, in bold; {list} is their labels joined as the language joins a list (Render: "the A field", "the A and B fields", "the A, B, and C fields")',
  },
  "common.unsavedChangesFields_other": {
    message: "the {list} fields",
    description:
      'The edited rows that dialog names, in bold; {list} is their labels joined as the language joins a list (Render: "the A field", "the A and B fields", "the A, B, and C fields")',
  },
  "common.unsavedChangesKeepEditing": {
    message: "Keep editing",
    description:
      "That dialog's button that stays on the page and focuses the first edited field",
  },
  "common.unsavedChangesDiscard": {
    message: "Discard",
    description:
      "That dialog's destructive button that leaves the page and drops the edits",
  },
  "common.betaBadge": {
    message: "Beta",
    description:
      "Badge beside Sandbox Group in the New menus and the service-type chooser (Render's Beta badge, w1/m684)",
  },
  "common.paginationPageSize": {
    message: "Items to show per page",
    description:
      "Accessible name of a paged table's page-size select (Render's PaginationBar label, w4/m989)",
  },
  "common.paginationPerPage": {
    message: "{size} per page",
    description:
      "A page-size option in a paged table's bar; size is 25, 50 or 100 (Render's words, w4/m989)",
  },
  "common.paginationRange": {
    message: "{start} – {end} of {total} items",
    description:
      "A paged table's bar: the rows shown and the total, e.g. 1 – 25 of 100 items (Render's words, w4/m989)",
  },
  "common.paginationCurrentPage": {
    message: "Current page",
    description:
      "Accessible name of a paged table's page select (Render's PaginationBar label, w4/m989)",
  },
  "common.paginationPage": {
    message: "Page {page}",
    description:
      "A page option in a paged table's page select; page counts from 1 (Render's words, w4/m989)",
  },
  "common.paginationPrevious": {
    message: "Previous page",
    description:
      "Accessible name of a paged table's previous-page button (Render's words, w4/m989)",
  },
  "common.paginationNext": {
    message: "Next page",
    description:
      "Accessible name of a paged table's next-page button (Render's words, w4/m989)",
  },
  "common.emailChipRemove": {
    message: "Remove {email}",
    description:
      "Accessible name of an address chip's remove button in a multi-email field",
  },
  "common.emailChipInvalid": {
    message: "(not a valid email address)",
    description:
      "Screen-reader note after an address chip whose address is malformed",
  },
  "common.contactSupport": {
    message: "contact support",
    description:
      "Link text for {support} inside a sentence: opens bex's support contact, as Render links its own on every 'contact support' line (w2/m1124)",
  },
  "common.contactSupportSentence": {
    message: "Contact support",
    description:
      "Link text for {support} where a message opens a sentence with it (w2/m1124); the same words as common.contactSupport in a language without case",
  },
  "common.meteringSourceStorage": {
    message: "Datastore storage",
    description:
      "A metering source in the usage and bandwidth caveats: the storage of Postgres and Key Value instances (w42-routine/006)",
  },
  "common.meteringSourcePostgres": {
    message: "Postgres bandwidth",
    description:
      "A metering source in the usage and bandwidth caveats: Postgres instances' outbound bandwidth (w42-routine/006)",
  },
  "common.meteringSourceKeyValue": {
    message: "Key Value bandwidth",
    description:
      "A metering source in the usage and bandwidth caveats: Key Value instances' outbound bandwidth (w42-routine/006)",
  },
  "common.meteringSourceOther": {
    message: "Other sources",
    description:
      "Stands in the usage and bandwidth caveats for metering sources this dashboard has no name for, and for the rest of a long list (w42-routine/006)",
  },
  "common.shellLeaveHint": {
    message: "Press Ctrl+Shift+M to leave the terminal",
    description:
      "Beside a session's or a sandbox's shell status while the terminal has the focus, and on a service's Shell page for screen readers alone: the key that moves the keyboard out of it, as Tab and Escape go to the shell (w3-routine/377)",
  },
};

export default enCommon;
