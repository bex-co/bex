import type { TranslationEntry } from "@/i18n";

// A sandbox group's pages (w1/m658): Render's Sandboxes list, sandbox drawer,
// Credentials (w6/m865), Snapshots, Images (w6/254) and Settings. Render's
// own words where its dashboard has them
// (docs/render-artifacts/sandbox-groups.md § The dashboard).
const en: Record<string, TranslationEntry> = {
  "sandboxGroupPages.navSandboxes": {
    message: "Sandboxes",
    description: "Sidebar entry and heading: a sandbox group's sandboxes",
  },
  "sandboxGroupPages.navSnapshots": {
    message: "Snapshots",
    description: "Sidebar entry and heading: a sandbox group's snapshots",
  },
  "sandboxGroupPages.navImages": {
    message: "Images",
    description:
      "Sidebar entry, heading and title: the images imported into a sandbox group, in Render's word for the page",
  },
  "sandboxGroupPages.navSettings": {
    message: "Settings",
    description: "Sidebar entry and heading: a sandbox group's settings",
  },
  "sandboxGroupPages.navCredentials": {
    message: "Credentials",
    description: "Sidebar entry: a sandbox group's brokered credentials",
  },
  "sandboxGroupPages.credentialsTitle": {
    message: "Credential Brokering",
    description: "Heading of a sandbox group's Credentials page (Render's)",
  },
  "sandboxGroupPages.statusCreating": {
    message: "Creating",
    description: "Sandbox status",
  },
  "sandboxGroupPages.statusRunning": {
    message: "Running",
    description: "Sandbox status",
  },
  "sandboxGroupPages.statusResuming": {
    message: "Resuming",
    description: "Sandbox status",
  },
  "sandboxGroupPages.statusSuspending": {
    message: "Suspending",
    description: "Sandbox status",
  },
  "sandboxGroupPages.statusSuspended": {
    message: "Suspended",
    description: "Sandbox status",
  },
  "sandboxGroupPages.statusErrored": {
    message: "Errored",
    description: "Sandbox status",
  },
  "sandboxGroupPages.statusTerminated": {
    message: "Terminated",
    description: "Sandbox status",
  },
  "sandboxGroupPages.rangeLabel": {
    message: "Time range",
    description: "Accessible name of the time range picker",
  },
  "sandboxGroupPages.rangeHour": {
    message: "Last hour",
    description: "Time range option",
  },
  "sandboxGroupPages.rangeDay": {
    message: "Last 24 hours",
    description: "Time range option",
  },
  "sandboxGroupPages.rangeWeek": {
    message: "Last 7 days",
    description: "Time range option",
  },
  "sandboxGroupPages.rangeMonth": {
    message: "Last 30 days",
    description: "Time range option",
  },
  "sandboxGroupPages.rangeAll": {
    message: "All time",
    description: "Time range option",
  },
  "sandboxGroupPages.searchSandboxes": {
    message: "Search by name, sandbox ID, or status",
    description: "Placeholder of the Sandboxes search",
  },
  "sandboxGroupPages.searchSnapshots": {
    message: "Search snapshots",
    description: "Placeholder of the Snapshots search",
  },
  "sandboxGroupPages.searchImages": {
    message: "Search images",
    description: "Placeholder of the Custom images search",
  },
  "sandboxGroupPages.pauseLive": {
    message: "Pause live updates",
    description: "Button that stops the list refreshing",
  },
  "sandboxGroupPages.resumeLive": {
    message: "Resume live updates",
    description: "Button that restarts the list refreshing",
  },
  "sandboxGroupPages.showHideColumns": {
    message: "Show or hide columns",
    description: "Accessible name of the columns menu",
  },
  "sandboxGroupPages.summaryTotal": {
    message: "Total",
    description: "Summary: runs that ended in the time range",
  },
  "sandboxGroupPages.summaryErrored": {
    message: "Errored",
    description: "Summary: share of runs that ended in an error",
  },
  "sandboxGroupPages.summaryErroredTip": {
    message: "Share of sandboxes in the time range that ended in an error.",
    description: "Tooltip of the Errored summary",
  },
  "sandboxGroupPages.summaryRunning": {
    message: "Running",
    description: "Summary: sandboxes active now",
  },
  "sandboxGroupPages.summaryRunningTip": {
    message:
      "Creating, running, resuming, or suspending now, whatever the time range. These count against the concurrency limit.",
    description: "Tooltip of the Running summary",
  },
  "sandboxGroupPages.loadRunsError": {
    message: "Couldn't load sandbox runs",
    description: "The run chart failed to load",
  },
  "sandboxGroupPages.runsChartLabel": {
    message:
      "Sandbox runs that ended: {succeeded} succeeded, {errored} errored",
    description: "Accessible name of the run chart",
  },
  "sandboxGroupPages.runsSucceeded": {
    message: "Succeeded",
    description: "Chart legend: runs that ended without an error",
  },
  "sandboxGroupPages.runsErrored": {
    message: "Errored",
    description: "Chart legend: runs that ended in an error",
  },
  "sandboxGroupPages.selectedCount_one": {
    message: "{count} sandbox selected",
    description: "How many rows are selected",
  },
  "sandboxGroupPages.selectedCount_other": {
    message: "{count} sandboxes selected",
    description: "How many rows are selected",
  },
  "sandboxGroupPages.suspendSelected": {
    message: "Suspend",
    description: "Button: suspend the selected sandboxes that are running",
  },
  "sandboxGroupPages.suspendTitle_one": {
    message: "Suspend {count} sandbox",
    description:
      "Suspend confirmation title, and the label of its confirm button",
  },
  "sandboxGroupPages.suspendTitle_other": {
    message: "Suspend {count} sandboxes",
    description:
      "Suspend confirmation title, and the label of its confirm button",
  },
  "sandboxGroupPages.suspendDescriptionNamed": {
    message:
      "Suspend {name}? Running commands and shells will disconnect. Each sandbox's files are kept and its running commands end; its next connection resumes it.",
    description:
      "Suspend confirmation body for one sandbox; {name} is its name or id, in bold. bex keeps a suspended sandbox's files only, so never say its state, memory or processes are kept",
  },
  "sandboxGroupPages.suspendDescription_one": {
    message:
      "Suspend {count} sandbox? Running commands and shells will disconnect. Each sandbox's files are kept and its running commands end; its next connection resumes it.",
    description:
      "Suspend confirmation body for several sandboxes, above a list of them. bex keeps a suspended sandbox's files only, so never say its state, memory or processes are kept",
  },
  "sandboxGroupPages.suspendDescription_other": {
    message:
      "Suspend {count} sandboxes? Running commands and shells will disconnect. Each sandbox's files are kept and its running commands end; its next connection resumes it.",
    description:
      "Suspend confirmation body for several sandboxes, above a list of them. bex keeps a suspended sandbox's files only, so never say its state, memory or processes are kept",
  },
  "sandboxGroupPages.suspendRequested_one": {
    message: "Suspension requested for {count} sandbox.",
    description: "Toast: bex-api accepted this many suspensions",
  },
  "sandboxGroupPages.suspendRequested_other": {
    message: "Suspension requested for {count} sandboxes.",
    description: "Toast: bex-api accepted this many suspensions",
  },
  "sandboxGroupPages.suspendFailed_one": {
    message: "{count} sandbox couldn't be suspended. {reason}",
    description:
      "Error in the suspend confirmation, above the sandboxes that stay in it; {reason} is bex-api's refusal or the fallback sentence",
  },
  "sandboxGroupPages.suspendFailed_other": {
    message: "{count} sandboxes couldn't be suspended. {reason}",
    description:
      "Error in the suspend confirmation, above the sandboxes that stay in it; {reason} is bex-api's refusal or the fallback sentence",
  },
  "sandboxGroupPages.suspendErrorFallback": {
    message: "Couldn't suspend the sandbox. Try again shortly.",
    description: "The {reason} of a failed suspension when bex-api gave none",
  },
  "sandboxGroupPages.sandboxNameWithId": {
    message: "{name} ({id})",
    description: "A sandbox in a list: its name, then its id",
  },
  "sandboxGroupPages.terminateSelected": {
    message: "Terminate",
    description: "Button: terminate the selected sandboxes",
  },
  "sandboxGroupPages.terminateTitle_one": {
    message: "Terminate {count} sandbox?",
    description: "Terminate confirmation title",
  },
  "sandboxGroupPages.terminateTitle_other": {
    message: "Terminate {count} sandboxes?",
    description: "Terminate confirmation title",
  },
  "sandboxGroupPages.terminateDescription_one": {
    message:
      "{count} sandbox stops, and anything in it that isn't in a snapshot is lost.",
    description: "Terminate confirmation body",
  },
  "sandboxGroupPages.terminateDescription_other": {
    message:
      "The {count} sandboxes stop, and anything in them that isn't in a snapshot is lost.",
    description: "Terminate confirmation body",
  },
  "sandboxGroupPages.terminateConfirm": {
    message: "Terminate",
    description: "Terminate confirmation button",
  },
  "sandboxGroupPages.terminateFailed_one": {
    message: "Failed to terminate {count} sandbox. Please try again.",
    description: "Toast: a terminate failed",
  },
  "sandboxGroupPages.terminateFailed_other": {
    message: "Failed to terminate {count} sandboxes. Please try again.",
    description: "Toast: terminates failed",
  },
  "sandboxGroupPages.terminateStarted_one": {
    message: "Terminating {count} sandbox",
    description: "Toast: a terminate was accepted",
  },
  "sandboxGroupPages.terminateStarted_other": {
    message: "Terminating {count} sandboxes",
    description: "Toast: terminates were accepted",
  },
  "sandboxGroupPages.suspendSandbox": {
    message: "Suspend sandbox",
    description: "Menu item of a sandbox's row and of its drawer",
  },
  "sandboxGroupPages.terminateSandbox": {
    message: "Terminate sandbox",
    description: "Menu item of a sandbox's row and of its drawer",
  },
  "sandboxGroupPages.sandboxActions": {
    message: "Sandbox actions",
    description:
      "Accessible name of the menu of a sandbox's row and of its drawer",
  },
  "sandboxGroupPages.loadSandboxError": {
    message: "Couldn't load the sandbox",
    description: "A sandbox's drawer failed to load",
  },
  "sandboxGroupPages.loadSandboxesError": {
    message: "Couldn't load sandboxes",
    description: "The list failed to load",
  },
  "sandboxGroupPages.noMatchingSandboxes": {
    message: "No matching sandboxes",
    description: "Empty state with filters",
  },
  "sandboxGroupPages.noMatchingSandboxesHelp": {
    message: "Try another search, or widen the time range.",
    description: "Empty state with filters",
  },
  "sandboxGroupPages.clearFilters": {
    message: "Clear filters",
    description: "Button: reset the search and time range",
  },
  "sandboxGroupPages.firstSandboxTitle": {
    message: "Create your first sandbox",
    description: "Empty state title of the Sandboxes page",
  },
  "sandboxGroupPages.firstSandboxDescription": {
    message:
      "Spin up a sandbox from the CLI, or set up your code to create sandboxes programmatically with the TypeScript and Python SDKs.",
    description: "Empty state body of the Sandboxes page",
  },
  "sandboxGroupPages.starterCli": {
    message: "CLI",
    description: "Starter tab: the command line",
  },
  "sandboxGroupPages.starterSdk": {
    message: "SDK",
    description: "Starter tab: the SDKs",
  },
  "sandboxGroupPages.starterInstallCli": {
    message: "Install or update to the latest CLI",
    description: "Starter step",
  },
  "sandboxGroupPages.starterHomebrew": {
    message: "Homebrew",
    description: "Install method",
  },
  "sandboxGroupPages.starterDirect": {
    message: "Direct download",
    description: "Install method",
  },
  "sandboxGroupPages.starterLogin": {
    message: "Log in and use this workspace",
    description: "Starter step",
  },
  "sandboxGroupPages.starterCreateSandbox": {
    message: "Create a sandbox with the defaults",
    description: "Starter step",
  },
  "sandboxGroupPages.starterApiKey": {
    message: "Set your API key",
    description: "Starter step",
  },
  "sandboxGroupPages.starterApiKeyHelp": {
    message:
      "Run this in the terminal you'll run your code from. The SDK reads your key from the RENDER_API_KEY environment variable. Replace the placeholder with a bex API key.",
    description: "Starter step help",
  },
  "sandboxGroupPages.starterInstallSdk": {
    message: "Set up a project and install the SDK",
    description: "Starter step",
  },
  "sandboxGroupPages.starterPythonNeeds": {
    message:
      "Needs Python 3.10 or later. -U upgrades an older SDK; 1.4.0 and earlier have no sandbox support.",
    description: "Starter step help",
  },
  "sandboxGroupPages.starterNodeNeeds": {
    message:
      "Needs Node.js 18 or later. @latest also upgrades an older SDK that is already installed.",
    description: "Starter step help",
  },
  "sandboxGroupPages.starterFirstSandboxFile": {
    message: "Initialize your first sandbox",
    description: "Starter step",
  },
  "sandboxGroupPages.starterRun": {
    message: "Run your code locally",
    description: "Starter step",
  },
  "sandboxGroupPages.starterTypeScript": {
    message: "TypeScript",
    description: "SDK language",
  },
  "sandboxGroupPages.starterPython": {
    message: "Python",
    description: "SDK language",
  },
  "sandboxGroupPages.colSandbox": { message: "Sandbox", description: "Column" },
  "sandboxGroupPages.colStatus": { message: "Status", description: "Column" },
  "sandboxGroupPages.colCreated": { message: "Created", description: "Column" },
  "sandboxGroupPages.colDuration": {
    message: "Duration",
    description: "Column",
  },
  "sandboxGroupPages.colPlan": { message: "Plan", description: "Column" },
  "sandboxGroupPages.colSource": {
    message: "Started from",
    description: "Column: the image or snapshot a sandbox started from",
  },
  "sandboxGroupPages.colActions": {
    message: "Actions",
    description: "Screen-reader name of the column that holds each row's menu",
  },
  "sandboxGroupPages.selectAll": {
    message: "Select every sandbox on this page",
    description: "Accessible name of the select-all checkbox",
  },
  "sandboxGroupPages.selectSandbox": {
    message: "Select {name}",
    description: "Accessible name of a row's checkbox",
  },
  "sandboxGroupPages.baseImage": {
    message: "Base image",
    description: "A sandbox started from the default image",
  },
  "sandboxGroupPages.importedImage": {
    message: "Imported image",
    description: "A sandbox started from an imported image",
  },
  "sandboxGroupPages.previousPage": {
    message: "Previous",
    description: "Paging button",
  },
  "sandboxGroupPages.nextPage": {
    message: "Next",
    description: "Paging button",
  },
  "sandboxGroupPages.switchedToRunning": {
    message: "Your selected sandbox stopped. Switched to a running one.",
    description: "Toast when the open sandbox stops",
  },
  "sandboxGroupPages.copied": { message: "Copied", description: "Copy toast" },
  "sandboxGroupPages.copyError": {
    message: "Couldn't copy",
    description: "Copy failed toast",
  },
  "sandboxGroupPages.copySandboxId": {
    message: "Copy sandbox ID",
    description: "Copy button",
  },
  "sandboxGroupPages.copySnapshotId": {
    message: "Copy snapshot ID",
    description: "Copy button",
  },
  "sandboxGroupPages.tabEvents": {
    message: "Events",
    description: "Drawer tab",
  },
  "sandboxGroupPages.tabDetails": {
    message: "Details",
    description: "Drawer tab and section",
  },
  "sandboxGroupPages.tabLogs": {
    message: "Logs",
    description: "Drawer tab: the sandbox's command output (w1/m757)",
  },
  "sandboxGroupPages.tabShell": {
    message: "Shell",
    description: "Drawer tab: a web shell in the sandbox (w8-routine/m991)",
  },
  "sandboxGroupPages.shellConnecting": {
    message: "Connecting…",
    description: "Shell status while it connects, Render's words",
  },
  "sandboxGroupPages.shellConnected": {
    message: "Connected",
    description: "Shell status when the shell is live",
  },
  "sandboxGroupPages.shellExited": {
    message: "The shell exited.",
    description: "Shell status when the shell exited, Render's words",
  },
  "sandboxGroupPages.shellDisconnected": {
    message: "The shell disconnected.",
    description:
      "Shell status when the server ended the shell for a stated reason, Render's words",
  },
  "sandboxGroupPages.shellCouldNotStart": {
    message: "The shell couldn't start.",
    description:
      "Shell status when it failed to start or connect, Render's words",
  },
  "sandboxGroupPages.shellCouldNotStartRetry": {
    message: "The shell couldn't start. Try again shortly.",
    description:
      "Shell error when it could not start for a reason it does not name, Render's words",
  },
  "sandboxGroupPages.shellStartNew": {
    message: "Start a new shell",
    description:
      "Button that opens a new shell after one ended, Render's words",
  },
  "sandboxGroupPages.shellEndRevoked": {
    message: "Your access to this sandbox ended.",
    description:
      "Shell end reason: the caller lost access to the sandbox (deliberately unspecific)",
  },
  "sandboxGroupPages.shellEndStopped": {
    message: "The sandbox stopped running. Start a new shell to resume it.",
    description:
      "Shell end reason: the sandbox stopped running (suspended or ended) under the shell",
  },
  "sandboxGroupPages.shellEndTimeout": {
    message:
      "The shell reached its time limit. Start a new shell to keep working.",
    description: "Shell end reason: it reached its time limit",
  },
  "sandboxGroupPages.shellEndUnverified": {
    message:
      "Your access couldn't be re-checked, so the shell closed. Start a new shell to try again.",
    description:
      "Shell end reason: the periodic access check could not complete",
  },
  "sandboxGroupPages.shellEndIdle": {
    message:
      "Closed after {duration} without activity, so the sandbox can suspend.",
    description:
      "Shell end: the dashboard closed a shell that had no input or output for the sandbox's idle timeout; {duration} is that timeout (15m, 1h 30m), Render's words",
  },
  "sandboxGroupPages.shellLimited": {
    message: "Shell access is limited",
    description: "Title when the caller may not open a shell, Render's words",
  },
  "sandboxGroupPages.shellProtected": {
    message: "Protected environment",
    description:
      "Title when a protected environment's rule refuses the shell, Render's words",
  },
  "sandboxGroupPages.shellForbidden": {
    message: "You don't have permission to open a shell in this sandbox.",
    description:
      "Why the caller may not open a shell in the sandbox, Render's words",
  },
  "sandboxGroupPages.shellSuspended": {
    message: "This sandbox is suspended",
    description:
      "Shell tab of a suspended sandbox before the person resumes it, Render's words",
  },
  "sandboxGroupPages.shellResumeAndOpen": {
    message: "Resume and open shell",
    description:
      "Button that resumes a suspended sandbox and opens its shell, Render's words",
  },
  "sandboxGroupPages.shellUnavailable": {
    message:
      "The in-browser shell isn't enabled on this platform. Connect over SSH instead.",
    description:
      "Shell error when the browser shell is not configured on the platform",
  },
  "sandboxGroupPages.shellStillResuming": {
    message: "The sandbox is still resuming. Try again shortly.",
    description:
      "Shell error when the sandbox did not finish resuming yet, Render's words",
  },
  "sandboxGroupPages.shellGroupLimit": {
    message:
      "This group is at its limit of {limit} running sandboxes. Stop one, then try again.",
    description:
      "Shell error when the sandbox's group is at its concurrency limit; {limit} is the limit, Render's words",
  },
  "sandboxGroupPages.shellGroupLimitNoCount": {
    message:
      "This group is at its limit of running sandboxes. Stop one, then try again.",
    description:
      "Shell error when the sandbox's group is at its concurrency limit and the limit is unknown, Render's words",
  },
  "sandboxGroupPages.shellSandboxEnded": {
    message: "The sandbox has ended, so a shell can't start.",
    description: "Shell error when the sandbox has ended, Render's words",
  },
  "sandboxGroupPages.shellNotAvailable": {
    message: "A shell isn't available for this sandbox. It may have ended.",
    description: "Shell error when the sandbox is not found, Render's words",
  },
  "sandboxGroupPages.viewInLogs": {
    message: "View in logs",
    description:
      "Execution event action: open the Logs tab on the command's run, Render's words",
  },
  "sandboxGroupPages.eventFullCommand": {
    message: "Full command",
    description:
      "Execution event's code block title: a command's full command, Render's words (w1/225)",
  },
  "sandboxGroupPages.eventPath": {
    message: "Path",
    description:
      "Execution event's code block title: a file transfer's path, Render's words (w1/225)",
  },
  "sandboxGroupPages.copyFullCommand": {
    message: "Copy full command",
    description: "Copy button in a command's code block, Render's words",
  },
  "sandboxGroupPages.copyPath": {
    message: "Copy path",
    description: "Copy button in a file transfer's code block, Render's words",
  },
  "sandboxGroupPages.eventExitCode": {
    message: "Exit code",
    description:
      "Execution event card row label: the command's exit code, Render's words",
  },
  "sandboxGroupPages.eventExecutionId": {
    message: "Execution ID",
    description:
      "Execution event card row label: the execution's id, Render's words",
  },
  "sandboxGroupPages.copyExecutionId": {
    message: "Copy execution ID",
    description: "Copy button beside an execution's id, Render's words",
  },
  "sandboxGroupPages.showMore": {
    message: "Show more",
    description: "Code block: show a long command whole, Render's words",
  },
  "sandboxGroupPages.showLess": {
    message: "Show less",
    description: "Code block: cut a long command back, Render's words",
  },
  "sandboxGroupPages.logsEmptyTitle": {
    message: "No logs to show",
    description: "Sandbox Logs tab: empty-state title, Render's",
  },
  "sandboxGroupPages.logsEmptyBody": {
    message: "No logs were found in the selected time range.",
    description:
      "Sandbox Logs tab: empty-state body for a range that has ended, Render's",
  },
  "sandboxGroupPages.logsLoading": {
    message: "Loading logs…",
    description: "Sandbox Logs tab: loading status",
  },
  "sandboxGroupPages.logsRangeLabel": {
    message: "Time range",
    description: "Sandbox Logs tab: accessible label of the time range picker",
  },
  "sandboxGroupPages.tabVersions": {
    message: "Versions",
    description: "Image drawer tab",
  },
  "sandboxGroupPages.sandboxGoneTitle": {
    message: "Sandbox not found",
    description: "A sandbox that does not exist here",
  },
  "sandboxGroupPages.sandboxGoneDescription": {
    message: "{id} isn't a sandbox you can see in this group.",
    description: "A sandbox that does not exist here",
  },
  "sandboxGroupPages.loadingEvents": {
    message: "Loading events",
    description: "Events tab loading",
  },
  "sandboxGroupPages.loadEventsError": {
    message: "Couldn't load events. Try again shortly.",
    description: "Events tab error",
  },
  "sandboxGroupPages.noEvents": {
    message: "No events yet.",
    description: "Events tab empty",
  },
  "sandboxGroupPages.loadingEarlierEvents": {
    message: "Loading earlier events",
    description:
      "Accessible name of the spinner at the top of a sandbox's Events panel while it loads the page of events before the oldest one shown",
  },
  "sandboxGroupPages.eventCreated": {
    message: "Created",
    description: "Lifecycle event",
  },
  "sandboxGroupPages.eventReady": {
    message: "Ready",
    description: "Lifecycle event",
  },
  "sandboxGroupPages.eventSuspending": {
    message: "Suspending",
    description: "Lifecycle event",
  },
  "sandboxGroupPages.eventSuspended": {
    message: "Suspended",
    description: "Lifecycle event",
  },
  "sandboxGroupPages.eventResuming": {
    message: "Resuming",
    description: "Lifecycle event",
  },
  "sandboxGroupPages.eventTerminated": {
    message: "Terminated",
    description: "Lifecycle event",
  },
  "sandboxGroupPages.eventErrored": {
    message: "Errored",
    description: "Lifecycle event",
  },
  "sandboxGroupPages.eventFileTransfer": {
    message: "File transfer ({operation})",
    description: "An execution event that moved a file",
  },
  "sandboxGroupPages.eventSource": {
    message: "Source",
    description: "Creation source in a sandbox lifecycle event",
  },
  "sandboxGroupPages.eventApiKey": {
    message: "API key",
    description: "API key identifier in a sandbox lifecycle event",
  },
  "sandboxGroupPages.eventSnapshotId": {
    message: "Snapshot ID",
    description: "Snapshot identifier in the sandbox Events drawer",
  },
  "sandboxGroupPages.eventResumed": {
    message: "Resumed",
    description: "Lifecycle event: a resumed sandbox is running",
  },
  "sandboxGroupPages.eventRan": {
    message: "Ran",
    description: "Event label followed by the command it ran",
  },
  "sandboxGroupPages.eventSnapshot": {
    message: "Snapshot",
    description: "A snapshot event",
  },
  "sandboxGroupPages.viewSnapshot": {
    message: "View snapshot",
    description: "Link to a snapshot's drawer",
  },
  "sandboxGroupPages.sourceSdk": {
    message: "SDK",
    description: "Source: an SDK",
  },
  "sandboxGroupPages.sourceCli": {
    message: "CLI",
    description: "Source: the CLI",
  },
  "sandboxGroupPages.sourceApi": {
    message: "API",
    description: "Source: the API",
  },
  "sandboxGroupPages.sourceDashboard": {
    message: "Dashboard",
    description: "Source: the dashboard",
  },
  "sandboxGroupPages.triggerIdleTimeout": {
    message: "Idle timeout",
    description: "Trigger: the idle timeout",
  },
  "sandboxGroupPages.triggerSystem": {
    message: "bex",
    description: "Trigger: the platform itself",
  },
  "sandboxGroupPages.triggerConnection": {
    message: "New command or file transfer",
    description:
      "Trigger: a resume a command, a file transfer or a URL request started",
  },
  "sandboxGroupPages.triggerManual": {
    message: "Manual",
    description: "Trigger: a transition a caller asked for",
  },
  "sandboxGroupPages.triggerGroupSuspended": {
    message: "Sandbox group suspended",
    description: "Trigger and suspend line: the sandbox's group was suspended",
  },
  "sandboxGroupPages.triggerWorkspaceSuspended": {
    message: "Workspace suspended",
    description: "Trigger and suspend line: the workspace was suspended",
  },
  "sandboxGroupPages.sourceSsh": {
    message: "SSH",
    description: "Source: an SSH session",
  },
  "sandboxGroupPages.eventBy": {
    message: "By",
    description:
      "Lifecycle event row: who made the transition, or the surface it came through",
  },
  "sandboxGroupPages.eventVia": {
    message: "via {source}",
    description:
      "After a person in a lifecycle event: the surface the request came through, e.g. via CLI",
  },
  "sandboxGroupPages.eventRanFor": {
    message: "Ran for",
    description:
      "Terminated event row: how long the sandbox ran, from its creation to its termination",
  },
  "sandboxGroupPages.eventTime": {
    message: "Time",
    description:
      "Last row of every card in a sandbox's Events panel: the event's date and time to the second, with the reader's time zone",
  },
  "sandboxGroupPages.eventFailedAttempts": {
    message: "Failed attempts",
    description:
      "Failed suspend event row: how many suspend attempts failed in a row",
  },
  "sandboxGroupPages.eventResumeFailed": {
    message: "Resume failed",
    description: "Lifecycle event: a resume that failed",
  },
  "sandboxGroupPages.eventFailedToStart": {
    message: "Failed to start",
    description:
      "Lifecycle event: a sandbox that errored while it was being created",
  },
  "sandboxGroupPages.eventLabelTerminated": {
    message: "{label} · terminated",
    description:
      "Lifecycle event: a sandbox that errored and was then terminated; {label} is the error event, e.g. Errored",
  },
  "sandboxGroupPages.suspendCauseIdleTimeout": {
    message: "Reached configured idle timeout ({timeout})",
    description: "Why a sandbox is suspended: its idle timeout, e.g. 5m",
  },
  "sandboxGroupPages.suspendCauseIdleTimeoutBare": {
    message: "Reached configured idle timeout",
    description:
      "Why a sandbox is suspended: its idle timeout, with no value to show",
  },
  "sandboxGroupPages.suspendCauseSystem": {
    message: "Suspended by bex",
    description: "Why a sandbox is suspended: the platform suspended it",
  },
  "sandboxGroupPages.suspendCauseWhoVia": {
    message: "{who} via {source}",
    description:
      "Why a sandbox is suspended: a person asked through a surface, e.g. ada@example.com via CLI",
  },
  "sandboxGroupPages.suspendCauseRequestedBy": {
    message: "Requested by {who}",
    description:
      "Why a sandbox is suspended: a person asked, through no known surface",
  },
  "sandboxGroupPages.suspendCauseRequestedVia": {
    message: "Requested via {source}",
    description:
      "Why a sandbox is suspended: a request through a surface, by no one shown",
  },
  "sandboxGroupPages.suspendCauseUnavailable": {
    message: "Details unavailable",
    description:
      "A suspended sandbox's status tooltip when its events could not be read",
  },
  "sandboxGroupPages.suspendCauseNone": {
    message: "No cause recorded",
    description: "A suspended sandbox's status tooltip when no event says why",
  },
  "sandboxGroupPages.loading": {
    message: "Loading",
    description: "Loading text",
  },
  "sandboxGroupPages.loadSnapshotsError": {
    message: "Couldn't load snapshots",
    description: "Snapshots failed to load",
  },
  "sandboxGroupPages.detailSandboxId": {
    message: "Sandbox ID",
    description: "Detail label",
  },
  "sandboxGroupPages.detailGroup": {
    message: "Group",
    description: "Detail label",
  },
  "sandboxGroupPages.detailPlan": {
    message: "Plan",
    description: "Detail label",
  },
  "sandboxGroupPages.planSize": {
    message: "{plan} ({cpus} CPU, {memory} GB)",
    description: "A plan with its size",
  },
  "sandboxGroupPages.detailCreated": {
    message: "Created",
    description: "Detail label",
  },
  "sandboxGroupPages.detailEnded": {
    message: "Ended",
    description: "Detail label",
  },
  "sandboxGroupPages.detailCost": {
    message: "Cost",
    description:
      "Detail label: what the bill charges the sandbox so far, in USD (Render's drawer's Cost)",
  },
  "sandboxGroupPages.detailDuration": {
    message: "Duration",
    description: "Detail label",
  },
  "sandboxGroupPages.detailTimeout": {
    message: "Timeout",
    description: "Detail label",
  },
  "sandboxGroupPages.detailIdleTimeout": {
    message: "Idle timeout",
    description: "Detail label",
  },
  "sandboxGroupPages.off": {
    message: "Off",
    description: "A timeout that is off",
  },
  "sandboxGroupPages.detailNetwork": {
    message: "Network",
    description: "Detail label",
  },
  "sandboxGroupPages.networkAllowAll": {
    message: "Allow all",
    description: "Network policy",
  },
  "sandboxGroupPages.networkDenyAll": {
    message: "Deny all",
    description: "Network policy",
  },
  "sandboxGroupPages.networkAllowList": {
    message: "Allow list",
    description: "Network policy",
  },
  "sandboxGroupPages.detailSource": {
    message: "Started from",
    description: "Detail label",
  },
  "sandboxGroupPages.goToSnapshot": {
    message: "Go to snapshot",
    description: "Link to the snapshot a sandbox started from",
  },
  "sandboxGroupPages.goToImage": {
    message: "Go to image",
    description: "Link to the image a sandbox started from",
  },
  "sandboxGroupPages.detailTrigger": {
    message: "Trigger",
    description: "Detail label: what started the sandbox",
  },
  "sandboxGroupPages.detailUser": {
    message: "User",
    description: "Detail label: who started the sandbox",
  },
  "sandboxGroupPages.detailError": {
    message: "Error",
    description: "Detail label",
  },
  "sandboxGroupPages.errorUnknown": {
    message:
      "bex couldn't tell why this sandbox errored. Try again, or {support} with the sandbox ID.",
    description: "An errored sandbox with no known reason",
  },
  "sandboxGroupPages.snapshotCapturing": {
    message: "Capturing",
    description: "Snapshot status",
  },
  "sandboxGroupPages.snapshotAvailable": {
    message: "Available",
    description: "Snapshot status",
  },
  "sandboxGroupPages.snapshotFailed": {
    message: "Failed",
    description: "Snapshot status",
  },
  "sandboxGroupPages.snapshotFailureInternal": {
    message: "An internal error stopped the capture.",
    description: "Snapshot failure",
  },
  "sandboxGroupPages.snapshotFailureTimeout": {
    message: "This capture timed out.",
    description: "Snapshot failure",
  },
  "sandboxGroupPages.snapshotFailureSourceTerminated": {
    message: "The source sandbox was terminated before the capture finished.",
    description: "Snapshot failure",
  },
  "sandboxGroupPages.snapshotFailureSourceErrored": {
    message: "The source sandbox errored before the capture finished.",
    description: "Snapshot failure",
  },
  "sandboxGroupPages.snapshotFailedHelp": {
    message:
      "Create a new snapshot to try again. New sandboxes can't start from it.",
    description: "After a snapshot failure",
  },
  "sandboxGroupPages.viewInTimeline": {
    message: "View in timeline",
    description:
      "Failed snapshot's action: open its source sandbox's Events tab on the snapshot's event, Render's words",
  },
  "sandboxGroupPages.noMatchingSnapshots": {
    message: "No matching snapshots",
    description: "Empty state with filters",
  },
  "sandboxGroupPages.firstSnapshotTitle": {
    message: "Create your first snapshot",
    description: "Empty state title of the Snapshots page",
  },
  "sandboxGroupPages.firstSnapshotDescription": {
    message:
      "Capture a snapshot to save a sandbox's files. Start new sandboxes from the same point without setting everything up again.",
    description: "Empty state body of the Snapshots page",
  },
  "sandboxGroupPages.firstSnapshotNeedsRunning": {
    message: "You need a running sandbox to create a snapshot.",
    description: "Empty state note",
  },
  "sandboxGroupPages.starterSnapshotSandbox": {
    message: "Snapshot a running sandbox",
    description: "Starter step",
  },
  "sandboxGroupPages.starterStartFromSnapshot": {
    message: "Create sandboxes from the snapshot",
    description: "Starter step",
  },
  "sandboxGroupPages.starterSnapshotCode": {
    message: "Set up your code",
    description: "Starter step",
  },
  "sandboxGroupPages.colSnapshot": {
    message: "Snapshot",
    description: "Column",
  },
  "sandboxGroupPages.colSourceSandbox": {
    message: "Source sandbox",
    description: "Column and detail label",
  },
  "sandboxGroupPages.colSize": {
    message: "Size",
    description: "Column and detail label",
  },
  "sandboxGroupPages.colCaptured": {
    message: "Captured",
    description: "Column and detail label",
  },
  "sandboxGroupPages.colExpires": {
    message: "Expires",
    description: "Column and detail label",
  },
  "sandboxGroupPages.never": {
    message: "Never",
    description: "A snapshot that never expires",
  },
  "sandboxGroupPages.snapshotGoneTitle": {
    message: "Snapshot not found",
    description: "A snapshot that does not exist here",
  },
  "sandboxGroupPages.snapshotGoneDescription": {
    message:
      "{id} isn't a snapshot you can see in this workspace. It may have been deleted or expired.",
    description: "A snapshot that does not exist here",
  },
  "sandboxGroupPages.detailType": {
    message: "Type",
    description: "Detail label: snapshot kind",
  },
  "sandboxGroupPages.kindFilesystem": {
    message: "Filesystem",
    description: "Snapshot kind",
  },
  "sandboxGroupPages.kindRuntime": {
    message: "Runtime",
    description: "Snapshot kind",
  },
  "sandboxGroupPages.detailResourceConstraint": {
    message: "Resource constraint",
    description: "Detail label: the plan a snapshot needs",
  },
  "sandboxGroupPages.detailLifecycle": {
    message: "Lifecycle",
    description: "Detail label",
  },
  "sandboxGroupPages.lifecycleKept": {
    message: "Kept until deleted",
    description: "A snapshot with no time to live",
  },
  "sandboxGroupPages.lifecycleAfterUse": {
    message: "Expires {days} days after its last use",
    description: "A snapshot's time to live",
  },
  "sandboxGroupPages.noSandboxesFromSnapshot": {
    message: "No sandboxes have started from this snapshot.",
    description: "Snapshot drawer's sandboxes",
  },
  "sandboxGroupPages.restoreTitle": {
    message: "Start a sandbox from this snapshot",
    description: "Snapshot drawer starter code",
  },
  "sandboxGroupPages.deleteSnapshot": {
    message: "Delete snapshot",
    description: "Button",
  },
  "sandboxGroupPages.deleteSnapshotTitle": {
    message: "Delete snapshot?",
    description: "Confirmation title",
  },
  "sandboxGroupPages.deleteSnapshotDescription": {
    message:
      "This permanently deletes {name}. New sandboxes can't start from it. Sandboxes already started from it keep running.",
    description: "Confirmation body",
  },
  "sandboxGroupPages.deleteSnapshotError": {
    message: "Couldn't delete the snapshot. Try again.",
    description: "Toast",
  },
  "sandboxGroupPages.snapshotDeleted": {
    message: "Deleted snapshot {name}",
    description: "Toast",
  },
  "sandboxGroupPages.imageQueued": {
    message: "Queued",
    description: "Image status",
  },
  "sandboxGroupPages.imageImporting": {
    message: "Importing",
    description: "Image status",
  },
  "sandboxGroupPages.imageAvailable": {
    message: "Available",
    description: "Image status",
  },
  "sandboxGroupPages.imageUnavailable": {
    message: "Unavailable",
    description: "Image status: no version can start a sandbox",
  },
  "sandboxGroupPages.imageFailed": {
    message: "Failed",
    description: "Image version status",
  },
  "sandboxGroupPages.imageLatest": {
    message: "Latest",
    description: "The newest available version of an image",
  },
  "sandboxGroupPages.imageImportingHelp": {
    message:
      "Sandboxes start from the latest available version until this one finishes.",
    description: "A version still importing",
  },
  "sandboxGroupPages.imageFailureTimeout": {
    message: "The import took too long.",
    description: "Image failure",
  },
  "sandboxGroupPages.imageFailureRetries": {
    message: "The import failed after several tries.",
    description: "Image failure",
  },
  "sandboxGroupPages.imageFailureCredentials": {
    message: "bex couldn't pull the image. Check the registry credentials.",
    description: "Image failure",
  },
  "sandboxGroupPages.imageFailureNotFound": {
    message: "bex couldn't find the image. Check the image name and tag.",
    description: "Image failure",
  },
  "sandboxGroupPages.imageFailurePull": {
    message: "bex couldn't pull the image.",
    description: "Image failure",
  },
  "sandboxGroupPages.imageFailurePlatform": {
    message: "The image is for {platform}. Sandboxes support only linux/amd64.",
    description: "Image failure",
  },
  "sandboxGroupPages.imageFailureMissing": {
    message:
      "The image is missing {what}, which sandboxes need to start. Use an image with a shell, like a slim or Alpine variant.",
    description: "Image failure",
  },
  "sandboxGroupPages.imageFailureConvert": {
    message: "bex couldn't convert the image. Try importing it again.",
    description: "Image failure",
  },
  "sandboxGroupPages.imageFailureLayers": {
    message: "bex couldn't read the image's layers.",
    description: "Image failure",
  },
  "sandboxGroupPages.imageFailureStart": {
    message: "The import couldn't start.",
    description: "Image failure",
  },
  "sandboxGroupPages.imageFailureStopped": {
    message: "The import stopped before it finished.",
    description: "Image failure",
  },
  "sandboxGroupPages.loadImagesError": {
    message: "Couldn't load images",
    description: "Images failed to load",
  },
  "sandboxGroupPages.noMatchingImages": {
    message: "No matching images",
    description: "Empty state with a search",
  },
  "sandboxGroupPages.firstImageTitle": {
    message: "Import your first image",
    description: "Empty state title of the Custom images page",
  },
  "sandboxGroupPages.firstImageDescription": {
    message:
      "Import an image from a registry so sandboxes can start from it. Import one with the CLI or the SDK, then start sandboxes from it.",
    description: "Empty state body of the Custom images page",
  },
  "sandboxGroupPages.starterImportImage": {
    message: "Import an image (linux/amd64)",
    description: "Starter step",
  },
  "sandboxGroupPages.starterStartFromImage": {
    message: "Create sandboxes from the image",
    description: "Starter step",
  },
  "sandboxGroupPages.starterImportCode": {
    message: "Import images",
    description: "Starter step",
  },
  "sandboxGroupPages.colImage": { message: "Image", description: "Column" },
  "sandboxGroupPages.colSourceImage": {
    message: "Source",
    description: "Column: the registry image",
  },
  "sandboxGroupPages.colLatestAvailable": {
    message: "Latest available",
    description: "Column: the newest available version's digest",
  },
  "sandboxGroupPages.colUpdated": {
    message: "Updated",
    description: "Column: the newest import",
  },
  "sandboxGroupPages.imageGoneTitle": {
    message: "Image not found",
    description: "An image name with no versions",
  },
  "sandboxGroupPages.imageGoneDescription": {
    message: "This group has no image named {name}.",
    description: "An image name with no versions",
  },
  "sandboxGroupPages.detailLatestAvailable": {
    message: "Latest available version",
    description: "Detail label",
  },
  "sandboxGroupPages.detailImageSource": {
    message: "Source",
    description: "Detail label: the registry",
  },
  "sandboxGroupPages.detailImage": {
    message: "Image",
    description: "Detail label",
  },
  "sandboxGroupPages.detailDigest": {
    message: "Digest",
    description: "Detail label",
  },
  "sandboxGroupPages.detailVersionId": {
    message: "Version ID",
    description: "Detail label",
  },
  "sandboxGroupPages.noSandboxesFromImage": {
    message: "No sandboxes have started from this image.",
    description: "Image drawer's sandboxes",
  },
  "sandboxGroupPages.general": {
    message: "General",
    description: "Settings section",
  },
  "sandboxGroupPages.makeDefault": {
    message: "Make default",
    description: "Button: make this the workspace's default group",
  },
  "sandboxGroupPages.madeDefault": {
    message: "{name} is now the default sandbox group",
    description: "Toast",
  },
  "sandboxGroupPages.makeDefaultError": {
    message: "Unable to make {name} the default sandbox group. Try again?",
    description: "Toast: Make default failed and bex-api gave no reason",
  },
  "sandboxGroupPages.nameHelp": {
    message: "A unique name for your sandbox group.",
    description:
      "Help under the Name row on a sandbox group's Settings page (Render's words)",
  },
  "sandboxGroupPages.namePlaceholder": {
    message: "example-agent-sandboxes",
    description:
      "Placeholder of the emptied Name field on a sandbox group's Settings page (Render's example)",
  },
  "sandboxGroupPages.nameEdit": {
    message: "Edit name",
    description: "Accessible name of the Name row's edit (pencil) button",
  },
  "sandboxGroupPages.nameRequired": {
    message: "Required",
    description: "Error under the Name field when it is empty",
  },
  "sandboxGroupPages.nameSaved": {
    message: "Saved the name",
    description: "Toast after a sandbox group was renamed",
  },
  "sandboxGroupPages.renameError": {
    message: "Unable to rename sandbox group. Try again?",
    description:
      "Toast: a rename failed and bex-api gave no reason (Render's words)",
  },
  "sandboxGroupPages.limitHelp": {
    message:
      "The maximum number of sandboxes that can run at the same time in this group.",
    description:
      "Help under the read-only Concurrency limit row on a sandbox group's Settings page (Render's words)",
  },
  "sandboxGroupPages.customImages": {
    message: "Custom images",
    description:
      "What a group delete removes: its imported images, in Render's longer words for them there",
  },
  "sandboxGroupPages.brokeredCredentials": {
    message: "Brokered credentials",
    description: "What a group delete removes",
  },
  "sandboxGroupPages.deleteRow": {
    message: "{label}: {n}",
    description:
      "One row of the delete confirmation's list: what goes with the group and how many",
  },
  "sandboxGroupPages.deleteCountActiveSuspended": {
    message: "{active} active, {suspended} suspended",
    description:
      "Count of a group's sandboxes in the delete confirmation, with suspended ones (Render's words)",
  },
  "sandboxGroupPages.deleteCountActive": {
    message: "{active} active",
    description:
      "Count of a group's sandboxes in the delete confirmation, none suspended (Render's words)",
  },
  "sandboxGroupPages.deleteCountAvailable": {
    message: "{n} available",
    description:
      "Count of a group's available snapshots in the delete confirmation (Render's words)",
  },
  "sandboxGroupPages.deleteCountImages": {
    message: "{n} image(s)",
    description:
      "Count of a group's custom images in the delete confirmation (Render's words)",
  },
  "sandboxGroupPages.deleteCountCredentials": {
    message: "{n} credential(s)",
    description:
      "Count of a group's brokered credentials in the delete confirmation (Render's words)",
  },
  "sandboxGroupPages.deleteGroup": {
    message: "Delete sandbox group",
    description: "Button and section",
  },
  "sandboxGroupPages.deleteGroupHelp": {
    message:
      "Delete this group, with its sandboxes, snapshots, images and credentials.",
    description: "Delete section help",
  },
  "sandboxGroupPages.deleteGroupDefault": {
    message:
      "The workspace's default group can't be deleted. Make another group the default first.",
    description: "Delete section help for the default group",
  },
  "sandboxGroupPages.deleteGroupTitle": {
    message: "Delete sandbox group?",
    description: "Confirmation title",
  },
  "sandboxGroupPages.deleteGroupDescription": {
    message:
      "This sandbox group, {name}, will be permanently deleted, along with its run history, logs, and settings:",
    description: "Confirmation body",
  },
  "sandboxGroupPages.deleteGroupStops": {
    message:
      "Anything using this group via SDK, CLI, or API will stop working.",
    description: "Confirmation body",
  },
  "sandboxGroupPages.groupDeleted": {
    message: "Deleted sandbox group {name}",
    description: "Toast",
  },
  "sandboxGroupPages.deleteGroupError": {
    message: "Unable to delete sandbox group. Try again?",
    description:
      "Toast: a sandbox group's delete failed and bex-api gave no reason (Render's words)",
  },
  "sandboxGroupPages.linkLoadError": {
    message: "Couldn't open the link. Try again shortly.",
    description: "A link by id failed to resolve",
  },
  "sandboxGroupPages.backToGroups": {
    message: "Go to sandbox groups",
    description: "Button",
  },
  "sandboxGroupPages.imageActions": {
    message: "Image actions",
    description: "Menu of an image's drawer, Render's words (w22/066)",
  },
  "sandboxGroupPages.versionActions": {
    message: "Version actions",
    description: "Menu of an image version's drawer, Render's words (w22/066)",
  },
  "sandboxGroupPages.createFromLatestVersion": {
    message: "Create sandbox from latest version",
    description:
      "Image menu item: open the starter code to start a sandbox from the newest available version, Render's words",
  },
  "sandboxGroupPages.createFromThisVersion": {
    message: "Create sandbox from this version",
    description:
      "Version menu item: open the starter code to start a sandbox from this version, Render's words",
  },
  "sandboxGroupPages.createFromVersionTitle": {
    message: "Create sandboxes from this version",
    description:
      "Dialog title: starter code for a sandbox from one image version, Render's words",
  },
  "sandboxGroupPages.createFromImageTitle": {
    message: "Create sandboxes from this image",
    description:
      "Dialog title: starter code for a sandbox from an image by name, Render's words",
  },
  "sandboxGroupPages.starterCreateFromVersion": {
    message: "Create a sandbox from this version",
    description:
      "Starter step: the CLI command that starts a sandbox from this version",
  },
  "sandboxGroupPages.starterCreateFromImage": {
    message: "Create a sandbox from this image",
    description:
      "Starter step: the CLI command that starts a sandbox from this image",
  },
  "sandboxGroupPages.starterSetUpCode": {
    message: "Set up your code",
    description: "Starter step: the SDK starter file, Render's words",
  },
  "sandboxGroupPages.starterFromVersionCode": {
    message: "Here's some starter code to start a sandbox from this version.",
    description:
      "Starter step body: the SDK file starts a sandbox from this version",
  },
  "sandboxGroupPages.starterFromImageCode": {
    message: "Here's some starter code to start a sandbox from this image.",
    description:
      "Starter step body: the SDK file starts a sandbox from this image",
  },
  "sandboxGroupPages.backToImage": {
    message: "Back to {name}",
    description:
      "Accessible name of the version view's back link to its image, Render's words",
  },
  "sandboxGroupPages.copyDigest": {
    message: "Copy digest",
    description: "Copy button: an image version's digest, Render's words",
  },
  "sandboxGroupPages.detailStarted": {
    message: "Started",
    description:
      "Detail label: when an image version's import started, Render's words",
  },
  "sandboxGroupPages.detailFinished": {
    message: "Finished",
    description:
      "Detail label: when an image version's import finished, Render's words",
  },
  "sandboxGroupPages.imageVersionInternalError": {
    message: "An internal error stopped this import.",
    description:
      "Failed version banner: a reason bex has no words for, shown beneath, Render's words",
  },
  "sandboxGroupPages.imageVersionFailed": {
    message: "This import failed.",
    description: "Failed version banner with no reason, Render's words",
  },
};

export default en;
