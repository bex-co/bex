import type { TranslationEntry } from "@/i18n";

const enAgentSessions: Record<string, TranslationEntry> = {
  // --- Page / list ---
  "agentSessions.pageTitle": {
    message: "Agent sessions",
    description: "Agent sessions list page heading and document title",
  },
  "agentSessions.colTask": {
    message: "Task",
    description: "Agent sessions table column header — the session's prompt",
  },
  "agentSessions.colPhase": {
    message: "Phase",
    description: "Agent sessions table column header — lifecycle phase chip",
  },
  "agentSessions.colPr": {
    message: "PR",
    description: "Agent sessions table column header — draft pull request",
  },
  "agentSessions.colCreated": {
    message: "Created",
    description: "Agent sessions table column header — createdAt relative age",
  },
  "agentSessions.prBadge": {
    message: "#{number}",
    description: "Draft PR badge label — the pull-request number",
  },
  "agentSessions.prState.open": {
    message: "Open",
    description:
      "PR state badge beside a session's PR link — the pull request is open (a draft counts as open)",
  },
  "agentSessions.prState.merged": {
    message: "Merged",
    description:
      "PR state badge beside a session's PR link — the pull request was merged",
  },
  "agentSessions.prState.closed": {
    message: "Closed",
    description:
      "PR state badge beside a session's PR link — the pull request was closed without merging",
  },
  "agentSessions.prAutoMerge": {
    message: "Auto-merge",
    description:
      "Badge beside a session's PR state — GitHub auto-merge is armed on the pull request (w10/047)",
  },
  "agentSessions.prMergeQueued": {
    message: "In merge queue",
    description:
      "Badge beside a session's PR state — the pull request is in its base branch's merge queue (w10/047)",
  },
  "agentSessions.prMergeQueuedHint": {
    message: "In the merge queue: GitHub merges it when it reaches the front.",
    description:
      "Tooltip of the merge-queue badge — what being in the merge queue means",
  },
  "agentSessions.prAutoMergeEnabledBy": {
    message: "Auto-merge enabled by {login}",
    description:
      "Tooltip of the auto-merge badge — the GitHub login that armed auto-merge",
  },
  "agentSessions.prAutoMergeEnabled": {
    message: "Auto-merge enabled",
    description:
      "Tooltip of the auto-merge badge when GitHub does not say who armed it",
  },
  "agentSessions.prAutoMergeHint": {
    message: "GitHub merges it once its required reviews and checks pass.",
    description: "Tooltip of the auto-merge badge — what auto-merge does",
  },
  "agentSessions.prAutoMergeMethod.merge": {
    message: "Create a merge commit",
    description:
      "Tooltip of the auto-merge badge — the merge method, GitHub's 'Create a merge commit'",
  },
  "agentSessions.prAutoMergeMethod.squash": {
    message: "Squash and merge",
    description:
      "Tooltip of the auto-merge badge — the merge method, GitHub's 'Squash and merge'",
  },
  "agentSessions.prAutoMergeMethod.rebase": {
    message: "Rebase and merge",
    description:
      "Tooltip of the auto-merge badge — the merge method, GitHub's 'Rebase and merge'",
  },
  "agentSessions.prStateFilter": {
    message: "Filter by pull request state",
    description:
      "Session list — accessible name of the Any/Open/Merged/Closed PR-state filter",
  },
  "agentSessions.prStateFilterAny": {
    message: "Any",
    description:
      "Session list PR-state filter — the option that shows sessions whatever their PR state, including sessions with no PR",
  },
  "agentSessions.errorTitle": {
    message: "Couldn't load sessions.",
    description: "Agent sessions list error — one sentence, Retry beside it",
  },
  "agentSessions.retry": {
    message: "Retry",
    description: "Retries a failed agent-sessions list request",
  },
  // --- Empty state ---
  "agentSessions.emptyBody": {
    message: "Sessions you start will show up here.",
    description: "Default empty — one quiet line under the composer",
  },
  "agentSessions.emptyArchivedTitle": {
    message: "No archived sessions",
    description: "Archived-only list empty-state heading",
  },
  "agentSessions.emptyArchivedBody": {
    message: "Sessions you archive will appear here.",
    description: "Archived-only list empty-state body",
  },
  "agentSessions.emptyFilteredTitle": {
    message: "No matching sessions",
    description: "Phase-filtered list empty-state heading",
  },
  "agentSessions.emptyFilteredBody": {
    message: "Try another phase or clear the filters.",
    description: "Phase-filtered list empty-state body",
  },
  "agentSessions.clearFilters": {
    message: "Clear filters",
    description: "Clears agent-session membership and phase filters",
  },
  // --- Phase chips ---
  "agentSessions.phase.creating": {
    message: "Creating",
    description: "Agent session phase chip — sandbox is being created",
  },
  "agentSessions.phase.running": {
    message: "Running",
    description: "Agent session phase chip — a turn is in progress",
  },
  "agentSessions.phase.resuming": {
    message: "Resuming",
    description: "Agent session phase chip — session is resuming",
  },
  "agentSessions.phase.redispatching": {
    message: "Redispatching",
    description: "Agent session phase chip — session is being redispatched",
  },
  "agentSessions.phase.completed": {
    message: "Completed",
    description: "Agent session phase chip — session finished successfully",
  },
  "agentSessions.phase.failed": {
    message: "Failed",
    description: "Agent session phase chip — session failed",
  },
  "agentSessions.phase.canceling": {
    message: "Canceling",
    description: "Agent session phase chip — cancellation in progress",
  },
  "agentSessions.phase.canceled": {
    message: "Canceled",
    description: "Agent session phase chip — session was canceled",
  },
  // --- Composer (prompt box) ---
  "agentSessions.taskLabel": {
    message: "Task",
    description: "Composer — the prominent task prompt textarea label",
  },
  "agentSessions.taskPlaceholder": {
    message: "Describe a coding task…",
    description: "Composer — task editor placeholder",
  },
  "agentSessions.mentionButton": {
    message: "Add repository or session",
    description:
      "Composer toolbar — opens the repository/session mention picker",
  },
  "agentSessions.repoChip": {
    message: "Repository {repo}",
    description: "Composer toolbar — accessible name of the selected-repo chip",
  },
  "agentSessions.keyboardHint": {
    message: "Enter to start · Shift+Enter for a new line",
    description: "Muted hint under the composer",
  },
  "agentSessions.connectGitHubTitle": {
    message: "Connect GitHub to start",
    description: "Composer callout when the workspace has no App repos",
  },
  "agentSessions.connectGitHubBody": {
    message:
      "Cloud agents need a connected GitHub repository. Connect the GitHub App for this workspace, then come back to start a session.",
    description: "Composer callout body when there are no installation repos",
  },
  "agentSessions.connectGitHubSettings": {
    message: "GitHub settings",
    description:
      "Secondary link from the composer's GitHub callout to Account Settings → Integrations (/settings#integrations), where the GitHub card lives",
  },
  "agentSessions.exampleFixTests": {
    message: "Fix the failing tests and open a draft PR",
    description: "First-run example prompt chip",
  },
  "agentSessions.exampleAddReadme": {
    message: "Add a README that explains how to run the project",
    description: "First-run example prompt chip",
  },
  // --- @ mention picker ---
  "agentSessions.mentionCategoryRepos": {
    message: "Repositories",
    description: "Mention picker — the repositories category row",
  },
  "agentSessions.mentionCategoryReposDesc": {
    message: "Scope the session to a connected GitHub repository",
    description: "Mention picker — repositories category one-line description",
  },
  "agentSessions.mentionCategorySessions": {
    message: "Sessions",
    description: "Mention picker — the prior-sessions category row",
  },
  "agentSessions.mentionCategorySessionsDesc": {
    message: "Reference an earlier agent session as context",
    description: "Mention picker — sessions category one-line description",
  },
  "agentSessions.mentionNoResults": {
    message: "No matches",
    description:
      "Mention picker — empty state when the fuzzy filter matches nothing",
  },
  "agentSessions.mentionReposEmpty": {
    message:
      "No repositories yet. Connect a GitHub account, or give the bex GitHub App access to a repository.",
    description:
      "Mention picker — empty state when no installation repos exist",
  },
  "agentSessions.mentionSessionsEmpty": {
    message: "No sessions yet",
    description:
      "Mention picker — empty state when the workspace has no sessions",
  },
  "agentSessions.mentionConnected": {
    message: "Connected via GitHub App",
    description: "Mention picker readiness footer — the repo is app-connected",
  },
  "agentSessions.mentionDefaultBranch": {
    message: "Default branch: {branch}",
    description: "Mention picker readiness footer — the repo's default branch",
  },
  "agentSessions.agentLabel": {
    message: "Agent",
    description: "Composer — agent select label",
  },
  "agentSessions.modelLabel": {
    message: "Model",
    description: "Composer — model select label (w10/m516)",
  },
  "agentSessions.modelDefaultOption": {
    message: "{model} (default)",
    description: "Model list — the model a session runs when it names none",
  },
  "agentSessions.modelFixed": {
    message: "This agent always runs {model}",
    description: "Tooltip of the model of an agent with one fixed model",
  },
  "agentSessions.metaModel": {
    message: "Model: {model}",
    description: "Session header — tooltip of the model the session runs",
  },
  "agentSessions.sandboxLabel": {
    message: "Sandbox",
    description: "Composer — sandbox template select label (w10/m519)",
  },
  "agentSessions.sandboxSize": {
    message: "{cpu} CPU, {memory} GB",
    description:
      "Sandbox template size: CPU cores and memory in GB, numbers already formatted",
  },
  "agentSessions.sandboxOption": {
    message: "{name} · {size}",
    description: "Sandbox template choice: its name, then its size",
  },
  "agentSessions.sandboxDefaultOption": {
    message: "{template} (default)",
    description:
      "Sandbox list — the template a session runs on when it names none (the workspace default)",
  },
  "agentSessions.sandboxWorkspaceDefault": {
    message: "Workspace default ({template})",
    description:
      "Automation sandbox choice — follow the workspace default at each run; {template} is the default now",
  },
  "agentSessions.metaSandbox": {
    message: "Sandbox: {template}",
    description:
      "Tooltip of the sandbox template a session runs on, with its size",
  },
  "agentSessions.githubCliInherit": {
    message: "Inherit",
    description:
      "GitHub CLI choice — inherit the level above, while what that resolves to is still loading (w10/m561)",
  },
  "agentSessions.githubCliInheritOn": {
    message: "Inherit (on)",
    description:
      "GitHub CLI choice — inherit the level above, which has gh on (w10/m561)",
  },
  "agentSessions.githubCliInheritOff": {
    message: "Inherit (off)",
    description:
      "GitHub CLI choice — inherit the level above, which has gh off (w10/m561)",
  },
  "agentSessions.githubCliOn": {
    message: "On",
    description:
      "GitHub CLI choice — gh on for this session or automation (w10/m561)",
  },
  "agentSessions.githubCliOff": {
    message: "Off",
    description:
      "GitHub CLI choice — gh off for this session or automation (w10/m561)",
  },
  "agentSessions.githubCliOnMandatory": {
    message: "Unavailable while this workspace's GitHub CLI off is mandatory.",
    description:
      "Why the GitHub CLI On choice is disabled: the workspace's off is mandatory (w10/m561)",
  },
  "agentSessions.githubCliAdminOnly": {
    message: "Only a workspace admin can change this.",
    description:
      "Why a GitHub CLI choice is disabled: only a workspace admin chooses or changes a session's or an automation's gh (w10/044)",
  },
  "agentSessions.githubCliTitle": {
    message: "GitHub CLI for this session: {choice}",
    description:
      "Tooltip of the composer's GitHub CLI control; {choice} is the chosen binding, e.g. Inherit (on) (w10/m561)",
  },
  "agentSessions.errors.AGENT_SESSION_GITHUB_CLI_LOCKED": {
    message:
      "This workspace's GitHub CLI off is mandatory, so a session can't turn gh on. Choose Off or Inherit.",
    description:
      "Mapped message for AGENT_SESSION_GITHUB_CLI_LOCKED with reason mandatory (w10/m561)",
  },
  "agentSessions.errors.AGENT_SESSION_GITHUB_CLI_LOCKED_adminRequired": {
    message:
      "Only a workspace admin can choose GitHub CLI for a session. Choose Inherit.",
    description:
      "Mapped message for AGENT_SESSION_GITHUB_CLI_LOCKED with reason admin_required: only a workspace admin names a session's gh binding (w10/044)",
  },
  "agentSessions.agent.claude": {
    message: "Claude",
    description: "Composer — agent option: claude",
  },
  "agentSessions.agent.gemini": {
    message: "Gemini",
    description: "Composer — agent option: gemini",
  },
  "agentSessions.agent.codex": {
    message: "Codex",
    description: "Composer — agent option: codex",
  },
  "agentSessions.agent.muse": {
    message: "Muse Code",
    description: "Composer — agent option: muse (Meta's Muse Code)",
  },
  "agentSessions.agent.deepseek": {
    message: "DeepSeek Harness",
    description:
      "Composer — agent option: deepseek (DeepSeek Harness, on DeepSeek Flash through OpenRouter)",
  },
  "agentSessions.submit": {
    message: "Start session",
    description: "Composer — submit button label",
  },
  "agentSessions.submitting": {
    message: "Starting…",
    description: "Composer — submit button label while the create is in flight",
  },
  // --- Unavailable (503) + create error ---
  "agentSessions.unavailableTitle": {
    message: "Agent sessions aren't configured",
    description: "Composer — house callout title when the feature is 503",
  },
  "agentSessions.unavailableBody": {
    message:
      "This platform hasn't enabled cloud agent sessions. Ask your operator to configure the agent-session gateway.",
    description: "Composer — house callout body when the feature is 503",
  },
  "agentSessions.dependencyUnavailableTitle": {
    message: "Agent sessions are temporarily unavailable",
    description:
      "Composer — retryable dependency-outage title, distinct from configuration",
  },
  "agentSessions.dependencyUnavailableBody": {
    message:
      "A platform dependency is having trouble right now. Your setup is still intact; wait a moment and try again.",
    description:
      "Composer — retryable dependency-outage body that does not send the user to an operator",
  },
  "agentSessions.modelKeyMissingTitle": {
    message: "Add a model provider key first",
    description:
      "Composer pre-flight title when the workspace has no model key",
  },
  "agentSessions.modelKeyMissingBody": {
    message:
      "This workspace has no model access yet. A workspace admin can add the workspace's own model provider key under Settings → Agents, then return here.",
    description:
      "Composer pre-flight body when the workspace has neither its own model key nor the bex-provided model (ADR091 D7)",
  },
  "agentSessions.modelKeyMissingAction": {
    message: "Open Settings → Agents",
    description:
      "Composer pre-flight link to the Settings → Agents model key field (/workspace/settings#agents)",
  },
  "agentSessions.createErrorTitle": {
    message: "Couldn't start the session",
    description: "Composer — error alert title when the create fails",
  },
  // --- Detail page (t004) ---
  "agentSessions.detailTitle": {
    message: "Session",
    description: "Agent-session detail page document title",
  },
  "agentSessions.untitled": {
    message: "Untitled session",
    description:
      "Last-resort session name when a session carries neither a repository nor a task prompt",
  },
  "agentSessions.backToList": {
    message: "All sessions",
    description: "Detail page — back link to the /agents list",
  },
  "agentSessions.detailErrorTitle": {
    message: "Couldn't load this session",
    description: "Detail page — heading when the session read fails",
  },
  "agentSessions.failureTitle": {
    message: "Session failed",
    description: "Detail page — heading over a failed session's reason",
  },
  "agentSessions.deliveryNoteTitle": {
    message: "Changes not fully delivered",
    description:
      "Detail page — heading over a completed session's note that the agent left work uncommitted, unpushed or without a pull request",
  },
  "agentSessions.deliveryNoteHint": {
    message:
      "Send a follow-up message asking the agent to finish committing, pushing and updating the pull request.",
    description:
      "Detail page — the next step shown under an undelivered-work note",
  },
  "agentSessions.failureReasonFallback": {
    message: "The session failed to start.",
    description:
      "Detail page — generic failure text when the session carries no specific reason",
  },
  "agentSessions.failureRetry": {
    message: "Retry",
    description:
      "Detail page — button to re-run a failed session's original task",
  },
  "agentSessions.failureRetrying": {
    message: "Retrying…",
    description:
      "Detail page — retry button label while the redispatch is in flight",
  },
  "agentSessions.capacityFailureTitle": {
    message: "Out of sandbox capacity",
    description:
      "Detail page — heading when a session failed on the plan's sandbox limit",
  },
  "agentSessions.capacityFailureBody": {
    message:
      "This workspace has reached its plan's limit on concurrent sandboxes. Upgrade the plan to run more at once, or stop an idle session and retry.",
    description:
      "Detail page — explains a plan-limit sandbox failure and the two remedies",
  },
  "agentSessions.upgradePlan": {
    message: "Upgrade plan",
    description:
      "Detail page — CTA on a capacity failure; opens Render's plan page on Pro (w3/m708)",
  },
  "agentSessions.failureCause.pool_full": {
    message: "No sandbox machine had room",
    description:
      "Failed-start cause line (session callout, automation runs) — no sandbox machine had room for the session's machine for the whole wait (w10/m497)",
  },
  "agentSessions.failureCause.image_pull": {
    message: "The sandbox image could not be pulled",
    description:
      "Failed-start cause line — the sandbox's container image did not pull (w10/m497)",
  },
  "agentSessions.failureCause.runtime": {
    message: "The sandbox runtime could not start",
    description:
      "Failed-start cause line — the sandbox runtime did not start the session's machine (w10/m497)",
  },
  "agentSessions.failureCause.quota": {
    message: "The workspace's sandbox quota refused it",
    description:
      "Failed-start cause line — the workspace's sandbox quota refused the session's machine (w10/m497)",
  },
  "agentSessions.failureCause.unknown": {
    message: "Platform issue",
    description:
      "Failed-start cause line — the sandbox did not start for a cause on bex's side that bex-api could not name (w10/m497)",
  },
  "agentSessions.failureCause.turn_timeout": {
    message: "The turn ran for as long as one may",
    description:
      "Turn-limit cause line (session callout, automation runs) — the turn ran up to its wall-clock ceiling (w36/040)",
  },
  "agentSessions.failureCause.no_progress": {
    message: "The agent stopped making progress",
    description:
      "Turn-limit cause line (session callout, automation runs) — no update from the agent for as long as a turn may go without one (w36/040)",
  },
  "agentSessions.failureCause.tool_call_timeout": {
    message: "One tool call ran too long",
    description:
      "Turn-limit cause line (session callout, automation runs) — one tool call ran longer than one may (w36/040)",
  },
  "agentSessions.failureCause.max_tokens": {
    message: "The model's reply reached its output limit",
    description:
      "Turn-limit cause line (session callout, automation runs) — the model cut its reply short at its output limit (w36/040)",
  },
  "agentSessions.failureCause.max_turn_requests": {
    message: "The agent reached its limit of model requests",
    description:
      "Turn-limit cause line (session callout, automation runs) — the agent stopped at its own limit of model requests in one turn (w36/040)",
  },
  "agentSessions.failureCause.model_request_size": {
    message: "The conversation grew too large for one model request",
    description:
      "Turn-limit cause line (session callout, automation runs) — the conversation no longer fits in one request to the model (w36/043)",
  },
  "agentSessions.failureCause.model_concurrency": {
    message: "Too many model requests at once",
    description:
      "Turn-limit cause line (session callout, automation runs) — the agent and its sub-agents made more requests to the model at once than one sandbox may (w36/043)",
  },
  "agentSessions.failureCause.session_model_requests": {
    message: "The session reached its limit of model requests",
    description:
      "Turn-limit cause line (session callout, automation runs) — the session has made as many requests to the model as one session may (w36/043)",
  },
  "agentSessions.failureCause.workspace_model_requests": {
    message: "The workspace reached its limit of model requests",
    description:
      "Turn-limit cause line (session callout, automation runs) — the workspace's sessions together have made as many requests to the model as one workspace may (w36/043)",
  },
  "agentSessions.provisioning": {
    message: "Starting the sandbox…",
    description:
      "Detail page — shown while a new/steered session provisions its sandbox before the conversation stream is available",
  },
  // Header meta + cancel
  "agentSessions.metaDuration": {
    message: "Duration {duration}",
    description: "Detail header — elapsed session wall-clock",
  },
  "agentSessions.metaTurns_one": {
    message: "{count} turn",
    description: "Detail header — number of prompt turns taken (singular)",
  },
  "agentSessions.metaTurns_other": {
    message: "{count} turns",
    description: "Detail header — number of prompt turns taken (plural)",
  },
  "agentSessions.cancel": {
    message: "Cancel",
    description: "Detail header — cancel-session button label",
  },
  "agentSessions.cancelDisabledCanceling": {
    message: "Cancellation is already in progress.",
    description: "Detail header — tooltip on the disabled cancel button",
  },
  "agentSessions.canceling": {
    message: "Canceling…",
    description: "Detail header — confirm button label while the cancel runs",
  },
  "agentSessions.cancelSuccess": {
    message: "Canceling the session…",
    description: "Detail header — toast after the cancel is accepted",
  },
  "agentSessions.cancelConfirmTitle": {
    message: "Cancel this session?",
    description: "Cancel confirm dialog title",
  },
  "agentSessions.cancelConfirmBody": {
    message:
      "This stops the agent. Any commits already pushed to the branch and the pull request are preserved.",
    description: "Cancel confirm dialog body — states pushed work is preserved",
  },
  "agentSessions.cancelConfirmDismiss": {
    message: "Keep running",
    description: "Cancel confirm dialog — dismiss button",
  },
  "agentSessions.cancelConfirmProceed": {
    message: "Cancel session",
    description: "Cancel confirm dialog — proceed button",
  },
  // Stop turn (ADR047 D12): ends only the running turn, never the session.
  "agentSessions.stopTurn": {
    message: "Stop turn",
    description:
      "Detail header — Stop turn button label: ends only the running turn, unlike Cancel which ends the session",
  },
  "agentSessions.stoppingTurn": {
    message: "Stopping…",
    description: "Detail header — Stop turn button label while the stop runs",
  },
  "agentSessions.stopTurnHint": {
    message:
      "Ends only the running turn. The session stays open and queued messages keep their place. Shortcut: Ctrl/Cmd+Shift+Backspace.",
    description: "Detail header — tooltip on the Stop turn button",
  },
  "agentSessions.stopTurnStarting": {
    message: "The turn is still starting. You can stop it once it is running.",
    description:
      "Detail header — tooltip on the disabled Stop turn button while the sandbox starts",
  },
  "agentSessions.stopTurnSuccess": {
    message: "Stopping the turn. It ends within a few seconds.",
    description: "Detail header — toast after Stop turn is accepted",
  },
  // Steering composer
  "agentSessions.steerErrorTitle": {
    message: "Couldn't send",
    description: "Steering composer — inline error alert title",
  },
  "agentSessions.steerPlaceholderIdle": {
    message:
      "Send a follow-up instruction to start a new turn on the same branch.",
    description: "Steering composer — textarea placeholder for an idle session",
  },
  "agentSessions.steerPlaceholderQueue": {
    message: "Queue a message. It runs when the current turn ends.",
    description:
      "Steering composer — textarea placeholder while a turn runs or messages wait (ADR047 D12)",
  },
  "agentSessions.steerHintIdle": {
    message:
      "This session is idle — sending a message continues the conversation in a fresh sandbox on the same branch.",
    description: "Steering composer — helper text for the redispatch route",
  },
  "agentSessions.steerHintQueue": {
    message:
      "The agent is working. Your message is queued and runs as its own turn when this one ends.",
    description:
      "Steering composer — helper text while a turn runs or messages wait (ADR047 D12)",
  },
  "agentSessions.steerDisabledCanceling": {
    message:
      "This session is being canceled. Work already pushed is preserved.",
    description: "Steering composer — disabled reason while canceling",
  },
  "agentSessions.steerDisabledCanceled": {
    message: "This session was canceled.",
    description: "Steering composer — disabled reason once canceled",
  },
  "agentSessions.steerDisabledStream": {
    message:
      "The conversation stream is unavailable, so live steering is paused.",
    description:
      "Steering composer — disabled reason when the m43 stream is down",
  },
  "agentSessions.steerSubmit": {
    message: "Send",
    description: "Steering composer — submit button label",
  },
  "agentSessions.steerSending": {
    message: "Sending…",
    description: "Steering composer — submit button label while sending",
  },
  "agentSessions.steerSuccess": {
    message: "Sent — redispatching a new turn.",
    description: "Steering composer — toast after a redispatch is accepted",
  },
  "agentSessions.steerQueued": {
    message: "Queued. It runs when the current turn ends.",
    description:
      "Steering composer — toast after a message was queued behind a running turn (ADR047 D12)",
  },
  // Queued messages (ADR047 D12): the list above the composer.
  "agentSessions.queueRegion": {
    message: "Queued messages",
    description: "Queued messages list — accessible name of the region",
  },
  "agentSessions.queueTitle_one": {
    message: "{count} queued message",
    description: "Queued messages list — heading with the count (singular)",
  },
  "agentSessions.queueTitle_other": {
    message: "{count} queued messages",
    description: "Queued messages list — heading with the count (plural)",
  },
  "agentSessions.queueHint": {
    message: "They run one at a time, in this order, after the current turn.",
    description:
      "Queued messages list — one-line explanation next to the heading",
  },
  "agentSessions.queuePosition": {
    message: "Place {position} in the queue",
    description: "Queued messages list — tooltip on a row's place number",
  },
  "agentSessions.queueAttachments_one": {
    message: "{count} attachment",
    description:
      "Queued message row — attachments that ride with it (singular)",
  },
  "agentSessions.queueAttachments_other": {
    message: "{count} attachments",
    description: "Queued message row — attachments that ride with it (plural)",
  },
  "agentSessions.queueBlocked": {
    message: "Couldn't start yet: {reason}. It is retried automatically.",
    description:
      "Queued message row — why the dispatcher could not start it (a spend ceiling or the live-sandbox limit)",
  },
  "agentSessions.queueModel": {
    message: "Switches the session to {model}",
    description:
      "Queued message — the model its turn switches the session to (w10/m516)",
  },
  "agentSessions.queueSendNow": {
    message: "Send now",
    description:
      "Queued message row — stops the running turn and runs this message next",
  },
  "agentSessions.queueMoveUp": {
    message: "Move up",
    description: "Queued message row — move one place earlier",
  },
  "agentSessions.queueMoveDown": {
    message: "Move down",
    description: "Queued message row — move one place later",
  },
  "agentSessions.queueEdit": {
    message: "Edit",
    description: "Queued message row — edit the message in place",
  },
  "agentSessions.queueRemove": {
    message: "Remove",
    description: "Queued message row — remove it so it never runs",
  },
  "agentSessions.queueEditLabel": {
    message: "Edit queued message",
    description: "Queued message row — accessible name of the edit box",
  },
  "agentSessions.queueEditSave": {
    message: "Save",
    description: "Queued message row — save the edit",
  },
  "agentSessions.queueEditSaveSendNow": {
    message: "Save and send now",
    description:
      "Queued message row — save the edit, stop the running turn and run this message next",
  },
  "agentSessions.queueEditDiscard": {
    message: "Discard",
    description: "Queued message row — leave the edit without saving",
  },
  "agentSessions.queueEditHint": {
    message:
      "Enter saves, Shift+Enter adds a line, Ctrl/Cmd+Enter saves and sends it now, Esc discards.",
    description: "Queued message row — keyboard hints while editing",
  },
  "agentSessions.queueSendNowStopping": {
    message: "Stopping the current turn. This message runs next.",
    description: "Queued message row — toast after Send now stopped a turn",
  },
  "agentSessions.queueSendNowNext": {
    message: "This message runs next.",
    description:
      "Queued message row — toast after Send now when no turn was running",
  },
  // --- Typed AGENT_SESSION_* error messages (keyed by errors.ts messageKey) ---
  "agentSessions.errors.AGENT_SESSION_INPUT_INVALID": {
    message:
      "That input isn't valid. Check the repository, branch, and task, then try again.",
    description: "Mapped message for AGENT_SESSION_INPUT_INVALID",
  },
  "agentSessions.errors.AGENT_SESSION_ID_INVALID": {
    message: "That session id isn't valid.",
    description: "Mapped message for AGENT_SESSION_ID_INVALID",
  },
  "agentSessions.errors.AGENT_SESSION_NOT_FOUND": {
    message: "That session no longer exists.",
    description: "Mapped message for AGENT_SESSION_NOT_FOUND",
  },
  "agentSessions.errors.AGENT_SESSION_CONFLICT": {
    message: "This session is busy with another operation. Try again shortly.",
    description: "Mapped message for AGENT_SESSION_CONFLICT",
  },
  "agentSessions.errors.AGENT_SESSION_BRANCH_IN_USE": {
    message:
      "Another session is already working on this branch. Send that session a message, or use another bex-agent/ branch.",
    description: "Mapped message for AGENT_SESSION_BRANCH_IN_USE (w5/m382)",
  },
  "agentSessions.errors.AGENT_SESSION_FORK_REVIEW": {
    message:
      "This session reviews a fork's pull request, so it takes no messages. Comment /bex review on the pull request to start another review.",
    description:
      "Mapped message for AGENT_SESSION_FORK_REVIEW, and the note in place of such a session's composer. /bex review is a command: keep it as it is.",
  },
  "agentSessions.errors.AGENT_SESSION_NOT_STEERABLE": {
    message: "This session can't be steered in its current phase ({phase}).",
    description: "Mapped message for AGENT_SESSION_NOT_STEERABLE",
  },
  "agentSessions.errors.AGENT_SESSION_NOT_RESUMABLE": {
    message: "This session can't be resumed in its current phase ({phase}).",
    description: "Mapped message for AGENT_SESSION_NOT_RESUMABLE",
  },
  "agentSessions.errors.AGENT_SESSION_NOT_ATTACHABLE": {
    message: "This session can't be attached in its current phase ({phase}).",
    description: "Mapped message for AGENT_SESSION_NOT_ATTACHABLE",
  },
  "agentSessions.errors.AGENT_SESSION_TURN_IN_FLIGHT": {
    message:
      "A turn is already running. Wait for it to finish before sending another.",
    description: "Mapped message for AGENT_SESSION_TURN_IN_FLIGHT",
  },
  "agentSessions.errors.AGENT_SESSION_QUEUE_FULL": {
    message:
      "This session already has {max} messages queued. Wait for one to run, or remove one, then send again.",
    description: "Mapped message for AGENT_SESSION_QUEUE_FULL (ADR047 D12)",
  },
  "agentSessions.errors.AGENT_SESSION_QUEUE_INLINE_SECRETS": {
    message:
      "A message with inline secrets can't wait in the queue, because their values are never stored. Send it when the session is idle, or use a workspace secret.",
    description:
      "Mapped message for AGENT_SESSION_QUEUE_INLINE_SECRETS (ADR047 D12)",
  },
  "agentSessions.errors.AGENT_QUEUED_MESSAGE_DISPATCHED": {
    message:
      "That message has already started running, so it can no longer be changed.",
    description:
      "Mapped message for AGENT_QUEUED_MESSAGE_DISPATCHED (ADR047 D12)",
  },
  "agentSessions.errors.AGENT_QUEUED_MESSAGE_NOT_FOUND": {
    message: "That message is no longer in the queue.",
    description:
      "Mapped message for AGENT_QUEUED_MESSAGE_NOT_FOUND (ADR047 D12)",
  },
  "agentSessions.errors.AGENT_QUEUED_MESSAGE_ATTACHMENTS_OWNED": {
    message:
      "This message carries its sender's attachments, so only the sender can edit it. You can still move or remove it.",
    description:
      "Mapped message for AGENT_QUEUED_MESSAGE_ATTACHMENTS_OWNED (ADR047 D12)",
  },
  "agentSessions.errors.AGENT_SESSION_NO_TURN_RUNNING": {
    message: "No turn is running, so there is nothing to stop.",
    description:
      "Mapped message for AGENT_SESSION_NO_TURN_RUNNING (ADR047 D12)",
  },
  "agentSessions.errors.AGENT_SESSION_TURN_STARTING": {
    message:
      "The turn is still starting, so there is nothing to stop yet. Try again in a few seconds.",
    description: "Mapped message for AGENT_SESSION_TURN_STARTING (ADR047 D12)",
  },
  "agentSessions.errors.AGENT_SESSION_MODEL_ENDPOINT_INVALID": {
    message: "The model endpoint must be a valid HTTPS URL.",
    description: "Mapped message for AGENT_SESSION_MODEL_ENDPOINT_INVALID",
  },
  "agentSessions.errors.AGENT_SESSION_MODEL_NOT_OFFERED": {
    message:
      "This workspace's platform model doesn't offer {model}. Pick one from the model list.",
    description:
      "Mapped message for AGENT_SESSION_MODEL_NOT_OFFERED (w10/m516)",
  },
  "agentSessions.errors.AGENT_SESSION_REPO_NOT_CONNECTED": {
    message:
      "This repository isn't connected to this workspace. Connect its GitHub account, or give the bex GitHub App access to it, in Account Settings → Integrations. For a public repository you can also start without one and ask the agent to clone it.",
    description:
      "Mapped message for AGENT_SESSION_REPO_NOT_CONNECTED, on a session's create and on an automation's repository field. The same words cover a repository that does not exist: never say whether it does",
  },
  "agentSessions.errors.AGENT_SESSION_MODEL_PINNED": {
    message: "This agent runs only {pinnedModel}.",
    description: "Mapped message for AGENT_SESSION_MODEL_PINNED",
  },
  "agentSessions.errors.AGENT_SESSION_EGRESS_ALLOWLIST_INVALID": {
    message: 'Egress allowlist entry "{entry}" is invalid: {reason}',
    description: "Mapped message for AGENT_SESSION_EGRESS_ALLOWLIST_INVALID",
  },
  "agentSessions.errors.AGENT_SESSION_EGRESS_ALLOWLIST_INVALID_unnamed": {
    message: "An egress allowlist entry is invalid: {reason}",
    description:
      "Mapped message for AGENT_SESSION_EGRESS_ALLOWLIST_INVALID when the request sent no list to name the entry from",
  },
  "agentSessions.errors.AGENT_SESSION_EGRESS_ALLOWLIST_IMMUTABLE": {
    message: "The egress allowlist can't be changed after the session starts.",
    description: "Mapped message for AGENT_SESSION_EGRESS_ALLOWLIST_IMMUTABLE",
  },
  "agentSessions.errors.AGENT_SESSION_EGRESS_PHASE_INVALID": {
    message:
      "The egress allowlist can't be set in this session's current phase.",
    description: "Mapped message for AGENT_SESSION_EGRESS_PHASE_INVALID",
  },

  // --- Conversation column (t002) ---
  "agentSessions.conversationLoading": {
    message: "Loading conversation…",
    description: "Placeholder while the client-only conversation column loads",
  },
  "agentSessions.conversationConnecting": {
    message: "Connecting to the session stream…",
    description: "Shown while the conversation stream replay is in flight",
  },
  "agentSessions.conversationNotStarted": {
    message: "The conversation will appear when the sandbox is ready.",
    description:
      "Healthy pre-stream state while a newly created session is provisioning",
  },
  "agentSessions.conversationEmpty": {
    message: "No conversation yet.",
    description: "Shown when a session has produced no transcript parts",
  },
  "agentSessions.turnInterrupted": {
    message: "Turn {turn} was interrupted before it finished.",
    description:
      "Transcript line at the end of a turn a person stopped with Stop turn (ADR047 D12); not a failure",
  },
  "agentSessions.turnRetentionSaving": {
    message: "Saving your changes so the next message can continue from them.",
    description:
      "Transcript line under a stopped turn while its unsaved work is being saved so the next message can continue from it (ADR047 D12, w22/m413)",
  },
  "agentSessions.turnRetentionKept": {
    message: "Your changes are kept until {time}.",
    description:
      "Transcript line under a stopped turn: its unpushed changes are kept until {time}, a date and time in the viewer's own zone (ADR047 D12, w22/m413)",
  },
  "agentSessions.turnRetentionKeptNoTime": {
    message: "Your changes are kept for your next message.",
    description:
      "Same as the kept line before the browser knows the viewer's time zone, so it names no time",
  },
  "agentSessions.turnRetentionContinued": {
    message: "The next message continued from these changes.",
    description:
      "Transcript line under a stopped turn: the next message started from its kept changes",
  },
  "agentSessions.turnRetentionLostExpired": {
    message:
      "Your unpushed changes were lost when the retained sandbox expired.",
    description:
      "Transcript line under a stopped turn: its kept sandbox expired and the unpushed changes in it are gone",
  },
  "agentSessions.turnRetentionLostStorageFull": {
    message:
      "Your unpushed changes were not kept because the workspace's sandbox storage was full.",
    description:
      "Transcript line under a stopped turn: nothing was kept because the workspace's sandbox storage cap was full",
  },
  "agentSessions.turnRetentionLostSaveFailed": {
    message: "Your unpushed changes could not be saved and were lost.",
    description:
      "Transcript line under a stopped turn: saving its sandbox failed, so the unpushed changes are gone",
  },
  "agentSessions.turnRetentionLostEditorOpen": {
    message:
      "Your unpushed changes were not kept because an editor was open on the sandbox.",
    description:
      "Transcript line under a stopped turn: nothing was kept because an editor (SSH) was open on the sandbox, which Stop does not end",
  },
  "agentSessions.turnRetentionLostNotRestored": {
    message:
      "Your unpushed changes could not be restored, so the next message started from a fresh checkout.",
    description:
      "Transcript line under a stopped turn: the next message could not start from the kept changes and started from a fresh checkout",
  },
  "agentSessions.turnRetentionLost": {
    message: "Your unpushed changes were lost.",
    description:
      "Transcript line under a stopped turn: its unpushed changes were lost, for a reason that is not worth naming (the session was canceled or archived)",
  },
  "agentSessions.turnRetentionLostSandboxLost": {
    message:
      "Your unpushed changes were lost when the turn failed and its sandbox was gone.",
    description:
      "Transcript line under a failed turn: its sandbox was gone before its disk could be kept, so the unpushed work in it is lost (w10/m491)",
  },
  "agentSessions.turnStakeCommits_one": {
    message: "{count} unpushed commit",
    description:
      "Under a turn whose disk was kept or lost: how many commits its checkout held that were not pushed (w10/m491)",
  },
  "agentSessions.turnStakeCommits_other": {
    message: "{count} unpushed commits",
    description:
      "Under a turn whose disk was kept or lost: how many commits its checkout held that were not pushed (w10/m491)",
  },
  "agentSessions.turnStakeChanges": {
    message: "uncommitted changes",
    description:
      "Under a turn whose disk was kept or lost: its checkout held uncommitted changes (w10/m491)",
  },
  "agentSessions.turnError": {
    message: "Turn {turn} failed",
    description:
      "Recorded failure of an earlier turn; subsequent turns remain readable",
  },
  "agentSessions.continuitySessionLoad": {
    message: "Agent resumed with its restored conversation state.",
    description:
      "System line when a fresh agent generation reloaded its own saved session (ADR047 D3 ladder rung 1)",
  },
  "agentSessions.continuityReprime": {
    message: "Agent restarted — context rebuilt from the session history.",
    description:
      "System line when a fresh agent generation was primed from the durable transcript (ladder rung 2)",
  },
  "agentSessions.continuityTaskRedelivery": {
    message: "Agent restarted — the original task was re-delivered.",
    description:
      "System line when no prior turn ever reached the agent, so the task was re-sent (ladder rung 3)",
  },
  "agentSessions.conversationEndedEmpty": {
    message: "This session ended before a conversation was recorded.",
    description: "Ended session with no durable transcript parts",
  },
  "agentSessions.conversationEnded": {
    message: "Session ended.",
    description: "Footer note under a terminal session's replayed transcript",
  },
  "agentSessions.conversationIncomplete": {
    message: "Some assistant output could not be preserved",
    description:
      "Warning below a durable user turn whose assistant transcript is incomplete",
  },
  "agentSessions.conversationUnavailable": {
    message: "The conversation stream is unavailable right now.",
    description:
      "Degraded-state message when the m43 stream endpoint errors or is unconfigured",
  },
  "agentSessions.conversationUnavailableTerminal": {
    message: "The conversation transcript is not available for this session.",
    description:
      "Terminal session — transcript unavailable rather than live stream degraded",
  },
  "agentSessions.groupThought": {
    message: "Thought",
    description: "Collapsible header for the agent's reasoning group",
  },
  "agentSessions.groupPlan": {
    message: "Plan",
    description: "Collapsible header for the agent's plan/task checklist group",
  },
  "agentSessions.planStepDone": {
    message: "Done:",
    description:
      "Read by a screen reader before a completed step of the agent's plan (w3-routine/279); never shown",
  },
  "agentSessions.planStepRunning": {
    message: "Running:",
    description:
      "Read by a screen reader before the step of the agent's plan it is working on (w3-routine/279); never shown",
  },
  "agentSessions.planStepPending": {
    message: "Pending:",
    description:
      "Read by a screen reader before a step of the agent's plan that is not finished and not running (w3-routine/279); never shown",
  },
  "agentSessions.groupTerminal": {
    message: "Terminal",
    description: "Collapsible header for a terminal-output group",
  },
  "agentSessions.groupDiff": {
    message: "Diff",
    description: "Label for a file-diff group when no path is given",
  },
  "agentSessions.terminalNoOutput": {
    message: "(no output)",
    description: "Placeholder when a terminal group has no captured output",
  },
  "agentSessions.toolStateRunning": {
    message: "Running",
    description: "Badge label for a tool call awaiting output",
  },
  "agentSessions.toolStateDone": {
    message: "Done",
    description: "Badge label for a completed tool call",
  },
  "agentSessions.toolStateDenied": {
    message: "Denied",
    description: "Badge label for a tool call whose execution was denied",
  },
  "agentSessions.toolStateInterrupted": {
    message: "Interrupted",
    description:
      "Badge label for a tool call the session ended before it finished",
  },
  "agentSessions.toolStateError": {
    message: "Failed",
    description: "Badge label for a failed tool call",
  },
  "agentSessions.activityEdited_one": {
    message: "Edited {count} file",
    description:
      "Activity-group summary when the turn edited files (diffs, singular)",
  },
  "agentSessions.activityEdited_other": {
    message: "Edited {count} files",
    description: "Activity-group summary when the turn edited files (diffs)",
  },
  "agentSessions.activityRan_one": {
    message: "Ran {count} command",
    description:
      "Activity-group summary when the turn ran commands/terminals (singular)",
  },
  "agentSessions.activityRan_other": {
    message: "Ran {count} commands",
    description: "Activity-group summary when the turn ran commands/terminals",
  },
  "agentSessions.activityRead_one": {
    message: "Read {count} file",
    description: "Activity-group summary segment — file reads (singular)",
  },
  "agentSessions.activityRead_other": {
    message: "Read {count} files",
    description: "Activity-group summary segment — file reads",
  },
  "agentSessions.activitySearched_one": {
    message: "Searched {count} time",
    description: "Activity-group summary segment — searches (singular)",
  },
  "agentSessions.activitySearched_other": {
    message: "Searched {count} times",
    description: "Activity-group summary segment — searches",
  },
  "agentSessions.activitySubagents_one": {
    message: "Ran {count} subagent",
    description:
      "Activity-group summary segment — delegated subagent tasks (singular)",
  },
  "agentSessions.activitySubagents_other": {
    message: "Ran {count} subagents",
    description: "Activity-group summary segment — delegated subagent tasks",
  },
  "agentSessions.activityTools_one": {
    message: "Used {count} tool",
    description:
      "Activity-group summary segment — tools of no known kind (singular)",
  },
  "agentSessions.activityTools_other": {
    message: "Used {count} tools",
    description: "Activity-group summary segment — tools of no known kind",
  },
  "agentSessions.activityThought_one": {
    message: "Thought {count} time",
    description:
      "Activity-group summary segment — the agent's thoughts between its calls (singular)",
  },
  "agentSessions.activityThought_other": {
    message: "Thought {count} times",
    description:
      "Activity-group summary segment — the agent's thoughts between its calls",
  },
  "agentSessions.activityThinking": {
    message: "Thinking…",
    description: "Live status line while the agent is thinking between calls",
  },
  "agentSessions.activityFailed_one": {
    message: "{count} failed",
    description:
      "Activity-group summary segment — failed tool calls (singular)",
  },
  "agentSessions.activityFailed_other": {
    message: "{count} failed",
    description: "Activity-group summary segment — failed tool calls",
  },
  "agentSessions.outputClipped_one": {
    message: "{formatted} character clipped",
    description:
      "Badge on a tool output the server stored head+tail-capped (singular)",
  },
  "agentSessions.outputClipped_other": {
    message: "{formatted} characters clipped",
    description: "Badge on a tool output the server stored head+tail-capped",
  },
  "agentSessions.showFullOutput": {
    message: "Show full output",
    description:
      "Button on a clipped tool output that loads the complete text the server kept",
  },
  "agentSessions.hideFullOutput": {
    message: "Hide full output",
    description: "Button that collapses a loaded full tool output",
  },
  "agentSessions.fullOutputNotRetained": {
    message: "Full output not retained",
    description:
      "Note on a clipped tool output whose complete text the server did not keep (clipped before full copies were stored)",
  },
  "agentSessions.fullOutputLoading": {
    message: "Loading full output…",
    description: "Status while a tool call's full output loads",
  },
  "agentSessions.fullOutputError": {
    message: "Couldn't load the full output.",
    description: "Inline error when loading a tool call's full output failed",
  },
  "agentSessions.fullOutputCopy": {
    message: "Copy full output",
    description:
      "Accessible label of the copy button on a loaded full tool output",
  },
  "agentSessions.fullOutputCopied": {
    message: "Full output copied",
    description: "Toast after copying a full tool output",
  },
  "agentSessions.fullOutputCopyError": {
    message: "Couldn't copy the full output",
    description: "Toast when copying a full tool output failed",
  },
  "agentSessions.conversationPartial": {
    message: "Conversation only partially loaded.",
    description:
      "Inline row when the transcript stream failed after some of it rendered",
  },
  "agentSessions.liveStatus": {
    message: "Agent status",
    description:
      "Accessible label for the single live status line under a streaming transcript",
  },
  "agentSessions.scrollToBottom": {
    message: "Scroll to latest",
    description:
      "Accessible label for the floating jump-to-bottom button in the conversation column",
  },
  // --- Full-page chat restructure (w3/m44) ---
  "agentSessions.recentSessions": {
    message: "Recent",
    description: "Sessions sidebar — heading over the recent sessions list",
  },
  "agentSessions.sidebarEmpty": {
    message: "No sessions yet",
    description: "Sessions sidebar — empty state when the workspace has none",
  },
  "agentSessions.sidebarLabel": {
    message: "Agent sessions",
    description: "Sessions sidebar — accessible landmark label",
  },
  // --- Sidebar ---
  "agentSessions.sidebarSearch": {
    message: "Search sessions",
    description: "Sessions sidebar — search toggle + input accessible label",
  },
  "agentSessions.sidebarSearchPlaceholder": {
    message: "Search sessions…",
    description: "Sessions sidebar — search input placeholder",
  },
  "agentSessions.sidebarNoMatches": {
    message: "No matching sessions",
    description:
      "Sessions sidebar — empty state when the search matches nothing",
  },
  "agentSessions.statusPhrase.prReady": {
    message: "PR is ready",
    description: "Sidebar status phrase — completed session with a draft PR",
  },
  "agentSessions.statusPhrase.working": {
    message: "Working…",
    description: "Sidebar status phrase — session still converging",
  },
  "agentSessions.statusPhrase.waitingForSandbox": {
    message: "Waiting for a sandbox machine",
    description:
      "Session status (header, list rows, sidebar, conversation, automation runs) — the turn waits because no sandbox machine has room for it yet (w10/m497); the time waited follows where there is room",
  },
  "agentSessions.menuMore": {
    message: "More actions",
    description: "Header — accessible label for the '…' overflow menu",
  },
  "agentSessions.openPr": {
    message: "Open pull request",
    description: "Header overflow menu — open the draft PR in a new tab",
  },
  "agentSessions.connect": {
    message: "Connect",
    description: "Header — trigger for the Open-in-Zed / SSH connect menu",
  },
  "agentSessions.openInZed": {
    message: "Open in Zed",
    description:
      "Connect menu — hotlink that opens the sandbox as a Zed remote project",
  },
  "agentSessions.openInZedHint": {
    message:
      "Opens the sandbox's /workspace over SSH. Requires the Zed editor. A sandbox that closed starts when you connect.",
    description:
      "Connect menu — helper text under the Open-in-Zed action; a closed sandbox starts when the editor or ssh connects (ADR054 D9)",
  },
  "agentSessions.connectSSH": {
    message: "SSH",
    description: "Connect menu — label above the copyable ssh command",
  },
  "agentSessions.sshCopy": {
    message: "Copy SSH command",
    description: "Connect menu — accessible label for the copy button",
  },
  "agentSessions.sshCopied": {
    message: "SSH command copied",
    description: "Connect menu — toast after copying the ssh command",
  },
  "agentSessions.sshCopyError": {
    message: "Couldn't copy",
    description: "Connect menu — toast when copying the ssh command fails",
  },
  "agentSessions.groupThoughtFor": {
    message: "Thought for {duration}",
    description:
      "Reasoning-group summary with elapsed duration from persisted part timestamps (or ~arrival timing)",
  },
  "agentSessions.terminalStatus.completed": {
    message: "Agent finished",
    description: "Terminal transcript status line — completed session",
  },
  "agentSessions.terminalStatus.failed": {
    message: "Session ended with an error",
    description: "Terminal transcript status line — failed session",
  },
  "agentSessions.terminalStatus.canceled": {
    message: "Session was canceled",
    description: "Terminal transcript status line — canceled session",
  },
  "agentSessions.tagsLabel": {
    message: "Tags",
    description: "Accessible label for a session row's tag list (w21/002)",
  },
  "agentSessions.filterByTag": {
    message: "Show sessions tagged {tag}",
    description:
      "Accessible label of a tag chip that filters the session list to that tag",
  },
  "agentSessions.filterTagged": {
    message: "Tagged {tag}",
    description: "Session list heading while narrowed to one tag",
  },
  "agentSessions.archive": {
    message: "Archive",
    description: "Action putting a session out of the working set (ADR065)",
  },
  "agentSessions.unarchive": {
    message: "Unarchive",
    description: "Action returning an archived session to the working set",
  },
  "agentSessions.archiveSuccess": {
    message: "Session archived",
    description: "Toast after archiving a session",
  },
  "agentSessions.undoArchive": {
    message: "Undo",
    description: "Toast action that immediately unarchives a session",
  },
  "agentSessions.unarchiveSuccess": {
    message: "Session unarchived",
    description: "Toast after unarchiving a session",
  },
  "agentSessions.archivedBadge": {
    message: "Archived",
    description: "Badge marking a session as archived (out of the working set)",
  },
  "agentSessions.startedFromSnapshot": {
    message: "Started from snapshot",
    description:
      "Session header chip: the latest turn booted from a repository environment build (ADR111 D4)",
  },
  "agentSessions.startedFromSnapshotTitle": {
    message:
      "The latest turn started from environment build {id}, with the setup steps already run.",
    description:
      "Tooltip of the Started from snapshot chip (id is the build id, arb-…)",
  },
  "agentSessions.delete": {
    message: "Delete",
    description: "Destructive action permanently deleting a finished session",
  },
  "agentSessions.deleting": {
    message: "Deleting…",
    description: "Delete confirm button while the delete is in flight",
  },
  "agentSessions.deleteSuccess": {
    message: "Session deleted",
    description: "Toast after permanently deleting a session",
  },
  "agentSessions.deleteConfirmTitle": {
    message: "Delete this session?",
    description: "Delete confirmation dialog title",
  },
  "agentSessions.deleteConfirmBody": {
    message:
      "The session record and its conversation transcript will be permanently deleted. Pushed branches and pull requests on GitHub are not affected. This cannot be undone.",
    description: "Delete confirmation dialog body",
  },
  "agentSessions.deleteConfirmDismiss": {
    message: "Keep session",
    description: "Delete confirmation dialog dismiss button",
  },
  "agentSessions.deleteConfirmProceed": {
    message: "Delete session",
    description: "Delete confirmation dialog destructive proceed button",
  },
  "agentSessions.colActions": {
    message: "Actions",
    description: "Screen-reader label of the list's trailing actions column",
  },
  "agentSessions.filterActive": {
    message: "Recent",
    description: "List membership tab — the unarchived working set",
  },
  "agentSessions.filterArchived": {
    message: "Archived",
    description: "List membership tab — archived sessions only",
  },
  "agentSessions.filterAll": {
    message: "All",
    description: "List membership tab — archived and unarchived together",
  },
  "agentSessions.loadMore": {
    message: "Load more",
    description: "Button fetching the next page of sessions",
  },
  "agentSessions.loadingMore": {
    message: "Loading…",
    description: "Load-more button while the next page is in flight",
  },
  // --- Attachments (ADR095) ---
  "agentSessions.attachFiles": {
    message: "Attach files",
    description:
      "Paperclip button that opens the file picker in the agent composers",
  },
  "agentSessions.attachmentRemove": {
    message: "Remove {name}",
    description: "Accessible label of the remove button on an attachment chip",
  },
  "agentSessions.attachmentTooLarge": {
    message: "Larger than {max}",
    description: "Attachment chip error when a file exceeds the per-file limit",
  },
  "agentSessions.attachmentTooMany": {
    message: "Up to {max} files per message",
    description: "Attachment chip error when a message has too many files",
  },
  "agentSessions.attachmentDropHint": {
    message: "Drop files to attach",
    description: "Overlay shown while dragging files over a composer",
  },
  "agentSessions.sharedFileLabel": {
    message: "Shared a file",
    description: "Label above a file the agent shared with share_file",
  },
  "agentSessions.filesButton": {
    message: "Files",
    description: "Session header button that opens the session files",
  },
  "agentSessions.filesTitle": {
    message: "Session files",
    description: "Title of the session files sheet",
  },
  "agentSessions.filesDescription": {
    message: "Files you attached and files the agent shared in this session.",
    description: "Description under the session files sheet title",
  },
  "agentSessions.filesEmpty": {
    message:
      "No files yet. Attach files to a message, or ask the agent to share one.",
    description: "Empty state of the session files sheet",
  },
  "agentSessions.filesError": {
    message: "Could not load the session's files.",
    description: "Error state of the session files sheet",
  },
  "agentSessions.filesColumnName": {
    message: "Name",
    description: "Files table column: file name",
  },
  "agentSessions.filesColumnFrom": {
    message: "From",
    description: "Files table column: who added the file",
  },
  "agentSessions.filesColumnTurn": {
    message: "Turn",
    description: "Files table column: turn number",
  },
  "agentSessions.filesColumnSize": {
    message: "Size",
    description: "Files table column: file size",
  },
  "agentSessions.filesFromInput": {
    message: "You",
    description: "Files table: a file the user attached",
  },
  "agentSessions.filesFromOutput": {
    message: "Agent",
    description: "Files table: a file the agent shared",
  },
  "agentSessions.filesLoadMore": {
    message: "Load more",
    description: "Files table: load the next page",
  },
  "agentSessions.attachmentsBlockSend": {
    message: "Remove the files that failed to upload to send",
    description: "Hint when failed attachment chips block sending",
  },
  "agentSessions.attachmentOpen": {
    message: "Open {name}",
    description:
      "Accessible label of an attachment thumbnail that opens the lightbox",
  },
  "agentSessions.attachmentDownload": {
    message: "Download {name}",
    description: "Accessible label of an attachment download card",
  },
  "agentSessions.attachmentUnavailable": {
    message: "Unavailable",
    description:
      "Shown on an attachment whose download link could not be loaded",
  },
  "agentSessions.attachmentUploading": {
    message: "Uploading, {percent}%",
    description: "Screen-reader status of an attachment chip while uploading",
  },
  "agentSessions.attachmentReady": {
    message: "Uploaded",
    description:
      "Screen-reader status of an attachment chip once its upload landed",
  },
  "agentSessions.attachmentHttpError": {
    message: "Upload failed (HTTP {status})",
    description:
      "Attachment chip error when the server answered without a message",
  },
  "agentSessions.attachmentNetworkError": {
    message: "Upload failed: network error",
    description:
      "Attachment chip error when the upload could not reach the server",
  },
  "agentSessions.attachmentsUploading": {
    message: "Waiting for files to finish uploading…",
    description: "Composer hint while attachment uploads block sending",
  },
  "agentSessions.spendWarningTitle": {
    message: "Agent model spend is at {percent}% of this month's cap",
    description: "Composer warning at 80% of the spend cap (ADR091 D6)",
  },
  "agentSessions.spendWarningBody": {
    message: "{used} of {cap} used. New model requests stop at the cap.",
    description: "Composer warning body",
  },
  "agentSessions.spendWarningBodyCharge": {
    message:
      "{used} of {cap} used beyond billing credits. Billing credits pay first; once spend beyond them reaches {cap}, the card on file is charged and sessions keep running. New model requests stop only if the charge fails.",
    description:
      "Composer warning body when the cap is a new workspace's charge point (ADR091 D10.2a); {used} is the spend billing credits leave",
  },
  "agentSessions.spendWarningBodyCeiling": {
    message:
      "{used} of {cap} used beyond billing credits. Billing credits pay first; new model requests stop once spend beyond them reaches {cap}.",
    description:
      "Composer warning body when the trust tier's ceiling binds on a workspace bex cannot charge (payment hold, excluded or comped) and the spend it counts, what billing credits leave ({used}), differs from month-to-date",
  },
  "agentSessions.spendReachedTitle.cap": {
    message: "Monthly agent model spend cap reached",
    description: "Composer refusal title: the workspace's own cap",
  },
  "agentSessions.spendReachedTitle.newWorkspace": {
    message: "New-workspace spend limit reached",
    description: "Composer refusal title: the T0 trust-tier ceiling",
  },
  "agentSessions.spendReachedTitle.locked": {
    message: "Agent model spend is on hold",
    description: "Composer refusal title: a payment hold",
  },
  "agentSessions.spendReachedBody.cap": {
    message:
      "This workspace has used {used} of its {cap} monthly cap, so new sessions can't start. A workspace admin can raise the cap, or it resets on the 1st (UTC).",
    description: "Composer refusal body: the workspace's own cap",
  },
  "agentSessions.spendReachedBody.capMax": {
    message:
      "This workspace has used {used} of its {cap} monthly cap, the most it can be set to, so new sessions can't start. The cap resets on the 1st (UTC); {support} if you need a higher limit.",
    description:
      "Composer refusal body: the workspace's own cap binds at its maximum, so no admin can raise it",
  },
  "agentSessions.spendReachedBody.newWorkspace": {
    message:
      "New workspaces can spend up to {cap} on the bex-provided model until their first successful payment. The limit rises after that, or resets on the 1st (UTC).",
    description: "Composer refusal body: the T0 trust-tier ceiling",
  },
  "agentSessions.spendReachedBody.locked": {
    message:
      "A failed or disputed payment limits this workspace's agent model spend to {cap}. Settle the outstanding payment in Billing, then start a new session.",
    description: "Composer refusal body: a payment hold",
  },
  "agentSessions.spendIncreaseCap": {
    message: "Increase cap",
    description: "Admin action linking to Settings \u2192 Agents",
  },
  "agentSessions.spendGoToBilling": {
    message: "Go to Billing",
    description: "Link to the Billing page",
  },
  "agentSessions.spendBalanceDueTitle": {
    message: "A payment failed",
    description: "Composer refusal title: BILLING_BALANCE_DUE",
  },
  "agentSessions.spendBalanceDueBody": {
    message:
      "Agent sessions on the bex-provided model are paused until the outstanding invoice is paid.",
    description: "Composer refusal body: BILLING_BALANCE_DUE",
  },
  "agentSessions.spendReachedHiddenTitle": {
    message: "Agent model spend limit reached",
    description:
      "Composer refusal title at the spend cap, for a member whose role cannot view billing details (no figures, w9/144)",
  },
  "agentSessions.spendReachedHiddenBody": {
    message:
      "This workspace has reached its agent model spend limit, so new sessions on the bex-provided model can't start. Ask a workspace admin.",
    description:
      "Composer refusal body at the spend cap, for a member whose role cannot view billing details (no figures, w9/144)",
  },
  "agentSessions.errors.AGENT_SESSION_TRUST_LIMIT": {
    message:
      "New workspaces can run {limit} agent sessions on the bex-provided model at once until their first successful payment. Wait for a running session to finish or stop one, then try again.",
    description: "Mapped message for AGENT_SESSION_TRUST_LIMIT (ADR091 D10.1)",
  },
  "agentSessions.errors.AGENT_SESSION_TRUST_LIMIT_locked": {
    message:
      "After a failed or disputed payment, this workspace can run {limit} agent sessions on the bex-provided model at once. Settle the outstanding payment in Billing to lift the limit.",
    description:
      "Mapped message for AGENT_SESSION_TRUST_LIMIT while a payment hold applies",
  },
  "agentSessions.errors.AGENT_SESSION_SPEND_LIMIT_INVALID": {
    message: "The spend limit must be more than $0 and at most $100,000.",
    description:
      "Mapped message for AGENT_SESSION_SPEND_LIMIT_INVALID (ADR094 D8)",
  },
  "agentSessions.errors.AGENT_SESSION_SPEND_LIMIT_UNAVAILABLE": {
    message:
      "A spend limit only applies to sessions on the bex-provided model. This workspace uses its own model key, so clear the limit or switch the workspace to the bex model in Settings → Agents.",
    description:
      "Mapped message for AGENT_SESSION_SPEND_LIMIT_UNAVAILABLE (ADR094 D8)",
  },
  "agentSessions.spendLimitLabel": {
    message: "Spend limit (USD)",
    description:
      "Composer — label/aria-label of the optional per-session spend ceiling input",
  },
  "agentSessions.spendLimitPlaceholder": {
    message: "Spend limit",
    description:
      "Composer — placeholder of the optional per-session spend ceiling input",
  },
  "agentSessions.spendLimitHint": {
    message:
      "Optional. The session stops once its bex-model spend reaches this amount (more than $0, at most $100,000).",
    description: "Composer — help text under the spend limit input",
  },
  "agentSessions.spendLimitInvalid": {
    message:
      "Enter an amount more than $0 and at most $100,000, or leave it blank.",
    description: "Composer — inline error for an out-of-range spend limit",
  },
  "agentSessions.failureSessionSpendLimitReached": {
    message:
      "This session stopped because its model spend reached the session limit of {limit}. Start a new session with a higher limit to continue.",
    description:
      "Failure callout for AGENT_MODEL_SPEND_CAP_REACHED when the session's own maxSpendUSD ceiling was hit",
  },
  "agentSessions.spendNote": {
    message: "Model spend {spent}",
    description:
      "Session page — the session's model spend so far (outcome.cost)",
  },
  "agentSessions.spendNoteWithLimit": {
    message: "Model spend {spent} of the {limit} session limit",
    description:
      "Session page — model spend so far beside the session's spend limit",
  },
  "agentSessions.costNote": {
    message: "Cost {total} · model {model}, compute {compute}",
    description:
      "Session page — the session's total cost so far (outcome.cost.totalUSD) with its model and sandbox compute parts",
  },
  "agentSessions.costNoteWithLimit": {
    message:
      "Cost {total} · model {model} of the {limit} session limit, compute {compute}",
    description:
      "Session page — total cost with its parts; the session spend limit caps the model part",
  },
  "agentSessions.resultTitle": {
    message: "Result",
    description:
      "Session page — heading over the turn's final structured result",
  },
  "agentSessions.resultDraftTitle": {
    message: "Draft result",
    description:
      "Session page — heading over the agent's not-yet-final structured result while the turn runs",
  },
  "agentSessions.resultDraftHint": {
    message: "Not final yet. The agent may still change it.",
    description: "Session page — note under a draft structured result",
  },
  "agentSessions.resultCopy": {
    message: "Copy JSON",
    description: "Session page — button copying the structured result",
  },
  "agentSessions.resultCopied": {
    message: "Copied",
    description: "Session page — toast after copying the structured result",
  },
  "agentSessions.failureSpendCapReached": {
    message:
      "This workspace reached its agent model spend limit for the month. An admin can raise the cap in Settings → Agents, or it resets on the 1st (UTC).",
    description: "Failure callout for AGENT_MODEL_SPEND_CAP_REACHED",
  },
  "agentSessions.failureRepoNotConnected": {
    message:
      "This workspace's GitHub connections no longer reach the session's repository, so bex couldn't clone it. Connect it again in Account Settings → Integrations, then try again.",
    description:
      "Failure callout for AGENT_SESSION_REPO_NOT_CONNECTED: the repository was disconnected after the session was created. A button beside it opens Account Settings → Integrations",
  },
  "agentSessions.failureStarterLostAccess": {
    message:
      "Stopped because the person who started this turn can no longer start agent turns in this workspace. A Developer or Admin can send a message to continue.",
    description:
      "Failure callout for AGENT_SESSION_STARTER_LOST_ACCESS: the turn was stopped because the member who started it was removed from the workspace or given a role that cannot start agent turns",
  },
  "agentSessions.failureBalanceDue": {
    message:
      "A payment for this workspace failed. Pay the outstanding invoice in Billing, then start a new session.",
    description: "Failure callout for BILLING_BALANCE_DUE",
  },
  "agentSessions.failureProviderScheduleHint": {
    message: "The automation's next scheduled run will happen as usual.",
    description:
      "Failure callout line on an automation's session whose model provider failed (AGENT_SESSION_MODEL_PROVIDER_UNAVAILABLE, AGENT_SESSION_MODEL_RATE_LIMITED)",
  },
  "agentSessions.failureLimitTitle": {
    message: "Turn stopped at a limit",
    description:
      "Failure callout heading when the turn ended on one of its limits, not on a fault (AGENT_SESSION_TURN_LIMIT_REACHED, w36/040)",
  },
  "agentSessions.failureSetupTitle": {
    message: "Repository setup failed",
    description:
      "Failure callout heading when a repository setup step failed (AGENT_SESSION_SETUP_FAILED)",
  },
  "agentSessions.failureSetupHint": {
    message:
      "A setup step in this repository's environment failed, so the agent didn't start and no model spend accrued. Fix the step in Settings → Agents → Repository environments, then retry.",
    description:
      "Failure callout guidance under the recorded reason (which names the step and its exit code) for AGENT_SESSION_SETUP_FAILED",
  },
  "agentSessions.failureSetupAction": {
    message: "Edit repository environment",
    description:
      "Failure callout button opening Settings → Repository environments",
  },
  "agentSessions.costTotal": {
    message: "{amount} model cost",
    description: "Session header: the session's model cost (ADR091 D6)",
  },
  "agentSessions.costTotalAll": {
    message: "{amount} total cost",
    description:
      "Session header: the session's total cost so far, model plus sandbox compute (outcome.cost.totalUSD, w9/m178)",
  },
  "agentSessions.costBreakdown": {
    message: "Model {model} · compute {compute}",
    description:
      "Session header cost popover: the model and sandbox compute parts of the total",
  },
  "agentSessions.costByo": {
    message: "Billed by your provider",
    description: "Session header: a BYO-key session has no bex model cost",
  },
  "agentSessions.costTitle": {
    message: "Model cost by turn",
    description: "Heading of the per-turn cost popover",
  },
  "agentSessions.costTurn": {
    message: "Turn {turn}",
    description: "One turn's row in the cost popover",
  },
  "agentSessions.costSetup": {
    message: "Before the first turn",
    description: "Requests recorded before the first turn",
  },
  "agentSessions.costTurnTokens": {
    message: "{input} input · {output} output · {cache} cache tokens",
    description: "A turn's token counts",
  },
  "agentSessions.costTurnEstimated_one": {
    message: "Includes {count} stopped request, charged on an estimate",
    description: "Marks a turn's requests stopped before their usage arrived",
  },
  "agentSessions.costTurnEstimated_other": {
    message: "Includes {count} stopped requests, charged on an estimate",
    description: "Marks a turn's requests stopped before their usage arrived",
  },
  "agentSessions.costPricing": {
    message: "Billed at the model provider's cost + 30%.",
    description: "Pricing statement in the cost popover",
  },
  "agentSessions.secretsButton": {
    message: "Secrets",
    description: "Composer toolbar: the Secrets button label/tooltip (ADR098)",
  },
  "agentSessions.secretsButtonCount_one": {
    message: "Secrets ({count} attached)",
    description:
      "Composer Secrets button accessible label when secrets are attached",
  },
  "agentSessions.secretsButtonCount_other": {
    message: "Secrets ({count} attached)",
    description:
      "Composer Secrets button accessible label when secrets are attached",
  },
  "agentSessions.secretsTitle": {
    message: "Secrets for this session",
    description: "Composer Secrets popover heading",
  },
  "agentSessions.secretsDescription": {
    message:
      "The agent reads each one as an environment variable. Values are never shown again and are redacted from the transcript.",
    description: "Composer Secrets popover description",
  },
  "agentSessions.secretsWorkspace": {
    message: "Workspace secrets",
    description:
      "Composer Secrets popover: workspace agent secrets list heading",
  },
  "agentSessions.secretsWorkspaceLoadFailed": {
    message: "Couldn't load the workspace's agent secrets.",
    description:
      "Composer secrets panel error when the workspace secret list fails to load",
  },
  "agentSessions.secretsWorkspaceEmpty": {
    message: "No workspace secrets yet.",
    description: "Composer Secrets popover: no workspace agent secrets",
  },
  "agentSessions.secretsManage": {
    message: "Manage in Settings",
    description: "Composer Secrets popover: link to Settings \u2192 Agents",
  },
  "agentSessions.secretsInline": {
    message: "Only for this session",
    description: "Composer Secrets popover: inline secrets heading",
  },
  "agentSessions.secretsRemove": {
    message: "Remove {name}",
    description:
      "Composer Secrets popover: remove an inline secret (accessible label)",
  },
  "agentSessions.secretsNamePlaceholder": {
    message: "NAME",
    description: "Composer Secrets popover: inline secret name placeholder",
  },
  "agentSessions.secretsNameLabel": {
    message: "Secret name",
    description: "Composer Secrets popover: inline secret name field label",
  },
  "agentSessions.secretsValuePlaceholder": {
    message: "Value",
    description: "Composer Secrets popover: inline secret value placeholder",
  },
  "agentSessions.secretsValueLabel": {
    message: "Secret value",
    description: "Composer Secrets popover: inline secret value field label",
  },
  "agentSessions.secretsAdd": {
    message: "Add",
    description: "Composer Secrets popover: add an inline secret",
  },
  "agentSessions.secretsHint": {
    message: "Deleted with the session.",
    description: "Composer Secrets popover: inline secret lifetime hint",
  },
  "agentSessions.secretsFull": {
    message: "A session takes at most 20 secrets.",
    description: "Composer Secrets popover: session secret limit reached",
  },
  "agentSessions.secretsDuplicate": {
    message: "This session already has a secret with that name.",
    description: "Composer Secrets popover: duplicate inline secret name",
  },
  "agentSessions.secretsScopeRepo": {
    message: "This repository",
    description:
      "Composer Secrets popover: hint beside a secret scoped to the chosen repository, included",
  },
  "agentSessions.secretsScopeOtherRepo": {
    message: "Only on {repo}",
    description:
      "Composer Secrets popover: hint beside a secret scoped to another repository, not available here",
  },
  "agentSessions.appliedSecretsTitle": {
    message: "Secrets in the latest turn",
    description:
      "Session header: heading of the applied-secrets popover (names and sources, never values)",
  },
  "agentSessions.appliedSecretSource.inline": {
    message: "this session",
    description:
      "Applied secret source: an inline secret given to this session only",
  },
  "agentSessions.appliedSecretSource.explicit": {
    message: "selected",
    description: "Applied secret source: a workspace secret the session picked",
  },
  "agentSessions.appliedSecretSource.repo": {
    message: "repository",
    description:
      "Applied secret source: a workspace secret scoped to the session's repository",
  },
  "agentSessions.appliedSecretSource.workspace": {
    message: "workspace",
    description:
      "Applied secret source: a workspace secret every session receives",
  },
  "agentSessions.metaSecrets_one": {
    message: "{count} secret",
    description:
      "Detail header \u2014 number of attached secrets (singular, ADR098)",
  },
  "agentSessions.metaSecrets_other": {
    message: "{count} secrets",
    description:
      "Detail header \u2014 number of attached secrets (plural, ADR098)",
  },
  "agentSessions.skillsButton": {
    message: "Skills",
    description: "Composer toolbar: the Skills button label/tooltip (ADR099)",
  },
  "agentSessions.skillsButtonCount_one": {
    message: "Skills ({count} chosen)",
    description:
      "Composer Skills button accessible label when skills are chosen",
  },
  "agentSessions.skillsButtonCount_other": {
    message: "Skills ({count} chosen)",
    description:
      "Composer Skills button accessible label when skills are chosen",
  },
  "agentSessions.skillsTitle": {
    message: "Skills for this turn",
    description: "Composer Skills popover heading",
  },
  "agentSessions.skillsDescription": {
    message:
      "The agent follows each chosen skill. Enabled skills it may also apply on its own.",
    description: "Composer Skills popover description",
  },
  "agentSessions.skillsLoadFailed": {
    message: "Couldn't load the workspace skills.",
    description: "Composer Skills popover: list failed",
  },
  "agentSessions.skillsEmpty": {
    message: "No skills in this workspace yet.",
    description: "Composer Skills popover: none exist",
  },
  "agentSessions.skillsManage": {
    message: "Manage skills",
    description: "Composer Skills popover link to Settings → Agents",
  },
  "agentSessions.skillsArgumentsLabel": {
    message: "Arguments for {name}",
    description: "Composer Skills popover: argument field label",
  },
  "agentSessions.skillsArgumentsPlaceholder": {
    message: "Arguments (optional)",
    description: "Composer Skills popover: argument field placeholder",
  },
  "agentSessions.skillsArgumentsInvalid": {
    message: "Arguments are one line, up to 4 KiB.",
    description: "Composer Skills popover: invalid arguments",
  },
  "agentSessions.skillsFull": {
    message: "A turn can use at most 5 skills.",
    description: "Composer Skills popover: limit reached",
  },
  "agentSessions.skillsHint": {
    message: "Arguments fill $ARGUMENTS in the skill.",
    description: "Composer Skills popover hint",
  },
  "agentSessions.skillsRemove": {
    message: "Remove {name}",
    description: "Accessible label of a chosen skill chip's remove button",
  },
  "agentSessions.turnSkills": {
    message: "Skills used in this turn",
    description: "Accessible label of a transcript turn's skill pills",
  },
  "agentSessions.turnOrigins": {
    message: "What steered this turn",
    description:
      "Accessible label of the lines above a transcript turn that PR feedback started (w9/m344)",
  },
  "agentSessions.turnOriginReview": {
    message: "Steered by a review from @{author}",
    description:
      "A turn started by a pull-request review; {author} is the reviewer's GitHub login. Links to the review",
  },
  "agentSessions.turnOriginReviewAnonymous": {
    message: "Steered by a PR review",
    description:
      "A turn started by a pull-request review whose author is unknown. Links to the review",
  },
  "agentSessions.turnOriginComment": {
    message: "Steered by a PR comment from @{author}",
    description:
      "A turn started by a pull-request comment; {author} is the commenter's GitHub login. Links to the comment",
  },
  "agentSessions.turnOriginCommentAnonymous": {
    message: "Steered by a PR comment",
    description:
      "A turn started by a pull-request comment whose author is unknown. Links to the comment",
  },
  "agentSessions.turnOriginCiFailure": {
    message: "Steered by a failed CI run",
    description:
      "A turn started by a failed CI run on the pull request. Links to the failed checks",
  },
  "agentSessions.turnOriginCiFailureOnBase": {
    message:
      "Steered by a failed CI run; some checks also fail on {base}, not because of this change",
    description:
      "A turn started by a failed CI run on the pull request where at least one failing check also fails on the base branch ({base}, a branch name), so the pull request did not cause it. Links to the failed checks",
  },
  "agentSessions.turnOriginsStart": {
    message: "What started this session",
    description:
      "Accessible label of the line above a session's first turn when a /bex comment on a pull request started it (w9/m348)",
  },
  "agentSessions.turnOriginStartComment": {
    message: "Started from @{author}'s comment",
    description:
      "The first turn of a session a /bex pull-request comment started; {author} is the commenter's GitHub login. Links to the comment",
  },
  "agentSessions.turnOriginStartCommentAnonymous": {
    message: "Started from a PR comment",
    description:
      "The first turn of a session a /bex pull-request comment started, when the commenter is unknown. Links to the comment",
  },
  "agentSessions.lineage.childSessions": {
    message: "Child sessions",
    description:
      "Heading of the block listing sessions the agent spawned, in the parent session's transcript",
  },
  "agentSessions.lineage.childCardTitle": {
    message: "Created a session",
    description:
      "Small label above a child session's title on its card in the parent's transcript",
  },
  "agentSessions.lineage.agentsPanel": {
    message: "Agents",
    description:
      "Heading of the session page's right-hand panel listing the sessions below this one",
  },
  "agentSessions.lineage.viewSession": {
    message: "View session",
    description: "Link on an Agents panel row that opens that child session",
  },
  "agentSessions.lineage.parentSession": {
    message: "Parent session",
    description:
      "Link in the Agents panel of a child session that opens its parent",
  },
  "agentSessions.lineage.collapsePanel": {
    message: "Collapse the Agents panel",
    description:
      "Accessible label of the button that collapses the Agents panel",
  },
  "agentSessions.lineage.expandPanel": {
    message: "Expand the Agents panel",
    description: "Accessible label of the button that expands the Agents panel",
  },
  "agentSessions.lineage.collapseChildren": {
    message: "Hide child sessions",
    description:
      "Accessible label of a sidebar row's button that collapses its nested child sessions",
  },
  "agentSessions.lineage.expandChildren": {
    message: "Show child sessions",
    description:
      "Accessible label of a sidebar row's button that expands its nested child sessions",
  },
  "agentSessions.lineage.status.working": {
    message: "Working",
    description:
      "Status group and badge of a child session that is still running",
  },
  "agentSessions.lineage.status.done": {
    message: "Done",
    description:
      "Status group and badge of a child session that finished successfully",
  },
  "agentSessions.lineage.status.failed": {
    message: "Failed",
    description: "Status group and badge of a child session that failed",
  },
  "agentSessions.lineage.status.canceled": {
    message: "Canceled",
    description: "Status group and badge of a child session that was canceled",
  },
  "agentSessions.sidebarMine": {
    message: "Mine",
    description:
      "Sessions sidebar — show only the sessions you started (Devin's default)",
  },
  "agentSessions.sidebarEveryone": {
    message: "Everyone",
    description: "Sessions sidebar — show every member's sessions",
  },
  "agentSessions.sidebarOwnerFilter": {
    message: "Whose sessions",
    description:
      "Sessions sidebar — accessible name of the Mine/Everyone toggle",
  },
  "agentSessions.sidebarEmptyMine": {
    message: "No sessions started by you. Older sessions are under Everyone.",
    description:
      "Sessions sidebar — empty state under Mine. Sessions from before 2026-11-08 record no starter, so they appear only under Everyone",
  },
  "agentSessions.startedByPerson": {
    message: "Started by {name}",
    description: "Session header and list rows — who started the session",
  },
  "agentSessions.startedForPerson": {
    message: "for {name}",
    description:
      "Session header — after 'Started by automation X': the member the automation runs as",
  },
  "agentSessions.editTags": {
    message: "Edit tags",
    description: "Session header menu — open the tag editor",
  },
  "agentSessions.editTagsTitle": {
    message: "Edit tags",
    description: "Tag editor dialog title",
  },
  "agentSessions.editTagsDescription": {
    message:
      "Tags replace the session's current tags. Separate them with commas or spaces; leave empty to clear.",
    description: "Tag editor dialog description",
  },
  "agentSessions.editTagsHint": {
    message:
      "Up to 20 tags: lowercase letters, digits, colon, underscore or hyphen.",
    description: "Tag editor dialog — the tag rules",
  },
  "agentSessions.editTagsSave": {
    message: "Save tags",
    description: "Tag editor dialog — save button",
  },
  "agentSessions.editTagsSaved": {
    message: "Tags saved",
    description: "Toast after the tags were replaced",
  },
  "agentSessions.settings": {
    message: "Settings",
    description: "Session header menu — open the session's settings (w10/m599)",
  },
  "agentSessions.settingsTitle": {
    message: "Session settings",
    description: "Session settings dialog title (w10/m599)",
  },
  "agentSessions.settingsDescription": {
    message:
      "What applies to this session while it runs. Only a workspace admin changes it.",
    description:
      "Session settings dialog description: the settings apply while the session runs and only a workspace admin changes them (w10/m599)",
  },
  "agentSessions.settingsGithubCliHint": {
    message:
      "Off turns gh off for this session and the sessions it starts from their next gh call. On or Inherit gives gh back from the session's next turn.",
    description:
      "Session settings dialog — when a GitHub CLI change applies: an off at the next gh call, an on or inherit at the next turn (w10/m599)",
  },
  "agentSessions.settingsSave": {
    message: "Save settings",
    description: "Session settings dialog — save button (w10/m599)",
  },
  "agentSessions.settingsSaved": {
    message: "Settings saved",
    description: "Toast after a session's settings were saved (w10/m599)",
  },
  "agentSessions.terminalButton": {
    message: "Terminal",
    description:
      "Session header button that opens the session's Terminal (w10/m615)",
  },
  "agentSessions.terminalTitle": {
    message: "Terminal",
    description: "Title of the sheet holding the session's Terminal",
  },
  "agentSessions.terminalDescription": {
    message:
      "A shell in this session's sandbox, in /workspace. Opening it starts a sandbox that closed.",
    description: "Description under the Terminal sheet's title",
  },
  "agentSessions.terminalConnecting": {
    message: "Connecting to the sandbox…",
    description: "Terminal status while it connects to the sandbox",
  },
  "agentSessions.terminalStarting": {
    message: "Starting the sandbox…",
    description: "Terminal status while the session's sandbox starts",
  },
  "agentSessions.terminalStartingDetail": {
    message: "The shell opens once the sandbox is up, usually within a minute.",
    description: "Terminal detail while the session's sandbox starts",
  },
  "agentSessions.terminalStillStarting": {
    message:
      "Still starting the sandbox ({elapsed}). The shell opens once it is up.",
    description:
      "Terminal detail every 30 seconds while the sandbox still starts; {elapsed} is how long, e.g. 1m 30s",
  },
  "agentSessions.terminalConnected": {
    message: "Connected",
    description: "Terminal status when the shell is live",
  },
  "agentSessions.terminalClosed": {
    message: "Session closed",
    description: "Terminal status when the shell ended",
  },
  "agentSessions.terminalErrorStatus": {
    message: "Connection error",
    description: "Terminal status when it failed to connect or errored",
  },
  "agentSessions.terminalEnded": {
    message: "Session ended",
    description: "Terminal status when the server ended it for a stated reason",
  },
  "agentSessions.terminalReconnect": {
    message: "Reconnect",
    description: "Button that opens the Terminal again",
  },
  "agentSessions.terminalErrorGeneric": {
    message: "Couldn't open a shell in the sandbox.",
    description: "Terminal generic connection error",
  },
  "agentSessions.terminalUnavailable": {
    message:
      "The in-browser terminal isn't enabled on this platform. Use Connect to open the sandbox over SSH instead.",
    description:
      "Terminal error when the browser terminal is not configured on the platform (503)",
  },
  "agentSessions.terminalCanceled": {
    message: "This session was canceled, so it has no sandbox to open.",
    description: "Why a canceled session's Terminal has nothing to open",
  },
  "agentSessions.terminalArchived": {
    message:
      "This session is archived, and its sandbox has closed. Unarchive it to open its Terminal.",
    description: "Why an archived session's Terminal has nothing to open",
  },
  "agentSessions.terminalCannotStart": {
    message:
      "This session isn't running, and its sandbox has closed. To start it again, send the session a message, then open the Terminal again.",
    description:
      "Terminal refusal for a member who may view the sandbox but not start it, as the SSH banner says",
  },
  "agentSessions.terminalStartRefused": {
    message: "The sandbox couldn't start: {reason}",
    description:
      "Terminal refusal when the sandbox could not start; {reason} is the refusal (payment method, billing, the live-sandbox limit)",
  },
  "agentSessions.terminalEndRevoked": {
    message: "Your access to this session ended.",
    description:
      "Terminal end reason: the caller lost access to the session (deliberately unspecific)",
  },
  "agentSessions.terminalEndSandboxGone": {
    message: "The sandbox stopped. Reconnect to start it again.",
    description: "Terminal end reason: the sandbox stopped under the shell",
  },
  "agentSessions.terminalEndTimeout": {
    message: "The Terminal reached its time limit. Reconnect to keep working.",
    description: "Terminal end reason: it reached its time limit",
  },
  "agentSessions.terminalEndUnverified": {
    message:
      "Your access couldn't be re-checked, so the Terminal closed. Reconnect to try again.",
    description:
      "Terminal end reason: the periodic access check could not complete",
  },
  "agentSessions.terminalEndNoSandbox": {
    message: "The sandbox didn't start. Reconnect to try again.",
    description:
      "Terminal end reason: the sandbox's start ended without a sandbox",
  },
  "agentSessions.terminalEndWakeTimeout": {
    message: "The sandbox didn't start in time. Reconnect to try again.",
    description:
      "Terminal end reason: the sandbox did not start within the start's ceiling",
  },
  "agentSessions.terminalSandboxClosed": {
    message: "This session's sandbox has closed. Start it to open a shell.",
    description:
      "Terminal sheet the page reopened from an earlier visit, on a session whose sandbox has closed: nothing starts until the button below is pressed (w10/060)",
  },
  "agentSessions.terminalStartSandbox": {
    message: "Start the sandbox",
    description:
      "Button in a reopened Terminal sheet that starts the session's closed sandbox and opens the shell (w10/060)",
  },
};

export default enAgentSessions;
