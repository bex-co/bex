import type { TranslationEntry } from "@/i18n";

const enAgentAutomations: Record<string, TranslationEntry> = {
  "agentAutomations.pageTitle": {
    message: "Automations",
    description:
      "Page title and sidebar label of the scheduled agent automations page",
  },
  "agentAutomations.detailTitle": {
    message: "Automation",
    description: "Browser tab title of one automation's page",
  },
  "agentAutomations.pageDescription": {
    message:
      "Start an agent session on a schedule. Each run uses the task and settings you save here.",
    description: "Automations list page description",
  },
  "agentAutomations.create": {
    message: "Create automation",
    description:
      "Create automation button on the list page and in the empty state",
  },
  "agentAutomations.createTitle": {
    message: "Create automation",
    description: "Heading of the create form",
  },
  "agentAutomations.editTitle": {
    message: "Edit automation",
    description: "Heading of the edit form",
  },
  "agentAutomations.createSubmit": {
    message: "Create automation",
    description: "Create form submit button",
  },
  "agentAutomations.editSubmit": {
    message: "Save changes",
    description: "Edit form submit button",
  },
  "agentAutomations.createDenied": {
    message:
      "Only members with the developer role or higher can create automations.",
    description: "Create page notice for a member who cannot create",
  },
  "agentAutomations.backToList": {
    message: "Back to automations",
    description: "Accessible label of the back link to the automations list",
  },
  "agentAutomations.backToAutomation": {
    message: "Back to the automation",
    description: "Button returning from the edit page to the automation's page",
  },
  "agentAutomations.tabMine": {
    message: "Mine",
    description: "List tab: automations the viewer created",
  },
  "agentAutomations.tabAll": {
    message: "All",
    description: "List tab: every automation in the workspace",
  },
  "agentAutomations.emptyMineTitle": {
    message: "You have no automations yet",
    description: "Empty state title on the Mine tab",
  },
  "agentAutomations.emptyAllTitle": {
    message: "This workspace has no automations yet",
    description: "Empty state title on the All tab",
  },
  "agentAutomations.emptyBody": {
    message:
      "An automation starts an agent session on a schedule, such as every weekday at 09:00, with the task, repository and limits you choose.",
    description: "Empty state explanation",
  },
  "agentAutomations.loadMore": {
    message: "Load more",
    description: "Load the next page of automations or runs",
  },
  "agentAutomations.loadFailed": {
    message: "Couldn't load automations.",
    description: "Load error",
  },
  "agentAutomations.retry": {
    message: "Retry",
    description: "Retry button on a load error",
  },
  "agentAutomations.forbidden": {
    message:
      "Only members with the developer role or higher can use automations.",
    description: "Load error for a member without access",
  },
  "agentAutomations.notFound": {
    message: "This automation doesn't exist or was deleted.",
    description: "Load error for a missing automation",
  },
  "agentAutomations.noTrigger": {
    message: "No schedule",
    description: "Row text when an automation has no schedule",
  },
  "agentAutomations.nextRun": {
    message: "Next run",
    description: "Label before the next run time",
  },
  "agentAutomations.lastRun": {
    message: "Last run",
    description: "Label before the last run time",
  },
  "agentAutomations.neverRun": {
    message: "never",
    description: "Last run value when it has not run",
  },
  "agentAutomations.lastSession": {
    message: "View session",
    description: "Link to the session the last run started",
  },
  "agentAutomations.pauseLabel": {
    message: "Pause {name}",
    description: "Accessible name of the switch that pauses an automation",
  },
  "agentAutomations.resumeLabel": {
    message: "Resume {name}",
    description: "Accessible name of the switch that resumes an automation",
  },
  "agentAutomations.pausedBadge": {
    message: "Paused",
    description: "Badge on an automation a person paused",
  },
  "agentAutomations.ended": {
    message: "Ended",
    description: "Badge on an automation with no future run",
  },
  "agentAutomations.active": {
    message: "Active",
    description: "Status of a running automation",
  },
  "agentAutomations.paused.repeated_failures": {
    message: "Paused: repeated failures",
    description: "Badge: paused by the platform after repeated failed runs",
  },
  "agentAutomations.paused.creator_lost_access": {
    message: "Paused: creator lost access",
    description:
      "Badge: paused because the creator can no longer start sessions",
  },
  "agentAutomations.paused.template_invalid": {
    message: "Paused: template invalid",
    description:
      "Badge: paused because the session template no longer validates",
  },
  "agentAutomations.paused.app_disconnected": {
    message: "Paused: connected app disconnected",
    description:
      "Badge: paused because the connected app that set it up was disconnected",
  },
  "agentAutomations.paused.unknown": {
    message: "Paused by the platform",
    description: "Badge for a pause reason this version does not know",
  },
  "agentAutomations.pausedExplain.repeated_failures": {
    message:
      "This automation was paused after {failures} failed runs in a row. Check the run history, fix the cause, then resume it.",
    description: "Explanation on the detail page for a repeated-failures pause",
  },
  "agentAutomations.pausedExplain.creator_lost_access": {
    message:
      "The member who created this automation no longer has access to start sessions. A workspace admin can take it over, which resumes it.",
    description:
      "Explanation on the detail page for a creator-lost-access pause",
  },
  "agentAutomations.pausedExplain.template_invalid": {
    message:
      "The session template no longer passes validation, for example because a secret or model setting changed. Its creator can edit it, then resume it.",
    description: "Explanation on the detail page for a template-invalid pause",
  },
  "agentAutomations.pausedExplain.app_disconnected": {
    message:
      "The connected app that created or last changed this automation was disconnected. Check what it runs, then resume it to keep it on schedule.",
    description: "Explanation on the detail page for an app-disconnected pause",
  },
  "agentAutomations.pausedExplain.unknown": {
    message:
      "The platform paused this automation. Resume it once the cause is fixed.",
    description: "Explanation for a pause reason this version does not know",
  },
  "agentAutomations.pausedToast": {
    message: "Paused {name}.",
    description: "Toast after pausing an automation",
  },
  "agentAutomations.resumedToast": {
    message: "Resumed {name}.",
    description: "Toast after resuming an automation",
  },
  "agentAutomations.resumeTimePast": {
    message:
      "{name} can't be resumed: the time it was set to run has passed. Edit it and choose another time, then resume it.",
    description:
      "Toast when Resume is refused for an automation that runs once and whose time has passed, whether it ran or not",
  },
  "agentAutomations.resumeEnded": {
    message:
      "{name} can't be resumed: its schedule has no run left before its end date. Edit it and choose a later end date, then resume it.",
    description:
      "Toast when Resume is refused because the schedule's end date has passed, or comes before the next run",
  },
  "agentAutomations.runStartedToast": {
    message: "{name} started a session.",
    description: "Toast after Run now started a session",
  },
  "agentAutomations.runSettledToast": {
    message: "Ran {name}: {outcome}.",
    description: "Toast after Run now ended with an outcome other than started",
  },
  "agentAutomations.tookOverToast": {
    message: "You now own {name}.",
    description: "Toast after an admin takes an automation over",
  },
  "agentAutomations.deletedToast": {
    message: "Deleted {name}.",
    description: "Toast after deleting an automation",
  },
  "agentAutomations.createdToast": {
    message: "Created {name}.",
    description: "Toast after creating an automation",
  },
  "agentAutomations.updatedToast": {
    message: "Saved {name}.",
    description: "Toast after editing an automation",
  },
  "agentAutomations.actionFailed": {
    message: "That didn't work. Try again.",
    description: "Generic failure toast for an automation action",
  },
  "agentAutomations.saveFailed": {
    message: "Couldn't save the automation. Try again.",
    description: "Generic failure message when saving the form",
  },
  "agentAutomations.actionsLabel": {
    message: "Automation actions",
    description: "Accessible label of the action button group",
  },
  "agentAutomations.runNow": {
    message: "Run now",
    description: "Button: fire the automation now",
  },
  "agentAutomations.runNowPausedHint": {
    message: "Resume this automation before running it.",
    description:
      "Tooltip on Run now while the automation is paused by the platform",
  },
  "agentAutomations.pause": {
    message: "Pause",
    description: "Button: pause the automation",
  },
  "agentAutomations.resume": {
    message: "Resume",
    description: "Button: resume the automation",
  },
  "agentAutomations.edit": {
    message: "Edit",
    description: "Button: edit the automation",
  },
  "agentAutomations.editCreatorOnly": {
    message: "Only the member who created this automation can edit it.",
    description: "Tooltip and notice: editing is for the creator only",
  },
  "agentAutomations.takeOver": {
    message: "Take over",
    description: "Button: an admin becomes the automation's creator",
  },
  "agentAutomations.takeOverAdminOnly": {
    message:
      "Only a workspace admin who didn't create this automation can take it over.",
    description: "Tooltip on a disabled Take over button",
  },
  "agentAutomations.takeOverTitle": {
    message: "Take over {name}?",
    description: "Take over confirmation title",
  },
  "agentAutomations.takeOverBody": {
    message:
      "Future runs will start sessions as you, with your access, and the template is checked again under your access. An automation paused because its creator lost access resumes.",
    description: "Take over confirmation body",
  },
  "agentAutomations.delete": {
    message: "Delete",
    description: "Button: delete the automation",
  },
  "agentAutomations.deleteTitle": {
    message: "Delete {name}?",
    description: "Delete confirmation title",
  },
  "agentAutomations.deleteBody": {
    message:
      "The automation and its run history are deleted. Sessions it already started are kept.",
    description: "Delete confirmation body",
  },
  "agentAutomations.settingsTitle": {
    message: "Settings",
    description: "Settings card title on the detail page",
  },
  "agentAutomations.row.status": {
    message: "Status",
    description: "Settings row label",
  },
  "agentAutomations.row.schedule": {
    message: "Schedule",
    description: "Settings row label",
  },
  "agentAutomations.row.nextRun": {
    message: "Next run",
    description: "Settings row label",
  },
  "agentAutomations.row.lastRun": {
    message: "Last run",
    description: "Settings row label",
  },
  "agentAutomations.row.createdBy": {
    message: "Created by",
    description: "Settings row label",
  },
  "agentAutomations.row.repo": {
    message: "Repository",
    description: "Settings row label",
  },
  "agentAutomations.row.agent": {
    message: "Agent",
    description: "Settings row label",
  },
  "agentAutomations.row.spendLimit": {
    message: "Spend limit per run",
    description: "Settings row label",
  },
  "agentAutomations.row.emailNotifications": {
    message: "Email notifications",
    description: "Settings row label",
  },
  "agentAutomations.row.secrets": {
    message: "Secrets",
    description: "Settings row label",
  },
  "agentAutomations.row.skills": {
    message: "Skills",
    description: "Settings row label",
  },
  "agentAutomations.taskTitle": {
    message: "Task",
    description: "Task card title on the detail page",
  },
  "agentAutomations.noRepo": {
    message: "None (chat-only session)",
    description: "Repository value when the template has none",
  },
  "agentAutomations.noSpendLimit": {
    message: "No limit",
    description: "Spend limit value when the template has none",
  },
  "agentAutomations.none": {
    message: "None",
    description: "Empty value for secrets or skills",
  },
  "agentAutomations.runsTitle": {
    message: "Run history",
    description: "Run history card title",
  },
  "agentAutomations.runsDescription": {
    message: "Every scheduled and manual run, newest first.",
    description: "Run history card description",
  },
  "agentAutomations.runsEmpty": {
    message: "No runs yet.",
    description: "Run history empty state",
  },
  "agentAutomations.runs.fireAt": {
    message: "Fire time",
    description: "Run table column",
  },
  "agentAutomations.runs.outcome": {
    message: "Outcome",
    description: "Run table column",
  },
  "agentAutomations.runs.session": {
    message: "Session",
    description: "Run table column",
  },
  "agentAutomations.runs.missed": {
    message: "Missed",
    description: "Run table column: ticks skipped while the scheduler was down",
  },
  "agentAutomations.runs.error": {
    message: "Error",
    description: "Run table column",
  },
  "agentAutomations.runs.openSession": {
    message: "Open session",
    description: "Link to the session a run started",
  },
  "agentAutomations.outcome.started": {
    message: "Started",
    description: "Run outcome: a session was started",
  },
  "agentAutomations.outcome.claimed": {
    message: "In progress",
    description: "Run outcome: claimed, not yet settled",
  },
  "agentAutomations.outcome.skipped_overlap": {
    message: "Skipped",
    description:
      "Run outcome: skipped because the previous session was still running",
  },
  "agentAutomations.outcome.failed_create": {
    message: "Failed",
    description: "Run outcome: the session could not be created",
  },
  "agentAutomations.outcome.denied": {
    message: "Denied",
    description:
      "Run outcome: the run was no longer allowed to start its session",
  },
  "agentAutomations.outcome.didNotStart": {
    message: "Didn't start",
    description:
      "Run outcome: the run started a session whose sandbox did not start for a cause on bex's side (w10/m497); the cause shows in the Error column. Not a failed create",
  },
  "agentAutomations.outcome.unknown": {
    message: "Unknown",
    description: "Run outcome this version does not know",
  },
  "agentAutomations.section.details": {
    message: "Details",
    description: "Form section title",
  },
  "agentAutomations.section.schedule": {
    message: "Schedule",
    description: "Form section title",
  },
  "agentAutomations.section.scheduleDescription": {
    message:
      "When the automation runs. The time zone decides what 09:00 means.",
    description: "Form section description",
  },
  "agentAutomations.section.session": {
    message: "Session",
    description: "Form section title",
  },
  "agentAutomations.section.sessionDescription": {
    message:
      "The agent session each run starts, with the same options as a new session on the Agents page.",
    description: "Form section description",
  },
  "agentAutomations.field.name": {
    message: "Name",
    description: "Form field label",
  },
  "agentAutomations.field.frequency": {
    message: "Repeat",
    description: "Form field label",
  },
  "agentAutomations.field.minute": {
    message: "Minute past the hour",
    description: "Form field label",
  },
  "agentAutomations.field.at": {
    message: "Time",
    description: "Form field label",
  },
  "agentAutomations.field.weekdays": {
    message: "Days",
    description: "Form field label",
  },
  "agentAutomations.field.runAt": {
    message: "Date and time",
    description: "Form field label",
  },
  "agentAutomations.field.cron": {
    message: "Cron expression",
    description: "Form field label",
  },
  "agentAutomations.field.timezone": {
    message: "Time zone",
    description: "Form field label",
  },
  "agentAutomations.field.endsOn": {
    message: "Ends on (optional)",
    description: "Form field label",
  },
  "agentAutomations.field.task": {
    message: "Task",
    description: "Form field label",
  },
  "agentAutomations.field.repo": {
    message: "Repository",
    description: "Form field label",
  },
  "agentAutomations.field.agent": {
    message: "Agent",
    description: "Form field label",
  },
  "agentAutomations.field.model": {
    message: "Model",
    description: "Automation form — model field label (w10/m516)",
  },
  "agentAutomations.field.template": {
    message: "Sandbox",
    description: "Automation form — sandbox template field label (w10/m519)",
  },
  "agentAutomations.field.spendLimit": {
    message: "Spend limit per run (USD)",
    description: "Form field label",
  },
  "agentAutomations.field.emailNotifications": {
    message: "Email notifications",
    description: "Form field label",
  },
  "agentAutomations.field.secrets": {
    message: "Secrets",
    description: "Form field label",
  },
  "agentAutomations.field.skills": {
    message: "Skills",
    description: "Form field label",
  },
  "agentAutomations.frequency.hour": {
    message: "Every hour",
    description: "Frequency option",
  },
  "agentAutomations.frequency.day": {
    message: "Every day",
    description: "Frequency option",
  },
  "agentAutomations.frequency.week": {
    message: "Every week",
    description: "Frequency option",
  },
  "agentAutomations.frequency.once": {
    message: "Once",
    description: "Frequency option",
  },
  "agentAutomations.frequency.custom": {
    message: "Custom (cron)",
    description: "Frequency option",
  },
  "agentAutomations.emailNotifications.always": {
    message: "Always",
    description: "Email notification option: every run emails the creator",
  },
  "agentAutomations.emailNotifications.on_failure": {
    message: "On failure",
    description:
      "Email notification option: only failed runs email the creator",
  },
  "agentAutomations.emailNotifications.on_success": {
    message: "On success",
    description:
      "Email notification option: only succeeded runs email the creator",
  },
  "agentAutomations.emailNotifications.never": {
    message: "Never",
    description: "Email notification option: no run emails the creator",
  },
  "agentAutomations.weekday.mon": {
    message: "Mon",
    description: "Weekday toggle",
  },
  "agentAutomations.weekday.tue": {
    message: "Tue",
    description: "Weekday toggle",
  },
  "agentAutomations.weekday.wed": {
    message: "Wed",
    description: "Weekday toggle",
  },
  "agentAutomations.weekday.thu": {
    message: "Thu",
    description: "Weekday toggle",
  },
  "agentAutomations.weekday.fri": {
    message: "Fri",
    description: "Weekday toggle",
  },
  "agentAutomations.weekday.sat": {
    message: "Sat",
    description: "Weekday toggle",
  },
  "agentAutomations.weekday.sun": {
    message: "Sun",
    description: "Weekday toggle",
  },
  "agentAutomations.help.name": {
    message:
      "Lowercase letters, digits and single hyphens, up to 64 characters.",
    description: "Name field help",
  },
  "agentAutomations.help.minute": {
    message: "0 to 59.",
    description: "Minute field help",
  },
  "agentAutomations.help.runAt": {
    message: "Read in the time zone chosen below ({zone}).",
    description: "Run-at field help",
  },
  "agentAutomations.help.cron": {
    message:
      "Five fields: minute hour day-of-month month day-of-week. Runs can't be closer than 5 minutes apart.",
    description: "Cron field help",
  },
  "agentAutomations.help.endsOn": {
    message: "The last day it can run. Leave empty to run until you pause it.",
    description: "Ends-on field help",
  },
  "agentAutomations.help.task": {
    message:
      "What the agent should do each run. Mention the output you expect.",
    description: "Task field help",
  },
  "agentAutomations.help.repo": {
    message:
      "Optional. Without a repository each run is a chat-only session. Each run works on a fresh bex-agent branch.",
    description: "Repository field help",
  },
  "agentAutomations.help.spendLimit": {
    message:
      "A ceiling on model spend for each run. Required when runs use the platform model.",
    description: "Spend limit field help",
  },
  "agentAutomations.help.model": {
    message:
      "The model each run uses. Leave it at the default to follow the workspace's.",
    description: "Automation form — model field help",
  },
  "agentAutomations.help.modelUnoffered": {
    message:
      "{model} is no longer offered in this workspace: an admin turned it off, or it left the platform catalog. Runs use the workspace default, {fallback}, instead. Pick an offered model to save changes.",
    description:
      "Automation form — model field note when the saved model is no longer offered (turned off by an admin or gone from the catalog); {fallback} is the workspace default its runs use (w10/m527)",
  },
  "agentAutomations.help.template": {
    message:
      "The machine each run's sandbox gets. The workspace default follows Settings → Agents at each run.",
    description: "Automation form — sandbox template field help (w10/m519)",
  },
  "agentAutomations.help.githubCli": {
    message:
      "Whether its sessions get gh. Inherit follows GitHub CLI for automations in Settings → Agents.",
    description: "Automation form — GitHub CLI field help (w10/m561)",
  },
  "agentAutomations.help.emailNotifications": {
    message: "Which runs email you. A platform pause always does.",
    description: "Email notifications field help",
  },
  "agentAutomations.field.includeFinalResponse": {
    message: "Include the agent's final response in the email",
    description:
      "Switch label: the run-end email quotes the session's final agent response",
  },
  "agentAutomations.help.includeFinalResponse": {
    message:
      "Adds the agent's last message to the email after a run that finished or failed. Long responses are shortened.",
    description: "Final response switch help",
  },
  "agentAutomations.row.finalResponse": {
    message: "Final response in email",
    description:
      "Settings row label: whether run-end emails quote the final agent response",
  },
  "agentAutomations.finalResponse.included": {
    message: "Included",
    description: "Final response row value: run-end emails quote it",
  },
  "agentAutomations.finalResponse.notIncluded": {
    message: "Not included",
    description: "Final response row value: run-end emails do not quote it",
  },
  "agentAutomations.help.secrets": {
    message:
      "Workspace secrets the agent gets as environment variables. Add them in Workspace settings.",
    description: "Secrets field help",
  },
  "agentAutomations.noSecrets": {
    message: "No secrets",
    description: "Secrets row when none are chosen",
  },
  "agentAutomations.noSkills": {
    message: "No skills",
    description: "Skills row when none are chosen",
  },
  "agentAutomations.placeholder.name": {
    message: "nightly-dependency-check",
    description: "Name field placeholder (an example slug)",
  },
  "agentAutomations.placeholder.repo": {
    message: "owner/repository",
    description: "Repository field placeholder",
  },
  "agentAutomations.placeholder.model": {
    message: "Workspace default",
    description: "Automation form — empty free-form model field",
  },
  "agentAutomations.placeholder.template": {
    message: "Workspace default",
    description:
      "Automation form — the sandbox field while no template list is available: the workspace default",
  },
  "agentAutomations.summary": {
    message: "Runs: {schedule}",
    description: "Live summary under the schedule picker",
  },
  "agentAutomations.schedule.hour": {
    message: "Every hour at :{minute}",
    description: "Schedule in words, hourly",
  },
  "agentAutomations.schedule.day": {
    message: "Every day at {at}",
    description: "Schedule in words, daily",
  },
  "agentAutomations.schedule.week": {
    message: "Every {days} at {at}",
    description: "Schedule in words, weekly",
  },
  "agentAutomations.schedule.once": {
    message: "Once on {when}",
    description: "Schedule in words, one-off",
  },
  "agentAutomations.schedule.custom": {
    message: "Cron {cron}",
    description: "Schedule in words, cron",
  },
  "agentAutomations.schedule.until": {
    message: "until {date}",
    description: "Schedule end date suffix",
  },
  "agentAutomations.problem.nameRequired": {
    message: "Enter a name.",
    description: "Form validation",
  },
  "agentAutomations.problem.nameInvalid": {
    message:
      "Use lowercase letters, digits and single hyphens, up to 64 characters.",
    description: "Form validation",
  },
  "agentAutomations.problem.nameTaken": {
    message:
      "This workspace already has an automation with this name. Choose another name.",
    description:
      "Automation form — under Name, when the server refuses a taken name (w3-routine/390)",
  },
  "agentAutomations.problem.taskRequired": {
    message: "Describe the task.",
    description: "Form validation",
  },
  "agentAutomations.problem.spendLimit": {
    message: "Enter an amount above 0 and up to 100000, or leave it empty.",
    description: "Form validation",
  },
  "agentAutomations.problem.spendLimitRequired": {
    message:
      "Enter an amount above 0 and up to 100000. Runs on the platform model need a spend limit.",
    description:
      "Automation form — under Spend limit, when it is empty or wrong and the runs use the platform model (w3-routine/390)",
  },
  "agentAutomations.problem.skills": {
    message: "A skill's arguments must be one line of at most 4 KB.",
    description: "Form validation",
  },
  "agentAutomations.problem.githubCliMandatory": {
    message:
      "This workspace's GitHub CLI off is mandatory, so an automation can't turn gh on. Choose Off or Inherit.",
    description:
      "Automation form — AGENT_AUTOMATION_GITHUB_CLI_LOCKED with reason mandatory (w10/m561)",
  },
  "agentAutomations.problem.githubCliAdminRequired": {
    message:
      "Only a workspace admin can choose or change GitHub CLI for an automation. Leave it as it was.",
    description:
      "Automation form — AGENT_AUTOMATION_GITHUB_CLI_LOCKED with reason admin_required: only a workspace admin sets or changes an automation's gh binding (w10/044)",
  },
  "agentAutomations.problem.timezone": {
    message: "Choose a valid time zone.",
    description: "Form validation",
  },
  "agentAutomations.problem.minute": {
    message: "Enter a minute from 0 to 59.",
    description: "Form validation",
  },
  "agentAutomations.problem.at": {
    message: "Enter a time.",
    description: "Form validation",
  },
  "agentAutomations.problem.weekdays": {
    message: "Choose at least one day.",
    description: "Form validation",
  },
  "agentAutomations.problem.runAtRequired": {
    message: "Choose a date and time.",
    description: "Form validation",
  },
  "agentAutomations.problem.runAtPast": {
    message: "Choose a time in the future.",
    description: "Form validation",
  },
  "agentAutomations.problem.cron": {
    message: "Enter five fields: minute hour day-of-month month day-of-week.",
    description: "Form validation",
  },
  "agentAutomations.problem.endsOn": {
    message: "Enter a valid date.",
    description: "Form validation",
  },
  "agentAutomations.problem.endsOnPast": {
    message: "Choose a date in the future.",
    description: "Form validation",
  },
  "agentAutomations.problem.cronInvalid": {
    message:
      "This expression isn't valid. Values are minute 0-59, hour 0-23, day of month 1-31, month 1-12 and day of week 0-6 (0 is Sunday).",
    description:
      "Under the cron field when the server refuses an expression that has five fields",
  },
  "agentAutomations.problem.cronTooFrequent": {
    message:
      "This expression has runs less than 5 minutes apart. Leave at least 5 minutes between two runs.",
    description: "Under the cron field when the server refuses the schedule",
  },
  "agentAutomations.problem.endsOnTooEarly": {
    message:
      "The schedule has no run up to this date. Choose a later date, or leave the field empty.",
    description:
      "Under the end date when the server finds no run before the schedule ends",
  },
  "agentAutomations.startedBy": {
    message: "Started by automation",
    description: "Session page header note linking back to the automation",
  },
};

export default enAgentAutomations;
