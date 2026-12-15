import type { TranslationEntry } from "@/i18n";

const enServices: Record<string, TranslationEntry> = {
  "services.protectedConfirmationTitle": {
    message: "Protected environment confirmation",
    description: "Title of a protected-service destructive-action retry dialog",
  },
  "services.protectedConfirmationBody": {
    message:
      '"{name}" belongs to a protected environment. Enter the exact sudo command returned by bex-api to continue.',
    description: "Body of a protected-service destructive-action retry dialog",
  },
  "services.protectedConfirmationPrompt": {
    message: "Type {phrase} below to confirm.",
    description:
      "Body prompt naming the exact protected-action confirmation phrase (rendered bold by SudoCommandField)",
  },
  "services.connect": {
    message: "Connect",
    description: "Open the service connection menu",
  },
  "services.connectSSH": {
    message: "SSH",
    description: "SSH section label in the service connection menu",
  },
  "services.openBrowserTerminal": {
    message: "Open a browser terminal",
    description:
      "RequiresSshKey gate — zero-setup second door to the Web Shell (no SSH key)",
  },
  "services.connectInternal": {
    message: "Internal",
    description:
      "Internal-address section label in the service connection menu (Render's Connect → Internal tab)",
  },
  "services.connectInternalLead": {
    message:
      "All of your bex services in this workspace can communicate internally over their private network, unless an environment blocks traffic across its boundary.",
    description:
      "Connect menu's Internal section, under its title: Render's line on its Connect → Internal tab, with bex's network scope in place of Render's 'in the same region'. The private network is one per workspace, and an environment that blocks traffic across its boundary is its own (ADR128 D5, w10/064)",
  },
  "services.connectInternalFreeNote": {
    message:
      "Free web services can't receive private network traffic. Upgrade to use the internal address.",
    description:
      "Connect → Internal note for a free public web service: Render's Free plan does not support receiving private network traffic, so a sibling's internal call never reaches it (w8/m130)",
  },
  "services.headerServiceAddress": {
    message: "Service Address",
    description:
      "Label before a private service's internal address in the detail header (Render's private-service wording)",
  },
  "services.openPorts": {
    message: "Open ports",
    description:
      "Label before the TCP ports a private service's hostname serves, beside its Service Address and in Connect → Internal (Render's serviceDetails.openPorts, w6/m148)",
  },
  "services.openPortsPrimary": {
    message: "primary",
    description:
      "Marker on the open port that is the service's primary port — the <slug>:<port> suffix of its Service Address (w6/m148)",
  },
  "services.internalCopy": {
    message: "Copy internal address",
    description: "Copy service internal address button",
  },
  "services.internalCopied": {
    message: "Internal address copied",
    description: "Successful internal address copy",
  },
  "services.internalCopyError": {
    message: "Couldn't copy internal address",
    description: "Failed internal address copy",
  },
  "services.sshCopy": {
    message: "Copy SSH command",
    description: "Copy service SSH command button",
  },
  "services.sshCopied": {
    message: "SSH command copied",
    description: "Successful SSH command copy",
  },
  "services.sshCopyError": {
    message: "Couldn't copy SSH command",
    description: "Failed SSH command copy",
  },
  "services.sshUnavailable": {
    message: "SSH isn't available",
    description: "Service header state when no SSH address is advertised",
  },
  "services.sshUnavailableHint": {
    message:
      "SSH requires a running paid web, private, or background service and an active gateway.",
    description: "Explanation for a service without an SSH address",
  },
  "services.sshUnavailableSuspended": {
    message: "This service is suspended. Resume it to connect over SSH.",
    description: "Why SSH is unavailable on a suspended service (w4/143)",
  },
  "services.sshUnavailableSuspendedFree": {
    message:
      "This service is suspended, and SSH needs a paid compute plan. Resuming restores traffic; Free services still don't include shell access.",
    description:
      "Why SSH is unavailable on a suspended Free service: both blockers, without implying a resume grants SSH (w4/m183)",
  },
  "services.sshUnavailableFree": {
    message:
      "SSH needs a paid compute plan. Free services don't include shell access.",
    description: "Why SSH is unavailable on a Free-plan service (w4/143)",
  },
  "services.sshRemedyResume": {
    message: "Resume service",
    description:
      "Link from an SSH-unavailable state to the service's suspend/resume setting (w4/143)",
  },
  "services.sshRemedyChangePlan": {
    message: "Change compute plan",
    description:
      "Link from an SSH-unavailable state on a Free service to its compute-plan page (w4/143)",
  },
  "services.shellDescription": {
    message: "Open a shell on a running service instance from your terminal.",
    description: "Running-instance SSH connection page description",
  },
  "services.upgradeShellTitle": {
    message: "Enable Shell Access",
    description:
      "Title of the upgrade dialog a Free service's Shell tab opens (Render's \"Enable Shell Access\", w1/m693)",
  },
  "services.upgradeDiskTitle": {
    message: "Enable Disk Access",
    description:
      "Title of the upgrade dialog a Free service's Disk tab opens (Render's \"Enable Disk Access\", w1/m693)",
  },
  "services.upgradeDescription": {
    message: "Upgrade your instance and get more out of bex.",
    description:
      "Description under the upgrade dialog's title on a Free service's Shell and Disk tabs (Render's words with bex's name, w1/m693)",
  },
  "services.upgradeShellUnsupported": {
    message: "Shell is not supported for free compute plans.",
    description:
      "Why a Free service has no Shell, the first sentence of the Shell's upgrade dialog (Render's words, w1/m693); fills {unsupported} in services.upgradeBody",
  },
  "services.upgradeDiskUnsupported": {
    message: "Disks are not supported for free compute plans.",
    description:
      "Why a Free service has no disk, the first sentence of the Disk tab's upgrade dialog (Render's words, w1/m693); fills {unsupported} in services.upgradeBody",
  },
  "services.upgradeBody": {
    message:
      "{unsupported} Upgrading to the {plan} compute plan also includes:",
    description:
      "The upgrade dialog's sentence above its list (Render's words, w1/m693): {unsupported} is services.upgradeShellUnsupported or services.upgradeDiskUnsupported, {plan} is the plan's name, Starter, in bold",
  },
  "services.upgradeIncludesZeroDowntime": {
    message: "Zero downtime",
    description:
      'List line in the upgrade dialog: a Starter service never spins down (Render\'s "Zero downtime", w1/m693)',
  },
  "services.upgradeIncludesShell": {
    message: "Web shell and SSH access",
    description:
      'List line in the upgrade dialog: Starter has the Shell and SSH (Render\'s "Web shell and SSH access", w1/m693)',
  },
  "services.upgradeIncludesDisks": {
    message: "Persistent Disks",
    description:
      'List line in the upgrade dialog: Starter can attach a persistent disk (Render\'s "Persistent Disks", w1/m693)',
  },
  "services.upgradeIncludesScaling": {
    message: "Scaling",
    description:
      'List line in the upgrade dialog: Starter scales past one instance (Render\'s "Scaling", w1/m693)',
  },
  "services.upgradeReview": {
    message: "Review upgrade options",
    description:
      "The upgrade dialog's primary button, which opens the service's Compute page (Render's words, w1/m693)",
  },
  "services.upgradeBadgeNotice": {
    message: "{link} to use this feature.",
    description:
      "Popover of the upgrade badge beside a Free service's Shell and Disk sidebar items (Render's words, w1/m693); {link} is a link whose text is services.upgradeBadgeLink, to the service's Compute page",
  },
  "services.upgradeBadgeLink": {
    message: "Upgrade your compute plan",
    description:
      "Link text inside services.upgradeBadgeNotice, opening the service's Compute page (Render's words, w1/m693)",
  },
  "services.shellSampleWelcome": {
    message: "Welcome to bex Shell.",
    description:
      "First line of the sample terminal behind a Free service's Shell upgrade dialog, after a green ==> (Render's \"Welcome to Render Shell.\" with bex's name, w1/m693)",
  },
  "services.shellSampleIntro": {
    message: "Here are some things you can do with the shell:",
    description:
      "Line of the sample terminal behind a Free service's Shell upgrade dialog (Render's words, w1/m693)",
  },
  "services.shellSampleInteract": {
    message: "Remotely interact with your service",
    description:
      "Bullet line of the sample terminal behind a Free service's Shell upgrade dialog, after \" - \" (Render's words, w1/m693)",
  },
  "services.shellSampleCareful": {
    message:
      "Be careful, astronaut! You are now in a live production environment.",
    description:
      "Line of the sample terminal behind a Free service's Shell upgrade dialog, after an astronaut emoji (Render's words, w1/m693)",
  },
  "services.shellManageKeys": {
    message: "Manage SSH public keys",
    description: "Link from a service shell page to account SSH key settings",
  },
  "services.shellUnavailableTitle": {
    message: "Shell access isn't available",
    description: "Unavailable SSH connection card title",
  },
  "services.shellUnavailableBody": {
    message:
      "Shell access requires a running paid web, private, or background service and an active SSH gateway.",
    description: "Unavailable SSH connection card explanation",
  },
  "services.shellWebTitle": {
    message: "Web Shell",
    description: "In-browser terminal card title",
  },
  "services.shellHeaderCommand": {
    message: "SSH command:",
    description:
      "Label before the copy-ready ssh command in the Shell page's header line (Render's \"SSH command:\", w1/198)",
  },
  "services.shellHeaderWithoutSsh": {
    message: "Run commands inside your service without setting up SSH.",
    description:
      "The Shell page's header line when the caller may not open a shell, so no ssh command is shown (Render's words, w1/198)",
  },
  "services.shellHeaderNeedsKey": {
    message: "{intro} To make SSH available, {link}",
    description:
      "The Shell page's header line when the caller has no SSH key (Render's words, w1/198); {link} is a link whose text is services.shellHeaderAddKeyLink, to the add-key form in Settings",
  },
  "services.shellHeaderAddKeyLink": {
    message: "add an SSH public key.",
    description:
      "Link text inside services.shellHeaderNeedsKey, opening the add-key form in Settings (Render's words, w1/198)",
  },
  "services.shellHeaderRedeploy": {
    message: "{intro} Redeploy your service to enable {link} access.",
    description:
      "The Shell page's header line when the caller may use the shell but no release of the service has gone live (Render's words, w1/251); {link} is a link reading SSH, to the SSH docs",
  },
  "services.shellHeaderCronRedeploy": {
    message: "{intro} Redeploy your cron job to enable shell access.",
    description:
      "The Shell page's header line for a cron job when the caller may use the shell but no release has gone live (w38/m1053; cron jobs do not support SSH)",
  },
  "services.shellHeaderOffline": {
    message:
      "{intro} You can only {link} into a running service. Your service is not currently running.",
    description:
      "Shell header for a released service with no ready instance. {link} is SSH documentation.",
  },
  "services.shellNoRunningInstance": {
    message: "The service has no running instance yet.",
    description: "Reason in the Shell terminal when no release has gone live.",
  },
  "services.shellConnecting": {
    message: "Connecting…",
    description:
      "Web shell: beside the spinner at the terminal's cursor while a session starts (Render's words, w1/203)",
  },
  "services.shellStillConnecting": {
    message: "Still connecting…",
    description:
      "Web shell: replaces services.shellConnecting beside the spinner once a session has been starting for 6 seconds (Render's words, w1/203)",
  },
  "services.shellReconnecting": {
    message: "Reconnecting…",
    description:
      "Web shell status bar while a dropped session tries again (Render's words)",
  },
  "services.shellDisconnected": {
    message: "The shell disconnected.",
    description:
      "Web shell status bar line after the last reconnect try failed (Render's words)",
  },
  "services.shellExited": {
    message: "The shell exited.",
    description:
      "Web shell status bar line when the shell exited cleanly (Render's words)",
  },
  "services.shellExitedWithCode": {
    message: "The shell exited with code {code}.",
    description:
      "Web shell status bar line when the shell exited with a non-zero code; {code} is the exit code (Render's words)",
  },
  "services.shellNoShell": {
    message: "This image has no /bin/sh, so the shell can't start.",
    description:
      "Web shell status bar line when the service's image has no /bin/sh; the session ends for good (Render's words)",
  },
  "services.shellStartNew": {
    message: "Start a new shell",
    description:
      "Button beside a web shell end line that opens a new session in the same terminal (Render's words)",
  },
  "services.shellMinimize": {
    message: "Minimize",
    description:
      "Button that takes a maximized web shell terminal back into the page, beside its Maximize (Render's word)",
  },
  "services.shellConnect": {
    message: "Start shell",
    description: "Button that opens a web shell session",
  },
  "services.shellErrorGeneric": {
    message: "The shell couldn't start.",
    description:
      "Web shell status bar line when the last reconnect try's shell never started (Render's words)",
  },
  "services.shellErrorUnavailable": {
    message:
      "The in-browser shell isn't enabled on this platform. Use the SSH command above instead.",
    description:
      "Web shell: the reason shown as services.shellRefusedError's {message} when the browser transport is unconfigured (503); the SSH command is in the header above the terminal",
  },
  "services.shellAccessLimited": {
    message: "Shell access is limited",
    description:
      "Web shell: title of the permission block in the terminal's place for a caller who may not open a shell, over the reason (Render's words, w1/253); a protected environment's refusal is titled environments.protectedDescription instead",
  },
  "services.shellRefusedForbidden": {
    message: "You don't have permission to open a shell for this service.",
    description:
      "Web shell: in the terminal's place when bex-api refused the caller a shell ticket (Render's words, w1/203)",
  },
  "services.shellRefusedGeneric": {
    message:
      "We were unable to launch your shell. Try refreshing the page or manually deploying your service again.",
    description:
      "Web shell: in the terminal's place when bex-api refused a shell ticket for any other reason (Render's words, w1/203)",
  },
  "services.shellRefusedError": {
    message: "Error: {message}",
    description:
      "Web shell: under services.shellRefusedGeneric; {message} is the server's reason for refusing the shell ticket (Render's words, w1/203)",
  },
  "services.shellInstanceLabel": {
    message: "Instance",
    description:
      "Words inside the Web Shell's instance picker, before the instance's suffix, as Render's button reads (w1/199)",
  },
  "services.shellInstancePickerLabel": {
    message: "Select an instance",
    description:
      "The Web Shell's instance picker's label, read only by assistive technology (Render's visually hidden words, w1/199)",
  },
  "services.shellInstanceOnlyOne": {
    message:
      "This service only has one instance. If it scales up, you can SSH into different instances.",
    description:
      "Tooltip on the Web Shell's read-only instance picker when the service runs one instance (Render's words)",
  },
  "services.shellInstanceUnavailable": {
    message: "{instance} is not available.",
    description:
      "Toast title when the instance the Shell was asked for, or was on, is gone; {instance} is the instance id's last part (Render's words)",
  },
  "services.shellInstanceConnected": {
    message: "Now connected to {instance}.",
    description:
      "Toast text under shellInstanceUnavailable: the instance the Shell went to instead (Render's words)",
  },
  "services.actions": {
    message: "Actions",
    description: "Accessible heading for service configuration row actions",
  },
  "services.statTotal": {
    message: "Total services",
    description: "Services page stat card label",
  },
  "services.statRunning": {
    message: "Running",
    description: "Services page stat card label",
  },
  "services.statSuspended": {
    message: "Suspended",
    description: "Services page stat card label",
  },
  "services.cardTitle": {
    message: "Services",
    description:
      "Services table card title, also used as the metrics page back-link",
  },
  "services.colName": {
    message: "Name",
    description: "Services table column header",
  },
  "services.colStatus": {
    message: "Status",
    description: "Services table column header",
  },
  "services.colUrl": {
    message: "URL",
    description: "Services table column header",
  },
  "services.colBlueprintName": {
    message: "Blueprint name",
    description: "Immutable service name used to match Blueprint resources.",
  },
  "services.blueprintNameHelp": {
    message:
      "Use this immutable name in services[].name in your Blueprint manifest. Display names and public hostnames can differ.",
    description: "Immutable service name used to match Blueprint resources.",
  },
  "services.colSlug": {
    message: "Slug",
    description:
      "Service detail header fact (globally-unique platform-host segment, Render's slug field)",
  },
  "services.instancesSuspended": {
    message: "0 ({n} when resumed)",
    description:
      "The header's Instances fact for a suspended service, which runs none; n is its configured count (w4/547)",
  },
  "services.instancesSleeping": {
    message: "0 ({n} when awake)",
    description:
      "The header's Instances fact for a sleeping Free service, which runs none; n is its configured count (w4/547)",
  },
  "services.colInstances": {
    message: "Instances",
    description: "Services table column header (replica count — bex-native)",
  },
  "services.colRevision": {
    message: "Revision",
    description: "Services table column header (active revision — bex-native)",
  },
  "services.colCreated": {
    message: "Created",
    description: "Services table column header (relative age from createdAt)",
  },
  "services.colActions": {
    message: "Actions",
    description: "Services table actions column header (screen-reader only)",
  },
  "services.statusRunning": {
    message: "Running",
    description: "Services table status badge",
  },
  "services.statusSuspended": {
    message: "Suspended",
    description: "Services table status badge",
  },
  "services.statusSleeping": {
    message: "Sleeping",
    description:
      "Services status badge: a free-tier App auto-hibernated after idle (bex extension)",
  },
  "services.undeployedChangesSuspendedHint": {
    message:
      "Saved changes aren't live yet. Resume the service, then deploy to apply them.",
    description:
      "Notice when a suspended service has saved settings that differ from the release it serves: no deploy can run until it resumes",
  },
  "services.undeployedChangesHint": {
    message:
      "Saved changes aren't live yet. Use a standard deploy to apply them.",
    description:
      "Notice when saved settings differ from the running release, including Save only, cancellation, rollback or restart",
  },
  "services.undeployedChangesApplyingHint": {
    message: "Saved changes go live when the current deploy finishes.",
    description:
      "Notice while an in-flight deploy already carries the saved settings, so no further deploy is needed (w4/m184)",
  },
  "services.undeployedChangesOverrideHint": {
    message:
      "This deploy runs {running}, chosen for this deploy. The saved image is {saved}; a standard deploy returns to it.",
    description:
      "Notice when a per-deploy image override (imageUrl/imgURL) runs a different image than the saved one: nothing was saved, and a standard deploy reverts to the saved image (w4/414)",
  },
  "services.statusSleepingHint": {
    message:
      "Sleeping to save resources — wakes on the next request to its public URL.",
    description:
      "Hint next to the Sleeping badge explaining free-tier auto-sleep + wake-on-request",
  },
  "services.statusPending": {
    message: "Pending",
    description: "Services table status badge",
  },
  "services.statusBuilding": {
    message: "Building",
    description: "Services table status badge",
  },
  "services.statusDeploying": {
    message: "Deploying",
    description: "Services table status badge",
  },
  "services.statusCanceled": {
    message: "Canceled",
    description:
      "Services table status badge for a service whose first-ever deploy the user canceled",
  },
  "services.statusDeleting": {
    message: "Deleting",
    description:
      "Services status badge for a service whose deletion is finalizing",
  },
  "services.statusFailed": {
    message: "Failed",
    description: "Services table status badge",
  },
  "services.statusUnknown": {
    message: "Unknown",
    description: "Services table status badge for an unrecognized phase",
  },
  "services.actionsMenu": {
    message: "Actions for {name}",
    description: "Accessible label for the per-row actions trigger",
  },
  "services.actionSuspend": {
    message: "Suspend",
    description: "Row action: park the service",
  },
  "services.actionResume": {
    message: "Resume",
    description: "Row action: bring a suspended service back",
  },
  "services.actionRestart": {
    message: "Restart",
    description:
      "Row action: restart the service on the commit or image it is running",
  },
  "services.confirmSuspendTitle": {
    message: "Suspend {name}?",
    description: "Suspend confirmation dialog title",
  },
  "services.confirmSuspendBody": {
    message:
      "The service scales to zero and stops serving traffic. Its URL and certificates are kept, and you can resume it at any time.",
    description:
      "Suspend confirmation dialog body, for the types served at a public host",
  },
  "services.confirmSuspendBodyNoUrl": {
    message:
      "The service scales to zero and stops running. You can resume it at any time.",
    description:
      "Suspend confirmation dialog body, for private services and background workers — neither has a public URL or certificates to keep",
  },
  "services.confirmSuspendBodyStatic": {
    message:
      "The site stops serving and answers 503 while suspended. Its URL and certificates are kept, and you can resume it at any time.",
    description:
      "Suspend confirmation dialog body for a static site, which has no instances to scale to zero (w4/380)",
  },
  "services.suspendCronDescription": {
    message:
      "Suspending this cron job cancels a run in progress and pauses future scheduled runs. You can resume it at any time.",
    description:
      "Cron suspension explanation in Settings and suspend confirmations; a suspend cancels the run in progress, as Render's does (w5/m775)",
  },
  "services.confirmRestartTitle": {
    message: "Restart {name}?",
    description: "Restart confirmation dialog title",
  },
  "services.confirmRestartBody": {
    message:
      "{name} restarts on the commit or image it is running now. Commits pushed since are not deployed. New instances replace the old ones once they are healthy.",
    description:
      "Restart confirmation dialog body (service header and services list). A restart keeps the running release, as on Render; it never picks up newer commits",
  },
  "services.confirmCancel": {
    message: "Cancel",
    description: "Confirmation dialog cancel button",
  },
  "services.toastSuspendSuccess": {
    message: "Suspending {name}…",
    description: "Toast shown after a suspend request is accepted",
  },
  "services.toastResumed": {
    message: "{name} has been resumed.",
    description:
      "Toast after a resume is accepted, Render's words (w3/m643); {name} is drawn in bold",
  },
  "services.toastResumeError": {
    message: "An error occurred while resuming {name}. Please try again.",
    description:
      "Toast when a resume fails and the server names no reason, Render's words (w3/m643); {name} is drawn in bold",
  },
  "services.toastRestartSuccess": {
    message: "Restarting {name}…",
    description: "Toast shown after a restart request is accepted",
  },
  "services.toastError": {
    message: "Could not update {name}. Please try again.",
    description: "Toast shown when a lifecycle action fails",
  },
  "services.errorTitle": {
    message: "Couldn't load services",
    description: "Services list error card title",
  },
  "services.errorBody": {
    message: "The request to bex-api failed. Check your connection and retry.",
    description: "Services list error card body",
  },
  "services.emptyTitle": {
    message: "No services yet",
    description: "Services list empty state title",
  },
  "services.emptyBody": {
    message: "Deploy your first App and it'll show up here.",
    description: "Services list empty state body",
  },
  "services.headerServiceId": {
    message: "Service ID:",
    description: "Service-detail header metadata label for the service id",
  },
  "services.headerServicePhase": {
    message: "Service",
    description:
      "Service-detail header label distinguishing operator/App phase from deploy status",
  },
  "services.headerLatestDeploy": {
    message: "Latest deploy",
    description: "Service-detail header label for the newest deploy status",
  },
  "services.headerDeployInstances": {
    message: "Instances:",
    description:
      "Service-detail header (w1/168, Render's most-recent-deploy bar): label before how many of the service's instances run its latest deploy, shown as \"1 / 2\"",
  },
  "services.headerDeployInstance": {
    message: "Instance:",
    description:
      'Service-detail header (w1/168): the same label when the service needs one instance in all ("1 / 1")',
  },
  "services.headerRuntime": {
    message: "Runtime",
    description: "Service-detail header label for the selected runtime",
  },
  "services.headerMoreFacts": {
    message: "Details",
    description:
      "Service-detail header toggle, below the desktop layout, that shows or hides the slug, instances, revision and age line",
  },
  "services.headerLastRun": {
    message: "Last successful run",
    description:
      "Service-detail header: a cron job's second fact line, before the last successful run's date (Render's \"Last successful run <date>\", w3/m555)",
  },
  "services.headerLastRunUtc": {
    message: "UTC: {time}",
    description:
      'Service-detail header: the tooltip on a cron job\'s last successful run date, shown only when the viewer\'s zone is not UTC; {time} is the instant in UTC as "Nov 21 05:00:00 PM" (Render\'s "UTC: <date>", w3/m643)',
  },
  "services.headerRuns": {
    message: "Runs",
    description:
      "Service-detail header: the word before a cron job's command on its first fact line (Render's \"Runs <command> <schedule>\", w3/m555)",
  },
  "services.headerRunsDockerCmd": {
    message: "{cmd} in {dockerfile}",
    description:
      "Service-detail header: what a Docker or image cron job with no command override runs; {cmd} is the code word CMD and {dockerfile} the Dockerfile's path, both shown as code (Render's \"CMD in Dockerfile\", w3/m555)",
  },
  "services.headerNoSuccessfulRuns": {
    message: "No successful runs yet.",
    description:
      "Service-detail header: a cron job's second fact line before its first successful run (Render's text, w3/m555)",
  },
  "services.suspendedNoticeManual": {
    message: "Manually suspended",
    description:
      "Title of the notice under a suspended service's header when its owner suspended it (Render's \"Manually suspended\", w3/m555, w3/107)",
  },
  "services.suspendedNoticeByYou": {
    message: "Suspended by you",
    description:
      "Title of the notice under a suspended service's header when its owner suspended it in a Hobby workspace; every other plan reads services.suspendedNoticeManual (Render's \"Suspended by you\", w3/m643)",
  },
  "services.suspendedNoticeTitle": {
    message: "Suspended",
    description:
      "Title of the notice under a suspended service's header when no suspender is known (Render's fallback \"Suspended\", w3/m555, w3/107)",
  },
  "services.suspendedNoticeByPlatform": {
    message: "Suspended by bex",
    description:
      "Title of the notice under a suspended service's header when the platform suspended it for billing and the answer names no allowance (Render's \"Suspended by Render\", w3/107, w3/125)",
  },
  "services.suspendedNoticeCrashLoop": {
    message: "This service has been suspended in response to repeated crashes",
    description:
      "Title of the notice under a suspended service's header when the platform suspended it for a crash loop (stuck_crashlooping; Render's title, w3/107)",
  },
  "services.suspendedNoticeBody": {
    message: "You are not billed for suspended services.",
    description:
      "Body of the notice under a suspended service's header (Render's text, w3/m555, w3/107)",
  },
  "services.suspendedNoticeResume": {
    message: "Resume service",
    description:
      "The notice's inline action that resumes a suspended service (Render's \"Resume service\", w3/m555, w3/107)",
  },
  "services.suspendedNoticeCrashLoopBody": {
    message:
      "After your service reported multiple failures over a 24-hour period, we automatically suspended it to pause billing for its usage. Consult your service's logs for help diagnosing the issue. After resolving, you can resume the service and use Manual Deploy to {link}. If you have any questions, please {support}.",
    description:
      "Message of the notice under a crash-looped service's header ({link} = services.deployMenuClearCache, a link to bex's build-cache docs; Render's Stuck Crashlooping banner, w3/125)",
  },
  "services.suspendedNoticeViewLogs": {
    message: "View Service Logs",
    description:
      "A crash-looped service's notice action that opens its Logs (Render's \"View Service Logs\", w3/125)",
  },
  "services.suspendedNoticeResumeType": {
    message: "Resume {type}",
    description:
      "A crash-looped service's notice action that resumes it ({type} = the service-type badge label, e.g. Web Service; Render's \"Resume <type>\", w3/125)",
  },
  "services.suspendedNoticeFreeUsage": {
    message: "Free usage limit reached",
    description:
      "Title of the notice under a service's header when spent Free instance hours suspended it (Render's Free Tier Usage Exceeded banner, w3/125)",
  },
  "services.suspendedNoticeFreeUsageBody": {
    message:
      "Your service is now suspended until the next billing period. To resume the service immediately, upgrade its compute plan.",
    description:
      "Message of the notice for a service spent Free instance hours suspended (Render's text, w3/125)",
  },
  "services.suspendedNoticeUpgradePlan": {
    message: "Upgrade compute plan",
    description:
      "The free-usage notice's action that opens the service's compute plan (Render's \"Upgrade compute plan\", w3/125)",
  },
  "services.suspendedNoticeHighEgress": {
    message: "Service suspended",
    description:
      "Title of the notice under a Free web service's header when its traffic to the public internet suspended it (Render's \"Service suspended\", Free Tier High Egress, w5/m777)",
  },
  "services.suspendedNoticeHighEgressBody": {
    message:
      "Your service has been suspended due to a high volume of service-initiated traffic. To resume the service immediately, upgrade its compute plan.",
    description:
      'Message of the high-egress notice (Render\'s text, whose "service-initiated traffic" links to its Free docs; bex has no such page, so it is plain text, w5/m777)',
  },
  "services.suspendedNoticeBandwidth": {
    message: "Service suspended by bex",
    description:
      "Title of the notice under a service's header when its workspace used its included bandwidth without a payment method (Render's \"Service suspended by Render\", Monthly Quota Exceeded, w3/125)",
  },
  "services.suspendedNoticeBandwidthBody": {
    message:
      "Service is suspended because you've used all of the bandwidth in the Hobby workspace",
    description:
      "Message of the bandwidth notice (Render's text, which names the Hobby plan, w3/125)",
  },
  "services.headerCopyServiceId": {
    message: "Copy service ID",
    description: "Accessible label for the header's service-id copy button",
  },
  "services.headerCopyUrl": {
    message: "Copy service URL",
    description: "Accessible label for the header's live-URL copy button",
  },
  "services.headerMoreUrls": {
    message: "Show more URLs",
    description:
      "Accessible label for the header's button that lists a service's other URLs (Render's \"Show more URLs\")",
  },
  "services.headerMoreUrlsList": {
    message: "More URLs",
    description:
      "Accessible name of the header's list of a service's other URLs",
  },
  "services.headerInternalAddress": {
    message: "Internal Address",
    description:
      "Label before a paid public service's internal <slug>:<port> under its URLs in the detail header, when it lists more than one (Render's \"Internal Address\", w4/835)",
  },
  "services.headerInternalAddresses": {
    message: "Internal Addresses",
    description:
      'The same label when the service has more than one open port (Render\'s "Internal Addresses", w4/835)',
  },
  "services.headerInternalAddressHelp": {
    message: "Private host:port value used to connect to this service.",
    description:
      "Tooltip on the info icon beside the header's Internal Address label (Render's note, w4/835)",
  },
  "services.headerInternalAddressesHelp": {
    message: "Private host:port values used to connect to this service.",
    description:
      "The same tooltip when the service has more than one open port (Render's note, w4/835)",
  },
  "services.headerInternalAddressesShowMore": {
    message: "Show {count} more",
    description:
      "After the header's first 12 internal addresses, as Render's: shows the rest; count is how many are hidden (w4/835)",
  },
  "services.headerInternalAddressesShowLess": {
    message: "Show less",
    description:
      "At the end of the header's opened internal-address list of more than 12, as Render's: hides all but the first 12 again (w4/835)",
  },
  "services.headerCopied": {
    message: "Copied to clipboard",
    description: "Toast after copying a value from the service-detail header",
  },
  "services.headerCopyError": {
    message: "Couldn't copy to clipboard",
    description: "Toast when a service-detail header copy fails",
  },
  "services.navLogs": {
    message: "Logs",
    description: "Service-detail nav item (logs tab)",
  },
  "services.navMetrics": {
    message: "Metrics",
    description: "Service-detail nav item (metrics tab)",
  },
  "services.navRedirects": {
    message: "Redirects/Rewrites",
    description:
      "Service-detail nav item (static-site route rules page, Render's label)",
  },
  "services.navHeaders": {
    message: "Headers",
    description:
      "Service-detail nav item (static-site response headers page, Render's label)",
  },
  "services.scalingTitle": {
    message: "Autoscaling",
    description: "Scaling tab section heading",
  },
  "services.autoscaleMinInstances": {
    message: "Minimum instances",
    description:
      "Accessible name of the minimum-instances number input beside the autoscaling range slider",
  },
  "services.autoscaleMaxInstances": {
    message: "Maximum instances",
    description:
      "Accessible name of the maximum-instances number input beside the autoscaling range slider",
  },
  "services.scalingEnabled": {
    message: "Enable autoscaling",
    description: "Autoscaling enable/disable toggle label",
  },
  "services.scalingMinInstances": {
    message: "Min instances",
    description: "Autoscaling min instances input label",
  },
  "services.scalingMaxInstances": {
    message: "Max instances",
    description: "Autoscaling max instances input label",
  },
  "services.scalingTargetCPU": {
    message: "Target CPU %",
    description: "Autoscaling target CPU utilization input label",
  },
  "services.scalingTargetMemory": {
    message: "Target memory %",
    description: "Autoscaling target memory utilization input label",
  },
  "services.scalingValidationMinMax": {
    message: "Min instances must be ≤ max instances.",
    description: "Autoscaling form validation when min exceeds max",
  },
  "services.scalingSave": {
    message: "Save",
    description: "Autoscaling form save button",
  },
  "services.scalingSaved": {
    message: "Autoscaling settings saved.",
    description: "Autoscaling save success toast",
  },
  "services.scalingDisabled": {
    message: "Autoscaling disabled.",
    description: "Autoscaling disable success toast",
  },
  "services.scalingError": {
    message: "Failed to update autoscaling settings.",
    description: "Autoscaling save error toast",
  },
  "services.scalingDescription": {
    message:
      "Automatically scale this service up or down based on CPU and memory utilization.",
    description: "Autoscaling card description",
  },
  "services.scalingOn": {
    message: "Autoscaling on",
    description: "Autoscaling main toggle label when enabled",
  },
  "services.scalingPaidOnly": {
    message: "Autoscaling is available on paid plans. Upgrade to enable it.",
    description: "Autoscaling card explanation for a free service",
  },
  "services.computePlanPendingDeploy": {
    message:
      "Currently running {runningPlan}. {savedPlan} takes effect on the next deploy.",
    description:
      "Notice in the Compute section when a save-only compute plan change awaits deploy (w6/m795)",
  },
  "services.scalingPendingPaidDeploy": {
    message:
      "This service is still running on the Free plan. Deploy the saved compute plan to enable autoscaling.",
    description:
      "Autoscaling card explanation when a Free-running service has a saved paid upgrade awaiting deploy (w6/m795)",
  },
  "services.scalingPendingFreeDeploy": {
    message:
      "A downgrade to the Free plan is saved for the next deploy. Autoscaling is unavailable on the Free plan.",
    description:
      "Autoscaling card explanation when a paid-running service has a saved Free downgrade awaiting deploy (w6/m795)",
  },
  "services.scalingManualPendingPaidDeploy": {
    message:
      "This service is still running a single Free instance. Deploy the saved compute plan to scale to multiple instances.",
    description:
      "Manual Scaling card description when a Free-running service has a saved paid upgrade awaiting deploy (w6/m795)",
  },
  "services.scalingManualPendingFreeDeploy": {
    message:
      "A downgrade to the Free plan is saved for the next deploy. Scaling past one instance is unavailable while a Free downgrade is pending.",
    description:
      "Manual Scaling card description when a paid-running service has a saved Free downgrade awaiting deploy (w6/m795)",
  },
  "services.scalingPaidOnlyInactive": {
    message:
      "Autoscaling settings are saved but inactive on the Free plan. They take effect when this service moves to a paid plan. Turn autoscaling off to remove the saved settings.",
    description:
      "Autoscaling card explanation for a free service carrying a stored autoscaling config (w4/365)",
  },
  "services.scalingProPlanOnly": {
    message:
      "Autoscaling is available on the Pro workspace plan and higher. This workspace is on Hobby.",
    description:
      "Autoscaling card notice on a Hobby workspace, followed by an Open Billing link (w7/m429)",
  },
  "services.scalingProPlanOnlyRunning": {
    message:
      "Autoscaling requires the Pro workspace plan or higher. Turn off the active policy below to return to the manual instance count.",
    description:
      "Autoscaling card notice on a Hobby workspace whose service already autoscales, followed by an Open Billing link (w7/m429)",
  },
  "services.scalingMetricsUnavailableTitle": {
    message: "Autoscaling is paused: utilization metrics are unavailable",
    description:
      "Autoscaling card notice title while the operator cannot read the service's CPU and memory utilization (w4/m364)",
  },
  "services.scalingMetricsUnavailableBody": {
    message:
      "The service keeps its current instance count until CPU and memory utilization can be read again. Your autoscaling settings are saved.",
    description:
      "Autoscaling card notice body while utilization metrics are unavailable (w4/m364)",
  },
  "services.scalingOff": {
    message: "Autoscaling off",
    description: "Autoscaling main toggle label when disabled",
  },
  "services.scalingInstancesTitle": {
    message: "Number of Instances",
    description: "Autoscaling instances range-slider section heading",
  },
  "services.scalingInstancesHint": {
    message:
      "bex scales the number of instances for this service within the range you specify.",
    description: "Autoscaling instances range-slider section description",
  },
  "services.scalingRunningInstances_one": {
    message: "Currently running: {count} instance",
    description:
      "Autoscaling card indicator showing the live running instance count (w10/m802)",
  },
  "services.scalingRunningInstances_other": {
    message: "Currently running: {count} instances",
    description:
      "Autoscaling card indicator showing the live running instance count (w10/m802)",
  },
  "services.scalingCPUTitle": {
    message: "Target CPU Utilization",
    description: "Autoscaling CPU metric section heading",
  },
  "services.scalingCPUHint": {
    message:
      "If average CPU utilization is significantly above or below this value, bex adds or removes instances accordingly.",
    description: "Autoscaling CPU metric section description",
  },
  "services.scalingMemoryTitle": {
    message: "Target Memory Utilization",
    description: "Autoscaling memory metric section heading",
  },
  "services.scalingMemoryHint": {
    message:
      "If average memory utilization is significantly above or below this value, bex adds or removes instances accordingly.",
    description: "Autoscaling memory metric section description",
  },
  "services.scalingCancel": {
    message: "Cancel",
    description: "Autoscaling form cancel button",
  },
  "services.scalingSaveChanges": {
    message: "Save Changes",
    description: "Autoscaling form save-changes button",
  },
  "services.scalingDisableConfirmTitle": {
    message: "Disable Autoscaling?",
    description: "Autoscaling disable confirmation dialog title (w7/m43)",
  },
  "services.scalingDisableConfirmBody": {
    message:
      "Your service will run the fixed number of instances specified under Manual Scaling.",
    description: "Autoscaling disable confirmation dialog body",
  },
  "services.scalingDisableConfirmAction": {
    message: "Disable",
    description: "Autoscaling disable confirmation dialog confirm button",
  },
  "services.scalingEnableConfirmTitle": {
    message: "Enable Autoscaling?",
    description:
      "Autoscaling enable confirmation dialog title, Render's (w4/m696)",
  },
  "services.scalingEnableConfirmBody": {
    message:
      "When your service scales up, each running instance uses the same compute plan and is billed accordingly.",
    description:
      "Autoscaling enable confirmation dialog body: the billing note, Render's wording (w4/m696)",
  },
  "services.scalingEnableConfirmAction": {
    message: "Enable",
    description: "Autoscaling enable confirmation dialog confirm button",
  },
  "services.scalingDisableCPUConfirmBody": {
    message:
      "Disabling CPU-driven autoscaling will disable autoscaling entirely for this service. Are you sure?",
    description:
      "Autoscaling disable confirmation dialog body when the user turns off Target CPU while Target Memory is already off (w4/m696)",
  },
  "services.scalingDisableMemoryConfirmBody": {
    message:
      "Disabling memory-driven autoscaling will disable autoscaling entirely for this service. Are you sure?",
    description:
      "Autoscaling disable confirmation dialog body when the user turns off Target Memory while Target CPU is already off (w4/m696)",
  },
  "services.scalingManualTitle": {
    message: "Manual Scaling",
    description: "Scaling page: manual instance-count card title (w7/m43)",
  },
  "services.scalingManualDescription": {
    message:
      "Run multiple instances that are automatically load balanced. All instances use the same compute plan and are billed accordingly.",
    description: "Scaling page: manual instance-count card description",
  },
  "services.scalingManualDescriptionFree": {
    message:
      "Free services run a single instance. Upgrade to a paid plan to run multiple load-balanced instances.",
    description:
      "Scaling page: manual instance-count card description on the free plan",
  },
  "services.scalingManualInstances": {
    message: "Instances",
    description: "Scaling page: manual instance-count slider label",
  },
  "services.scalingDiskUnsupported": {
    message: "Scaling is not supported for servers with disks.",
    description:
      "Compute page notice replacing Autoscaling and Manual Scaling on a disk-backed service, Render's copy (w4/753)",
  },
  "services.scalingDiskChangeSettings": {
    message: "Change disk settings",
    description:
      "Link after scalingDiskUnsupported to the service's Disk page, Render's copy (w4/753)",
  },
  "services.scalingMetricsTitle": {
    message: "Recent Metrics",
    description: "Scaling page: recent-metrics section title (w7/m43)",
  },
  "services.scalingMetricsNote": {
    message: "Showing metrics for the past 48 hours.",
    description: "Scaling page: recent-metrics window note",
  },
  "services.scalingMetricsNoteWindow": {
    message: "Showing metrics for {window}.",
    description:
      "Scaling page: recent-metrics window note while a drag zooms the card; window is the zoomed span, e.g. Dec 9, 3:04 PM – 5:10 PM (Render's wording, w37/005)",
  },
  "services.scalingMetricsViewAll": {
    message: "View all metrics.",
    description: "Scaling page: link to the full Metrics tab",
  },
  "services.scalingMetricsMemory": {
    message: "Average Memory Utilization",
    description: "Scaling page: averaged memory utilization chart title",
  },
  "services.scalingMetricsCPU": {
    message: "Average CPU Utilization",
    description: "Scaling page: averaged CPU utilization chart title",
  },
  "services.scalingMetricsAcross": {
    message: "Across all instances",
    description: "Scaling page: recent-metrics chart subtitle",
  },
  "services.scalingMetricsEmpty": {
    message: "No data captured in the past 48 hours",
    description: "Scaling page: recent-metrics empty state",
  },
  "services.navEnvironment": {
    message: "Environment",
    description: "Service-detail nav item (environment variables tab)",
  },
  "services.envTitle": {
    message: "Environment Variables",
    description: "Environment tab card title",
  },
  "services.envDescription": {
    message:
      "Set environment-specific config and secrets, then read those values from your code.",
    description: "Environment tab card description",
  },
  "services.envColKey": {
    message: "Key",
    description: "Environment table column header (variable name)",
  },
  "services.envColValue": {
    message: "Value",
    description: "Environment table column header (variable value)",
  },
  "services.envShowMore": {
    message: "Show more",
    description:
      "Under an environment list of 10 or more rows: opens the list, which scrolls in a capped box until then",
  },
  "services.envShowLess": {
    message: "Show less",
    description:
      "Under an opened environment list of 10 or more rows: caps its height again",
  },
  "services.envManifestManaged": {
    message: "Managed by blueprint",
    description:
      "Badge on an environment row the service's render.yaml declares with a value, which the next Blueprint sync writes back",
  },
  "services.envManifestManagedBody": {
    message:
      "This variable is declared in the service's render.yaml. You can change it here, but the next Blueprint sync sets it back to the file's value.",
    description:
      "Note under an environment row the service's render.yaml declares: it can be edited here, and the next Blueprint sync restores the file's value",
  },
  "services.envShowSecret": {
    message: "Show secret",
    description:
      "Linked environment group row button to reveal a masked value (Render's Show secret)",
  },
  "services.envShowSecretOne": {
    message: "Show secret for {name}",
    description:
      "Accessible name of a linked environment group row's Show secret button naming the variable",
  },
  "services.envHideSecret": {
    message: "Hide secret",
    description:
      "Linked environment group row button to re-mask a revealed value (Render's Hide secret)",
  },
  "services.envHideSecretOne": {
    message: "Hide secret for {name}",
    description:
      "Accessible name of a linked environment group row's Hide secret button naming the variable",
  },
  "services.envCopyValue": {
    message: "Copy value",
    description:
      "Linked environment group row button to copy one variable's value (Render's Copy value)",
  },
  "services.envCopyValueOne": {
    message: "Copy value for {name}",
    description:
      "Accessible name of a linked environment group row's Copy value button naming the variable",
  },
  "services.envRevealError": {
    message: "Couldn't load the value.",
    description: "Environment row inline error when a value reveal fails",
  },
  "services.envEmptyTitle": {
    message: "No environment variables",
    description: "Environment tab empty-state title",
  },
  "services.envEmptyBody": {
    message: "Add a variable to configure this service.",
    description: "Environment tab empty-state body",
  },
  "services.envUnavailableTitle": {
    message: "Environment variables unavailable",
    description:
      "Environment tab state when the secret store is unconfigured (503)",
  },
  "services.envUnavailableBody": {
    message: "The secret store isn't configured for this deployment.",
    description: "Environment tab unavailable-state body",
  },
  "services.envForbiddenTitle": {
    message: "Not authorized",
    description: "Environment tab state when the caller lacks permission (403)",
  },
  "services.envForbiddenBody": {
    message:
      "You don't have permission to view this service's environment variables.",
    description: "Environment tab forbidden-state body",
  },
  "services.envErrorTitle": {
    message: "Couldn't load environment variables",
    description: "Environment tab generic error title",
  },
  "services.envErrorBody": {
    message: "Something went wrong. Please try again.",
    description: "Environment tab generic error body",
  },
  "services.envAdd": {
    message: "Add variable",
    description: "Environment tab button to open the add-variable form",
  },
  "services.envExport": {
    message: "Export",
    description:
      "Environment tab button that downloads all service variables as dotenv",
  },
  "services.envExportSuccess": {
    message: "Downloaded {file}",
    description:
      'Toast after Download .env saved the file, naming it, in Render\'s words ("Downloaded <file>", w4/771); {file} is the file name',
  },
  "services.envExportError": {
    message:
      "Couldn't export the complete environment. No file was downloaded.",
    description:
      "Fail-closed toast when any environment value cannot be revealed",
  },
  "services.envEdit": {
    message: "Edit",
    description: "Environment row button to edit a variable's value",
  },
  "services.envDelete": {
    message: "Delete",
    description: "Environment row button to remove a variable",
  },
  "services.envValueFor": {
    message: "Value for {name}",
    description:
      "Accessible name for a Value textbox once its Key is set (m101/t013)",
  },
  "services.envDeleteOne": {
    message: "Delete {name}",
    description:
      "Accessible name for a Delete button once its Key is set (m101/t013)",
  },
  "services.envSave": {
    message: "Save",
    description: "Environment add/edit form save button",
  },
  "services.envCancel": {
    message: "Cancel",
    description: "Environment add/edit form cancel button",
  },
  "services.envKeyPlaceholder": {
    message: "NAME_OF_VARIABLE",
    description: "Environment add-variable key input placeholder",
  },
  "services.envValuePlaceholder": {
    message: "value",
    description: "Environment value input placeholder",
  },
  "services.envGenerate": {
    message: "Generate",
    description: "Generate a cryptographically random environment value",
  },
  "services.envGeneratePlaceholder": {
    message: "Generated securely when saved",
    description:
      "Environment value placeholder while server generation is selected",
  },
  "services.envInvalidKey": {
    message:
      "Use up to 253 letters, digits, dots, dashes and underscores; not '.' or starting with '..'.",
    description:
      "Environment add-variable validation message for an invalid key",
  },
  "services.envKeyRule": {
    message:
      "Environment variable keys must consist of alphabetic characters, digits, '_', '-', or '.', and must not start with a digit.",
    description:
      "Environment add-variable validation message: Render's key rule (no leading digit), in Render's words (w4/m739)",
  },
  "services.envKeySingle": {
    message: "Key must not be a single underscore or single period.",
    description:
      "Environment add-variable validation message: a key that is a lone _ or . (Render's rule, w4/m739)",
  },
  "services.envDeleteConfirmTitle": {
    message: "Remove {key}?",
    description: "Environment delete-confirmation dialog title",
  },
  "services.envDeleteConfirmBody": {
    message: "The service will redeploy without this variable.",
    description: "Environment delete-confirmation dialog body",
  },
  "services.envRolloutNote": {
    message: "The service is redeploying to apply the change.",
    description:
      "Toast description after an env-var write (bex rolls the pods)",
  },
  "services.envSaveSuccess": {
    message: "Saved {key}",
    description: "Toast on a successful env-var add/update",
  },
  "services.envSaveError": {
    message: "Couldn't save {key}",
    description: "Toast on a failed env-var add/update",
  },
  "services.envDeleteSuccess": {
    message: "Removed {key}",
    description: "Toast on a successful env-var delete",
  },
  "services.envDeleteError": {
    message: "Couldn't remove {key}",
    description: "Toast on a failed env-var delete",
  },
  "services.secretFilesTitle": {
    message: "Secret Files",
    description: "Environment tab secret-files section title",
  },
  "services.secretFilesDescription": {
    message:
      "Store plaintext files containing secret data (such as a .env file or a private key). Access during builds and at runtime from your app's root, or from /etc/secrets/<filename>.",
    description:
      "Environment tab secret-files section description: Render's Secret Files card for a service that has its files during builds and at runtime (w4/m738)",
  },
  "services.secretFilesDescriptionBuild": {
    message:
      "Store plaintext files containing secret data (such as a .env file or a private key). Access during builds from your app's root, or from /etc/secrets/<filename>.",
    description:
      "Secret Files description for a static site or a build source, which have their files during builds only, as Render's card says (w4/m738)",
  },
  "services.secretFilesDescriptionRuntime": {
    message:
      "Store plaintext files containing secret data (such as a .env file or a private key). Access at runtime from your app's root, or from /etc/secrets/<filename>.",
    description:
      "Secret Files description for an image service or a service a build source builds, which have their files at runtime only, as Render's card says (w4/m738)",
  },
  "services.secretFileColName": {
    message: "File name",
    description: "Secret-files table column header (file name)",
  },
  "services.secretFileColContent": {
    message: "Contents",
    description: "Secret-files table column header (file body)",
  },
  "services.secretFileLoadError": {
    message: "Couldn't load this secret file's contents.",
    description:
      "Toast when one secret file's contents cannot be read outside its dialog",
  },
  "services.secretFileRevealError": {
    message:
      "Couldn't load this secret file's contents. Close the dialog and try again.",
    description:
      "Shown in the secret-file dialog when reading the stored contents fails.",
  },
  "services.secretFilesEmptyTitle": {
    message: "No secret files",
    description: "Secret-files empty-state title",
  },
  "services.secretFilesEmptyBody": {
    message: "Add a file to mount secret contents into this service.",
    description: "Secret-files empty-state body",
  },
  "services.secretFilesUnavailableTitle": {
    message: "Secret files unavailable",
    description:
      "Secret-files state when the secret store is unconfigured (503)",
  },
  "services.secretFilesUnavailableBody": {
    message: "The secret store isn't configured for this deployment.",
    description: "Secret-files unavailable-state body",
  },
  "services.secretFilesForbiddenTitle": {
    message: "Not authorized",
    description: "Secret-files state when the caller lacks permission (403)",
  },
  "services.secretFilesForbiddenBody": {
    message: "You don't have permission to view this service's secret files.",
    description: "Secret-files forbidden-state body",
  },
  "services.secretFilesErrorTitle": {
    message: "Couldn't load secret files",
    description: "Secret-files generic error title",
  },
  "services.secretFilesErrorBody": {
    message: "Something went wrong. Please try again.",
    description: "Secret-files generic error body",
  },
  "services.secretFileAdd": {
    message: "Add secret file",
    description: "Secret-files button to open the add-file form",
  },
  "services.secretFileNamePlaceholder": {
    message: "filename.ext",
    description: "Secret-files add-file name input placeholder",
  },
  "services.secretFileContentPlaceholder": {
    message: "file contents",
    description: "Secret-files content input placeholder",
  },
  "services.secretFileInvalidName": {
    message:
      "Use up to 253 letters, digits, dots, dashes and underscores; not '.' or '..'.",
    description: "Secret-files add-file validation message for an invalid name",
  },
  "services.secretFileNameRule": {
    message:
      "File names must consist of alphabetic characters, digits, '_', '-', or '.', and must start with a letter or '.'.",
    description:
      "Secret-file name rule (starts with a letter or .), in Render's words: the validation message, and the neutral hint under a new row before the user types (w4/m739)",
  },
  "services.secretFileDeleteConfirmTitle": {
    message: "Remove {name}?",
    description: "Secret-file delete-confirmation dialog title",
  },
  "services.secretFileDeleteConfirmBody": {
    message: "The service will redeploy without this file.",
    description: "Secret-file delete-confirmation dialog body",
  },
  "services.secretFileSaveSuccess": {
    message: "Saved {name}",
    description: "Toast on a successful secret-file add/update",
  },
  "services.secretFileSaveError": {
    message: "Couldn't save {name}",
    description: "Toast on a failed secret-file add/update",
  },
  "services.secretFileDeleteSuccess": {
    message: "Removed {name}",
    description: "Toast on a successful secret-file delete",
  },
  "services.secretFileDeleteError": {
    message: "Couldn't remove {name}",
    description: "Toast on a failed secret-file delete",
  },
  "services.envGroupsTitle": {
    message: "Environment Groups",
    description: "Environment tab env-groups section title",
  },
  "services.envGroupsDescription": {
    message:
      "Reusable bundles of environment variables and secret files you can link to this and other services.",
    description: "Environment tab env-groups section description",
  },
  "services.envGroupsEmptyTitle": {
    message: "No environment groups",
    description: "Env-groups empty-state title",
  },
  "services.envGroupsEmptyBody": {
    message: "Create a group to share config across services.",
    description: "Env-groups empty-state body",
  },
  "services.envGroupsUnavailableTitle": {
    message: "Environment groups unavailable",
    description: "Env-groups state when the secret store is unconfigured (503)",
  },
  "services.envGroupsUnavailableBody": {
    message: "The secret store isn't configured for this deployment.",
    description: "Env-groups unavailable-state body",
  },
  "services.envGroupsForbiddenTitle": {
    message: "Not authorized",
    description: "Env-groups state when the caller lacks permission (403)",
  },
  "services.envGroupsForbiddenBody": {
    message: "You don't have permission to view environment groups.",
    description: "Env-groups forbidden-state body",
  },
  "services.envGroupsErrorTitle": {
    message: "Couldn't load environment groups",
    description: "Env-groups generic error title",
  },
  "services.envGroupsErrorBody": {
    message: "Something went wrong. Please try again.",
    description: "Env-groups generic error body",
  },
  "services.envGroupCreateSubmit": {
    message: "Create",
    description: "Env-groups create-group form submit button",
  },
  "services.envGroupNamePlaceholder": {
    message: "group-name",
    description: "Env-groups create-group name input placeholder",
  },
  "services.envGroupNameLabel": {
    message: "Group name",
    description: "Env-groups create-group name input accessible label",
  },
  "services.envGroupInvalidName": {
    message: "Enter a group name.",
    description:
      "Env-groups create-group validation message for an invalid name",
  },
  "services.envGroupLinked": {
    message: "Linked",
    description:
      "Env-groups badge: this group is linked to the current service",
  },
  "services.envGroupWorkspaceScope": {
    message: "Workspace",
    description: "Scope label for a workspace-scoped environment group",
  },
  "services.envGroupOutOfScope": {
    message:
      "Scoped to {groupScope}, but this service is in {serviceScope} — its variables and files still apply.",
    description:
      "Notice on a linked group whose scope no longer matches the service (w4/m238)",
  },
  "services.envGroupOutOfScopeNoEnvironment": {
    message:
      "Scoped to {groupScope}, but this service has no environment — its variables and files still apply.",
    description:
      "Notice on a linked group scoped to an environment while the service has none (w4/m238)",
  },
  "services.envGroupEmptyContents": {
    message: "No variables or files yet.",
    description: "Env-groups: shown when a group has no vars or secret files",
  },
  "services.envGroupKeyOverridden": {
    message: "Overridden by this service's own {key} environment variable",
    description:
      "Tooltip on a linked group's key badge when a service variable of the same name shadows it at runtime (service wins)",
  },
  "services.envGroupFileOverridden": {
    message: "Overridden by this service's own {name} secret file",
    description:
      "Tooltip on a linked group's secret-file badge when a service secret file of the same name shadows it at runtime (service wins)",
  },
  "services.envGroupKeyShadowedByGroup": {
    message: "Overridden by {group}, which was created later",
    description:
      "Tooltip on a linked group's key badge when a MORE recently created linked group defines the same key and wins it",
  },
  "services.envGroupFileShadowedByGroup": {
    message: "Overridden by {group}, which was created later",
    description:
      "Tooltip on a linked group's secret-file badge when a MORE recently created linked group defines the same file name and wins it",
  },
  "services.envGroupOverriddenNote": {
    message:
      "Struck-through keys are overridden by this service's own environment variables.",
    description:
      "Legend under a linked group's key list when at least one key is shadowed by a service variable",
  },
  "services.envGroupLink": {
    message: "Link",
    description: "Env-groups button: attach this group to the current service",
  },
  "services.envGroupUnlink": {
    message: "Unlink",
    description:
      "Env-groups button: detach this group from the current service",
  },
  "services.envGroupUnlinkAria": {
    message: "Unlink {name}",
    description:
      "Accessible name of an env-group row's Unlink button on the service Environment tab, naming the group (w4/537)",
  },
  "services.envGroupLinkChoiceAria": {
    message: "{choice}: {name}",
    description:
      "Accessible name of the Link control's face and of a suspended service's plain Link/Unlink button: the choice it shows, then the group it acts on (w4/m740, w4/537)",
  },
  "services.envGroupLinkOptionsAria": {
    message: "More ways to link {name}",
    description:
      "Accessible name of the chevron that opens the Link control's other choices (w4/m740)",
  },
  "services.envGroupUnlinkOptionsAria": {
    message: "More ways to unlink {name}",
    description:
      "Accessible name of the chevron that opens the Unlink dialog's other choices (w4/m740)",
  },
  "services.envGroupUnlinkConfirmTitle": {
    message: "Unlink Environment Group",
    description:
      'Title of the dialog an Unlink opens first, Render\'s "Unlink Environment Group" (w4/m740)',
  },
  "services.envGroupUnlinkConfirmBody": {
    message: "Are you sure you want to unlink {name}?",
    description:
      "Body of the Unlink dialog, Render's; {name} is the group, shown bold (w4/m740)",
  },
  "services.linkChoiceRebuildDeploy": {
    message: "Link, rebuild, and deploy",
    description:
      "Link control choice, Render's: links (or unlinks) the group, rebuilds the service and deploys it (w4/m740)",
  },
  "services.linkChoiceDeploy": {
    message: "Link and deploy",
    description:
      "Link control choice, Render's: links (or unlinks) the group and deploys the build the service serves (a static site rebuilds) (w4/m740)",
  },
  "services.linkChoiceRebuild": {
    message: "Link and rebuild",
    description:
      "Link control choice, Render's: a build source's choice: links (or unlinks) the group and builds the source (w4/m740)",
  },
  "services.linkChoiceRebuildApply": {
    message: "Link, rebuild, and apply on next run",
    description:
      "Link control choice, Render's: a cron job's choice: links (or unlinks) the group, rebuilds, and the next run uses it (w4/m740)",
  },
  "services.linkChoiceApply": {
    message: "Link and apply on next run",
    description:
      "Link control choice, Render's: a cron job's choice: links (or unlinks) the group and the next run uses it (w4/m740)",
  },
  "services.linkChoiceOnly": {
    message: "Link only",
    description:
      "Link control choice, Render's: links (or unlinks) the group with no deploy; the service takes it at its next deploy (w4/m740)",
  },
  "services.unlinkChoiceRebuildDeploy": {
    message: "Unlink, rebuild, and deploy",
    description:
      "Unlink dialog choice, Render's: links (or unlinks) the group, rebuilds the service and deploys it (w4/m740)",
  },
  "services.unlinkChoiceDeploy": {
    message: "Unlink and deploy",
    description:
      "Unlink dialog choice, Render's: links (or unlinks) the group and deploys the build the service serves (a static site rebuilds) (w4/m740)",
  },
  "services.unlinkChoiceRebuild": {
    message: "Unlink and rebuild",
    description:
      "Unlink dialog choice, Render's: a build source's choice: links (or unlinks) the group and builds the source (w4/m740)",
  },
  "services.unlinkChoiceRebuildApply": {
    message: "Unlink, rebuild, and apply on next run",
    description:
      "Unlink dialog choice, Render's: a cron job's choice: links (or unlinks) the group, rebuilds, and the next run uses it (w4/m740)",
  },
  "services.unlinkChoiceApply": {
    message: "Unlink and apply on next run",
    description:
      "Unlink dialog choice, Render's: a cron job's choice: links (or unlinks) the group and the next run uses it (w4/m740)",
  },
  "services.unlinkChoiceOnly": {
    message: "Unlink only",
    description:
      "Unlink dialog choice, Render's: links (or unlinks) the group with no deploy; the service takes it at its next deploy (w4/m740)",
  },
  "services.envGroupDelete": {
    message: "Delete",
    description: "Env-groups action: delete the group",
  },
  "services.envGroupDeleteConfirmTitle": {
    message: "Delete {name}?",
    description: "Env-group delete-confirmation dialog title",
  },
  "services.envGroupDeleteConfirmBody": {
    message:
      "The group is removed from every service it's linked to. This can't be undone.",
    description: "Env-group delete-confirmation dialog body",
  },
  "services.envGroupCreateSuccess": {
    message: "Created {name}",
    description: "Toast on a successful env-group create",
  },
  "services.envGroupCreateError": {
    message: "Couldn't create {name}",
    description: "Toast on a failed env-group create",
  },
  "services.envGroupDeleteSuccess": {
    message: "Group deleted",
    description: "Toast on a successful env-group delete",
  },
  "services.envGroupDeleteError": {
    message: "Couldn't delete the group",
    description: "Toast on a failed env-group delete",
  },
  "services.envGroupLinkSuccess": {
    message: "Group linked",
    description: "Toast on a successful env-group link",
  },
  "services.envGroupLinkError": {
    message: "Couldn't link the group",
    description: "Toast on a failed env-group link",
  },
  "services.envGroupUnlinkSuccess": {
    message: "Group unlinked",
    description: "Toast on a successful env-group unlink",
  },
  "services.envGroupUnlinkError": {
    message: "Couldn't unlink the group",
    description: "Toast on a failed env-group unlink",
  },
  "services.navSettings": {
    message: "Settings",
    description: "Service-detail nav item (settings tab)",
  },
  "services.settingsNavigation": {
    message: "Settings sections",
    description: "Accessible label for the service settings section navigation",
  },
  "services.settingsDescription": {
    message:
      "Configure this service's name, instance size, and other settings.",
    description: "Settings tab card description",
  },
  "services.generalTitle": {
    message: "General",
    description:
      "Settings tab: first card heading, Render's 'General' section (w5/m52)",
  },
  "services.dataCenterHint": {
    message:
      "Where your service runs. Every bex resource runs in this data center, whatever region it was created with.",
    description:
      "Hint under the service Settings → General card's read-only Data center row, which replaces Render's Region row (w10/m1021, ADR128)",
  },
  "services.editRowSave": {
    message: "Save changes",
    description:
      "Shared editable-field row: save button shown while editing (Render parity)",
  },
  "services.editRowCancel": {
    message: "Cancel",
    description: "Shared editable-field row: cancel button shown while editing",
  },
  "services.editRowOptional": {
    message: "Optional",
    description:
      "Shared editable-field row: badge next to a label for an optional field",
  },
  "services.displayNameLabel": {
    message: "Service Name",
    description:
      "Settings tab row label for the mutable human-facing service name",
  },
  "services.displayNameHint": {
    message:
      "The service ID remains {id}; URLs and infrastructure do not change.",
    description:
      "Settings tab explanation that a display-name change preserves identity",
  },
  "services.displayNameEdit": {
    message: "Edit service name",
    description: "Accessible label for the service-name edit button",
  },
  "services.displayNameSuccess": {
    message: 'Service renamed to "{name}".',
    description: "Toast after setDisplayName succeeds",
  },
  "services.displayNameCleared": {
    message: "Custom service name cleared.",
    description: "Toast after clearing displayName",
  },
  "services.displayNameRefreshFailed": {
    message:
      'Renamed to "{name}", but this page couldn\'t refresh. Try again or reload to see the saved name.',
    description:
      "Warning after a service rename committed but the page could not re-read the saved name; offers Try again",
  },
  "services.displayNameUnpublished": {
    message:
      "The new name was saved, but this page couldn't show it yet. Use Try again on the notice or reload before editing it again.",
    description:
      "Why the service name row is locked after a rename saved but its re-read failed",
  },
  "services.displayNameError": {
    message: "Couldn't rename the service. Please try again.",
    description: "Toast after setDisplayName fails",
  },
  "services.settingsInstanceType": {
    message: "Compute Plan",
    description: "Settings tab row label for the App's current plan/tier",
  },
  "services.settingsNoInstanceType": {
    message: "No compute plan set",
    description: "Settings tab state for an untiered (bare-CR) App",
  },
  "services.settingsUpdate": {
    message: "Update",
    description: "Settings tab link to the compute-plan picker",
  },
  "services.settingsMaxShutdownDelay": {
    message: "Max shutdown delay",
    description: "Settings row label for the graceful SIGTERM window",
  },
  "services.settingsMaxShutdownDelayHint": {
    message:
      "Wait 1–300 seconds after SIGTERM before force-stopping the process (default 30).",
    description: "Settings row help for the shutdown-delay range",
  },
  "services.maxShutdownDelayDiskReason": {
    message:
      "You can't change the shutdown delay for a service with a persistent disk.",
    description:
      "Settings hint replacing the range on a service with a disk (Render's rule, render.com/docs/disks); a link to the Disk tab follows",
  },
  "services.maxShutdownDelayDiskLink": {
    message: "View disk",
    description:
      "Link after maxShutdownDelayDiskReason to the service's Disk tab",
  },
  "services.maxShutdownDelayEdit": {
    message: "Edit max shutdown delay",
    description: "Accessible label for the shutdown-delay edit button",
  },
  "services.maxShutdownDelaySuccess": {
    message: "Max shutdown delay updated. A new deploy has started.",
    description: "Toast after setMaxShutdownDelay succeeds",
  },
  "services.maxShutdownDelayRangeError": {
    message: "Enter a whole number of seconds from {min} to {max}.",
    description:
      "Inline validation message for a max shutdown delay outside 1–300 or not a whole number (w4/494)",
  },
  "services.maxShutdownDelayError": {
    message: "Couldn't update the max shutdown delay.",
    description: "Toast after setMaxShutdownDelay fails",
  },
  "services.settingsHealthChecksTitle": {
    message: "Health Checks",
    description: "Settings tab: Health Checks section card title",
  },
  "services.settingsHealthChecksDescription": {
    message:
      "Configure the HTTP path bex polls periodically to monitor your service.",
    description: "Settings tab: Health Checks section card description",
  },
  "services.settingsHealthCheckPath": {
    message: "Health Check Path",
    description: "Settings tab: health-check path row label",
  },
  "services.settingsHealthCheckPathHint": {
    message:
      "An HTTP path bex polls to decide whether your service is healthy; it must answer 2xx or 3xx within 5 seconds, and 60 seconds of consecutive failures restarts the instance — point it at a cheap route. Leave it empty to check only that the process is listening on its port — the right choice when the service has no cheap route that returns 2xx.",
    description: "Settings tab: health-check path row hint text",
  },
  "services.settingsHealthCheckPathPlaceholder": {
    message: "Empty — check the port only",
    description: "Settings tab: health-check path input placeholder",
  },
  "services.settingsHealthCheckPathEdit": {
    message: "Edit Health Check Path",
    description:
      "Settings tab: accessible label for the health-check path edit-pencil button",
  },
  "services.healthCheckPathSuccess": {
    message: "Health check path updated. A new deploy has started.",
    description: "Toast after setHealthCheckPath succeeds",
  },
  "services.healthCheckPathError": {
    message: "Couldn't update the health check path.",
    description: "Toast after setHealthCheckPath fails",
  },
  "services.settingsPortTitle": {
    message: "Port",
    description: "Settings tab: Port section card title",
  },
  "services.settingsPortDescription": {
    message:
      "The port your container listens on. bex routes traffic to it and injects it as $PORT.",
    description: "Settings tab: Port section card description",
  },
  "services.settingsPort": {
    message: "Port",
    description: "Settings tab: service port row label",
  },
  "services.settingsPortHint": {
    message:
      "The port your container listens on (default {port}). bex routes traffic to it and injects it as $PORT. A PORT environment variable on the service overrides it, as on Render. Saving starts a new deploy and restarts the instances.",
    description: "Settings tab: service port row hint text",
  },
  "services.settingsPortDetected": {
    message: "Detected: {port}",
    description:
      "Settings tab: port placeholder for a service whose serving port bex detected from the listener its process binds, while it names no port of its own (w8/338)",
  },
  "services.settingsPortDetectedHint": {
    message:
      "bex detected your service listening on port {port} and routes traffic to it. $PORT stays {defaultPort}, as on Render. Enter a port to set one instead: bex then routes traffic to it and injects it as $PORT. Saving starts a new deploy and restarts the instances.",
    description:
      "Settings tab: service port row hint for a service serving on a detected port; PORT stays the default (w8/177, w8/267, w8/338)",
  },
  "services.settingsPortImageHint": {
    message:
      "This service takes its ports from its image's EXPOSE instructions. Setting a port here selects the primary listener — the port bex routes to, health-checks and injects as $PORT — while the image's other declared TCP ports stay published. Clear it to use the image's port again. Saving starts a new deploy and restarts the instances.",
    description:
      "Settings tab: service port row hint for an image-port service (a Docker-built or prebuilt-image web or private service) whose ports come from its image's EXPOSE instructions; a blank port returns it to the image's (w6/m148, w4/m243, w4/m323)",
  },
  "services.settingsPortEdit": {
    message: "Edit Port",
    description:
      "Settings tab: accessible label for the service port edit-pencil button",
  },
  "services.portRangeError": {
    message: "Enter a port between {min} and {max}.",
    description:
      "Validation message for a port outside the range the container can bind",
  },
  "services.portSuccess": {
    message: "Port updated. A new deploy is rolling out.",
    description: "Toast after setPort succeeds",
  },
  "services.portError": {
    message: "Couldn't update the port.",
    description: "Toast after setPort fails",
  },
  "services.settingsNotificationsTitle": {
    message: "Notifications",
    description: "Settings tab: Notifications section card title",
  },
  "services.settingsNotificationsDescription": {
    message: "Choose which deploy notifications to receive for this service.",
    description: "Settings tab: Notifications section card description",
  },
  "services.notificationsLabel": {
    message: "Service Notifications",
    description: "Settings tab: service notification policy label",
  },
  "services.notificationsHint": {
    message:
      "Set notifications to receive for your service. This setting will override your workspace's default settings.",
    description:
      "Settings tab: the service notification row's help, Render's words for every type but a cron job (w1/m1125)",
  },
  "services.notificationsLabelCron": {
    message: "Cron Job Notifications",
    description:
      "Settings tab: a cron job's notification row label, Render's \"Cron Job Notifications\" (w1/m1125)",
  },
  "services.notificationsHintCron": {
    message:
      "Set notifications to receive for your cron job. This setting will override your workspace's default settings.",
    description:
      "Settings tab: a cron job's notification row help, Render's words (w1/m1125)",
  },
  "services.notificationsEdit": {
    message: "Edit service notifications",
    description: "Accessible label for the service-notifications edit button",
  },
  "services.notificationsEditCron": {
    message: "Edit cron job notifications",
    description:
      "Accessible label for a cron job's notification row edit button (w1/m1125)",
  },
  "services.notificationsOptionDefault": {
    message: "Use workspace default ({level})",
    description:
      "Service notification option: inherit workspace default; {level} is the workspace's saved level (e.g. Only failure notifications)",
  },
  "services.notificationsOptionDefaultUnknown": {
    message: "Use workspace default",
    description:
      "Service notification option: inherit workspace default, while the workspace level is loading or unreadable",
  },
  "services.notificationsOptionAll": {
    message: "All notifications",
    description: "Service notification option: all lifecycle mail",
  },
  "services.notificationsOptionFailure": {
    message: "Only failure notifications",
    description: "Service notification option: failures only",
  },
  "services.notificationsOptionNone": {
    message: "None",
    description: "Service notification option: no mail",
  },
  "services.notificationsSuccess": {
    message: "Service notification setting updated.",
    description: "Toast after notification policy update succeeds",
  },
  "services.notificationsError": {
    message: "Couldn't update the service notification setting.",
    description: "Toast after notification policy update fails",
  },
  "services.notifyOnFailLabel": {
    message: "Deploy Failure Notifications",
    description: "Settings tab: notifyOnFail row label",
  },
  "services.notifyOnFailHint": {
    message:
      "Default defers to each member's own notification preference; you can force it on or off for just this service.",
    description: "Settings tab: notifyOnFail row hint text",
  },
  "services.notifyOnFailOptionDefault": {
    message: "Use member preference",
    description: "notifyOnFail select option: default",
  },
  "services.notifyOnFailOptionNotify": {
    message: "Always notify",
    description: "notifyOnFail select option: notify",
  },
  "services.notifyOnFailOptionIgnore": {
    message: "Never notify",
    description: "notifyOnFail select option: ignore",
  },
  "services.notifyOnFailSuccess": {
    message: "Notification setting updated.",
    description: "Toast after setNotifyOnFail succeeds",
  },
  "services.notifyOnFailError": {
    message: "Couldn't update the notification setting.",
    description: "Toast after setNotifyOnFail fails",
  },
  "services.planPickerTitle": {
    message: "Compute plan",
    description:
      "Accessible name of the Compute section's plan cards, shown after Edit (w6/m483)",
  },
  "services.computeTitle": {
    message: "Compute",
    description:
      "Compute page: title of the section holding the service's compute plan (Render: 'Under Compute, click Edit', w6/m483)",
  },
  "services.computeStaticSiteNoPlan": {
    message:
      "A static site runs no compute instance, so it has no compute plan.",
    description:
      "Compute page: a static site's Compute section in place of its plan and Edit; bex-api refuses a static site a plan (w4/840)",
  },
  "services.computePlanEdit": {
    message: "Edit",
    description:
      "Compute section button that opens the compute plan cards (w6/m483)",
  },
  "services.planPickerFreeGroup": {
    message: "Free",
    description:
      "Plan-picker section label separating the Free tier from paid tiers",
  },
  "services.planPickerFreeSmtp": {
    message: "Free services can't send email over SMTP ports 25, 465 or 587.",
    description:
      "Plan picker note under the Free group: free instances are refused outbound SMTP, as on Render (w8/m127)",
  },
  "services.planPickerFreeLimits": {
    message:
      "Free instances spin down after periods of inactivity. They do not support SSH access, scaling, one-off jobs, or persistent disks.",
    description:
      "Render's Free note on the web service plan pickers (its `freePlanNotice` for servers): beside the Free group's SMTP note on the Compute page, above the plan list on the create page with Free chosen (w4/m727)",
  },
  "services.freeSpinDownNotice": {
    message:
      "Your free instance will spin down with inactivity, which can delay requests by 50 seconds or more.",
    description:
      "Render's notice at the top of a Free, not suspended web service's Events and Deploys pages (component `qN` in Render's dashboard bundle, w4/m727)",
  },
  "services.freeSpinDownUpgrade": {
    message: "Upgrade now",
    description:
      "The spin-down notice's action, Render's \"Upgrade now\": opens the service's Compute page (w4/m727)",
  },
  "services.freeUsageNotice": {
    message: "See {link}.",
    description:
      "Render's notice on a Free service's Settings → General, under its compute plan. {link} is services.freeUsageNoticeLink, a link to the Billing page's included usage. Render's sentence goes on \", or learn about free service limits\" with a link to its Free docs page, which bex's docs do not have yet (w4/m727)",
  },
  "services.freeUsageNoticeLink": {
    message: "remaining free usage",
    description:
      "The link in services.freeUsageNotice, Render's \"remaining free usage\": the Billing page's included usage (w4/m727)",
  },
  "services.planPickerPaidSmtp": {
    message:
      "Paid services can send email over port 587 or 2525 with STARTTLS. Ports 25 and 465 are unavailable on every plan.",
    description:
      "Plan picker note under the Paid group: outbound SMTP ports paid services may use (w8/m127)",
  },
  "services.planPickerLegacyFreeWorker": {
    message:
      "This background worker is on Free, which background workers can no longer use. It keeps running. Choosing a paid compute plan moves it off Free, and it cannot return.",
    description:
      "Plan picker notice: this legacy service type is still on Free, which is no longer offered to it (ADR030 §7)",
  },
  "services.planPickerUntieredWorker": {
    message:
      "This background worker has no compute plan, and background workers can no longer use Free. It keeps running. Choose a paid compute plan to give it one.",
    description:
      "Plan picker notice: this service type has no compute plan, and Free is no longer offered to it (ADR030 §7)",
  },
  "services.planPickerLegacyFreePrivateService": {
    message:
      "This private service is on Free, which private services can no longer use. It keeps running. Choosing a paid compute plan moves it off Free, and it cannot return.",
    description:
      "Plan picker notice: this legacy service type is still on Free, which is no longer offered to it (ADR030 §7)",
  },
  "services.planPickerUntieredPrivateService": {
    message:
      "This private service has no compute plan, and private services can no longer use Free. It keeps running. Choose a paid compute plan to give it one.",
    description:
      "Plan picker notice: this service type has no compute plan, and Free is no longer offered to it (ADR030 §7)",
  },
  "services.planPickerLegacyFreeCronJob": {
    message:
      "This cron job is on Free, which cron jobs can no longer use. It keeps running. Choosing a paid compute plan moves it off Free, and it cannot return.",
    description:
      "Plan picker notice: this legacy service type is still on Free, which is no longer offered to it (ADR030 §7)",
  },
  "services.planPickerUntieredCronJob": {
    message:
      "This cron job has no compute plan, and cron jobs can no longer use Free. It keeps running. Choose a paid compute plan to give it one.",
    description:
      "Plan picker notice: this service type has no compute plan, and Free is no longer offered to it (ADR030 §7)",
  },
  "services.planPickerPaidGroup": {
    message: "Paid",
    description: "Plan-picker section label for the paid tier ladder",
  },
  "services.planCurrent": {
    message: "Current",
    description:
      "Plan picker: badge on the instance type the service is on now",
  },
  "services.planPickerCancel": {
    message: "Cancel",
    description: "Plan-picker footer button: discard the selection",
  },
  "services.planPickerSave": {
    message: "Save",
    description:
      'Compute section footer button: confirm the plan change ("Select a new compute plan and click Save", render.com/docs/compute-plans)',
  },
  "services.reviewComputeLead": {
    message: "Review your compute selection.",
    description:
      "Service and cron job plan review: the lead of a compute plan change's review (Render's copy, w3/132)",
  },
  "services.reviewAdditionalInstances": {
    message: "Additional instances",
    description:
      "Service plan review: label of the line item pricing every fixed instance beyond the first (Render's copy, w3/132)",
  },
  "services.reviewInstanceCount_one": {
    message: "{count} instance",
    description:
      "Service plan review: the Additional instances line's figure, the count of instances beyond the first (Render's copy, w3/132)",
  },
  "services.reviewInstanceCount_other": {
    message: "{count} instances",
    description:
      "Service plan review: the Additional instances line's figure, the count of instances beyond the first (Render's copy, w3/132)",
  },
  "services.reviewUpdateCompute": {
    message: "Update compute",
    description:
      "Service and cron job plan review: the button that applies a compute plan change (Render's copy, w3/132)",
  },
  "services.reviewPreDeployDisabled": {
    message:
      "Changing to the Free compute plan will disable your service's pre-deploy command (available only for paid compute plans).",
    description:
      "Service plan review: the warning shown when a paid service with a pre-deploy command moves to Free, which clears the command (Render's copy, its ServerUpdatePlan dialog, w4/762)",
  },
  "services.instanceTypePausedReason": {
    message:
      '"{name}" is temporarily unavailable; choose {largest} or a smaller compute plan.',
    description:
      "A paused compute plan's tooltip and screen-reader reason, composed in the dashboard's language from the tier and the largest still offered; matches bex-api's English unavailableReason (w4/552)",
  },
  "services.createFieldPlanCronHint": {
    message:
      "A cron job is billed per second while a run executes. The minimum charge is ${minimum} a month per cron job.",
    description:
      "Under the create form's compute plans for a cron job, which are priced per minute of run time (w4/546); minimum is the cron job minimum in USD without the currency symbol (w9/m448)",
  },
  "services.planPickerSuccess": {
    message: "Compute plan updated to {name}",
    description: "Toast on a successful plan change",
  },
  "services.planPickerError": {
    message: "Couldn't update the compute plan. Please try again.",
    description: "Toast on a failed plan change",
  },
  "services.planPickerErrorTitle": {
    message: "Couldn't load compute plans",
    description: "Plan-picker error state title (instanceTypes query failed)",
  },
  "services.planPickerErrorBody": {
    message: "The request to bex-api failed. Check your connection and retry.",
    description: "Plan-picker error state body",
  },
  "services.domainsTitle": {
    message: "Custom Domains",
    description: "Settings tab custom-domains section title",
  },
  "services.domainsDescription": {
    message: "Point custom domains you own to this service.",
    description: "Settings tab custom-domains section description",
  },
  "services.domainColName": {
    message: "Name",
    description: "Custom-domains table column header (the FQDN)",
  },
  "services.domainColVerified": {
    message: "Verified Status",
    description: "Custom-domains table column header (DNS verification)",
  },
  "services.domainColCertificate": {
    message: "Certificate Status",
    description:
      "Custom-domains table column header (TLS certificate serving state)",
  },
  "services.domainColActions": {
    message: "Actions",
    description:
      "Custom-domains table actions column header (screen-reader only)",
  },
  "services.domainVerified": {
    message: "Verified",
    description:
      "Custom-domains status badge: DNS or TLS verification is complete",
  },
  "services.domainWaitingForDns": {
    message: "Waiting for DNS",
    description:
      "Custom-domains Verified Status badge while the traffic DNS record does not point at the service yet (Render's word, w4/m968)",
  },
  "services.domainVerificationError": {
    message: "Verification Error",
    description:
      "Custom-domains Verified Status badge once a check found a conflicting record or left the domain unverified (Render's word, w4/m968)",
  },
  "services.domainWaitingForVerification": {
    message: "Waiting for Verification",
    description:
      "Custom-domains Certificate Status badge while the domain's DNS is not verified (Render's word, w4/m968)",
  },
  "services.domainCertPending": {
    message: "Certificate Pending",
    description:
      "Custom-domains Certificate Status badge while the TLS certificate is being issued (Render's word, w4/m968)",
  },
  "services.domainCertIssued": {
    message: "Certificate Issued",
    description:
      "Custom-domains Certificate Status badge once the TLS certificate is issued (Render's word, w4/m968)",
  },
  "services.domainCertError": {
    message: "Certificate Error",
    description:
      "Custom-domains Certificate Status badge when TLS issuance failed (Render's word, w4/m968)",
  },
  "services.domainVerify": {
    message: "Verify",
    description:
      "Tooltip of a custom domain's Verify control and the DNS details' button, on an unverified domain (Render's word, w4/m968)",
  },
  "services.domainRetryVerification": {
    message: "Retry Verification",
    description:
      "Tooltip of a custom domain's Verify control and the DNS details' button once verification or the certificate failed (Render's words, w4/m968)",
  },
  "services.domainVerifying": {
    message: "Verifying...",
    description:
      "Tooltip of a custom domain's Verify control while its check runs (Render's word, w4/m968)",
  },
  "services.domainVerifyAria": {
    message: "{action} ({domain})",
    description:
      "Accessible name of a custom domain's Verify control: its tooltip (Verify, Retry Verification or Verifying...) and the domain it checks (w4/m968)",
  },
  "services.domainViewDnsDetails": {
    message: "View DNS details",
    description:
      "Custom-domain row menu item that opens the domain's DNS details (Render's words, w4/m968)",
  },
  "services.domainRemove": {
    message: "Remove domain",
    description:
      "Custom-domain row menu item that removes the domain; absent on the redirecting half of a www/apex pair (Render's words, w4/m968)",
  },
  "services.domainDnsRecordsTitle": {
    message: "Custom Domain DNS Records",
    description:
      "Title of a verified custom domain's DNS details dialog (Render's words, w4/m968)",
  },
  "services.domainDnsVerifyTitle": {
    message: "Add Custom Domain",
    description:
      "Title of the Add Custom Domain dialog and of an unverified custom domain's DNS details (Render's words, w4/m968, w4/m989)",
  },
  "services.domainDnsVerifyDescription": {
    message: "Verify a new domain for your service.",
    description:
      "Description of the Add Custom Domain dialog and of an unverified custom domain's DNS details (Render's words, w4/m968, w4/m989)",
  },
  "services.domainClose": {
    message: "Close",
    description:
      "Button closing a custom domain's DNS details dialog (w4/m968)",
  },
  "services.domainNotVerifiedNotice": {
    message: "We weren't able to verify {name}",
    description:
      "DNS details notice once a check left the domain unverified; name is the domain, in bold (Render's words, w4/m968)",
  },
  "services.domainCheckRecords": {
    message:
      "Please check that your DNS records are correct and follow the special instructions for {aaaa} and {caa}.",
    description:
      "DNS details troubleshooting line; aaaa and caa are links to the custom-domains docs (Render's words, w4/m968)",
  },
  "services.domainAaaaRecords": {
    message: "AAAA records",
    description:
      "Link text inside services.domainCheckRecords to the docs on AAAA records (w4/m968)",
  },
  "services.domainCaaRecords": {
    message: "CAA records",
    description:
      "Link text inside services.domainCheckRecords to the docs on CAA records (w4/m968)",
  },
  "services.domainPropagationSupport": {
    message:
      "DNS changes can take 24 hours or longer to {propagate}. If the problem persists, {support} for assistance.",
    description:
      "DNS details troubleshooting line after a failed check (Render's words, w4/m968)",
  },
  "services.domainPropagateLink": {
    message: "propagate",
    description:
      "Link text for {propagate} in the DNS details line; opens the custom-domains docs section on speeding up verification (w4/848)",
  },
  "services.domainPropagation": {
    message: "DNS changes can take 24 hours or longer to propagate.",
    description:
      "DNS details notice, in bold, while a domain waits for its DNS (Render's words, w4/m968)",
  },
  "services.domainReturnAnyTime": {
    message:
      "You can return to this page at any time to complete the verification process.",
    description:
      "DNS details notice while a domain waits for its DNS (Render's words, w4/m968)",
  },
  "services.domainVerifiedNotice": {
    message: "We've verified {name}",
    description:
      "DNS details notice once the domain is verified; name is the domain, in bold (Render's words, w4/m968)",
  },
  "services.domainCertFailedNotice": {
    message: "We weren't able to issue a certificate for {name}",
    description:
      "DNS details notice when TLS issuance failed; name is the domain, in bold (Render's words, w4/m968)",
  },
  "services.domainCertIssuingNotice": {
    message: "We're issuing a certificate for {name}",
    description:
      "DNS details notice while the TLS certificate is issued; name is the domain, in bold (Render's words, w4/m968)",
  },
  "services.domainCertIssuedNotice": {
    message: "We've issued a certificate for {name}",
    description:
      "DNS details notice once the TLS certificate is issued; name is the domain, in bold (Render's words, w4/m968)",
  },
  "services.domainReadDocs": {
    message: "Read the docs",
    description:
      "Button in a DNS details notice that opens the custom-domains docs (Render's words, w4/m968)",
  },
  "services.domainRemoveTitle": {
    message: "Remove Custom Domain",
    description:
      "Title and confirm button of the typed custom-domain removal (Render's words, w4/m968)",
  },
  "services.domainRemoveVerifyingSupport": {
    message:
      "Please {support} before removing this domain if you're waiting unexpectedly long for its verification.",
    description:
      "Removal dialog, an unverified domain: first line (Render's words, w4/m968)",
  },
  "services.domainRemoveVerifyingDelay": {
    message:
      "Verifying your DNS records may take 24 hours or longer. Removing and then re-adding the domain can delay this process.",
    description:
      "Removal dialog, an unverified domain: second line (Render's words, w4/m968)",
  },
  "services.domainRemoveIssuingSupport": {
    message:
      "Please {support} before removing this domain if you're waiting unexpectedly long for its TLS certificate.",
    description:
      "Removal dialog, a verified domain whose certificate is not issued: first line (Render's words, w4/m968)",
  },
  "services.domainRemoveIssuingDelay": {
    message:
      "Issuing your certificate might take an hour or longer. Removing and then re-adding the domain can delay this process.",
    description:
      "Removal dialog, a verified domain whose certificate is not issued: second line (Render's words, w4/m968)",
  },
  "services.domainRemoveConfirmNamed": {
    message: "Are you sure you want to remove domain {name}?",
    description:
      "Removal dialog, a domain not yet serving: last line; name is the domain, in bold (Render's words, w4/m968)",
  },
  "services.domainRemoveStopsServing": {
    message: "bex will stop serving all requests for {name}.",
    description:
      "Removal dialog, a domain with an issued certificate: first line; name is the domain, in bold (Render's words with bex for Render, w4/m968)",
  },
  "services.domainRemoveConfirm": {
    message: "Are you sure you want to remove this domain?",
    description:
      "Removal dialog, a domain with an issued certificate: last line (Render's words, w4/m968)",
  },
  "services.domainRemovePartner": {
    message: "{sibling}, which redirects to this domain, is removed with it.",
    description:
      "Removal dialog, a domain whose auto-added www/apex partner redirects to it: bex-api removes the partner too; sibling is the partner, in bold (w4/m968)",
  },
  "services.domainRemoveDnsAdvice": {
    message:
      "For security reasons, we recommend that you also remove any DNS records for this domain that point to bex.",
    description:
      "Removal dialog: the advice to remove the domain's DNS records (Render's words with bex for Render, w4/m968)",
  },
  "services.domainRemoveSudoPrompt": {
    message: "Type {phrase} below to confirm.",
    description:
      "Removal dialog: the instruction naming the exact sudo remove <name> phrase (rendered bold by SudoCommandField, w4/m968)",
  },
  "services.domainCertRefreshRequested": {
    message: "Certificate refresh requested for {name}",
    description:
      "Toast when Verify on a verified domain asked for its certificate again (Render's words, w4/m968)",
  },
  "services.domainCertRefreshError": {
    message:
      "We weren't able to refresh the certificate for {name}. Try again?",
    description:
      "Toast when Verify on a verified domain failed (Render's words, w4/m968)",
  },
  "services.domainsLoadError": {
    message:
      "We're sorry, we weren't able to load custom domains for this service. Please refresh to try again.",
    description:
      "Custom-domains section when the list cannot be read (Render's words, w4/m968)",
  },
  "services.domainActionsMenu": {
    message: "Actions for {domain}",
    description: "Accessible label for the per-domain actions trigger",
  },
  "services.domainCancel": {
    message: "Cancel",
    description: "Custom-domains dialog cancel button",
  },
  "services.domainAdd": {
    message: "Add Custom Domain",
    description: "Custom-domains button to open the add-domain dialog",
  },
  "services.domainPlaceholder": {
    message: "www.example.com",
    description: "Add-domain FQDN input placeholder",
  },
  "services.domainInvalid": {
    message: "Must be a valid domain name",
    description:
      "Add Custom Domain validation message for a name that is not a domain (Render's words, w4/m989)",
  },
  "services.domainAddButton": {
    message: "Add Domain",
    description: "Add-domain dialog submit button",
  },
  "services.domainStepChooseName": {
    message: "Choose domain name",
    description:
      "First step of the Add Custom Domain stepper (Render's words, w4/m989)",
  },
  "services.domainStepAddDns": {
    message: "Add DNS records",
    description:
      "Second step of the Add Custom Domain stepper, shown in an unverified domain's DNS details (Render's words, w4/m989)",
  },
  "services.domainSetupProgress": {
    message: "Domain setup progress",
    description:
      "Accessible name of the Add Custom Domain stepper (Render's words, w4/m989)",
  },
  "services.domainStepCompleted": {
    message: "Completed",
    description:
      "Screen-reader note after a completed step of the Add Custom Domain stepper (w4/m989)",
  },
  "services.domainNameLabel": {
    message: "Domain name",
    description:
      "Label of the Add Custom Domain dialog's field (Render's words, w4/m989)",
  },
  "services.domainRequired": {
    message: "Required",
    description:
      "Add Custom Domain validation message for an empty field (Render's word, w4/m989)",
  },
  "services.domainRedirectPreview": {
    message: "bex will {redirect} {from} to {to}",
    description:
      "Add Custom Domain dialog, before submit, for an apex or www name: the www/apex redirect the add will create; redirect is services.domainRedirectLink, linked to the custom-domains docs, and from and to are domain names (Render's words with bex for Render, w4/m989)",
  },
  "services.domainRedirectLink": {
    message: "redirect",
    description:
      "The linked verb inside services.domainRedirectPreview (Render's word, w4/m989)",
  },
  "services.domainPairRecords": {
    message:
      "To verify your root domain and {www} subdomain, we need you to add these two DNS records.",
    description:
      "DNS details of a www/apex pair not yet verified: the line above both domains' records; www is the word www in code style (Render's words, w4/m989)",
  },
  "services.domainPairRecordsVerified": {
    message:
      "We've verified your root domain and {www} subdomain using these two DNS records.",
    description:
      "DNS details of a verified www/apex pair: the line above both domains' records; www is the word www in code style (Render's words, w4/m989)",
  },
  "services.domainSearch": {
    message: "Search domains",
    description:
      "Custom Domains list: the search field's placeholder and name (Render's words, w4/m989)",
  },
  "services.domainSearchClear": {
    message: "Clear search",
    description:
      "Custom Domains list: the search field's clear button, for assistive tech (w4/m989)",
  },
  "services.domainNoMatch": {
    message: "No domains match your search.",
    description:
      "Custom Domains list when the search matches no domain (Render's words, w4/m989)",
  },
  "services.domainResetSearch": {
    message: "Reset search",
    description:
      "Custom Domains list: the link that clears a search that matched nothing (Render's words, w4/m989)",
  },
  "services.domainAddPairSuccess": {
    message: "Added {name} and {sibling}",
    description:
      "Toast on a custom-domain add that auto-paired its www/apex sibling (w4/618)",
  },
  "services.domainAddSuccess": {
    message: "Added {name}",
    description: "Toast on a successful custom-domain add",
  },
  "services.domainAddError": {
    message: "Couldn't add {name}",
    description: "Toast on a failed custom-domain add",
  },
  "services.domainAddConflict": {
    message: "{name} is already in use by another service",
    description:
      "Toast when a custom-domain add is rejected because the host is registered on another service (409)",
  },
  "services.domainAddConflictHolder": {
    message:
      "This domain is already in use on {service}. Please delete it from that service and try again.",
    description:
      "Inline error in the Add Custom Domain dialog when another service in the workspace already holds the domain (Render's sentence); {service} is that service's name, linked to its page",
  },
  "services.domainAddReserved": {
    message: "{name} is a reserved platform hostname",
    description:
      "Toast when a custom-domain add is rejected because the host is a platform-owned name (400)",
  },
  "services.domainAddOwnPlatformHost": {
    message:
      "{name} is already this service's platform subdomain, so it can't be added as a custom domain",
    description:
      "Toast when a custom-domain add names the service's own platform subdomain (400 CUSTOM_DOMAIN_OWN_PLATFORM_HOST, w4/558)",
  },
  "services.domainAddPaymentRequired": {
    message:
      "{name} would go past the custom domains your plan includes. Add a payment method to add it.",
    description:
      "Inline error in the Add Custom Domain dialog when the add would be charged past the plan's included custom domains and the workspace has no payment method (402 payment_info_required, w33/m919); followed by an Open Billing link",
  },
  "services.domainLimitBanner": {
    message:
      "You have used {used} {customDomains} included with your workspace plan.",
    description:
      "Render's Custom Domains usage line once every included domain is used (w4/m967); {used} is the bold 'N / N', {customDomains} the linked domainLimitDocsLink",
  },
  "services.domainLimitBannerExtra": {
    message:
      "You have used {used} {customDomains} included with your workspace plan, plus {extra} more.",
    description:
      "Usage line with domains past the plan while bex charges none for them (w4/m967); {extra} is how many more, bold",
  },
  "services.domainLimitBannerExtraPriced": {
    message:
      "You have used {used} {customDomains} included with your workspace plan, plus {extra} more at {price} per month each.",
    description:
      "Usage line with domains past the plan and their price (w4/m967); {price} is a dollar amount like $0.175, bold",
  },
  "services.domainLimitDocsLink": {
    message: "custom domains",
    description:
      "Link text inside the custom-domain usage line, to the custom domains docs (w4/m967)",
  },
  "services.domainLimitHelp": {
    message: "About custom domain usage",
    description:
      "Accessible name of the help button beside the custom-domain usage line (w4/m967)",
  },
  "services.domainLimitWorkspace": {
    message: "This workspace",
    description:
      "Popover title when the workspace's name is not loaded (w4/m967)",
  },
  "services.domainLimitServicesHeading": {
    message: "The following services have custom domains:",
    description:
      "Custom-domain popover: heading of the list of services that have custom domains (w4/m967)",
  },
  "services.domainLimitServiceCount_one": {
    message: "({count} domain)",
    description:
      "Custom-domain popover: how many custom domains a listed service has (w4/m967)",
  },
  "services.domainLimitServiceCount_other": {
    message: "({count} domains)",
    description:
      "Custom-domain popover: how many custom domains a listed service has (w4/m967)",
  },
  "services.domainLimitMoreServices": {
    message: "and more services",
    description:
      "Custom-domain popover: shown after the first ten services (w4/m967)",
  },
  "services.domainLimitPrice": {
    message: "Additional custom domains are {price} per month.",
    description:
      "Custom-domain popover: what each domain past the plan costs; {price} is a dollar amount, bold (w4/m967)",
  },
  "services.domainLimitUpgrade": {
    message: "Upgrade your workspace plan for more included domains.",
    description: "Custom-domain popover on Hobby and Pro (w4/m967)",
  },
  "services.domainAdditionalChargesTitle": {
    message: "Additional Charges",
    description:
      "Add Custom Domain dialog: heading of Render's Additional Charges box (w4/m967)",
  },
  "services.domainAdditionalCharges": {
    message:
      "You have used {used} custom domains included with your workspace plan. Adding this domain will cost {price} per month.",
    description:
      "Add Custom Domain dialog: the domain about to be added will be charged; {used} is the bold 'N / N', {price} a dollar amount (w4/m967)",
  },
  "services.domainRefusedPayment": {
    message:
      "Your workspace needs a payment method to add more custom domains.",
    description:
      "Replaces the Add button when an add would need a payment method (PAYMENT_METHOD_REQUIRED, w4/m967); followed by an Open Billing link",
  },
  "services.domainRefusedBilling": {
    message:
      "Your workspace can't be billed for more custom domains right now.",
    description:
      "Replaces the Add button when billing refuses an add (BILLING_BLOCKED, w4/m967); followed by an Open Billing link",
  },
  "services.domainRefusedPaymentAdmin": {
    message: "To add more custom domains, first add a card to your workspace.",
    description:
      "Popover of a refused Add Custom Domain button, to a billing manager: a payment method is needed (w4/m967)",
  },
  "services.domainRefusedPaymentMember": {
    message:
      "To add more custom domains, ask a workspace admin to add a payment method.",
    description:
      "Popover of a refused Add Custom Domain button, to a member who cannot manage billing (w4/m967)",
  },
  "services.domainRefusedPaymentCta": {
    message: "Add Card",
    description:
      "Button in the refused-add popover that opens Billing to add a card (w4/m967)",
  },
  "services.domainRefusedBillingAdmin": {
    message:
      "Your workspace can't be billed for more custom domains right now. Check your billing settings, or {support} if this persists.",
    description:
      "Popover of a refused Add Custom Domain button under billing enforcement, to a billing manager (w4/m967)",
  },
  "services.domainRefusedBillingMember": {
    message:
      "Your workspace can't be billed for more custom domains right now. Ask a workspace admin to check its billing settings.",
    description:
      "Popover of a refused Add Custom Domain button under billing enforcement, to a member (w4/m967)",
  },
  "services.domainRefusedBillingCta": {
    message: "View Billing",
    description:
      "Button in the refused-add popover that opens Billing (w4/m967)",
  },
  "services.domainDeletePairSuccess": {
    message: "Removed {name} and {sibling}",
    description:
      "Toast on a custom-domain delete that also removed its auto-paired sibling (w4/618)",
  },
  "services.domainDeleteSuccess": {
    message: "Removed {name}",
    description: "Toast on a successful custom-domain delete",
  },
  "services.domainDeleteError": {
    message: "Couldn't remove {name}",
    description: "Toast on a failed custom-domain delete",
  },
  "services.domainPropagateNote": {
    message: "DNS and the TLS certificate propagate in the background.",
    description:
      "Toast description after a custom-domain add (async convergence)",
  },
  "services.domainDnsSubdomainGuidance": {
    message:
      "Create this record in the {zone} zone at your DNS provider. Host is relative to that zone. Verification and the TLS certificate happen automatically once it resolves.",
    description:
      "Guidance line above the DNS record for a subdomain — names the zone Host is relative to (w4/092)",
  },
  "services.domainDnsWildcardChallenge": {
    message:
      "A wildcard domain also needs this record. It lets bex issue and renew the domain's TLS certificate.",
    description:
      "Above a wildcard custom domain's second DNS record, its _acme-challenge CNAME (w4/m326; Render's docs say it enables certificate issuance and renewal)",
  },
  "services.domainDnsApexFallback": {
    message:
      "No ALIAS/ANAME or CNAME flattening? Create this A record for @ instead. It points your root domain to bex's load balancer IP.",
    description:
      "A-record fallback under an apex domain's DNS instructions, shown with the one committed edge address, bex's load balancer IP, as Render's DNS pages name 216.24.57.1 (w4/740)",
  },
  "services.domainDnsAaaaHint": {
    message:
      "Remove any existing AAAA (IPv6) records for your domain so traffic and certificate validation reach bex.",
    description:
      "Under every custom domain's DNS records: Render's DNS guides tell tenants to remove existing AAAA records (w6/237; the bex-domains CLI skill says the same)",
  },
  "services.domainDnsCaaHint": {
    message:
      "If your domain has CAA records, add records for bex's certificate authorities: Let's Encrypt (letsencrypt.org) and Google Trust Services (pki.goog). A wildcard domain also needs an issuewild record for each.",
    description:
      "Under every custom domain's DNS records: the CAA values bex's two certificate authorities need, as Render's custom-domains page names its own (w21/m618; the bex-domains CLI skill says the same)",
  },
  "services.domainDnsApexGuidance": {
    message:
      "Apex domains can't use a plain CNAME — create this ALIAS/ANAME (or CNAME-flattening) record in the {zone} zone (@ means the zone apex). Verification and TLS happen automatically once it resolves, and bex sets up the www ↔ apex redirect for you.",
    description:
      "Guidance line above the DNS record for an apex domain — names the zone Host is relative to (w4/092)",
  },
  "services.domainRecordType": {
    message: "Type",
    description: "Label for the DNS record type field (CNAME/ALIAS)",
  },
  "services.domainRecordHost": {
    message: "Host",
    description: "Label for the DNS record host/name field",
  },
  "services.domainRecordTarget": {
    message: "Target",
    description: "Label for the DNS record target/value field",
  },
  "services.domainCopyHost": {
    message: "Copy {type} host for {domain}",
    description: "Accessible label for copying a DNS host field",
  },
  "services.domainCopyTarget": {
    message: "Copy {type} target for {domain}",
    description: "Accessible label for copying a DNS target/value field",
  },
  "services.domainDnsUnavailable": {
    message:
      "The DNS target isn't available yet — re-check once the service is running.",
    description: "Shown when the backend couldn't derive the DNS record target",
  },
  "services.domainCopied": {
    message: "Copied to clipboard",
    description: "Toast when a DNS record value is copied",
  },
  "services.domainCopyError": {
    message: "Couldn't copy to clipboard",
    description: "Toast when copying a DNS record value fails",
  },
  "services.domainRedirectsTo": {
    message: "redirects to {canonical}",
    description:
      "Note under an auto-paired sibling domain showing its canonical redirect target",
  },
  "services.domainVerifySuccess": {
    message: "Verified {name}",
    description:
      "Toast when Verify verified the domain (Render's words, w4/m968)",
  },
  "services.domainVerifyError": {
    message: "We weren't able to verify {name}. Try again?",
    description:
      "Toast when Verify on an unverified domain failed (Render's words, w4/m968)",
  },
  "services.platformSubdomainTitle": {
    message: "Platform Subdomain",
    description: "Settings tab platform-subdomain section title",
  },
  "services.platformSubdomainDescription": {
    message:
      "If enabled, your service remains reachable at its platform subdomain in addition to all custom domains. Disable to serve exclusively from custom domains.",
    description: "Settings tab platform-subdomain section description",
  },
  "services.platformSubdomainEnabled": {
    message: "Enabled",
    description: "Platform-subdomain toggle label when the subdomain is active",
  },
  "services.platformSubdomainDisabled": {
    message: "Disabled",
    description:
      "Platform-subdomain toggle label when the subdomain is disabled",
  },
  "services.platformSubdomainPending": {
    message: "The platform URL is assigned once the service is running.",
    description: "Platform-subdomain state when the service has no URL yet",
  },
  "services.platformSubdomainReachable": {
    message: "Your service is reachable at {url}.",
    description:
      'Line under the platform-subdomain switch while the subdomain is on; {url} is the platform URL, a link (Render\'s "Your service is reachable at <url>.", w4/844)',
  },
  "services.platformSubdomainNotReachable": {
    message: "Your service is not reachable at {url}.",
    description:
      'Line under the platform-subdomain switch while the subdomain is off; {url} is the platform URL, still a link (Render\'s "Your service is not reachable at <url>.", w4/844)',
  },
  "services.platformSubdomainToggleLabel": {
    message: "Toggle platform subdomain",
    description: "Accessible label for the platform-subdomain Switch",
  },
  "services.platformSubdomainNeedsCustomDomain": {
    message: "Add a custom domain before removing the platform subdomain.",
    description:
      'Hint beside the platform-subdomain switch when the service has no custom domain, Render\'s "Add a custom domain before removing the Render subdomain." (w4/m965)',
  },
  "services.platformSubdomainDisableTitle": {
    message: "Disable Platform Subdomain",
    description:
      'Title and confirm button of the typed confirmation that turns the platform subdomain off, Render\'s "Disable Render Subdomain" (w4/m965)',
  },
  "services.platformSubdomainEnableTitle": {
    message: "Enable Platform Subdomain",
    description:
      'Title and confirm button of the typed confirmation that turns the platform subdomain back on, Render\'s "Enable Render Subdomain" (w4/m965)',
  },
  "services.platformSubdomainDisableBody": {
    message:
      "This service will be unreachable from the public internet at {url}. bex will still serve traffic for all custom domains.",
    description:
      "Body of the disable confirmation; {url} is the platform URL, or platformSubdomainItsSubdomain when the service has none yet (w4/m965)",
  },
  "services.platformSubdomainEnableBody": {
    message:
      "This will resume public internet traffic to your service at {url}.",
    description:
      "Body of the enable confirmation; {url} is the platform URL, or platformSubdomainItsSubdomain when the service has none yet (w4/m965)",
  },
  "services.platformSubdomainSudoPrompt": {
    message: "Type {phrase} below to confirm.",
    description:
      "Prompt naming Render's exact 'sudo subdomain <type> <name>' phrase (rendered bold by SudoCommandField)",
  },
  "services.platformSubdomainItsSubdomain": {
    message: "its platform subdomain",
    description:
      "Stands in for {url} in the platform-subdomain confirmation bodies when the service has no URL yet",
  },
  "services.subdomainPolicyEnabled": {
    message: "Platform subdomain has been enabled for {name}.",
    description:
      'Toast after the platform subdomain is enabled; {name} is the service name (Render\'s "Render subdomain has been enabled for <name>.", w4/844)',
  },
  "services.subdomainPolicyDisabled": {
    message: "Platform subdomain has been disabled for {name}.",
    description:
      'Toast after the platform subdomain is disabled; {name} is the service name (Render\'s "Render subdomain has been disabled for <name>.", w4/844)',
  },
  "services.subdomainPolicyEnableError": {
    message:
      "An error occurred while enabling platform subdomain. Please try again.",
    description:
      "Inline error under the platform-subdomain switch when enabling fails and the server gave no reason (w4/844)",
  },
  "services.subdomainPolicyDisableError": {
    message:
      "An error occurred while disabling platform subdomain. Please try again.",
    description:
      "Inline error under the platform-subdomain switch when disabling fails and the server gave no reason (w4/844)",
  },
  "services.maintenanceModeTitle": {
    message: "Maintenance Mode",
    description: "Settings tab maintenance-mode section title",
  },
  "services.maintenanceModeDescription": {
    message:
      "Take this service offline behind a maintenance page without suspending it — its pods keep running, only public traffic is redirected.",
    description: "Settings tab maintenance-mode section description",
  },
  "services.maintenanceModeEnabled": {
    message: "Enabled",
    description: "Maintenance-mode toggle label when active",
  },
  "services.maintenanceModeDisabled": {
    message: "Disabled",
    description: "Maintenance-mode toggle label when inactive",
  },
  "services.maintenanceModeSwitchHint": {
    message:
      "Every host this service serves will answer with the maintenance page.",
    description: "Maintenance-mode section hint text next to the switch",
  },
  "services.maintenanceModePaidOnly": {
    message: "Maintenance mode is only available for paid instances.",
    description:
      "Footer of a Free web service's Maintenance Mode section, beside the Paid badge and Upgrade (Render's words, w1/m1126)",
  },
  "services.paidOnlyBadge": {
    message: "Paid",
    description:
      "Badge in the footer of a Free service's paid-only Settings section (Render's PAID badge, w1/m1126)",
  },
  "services.paidOnlyUpgrade": {
    message: "Upgrade",
    description:
      "Button in the footer of a Free service's paid-only Settings section that opens its Compute page (Render's words, w1/m1126)",
  },
  "services.gatedFeature": {
    message: "Gated feature",
    description:
      "Accessible name of the lock inside a Settings field that the service's plan does not allow (Render's GatedInput, w1/m1126)",
  },
  "services.maintenanceModeToggleLabel": {
    message: "Toggle maintenance mode",
    description: "Accessible label for the maintenance-mode Switch",
  },
  "services.maintenanceModeUriLabel": {
    message: "Custom maintenance page URL",
    description: "Label for the maintenance-mode custom-page URL field",
  },
  "services.maintenanceModeUriPlaceholder": {
    message: "https://status.example.com/maintenance (optional)",
    description: "Placeholder for the maintenance-mode custom-page URL field",
  },
  "services.maintenanceModeUriHint": {
    message:
      "Fetched and served in place of the default page. Leave empty to use bex's default maintenance page. Must not point at this service's own URL.",
    description: "Hint text under the maintenance-mode custom-page URL field",
  },
  "services.maintenanceModeUriEdit": {
    message: "Edit maintenance page URL",
    description:
      "Accessible label for the maintenance-page URL edit-pencil button",
  },
  "services.maintenanceModeEnableAction": {
    message: "Enable maintenance mode",
    description: "Confirm-dialog action button for enabling maintenance mode",
  },
  "services.confirmMaintenanceModeTitle": {
    message: "Enable maintenance mode?",
    description: "Confirm-dialog title for enabling maintenance mode",
  },
  "services.confirmMaintenanceModeBody": {
    message:
      "{name} will show a maintenance page to every visitor until you disable this. The service's pods keep running.",
    description: "Confirm-dialog body for enabling maintenance mode",
  },
  "services.maintenanceModeEnabledSuccess": {
    message: "Maintenance mode enabled.",
    description: "Toast on successfully enabling maintenance mode",
  },
  "services.maintenanceModeDisabledSuccess": {
    message: "Maintenance mode disabled.",
    description: "Toast on successfully disabling maintenance mode",
  },
  "services.maintenancePageSavedSuccess": {
    message: "Maintenance page saved.",
    description: "Toast on saving only the custom maintenance page URL",
  },
  "services.maintenancePageClearedSuccess": {
    message: "Default maintenance page restored.",
    description: "Toast on clearing the custom maintenance page URL",
  },
  "services.maintenanceModeError": {
    message: "Could not update maintenance mode. Try again.",
    description: "Toast on failed setMaintenanceMode mutation",
  },
  "services.edgeCachingTitle": {
    message: "Edge Caching",
    description: "Settings tab edge-caching section title (Render parity)",
  },
  "services.edgeCachingDescription": {
    message:
      "Serve static content at the edge to improve performance and reduce service load.",
    description:
      "Settings tab edge-caching section description (Render's words, w1/m1127)",
  },
  "services.edgeCachingFileTypesLabel": {
    message: "Cacheable File Types",
    description: "Edge-caching profile field label (Render's words, w1/m1127)",
  },
  "services.edgeCachingFileTypesHelp": {
    message:
      "Specify which file types bex is allowed to cache for your service. You can fine-tune this behavior with {header} headers.",
    description:
      "Help under the Cacheable File Types label (Render's words with bex for Render, w1/m1127); {header} is the code-formatted Cache-Control header name",
  },
  "services.edgeCachingFileTypesEdit": {
    message: "Edit Cacheable File Types",
    description:
      "Accessible label for the Cacheable File Types edit-pencil button",
  },
  "services.edgeCachingOptionNone": {
    message: "None",
    description: "Edge-caching option: no-cache profile",
  },
  "services.edgeCachingOptionNoneDesc": {
    message:
      "Disable edge caching and serve all content directly from your service.",
    description:
      "Edge-caching no-cache option description in the open list (Render's words)",
  },
  "services.edgeCachingOptionStatic": {
    message: "Common static files",
    description: "Edge-caching option: origin-controlled profile",
  },
  "services.edgeCachingOptionStaticDesc": {
    message:
      "Only cache file types that are usually static, such as images and PDFs. Includes JS and CSS, but not HTML or JSON.",
    description:
      "Edge-caching origin-controlled option description in the open list (Render's words)",
  },
  "services.edgeCachingOptionAll": {
    message: "All files (advanced)",
    description:
      "Edge-caching option: origin-controlled-all profile (Render's words)",
  },
  "services.edgeCachingOptionAllDesc": {
    message:
      "Cache all of this service's responses unless prevented by a Cache-Control or Set-Cookie header.",
    description:
      "Edge-caching origin-controlled-all option description in the open list (Render's words)",
  },
  "services.edgeCachingPaidOnly": {
    message: "Edge Caching is only available for paid instances.",
    description:
      "Footer of a Free web service's Edge Caching section, beside the Paid badge and Upgrade (Render's words, w1/m1126)",
  },
  "services.edgeCachingLastPurged": {
    message: "Last purged",
    description:
      "Label of the row beside Purge cache that says when the edge cache was last purged (Render's words, w1/m1127)",
  },
  "services.edgeCachingLastPurgedHelp": {
    message:
      "Purging cache instantly invalidates cached files to display the latest content. Ideal after hotfixes or when content is stale.",
    description: "Tooltip on the Last purged label (Render's words, w1/m1127)",
  },
  "services.edgeCachingLastPurgedNever": {
    message: "Never",
    description:
      "Last purged value when nothing has purged the cache since caching was turned on (Render's words)",
  },
  "services.edgeCachingLastPurgedBy": {
    message: "{time} by {member}",
    description:
      'Last purged value after a member purged the cache or deployed by hand: {time} is a relative time such as "2 minutes ago", {member} the member\'s avatar and email',
  },
  "services.edgeCachingSaved": {
    message: "Edge caching updated.",
    description: "Toast on successful setCacheProfile mutation",
  },
  "services.edgeCachingError": {
    message: "Could not update edge caching. Try again.",
    description: "Toast on failed setCacheProfile mutation",
  },
  "services.edgeCachingPurgeAction": {
    message: "Purge cache",
    description: "Edge-caching purge button and confirm action",
  },
  "services.edgeCachingPurgeConfirmTitle": {
    message: "Purge edge cache?",
    description:
      "Confirm-dialog title for purging the edge cache (Render's words)",
  },
  "services.edgeCachingPurgeConfirmBody": {
    message:
      "This action will remove all cached files from the edge so users receive the latest content. You can't undo this action.",
    description:
      "Confirm-dialog body for purging the edge cache (Render's words)",
  },
  "services.edgeCachingPurgeConfirmAction": {
    message: "Confirm and purge",
    description: "Primary button of the purge confirm dialog (Render's words)",
  },
  "services.edgeCachingPurged": {
    message: "Cache purge started.",
    description: "Toast on successful purgeServiceCache mutation",
  },
  "services.edgeCachingPurgeError": {
    message: "Could not purge the cache. Try again.",
    description: "Toast on failed purgeServiceCache mutation",
  },
  "services.edgeCachingEnableConfirmTitle": {
    message: "Enable edge caching?",
    description:
      "Confirm-dialog title when enabling edge caching from no-cache",
  },
  "services.edgeCachingEnableConfirmHeaders": {
    message:
      "Static assets will be cached at the edge based on your app's Cache-Control headers.",
    description:
      "First paragraph of the Enable edge caching? dialog (Render's words)",
  },
  "services.edgeCachingEnableConfirmRedeploy": {
    message: "The cache will be purged automatically on redeploy.",
    description:
      "Second paragraph of the Enable edge caching? dialog (Render's words)",
  },
  "services.edgeCachingEnableConfirmOrigin": {
    message: "Cached responses will not reach your application server.",
    description:
      "Third paragraph of the Enable edge caching? dialog: Render's one sentence of its Note on Logs and Metrics that is true of bex, whose request logs and metrics still count cached hits (w1/m1127)",
  },
  "services.edgeCachingEnableConfirmAction": {
    message: "Confirm",
    description:
      "Primary button of the Enable edge caching? dialog (Render's words); the choice is then saved with Save changes",
  },
  "services.edgeCachingPendingActivate": {
    message:
      "Takes effect after your next deploy activates the paid compute plan.",
    description:
      "Notice when an edge-caching profile is saved while the service still runs Free awaiting a paid-plan deploy",
  },
  "services.edgeCachingPendingStop": {
    message:
      "Edge caching remains active until your next deploy applies the Free plan.",
    description:
      "Notice when a paid-running service with active edge caching has a saved downgrade to Free",
  },
  "services.runtimeLabel": {
    message: "Runtime",
    description: "Settings runtime select label",
  },
  "services.runtimeNote": {
    message:
      "Changing the runtime rebuilds and redeploys the service. Native runtimes use the Build Command and Start Command below.",
    description: "Note beside the Settings runtime select",
  },
  "services.runtimePlaceholder": {
    message: "Select a runtime",
    description:
      "Settings runtime select placeholder for a legacy service with no runtime recorded",
  },
  "services.runtimeSave": {
    message: "Save runtime",
    description: "Settings runtime save button",
  },
  "services.runtimeSaving": {
    message: "Saving…",
    description: "Settings runtime save button while the mutation is in flight",
  },
  "services.runtimeConfirmTitle": {
    message: "Change the runtime to {runtime}?",
    description: "Confirm-dialog title for changing a service's runtime",
  },
  "services.runtimeConfirmBody": {
    message:
      "The service rebuilds with the {runtime} runtime and redeploys. This starts a new deploy.",
    description: "Confirm-dialog body for changing a service's runtime",
  },
  "services.runtimeConfirmAction": {
    message: "Change runtime",
    description: "Confirm-dialog action for changing a service's runtime",
  },
  "services.runtimeSaved": {
    message: "Runtime updated. A new deploy has started.",
    description: "Toast on successful setRuntime mutation",
  },
  "services.runtimeError": {
    message: "Could not change the runtime. Try again.",
    description: "Toast on failed setRuntime mutation without a server message",
  },
  "services.maintenanceModeBannerTitle": {
    message: "Maintenance mode is on",
    description: "Service-detail header banner title while in maintenance",
  },
  "services.maintenanceModeBannerBody": {
    message:
      "Visitors see a maintenance page instead of this service. Pods are still running — disable maintenance mode in Settings to resume normal serving.",
    description: "Service-detail header banner body while in maintenance",
  },
  "services.autoDeployDisabledTitle": {
    message: "Auto-Deploy has been disabled to prevent accidental deploys.",
    description:
      "Service-detail header banner title when a rollback or specific-commit deploy turned auto-deploy off (Render parity)",
  },
  "services.autoDeployDisabledRollback": {
    message: "This service was rolled back to a previous deploy.",
    description: "Banner body after a dashboard rollback",
  },
  "services.autoDeployDisabledManualDeploy": {
    message: "This service was deployed with a specific commit.",
    description: "Banner body after a dashboard deploy of a specific commit",
  },
  "services.autoDeployDisabledSettings": {
    message: "Auto-Deploy Settings",
    description: "Banner button to the Deploy section of Settings",
  },
  "services.deployTitle": {
    message: "Deploy",
    description: "Cron job Settings tab: Deploy section title (Render parity)",
  },
  "services.deployDescription": {
    message: "How this cron job runs.",
    description: "Cron job Settings tab: Deploy section description",
  },
  "services.deploySuccess": {
    message: "Cron job settings saved.",
    description: "Toast after updateCronJob succeeds",
  },
  "services.cronScheduleSaved": {
    message: "The next run follows the new schedule.",
    description:
      "Toast description after saving a cron job's schedule alone: the next run follows it, nothing deploys (w4/593)",
  },
  "services.cronCommandSaved": {
    message: "A deploy is applying the new command; runs after it use it.",
    description:
      "Toast description after saving a cron job's command: the save rolls a deploy that applies it (w4/593)",
  },
  "services.deployError": {
    message: "Couldn't save cron job settings. Please try again.",
    description: "Toast after updateCronJob fails",
  },
  "services.deployRefreshFailed": {
    message:
      "Cron job settings saved, but this page couldn't refresh. Try again or reload to see the saved settings.",
    description:
      "Warning after a cron save committed but its authoritative re-read failed; the save must not be retried or reported as failed (w4/276)",
  },
  "services.deployRefreshPending": {
    message: "Settings saved — waiting for a fresh read before further edits.",
    description:
      "Reason shown while cron rows stay unwritable after a committed save whose refresh failed (w4/276)",
  },
  "services.deployScheduleLabel": {
    message: "Schedule",
    description: "Cron job Settings tab: Deploy section schedule field label",
  },
  "services.cronScheduleHelp": {
    message: "The schedule for the command as a {link}",
    description:
      "Cron schedule field help text with a link to Wikipedia's cron expression section",
  },
  "services.cronScheduleHelpLink": {
    message: "cron expression.",
    description:
      "Link text inside services.cronScheduleHelp pointing to Wikipedia's cron expression section",
  },
  "services.deploySchedulePlaceholder": {
    message: "*/5 * * * *",
    description: "Cron job Deploy section: schedule input placeholder",
  },
  "services.deployScheduleEdit": {
    message: "Edit schedule",
    description: "Accessible label for the cron schedule edit button",
  },
  "services.deployCommandEdit": {
    message: "Edit command",
    description: "Accessible label for the cron command edit button",
  },
  "services.cronScheduleNeverFires": {
    message:
      "This schedule never fires: no date matches its day of month and month (e.g. 31 2 is February 31).",
    description:
      "Cron schedule validation error when the schedule parses but no date ever matches (w4/197)",
  },
  "services.deployScheduleError": {
    message: "Enter a valid 5-field cron expression, e.g. 0 * * * *.",
    description: "Cron job Deploy section: schedule validation error",
  },
  "services.deployScheduleRequired": {
    message: "Schedule is required.",
    description: "Cron job Deploy section: schedule required validation error",
  },
  "services.deployCommandLabel": {
    message: "Command",
    description: "Cron job Settings tab: Deploy section command field label",
  },
  "services.deployCommandPlaceholder": {
    message: "e.g. python script.py",
    description: "Cron job Deploy section: command input placeholder",
  },
  "services.deployCommandHint": {
    message:
      "Optionally override your Dockerfile's CMD and ENTRYPOINT instructions with a different command to start your service.",
    description: "Cron job Deploy section: command field help text",
  },
  "services.deployCommandNativeHint": {
    message: "The command to run periodically.",
    description:
      "Cron job Deploy section: command field help text for a native-runtime cron, whose command is its start command (w8/m69)",
  },
  "services.deployCommandRequired": {
    message: "Command is required.",
    description:
      "Cron job Deploy section: command required validation error for a native-runtime cron (w8/m69)",
  },
  "services.buildTitle": {
    message: "Build",
    description:
      "Settings tab: Build card title, Render's split Build section (w5/m52)",
  },
  "services.buildDescription": {
    message: "Configure how bex builds your service from your repository.",
    description: "Settings tab: Build card description",
  },
  "services.deploySectionTitle": {
    message: "Deploy",
    description:
      "Settings tab: Deploy card title, Render's split Deploy section (w5/m52)",
  },
  "services.deploySectionDescription": {
    message: "Configure how bex deploys and runs your service.",
    description: "Settings tab: Deploy card description",
  },
  "services.buildDeploySourceLabel": {
    message: "Source",
    description: "Build & Deploy: repo field label",
  },
  "services.buildDeploySourceHint": {
    message:
      "The Git repository this service builds from. Pick one of your connected repositories or paste a repository URL.",
    description: "Build & Deploy: Source (repo) field help text (w5/m54)",
  },
  "services.buildDeploySourcePlaceholder": {
    message: "https://github.com/owner/repo",
    description: "Build & Deploy: Source combobox input placeholder",
  },
  "services.buildDeploySourceEdit": {
    message: "Edit Source",
    description: "Accessible label for the Source edit-pencil button",
  },
  "services.buildDeploySourceConfirmTitle": {
    message: "Switch source to {value}?",
    description: "Build & Deploy: Source-change confirm dialog title",
  },
  "services.buildDeployBranchLabel": {
    message: "Branch",
    description: "Build & Deploy: branch field label",
  },
  "services.buildDeployBranchHint": {
    message: "The Git branch to build and deploy.",
    description: "Build & Deploy: branch field hint (Render's copy)",
  },
  "services.buildDeployBranchEmpty": {
    message: "main",
    description:
      "Build & Deploy: branch value shown when unset (the backend default)",
  },
  "services.buildDeployBranchPlaceholder": {
    message: "main",
    description: "Build & Deploy: branch input placeholder",
  },
  "services.buildDeployBranchEdit": {
    message: "Edit branch",
    description: "Build & Deploy: branch edit-button aria label",
  },
  "services.buildDeployBranchConfirmTitle": {
    message: 'Change branch to "{value}"?',
    description: "Build & Deploy: branch confirm-dialog title",
  },
  "services.buildDeployRootDirLabel": {
    message: "Root Directory",
    description: "Build & Deploy: root-directory field label",
  },
  "services.buildDeployRootDirOptional": {
    message: "Optional",
    description:
      "Build & Deploy: badge next to the Root Directory label (Render parity)",
  },
  "services.buildDeployRootDirHint": {
    message:
      "If set, commands run from this directory instead of the repository root. Code changes outside of it don't trigger an auto-deploy unless they match an included build filter path. Most commonly used with a monorepo.",
    description: "Build & Deploy: root-directory field help text",
  },
  "services.buildDeployRootDirPlaceholder": {
    message: "e.g. backend",
    description: "Build & Deploy: root-directory input placeholder",
  },
  "services.buildDeployEdit": {
    message: "Edit Root Directory",
    description: "Build & Deploy: accessible label for the edit-pencil button",
  },
  "services.buildDeployCancel": {
    message: "Cancel",
    description: "Build & Deploy: root-directory inline-edit cancel button",
  },
  "services.verifyRootDirTitle": {
    message: "Verify Settings",
    description:
      "Verify Settings dialog title opened when changing Root Directory (Render parity, w35/m1081)",
  },
  "services.verifyRootDirDescription": {
    message:
      "The settings below are relative to the root directory. Please review and update your settings as required.",
    description:
      "Verify Settings dialog description explaining fields run relative to the root directory (Render parity, w35/m1081)",
  },
  "services.verifyRootDirSubmit": {
    message: "Update Fields",
    description:
      "Primary submit button label in the Root Directory Verify Settings dialog (Render parity, w35/m1081)",
  },
  "services.buildDeploySuccess": {
    message: "Root Directory updated.",
    description: "Toast after setRootDir succeeds",
  },
  "services.buildDeployError": {
    message: "Couldn't update the Root Directory. Please try again.",
    description: "Toast after setRootDir fails",
  },
  "services.sourceUpdateSuccess": {
    message: "Source updated.",
    description:
      "Toast after a repository, branch, or image source update saves without triggering a deploy (e.g. suspended service or unbuilt build source)",
  },
  "services.sourceUpdateDeploying": {
    message: "Source updated. Starting a new deploy.",
    description:
      "Toast after Update Source saves and immediately triggers a new deploy",
  },
  "services.sourceUpdateError": {
    message: "Couldn't update the source. Please try again.",
    description:
      "Fallback toast when a source update fails without a server reason",
  },
  "services.sourceImageTitle": {
    message: "Image",
    description:
      "Settings section heading for a service deployed from an image",
  },
  "services.sourceBuildDescription": {
    message: "The build source for your {type}",
    description:
      "Settings Source row help for a repository or linked build source",
  },
  "services.sourceCredentialLabel": {
    message: "Credential",
    description:
      "Settings Image section: the registry credential used by the service",
  },
  "services.sourceNoCredentials": {
    message: "No credentials",
    description: "Settings Image section: no registry credential is attached",
  },
  "services.sourceImageDescription": {
    message: "The image source for your {type}",
    description:
      "Settings' Source card description for an image-backed service ({type} = the service-type badge label, e.g. Web Service; Render's Settings > Image > Source help text: 'The image source for your <userFacingType>', without a full stop, w1/234)",
  },
  "services.sourceDialogDescription": {
    message:
      "Select a Git repository, an existing build source, or a Docker image. Submitting starts a new deploy.",
    description:
      "Update Source dialog description for non-static services (Render parity)",
  },
  "services.sourceDialogDescriptionStatic": {
    message:
      "Select a Git repository to back this static site. Submitting starts a new deploy.",
    description:
      "Update Source dialog description for static sites (Render parity)",
  },
  "services.sourceMissing": {
    message: "Not configured",
    description: "Source card fallback when no source value is available",
  },
  "services.sourceRepoAccessLostTitle": {
    message: "bex's GitHub app can't read this repository",
    description:
      "Settings → Source warning title: the GitHub App connected this service's repository and can no longer read it (repoAccessLost, w10/m490)",
  },
  "services.sourceRepoAccessLostBody": {
    message:
      "Pushes no longer deploy this service. If the repository moved to another GitHub account, install the GitHub app on that account; otherwise grant the app access to the repository again.",
    description:
      "Settings → Source warning body: pushes stop reaching bex once the GitHub App loses the repository (moved to an account without the app, or the grant was revoked); what to do (w10/m490)",
  },
  "services.sourceEdit": {
    message: "Edit",
    description: "Button opening the Update Source dialog",
  },
  "services.sourceDialogTitle": {
    message: "Update Source",
    description: "Update Source dialog title",
  },
  "services.sourcePickerLabel": {
    message: "Choose a source",
    description: "Label above the source kind picker in Update Source",
  },
  "services.sourceBranchHint": {
    message: "Choose a branch or enter one that isn't listed.",
    description: "Branch picker free-text fallback hint",
  },
  "services.sourceBranchEmpty": {
    message: "No matching branches. Enter a branch name.",
    description: "Empty state for the Update Source branch picker",
  },
  "services.sourceTabBuildSource": {
    message: "Build source",
    description: "Update Source tab: build the service from a build source",
  },
  "services.sourceBuildSourceLabel": {
    message: "Build source",
    description: "Source card and Update Source: build source field label",
  },
  "services.sourceBuildSourceBuildsFrom": {
    message: "Builds from",
    description:
      "Source card: the repository or image the linked build source builds from",
  },
  "services.sourceBuildSourceEmpty": {
    message:
      "This workspace has no build sources yet. Create one with the API or MCP, then link services to it here.",
    description: "Update Source build source tab: empty state",
  },
  "services.sourceBuildSourceLoadError": {
    message:
      "Couldn't load this workspace's build sources. Close the dialog and try again.",
    description: "Update Source build source tab: the list failed to load",
  },
  "services.sourceBuildSourcePlaceholder": {
    message: "Select a build source",
    description: "Update Source build source picker placeholder",
  },
  "services.sourceBuildSourceStartHint": {
    message:
      "This build source uses a native runtime, so the service needs its own start command.",
    description:
      "Update Source: why a native-runtime build source needs a start command",
  },
  "services.sourceBuildCommandOptionalHint": {
    message: "Optional. Leave blank to publish repository files directly.",
    description:
      "Update Source static-site Build Command helper: build command is optional",
  },
  "services.sourcePublishDirectoryRequired": {
    message: "Enter a publish directory.",
    description:
      "Update Source static-site Publish Directory validation error when blank",
  },
  "services.sourceDeploy": {
    message: "Deploy",
    description:
      "Primary submit button in Update Source for Git and Build Source tabs",
  },
  "services.sourceDeploying": {
    message: "Deploying",
    description:
      "In-flight submit button label in Update Source for Git and Build Source tabs",
  },
  "services.sourceConnect": {
    message: "Connect",
    description:
      "Primary submit button in Update Source for the Existing Image tab",
  },
  "services.sourceConnecting": {
    message: "Connecting",
    description:
      "In-flight submit button label in Update Source for the Existing Image tab",
  },
  "services.startCommandLabel": {
    message: "Start Command",
    description: "Build & Deploy: native-runtime start-command label",
  },
  "services.dockerCommandLabel": {
    message: "Docker Command",
    description: "Build & Deploy: Docker CMD override label (Render wording)",
  },
  "services.startCommandHint": {
    message: "The command that starts this service after a successful build.",
    description: "Build & Deploy: native start-command help text",
  },
  "services.dockerCommandHint": {
    message:
      "Overrides the CMD in the Dockerfile. Leave blank to use the image's default command.",
    description: "Build & Deploy: Docker Command help text",
  },
  "services.startCommandConfirmEmpty": {
    message: "the default command",
    description: "Build & Deploy: empty command phrase in confirmation title",
  },
  "services.startCommandPlaceholder": {
    message: "e.g. npm start",
    description: "Build & Deploy: start-command input placeholder",
  },
  "services.startCommandEdit": {
    message: "Edit Start Command",
    description: "Build & Deploy: accessible command edit button label",
  },
  "services.dockerCommandEdit": {
    message: "Edit Docker Command",
    description: "Build & Deploy: accessible Docker Command edit button label",
  },
  "services.dockerCommandPlaceholder": {
    message: "e.g. bin/server",
    description: "Build & Deploy: Docker Command input placeholder",
  },
  "services.startCommandConfirmTitle": {
    message: "Change the Start Command to {value}?",
    description: "Build & Deploy: command-change confirmation title",
  },
  "services.dockerCommandConfirmTitle": {
    message: "Change the Docker Command to {value}?",
    description: "Build & Deploy: Docker Command confirmation title",
  },
  "services.startCommandConfirmBody": {
    message:
      "The service redeploys with the new command. In-flight requests finish before old instances are replaced.",
    description: "Build & Deploy: command-change confirmation body",
  },
  "services.startCommandConfirmBodyNeverLive": {
    message:
      "The service deploys with the new command. Nothing is serving yet — it goes live when a deploy succeeds.",
    description:
      "Deploy: command change confirm body for a service that has never gone live (w4/548)",
  },
  "services.startCommandSuccess": {
    message: "Start Command updated.",
    description: "Toast after setStartCommand succeeds",
  },
  "services.startCommandError": {
    message: "Couldn't update the Start Command. Please try again.",
    description: "Toast after setStartCommand fails",
  },
  "services.dockerCommandSuccess": {
    message: "Docker Command updated.",
    description:
      "Toast after a Dockerfile or Existing Image service's Docker Command is saved",
  },
  "services.dockerCommandError": {
    message: "Couldn't update the Docker Command. Please try again.",
    description:
      "Toast when saving a Dockerfile or Existing Image service's Docker Command fails",
  },
  "services.buildCommandLabel": {
    message: "Build Command",
    description:
      "Build & Deploy: build-command field label (all service types' settings + the New Service form)",
  },
  "services.buildCommandHint": {
    message:
      "The command that builds your service (e.g., npm run build). Leave blank to use the runtime default.",
    description:
      "Build & Deploy: build-command help text — shown for every service type, so it must not assume static-site output",
  },
  "services.buildCommandConfirmEmpty": {
    message: "Runtime default",
    description:
      "Build & Deploy: empty build-command phrase in confirmation title",
  },
  "services.buildCommandBlank": {
    message: "Cannot be blank",
    description:
      "Build & Deploy: inline error when a non-static service's build command is saved blank (Render's \"Cannot be blank\")",
  },
  "services.buildCommandPlaceholder": {
    message: "npm run build",
    description: "Build & Deploy: build-command input placeholder",
  },
  "services.buildCommandEdit": {
    message: "Edit build command",
    description: "Build & Deploy: accessible build-command edit button label",
  },
  "services.buildCommandConfirmTitle": {
    message: "Change the Build Command to {value}?",
    description: "Build & Deploy: build-command change confirmation title",
  },
  "services.buildCommandConfirmBody": {
    message:
      "Service will redeploy with the new build command. Existing requests will be drained before old instances are replaced.",
    description: "Build & Deploy: build-command change confirmation body",
  },
  "services.buildCommandConfirmBodyNeverLive": {
    message:
      "The service builds and deploys with the new build command. Nothing is serving yet — it goes live when a deploy succeeds.",
    description:
      "Build & Deploy: build-command change confirm body for a service that has never gone live (w4/548)",
  },
  "services.buildCommandConfirmBodyStatic": {
    message:
      "This starts a rebuild with the new build command. Your site keeps serving its current published version until the new build publishes successfully.",
    description:
      "Build & Deploy: static-site build-command change confirmation body (atomic publish, no instances)",
  },
  "services.buildCommandConfirmBodyCron": {
    message:
      "This starts a rebuild with the new build command. Future scheduled runs will use the new build once it succeeds.",
    description:
      "Build & Deploy: cron-job build-command change confirmation body (no long-running instances to drain)",
  },
  "services.staticBuildConfirmBodyNeverLive": {
    message:
      "This starts a build with the change. Your site isn't published yet — it goes live when this build succeeds.",
    description:
      "Build & Deploy: a static site's build-command or root-directory change confirm body when the site has never been published (w4/548)",
  },
  "services.buildCommandSuccess": {
    message: "Build Command updated.",
    description: "Toast after setBuildCommand succeeds",
  },
  "services.buildCommandError": {
    message: "Couldn't update the Build Command. Please try again.",
    description: "Toast after setBuildCommand fails",
  },
  "services.dockerfilePathLabel": {
    message: "Dockerfile Path",
    description: "Build & Deploy: Dockerfile-path field label",
  },
  "services.dockerfilePathHint": {
    message:
      "Path to the Dockerfile, relative to the Root Directory. Leave blank to use Dockerfile.",
    description: "Build & Deploy: Dockerfile-path help text",
  },
  "services.dockerfilePathConfirmEmpty": {
    message: "the default Dockerfile",
    description: "Build & Deploy: empty Dockerfile-path confirmation phrase",
  },
  "services.dockerfilePathPlaceholder": {
    message: "e.g. docker/Dockerfile.prod",
    description: "Build & Deploy: Dockerfile-path input placeholder",
  },
  "services.dockerfilePathEdit": {
    message: "Edit Dockerfile Path",
    description: "Build & Deploy: accessible Dockerfile-path edit label",
  },
  "services.dockerfilePathConfirmTitle": {
    message: "Change Dockerfile Path to {value}?",
    description: "Build & Deploy: Dockerfile-path confirmation title",
  },
  "services.dockerfilePathConfirmBody": {
    message:
      "The service rebuilds from the selected Dockerfile and deploys the resulting image.",
    description: "Build & Deploy: Dockerfile-path confirmation body",
  },
  "services.dockerfilePathSuccess": {
    message: "Dockerfile Path updated.",
    description: "Toast after setDockerfilePath succeeds",
  },
  "services.dockerfilePathError": {
    message: "Couldn't update the Dockerfile Path. Please try again.",
    description: "Toast after setDockerfilePath fails",
  },
  "services.dockerContextLabel": {
    message: "Docker Build Context Directory",
    description: "Build & Deploy: Docker build context field label (w8/m128)",
  },
  "services.dockerContextHint": {
    message:
      "Build context, relative to the Root Directory. Leave blank for the Root Directory.",
    description: "Build & Deploy: Docker build context help text",
  },
  "services.dockerContextConfirmEmpty": {
    message: "the Root Directory",
    description:
      "Build & Deploy: empty Docker build context confirmation phrase",
  },
  "services.dockerContextPlaceholder": {
    message: "e.g. .",
    description: "Build & Deploy: Docker build context input placeholder",
  },
  "services.dockerContextEdit": {
    message: "Edit Docker Build Context Directory",
    description: "Build & Deploy: accessible Docker build context edit label",
  },
  "services.dockerContextConfirmTitle": {
    message: "Change Docker Build Context Directory to {value}?",
    description: "Build & Deploy: Docker build context confirmation title",
  },
  "services.dockerContextConfirmBody": {
    message:
      "The service rebuilds with the new build context and deploys the resulting image.",
    description: "Build & Deploy: Docker build context confirmation body",
  },
  "services.dockerContextSuccess": {
    message: "Docker Build Context Directory updated.",
    description: "Toast after setDockerContext succeeds",
  },
  "services.dockerContextError": {
    message:
      "Couldn't update the Docker Build Context Directory. Please try again.",
    description: "Toast after setDockerContext fails",
  },
  "services.buildFilterLabel": {
    message: "Build Filters",
    description: "Build & Deploy: label for the build-filters editor",
  },
  "services.buildFilterHint": {
    message:
      "Only trigger a deploy when a git push changes matching files. Paths are glob patterns relative to the repository root, even when a root directory is set (e.g. src/**, **/*.md).",
    description: "Build & Deploy: help text for the build-filters editor",
  },
  "services.buildFilterIncludedTitle": {
    message: "Included Paths",
    description: "Build & Deploy: title for the included-paths list",
  },
  "services.buildFilterIncludedHint": {
    message:
      "A push deploys only when a changed file matches one of these, even outside the root directory. Empty means every path under the root directory is included.",
    description: "Build & Deploy: help text for the included-paths list",
  },
  "services.buildFilterIncludedPlaceholder": {
    message: "e.g. src/**",
    description: "Build & Deploy: placeholder for an included-path input",
  },
  "services.buildFilterAddIncluded": {
    message: "Add included path",
    description: "Build & Deploy: add-row button for the included-paths list",
  },
  "services.buildFilterRemoveIncluded": {
    message: "Remove included path",
    description: "Build & Deploy: remove-row label for an included path",
  },
  "services.buildFilterIgnoredTitle": {
    message: "Ignored Paths",
    description: "Build & Deploy: title for the ignored-paths list",
  },
  "services.buildFilterIgnoredHint": {
    message:
      "A changed file matching one of these never triggers a deploy, even if it also matches an included path.",
    description: "Build & Deploy: help text for the ignored-paths list",
  },
  "services.buildFilterIgnoredPlaceholder": {
    message: "e.g. docs/**",
    description: "Build & Deploy: placeholder for an ignored-path input",
  },
  "services.buildFilterAddIgnored": {
    message: "Add ignored path",
    description: "Build & Deploy: add-row button for the ignored-paths list",
  },
  "services.buildFilterRemoveIgnored": {
    message: "Remove ignored path",
    description: "Build & Deploy: remove-row label for an ignored path",
  },
  "services.buildPathTooLong": {
    message: "At most 512 bytes",
    description:
      "Inline error under a Root Directory, Dockerfile Path, Docker Build Context or Build Filter pattern over the server's 512-byte limit; a Chinese character is 3 bytes (w21/045)",
  },
  "services.buildPathControlChar": {
    message: "Must not contain a control character or a tab",
    description:
      "Inline error under a build path or Build Filter pattern with a control character (w21/045)",
  },
  "services.buildPathBackslash": {
    message: "Use / as the path separator, not \\",
    description:
      "Inline error under a build path or Build Filter pattern with a backslash (w21/045)",
  },
  "services.buildPathAbsolute": {
    message: "Must be relative to the repository, not start with /",
    description:
      "Inline error under a build path or Build Filter pattern that starts with / (w21/045)",
  },
  "services.buildPathDotDot": {
    message: "Must stay inside the repository: no .. segment",
    description:
      "Inline error under a build path or Build Filter pattern with a .. segment (w21/045)",
  },
  "services.buildPathEmptySegment": {
    message: "Must not have an empty segment: no // and no trailing /",
    description:
      "Inline error under a Dockerfile Path or Docker Build Context with an empty path segment; the Root Directory normalizes these away (w21/045)",
  },
  "services.buildFilterUnclosedClass": {
    message: "A [ is never closed by a ]",
    description:
      "Inline error under a Build Filter glob with an unclosed character class (w21/045)",
  },
  "services.healthCheckPathSlash": {
    message: "Must start with /, or be empty for a port-only check",
    description:
      "Inline error under a Health Check Path that does not start with / (w21/045)",
  },
  "services.buildFilterSave": {
    message: "Save Build Filters",
    description: "Build & Deploy: save button for the build-filters editor",
  },
  "services.buildFilterSuccess": {
    message: "Build Filters updated.",
    description: "Toast after setBuildFilter succeeds",
  },
  "services.buildFilterError": {
    message: "Couldn't update the Build Filters. Please try again.",
    description: "Toast after setBuildFilter fails",
  },
  "services.preDeployLabel": {
    message: "Pre-Deploy Command",
    description: "Build & Deploy: label for the pre-deploy command field",
  },
  "services.preDeployHint": {
    message:
      "Runs once against the new image before it serves traffic (e.g. a database migration). A non-zero exit fails the deploy and keeps the previous version live.",
    description: "Build & Deploy: help text for the pre-deploy command field",
  },
  "services.preDeployPaidOnly": {
    message: "Pre-Deploy Command is available for paid instances only.",
    description:
      "Tooltip on the lock of a Free service's Pre-Deploy Command field, and the create form's note under it (Render's words; paid web services, private services and background workers, w8/m131, w1/m1126)",
  },
  "services.preDeployPlaceholder": {
    message: "e.g. npm run migrate",
    description: "Build & Deploy: placeholder for the pre-deploy command input",
  },
  "services.preDeployEdit": {
    message: "Edit Pre-Deploy Command",
    description:
      "Build & Deploy: accessible label for the pre-deploy edit-pencil button",
  },
  "services.healthCheckPathConfirmTitle": {
    message: "Change the Health Check Path to {value}?",
    description:
      "Settings: Health Check Path change confirmation title (w4/616)",
  },
  "services.healthCheckPathConfirmEmpty": {
    message: "a TCP check",
    description:
      "Settings: empty Health Check Path phrase in its confirmation title",
  },
  "services.maxShutdownDelayConfirmTitle": {
    message: "Change the Max shutdown delay to {value} seconds?",
    description:
      "Settings: Max shutdown delay change confirmation title (w4/616)",
  },
  "services.preDeployConfirmTitle": {
    message: "Change the Pre-Deploy Command to {value}?",
    description:
      "Settings: Pre-Deploy Command change confirmation title (w4/616)",
  },
  "services.preDeployConfirmEmpty": {
    message: "no Pre-Deploy Command",
    description:
      "Settings: empty Pre-Deploy Command phrase in its confirmation title",
  },
  "services.settingRedeployConfirmBody": {
    message:
      "The service redeploys with the new setting. In-flight requests finish before old instances are replaced.",
    description:
      "Settings: confirmation body for a setting whose save starts a deploy (w4/616)",
  },
  "services.settingRedeployConfirmBodyNeverLive": {
    message:
      "The service deploys with the new setting. Nothing is serving yet — it goes live when a deploy succeeds.",
    description:
      "Settings: deploying-setting confirmation body for a service that has never gone live (w4/616)",
  },
  "services.preDeployConfirmBody": {
    message:
      "The service redeploys, and the new command runs before the new release goes live. In-flight requests finish before old instances are replaced.",
    description:
      "Settings: Pre-Deploy Command change confirmation body (w4/616)",
  },
  "services.preDeployConfirmBodyNeverLive": {
    message:
      "The service deploys, and the new command runs before the release goes live. Nothing is serving yet — it goes live when a deploy succeeds.",
    description:
      "Settings: Pre-Deploy Command confirmation body for a service that has never gone live (w4/616)",
  },
  "services.preDeploySuccess": {
    message: "Pre-Deploy Command updated. A new deploy has started.",
    description: "Toast after setPreDeployCommand succeeds",
  },
  "services.preDeployError": {
    message: "Couldn't update the Pre-Deploy Command. Please try again.",
    description: "Toast after setPreDeployCommand fails",
  },
  "services.autoDeployLabel": {
    message: "Auto-Deploy",
    description: "Build & Deploy: label for the auto-deploy toggle",
  },
  "services.autoDeployOnCommit": {
    message: "On Commit",
    description:
      "Auto-Deploy select option: redeploy on every matching git push (Render's autoDeployTrigger 'commit', w5/m53)",
  },
  "services.autoDeployAfterChecks": {
    message: "After CI Checks Pass",
    description:
      "Auto-Deploy select option: redeploy a pushed commit once all its GitHub checks pass (Render's autoDeployTrigger 'checksPass', w1/m181)",
  },
  "services.autoDeployOn": {
    message: "On",
    description:
      "Auto-Deploy select option for a Build-Source-linked service: deploy whenever a new build of the Build Source succeeds",
  },
  "services.autoDeployOff": {
    message: "Off",
    description:
      "Auto-Deploy select option: never redeploy on push (Render's autoDeployTrigger 'off')",
  },
  "services.autoDeployEdit": {
    message: "Edit Auto-Deploy",
    description:
      "Accessible label for the Auto-Deploy select's edit-pencil button",
  },
  "services.autoDeployViaGitHub": {
    message:
      "A push to the tracked branch redeploys automatically via the GitHub app.",
    description:
      "Build & Deploy: source indicator when the connected GitHub App installation grants THIS repo (pushDeliveryMethod github_app)",
  },
  "services.autoDeployViaWebhook": {
    message:
      "A push redeploys only if the repo's manual git webhook is configured with this install's BEX_WEBHOOK_SECRET.",
    description:
      "Build & Deploy: source indicator when the GitHub App cannot deliver a push for this repo — no connection, another git host, or a repo the installation does not grant (pushDeliveryMethod manual_webhook)",
  },
  "services.autoDeployUnavailable": {
    message:
      "Auto-deploy can't run for this repo: GitHub doesn't send bex its pushes. Connect the repo through the GitHub app, or trigger deploys with the Deploy Hook.",
    description:
      "Build & Deploy: source indicator when no push can reach bex for this repo — the GitHub App does not cover it and this install rejects the shared manual webhook key (pushDeliveryMethod unavailable, w4/483)",
  },
  "services.autoDeployDeliveryUnknown": {
    message:
      "Checking how a push to the tracked branch reaches bex… If this persists, GitHub is unreachable and the delivery method can't be confirmed.",
    description:
      "Build & Deploy: source indicator while the per-repo push-delivery check is loading or returned unknown (GitHub unreachable) — states the uncertainty instead of naming a mechanism (w6/m99)",
  },
  "services.autoDeployOnSuccess": {
    message: "Auto-Deploy turned on.",
    description: "Toast after enabling auto-deploy",
  },
  "services.autoDeployChecksSuccess": {
    message: "Auto-Deploy now waits for CI checks to pass.",
    description: "Toast after choosing After CI Checks Pass",
  },
  "services.autoDeployOffSuccess": {
    message: "Auto-Deploy turned off.",
    description: "Toast after disabling auto-deploy",
  },
  "services.autoDeployError": {
    message: "Couldn't change Auto-Deploy. Please try again.",
    description: "Toast after setAutoDeploy fails",
  },
  "services.deployHookTitle": {
    message: "Deploy Hook",
    description: "Settings tab: secret Deploy Hook section title",
  },
  "services.deployHookDescription": {
    message: "Trigger a deploy from CI with a single secret URL.",
    description: "Settings tab: Deploy Hook section description",
  },
  "services.deployHookURLLabel": {
    message: "Deploy Hook URL",
    description: "Accessible label for the secret Deploy Hook URL field",
  },
  "services.deployHookReveal": {
    message: "Reveal Deploy Hook URL",
    description: "Accessible label for the reveal-secret button",
  },
  "services.deployHookHide": {
    message: "Hide Deploy Hook URL",
    description: "Accessible label for the hide-secret button",
  },
  "services.deployHookCopy": {
    message: "Copy Deploy Hook URL",
    description: "Accessible label for the Deploy Hook copy button",
  },
  "services.deployHookCopied": {
    message: "Deploy Hook URL copied.",
    description: "Toast after copying the Deploy Hook URL",
  },
  "services.deployHookCopyError": {
    message: "Couldn't copy the Deploy Hook URL.",
    description: "Toast after Deploy Hook URL clipboard failure",
  },
  "services.deployHookSecretHint": {
    message:
      "Keep this URL secret. Anyone who has it can deploy this service without an API key.",
    description: "Security warning below the Deploy Hook URL",
  },
  "services.deployHookRegenerate": {
    message: "Regenerate Hook",
    description: "Deploy Hook rotation button",
  },
  "services.deployHookRegenerateTitle": {
    message: "Regenerate the Deploy Hook?",
    description: "Deploy Hook rotation confirmation title",
  },
  "services.deployHookRegenerateWarning": {
    message:
      "The current URL will stop working immediately. Update every CI system, cron job, and integration that uses it.",
    description: "Deploy Hook rotation confirmation warning",
  },
  "services.deployHookCancel": {
    message: "Cancel",
    description: "Deploy Hook rotation confirmation cancel button",
  },
  "services.deployHookRegenerateConfirm": {
    message: "Regenerate",
    description: "Deploy Hook rotation confirmation action",
  },
  "services.deployHookRegenerated": {
    message: "Deploy Hook regenerated. The old URL no longer works.",
    description: "Toast after successful Deploy Hook rotation",
  },
  "services.deployHookRegenerateError": {
    message: "Couldn't regenerate the Deploy Hook. Please try again.",
    description: "Toast after Deploy Hook rotation fails",
  },
  "services.deployHookLoadError": {
    message: "Couldn't load the Deploy Hook URL.",
    description: "Deploy Hook section query error",
  },
  "services.colType": {
    message: "Type",
    description: "Services table column header (service type)",
  },
  "services.typeWeb": {
    message: "Web Service",
    description: "Service-type badge: an HTTP service exposed at a URL",
  },
  "services.typePrivate": {
    message: "Private Service",
    description:
      "Service-type badge: an HTTP service reachable only in-cluster",
  },
  "services.typeWorker": {
    message: "Background Worker",
    description: "Service-type badge: runs with no HTTP port/URL",
  },
  "services.typeCron": {
    message: "Cron Job",
    description: "Service-type badge: runs a command on a schedule",
  },
  "services.typeStatic": {
    message: "Static Site",
    description:
      "Service-type badge: built output served from the object-store origin",
  },
  "services.staticTitle": {
    message: "Static Site",
    description:
      "Settings section title for a static site's publish dir + edge rules",
  },
  "services.staticDescription": {
    message:
      "The published output directory and the edge rules applied when serving it.",
    description: "Static Site settings section description",
  },
  "services.staticEdgeRulesHint": {
    message: "Redirects/rewrites and response headers have their own pages:",
    description:
      "Settings hint pointing at the dedicated Redirects/Rewrites + Headers pages",
  },
  "services.staticCancel": {
    message: "Cancel",
    description: "Cancel an inline edit",
  },
  "services.publishPathEscapes": {
    message:
      "This path leaves the repository. A publish directory is resolved from the Root Directory, so remove the .. segments.",
    description:
      "Inline error under a repo-backed static site's publish directory whose .. segments leave the checkout (w21/050)",
  },
  "services.publishPathControlChar": {
    message: "Must not contain a control character or a line break",
    description:
      "Inline error under a static site's publish directory with a control character (w21/050)",
  },
  "services.publishPathLabel": {
    message: "Publish directory",
    description: "Label for a static site's publishPath",
  },
  "services.publishPathPlaceholder": {
    message: "dist",
    description: "Placeholder for the publish directory input",
  },
  "services.publishPathEdit": {
    message: "Edit publish directory",
    description:
      "Accessible label for the publish-directory edit-pencil button",
  },
  "services.publishPathHint": {
    message:
      "The built output directory served as the site root (e.g. dist, build, public). Changing it republishes the site.",
    description: "Help text under the publish directory field",
  },
  "services.publishPathSaved": {
    message: "Publish directory updated",
    description: "Toast after saving a static site's publishPath",
  },
  "services.publishPathRepublishNote": {
    message: "The site will republish shortly.",
    description: "Toast description after changing publishPath",
  },
  "services.publishPathError": {
    message: "Couldn't update the publish directory",
    description: "Error toast for a failed publishPath change",
  },
  "services.routesTitle": {
    message: "Redirects & rewrites",
    description: "Title for the static-site routes editor",
  },
  "services.routesHint": {
    message:
      "Matched in order, first match wins. A redirect returns 301; a rewrite serves another path (an SPA fallback rewrites /* to /index.html). A :name segment captures one path segment, e.g. /blog/posts/:postid → /blog/:postid.",
    description: "Help text for the routes editor",
  },
  "services.routeAdd": { message: "Add rule", description: "Add a route rule" },
  "services.routeType": {
    message: "Action",
    description: "Route action column (Redirect or Rewrite)",
  },
  "services.routeSource": {
    message: "Source",
    description: "Route source-path column",
  },
  "services.routeDestination": {
    message: "Destination",
    description: "Route destination-path column",
  },
  "services.routeRewrite": {
    message: "Rewrite",
    description: "Route type: rewrite",
  },
  "services.routeRedirect": {
    message: "Redirect",
    description: "Route type: redirect",
  },
  "services.routeTypeAria": {
    message: "Rule {n} action",
    description:
      "A route rule's action select (aria-label), named by its row as Remove rule {n} is (w4/541)",
  },
  "services.routeSourceAria": {
    message: "Rule {n} source",
    description:
      "A route rule's source field (aria-label), named by its row (w4/541)",
  },
  "services.routeDestinationAria": {
    message: "Rule {n} destination",
    description:
      "A route rule's destination field (aria-label), named by its row (w4/541)",
  },
  "services.routeMoveUp": {
    message: "Move rule {n} up",
    description: "Move a route rule higher in priority order (aria-label)",
  },
  "services.routeMoveDown": {
    message: "Move rule {n} down",
    description: "Move a route rule lower in priority order (aria-label)",
  },
  "services.routeRemove": {
    message: "Remove rule {n}",
    description: "Remove a route rule (aria-label)",
  },
  "services.routesLimitReached": {
    message: "Maximum of {max} rules reached.",
    description:
      "Helper note shown when the static-site routes editor reaches the 100-rule limit",
  },
  "services.routesLimitExceeded": {
    message: "At most {max} rules are allowed. Remove extra rules to save.",
    description:
      "Inline error blocking Save when a static-site routes draft exceeds the 100-rule limit",
  },
  "services.routesSave": {
    message: "Save routes",
    description: "Save the routes list",
  },
  "services.staticRuleRequired": {
    message: "Required",
    description: "Inline error under an empty static-site rule field (w4/145)",
  },
  "services.staticRulePathSlash": {
    message: "Must be a path starting with /",
    description:
      "Inline error under a static-site rule path that doesn't start with / (w4/145)",
  },
  "services.staticRuleExternalHost": {
    message:
      "Use a plain http(s) URL with a fixed host, e.g. https://example.org/new",
    description:
      "Inline error under a redirect destination that is an absolute URL without a literal host (w8/162)",
  },
  "services.staticRuleRewritePublicHost": {
    message:
      "Must be a publicly accessible host, not a private, loopback, link-local, or internal address",
    description:
      "Inline error under an external rewrite destination targeting a non-public or cluster-internal host (ADR103 #4)",
  },
  "services.staticRuleLocalPath": {
    message: "Must be a path on this site, not //host",
    description:
      "Inline error under a redirect/rewrite destination that is a network-path reference (w4/145)",
  },
  "services.staticRuleDestinationPathOrUrl": {
    message: "Must be a path or an http(s) URL",
    description:
      "Inline error under a redirect/rewrite destination whose first segment reads as a scheme other than http(s), such as javascript: (w33/007)",
  },
  "services.staticRuleFixRows": {
    message: "Fix the marked rows to save.",
    description:
      "Note beside a disabled Save while a static-site rule row is invalid (w4/145)",
  },
  "services.staticRuleEmptyRow": {
    message: "Fill in or remove the empty row to save.",
    description:
      "Note beside a disabled Save while a static-site rule row is still completely empty (w4/145)",
  },
  "services.staticRuleRow": {
    message: "Row {row}:",
    description:
      "Prefix naming the 1-based rule row in a server refusal, replacing its zero-based wire index (w4/145)",
  },
  "services.staticRulePathTooLong": {
    message: "At most 2048 bytes",
    description:
      "Inline error under an over-long static-site rule path; the server counts UTF-8 bytes, so a Chinese character is 3 (w4/402, w21/043)",
  },
  "services.staticRuleSourceRepeatsPlaceholder": {
    message: "Each :name can appear only once in the source",
    description:
      "Inline error under a redirect/rewrite source that declares the same :name placeholder twice (w21/043)",
  },
  "services.staticRuleUndeclaredPlaceholder": {
    message: "Uses a :name the source does not declare",
    description:
      "Inline error under a redirect/rewrite destination whose :name placeholder (other than :splat) the source never declares (w21/043)",
  },
  "services.staticRuleHeaderNameTooLong": {
    message: "At most 256 characters",
    description: "Inline error under an over-long header name (w4/402)",
  },
  "services.staticRuleHeaderNameInvalid": {
    message: "Not a valid HTTP header name",
    description:
      "Inline error under a header name with characters a header name can't hold (w4/402)",
  },
  "services.staticRuleHeaderNameReserved": {
    message: "This header is set by the server and can't be overridden",
    description:
      "Inline error under a reserved header name such as Content-Length (w4/402)",
  },
  "services.staticRuleHeaderValueTooLong": {
    message: "At most 4096 bytes",
    description: "Inline error under an over-long header value (w4/402)",
  },
  "services.staticRuleHeaderValueInvalid": {
    message: "Contains a character a header value can't hold",
    description:
      "Inline error under a header value with a control character (w4/402)",
  },
  "services.staticRuleCookieDomain": {
    message: "Set-Cookie can't set a Domain on shared hosting",
    description:
      "Inline error under a Set-Cookie value carrying a Domain attribute (w4/402)",
  },
  "services.staticRoutesSaved": {
    message: "Routes updated",
    description: "Toast after saving routes",
  },
  "services.staticRoutesError": {
    message: "Couldn't update the routes",
    description: "Error toast for a failed routes save",
  },
  "services.headersTitle": {
    message: "Response headers",
    description: "Title for the static-site custom-headers editor",
  },
  "services.headersHint": {
    message:
      "Custom response headers added to responses whose path matches. Body-framing and connection headers such as Content-Length are set by the server and can't be overridden. Set Content-Encoding only on files that are actually stored compressed.",
    description: "Help text for the headers editor",
  },
  "services.headerAdd": {
    message: "Add header",
    description: "Add a custom header",
  },
  "services.headerPath": { message: "Path", description: "Header path column" },
  "services.headerName": { message: "Name", description: "Header name column" },
  "services.headerValue": {
    message: "Value",
    description: "Header value column",
  },
  "services.headerPathAria": {
    message: "Header {n} path",
    description:
      "A header rule's path field (aria-label), named by its row as Remove header {n} is (w4/541)",
  },
  "services.headerNameAria": {
    message: "Header {n} name",
    description:
      "A header rule's name field (aria-label), named by its row (w4/541)",
  },
  "services.headerValueAria": {
    message: "Header {n} value",
    description:
      "A header rule's value field (aria-label), named by its row (w4/541)",
  },
  "services.headerRemove": {
    message: "Remove header {n}",
    description: "Remove a header (aria-label)",
  },
  "services.headersLimitReached": {
    message: "Maximum of {max} headers reached.",
    description:
      "Helper note shown when the static-site headers editor reaches the 100-header limit",
  },
  "services.headersLimitExceeded": {
    message: "At most {max} headers are allowed. Remove extra headers to save.",
    description:
      "Inline error blocking Save when a static-site headers draft exceeds the 100-header limit",
  },
  "services.headersSave": {
    message: "Save headers",
    description: "Save the headers list",
  },
  "services.staticHeadersSaved": {
    message: "Headers updated",
    description: "Toast after saving headers",
  },
  "services.staticHeadersError": {
    message: "Couldn't update the headers",
    description: "Error toast for a failed headers save",
  },
  "services.typeUnknown": {
    message: "Service",
    description: "Service-type badge fallback for an unrecognized type",
  },
  "services.cronRunColDuration": {
    message: "Duration",
    description:
      "Cron Runs page: the Duration column's header, and a row's duration for assistive tech (Render's DURATION, w3/m556)",
  },
  "services.cronRunStatusSucceeded": {
    message: "Run succeeded",
    description:
      "Cron Runs page: a successful run's status, in its icon's tooltip (Render's text, w3/m556)",
  },
  "services.cronRunStatusFailed": {
    message: "Run failed",
    description:
      "Cron Runs page: a failed run's status, in its icon's tooltip (Render's text, w3/m556)",
  },
  "services.cronRunStatusCanceled": {
    message: "Canceled",
    description:
      "Cron Runs page: a canceled run's status in its icon's tooltip, and its line when no one is named as canceling it (Render's text, w3/m556)",
  },
  "services.cronRunStatusInProgress": {
    message: "In progress",
    description:
      "Cron Runs page: the status of a run that has not ended, started or not, in its icon's tooltip (Render's text, w3/m556)",
  },
  "services.cronRunStatusLastSuccessful": {
    message: "Last successful run",
    description:
      "Cron Runs page: the newest successful run's status, in its icon's tooltip (Render's text, w3/m556)",
  },
  "services.cronRunCancel": {
    message: "Cancel",
    description:
      "Cron Runs page: a run in progress's Cancel button, which cancels it at once (Render's text, w3/m556)",
  },
  "services.cronRunCancelError": {
    message: "Couldn't cancel the cron run.",
    description: "Toast after cron run cancellation fails",
  },
  "services.cronTriggerRun": {
    message: "Trigger Run",
    description: "Button that fires an immediate cron run (Render parity)",
  },
  "services.cronTriggerError": {
    message: "Couldn't trigger a run. Try again in a moment.",
    description:
      "Toast, kept until dismissed, when Trigger Run fails and the server gave no message (Render's text, w3/m555)",
  },
  "services.cronTriggerForbidden": {
    message: "You don't have permission to run this cron job.",
    description:
      "Toast, kept until dismissed, when Trigger Run is refused for permission (Render's text, w3/m555)",
  },
  "services.cronTriggerNoBuild": {
    message: "No successful build detected. View {deploys}.",
    description:
      "Tooltip of a disabled Trigger Run on a repo-backed cron job whose build never succeeded; {deploys} is a link to its Deploys page, named by services.navDeploys (Render's text, w3/m555)",
  },
  "services.cronTriggerSuspended": {
    message: "Resume this cron job to trigger a run.",
    description:
      "Tooltip of a disabled Trigger Run while the cron job is suspended, shown in the Runs page's empty states (Render's text, w3/m556)",
  },
  "services.cronRunsLoadMore": {
    message: "Load more",
    description: "Cron run history pagination button",
  },
  "services.cronRunsLoadingMore": {
    message: "Loading…",
    description: "Cron run history pagination busy label",
  },
  "services.cronRunsLoadError": {
    message: "Couldn't load cron runs.",
    description: "Cron run history read error",
  },
  "services.cronRunsLoadFailed": {
    message:
      "We're sorry. We weren't able to load runs for this cron job. Refresh and try again?",
    description:
      "Cron Runs page: the warning shown in place of the list when the runs could not be read (Render's text, w3/m556)",
  },
  "services.cronRunsSearchPlaceholder": {
    message: "Search cron job runs",
    description:
      "Cron Runs page: the search field's placeholder and name (Render's text, w3/m556)",
  },
  "services.cronRunsSearchClear": {
    message: "Clear search",
    description:
      "Cron Runs page: the search field's clear button, for assistive tech (w3/m556)",
  },
  "services.cronRunsColRun": {
    message: "Run",
    description:
      "Cron Runs page: the list's first column header, before the count (Render's RUN, w3/m556)",
  },
  "services.cronRunsColTrigger": {
    message: "Trigger",
    description:
      "Cron Runs page: the Trigger column's header, and a row's trigger for assistive tech (Render's TRIGGER, w3/m556)",
  },
  "services.cronRunTitle": {
    message: "Cron job run",
    description: "Cron Runs page: a run row's title (Render's text, w3/m556)",
  },
  "services.cronRunStartedAgo": {
    message: "Run {timestamp}",
    description:
      'Cron Runs page: when a run started, under its title; {timestamp} is elapsed text like "2 hours ago" (Render\'s "Run 21h ago", w3/m556)',
  },
  "services.cronRunBy": {
    message: "by {user}",
    description:
      'Cron Runs page: after when a run started, the email of the user who triggered it (Render\'s "by <user>", w3/m556)',
  },
  "services.cronRunByYou": {
    message: "by you",
    description:
      'Cron Runs page: after when a run started, when the viewer triggered it (Render\'s "by you", w3/m556)',
  },
  "services.cronRunCanceledBy": {
    message: "Canceled by {user}",
    description:
      "Cron Runs page: a canceled run's line naming the email of the user who canceled it (Render's text, w3/m556)",
  },
  "services.cronRunCanceledByYou": {
    message: "Canceled by you",
    description:
      "Cron Runs page: a canceled run's line when the viewer canceled it (Render's \"Canceled by you\", w3/m556)",
  },
  "services.cronRunTriggerScheduled": {
    message: "Scheduled",
    description:
      "Cron Runs page: the trigger of a run the schedule started (Render's text, w3/m556)",
  },
  "services.cronRunTriggerManual": {
    message: "Manual",
    description:
      "Cron Runs page: the trigger of a run a user started (Render's text, w3/m556)",
  },
  "services.cronRunsNoMatchTitle": {
    message: "No matching results",
    description:
      "Cron Runs page: title when the search matches none of the loaded runs (Render's text, w3/m556)",
  },
  "services.cronRunsNoMatchBody": {
    message:
      "Not finding what you're looking for? Try adjusting your search and checking for typos.",
    description:
      "Cron Runs page: body when the search matches none of the loaded runs (Render's text, w3/m556)",
  },
  "services.cronRunsResetSearch": {
    message: "Reset search",
    description:
      "Cron Runs page: the button that clears a search that matched nothing (Render's text, w3/m556)",
  },
  "services.cronRunsEmptyRecentTitle": {
    message: "This cron job hasn't run in the last 90 days.",
    description:
      "Cron Runs page: title when a cron job whose build succeeded lists no runs (Render's text, w3/m556)",
  },
  "services.cronRunsEmptyRecentBody": {
    message:
      "You can trigger a run manually, or wait for the next scheduled run.",
    description:
      "Cron Runs page: body when a cron job whose build succeeded lists no runs, above Trigger Run (Render's text, w3/m556)",
  },
  "services.cronRunsEmptyNeverTitle": {
    message: "This cron job hasn't run yet.",
    description:
      "Cron Runs page: title when a cron job whose build never succeeded has no runs (Render's text, w3/m556)",
  },
  "services.cronRunsEmptyNeverBody": {
    message:
      "It will run once its first build finishes, or you can trigger a run manually.",
    description:
      "Cron Runs page: body when a cron job whose build never succeeded has no runs, above Trigger Run (Render's text, w3/m556)",
  },
  "services.cronRunsCount_one": {
    message: "{count} run",
    description:
      "Cron Runs page: the list's count, for assistive tech, beside RUN (Render's \"30 runs\", w3/m556)",
  },
  "services.cronRunsCount_other": {
    message: "{count} runs",
    description:
      "Cron Runs page: the list's count, for assistive tech, beside RUN (Render's \"30 runs\", w3/m556)",
  },
  "services.suspendCardDescription": {
    message:
      "Suspending your service will shut it down and stop it from serving traffic. Its URL and certificates are kept, and you can resume it at any time.",
    description:
      "Settings tab suspend section description, for the types served at a public host",
  },
  "services.suspendCardDescriptionNoUrl": {
    message:
      "Suspending your service will shut it down and stop it from running. You can resume it at any time.",
    description:
      "Settings tab suspend section description, for private services and background workers — neither has a public URL or certificates to keep",
  },
  "services.resumeCardDescription": {
    message:
      "Resuming your service will bring it back online and start serving traffic again.",
    description: "Settings tab resume section description",
  },
  "services.resumeCardDescriptionCrashLoop": {
    message:
      "We suspended this service because it repeatedly failed to start and become healthy over 24 hours. This is often caused by a configuration error, a bug in the application code, or an undersized compute plan. Fix the cause, then resume it to bring it back online.",
    description:
      "Settings tab resume section description for a service the platform suspended for a crash loop (stuck_crashlooping)",
  },
  "services.resumeCardDescriptionCron": {
    message: "Resuming this cron job resumes scheduled runs.",
    description: "Settings tab resume section description for a cron job",
  },
  "services.deleteOrSuspendTitle": {
    message: "Delete or suspend",
    description:
      "Settings tab: the last section's title, Render's \"Delete or suspend\": the delete row, then the suspend or resume row (w1/m1125)",
  },
  "services.dangerZoneDescription": {
    message:
      "Deleting a service permanently removes it, its deployment, and its URL. This can't be undone.",
    description:
      "Settings tab delete section description, for the types served at a public host",
  },
  "services.dangerZoneDescriptionNoUrl": {
    message:
      "Deleting a service permanently removes it and its deployment. This can't be undone.",
    description:
      "Settings tab delete section description, for private services, background workers and cron jobs — none of which have a URL to remove",
  },
  "services.deleteButton": {
    message: "Delete Service",
    description: "Danger-zone button that opens the delete-confirm dialog",
  },
  "services.deleteConfirmTitle": {
    message: "Delete {name}?",
    description: "Delete-confirm dialog title",
  },
  "services.deleteConfirmBody": {
    message:
      "This action cannot be undone. Are you sure you want to delete this {type}?",
    description:
      "Delete-confirm dialog body ({type} = lowercase Render type words, e.g. 'web service')",
  },
  "services.deleteConfirmPrompt": {
    message: "Type {phrase} below to confirm.",
    description:
      "Body prompt naming Render's exact 'sudo delete <type> <name>' phrase (rendered bold by SudoCommandField)",
  },
  "services.deleteCancel": {
    message: "Cancel",
    description: "Delete-confirm dialog cancel button",
  },
  "services.deleteConfirm": {
    message: "Delete Service",
    description:
      "Delete-confirm dialog submit button (armed once the name matches)",
  },
  "services.deleteSuccess": {
    message: "Deleted {name}",
    description: "Toast on a successful service delete",
  },
  "services.deleteError": {
    message: "Couldn't delete {name}",
    description: "Toast on a failed service delete",
  },
  "services.newServiceButton": {
    message: "New Service",
    description:
      "Button on the services list page that opens the create wizard",
  },
  "services.createTitle": {
    message: "New Service",
    description: "Create-wizard page title",
  },
  "services.createWebTitle": {
    message: "New Web Service",
    description:
      "Create-wizard page title when the web_service type is selected",
  },
  "services.createWebDescription": {
    message: "Deploy a web service from a Git repo or Docker image.",
    description:
      "Create-wizard page subtitle when the web_service type is selected",
  },
  "services.createPrivateTitle": {
    message: "New Private Service",
    description:
      "Create-wizard page title when the private_service type is selected",
  },
  "services.createPrivateDescription": {
    message: "Deploy a private service from a Git repo or Docker image.",
    description:
      "Create-wizard page subtitle when the private_service type is selected",
  },
  "services.createWorkerTitle": {
    message: "New Background Worker",
    description:
      "Create-wizard page title when the background_worker type is selected",
  },
  "services.createWorkerDescription": {
    message: "Deploy a background worker from a Git repo or Docker image.",
    description:
      "Create-wizard page subtitle when the background_worker type is selected",
  },
  "services.createStaticTitle": {
    message: "New Static Site",
    description:
      "Create-wizard page title when the static_site type is selected",
  },
  "services.createStaticDescription": {
    message: "Build and deploy a static site from a Git repo.",
    description:
      "Create-wizard page subtitle when the static_site type is selected",
  },
  "services.createCronTitle": {
    message: "New Cron Job",
    description: "Create-wizard page title when the cron_job type is selected",
  },
  "services.createCronDescription": {
    message: "Run a command on a recurring schedule.",
    description:
      "Create-wizard page subtitle when the cron_job type is selected",
  },
  "services.createSourceTitle": {
    message: "Source Code",
    description: "Create-wizard source-picker section label",
  },
  "services.createTabGitHub": {
    message: "GitHub",
    description: "Create-wizard source-tab label for connected GitHub repos",
  },
  "services.createTabPublicGit": {
    message: "Public Git URL",
    description: "Create-wizard source-tab label for a public git URL",
  },
  "services.createTabImage": {
    message: "Existing Image",
    description: "Create-wizard source-tab label for a pre-built Docker image",
  },
  "services.createRepoSearchShort": {
    message: "Search…",
    description:
      "Repository search placeholder where the field is narrow (a phone); the field keeps its full accessible name",
  },
  "services.createRepoCurrent": {
    message: "Current",
    description:
      "Update Source repository list: tag on the repository the service uses now, shown once another one is chosen",
  },
  "services.createRepoSearchPlaceholder": {
    message: "Search repositories…",
    description: "Create-wizard GitHub tab repo-search input placeholder",
  },
  "services.createRepoPrivateBadge": {
    message: "Private",
    description: "Badge on a private GitHub repo row in the repo picker",
  },
  "services.createRepoEmpty": {
    message: "No repositories found.",
    description:
      "Create-wizard GitHub tab empty state (no repos in the installation)",
  },
  "services.createRepoNoMatch": {
    message: "No repositories match your search.",
    description:
      "Create-wizard GitHub tab empty state when the search filter returns nothing",
  },
  "services.createRepoEmptyHint": {
    message:
      "Give bex access to a repository on GitHub, or connect another account.",
    description:
      "Source picker GitHub tab, under the empty state: what to do when the connected accounts grant no repository. Credentials is the menu beside the search field",
  },
  "services.createRepoLoadError": {
    message: "Couldn't load your repositories.",
    description:
      "Source picker GitHub tab: the repository list could not be read, shown with a Try again button. Not the same as having no repositories",
  },
  "services.createRepoListLabel": {
    message: "Repositories",
    description:
      "Accessible name of the repository list in the source picker's GitHub tab",
  },
  "services.createRepoClearSearch": {
    message: "Clear search",
    description:
      "Source picker GitHub tab: button under the no-match message that empties the repository search field",
  },
  "services.sourceNoChangesDeploy": {
    message: "No changes to deploy.",
    description:
      "Update Source dialog footer, beside a disabled Deploy button (the GitHub, Public Git and Build source tabs): the dialog still shows the service's current source and build settings, so there is nothing to deploy",
  },
  "services.sourceNoChangesConnect": {
    message: "No changes to connect.",
    description:
      "Update Source dialog footer, beside a disabled Connect button (the Existing Image tab): the dialog still shows the image and registry credential the service already runs, so there is nothing to connect",
  },
  "services.sourceSelectRepo": {
    message: "Select a repository.",
    description:
      "Update Source dialog footer: why Deploy is disabled on the GitHub tab before a repository is picked",
  },
  "services.sourceSelectBuildSource": {
    message: "Select a build source.",
    description:
      "Update Source dialog footer: why Deploy is disabled on the Build source tab before one is picked",
  },
  "services.sourceEnterRepoUrl": {
    message: "Enter a repository URL.",
    description:
      "Update Source dialog footer: why Deploy is disabled on the Public Git URL tab while the URL field is empty",
  },
  "services.sourceEnterImage": {
    message: "Enter an image.",
    description:
      "Update Source dialog footer: why Connect is disabled on the Existing Image tab while the image field is empty",
  },
  "services.createRepoOpenCredentials": {
    message: "Open Credentials",
    description:
      "Source picker GitHub tab: button under the empty repository list that opens the Credentials menu beside the search field",
  },
  "services.sourcePending": {
    message: "New source: {source}",
    description:
      "Update Source dialog footer: names what the primary button (Deploy, or Connect on the Existing Image tab) will deploy. {source} is a repository and branch, an image, or a build source's name",
  },
  "services.sourceBranchLocked": {
    message: "Available once you choose a repository.",
    description:
      "Update Source dialog: helper under the disabled Branch field before a repository is picked or a valid URL entered",
  },
  "services.sourceNoBuildSources": {
    message: "No build source to select.",
    description:
      "Update Source dialog footer: why Deploy is disabled on the Build source tab when the workspace has no build sources",
  },
  "services.sourceFixField": {
    message: "Complete the fields above to continue.",
    description:
      "Update Source dialog footer: why the primary button (Deploy, or Connect on the Existing Image tab) is disabled while a field is malformed (its own message is under it) or a required one is empty",
  },
  "services.createRepoNoMatchHint": {
    message:
      "Not listed? Give bex access to it on GitHub, or connect another account.",
    description:
      "Source picker GitHub tab, under the no-match message: the usual cause is a repository the connected accounts do not grant. Shown with Clear search and Open Credentials buttons",
  },
  "services.sourceBranchLockedUrl": {
    message: "Available once you enter a repository URL.",
    description:
      "Update Source dialog, Public Git URL tab: helper under the disabled Branch field before a valid URL is entered",
  },
  "services.createGitConnectPromptTitle": {
    message: "Connect GitHub",
    description:
      "Create-wizard GitHub tab connect-prompt heading (no GitHub connection yet)",
  },
  "services.createGitConnectPromptBody": {
    message:
      "Connect your GitHub account to deploy from private or public repositories.",
    description:
      "Create-wizard GitHub tab connect-prompt body (no GitHub connection yet)",
  },
  "services.createPublicUrlLabel": {
    message: "Repository URL",
    description: "Create-wizard Public Git URL tab input label",
  },
  "services.createPublicUrlPlaceholder": {
    message: "https://github.com/you/your-repo",
    description: "Create-wizard Public Git URL tab input placeholder",
  },
  "services.createPublicUrlError": {
    message:
      "Enter an https:// URL, or a GitHub SSH URL (git@github.com:owner/repo.git).",
    description: "Create-wizard Public Git URL tab validation message",
  },
  "services.createPublicUrlFileError": {
    message: "Use the repository URL, not a file page.",
    description:
      "Create-wizard Public Git URL: a GitHub file (blob) page was pasted, which names no repository to build (w4/576)",
  },
  "services.createImageLabel": {
    message: "Image URL",
    description:
      "Image URL label: the Existing Image tab input in the create form, Settings' Update Source and a new Build Source, and a Build Source's Settings input (Render's 'Image URL', w1/173, w1/234)",
  },
  "services.createImagePlaceholder": {
    message: "docker.io/library/nginx:latest",
    description: "Create-wizard Existing Image tab input placeholder",
  },
  "services.createImagePortHint": {
    message:
      "bex uses the port the image declares (EXPOSE). Set the port below only if the image listens on a port it doesn't declare.",
    description:
      "Create-wizard Existing Image tab hint: set the port below to the one the image listens on (w9/011, w6/m149)",
  },
  "services.imageCheckFullName": {
    message: "Please supply the full name of the image.",
    description:
      "Under the Image URL field: the value is not an image reference, so it is not checked (Render's 'Please supply the full name of the image.', w1/173)",
  },
  "services.imageCheckGitRepository": {
    message:
      "Invalid image URL – did you mean to deploy a Git repository instead?",
    description:
      "Settings > Update Source, under the Image URL field: a refused URL that looks like a GitHub or GitLab repository (Render's Update Image hint, w1/173)",
  },
  "services.imageUrlDescription": {
    message: "The image URL for your external image.",
    description:
      "Settings > Update Source, under the Image URL label (Render's Update Image dialog: 'The image URL for your external image.', w1/173)",
  },
  "services.imageCheckHelper": {
    message: "Deploy an image from a Docker registry",
    description:
      "Helper line under the Image URL field of the create form's Existing Image tab (Render's 'Deploy an image from a Docker registry', w1/m673)",
  },
  "services.imageCheckChecking": {
    message: "Checking the image",
    description:
      "Accessible name of the spinner at the end of the Image URL field while bex reads the image from its registry (w1/m673)",
  },
  "services.imageCheckDoesNotExist": {
    message:
      "No public image found. It looks like you may be using a private image - please add a credential or check the image URL for mistakes.",
    description:
      "Under the Image URL field: the registry has no public image at this URL and no credential is chosen (Render's does_not_exist, w1/m673)",
  },
  "services.imageCheckDoesNotExistWithCredential": {
    message: "The provided image URL and registry credential are invalid.",
    description:
      "Under the Image URL field: with the chosen credential the registry still has no image at this URL (Render's does_not_exist with a credential, w1/m673)",
  },
  "services.imageCheckInvalidUrl": {
    message: "The provided image URL is invalid.",
    description:
      "Under the Image URL field: the URL cannot name an image bex may pull (Render's invalid_input_url, w1/m673), also said without a check for a reference over 512 bytes or with a private registry host (w1/173)",
  },
  "services.imageCheckInvalidCredential": {
    message: "The provided registry credential is invalid.",
    description:
      "Under the Image URL field: the registry refused the chosen credential (Render's invalid_registry_credential, w1/m673)",
  },
  "services.imageCheckUnsupportedPlatform": {
    message:
      "The provided image URL points to an image with an invalid platform. Images must be built with the platform linux/amd64.",
    description:
      "Under the Image URL field: the image is not built for linux/amd64 (Render's unsupported_platform; keep 'linux/amd64' as is, w1/m673)",
  },
  "services.imageCheckTooLarge": {
    message:
      "This Docker image's compressed size is larger than the allowed limit.",
    description:
      "Under the Image URL field: the image's compressed size is over the 10 GB limit (Render's image_too_large, w1/m673)",
  },
  "services.imageCheckError": {
    message: "An error occurred.",
    description:
      "Under the Image URL field: the image check failed in a way none of the specific messages names (Render's 'An error occurred.', w1/m673)",
  },
  "services.imageCheckPublic": {
    message: "This is a public image that can be accessed without credentials.",
    description:
      "Settings > Update source, under the Image URL field: the image is public and deployable with no credential (w1/m673)",
  },
  "services.imageCheckAuthorized": {
    message:
      "We were able to authorize access to this image with the selected credential.",
    description:
      "Settings > Update source, under the Image URL field: the chosen credential can pull the image (w1/m673)",
  },
  "services.createBlockedImageChecking": {
    message: "Checking the image…",
    description:
      "Create-wizard action bar: why Deploy is held while bex checks the image against its registry (w1/m673)",
  },
  "services.createBlockedImage": {
    message:
      "This image can't be deployed. Check the image URL and credential.",
    description:
      "Create-wizard action bar: why Deploy is held after the image check failed (w1/m673)",
  },
  "services.sourceCheckingImage": {
    message: "Checking the image…",
    description:
      "Settings > Update source footer: why Connect is held while bex checks the image against its registry (w1/m673)",
  },
  "services.createFieldPort": {
    message: "Port",
    description: "Create wizard: service port field label",
  },
  "services.createFieldPortFromImage": {
    message: "From the image",
    description:
      "Create wizard: port placeholder for an image-port service (a Docker-built or prebuilt-image web or private service), whose ports come from its image (w6/m148, w4/m243, w4/m323)",
  },
  "services.createFieldPortImageHint": {
    message: "Leave blank and the port the image declares becomes $PORT.",
    description:
      "Create wizard: port hint for an image-port private service (Docker-built or prebuilt image), whose primary is also its $PORT — blank takes the image's declared ports (w6/m148, w4/m323, w4/615)",
  },
  "services.createFieldPortImageHintWeb": {
    message:
      "Leave blank to route traffic to the port the image declares; the $PORT variable stays 10000 unless you set a port.",
    description:
      "Create wizard: port hint for an image-port web service (Docker-built or prebuilt image) — the selected port gets the traffic, while $PORT stays Render's 10000 unless set (w4/m243, w4/615)",
  },
  "services.createFieldPortHint": {
    message:
      "Your container must listen on port {port}; bex routes traffic there and sets it as $PORT.",
    description: "Create wizard: service port field hint",
  },
  "services.createRegistryCredentialLabel": {
    message: "Registry Credential",
    description: "Create-wizard private-image registry credential label",
  },
  "services.createRegistryCredentialPlaceholder": {
    message: "Select a registry credential",
    description: "Create-wizard registry credential picker placeholder",
  },
  "services.createRegistryCredentialNone": {
    message: "No credential — public image",
    description: "Create-wizard registry credential picker empty option",
  },
  "services.createRegistryCredentialDescription": {
    message:
      "Choose a stored workspace credential when the image or Dockerfile base image is private.",
    description: "Create-wizard registry credential picker help text",
  },
  "services.registryCredentialEmpty": {
    message: "No stored registry credentials are available.",
    description: "Registry credential selector empty state",
  },
  "services.registryCredentialListError": {
    message: "Registry credentials couldn't be loaded.",
    description: "Registry credential selector load error",
  },
  "services.registryCredentialManage": {
    message: "Manage registry credentials",
    description: "Link from a service credential selector to account settings",
  },
  "services.registryCredentialAdd": {
    message: "Add credential",
    description:
      "First item of every Credential dropdown: opens the Add Credential dialog in place (w4/m670)",
  },
  "services.registryCredentialSave": {
    message: "Save credential",
    description: "Service Settings registry credential save action",
  },
  "services.registryCredentialSaved": {
    message: "Registry credential updated.",
    description: "Toast after attaching or changing a registry credential",
  },
  "services.registryCredentialCleared": {
    message: "Registry credential cleared.",
    description: "Toast after clearing a registry credential",
  },
  "services.registryCredentialError": {
    message: "Couldn't update the registry credential.",
    description: "Toast after a registry credential update fails",
  },
  "services.headerRegistryCredential": {
    message: "Registry credential:",
    description: "Service detail header label for a bound registry credential",
  },
  "services.createSettingsTitle": {
    message: "Settings",
    description: "Create-wizard settings section heading",
  },
  "services.createFieldName": {
    message: "Name",
    description: "Create-wizard name input label",
  },
  "services.createFieldNamePlaceholder": {
    message: "my-service",
    description: "Create-wizard name input placeholder",
  },
  "services.createFieldNameError": {
    message:
      "Enter a name of up to 100 characters, without line breaks or control characters.",
    description: "Create-wizard name validation message",
  },
  "services.createFieldNameResourceName": {
    message: "Resource name: {name}",
    description:
      "Create-wizard preview of the resource name (slug) bex derives from a free-form service name (w5/m153)",
  },
  "services.createFieldNameTaken": {
    message: "Name is already in use",
    description:
      "Create-wizard inline error when the service name is already taken in the current workspace (w4/m19)",
  },
  "services.createFieldNameUseSuggestion": {
    message: "Use {name}",
    description:
      "Create-wizard button offering the suggested free name in place of a taken one (w4/m19)",
  },
  "services.createFieldNameChecking": {
    message: "Checking availability…",
    description:
      "Create-wizard transient message while the debounced name-availability check is in flight (w4/m19)",
  },
  "services.createFieldBranch": {
    message: "Branch",
    description: "Create-wizard branch input label (git sources)",
  },
  "services.createFieldBranchPlaceholder": {
    message: "Repository default branch",
    description:
      "Create-wizard branch input placeholder when the repo's default is not known client-side: a blank branch builds the repository's default branch (w8/m76)",
  },
  "services.createFieldRootDir": {
    message: "Root Directory",
    description: "Create-wizard root-directory input label",
  },
  "services.createFieldRootDirPlaceholder": {
    message: "e.g. backend",
    description: "Create-wizard root-directory input placeholder",
  },
  "services.createFieldRootDirHint": {
    message: "Subdirectory to build from. Leave blank to use the repo root.",
    description: "Create-wizard root-directory input hint text",
  },
  "services.createFieldRuntime": {
    message: "Runtime",
    description: "Create-wizard Render-compatible runtime selector label",
  },
  "services.createFieldBuildCommand": {
    message: "Build Command",
    description: "Create-wizard Render-compatible build command label",
  },
  "services.createFieldStartCommand": {
    message: "Start Command",
    description: "Create-wizard Render-compatible start command label",
  },
  "services.createFieldDockerfilePath": {
    message: "Dockerfile Path",
    description: "Create-wizard Dockerfile-path label for the Docker runtime",
  },
  "services.createFieldDockerfilePathPlaceholder": {
    message: "Dockerfile",
    description: "Create-wizard Dockerfile-path placeholder",
  },
  "services.createFieldDockerfilePathHint": {
    message: "Path relative to the Root Directory. Leave blank for Dockerfile.",
    description: "Create-wizard Dockerfile-path help text",
  },
  "services.createFieldDockerCommand": {
    message: "Docker Command",
    description: "Create-wizard Docker CMD override label (Render wording)",
  },
  "services.createFieldDockerCommandPlaceholder": {
    message: "Use the Dockerfile CMD",
    description: "Create-wizard optional Docker Command placeholder",
  },
  "services.imageCommandPlaceholder": {
    message: "Use the image's default command",
    description:
      "Create-wizard and settings placeholder for an Existing Image service's optional Docker Command",
  },
  "services.imageCommandHint": {
    message:
      "Overrides the image's default command (its CMD). Leave blank to use the default.",
    description: "Existing Image service Settings: Docker Command help text",
  },
  "services.createRuntimeNode": {
    message: "Node",
    description: "Create-wizard Node runtime option",
  },
  "services.createRuntimePython": {
    message: "Python 3",
    description: "Create-wizard Python runtime option",
  },
  "services.createRuntimeGo": {
    message: "Go",
    description: "Create-wizard Go runtime option",
  },
  "services.createRuntimeRuby": {
    message: "Ruby",
    description: "Create-wizard Ruby runtime option",
  },
  "services.createRuntimeRust": {
    message: "Rust",
    description: "Create-wizard Rust runtime option",
  },
  "services.createRuntimeElixir": {
    message: "Elixir",
    description: "Create-wizard Elixir runtime option",
  },
  "services.createRuntimeDocker": {
    message: "Docker",
    description: "Create-wizard Docker runtime option",
  },
  "services.createFieldPlan": {
    message: "Compute Plan",
    description: "Create-wizard plan-picker section label",
  },
  "services.createFieldAutoDeploy": {
    message: "Auto-deploy on push",
    description: "Create-wizard auto-deploy toggle label",
  },
  "services.createFieldAutoDeployHint": {
    message: "Automatically redeploy when you push to this branch.",
    description: "Create-wizard auto-deploy toggle hint text",
  },
  "services.createCancel": {
    message: "Cancel",
    description: "Create-wizard cancel button",
  },
  "services.createSubmit": {
    message: "Deploy Service",
    description: "Create-wizard submit button",
  },
  "services.createSuccess": {
    message: "Deploying {name}…",
    description: "Toast shown after createService succeeds",
  },
  "services.createError": {
    message: "Couldn't create {name}. Please try again.",
    description: "Toast shown after createService fails",
  },
  "services.scaleSuccess_one": {
    message: "Scaling to {count} instance…",
    description:
      "Toast acknowledging that scaleService accepted the desired count; convergence is still asynchronous (singular)",
  },
  "services.scaleSuccess_other": {
    message: "Scaling to {count} instances…",
    description:
      "Toast acknowledging that scaleService accepted the desired count; convergence is still asynchronous (plural)",
  },
  "services.scaleError": {
    message: "Failed to update instance count.",
    description: "Toast shown after scaleService fails",
  },
  "services.createTypePickerTitle": {
    message: "Service Type",
    description: "Label above the service type picker in the create wizard",
  },
  "services.createTypeWebDesc": {
    message: "Expose your service on a public URL",
    description:
      "Description shown under the Web Service type card in the create wizard",
  },
  "services.createTypePrivateDesc": {
    message: "Accessible only within the platform network",
    description: "Description shown under the Private Service type card",
  },
  "services.createTypeWorkerDesc": {
    message: "Run background processing with no port or URL",
    description: "Description shown under the Background Worker type card",
  },
  "services.createTypeCronDesc": {
    message: "Run a command on a recurring schedule",
    description: "Description shown under the Cron Job type card",
  },
  "services.createTypeStaticDesc": {
    message: "Build and serve a static site from object storage",
    description: "Description shown under the Static Site type card",
  },
  "services.createFieldSchedule": {
    message: "Schedule",
    description: "Label for the cron schedule field in the create wizard",
  },
  "services.createFieldSchedulePlaceholder": {
    message: "*/5 * * * *",
    description: "Placeholder for the cron schedule field",
  },
  "services.createFieldScheduleError": {
    message: "Enter a valid 5-field cron expression, e.g. 0 0 * * *.",
    description: "Validation error for an invalid cron expression",
  },
  "services.createFieldCommand": {
    message: "Command",
    description: "Label for the command field in the create wizard",
  },
  "services.createFieldCommandPlaceholder": {
    message: "python script.py",
    description: "Placeholder for the command field",
  },
  "services.createFieldCommandHint": {
    message: "The command to run periodically.",
    description: "Hint text under the command field",
  },
  "services.createFieldPublishPath": {
    message: "Publish Directory",
    description: "Label for the publish directory field in the create wizard",
  },
  "services.createFieldPublishPathPlaceholder": {
    message: "e.g. dist",
    description: "Placeholder for the publish directory field",
  },
  "services.createFieldPublishPathHint": {
    message:
      "The folder with your built site, relative to the Root Directory (e.g. dist, or . for the Root Directory itself).",
    description: "Hint text under the publish directory field",
  },
  "services.createFieldPublishPathRequired": {
    message:
      "Required. Enter the built output directory to serve as the site root, relative to the Root Directory (e.g. dist, build, public, or . for the Root Directory itself — the repository root when Root Directory is blank).",
    description:
      "Hint under the publish directory field while it is blank: the field is required, the placeholder is only an example",
  },
  "services.createNoPublicUrlNote": {
    message: "This service type has no public URL.",
    description:
      "Note shown for private/worker types that don't produce a public URL",
  },
  "services.createFieldEnvVarsTitle": {
    message: "Environment Variables",
    description: "Section heading for env vars in the create wizard",
  },
  "services.createFieldEnvVarsAdd": {
    message: "Add Variable",
    description: "Button to add an env var row in the create wizard",
  },
  "services.envRowKey": {
    message: "Variable {n} key",
    description:
      "A create-flow variable row's key field (aria-label), named by its row as its Remove button is (w4/544)",
  },
  "services.envRowValue": {
    message: "Variable {n} value",
    description:
      "A create-flow variable row's value field (aria-label), named by its row (w4/544)",
  },
  "services.envRowGenerate": {
    message: "Generate value for variable {n}",
    description:
      "A create-flow variable row's Generate button (aria-label), named by its row (w4/544)",
  },
  "services.envRowRemove": {
    message: "Remove variable {n}",
    description:
      "A create-flow variable row's Remove button (aria-label), named by its row (w4/544)",
  },
  "services.fileRowName": {
    message: "File name for secret file {n}",
    description:
      "A create-flow secret file row's name field (aria-label), named by its row and starting with the dialog's visible \"File name\" label (w4/544)",
  },
  "services.fileRowContent": {
    message: "Secret file {n} contents",
    description:
      "A create-flow secret file row's contents field (aria-label), named by its row (w4/544)",
  },
  "services.fileRowRemove": {
    message: "Remove secret file {n}",
    description:
      "A create-flow secret file row's Remove button (aria-label), named by its row (w4/544)",
  },
  "services.createFieldEnvVarsKey": {
    message: "Key",
    description: "Label for the env var key column in the create wizard",
  },
  "services.createFieldEnvVarsValue": {
    message: "Value",
    description: "Label for the env var value column in the create wizard",
  },
  "services.createFieldEnvVarsKeyPlaceholder": {
    message: "KEY_NAME",
    description: "Placeholder for the env var key input in the create wizard",
  },
  "services.createFieldEnvVarsValuePlaceholder": {
    message: "value",
    description: "Placeholder for the env var value input in the create wizard",
  },
  "services.createFieldSecretFilesTitle": {
    message: "Secret Files",
    description: "Section heading for secret files in the create wizard",
  },
  "services.createFieldSecretFilesAdd": {
    message: "Add Secret File",
    description: "Button to add a create-time secret file",
  },
  "services.createFieldSecretFilesNamePlaceholder": {
    message: "credentials.json",
    description: "Placeholder for a secret file name",
  },
  "services.createFieldSecretFilesContentPlaceholder": {
    message: "Paste secret contents",
    description: "Placeholder for secret file contents",
  },
  "services.createFieldEnvironmentTitle": {
    message: "Project and Environment",
    description: "Create wizard grouping section title",
  },
  "services.createFieldProject": {
    message: "Project",
    description: "Accessible label for the create project picker",
  },
  "services.createFieldProjectNone": {
    message: "No project",
    description: "Unassigned option in the project picker",
  },
  "services.createFieldEnvironment": {
    message: "Environment",
    description: "Accessible label for the create environment picker",
  },
  "services.createFieldEnvironmentNone": {
    message: "No environment",
    description: "Unassigned option in the environment picker",
  },
  "services.createFieldEnvironmentHint": {
    message:
      "Selecting an environment also adds the service to its parent project.",
    description: "Hint for create-time environment assignment",
  },
  "services.navEvents": {
    message: "Events",
    description: "Service-detail nav item (events tab)",
  },
  "services.navDeploys": {
    message: "Deploys",
    description:
      "Service-detail nav item (dedicated deploy-history tab, w9/002)",
  },
  "services.navRuns": {
    message: "Runs",
    description:
      "Service-detail nav item for a cron job: its run history, Render's Runs page (w2/m360)",
  },
  "services.navDisk": {
    message: "Disk",
    description:
      "Service-detail nav item (persistent disk page); Render's label is singular",
  },
  "services.diskDescription": {
    message:
      "Attach an SSD to persist your service's filesystem data across deploys. Disks are charged at $0.175/GB per month.",
    description:
      "Disk tab card description; bex's rate is 30% below Render's $0.25",
  },
  "services.diskEmptyTitle": {
    message: "No disk attached",
    description: "Disk tab empty state title",
  },
  "services.diskEmptyBody": {
    message:
      "Only files under the disk's mount path are preserved across deploys and restarts.",
    description: "Disk tab empty state body",
  },
  "services.diskPaidOnly": {
    message:
      "Disks require a paid compute plan. Upgrade this service's plan to attach one.",
    description: "Shown instead of the add button on a free service",
  },
  "services.diskPendingPaidDeploy": {
    message:
      "This service is still running on the Free plan. Deploy the saved compute plan before adding a disk.",
    description:
      "Disk tab explanation when a Free-running service has a saved paid upgrade awaiting deploy (w35/m825)",
  },
  "services.diskPendingFreeDeploy": {
    message:
      "A downgrade to the Free plan is saved for the next deploy. Disks require a paid compute plan.",
    description:
      "Disk tab explanation when a paid-running service has a saved Free downgrade awaiting deploy (w35/m825)",
  },
  "services.diskSingleInstanceOnly": {
    message:
      "Services with a persistent disk can only run a single instance. Scale down to 1 instance before adding a disk.",
    description:
      "Disk tab explanation when a service has more than one instance configured (w35/m825)",
  },
  "services.diskAutoscalingUnsupported": {
    message:
      "Services with a persistent disk cannot use autoscaling. Disable autoscaling before adding a disk.",
    description:
      "Disk tab explanation when a service has autoscaling enabled (w35/m825)",
  },
  "services.diskAddAction": {
    message: "Add Disk",
    description: "Button that opens and submits the add-disk form",
  },
  "services.createDiskRemove": {
    message: "Remove disk",
    description:
      "Create form Advanced: drops the drafted disk (Render's 'Remove disk', w4/m652)",
  },
  "services.createEnvGroupsDescription": {
    message:
      "Environment groups are collections of environment variables and secret files that you can share across multiple services.",
    description:
      "Create form Advanced: Linked Environment Groups' description, Render's copy (w4/731)",
  },
  "services.createEnvGroupPlaceholder": {
    message: "Select an environment group…",
    description:
      "Create form Advanced: placeholder of a Linked Environment Groups picker with no group chosen (Render's 'Select an environment group…', w4/731)",
  },
  "services.createEnvGroupRowLabel": {
    message: "Linked environment group {n}",
    description:
      "Create form Advanced: accessible name of the picker holding the nth linked environment group (w4/731)",
  },
  "services.createEnvGroupAddLabel": {
    message: "Link an environment group",
    description:
      "Create form Advanced: accessible name of the empty picker that links one more environment group (w4/731)",
  },
  "services.diskLoadErrorTitle": {
    message: "Could not load this service's disk",
    description: "Disk tab error state title",
  },
  "services.diskWarningsTitle": {
    message: "Note the following:",
    description: "Heading above the five add-disk warnings (Render's wording)",
  },
  "services.diskWarningZeroDowntime": {
    message: "Attaching a disk disables zero-downtime deploys for the service.",
    description: "Add-disk warning 1",
  },
  "services.diskWarningSingleInstance": {
    message:
      "Services with an attached disk can't scale to multiple instances.",
    description: "Add-disk warning 2",
  },
  "services.diskWarningOnePerService": {
    message: "You can attach a maximum of one disk per service.",
    description: "Add-disk warning 3",
  },
  "services.diskWarningMountPathOnly": {
    message: "Only files under your disk's mount path are persisted.",
    description: "Add-disk warning 4",
  },
  "services.diskWarningNoSharing": {
    message: "Other services can't access this service's disk.",
    description: "Add-disk warning 5",
  },
  "services.diskMountPathLabel": {
    message: "Mount path",
    description: "Add-disk form field label",
  },
  "services.diskMountPathHint": {
    message:
      "The absolute mount path for the disk. Only files under this path are persisted across deploys. Cannot be the root directory (/).",
    description: "Add-disk mount path helper text",
  },
  "services.diskMountPathRequired": {
    message: "Enter a mount path.",
    description: "Client-side validation: empty mount path",
  },
  "services.diskMountPathAbsolute": {
    message: "The mount path must be absolute (start with /).",
    description: "Client-side validation: relative mount path",
  },
  "services.diskMountPathTooLong": {
    message: "The mount path must be at most 255 characters.",
    description: "Client-side validation: mount path over bex-api's length cap",
  },
  "services.diskMountPathNotRoot": {
    message: "The mount path cannot be the root directory or end with a slash.",
    description: "Client-side validation: root or trailing slash",
  },
  "services.diskMountPathReserved": {
    message:
      "That path is reserved by the platform. Mount a subdirectory of it instead.",
    description: "Client-side validation: reserved mount path",
  },
  "services.diskMountPathInvalidChars": {
    message: "The mount path cannot contain colons (:) or control characters.",
    description:
      "Client-side validation: mount path contains a colon or ASCII control character",
  },
  "services.diskMountPathNotCanonical": {
    message:
      "The mount path must be canonical without '//', '.', or '..' segments.",
    description:
      "Client-side validation: mount path contains duplicate slashes or relative dot segments",
  },
  "services.diskSizeLabel": {
    message: "Size",
    description: "Add-disk size field label",
  },
  "services.diskSizeHint": {
    message:
      "You can increase the size later, but you can't decrease it. We recommend starting with the lowest value that serves your use case.",
    description: "Add-disk size helper text (Render's wording)",
  },
  "services.diskSizeRange": {
    message: "Enter a whole number of GB from {min} to {max}.",
    description:
      "Create form: the disk size is not a whole number in bex-api's range",
  },
  "services.diskSizeAboveMax": {
    message: "For sizes larger than 1 TB, please {support}.",
    description:
      "Disk size above Render's 1 TB cap, on the create form and the Disk page (Render's words); {support} links bex's support contact (w2/m1124)",
  },
  "services.diskSizeChip": {
    message: "{size} GB",
    description: "Size quick-select chip and size display",
  },
  "services.diskAddSuccess": {
    message: "Disk attached. The service is redeploying.",
    description: "Toast after a disk is attached",
  },
  "services.diskGrowLabel": {
    message: "Increase size (GB)",
    description: "Grow control label on an attached disk",
  },
  "services.diskGrowAction": {
    message: "Increase size",
    description: "Grow button",
  },
  "services.diskGrowHint": {
    message:
      "Increasing the size causes no downtime, and the added storage is available within a few seconds. A disk can never be made smaller.",
    description: "Grow helper text in Render's wording",
  },
  "services.diskResizeSuccess": {
    message: "Disk size increased.",
    description: "Toast after a successful grow",
  },
  "services.diskDeleteAction": {
    message: "Delete disk",
    description: "Destructive action on an attached disk",
  },
  "services.diskDeleteTitle": {
    message: "Delete this disk?",
    description: "Delete confirmation title",
  },
  "services.diskDeleteWarning": {
    message:
      "All data on the disk will be lost and the service will immediately lose access to it. Its snapshots are deleted too. This cannot be undone.",
    description: "Delete confirmation body",
  },
  "services.diskDeleteConfirm": {
    message: "Delete disk",
    description: "Delete confirmation action",
  },
  "services.diskDeleteSuccess": {
    message: "Disk deleted.",
    description: "Toast after a disk is deleted",
  },
  "services.diskSnapshotsTitle": {
    message: "Snapshots",
    description: "Snapshots card title",
  },
  "services.diskSnapshotsDescription": {
    message:
      "Restore a disk to a previously captured state. bex captures a snapshot of each disk once every 24 hours. Snapshots are available for seven days after capture. {dataLoss}",
    description:
      "Snapshots card description; {dataLoss} is rendered bold as diskSnapshotsDataLossWarning (w35/m827)",
  },
  "services.diskSnapshotsDataLossWarning": {
    message:
      "All changes to your disk that occurred after the selected snapshot will be lost!",
    description:
      "Bold post-snapshot data-loss warning inside the Snapshots card description, Render's wording (w35/m827)",
  },
  "services.diskSnapshotsCadenceNotice": {
    message: "Disk snapshots are taken every 24 hours.",
    description:
      "Info banner inside the Snapshots card stating the automatic snapshot cadence, Render's wording (w35/m827)",
  },
  "services.diskSnapshotsNotConfiguredTitle": {
    message: "Snapshots aren't set up",
    description:
      "Snapshots card heading when the deployment has no snapshot object store configured (not a failure).",
  },
  "services.diskSnapshotsNotConfiguredBody": {
    message:
      "This bex deployment hasn't been configured with an object store for disk snapshots, so none are being taken. Your data is unaffected — ask an operator to enable them.",
    description:
      "Explains that snapshots are unconfigured rather than broken, and that an operator enables them.",
  },
  "services.diskSnapshotsEmptyTitle": {
    message: "No snapshots yet",
    description: "Snapshots empty state title",
  },
  "services.diskSnapshotsEmptyBody": {
    message: "The first snapshot is taken on the next nightly run.",
    description: "Snapshots empty state body",
  },
  "services.diskSnapshotsFailedTitle": {
    message: "Last snapshot failed",
    description: "A disk's most recent nightly snapshot attempt failed",
  },
  "services.diskSnapshotsFailedReadBody": {
    message:
      "Part of this disk couldn't be read, so no snapshot was taken and recent changes aren't backed up. Existing snapshots are unaffected. If it happens again, {support}.",
    description: "Failed snapshot: the volume could not be read",
  },
  "services.diskSnapshotsFailedUploadBody": {
    message:
      "The snapshot couldn't be saved to storage, so recent changes aren't backed up. Existing snapshots are unaffected; the next nightly run tries again.",
    description: "Failed snapshot: the object store did not accept it",
  },
  "services.diskSnapshotsFailedConfigBody": {
    message:
      "The snapshot job couldn't start correctly, so recent changes aren't backed up. Existing snapshots are unaffected. {support}.",
    description: "Failed snapshot: the job was misconfigured",
  },
  "services.diskSnapshotsFailedOtherBody": {
    message:
      "The last snapshot attempt failed, so recent changes aren't backed up. Existing snapshots are unaffected. If it happens again, {support}.",
    description: "Failed snapshot: an unrecognized stage",
  },
  "services.diskSnapshotsOverdueTitle": {
    message: "No recent snapshot",
    description: "A disk's nightly snapshot did not arrive when expected",
  },
  "services.diskSnapshotsOverdueBody": {
    message:
      "The nightly snapshot expected by {dueBy} hasn't been taken, so recent changes to this disk aren't backed up. Existing snapshots are unaffected. If this persists, {support}.",
    description:
      "Explains an overdue nightly snapshot; {dueBy} is a local date/time",
  },
  "services.diskSnapshotsNotRunningTitle": {
    message: "Snapshots aren't running",
    description:
      "The platform could not schedule this disk's nightly snapshots",
  },
  "services.diskSnapshotsNotRunningBody": {
    message:
      "bex couldn't schedule this disk's nightly snapshots, so new changes aren't being backed up. Existing snapshots are unaffected. {support}.",
    description:
      "Explains that nightly snapshots cannot be scheduled and whom to contact",
  },
  "services.diskSnapshotsUnavailableTitle": {
    message: "Snapshots are unavailable",
    description: "Snapshots error state title",
  },
  "services.diskRestoreDatabaseWarning": {
    message:
      "Don't restore a disk to recover a database running on it — restoring files underneath a running database can leave it corrupted. Use that database's own backup and restore instead.",
    description:
      "Render's database-recovery warning, carried verbatim in meaning",
  },
  "services.diskRestoreAction": {
    message: "Restore",
    description: "Restore button on a snapshot row",
  },
  "services.diskRestoreTitle": {
    message: "Restore this snapshot?",
    description: "Restore confirmation title",
  },
  "services.diskRestoreWarning": {
    message:
      "The service stops, the disk is replaced with this snapshot, and the service restarts. {dataLoss} This cannot be undone.",
    description:
      "Restore confirmation body; {dataLoss} is rendered bold as diskRestoreDataLossClause (w35/m827)",
  },
  "services.diskRestoreDataLossClause": {
    message: "Everything written after the snapshot is lost.",
    description:
      "Bold post-snapshot data-loss sentence inside the restore confirmation dialog (w35/m827)",
  },
  "services.diskRestoreConfirm": {
    message: "Restore disk",
    description: "Restore confirmation action",
  },
  "services.diskUnsupportedType": {
    message:
      "Persistent disks need a long-running instance to mount on, so they are available on web services, private services and background workers.",
    description:
      "Empty-state body on the Disk tab for a service type that cannot have a disk.",
  },
  "services.diskSudoPrompt": {
    message: "To continue, type {phrase}",
    description:
      "Label above the typed-confirmation input for an irreversible disk action.",
  },
  "services.diskConfigTitle": {
    message: "Disk Configuration",
    description:
      "Heading of the card holding the disk's mount path and size settings.",
  },
  "services.diskConfigDescription": {
    message: "Configure this disk's mount path and size.",
    description: "Subtitle of the disk configuration card.",
  },
  "services.diskSizeUnit": {
    message: "GB",
    description: "Unit suffix shown beside the disk size input.",
  },
  "services.diskEditAction": {
    message: "Edit",
    description: "Button that unlocks the disk size field for editing.",
  },
  "services.diskDeleteCardTitle": {
    message: "Delete disk",
    description:
      "Heading of the delete-disk card. Distinct from diskDeleteTitle, which is the confirmation dialog's question.",
  },
  "services.diskDeleteCardDescription": {
    message:
      "The disk will be detached from this service and all data on it will be permanently deleted.",
    description: "Subtitle of the delete-disk card, stating what is lost.",
  },
  "services.diskRestoreStarted": {
    message: "Restoring the disk. The service stops until it finishes.",
    description: "Toast after a restore is requested",
  },
  "services.diskRestorePendingTitle": {
    message: "Snapshot restore pending",
    description:
      "Status alert title while a disk snapshot restore is queued or stopping the service",
  },
  "services.diskRestoreRunningTitle": {
    message: "Snapshot restore in progress",
    description:
      "Status alert title while a disk snapshot restore Job is actively writing the volume",
  },
  "services.diskRestoreActiveBody": {
    message:
      "Your service is stopped while the snapshot is restored. Another restore cannot start until this one finishes.",
    description:
      "Status alert body while a disk snapshot restore is pending or running",
  },
  "services.diskRestoreFailedTitle": {
    message: "Snapshot restore failed",
    description: "Status alert title when a disk snapshot restore failed",
  },
  "services.diskRestoreFailedBody": {
    message:
      "Your service is held at 0 replicas to protect the disk from partial data. Retry restoring a snapshot below or delete the disk to recover.",
    description:
      "Status alert body explaining 0-replica hold and recovery actions after a failed disk restore",
  },
  "services.diskRestoreSucceededTitle": {
    message: "Snapshot restore completed",
    description:
      "Status alert title after the latest disk snapshot restore succeeded",
  },
  "services.diskRestoreSucceededBody": {
    message: "The latest snapshot restore finished at {completedAt}.",
    description:
      "Status alert body with completion timestamp after a disk snapshot restore succeeded",
  },
  "services.diskRestoreSucceededBodyNoTime": {
    message: "The latest snapshot restore finished.",
    description:
      "Status alert body without timestamp after a disk snapshot restore succeeded",
  },
  "services.navShell": {
    message: "Shell",
    description: "Service-detail nav item (running-instance SSH page)",
  },
  "services.navCompute": {
    message: "Compute",
    description:
      "Service sidebar link to the Compute page: the compute plan, manual scaling and autoscaling, as on Render (w6/m483)",
  },
  "services.eventsCount_one": {
    message: "{count} event",
    description:
      "Accessible label for the number of visible service events (singular)",
  },
  "services.eventsCount_other": {
    message: "{count} events",
    description:
      "Accessible label for the number of visible service events (plural)",
  },
  "services.eventsCountAtLeast_one": {
    message: "{count}+ events",
    description:
      "Accessible label for the event count badge while older events remain unread (singular)",
  },
  "services.eventsCountAtLeast_other": {
    message: "{count}+ events",
    description:
      "Accessible label for the event count badge while older events remain unread (plural)",
  },
  "services.eventsEmptyTitle": {
    message: "No events yet",
    description: "Events tab empty-state title",
  },
  "services.eventsEmpty": {
    message: "Deploys and service changes will appear here.",
    description: "Events tab empty-state description",
  },
  "services.eventsErrorTitle": {
    message: "Events are unavailable",
    description: "Events tab query-error title",
  },
  "services.eventsErrorDescription": {
    message: "We couldn't load this service's events.",
    description: "Events tab query-error description",
  },
  "services.eventsRetry": {
    message: "Try again",
    description: "Events tab query-error retry button",
  },
  "services.eventsLoadOlder": {
    message: "Load older events",
    description: "Button that loads the next page or earlier event window",
  },
  "services.eventsLoadingOlder": {
    message: "Loading older events…",
    description: "Busy label while an older service-event page is loading",
  },
  "services.eventsHistoryEnd": {
    message: "You've reached the beginning of this service's history.",
    description: "Terminal label after all retained service events are loaded",
  },
  "services.eventsFilter": {
    message: "Filter events",
    description: "Button opening the service event-type filter",
  },
  "services.eventsFilterSelected": {
    message: "Event types: {count}",
    description: "Event filter button with selected-type count",
  },
  "services.eventsFilterSearch": {
    message: "Search event types",
    description: "Search input for service event types",
  },
  "services.eventsFilterShowAll": {
    message: "Show all events",
    description:
      "Events tab: button in the filtered-to-nothing state that shows every event type again",
  },
  "services.eventsShownOf": {
    message: "Showing {shown} of {total}",
    description:
      "Events tab: count over the feed while a filter hides some rows; {total} is the loaded count, '20+' while older events remain",
  },
  "services.eventsFilterAll": {
    message: "All events",
    description: "Master service event filter option",
  },
  "services.eventsFilterNoMatches": {
    message: "No event types match your search.",
    description: "Empty search result in the event filter",
  },
  "services.eventsFilterEmptyTitle": {
    message: "No matching events",
    description: "Title when loaded history has no selected event types",
  },
  "services.eventsFilterEmpty": {
    message: "Choose more event types or load older history.",
    description: "Body when loaded history has no selected event types",
  },
  "services.eventsFilterNoneTitle": {
    message: "No event types selected",
    description:
      "Events tab: title when the filter has every event type deselected",
  },
  "services.eventsFilterNone": {
    message: "Pick at least one type to see events.",
    description:
      "Events tab: body when the filter has every event type deselected",
  },
  "services.eventsFilterGroup.deploy": {
    message: "Deploy",
    description: "Deploy event filter group",
  },
  "services.eventsFilterGroup.serviceStatus": {
    message: "Service Status",
    description: "Service-status event filter group",
  },
  "services.eventsFilterGroup.scaling": {
    message: "Scaling",
    description: "Scaling event filter group",
  },
  "services.eventsFilterGroup.maintenanceMode": {
    message: "Maintenance Mode",
    description: "Maintenance-mode event filter group",
  },
  "services.eventsFilterGroup.edgeCache": {
    message: "Edge Cache",
    description: "Edge-cache event filter group",
  },
  "services.eventsFilterGroup.configuration": {
    message: "Configuration",
    description: "bex configuration event filter group",
  },
  "services.eventsFilterGroup.other": {
    message: "Other",
    description:
      "Event filter group holding types the API returned that the dashboard catalog does not know yet",
  },
  "services.eventsActor": {
    message: "by {actor}",
    description: "Actor attribution shown on a service event",
  },
  "services.eventsActorYou": {
    message: "by you",
    description:
      'Actor attribution shown on a service event when the viewer acted (Render\'s "Suspended by you", w3-routine/246); another member reads services.eventsActor',
  },
  "services.eventsDeployReference": {
    message: "Deploy {id}",
    description: "Deploy identifier shown on a deploy activity row",
  },
  "services.eventsTriggerRollback": {
    message: "Rollback",
    description: "Deploy event trigger: rollback",
  },
  "services.eventsTriggerApi": {
    message: "Triggered via {client}",
    description:
      "Deploy event trigger (w1/260): opened with an API key or token by no known person ({client} is the client's User-Agent as sent, or API: keep it literal)",
  },
  "services.eventsTriggerApiBy": {
    message: "Triggered by {user} via {client}",
    description:
      "Deploy event trigger (w1/260): another person's deploy with an API key or token ({user} is their email, {client} stays literal)",
  },
  "services.eventsTriggerApiByYou": {
    message: "Triggered by you via {client}",
    description:
      "Deploy event trigger (w1/260): the viewer's own deploy with an API key or token ({client} stays literal)",
  },
  "services.eventsTriggerManual": {
    message: "Manually triggered via Dashboard",
    description: "Cause of a manual Dashboard deployment",
  },
  "services.eventsTriggerManualByYou": {
    message: "Manually triggered by you via Dashboard",
    description: "Cause of the viewer's manual Dashboard deployment",
  },
  "services.eventsTriggerManualBy": {
    message: "Manually triggered by {user} via Dashboard",
    description: "Cause of a manual Dashboard deployment by {user}",
  },
  "services.eventsTriggerEnvUpdated": {
    message: "Environment updated",
    description: "Cause of a deployment from an environment change",
  },
  "services.eventsTriggerEnvUpdatedByYou": {
    message: "Environment updated by you",
    description: "Cause of a deployment from the viewer's environment change",
  },
  "services.eventsTriggerEnvUpdatedBy": {
    message: "Environment updated by {user}",
    description: "Cause of a deployment from an environment change by {user}",
  },
  "services.eventsTriggerProperty": {
    message: "{property} updated",
    description: "The {property} setting that triggered deployment",
  },
  "services.eventsTriggerPropertyByYou": {
    message: "{property} updated by you",
    description: "The {property} the viewer changed",
  },
  "services.eventsTriggerPropertyBy": {
    message: "{property} updated by {user}",
    description: "The {property} that {user} changed",
  },
  "services.eventsTriggerRollbackTo": {
    message: "Rollback to {target}",
    description: "The rollback destination, where {target} is a deploy ID",
  },
  "services.eventsTriggerRollbackToByYou": {
    message: "Rollback to {target} by you",
    description: "The viewer's rollback to deploy {target}",
  },
  "services.eventsTriggerRollbackToBy": {
    message: "Rollback to {target} by {user}",
    description: "The rollback to deploy {target} by {user}",
  },
  "services.eventsTriggerNewCommit": {
    message: "New commit via Auto-Deploy",
    description: "Cause of an automatic deployment from a commit",
  },
  "services.eventsTriggerNewBuild": {
    message: "New Build via Auto-Deploy",
    description: "Cause of an automatic deployment using a linked build",
  },
  "services.eventsTriggerDeployHook": {
    message: "Triggered via Deploy Hook",
    description: "Cause of a deployment from a Deploy Hook",
  },
  "services.eventsTriggerClearCache": {
    message: "Build cache cleared",
    description:
      "Independent notice that the deployment cleared its build cache",
  },
  "services.eventsTriggerDeployedByRender": {
    message:
      "The platform periodically runs zero-downtime maintenance to ensure reliability.",
    description: "Cause of a platform maintenance deployment",
  },
  "services.eventsTypeFirstDeployStarted": {
    message: "First deploy started",
    description: "Event title when the first deploy starts",
  },
  "services.eventsTypeFirstBuildStarted": {
    message: "First build started",
    description: "Event title when the first build starts",
  },
  "services.eventsTypeFirstBuildBlocked": {
    message: "First build blocked",
    description: "Event title when the first build is blocked",
  },
  "services.eventsTypeDeployStarted": {
    message: "Deploy started",
    description: "Service activity type: deploy started",
  },
  "services.eventsTypeDeployFinished": {
    message: "Deploy ended",
    description: "Service activity type: deploy finished",
  },
  "services.eventsTypeZeroDowntimeRedeployStarted": {
    message: "Zero-downtime redeploy started",
    description:
      "Service activity type: a Bex-initiated zero-downtime deploy started for a service",
  },
  "services.eventsTypeZeroDowntimeRedeployEnded": {
    message: "Zero-downtime redeploy ended",
    description:
      "Service activity type: a Bex-initiated zero-downtime deploy completed for a service",
  },
  "services.eventsRedeployTrigger.node_replacement": {
    message: "Node replaced",
    description:
      "zero_downtime_redeploy_started trigger: drain-guard rolled the service off a node being replaced",
  },
  "services.eventsRedeployTrigger.node_consolidation": {
    message: "Node removed by autoscaling",
    description:
      "zero_downtime_redeploy_started trigger: drain-guard rolled the service off a node marked for Cluster Autoscaler scale-down",
  },
  "services.eventsTypePipelineMinutesExhausted": {
    message: "Pipeline minutes exhausted",
    description:
      "Service activity type: a build refused because the workspace used its pipeline minutes",
  },
  "services.eventsTypeEdgeCacheEnabled": {
    message: "Edge cache enabled",
    description: "Service activity type: edge caching turned on",
  },
  "services.eventsTypeEdgeCacheDisabled": {
    message: "Edge cache disabled",
    description: "Service activity type: edge caching turned off",
  },
  "services.eventsTypeEdgeCachePurged": {
    message: "Edge cache purged",
    description: "Service activity type: edge cache purged",
  },
  "services.eventsTypeImagePullFailed": {
    message: "Image pull failed",
    description: "Service activity type: image pull failed",
  },
  "services.eventsTypeArtifactFetchFailed": {
    message: "Artifact fetch failed",
    description:
      "Service activity type: a build published by a build source could not be fetched",
  },
  "services.eventsTypeArtifactSourceChanged": {
    message: "Build source changed",
    description:
      "Service activity type: the service's linked build source changed",
  },
  "services.eventsArtifactSourceChanged": {
    message: "Build source {from} → {to}",
    description:
      "Detail line on artifact_source_changed when switching between two build sources",
  },
  "services.eventsArtifactSourceLinked": {
    message: "Linked to build source {to}",
    description:
      "Detail line on artifact_source_changed when newly linked to a build source",
  },
  "services.eventsArtifactSourceUnlinked": {
    message: "Unlinked from build source {from}",
    description:
      "Detail line on artifact_source_changed when detached from a build source",
  },
  "services.eventsBuildReference": {
    message: "Build {id}",
    description:
      "Build identifier shown on an artifact_fetch_failed activity row",
  },
  "services.eventsTypeSuspended": {
    message: "Suspended",
    description: "Service activity type: service suspended",
  },
  "services.eventsTypeResumed": {
    message: "Resumed",
    description: "Service activity type: service resumed",
  },
  "services.eventsTypeRestarted": {
    message: "Server restarted",
    description: "Service activity type: service restarted",
  },
  "services.eventsTypeInstanceFailed": {
    message: "Instance failed",
    description: "Service activity type: running instance became unhealthy",
  },
  "services.eventsTypeDiskUsageHigh": {
    message: "Disk usage high",
    description:
      "Service activity type: a service disk is over 80% full (service_disk_usage_high)",
  },
  "services.eventsTypeDiskUsageRecovered": {
    message: "Disk usage recovered",
    description:
      "Service activity type: a service disk dropped back below 80% (service_disk_usage_recovered)",
  },
  "services.eventsDiskUsage": {
    message:
      "Disk {disk} at {mountPath}: {usage}% used (threshold {threshold}%)",
    description: "Disk usage event detail line",
  },
  "services.eventsTypeHardwareFailure": {
    message: "Hardware failure",
    description:
      "Service activity type: an instance was lost with the machine it ran on",
  },
  "services.eventsTypeServiceSuspended": {
    message: "Service suspended",
    description: "Service activity type: suspension converged",
  },
  "services.eventsTypeServiceResumed": {
    message: "Service resumed",
    description: "Service activity type: resume converged",
  },
  "services.eventsTypeServiceHibernated": {
    message: "Service went to sleep",
    description:
      "Service activity type: free-tier idle auto-hibernation — deliberately worded apart from a user-driven suspension",
  },
  "services.eventsTypeServiceWoken": {
    message: "Service woke up",
    description:
      "Service activity type: a sleeping free-tier service woke on an incoming request",
  },
  "services.eventsTypeServiceRecovered": {
    message: "Service recovered",
    description: "Service activity type: unhealthy service recovered",
  },
  "services.eventsTypePlanChanged": {
    message: "Instance type changed",
    description: "Service activity type: plan changed",
  },
  "services.eventsTypeInstanceCountChanged": {
    message: "Instance count changed",
    description: "Service activity type: manual scale",
  },
  "services.eventsTypeAutoscalingChanged": {
    message: "Autoscaling config changed",
    description: "Service activity type: autoscaling configuration changed",
  },
  "services.eventsTypeAutoscalingStarted": {
    message: "Autoscaling started",
    description: "Service activity type: autoscaler began a replica change",
  },
  "services.eventsTypeAutoscalingEnded": {
    message: "Autoscaling ended",
    description: "Service activity type: autoscaler replica change converged",
  },
  "services.eventsTypeBranchChanged": {
    message: "Branch changed",
    description: "Service activity type: tracked Git branch changed",
  },
  "services.eventsTypeCommitIgnored": {
    message: "Commit ignored",
    description: "Service activity type: matching Git push did not deploy",
  },
  "services.eventsTypeJobStarted": {
    message: "Job started",
    description: "Service activity type: one-off job started",
  },
  "services.eventsTypeJobCanceled": {
    message: "Job canceled",
    description: "Service activity type: one-off job canceled",
  },
  "services.eventsTypeJobRunEnded": {
    message: "Job ended",
    description: "Service activity type: one-off job finished",
  },
  "services.eventsTypeBuildStarted": {
    message: "Build started",
    description: "Service activity type: image build started",
  },
  "services.eventsTypeBuildEnded": {
    message: "Build ended",
    description: "Service activity type: image build finished",
  },
  "services.eventsTypePreDeployStarted": {
    message: "Pre-deploy started",
    description: "Service activity type: pre-deploy command started",
  },
  "services.eventsTypePreDeployEnded": {
    message: "Pre-deploy ended",
    description: "Service activity type: pre-deploy command finished",
  },
  "services.eventsTypeInitialDeployHookStarted": {
    message: "Initial deploy hook started",
    description: "Service activity type: initial deploy hook started",
  },
  "services.eventsTypeInitialDeployHookEnded": {
    message: "Initial deploy hook ended",
    description: "Service activity type: initial deploy hook finished",
  },
  "services.eventsTypeBranchDeleted": {
    message: "Branch deleted",
    description: "Service activity type: tracked Git branch deleted",
  },
  "services.eventsTypeMaintenanceModeChanged": {
    message: "Maintenance mode config changed",
    description: "Service activity type: maintenance mode setting changed",
  },
  "services.eventsTypeMaintenanceModeUriUpdated": {
    message: "Maintenance mode URI updated",
    description: "Service activity type: maintenance mode URI changed",
  },
  "services.eventsInstanceReference": {
    message: "Instance {id}",
    description: "Instance identifier shown on a service event",
  },
  "services.eventsReplicaChange": {
    message: "Instances {from} → {to}",
    description:
      "Instance count from/to summary: an autoscaling start/end's replicas or an instance_count_changed event's counts",
  },
  "services.eventsAutoscalingChange": {
    message: "Autoscaling {from} → {to}",
    description:
      "autoscaling_config_changed detail line; from/to are services.eventsAutoscalingOff or services.eventsAutoscalingRange (w4/568)",
  },
  "services.eventsAutoscalingOff": {
    message: "Off",
    description: "One side of an autoscaling change: autoscaling off (w4/568)",
  },
  "services.eventsAutoscalingRange": {
    message: "{min}–{max} instances",
    description:
      "One side of an autoscaling change: its minimum–maximum instances (w4/568)",
  },
  "services.eventsAutoscalingRangeCPU": {
    message: "{min}–{max} instances, CPU {cpu}%",
    description:
      "One side of an autoscaling change: its instance range and CPU target (w4/m335)",
  },
  "services.eventsAutoscalingRangeMemory": {
    message: "{min}–{max} instances, memory {memory}%",
    description:
      "One side of an autoscaling change: its instance range and memory target (w4/m335)",
  },
  "services.eventsAutoscalingRangeCPUMemory": {
    message: "{min}–{max} instances, CPU {cpu}%, memory {memory}%",
    description:
      "One side of an autoscaling change: its instance range and both targets (w4/m335)",
  },
  "services.eventsPlanChange": {
    message: "Compute plan {from} → {to}",
    description:
      "plan_changed detail line, by the compute plans' names (w4/568, w6/m483)",
  },
  "services.eventsBranchChange": {
    message: "Branch {from} → {to}",
    description: "Tracked branch from/to summary",
  },
  "services.eventsAutoDeployDisabledReason.setting_change": {
    message: "Turned off in settings",
    description:
      "auto_deploy_disabled reason: the auto-deploy setting was turned off (w4/m431)",
  },
  "services.eventsAutoDeployDisabledReason.rollback": {
    message: "Turned off by a rollback, so later pushes don't replace it",
    description:
      "auto_deploy_disabled reason: a dashboard rollback turned auto-deploy off (w4/m431)",
  },
  "services.eventsAutoDeployDisabledReason.manual_deploy": {
    message:
      "Turned off by a deploy of a specific commit, so later pushes don't replace it",
    description:
      "auto_deploy_disabled reason: a deploy of a specific commit from the dashboard or a deploy hook turned auto-deploy off (w4/m431)",
  },
  "services.eventsBranchDeleted": {
    message: "Deleted branch {branch} — auto-deploy disabled",
    description: "Deleted tracked branch summary",
  },
  "services.eventsStatus.succeeded": {
    message: "Succeeded",
    description: "Lifecycle-step outcome badge: succeeded",
  },
  "services.eventsStatus.failed": {
    message: "Failed",
    description: "Lifecycle-step outcome badge: failed",
  },
  "services.eventsStatus.canceled": {
    message: "Canceled",
    description: "Lifecycle-step outcome badge: canceled",
  },
  "services.eventsReason.superseded": {
    message: "A newer deploy replaced this deploy.",
    description:
      "Deploy/build ended reason: a newer deploy superseded this one",
  },
  "services.eventsReason.image_pull_backoff": {
    message: "The runtime could not pull the configured image.",
    description: "Bounded public image-pull failure reason",
  },
  "services.eventsReason.readiness_failed": {
    message: "A running instance failed its health check.",
    description:
      "Bounded public readiness failure reason; names the health check, as Settings and REST do (w4/m327)",
  },
  "services.eventsReason.root_directory": {
    message: "No changed file matched the service's root directory.",
    description: "Commit ignored because of root-directory scoping",
  },
  "services.eventsReason.build_filter": {
    message: "The changed files did not pass the service's build filters.",
    description: "Commit ignored because of build filters",
  },
  "services.eventsReason.skip_phrase": {
    message: "The commit message requested that this deploy be skipped.",
    description: "Commit ignored because of a Render skip phrase",
  },
  "services.eventsReason.non_zero_exit": {
    message: "The run exited with status {exitCode}.",
    description:
      "Cron run failure reason: the container exited non-zero (w4/m114)",
  },
  "services.eventsReason.oom_killed": {
    message: "The run ran out of memory and was stopped.",
    description:
      "Cron run failure reason: the container was OOM-killed (w4/m114)",
  },
  "services.eventsReason.instance.non_zero_exit": {
    message:
      "The instance's process exited with status {exitCode} and was restarted.",
    description:
      "Instance failed reason for a running service: its process crashed (w8/m158)",
  },
  "services.eventsReason.instance.oom_killed": {
    message:
      "The instance ran out of memory ({memory} limit) and was restarted.",
    description:
      "Instance failed reason for a running service: killed at its plan's memory limit (w8/m158)",
  },
  "services.eventsReason.instance.readiness_failed_result": {
    message: "A running instance failed its health check: {result}.",
    description:
      'Instance failed reason for a running service whose health check failed, naming what the check got back (w6/m634); {result} is Render\'s English message ("HTTP health check failed with status code 503"), shown verbatim in every language as Render shows it',
  },
  "services.eventsReason.instance.oom_killed_no_limit": {
    message: "The instance ran out of memory and was restarted.",
    description:
      "Instance failed reason for a running service: killed for memory, limit unknown (w8/m158)",
  },
  "services.eventsReason.build.oom_killed": {
    message: "The build ran out of memory ({memory} limit).",
    description:
      "Build ended reason: the build ran out of its memory limit, {memory} (w33/m590)",
  },
  "services.eventsReason.build.oom_killed_no_limit": {
    message: "The build ran out of memory.",
    description:
      "Build ended reason: the build ran out of memory, limit unknown (w33/m590)",
  },
  "services.eventsReason.instance.evicted": {
    message: "The instance was evicted and replaced.",
    description:
      "Instance failed reason for a running service: the kubelet evicted the instance and a replacement started, no reason recorded (w10/m780)",
  },
  "services.eventsReason.instance.evicted_reason": {
    message: "The instance was evicted and replaced. {result}",
    description:
      'Instance failed reason for a running service the kubelet evicted, naming why (w10/m780); {result} is Render\'s English evictionReason ("Size of ephemeral filesystem exceeded the limit of 1GB."), shown verbatim in every language as Render shows it',
  },
  "services.eventsReason.early_exit": {
    message:
      "The instance's process exited and was restarted. A service is expected to keep running.",
    description:
      "Instance failed reason for a running service: its process ended with status 0 (w8/m158)",
  },
  "services.eventsReason.health_check_restart": {
    message: "The instance kept failing its health check and was restarted.",
    description:
      "Instance failed reason for a running service: the platform restarted an instance that had been serving because its health check kept failing (w5/m816)",
  },
  "services.eventsReason.instance.health_check_restart_result": {
    message:
      "The instance kept failing its health check and was restarted. Last result: {result}.",
    description:
      'Instance failed reason for a running service restarted for its failing health check, naming what the check last got back (w5/m816); {result} is Render\'s English message ("HTTP health check failed with status code 500"), shown verbatim in every language as Render shows it',
  },
  "services.eventsReason.instance.health_check_restart_137": {
    message:
      "Exit code 137 (SIGKILL): the instance did not shut down gracefully when it was restarted because of repeated health check failures.",
    description:
      "How an instance restarted for its failing health check answered the restart when it exited with 137 (w5/m816): Render's own reading of exit code 137 on render.com/docs/troubleshooting-deploys",
  },
  "services.eventsReason.instance.health_check_restart_exit": {
    message: "Its process exited with status {exitCode} when it was restarted.",
    description:
      "How an instance restarted for its failing health check answered the restart when it exited with a status other than 0 or 137 (w5/m816)",
  },
  "services.eventsReason.evicted": {
    message: "The run was evicted from its node before it finished.",
    description: "Cron run failure reason: the run's pod was evicted (w4/m114)",
  },
  "services.eventsReason.timed_out": {
    message: "The run hit the 12-hour limit and was stopped.",
    description:
      "Cron run failure reason: the run exceeded its deadline (w4/m114)",
  },
  "services.eventsReason.retries_exhausted": {
    message: "Failed on every retry.",
    description: "Backup failure reason: all retry attempts failed (w37/m1114)",
  },
  "services.eventsReason.job.non_zero_exit": {
    message: "The job exited with status {exitCode}.",
    description:
      "One-off job failure reason: the container exited non-zero (w38/m1052)",
  },
  "services.eventsReason.job.oom_killed": {
    message: "The job ran out of memory ({memory} limit) and was stopped.",
    description:
      "One-off job failure reason: killed at its container memory limit, {memory} (w38/m1052)",
  },
  "services.eventsReason.job.oom_killed_no_limit": {
    message: "The job ran out of memory and was stopped.",
    description:
      "One-off job failure reason: killed for memory, limit unknown (w38/m1052)",
  },
  "services.eventsReason.job.evicted": {
    message: "The job was evicted from its node before it finished.",
    description:
      "One-off job failure reason: the job's pod was evicted, no reason recorded (w38/m1052)",
  },
  "services.eventsReason.job.evicted_reason": {
    message: "The job was evicted from its node before it finished. {result}",
    description:
      "One-off job failure reason: the job's pod was evicted, naming why (w38/m1052); {result} is Render's English evictionReason (\"Size of ephemeral filesystem exceeded the limit of 1GB.\"), shown verbatim in every language as Render shows it",
  },
  "services.eventsReason.job.timed_out": {
    message: "The job hit the 30-day limit and was stopped.",
    description:
      "One-off job failure reason: the job exceeded Render's 30-day deadline (w38/m1052)",
  },
  "services.eventsTypeCronRunStarted": {
    message: "Cron run started",
    description: "Service activity type: cron run started",
  },
  "services.eventsTypeCronRunFinished": {
    message: "Cron run finished",
    description: "Service activity type: cron run finished",
  },
  "services.eventsTypeEnvVarsChanged": {
    message: "Environment variables changed",
    description: "Service activity type: environment variables changed",
  },
  "services.eventsTypeEnvironmentChanged": {
    message: "Environment configuration changed",
    description:
      "Service activity type: environment variables and secret files changed",
  },
  "services.eventsTypeServiceMoved": {
    message: "Service moved",
    description:
      "Service activity type: the service was reassigned between projects or environments (service_moved) — distinct from the env-var fact above",
  },
  "services.eventsProjectChange": {
    message: "Project {from} → {to}",
    description:
      "service_moved detail line: previous and new project name (its id once it no longer exists), or the placement-none placeholder (w4/561)",
  },
  "services.eventsEnvironmentChange": {
    message: "Environment {from} → {to}",
    description:
      "service_moved detail line: previous and new environment name (its id once it no longer exists), or the placement-none placeholder (w4/561)",
  },
  "services.eventsPlacementNone": {
    message: "none",
    description:
      "Placeholder for an absent side of a service_moved event (assigned from / removed to nothing) or of a plan_changed event (no plan before)",
  },
  "services.eventsTypeEnvGroupLinked": {
    message: "Environment group linked",
    description: "Service activity type: environment group linked",
  },
  "services.eventsTypeEnvGroupUnlinked": {
    message: "Environment group unlinked",
    description: "Service activity type: environment group unlinked",
  },
  "services.eventsEnvGroupLinkedNamed": {
    message: "Environment group {name} linked",
    description:
      "Service activity title for env_group_linked naming the group, by its name at the time (w4/563)",
  },
  "services.eventsEnvGroupUnlinkedNamed": {
    message: "Environment group {name} unlinked",
    description:
      "Service activity title for env_group_unlinked naming the group, by its name at the time (w4/563)",
  },
  "services.eventsCustomDomainAddedNamed": {
    message: "Custom domain {name} added",
    description:
      "Service activity title for custom_domain_added naming the domain's hostname (w4/m337)",
  },
  "services.eventsCustomDomainRemovedNamed": {
    message: "Custom domain {name} removed",
    description:
      "Service activity title for custom_domain_removed naming the domain's hostname (w4/m337)",
  },
  "services.eventsCustomDomainVerifiedNamed": {
    message: "Custom domain {name} verified",
    description:
      "Service activity title for custom_domain_verified naming the domain's hostname (w4/m337)",
  },
  "services.eventsDisplayNameChange": {
    message: "Name {from} → {to}",
    description:
      "display_name_changed detail line: the service's name before and after the rename (w4/m337)",
  },
  "services.eventsTypeAutoDeployChanged": {
    message: "Auto-deploy updated",
    description: "Service activity type: auto-deploy setting changed",
  },
  "services.eventsTypeIdleTimeoutChanged": {
    message: "Idle timeout updated",
    description: "Service activity type: idle timeout changed",
  },
  "services.eventsTypeDisplayNameChanged": {
    message: "Display name changed",
    description: "Service activity type: display name changed",
  },
  "services.eventsTypeCustomDomainAdded": {
    message: "Custom domain added",
    description: "Service activity type: custom domain added",
  },
  "services.eventsTypeCustomDomainRemoved": {
    message: "Custom domain removed",
    description: "Service activity type: custom domain removed",
  },
  "services.eventsTypeCustomDomainVerified": {
    message: "Custom domain verified",
    description: "Service activity type: custom domain verified",
  },
  "services.eventsTypeDiskCreated": {
    message: "Disk created",
    description: "Service activity type: persistent disk created",
  },
  "services.eventsTypeDiskUpdated": {
    message: "Disk updated",
    description: "Service activity type: persistent disk updated",
  },
  "services.eventsTypeDiskDeleted": {
    message: "Disk deleted",
    description: "Service activity type: persistent disk deleted",
  },
  "services.eventsTypeDiskSnapshotRestored": {
    message: "Disk snapshot restored",
    description:
      "Service activity type: persistent disk restored from a snapshot",
  },
  "services.eventsTypeNotificationsChanged": {
    message: "Failure notifications updated",
    description: "Service activity type: failure notification setting changed",
  },
  "services.eventsTypeSubdomainPolicyChanged": {
    message: "Platform subdomain updated",
    description: "Service activity type: platform subdomain policy changed",
  },
  "services.eventsTypeStaticSiteChanged": {
    message: "Static site settings changed",
    description: "Service activity type: static-site configuration changed",
  },
  "services.eventsFilterType.autoDeployEnabled": {
    message: "Auto-deploy enabled",
    description: "Events filter option for the auto deploy enabled event type",
  },
  "services.eventsFilterType.autoDeployDisabled": {
    message: "Auto-deploy disabled",
    description: "Events filter option for the auto deploy disabled event type",
  },
  "services.eventsFilterType.autoDeployChanged": {
    message: "Auto-deploy updated (legacy)",
    description: "Events filter option for the auto deploy changed event type",
  },
  "services.eventsFilterType.publishPathChanged": {
    message: "Publish directory changed",
    description: "Events filter option for the publish path changed event type",
  },
  "services.eventsFilterType.routesChanged": {
    message: "Redirects and rewrites changed",
    description: "Events filter option for the routes changed event type",
  },
  "services.eventsFilterType.headersChanged": {
    message: "Headers changed",
    description: "Events filter option for the headers changed event type",
  },
  "services.eventsFilterType.rootDirectoryChanged": {
    message: "Root directory changed",
    description:
      "Events filter option for the root directory changed event type",
  },
  "services.eventsFilterType.dockerfilePathChanged": {
    message: "Dockerfile path changed",
    description:
      "Events filter option for the dockerfile path changed event type",
  },
  "services.eventsFilterType.dockerContextChanged": {
    message: "Docker build context changed",
    description:
      "Events filter option for the docker context changed event type (w8/m128)",
  },
  "services.eventsFilterType.buildFilterChanged": {
    message: "Build filter changed",
    description: "Events filter option for the build filter changed event type",
  },
  "services.eventsFilterType.commandsChanged": {
    message: "Commands changed",
    description: "Events filter option for the commands changed event type",
  },
  "services.eventsFilterType.sourceChanged": {
    message: "Source changed",
    description: "Events filter option for the source changed event type",
  },
  "services.eventsFilterType.preDeployCommandChanged": {
    message: "Pre-deploy command changed",
    description:
      "Events filter option for the pre deploy command changed event type",
  },
  "services.eventsFilterType.maxShutdownDelayChanged": {
    message: "Max shutdown delay changed",
    description:
      "Events filter option for the max shutdown delay changed event type",
  },
  "services.eventsFilterType.deployHookRegenerated": {
    message: "Deploy hook regenerated",
    description:
      "Events filter option for the deploy hook regenerated event type",
  },
  "services.eventsTypeBuildSettingsChanged": {
    message: "Build and deploy settings changed",
    description: "Service activity type: build or deploy configuration changed",
  },
  "services.eventsTypePortChanged": {
    message: "Port changed",
    description: "Service activity type: the service's listening port changed",
  },
  "services.eventsTypeServiceChanged": {
    message: "Service settings changed",
    description: "Fallback service activity type",
  },
  "services.eventsManualDeploy": {
    message: "Manual Deploy",
    description: "Button to trigger a new deploy",
  },
  "services.deployMenuLatestCommit": {
    message: "Deploy latest commit",
    description:
      "Manual Deploy dropdown item, repo-backed service: rebuild and redeploy from the branch's HEAD",
  },
  "services.deployMenuClearCache": {
    message: "Clear build cache & deploy",
    description:
      "Manual Deploy dropdown item (Render parity): rebuild without importing prior build-cache layers when registry caching is enabled; still exports a fresh cache for later deploys",
  },
  "services.deployMenuRestart": {
    message: "Restart service",
    description:
      "Manual Deploy dropdown item: restart on the commit or image that is running; never deploys newer commits",
  },
  "services.deployMenuSpecificCommit": {
    message: "Deploy a specific commit",
    description:
      "Manual Deploy dropdown item, repo-backed service (Render parity): deploy a commit by SHA and turn auto-deploy off",
  },
  "services.deployCommitTitle": {
    message: "Deploy a specific commit",
    description: "Title of the dialog that deploys a commit by SHA",
  },
  "services.deployCommitBody": {
    message: "Deploy your service at a specified commit from any branch.",
    description:
      "Body of the deploy-a-specific-commit dialog. Render's dashboard disables automatic deploys when a specific commit is deployed",
  },
  "services.deployCommitLabel": {
    message: "Commit SHA",
    description:
      "Label of the commit SHA input in the deploy-a-specific-commit dialog",
  },
  "services.deployCommitInvalid": {
    message: "Enter a commit SHA: 7 to 40 hexadecimal characters.",
    description: "Inline error when the entered commit SHA is malformed",
  },
  "services.deployCommitConfirm": {
    message: "Deploy commit",
    description: "Confirm button of the deploy-a-specific-commit dialog",
  },
  "services.deployCommitAutoDeployWarning": {
    message:
      "{autoDeploy} will be disabled for this service to prevent accidental deploys.",
    description:
      "The dialog's warning while auto-deploy is on (Render's copy); {autoDeploy} is the bolded services.deployCommitAutoDeploy",
  },
  "services.deployCommitAutoDeploy": {
    message: "Auto-Deploy",
    description:
      "The setting's name, bolded inside services.deployCommitAutoDeployWarning",
  },
  "services.deployCommitSearchPlaceholder": {
    message: "Input Commit SHA...",
    description:
      "Placeholder of the deploy-a-specific-commit picker's search field (Render's copy)",
  },
  "services.deployCommitListLabel": {
    message: "Select a commit",
    description: "Accessible name of the picker's list of commits",
  },
  "services.deployCommitColumnCommit": {
    message: "Commit",
    description: "Column header of the picker's short commit SHA",
  },
  "services.deployCommitColumnMessage": {
    message: "Message",
    description: "Column header of the picker's commit message",
  },
  "services.deployCommitLoadError": {
    message: "Couldn't load the latest commits.",
    description:
      "The picker could not read the branch's latest commits; a Retry button follows",
  },
  "services.deployCommitEmpty": {
    message: "No commits on {branch} yet.",
    description:
      "The branch has no commits; {branch} is the branch name, set as code",
  },
  "services.deployCommitLookupError": {
    message: "Couldn't look up {ref}.",
    description:
      "Looking up a typed SHA or ref failed; {ref} is the typed text, set as code; a Retry button follows",
  },
  "services.deployCommitNoMatch": {
    message: "No commit matches {ref}.",
    description:
      "The repository has no commit for the typed SHA or ref; {ref} is set as code",
  },
  "services.deployCommitNotACommit": {
    message: "That link isn't a commit. Paste a commit URL.",
    description: "The pasted link is not a commit URL",
  },
  "services.deployCommitNoRecentMatch": {
    message:
      "No recent commit on {branch} matches “{text}”. Search a SHA to find an older commit.",
    description:
      "No listed commit matches the typed words; {branch} is set as code, {text} is the typed text",
  },
  "services.deployCommitLookingUp": {
    message: "Looking up {ref}",
    description: "Screen-reader status while a typed SHA or ref is looked up",
  },
  "services.deployCommitMatches_one": {
    message: "{count} matching commit",
    description:
      "Screen-reader status: how many listed commits match the search (one)",
  },
  "services.deployCommitMatches_other": {
    message: "{count} matching commits",
    description:
      "Screen-reader status: how many listed commits match the search (other)",
  },
  "services.deployCommitRetry": {
    message: "Retry",
    description: "Button that reads the commits again after a failure",
  },
  "services.deployCommitResetSearch": {
    message: "Reset search",
    description: "Button that clears the picker's search",
  },
  "services.restartServiceSuccess": {
    message: "Restart started on the running release.",
    description: "Toast after the header's Restart service is accepted",
  },
  "services.restartServiceError": {
    message: "Couldn't restart the service.",
    description:
      "Toast when the header's Restart service fails and the server gave no reason",
  },
  "services.eventsCancelDeploy": {
    message: "Cancel",
    description: "Button to cancel an in-progress deploy",
  },
  "services.eventsCancelConfirmTitle": {
    message: "Cancel this deploy?",
    description: "Cancel deploy confirm dialog title",
  },
  "services.eventsCancelConfirmBody": {
    message:
      "The in-progress deploy will be stopped. If an earlier deploy succeeded, it stays live; otherwise nothing will be serving. Any changes you saved stay saved and ship with the next deploy.",
    description:
      "Cancel deploy confirm dialog body when it is unknown whether an earlier deploy is live, so both outcomes are stated (w4/334)",
  },
  "services.eventsCancelConfirmBodyFirstDeploy": {
    message:
      "The in-progress deploy will be stopped. This is the service's first deploy, so no version is live yet — canceling leaves the service with nothing serving.",
    description:
      "Cancel deploy confirm dialog body — the service's first deploy, nothing is serving yet (w4/103)",
  },
  "services.eventsRollback": {
    message: "Rollback",
    description: "Button to roll back to a specific deploy",
  },
  "services.eventsRollbackAria": {
    message: "Rollback to {target}",
    description:
      "Accessible name of a deploy row's Rollback control, naming the deploy it restores (w4/m141)",
  },
  "services.eventsCancelDeployAria": {
    message: "Cancel deploy {target}",
    description:
      "Accessible name of a deploy row's Cancel control, naming the deploy (w4/m141)",
  },
  "services.eventsDebug": {
    message: "Debug",
    description:
      "Dropdown trigger on an Instance failed event row opening Logs, Metrics and SSH for that instance (w3/162)",
  },
  "services.eventsDebugAria": {
    message: "Debug instance {instance}",
    description:
      "Accessible name of an Instance failed row's Debug dropdown trigger, naming the instance (w3/162)",
  },
  "services.eventsDebugSsh": {
    message: "SSH",
    description:
      "SSH shell menu item inside an Instance failed event's Debug dropdown (w3/162)",
  },
  "services.eventsConfirmProceed": {
    message: "Proceed",
    description: "Confirm dialog proceed button",
  },
  "services.eventsConfirmCancel": {
    message: "Go Back",
    description: "Confirm dialog cancel button",
  },
  "services.triggerDeploySuccess": {
    message: "Deploy triggered.",
    description: "Toast after triggerDeploy succeeds",
  },
  "services.triggerDeployError": {
    message: "Couldn't trigger deploy.",
    description: "Toast after triggerDeploy fails",
  },
  "services.cancelDeploySuccess": {
    message: "Deploy canceled.",
    description: "Toast after cancelDeploy succeeds",
  },
  "services.cancelDeployError": {
    message: "Couldn't cancel deploy.",
    description: "Toast after cancelDeploy fails",
  },
  "services.rollbackSuccess": {
    message: "Rollback triggered.",
    description: "Toast after rollbackService succeeds",
  },
  "services.rollbackError": {
    message: "Couldn't roll back.",
    description: "Toast after rollbackService fails",
  },
  "services.eventsStatusLive": {
    message: "Live",
    description: "Deploy status: live",
  },
  "services.eventsStatusInProgress": {
    message: "In Progress",
    description: "Deploy status: update_in_progress",
  },
  "services.eventsStatusFailed": {
    message: "Failed",
    description: "Deploy status: update_failed",
  },
  "services.eventsStatusCanceled": {
    message: "Canceled",
    description: "Deploy status: canceled",
  },
  "services.eventsPreDeployRunning": {
    message: "Pre-deploy command running",
    description: "Deploy row: the pre-deploy step is in progress",
  },
  "services.eventsPreDeploySucceeded": {
    message: "Pre-deploy command succeeded",
    description: "Deploy row: the pre-deploy step passed",
  },
  "services.eventsPreDeployCanceled": {
    message: "Pre-deploy command canceled",
    description:
      "Deploy row: the deploy ended (superseded or canceled) while its pre-deploy step was still running",
  },
  "services.eventsPreDeployFailed": {
    message: "Pre-deploy command failed",
    description:
      "Deploy row: the pre-deploy step failed (distinct from a health-check failure)",
  },
  "services.eventsRolledBackFrom": {
    message: "Rolled back from {target}",
    description: "Deploy row: provenance note when trigger=rollback",
  },
  "services.capLimitTitle": {
    message: "Service limit reached",
    description:
      "Alert title when the workspace's service creation cap is hit (w7/m9)",
  },
  "services.capLimitUpgrade": {
    message: "Upgrade plan",
    description: "Upgrade CTA button inside the cap-limit Alert (w7/m9)",
  },
  "services.freeInstanceHoursExhausted": {
    message:
      "You have reached your free instance usage limit for this month. Please select a paid compute plan to continue.",
    description:
      "Create page's form-level error, and the plan review's error on a move to Free, when the workspace's Free instance hours for the month are spent (FREE_INSTANCE_HOURS_EXHAUSTED), Render's own sentence (w4/m725)",
  },
  "services.networkingTitle": {
    message: "Networking",
    description: "Settings Networking card title (w7/m32)",
  },
  "services.networkingDescription": {
    message: "Restrict inbound HTTP traffic to these source CIDRs.",
    description: "Settings Networking card description (w7/m32)",
  },
  "services.networkingScalePlanOnly": {
    message:
      "Inbound IP rules for web services and static sites require the Scale plan or higher. Rules already set stay enforced and can be replaced by the allow-all rule.",
    description:
      "Hint replacing the editable IP rules below the Scale plan (w8/m137)",
  },
  "services.networkingClearAll": {
    message: "Allow all traffic",
    description:
      "Button replacing every inbound IP rule with the allow-all rule below the Scale plan (w8/m137, w8/m157)",
  },
  "services.networkingHint": {
    message:
      "Enter a CIDR block (e.g. 203.0.113.0/24) and press Add. With no rules, all inbound traffic is blocked; the rule 0.0.0.0/0 allows all source IPs.",
    description: "Hint below the CIDR list in the Networking card (w7/m32)",
  },
  "services.networkingOpen": {
    message: "Open to all source IPs",
    description:
      "Shown below the Scale plan when the service has only the allow-all rule (Render default, w7/m32, w8/m157)",
  },
  "services.networkingBlocked": {
    message:
      "No rules: all inbound traffic to this service is blocked. Add 0.0.0.0/0 to allow all source IPs.",
    description:
      "Warning shown when a service's inbound IP rule list is empty, saved or about to be saved (w8/m157)",
  },
  "services.networkingAdd": {
    message: "Add allowlist entry",
    description: "Button to add a CIDR to the draft list (w7/m32)",
  },
  "services.networkingEntryDescription": {
    message: "Description (optional)",
    description: "Placeholder for a service allowlist entry description",
  },
  "services.networkingCIDR": {
    message: "New CIDR block",
    description: "Accessible label for the add-row CIDR input",
  },
  "services.networkingCIDRRule": {
    message: "CIDR block for rule {number}",
    description: "Accessible label for an existing allowlist CIDR row",
  },
  "services.networkingDescriptionLabel": {
    message: "New rule description",
    description: "Accessible label for the add-row description input",
  },
  "services.networkingDescriptionRule": {
    message: "Description for rule {number}",
    description: "Accessible label for an existing allowlist description row",
  },
  "services.networkingInvalid": {
    message: "Enter a valid IPv4 or IPv6 CIDR block.",
    description: "Validation error for an invalid service allowlist CIDR",
  },
  "services.networkingSave": {
    message: "Save allowlist",
    description: "Button to persist the CIDR list (w7/m32)",
  },
  "services.networkingRemove": {
    message: "Remove {cidr}",
    description:
      "Accessible label on the trash icon next to a CIDR tag (w7/m32)",
  },
  "services.networkingMoveUp": {
    message: "Move {cidr} up",
    description: "Accessible label to move an allowlist entry earlier",
  },
  "services.networkingMoveDown": {
    message: "Move {cidr} down",
    description: "Accessible label to move an allowlist entry later",
  },
  "services.networkingSaved": {
    message: "IP allowlist updated",
    description: "Toast on successful setServiceIpAllowList mutation (w7/m32)",
  },
  "services.networkingError": {
    message: "Failed to update IP allowlist. Please try again.",
    description: "Toast on failed setServiceIpAllowList mutation (w7/m32)",
  },
  "services.outboundIpsTitle": {
    message: "Outbound IP Addresses",
    description:
      "Title of the Connect menu's Outbound section, Render's Connect → Outbound tab (w4/m711)",
  },
  "services.outboundIpsLead": {
    message:
      "Network requests from your service to the public internet will come from one of the following IP addresses or ranges.",
    description:
      "First line of the Connect menu's Outbound section, Render's words (w4/m711)",
  },
  "services.outboundIpsDescription": {
    message:
      "Shared egress addresses for this service. They are the tenant pool's current node public IPs and can change as the autoscaler adds or removes nodes.",
    description:
      "Second line of the Connect menu's Outbound section: where bex's shared egress addresses come from (w8/010, w4/m711)",
  },
  "services.outboundIpsCopy": {
    message: "Copy outbound IP addresses",
    description:
      "Accessible label on the copy button for the whole outbound IP list in the Connect menu (w4/m711)",
  },
  "services.outboundIpsCopied": {
    message: "Copied",
    description: "Toast after copying the outbound IP addresses (w8/010)",
  },
  "services.outboundIpsCopyError": {
    message: "Could not copy",
    description:
      "Toast when clipboard write fails for the outbound IP addresses (w8/010)",
  },
  "services.environmentPageDescription": {
    message:
      "Everything this service reads at runtime. Values stay masked until you reveal one.",
    description: "Service Environment page introduction",
  },
  "services.environmentEdit": {
    message: "Edit",
    description: "Enter the coherent service environment draft",
  },
  "services.environmentMaskedValue": {
    message: "Masked secret value",
    description: "Accessible label for an unrevealed secret",
  },
  "services.environmentUnchangedMasked": {
    message: "Unchanged (masked)",
    description: "Placeholder for an opaque unchanged draft value",
  },
  "services.environmentDuplicateKey": {
    message: 'Duplicate key "{key}" is not allowed.',
    description:
      "Draft validation for a variable key or secret file name another row repeats, in Render's words (w4/771); {key} is the repeated name",
  },
  "services.environmentNameRequired": {
    message: "Required",
    description:
      "Draft validation for a blank variable key or secret file name, in Render's words (w4/771)",
  },
  "services.environmentValueRequired": {
    message: "Enter a value for this new variable.",
    description: "Draft validation for a new variable without a value",
  },
  "services.environmentValueNul": {
    message: "Value cannot contain null bytes",
    description:
      "Draft validation under an environment variable value with a NUL byte, in Render's words (w21/047, w4/m739)",
  },
  "services.environmentValueWhitespace": {
    message: "Value cannot be only whitespace",
    description:
      "Draft validation under an environment variable value of only whitespace, in Render's words (w4/m739)",
  },
  "services.environmentValueTooLarge": {
    message:
      "A KEY=value entry can be at most 131,071 bytes: a process cannot start with more. Use a secret file for large payloads.",
    description:
      "Draft validation under an environment variable whose KEY=value entry is over the process limit; the server counts UTF-8 bytes, so a Chinese character is 3 (w21/047)",
  },
  "services.environmentPortInvalid": {
    message:
      "PORT must be a whole number from 1 to 65535, and not 18012, 18013 or 19099, which the platform reserves.",
    description:
      "Draft validation under a PORT environment variable the operator would ignore (w21/047)",
  },
  "services.environmentLimit": {
    message:
      "Environment variables are limited to 500 and 512 KiB in total per service or group.",
    description:
      "Draft validation when the environment variables would exceed bex-api's per-service quota",
  },
  "services.environmentStagedDelete": {
    message: "Will be removed",
    description: "Badge on a staged environment deletion",
  },
  "services.environmentUndo": {
    message: "Undo",
    description: "Undo a staged environment deletion",
  },
  "services.environmentUnsavedTitle": {
    message: "Unsaved changes",
    description: "Combined draft save bar heading",
  },
  "services.environmentRestoredTitle": {
    message: "Restored unsaved changes",
    description:
      "Heading of the banner shown when an unsaved env draft is recovered in this tab, after a reload or a session-expiry sign-in (w3/m80)",
  },
  "services.environmentRestoredBody": {
    message:
      "Your unsaved environment edits were restored. Review them, then save or discard.",
    description:
      "Body of the restored-draft banner. Names no cause: an ordinary reload restores the draft as a sign-in does (w4/337)",
  },
  "services.environmentRestoredDiscard": {
    message: "Discard restored changes",
    description: "Button that throws away a recovered env draft",
  },
  "services.environmentUnsavedVariables_one": {
    message: "{count} variable changed",
    description:
      "Draft variable-operation count, composed with the file count at the call site (singular)",
  },
  "services.environmentUnsavedVariables_other": {
    message: "{count} variables changed",
    description:
      "Draft variable-operation count, composed with the file count at the call site (plural)",
  },
  "services.environmentUnsavedFiles_one": {
    message: "{count} file changed",
    description:
      "Draft file-operation count, composed with the variable count at the call site (singular)",
  },
  "services.environmentUnsavedFiles_other": {
    message: "{count} files changed",
    description:
      "Draft file-operation count, composed with the variable count at the call site (plural)",
  },
  "services.environmentSaveOptions": {
    message: "Environment save options",
    description: "Accessible label for the split save menu",
  },
  "services.environmentSaveOnly": {
    message: "Save only",
    description: "Persist and project without rolling the service",
  },
  "services.environmentSaveDeploy": {
    message: "Save and deploy",
    description: "Persist and roll the current image once",
  },
  "services.environmentSaveRebuild": {
    message: "Save, rebuild, and deploy",
    description: "Persist then start one source build and deploy",
  },
  "services.environmentSave": {
    message: "Save",
    description:
      "The one save button of a suspended service's Environment, which saves without deploying (Render's plain Save, w1/m700)",
  },
  "services.environmentSaveBuild": {
    message: "Save and rebuild",
    description:
      "Build source Environment save choice: persist, then start one build of the build source (Render's Save and rebuild, w1/m700)",
  },
  "services.environmentSaveRebuildApply": {
    message: "Save, rebuild, and apply on next run",
    description:
      "Cron job Environment save choice: persist, rebuild from source, and use the new values from the next run (w1/m700)",
  },
  "services.environmentSaveApply": {
    message: "Save and apply on next run",
    description:
      "Cron job Environment save choice: persist and use the new values from the next run, without a source build (w1/m700)",
  },
  "services.envVarsUpdatedService": {
    message: "Updated environment variables for this service.",
    description:
      "Toast after an Environment save that changed the variables of a service whose type is unknown, Render's fallback; a second line says what the save started or why it could not (w4/793)",
  },
  "services.envVarsUpdatedWebService": {
    message: "Updated environment variables for this web service.",
    description:
      "Toast after an Environment save that changed the variables of a web service, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.envVarsUpdatedPrivateService": {
    message: "Updated environment variables for this private service.",
    description:
      "Toast after an Environment save that changed the variables of a private service, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.envVarsUpdatedBackgroundWorker": {
    message: "Updated environment variables for this background worker.",
    description:
      "Toast after an Environment save that changed the variables of a background worker, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.envVarsUpdatedCronJob": {
    message: "Updated environment variables for this cron job.",
    description:
      "Toast after an Environment save that changed the variables of a cron job, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.envVarsUpdatedStaticSite": {
    message: "Updated environment variables for this static site.",
    description:
      "Toast after an Environment save that changed the variables of a static site, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.envVarsUpdatedBuildSource": {
    message: "Updated environment variables for this build source.",
    description:
      "Toast after an Environment save that changed the variables of a build source, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.envVarsUpdatedEnvGroup": {
    message: "Updated environment variables for this environment group.",
    description:
      "Toast after an environment group's save that changed its variables, Render's; a second line says what the save started or why it could not (w4/801)",
  },
  "services.secretFilesUpdatedService": {
    message: "Updated secret files for this service.",
    description:
      "Toast after an Environment save that changed only the secret files of a service whose type is unknown, Render's fallback; a second line says what the save started or why it could not (w4/793)",
  },
  "services.secretFilesUpdatedWebService": {
    message: "Updated secret files for this web service.",
    description:
      "Toast after an Environment save that changed only the secret files of a web service, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.secretFilesUpdatedPrivateService": {
    message: "Updated secret files for this private service.",
    description:
      "Toast after an Environment save that changed only the secret files of a private service, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.secretFilesUpdatedBackgroundWorker": {
    message: "Updated secret files for this background worker.",
    description:
      "Toast after an Environment save that changed only the secret files of a background worker, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.secretFilesUpdatedCronJob": {
    message: "Updated secret files for this cron job.",
    description:
      "Toast after an Environment save that changed only the secret files of a cron job, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.secretFilesUpdatedStaticSite": {
    message: "Updated secret files for this static site.",
    description:
      "Toast after an Environment save that changed only the secret files of a static site, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.secretFilesUpdatedBuildSource": {
    message: "Updated secret files for this build source.",
    description:
      "Toast after an Environment save that changed only the secret files of a build source, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.secretFilesUpdatedEnvGroup": {
    message: "Updated secret files for this environment group.",
    description:
      "Toast after an environment group's save that changed only its secret files, Render's; a second line says what the save started or why it could not (w4/801)",
  },
  "services.environmentSavedRefreshFailed": {
    message:
      "Environment saved, but this page couldn't refresh. Reload to check the latest values and deployment status.",
    description:
      "A committed environment patch must not be retried because a follow-up read failed",
  },
  "services.envVarsSaveError": {
    message: "Couldn't save environment variables. Your draft is still here.",
    description: "Variables card save failure",
  },
  "services.secretFilesSaveError": {
    message: "Couldn't save secret files. Your draft is still here.",
    description: "Secret Files card save failure",
  },
  "services.environmentDraftStale": {
    message:
      "This environment group may have changed since your draft began, so the draft wasn't saved. Copy anything you need, discard the draft, and edit again to start from the latest version.",
    description:
      "Refusal when a group draft's base revision is no longer current (ENV_GROUP_REVISION_CONFLICT) or predates revision tracking (w4/m161)",
  },
  "services.environmentDiscardTitle": {
    message: "Discard environment changes?",
    description: "Dirty navigation guard title",
  },
  "services.environmentDiscardBody": {
    message: "These changes haven't been saved and will be lost if you leave.",
    description: "Dirty navigation guard explanation",
  },
  "services.environmentKeepEditing": {
    message: "Keep editing",
    description: "Cancel dirty navigation",
  },
  "services.environmentDiscard": {
    message: "Discard and leave",
    description: "Confirm dirty navigation",
  },
  "services.envReveal": {
    message: "Reveal",
    description: "Reveal one masked environment value",
  },
  "services.envRevealOne": {
    message: "Reveal {name}",
    description:
      'aria-label of the per-row Reveal button for one env var or secret file; starts with the visible text "Reveal" (w4/499)',
  },
  "services.envHideOne": {
    message: "Hide {name}",
    description:
      'aria-label of the per-row Hide button for one env var or secret file; starts with the visible text "Hide" (w4/499)',
  },
  "services.envHide": {
    message: "Hide",
    description: "Mask one revealed environment value",
  },
  "services.envCopy": {
    message: "Copy env vars",
    description: "Copy the complete dotenv export",
  },
  "services.envDownload": {
    message: "Download .env",
    description: "Download the complete dotenv export",
  },
  "services.envCreateEnvGroup": {
    message: "Create environment group",
    description:
      "Export menu item: open New Environment Group filled with this service's variables, as Render's does (w4/m739)",
  },
  "services.envCopySuccess": {
    message: "Environment copied",
    description: "Toast after the complete dotenv export is copied",
  },
  "services.envCopyOne": {
    message: "Copy {name}",
    description:
      "aria-label of the per-row copy button for one env var or secret file — distinct from the bulk envCopy dotenv export",
  },
  "services.envCopyOneSuccess": {
    message: "{name} copied",
    description:
      "Toast after one env var value or secret file's contents is copied — distinct from the bulk envCopySuccess",
  },
  "services.envCopyOneError": {
    message: "Couldn't copy to clipboard",
    description: "Toast when the clipboard refuses one copied value",
  },
  "services.envGenerateOne": {
    message: "Generate {name}",
    description: "aria-label of one row's Generate button",
  },
  "services.envAddVariable": {
    message: "Add variable",
    description: "Add one blank draft variable",
  },
  "services.envAddGenerated": {
    message: "Generated secret",
    description: "Add one previewable generated secret",
  },
  "services.envImport": {
    message: "Import from .env",
    description: "Open the dotenv import dialog",
  },
  "services.envAddDatastoreUrl": {
    message: "Datastore URL",
    description:
      "Add variable menu item that opens Render's datastore picker, which adds a Postgres or Key Value URL as a variable (Render's \"Datastore URL\", w4/m1190)",
  },
  "services.envDatastoreBack": {
    message: "Back",
    description:
      "Accessible name of the datastore picker's back button, which returns to the Add variable menu (w4/m1190)",
  },
  "services.envDatastoreSelect": {
    message: "Select a datastore",
    description:
      "Heading of the Add variable › Datastore URL picker (Render's words, w4/m1190)",
  },
  "services.envDatastoreSearchLabel": {
    message: "Datastore search",
    description:
      "Accessible name of the datastore picker's search field (Render's label, w4/m1190)",
  },
  "services.envDatastoreSearchPlaceholder": {
    message: "Search",
    description:
      "Placeholder of the datastore picker's search field (w4/m1190)",
  },
  "services.envDatastoreSearching": {
    message: "Searching datastores...",
    description:
      "Datastore picker while the workspace's Postgres and Key Value lists load (Render's words, w4/m1190)",
  },
  "services.envDatastoreSameDataCenter": {
    message: "Same data center (internal URL)",
    description:
      "Datastore picker group: datastores in the service's data center, which add their Internal URL. Render's \"Same region (internal URL)\", naming the data center as bex's dashboard does where Render's names a region (ADR128, w4/m1190)",
  },
  "services.envDatastoreOtherDataCenter": {
    message: "Other data center (external URL)",
    description:
      'Datastore picker group: datastores in another data center, which add their External URL. Render\'s "Cross-region (external URL)" (ADR128, w4/m1190)',
  },
  "services.envDatastoreNoResults": {
    message: "No results for “{query}”",
    description:
      "Datastore picker empty state heading when a search matches nothing; {query} is the search text (Render's words, w4/m1190)",
  },
  "services.envDatastoreMightBe": {
    message: "Your datastore might be:",
    description:
      "Datastore picker empty state: lead-in to the reasons a datastore is not listed (Render's words, w4/m1190)",
  },
  "services.envDatastoreSuspended": {
    message: "Suspended",
    description:
      "Datastore picker empty state reason: the datastore is suspended (w4/m1190)",
  },
  "services.envDatastoreRestricted": {
    message: "In an {isolated} and/or {protected} environment",
    description:
      "Datastore picker empty state reason (Render's words, w4/m1190); {isolated} is envDatastoreIsolated and {protected} envDatastoreProtected, each linked to the projects and environments docs",
  },
  "services.envDatastoreIsolated": {
    message: "isolated",
    description:
      "Linked word in envDatastoreRestricted: an environment that blocks cross-environment traffic (w4/m1190)",
  },
  "services.envDatastoreProtected": {
    message: "protected",
    description:
      "Linked word in envDatastoreRestricted: a protected environment, whose datastores only an Admin may read (w4/m1190)",
  },
  "services.envDatastoreUngrouped": {
    message: "Ungrouped services",
    description:
      "Datastore picker row: the datastore is in no project or environment (Render's words, w4/m1190)",
  },
  "services.envDatastoreUrlError": {
    message:
      "This datastore’s URL could not be read, so its variable was added without a value.",
    description:
      "Toast when reading a chosen datastore's connection URL failed: its variable is added without a value, as Render's editor adds it (w4/m1190)",
  },
  "services.envExternalUrlWarning": {
    message:
      "This variable references an External URL. Those should only be used from {link} of bex.",
    description:
      "Warning under an Environment Variables row whose value holds a bex Postgres or Key Value External URL in the service's own region, Render's sentence with bex for Render (w1/m699); {link} is envExternalUrlOutside, linked to the datastore docs' external connections section",
  },
  "services.envExternalUrlOutside": {
    message: "services outside",
    description:
      "The linked words in envExternalUrlWarning (Render links these two words); in other languages, whatever phrase reads naturally as the link",
  },
  "services.envUseInternalUrl": {
    message: "Use Internal URL",
    description:
      "Button beside the External URL warning: opens Review fix, which offers the datastore's Internal URL (w1/m699)",
  },
  "services.envReviewFixTitle": {
    message: "Review fix",
    description:
      "Title of the dialog showing a variable's current value over the Internal URL that would replace it (w1/m699)",
  },
  "services.envReviewFixUpdate": {
    message: "Update",
    description:
      "Review fix dialog's confirm button: puts the Internal URL in the draft; the editor's Save writes it",
  },
  "services.oidcRecommendationTitle": {
    message: "Use OIDC for more secure authentication",
    description:
      "Title of the Managed OIDC recommendation under an Environment card holding long-lived OpenAI, Anthropic, AWS or Google Cloud credentials, Render's words (w1/m701)",
  },
  "services.oidcRecommendationBodyApiKeys": {
    message:
      "You're using long-lived {providers} API keys. For better security, we recommend switching to bex-managed OIDC to use short-lived credentials that rotate automatically.",
    description:
      "The recommendation's text when every provider found is OpenAI or Anthropic (Render says \"API keys\" then); {providers} is the providers' names joined in the viewer's language, e.g. \"OpenAI and Anthropic\"; Render's sentence with bex for Render (w1/m701)",
  },
  "services.oidcRecommendationBodyKeys": {
    message:
      "You're using long-lived {providers} keys. For better security, we recommend switching to bex-managed OIDC to use short-lived credentials that rotate automatically.",
    description:
      "The recommendation's text when an AWS or Google Cloud credential is among those found (Render says \"keys\" then); {providers} is the providers' names joined in the viewer's language, e.g. \"AWS, Google Cloud, and OpenAI\"; Render's sentence with bex for Render (w1/m701)",
  },
  "services.oidcRecommendationSetUp": {
    message: "Set up OIDC",
    description:
      "The recommendation's link to bex's Managed OIDC setup page when one provider is found (w1/m701)",
  },
  "services.oidcRecommendationSetUpProvider": {
    message: "Set up {provider}",
    description:
      "One link per provider to its section of bex's Managed OIDC setup page when several are found; {provider} is the provider's name, e.g. AWS (w1/m701)",
  },
  "services.oidcRecommendationDismiss": {
    message: "Dismiss",
    description:
      "Accessible name of the button that dismisses the OIDC recommendation for the providers it names, in this browser (w1/m701)",
  },
  "services.envImportTitle": {
    message: "Add from .env",
    description: "Dotenv import dialog title, Render's (w4/771)",
  },
  "services.envImportDescription": {
    message:
      "Paste your .env contents to add multiple environment variables at once. Read the {docs} for correct syntax.",
    description:
      "Dotenv import dialog explanation, Render's sentence (w4/771); {docs} is the envImportDocsLink link to the environment variables docs",
  },
  "services.envImportDocsLink": {
    message: "docs",
    description:
      "Dotenv import dialog: the link text of envImportDescription's {docs}, opening the environment variables docs (w4/771)",
  },
  "services.envImportTextLabel": {
    message: "Dotenv contents",
    description: "Accessible label for the dotenv import textarea",
  },
  "services.envImportPlaceholder": {
    message: "KEY_1=VALUE_1\nKEY_2=VALUE_2\nKEY_3=VALUE_3",
    description: "Dotenv import textarea placeholder, Render's (w4/771)",
  },
  "services.envImportChooseFile": {
    message: "Choose a file",
    description: "Dotenv file picker button",
  },
  "services.envImportAdd": {
    message: "Add variables",
    description: "Stage parsed dotenv variables",
  },
  "services.envImportReading": {
    message: "Reading file…",
    description:
      "Status while a chosen dotenv file is being read; Add waits for it",
  },
  "services.envImportFileError": {
    message: "Choose a readable text file no larger than 1 MiB.",
    description: "Dotenv file read or size error",
  },
  "services.envImportInvalid": {
    message: "Invalid .env file",
    description:
      "Dotenv import error: no line of the text is an assignment, in Render's words (w4/m739)",
  },
  "services.secretFileUpload": {
    message: "Upload files",
    description: "Stage multiple local text files",
  },
  "services.secretFileUnreadContent": {
    message:
      "This file is larger than 10 MiB, so its contents were not read. Remove it, or replace its contents here.",
    description:
      "Secret-file contents dialog: an uploaded file over the 10 MiB read guard was added unread (w4/804)",
  },
  "services.secretFileContentRequired": {
    message: "Add contents for this new file.",
    description: "Draft validation for missing new-file content",
  },
  "services.secretFileLimit": {
    message:
      "Secret files are limited to 500 per service or group, and their combined size to 1 MiB.",
    description:
      "Draft validation when the secret files would exceed bex-api's per-service quota: 500 files, 1 MiB of contents (names not counted), Render's 1 MB (w4/m363)",
  },
  "services.secretFileViewContent": {
    message: "View contents",
    description: "Reveal or inspect secret-file contents in a dialog",
  },
  "services.secretFileViewContentOne": {
    message: "View contents of {name}",
    description:
      "Accessible name for View contents once the file has a name (m101/t013)",
  },
  "services.secretFileViewSecretFile": {
    message: "View secret file",
    description:
      "Read-only linked environment group row button to open a secret file's contents (Render's View secret file)",
  },
  "services.secretFileViewSecretFileOne": {
    message: "View secret file {name}",
    description:
      "Accessible name for View secret file naming the file (starts with the visible label)",
  },
  "services.secretFileEditContent": {
    message: "Edit contents",
    description: "Edit staged secret-file contents in a dialog",
  },
  "services.secretFileEditContentOne": {
    message: "Edit contents of {name}",
    description:
      "Accessible name for Edit contents once the file has a name (m101/t013)",
  },
  "services.secretFileContentDialogTitle": {
    message: "Contents of {name}",
    description: "Secret-file content dialog title",
  },
  "services.secretFileContentDialogDescription": {
    message:
      "This file is mounted read-only at /etc/secrets after the next deploy.",
    description: "Secret-file content dialog explanation",
  },
  "services.secretFileContentDialogDescriptionDocker": {
    message:
      "This file is mounted read-only at /etc/secrets after the next deploy. A Docker build also finds it in the root of its build context: list it in .dockerignore to keep it out of your image.",
    description:
      "Secret-file content dialog explanation for a Docker-runtime service: the build context also receives the file, as on Render (w8/253)",
  },
  "services.secretFileLoadingContent": {
    message: "Loading contents…",
    description: "Secret-file content reveal progress",
  },
  "services.secretFileContentDone": {
    message: "Done",
    description: "Close and stage secret-file content edits",
  },
  "services.secretFileUntitled": {
    message: "untitled file",
    description: "Fallback title for a new unnamed secret file",
  },
  "services.secretFileDelete": {
    message: "Delete secret file",
    description: "Accessible label for a staged secret-file deletion",
  },
  "services.secretFileDeleteOne": {
    message: "Delete secret file {name}",
    description:
      "Accessible name for Delete secret file once the file has a name (m101/t013)",
  },
  "services.envGroupsLinkedTitle": {
    message: "Linked Environment Groups",
    description: "Service-side environment group card title",
  },
  "services.envGroupsLinkedCount": {
    message: "Linked ({count})",
    description: "Count of groups linked to this service",
  },
  "services.envGroupsAvailableCount": {
    message: "Available to link ({count})",
    description: "Count of groups available to link",
  },
  "services.envGroupsNoneLinked": {
    message: "No environment groups are linked to this service.",
    description: "Service group empty linked state",
  },
  "services.envGroupsAvailableTitle": {
    message: "Available to link",
    description:
      "Available-groups heading while the service's environment is still resolving (no count yet)",
  },
  "services.envGroupsScopeLoading": {
    message: "Checking which groups share this service's environment…",
    description:
      "Available groups wait for the service's environment scope (w4/217)",
  },
  "services.envGroupsOrderReading": {
    message: "Confirming which linked group wins…",
    description:
      "Link order is being re-read after a link change; no winner is claimed until it lands (w4/322)",
  },
  "services.envGroupsOrderFailed": {
    message:
      "Linked, but couldn't confirm which group wins. Reload the order to see it.",
    description:
      "The post-write Server read failed; the write stands, precedence stays unclaimed until a retry succeeds (w4/322)",
  },
  "services.envGroupsScopeError": {
    message: "Couldn't check which groups this service can link.",
    description:
      "Scope index failed; nothing is offered until a retry succeeds (w4/217)",
  },
  "services.envGroupsScopeEnvironmentMissing": {
    message:
      "This service's environment isn't in the loaded environment list, so no groups are offered to link. Try again to refresh it.",
    description:
      "The service reports an Environment the authorized scope index lacks even after a refresh; never falls back to Workspace (w4/220)",
  },
  "services.envGroupsNoneInScope": {
    message:
      "No unlinked groups share this service's environment. Create one here, or move a group into this environment.",
    description:
      "Unlinked groups exist, but none in this service's environment scope (w4/217)",
  },
  "services.envGroupsNoneAvailable": {
    message: "Every workspace environment group is already linked.",
    description: "Service group empty available state",
  },
  "services.envGroupsNoneAvailableCreate": {
    message:
      "No workspace environment groups yet. Create one from this service's variables and secret files.",
    description: "Service group create-first empty state",
  },
  "services.envEditingTitle": {
    message: "Editing environment variables",
    description:
      "Variables card footer title while the draft is open and holds no change yet (says Unsaved changes once it does)",
  },
  "services.secretFilesEditingTitle": {
    message: "Editing secret files",
    description:
      "Secret Files card footer title while the draft is open and holds no change yet (says Unsaved changes once it does)",
  },
  "services.environmentNoChanges": {
    message: "No changes yet.",
    description:
      "Edit bar line while the open environment draft holds no change: what to do next",
  },
  "services.envAddOptions": {
    message: "More ways to add a variable",
    description:
      "Accessible name of the chevron beside Add variable that opens the other ways to add (generated secret, .env import)",
  },
  "services.secretFilesReloadWithVariables": {
    message: "They reload with the variables when you try again above.",
    description:
      "Secret Files card line when both lists failed to load: the variables card's Try again reloads the files too, so this card has no button of its own",
  },
  "services.createSubmitWeb": {
    message: "Deploy web service",
    description:
      "Create-wizard submit button for a web service (Render's 'Deploy web service')",
  },
  "services.createSubmitPrivate": {
    message: "Deploy private service",
    description: "Create-wizard submit button for a private service",
  },
  "services.createSubmitWorker": {
    message: "Deploy background worker",
    description: "Create-wizard submit button for a background worker",
  },
  "services.createSubmitCron": {
    message: "Deploy cron job",
    description:
      "Create-wizard submit button for a cron job (Render's 'Deploy cron job')",
  },
  "services.createSubmitStatic": {
    message: "Deploy static site",
    description: "Create-wizard submit button for a static site",
  },
  "services.createSourceEdit": {
    message: "Edit",
    description:
      "Button on the chosen repository's summary row that reopens the source picker",
  },
  "services.createSourceEditLabel": {
    message: "Change source",
    description:
      "Accessible name of the Edit button on the chosen repository's summary row ({repo} = owner/name)",
  },
  "services.createBlockedSource": {
    message: "Choose a source to continue.",
    description:
      "Create-wizard action bar: why Deploy is held while no source is chosen",
  },
  "services.createFieldNameDescription": {
    message: "A unique name for this service.",
    description: "Create-wizard Name row description",
  },
  "services.createFieldRuntimeDescription": {
    message: "Choose the runtime environment for this service.",
    description: "Create-wizard Language/runtime row description",
  },
  "services.createFieldBranchDescription": {
    message: "The Git branch to build and deploy.",
    description: "Create-wizard Branch row description",
  },
  "services.createFieldBuildCommandDescription": {
    message: "This command builds your app before each deploy.",
    description:
      "Create-wizard Build Command row description (native runtimes)",
  },
  "services.createFieldStartCommandDescription": {
    message: "This command starts your app with each deploy.",
    description: "Create-wizard Start Command row description",
  },
  "services.createFieldDockerCommandDescription": {
    message:
      "Optionally override your Dockerfile's CMD and ENTRYPOINT instructions with a different command to start your service.",
    description: "Create-wizard Docker Command row description (Advanced)",
  },
  "services.createFieldPlanDescription": {
    message:
      "The instance your service runs on. You can change it at any time.",
    description: "Create-wizard compute plan row description",
  },
  "services.createEnvVarsDescription": {
    message:
      "Set environment-specific config and secrets (such as API keys), then read those values from your code.",
    description: "Create-wizard Environment Variables card description",
  },
  "services.createBlockedPublishPath": {
    message: "Enter a publish directory to continue.",
    description:
      "Create-wizard action bar: Deploy is held until a static site has a publish directory",
  },
  "services.createBlockedSchedule": {
    message: "Enter a valid schedule to continue.",
    description:
      "Create-wizard action bar: Deploy is held until a cron job has a valid schedule",
  },
  "services.createBlockedCommands": {
    message: "Enter the build and start commands to continue.",
    description:
      "Create-wizard action bar: Deploy is held until the native runtime's build and start commands are filled",
  },
  "services.createBlockedPort": {
    message: "Enter a valid port to continue.",
    description:
      "Create-wizard action bar: Deploy is held while the port is out of range",
  },
  "services.createBlockedDisk": {
    message: "Enter a valid disk mount path and size to continue.",
    description:
      "Create-wizard action bar: Deploy is held while a drafted disk has no valid mount path or size (w4/m652)",
  },
  "services.createBuildSourceAutoDeployHint": {
    message:
      "Automatically deploy this service whenever a new build of the linked Build Source succeeds.",
    description:
      "Create service wizard: Auto-Deploy toggle description when creating from a Build Source",
  },
  "services.buildSourceKindGit": {
    message: "Git repository",
    description: "Badge or label for a git-backed Build Source",
  },
  "services.buildSourceKindImage": {
    message: "Container image",
    description: "Badge or label for an image-backed Build Source",
  },
  "services.sourceBuildSourceIdLabel": {
    message: "Build Source ID",
    description: "Accessible field name for copying a Build Source ID",
  },
  "services.sourceBuildSourceIdCopied": {
    message: "Build Source ID copied",
    description: "Toast shown after copying a Build Source ID",
  },
  "services.sourceBuildSourceIdCopyFailed": {
    message: "Couldn't copy the Build Source ID",
    description: "Toast shown when copying a Build Source ID fails",
  },
  "services.deployMenuLatestReference": {
    message: "Deploy latest reference",
    description:
      'Manual Deploy dropdown item, image-backed service (Render\'s "Deploy latest reference"): re-pull the saved image tag',
  },
  "services.deployMenuManageBuilds": {
    message: "Manage builds",
    description:
      "Manual Deploy dropdown item for a Build-Source-linked service: a link to its Build Source's builds",
  },
  "services.deployMenuMinutesUsedUp": {
    message: "Your workspace has used up its pipeline minutes.",
    description:
      "Tooltip on a Manual Deploy item disabled because the workspace's pipeline minutes are spent, for a Build-Source-linked service (Render's text)",
  },
  "services.deployCancelTitle": {
    message: "Cancel in-progress deploy?",
    description:
      "Title of the dialog Manual Deploy opens under the Override policy while a deploy is in progress",
  },
  "services.deployCancelBody": {
    message:
      "Another {deploy} is in progress. Triggering a new deploy will cancel the in-progress deploy.",
    description:
      "Body of that dialog; {deploy} is a link to the in-progress deploy named by services.deployCancelDeployLink",
  },
  "services.deployCancelDeployLink": {
    message: "deploy",
    description: "The link text inside services.deployCancelBody",
  },
  "services.deployCancelPolicy": {
    message:
      "To instead wait for the in-progress deploy to complete, you can change your workspace's {policy}.",
    description:
      "Second line of that dialog; {policy} is a link to Workspace Settings named by services.deployCancelPolicyLink",
  },
  "services.deployCancelPolicyLink": {
    message: "overlapping deploy policy",
    description: "The link text inside services.deployCancelPolicy",
  },
  "services.deployCancelNeverMind": {
    message: "Never mind",
    description: "Cancel button of that dialog: triggers nothing",
  },
  "services.deployCancelConfirm": {
    message: "Confirm",
    description:
      "Confirm button of that dialog: triggers the deploy and cancels the one in progress",
  },
  "services.deployQueuedToast": {
    message: "Deploy will start after the current deploy completes.",
    description:
      "Info toast when Manual Deploy's deploy waits behind the one in progress (Overlapping Deploy Policy Wait)",
  },
  "services.deployQueuedView": {
    message: "View service deploys.",
    description: "Action on that toast: opens the service's Deploys list",
  },
  "services.deployMenuLatestBuild": {
    message: "Deploy latest build",
    description:
      "Manual Deploy dropdown item for a Build-Source-linked service: deploy the latest succeeded build from the Build Source",
  },
  "services.deployMenuSpecificBuild": {
    message: "Deploy a specific build…",
    description:
      "Manual Deploy dropdown item for a Build-Source-linked service: pick a specific succeeded build (bld-…) to deploy",
  },
  "services.deployBuildTitle": {
    message: "Deploy a specific build",
    description: "Title of the dialog to pick a specific Build Source build",
  },
  "services.deployBuildBody": {
    message:
      "Choose a succeeded build from the linked Build Source to deploy to this service.",
    description:
      "Description in the dialog to pick a specific Build Source build",
  },
  "services.deployBuildConfirm": {
    message: "Deploy build",
    description: "Confirm button label in the deploy-a-specific-build dialog",
  },
  "services.deployBuildListLabel": {
    message: "Builds from the linked Build Source",
    description:
      "Accessible label for the build list inside the deploy-a-specific-build dialog",
  },
  "services.deployBuildEmpty": {
    message:
      "This Build Source has no builds yet. Trigger a build on the Build Source first.",
    description:
      "Empty state in the deploy-a-specific-build dialog when no builds exist",
  },
  "services.deployBuildLoadError": {
    message: "Couldn't load builds for this Build Source.",
    description:
      "Error message in the deploy-a-specific-build dialog when fetching builds fails",
  },
  "services.deployBuildNoSucceeded": {
    message: "No succeeded builds are ready to deploy yet.",
    description:
      "Notice in the deploy-a-specific-build dialog when builds exist but none succeeded",
  },
  "services.buildStatusCreated": {
    message: "Queued",
    description: "Build Source build status badge: created/queued",
  },
  "services.buildStatusInProgress": {
    message: "Building",
    description: "Build Source build status badge: in_progress",
  },
  "services.buildStatusSucceeded": {
    message: "Succeeded",
    description: "Build Source build status badge: succeeded",
  },
  "services.buildStatusFailed": {
    message: "Failed",
    description: "Build Source build status badge: failed",
  },
  "services.buildStatusCanceled": {
    message: "Canceled",
    description: "Build Source build status badge: canceled",
  },
  "services.navJobs": {
    message: "One-Off Jobs",
    description:
      "Service-detail nav item: Render's One-Off Jobs page, under Manage (w6/m999)",
  },
  "services.jobsEmptyTitle": {
    message: "One-off jobs",
    description:
      "Title of the One-Off Jobs page's empty state (Render's words, w6/m999)",
  },
  "services.jobsEmptyDescription": {
    message: "Run standalone actions using this service's latest build image.",
    description:
      "First sentence of the One-Off Jobs empty state, before its Learn more link (Render's words, w6/m999)",
  },
  "services.jobsLearnMore": {
    message: "Learn more.",
    description:
      "Link in the One-Off Jobs empty state to the docs (Render's words, w6/m999)",
  },
  "services.jobsEmptyLine": {
    message: "There are no one-off jobs for this {type}.",
    description:
      "Second line of the One-Off Jobs empty state; {type} is the service type's name in lower case (Render's words, w6/m999)",
  },
  "services.jobsLoadFailed": {
    message: "Something went wrong while loading one-off jobs for this {type}.",
    description:
      "Warning on the One-Off Jobs page when the list could not be read; {type} is the service type's name (Render's words, w6/m999)",
  },
  "services.jobsThisService": {
    message: "service",
    description:
      "The word for the service while its type is not known yet, in services.jobsLoadFailed (w6/m999)",
  },
  "services.jobsMore": {
    message: "Want to see more one-off jobs? Fetch them via the {link}.",
    description:
      "Note under a full page of 100 jobs (Render's words, w6/m999); {link} is a link whose text is services.jobsMoreLink",
  },
  "services.jobsMoreLink": {
    message: "API",
    description:
      "Link text inside services.jobsMore, to the list-jobs API docs (w6/m999)",
  },
  "services.jobStatusPending": {
    message: "Pending",
    description:
      "One-off job status badge: created, not started (Render's words, w6/m999)",
  },
  "services.jobStatusRunning": {
    message: "Running",
    description:
      "One-off job status badge: started, not finished (Render's words, w6/m999)",
  },
  "services.jobStatusSucceeded": {
    message: "Succeeded",
    description:
      "One-off job status badge: finished with exit 0 (Render's words, w6/m999)",
  },
  "services.jobStatusFailed": {
    message: "Failed",
    description:
      "One-off job status badge: finished with an error (Render's words, w6/m999)",
  },
  "services.jobStatusCanceled": {
    message: "Canceled",
    description: "One-off job status badge: canceled (Render's words, w6/m999)",
  },
  "services.jobStatusUnknown": {
    message: "Unknown",
    description:
      "One-off job status badge: finished with a status the page does not know (Render's words, w6/m999)",
  },
  "services.jobFieldId": {
    message: "Job ID",
    description:
      "Label of a one-off job's id in its open row (Render's words, w6/m999)",
  },
  "services.jobFieldPlan": {
    message: "Plan ID",
    description:
      "Label of a one-off job's plan id in its open row (Render's words, w6/m999)",
  },
  "services.jobFieldCommand": {
    message: "Start command",
    description:
      "Label of a one-off job's start command in its open row (Render's words, w6/m999)",
  },
  "services.jobFieldCreated": {
    message: "Created",
    description:
      "Label of when a one-off job was created in its open row (Render's words, w6/m999)",
  },
  "services.jobFieldStarted": {
    message: "Started",
    description:
      "Label of when a one-off job started in its open row (Render's words, w6/m999)",
  },
  "services.jobFieldFinished": {
    message: "Finished",
    description:
      "Label of when a one-off job finished in its open row (Render's words, w6/m999)",
  },
  "services.jobErrorTitle": {
    message: "Error",
    description:
      "Label of the critical notice above a failed one-off job's logs, carrying the job's failure reason (Render's word, w6/265)",
  },
  "services.jobLogsExpired_one": {
    message: "Job logs are only retained for {count} day.",
    description:
      "Notice in a one-off job's open row in place of its logs when the job is older than the workspace plan's log retention; count is that plan's days (w6/265, after Render's 7-day notice)",
  },
  "services.jobLogsExpired_other": {
    message: "Job logs are only retained for {count} days.",
    description:
      "Notice in a one-off job's open row in place of its logs when the job is older than the workspace plan's log retention; count is that plan's days (w6/265, after Render's 7-day notice)",
  },
  "services.jobLogsExpiredStreams": {
    message: "Use {link} to ship logs in real time to your logging provider.",
    description:
      "Second sentence of the expired-logs notice in a one-off job's open row, after Render's 'Use Log Streams to ship logs in real time to your logging provider.' (w2/m1102); {link} is services.jobLogsExpiredStreamsLink, linking /observability#log-streams",
  },
  "services.jobLogsExpiredStreamsLink": {
    message: "Log Streams",
    description:
      "Link text inside services.jobLogsExpiredStreams: Render's name for the Log Streams page",
  },
  "services.jobCopyFailed": {
    message: "Could not copy to the clipboard.",
    description: "Toast when copying a one-off job's field failed (w6/m999)",
  },
  "services.upgradeJobsTitle": {
    message: "Enable One-Off Jobs",
    description:
      "Title of the upgrade dialog a Free service's One-Off Jobs tab opens (Render's \"Enable One-Off Jobs\", w6/m999)",
  },
  "services.upgradeJobsUnsupported": {
    message: "One-off jobs are not supported for free compute plans.",
    description:
      "Why a Free service has no one-off jobs, the first sentence of the One-Off Jobs tab's upgrade dialog (Render's words, w6/m999); fills {unsupported} in services.upgradeBody",
  },
  "services.upgradeIncludesJobs": {
    message: "One-off jobs",
    description:
      'List line in the upgrade dialog: Starter can run one-off jobs (Render\'s "One-off jobs", w6/m999)',
  },
};

export default enServices;
