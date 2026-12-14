export type Maybe<T> = T | null;
export type InputMaybe<T> = Maybe<T>;
/** All built-in and custom scalars, mapped to their actual values */
export type Scalars = {
  ID: { input: string; output: string; }
  String: { input: string; output: string; }
  Boolean: { input: boolean; output: boolean; }
  Int: { input: number; output: number; }
  Float: { input: number; output: number; }
  JSONObject: { input: Record<string, unknown>; output: Record<string, unknown>; }
};

export type ApiToken = {
  __typename: 'APIToken';
  createdAt: Scalars['String']['output'];
  expiresAt: Maybe<Scalars['String']['output']>;
  id: Scalars['String']['output'];
  label: Scalars['String']['output'];
  lastUsedAt: Maybe<Scalars['String']['output']>;
  type: Scalars['String']['output'];
};

export type AcceptedOrganizationInvite = {
  __typename: 'AcceptedOrganizationInvite';
  joined: Scalars['Boolean']['output'];
  organizationId: Scalars['String']['output'];
  organizationName: Maybe<Scalars['String']['output']>;
  role: Scalars['String']['output'];
};

export type AcceptedWorkspaceInvite = {
  __typename: 'AcceptedWorkspaceInvite';
  authorizationPending: Maybe<Scalars['Boolean']['output']>;
  role: Maybe<Scalars['String']['output']>;
  workspaceId: Maybe<Scalars['String']['output']>;
  workspaceName: Maybe<Scalars['String']['output']>;
};

export type AccountApiKey = {
  __typename: 'AccountApiKey';
  apiKey: ApiKeyMetadata;
  workspaceId: Scalars['String']['output'];
  workspaceName: Scalars['String']['output'];
};

export type AccountDeletion = {
  __typename: 'AccountDeletion';
  state: Scalars['String']['output'];
};

export type AccountDeletionPreview = {
  __typename: 'AccountDeletionPreview';
  blocked: Array<AccountWorkspaceDisposition>;
  delete: Array<AccountWorkspaceDisposition>;
  leave: Array<AccountWorkspaceDisposition>;
};

export type AccountTwoFactorRequirements = {
  __typename: 'AccountTwoFactorRequirements';
  enrolled: Scalars['Boolean']['output'];
  requiredBy: Array<Scalars['String']['output']>;
};

export type AccountWorkspaceDisposition = {
  __typename: 'AccountWorkspaceDisposition';
  action: Scalars['String']['output'];
  id: Scalars['String']['output'];
  name: Scalars['String']['output'];
};

export type ActionDecision = {
  __typename: 'ActionDecision';
  action: Scalars['String']['output'];
  outcome: Scalars['String']['output'];
  precondition: Maybe<Scalars['String']['output']>;
  reason: Maybe<Scalars['String']['output']>;
};

/** A secret a session's latest turn received: its name and why. */
export type AgentAppliedSecret = {
  __typename: 'AgentAppliedSecret';
  name: Scalars['String']['output'];
  source: Scalars['String']['output'];
};

export type AgentAttachment = {
  __typename: 'AgentAttachment';
  createdAt: Scalars['String']['output'];
  direction: Scalars['String']['output'];
  downloadUrl: Scalars['String']['output'];
  expiresAt: Maybe<Scalars['String']['output']>;
  id: Scalars['String']['output'];
  mediaType: Scalars['String']['output'];
  name: Scalars['String']['output'];
  sessionId: Maybe<Scalars['String']['output']>;
  sha256: Scalars['String']['output'];
  size: Scalars['Float']['output'];
  turn: Maybe<Scalars['Int']['output']>;
};

export type AgentAttachmentLimits = {
  __typename: 'AgentAttachmentLimits';
  enabled: Scalars['Boolean']['output'];
  maxBytes: Scalars['Float']['output'];
  maxPerSession: Scalars['Int']['output'];
  maxPerTurn: Scalars['Int']['output'];
  maxSessionBytes: Scalars['Float']['output'];
};

/** A schedule trigger plus a session template that runs as the member who created it (ADR101). */
export type AgentAutomation = {
  __typename: 'AgentAutomation';
  consecutiveFailures: Scalars['Int']['output'];
  createdAt: Maybe<Scalars['String']['output']>;
  createdBy: Scalars['String']['output'];
  enabled: Scalars['Boolean']['output'];
  id: Scalars['String']['output'];
  lastFireAt: Maybe<Scalars['String']['output']>;
  lastSessionId: Maybe<Scalars['String']['output']>;
  name: Scalars['String']['output'];
  nextFireAt: Maybe<Scalars['String']['output']>;
  notifications: AgentAutomationNotifications;
  overlapPolicy: Scalars['String']['output'];
  ownerId: Scalars['String']['output'];
  pausedReason: Maybe<Scalars['String']['output']>;
  template: AgentAutomationTemplate;
  triggers: Array<AgentAutomationTrigger>;
  updatedAt: Maybe<Scalars['String']['output']>;
  version: Scalars['Int']['output'];
};

export type AgentAutomationAgentConfig = {
  __typename: 'AgentAutomationAgentConfig';
  agent: Scalars['String']['output'];
  /** This automation's gh binding: null inherits the workspace's automations default, false turns gh off for its sessions, true turns it on against an inherited off. Its sessions read it live, so an edit applies from their next gh call. */
  githubCli: Maybe<Scalars['Boolean']['output']>;
  model: Maybe<Scalars['String']['output']>;
  template: Maybe<Scalars['String']['output']>;
};

export type AgentAutomationAgentConfigInput = {
  agent: Scalars['String']['input'];
  /** Omit (or null) to inherit the workspace's automations default. Only a workspace admin may set or change a binding (AGENT_AUTOMATION_GITHUB_CLI_LOCKED, reason admin_required); an unchanged value is never re-checked. false turns gh off for the automation's sessions. true turns it on against an inherited off, which nobody may while the workspace's gh off is mandatory (reason mandatory). */
  githubCli?: InputMaybe<Scalars['Boolean']['input']>;
  model?: InputMaybe<Scalars['String']['input']>;
  template?: InputMaybe<Scalars['String']['input']>;
};

/** An automation's fields. On update, omitted fields keep their value; triggers and template replace the stored ones whole. */
export type AgentAutomationInput = {
  enabled?: InputMaybe<Scalars['Boolean']['input']>;
  /** Update only: refuse unless the automation is still at this version. */
  ifVersion?: InputMaybe<Scalars['Int']['input']>;
  name?: InputMaybe<Scalars['String']['input']>;
  /** Which run outcomes email the creator; on create the default is {email: on_failure}. */
  notifications?: InputMaybe<AgentAutomationNotificationsInput>;
  /** skip (the default and the only policy so far): a fire while the previous run's session is still active is recorded skipped_overlap. */
  overlapPolicy?: InputMaybe<Scalars['String']['input']>;
  template?: InputMaybe<AgentAutomationTemplateInput>;
  /** Exactly one trigger, of type schedule. */
  triggers?: InputMaybe<Array<AgentAutomationTriggerInput>>;
};

export type AgentAutomationList = {
  __typename: 'AgentAutomationList';
  automations: Array<AgentAutomation>;
  nextCursor: Maybe<Scalars['String']['output']>;
  ownerId: Scalars['String']['output'];
};

/** How an automation tells its creator about runs (w9/m343). */
export type AgentAutomationNotifications = {
  __typename: 'AgentAutomationNotifications';
  /** always, on_failure, on_success or never: which run outcomes email the creator. */
  email: Scalars['String']['output'];
};

export type AgentAutomationNotificationsInput = {
  /** always, on_failure (the default), on_success or never. */
  email: Scalars['String']['input'];
};

/** One fire of an automation (ADR101 D3, D7). */
export type AgentAutomationRun = {
  __typename: 'AgentAutomationRun';
  automationId: Scalars['String']['output'];
  createdAt: Maybe<Scalars['String']['output']>;
  error: Maybe<Scalars['String']['output']>;
  fireAt: Maybe<Scalars['String']['output']>;
  missedTicks: Scalars['Int']['output'];
  outcome: Scalars['String']['output'];
  /** Where the session the run started stands: waiting for a sandbox machine, or a start that failed and why; null when the run started none or its session was deleted. */
  session: Maybe<AgentAutomationRunSession>;
  sessionId: Maybe<Scalars['String']['output']>;
  settledAt: Maybe<Scalars['String']['output']>;
};

export type AgentAutomationRunList = {
  __typename: 'AgentAutomationRunList';
  automationId: Scalars['String']['output'];
  nextCursor: Maybe<Scalars['String']['output']>;
  runs: Array<AgentAutomationRun>;
};

/** An automation run's session as the run's activity shows it (ADR047 § w10/m497). */
export type AgentAutomationRunSession = {
  __typename: 'AgentAutomationRunSession';
  /** A failed start's cause, beside failureReasonCode SANDBOX_START_FAILED only: pool_full, image_pull, runtime, quota or unknown. */
  failureCause: Maybe<Scalars['String']['output']>;
  failureReasonCode: Maybe<Scalars['String']['output']>;
  state: Scalars['String']['output'];
  /** What a working session waits for before its turn can start: sandbox_capacity while no sandbox machine has room for it; null otherwise. */
  waitingFor: Maybe<Scalars['String']['output']>;
  /** When the session began waiting for what waitingFor names; null when it does not wait. */
  waitingSince: Maybe<Scalars['String']['output']>;
};

/** When an automation fires (ADR101 D2). */
export type AgentAutomationSchedule = {
  __typename: 'AgentAutomationSchedule';
  at: Maybe<Scalars['String']['output']>;
  cron: Maybe<Scalars['String']['output']>;
  endsAt: Maybe<Scalars['String']['output']>;
  frequency: Scalars['String']['output'];
  minute: Maybe<Scalars['Int']['output']>;
  runAt: Maybe<Scalars['String']['output']>;
  timezone: Scalars['String']['output'];
  weekdays: Maybe<Array<Scalars['String']['output']>>;
};

export type AgentAutomationScheduleInput = {
  /** HH:MM, 24-hour. */
  at?: InputMaybe<Scalars['String']['input']>;
  /** Five fields, for custom. */
  cron?: InputMaybe<Scalars['String']['input']>;
  /** RFC 3339 instant, exclusive. */
  endsAt?: InputMaybe<Scalars['String']['input']>;
  /** once, hour, day, week or custom. */
  frequency: Scalars['String']['input'];
  minute?: InputMaybe<Scalars['Int']['input']>;
  /** RFC 3339 instant, for once. */
  runAt?: InputMaybe<Scalars['String']['input']>;
  /** An IANA time zone name. */
  timezone: Scalars['String']['input'];
  /** mon..sun */
  weekdays?: InputMaybe<Array<Scalars['String']['input']>>;
};

/** The session each fire starts (ADR101 D5). */
export type AgentAutomationTemplate = {
  __typename: 'AgentAutomationTemplate';
  agentConfig: AgentAutomationAgentConfig;
  branch: Maybe<Scalars['String']['output']>;
  egressAllowlist: Maybe<Array<Scalars['String']['output']>>;
  maxSpendUSD: Maybe<Scalars['Float']['output']>;
  outputRequired: Maybe<Scalars['Boolean']['output']>;
  /** The JSON Schema each session's result must satisfy, as JSON text, or null. */
  outputSchema: Maybe<Scalars['String']['output']>;
  repo: Maybe<Scalars['String']['output']>;
  secretNames: Maybe<Array<Scalars['String']['output']>>;
  skills: Maybe<Array<AgentSessionSkill>>;
  tags: Maybe<Array<Scalars['String']['output']>>;
  task: Scalars['String']['output'];
  title: Maybe<Scalars['String']['output']>;
};

/** The session each fire starts: a create-session request without resumeSessionId, attachments, inline secrets and idempotencyKey. */
export type AgentAutomationTemplateInput = {
  agentConfig: AgentAutomationAgentConfigInput;
  branch?: InputMaybe<Scalars['String']['input']>;
  egressAllowlist?: InputMaybe<Array<Scalars['String']['input']>>;
  /** Required when the model is platform-metered. */
  maxSpendUSD?: InputMaybe<Scalars['Float']['input']>;
  outputRequired?: InputMaybe<Scalars['Boolean']['input']>;
  /** A JSON Schema object as JSON text. */
  outputSchema?: InputMaybe<Scalars['String']['input']>;
  repo?: InputMaybe<Scalars['String']['input']>;
  /** Workspace agent secrets exposed as env vars. */
  secretNames?: InputMaybe<Array<Scalars['String']['input']>>;
  skills?: InputMaybe<Array<AgentSessionSkillInput>>;
  tags?: InputMaybe<Array<Scalars['String']['input']>>;
  task: Scalars['String']['input'];
  title?: InputMaybe<Scalars['String']['input']>;
};

export type AgentAutomationTrigger = {
  __typename: 'AgentAutomationTrigger';
  schedule: Maybe<AgentAutomationSchedule>;
  type: Scalars['String']['output'];
};

export type AgentAutomationTriggerInput = {
  schedule?: InputMaybe<AgentAutomationScheduleInput>;
  /** schedule */
  type: Scalars['String']['input'];
};

export type AgentDataUse = {
  __typename: 'AgentDataUse';
  acknowledgedAt: Maybe<Scalars['String']['output']>;
  acknowledgedBy: Maybe<Scalars['String']['output']>;
  agent: Scalars['String']['output'];
};

export type AgentEnvironment = {
  __typename: 'AgentEnvironment';
  /** Each agent profile whose model provider may train on what its sessions send, and the admin acknowledgement turning it on requires. */
  agentDataUse: Array<AgentDataUse>;
  /** Reaching nextChargeThresholdUsd charges the workspace's card and it keeps working. False where bex cannot charge it (no subscription, excluded or comped), on its own model key, or under a payment hold. */
  agentModelChargesAtThreshold: Maybe<Scalars['Boolean']['output']>;
  /** The billing credit (USD) taken off this charge window's agent-model spend before the card is charged: credits pay first. 0 until bex has read the balance in this window; null when the store is off. */
  agentModelCreditUsd: Maybe<Scalars['Float']['output']>;
  /** The highest override an admin may set (10x the plan default). */
  agentModelMaxSpendCapUsd: Maybe<Scalars['Float']['output']>;
  /** Effective monthly agent-model spend cap in USD: min(the admin override or the plan default, the trust tier's ceiling). */
  agentModelMonthlySpendCapUsd: Maybe<Scalars['Float']['output']>;
  /** The plan's default monthly agent-model spend cap in USD. */
  agentModelPlanSpendCapUsd: Maybe<Scalars['Float']['output']>;
  /** The admin's spend cap override in USD; null means the plan default. */
  agentModelSpendCapOverrideUsd: Maybe<Scalars['Float']['output']>;
  /** Platform-model requests are refused at the spend cap now. False while the next request would charge the card at the trust tier's threshold instead. */
  agentModelSpendCapReached: Maybe<Scalars['Boolean']['output']>;
  /** The trust tier's ceiling, not the plan default or override, sets the effective spend cap. */
  agentModelSpendCapTierLimited: Maybe<Scalars['Boolean']['output']>;
  /** Month-to-date agent-model spend in USD (UTC calendar month). */
  agentModelSpendMonthToDateUsd: Maybe<Scalars['Float']['output']>;
  /** The agent-model spend (USD) a threshold charge would collect now: this charge window's spend less the billing credit and the charges already paid in it. */
  agentModelUnbilledUsd: Maybe<Scalars['Float']['output']>;
  /** Devin's "Allow all models" mode: true while the workspace offers every platform catalog model, one added to the catalog later included; false under an allowlist (enabledModels), which leaves a model added to the catalog later off (newModels) even while it lists every current model, or a filter by provider (enabledProviders). True on the workspace's own key, where any model id is accepted. */
  allowAllModels: Scalars['Boolean']['output'];
  /** The gh binding of the sessions the workspace's automations start: null inherits githubCliEnabled, false turns gh off for them, true turns it on for them. An automation's own template.agentConfig.githubCli wins over it, and it has no effect under a mandatory off. */
  automationsGithubCliEnabled: Maybe<Scalars['Boolean']['output']>;
  /** A failed invoice is unpaid, so platform-model requests are refused with BILLING_BALANCE_DUE until it is paid. */
  billingBalanceDue: Maybe<Scalars['Boolean']['output']>;
  customHosts: Array<Scalars['String']['output']>;
  defaultModel: Maybe<Scalars['String']['output']>;
  /** The sandbox template a session or automation run that names none runs on: the workspace default, else agent. */
  defaultTemplate: Scalars['String']['output'];
  /** The agent profiles members can start sessions with, as the workspace's admins chose. */
  enabledAgents: Array<Scalars['String']['output']>;
  /** The catalog models the workspace's admins left on: the models a claude session, a message, an automation and defaultModel may name, the catalog's default always first. Every catalog model, one added to the catalog later included, while allowAllModels is true; otherwise an allowlist, and a model added to the catalog later is off (newModels) until an admin turns it on, even when the allowlist lists every earlier model. Under a filter by provider (enabledProviders) it is every catalog model of a listed provider, one added later included, plus the catalog's default. A defaultModel not listed here does not take effect: the catalog's default runs. Empty on the workspace's own key. */
  enabledModels: Array<Scalars['String']['output']>;
  /** The providers the workspace's admins allow while its models are filtered by provider, Devin's other filter type (one at a time): every catalog model of a listed provider is offered, one added to the catalog later included, plus the catalog's default, and a model of any other provider is off. Null while the list is by model (enabledModels, newModels) and on the workspace's own key. */
  enabledProviders: Maybe<Array<Scalars['String']['output']>>;
  /** Whether the workspace's repo sessions get a gh that reaches their repository through bex; true unless an admin turned it off. Off, turns dispatched afterwards get no gh configuration and a running session's next gh call is refused; Git pushes to the session branch and the bex MCP tools keep working. */
  githubCliEnabled: Scalars['Boolean']['output'];
  /** Whether the workspace's gh off is mandatory: while githubCliEnabled is false, no automations default, automation or session turns gh back on. No effect while githubCliEnabled is true. */
  githubCliMandatory: Scalars['Boolean']['output'];
  /** Whether the workspace's plan lets its admins set idleTimeoutMinutes (Enterprise). */
  idleTimeoutConfigurable: Scalars['Boolean']['output'];
  /** How long, in minutes, the sandbox of a session a person started stays up after its turn ends or its last editor disconnects: the workspace's own timeout on Enterprise, else the platform's 5. A closed session's next message runs in a fresh sandbox. Automations' and child sessions' sandboxes close when their turn ends. */
  idleTimeoutMinutes: Scalars['Int']['output'];
  modelKeySet: Scalars['Boolean']['output'];
  /** True on the platform model route, whose gateway pins each claude session to the catalog model it chose. */
  modelPinned: Scalars['Boolean']['output'];
  modelSource: AgentModelSource;
  /** The whole platform model catalog, its default first; enabledModels is the part members may choose. Empty on the workspace's own key, where any model id is accepted. */
  models: Array<Scalars['String']['output']>;
  networkTier: AgentNetworkTier;
  /** The catalog models off only because they joined the catalog after an admin narrowed the list (the allowlist predates them), apart from the ones an admin turned off; an admin turns one on through enabledModels. Empty while every model is allowed, under a filter by provider (a model of an unlisted provider is off by the filter) and on the workspace's own key. */
  newModels: Array<Scalars['String']['output']>;
  /** The agent-model spend beyond billing credits (which pay first) at which the card is charged mid-cycle; null at the top tier (month-end only) and wherever bex would not charge it (a payment hold, an unpaid invoice, the workspace's own key, or an unchargeable workspace). */
  nextChargeThresholdUsd: Maybe<Scalars['Float']['output']>;
  ownerId: Scalars['String']['output'];
  /** The platform catalog's default model; models lists every choice. */
  pinnedModel: Maybe<Scalars['String']['output']>;
  /** The platform catalog's providers in catalog order, a model's provider being its id's prefix before /: what enabledProviders may list. Empty where models is. */
  providers: Array<Scalars['String']['output']>;
  registryHosts: Array<Scalars['String']['output']>;
  /** The agent sandbox templates a session may name, smallest first. */
  templates: Array<AgentSandboxTemplate>;
  /** The workspace's billing trust tier (T0 new .. T4). */
  trustTier: Maybe<Scalars['String']['output']>;
  /** A failed or disputed payment holds the workspace at the first trust tier. */
  trustTierLocked: Maybe<Scalars['Boolean']['output']>;
  updatedAt: Maybe<Scalars['String']['output']>;
};

export type AgentEnvironmentInput = {
  /** Agent profiles from agentDataUse whose data use this admin acknowledges. */
  acknowledgeAgentDataUse?: InputMaybe<Array<Scalars['String']['input']>>;
  /** Monthly agent-model spend cap in USD (more than 0, at most 10x the plan default). */
  agentModelMonthlySpendCapUsd?: InputMaybe<Scalars['Float']['input']>;
  /** Devin's "Allow all models" mode: true offers every catalog model, one added to the catalog later included, from an allowlist or a filter by provider, and is refused beside enabledModels or enabledProviders (AGENT_ENVIRONMENT_MODELS_INVALID). false alone keeps the models on now as an allowlist, which leaves a model added to the catalog later off (newModels) until an admin turns it on, and changes nothing on an allowlist or a filter by provider; with enabledModels it stores that allowlist even when it lists every catalog model. */
  allowAllModels?: InputMaybe<Scalars['Boolean']['input']>;
  /** The gh binding of the sessions automations start: false turns gh off for them, true turns it on for them, resetAutomationsGithubCli returns it to inheriting githubCliEnabled. true is refused with AGENT_ENVIRONMENT_GITHUB_CLI_LOCKED while the workspace's gh off is mandatory. */
  automationsGithubCliEnabled?: InputMaybe<Scalars['Boolean']['input']>;
  /** true removes the workspace's own model provider key. */
  clearModelApiKey?: InputMaybe<Scalars['Boolean']['input']>;
  /** Replaces the whole list; [] clears it. Opened only by the CUSTOM tier. */
  customHosts?: InputMaybe<Array<Scalars['String']['input']>>;
  /** "" returns to the provider default. */
  defaultModel?: InputMaybe<Scalars['String']['input']>;
  /** The sandbox template sessions and automation runs that name none run on: one of templates; "" returns to agent. Applies to sessions created afterwards. */
  defaultTemplate?: InputMaybe<Scalars['String']['input']>;
  /** Replaces the agent profiles members can start sessions with; the others are turned off. A profile in agentDataUse needs its acknowledgement first. */
  enabledAgents?: InputMaybe<Array<Scalars['String']['input']>>;
  /** Replaces the catalog models members may choose, and a filter by provider; the catalog's others are turned off. It keeps the allowAllModels mode: an allowlist stays one even when it lists every catalog model, so a model added to the catalog later stays off until an admin turns it on; on a workspace that allows all models, listing every model changes nothing and leaving any off makes it an allowlist. allowAllModels true returns to allowing all. It must keep the catalog's default and name only catalog models (AGENT_ENVIRONMENT_MODELS_INVALID). New sessions, messages and automation saves see it at once; a session already on a turned-off model keeps it for the turn in flight and runs the workspace default from its next turn. */
  enabledModels?: InputMaybe<Array<Scalars['String']['input']>>;
  /** Filters the catalog models members may choose by provider instead of by model, Devin's one filter type at a time: every catalog model of a listed provider is offered, one added to the catalog later included, plus the catalog's default. Lists providers from providers, at least one; naming enabledModels or allowAllModels true too, an empty list or another provider is refused (AGENT_ENVIRONMENT_MODELS_INVALID). A workspace that allowed all models no longer does. A later enabledModels write returns to the by-model list. */
  enabledProviders?: InputMaybe<Array<Scalars['String']['input']>>;
  /** false turns gh off for the workspace's agent sessions: turns dispatched afterwards get no gh configuration and a running session's next gh call is refused. true turns it back on. */
  githubCliEnabled?: InputMaybe<Scalars['Boolean']['input']>;
  /** true makes the workspace's gh off mandatory: while githubCliEnabled is false nothing below turns gh back on, and saving an automations default, automation or session that would is refused with a GITHUB_CLI_LOCKED code. false lets lower levels choose again. */
  githubCliMandatory?: InputMaybe<Scalars['Boolean']['input']>;
  /** How long, in minutes, the sandbox of a session a person started stays up after its turn ends or its last editor disconnects: 5 to 120 (AGENT_ENVIRONMENT_IDLE_TIMEOUT_INVALID). Enterprise only: any other plan is refused with PLAN_FEATURE_REQUIRED. */
  idleTimeoutMinutes?: InputMaybe<Scalars['Int']['input']>;
  /** Write-only: sets or rotates the workspace's own model provider key. Never returned; read modelKeySet. */
  modelApiKey?: InputMaybe<Scalars['String']['input']>;
  networkTier?: InputMaybe<AgentNetworkTier>;
  /** true returns the spend cap to the plan default. */
  resetAgentModelMonthlySpendCap?: InputMaybe<Scalars['Boolean']['input']>;
  /** true returns the automations default to inheriting githubCliEnabled (the explicit null this input cannot carry). */
  resetAutomationsGithubCli?: InputMaybe<Scalars['Boolean']['input']>;
};

/** The model credential a workspace's claude sessions use: BYO (the workspace's own key), PLATFORM (bex-provided, billed at the model provider's cost + 30%) or NONE. */
export enum AgentModelSource {
  Byo = 'BYO',
  None = 'NONE',
  Platform = 'PLATFORM'
}

/** The period's platform-route agent model spend, billed at the model provider's cost + 30% (ADR091 D6). */
export type AgentModelUsage = {
  __typename: 'AgentModelUsage';
  models: Array<AgentModelUsageBreakdown>;
  monthToDateUsd: Scalars['String']['output'];
};

/** One model's share of the period's platform-route agent model spend (ADR091 D6). Token counts are display only; costUsd is what is billed. */
export type AgentModelUsageBreakdown = {
  __typename: 'AgentModelUsageBreakdown';
  cacheReadTokens: Scalars['Float']['output'];
  cacheWriteTokens: Scalars['Float']['output'];
  costUsd: Scalars['String']['output'];
  inputTokens: Scalars['Float']['output'];
  model: Scalars['String']['output'];
  outputTokens: Scalars['Float']['output'];
};

/** Sandbox network access for a workspace's agent sessions. FULL reaches any public host over HTTP(S) through the bex egress proxy (model providers stay blocked; no raw TCP or SSH). */
export enum AgentNetworkTier {
  Custom = 'CUSTOM',
  Full = 'FULL',
  Registries = 'REGISTRIES'
}

/** A repository's environment for agent sessions (ADR109): setup steps run before the agent, checks it runs before delivering. */
export type AgentRepoEnvironment = {
  __typename: 'AgentRepoEnvironment';
  checks: Array<AgentRepoStep>;
  /** The newest build of the repository's environment, if it has one. */
  latestBuild: Maybe<AgentRepoEnvironmentBuild>;
  ownerId: Scalars['String']['output'];
  repo: Scalars['String']['output'];
  setup: Array<AgentRepoStep>;
  updatedAt: Maybe<Scalars['String']['output']>;
  /** The SHA-256 of the setup steps; a build of another version is stale. */
  version: Scalars['String']['output'];
};

/** A build of a repository environment's setup steps into the image its sessions boot from (ADR111). */
export type AgentRepoEnvironmentBuild = {
  __typename: 'AgentRepoEnvironmentBuild';
  createdAt: Maybe<Scalars['String']['output']>;
  /** setup_failed, step_timeout, build_timeout, checkout_failed, storage_limit_reached or internal_error, on a failed build. */
  failureCode: Maybe<Scalars['String']['output']>;
  failureReason: Maybe<Scalars['String']['output']>;
  finishedAt: Maybe<Scalars['String']['output']>;
  /** The default branch commit the build checked out. */
  headSha: Maybe<Scalars['String']['output']>;
  id: Scalars['String']['output'];
  /** Whether sessions can boot from the build's image. */
  imageAvailable: Scalars['Boolean']['output'];
  ownerId: Scalars['String']['output'];
  repo: Scalars['String']['output'];
  /** The image's compressed size. */
  sizeBytes: Maybe<Scalars['Float']['output']>;
  startedAt: Maybe<Scalars['String']['output']>;
  /** queued, building, success, failed or cancelled. */
  status: Scalars['String']['output'];
  /** The build's redacted log; null on lists, read agentRepoEnvironmentBuild(id) for it. */
  steps: Maybe<Array<AgentRepoEnvironmentBuildStep>>;
  /** environment_saved, secret_changed, manual or refresh. */
  trigger: Scalars['String']['output'];
  /** The environment version the build baked; sessions use it while the environment's version is the same. */
  version: Scalars['String']['output'];
};

export type AgentRepoEnvironmentBuildList = {
  __typename: 'AgentRepoEnvironmentBuildList';
  builds: Array<AgentRepoEnvironmentBuild>;
  ownerId: Scalars['String']['output'];
  repo: Scalars['String']['output'];
};

/** One setup step of a build: its exit, duration and redacted output tail. */
export type AgentRepoEnvironmentBuildStep = {
  __typename: 'AgentRepoEnvironmentBuildStep';
  durationMs: Scalars['Float']['output'];
  /** Null for a step that was killed or never started. */
  exitCode: Maybe<Scalars['Int']['output']>;
  name: Scalars['String']['output'];
  output: Scalars['String']['output'];
};

export type AgentRepoEnvironmentList = {
  __typename: 'AgentRepoEnvironmentList';
  environments: Array<AgentRepoEnvironment>;
  ownerId: Scalars['String']['output'];
};

/** A repository environment's setup step or check: a name and a shell command. */
export type AgentRepoStep = {
  __typename: 'AgentRepoStep';
  name: Scalars['String']['output'];
  run: Scalars['String']['output'];
};

export type AgentRepoStepInput = {
  name: Scalars['String']['input'];
  run: Scalars['String']['input'];
};

/** An agent sandbox template a session can name in agentConfig.template: its CPU and memory. */
export type AgentSandboxTemplate = {
  __typename: 'AgentSandboxTemplate';
  /** CPU cores. */
  cpu: Scalars['Float']['output'];
  /** Memory in GB. */
  memoryGb: Scalars['Float']['output'];
  name: Scalars['String']['output'];
};

/** A workspace agent secret: its name and scope. The value is never readable. */
export type AgentSecret = {
  __typename: 'AgentSecret';
  name: Scalars['String']['output'];
  repo: Maybe<Scalars['String']['output']>;
  /** workspace (every session receives it), repo (sessions on `repo`) or explicit (only sessions that name it in secretNames). */
  scope: Scalars['String']['output'];
};

export type AgentSecretList = {
  __typename: 'AgentSecretList';
  ownerId: Scalars['String']['output'];
  secrets: Array<AgentSecret>;
};

export type AgentSession = {
  __typename: 'AgentSession';
  agentConfig: AgentSessionConfig;
  /** The secrets the latest turn received, each with its source (inline, explicit, repo or workspace); values are never returned. */
  appliedSecrets: Array<AgentAppliedSecret>;
  archivedAt: Maybe<Scalars['String']['output']>;
  /** The agent automation (aut-…) that started this session, when one did. */
  automationId: Maybe<Scalars['String']['output']>;
  branch: Scalars['String']['output'];
  canceledAt: Maybe<Scalars['String']['output']>;
  created: Maybe<Scalars['Boolean']['output']>;
  createdAt: Scalars['String']['output'];
  /** Who started the session: the member's usr- id, which an API key's sessions carry as its creator's. Empty when no member is known. An automation's sessions carry the automation's creator and a child session its parent's creator. Absent on sessions from before it was recorded. */
  createdBy: Maybe<Scalars['String']['output']>;
  deliveryMode: Maybe<Scalars['String']['output']>;
  deliveryNote: Maybe<Scalars['String']['output']>;
  /** Distance from the root of the session's tree; 0 for a top-level session. */
  depth: Scalars['Int']['output'];
  /** The repository environment build (arb-…) the latest turn's sandbox booted from; null when it ran the setup steps. */
  environmentBuildId: Maybe<Scalars['String']['output']>;
  expiresAt: Maybe<Scalars['String']['output']>;
  /** A failed start's cause, beside failureReasonCode SANDBOX_START_FAILED only: pool_full, image_pull, runtime, quota or unknown. */
  failureCause: Maybe<Scalars['String']['output']>;
  failureReason: Maybe<Scalars['String']['output']>;
  failureReasonCode: Maybe<Scalars['String']['output']>;
  headSha: Maybe<Scalars['String']['output']>;
  id: Scalars['String']['output'];
  maxSpendUSD: Maybe<Scalars['String']['output']>;
  outcome: Maybe<AgentSessionOutcome>;
  ownerId: Scalars['String']['output'];
  /** The agent session (ags-…) that spawned this one, when one did. */
  parentSessionId: Maybe<Scalars['String']['output']>;
  /** How many queued messages wait to run as this session's next turns (ADR047 D12); set on lists and single-session reads. */
  pendingMessages: Scalars['Int']['output'];
  phase: Scalars['String']['output'];
  /** The GitHub auto-merge armed on the open pull request as bex last read it, with who armed it and when; null when none is. */
  prAutoMerge: Maybe<AgentSessionPrAutoMerge>;
  /** Whether the pull request is in its base branch's merge queue, as bex last read it. */
  prMergeQueued: Scalars['Boolean']['output'];
  prNumber: Maybe<Scalars['Int']['output']>;
  /** The pull request's state as bex last read it from GitHub: open (a draft too), merged or closed; null until first read. */
  prState: Maybe<Scalars['String']['output']>;
  prStateAt: Maybe<Scalars['String']['output']>;
  prUrl: Maybe<Scalars['String']['output']>;
  /** The message a steerAgentSession queued behind the running turn instead of starting a turn; null when it started one. */
  queuedMessage: Maybe<AgentSessionQueuedMessage>;
  /** The messages waiting to run, next first; only on a single-session read. */
  queuedMessages: Maybe<Array<AgentSessionQueuedMessage>>;
  repo: Scalars['String']['output'];
  /** The top of this session's tree, absent on a top-level session. */
  rootSessionId: Maybe<Scalars['String']['output']>;
  sandboxId: Maybe<Scalars['String']['output']>;
  /** Names of the secrets attached to the session; values are never returned. */
  secretNames: Maybe<Array<Scalars['String']['output']>>;
  sshAddress: Maybe<Scalars['String']['output']>;
  state: Scalars['String']['output'];
  status: Scalars['String']['output'];
  steerable: Scalars['Boolean']['output'];
  streamUrl: Maybe<Scalars['String']['output']>;
  tags: Maybe<Array<Scalars['String']['output']>>;
  ticket: Maybe<Scalars['String']['output']>;
  title: Maybe<Scalars['String']['output']>;
  /** Which turns PR feedback started (a review, a comment or a failed CI run); only on a single-session read. */
  turnOrigins: Maybe<Array<AgentSessionTurnOrigin>>;
  turns: Maybe<Scalars['Int']['output']>;
  updatedAt: Scalars['String']['output'];
  url: Maybe<Scalars['String']['output']>;
  /** What a working session waits for before its turn can start: sandbox_capacity while no sandbox machine has room for it; null otherwise. */
  waitingFor: Maybe<Scalars['String']['output']>;
  /** When the session began waiting for what waitingFor names; null when it does not wait. */
  waitingSince: Maybe<Scalars['String']['output']>;
};

export type AgentSessionCapabilities = {
  __typename: 'AgentSessionCapabilities';
  agents: Array<AgentSessionProfile>;
  attachments: AgentAttachmentLimits;
  /** The sandbox template a session or automation run that names none runs on: the workspace default, else agent. */
  defaultTemplate: Scalars['String']['output'];
  enabled: Scalars['Boolean']['output'];
  github: AgentSessionGitHubReadiness;
  modelKeyReady: Scalars['Boolean']['output'];
  ready: Scalars['Boolean']['output'];
  sshEnabled: Scalars['Boolean']['output'];
  /** The agent sandbox templates a session may name, smallest first. */
  templates: Array<AgentSandboxTemplate>;
  terminalEnabled: Scalars['Boolean']['output'];
};

export type AgentSessionConfig = {
  __typename: 'AgentSessionConfig';
  agent: Scalars['String']['output'];
  /** This session's own gh binding: null inherits the workspace's GitHub CLI setting, false turned gh off for it, true turned it on against an inherited off. A child session is governed by its tree's chain and its own binding can only turn gh off. */
  githubCli: Maybe<Scalars['Boolean']['output']>;
  model: Maybe<Scalars['String']['output']>;
  modelEndpoint: Maybe<Scalars['String']['output']>;
  task: Scalars['String']['output'];
  template: Maybe<Scalars['String']['output']>;
};

export type AgentSessionConfigInput = {
  agent: Scalars['String']['input'];
  /** Omit (or null) to inherit the workspace's GitHub CLI setting. Only a workspace admin may name a binding (AGENT_SESSION_GITHUB_CLI_LOCKED, reason admin_required). false turns gh off for this session. true turns it on against an inherited off, which nobody may while the workspace's gh off is mandatory (reason mandatory). A child session can only turn gh off. A workspace admin changes it later with updateAgentSession. */
  githubCli?: InputMaybe<Scalars['Boolean']['input']>;
  model?: InputMaybe<Scalars['String']['input']>;
  modelEndpoint?: InputMaybe<Scalars['String']['input']>;
  task: Scalars['String']['input'];
  template?: InputMaybe<Scalars['String']['input']>;
};

export type AgentSessionConfigUpdateInput = {
  /** This session's gh binding, which only a workspace admin changes (AGENT_SESSION_GITHUB_CLI_LOCKED, reason admin_required; saving the stored binding is never refused). false turns gh off for it, true turns it on against an inherited off, which nobody may while the workspace's gh off is mandatory (reason mandatory); resetGithubCli returns it to inheriting. Omit it (or null, which this input cannot carry) to keep the binding. An off refuses the session's next gh call; gh returns from its next turn. A child session can only turn gh off. */
  githubCli?: InputMaybe<Scalars['Boolean']['input']>;
};

/** What the session has cost so far, in USD decimal strings: its platform-route model requests and its attributed sandbox compute (ADR094 D7). */
export type AgentSessionCost = {
  __typename: 'AgentSessionCost';
  computeUSD: Scalars['String']['output'];
  modelUSD: Scalars['String']['output'];
  totalUSD: Scalars['String']['output'];
};

export type AgentSessionGitHubReadiness = {
  __typename: 'AgentSessionGitHubReadiness';
  accountLogin: Maybe<Scalars['String']['output']>;
  connected: Scalars['Boolean']['output'];
  installUrl: Maybe<Scalars['String']['output']>;
};

/** What a session's platform-route model requests cost (provider cost + 30%), in total and per turn (ADR091 D6). A session on the workspace's own model key records none. */
export type AgentSessionModelCost = {
  __typename: 'AgentSessionModelCost';
  /** The session's charge so far in USD, rounded to the cent ("1.56"), the same format as usage.agentModel. */
  costUsd: Scalars['String']['output'];
  /** The model route the session runs on: PLATFORM (bex bills its requests) or BYO (the workspace's own provider bills them, so cost stays 0.00). */
  modelSource: AgentModelSource;
  requests: Scalars['Int']['output'];
  sessionId: Scalars['String']['output'];
  turns: Array<AgentSessionTurnModelCost>;
};

export type AgentSessionOutcome = {
  __typename: 'AgentSessionOutcome';
  cost: Maybe<AgentSessionCost>;
  deliveryNote: Maybe<Scalars['String']['output']>;
  failureReasonCode: Maybe<Scalars['String']['output']>;
  files: Maybe<Array<AgentSessionTurnAttachment>>;
  pullRequest: Maybe<AgentSessionPullRequest>;
  /** The current turn's last valid final structured result (ADR094 D5) as JSON text, or null. */
  result: Maybe<Scalars['String']['output']>;
  state: Scalars['String']['output'];
  steerable: Scalars['Boolean']['output'];
  summary: Maybe<Scalars['String']['output']>;
  turn: Maybe<Scalars['Int']['output']>;
};

/** GitHub auto-merge armed on a session's pull request: GitHub merges it once its required reviews and checks pass. */
export type AgentSessionPrAutoMerge = {
  __typename: 'AgentSessionPRAutoMerge';
  enabledAt: Maybe<Scalars['String']['output']>;
  /** The GitHub login that armed it; null when GitHub does not say. */
  enabledBy: Maybe<Scalars['String']['output']>;
  /** The merge method GitHub merges it with: merge, squash or rebase. */
  method: Scalars['String']['output'];
};

export type AgentSessionProfile = {
  __typename: 'AgentSessionProfile';
  id: Scalars['String']['output'];
  label: Scalars['String']['output'];
  /** The model a session of this agent runs when it names none: the workspace default while it is offered, else the platform catalog's first model or the agent's fixed one. Null when the provider's own default runs. */
  model: Maybe<Scalars['String']['output']>;
  modelKeyReady: Scalars['Boolean']['output'];
  /** The models a session of this agent may name: on the platform model route the catalog models the workspace's admins left on (enabledModels on the agent environment). Empty where any model the workspace's own provider serves is accepted. */
  models: Array<Scalars['String']['output']>;
};

export type AgentSessionPullRequest = {
  __typename: 'AgentSessionPullRequest';
  headSha: Maybe<Scalars['String']['output']>;
  number: Maybe<Scalars['Int']['output']>;
  state: Maybe<Scalars['String']['output']>;
  url: Scalars['String']['output'];
};

/** A message sent to an agent session while its turn ran, waiting to run as its own turn (ADR047 D12). */
export type AgentSessionQueuedMessage = {
  __typename: 'AgentSessionQueuedMessage';
  attachmentIds: Maybe<Array<Scalars['String']['output']>>;
  /** The member the turn runs as: who queued the message, or who last edited it. */
  author: Scalars['String']['output'];
  /** Why the last attempt to run it failed (a spend or live-sandbox limit); it is retried about every half minute. */
  blockedReason: Maybe<Scalars['String']['output']>;
  createdAt: Maybe<Scalars['String']['output']>;
  droppedReason: Maybe<Scalars['String']['output']>;
  egressAllowlist: Maybe<Array<Scalars['String']['output']>>;
  hasOutputSchema: Scalars['Boolean']['output'];
  id: Scalars['String']['output'];
  /** The model its turn switches the session to; null keeps the session's. */
  model: Maybe<Scalars['String']['output']>;
  position: Scalars['Int']['output'];
  prompt: Scalars['String']['output'];
  secretNames: Maybe<Array<Scalars['String']['output']>>;
  sessionId: Scalars['String']['output'];
  state: Scalars['String']['output'];
  turn: Maybe<Scalars['Int']['output']>;
  updatedAt: Maybe<Scalars['String']['output']>;
};

/** An inline secret for one agent session (ADR098): the agent reads it as the env var name. Write-only. */
export type AgentSessionSecretInput = {
  name: Scalars['String']['input'];
  /** 1 B to 32 KiB; never returned, redacted from the transcript. */
  value: Scalars['String']['input'];
};

/** A Terminal ticket for an agent session's sandbox: the browser presents ticket to the gateway WebSocket at url before expiresAt. sandbox is up when the shell opens at once, starting when it opens once the sandbox started. */
export type AgentSessionShellSession = {
  __typename: 'AgentSessionShellSession';
  expiresAt: Scalars['String']['output'];
  sandbox: Scalars['String']['output'];
  ticket: Scalars['String']['output'];
  url: Scalars['String']['output'];
};

export type AgentSessionSkill = {
  __typename: 'AgentSessionSkill';
  arguments: Maybe<Scalars['String']['output']>;
  name: Scalars['String']['output'];
};

/** A workspace skill a turn must follow (ADR099), with optional arguments for $ARGUMENTS. */
export type AgentSessionSkillInput = {
  arguments?: InputMaybe<Scalars['String']['input']>;
  name: Scalars['String']['input'];
};

export type AgentSessionToolOutput = {
  __typename: 'AgentSessionToolOutput';
  /** One entry per stored field, sorted by field. */
  outputs: Array<AgentSessionToolOutputField>;
  sessionId: Scalars['String']['output'];
  toolCallId: Scalars['String']['output'];
  turn: Scalars['Int']['output'];
};

export type AgentSessionToolOutputField = {
  __typename: 'AgentSessionToolOutputField';
  /** output, errorText, or terminal:<terminalId>. */
  field: Scalars['String']['output'];
  /** The complete text, at most 1 MiB (a longer one ends in a [bex: full output capped at 1 MiB, N chars omitted] marker). */
  text: Scalars['String']['output'];
};

export type AgentSessionTranscriptPage = {
  __typename: 'AgentSessionTranscriptPage';
  nextAfterSeq: Scalars['Int']['output'];
  parts: Array<AgentSessionTranscriptPart>;
  turns: Array<AgentSessionTranscriptTurn>;
};

export type AgentSessionTranscriptPart = {
  __typename: 'AgentSessionTranscriptPart';
  createdAt: Scalars['String']['output'];
  part: Scalars['String']['output'];
  partIndex: Scalars['Int']['output'];
  partial: Scalars['Boolean']['output'];
  seq: Scalars['Int']['output'];
  turn: Scalars['Int']['output'];
};

export type AgentSessionTranscriptTurn = {
  __typename: 'AgentSessionTranscriptTurn';
  /** The files this turn attached (ADR095), as recorded when it was accepted. */
  attachments: Array<AgentSessionTurnAttachment>;
  completedAt: Maybe<Scalars['String']['output']>;
  createdAt: Scalars['String']['output'];
  deliveryMode: Scalars['String']['output'];
  /** A person stopped the turn before it ended on its own (ADR047 D12). */
  interrupted: Scalars['Boolean']['output'];
  outputRequired: Scalars['Boolean']['output'];
  /** The JSON Schema the turn was accepted with (ADR094 D5), as JSON text, or null for a free-form turn. */
  outputSchema: Maybe<Scalars['String']['output']>;
  prompt: Scalars['String']['output'];
  /** The agent's last valid structured result for the turn as JSON text, readable while the turn runs, or null. */
  result: Maybe<Scalars['String']['output']>;
  /** The agent declared result final; only a final result becomes outcome.result. */
  resultFinal: Scalars['Boolean']['output'];
  /** When the disk of a kept turn expires (RFC 3339); null for every other retention. */
  retainedUntil: Maybe<Scalars['String']['output']>;
  /** What became of the work the turn's sandbox held undelivered (its disk, ADR047 D12): none (nothing was kept and nothing is owed: the turn left nothing undelivered, retention is off, or the session was archived), saving (being saved now), kept (until retainedUntil; the next message continues from it), continued (the next turn started from it) or lost (retentionLostReason says why, when it is known). A stopped turn's disk is always kept; a turn that failed, was left idle until its sandbox closed, or was followed by a message keeps its disk when its checkout held uncommitted changes or unpushed commits. */
  retention: Scalars['String']['output'];
  /** What ended the sandbox whose disk was kept or lost: stopped (a person stopped the turn), failed (the turn failed), replaced (the next message replaced the sandbox) or idle_closed (the sandbox was closed after the session sat idle). Empty when retention is none. */
  retentionCause: Scalars['String']['output'];
  /** Why a lost disk was lost: expired, storage_full (the workspace's storage cap was full), save_failed, editor_open (an editor was open on the sandbox when it was stopped or replaced), canceled, archived, not_restored (the next turn could not start from it) or sandbox_lost (the sandbox was gone before its disk could be kept). Empty otherwise. */
  retentionLostReason: Scalars['String']['output'];
  /** The workspace skills this turn invoked (ADR099). */
  skills: Array<AgentSessionSkill>;
  /** Set on a turn that started from a fresh checkout although the turn before it left work undelivered: the sentence its delivery note begins with, saying that work could not be restored or was lost. Empty otherwise. */
  startNote: Scalars['String']['output'];
  transcriptComplete: Scalars['Boolean']['output'];
  transcriptTruncated: Scalars['Boolean']['output'];
  truncationReason: Scalars['String']['output'];
  turn: Scalars['Int']['output'];
  /** Whether the turn's checkout held uncommitted changes, for a turn whose disk was kept or lost. Null when retention is none or it is unknown. */
  uncommittedChanges: Maybe<Scalars['Boolean']['output']>;
  /** How many commits the turn's checkout held that were not on the remote session branch, for a turn whose disk was kept or lost. Null when retention is none or the count is unknown. */
  unpushedCommits: Maybe<Scalars['Int']['output']>;
};

/** The tree of agent sessions a session belongs to (ADR102): its root and every session below it. */
export type AgentSessionTree = {
  __typename: 'AgentSessionTree';
  rootSessionId: Scalars['String']['output'];
  /** The root first, then by depth and creation time. */
  sessions: Array<AgentSession>;
};

export type AgentSessionTurnAttachment = {
  __typename: 'AgentSessionTurnAttachment';
  id: Scalars['String']['output'];
  mediaType: Scalars['String']['output'];
  name: Scalars['String']['output'];
  size: Scalars['Float']['output'];
};

/** One turn's platform-route model requests (ADR091 D6). Token counts are display only. */
export type AgentSessionTurnModelCost = {
  __typename: 'AgentSessionTurnModelCost';
  cacheReadTokens: Scalars['Float']['output'];
  cacheWriteTokens: Scalars['Float']['output'];
  costUsd: Scalars['String']['output'];
  firstAt: Maybe<Scalars['String']['output']>;
  inputTokens: Scalars['Float']['output'];
  lastAt: Maybe<Scalars['String']['output']>;
  models: Array<Scalars['String']['output']>;
  outputTokens: Scalars['Float']['output'];
  requests: Scalars['Int']['output'];
  turn: Scalars['Int']['output'];
};

export type AgentSessionTurnOrigin = {
  __typename: 'AgentSessionTurnOrigin';
  author: Maybe<Scalars['String']['output']>;
  baseFailingRef: Maybe<Scalars['String']['output']>;
  kind: Scalars['String']['output'];
  turn: Scalars['Int']['output'];
  url: Maybe<Scalars['String']['output']>;
};

/** A workspace skill for cloud agents (ADR099): a SKILL.md every session of the workspace receives. body and content are on single reads only. */
export type AgentSkill = {
  __typename: 'AgentSkill';
  body: Maybe<Scalars['String']['output']>;
  content: Maybe<Scalars['String']['output']>;
  createdAt: Maybe<Scalars['String']['output']>;
  description: Scalars['String']['output'];
  enabled: Scalars['Boolean']['output'];
  id: Scalars['String']['output'];
  name: Scalars['String']['output'];
  ownerId: Scalars['String']['output'];
  triggers: Array<Scalars['String']['output']>;
  updatedAt: Maybe<Scalars['String']['output']>;
  updatedBy: Maybe<Scalars['String']['output']>;
  version: Scalars['Int']['output'];
};

/** A workspace skill's fields, or a whole SKILL.md as content. On update, omitted fields keep their value. */
export type AgentSkillInput = {
  body?: InputMaybe<Scalars['String']['input']>;
  /** A whole SKILL.md, instead of name, description, triggers and body. */
  content?: InputMaybe<Scalars['String']['input']>;
  description?: InputMaybe<Scalars['String']['input']>;
  enabled?: InputMaybe<Scalars['Boolean']['input']>;
  /** Update only: refuse unless the skill is still at this version. */
  ifVersion?: InputMaybe<Scalars['Int']['input']>;
  name?: InputMaybe<Scalars['String']['input']>;
  /** ["user","model"] (default) or ["user"] (only when invoked). */
  triggers?: InputMaybe<Array<Scalars['String']['input']>>;
};

export type AgentSkillList = {
  __typename: 'AgentSkillList';
  ownerId: Scalars['String']['output'];
  skills: Array<AgentSkill>;
};

/** One saved version of a workspace skill (ADR099 D2). content, previousVersion and diff are on a single version read only; diff is a unified line diff against the previous version. */
export type AgentSkillVersion = {
  __typename: 'AgentSkillVersion';
  content: Maybe<Scalars['String']['output']>;
  createdAt: Maybe<Scalars['String']['output']>;
  createdBy: Maybe<Scalars['String']['output']>;
  current: Scalars['Boolean']['output'];
  diff: Maybe<Scalars['String']['output']>;
  message: Scalars['String']['output'];
  ownerId: Scalars['String']['output'];
  previousVersion: Maybe<Scalars['Int']['output']>;
  shortId: Scalars['String']['output'];
  skillId: Scalars['String']['output'];
  version: Scalars['Int']['output'];
};

export type AgentSkillVersionList = {
  __typename: 'AgentSkillVersionList';
  nextCursor: Maybe<Scalars['String']['output']>;
  ownerId: Scalars['String']['output'];
  skillId: Scalars['String']['output'];
  versions: Array<AgentSkillVersion>;
};

export type ApiKey = {
  __typename: 'ApiKey';
  createdAt: Maybe<Scalars['String']['output']>;
  createdBy: Maybe<Scalars['String']['output']>;
  id: Maybe<Scalars['String']['output']>;
  key: Maybe<Scalars['String']['output']>;
  lastUsedAt: Maybe<Scalars['String']['output']>;
  name: Maybe<Scalars['String']['output']>;
  permissions: ApiKeyPermissions;
  secret: Maybe<Scalars['String']['output']>;
};

export type ApiKeyGrant = {
  __typename: 'ApiKeyGrant';
  level: Scalars['String']['output'];
  permission: Scalars['String']['output'];
};

export type ApiKeyGrantInput = {
  level: Scalars['String']['input'];
  permission: Scalars['String']['input'];
};

export type ApiKeyMetadata = {
  __typename: 'ApiKeyMetadata';
  createdAt: Maybe<Scalars['String']['output']>;
  createdBy: Maybe<Scalars['String']['output']>;
  id: Maybe<Scalars['String']['output']>;
  lastUsedAt: Maybe<Scalars['String']['output']>;
  name: Maybe<Scalars['String']['output']>;
  permissions: ApiKeyPermissions;
};

export type ApiKeyPermission = {
  __typename: 'ApiKeyPermission';
  id: Scalars['String']['output'];
  levels: Array<ApiKeyPermissionLevel>;
  name: Scalars['String']['output'];
};

export type ApiKeyPermissionAction = {
  __typename: 'ApiKeyPermissionAction';
  bex: Scalars['Boolean']['output'];
  id: Scalars['String']['output'];
  name: Scalars['String']['output'];
};

export type ApiKeyPermissionArea = {
  __typename: 'ApiKeyPermissionArea';
  bex: Scalars['Boolean']['output'];
  id: Scalars['String']['output'];
  name: Scalars['String']['output'];
  permissions: Array<ApiKeyPermission>;
};

export type ApiKeyPermissionLevel = {
  __typename: 'ApiKeyPermissionLevel';
  actions: Array<ApiKeyPermissionAction>;
  grantable: Scalars['Boolean']['output'];
  level: Scalars['String']['output'];
  name: Scalars['String']['output'];
  requiredRole: Scalars['String']['output'];
};

export type ApiKeyPermissions = {
  __typename: 'ApiKeyPermissions';
  all: Scalars['Boolean']['output'];
  grants: Array<ApiKeyGrant>;
};

export type ApiKeyPermissionsInput = {
  all?: InputMaybe<Scalars['Boolean']['input']>;
  grants?: InputMaybe<Array<ApiKeyGrantInput>>;
};

export type AuditLog = {
  __typename: 'AuditLog';
  action: Maybe<Scalars['String']['output']>;
  actor: Maybe<Scalars['String']['output']>;
  actorDeleted: Scalars['Boolean']['output'];
  actorEmail: Maybe<Scalars['String']['output']>;
  actorId: Maybe<Scalars['String']['output']>;
  actorMethod: Maybe<Scalars['String']['output']>;
  displayNameFrom: Maybe<Scalars['String']['output']>;
  displayNameTo: Maybe<Scalars['String']['output']>;
  domain: Maybe<Scalars['String']['output']>;
  envGroupId: Maybe<Scalars['String']['output']>;
  envGroupName: Maybe<Scalars['String']['output']>;
  envVarKeys: Maybe<Array<Maybe<Scalars['String']['output']>>>;
  id: Maybe<Scalars['String']['output']>;
  instance: Maybe<Scalars['String']['output']>;
  metadata: Maybe<AuditLogMetadata>;
  oauthAudience: Maybe<Scalars['String']['output']>;
  oauthClientId: Maybe<Scalars['String']['output']>;
  oauthGrantScopes: Maybe<Array<Maybe<Scalars['String']['output']>>>;
  oauthScopes: Maybe<Array<Maybe<Scalars['String']['output']>>>;
  relation: Maybe<Scalars['String']['output']>;
  repoFrom: Maybe<Scalars['String']['output']>;
  repoTo: Maybe<Scalars['String']['output']>;
  resource: Maybe<Scalars['String']['output']>;
  sourceIp: Maybe<Scalars['String']['output']>;
  status: Maybe<Scalars['String']['output']>;
  targetName: Maybe<Scalars['String']['output']>;
  timestamp: Maybe<Scalars['String']['output']>;
  userAgent: Maybe<Scalars['String']['output']>;
};

export type AuditLogMetadata = {
  __typename: 'AuditLogMetadata';
  overlappingDeployPolicy: Maybe<Scalars['String']['output']>;
  to: Maybe<Scalars['Boolean']['output']>;
};

export type Autoscaling = {
  __typename: 'Autoscaling';
  disabledCPUPercent: Maybe<Scalars['Int']['output']>;
  disabledMemoryPercent: Maybe<Scalars['Int']['output']>;
  enabled: Maybe<Scalars['Boolean']['output']>;
  maxInstances: Maybe<Scalars['Int']['output']>;
  metricsUnavailable: Maybe<Scalars['Boolean']['output']>;
  minInstances: Maybe<Scalars['Int']['output']>;
  targetCPUPercent: Maybe<Scalars['Int']['output']>;
  targetMemoryPercent: Maybe<Scalars['Int']['output']>;
};

export enum AutoscalingDirection {
  AboveTarget = 'ABOVE_TARGET',
  BelowTarget = 'BELOW_TARGET',
  Unknown = 'UNKNOWN'
}

export type AutoscalingReason = {
  __typename: 'AutoscalingReason';
  direction: AutoscalingDirection;
  resource: AutoscalingResource;
};

export enum AutoscalingResource {
  AllMetrics = 'ALL_METRICS',
  ConcurrentRequests = 'CONCURRENT_REQUESTS',
  Cpu = 'CPU',
  Memory = 'MEMORY',
  Unknown = 'UNKNOWN'
}

export enum AvatarType {
  Account = 'ACCOUNT',
  Workspace = 'WORKSPACE'
}

export type Billing = {
  __typename: 'Billing';
  credits: Maybe<BillingCredits>;
  currentCost: Maybe<BillingAmount>;
  invoices: Maybe<Array<Maybe<BillingInvoice>>>;
};

export type BillingAddress = {
  __typename: 'BillingAddress';
  city: Scalars['String']['output'];
  country: Scalars['String']['output'];
  line1: Scalars['String']['output'];
  line2: Scalars['String']['output'];
  postalCode: Scalars['String']['output'];
  state: Scalars['String']['output'];
};

export type BillingAddressInput = {
  city?: InputMaybe<Scalars['String']['input']>;
  country: Scalars['String']['input'];
  line1?: InputMaybe<Scalars['String']['input']>;
  line2?: InputMaybe<Scalars['String']['input']>;
  postalCode?: InputMaybe<Scalars['String']['input']>;
  state?: InputMaybe<Scalars['String']['input']>;
};

export type BillingAmount = {
  __typename: 'BillingAmount';
  amountDueUsd: Maybe<Scalars['String']['output']>;
  amountUsd: Maybe<Scalars['String']['output']>;
  creditsAppliedUsd: Maybe<Scalars['String']['output']>;
  currency: Maybe<Scalars['String']['output']>;
  periodEnd: Maybe<Scalars['String']['output']>;
  periodStart: Maybe<Scalars['String']['output']>;
};

export type BillingCreditGrant = {
  __typename: 'BillingCreditGrant';
  expiresAt: Maybe<Scalars['String']['output']>;
  name: Maybe<Scalars['String']['output']>;
  remainingUsd: Maybe<Scalars['String']['output']>;
};

export type BillingCredits = {
  __typename: 'BillingCredits';
  availableUsd: Maybe<Scalars['String']['output']>;
  currency: Maybe<Scalars['String']['output']>;
  grants: Maybe<Array<Maybe<BillingCreditGrant>>>;
};

export type BillingHostedSession = {
  __typename: 'BillingHostedSession';
  expiresAt: Maybe<Scalars['String']['output']>;
  url: Maybe<Scalars['String']['output']>;
};

export type BillingInvoice = {
  __typename: 'BillingInvoice';
  amountDueUsd: Maybe<Scalars['String']['output']>;
  amountUsd: Maybe<Scalars['String']['output']>;
  creditsAppliedUsd: Maybe<Scalars['String']['output']>;
  currency: Maybe<Scalars['String']['output']>;
  hostedInvoiceUrl: Maybe<Scalars['String']['output']>;
  id: Maybe<Scalars['String']['output']>;
  invoicePdfUrl: Maybe<Scalars['String']['output']>;
  kind: Maybe<Scalars['String']['output']>;
  periodEnd: Maybe<Scalars['String']['output']>;
  periodStart: Maybe<Scalars['String']['output']>;
  status: Maybe<Scalars['String']['output']>;
};

export type BillingLifecycle = {
  __typename: 'BillingLifecycle';
  allowedActions: Maybe<Array<Maybe<Scalars['String']['output']>>>;
  enforcementOwned: Maybe<Scalars['Boolean']['output']>;
  graceDeadline: Maybe<Scalars['String']['output']>;
  overdueInvoice: Maybe<BillingOverdueInvoice>;
  reason: Maybe<Scalars['String']['output']>;
  recoveryPending: Maybe<Scalars['Boolean']['output']>;
  status: Maybe<Scalars['String']['output']>;
  updatedAt: Maybe<Scalars['String']['output']>;
};

export type BillingOverdueInvoice = {
  __typename: 'BillingOverdueInvoice';
  hostedInvoiceUrl: Maybe<Scalars['String']['output']>;
  id: Maybe<Scalars['String']['output']>;
};

export type BillingTaxId = {
  __typename: 'BillingTaxId';
  type: Scalars['String']['output'];
  value: Scalars['String']['output'];
};

export type BillingTaxIdInput = {
  type: Scalars['String']['input'];
  value: Scalars['String']['input'];
};

export type BillingTaxReadiness = {
  __typename: 'BillingTaxReadiness';
  configured: Maybe<Scalars['Boolean']['output']>;
  enabled: Maybe<Scalars['Boolean']['output']>;
  productTaxCode: Maybe<Scalars['String']['output']>;
  reason: Maybe<Scalars['String']['output']>;
  registrationCount: Maybe<Scalars['Int']['output']>;
  taxBehavior: Maybe<Scalars['String']['output']>;
};

export type Blueprint = {
  __typename: 'Blueprint';
  autoSync: Maybe<Scalars['Boolean']['output']>;
  branch: Maybe<Scalars['String']['output']>;
  createdAt: Maybe<Scalars['String']['output']>;
  id: Maybe<Scalars['String']['output']>;
  lastSync: Maybe<Scalars['String']['output']>;
  manifest: Maybe<Scalars['String']['output']>;
  name: Maybe<Scalars['String']['output']>;
  ownerId: Maybe<Scalars['String']['output']>;
  path: Maybe<Scalars['String']['output']>;
  repo: Maybe<Scalars['String']['output']>;
  resourceSuffix: Maybe<Scalars['String']['output']>;
  resources: Maybe<Array<Maybe<BlueprintResource>>>;
  status: Maybe<Scalars['String']['output']>;
  updatedAt: Maybe<Scalars['String']['output']>;
};

export type BlueprintApprovedSync = {
  __typename: 'BlueprintApprovedSync';
  commitId: Maybe<Scalars['String']['output']>;
  completedAt: Maybe<Scalars['String']['output']>;
  dashboardUrl: Maybe<Scalars['String']['output']>;
  id: Maybe<Scalars['String']['output']>;
  startedAt: Maybe<Scalars['String']['output']>;
  state: Maybe<Scalars['String']['output']>;
};

export type BlueprintEnvVarValueInput = {
  key: Scalars['String']['input'];
  serviceName?: InputMaybe<Scalars['String']['input']>;
  value: Scalars['String']['input'];
};

export type BlueprintEstimatedPricing = {
  __typename: 'BlueprintEstimatedPricing';
  lines: Maybe<Array<Maybe<BlueprintPricingLine>>>;
  totalUsd: Maybe<Scalars['String']['output']>;
  variable: Maybe<Array<Maybe<BlueprintVariableCost>>>;
};

export type BlueprintManualEnvVar = {
  __typename: 'BlueprintManualEnvVar';
  key: Maybe<Scalars['String']['output']>;
  serviceName: Maybe<Scalars['String']['output']>;
  serviceType: Maybe<Scalars['String']['output']>;
};

export type BlueprintManualEnvVarInput = {
  key: Scalars['String']['input'];
  serviceName: Scalars['String']['input'];
  serviceType: Scalars['String']['input'];
  value?: InputMaybe<Scalars['String']['input']>;
};

export type BlueprintNotice = {
  __typename: 'BlueprintNotice';
  column: Maybe<Scalars['Int']['output']>;
  line: Maybe<Scalars['Int']['output']>;
  message: Maybe<Scalars['String']['output']>;
  path: Maybe<Scalars['String']['output']>;
  severity: Maybe<Scalars['String']['output']>;
};

export type BlueprintPlanAction = {
  __typename: 'BlueprintPlanAction';
  associate: Maybe<Scalars['Boolean']['output']>;
  buildSource: Maybe<Scalars['String']['output']>;
  changedFields: Maybe<Array<Maybe<BlueprintPlanFieldChange>>>;
  displayName: Maybe<Scalars['String']['output']>;
  kind: Maybe<Scalars['String']['output']>;
  message: Maybe<Scalars['String']['output']>;
  name: Maybe<Scalars['String']['output']>;
  operation: Maybe<Scalars['String']['output']>;
  plan: Maybe<Scalars['String']['output']>;
  project: Maybe<Scalars['String']['output']>;
  resourceId: Maybe<Scalars['String']['output']>;
  serviceType: Maybe<Scalars['String']['output']>;
  sourcePath: Maybe<Scalars['String']['output']>;
};

export type BlueprintPlanFieldChange = {
  __typename: 'BlueprintPlanFieldChange';
  from: Maybe<Scalars['String']['output']>;
  path: Maybe<Scalars['String']['output']>;
  to: Maybe<Scalars['String']['output']>;
};

export type BlueprintPlanResult = {
  __typename: 'BlueprintPlanResult';
  blueprint: Maybe<Blueprint>;
  notices: Maybe<Array<Maybe<BlueprintNotice>>>;
  planningOutcome: Maybe<Scalars['String']['output']>;
  sync: Maybe<BlueprintPlannedSync>;
};

export type BlueprintPlannedSync = {
  __typename: 'BlueprintPlannedSync';
  actions: Maybe<Array<Maybe<BlueprintPlanAction>>>;
  commitId: Maybe<Scalars['String']['output']>;
  completedAt: Maybe<Scalars['String']['output']>;
  dashboardUrl: Maybe<Scalars['String']['output']>;
  id: Maybe<Scalars['String']['output']>;
  rawPlan: Maybe<Scalars['String']['output']>;
  /** Each Render region the file's resources name, sorted, with the data center it maps to; empty when the file names none. */
  regions: Array<BlueprintRegion>;
  requiredManualEnvVars: Maybe<Array<Maybe<BlueprintManualEnvVar>>>;
  startedAt: Maybe<Scalars['String']['output']>;
  state: Maybe<Scalars['String']['output']>;
};

export type BlueprintPreview = {
  __typename: 'BlueprintPreview';
  autoSync: Maybe<Scalars['Boolean']['output']>;
  branch: Maybe<Scalars['String']['output']>;
  commitId: Maybe<Scalars['String']['output']>;
  error: Maybe<Scalars['String']['output']>;
  existingResources: Maybe<Scalars['String']['output']>;
  found: Maybe<Scalars['Boolean']['output']>;
  manifest: Maybe<Scalars['String']['output']>;
  matchedResources: Maybe<Array<BlueprintResourceRef>>;
  reason: Maybe<Scalars['String']['output']>;
  resourceSuffix: Maybe<Scalars['String']['output']>;
  retryable: Maybe<Scalars['Boolean']['output']>;
  suggestedName: Maybe<Scalars['String']['output']>;
  validation: Maybe<BlueprintValidation>;
  warning: Maybe<Scalars['String']['output']>;
};

export type BlueprintPricingLine = {
  __typename: 'BlueprintPricingLine';
  instanceUsd: Maybe<Scalars['String']['output']>;
  monthlyUsd: Maybe<Scalars['String']['output']>;
  name: Maybe<Scalars['String']['output']>;
  resourceKind: Maybe<Scalars['String']['output']>;
  storageGb: Maybe<Scalars['Int']['output']>;
  storageUsd: Maybe<Scalars['String']['output']>;
  tier: Maybe<Scalars['String']['output']>;
  tierLabel: Maybe<Scalars['String']['output']>;
};

/** A Render region a Blueprint file's resources name, accepted for compatibility, and the data center the resources that name it run in. */
export type BlueprintRegion = {
  __typename: 'BlueprintRegion';
  dataCenter: DataCenter;
  region: Scalars['String']['output'];
};

export type BlueprintResource = {
  __typename: 'BlueprintResource';
  id: Maybe<Scalars['String']['output']>;
  name: Maybe<Scalars['String']['output']>;
  type: Maybe<Scalars['String']['output']>;
};

export type BlueprintResourceRef = {
  __typename: 'BlueprintResourceRef';
  kind: Scalars['String']['output'];
  name: Scalars['String']['output'];
};

export type BlueprintSync = {
  __typename: 'BlueprintSync';
  commitId: Maybe<Scalars['String']['output']>;
  commitMessage: Maybe<Scalars['String']['output']>;
  completedAt: Maybe<Scalars['String']['output']>;
  errorMessage: Maybe<Scalars['String']['output']>;
  failureReason: Maybe<Scalars['String']['output']>;
  id: Maybe<Scalars['String']['output']>;
  note: Maybe<Scalars['String']['output']>;
  startedAt: Maybe<Scalars['String']['output']>;
  state: Maybe<Scalars['String']['output']>;
};

export type BlueprintSyncActionState = {
  __typename: 'BlueprintSyncActionState';
  message: Maybe<Scalars['String']['output']>;
  state: Maybe<Scalars['String']['output']>;
};

export type BlueprintSyncDetail = {
  __typename: 'BlueprintSyncDetail';
  actionStates: Maybe<Array<Maybe<BlueprintSyncActionState>>>;
  actions: Maybe<Array<Maybe<BlueprintPlanAction>>>;
  actionsRecorded: Maybe<Scalars['Boolean']['output']>;
  commitId: Maybe<Scalars['String']['output']>;
  commitMessage: Maybe<Scalars['String']['output']>;
  completedAt: Maybe<Scalars['String']['output']>;
  dashboardUrl: Maybe<Scalars['String']['output']>;
  errorMessage: Maybe<Scalars['String']['output']>;
  errors: Maybe<Array<Maybe<BlueprintNotice>>>;
  failureReason: Maybe<Scalars['String']['output']>;
  id: Maybe<Scalars['String']['output']>;
  note: Maybe<Scalars['String']['output']>;
  /** Each Render region the file's resources name, sorted, with the data center it maps to; empty when the file names none. */
  regions: Array<BlueprintRegion>;
  requiredManualEnvVars: Maybe<Array<Maybe<BlueprintManualEnvVar>>>;
  startedAt: Maybe<Scalars['String']['output']>;
  state: Maybe<Scalars['String']['output']>;
};

export type BlueprintValidation = {
  __typename: 'BlueprintValidation';
  errorDetails: Maybe<Array<Maybe<BlueprintValidationError>>>;
  errors: Maybe<Array<Maybe<Scalars['String']['output']>>>;
  estimatedPricing: Maybe<BlueprintEstimatedPricing>;
  plan: Maybe<BlueprintValidationPlan>;
  valid: Maybe<Scalars['Boolean']['output']>;
};

export type BlueprintValidationError = {
  __typename: 'BlueprintValidationError';
  code: Maybe<Scalars['String']['output']>;
  column: Maybe<Scalars['Int']['output']>;
  error: Scalars['String']['output'];
  line: Maybe<Scalars['Int']['output']>;
  path: Maybe<Scalars['String']['output']>;
};

export type BlueprintValidationPlan = {
  __typename: 'BlueprintValidationPlan';
  actions: Maybe<Array<Maybe<BlueprintPlanAction>>>;
  databases: Maybe<Array<Maybe<Scalars['String']['output']>>>;
  envGroups: Maybe<Array<Maybe<Scalars['String']['output']>>>;
  keyValue: Maybe<Array<Maybe<Scalars['String']['output']>>>;
  mode: Maybe<Scalars['String']['output']>;
  /** Each Render region the file's resources name, sorted, with the data center it maps to; empty when the file names none. */
  regions: Array<BlueprintRegion>;
  requiredManualEnvVars: Maybe<Array<Maybe<BlueprintManualEnvVar>>>;
  services: Maybe<Array<Maybe<Scalars['String']['output']>>>;
  syncFalseVars: Maybe<Array<Maybe<Scalars['String']['output']>>>;
  totalActions: Maybe<Scalars['Int']['output']>;
};

export type BlueprintVariableCost = {
  __typename: 'BlueprintVariableCost';
  name: Maybe<Scalars['String']['output']>;
  reason: Maybe<Scalars['String']['output']>;
};

export type Build = {
  __typename: 'Build';
  buildRun: Maybe<BuildRun>;
  buildSourceId: Maybe<Scalars['String']['output']>;
  createdAt: Maybe<Scalars['String']['output']>;
  cursor: Maybe<Scalars['String']['output']>;
  deploys: Maybe<Array<Maybe<BuildDeployRef>>>;
  id: Maybe<Scalars['String']['output']>;
  image: Maybe<BuildImage>;
  skippedServices: Maybe<Array<Maybe<SkippedBuildService>>>;
  updatedAt: Maybe<Scalars['String']['output']>;
};

export type BuildDeployEndReason = {
  __typename: 'BuildDeployEndReason';
  buildFailed: Maybe<BuildDeployEndReasonId>;
  canceledBy: Maybe<EventUser>;
  canceledWithApiKey: Scalars['Boolean']['output'];
  failure: Maybe<FailureReason>;
  newBuild: Maybe<BuildDeployEndReasonId>;
  newDeploy: Maybe<BuildDeployEndReasonId>;
};

export type BuildDeployEndReasonId = {
  __typename: 'BuildDeployEndReasonId';
  id: Maybe<Scalars['String']['output']>;
};

export type BuildDeployRef = {
  __typename: 'BuildDeployRef';
  createdAt: Maybe<Scalars['String']['output']>;
  deployId: Maybe<Scalars['String']['output']>;
  serviceId: Maybe<Scalars['String']['output']>;
  serviceName: Maybe<Scalars['String']['output']>;
  serviceType: Maybe<Scalars['String']['output']>;
  triggerDetails: DeployTriggerDetails;
};

export type BuildDeployScopeInput = {
  serviceIds?: InputMaybe<Array<Scalars['String']['input']>>;
  serviceScope: Scalars['String']['input'];
};

export type BuildFilter = {
  __typename: 'BuildFilter';
  ignoredPaths: Maybe<Array<Maybe<Scalars['String']['output']>>>;
  paths: Maybe<Array<Maybe<Scalars['String']['output']>>>;
};

export type BuildFilterInput = {
  ignoredPaths?: InputMaybe<Array<InputMaybe<Scalars['String']['input']>>>;
  paths?: InputMaybe<Array<InputMaybe<Scalars['String']['input']>>>;
};

export type BuildImage = {
  __typename: 'BuildImage';
  imageUrl: Maybe<Scalars['String']['output']>;
  ref: Maybe<Scalars['String']['output']>;
  registryCredentialId: Maybe<Scalars['String']['output']>;
  sha: Maybe<Scalars['String']['output']>;
};

/** The period's build minutes against the build minutes the workspace plan includes (w6/m308); included is 0 where no plan applies. */
export type BuildMinutes = {
  __typename: 'BuildMinutes';
  included: Maybe<Scalars['Float']['output']>;
  used: Maybe<Scalars['Float']['output']>;
};

export type BuildRun = {
  __typename: 'BuildRun';
  buildFinishedAt: Maybe<Scalars['String']['output']>;
  buildStartedAt: Maybe<Scalars['String']['output']>;
  commitId: Maybe<Scalars['String']['output']>;
  commitUrl: Maybe<Scalars['String']['output']>;
  id: Maybe<Scalars['String']['output']>;
  runtime: Maybe<Scalars['String']['output']>;
  status: Maybe<Scalars['String']['output']>;
};

export type BuildSource = {
  __typename: 'BuildSource';
  createdAt: Maybe<Scalars['String']['output']>;
  cursor: Maybe<Scalars['String']['output']>;
  dataCenter: DataCenter;
  envVar: Maybe<EnvVar>;
  git: Maybe<BuildSourceGit>;
  id: Maybe<Scalars['String']['output']>;
  image: Maybe<BuildSourceImage>;
  latestBuild: Maybe<BuildSourceLatestBuild>;
  name: Maybe<Scalars['String']['output']>;
  ownerId: Maybe<Scalars['String']['output']>;
  projectId: Maybe<Scalars['String']['output']>;
  repoCommit: Maybe<GitCommit>;
  repoCommits: Maybe<Array<GitCommit>>;
  secretFile: Maybe<SecretFile>;
  serviceLinks: Maybe<Array<Maybe<BuildSourceServiceLink>>>;
  updatedAt: Maybe<Scalars['String']['output']>;
};


export type BuildSourceEnvVarArgs = {
  key: Scalars['String']['input'];
};


export type BuildSourceRepoCommitArgs = {
  ref: Scalars['String']['input'];
};


export type BuildSourceRepoCommitsArgs = {
  branch: Scalars['String']['input'];
  num?: InputMaybe<Scalars['Int']['input']>;
};


export type BuildSourceSecretFileArgs = {
  name: Scalars['String']['input'];
};

export type BuildSourceGit = {
  __typename: 'BuildSourceGit';
  branch: Maybe<Scalars['String']['output']>;
  buildCommand: Maybe<Scalars['String']['output']>;
  buildFilter: Maybe<BuildFilter>;
  dockerContext: Maybe<Scalars['String']['output']>;
  dockerfilePath: Maybe<Scalars['String']['output']>;
  region: Maybe<Scalars['String']['output']>;
  registryCredentialId: Maybe<Scalars['String']['output']>;
  repoUrl: Maybe<Scalars['String']['output']>;
  rootDir: Maybe<Scalars['String']['output']>;
  runtime: Maybe<Scalars['String']['output']>;
};

export type BuildSourceGitInput = {
  branch?: InputMaybe<Scalars['String']['input']>;
  buildCommand?: InputMaybe<Scalars['String']['input']>;
  buildFilter?: InputMaybe<BuildFilterInput>;
  dockerContext?: InputMaybe<Scalars['String']['input']>;
  dockerfilePath?: InputMaybe<Scalars['String']['input']>;
  region?: InputMaybe<Scalars['String']['input']>;
  registryCredentialId?: InputMaybe<Scalars['String']['input']>;
  repoUrl?: InputMaybe<Scalars['String']['input']>;
  rootDir?: InputMaybe<Scalars['String']['input']>;
  runtime?: InputMaybe<Scalars['String']['input']>;
};

export type BuildSourceImage = {
  __typename: 'BuildSourceImage';
  imageUrl: Maybe<Scalars['String']['output']>;
  ownerId: Maybe<Scalars['String']['output']>;
  registryCredentialId: Maybe<Scalars['String']['output']>;
};

export type BuildSourceImageInput = {
  imageUrl?: InputMaybe<Scalars['String']['input']>;
  ownerId?: InputMaybe<Scalars['String']['input']>;
  registryCredentialId?: InputMaybe<Scalars['String']['input']>;
};

export type BuildSourceLatestBuild = {
  __typename: 'BuildSourceLatestBuild';
  createdAt: Maybe<Scalars['String']['output']>;
  id: Maybe<Scalars['String']['output']>;
  status: Maybe<Scalars['String']['output']>;
  updatedAt: Maybe<Scalars['String']['output']>;
};

export type BuildSourceServiceLink = {
  __typename: 'BuildSourceServiceLink';
  id: Maybe<Scalars['String']['output']>;
  name: Maybe<Scalars['String']['output']>;
};

export type CapabilityGrant = {
  __typename: 'CapabilityGrant';
  action: Scalars['String']['output'];
  outcome: Scalars['String']['output'];
  reason: Maybe<Scalars['String']['output']>;
};

export type ChargeLine = {
  __typename: 'ChargeLine';
  costUsd: Maybe<Scalars['String']['output']>;
  included: Maybe<Scalars['String']['output']>;
  kind: Maybe<Scalars['String']['output']>;
  quantity: Maybe<Scalars['String']['output']>;
  rateUsd: Maybe<Scalars['String']['output']>;
  tier: Maybe<Scalars['String']['output']>;
  unbilled: Maybe<Scalars['Boolean']['output']>;
  unit: Maybe<Scalars['String']['output']>;
};

export type CreateSandboxGroupCredentialInput = {
  domain: Scalars['String']['input'];
  enabled?: InputMaybe<Scalars['Boolean']['input']>;
  id: Scalars['String']['input'];
  injection: SandboxGroupCredentialInjectionInput;
  methods?: InputMaybe<Array<Scalars['String']['input']>>;
  paths?: InputMaybe<Array<Scalars['String']['input']>>;
  value: Scalars['String']['input'];
};

export type CreatedObjectAccessKey = {
  __typename: 'CreatedObjectAccessKey';
  createdAt: Scalars['String']['output'];
  createdBy: Scalars['String']['output'];
  expiresAt: Maybe<Scalars['String']['output']>;
  id: Scalars['String']['output'];
  name: Scalars['String']['output'];
  permission: Scalars['String']['output'];
  secret: Scalars['String']['output'];
  status: Scalars['String']['output'];
};

export type CronRun = {
  __typename: 'CronRun';
  canceledBy: Maybe<Scalars['String']['output']>;
  finishedAt: Maybe<Scalars['String']['output']>;
  id: Maybe<Scalars['String']['output']>;
  name: Maybe<Scalars['String']['output']>;
  startedAt: Maybe<Scalars['String']['output']>;
  status: Maybe<Scalars['String']['output']>;
  triggeredBy: Maybe<Scalars['String']['output']>;
};

export type CustomDomain = {
  __typename: 'CustomDomain';
  certificateReason: Maybe<Scalars['String']['output']>;
  certificateStatus: Maybe<Scalars['String']['output']>;
  challengeRecord: Maybe<DnsRecord>;
  createdAt: Maybe<Scalars['String']['output']>;
  dnsRecord: Maybe<DnsRecord>;
  domainType: Maybe<Scalars['String']['output']>;
  edgeAddresses: Maybe<Array<Maybe<Scalars['String']['output']>>>;
  id: Maybe<Scalars['String']['output']>;
  name: Maybe<Scalars['String']['output']>;
  publicSuffix: Maybe<Scalars['String']['output']>;
  redirectForName: Maybe<Scalars['String']['output']>;
  server: Maybe<CustomDomainServer>;
  serverStatus: Maybe<Scalars['String']['output']>;
  verificationReason: Maybe<Scalars['String']['output']>;
  verificationStatus: Maybe<Scalars['String']['output']>;
};

export type CustomDomainCountedService = {
  __typename: 'CustomDomainCountedService';
  id: Scalars['String']['output'];
  name: Scalars['String']['output'];
  userFacingTypeSlug: Scalars['String']['output'];
};

export type CustomDomainCreateEligibility = {
  __typename: 'CustomDomainCreateEligibility';
  allowed: Scalars['Boolean']['output'];
  message: Maybe<Scalars['String']['output']>;
  reason: Maybe<CustomDomainCreateEligibilityReason>;
};

export enum CustomDomainCreateEligibilityReason {
  BillingBlocked = 'BILLING_BLOCKED',
  InsufficientPermission = 'INSUFFICIENT_PERMISSION',
  PaymentMethodRequired = 'PAYMENT_METHOD_REQUIRED'
}

export type CustomDomainServer = {
  __typename: 'CustomDomainServer';
  id: Maybe<Scalars['String']['output']>;
  name: Maybe<Scalars['String']['output']>;
};

export type CustomDomainServiceCount = {
  __typename: 'CustomDomainServiceCount';
  count: Scalars['Int']['output'];
  service: CustomDomainCountedService;
};

export type DnsRecord = {
  __typename: 'DNSRecord';
  name: Maybe<Scalars['String']['output']>;
  type: Maybe<Scalars['String']['output']>;
  value: Maybe<Scalars['String']['output']>;
};

/** The data center a resource runs in. A Render region is accepted and read back for compatibility; every region maps to a data center. */
export type DataCenter = {
  __typename: 'DataCenter';
  city: Scalars['String']['output'];
  country: Scalars['String']['output'];
  id: Scalars['String']['output'];
  name: Scalars['String']['output'];
  provider: Scalars['String']['output'];
};

export type Database = {
  __typename: 'Database';
  backupsEnabled: Maybe<Scalars['Boolean']['output']>;
  blueprintId: Maybe<Scalars['String']['output']>;
  connectionPool: Maybe<Scalars['String']['output']>;
  createdAt: Maybe<Scalars['String']['output']>;
  dashboardUrl: Maybe<Scalars['String']['output']>;
  dataCenter: DataCenter;
  databaseName: Maybe<Scalars['String']['output']>;
  databaseUser: Maybe<Scalars['String']['output']>;
  datadogSite: Maybe<Scalars['String']['output']>;
  defaultUser: Maybe<Scalars['String']['output']>;
  diskAutoscalingEnabled: Maybe<Scalars['Boolean']['output']>;
  diskSizeGB: Maybe<Scalars['Int']['output']>;
  environmentId: Maybe<Scalars['String']['output']>;
  expiresAt: Maybe<Scalars['String']['output']>;
  externalCertificate: Maybe<Scalars['String']['output']>;
  externalCertificateReason: Maybe<Scalars['String']['output']>;
  externalHost: Maybe<Scalars['String']['output']>;
  externalPoolHost: Maybe<Scalars['String']['output']>;
  externalUrlHost: Maybe<Scalars['String']['output']>;
  highAvailabilityEnabled: Maybe<Scalars['Boolean']['output']>;
  highAvailabilityReady: Maybe<Scalars['Boolean']['output']>;
  highAvailabilityRequested: Maybe<Scalars['Boolean']['output']>;
  id: Maybe<Scalars['String']['output']>;
  internalHost: Maybe<Scalars['String']['output']>;
  internalPoolHost: Maybe<Scalars['String']['output']>;
  ipAllowList: Maybe<Array<Maybe<Scalars['String']['output']>>>;
  ipAllowListEntries: Maybe<Array<Maybe<IpAllowListEntry>>>;
  lastUpgradeRun: Maybe<DatabaseUpgradeRun>;
  minorVersion: Maybe<Scalars['String']['output']>;
  name: Maybe<Scalars['String']['output']>;
  nextStorageIncreaseAt: Maybe<Scalars['String']['output']>;
  ownerId: Maybe<Scalars['String']['output']>;
  passwordEncryption: Maybe<Scalars['String']['output']>;
  plan: Maybe<Scalars['String']['output']>;
  poolerEnabled: Maybe<Scalars['Boolean']['output']>;
  projectId: Maybe<Scalars['String']['output']>;
  public: Maybe<Scalars['Boolean']['output']>;
  readReplicas: Maybe<Array<Maybe<ReadReplicaView>>>;
  region: Maybe<Scalars['String']['output']>;
  role: Maybe<Scalars['String']['output']>;
  status: Maybe<Scalars['String']['output']>;
  statusReason: Maybe<Scalars['String']['output']>;
  statusReasonCode: Maybe<Scalars['String']['output']>;
  storageTotal: Maybe<Scalars['String']['output']>;
  storageUsed: Maybe<Scalars['String']['output']>;
  storageUsedPercent: Maybe<Scalars['Float']['output']>;
  suspended: Maybe<Scalars['String']['output']>;
  suspenders: Maybe<Array<Maybe<Scalars['String']['output']>>>;
  updatedAt: Maybe<Scalars['String']['output']>;
  upgradeNotice: Maybe<Scalars['String']['output']>;
  version: Maybe<Scalars['String']['output']>;
  versionUpgradeAvailable: Maybe<Scalars['String']['output']>;
};

export type DatabaseBackup = {
  __typename: 'DatabaseBackup';
  createdAt: Maybe<Scalars['String']['output']>;
  id: Maybe<Scalars['String']['output']>;
  status: Maybe<Scalars['String']['output']>;
};

export type DatabaseCredential = {
  __typename: 'DatabaseCredential';
  createdAt: Maybe<Scalars['String']['output']>;
  default: Scalars['Boolean']['output'];
  openConnections: Maybe<Scalars['Int']['output']>;
  username: Maybe<Scalars['String']['output']>;
};

export type DatabaseEventsPage = {
  __typename: 'DatabaseEventsPage';
  cursor: Maybe<Scalars['String']['output']>;
  events: Array<ServiceEvent>;
  hasMore: Scalars['Boolean']['output'];
};

export type DatabaseExport = {
  __typename: 'DatabaseExport';
  createdAt: Maybe<Scalars['String']['output']>;
  expiresAt: Maybe<Scalars['String']['output']>;
  failureReason: Maybe<Scalars['String']['output']>;
  filename: Maybe<Scalars['String']['output']>;
  id: Maybe<Scalars['String']['output']>;
  status: Maybe<Scalars['String']['output']>;
  url: Maybe<Scalars['String']['output']>;
  urlExpiresAt: Maybe<Scalars['String']['output']>;
};

export type DatabaseExtension = {
  __typename: 'DatabaseExtension';
  blocksUpgradeDatabase: Scalars['Boolean']['output'];
  name: Scalars['String']['output'];
};

export type DatabaseInstanceType = {
  __typename: 'DatabaseInstanceType';
  cpu: Maybe<Scalars['String']['output']>;
  id: Maybe<Scalars['String']['output']>;
  maxConnections: Scalars['Int']['output'];
  maxReadReplicas: Maybe<Scalars['Int']['output']>;
  maxStorageGB: Maybe<Scalars['Int']['output']>;
  memory: Maybe<Scalars['String']['output']>;
  monthlyUsd: Maybe<Scalars['String']['output']>;
  name: Maybe<Scalars['String']['output']>;
  readReplicaMinStorageGB: Maybe<Scalars['Int']['output']>;
  storageGB: Maybe<Scalars['Int']['output']>;
  storageMonthlyUsdPerGB: Maybe<Scalars['String']['output']>;
  supportsConnectionPooling: Maybe<Scalars['Boolean']['output']>;
  supportsDiskAutoscaling: Maybe<Scalars['Boolean']['output']>;
  supportsHighAvailability: Maybe<Scalars['Boolean']['output']>;
};

export type DatabaseLogEntry = {
  __typename: 'DatabaseLogEntry';
  instance: Maybe<Scalars['String']['output']>;
  message: Maybe<Scalars['String']['output']>;
  timestamp: Maybe<Scalars['String']['output']>;
  type: Maybe<Scalars['String']['output']>;
};

export type DatabaseParameterOverride = {
  __typename: 'DatabaseParameterOverride';
  description: Maybe<Scalars['String']['output']>;
  name: Maybe<Scalars['String']['output']>;
  setting: Maybe<Scalars['String']['output']>;
  source: Maybe<Scalars['String']['output']>;
  unit: Maybe<Scalars['String']['output']>;
};

export type DatabaseParameterSpec = {
  __typename: 'DatabaseParameterSpec';
  name: Maybe<Scalars['String']['output']>;
  observationStatus: Scalars['String']['output'];
  observedSetting: Maybe<Scalars['String']['output']>;
  observedUnit: Maybe<Scalars['String']['output']>;
  value: Maybe<Scalars['String']['output']>;
};

export type DatabaseProcess = {
  __typename: 'DatabaseProcess';
  applicationName: Maybe<Scalars['String']['output']>;
  durationSeconds: Maybe<Scalars['Int']['output']>;
  masked: Maybe<Scalars['Boolean']['output']>;
  pid: Maybe<Scalars['Int']['output']>;
  query: Maybe<Scalars['String']['output']>;
  state: Maybe<Scalars['String']['output']>;
  userName: Maybe<Scalars['String']['output']>;
  waitEvent: Maybe<Scalars['String']['output']>;
  waitEventType: Maybe<Scalars['String']['output']>;
};

export type DatabaseQueryResult = {
  __typename: 'DatabaseQueryResult';
  columns: Maybe<Array<Maybe<Scalars['String']['output']>>>;
  rowCount: Maybe<Scalars['Int']['output']>;
  rows: Maybe<Array<Maybe<DatabaseQueryRow>>>;
  truncated: Maybe<Scalars['Boolean']['output']>;
};

export type DatabaseQueryRow = {
  __typename: 'DatabaseQueryRow';
  values: Maybe<Array<Maybe<Scalars['String']['output']>>>;
};

export type DatabaseReadReplicaInput = {
  name: Scalars['String']['input'];
};

export type DatabaseRecoveryInfo = {
  __typename: 'DatabaseRecoveryInfo';
  backups: Maybe<Array<Maybe<DatabaseBackup>>>;
  earliestRecoveryTime: Maybe<Scalars['String']['output']>;
  enabled: Maybe<Scalars['Boolean']['output']>;
  latestRecoveryTime: Maybe<Scalars['String']['output']>;
  recoveryPlans: Maybe<Array<Scalars['String']['output']>>;
  retention: Maybe<DatabaseRecoveryRetention>;
};

export type DatabaseRecoveryRetention = {
  __typename: 'DatabaseRecoveryRetention';
  days: Scalars['Int']['output'];
  plan: Scalars['String']['output'];
  upgradeDays: Maybe<Scalars['Int']['output']>;
  upgradePlan: Maybe<Scalars['String']['output']>;
};

export type DatabaseSizeInfo = {
  __typename: 'DatabaseSizeInfo';
  name: Maybe<Scalars['String']['output']>;
  sizeBytes: Maybe<Scalars['Int']['output']>;
  sizePretty: Maybe<Scalars['String']['output']>;
};

export type DatabaseSizes = {
  __typename: 'DatabaseSizes';
  database: Maybe<DatabaseSizeInfo>;
  indexes: Maybe<Array<Maybe<IndexSizeInfo>>>;
  tables: Maybe<Array<Maybe<TableSizeInfo>>>;
};

export type DatabaseTableScan = {
  __typename: 'DatabaseTableScan';
  deadRows: Maybe<Scalars['Int']['output']>;
  indexScanRows: Maybe<Scalars['Int']['output']>;
  indexScans: Maybe<Scalars['Int']['output']>;
  liveRows: Maybe<Scalars['Int']['output']>;
  name: Maybe<Scalars['String']['output']>;
  schema: Maybe<Scalars['String']['output']>;
  seqScanRows: Maybe<Scalars['Int']['output']>;
  seqScans: Maybe<Scalars['Int']['output']>;
};

export type DatabaseTopQuery = {
  __typename: 'DatabaseTopQuery';
  calls: Maybe<Scalars['Int']['output']>;
  masked: Maybe<Scalars['Boolean']['output']>;
  meanTimeMs: Maybe<Scalars['Float']['output']>;
  query: Maybe<Scalars['String']['output']>;
  rows: Maybe<Scalars['Int']['output']>;
  sharedHitBlks: Maybe<Scalars['Int']['output']>;
  sharedReadBlks: Maybe<Scalars['Int']['output']>;
  totalTimeMs: Maybe<Scalars['Float']['output']>;
};

export type DatabaseUpgradeRun = {
  __typename: 'DatabaseUpgradeRun';
  acknowledged: Scalars['Boolean']['output'];
  fromVersion: Maybe<Scalars['String']['output']>;
  runId: Scalars['String']['output'];
  startedAt: Scalars['String']['output'];
  state: Scalars['String']['output'];
  toVersion: Scalars['String']['output'];
};

export type DatabaseUser = {
  __typename: 'DatabaseUser';
  name: Maybe<Scalars['String']['output']>;
};

export type DatabaseUserWithPassword = {
  __typename: 'DatabaseUserWithPassword';
  name: Maybe<Scalars['String']['output']>;
  password: Maybe<Scalars['String']['output']>;
};

export type DatastoreMetricsQueryInput = {
  end?: InputMaybe<Scalars['String']['input']>;
  kind?: InputMaybe<Scalars['String']['input']>;
  name: Scalars['String']['input'];
  percentage?: InputMaybe<Scalars['Boolean']['input']>;
  resolution?: InputMaybe<Scalars['Int']['input']>;
  resource: Scalars['String']['input'];
  start?: InputMaybe<Scalars['String']['input']>;
};

export type Deploy = {
  __typename: 'Deploy';
  blueprintId: Maybe<Scalars['String']['output']>;
  blueprintSyncId: Maybe<Scalars['String']['output']>;
  buildAvailable: Maybe<Scalars['Boolean']['output']>;
  buildId: Maybe<Scalars['String']['output']>;
  cancelReason: Maybe<Scalars['String']['output']>;
  cancelReasonTemplate: Maybe<DeployReason>;
  canceledBy: Maybe<EventUser>;
  canceledWithApiKey: Scalars['Boolean']['output'];
  clearCache: Scalars['Boolean']['output'];
  commitCreatedAt: Maybe<Scalars['String']['output']>;
  commitId: Maybe<Scalars['String']['output']>;
  commitMessage: Maybe<Scalars['String']['output']>;
  createdAt: Maybe<Scalars['String']['output']>;
  failureReason: Maybe<Scalars['String']['output']>;
  failureReasonTemplate: Maybe<DeployReason>;
  finishedAt: Maybe<Scalars['String']['output']>;
  id: Maybe<Scalars['String']['output']>;
  image: Maybe<Scalars['String']['output']>;
  imageSha: Maybe<Scalars['String']['output']>;
  initialDeployHookFinishedAt: Maybe<Scalars['String']['output']>;
  initialDeployHookStatus: Maybe<Scalars['String']['output']>;
  isTransitionToFreeTier: Scalars['Boolean']['output'];
  preDeployStatus: Maybe<Scalars['String']['output']>;
  reservedPort: Maybe<Scalars['Int']['output']>;
  rollbackOf: Maybe<Scalars['String']['output']>;
  serviceId: Maybe<Scalars['String']['output']>;
  stallReason: Maybe<Scalars['String']['output']>;
  stallReasonTemplate: Maybe<DeployReason>;
  startedAt: Maybe<Scalars['String']['output']>;
  status: Maybe<Scalars['String']['output']>;
  timedOutSeconds: Maybe<Scalars['Int']['output']>;
  trigger: Maybe<Scalars['String']['output']>;
  triggerDetails: DeployTriggerDetails;
  updatedAt: Maybe<Scalars['String']['output']>;
};

export type DeployHook = {
  __typename: 'DeployHook';
  url: Maybe<Scalars['String']['output']>;
};

export enum DeployMode {
  BuildAndDeploy = 'BUILD_AND_DEPLOY',
  DeployOnly = 'DEPLOY_ONLY',
  NoDeploy = 'NO_DEPLOY'
}

export type DeployReason = {
  __typename: 'DeployReason';
  code: Scalars['String']['output'];
  params: Array<DeployReasonParam>;
  parts: Array<DeployReason>;
  remainder: Scalars['String']['output'];
  text: Scalars['String']['output'];
};

export type DeployReasonParam = {
  __typename: 'DeployReasonParam';
  name: Scalars['String']['output'];
  value: Scalars['String']['output'];
};

export type DeployTrigger = {
  __typename: 'DeployTrigger';
  clearCache: Maybe<Scalars['Boolean']['output']>;
  deployHook: Maybe<Scalars['Boolean']['output']>;
  deployedByRender: Maybe<Scalars['Boolean']['output']>;
  envUpdated: Maybe<Scalars['Boolean']['output']>;
  firstBuild: Maybe<Scalars['Boolean']['output']>;
  manual: Maybe<Scalars['Boolean']['output']>;
  newCommit: Maybe<Scalars['String']['output']>;
  rollback: Maybe<Scalars['Boolean']['output']>;
  rollbackTargetDeployId: Maybe<Scalars['String']['output']>;
  updatedProperty: Maybe<Scalars['String']['output']>;
  user: Maybe<EventUser>;
  userAgent: Maybe<Scalars['String']['output']>;
  withApiKey: Maybe<Scalars['Boolean']['output']>;
};

export type DeployTriggerDetails = {
  __typename: 'DeployTriggerDetails';
  type: Scalars['String']['output'];
  user: Maybe<EventUser>;
  userAgent: Maybe<Scalars['String']['output']>;
};

export type Disk = {
  __typename: 'Disk';
  createdAt: Maybe<Scalars['String']['output']>;
  id: Maybe<Scalars['String']['output']>;
  mountPath: Maybe<Scalars['String']['output']>;
  name: Maybe<Scalars['String']['output']>;
  serviceId: Maybe<Scalars['String']['output']>;
  sizeGB: Maybe<Scalars['Int']['output']>;
  updatedAt: Maybe<Scalars['String']['output']>;
};

/** Lifecycle status of the disk's active or latest snapshot restore. */
export type DiskRestoreStatus = {
  __typename: 'DiskRestoreStatus';
  completedAt: Maybe<Scalars['String']['output']>;
  message: Maybe<Scalars['String']['output']>;
  reason: Maybe<Scalars['String']['output']>;
  requestedAt: Maybe<Scalars['String']['output']>;
  state: Maybe<Scalars['String']['output']>;
};

export type DiskSnapshot = {
  __typename: 'DiskSnapshot';
  createdAt: Maybe<Scalars['String']['output']>;
  instanceId: Maybe<Scalars['String']['output']>;
  snapshotKey: Maybe<Scalars['String']['output']>;
};

/** Whether a disk's nightly snapshots are being taken (bex extension). */
export type DiskSnapshotHealth = {
  __typename: 'DiskSnapshotHealth';
  dueBy: Maybe<Scalars['String']['output']>;
  lastSnapshotAt: Maybe<Scalars['String']['output']>;
  /** unavailable: the operator's DiskReady reason code; failing: the stage the last backup stopped at (read, upload, config); otherwise empty. */
  reason: Maybe<Scalars['String']['output']>;
  /** Status of the active or latest snapshot restore on this disk. */
  restore: Maybe<DiskRestoreStatus>;
  state: Maybe<Scalars['String']['output']>;
};

export type EdgeCacheTrigger = {
  __typename: 'EdgeCacheTrigger';
  manual: Maybe<Scalars['Boolean']['output']>;
  system: Maybe<Scalars['Boolean']['output']>;
  user: Maybe<EventUser>;
};

/** Who requiring a set of login methods in an organization would affect (Render's enforcedLoginCheck), by the login gate's own assessment. */
export type EnforcedLoginCheck = {
  __typename: 'EnforcedLoginCheck';
  disabledApiTokens: Array<EnforcedLoginCheckApiToken>;
  disabledSshKeys: Array<EnforcedLoginCheckSshKey>;
  usersToDowngrade: Array<EnforcedLoginCheckUser>;
  usersToReauth: Array<EnforcedLoginCheckUser>;
};

export type EnforcedLoginCheckApiToken = {
  __typename: 'EnforcedLoginCheckAPIToken';
  id: Scalars['String']['output'];
  lastUsed: Maybe<Scalars['String']['output']>;
  name: Scalars['String']['output'];
  ownerEmail: Scalars['String']['output'];
};

/** An SSH key that would stop working: bex's login gate holds SSH keys as it holds API keys (a bex extension). */
export type EnforcedLoginCheckSshKey = {
  __typename: 'EnforcedLoginCheckSSHKey';
  fingerprint: Scalars['String']['output'];
  id: Scalars['String']['output'];
  name: Scalars['String']['output'];
  ownerEmail: Scalars['String']['output'];
};

export type EnforcedLoginCheckUser = {
  __typename: 'EnforcedLoginCheckUser';
  /** The uploaded avatar image, or null when there is none (the client then shows the default). */
  avatarDownload: Maybe<PresignedDownload>;
  email: Scalars['String']['output'];
  id: Scalars['String']['output'];
  role: Scalars['String']['output'];
};

export type EnvGroup = {
  __typename: 'EnvGroup';
  availability: Maybe<Scalars['String']['output']>;
  createdAt: Maybe<Scalars['String']['output']>;
  envVars: Maybe<Array<Maybe<EnvGroupVar>>>;
  environmentId: Maybe<Scalars['String']['output']>;
  id: Maybe<Scalars['String']['output']>;
  name: Maybe<Scalars['String']['output']>;
  ownerId: Maybe<Scalars['String']['output']>;
  revision: Maybe<Scalars['String']['output']>;
  secretFiles: Maybe<Array<Maybe<EnvGroupSecretFile>>>;
  serviceLinks: Maybe<Array<Maybe<Scalars['String']['output']>>>;
  updatedAt: Maybe<Scalars['String']['output']>;
};

export type EnvGroupEnvironmentPatchResult = {
  __typename: 'EnvGroupEnvironmentPatchResult';
  affectedServiceIds: Maybe<Array<Maybe<Scalars['String']['output']>>>;
  envVarKeys: Maybe<Array<Maybe<Scalars['String']['output']>>>;
  failedServiceIds: Maybe<Array<Maybe<Scalars['String']['output']>>>;
  pendingServiceIds: Maybe<Array<Maybe<Scalars['String']['output']>>>;
  revision: Maybe<Scalars['String']['output']>;
  rolledOut: Maybe<Scalars['Boolean']['output']>;
  rolloutError: Maybe<Scalars['String']['output']>;
  secretFileNames: Maybe<Array<Maybe<Scalars['String']['output']>>>;
};

export type EnvGroupLinkResult = {
  __typename: 'EnvGroupLinkResult';
  buildId: Maybe<Scalars['String']['output']>;
  deployId: Maybe<Scalars['String']['output']>;
  rolloutError: Maybe<Scalars['String']['output']>;
};

export type EnvGroupSecretFile = {
  __typename: 'EnvGroupSecretFile';
  content: Maybe<Scalars['String']['output']>;
  name: Maybe<Scalars['String']['output']>;
};

export type EnvGroupSecretFileInput = {
  content: Scalars['String']['input'];
  name: Scalars['String']['input'];
};

export type EnvGroupSecretFilePatchInput = {
  content?: InputMaybe<Scalars['String']['input']>;
  delete?: InputMaybe<Scalars['Boolean']['input']>;
  fromName?: InputMaybe<Scalars['String']['input']>;
  name: Scalars['String']['input'];
};

export type EnvGroupVar = {
  __typename: 'EnvGroupVar';
  key: Maybe<Scalars['String']['output']>;
  value: Maybe<Scalars['String']['output']>;
};

export type EnvGroupVarInput = {
  generateValue?: InputMaybe<Scalars['Boolean']['input']>;
  key: Scalars['String']['input'];
  value?: InputMaybe<Scalars['String']['input']>;
};

export type EnvGroupVarPatchInput = {
  delete?: InputMaybe<Scalars['Boolean']['input']>;
  fromKey?: InputMaybe<Scalars['String']['input']>;
  generateValue?: InputMaybe<Scalars['Boolean']['input']>;
  key: Scalars['String']['input'];
  value?: InputMaybe<Scalars['String']['input']>;
};

export type EnvVar = {
  __typename: 'EnvVar';
  id: Maybe<Scalars['String']['output']>;
  key: Maybe<Scalars['String']['output']>;
  managedBy: Maybe<Scalars['String']['output']>;
  revision: Maybe<Scalars['String']['output']>;
  value: Maybe<Scalars['String']['output']>;
};

export type EnvVarChanges = {
  __typename: 'EnvVarChanges';
  createdFileKeys: Array<Scalars['String']['output']>;
  createdVarKeys: Array<Scalars['String']['output']>;
  deletedFileKeys: Array<Scalars['String']['output']>;
  deletedVarKeys: Array<Scalars['String']['output']>;
  updatedFileKeys: Array<Scalars['String']['output']>;
  updatedVarKeys: Array<Scalars['String']['output']>;
};

export type EnvVarInput = {
  generateValue?: InputMaybe<Scalars['Boolean']['input']>;
  key: Scalars['String']['input'];
  value?: InputMaybe<Scalars['String']['input']>;
};

export type EnvVarListValue = {
  __typename: 'EnvVarListValue';
  id: Maybe<Scalars['String']['output']>;
  key: Maybe<Scalars['String']['output']>;
  managedBy: Maybe<Scalars['String']['output']>;
  value: Maybe<Scalars['String']['output']>;
};

export type EnvVarWithCursor = {
  __typename: 'EnvVarWithCursor';
  cursor: Maybe<Scalars['String']['output']>;
  envVar: Maybe<EnvVarListValue>;
};

export type Environment = {
  __typename: 'Environment';
  createdAt: Maybe<Scalars['String']['output']>;
  databaseIds: Maybe<Array<Maybe<Scalars['String']['output']>>>;
  envGroupIds: Maybe<Array<Maybe<Scalars['String']['output']>>>;
  id: Maybe<Scalars['String']['output']>;
  ipAllowList: Maybe<Array<Maybe<Scalars['String']['output']>>>;
  ipAllowListEntries: Maybe<Array<Maybe<IpAllowListEntry>>>;
  ipAllowListProxiedDomains: Maybe<Array<Scalars['String']['output']>>;
  keyValueIds: Maybe<Array<Maybe<Scalars['String']['output']>>>;
  name: Maybe<Scalars['String']['output']>;
  networkIsolationEnabled: Maybe<Scalars['Boolean']['output']>;
  ownerId: Maybe<Scalars['String']['output']>;
  projectId: Maybe<Scalars['String']['output']>;
  protectedStatus: Maybe<Scalars['String']['output']>;
  serviceIds: Maybe<Array<Maybe<Scalars['String']['output']>>>;
};

export type EnvironmentEnvVarPatchInput = {
  delete?: InputMaybe<Scalars['Boolean']['input']>;
  fromKey?: InputMaybe<Scalars['String']['input']>;
  generateValue?: InputMaybe<Scalars['Boolean']['input']>;
  key: Scalars['String']['input'];
  value?: InputMaybe<Scalars['String']['input']>;
};

export type EnvironmentPatchResult = {
  __typename: 'EnvironmentPatchResult';
  buildId: Maybe<Scalars['String']['output']>;
  deployId: Maybe<Scalars['String']['output']>;
  envVarKeys: Array<Scalars['String']['output']>;
  revision: Maybe<Scalars['String']['output']>;
  rolledOut: Scalars['Boolean']['output'];
  rolloutError: Maybe<Scalars['String']['output']>;
  secretFileNames: Array<Scalars['String']['output']>;
};

export type EnvironmentSecretFilePatchInput = {
  content?: InputMaybe<Scalars['String']['input']>;
  delete?: InputMaybe<Scalars['Boolean']['input']>;
  fromName?: InputMaybe<Scalars['String']['input']>;
  name: Scalars['String']['input'];
};

export type EstimatedCost = {
  __typename: 'EstimatedCost';
  agentSandboxUsageBilledFrom: Maybe<Scalars['String']['output']>;
  meters: Maybe<Array<Maybe<MeterEstimate>>>;
  resources: Maybe<Array<Maybe<ResourceEstimate>>>;
  sandboxUsageBilledFrom: Maybe<Scalars['String']['output']>;
  storageCapacityBilledFrom: Maybe<Scalars['String']['output']>;
  totalUsd: Maybe<Scalars['String']['output']>;
};

export type EventUser = {
  __typename: 'EventUser';
  /** The uploaded avatar image, or null when there is none (the client then shows the default). */
  avatarDownload: Maybe<PresignedDownload>;
  email: Maybe<Scalars['String']['output']>;
  id: Maybe<Scalars['String']['output']>;
};

export type ExternalImageReferenceInput = {
  imageUrl: Scalars['String']['input'];
  registryCredentialId?: InputMaybe<Scalars['String']['input']>;
};

export type FailureReason = {
  __typename: 'FailureReason';
  earlyExit: Maybe<Scalars['Boolean']['output']>;
  evicted: Maybe<Scalars['Boolean']['output']>;
  evictionReason: Maybe<Scalars['String']['output']>;
  nonZeroExit: Maybe<Scalars['Int']['output']>;
  oomKilled: Maybe<OomKilled>;
  timedOutSeconds: Maybe<Scalars['Int']['output']>;
};

export type FreeInstanceHours = {
  __typename: 'FreeInstanceHours';
  included: Maybe<Scalars['Float']['output']>;
  used: Maybe<Scalars['Float']['output']>;
};

export type GeneratedBlueprint = {
  __typename: 'GeneratedBlueprint';
  filename: Maybe<Scalars['String']['output']>;
  manifest: Maybe<Scalars['String']['output']>;
};

export type GitClaim = {
  __typename: 'GitClaim';
  claimUrl: Maybe<Scalars['String']['output']>;
};

export type GitClaimCandidate = {
  __typename: 'GitClaimCandidate';
  accountLogin: Maybe<Scalars['String']['output']>;
  connected: Maybe<Scalars['Boolean']['output']>;
  installationId: Maybe<Scalars['Float']['output']>;
};

export type GitClaimSelection = {
  __typename: 'GitClaimSelection';
  candidates: Maybe<Array<Maybe<GitClaimCandidate>>>;
  expiresAt: Maybe<Scalars['String']['output']>;
  id: Maybe<Scalars['String']['output']>;
};

export type GitCommit = {
  __typename: 'GitCommit';
  createdAt: Maybe<Scalars['String']['output']>;
  id: Scalars['String']['output'];
  message: Scalars['String']['output'];
  shortId: Scalars['String']['output'];
  url: Scalars['String']['output'];
};

export type GitConnection = {
  __typename: 'GitConnection';
  accountLogin: Maybe<Scalars['String']['output']>;
  connected: Maybe<Scalars['Boolean']['output']>;
  createdAt: Maybe<Scalars['String']['output']>;
  installUrl: Maybe<Scalars['String']['output']>;
  installationId: Maybe<Scalars['Float']['output']>;
};

export type IpAllowListEntry = {
  __typename: 'IPAllowListEntry';
  cidrBlock: Scalars['String']['output'];
  description: Maybe<Scalars['String']['output']>;
};

export type IpAllowListEntryInput = {
  cidrBlock: Scalars['String']['input'];
  description?: InputMaybe<Scalars['String']['input']>;
};

/** The period's outbound bandwidth against the bandwidth the workspace plan includes, in GB as billed, 2^30 bytes (w6/m319); included is 0 where no plan applies. */
export type IncludedBandwidth = {
  __typename: 'IncludedBandwidth';
  included: Maybe<Scalars['Float']['output']>;
  used: Maybe<Scalars['Float']['output']>;
};

/** The workspace's verified custom domains now against the count its plan includes (w7/m429): 2 on Hobby, 15 on Pro, 25 on Scale; unlimited on Enterprise. Each domain above it is charged per domain-month, prorated, as the custom_domain_seconds line of estimatedCost; a domain is never refused for the count. */
export type IncludedCustomDomains = {
  __typename: 'IncludedCustomDomains';
  included: Scalars['Int']['output'];
  unlimited: Scalars['Boolean']['output'];
  used: Scalars['Int']['output'];
};

export type IndexSizeInfo = {
  __typename: 'IndexSizeInfo';
  name: Maybe<Scalars['String']['output']>;
  schema: Maybe<Scalars['String']['output']>;
  sizeBytes: Maybe<Scalars['Int']['output']>;
  sizePretty: Maybe<Scalars['String']['output']>;
  table: Maybe<Scalars['String']['output']>;
};

export type InstanceType = {
  __typename: 'InstanceType';
  available: Scalars['Boolean']['output'];
  cpu: Maybe<Scalars['String']['output']>;
  id: Maybe<Scalars['String']['output']>;
  memory: Maybe<Scalars['String']['output']>;
  monthlyUsd: Maybe<Scalars['String']['output']>;
  name: Maybe<Scalars['String']['output']>;
  planId: Scalars['String']['output'];
  unavailableReason: Scalars['String']['output'];
  usdPerMinute: Maybe<Scalars['String']['output']>;
};

export type InviteEmailError = {
  __typename: 'InviteEmailError';
  code: Scalars['String']['output'];
  email: Scalars['String']['output'];
  error: Scalars['String']['output'];
};

export type IsDeployableImageResult = {
  __typename: 'IsDeployableImageResult';
  deployable: Scalars['Boolean']['output'];
  failureCode: Maybe<UndeployableImageFailureCode>;
  failureReason: Maybe<Scalars['String']['output']>;
};

export type Job = {
  __typename: 'Job';
  createdAt: Maybe<Scalars['String']['output']>;
  finishedAt: Maybe<Scalars['String']['output']>;
  id: Maybe<Scalars['String']['output']>;
  planId: Maybe<Scalars['String']['output']>;
  reason: Maybe<Scalars['String']['output']>;
  serviceId: Maybe<Scalars['String']['output']>;
  startCommand: Maybe<Scalars['String']['output']>;
  startedAt: Maybe<Scalars['String']['output']>;
  status: Maybe<Scalars['String']['output']>;
};

export type JoinedWorkspace = {
  __typename: 'JoinedWorkspace';
  joined: Scalars['Boolean']['output'];
  role: Scalars['String']['output'];
  workspaceId: Scalars['String']['output'];
};

export type KeyValue = {
  __typename: 'KeyValue';
  blueprintId: Maybe<Scalars['String']['output']>;
  createdAt: Maybe<Scalars['String']['output']>;
  dashboardUrl: Maybe<Scalars['String']['output']>;
  dataCenter: DataCenter;
  environmentId: Maybe<Scalars['String']['output']>;
  externalAccessRestarts: Maybe<Scalars['Boolean']['output']>;
  externalCertificate: Maybe<Scalars['String']['output']>;
  externalCertificateReason: Maybe<Scalars['String']['output']>;
  externalHost: Maybe<Scalars['String']['output']>;
  externalUrlHost: Maybe<Scalars['String']['output']>;
  id: Maybe<Scalars['String']['output']>;
  inMemory: Maybe<Scalars['Boolean']['output']>;
  internalAuth: Maybe<Scalars['Boolean']['output']>;
  internalAuthOptional: Maybe<Scalars['Boolean']['output']>;
  ipAllowList: Maybe<Array<Maybe<Scalars['String']['output']>>>;
  ipAllowListEntries: Maybe<Array<Maybe<IpAllowListEntry>>>;
  maxmemoryPolicy: Maybe<Scalars['String']['output']>;
  name: Maybe<Scalars['String']['output']>;
  ownerId: Maybe<Scalars['String']['output']>;
  persistenceMode: Maybe<Scalars['String']['output']>;
  plan: Maybe<Scalars['String']['output']>;
  projectId: Maybe<Scalars['String']['output']>;
  public: Maybe<Scalars['Boolean']['output']>;
  region: Maybe<Scalars['String']['output']>;
  status: Maybe<Scalars['String']['output']>;
  statusReason: Maybe<Scalars['String']['output']>;
  statusReasonCode: Maybe<Scalars['String']['output']>;
  suspended: Maybe<Scalars['String']['output']>;
  updatedAt: Maybe<Scalars['String']['output']>;
  version: Maybe<Scalars['String']['output']>;
};

export type KeyValueConnectionInfo = {
  __typename: 'KeyValueConnectionInfo';
  cliCommand: Maybe<Scalars['String']['output']>;
  externalCertificate: Maybe<Scalars['String']['output']>;
  externalCertificateReason: Maybe<Scalars['String']['output']>;
  externalConnectionString: Maybe<Scalars['String']['output']>;
  internalConnectionString: Maybe<Scalars['String']['output']>;
};

export type KeyValueInstanceType = {
  __typename: 'KeyValueInstanceType';
  available: Scalars['Boolean']['output'];
  connectionLimit: Scalars['Int']['output'];
  cpu: Maybe<Scalars['String']['output']>;
  id: Maybe<Scalars['String']['output']>;
  memory: Maybe<Scalars['String']['output']>;
  monthlyUsd: Maybe<Scalars['String']['output']>;
  name: Maybe<Scalars['String']['output']>;
  storageGB: Maybe<Scalars['Int']['output']>;
  unavailableReason: Scalars['String']['output'];
};

export type KeyValueLogEntry = {
  __typename: 'KeyValueLogEntry';
  instance: Maybe<Scalars['String']['output']>;
  message: Maybe<Scalars['String']['output']>;
  timestamp: Maybe<Scalars['String']['output']>;
  type: Maybe<Scalars['String']['output']>;
};

export type LinkServicesToBuildSourceResult = {
  __typename: 'LinkServicesToBuildSourceResult';
  build: Maybe<Build>;
  services: Array<LinkedBuildSourceService>;
};

export type LinkedBuildSourceService = {
  __typename: 'LinkedBuildSourceService';
  deployId: Maybe<Scalars['String']['output']>;
  deploySkippedReason: Maybe<Scalars['String']['output']>;
  error: Maybe<Scalars['String']['output']>;
  serviceId: Scalars['String']['output'];
  status: Scalars['String']['output'];
};

export type LogEntry = {
  __typename: 'LogEntry';
  build: Maybe<Scalars['String']['output']>;
  host: Maybe<Scalars['String']['output']>;
  id: Maybe<Scalars['String']['output']>;
  instance: Maybe<Scalars['String']['output']>;
  level: Maybe<Scalars['String']['output']>;
  message: Maybe<Scalars['String']['output']>;
  method: Maybe<Scalars['String']['output']>;
  path: Maybe<Scalars['String']['output']>;
  requestId: Maybe<Scalars['String']['output']>;
  resource: Maybe<Scalars['String']['output']>;
  sandbox: Maybe<Scalars['String']['output']>;
  statusCode: Maybe<Scalars['String']['output']>;
  timestamp: Maybe<Scalars['String']['output']>;
  type: Maybe<Scalars['String']['output']>;
};

export type LogList = {
  __typename: 'LogList';
  hasMore: Scalars['Boolean']['output'];
  logs: Array<Maybe<LogEntry>>;
  nextEndTime: Scalars['String']['output'];
  nextStartTime: Scalars['String']['output'];
  resources: Maybe<Array<LogResource>>;
};

export type LogResource = {
  __typename: 'LogResource';
  environmentId: Maybe<Scalars['String']['output']>;
  id: Scalars['String']['output'];
  name: Scalars['String']['output'];
  type: Scalars['String']['output'];
};

export type LogRetention = {
  __typename: 'LogRetention';
  days: Scalars['Int']['output'];
  plan: Scalars['String']['output'];
  upgradeDays: Maybe<Scalars['Int']['output']>;
  upgradePlan: Maybe<Scalars['String']['output']>;
  visibleFrom: Maybe<Scalars['String']['output']>;
};

export type LogStreamEligibility = {
  __typename: 'LogStreamEligibility';
  canDrop: Scalars['Boolean']['output'];
  canRedirect: Scalars['Boolean']['output'];
  ownerId: Maybe<Scalars['String']['output']>;
  plan: Maybe<Scalars['String']['output']>;
};

export type LogStreamOverride = {
  __typename: 'LogStreamOverride';
  endpoint: Maybe<Scalars['String']['output']>;
  hasToken: Scalars['Boolean']['output'];
  resource: LogStreamResource;
  resourceId: Maybe<Scalars['String']['output']>;
  setting: Maybe<Scalars['String']['output']>;
};

export type LogStreamResource = {
  __typename: 'LogStreamResource';
  id: Scalars['String']['output'];
  name: Scalars['String']['output'];
  subtype: Maybe<Scalars['String']['output']>;
  type: Scalars['String']['output'];
};

export type LogStreamSettings = {
  __typename: 'LogStreamSettings';
  endpoint: Maybe<Scalars['String']['output']>;
  hasToken: Scalars['Boolean']['output'];
  overrides: Array<LogStreamOverride>;
  ownerId: Maybe<Scalars['String']['output']>;
  preview: Maybe<Scalars['String']['output']>;
};

export enum LogThemeSetting {
  AlwaysDark = 'ALWAYS_DARK',
  AlwaysLight = 'ALWAYS_LIGHT',
  MatchApp = 'MATCH_APP'
}

export type LoginMethodStatus = {
  __typename: 'LoginMethodStatus';
  method: Scalars['String']['output'];
  signedIn: Scalars['Boolean']['output'];
};

/** A login requirement a workspace or an organization can turn on: two-factor authentication, or signing in with Google. */
export enum LoginRequirement {
  GoogleLogin = 'GOOGLE_LOGIN',
  TwoFactor = 'TWO_FACTOR'
}

/** Who turning a login requirement on would block, decided by the enforcement gate's own checks: members who would lose access or whose keys would stop working, and API keys no member created. Empty lists mean nobody would be blocked. */
export type LoginRequirementImpact = {
  __typename: 'LoginRequirementImpact';
  members: Array<LoginRequirementImpactMember>;
  unattributedApiKeys: Array<LoginRequirementImpactApiKey>;
};

export type LoginRequirementImpactApiKey = {
  __typename: 'LoginRequirementImpactApiKey';
  id: Scalars['String']['output'];
  name: Scalars['String']['output'];
  workspaceName: Scalars['String']['output'];
};

export type LoginRequirementImpactMember = {
  __typename: 'LoginRequirementImpactMember';
  apiKeys: Array<LoginRequirementImpactApiKey>;
  /** The uploaded avatar image, or null when there is none (the client then shows the default). */
  avatarDownload: Maybe<PresignedDownload>;
  email: Scalars['String']['output'];
  losesAccess: Scalars['Boolean']['output'];
  name: Scalars['String']['output'];
  sshKeys: Array<LoginRequirementImpactSshKey>;
  userId: Scalars['String']['output'];
};

export type LoginRequirementImpactSshKey = {
  __typename: 'LoginRequirementImpactSshKey';
  fingerprint: Scalars['String']['output'];
  id: Scalars['String']['output'];
  name: Scalars['String']['output'];
};

/** A way to sign in, as Render's enforcedLoginCheck takes it. SAML is not offered on bex. */
export enum LoginType {
  Google = 'GOOGLE',
  Password = 'PASSWORD',
  Saml = 'SAML'
}

export type MaintenanceMode = {
  __typename: 'MaintenanceMode';
  enabled: Scalars['Boolean']['output'];
  uri: Scalars['String']['output'];
};

export type MaintenanceModeInput = {
  enabled: Scalars['Boolean']['input'];
  uri?: InputMaybe<Scalars['String']['input']>;
};

export type MeterEstimate = {
  __typename: 'MeterEstimate';
  costUsd: Maybe<Scalars['String']['output']>;
  kind: Maybe<Scalars['String']['output']>;
  resourceKind: Maybe<Scalars['String']['output']>;
  tier: Maybe<Scalars['String']['output']>;
};

export type MetricLabel = {
  __typename: 'MetricLabel';
  field: Maybe<Scalars['String']['output']>;
  value: Maybe<Scalars['String']['output']>;
};

export type MetricResultParameters = {
  __typename: 'MetricResultParameters';
  quantile: Maybe<Scalars['Float']['output']>;
};

export type MetricSeries = {
  __typename: 'MetricSeries';
  labels: Maybe<Array<Maybe<MetricLabel>>>;
  parameters: Maybe<MetricResultParameters>;
  unit: Maybe<Scalars['String']['output']>;
  values: Maybe<Array<Maybe<MetricValue>>>;
};

export type MetricValue = {
  __typename: 'MetricValue';
  time: Maybe<Scalars['String']['output']>;
  value: Maybe<Scalars['Float']['output']>;
};

export type MetricsFilterInput = {
  field: Scalars['String']['input'];
  values: Array<Scalars['String']['input']>;
};

export type MetricsFilterValues = {
  __typename: 'MetricsFilterValues';
  field: Maybe<Scalars['String']['output']>;
  values: Maybe<Array<Maybe<Scalars['String']['output']>>>;
};

export type MetricsFiltersQueryInput = {
  end?: InputMaybe<Scalars['String']['input']>;
  filters: Array<MetricsFilterInput>;
  outputFilters: Array<Scalars['String']['input']>;
  ownerId?: InputMaybe<Scalars['String']['input']>;
  start?: InputMaybe<Scalars['String']['input']>;
  type?: InputMaybe<Scalars['String']['input']>;
};

export type MetricsFiltersResult = {
  __typename: 'MetricsFiltersResult';
  values: Maybe<Array<Maybe<MetricsFilterValues>>>;
};

export type MetricsParameterInput = {
  quantile?: InputMaybe<Scalars['Float']['input']>;
};

export type MetricsPathFilterSuggestions = {
  __typename: 'MetricsPathFilterSuggestions';
  paths: Maybe<Array<Maybe<Scalars['String']['output']>>>;
};

export type MetricsPathFilterSuggestionsInput = {
  paths?: InputMaybe<Array<InputMaybe<Scalars['String']['input']>>>;
  serviceIDs: Array<Scalars['String']['input']>;
};

export type MetricsQueryInput = {
  aggregateAllMethod?: InputMaybe<Scalars['String']['input']>;
  /** RESOURCE, STATUS_CODE, METHOD or HOST. Without RESOURCE, a PROJECT or ENVIRONMENT read adds each status code, method or host up across its resources. */
  aggregateBy?: InputMaybe<Array<InputMaybe<Scalars['String']['input']>>>;
  /** How a resource's instances combine: NONE (one series per instance), MIN, AVG, MAX or SUM; QUANTILE for HTTP_LATENCY. */
  aggregationMethod?: InputMaybe<Scalars['String']['input']>;
  end?: InputMaybe<Scalars['String']['input']>;
  filterDocument?: InputMaybe<Scalars['JSONObject']['input']>;
  /** RESOURCE, or PROJECT or ENVIRONMENT with REGION and RESOURCE_TYPE (server, cron_job, postgres, redis) narrowing them; STATUS_CODE, HOST, PATH and INSTANCE narrow the series. */
  filters: Array<MetricsFilterInput>;
  name: Scalars['String']['input'];
  parameters?: InputMaybe<Array<InputMaybe<MetricsParameterInput>>>;
  percentage?: InputMaybe<Scalars['Boolean']['input']>;
  /** Step in seconds; default 60. BANDWIDTH (bex) reads a step below 60 at 60, its finest bucket, and refuses a window shorter than 60 seconds. */
  resolution?: InputMaybe<Scalars['Int']['input']>;
  start?: InputMaybe<Scalars['String']['input']>;
};

export type MetricsResult = {
  __typename: 'MetricsResult';
  series: Array<MetricSeries>;
};

export type MetricsRetention = {
  __typename: 'MetricsRetention';
  days: Scalars['Int']['output'];
  plan: Scalars['String']['output'];
  upgrades: Array<MetricsRetentionUpgrade>;
};

export type MetricsRetentionUpgrade = {
  __typename: 'MetricsRetentionUpgrade';
  days: Scalars['Int']['output'];
  plan: Scalars['String']['output'];
};

export type MonthToDateBandwidth = {
  __typename: 'MonthToDateBandwidth';
  degradedSources: Maybe<Array<Maybe<Scalars['String']['output']>>>;
  egressBandwidthMB: Maybe<Scalars['Float']['output']>;
  httpEgressBandwidthMB: Maybe<Scalars['Float']['output']>;
  natEgressBandwidthMB: Maybe<Scalars['Float']['output']>;
  privateLinkEgressBandwidthMB: Maybe<Scalars['Float']['output']>;
  websocketEgressBandwidthMB: Maybe<Scalars['Float']['output']>;
};

export type Mutation = {
  __typename: 'Mutation';
  acceptOrganizationInvite: Maybe<AcceptedOrganizationInvite>;
  acceptWorkspaceInvite: Maybe<AcceptedWorkspaceInvite>;
  acknowledgeDatabaseUpgrade: Maybe<Database>;
  addCustomDomain: Maybe<CustomDomain>;
  addDisk: Maybe<Disk>;
  approveBlueprint: Maybe<BlueprintApprovedSync>;
  archiveAgentSession: Maybe<AgentSession>;
  attachAgentSession: Maybe<AgentSession>;
  /** Build a repository environment now (admins only). A queued build is replaced; a running one finishes first. At most 12 builds start per repository in 24 hours. */
  buildAgentRepoEnvironment: AgentRepoEnvironmentBuild;
  cancelAgentSession: Maybe<AgentSession>;
  cancelCronJobRun: Maybe<CronRun>;
  cancelDeploy: Maybe<Deploy>;
  cancelJob: Maybe<Job>;
  cancelWorkspaceCreation: Maybe<Scalars['Boolean']['output']>;
  changeOrganizationMemberRole: Maybe<OrganizationMember>;
  changeWorkspaceMemberRole: Maybe<WorkspaceMember>;
  changeWorkspacePlan: Maybe<Workspace>;
  claimGit: Maybe<GitClaim>;
  cloneEnvGroup: Maybe<EnvGroup>;
  connectGit: Maybe<GitConnection>;
  /** Add an automation owned by the caller. */
  createAgentAutomation: AgentAutomation;
  createAgentSession: Maybe<AgentSession>;
  createAgentSessionShellSession: Maybe<AgentSessionShellSession>;
  /** Add a workspace skill (admins only). */
  createAgentSkill: AgentSkill;
  createApiKey: Maybe<ApiKey>;
  createBillingCheckoutSession: Maybe<BillingHostedSession>;
  createBillingPortalSession: Maybe<BillingHostedSession>;
  createBlueprint: Maybe<Blueprint>;
  createBuildSource: Maybe<BuildSource>;
  createDatabase: Maybe<Database>;
  /** Add a login that becomes the database's default credential; read its password from databaseConnectionInfo. */
  createDatabaseCredential: Maybe<Array<Maybe<DatabaseCredential>>>;
  createDatabaseExport: Maybe<DatabaseExport>;
  createDatabaseUser: Maybe<DatabaseUserWithPassword>;
  createEnvGroup: Maybe<EnvGroup>;
  createEnvironment: Maybe<Environment>;
  createJob: Maybe<Job>;
  createKeyValue: Maybe<KeyValue>;
  createObjectAccessKey: Maybe<CreatedObjectAccessKey>;
  /** Create a workspace in an organization (Owner only): it takes the org's plan, with no plan fee or payment step. privacy is public or invite_only (the default). */
  createOrganizationWorkspace: Maybe<Workspace>;
  createOtelIntegration: Maybe<OtelIntegration>;
  createPlannedBlueprint: Maybe<BlueprintPlanResult>;
  createProject: Maybe<Project>;
  createRegistryCredential: Maybe<RegistryCredential>;
  createRouterKey: Maybe<Scalars['Boolean']['output']>;
  createSSHKey: Maybe<SshKey>;
  createSandbox: Maybe<Sandbox>;
  createSandboxGroup: Maybe<SandboxGroup>;
  createSandboxGroupCredential: Maybe<SandboxGroupCredential>;
  createSandboxSnapshot: Maybe<SandboxSnapshot>;
  createSavedSearch: Maybe<SavedSearch>;
  createService: Maybe<Service>;
  createShellSession: Maybe<ShellSession>;
  createWebhookEndpoint: Maybe<WebhookEndpoint>;
  createWorkspace: Maybe<Workspace>;
  deleteAccount: Maybe<AccountDeletion>;
  /** Deletes your own upload that no turn has attached yet. */
  deleteAgentAttachment: Maybe<Scalars['Boolean']['output']>;
  /** Delete an automation and its run history (its creator or a workspace admin). */
  deleteAgentAutomation: Maybe<Scalars['Boolean']['output']>;
  /** Delete a repository's environment (admins only). */
  deleteAgentRepoEnvironment: Maybe<Scalars['Boolean']['output']>;
  /** Delete a workspace agent secret (admins only). */
  deleteAgentSecret: Maybe<Scalars['Boolean']['output']>;
  deleteAgentSession: Maybe<Scalars['Boolean']['output']>;
  /** Delete a workspace skill (admins only). */
  deleteAgentSkill: Maybe<Scalars['Boolean']['output']>;
  /** Reset an account's or a workspace's avatar to its default. */
  deleteAvatar: Scalars['Boolean']['output'];
  deleteBuildSource: Maybe<Scalars['Boolean']['output']>;
  deleteCustomDomain: Maybe<Scalars['Boolean']['output']>;
  deleteDatabase: Maybe<Scalars['Boolean']['output']>;
  /** Delete a credential other than the default. The original owner is never dropped: its login is revoked and it keeps owning the database's objects. */
  deleteDatabaseCredential: Maybe<Array<Maybe<DatabaseCredential>>>;
  /** Request revocation of an additional login role. true means the request was accepted; the role is retired (NOLOGIN, NULL password) on the next reconcile, keeping its grants and owned objects. */
  deleteDatabaseUser: Maybe<Scalars['Boolean']['output']>;
  deleteDisk: Maybe<Scalars['Boolean']['output']>;
  deleteEnvGroup: Maybe<Scalars['Boolean']['output']>;
  deleteEnvGroupSecretFile: Maybe<Scalars['Boolean']['output']>;
  deleteEnvGroupVar: Maybe<Scalars['Boolean']['output']>;
  deleteEnvVar: Maybe<Scalars['Boolean']['output']>;
  deleteEnvironment: Maybe<Scalars['String']['output']>;
  deleteKeyValue: Maybe<Scalars['Boolean']['output']>;
  deleteLogStreamSetting: Maybe<Scalars['Boolean']['output']>;
  deleteOtelIntegration: Maybe<Scalars['Boolean']['output']>;
  deleteProject: Maybe<Scalars['String']['output']>;
  /** Removes a pending message so it never runs. */
  deleteQueuedAgentSessionMessage: Maybe<Scalars['Boolean']['output']>;
  deleteRegistryCredential: Maybe<Scalars['Boolean']['output']>;
  deleteRouterKey: Maybe<Scalars['Boolean']['output']>;
  deleteSSHKey: Scalars['Boolean']['output'];
  deleteSandboxGroup: Scalars['Boolean']['output'];
  deleteSandboxGroupCredential: Scalars['Boolean']['output'];
  deleteSandboxImage: Scalars['Boolean']['output'];
  deleteSandboxSnapshot: Scalars['Boolean']['output'];
  deleteSavedSearch: Maybe<Scalars['String']['output']>;
  deleteSecretFile: Maybe<Scalars['Boolean']['output']>;
  deleteService: Maybe<Scalars['Boolean']['output']>;
  deleteWebhookEndpoint: Maybe<Scalars['Boolean']['output']>;
  deleteWorkspace: Maybe<Scalars['String']['output']>;
  deployPostgresAdminApp: Maybe<Service>;
  disableAutoscaling: Maybe<Scalars['Boolean']['output']>;
  disconnectBlueprint: Maybe<Scalars['Boolean']['output']>;
  disconnectGit: Maybe<Scalars['Boolean']['output']>;
  duplicateSavedSearch: Maybe<SavedSearch>;
  /** Replaces a pending message's prompt; the turn then runs as you. */
  editQueuedAgentSessionMessage: AgentSessionQueuedMessage;
  enableKeyValueInternalAuth: Maybe<KeyValue>;
  executeDatabaseQuery: Maybe<DatabaseQueryResult>;
  exposeSandboxPort: SandboxExposedPort;
  failoverDatabase: Maybe<Scalars['Boolean']['output']>;
  finalizeWorkspaceCreation: Maybe<Workspace>;
  hideSandboxPort: Scalars['Boolean']['output'];
  importSandboxImage: Maybe<SandboxImage>;
  /** Stop turn: ends only the running turn. The session settles as completed with the turn interrupted and stays steerable; queued messages keep their place. Cancel, which ends the session, is unchanged. */
  interruptAgentSession: Maybe<AgentSession>;
  inviteOrganizationMember: Maybe<OrganizationInvite>;
  inviteOrganizationMembers: OrganizationInviteResult;
  inviteWorkspaceMember: Maybe<WorkspaceInvite>;
  inviteWorkspaceMembers: WorkspaceInviteResult;
  joinWorkspace: Maybe<JoinedWorkspace>;
  joinWorkspaceAsAdmin: Maybe<JoinedWorkspace>;
  leaveWorkspace: Maybe<Scalars['Boolean']['output']>;
  linkBuildSource: Maybe<Service>;
  linkEnvGroup: Maybe<EnvGroupLinkResult>;
  linkServicesToBuildSource: LinkServicesToBuildSourceResult;
  markPushNotificationRead: Scalars['Boolean']['output'];
  moveEnvGroup: Maybe<EnvGroup>;
  moveEnvironmentResources: Maybe<Environment>;
  /** Moves a pending message to a place in the queue (1 runs next; past the end is last) and returns the queue. Send now is interruptAgentSession, then a move to 1. */
  moveQueuedAgentSessionMessage: Array<AgentSessionQueuedMessage>;
  patchEnvGroupEnvironment: Maybe<EnvGroupEnvironmentPatchResult>;
  patchServiceEnvironment: EnvironmentPatchResult;
  /** Stop an automation firing. */
  pauseAgentAutomation: AgentAutomation;
  planBlueprintSync: Maybe<BlueprintPlanResult>;
  prepareWorkspaceCreation: Maybe<WorkspaceCreationAttempt>;
  /** Create an organization API key with read-only access to the audit logs of the organization and all of its workspaces (Org Owners). token, the key's bearer form, is shown only here. */
  provisionOrganizationAuditLogToken: ProvisionedOrganizationApiToken;
  purgeServiceCache: Maybe<Service>;
  recoverDatabase: Maybe<Database>;
  regenerateDeployHook: Maybe<DeployHook>;
  registerNotificationDeviceSubscription: Maybe<NotificationDeviceSubscription>;
  registerNotificationWebPushSubscription: Maybe<NotificationWebPushSubscription>;
  removeOrganizationMember: Maybe<Scalars['Boolean']['output']>;
  removeSlackAuth: Scalars['Boolean']['output'];
  removeWorkspaceMember: Maybe<Scalars['String']['output']>;
  renameDatabase: Maybe<Database>;
  renameEnvGroup: Maybe<EnvGroup>;
  renameEnvironment: Maybe<Environment>;
  renameKeyValue: Maybe<KeyValue>;
  renameOrganization: Maybe<Organization>;
  renameProject: Maybe<Project>;
  renameWorkspace: Maybe<Workspace>;
  resendWebhookDelivery: Maybe<WebhookDelivery>;
  resendWorkspaceInvite: Maybe<WorkspaceInvite>;
  restartDatabase: Maybe<Database>;
  restartServer: Maybe<Deploy>;
  restoreDiskSnapshot: Maybe<Disk>;
  restoreSandboxGroupCredential: Maybe<SandboxGroupCredential>;
  /** Re-enable an automation. */
  resumeAgentAutomation: AgentAutomation;
  resumeAgentSession: Maybe<AgentSession>;
  resumeDatabase: Maybe<Database>;
  resumeKeyValue: Maybe<KeyValue>;
  resumeService: Maybe<Service>;
  revokeApiKey: Maybe<Scalars['Boolean']['output']>;
  revokeNotificationDeviceSubscriptions: Maybe<Scalars['Int']['output']>;
  revokeObjectAccessKey: Scalars['Boolean']['output'];
  /** Revoke one of an organization's API keys (Org Owners); it stops at once. */
  revokeOrganizationAPIToken: Maybe<Scalars['Boolean']['output']>;
  revokeOrganizationInvite: Maybe<Scalars['Boolean']['output']>;
  revokeWorkspaceInvite: Maybe<Scalars['String']['output']>;
  rollbackService: Maybe<Deploy>;
  /** Fire an automation now, as a normal run. */
  runAgentAutomation: AgentAutomationRun;
  runCronJob: Maybe<CronRun>;
  scaleService: Maybe<Service>;
  selectGitClaim: Maybe<GitConnection>;
  /** Email a reminder to enable two-factor authentication to each member of a workspace that requires it who has not (admin only, once per workspace per UTC day). Returns how many reminders were sent. */
  sendWorkspaceTwoFactorReminders: Scalars['Int']['output'];
  /** Create or replace a repository's environment (admins only). */
  setAgentRepoEnvironment: AgentRepoEnvironment;
  /** Create, rotate or rescope a workspace agent secret (admins only). The value is write-only; omit it to change only the scope of an existing secret. A new secret without a scope is workspace-wide. */
  setAgentSecret: AgentSecret;
  /** Replaces all of a session's tags; [] clears them. Refused on an archived session. */
  setAgentSessionTags: Maybe<AgentSession>;
  setAutoDeploy: Maybe<Service>;
  setAutoDeployTrigger: Maybe<Service>;
  setAutoscaling: Maybe<Autoscaling>;
  setBranch: Maybe<Service>;
  setBuildCommand: Maybe<Service>;
  setBuildFilter: Maybe<Service>;
  setCacheProfile: Maybe<Service>;
  setDatabaseIpAllowList: Maybe<Database>;
  setDatabasePublic: Maybe<Database>;
  setDatabaseReadReplicas: Maybe<Database>;
  setDefaultSandboxGroup: Maybe<SandboxGroup>;
  setDisplayName: Maybe<Service>;
  setDockerContext: Maybe<Service>;
  setDockerfilePath: Maybe<Service>;
  setEnvGroupSecretFile: Maybe<Scalars['Boolean']['output']>;
  setEnvGroupVar: Maybe<Scalars['Boolean']['output']>;
  setEnvGroupVars: Maybe<Scalars['Boolean']['output']>;
  setEnvVar: Maybe<Scalars['Boolean']['output']>;
  setEnvVars: Maybe<Scalars['Boolean']['output']>;
  setEnvironmentACL: Maybe<Environment>;
  setEnvironmentDatabases: Maybe<Environment>;
  setEnvironmentEnvGroups: Maybe<Environment>;
  setEnvironmentKeyValues: Maybe<Environment>;
  setEnvironmentServices: Maybe<Environment>;
  setHealthCheckPath: Maybe<Service>;
  setIdleTimeout: Maybe<Service>;
  setImage: Maybe<Service>;
  setKeyValueIpAllowList: Maybe<KeyValue>;
  /** Change the store's eviction policy. It applies to the running store within seconds, without a restart, so no connection drops and no key is lost to a restart. Accepted without a confirmation outside a protected environment; in one, pass the confirm phrase the refusal names. */
  setKeyValueMaxmemoryPolicy: Maybe<KeyValue>;
  /** Change the store's persistence mode. The change restarts the store, which is unavailable for up to a minute. A switch to or from off deletes every key in the restart; a switch between journal-snapshot and snapshot keeps the persisted data. Accepted without a confirmation outside a protected environment; in one, pass the confirm phrase the refusal names. */
  setKeyValuePersistenceMode: Maybe<KeyValue>;
  setKeyValuePublic: Maybe<KeyValue>;
  setMaintenanceMode: Maybe<Service>;
  setMaxShutdownDelay: Maybe<Service>;
  setNotificationsToSend: Maybe<Service>;
  setNotifyOnFail: Maybe<Service>;
  setObjectBucketPublic: Maybe<ObjectBucketPublic>;
  /** Require signing in with Google in every workspace of an organization, and on the org itself, or stop requiring it (Owner only; Render's ChangeOrgAllowedLoginMethodsEvent). Turning it on is refused while the acting Owner is not signed in with Google (WORKSPACE_GOOGLE_LOGIN_ADMIN_NOT_SIGNED_IN). */
  setOrganizationRequireGoogleLogin: Maybe<Organization>;
  /** Require two-factor authentication in every workspace of an organization, and on the org itself, or stop requiring it (Owner only; Render's ChangeOrg2FAEnforcementEvent). Turning it on is refused while the acting Owner has no second factor (WORKSPACE_2FA_ADMIN_NOT_ENROLLED). */
  setOrganizationRequireTwoFactor: Maybe<Organization>;
  setPipelineSpendLimit: Maybe<PipelineSettings>;
  setPort: Maybe<Service>;
  setPreDeployCommand: Maybe<Service>;
  setPreviewNotificationsEnabled: Maybe<Service>;
  setProjectDatabases: Maybe<Project>;
  setProjectKeyValues: Maybe<Project>;
  setProjectServices: Maybe<Project>;
  setPublishPath: Maybe<Service>;
  setRegistryCredential: Maybe<Service>;
  setRepo: Maybe<Service>;
  setRootDir: Maybe<Service>;
  setRuntime: Maybe<Service>;
  setSandboxGroupEnvironment: Maybe<SandboxGroup>;
  setSecretFile: Maybe<Scalars['Boolean']['output']>;
  setServiceIpAllowList: Maybe<Service>;
  setStartCommand: Maybe<Service>;
  setStaticHeaders: Maybe<Service>;
  setStaticRoutes: Maybe<Service>;
  setSubdomainPolicy: Maybe<Service>;
  setWebhookEndpointEnabled: Maybe<WebhookEndpoint>;
  setWorkspaceBillingEmail: Maybe<WorkspaceBillingEmail>;
  setWorkspaceBillingInfo: Maybe<WorkspaceBillingInfo>;
  setWorkspaceIPAllowList: Maybe<Workspace>;
  setWorkspaceOverlappingDeployPolicy: Maybe<Workspace>;
  /** Set an organization workspace's privacy, public or invite_only (workspace admins). */
  setWorkspacePrivacy: Maybe<Workspace>;
  setWorkspaceRequireGoogleLogin: Maybe<Workspace>;
  setWorkspaceRequireTwoFactor: Maybe<Workspace>;
  slackAuth: SlackAuthorization;
  steerAgentSession: Maybe<AgentSession>;
  stopSandboxExecution: Scalars['Boolean']['output'];
  suspendDatabase: Maybe<Database>;
  suspendKeyValue: Maybe<KeyValue>;
  suspendSandbox: Scalars['Boolean']['output'];
  suspendService: Maybe<Service>;
  syncBlueprint: Maybe<SyncBlueprintResult>;
  /** Make the calling workspace admin the automation's creator. */
  takeOverAgentAutomation: AgentAutomation;
  terminateSandbox: Scalars['Boolean']['output'];
  triggerBuild: Maybe<Build>;
  triggerDeploy: Maybe<Deploy>;
  unarchiveAgentSession: Maybe<AgentSession>;
  unlinkEnvGroup: Maybe<EnvGroupLinkResult>;
  unregisterNotificationDeviceSubscription: Maybe<Scalars['Boolean']['output']>;
  unregisterNotificationWebPushSubscription: Maybe<Scalars['Boolean']['output']>;
  /** Change an automation (its creator only). */
  updateAgentAutomation: AgentAutomation;
  updateAgentEnvironment: AgentEnvironment;
  /** Changes a session's settings after create, as Devin's session settings do: today its own gh binding (agentConfig.githubCli), which only a workspace admin changes. Refused on an archived session. */
  updateAgentSession: Maybe<AgentSession>;
  /** Change a workspace skill (admins only). */
  updateAgentSkill: AgentSkill;
  updateApiKeyPermissions: Maybe<ApiKey>;
  updateBlueprint: Maybe<Blueprint>;
  updateBuildSource: Maybe<BuildSource>;
  updateCronJob: Maybe<Service>;
  updateDatabaseConnectionPool: Maybe<Database>;
  updateDatabaseDatadogAPIKey: Maybe<Database>;
  updateDatabaseDiskAutoscaling: Maybe<Database>;
  updateDatabaseDiskSize: Maybe<Database>;
  updateDatabaseHighAvailability: Maybe<Database>;
  updateDatabasePasswordEncryption: Maybe<Database>;
  updateDatabasePlan: Maybe<Database>;
  updateDatabaseVersion: Maybe<Database>;
  updateDisk: Maybe<Disk>;
  updateEnvironment: Maybe<Environment>;
  /** Require two-factor authentication in every workspace of an organization, and on the org itself, or stop requiring it (Owner only; Render's ChangeOrg2FAEnforcementEvent). Turning it on is refused while the acting Owner has no second factor (WORKSPACE_2FA_ADMIN_NOT_ENROLLED). */
  updateIs2FARequiredForOrg: Maybe<Organization>;
  /** Change the store's instance plan. The change restarts the store, which is unavailable for a minute or two, and it changes what the workspace is billed. A store with persistenceMode off loses every key in the restart; journal-snapshot and snapshot stores keep their persisted data. A Free store is in memory (inMemory): its upgrade deletes its data and gives it a disk with journal-snapshot persistence. */
  updateKeyValuePlan: Maybe<KeyValue>;
  updateLogStream: Maybe<LogStreamSettings>;
  updateNotificationSettings: Maybe<NotificationSettings>;
  /** Set an organization's allowed login methods, pwd and google, or none for any method (Owner only; Render's ChangeOrgAllowedLoginMethodsEvent). A null list is none. Requiring methods the acting Owner is not signed in with is refused (WORKSPACE_GOOGLE_LOGIN_ADMIN_NOT_SIGNED_IN, WORKSPACE_LOGIN_METHOD_ADMIN_NOT_SIGNED_IN); saml-sso is not offered. */
  updateOrgAllowedLoginMethods: Maybe<Organization>;
  updateOtelIntegration: Maybe<OtelIntegration>;
  updateOwnerNotificationSettings: OwnerNotificationSettings;
  updatePushNotificationSettings: Maybe<PushNotificationSettings>;
  updateRegistryCredential: Maybe<RegistryCredential>;
  updateRegistryCredentialOnServices: Maybe<Scalars['Boolean']['output']>;
  updateRouterKey: Maybe<Scalars['Boolean']['output']>;
  updateSandboxGroup: Maybe<SandboxGroup>;
  updateSandboxGroupCredential: Maybe<SandboxGroupCredential>;
  updateSavedSearch: Maybe<SavedSearch>;
  updateServicePlan: Maybe<Service>;
  updateUserLogThemeSetting: Maybe<User>;
  updateUserThemeSetting: Maybe<User>;
  updateWebhookEndpoint: Maybe<WebhookEndpoint>;
  upgradeDatabase: Maybe<Database>;
  verifyCustomDomain: Maybe<CustomDomain>;
};


export type MutationAcceptOrganizationInviteArgs = {
  inviteId?: InputMaybe<Scalars['String']['input']>;
  token?: InputMaybe<Scalars['String']['input']>;
};


export type MutationAcceptWorkspaceInviteArgs = {
  inviteId?: InputMaybe<Scalars['String']['input']>;
  token?: InputMaybe<Scalars['String']['input']>;
};


export type MutationAcknowledgeDatabaseUpgradeArgs = {
  id: Scalars['String']['input'];
  runId: Scalars['String']['input'];
};


export type MutationAddCustomDomainArgs = {
  confirm?: InputMaybe<Scalars['String']['input']>;
  id: Scalars['String']['input'];
  name: Scalars['String']['input'];
};


export type MutationAddDiskArgs = {
  mountPath: Scalars['String']['input'];
  name: Scalars['String']['input'];
  serviceId: Scalars['String']['input'];
  sizeGB?: InputMaybe<Scalars['Int']['input']>;
};


export type MutationApproveBlueprintArgs = {
  id: Scalars['String']['input'];
  manualEnvVars?: InputMaybe<Array<InputMaybe<BlueprintManualEnvVarInput>>>;
  ownerId?: InputMaybe<Scalars['String']['input']>;
  syncId?: InputMaybe<Scalars['String']['input']>;
};


export type MutationArchiveAgentSessionArgs = {
  id: Scalars['String']['input'];
};


export type MutationAttachAgentSessionArgs = {
  action?: InputMaybe<Scalars['String']['input']>;
  id: Scalars['String']['input'];
};


export type MutationBuildAgentRepoEnvironmentArgs = {
  ownerId?: InputMaybe<Scalars['String']['input']>;
  repo: Scalars['String']['input'];
};


export type MutationCancelAgentSessionArgs = {
  id: Scalars['String']['input'];
};


export type MutationCancelCronJobRunArgs = {
  runId: Scalars['String']['input'];
  serviceId: Scalars['String']['input'];
};


export type MutationCancelDeployArgs = {
  deployId: Scalars['String']['input'];
  serviceId: Scalars['String']['input'];
};


export type MutationCancelJobArgs = {
  jobId: Scalars['String']['input'];
  serviceId: Scalars['String']['input'];
};


export type MutationCancelWorkspaceCreationArgs = {
  attemptId: Scalars['String']['input'];
};


export type MutationChangeOrganizationMemberRoleArgs = {
  organizationId: Scalars['String']['input'];
  role: Scalars['String']['input'];
  userId?: InputMaybe<Scalars['String']['input']>;
};


export type MutationChangeWorkspaceMemberRoleArgs = {
  role: Scalars['String']['input'];
  userId?: InputMaybe<Scalars['String']['input']>;
  workspaceId: Scalars['String']['input'];
};


export type MutationChangeWorkspacePlanArgs = {
  id: Scalars['String']['input'];
  plan: Scalars['String']['input'];
};


export type MutationClaimGitArgs = {
  chooser?: InputMaybe<Scalars['Boolean']['input']>;
  installationId?: InputMaybe<Scalars['Float']['input']>;
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type MutationCloneEnvGroupArgs = {
  environmentId?: InputMaybe<Scalars['String']['input']>;
  id: Scalars['String']['input'];
  name: Scalars['String']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type MutationConnectGitArgs = {
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type MutationCreateAgentAutomationArgs = {
  input: AgentAutomationInput;
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type MutationCreateAgentSessionArgs = {
  agentConfig: AgentSessionConfigInput;
  attachmentIds?: InputMaybe<Array<Scalars['String']['input']>>;
  branch?: InputMaybe<Scalars['String']['input']>;
  egressAllowlist?: InputMaybe<Array<Scalars['String']['input']>>;
  idempotencyKey?: InputMaybe<Scalars['String']['input']>;
  maxSpendUSD?: InputMaybe<Scalars['Float']['input']>;
  outputRequired?: InputMaybe<Scalars['Boolean']['input']>;
  outputSchema?: InputMaybe<Scalars['String']['input']>;
  ownerId?: InputMaybe<Scalars['String']['input']>;
  parentSessionId?: InputMaybe<Scalars['String']['input']>;
  repo: Scalars['String']['input'];
  secretNames?: InputMaybe<Array<Scalars['String']['input']>>;
  secrets?: InputMaybe<Array<AgentSessionSecretInput>>;
  skills?: InputMaybe<Array<AgentSessionSkillInput>>;
  tags?: InputMaybe<Array<Scalars['String']['input']>>;
  title?: InputMaybe<Scalars['String']['input']>;
};


export type MutationCreateAgentSessionShellSessionArgs = {
  id: Scalars['String']['input'];
};


export type MutationCreateAgentSkillArgs = {
  input: AgentSkillInput;
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type MutationCreateApiKeyArgs = {
  name: Scalars['String']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
  permissions?: InputMaybe<ApiKeyPermissionsInput>;
};


export type MutationCreateBillingCheckoutSessionArgs = {
  cancelUrl: Scalars['String']['input'];
  successUrl: Scalars['String']['input'];
  workspaceId: Scalars['String']['input'];
};


export type MutationCreateBillingPortalSessionArgs = {
  returnUrl: Scalars['String']['input'];
  workspaceId: Scalars['String']['input'];
};


export type MutationCreateBlueprintArgs = {
  branch?: InputMaybe<Scalars['String']['input']>;
  confirm?: InputMaybe<Scalars['String']['input']>;
  envVarValues?: InputMaybe<Array<InputMaybe<BlueprintEnvVarValueInput>>>;
  existingResources?: InputMaybe<Scalars['String']['input']>;
  name?: InputMaybe<Scalars['String']['input']>;
  ownerId?: InputMaybe<Scalars['String']['input']>;
  path?: InputMaybe<Scalars['String']['input']>;
  repo: Scalars['String']['input'];
  resourceSuffix?: InputMaybe<Scalars['String']['input']>;
};


export type MutationCreateBuildSourceArgs = {
  envGroupIds?: InputMaybe<Array<Scalars['String']['input']>>;
  envVars?: InputMaybe<Array<InputMaybe<EnvVarInput>>>;
  git?: InputMaybe<BuildSourceGitInput>;
  image?: InputMaybe<BuildSourceImageInput>;
  name: Scalars['String']['input'];
  ownerId: Scalars['String']['input'];
  projectId?: InputMaybe<Scalars['String']['input']>;
  secretFiles?: InputMaybe<Array<InputMaybe<SecretFileInput>>>;
  serviceIds?: InputMaybe<Array<Scalars['String']['input']>>;
};


export type MutationCreateDatabaseArgs = {
  connectionPool?: InputMaybe<Scalars['String']['input']>;
  databaseName?: InputMaybe<Scalars['String']['input']>;
  databaseUser?: InputMaybe<Scalars['String']['input']>;
  datadogAPIKey?: InputMaybe<Scalars['String']['input']>;
  datadogSite?: InputMaybe<Scalars['String']['input']>;
  diskSizeGB?: InputMaybe<Scalars['Int']['input']>;
  dryRun?: InputMaybe<Scalars['Boolean']['input']>;
  enableDiskAutoscaling?: InputMaybe<Scalars['Boolean']['input']>;
  enableHighAvailability?: InputMaybe<Scalars['Boolean']['input']>;
  environmentId?: InputMaybe<Scalars['String']['input']>;
  ipAllowList?: InputMaybe<Array<InputMaybe<Scalars['String']['input']>>>;
  ipAllowListEntries?: InputMaybe<Array<IpAllowListEntryInput>>;
  name: Scalars['String']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
  plan?: InputMaybe<Scalars['String']['input']>;
  public?: InputMaybe<Scalars['Boolean']['input']>;
  readReplicas?: InputMaybe<Array<DatabaseReadReplicaInput>>;
  region?: InputMaybe<Scalars['String']['input']>;
  version?: InputMaybe<Scalars['String']['input']>;
};


export type MutationCreateDatabaseCredentialArgs = {
  id: Scalars['String']['input'];
  username: Scalars['String']['input'];
};


export type MutationCreateDatabaseExportArgs = {
  id: Scalars['String']['input'];
};


export type MutationCreateDatabaseUserArgs = {
  confirm?: InputMaybe<Scalars['String']['input']>;
  id: Scalars['String']['input'];
  name: Scalars['String']['input'];
};


export type MutationCreateEnvGroupArgs = {
  envVars?: InputMaybe<Array<EnvGroupVarInput>>;
  environmentId?: InputMaybe<Scalars['String']['input']>;
  name: Scalars['String']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
  secretFiles?: InputMaybe<Array<EnvGroupSecretFileInput>>;
  serviceIds?: InputMaybe<Array<Scalars['String']['input']>>;
};


export type MutationCreateEnvironmentArgs = {
  ipAllowList?: InputMaybe<Array<IpAllowListEntryInput>>;
  name: Scalars['String']['input'];
  networkIsolationEnabled?: InputMaybe<Scalars['Boolean']['input']>;
  projectId: Scalars['String']['input'];
  protectedStatus?: InputMaybe<Scalars['String']['input']>;
};


export type MutationCreateJobArgs = {
  planId?: InputMaybe<Scalars['String']['input']>;
  serviceId: Scalars['String']['input'];
  startCommand: Scalars['String']['input'];
};


export type MutationCreateKeyValueArgs = {
  dryRun?: InputMaybe<Scalars['Boolean']['input']>;
  environmentId?: InputMaybe<Scalars['String']['input']>;
  ipAllowList?: InputMaybe<Array<InputMaybe<Scalars['String']['input']>>>;
  ipAllowListEntries?: InputMaybe<Array<IpAllowListEntryInput>>;
  maxmemoryPolicy?: InputMaybe<Scalars['String']['input']>;
  name: Scalars['String']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
  persistenceMode?: InputMaybe<Scalars['String']['input']>;
  plan?: InputMaybe<Scalars['String']['input']>;
  public?: InputMaybe<Scalars['Boolean']['input']>;
  region?: InputMaybe<Scalars['String']['input']>;
  storageGB?: InputMaybe<Scalars['Int']['input']>;
};


export type MutationCreateObjectAccessKeyArgs = {
  expiresInSeconds?: InputMaybe<Scalars['Int']['input']>;
  name: Scalars['String']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
  permission: Scalars['String']['input'];
};


export type MutationCreateOrganizationWorkspaceArgs = {
  name: Scalars['String']['input'];
  organizationId: Scalars['String']['input'];
  privacy?: InputMaybe<Scalars['String']['input']>;
};


export type MutationCreateOtelIntegrationArgs = {
  ownerId?: InputMaybe<Scalars['String']['input']>;
  provider?: InputMaybe<Scalars['String']['input']>;
  token?: InputMaybe<Scalars['String']['input']>;
  url?: InputMaybe<Scalars['String']['input']>;
};


export type MutationCreatePlannedBlueprintArgs = {
  autoSync?: InputMaybe<Scalars['Boolean']['input']>;
  branch?: InputMaybe<Scalars['String']['input']>;
  existingResources?: InputMaybe<Scalars['String']['input']>;
  name: Scalars['String']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
  path?: InputMaybe<Scalars['String']['input']>;
  repo: Scalars['String']['input'];
};


export type MutationCreateProjectArgs = {
  environments?: InputMaybe<Array<ProjectEnvironmentInput>>;
  name: Scalars['String']['input'];
  ownerId: Scalars['String']['input'];
};


export type MutationCreateRegistryCredentialArgs = {
  authToken: Scalars['String']['input'];
  expiresAt?: InputMaybe<Scalars['String']['input']>;
  host?: InputMaybe<Scalars['String']['input']>;
  name?: InputMaybe<Scalars['String']['input']>;
  ownerId?: InputMaybe<Scalars['String']['input']>;
  registry?: InputMaybe<Scalars['String']['input']>;
  username: Scalars['String']['input'];
};


export type MutationCreateRouterKeyArgs = {
  name: Scalars['String']['input'];
  ownerId: Scalars['String']['input'];
};


export type MutationCreateSshKeyArgs = {
  name: Scalars['String']['input'];
  publicKey: Scalars['String']['input'];
};


export type MutationCreateSandboxArgs = {
  buildId?: InputMaybe<Scalars['String']['input']>;
  buildName?: InputMaybe<Scalars['String']['input']>;
  env?: InputMaybe<Array<EnvVarInput>>;
  exposedPorts?: InputMaybe<Array<SandboxPortInput>>;
  idleTimeoutSeconds?: InputMaybe<Scalars['Int']['input']>;
  name?: InputMaybe<Scalars['String']['input']>;
  networkPolicy?: InputMaybe<SandboxNetworkPolicyInput>;
  ownerId?: InputMaybe<Scalars['String']['input']>;
  plan?: InputMaybe<Scalars['String']['input']>;
  region?: InputMaybe<Scalars['String']['input']>;
  sandboxGroupId?: InputMaybe<Scalars['String']['input']>;
  snapshotId?: InputMaybe<Scalars['String']['input']>;
  snapshotName?: InputMaybe<Scalars['String']['input']>;
  template?: InputMaybe<Scalars['String']['input']>;
  timeoutSeconds?: InputMaybe<Scalars['Int']['input']>;
};


export type MutationCreateSandboxGroupArgs = {
  environmentId?: InputMaybe<Scalars['String']['input']>;
  name: Scalars['String']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
  region?: InputMaybe<Scalars['String']['input']>;
};


export type MutationCreateSandboxGroupCredentialArgs = {
  input: CreateSandboxGroupCredentialInput;
  ownerId?: InputMaybe<Scalars['String']['input']>;
  sandboxGroupId: Scalars['String']['input'];
};


export type MutationCreateSandboxSnapshotArgs = {
  expiresAt?: InputMaybe<Scalars['String']['input']>;
  kind?: InputMaybe<Scalars['String']['input']>;
  name?: InputMaybe<Scalars['String']['input']>;
  ownerId?: InputMaybe<Scalars['String']['input']>;
  sandboxId: Scalars['String']['input'];
  ttlSeconds?: InputMaybe<Scalars['Int']['input']>;
};


export type MutationCreateSavedSearchArgs = {
  filters?: InputMaybe<Scalars['JSONObject']['input']>;
  name: Scalars['String']['input'];
  projectId: Scalars['String']['input'];
  type: SavedSearchType;
};


export type MutationCreateServiceArgs = {
  autoDeploy?: InputMaybe<Scalars['Boolean']['input']>;
  autoDeployTrigger?: InputMaybe<Scalars['String']['input']>;
  branch?: InputMaybe<Scalars['String']['input']>;
  buildCommand?: InputMaybe<Scalars['String']['input']>;
  buildFilter?: InputMaybe<BuildFilterInput>;
  buildSourceId?: InputMaybe<Scalars['String']['input']>;
  builder?: InputMaybe<Scalars['String']['input']>;
  command?: InputMaybe<Scalars['String']['input']>;
  disk?: InputMaybe<ServiceDiskInput>;
  dockerCommand?: InputMaybe<Scalars['String']['input']>;
  dockerContext?: InputMaybe<Scalars['String']['input']>;
  dockerfilePath?: InputMaybe<Scalars['String']['input']>;
  dryRun?: InputMaybe<Scalars['Boolean']['input']>;
  envGroups?: InputMaybe<Array<Scalars['String']['input']>>;
  envVars?: InputMaybe<Array<InputMaybe<EnvVarInput>>>;
  environmentId?: InputMaybe<Scalars['String']['input']>;
  headers?: InputMaybe<Array<InputMaybe<StaticHeaderInput>>>;
  healthCheckPath?: InputMaybe<Scalars['String']['input']>;
  image?: InputMaybe<Scalars['String']['input']>;
  ipAllowList?: InputMaybe<Array<InputMaybe<Scalars['String']['input']>>>;
  ipAllowListEntries?: InputMaybe<Array<IpAllowListEntryInput>>;
  maintenanceMode?: InputMaybe<MaintenanceModeInput>;
  maxShutdownDelaySeconds?: InputMaybe<Scalars['Int']['input']>;
  name: Scalars['String']['input'];
  notifyOnFail?: InputMaybe<Scalars['String']['input']>;
  ownerId?: InputMaybe<Scalars['String']['input']>;
  plan?: InputMaybe<Scalars['String']['input']>;
  port?: InputMaybe<Scalars['Int']['input']>;
  preDeployCommand?: InputMaybe<Scalars['String']['input']>;
  publishPath?: InputMaybe<Scalars['String']['input']>;
  region?: InputMaybe<Scalars['String']['input']>;
  registryCredentialId?: InputMaybe<Scalars['String']['input']>;
  replicas?: InputMaybe<Scalars['Int']['input']>;
  repo?: InputMaybe<Scalars['String']['input']>;
  rootDir?: InputMaybe<Scalars['String']['input']>;
  routes?: InputMaybe<Array<InputMaybe<StaticRouteInput>>>;
  runtime?: InputMaybe<Scalars['String']['input']>;
  schedule?: InputMaybe<Scalars['String']['input']>;
  secretFiles?: InputMaybe<Array<InputMaybe<SecretFileInput>>>;
  startCommand?: InputMaybe<Scalars['String']['input']>;
  type?: InputMaybe<Scalars['String']['input']>;
};


export type MutationCreateShellSessionArgs = {
  id: Scalars['String']['input'];
  instanceId?: InputMaybe<Scalars['String']['input']>;
};


export type MutationCreateWebhookEndpointArgs = {
  enabled?: InputMaybe<Scalars['Boolean']['input']>;
  eventTypes: Array<InputMaybe<Scalars['String']['input']>>;
  name?: InputMaybe<Scalars['String']['input']>;
  ownerId?: InputMaybe<Scalars['String']['input']>;
  url: Scalars['String']['input'];
};


export type MutationCreateWorkspaceArgs = {
  name: Scalars['String']['input'];
  plan?: InputMaybe<Scalars['String']['input']>;
};


export type MutationDeleteAccountArgs = {
  confirmation: Scalars['String']['input'];
};


export type MutationDeleteAgentAttachmentArgs = {
  id: Scalars['String']['input'];
};


export type MutationDeleteAgentAutomationArgs = {
  id: Scalars['String']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type MutationDeleteAgentRepoEnvironmentArgs = {
  ownerId?: InputMaybe<Scalars['String']['input']>;
  repo: Scalars['String']['input'];
};


export type MutationDeleteAgentSecretArgs = {
  name: Scalars['String']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type MutationDeleteAgentSessionArgs = {
  id: Scalars['String']['input'];
};


export type MutationDeleteAgentSkillArgs = {
  ownerId?: InputMaybe<Scalars['String']['input']>;
  skill: Scalars['String']['input'];
};


export type MutationDeleteAvatarArgs = {
  avatarOwnerId: Scalars['String']['input'];
  avatarType: AvatarType;
};


export type MutationDeleteBuildSourceArgs = {
  id: Scalars['String']['input'];
};


export type MutationDeleteCustomDomainArgs = {
  id: Scalars['String']['input'];
  name: Scalars['String']['input'];
};


export type MutationDeleteDatabaseArgs = {
  confirm?: InputMaybe<Scalars['String']['input']>;
  id: Scalars['String']['input'];
};


export type MutationDeleteDatabaseCredentialArgs = {
  id: Scalars['String']['input'];
  username: Scalars['String']['input'];
};


export type MutationDeleteDatabaseUserArgs = {
  id: Scalars['String']['input'];
  name: Scalars['String']['input'];
};


export type MutationDeleteDiskArgs = {
  id: Scalars['String']['input'];
};


export type MutationDeleteEnvGroupArgs = {
  id: Scalars['String']['input'];
};


export type MutationDeleteEnvGroupSecretFileArgs = {
  id: Scalars['String']['input'];
  name: Scalars['String']['input'];
};


export type MutationDeleteEnvGroupVarArgs = {
  id: Scalars['String']['input'];
  key: Scalars['String']['input'];
};


export type MutationDeleteEnvVarArgs = {
  key: Scalars['String']['input'];
  serviceId: Scalars['String']['input'];
};


export type MutationDeleteEnvironmentArgs = {
  id: Scalars['String']['input'];
};


export type MutationDeleteKeyValueArgs = {
  confirm?: InputMaybe<Scalars['String']['input']>;
  id: Scalars['String']['input'];
};


export type MutationDeleteLogStreamSettingArgs = {
  ownerId?: InputMaybe<Scalars['String']['input']>;
  resourceId?: InputMaybe<Scalars['String']['input']>;
};


export type MutationDeleteOtelIntegrationArgs = {
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type MutationDeleteProjectArgs = {
  id: Scalars['String']['input'];
};


export type MutationDeleteQueuedAgentSessionMessageArgs = {
  id: Scalars['String']['input'];
  messageId: Scalars['String']['input'];
};


export type MutationDeleteRegistryCredentialArgs = {
  id: Scalars['String']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type MutationDeleteRouterKeyArgs = {
  id: Scalars['String']['input'];
  ownerId: Scalars['String']['input'];
};


export type MutationDeleteSshKeyArgs = {
  id: Scalars['String']['input'];
};


export type MutationDeleteSandboxGroupArgs = {
  id: Scalars['String']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type MutationDeleteSandboxGroupCredentialArgs = {
  id: Scalars['String']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
  sandboxGroupId: Scalars['String']['input'];
};


export type MutationDeleteSandboxImageArgs = {
  id: Scalars['String']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
  sandboxGroupId: Scalars['String']['input'];
};


export type MutationDeleteSandboxSnapshotArgs = {
  id: Scalars['String']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
  sandboxGroupId: Scalars['String']['input'];
};


export type MutationDeleteSavedSearchArgs = {
  id: Scalars['String']['input'];
};


export type MutationDeleteSecretFileArgs = {
  name: Scalars['String']['input'];
  serviceId: Scalars['String']['input'];
};


export type MutationDeleteServiceArgs = {
  confirm?: InputMaybe<Scalars['String']['input']>;
  id: Scalars['String']['input'];
};


export type MutationDeleteWebhookEndpointArgs = {
  id: Scalars['String']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type MutationDeleteWorkspaceArgs = {
  confirmation: Scalars['String']['input'];
  id: Scalars['String']['input'];
};


export type MutationDeployPostgresAdminAppArgs = {
  app: Scalars['String']['input'];
  databaseId: Scalars['String']['input'];
  password?: InputMaybe<Scalars['String']['input']>;
  username?: InputMaybe<Scalars['String']['input']>;
};


export type MutationDisableAutoscalingArgs = {
  id: Scalars['String']['input'];
};


export type MutationDisconnectBlueprintArgs = {
  id: Scalars['String']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type MutationDisconnectGitArgs = {
  installationId?: InputMaybe<Scalars['Float']['input']>;
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type MutationDuplicateSavedSearchArgs = {
  id: Scalars['String']['input'];
};


export type MutationEditQueuedAgentSessionMessageArgs = {
  id: Scalars['String']['input'];
  messageId: Scalars['String']['input'];
  prompt: Scalars['String']['input'];
};


export type MutationEnableKeyValueInternalAuthArgs = {
  id: Scalars['String']['input'];
};


export type MutationExecuteDatabaseQueryArgs = {
  allowWrites?: InputMaybe<Scalars['Boolean']['input']>;
  confirm?: InputMaybe<Scalars['String']['input']>;
  id: Scalars['String']['input'];
  sql: Scalars['String']['input'];
};


export type MutationExposeSandboxPortArgs = {
  id: Scalars['String']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
  port: Scalars['Int']['input'];
};


export type MutationFailoverDatabaseArgs = {
  confirm?: InputMaybe<Scalars['String']['input']>;
  id: Scalars['String']['input'];
};


export type MutationFinalizeWorkspaceCreationArgs = {
  attemptId: Scalars['String']['input'];
};


export type MutationHideSandboxPortArgs = {
  id: Scalars['String']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
  port: Scalars['Int']['input'];
};


export type MutationImportSandboxImageArgs = {
  name: Scalars['String']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
  registryPassword?: InputMaybe<Scalars['String']['input']>;
  registryUsername?: InputMaybe<Scalars['String']['input']>;
  sandboxGroupId: Scalars['String']['input'];
  sourceImage: Scalars['String']['input'];
};


export type MutationInterruptAgentSessionArgs = {
  id: Scalars['String']['input'];
};


export type MutationInviteOrganizationMemberArgs = {
  email: Scalars['String']['input'];
  organizationId: Scalars['String']['input'];
  role?: InputMaybe<Scalars['String']['input']>;
};


export type MutationInviteOrganizationMembersArgs = {
  emails: Array<Scalars['String']['input']>;
  organizationId: Scalars['String']['input'];
  role?: InputMaybe<Scalars['String']['input']>;
};


export type MutationInviteWorkspaceMemberArgs = {
  email: Scalars['String']['input'];
  role: Scalars['String']['input'];
  workspaceId: Scalars['String']['input'];
};


export type MutationInviteWorkspaceMembersArgs = {
  emails: Array<Scalars['String']['input']>;
  role: Scalars['String']['input'];
  workspaceId: Scalars['String']['input'];
};


export type MutationJoinWorkspaceArgs = {
  workspaceId: Scalars['String']['input'];
};


export type MutationJoinWorkspaceAsAdminArgs = {
  workspaceId: Scalars['String']['input'];
};


export type MutationLeaveWorkspaceArgs = {
  workspaceId: Scalars['String']['input'];
};


export type MutationLinkBuildSourceArgs = {
  buildSourceId: Scalars['String']['input'];
  deploy?: InputMaybe<Scalars['Boolean']['input']>;
  dryRun?: InputMaybe<Scalars['Boolean']['input']>;
  serviceId: Scalars['String']['input'];
  startCommand?: InputMaybe<Scalars['String']['input']>;
};


export type MutationLinkEnvGroupArgs = {
  deployMode?: InputMaybe<DeployMode>;
  id: Scalars['String']['input'];
  serviceId: Scalars['String']['input'];
};


export type MutationLinkServicesToBuildSourceArgs = {
  buildSourceId: Scalars['String']['input'];
  deploy?: InputMaybe<BuildDeployScopeInput>;
  serviceIds: Array<Scalars['String']['input']>;
};


export type MutationMarkPushNotificationReadArgs = {
  id: Scalars['String']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type MutationMoveEnvGroupArgs = {
  confirm?: InputMaybe<Scalars['String']['input']>;
  environmentId: Scalars['String']['input'];
  id: Scalars['String']['input'];
};


export type MutationMoveEnvironmentResourcesArgs = {
  environmentId: Scalars['String']['input'];
  resourceIds: Array<Scalars['String']['input']>;
};


export type MutationMoveQueuedAgentSessionMessageArgs = {
  id: Scalars['String']['input'];
  messageId: Scalars['String']['input'];
  position: Scalars['Int']['input'];
};


export type MutationPatchEnvGroupEnvironmentArgs = {
  envVars?: InputMaybe<Array<EnvGroupVarPatchInput>>;
  expectedRevision?: InputMaybe<Scalars['String']['input']>;
  id: Scalars['String']['input'];
  saveMode: Scalars['String']['input'];
  secretFiles?: InputMaybe<Array<EnvGroupSecretFilePatchInput>>;
};


export type MutationPatchServiceEnvironmentArgs = {
  envVars?: InputMaybe<Array<EnvironmentEnvVarPatchInput>>;
  expectedEnvRevision?: InputMaybe<Scalars['String']['input']>;
  saveMode: Scalars['String']['input'];
  secretFiles?: InputMaybe<Array<EnvironmentSecretFilePatchInput>>;
  serviceId: Scalars['String']['input'];
};


export type MutationPauseAgentAutomationArgs = {
  id: Scalars['String']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type MutationPlanBlueprintSyncArgs = {
  id: Scalars['String']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type MutationPrepareWorkspaceCreationArgs = {
  attemptId?: InputMaybe<Scalars['String']['input']>;
  billingEmail: Scalars['String']['input'];
  collectPaymentMethod?: InputMaybe<Scalars['Boolean']['input']>;
  name: Scalars['String']['input'];
  plan: Scalars['String']['input'];
};


export type MutationProvisionOrganizationAuditLogTokenArgs = {
  label: Scalars['String']['input'];
  organizationId: Scalars['String']['input'];
};


export type MutationPurgeServiceCacheArgs = {
  confirm?: InputMaybe<Scalars['String']['input']>;
  id: Scalars['String']['input'];
};


export type MutationRecoverDatabaseArgs = {
  datadogApiKey?: InputMaybe<Scalars['String']['input']>;
  datadogSite?: InputMaybe<Scalars['String']['input']>;
  environmentId?: InputMaybe<Scalars['String']['input']>;
  id: Scalars['String']['input'];
  name: Scalars['String']['input'];
  plan?: InputMaybe<Scalars['String']['input']>;
  targetTime?: InputMaybe<Scalars['String']['input']>;
  version?: InputMaybe<Scalars['String']['input']>;
};


export type MutationRegenerateDeployHookArgs = {
  serviceId: Scalars['String']['input'];
};


export type MutationRegisterNotificationDeviceSubscriptionArgs = {
  deviceId: Scalars['String']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
  platform: Scalars['String']['input'];
  provider: Scalars['String']['input'];
  sessionId: Scalars['String']['input'];
  token: Scalars['String']['input'];
};


export type MutationRegisterNotificationWebPushSubscriptionArgs = {
  auth: Scalars['String']['input'];
  browserId: Scalars['String']['input'];
  endpoint: Scalars['String']['input'];
  p256dh: Scalars['String']['input'];
};


export type MutationRemoveOrganizationMemberArgs = {
  organizationId: Scalars['String']['input'];
  userId?: InputMaybe<Scalars['String']['input']>;
};


export type MutationRemoveSlackAuthArgs = {
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type MutationRemoveWorkspaceMemberArgs = {
  userId?: InputMaybe<Scalars['String']['input']>;
  workspaceId: Scalars['String']['input'];
};


export type MutationRenameDatabaseArgs = {
  confirm?: InputMaybe<Scalars['String']['input']>;
  dryRun?: InputMaybe<Scalars['Boolean']['input']>;
  id: Scalars['String']['input'];
  name: Scalars['String']['input'];
};


export type MutationRenameEnvGroupArgs = {
  confirm?: InputMaybe<Scalars['String']['input']>;
  id: Scalars['String']['input'];
  name: Scalars['String']['input'];
};


export type MutationRenameEnvironmentArgs = {
  confirm?: InputMaybe<Scalars['String']['input']>;
  id: Scalars['String']['input'];
  name: Scalars['String']['input'];
};


export type MutationRenameKeyValueArgs = {
  confirm?: InputMaybe<Scalars['String']['input']>;
  dryRun?: InputMaybe<Scalars['Boolean']['input']>;
  id: Scalars['String']['input'];
  name: Scalars['String']['input'];
};


export type MutationRenameOrganizationArgs = {
  name: Scalars['String']['input'];
  organizationId: Scalars['String']['input'];
};


export type MutationRenameProjectArgs = {
  confirm?: InputMaybe<Scalars['String']['input']>;
  id: Scalars['String']['input'];
  name: Scalars['String']['input'];
};


export type MutationRenameWorkspaceArgs = {
  confirm?: InputMaybe<Scalars['String']['input']>;
  id: Scalars['String']['input'];
  name: Scalars['String']['input'];
};


export type MutationResendWebhookDeliveryArgs = {
  attemptId: Scalars['String']['input'];
  endpointId: Scalars['String']['input'];
  idempotencyKey: Scalars['String']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type MutationResendWorkspaceInviteArgs = {
  inviteId: Scalars['String']['input'];
  workspaceId: Scalars['String']['input'];
};


export type MutationRestartDatabaseArgs = {
  id: Scalars['String']['input'];
};


export type MutationRestartServerArgs = {
  serviceId: Scalars['String']['input'];
};


export type MutationRestoreDiskSnapshotArgs = {
  id: Scalars['String']['input'];
  instanceId?: InputMaybe<Scalars['String']['input']>;
  snapshotKey: Scalars['String']['input'];
};


export type MutationRestoreSandboxGroupCredentialArgs = {
  id: Scalars['String']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
  sandboxGroupId: Scalars['String']['input'];
  versionId: Scalars['Int']['input'];
};


export type MutationResumeAgentAutomationArgs = {
  id: Scalars['String']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type MutationResumeAgentSessionArgs = {
  id: Scalars['String']['input'];
};


export type MutationResumeDatabaseArgs = {
  id: Scalars['String']['input'];
};


export type MutationResumeKeyValueArgs = {
  id: Scalars['String']['input'];
};


export type MutationResumeServiceArgs = {
  id: Scalars['String']['input'];
};


export type MutationRevokeApiKeyArgs = {
  id: Scalars['String']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type MutationRevokeNotificationDeviceSubscriptionsArgs = {
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type MutationRevokeObjectAccessKeyArgs = {
  id: Scalars['String']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type MutationRevokeOrganizationApiTokenArgs = {
  organizationId: Scalars['String']['input'];
  tokenId: Scalars['String']['input'];
};


export type MutationRevokeOrganizationInviteArgs = {
  inviteId: Scalars['String']['input'];
  organizationId: Scalars['String']['input'];
};


export type MutationRevokeWorkspaceInviteArgs = {
  inviteId: Scalars['String']['input'];
  workspaceId: Scalars['String']['input'];
};


export type MutationRollbackServiceArgs = {
  confirm?: InputMaybe<Scalars['String']['input']>;
  deployId: Scalars['String']['input'];
  disableAutoDeploy?: InputMaybe<Scalars['Boolean']['input']>;
  serviceId: Scalars['String']['input'];
};


export type MutationRunAgentAutomationArgs = {
  id: Scalars['String']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type MutationRunCronJobArgs = {
  id: Scalars['String']['input'];
};


export type MutationScaleServiceArgs = {
  id: Scalars['String']['input'];
  numInstances: Scalars['Int']['input'];
};


export type MutationSelectGitClaimArgs = {
  installationId: Scalars['Float']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
  selectionId: Scalars['String']['input'];
};


export type MutationSendWorkspaceTwoFactorRemindersArgs = {
  workspaceId: Scalars['String']['input'];
};


export type MutationSetAgentRepoEnvironmentArgs = {
  checks: Array<AgentRepoStepInput>;
  ownerId?: InputMaybe<Scalars['String']['input']>;
  repo: Scalars['String']['input'];
  setup: Array<AgentRepoStepInput>;
};


export type MutationSetAgentSecretArgs = {
  name: Scalars['String']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
  repo?: InputMaybe<Scalars['String']['input']>;
  scope?: InputMaybe<Scalars['String']['input']>;
  value?: InputMaybe<Scalars['String']['input']>;
};


export type MutationSetAgentSessionTagsArgs = {
  id: Scalars['String']['input'];
  tags: Array<Scalars['String']['input']>;
};


export type MutationSetAutoDeployArgs = {
  enabled: Scalars['Boolean']['input'];
  id: Scalars['String']['input'];
};


export type MutationSetAutoDeployTriggerArgs = {
  id: Scalars['String']['input'];
  trigger: Scalars['String']['input'];
};


export type MutationSetAutoscalingArgs = {
  disabledCPUPercent?: InputMaybe<Scalars['Int']['input']>;
  disabledMemoryPercent?: InputMaybe<Scalars['Int']['input']>;
  id: Scalars['String']['input'];
  maxInstances: Scalars['Int']['input'];
  minInstances: Scalars['Int']['input'];
  targetCPUPercent?: InputMaybe<Scalars['Int']['input']>;
  targetMemoryPercent?: InputMaybe<Scalars['Int']['input']>;
};


export type MutationSetBranchArgs = {
  branch: Scalars['String']['input'];
  confirm?: InputMaybe<Scalars['String']['input']>;
  id: Scalars['String']['input'];
};


export type MutationSetBuildCommandArgs = {
  command: Scalars['String']['input'];
  confirm?: InputMaybe<Scalars['String']['input']>;
  id: Scalars['String']['input'];
};


export type MutationSetBuildFilterArgs = {
  buildFilter: BuildFilterInput;
  id: Scalars['String']['input'];
};


export type MutationSetCacheProfileArgs = {
  confirm?: InputMaybe<Scalars['String']['input']>;
  id: Scalars['String']['input'];
  profile: Scalars['String']['input'];
};


export type MutationSetDatabaseIpAllowListArgs = {
  cidrs?: InputMaybe<Array<InputMaybe<Scalars['String']['input']>>>;
  entries?: InputMaybe<Array<IpAllowListEntryInput>>;
  id: Scalars['String']['input'];
};


export type MutationSetDatabasePublicArgs = {
  id: Scalars['String']['input'];
  public: Scalars['Boolean']['input'];
};


export type MutationSetDatabaseReadReplicasArgs = {
  confirm?: InputMaybe<Scalars['String']['input']>;
  dryRun?: InputMaybe<Scalars['Boolean']['input']>;
  id: Scalars['String']['input'];
  readReplicas: Array<DatabaseReadReplicaInput>;
};


export type MutationSetDefaultSandboxGroupArgs = {
  id: Scalars['String']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type MutationSetDisplayNameArgs = {
  confirm?: InputMaybe<Scalars['String']['input']>;
  displayName: Scalars['String']['input'];
  id: Scalars['String']['input'];
};


export type MutationSetDockerContextArgs = {
  confirm?: InputMaybe<Scalars['String']['input']>;
  dockerContext: Scalars['String']['input'];
  id: Scalars['String']['input'];
};


export type MutationSetDockerfilePathArgs = {
  confirm?: InputMaybe<Scalars['String']['input']>;
  dockerfilePath: Scalars['String']['input'];
  id: Scalars['String']['input'];
};


export type MutationSetEnvGroupSecretFileArgs = {
  content?: InputMaybe<Scalars['String']['input']>;
  id: Scalars['String']['input'];
  name: Scalars['String']['input'];
};


export type MutationSetEnvGroupVarArgs = {
  generateValue?: InputMaybe<Scalars['Boolean']['input']>;
  id: Scalars['String']['input'];
  key: Scalars['String']['input'];
  value?: InputMaybe<Scalars['String']['input']>;
};


export type MutationSetEnvGroupVarsArgs = {
  envVars: Array<EnvGroupVarInput>;
  id: Scalars['String']['input'];
};


export type MutationSetEnvVarArgs = {
  generateValue?: InputMaybe<Scalars['Boolean']['input']>;
  key: Scalars['String']['input'];
  serviceId: Scalars['String']['input'];
  value?: InputMaybe<Scalars['String']['input']>;
};


export type MutationSetEnvVarsArgs = {
  envVars: Array<EnvVarInput>;
  serviceId: Scalars['String']['input'];
};


export type MutationSetEnvironmentAclArgs = {
  id: Scalars['String']['input'];
  ipAllowList?: InputMaybe<Array<Scalars['String']['input']>>;
  ipAllowListEntries?: InputMaybe<Array<IpAllowListEntryInput>>;
  networkIsolationEnabled: Scalars['Boolean']['input'];
  protectedStatus: Scalars['String']['input'];
};


export type MutationSetEnvironmentDatabasesArgs = {
  databaseIds: Array<Scalars['String']['input']>;
  id: Scalars['String']['input'];
};


export type MutationSetEnvironmentEnvGroupsArgs = {
  envGroupIds: Array<Scalars['String']['input']>;
  id: Scalars['String']['input'];
};


export type MutationSetEnvironmentKeyValuesArgs = {
  id: Scalars['String']['input'];
  keyValueIds: Array<Scalars['String']['input']>;
};


export type MutationSetEnvironmentServicesArgs = {
  id: Scalars['String']['input'];
  serviceIds: Array<Scalars['String']['input']>;
};


export type MutationSetHealthCheckPathArgs = {
  confirm?: InputMaybe<Scalars['String']['input']>;
  id: Scalars['String']['input'];
  path: Scalars['String']['input'];
};


export type MutationSetIdleTimeoutArgs = {
  id: Scalars['String']['input'];
  idleTTLSeconds: Scalars['Int']['input'];
};


export type MutationSetImageArgs = {
  confirm?: InputMaybe<Scalars['String']['input']>;
  deploy?: InputMaybe<Scalars['Boolean']['input']>;
  id: Scalars['String']['input'];
  image: Scalars['String']['input'];
  registryCredentialId?: InputMaybe<Scalars['String']['input']>;
};


export type MutationSetKeyValueIpAllowListArgs = {
  cidrs?: InputMaybe<Array<InputMaybe<Scalars['String']['input']>>>;
  confirm?: InputMaybe<Scalars['String']['input']>;
  entries?: InputMaybe<Array<IpAllowListEntryInput>>;
  id: Scalars['String']['input'];
};


export type MutationSetKeyValueMaxmemoryPolicyArgs = {
  confirm?: InputMaybe<Scalars['String']['input']>;
  dryRun?: InputMaybe<Scalars['Boolean']['input']>;
  id: Scalars['String']['input'];
  maxmemoryPolicy: Scalars['String']['input'];
};


export type MutationSetKeyValuePersistenceModeArgs = {
  confirm?: InputMaybe<Scalars['String']['input']>;
  dryRun?: InputMaybe<Scalars['Boolean']['input']>;
  id: Scalars['String']['input'];
  persistenceMode: Scalars['String']['input'];
};


export type MutationSetKeyValuePublicArgs = {
  confirm?: InputMaybe<Scalars['String']['input']>;
  id: Scalars['String']['input'];
  public: Scalars['Boolean']['input'];
};


export type MutationSetMaintenanceModeArgs = {
  confirm?: InputMaybe<Scalars['String']['input']>;
  id: Scalars['String']['input'];
  maintenanceMode: MaintenanceModeInput;
};


export type MutationSetMaxShutdownDelayArgs = {
  id: Scalars['String']['input'];
  seconds: Scalars['Int']['input'];
};


export type MutationSetNotificationsToSendArgs = {
  confirm?: InputMaybe<Scalars['String']['input']>;
  id: Scalars['String']['input'];
  value: Scalars['String']['input'];
};


export type MutationSetNotifyOnFailArgs = {
  confirm?: InputMaybe<Scalars['String']['input']>;
  id: Scalars['String']['input'];
  value: Scalars['String']['input'];
};


export type MutationSetObjectBucketPublicArgs = {
  enabled: Scalars['Boolean']['input'];
  name: Scalars['String']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type MutationSetOrganizationRequireGoogleLoginArgs = {
  enabled: Scalars['Boolean']['input'];
  organizationId: Scalars['String']['input'];
};


export type MutationSetOrganizationRequireTwoFactorArgs = {
  enabled: Scalars['Boolean']['input'];
  organizationId: Scalars['String']['input'];
};


export type MutationSetPipelineSpendLimitArgs = {
  spendLimitUsd?: InputMaybe<Scalars['String']['input']>;
  workspaceId: Scalars['String']['input'];
};


export type MutationSetPortArgs = {
  id: Scalars['String']['input'];
  port: Scalars['Int']['input'];
};


export type MutationSetPreDeployCommandArgs = {
  command: Scalars['String']['input'];
  confirm?: InputMaybe<Scalars['String']['input']>;
  id: Scalars['String']['input'];
};


export type MutationSetPreviewNotificationsEnabledArgs = {
  confirm?: InputMaybe<Scalars['String']['input']>;
  id: Scalars['String']['input'];
  value: Scalars['String']['input'];
};


export type MutationSetProjectDatabasesArgs = {
  databaseIds: Array<Scalars['String']['input']>;
  id: Scalars['String']['input'];
};


export type MutationSetProjectKeyValuesArgs = {
  id: Scalars['String']['input'];
  keyValueIds: Array<Scalars['String']['input']>;
};


export type MutationSetProjectServicesArgs = {
  id: Scalars['String']['input'];
  serviceIds: Array<Scalars['String']['input']>;
};


export type MutationSetPublishPathArgs = {
  confirm?: InputMaybe<Scalars['String']['input']>;
  id: Scalars['String']['input'];
  publishPath: Scalars['String']['input'];
};


export type MutationSetRegistryCredentialArgs = {
  confirm?: InputMaybe<Scalars['String']['input']>;
  id: Scalars['String']['input'];
  registryCredentialId: Scalars['String']['input'];
};


export type MutationSetRepoArgs = {
  branch?: InputMaybe<Scalars['String']['input']>;
  buildCommand?: InputMaybe<Scalars['String']['input']>;
  command?: InputMaybe<Scalars['String']['input']>;
  confirm?: InputMaybe<Scalars['String']['input']>;
  deploy?: InputMaybe<Scalars['Boolean']['input']>;
  id: Scalars['String']['input'];
  publishPath?: InputMaybe<Scalars['String']['input']>;
  repo: Scalars['String']['input'];
  runtime?: InputMaybe<Scalars['String']['input']>;
  startCommand?: InputMaybe<Scalars['String']['input']>;
};


export type MutationSetRootDirArgs = {
  buildCommand?: InputMaybe<Scalars['String']['input']>;
  command?: InputMaybe<Scalars['String']['input']>;
  confirm?: InputMaybe<Scalars['String']['input']>;
  dockerCommand?: InputMaybe<Scalars['String']['input']>;
  dockerContext?: InputMaybe<Scalars['String']['input']>;
  dockerfilePath?: InputMaybe<Scalars['String']['input']>;
  id: Scalars['String']['input'];
  publishPath?: InputMaybe<Scalars['String']['input']>;
  rootDir: Scalars['String']['input'];
  startCommand?: InputMaybe<Scalars['String']['input']>;
};


export type MutationSetRuntimeArgs = {
  buildCommand?: InputMaybe<Scalars['String']['input']>;
  confirm?: InputMaybe<Scalars['String']['input']>;
  id: Scalars['String']['input'];
  runtime: Scalars['String']['input'];
  startCommand?: InputMaybe<Scalars['String']['input']>;
};


export type MutationSetSandboxGroupEnvironmentArgs = {
  environmentId?: InputMaybe<Scalars['String']['input']>;
  id: Scalars['String']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type MutationSetSecretFileArgs = {
  content?: InputMaybe<Scalars['String']['input']>;
  name: Scalars['String']['input'];
  serviceId: Scalars['String']['input'];
};


export type MutationSetServiceIpAllowListArgs = {
  cidrs?: InputMaybe<Array<InputMaybe<Scalars['String']['input']>>>;
  entries?: InputMaybe<Array<IpAllowListEntryInput>>;
  id: Scalars['String']['input'];
};


export type MutationSetStartCommandArgs = {
  command: Scalars['String']['input'];
  confirm?: InputMaybe<Scalars['String']['input']>;
  id: Scalars['String']['input'];
};


export type MutationSetStaticHeadersArgs = {
  headers: Array<StaticHeaderInput>;
  id: Scalars['String']['input'];
};


export type MutationSetStaticRoutesArgs = {
  id: Scalars['String']['input'];
  routes: Array<StaticRouteInput>;
};


export type MutationSetSubdomainPolicyArgs = {
  confirm?: InputMaybe<Scalars['String']['input']>;
  id: Scalars['String']['input'];
  policy: Scalars['String']['input'];
};


export type MutationSetWebhookEndpointEnabledArgs = {
  enabled: Scalars['Boolean']['input'];
  id: Scalars['String']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type MutationSetWorkspaceBillingEmailArgs = {
  email: Scalars['String']['input'];
  workspaceId: Scalars['String']['input'];
};


export type MutationSetWorkspaceBillingInfoArgs = {
  address?: InputMaybe<BillingAddressInput>;
  companyName?: InputMaybe<Scalars['String']['input']>;
  taxId?: InputMaybe<BillingTaxIdInput>;
  workspaceId: Scalars['String']['input'];
};


export type MutationSetWorkspaceIpAllowListArgs = {
  id: Scalars['String']['input'];
  ipAllowList: Array<IpAllowListEntryInput>;
};


export type MutationSetWorkspaceOverlappingDeployPolicyArgs = {
  id: Scalars['String']['input'];
  policy: Scalars['String']['input'];
};


export type MutationSetWorkspacePrivacyArgs = {
  privacy: Scalars['String']['input'];
  workspaceId: Scalars['String']['input'];
};


export type MutationSetWorkspaceRequireGoogleLoginArgs = {
  enabled: Scalars['Boolean']['input'];
  workspaceId: Scalars['String']['input'];
};


export type MutationSetWorkspaceRequireTwoFactorArgs = {
  enabled: Scalars['Boolean']['input'];
  workspaceId: Scalars['String']['input'];
};


export type MutationSlackAuthArgs = {
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type MutationSteerAgentSessionArgs = {
  attachmentIds?: InputMaybe<Array<Scalars['String']['input']>>;
  egressAllowlist?: InputMaybe<Array<Scalars['String']['input']>>;
  id: Scalars['String']['input'];
  idempotencyKey?: InputMaybe<Scalars['String']['input']>;
  model?: InputMaybe<Scalars['String']['input']>;
  outputRequired?: InputMaybe<Scalars['Boolean']['input']>;
  outputSchema?: InputMaybe<Scalars['String']['input']>;
  prompt: Scalars['String']['input'];
  secretNames?: InputMaybe<Array<Scalars['String']['input']>>;
  secrets?: InputMaybe<Array<AgentSessionSecretInput>>;
  skills?: InputMaybe<Array<AgentSessionSkillInput>>;
};


export type MutationStopSandboxExecutionArgs = {
  executionId: Scalars['String']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
  sandboxId: Scalars['String']['input'];
};


export type MutationSuspendDatabaseArgs = {
  confirm?: InputMaybe<Scalars['String']['input']>;
  id: Scalars['String']['input'];
};


export type MutationSuspendKeyValueArgs = {
  confirm?: InputMaybe<Scalars['String']['input']>;
  id: Scalars['String']['input'];
};


export type MutationSuspendSandboxArgs = {
  id: Scalars['String']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type MutationSuspendServiceArgs = {
  confirm?: InputMaybe<Scalars['String']['input']>;
  id: Scalars['String']['input'];
};


export type MutationSyncBlueprintArgs = {
  bexYaml?: InputMaybe<Scalars['String']['input']>;
  commitId?: InputMaybe<Scalars['String']['input']>;
  confirm?: InputMaybe<Scalars['String']['input']>;
  id: Scalars['String']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
  path?: InputMaybe<Scalars['String']['input']>;
  repo?: InputMaybe<Scalars['String']['input']>;
};


export type MutationTakeOverAgentAutomationArgs = {
  id: Scalars['String']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type MutationTerminateSandboxArgs = {
  id: Scalars['String']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type MutationTriggerBuildArgs = {
  buildSourceId: Scalars['String']['input'];
  clearCache?: InputMaybe<Scalars['String']['input']>;
  commitId?: InputMaybe<Scalars['String']['input']>;
  deploy?: InputMaybe<BuildDeployScopeInput>;
};


export type MutationTriggerDeployArgs = {
  buildId?: InputMaybe<Scalars['String']['input']>;
  clearCache?: InputMaybe<Scalars['String']['input']>;
  commitId?: InputMaybe<Scalars['String']['input']>;
  confirm?: InputMaybe<Scalars['String']['input']>;
  deployMode?: InputMaybe<Scalars['String']['input']>;
  disableAutoDeploy?: InputMaybe<Scalars['Boolean']['input']>;
  imageUrl?: InputMaybe<Scalars['String']['input']>;
  serviceId: Scalars['String']['input'];
};


export type MutationUnarchiveAgentSessionArgs = {
  id: Scalars['String']['input'];
};


export type MutationUnlinkEnvGroupArgs = {
  deployMode?: InputMaybe<DeployMode>;
  id: Scalars['String']['input'];
  serviceId: Scalars['String']['input'];
};


export type MutationUnregisterNotificationDeviceSubscriptionArgs = {
  deviceId: Scalars['String']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type MutationUnregisterNotificationWebPushSubscriptionArgs = {
  browserId: Scalars['String']['input'];
};


export type MutationUpdateAgentAutomationArgs = {
  id: Scalars['String']['input'];
  input: AgentAutomationInput;
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type MutationUpdateAgentEnvironmentArgs = {
  input: AgentEnvironmentInput;
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type MutationUpdateAgentSessionArgs = {
  agentConfig?: InputMaybe<AgentSessionConfigUpdateInput>;
  id: Scalars['String']['input'];
  resetGithubCli?: InputMaybe<Scalars['Boolean']['input']>;
};


export type MutationUpdateAgentSkillArgs = {
  input: AgentSkillInput;
  ownerId?: InputMaybe<Scalars['String']['input']>;
  skill: Scalars['String']['input'];
};


export type MutationUpdateApiKeyPermissionsArgs = {
  id: Scalars['String']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
  permissions: ApiKeyPermissionsInput;
};


export type MutationUpdateBlueprintArgs = {
  autoSync?: InputMaybe<Scalars['Boolean']['input']>;
  branch?: InputMaybe<Scalars['String']['input']>;
  id: Scalars['String']['input'];
  name?: InputMaybe<Scalars['String']['input']>;
  ownerId?: InputMaybe<Scalars['String']['input']>;
  path?: InputMaybe<Scalars['String']['input']>;
};


export type MutationUpdateBuildSourceArgs = {
  git?: InputMaybe<BuildSourceGitInput>;
  id: Scalars['String']['input'];
  image?: InputMaybe<BuildSourceImageInput>;
  name?: InputMaybe<Scalars['String']['input']>;
};


export type MutationUpdateCronJobArgs = {
  command?: InputMaybe<Scalars['String']['input']>;
  confirm?: InputMaybe<Scalars['String']['input']>;
  id: Scalars['String']['input'];
  schedule: Scalars['String']['input'];
};


export type MutationUpdateDatabaseConnectionPoolArgs = {
  confirm?: InputMaybe<Scalars['String']['input']>;
  connectionPool: Scalars['String']['input'];
  dryRun?: InputMaybe<Scalars['Boolean']['input']>;
  id: Scalars['String']['input'];
};


export type MutationUpdateDatabaseDatadogApiKeyArgs = {
  datadogAPIKey?: InputMaybe<Scalars['String']['input']>;
  datadogSite?: InputMaybe<Scalars['String']['input']>;
  dryRun?: InputMaybe<Scalars['Boolean']['input']>;
  id: Scalars['String']['input'];
};


export type MutationUpdateDatabaseDiskAutoscalingArgs = {
  enabled: Scalars['Boolean']['input'];
  id: Scalars['String']['input'];
};


export type MutationUpdateDatabaseDiskSizeArgs = {
  confirm?: InputMaybe<Scalars['String']['input']>;
  diskSizeGB: Scalars['Int']['input'];
  dryRun?: InputMaybe<Scalars['Boolean']['input']>;
  id: Scalars['String']['input'];
};


export type MutationUpdateDatabaseHighAvailabilityArgs = {
  confirm?: InputMaybe<Scalars['String']['input']>;
  dryRun?: InputMaybe<Scalars['Boolean']['input']>;
  enabled: Scalars['Boolean']['input'];
  id: Scalars['String']['input'];
};


export type MutationUpdateDatabasePasswordEncryptionArgs = {
  confirm?: InputMaybe<Scalars['String']['input']>;
  dryRun?: InputMaybe<Scalars['Boolean']['input']>;
  id: Scalars['String']['input'];
  passwordEncryption: Scalars['String']['input'];
};


export type MutationUpdateDatabasePlanArgs = {
  confirm?: InputMaybe<Scalars['String']['input']>;
  dryRun?: InputMaybe<Scalars['Boolean']['input']>;
  id: Scalars['String']['input'];
  plan: Scalars['String']['input'];
};


export type MutationUpdateDatabaseVersionArgs = {
  confirm?: InputMaybe<Scalars['String']['input']>;
  id: Scalars['String']['input'];
  version: Scalars['String']['input'];
};


export type MutationUpdateDiskArgs = {
  id: Scalars['String']['input'];
  mountPath?: InputMaybe<Scalars['String']['input']>;
  name?: InputMaybe<Scalars['String']['input']>;
  sizeGB?: InputMaybe<Scalars['Int']['input']>;
};


export type MutationUpdateEnvironmentArgs = {
  id: Scalars['String']['input'];
  ipAllowList?: InputMaybe<Array<Scalars['String']['input']>>;
  ipAllowListEntries?: InputMaybe<Array<IpAllowListEntryInput>>;
  name?: InputMaybe<Scalars['String']['input']>;
  networkIsolationEnabled?: InputMaybe<Scalars['Boolean']['input']>;
  protectedStatus?: InputMaybe<Scalars['String']['input']>;
};


export type MutationUpdateIs2FaRequiredForOrgArgs = {
  enable: Scalars['Boolean']['input'];
  orgId: Scalars['String']['input'];
};


export type MutationUpdateKeyValuePlanArgs = {
  confirm?: InputMaybe<Scalars['String']['input']>;
  dryRun?: InputMaybe<Scalars['Boolean']['input']>;
  id: Scalars['String']['input'];
  plan: Scalars['String']['input'];
};


export type MutationUpdateLogStreamArgs = {
  endpoint?: InputMaybe<Scalars['String']['input']>;
  ownerId?: InputMaybe<Scalars['String']['input']>;
  preview?: InputMaybe<Scalars['String']['input']>;
  resourceId?: InputMaybe<Scalars['String']['input']>;
  setting?: InputMaybe<Scalars['String']['input']>;
  token?: InputMaybe<Scalars['String']['input']>;
};


export type MutationUpdateNotificationSettingsArgs = {
  deployFailed?: InputMaybe<Scalars['Boolean']['input']>;
  deployStarted?: InputMaybe<Scalars['Boolean']['input']>;
  deploySucceeded?: InputMaybe<Scalars['Boolean']['input']>;
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type MutationUpdateOrgAllowedLoginMethodsArgs = {
  loginMethods?: InputMaybe<Array<Scalars['String']['input']>>;
  orgId: Scalars['String']['input'];
};


export type MutationUpdateOtelIntegrationArgs = {
  ownerId?: InputMaybe<Scalars['String']['input']>;
  provider?: InputMaybe<Scalars['String']['input']>;
  token?: InputMaybe<Scalars['String']['input']>;
  url?: InputMaybe<Scalars['String']['input']>;
};


export type MutationUpdateOwnerNotificationSettingsArgs = {
  input: OwnerNotificationSettingsInput;
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type MutationUpdatePushNotificationSettingsArgs = {
  settings: PushNotificationSettingsInput;
};


export type MutationUpdateRegistryCredentialArgs = {
  authToken?: InputMaybe<Scalars['String']['input']>;
  expiresAt?: InputMaybe<Scalars['String']['input']>;
  id: Scalars['String']['input'];
  name?: InputMaybe<Scalars['String']['input']>;
  ownerId?: InputMaybe<Scalars['String']['input']>;
  username?: InputMaybe<Scalars['String']['input']>;
};


export type MutationUpdateRegistryCredentialOnServicesArgs = {
  existingRegistryCredentialId: Scalars['String']['input'];
  newRegistryCredentialId: Scalars['String']['input'];
};


export type MutationUpdateRouterKeyArgs = {
  allowCredentials: Scalars['Boolean']['input'];
  allowHeaders: Scalars['String']['input'];
  allowMethods: Scalars['String']['input'];
  allowOrigin: Scalars['String']['input'];
  id: Scalars['String']['input'];
  name: Scalars['String']['input'];
  ownerId: Scalars['String']['input'];
};


export type MutationUpdateSandboxGroupArgs = {
  concurrencyLimit?: InputMaybe<Scalars['Int']['input']>;
  id: Scalars['String']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
  patch?: InputMaybe<SandboxGroupPatchInput>;
};


export type MutationUpdateSandboxGroupCredentialArgs = {
  id: Scalars['String']['input'];
  input: UpdateSandboxGroupCredentialInput;
  ownerId?: InputMaybe<Scalars['String']['input']>;
  sandboxGroupId: Scalars['String']['input'];
};


export type MutationUpdateSavedSearchArgs = {
  filters?: InputMaybe<Scalars['JSONObject']['input']>;
  id: Scalars['String']['input'];
  name?: InputMaybe<Scalars['String']['input']>;
  type?: InputMaybe<SavedSearchType>;
};


export type MutationUpdateServicePlanArgs = {
  confirm?: InputMaybe<Scalars['String']['input']>;
  dryRun?: InputMaybe<Scalars['Boolean']['input']>;
  id: Scalars['String']['input'];
  plan: Scalars['String']['input'];
};


export type MutationUpdateUserLogThemeSettingArgs = {
  id: Scalars['String']['input'];
  logThemeSetting: LogThemeSetting;
};


export type MutationUpdateUserThemeSettingArgs = {
  id: Scalars['String']['input'];
  themeSetting: ThemeSetting;
};


export type MutationUpdateWebhookEndpointArgs = {
  enabled?: InputMaybe<Scalars['Boolean']['input']>;
  eventTypes?: InputMaybe<Array<InputMaybe<Scalars['String']['input']>>>;
  id: Scalars['String']['input'];
  name?: InputMaybe<Scalars['String']['input']>;
  ownerId?: InputMaybe<Scalars['String']['input']>;
  url?: InputMaybe<Scalars['String']['input']>;
};


export type MutationUpgradeDatabaseArgs = {
  confirm?: InputMaybe<Scalars['String']['input']>;
  id: Scalars['String']['input'];
  newVersion: Scalars['String']['input'];
};


export type MutationVerifyCustomDomainArgs = {
  confirm?: InputMaybe<Scalars['String']['input']>;
  id: Scalars['String']['input'];
  name: Scalars['String']['input'];
};

export type NameAvailability = {
  __typename: 'NameAvailability';
  available: Maybe<Scalars['Boolean']['output']>;
  suggestion: Maybe<Scalars['String']['output']>;
};

/** A workspace member who does not meet a login requirement right now (w1/m647): Render's "Members without two-factor authentication" and "Members without Google sign-on". */
export type NonCompliantMember = {
  __typename: 'NonCompliantMember';
  /** The uploaded avatar image, or null when there is none (the client then shows the default). */
  avatarDownload: Maybe<PresignedDownload>;
  email: Scalars['String']['output'];
  name: Scalars['String']['output'];
  userId: Scalars['String']['output'];
};

export type NotificationDeviceSubscription = {
  __typename: 'NotificationDeviceSubscription';
  createdAt: Maybe<Scalars['String']['output']>;
  deviceId: Maybe<Scalars['String']['output']>;
  lastRegisteredAt: Maybe<Scalars['String']['output']>;
  platform: Maybe<Scalars['String']['output']>;
  preferenceRef: Maybe<Scalars['String']['output']>;
  provider: Maybe<Scalars['String']['output']>;
  updatedAt: Maybe<Scalars['String']['output']>;
};

export type NotificationSettings = {
  __typename: 'NotificationSettings';
  deployFailed: Maybe<Scalars['Boolean']['output']>;
  deployStarted: Maybe<Scalars['Boolean']['output']>;
  deploySucceeded: Maybe<Scalars['Boolean']['output']>;
};

export type NotificationWebPushSubscription = {
  __typename: 'NotificationWebPushSubscription';
  browserId: Maybe<Scalars['String']['output']>;
  createdAt: Maybe<Scalars['String']['output']>;
  lastRegisteredAt: Maybe<Scalars['String']['output']>;
  updatedAt: Maybe<Scalars['String']['output']>;
};

export type ObjectAccessKey = {
  __typename: 'ObjectAccessKey';
  createdAt: Scalars['String']['output'];
  createdBy: Scalars['String']['output'];
  expiresAt: Maybe<Scalars['String']['output']>;
  id: Scalars['String']['output'];
  lastUsedAt: Maybe<Scalars['String']['output']>;
  name: Scalars['String']['output'];
  permission: Scalars['String']['output'];
  status: Scalars['String']['output'];
};

export type ObjectBucket = {
  __typename: 'ObjectBucket';
  bytes: Scalars['Float']['output'];
  createdAt: Scalars['String']['output'];
  id: Scalars['String']['output'];
  name: Scalars['String']['output'];
  objects: Scalars['Float']['output'];
  observedAt: Maybe<Scalars['String']['output']>;
  public: Scalars['Boolean']['output'];
  publicHost: Maybe<Scalars['String']['output']>;
  region: Scalars['String']['output'];
  system: Scalars['Boolean']['output'];
};

export type ObjectBucketPublic = {
  __typename: 'ObjectBucketPublic';
  host: Scalars['String']['output'];
  public: Scalars['Boolean']['output'];
};

export type OomKilled = {
  __typename: 'OomKilled';
  memoryLimit: Maybe<Scalars['String']['output']>;
};

export type OrgUserAuthStatus = {
  __typename: 'OrgUserAuthStatus';
  is2FAEnabled: Scalars['Boolean']['output'];
  loginMethodStatuses: Array<LoginMethodStatus>;
};

/** A Render organization (ADR115): a Scale or Enterprise primary workspace and the workspaces it holds under its plan. */
export type Organization = {
  __typename: 'Organization';
  allowedLoginMethods: Array<Scalars['String']['output']>;
  createdAt: Scalars['String']['output'];
  id: Scalars['String']['output'];
  is2FARequired: Scalars['Boolean']['output'];
  name: Scalars['String']['output'];
  /** The organization's audit-log API keys, oldest first (Org Owners). */
  organizationAPITokens: Array<ApiToken>;
  plan: Scalars['String']['output'];
  primaryWorkspaceId: Scalars['String']['output'];
  requireGoogleLogin: Scalars['Boolean']['output'];
  requireTwoFactor: Scalars['Boolean']['output'];
  ssoEnabled: Scalars['Boolean']['output'];
  ssoRequired: Scalars['Boolean']['output'];
  viewerRole: Scalars['String']['output'];
  workspaces: Array<OrganizationWorkspace>;
};

export type OrganizationInvite = {
  __typename: 'OrganizationInvite';
  createdAt: Maybe<Scalars['String']['output']>;
  email: Scalars['String']['output'];
  expiresAt: Maybe<Scalars['String']['output']>;
  id: Scalars['String']['output'];
  role: Scalars['String']['output'];
};

export type OrganizationInvitePreview = {
  __typename: 'OrganizationInvitePreview';
  alreadyMember: Scalars['Boolean']['output'];
  inviteId: Scalars['String']['output'];
  inviterEmail: Maybe<Scalars['String']['output']>;
  inviterName: Maybe<Scalars['String']['output']>;
  organizationId: Scalars['String']['output'];
  organizationName: Scalars['String']['output'];
  role: Scalars['String']['output'];
};

export type OrganizationInviteResult = {
  __typename: 'OrganizationInviteResult';
  errors: Array<InviteEmailError>;
  invites: Array<OrganizationInvite>;
  success: Array<Scalars['String']['output']>;
};

export type OrganizationMember = {
  __typename: 'OrganizationMember';
  /** The uploaded avatar image, or null when there is none (the client then shows the default). */
  avatarDownload: Maybe<PresignedDownload>;
  createdAt: Maybe<Scalars['String']['output']>;
  email: Maybe<Scalars['String']['output']>;
  isSelf: Scalars['Boolean']['output'];
  role: Scalars['String']['output'];
  userId: Scalars['String']['output'];
  workspaceRoles: Array<OrganizationMemberWorkspace>;
  workspaces: Array<Scalars['String']['output']>;
};

export type OrganizationMemberWorkspace = {
  __typename: 'OrganizationMemberWorkspace';
  role: Scalars['String']['output'];
  workspaceId: Scalars['String']['output'];
};

export type OrganizationWorkspace = {
  __typename: 'OrganizationWorkspace';
  /** The uploaded avatar image, or null when there is none (the client then shows the default). */
  avatarDownload: Maybe<PresignedDownload>;
  id: Scalars['String']['output'];
  name: Scalars['String']['output'];
  plan: Scalars['String']['output'];
  primary: Scalars['Boolean']['output'];
  privacy: Scalars['String']['output'];
  slug: Scalars['String']['output'];
  viewerIsMember: Scalars['Boolean']['output'];
};

export type OtelIntegration = {
  __typename: 'OtelIntegration';
  ownerId: Maybe<Scalars['String']['output']>;
  provider: Maybe<Scalars['String']['output']>;
  url: Maybe<Scalars['String']['output']>;
};

export type OutboundIPs = {
  __typename: 'OutboundIPs';
  dedicatedIpId: Maybe<Scalars['String']['output']>;
  ips: Maybe<Array<Maybe<Scalars['String']['output']>>>;
  type: Maybe<Scalars['String']['output']>;
};

export type Owner = {
  __typename: 'Owner';
  customDomainCreateEligibility: CustomDomainCreateEligibility;
  id: Scalars['String']['output'];
  usage: OwnerUsage;
};

export type OwnerCustomDomainUsage = {
  __typename: 'OwnerCustomDomainUsage';
  isUnlimited: Scalars['Boolean']['output'];
  limit: Scalars['Int']['output'];
  monthlyCostUsd: Maybe<Scalars['String']['output']>;
  used: Scalars['Int']['output'];
};

export type OwnerNotificationSettings = {
  __typename: 'OwnerNotificationSettings';
  emailEnabled: Scalars['Boolean']['output'];
  notificationsToSend: Scalars['String']['output'];
  ownerId: Scalars['String']['output'];
  previewNotificationsEnabled: Scalars['Boolean']['output'];
  slackAvailable: Scalars['Boolean']['output'];
  slackBroken: Scalars['Boolean']['output'];
  slackChannelName: Maybe<Scalars['String']['output']>;
  slackConnected: Scalars['Boolean']['output'];
  slackEnabled: Scalars['Boolean']['output'];
  slackTeamName: Maybe<Scalars['String']['output']>;
};

export type OwnerNotificationSettingsInput = {
  emailEnabled?: InputMaybe<Scalars['Boolean']['input']>;
  /** none, failure or all. */
  notificationsToSend?: InputMaybe<Scalars['String']['input']>;
  /** Only false is accepted: bex has no preview environments. */
  previewNotificationsEnabled?: InputMaybe<Scalars['Boolean']['input']>;
};

export type OwnerUsage = {
  __typename: 'OwnerUsage';
  customDomains: Maybe<OwnerCustomDomainUsage>;
};

/** Why the last card offered was refused at binding: PREPAID_CARD (prepaid cards aren't accepted) or UNPAID_BALANCE (the card is linked to an unpaid balance). */
export enum PaymentMethodRejection {
  PrepaidCard = 'PREPAID_CARD',
  UnpaidBalance = 'UNPAID_BALANCE'
}

/** A workspace's Build Pipeline settings (w6/m309): Render's Workspace Settings → Build Pipeline. */
export type PipelineSettings = {
  __typename: 'PipelineSettings';
  spendLimitUsd: Maybe<Scalars['String']['output']>;
  workspaceId: Scalars['String']['output'];
};

export type PostgresAdminApp = {
  __typename: 'PostgresAdminApp';
  diskMonthlyUsd: Maybe<Scalars['String']['output']>;
  diskSizeGB: Maybe<Scalars['Int']['output']>;
  id: Maybe<Scalars['String']['output']>;
  monthlyUsd: Maybe<Scalars['String']['output']>;
  name: Maybe<Scalars['String']['output']>;
  plan: Maybe<Scalars['String']['output']>;
  service: Maybe<Service>;
};

export type PostgresConnectionInfo = {
  __typename: 'PostgresConnectionInfo';
  externalCertificate: Maybe<Scalars['String']['output']>;
  externalCertificateReason: Maybe<Scalars['String']['output']>;
  externalConnectionPoolString: Maybe<Scalars['String']['output']>;
  externalConnectionString: Maybe<Scalars['String']['output']>;
  internalConnectionPoolString: Maybe<Scalars['String']['output']>;
  internalConnectionString: Maybe<Scalars['String']['output']>;
  password: Maybe<Scalars['String']['output']>;
  psqlCommand: Maybe<Scalars['String']['output']>;
  readReplicaConnectionStrings: Maybe<Array<Maybe<ReplicaConnectionStrings>>>;
  serverCaCertificate: Maybe<Scalars['String']['output']>;
};

export type PresignedDownload = {
  __typename: 'PresignedDownload';
  url: Scalars['String']['output'];
};

export type PresignedUpload = {
  __typename: 'PresignedUpload';
  url: Scalars['String']['output'];
  verb: Scalars['String']['output'];
};

export type Project = {
  __typename: 'Project';
  createdAt: Maybe<Scalars['String']['output']>;
  databaseIds: Maybe<Array<Maybe<Scalars['String']['output']>>>;
  environmentIds: Maybe<Array<Maybe<Scalars['String']['output']>>>;
  id: Maybe<Scalars['String']['output']>;
  keyValueIds: Maybe<Array<Maybe<Scalars['String']['output']>>>;
  name: Maybe<Scalars['String']['output']>;
  ownerId: Maybe<Scalars['String']['output']>;
  serviceIds: Maybe<Array<Maybe<Scalars['String']['output']>>>;
  updatedAt: Maybe<Scalars['String']['output']>;
};

export type ProjectEnvironmentInput = {
  name: Scalars['String']['input'];
};

export type ProjectMetricResource = {
  __typename: 'ProjectMetricResource';
  environmentId: Maybe<Scalars['String']['output']>;
  id: Scalars['String']['output'];
  name: Scalars['String']['output'];
  status: Scalars['String']['output'];
  type: Scalars['String']['output'];
};

export type ProjectMetrics = {
  __typename: 'ProjectMetrics';
  resources: Array<ProjectMetricResource>;
  series: Array<MetricSeries>;
};

export type ProjectMetricsQueryInput = {
  end?: InputMaybe<Scalars['String']['input']>;
  filterDocument?: InputMaybe<Scalars['JSONObject']['input']>;
  /** Render's metrics-view group-by: RESOURCE (default; one series per resource), STATUS_CODE (HTTP_REQUESTS only) or NONE (one series for the view; not HTTP_LATENCY). */
  groupBy?: InputMaybe<Scalars['String']['input']>;
  /** CPU, MEMORY, INSTANCES, HTTP_REQUESTS, HTTP_LATENCY or BANDWIDTH. */
  name: Scalars['String']['input'];
  parameters?: InputMaybe<Array<InputMaybe<MetricsParameterInput>>>;
  project: Scalars['String']['input'];
  /** A Render region to keep only the resources that read it back. Omitted reads every resource the view keeps, whatever regions they name (every region maps to one data center, ADR128). */
  region?: InputMaybe<Scalars['String']['input']>;
  resolution?: InputMaybe<Scalars['Int']['input']>;
  start?: InputMaybe<Scalars['String']['input']>;
};

export type ProvisionedOrganizationApiToken = {
  __typename: 'ProvisionedOrganizationAPIToken';
  token: Scalars['String']['output'];
};

export type PushEventUrgency = {
  __typename: 'PushEventUrgency';
  event: PushNotificationEvent;
  sent: Scalars['Boolean']['output'];
  urgency: PushNotificationUrgency;
};

export type PushNotification = {
  __typename: 'PushNotification';
  body: Scalars['String']['output'];
  createdAt: Scalars['String']['output'];
  deepLink: Scalars['String']['output'];
  event: PushNotificationEvent;
  id: Scalars['String']['output'];
  occurredAt: Scalars['String']['output'];
  readAt: Maybe<Scalars['String']['output']>;
  resourceId: Scalars['String']['output'];
  resourceKind: Scalars['String']['output'];
  title: Scalars['String']['output'];
  urgency: PushNotificationUrgency;
};

export type PushNotificationClockRange = {
  __typename: 'PushNotificationClockRange';
  end: Scalars['String']['output'];
  start: Scalars['String']['output'];
  weekdays: Array<PushNotificationWeekday>;
};

export type PushNotificationClockRangeInput = {
  end: Scalars['String']['input'];
  start: Scalars['String']['input'];
  weekdays: Array<PushNotificationWeekday>;
};

export enum PushNotificationEvent {
  AgentAutomationPaused = 'AGENT_AUTOMATION_PAUSED',
  AgentFailed = 'AGENT_FAILED',
  AgentNeedsDecision = 'AGENT_NEEDS_DECISION',
  AgentPrReady = 'AGENT_PR_READY',
  CronFailed = 'CRON_FAILED',
  DeployFailed = 'DEPLOY_FAILED',
  DeployStarted = 'DEPLOY_STARTED',
  DeploySucceeded = 'DEPLOY_SUCCEEDED',
  KeyValueAvailable = 'KEY_VALUE_AVAILABLE',
  KeyValueUnhealthy = 'KEY_VALUE_UNHEALTHY',
  PostgresAvailable = 'POSTGRES_AVAILABLE',
  PostgresBackupFailed = 'POSTGRES_BACKUP_FAILED',
  PostgresRestoreFailed = 'POSTGRES_RESTORE_FAILED',
  PostgresUnavailable = 'POSTGRES_UNAVAILABLE',
  PostgresUpgradeFailed = 'POSTGRES_UPGRADE_FAILED',
  ServerAvailable = 'SERVER_AVAILABLE',
  ServerFailed = 'SERVER_FAILED',
  ServiceResumed = 'SERVICE_RESUMED',
  ServiceSuspended = 'SERVICE_SUSPENDED'
}

export type PushNotificationServiceOverride = {
  __typename: 'PushNotificationServiceOverride';
  enabled: Maybe<Scalars['Boolean']['output']>;
  events: Maybe<Array<PushNotificationEvent>>;
  minimumUrgency: Maybe<PushNotificationUrgency>;
  serviceId: Scalars['String']['output'];
};

export type PushNotificationServiceOverrideInput = {
  enabled?: InputMaybe<Scalars['Boolean']['input']>;
  events?: InputMaybe<Array<PushNotificationEvent>>;
  minimumUrgency?: InputMaybe<PushNotificationUrgency>;
  serviceId: Scalars['String']['input'];
};

export type PushNotificationSettings = {
  __typename: 'PushNotificationSettings';
  enabled: Scalars['Boolean']['output'];
  events: Array<PushNotificationEvent>;
  maxDeferralSeconds: Scalars['Int']['output'];
  minimumUrgency: PushNotificationUrgency;
  quietHours: Array<PushNotificationClockRange>;
  serviceOverrides: Array<PushNotificationServiceOverride>;
  timeZone: Scalars['String']['output'];
  workingHours: Array<PushNotificationClockRange>;
};

export type PushNotificationSettingsInput = {
  enabled: Scalars['Boolean']['input'];
  events: Array<PushNotificationEvent>;
  maxDeferralSeconds: Scalars['Int']['input'];
  minimumUrgency: PushNotificationUrgency;
  quietHours: Array<PushNotificationClockRangeInput>;
  serviceOverrides: Array<PushNotificationServiceOverrideInput>;
  timeZone: Scalars['String']['input'];
  workingHours: Array<PushNotificationClockRangeInput>;
};

export enum PushNotificationUrgency {
  Critical = 'CRITICAL',
  Important = 'IMPORTANT',
  Routine = 'ROUTINE'
}

export enum PushNotificationWeekday {
  Friday = 'FRIDAY',
  Monday = 'MONDAY',
  Saturday = 'SATURDAY',
  Sunday = 'SUNDAY',
  Thursday = 'THURSDAY',
  Tuesday = 'TUESDAY',
  Wednesday = 'WEDNESDAY'
}

export type Query = {
  __typename: 'Query';
  /** Metadata for the caller's personal API keys across their workspaces. */
  accountApiKeys: Array<AccountApiKey>;
  accountDeletionPreview: Maybe<AccountDeletionPreview>;
  /** Two-factor enrollment and the names of workspaces or organizations that require it for the signed-in account. */
  accountTwoFactorRequirements: AccountTwoFactorRequirements;
  /** One agent attachment with a fresh 15-minute downloadUrl (ADR095). */
  agentAttachment: Maybe<AgentAttachment>;
  /** One automation by aut- id or name. */
  agentAutomation: AgentAutomation;
  /** An automation's runs, newest first. */
  agentAutomationRuns: AgentAutomationRunList;
  /** The workspace's agent automations, newest first. mine keeps the caller's own. */
  agentAutomations: AgentAutomationList;
  /** The workspace's agent environment, readable by every member. Its agent-model spend figures, caps and trust tier are billing details: null for a caller who may not view billing (a Contributor, a Viewer, or an API key whose grant lacks Workspaces Read), who still reads agentModelSpendCapReached and billingBalanceDue. */
  agentEnvironment: AgentEnvironment;
  /** One repository environment build with its redacted log. */
  agentRepoEnvironmentBuild: AgentRepoEnvironmentBuild;
  /** A repository's environment builds, newest first (the last 20). */
  agentRepoEnvironmentBuilds: AgentRepoEnvironmentBuildList;
  /** The workspace's repository environments (setup steps and checks). */
  agentRepoEnvironments: AgentRepoEnvironmentList;
  /** The workspace's agent secrets, names only. */
  agentSecrets: AgentSecretList;
  agentSession: Maybe<AgentSession>;
  /** A session's attachments oldest first; cursor is the previous page's last id. */
  agentSessionAttachments: Array<AgentAttachment>;
  agentSessionCapabilities: AgentSessionCapabilities;
  agentSessionModelCost: AgentSessionModelCost;
  /** The complete output of one tool call whose transcript part is flagged fullOutput (w10/m18). Not found when no full copy was kept. */
  agentSessionToolOutput: AgentSessionToolOutput;
  agentSessionTranscript: AgentSessionTranscriptPage;
  agentSessionTree: AgentSessionTree;
  agentSessions: Array<AgentSession>;
  /** One workspace skill by skl- id or name, with its body and SKILL.md. */
  agentSkill: AgentSkill;
  /** One saved version of a workspace skill with its content and the diff against the previous version. */
  agentSkillVersion: AgentSkillVersion;
  /** A workspace skill's saved versions, newest first, without content. id is a skl- id or name. */
  agentSkillVersions: AgentSkillVersionList;
  /** The workspace's skills for cloud agents, without bodies. */
  agentSkills: AgentSkillList;
  apiKeyPermissionCatalog: Array<ApiKeyPermissionArea>;
  apiKeys: Maybe<Array<Maybe<ApiKey>>>;
  auditLogs: Maybe<Array<Maybe<AuditLog>>>;
  autoscalingConfig: Maybe<Autoscaling>;
  /** A one-time URL to upload an account's or a workspace's avatar to (PUT, exactly avatarSizeBytes of PNG or JPEG, within 10 minutes). The account's own, or a workspace's as its Admin. */
  avatarPresignedUpload: PresignedUpload;
  blueprint: Maybe<Blueprint>;
  blueprintNameExists: Scalars['Boolean']['output'];
  blueprintPlannedSync: Maybe<BlueprintPlannedSync>;
  blueprintPreview: Maybe<BlueprintPreview>;
  blueprintSync: Maybe<BlueprintSyncDetail>;
  blueprintSyncs: Maybe<Array<Maybe<BlueprintSync>>>;
  blueprints: Maybe<Array<Maybe<Blueprint>>>;
  build: Maybe<Build>;
  buildSource: Maybe<BuildSource>;
  buildSources: Maybe<Array<Maybe<BuildSource>>>;
  builds: Maybe<Array<Maybe<Build>>>;
  cronJobRun: Maybe<CronRun>;
  cronJobRuns: Maybe<Array<Maybe<CronRun>>>;
  customDomain: Maybe<CustomDomain>;
  customDomainCountsByService: Array<CustomDomainServiceCount>;
  customDomains: Maybe<Array<Maybe<CustomDomain>>>;
  database: Maybe<Database>;
  databaseActions: Array<ActionDecision>;
  databaseConnectionInfo: Maybe<PostgresConnectionInfo>;
  databaseCredentials: Maybe<Array<Maybe<DatabaseCredential>>>;
  /** A managed Postgres's events, newest first, as Render's databaseEvents. Without after, returns the last hour. */
  databaseEvents: DatabaseEventsPage;
  databaseExports: Maybe<Array<Maybe<DatabaseExport>>>;
  databaseExtensions: Maybe<Array<DatabaseExtension>>;
  databaseInstanceTypes: Maybe<Array<Maybe<DatabaseInstanceType>>>;
  databaseIpAllowList: Maybe<Array<Maybe<Scalars['String']['output']>>>;
  databaseLogs: Maybe<Array<Maybe<DatabaseLogEntry>>>;
  databaseParameterOverrides: Maybe<Array<Maybe<DatabaseParameterOverride>>>;
  databaseParameterSpec: Maybe<Array<Maybe<DatabaseParameterSpec>>>;
  databaseProcesses: Maybe<Array<Maybe<DatabaseProcess>>>;
  databaseRecoveryInfo: Maybe<DatabaseRecoveryInfo>;
  databaseSizes: Maybe<DatabaseSizes>;
  databaseTableScans: Maybe<Array<Maybe<DatabaseTableScan>>>;
  databaseTopQueries: Maybe<Array<Maybe<DatabaseTopQuery>>>;
  databaseUsers: Maybe<Array<Maybe<DatabaseUser>>>;
  databases: Maybe<Array<Maybe<Database>>>;
  datastoreMetrics: Maybe<Array<Maybe<MetricSeries>>>;
  defaultDataCenter: DataCenter;
  deploy: Maybe<Deploy>;
  deployActions: Array<ActionDecision>;
  deployHook: Maybe<DeployHook>;
  deploys: Maybe<Array<Maybe<Deploy>>>;
  disk: Maybe<Disk>;
  diskSnapshotHealth: Maybe<DiskSnapshotHealth>;
  diskSnapshots: Maybe<Array<Maybe<DiskSnapshot>>>;
  disks: Maybe<Array<Maybe<Disk>>>;
  /** Who requiring the given login methods in an organization would affect: people who would need to sign in again, API keys and SSH keys that would stop working (Owner only). usersToDowngrade is always empty: bex has no verified organization domains. */
  enforcedLoginCheck: EnforcedLoginCheck;
  envGroup: Maybe<EnvGroup>;
  envGroupActions: Array<ActionDecision>;
  envGroupSecretFile: Maybe<EnvGroupSecretFile>;
  envGroupVar: Maybe<EnvGroupVar>;
  envGroups: Maybe<Array<Maybe<EnvGroup>>>;
  envVars: Maybe<Array<Maybe<EnvVarWithCursor>>>;
  environment: Maybe<Environment>;
  environments: Maybe<Array<Maybe<Environment>>>;
  /** Whether the workspace has ever created a service, a Postgres or a Key Value, deleted ones included (w1/m686). */
  firstServiceCreationCompleted: Scalars['Boolean']['output'];
  generateBlueprint: Maybe<GeneratedBlueprint>;
  gitClaimSelection: Maybe<GitClaimSelection>;
  /** @deprecated A workspace can hold several GitHub connections (ADR078); use gitConnections. This returns the oldest connection only. */
  gitConnection: Maybe<GitConnection>;
  gitConnections: Maybe<Array<Maybe<GitConnection>>>;
  instanceTypes: Maybe<Array<Maybe<InstanceType>>>;
  isDeployableImage: IsDeployableImageResult;
  job: Maybe<Job>;
  jobs: Maybe<Array<Maybe<Job>>>;
  keyValue: Maybe<KeyValue>;
  keyValueActions: Array<ActionDecision>;
  keyValueConnectionInfo: Maybe<KeyValueConnectionInfo>;
  keyValueInstanceTypes: Maybe<Array<Maybe<KeyValueInstanceType>>>;
  keyValueIpAllowList: Maybe<Array<Maybe<Scalars['String']['output']>>>;
  keyValueLogs: Maybe<Array<Maybe<KeyValueLogEntry>>>;
  keyValues: Maybe<Array<Maybe<KeyValue>>>;
  logLabelValues: Maybe<Array<Scalars['String']['output']>>;
  logRetention: Maybe<LogRetention>;
  logStreamSettings: Maybe<LogStreamSettings>;
  logs: Maybe<LogList>;
  managedOidcRecommendedProviders: Array<Scalars['String']['output']>;
  metrics: Maybe<MetricsResult>;
  metricsFilters: Maybe<MetricsFiltersResult>;
  metricsPathFilterSuggestions: Maybe<MetricsPathFilterSuggestions>;
  metricsRetention: Maybe<MetricsRetention>;
  monthToDateBandwidth: Maybe<MonthToDateBandwidth>;
  notificationDeviceSubscriptions: Maybe<Array<Maybe<NotificationDeviceSubscription>>>;
  notificationInbox: Array<PushNotification>;
  notificationSettings: Maybe<NotificationSettings>;
  notificationWebPushSubscriptions: Maybe<Array<Maybe<NotificationWebPushSubscription>>>;
  objectAccessKeys: Maybe<Array<Maybe<ObjectAccessKey>>>;
  objectBucket: Maybe<ObjectBucket>;
  /** An organization member's login methods (pwd, google, github), whether they have signed in with each, and whether they have two-factor authentication (Org Owners). userID is the member's userId, usr-…. */
  orgUserAuthStatus: OrgUserAuthStatus;
  /** One organization the caller belongs to, by id (or organizationId, Render's name for it). */
  organization: Maybe<Organization>;
  organizationAuditLogs: Maybe<Array<Maybe<AuditLog>>>;
  organizationInvitePreview: Maybe<OrganizationInvitePreview>;
  organizationInvites: Array<OrganizationInvite>;
  /** Who turning a login requirement on for an organization would block in any of its workspaces, with what the org already requires (Owner only). */
  organizationLoginRequirementImpact: LoginRequirementImpact;
  organizationMembers: Array<OrganizationMember>;
  organizations: Array<Organization>;
  otelIntegrationForOwner: Maybe<OtelIntegration>;
  owner: Maybe<Owner>;
  ownerLogStreamEligability: Maybe<LogStreamEligibility>;
  ownerNotificationSettings: OwnerNotificationSettings;
  pipelineSettings: Maybe<PipelineSettings>;
  postgresAdminApps: Maybe<Array<Maybe<PostgresAdminApp>>>;
  project: Maybe<Project>;
  projectMetrics: Maybe<ProjectMetrics>;
  projects: Maybe<Array<Maybe<Project>>>;
  pushEventUrgencies: Array<PushEventUrgency>;
  pushNotificationSettings: Maybe<PushNotificationSettings>;
  pushNotificationsAvailable: Scalars['Boolean']['output'];
  registryCredential: Maybe<RegistryCredential>;
  registryCredentials: Maybe<Array<Maybe<RegistryCredential>>>;
  repoBranches: Maybe<Array<Maybe<Scalars['String']['output']>>>;
  repoBranchesNamed: Maybe<Array<Scalars['String']['output']>>;
  repoRuntimeDetection: Maybe<RepoRuntimeDetection>;
  repos: Maybe<Array<Maybe<Repo>>>;
  rollbackComparison: Maybe<RollbackComparison>;
  routerAvailable: Maybe<Scalars['Boolean']['output']>;
  routerOverview: Maybe<RouterOverview>;
  sandbox: Maybe<Sandbox>;
  sandboxBuildSources: SandboxBuildSourcePage;
  sandboxEvents: SandboxEventPage;
  sandboxExecution: Maybe<SandboxExecution>;
  sandboxExecutions: Maybe<Array<Maybe<SandboxExecution>>>;
  sandboxGroup: Maybe<SandboxGroup>;
  sandboxGroupCredential: Maybe<SandboxGroupCredential>;
  sandboxGroupCredentialVersions: Maybe<Array<SandboxGroupCredentialVersion>>;
  sandboxGroupCredentials: Maybe<Array<SandboxGroupCredential>>;
  sandboxGroupRuns: SandboxGroupRuns;
  sandboxGroups: Maybe<Array<Maybe<SandboxGroup>>>;
  sandboxImage: Maybe<SandboxImage>;
  sandboxImages: Maybe<Array<Maybe<SandboxImage>>>;
  sandboxSnapshot: Maybe<SandboxSnapshot>;
  sandboxSnapshots: Maybe<Array<Maybe<SandboxSnapshot>>>;
  sandboxSnapshotsForGroup: SandboxSnapshotPage;
  sandboxes: Maybe<Array<Maybe<Sandbox>>>;
  sandboxesForGroup: SandboxesForGroupPage;
  savedSearch: Maybe<SavedSearch>;
  savedSearches: Array<SavedSearch>;
  secretFiles: Maybe<Array<Maybe<SecretFileWithCursor>>>;
  server: Maybe<Service>;
  serverActions: Array<ActionDecision>;
  service: Maybe<Service>;
  serviceEvent: Maybe<ServiceEvent>;
  /** Service activity, newest first. Without startTime, returns the last hour; pass an explicit range for older history. */
  serviceEvents: Maybe<Array<Maybe<ServiceEvent>>>;
  serviceInstances: Maybe<Array<Maybe<ServiceInstance>>>;
  serviceNameAvailable: Maybe<NameAvailability>;
  services: Maybe<Array<Maybe<Service>>>;
  servicesForRegistryCredential: Maybe<Array<Maybe<RegistryCredentialService>>>;
  session: Session;
  sshKeys: Maybe<Array<Maybe<SshKey>>>;
  unreadPushNotificationCount: Scalars['Int']['output'];
  usage: Maybe<UsageSummary>;
  user: Maybe<User>;
  validateBlueprint: Maybe<BlueprintValidation>;
  validateRegistryCredentialUpdate: Maybe<RegistryCredentialUpdateValidation>;
  viewerCapabilities: Maybe<ViewerCapabilities>;
  viewerOrganizationInvites: Array<ReceivedOrganizationInvite>;
  viewerWorkspaceInvites: Array<ReceivedWorkspaceInvite>;
  webPushAvailable: Scalars['Boolean']['output'];
  webPushVapidPublicKey: Maybe<Scalars['String']['output']>;
  webhookDeliveries: Maybe<Array<Maybe<WebhookDelivery>>>;
  webhookEndpoint: Maybe<WebhookEndpoint>;
  webhookEndpoints: Maybe<Array<Maybe<WebhookEndpoint>>>;
  webhookEventTypes: Maybe<Array<Maybe<Scalars['String']['output']>>>;
  workspace: Maybe<Workspace>;
  workspaceBillingEmail: Maybe<WorkspaceBillingEmail>;
  workspaceBillingInfo: Maybe<WorkspaceBillingInfo>;
  workspaceBillingReadiness: Maybe<WorkspaceBillingReadiness>;
  workspaceCreationAttempt: Maybe<WorkspaceCreationAttempt>;
  workspaceCreationPolicy: Maybe<WorkspaceCreationPolicy>;
  workspaceEnvironments: Maybe<Array<Maybe<Environment>>>;
  workspaceInvitePreview: Maybe<WorkspaceInvitePreview>;
  workspaceInvites: Maybe<Array<Maybe<WorkspaceInvite>>>;
  workspaceLimits: Maybe<ResourceLimits>;
  /** Who turning a login requirement on in a workspace would block, with what the workspace already requires (admin only). */
  workspaceLoginRequirementImpact: LoginRequirementImpact;
  workspaceMembers: Maybe<Array<Maybe<WorkspaceMember>>>;
  /** The workspace's members who do not meet a login requirement right now, by the enforcement gate's own check (admin only). */
  workspaceNonCompliantMembers: Array<NonCompliantMember>;
  /** What would keep changeWorkspacePlan from moving the workspace to plan, by its own checks; empty when nothing would (admin only). */
  workspacePlanChangeBlockers: Array<WorkspacePlanChangeBlocker>;
  /** What moving the workspace to plan changes for it (empty on an upgrade or the same plan; admin only). */
  workspacePlanChangeEffects: Array<WorkspacePlanChangeEffect>;
  workspaceSeatUsage: Maybe<WorkspaceSeatUsage>;
  workspaces: Maybe<Array<Maybe<Workspace>>>;
};


export type QueryAgentAttachmentArgs = {
  id: Scalars['String']['input'];
};


export type QueryAgentAutomationArgs = {
  id: Scalars['String']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type QueryAgentAutomationRunsArgs = {
  cursor?: InputMaybe<Scalars['String']['input']>;
  id: Scalars['String']['input'];
  limit?: InputMaybe<Scalars['Int']['input']>;
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type QueryAgentAutomationsArgs = {
  cursor?: InputMaybe<Scalars['String']['input']>;
  limit?: InputMaybe<Scalars['Int']['input']>;
  mine?: InputMaybe<Scalars['Boolean']['input']>;
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type QueryAgentEnvironmentArgs = {
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type QueryAgentRepoEnvironmentBuildArgs = {
  id: Scalars['String']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type QueryAgentRepoEnvironmentBuildsArgs = {
  ownerId?: InputMaybe<Scalars['String']['input']>;
  repo: Scalars['String']['input'];
};


export type QueryAgentRepoEnvironmentsArgs = {
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type QueryAgentSecretsArgs = {
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type QueryAgentSessionArgs = {
  id: Scalars['String']['input'];
};


export type QueryAgentSessionAttachmentsArgs = {
  cursor?: InputMaybe<Scalars['String']['input']>;
  direction?: InputMaybe<Scalars['String']['input']>;
  id: Scalars['String']['input'];
  limit?: InputMaybe<Scalars['Int']['input']>;
  turn?: InputMaybe<Scalars['Int']['input']>;
};


export type QueryAgentSessionCapabilitiesArgs = {
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type QueryAgentSessionModelCostArgs = {
  id: Scalars['String']['input'];
};


export type QueryAgentSessionToolOutputArgs = {
  id: Scalars['String']['input'];
  toolCallId: Scalars['String']['input'];
  turn: Scalars['Int']['input'];
};


export type QueryAgentSessionTranscriptArgs = {
  afterSeq?: InputMaybe<Scalars['Int']['input']>;
  id: Scalars['String']['input'];
  limit?: InputMaybe<Scalars['Int']['input']>;
};


export type QueryAgentSessionTreeArgs = {
  id: Scalars['String']['input'];
};


export type QueryAgentSessionsArgs = {
  archived?: InputMaybe<Scalars['String']['input']>;
  automationId?: InputMaybe<Scalars['String']['input']>;
  createdAfter?: InputMaybe<Scalars['String']['input']>;
  createdBefore?: InputMaybe<Scalars['String']['input']>;
  createdBy?: InputMaybe<Array<Scalars['String']['input']>>;
  cursor?: InputMaybe<Scalars['String']['input']>;
  limit?: InputMaybe<Scalars['Int']['input']>;
  mine?: InputMaybe<Scalars['Boolean']['input']>;
  ownerId?: InputMaybe<Scalars['String']['input']>;
  parentSessionId?: InputMaybe<Scalars['String']['input']>;
  phases?: InputMaybe<Array<Scalars['String']['input']>>;
  prStates?: InputMaybe<Array<Scalars['String']['input']>>;
  repo?: InputMaybe<Scalars['String']['input']>;
  states?: InputMaybe<Array<Scalars['String']['input']>>;
  tag?: InputMaybe<Scalars['String']['input']>;
};


export type QueryAgentSkillArgs = {
  ownerId?: InputMaybe<Scalars['String']['input']>;
  skill: Scalars['String']['input'];
};


export type QueryAgentSkillVersionArgs = {
  id: Scalars['String']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
  version: Scalars['Int']['input'];
};


export type QueryAgentSkillVersionsArgs = {
  cursor?: InputMaybe<Scalars['String']['input']>;
  id: Scalars['String']['input'];
  limit?: InputMaybe<Scalars['Int']['input']>;
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type QueryAgentSkillsArgs = {
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type QueryApiKeyPermissionCatalogArgs = {
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type QueryApiKeysArgs = {
  allMembers?: InputMaybe<Scalars['Boolean']['input']>;
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type QueryAuditLogsArgs = {
  cursor?: InputMaybe<Scalars['String']['input']>;
  direction?: InputMaybe<Scalars['String']['input']>;
  endTime?: InputMaybe<Scalars['String']['input']>;
  limit?: InputMaybe<Scalars['Int']['input']>;
  ownerId: Scalars['String']['input'];
  startTime?: InputMaybe<Scalars['String']['input']>;
};


export type QueryAutoscalingConfigArgs = {
  id: Scalars['String']['input'];
};


export type QueryAvatarPresignedUploadArgs = {
  avatarOwnerId: Scalars['String']['input'];
  avatarSizeBytes: Scalars['Int']['input'];
  avatarType: AvatarType;
};


export type QueryBlueprintArgs = {
  id: Scalars['String']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type QueryBlueprintNameExistsArgs = {
  blueprintId?: InputMaybe<Scalars['String']['input']>;
  name: Scalars['String']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type QueryBlueprintPlannedSyncArgs = {
  id: Scalars['String']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type QueryBlueprintPreviewArgs = {
  blueprintId?: InputMaybe<Scalars['String']['input']>;
  branch?: InputMaybe<Scalars['String']['input']>;
  commitId?: InputMaybe<Scalars['String']['input']>;
  existingResources?: InputMaybe<Scalars['String']['input']>;
  name?: InputMaybe<Scalars['String']['input']>;
  ownerId?: InputMaybe<Scalars['String']['input']>;
  path?: InputMaybe<Scalars['String']['input']>;
  repo: Scalars['String']['input'];
};


export type QueryBlueprintSyncArgs = {
  id: Scalars['String']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
  syncId: Scalars['String']['input'];
};


export type QueryBlueprintSyncsArgs = {
  cursor?: InputMaybe<Scalars['String']['input']>;
  id: Scalars['String']['input'];
  limit?: InputMaybe<Scalars['Int']['input']>;
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type QueryBlueprintsArgs = {
  cursor?: InputMaybe<Scalars['String']['input']>;
  limit?: InputMaybe<Scalars['Int']['input']>;
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type QueryBuildArgs = {
  buildSourceId: Scalars['String']['input'];
  id: Scalars['String']['input'];
};


export type QueryBuildSourceArgs = {
  id: Scalars['String']['input'];
};


export type QueryBuildSourcesArgs = {
  createdAfter?: InputMaybe<Scalars['String']['input']>;
  createdBefore?: InputMaybe<Scalars['String']['input']>;
  cursor?: InputMaybe<Scalars['String']['input']>;
  limit?: InputMaybe<Scalars['Int']['input']>;
  name?: InputMaybe<Array<Scalars['String']['input']>>;
  ownerId?: InputMaybe<Scalars['String']['input']>;
  projectId?: InputMaybe<Scalars['String']['input']>;
  updatedAfter?: InputMaybe<Scalars['String']['input']>;
  updatedBefore?: InputMaybe<Scalars['String']['input']>;
};


export type QueryBuildsArgs = {
  buildSourceId: Scalars['String']['input'];
  cursor?: InputMaybe<Scalars['String']['input']>;
  limit?: InputMaybe<Scalars['Int']['input']>;
};


export type QueryCronJobRunArgs = {
  runId: Scalars['String']['input'];
  serviceId: Scalars['String']['input'];
};


export type QueryCronJobRunsArgs = {
  cursor?: InputMaybe<Scalars['String']['input']>;
  limit?: InputMaybe<Scalars['Int']['input']>;
  serviceId: Scalars['String']['input'];
};


export type QueryCustomDomainArgs = {
  confirm?: InputMaybe<Scalars['String']['input']>;
  id: Scalars['String']['input'];
  name: Scalars['String']['input'];
};


export type QueryCustomDomainCountsByServiceArgs = {
  limit?: InputMaybe<Scalars['Int']['input']>;
  ownerId: Scalars['String']['input'];
};


export type QueryCustomDomainsArgs = {
  createdAfter?: InputMaybe<Scalars['String']['input']>;
  createdBefore?: InputMaybe<Scalars['String']['input']>;
  cursor?: InputMaybe<Scalars['String']['input']>;
  domainType?: InputMaybe<Scalars['String']['input']>;
  id: Scalars['String']['input'];
  limit?: InputMaybe<Scalars['Int']['input']>;
  name?: InputMaybe<Array<Scalars['String']['input']>>;
  verificationStatus?: InputMaybe<Scalars['String']['input']>;
};


export type QueryDatabaseArgs = {
  id: Scalars['String']['input'];
};


export type QueryDatabaseActionsArgs = {
  id: Scalars['String']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type QueryDatabaseConnectionInfoArgs = {
  id: Scalars['String']['input'];
};


export type QueryDatabaseCredentialsArgs = {
  id: Scalars['String']['input'];
};


export type QueryDatabaseEventsArgs = {
  after?: InputMaybe<Scalars['String']['input']>;
  before?: InputMaybe<Scalars['String']['input']>;
  databaseId: Scalars['String']['input'];
  descending?: InputMaybe<Scalars['Boolean']['input']>;
  include?: InputMaybe<Array<Scalars['String']['input']>>;
  limit?: InputMaybe<Scalars['Int']['input']>;
};


export type QueryDatabaseExportsArgs = {
  id: Scalars['String']['input'];
};


export type QueryDatabaseExtensionsArgs = {
  id: Scalars['String']['input'];
};


export type QueryDatabaseIpAllowListArgs = {
  id: Scalars['String']['input'];
};


export type QueryDatabaseLogsArgs = {
  cursor?: InputMaybe<Scalars['String']['input']>;
  direction?: InputMaybe<Scalars['String']['input']>;
  endTime?: InputMaybe<Scalars['String']['input']>;
  id: Scalars['String']['input'];
  instance?: InputMaybe<Array<InputMaybe<Scalars['String']['input']>>>;
  limit?: InputMaybe<Scalars['Int']['input']>;
  startTime?: InputMaybe<Scalars['String']['input']>;
  text?: InputMaybe<Scalars['String']['input']>;
};


export type QueryDatabaseParameterOverridesArgs = {
  id: Scalars['String']['input'];
};


export type QueryDatabaseParameterSpecArgs = {
  id: Scalars['String']['input'];
};


export type QueryDatabaseProcessesArgs = {
  id: Scalars['String']['input'];
};


export type QueryDatabaseRecoveryInfoArgs = {
  id: Scalars['String']['input'];
};


export type QueryDatabaseSizesArgs = {
  id: Scalars['String']['input'];
};


export type QueryDatabaseTableScansArgs = {
  id: Scalars['String']['input'];
};


export type QueryDatabaseTopQueriesArgs = {
  id: Scalars['String']['input'];
};


export type QueryDatabaseUsersArgs = {
  id: Scalars['String']['input'];
};


export type QueryDatabasesArgs = {
  createdAfter?: InputMaybe<Scalars['String']['input']>;
  createdBefore?: InputMaybe<Scalars['String']['input']>;
  cursor?: InputMaybe<Scalars['String']['input']>;
  environmentId?: InputMaybe<Array<Scalars['String']['input']>>;
  limit?: InputMaybe<Scalars['Int']['input']>;
  name?: InputMaybe<Array<Scalars['String']['input']>>;
  ownerId?: InputMaybe<Scalars['String']['input']>;
  region?: InputMaybe<Array<Scalars['String']['input']>>;
  suspended?: InputMaybe<Array<Scalars['String']['input']>>;
  updatedAfter?: InputMaybe<Scalars['String']['input']>;
  updatedBefore?: InputMaybe<Scalars['String']['input']>;
};


export type QueryDatastoreMetricsArgs = {
  query: DatastoreMetricsQueryInput;
};


export type QueryDeployArgs = {
  deployId: Scalars['String']['input'];
  serviceId: Scalars['String']['input'];
};


export type QueryDeployActionsArgs = {
  ownerId?: InputMaybe<Scalars['String']['input']>;
  serviceId: Scalars['String']['input'];
};


export type QueryDeployHookArgs = {
  serviceId: Scalars['String']['input'];
};


export type QueryDeploysArgs = {
  createdAfter?: InputMaybe<Scalars['String']['input']>;
  createdBefore?: InputMaybe<Scalars['String']['input']>;
  cursor?: InputMaybe<Scalars['String']['input']>;
  finishedAfter?: InputMaybe<Scalars['String']['input']>;
  finishedBefore?: InputMaybe<Scalars['String']['input']>;
  limit?: InputMaybe<Scalars['Int']['input']>;
  serviceId: Scalars['String']['input'];
  status?: InputMaybe<Array<InputMaybe<Scalars['String']['input']>>>;
  updatedAfter?: InputMaybe<Scalars['String']['input']>;
  updatedBefore?: InputMaybe<Scalars['String']['input']>;
};


export type QueryDiskArgs = {
  id: Scalars['String']['input'];
};


export type QueryDiskSnapshotHealthArgs = {
  id: Scalars['String']['input'];
};


export type QueryDiskSnapshotsArgs = {
  id: Scalars['String']['input'];
};


export type QueryDisksArgs = {
  createdAfter?: InputMaybe<Scalars['String']['input']>;
  createdBefore?: InputMaybe<Scalars['String']['input']>;
  cursor?: InputMaybe<Scalars['String']['input']>;
  diskId?: InputMaybe<Array<Scalars['String']['input']>>;
  limit?: InputMaybe<Scalars['Int']['input']>;
  name?: InputMaybe<Array<Scalars['String']['input']>>;
  serviceId?: InputMaybe<Scalars['String']['input']>;
  updatedAfter?: InputMaybe<Scalars['String']['input']>;
  updatedBefore?: InputMaybe<Scalars['String']['input']>;
};


export type QueryEnforcedLoginCheckArgs = {
  loginTypes: Array<LoginType>;
  organizationId: Scalars['String']['input'];
};


export type QueryEnvGroupArgs = {
  id: Scalars['String']['input'];
};


export type QueryEnvGroupActionsArgs = {
  id: Scalars['String']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type QueryEnvGroupSecretFileArgs = {
  confirm?: InputMaybe<Scalars['String']['input']>;
  id: Scalars['String']['input'];
  name: Scalars['String']['input'];
};


export type QueryEnvGroupVarArgs = {
  confirm?: InputMaybe<Scalars['String']['input']>;
  id: Scalars['String']['input'];
  key: Scalars['String']['input'];
};


export type QueryEnvGroupsArgs = {
  createdAfter?: InputMaybe<Scalars['String']['input']>;
  createdBefore?: InputMaybe<Scalars['String']['input']>;
  cursor?: InputMaybe<Scalars['String']['input']>;
  environmentId?: InputMaybe<Array<Scalars['String']['input']>>;
  limit?: InputMaybe<Scalars['Int']['input']>;
  name?: InputMaybe<Array<Scalars['String']['input']>>;
  ownerId?: InputMaybe<Scalars['String']['input']>;
  updatedAfter?: InputMaybe<Scalars['String']['input']>;
  updatedBefore?: InputMaybe<Scalars['String']['input']>;
};


export type QueryEnvVarsArgs = {
  cursor?: InputMaybe<Scalars['String']['input']>;
  limit?: InputMaybe<Scalars['Int']['input']>;
  serviceId: Scalars['String']['input'];
};


export type QueryEnvironmentArgs = {
  id: Scalars['String']['input'];
};


export type QueryEnvironmentsArgs = {
  createdAfter?: InputMaybe<Scalars['String']['input']>;
  createdBefore?: InputMaybe<Scalars['String']['input']>;
  cursor?: InputMaybe<Scalars['String']['input']>;
  environmentId?: InputMaybe<Array<Scalars['String']['input']>>;
  limit?: InputMaybe<Scalars['Int']['input']>;
  name?: InputMaybe<Array<Scalars['String']['input']>>;
  projectId: Scalars['String']['input'];
  updatedAfter?: InputMaybe<Scalars['String']['input']>;
  updatedBefore?: InputMaybe<Scalars['String']['input']>;
};


export type QueryFirstServiceCreationCompletedArgs = {
  ownerId: Scalars['String']['input'];
};


export type QueryGenerateBlueprintArgs = {
  envGroupIds?: InputMaybe<Array<InputMaybe<Scalars['String']['input']>>>;
  keyValueIds?: InputMaybe<Array<InputMaybe<Scalars['String']['input']>>>;
  ownerId?: InputMaybe<Scalars['String']['input']>;
  postgresIds?: InputMaybe<Array<InputMaybe<Scalars['String']['input']>>>;
  serviceIds?: InputMaybe<Array<InputMaybe<Scalars['String']['input']>>>;
};


export type QueryGitClaimSelectionArgs = {
  id: Scalars['String']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type QueryGitConnectionArgs = {
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type QueryGitConnectionsArgs = {
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type QueryIsDeployableImageArgs = {
  externalImageReference: ExternalImageReferenceInput;
};


export type QueryJobArgs = {
  jobId: Scalars['String']['input'];
  serviceId: Scalars['String']['input'];
};


export type QueryJobsArgs = {
  createdAfter?: InputMaybe<Scalars['String']['input']>;
  createdBefore?: InputMaybe<Scalars['String']['input']>;
  cursor?: InputMaybe<Scalars['String']['input']>;
  finishedAfter?: InputMaybe<Scalars['String']['input']>;
  finishedBefore?: InputMaybe<Scalars['String']['input']>;
  limit?: InputMaybe<Scalars['Int']['input']>;
  serviceId: Scalars['String']['input'];
  startedAfter?: InputMaybe<Scalars['String']['input']>;
  startedBefore?: InputMaybe<Scalars['String']['input']>;
  status?: InputMaybe<Array<InputMaybe<Scalars['String']['input']>>>;
};


export type QueryKeyValueArgs = {
  id: Scalars['String']['input'];
};


export type QueryKeyValueActionsArgs = {
  id: Scalars['String']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type QueryKeyValueConnectionInfoArgs = {
  id: Scalars['String']['input'];
};


export type QueryKeyValueIpAllowListArgs = {
  id: Scalars['String']['input'];
};


export type QueryKeyValueLogsArgs = {
  cursor?: InputMaybe<Scalars['String']['input']>;
  direction?: InputMaybe<Scalars['String']['input']>;
  endTime?: InputMaybe<Scalars['String']['input']>;
  id: Scalars['String']['input'];
  instance?: InputMaybe<Array<InputMaybe<Scalars['String']['input']>>>;
  limit?: InputMaybe<Scalars['Int']['input']>;
  startTime?: InputMaybe<Scalars['String']['input']>;
  text?: InputMaybe<Scalars['String']['input']>;
};


export type QueryKeyValuesArgs = {
  createdAfter?: InputMaybe<Scalars['String']['input']>;
  createdBefore?: InputMaybe<Scalars['String']['input']>;
  cursor?: InputMaybe<Scalars['String']['input']>;
  environmentId?: InputMaybe<Array<Scalars['String']['input']>>;
  limit?: InputMaybe<Scalars['Int']['input']>;
  name?: InputMaybe<Array<Scalars['String']['input']>>;
  ownerId?: InputMaybe<Scalars['String']['input']>;
  region?: InputMaybe<Array<Scalars['String']['input']>>;
  suspended?: InputMaybe<Array<Scalars['String']['input']>>;
  updatedAfter?: InputMaybe<Scalars['String']['input']>;
  updatedBefore?: InputMaybe<Scalars['String']['input']>;
};


export type QueryLogLabelValuesArgs = {
  build?: InputMaybe<Array<Scalars['String']['input']>>;
  direction?: InputMaybe<Scalars['String']['input']>;
  endTime?: InputMaybe<Scalars['String']['input']>;
  environment?: InputMaybe<Scalars['String']['input']>;
  filterDocument?: InputMaybe<Scalars['JSONObject']['input']>;
  host?: InputMaybe<Array<Scalars['String']['input']>>;
  instance?: InputMaybe<Array<Scalars['String']['input']>>;
  label: Scalars['String']['input'];
  level?: InputMaybe<Array<Scalars['String']['input']>>;
  limit?: InputMaybe<Scalars['Int']['input']>;
  method?: InputMaybe<Array<Scalars['String']['input']>>;
  path?: InputMaybe<Array<Scalars['String']['input']>>;
  project?: InputMaybe<Scalars['String']['input']>;
  region?: InputMaybe<Scalars['String']['input']>;
  resource?: InputMaybe<Scalars['String']['input']>;
  sandbox?: InputMaybe<Array<Scalars['String']['input']>>;
  startTime?: InputMaybe<Scalars['String']['input']>;
  statusCode?: InputMaybe<Array<Scalars['String']['input']>>;
  text?: InputMaybe<Scalars['String']['input']>;
  textMode?: InputMaybe<Scalars['String']['input']>;
  type?: InputMaybe<Scalars['String']['input']>;
};


export type QueryLogRetentionArgs = {
  resource: Scalars['String']['input'];
};


export type QueryLogStreamSettingsArgs = {
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type QueryLogsArgs = {
  build?: InputMaybe<Array<Scalars['String']['input']>>;
  deployId?: InputMaybe<Scalars['String']['input']>;
  direction?: InputMaybe<Scalars['String']['input']>;
  endTime?: InputMaybe<Scalars['String']['input']>;
  environment?: InputMaybe<Scalars['String']['input']>;
  filterDocument?: InputMaybe<Scalars['JSONObject']['input']>;
  host?: InputMaybe<Array<Scalars['String']['input']>>;
  instance?: InputMaybe<Array<Scalars['String']['input']>>;
  level?: InputMaybe<Array<Scalars['String']['input']>>;
  limit?: InputMaybe<Scalars['Int']['input']>;
  method?: InputMaybe<Array<Scalars['String']['input']>>;
  path?: InputMaybe<Array<Scalars['String']['input']>>;
  project?: InputMaybe<Scalars['String']['input']>;
  region?: InputMaybe<Scalars['String']['input']>;
  resource?: InputMaybe<Scalars['String']['input']>;
  sandbox?: InputMaybe<Array<Scalars['String']['input']>>;
  startTime?: InputMaybe<Scalars['String']['input']>;
  statusCode?: InputMaybe<Array<Scalars['String']['input']>>;
  text?: InputMaybe<Scalars['String']['input']>;
  textMode?: InputMaybe<Scalars['String']['input']>;
  type?: InputMaybe<Scalars['String']['input']>;
};


export type QueryMetricsArgs = {
  query: MetricsQueryInput;
};


export type QueryMetricsFiltersArgs = {
  query: MetricsFiltersQueryInput;
};


export type QueryMetricsPathFilterSuggestionsArgs = {
  query: MetricsPathFilterSuggestionsInput;
};


export type QueryMetricsRetentionArgs = {
  resource: Scalars['String']['input'];
};


export type QueryMonthToDateBandwidthArgs = {
  resourceId: Scalars['String']['input'];
};


export type QueryNotificationDeviceSubscriptionsArgs = {
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type QueryNotificationInboxArgs = {
  limit?: InputMaybe<Scalars['Int']['input']>;
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type QueryNotificationSettingsArgs = {
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type QueryObjectAccessKeysArgs = {
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type QueryObjectBucketArgs = {
  name: Scalars['String']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type QueryOrgUserAuthStatusArgs = {
  orgID: Scalars['String']['input'];
  userID: Scalars['String']['input'];
};


export type QueryOrganizationArgs = {
  id?: InputMaybe<Scalars['String']['input']>;
  organizationId?: InputMaybe<Scalars['String']['input']>;
};


export type QueryOrganizationAuditLogsArgs = {
  cursor?: InputMaybe<Scalars['String']['input']>;
  direction?: InputMaybe<Scalars['String']['input']>;
  endTime?: InputMaybe<Scalars['String']['input']>;
  limit?: InputMaybe<Scalars['Int']['input']>;
  organizationId: Scalars['String']['input'];
  startTime?: InputMaybe<Scalars['String']['input']>;
};


export type QueryOrganizationInvitePreviewArgs = {
  token: Scalars['String']['input'];
};


export type QueryOrganizationInvitesArgs = {
  organizationId: Scalars['String']['input'];
};


export type QueryOrganizationLoginRequirementImpactArgs = {
  organizationId: Scalars['String']['input'];
  requirement: LoginRequirement;
};


export type QueryOrganizationMembersArgs = {
  organizationId: Scalars['String']['input'];
};


export type QueryOtelIntegrationForOwnerArgs = {
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type QueryOwnerArgs = {
  ownerId: Scalars['String']['input'];
};


export type QueryOwnerLogStreamEligabilityArgs = {
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type QueryOwnerNotificationSettingsArgs = {
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type QueryPipelineSettingsArgs = {
  workspaceId: Scalars['String']['input'];
};


export type QueryPostgresAdminAppsArgs = {
  databaseId: Scalars['String']['input'];
};


export type QueryProjectArgs = {
  id: Scalars['String']['input'];
};


export type QueryProjectMetricsArgs = {
  query: ProjectMetricsQueryInput;
};


export type QueryProjectsArgs = {
  createdAfter?: InputMaybe<Scalars['String']['input']>;
  createdBefore?: InputMaybe<Scalars['String']['input']>;
  cursor?: InputMaybe<Scalars['String']['input']>;
  limit?: InputMaybe<Scalars['Int']['input']>;
  name?: InputMaybe<Array<Scalars['String']['input']>>;
  ownerId: Scalars['String']['input'];
  updatedAfter?: InputMaybe<Scalars['String']['input']>;
  updatedBefore?: InputMaybe<Scalars['String']['input']>;
};


export type QueryPushNotificationsAvailableArgs = {
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type QueryRegistryCredentialArgs = {
  id: Scalars['String']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type QueryRegistryCredentialsArgs = {
  createdAfter?: InputMaybe<Scalars['String']['input']>;
  createdBefore?: InputMaybe<Scalars['String']['input']>;
  cursor?: InputMaybe<Scalars['String']['input']>;
  limit?: InputMaybe<Scalars['Int']['input']>;
  name?: InputMaybe<Array<Scalars['String']['input']>>;
  ownerId?: InputMaybe<Scalars['String']['input']>;
  type?: InputMaybe<Array<Scalars['String']['input']>>;
  updatedAfter?: InputMaybe<Scalars['String']['input']>;
  updatedBefore?: InputMaybe<Scalars['String']['input']>;
  username?: InputMaybe<Array<Scalars['String']['input']>>;
};


export type QueryRepoBranchesArgs = {
  ownerId?: InputMaybe<Scalars['String']['input']>;
  repo: Scalars['String']['input'];
};


export type QueryRepoBranchesNamedArgs = {
  names: Array<Scalars['String']['input']>;
  ownerId?: InputMaybe<Scalars['String']['input']>;
  repo: Scalars['String']['input'];
};


export type QueryRepoRuntimeDetectionArgs = {
  branch: Scalars['String']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
  repo: Scalars['String']['input'];
  rootDir?: InputMaybe<Scalars['String']['input']>;
};


export type QueryReposArgs = {
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type QueryRollbackComparisonArgs = {
  deployId: Scalars['String']['input'];
  serviceId: Scalars['String']['input'];
};


export type QueryRouterAvailableArgs = {
  ownerId: Scalars['String']['input'];
};


export type QueryRouterOverviewArgs = {
  ownerId: Scalars['String']['input'];
};


export type QuerySandboxArgs = {
  id: Scalars['String']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type QuerySandboxBuildSourcesArgs = {
  input: SandboxBuildSourcesFilterInput;
};


export type QuerySandboxEventsArgs = {
  before?: InputMaybe<Scalars['String']['input']>;
  beforeId?: InputMaybe<Scalars['String']['input']>;
  limit?: InputMaybe<Scalars['Int']['input']>;
  ownerId?: InputMaybe<Scalars['String']['input']>;
  sandboxId: Scalars['String']['input'];
};


export type QuerySandboxExecutionArgs = {
  executionId: Scalars['String']['input'];
  id: Scalars['String']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type QuerySandboxExecutionsArgs = {
  cursor?: InputMaybe<Scalars['String']['input']>;
  id: Scalars['String']['input'];
  limit?: InputMaybe<Scalars['Int']['input']>;
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type QuerySandboxGroupArgs = {
  id: Scalars['String']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type QuerySandboxGroupCredentialArgs = {
  id: Scalars['String']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
  sandboxGroupId: Scalars['String']['input'];
};


export type QuerySandboxGroupCredentialVersionsArgs = {
  id: Scalars['String']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
  sandboxGroupId: Scalars['String']['input'];
};


export type QuerySandboxGroupCredentialsArgs = {
  ownerId?: InputMaybe<Scalars['String']['input']>;
  sandboxGroupId: Scalars['String']['input'];
};


export type QuerySandboxGroupRunsArgs = {
  endedAfter?: InputMaybe<Scalars['String']['input']>;
  endedBefore?: InputMaybe<Scalars['String']['input']>;
  ownerId?: InputMaybe<Scalars['String']['input']>;
  sandboxGroupId: Scalars['String']['input'];
};


export type QuerySandboxGroupsArgs = {
  cursor?: InputMaybe<Scalars['String']['input']>;
  limit?: InputMaybe<Scalars['Int']['input']>;
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type QuerySandboxImageArgs = {
  id: Scalars['String']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
  sandboxGroupId: Scalars['String']['input'];
};


export type QuerySandboxImagesArgs = {
  cursor?: InputMaybe<Scalars['String']['input']>;
  limit?: InputMaybe<Scalars['Int']['input']>;
  name?: InputMaybe<Scalars['String']['input']>;
  ownerId?: InputMaybe<Scalars['String']['input']>;
  sandboxGroupId: Scalars['String']['input'];
  status?: InputMaybe<Array<Scalars['String']['input']>>;
};


export type QuerySandboxSnapshotArgs = {
  id: Scalars['String']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
  sandboxGroupId?: InputMaybe<Scalars['String']['input']>;
};


export type QuerySandboxSnapshotsArgs = {
  cursor?: InputMaybe<Scalars['String']['input']>;
  limit?: InputMaybe<Scalars['Int']['input']>;
  name?: InputMaybe<Scalars['String']['input']>;
  ownerId?: InputMaybe<Scalars['String']['input']>;
  sandboxGroupId: Scalars['String']['input'];
  status?: InputMaybe<Array<Scalars['String']['input']>>;
};


export type QuerySandboxSnapshotsForGroupArgs = {
  input: SandboxSnapshotsFilterInput;
};


export type QuerySandboxesArgs = {
  cursor?: InputMaybe<Scalars['String']['input']>;
  limit?: InputMaybe<Scalars['Int']['input']>;
  name?: InputMaybe<Scalars['String']['input']>;
  ownerId?: InputMaybe<Scalars['String']['input']>;
  sandboxGroupId?: InputMaybe<Scalars['String']['input']>;
  status?: InputMaybe<Array<Scalars['String']['input']>>;
};


export type QuerySandboxesForGroupArgs = {
  input: SandboxesForGroupFilterInput;
};


export type QuerySavedSearchArgs = {
  id: Scalars['String']['input'];
};


export type QuerySavedSearchesArgs = {
  projectId: Scalars['String']['input'];
  type?: InputMaybe<SavedSearchType>;
};


export type QuerySecretFilesArgs = {
  cursor?: InputMaybe<Scalars['String']['input']>;
  limit?: InputMaybe<Scalars['Int']['input']>;
  serviceId: Scalars['String']['input'];
};


export type QueryServerArgs = {
  id: Scalars['String']['input'];
};


export type QueryServerActionsArgs = {
  id: Scalars['String']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type QueryServiceArgs = {
  id: Scalars['String']['input'];
};


export type QueryServiceEventArgs = {
  id: Scalars['String']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type QueryServiceEventsArgs = {
  cursor?: InputMaybe<Scalars['String']['input']>;
  endTime?: InputMaybe<Scalars['String']['input']>;
  limit?: InputMaybe<Scalars['Int']['input']>;
  serviceId: Scalars['String']['input'];
  startTime?: InputMaybe<Scalars['String']['input']>;
  type?: InputMaybe<Scalars['String']['input']>;
};


export type QueryServiceInstancesArgs = {
  id: Scalars['String']['input'];
};


export type QueryServiceNameAvailableArgs = {
  name: Scalars['String']['input'];
};


export type QueryServicesArgs = {
  createdAfter?: InputMaybe<Scalars['String']['input']>;
  createdBefore?: InputMaybe<Scalars['String']['input']>;
  cursor?: InputMaybe<Scalars['String']['input']>;
  env?: InputMaybe<Array<Scalars['String']['input']>>;
  environmentId?: InputMaybe<Array<Scalars['String']['input']>>;
  limit?: InputMaybe<Scalars['Int']['input']>;
  name?: InputMaybe<Array<Scalars['String']['input']>>;
  ownerId?: InputMaybe<Scalars['String']['input']>;
  region?: InputMaybe<Array<Scalars['String']['input']>>;
  suspended?: InputMaybe<Array<Scalars['String']['input']>>;
  type?: InputMaybe<Array<Scalars['String']['input']>>;
  updatedAfter?: InputMaybe<Scalars['String']['input']>;
  updatedBefore?: InputMaybe<Scalars['String']['input']>;
};


export type QueryServicesForRegistryCredentialArgs = {
  registryCredentialId: Scalars['String']['input'];
};


export type QueryUnreadPushNotificationCountArgs = {
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type QueryUsageArgs = {
  ownerId?: InputMaybe<Scalars['String']['input']>;
  period?: InputMaybe<Scalars['String']['input']>;
};


export type QueryValidateBlueprintArgs = {
  bexYaml: Scalars['String']['input'];
  blueprintId?: InputMaybe<Scalars['String']['input']>;
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type QueryValidateRegistryCredentialUpdateArgs = {
  id: Scalars['String']['input'];
  replaceWithExistingId?: InputMaybe<Scalars['String']['input']>;
  replaceWithNew?: InputMaybe<RegistryCredentialInput>;
};


export type QueryViewerCapabilitiesArgs = {
  fresh?: InputMaybe<Scalars['Boolean']['input']>;
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type QueryWebPushAvailableArgs = {
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type QueryWebPushVapidPublicKeyArgs = {
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type QueryWebhookDeliveriesArgs = {
  cursor?: InputMaybe<Scalars['String']['input']>;
  endpointId: Scalars['String']['input'];
  limit?: InputMaybe<Scalars['Int']['input']>;
  ownerId?: InputMaybe<Scalars['String']['input']>;
  sentAfter?: InputMaybe<Scalars['String']['input']>;
  sentBefore?: InputMaybe<Scalars['String']['input']>;
  status?: InputMaybe<Scalars['String']['input']>;
};


export type QueryWebhookEndpointArgs = {
  id: Scalars['String']['input'];
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type QueryWebhookEndpointsArgs = {
  cursor?: InputMaybe<Scalars['String']['input']>;
  limit?: InputMaybe<Scalars['Int']['input']>;
  ownerId?: InputMaybe<Scalars['String']['input']>;
};


export type QueryWorkspaceArgs = {
  id: Scalars['String']['input'];
};


export type QueryWorkspaceBillingEmailArgs = {
  workspaceId: Scalars['String']['input'];
};


export type QueryWorkspaceBillingInfoArgs = {
  workspaceId: Scalars['String']['input'];
};


export type QueryWorkspaceBillingReadinessArgs = {
  workspaceId: Scalars['String']['input'];
};


export type QueryWorkspaceCreationAttemptArgs = {
  id: Scalars['String']['input'];
};


export type QueryWorkspaceCreationPolicyArgs = {
  plan: Scalars['String']['input'];
};


export type QueryWorkspaceEnvironmentsArgs = {
  createdAfter?: InputMaybe<Scalars['String']['input']>;
  createdBefore?: InputMaybe<Scalars['String']['input']>;
  cursor?: InputMaybe<Scalars['String']['input']>;
  environmentId?: InputMaybe<Array<Scalars['String']['input']>>;
  limit?: InputMaybe<Scalars['Int']['input']>;
  name?: InputMaybe<Array<Scalars['String']['input']>>;
  ownerId: Scalars['String']['input'];
  updatedAfter?: InputMaybe<Scalars['String']['input']>;
  updatedBefore?: InputMaybe<Scalars['String']['input']>;
};


export type QueryWorkspaceInvitePreviewArgs = {
  token: Scalars['String']['input'];
};


export type QueryWorkspaceInvitesArgs = {
  workspaceId: Scalars['String']['input'];
};


export type QueryWorkspaceLimitsArgs = {
  ownerId: Scalars['String']['input'];
};


export type QueryWorkspaceLoginRequirementImpactArgs = {
  requirement: LoginRequirement;
  workspaceId: Scalars['String']['input'];
};


export type QueryWorkspaceMembersArgs = {
  workspaceId: Scalars['String']['input'];
};


export type QueryWorkspaceNonCompliantMembersArgs = {
  requirement: LoginRequirement;
  workspaceId: Scalars['String']['input'];
};


export type QueryWorkspacePlanChangeBlockersArgs = {
  id: Scalars['String']['input'];
  plan: Scalars['String']['input'];
};


export type QueryWorkspacePlanChangeEffectsArgs = {
  id: Scalars['String']['input'];
  plan: Scalars['String']['input'];
};


export type QueryWorkspaceSeatUsageArgs = {
  workspaceId: Scalars['String']['input'];
};


export type QueryWorkspacesArgs = {
  cursor?: InputMaybe<Scalars['String']['input']>;
  email?: InputMaybe<Array<Scalars['String']['input']>>;
  limit?: InputMaybe<Scalars['Int']['input']>;
  name?: InputMaybe<Array<Scalars['String']['input']>>;
};

export type ReadReplicaConnectionInfo = {
  __typename: 'ReadReplicaConnectionInfo';
  externalHost: Maybe<Scalars['String']['output']>;
  externalPoolHost: Maybe<Scalars['String']['output']>;
  internalHost: Maybe<Scalars['String']['output']>;
  internalPoolHost: Maybe<Scalars['String']['output']>;
};

export type ReadReplicaView = {
  __typename: 'ReadReplicaView';
  connectionInfo: Maybe<ReadReplicaConnectionInfo>;
  id: Maybe<Scalars['String']['output']>;
  name: Maybe<Scalars['String']['output']>;
};

export type ReceivedOrganizationInvite = {
  __typename: 'ReceivedOrganizationInvite';
  createdAt: Maybe<Scalars['String']['output']>;
  expiresAt: Maybe<Scalars['String']['output']>;
  id: Scalars['String']['output'];
  inviterEmail: Maybe<Scalars['String']['output']>;
  inviterName: Maybe<Scalars['String']['output']>;
  organizationId: Scalars['String']['output'];
  organizationName: Scalars['String']['output'];
  role: Scalars['String']['output'];
};

export type ReceivedWorkspaceInvite = {
  __typename: 'ReceivedWorkspaceInvite';
  /** The uploaded avatar image, or null when there is none (the client then shows the default). */
  avatarDownload: Maybe<PresignedDownload>;
  createdAt: Maybe<Scalars['String']['output']>;
  expiresAt: Maybe<Scalars['String']['output']>;
  id: Scalars['String']['output'];
  inviterEmail: Maybe<Scalars['String']['output']>;
  inviterName: Maybe<Scalars['String']['output']>;
  role: Scalars['String']['output'];
  workspaceId: Scalars['String']['output'];
  workspaceName: Scalars['String']['output'];
};

export type RegistryCredential = {
  __typename: 'RegistryCredential';
  createdAt: Maybe<Scalars['String']['output']>;
  createdByEmail: Maybe<Scalars['String']['output']>;
  expiresAt: Maybe<Scalars['String']['output']>;
  host: Maybe<Scalars['String']['output']>;
  id: Maybe<Scalars['String']['output']>;
  name: Maybe<Scalars['String']['output']>;
  ownerId: Maybe<Scalars['String']['output']>;
  registry: Maybe<Scalars['String']['output']>;
  status: Maybe<Scalars['String']['output']>;
  updatedAt: Maybe<Scalars['String']['output']>;
  username: Maybe<Scalars['String']['output']>;
};

export type RegistryCredentialInput = {
  authToken: Scalars['String']['input'];
  host?: InputMaybe<Scalars['String']['input']>;
  name?: InputMaybe<Scalars['String']['input']>;
  ownerId?: InputMaybe<Scalars['String']['input']>;
  registryType?: InputMaybe<Scalars['String']['input']>;
  username: Scalars['String']['input'];
};

export type RegistryCredentialService = {
  __typename: 'RegistryCredentialService';
  id: Maybe<Scalars['String']['output']>;
  name: Maybe<Scalars['String']['output']>;
  userFacingTypeSlug: Maybe<Scalars['String']['output']>;
};

export type RegistryCredentialUpdateValidation = {
  __typename: 'RegistryCredentialUpdateValidation';
  invalidServices: Maybe<Array<Maybe<RegistryCredentialService>>>;
  valid: Scalars['Boolean']['output'];
};

export type ReplicaConnectionStrings = {
  __typename: 'ReplicaConnectionStrings';
  externalConnectionPoolString: Maybe<Scalars['String']['output']>;
  externalConnectionString: Maybe<Scalars['String']['output']>;
  internalConnectionPoolString: Maybe<Scalars['String']['output']>;
  internalConnectionString: Maybe<Scalars['String']['output']>;
  name: Maybe<Scalars['String']['output']>;
};

export type Repo = {
  __typename: 'Repo';
  accountLogin: Maybe<Scalars['String']['output']>;
  cloneUrl: Maybe<Scalars['String']['output']>;
  defaultBranch: Maybe<Scalars['String']['output']>;
  fullName: Maybe<Scalars['String']['output']>;
  htmlUrl: Maybe<Scalars['String']['output']>;
  id: Maybe<Scalars['Float']['output']>;
  installationId: Maybe<Scalars['Float']['output']>;
  private: Maybe<Scalars['Boolean']['output']>;
};

export type RepoRuntimeDetection = {
  __typename: 'RepoRuntimeDetection';
  matchedManifest: Maybe<Scalars['String']['output']>;
  runtime: Maybe<Scalars['String']['output']>;
};

export type ResourceCap = {
  __typename: 'ResourceCap';
  freeLimit: Maybe<Scalars['Int']['output']>;
  freeUsed: Maybe<Scalars['Int']['output']>;
  limit: Maybe<Scalars['Int']['output']>;
  terminating: Maybe<Scalars['Int']['output']>;
  used: Maybe<Scalars['Int']['output']>;
};

export type ResourceEstimate = {
  __typename: 'ResourceEstimate';
  charges: Maybe<Array<Maybe<ChargeLine>>>;
  costUsd: Maybe<Scalars['String']['output']>;
  deleted: Maybe<Scalars['Boolean']['output']>;
  resourceKind: Maybe<Scalars['String']['output']>;
  serviceId: Maybe<Scalars['String']['output']>;
  serviceName: Maybe<Scalars['String']['output']>;
};

export type ResourceLimits = {
  __typename: 'ResourceLimits';
  keyValues: Maybe<ResourceCap>;
  pipelineMinutesExceeded: Maybe<Scalars['Boolean']['output']>;
  postgres: Maybe<ResourceCap>;
  services: Maybe<ResourceCap>;
};

export type RollbackComparison = {
  __typename: 'RollbackComparison';
  currentLiveDeploy: Maybe<RollbackComparisonDeploy>;
  currentPlanLower: Scalars['Boolean']['output'];
  deploy: RollbackComparisonDeploy;
};

export type RollbackComparisonDeploy = {
  __typename: 'RollbackComparisonDeploy';
  id: Scalars['String']['output'];
  serviceConfigSnapshot: Maybe<ServiceConfigSnapshot>;
};

export type RouterKey = {
  __typename: 'RouterKey';
  accessKey: Scalars['String']['output'];
  createdAt: Scalars['String']['output'];
  id: Scalars['String']['output'];
  name: Scalars['String']['output'];
  options: Maybe<RouterOptions>;
};

export type RouterOptions = {
  __typename: 'RouterOptions';
  allowCredentials: Scalars['Boolean']['output'];
  allowHeaders: Scalars['String']['output'];
  allowMethods: Scalars['String']['output'];
  allowOrigin: Scalars['String']['output'];
};

export type RouterOverview = {
  __typename: 'RouterOverview';
  keys: Array<RouterKey>;
  quota: Maybe<RouterQuota>;
};

export type RouterQuota = {
  __typename: 'RouterQuota';
  observedAt: Scalars['String']['output'];
  windows: Array<RouterWindow>;
};

export type RouterWindow = {
  __typename: 'RouterWindow';
  kind: Scalars['String']['output'];
  resetsAt: Scalars['String']['output'];
  utilizationBps: Scalars['Float']['output'];
};

export type SshKey = {
  __typename: 'SSHKey';
  createdAt: Scalars['String']['output'];
  fingerprint: Scalars['String']['output'];
  id: Scalars['String']['output'];
  name: Scalars['String']['output'];
  publicKey: Scalars['String']['output'];
};

export type Sandbox = {
  __typename: 'Sandbox';
  /** What the bill charges this sandbox so far. Answered on sandbox(id) alone (null on every list), and null for a caller who cannot read the workspace's billing. */
  cost: Maybe<SandboxCost>;
  createdAt: Maybe<Scalars['String']['output']>;
  dataCenter: DataCenter;
  endedAt: Maybe<Scalars['String']['output']>;
  errorReason: Maybe<Scalars['String']['output']>;
  exposedPorts: Maybe<Array<SandboxExposedPort>>;
  id: Scalars['String']['output'];
  idleTimeoutSeconds: Maybe<Scalars['Int']['output']>;
  image: Maybe<Scalars['String']['output']>;
  name: Maybe<Scalars['String']['output']>;
  networkPolicy: Maybe<SandboxNetworkPolicy>;
  owner: Maybe<Scalars['String']['output']>;
  plan: Maybe<Scalars['String']['output']>;
  planSpec: Maybe<SandboxPlanSpec>;
  region: Maybe<Scalars['String']['output']>;
  sandboxGroupId: Maybe<Scalars['String']['output']>;
  source: Maybe<SandboxSource>;
  sourceBuild: Maybe<SandboxSourceBuild>;
  sourceBuildId: Maybe<Scalars['String']['output']>;
  sourceSnapshotId: Maybe<Scalars['String']['output']>;
  startedAt: Maybe<Scalars['String']['output']>;
  status: Scalars['String']['output'];
  terminatedAt: Maybe<Scalars['String']['output']>;
  timeoutAt: Maybe<Scalars['String']['output']>;
  timeoutSeconds: Maybe<Scalars['Int']['output']>;
  trigger: Maybe<Scalars['String']['output']>;
  workspace: Maybe<Scalars['String']['output']>;
};

export type SandboxBuildSource = {
  __typename: 'SandboxBuildSource';
  latestBuild: SandboxImage;
  latestSucceededBuild: Maybe<SandboxImage>;
  name: Scalars['String']['output'];
  source: SandboxImageSource;
};

export type SandboxBuildSourcePage = {
  __typename: 'SandboxBuildSourcePage';
  cursor: Maybe<Scalars['String']['output']>;
  hasMore: Scalars['Boolean']['output'];
  sources: Array<SandboxBuildSource>;
};

export type SandboxBuildSourcesFilterInput = {
  cursor?: InputMaybe<Scalars['String']['input']>;
  limit?: InputMaybe<Scalars['Int']['input']>;
  ownerId?: InputMaybe<Scalars['String']['input']>;
  sandboxGroupId: Scalars['String']['input'];
  search?: InputMaybe<Scalars['String']['input']>;
};

/** What the bill charges a sandbox so far, gross of credits: every billed usage row keyed to it, priced as the usage page prices them. */
export type SandboxCost = {
  __typename: 'SandboxCost';
  amountUsd: Scalars['String']['output'];
  currency: Scalars['String']['output'];
};

export type SandboxEmailSource = {
  __typename: 'SandboxEmailSource';
  email: Scalars['String']['output'];
};

export type SandboxEvent = {
  id: Scalars['String']['output'];
  label: Scalars['String']['output'];
  outcome: Scalars['String']['output'];
  timestamp: Scalars['String']['output'];
};

export type SandboxEventPage = {
  __typename: 'SandboxEventPage';
  events: Array<SandboxEvent>;
  hasMore: Scalars['Boolean']['output'];
};

export type SandboxExecution = {
  __typename: 'SandboxExecution';
  command: Maybe<Scalars['String']['output']>;
  exitCode: Maybe<Scalars['Int']['output']>;
  id: Scalars['String']['output'];
  operation: Scalars['String']['output'];
  sandboxId: Scalars['String']['output'];
  startedAt: Maybe<Scalars['String']['output']>;
  stoppedAt: Maybe<Scalars['String']['output']>;
  type: Scalars['String']['output'];
  userId: Scalars['String']['output'];
};

export type SandboxExecutionEvent = SandboxEvent & {
  __typename: 'SandboxExecutionEvent';
  completedAt: Maybe<Scalars['String']['output']>;
  executionId: Scalars['String']['output'];
  executionType: Scalars['String']['output'];
  exitCode: Maybe<Scalars['Int']['output']>;
  fullCommand: Maybe<Scalars['String']['output']>;
  id: Scalars['String']['output'];
  label: Scalars['String']['output'];
  operation: Scalars['String']['output'];
  outcome: Scalars['String']['output'];
  startedAt: Maybe<Scalars['String']['output']>;
  summary: Scalars['String']['output'];
  timestamp: Scalars['String']['output'];
};

export type SandboxExposedPort = {
  __typename: 'SandboxExposedPort';
  port: Scalars['Int']['output'];
  protocol: Scalars['String']['output'];
  url: Scalars['String']['output'];
};

export type SandboxGroup = {
  __typename: 'SandboxGroup';
  concurrencyLimit: Scalars['Int']['output'];
  createdAt: Maybe<Scalars['String']['output']>;
  credentialCount: Maybe<Scalars['Int']['output']>;
  dataCenter: DataCenter;
  deletionSummary: Maybe<SandboxGroupDeletionSummary>;
  environmentId: Maybe<Scalars['String']['output']>;
  id: Scalars['String']['output'];
  isDefault: Scalars['Boolean']['output'];
  name: Scalars['String']['output'];
  ownerId: Scalars['String']['output'];
  region: Scalars['String']['output'];
  runningSandboxCount: Maybe<Scalars['Int']['output']>;
  updatedAt: Maybe<Scalars['String']['output']>;
};

export type SandboxGroupCredential = {
  __typename: 'SandboxGroupCredential';
  domain: Scalars['String']['output'];
  enabled: Scalars['Boolean']['output'];
  id: Scalars['String']['output'];
  injection: SandboxGroupCredentialInjection;
  methods: Array<Scalars['String']['output']>;
  paths: Array<Scalars['String']['output']>;
  version: SandboxGroupCredentialVersion;
};

export type SandboxGroupCredentialInjection = {
  __typename: 'SandboxGroupCredentialInjection';
  name: Maybe<Scalars['String']['output']>;
  template: Maybe<Scalars['String']['output']>;
  type: Scalars['String']['output'];
};

export type SandboxGroupCredentialInjectionInput = {
  name?: InputMaybe<Scalars['String']['input']>;
  template?: InputMaybe<Scalars['String']['input']>;
  type: Scalars['String']['input'];
};

export type SandboxGroupCredentialVersion = {
  __typename: 'SandboxGroupCredentialVersion';
  fingerprint: Scalars['String']['output'];
  id: Scalars['Int']['output'];
  restoredFromVersionId: Maybe<Scalars['Int']['output']>;
  updatedAt: Maybe<Scalars['String']['output']>;
  updatedBy: Scalars['String']['output'];
};

export type SandboxGroupDeletionSummary = {
  __typename: 'SandboxGroupDeletionSummary';
  activeSandboxCount: Scalars['Int']['output'];
  credentialCount: Scalars['Int']['output'];
  imageCount: Scalars['Int']['output'];
  snapshotCount: Scalars['Int']['output'];
  suspendedSandboxCount: Scalars['Int']['output'];
};

export type SandboxGroupPatchInput = {
  name?: InputMaybe<Scalars['String']['input']>;
};

export type SandboxGroupRuns = {
  __typename: 'SandboxGroupRuns';
  buckets: Array<SandboxRunBucket>;
  errored: Scalars['Int']['output'];
  succeeded: Scalars['Int']['output'];
  total: Scalars['Int']['output'];
};

export type SandboxImage = {
  __typename: 'SandboxImage';
  createdAt: Maybe<Scalars['String']['output']>;
  failureCode: Maybe<Scalars['String']['output']>;
  failureReason: Maybe<Scalars['String']['output']>;
  finishedAt: Maybe<Scalars['String']['output']>;
  id: Scalars['String']['output'];
  name: Scalars['String']['output'];
  sandboxGroupId: Scalars['String']['output'];
  source: SandboxImageSource;
  sourceDigest: Scalars['String']['output'];
  status: Scalars['String']['output'];
};

export type SandboxImageSource = {
  __typename: 'SandboxImageSource';
  image: Scalars['String']['output'];
  reference: Scalars['String']['output'];
  repository: Scalars['String']['output'];
};

export type SandboxLifecycleEvent = SandboxEvent & {
  __typename: 'SandboxLifecycleEvent';
  apiKeyId: Maybe<Scalars['String']['output']>;
  creationSource: Maybe<Scalars['String']['output']>;
  durationSeconds: Maybe<Scalars['Float']['output']>;
  id: Scalars['String']['output'];
  label: Scalars['String']['output'];
  lifecycleType: Scalars['String']['output'];
  outcome: Scalars['String']['output'];
  resumed: Scalars['Boolean']['output'];
  timestamp: Scalars['String']['output'];
  trigger: Maybe<Scalars['String']['output']>;
  user: Maybe<EventUser>;
  userEmail: Maybe<Scalars['String']['output']>;
};

export type SandboxNetworkPolicy = {
  __typename: 'SandboxNetworkPolicy';
  default: Scalars['String']['output'];
  rules: Maybe<Array<SandboxNetworkPolicyRule>>;
  type: Scalars['String']['output'];
};

export type SandboxNetworkPolicyInput = {
  default?: InputMaybe<Scalars['String']['input']>;
  rules?: InputMaybe<Array<SandboxNetworkPolicyRuleInput>>;
  type?: InputMaybe<Scalars['String']['input']>;
};

export type SandboxNetworkPolicyRule = {
  __typename: 'SandboxNetworkPolicyRule';
  domain: Scalars['String']['output'];
  protocol: Scalars['String']['output'];
};

export type SandboxNetworkPolicyRuleInput = {
  domain: Scalars['String']['input'];
  protocol?: InputMaybe<Scalars['String']['input']>;
};

export type SandboxPlanSpec = {
  __typename: 'SandboxPlanSpec';
  cpus: Maybe<Scalars['Float']['output']>;
  memoryGb: Maybe<Scalars['Float']['output']>;
  name: Scalars['String']['output'];
};

export type SandboxPortInput = {
  port: Scalars['Int']['input'];
  protocol?: InputMaybe<Scalars['String']['input']>;
};

export type SandboxRunBucket = {
  __typename: 'SandboxRunBucket';
  errored: Scalars['Int']['output'];
  succeeded: Scalars['Int']['output'];
  time: Maybe<Scalars['String']['output']>;
};

export type SandboxSnapshot = {
  __typename: 'SandboxSnapshot';
  capturedAt: Maybe<Scalars['String']['output']>;
  error: Maybe<Scalars['String']['output']>;
  expiresAt: Maybe<Scalars['String']['output']>;
  failureCode: Maybe<Scalars['String']['output']>;
  id: Scalars['String']['output'];
  kind: Scalars['String']['output'];
  name: Maybe<Scalars['String']['output']>;
  plan: Scalars['String']['output'];
  planSpec: Maybe<SandboxPlanSpec>;
  requestedAt: Maybe<Scalars['String']['output']>;
  sandboxGroupId: Scalars['String']['output'];
  sizeBytes: Maybe<Scalars['Float']['output']>;
  sourceSandboxId: Scalars['String']['output'];
  status: Scalars['String']['output'];
  ttlSeconds: Maybe<Scalars['Float']['output']>;
};

export type SandboxSnapshotEvent = SandboxEvent & {
  __typename: 'SandboxSnapshotEvent';
  id: Scalars['String']['output'];
  label: Scalars['String']['output'];
  outcome: Scalars['String']['output'];
  snapshot: SandboxSnapshot;
  timestamp: Scalars['String']['output'];
};

export type SandboxSnapshotPage = {
  __typename: 'SandboxSnapshotPage';
  cursor: Maybe<Scalars['String']['output']>;
  hasMore: Scalars['Boolean']['output'];
  snapshots: Array<SandboxSnapshot>;
};

export type SandboxSnapshotsFilterInput = {
  createdAfter?: InputMaybe<Scalars['String']['input']>;
  createdBefore?: InputMaybe<Scalars['String']['input']>;
  cursor?: InputMaybe<Scalars['String']['input']>;
  limit?: InputMaybe<Scalars['Int']['input']>;
  ownerId?: InputMaybe<Scalars['String']['input']>;
  sandboxGroupId: Scalars['String']['input'];
  search?: InputMaybe<Scalars['String']['input']>;
  sourceSandboxId?: InputMaybe<Scalars['String']['input']>;
  statuses?: InputMaybe<Array<Scalars['String']['input']>>;
};

export type SandboxSource = SandboxEmailSource;

export type SandboxSourceBuild = {
  __typename: 'SandboxSourceBuild';
  id: Scalars['String']['output'];
  name: Maybe<Scalars['String']['output']>;
};

export type SandboxesForGroupFilterInput = {
  createdAfter?: InputMaybe<Scalars['String']['input']>;
  createdBefore?: InputMaybe<Scalars['String']['input']>;
  cursor?: InputMaybe<Scalars['String']['input']>;
  limit?: InputMaybe<Scalars['Int']['input']>;
  ownerId?: InputMaybe<Scalars['String']['input']>;
  sandboxGroupId: Scalars['String']['input'];
  search?: InputMaybe<Scalars['String']['input']>;
  sourceBuildId?: InputMaybe<Scalars['String']['input']>;
  sourceBuildIds?: InputMaybe<Array<Scalars['String']['input']>>;
  sourceSnapshotId?: InputMaybe<Scalars['String']['input']>;
  statuses?: InputMaybe<Array<Scalars['String']['input']>>;
};

export type SandboxesForGroupPage = {
  __typename: 'SandboxesForGroupPage';
  cursor: Maybe<Scalars['String']['output']>;
  hasMore: Scalars['Boolean']['output'];
  sandboxes: Array<Sandbox>;
  sortDirection: Scalars['String']['output'];
  sortField: Scalars['String']['output'];
};

export type SavedSearch = {
  __typename: 'SavedSearch';
  filters: Scalars['JSONObject']['output'];
  id: Scalars['String']['output'];
  name: Scalars['String']['output'];
  type: SavedSearchType;
};

export enum SavedSearchType {
  ApplicationLogs = 'APPLICATION_LOGS',
  Metrics = 'METRICS',
  RequestLogs = 'REQUEST_LOGS'
}

export type SecretFile = {
  __typename: 'SecretFile';
  content: Maybe<Scalars['String']['output']>;
  id: Maybe<Scalars['String']['output']>;
  name: Maybe<Scalars['String']['output']>;
};

export type SecretFileInput = {
  content: Scalars['String']['input'];
  name: Scalars['String']['input'];
};

export type SecretFileListValue = {
  __typename: 'SecretFileListValue';
  id: Maybe<Scalars['String']['output']>;
  name: Maybe<Scalars['String']['output']>;
};

export type SecretFileWithCursor = {
  __typename: 'SecretFileWithCursor';
  cursor: Maybe<Scalars['String']['output']>;
  secretFile: Maybe<SecretFileListValue>;
};

export type ServerPort = {
  __typename: 'ServerPort';
  port: Maybe<Scalars['Int']['output']>;
  protocol: Maybe<Scalars['String']['output']>;
};

export type Service = {
  __typename: 'Service';
  autoDeploy: Maybe<Scalars['Boolean']['output']>;
  autoDeployDisabledReason: Maybe<Scalars['String']['output']>;
  autoDeployTrigger: Maybe<Scalars['String']['output']>;
  autoscaling: Maybe<Autoscaling>;
  billingSuspension: Maybe<Scalars['String']['output']>;
  blueprintId: Maybe<Scalars['String']['output']>;
  branch: Maybe<Scalars['String']['output']>;
  buildCommand: Maybe<Scalars['String']['output']>;
  buildFilter: Maybe<BuildFilter>;
  buildSourceId: Maybe<Scalars['String']['output']>;
  builder: Maybe<Scalars['String']['output']>;
  cacheProfile: Maybe<Scalars['String']['output']>;
  command: Maybe<Scalars['String']['output']>;
  configuredPort: Maybe<Scalars['Int']['output']>;
  createdAt: Maybe<Scalars['String']['output']>;
  dashboardUrl: Maybe<Scalars['String']['output']>;
  dataCenter: DataCenter;
  disk: Maybe<ServiceDisk>;
  displayName: Maybe<Scalars['String']['output']>;
  dockerContext: Maybe<Scalars['String']['output']>;
  dockerfilePath: Maybe<Scalars['String']['output']>;
  envVar: Maybe<EnvVar>;
  envVarKeys: Maybe<Array<Maybe<EnvVar>>>;
  environmentId: Maybe<Scalars['String']['output']>;
  headers: Maybe<Array<Maybe<StaticHeader>>>;
  healthCheckPath: Maybe<Scalars['String']['output']>;
  id: Maybe<Scalars['String']['output']>;
  idleTTLSeconds: Maybe<Scalars['Int']['output']>;
  imagePath: Maybe<Scalars['String']['output']>;
  imagePorts: Maybe<Scalars['Boolean']['output']>;
  immutableName: Maybe<Scalars['String']['output']>;
  internalAddress: Maybe<Scalars['String']['output']>;
  ipAllowList: Maybe<Array<Maybe<Scalars['String']['output']>>>;
  ipAllowListEntries: Maybe<Array<Maybe<IpAllowListEntry>>>;
  ipAllowListProxiedDomains: Maybe<Array<Scalars['String']['output']>>;
  lastSuccessfulRunAt: Maybe<Scalars['String']['output']>;
  latestDeployId: Maybe<Scalars['String']['output']>;
  linkedEnvGroupIds: Maybe<Array<Maybe<Scalars['String']['output']>>>;
  maintenanceMode: Maybe<MaintenanceMode>;
  maxShutdownDelaySeconds: Maybe<Scalars['Int']['output']>;
  name: Maybe<Scalars['String']['output']>;
  nextRunAt: Maybe<Scalars['String']['output']>;
  notificationsToSend: Maybe<Scalars['String']['output']>;
  notifyOnFail: Maybe<Scalars['String']['output']>;
  openPorts: Maybe<Array<ServerPort>>;
  outboundIps: Maybe<OutboundIPs>;
  ownerId: Maybe<Scalars['String']['output']>;
  phase: Maybe<Scalars['String']['output']>;
  plan: Maybe<Scalars['String']['output']>;
  port: Maybe<Scalars['Int']['output']>;
  portConfigured: Maybe<Scalars['Boolean']['output']>;
  portDetected: Maybe<Scalars['Boolean']['output']>;
  preDeployCommand: Maybe<Scalars['String']['output']>;
  previewNotificationsEnabled: Maybe<Scalars['String']['output']>;
  projectId: Maybe<Scalars['String']['output']>;
  publicRoutingNotice: Maybe<Scalars['String']['output']>;
  publishPath: Maybe<Scalars['String']['output']>;
  pushDeliveryMethod: Maybe<Scalars['String']['output']>;
  region: Maybe<Scalars['String']['output']>;
  registryCredentialId: Maybe<Scalars['String']['output']>;
  renderSubdomainPolicy: Maybe<Scalars['String']['output']>;
  replicas: Maybe<Scalars['Int']['output']>;
  repo: Maybe<Scalars['String']['output']>;
  repoAccessLost: Maybe<Scalars['Boolean']['output']>;
  repoCommit: Maybe<GitCommit>;
  repoCommits: Maybe<Array<GitCommit>>;
  revision: Maybe<Scalars['String']['output']>;
  rootDir: Maybe<Scalars['String']['output']>;
  routes: Maybe<Array<Maybe<StaticRoute>>>;
  runningInstances: Maybe<Scalars['Int']['output']>;
  runningPlan: Maybe<Scalars['String']['output']>;
  runs: Maybe<Array<Maybe<CronRun>>>;
  runtime: Maybe<Scalars['String']['output']>;
  savedCacheProfile: Maybe<Scalars['String']['output']>;
  schedule: Maybe<Scalars['String']['output']>;
  secretFile: Maybe<SecretFile>;
  secretFileNames: Maybe<Array<Maybe<SecretFile>>>;
  servingImage: Maybe<Scalars['String']['output']>;
  slug: Maybe<Scalars['String']['output']>;
  sshAddress: Maybe<Scalars['String']['output']>;
  startCommand: Maybe<Scalars['String']['output']>;
  suspended: Maybe<Scalars['String']['output']>;
  suspenders: Maybe<Array<Maybe<Scalars['String']['output']>>>;
  type: Maybe<Scalars['String']['output']>;
  undeployedChanges: Maybe<Scalars['Boolean']['output']>;
  undeployedChangesApplying: Maybe<Scalars['Boolean']['output']>;
  undeployedChangesReason: Maybe<Scalars['String']['output']>;
  updatedAt: Maybe<Scalars['String']['output']>;
  url: Maybe<Scalars['String']['output']>;
  verifiedDomains: Array<Scalars['String']['output']>;
};


export type ServiceEnvVarArgs = {
  key: Scalars['String']['input'];
};


export type ServiceRepoCommitArgs = {
  ref: Scalars['String']['input'];
};


export type ServiceRepoCommitsArgs = {
  branch: Scalars['String']['input'];
  num?: InputMaybe<Scalars['Int']['input']>;
};


export type ServiceSecretFileArgs = {
  name: Scalars['String']['input'];
};

export type ServiceConfigSnapshot = {
  __typename: 'ServiceConfigSnapshot';
  deletedEnvGroupCount: Scalars['Int']['output'];
  dockerCommand: Maybe<Scalars['String']['output']>;
  envGroups: Array<ServiceConfigSnapshotEnvGroup>;
  envVarChanges: EnvVarChanges;
  healthCheckPath: Maybe<Scalars['String']['output']>;
  instances: Maybe<Scalars['Int']['output']>;
  plan: Maybe<Scalars['String']['output']>;
  preDeployCommand: Maybe<Scalars['String']['output']>;
  runCommand: Maybe<Scalars['String']['output']>;
};

export type ServiceConfigSnapshotEnvGroup = {
  __typename: 'ServiceConfigSnapshotEnvGroup';
  id: Scalars['String']['output'];
  name: Scalars['String']['output'];
};

export type ServiceDisk = {
  __typename: 'ServiceDisk';
  mountPath: Maybe<Scalars['String']['output']>;
  name: Maybe<Scalars['String']['output']>;
  sizeGB: Maybe<Scalars['Int']['output']>;
};

export type ServiceDiskInput = {
  mountPath: Scalars['String']['input'];
  name: Scalars['String']['input'];
  sizeGB?: InputMaybe<Scalars['Int']['input']>;
};

export type ServiceEvent = {
  __typename: 'ServiceEvent';
  cursor: Maybe<Scalars['String']['output']>;
  details: Maybe<ServiceEventDetails>;
  id: Maybe<Scalars['String']['output']>;
  serviceId: Maybe<Scalars['String']['output']>;
  timestamp: Maybe<Scalars['String']['output']>;
  type: Maybe<Scalars['String']['output']>;
};

export type ServiceEventDetails = {
  __typename: 'ServiceEventDetails';
  actor: Maybe<Scalars['String']['output']>;
  autoDeployDisabledReason: Maybe<Scalars['String']['output']>;
  autoDeployTrigger: Maybe<Scalars['String']['output']>;
  autoscalingCPUFrom: Maybe<Scalars['Int']['output']>;
  autoscalingCPUTo: Maybe<Scalars['Int']['output']>;
  autoscalingEnabledFrom: Maybe<Scalars['Boolean']['output']>;
  autoscalingMaxFrom: Maybe<Scalars['Int']['output']>;
  autoscalingMaxTo: Maybe<Scalars['Int']['output']>;
  autoscalingMemoryFrom: Maybe<Scalars['Int']['output']>;
  autoscalingMemoryTo: Maybe<Scalars['Int']['output']>;
  autoscalingMinFrom: Maybe<Scalars['Int']['output']>;
  autoscalingMinTo: Maybe<Scalars['Int']['output']>;
  autoscalingReason: Maybe<AutoscalingReason>;
  backupFailureReason: Maybe<Scalars['String']['output']>;
  branchFrom: Maybe<Scalars['String']['output']>;
  branchTo: Maybe<Scalars['String']['output']>;
  buildId: Maybe<Scalars['String']['output']>;
  cancelReason: Maybe<Scalars['String']['output']>;
  cancelReasonTemplate: Maybe<DeployReason>;
  commitId: Maybe<Scalars['String']['output']>;
  commitMessage: Maybe<Scalars['String']['output']>;
  commitUrl: Maybe<Scalars['String']['output']>;
  coverageEnd: Maybe<Scalars['String']['output']>;
  cronJobRunId: Maybe<Scalars['String']['output']>;
  currentCPU: Maybe<Scalars['Int']['output']>;
  currentMemory: Maybe<Scalars['Int']['output']>;
  deployCommandExecutionId: Maybe<Scalars['String']['output']>;
  deployId: Maybe<Scalars['String']['output']>;
  deployStatus: Maybe<Scalars['String']['output']>;
  diskId: Maybe<Scalars['String']['output']>;
  diskName: Maybe<Scalars['String']['output']>;
  displayNameFrom: Maybe<Scalars['String']['output']>;
  displayNameTo: Maybe<Scalars['String']['output']>;
  domain: Maybe<Scalars['String']['output']>;
  edgeCacheTrigger: Maybe<EdgeCacheTrigger>;
  enabled: Maybe<Scalars['Boolean']['output']>;
  envGroupId: Maybe<Scalars['String']['output']>;
  envGroupName: Maybe<Scalars['String']['output']>;
  environmentFrom: Maybe<Scalars['String']['output']>;
  environmentTo: Maybe<Scalars['String']['output']>;
  evictionReason: Maybe<Scalars['String']['output']>;
  exitCode: Maybe<Scalars['Int']['output']>;
  failureReason: Maybe<Scalars['String']['output']>;
  failureReasonTemplate: Maybe<DeployReason>;
  finishedAt: Maybe<Scalars['String']['output']>;
  fromBuildSourceId: Maybe<Scalars['String']['output']>;
  fromCount: Maybe<Scalars['Int']['output']>;
  fromDiskSize: Maybe<Scalars['Int']['output']>;
  fromInstances: Maybe<Scalars['Int']['output']>;
  fromReplicas: Maybe<Scalars['Int']['output']>;
  fromSizeGB: Maybe<Scalars['Int']['output']>;
  fromStatus: Maybe<Scalars['String']['output']>;
  fromURI: Maybe<Scalars['String']['output']>;
  fromVersion: Maybe<Scalars['String']['output']>;
  fullDeployStatus: Maybe<Scalars['String']['output']>;
  image: Maybe<Scalars['String']['output']>;
  instanceCountFrom: Maybe<Scalars['Int']['output']>;
  instanceCountTo: Maybe<Scalars['Int']['output']>;
  instanceId: Maybe<Scalars['String']['output']>;
  leaderId: Maybe<Scalars['String']['output']>;
  maintenanceEnabled: Maybe<Scalars['Boolean']['output']>;
  memoryLimit: Maybe<Scalars['String']['output']>;
  message: Maybe<Scalars['String']['output']>;
  messageTemplate: Maybe<DeployReason>;
  mountPath: Maybe<Scalars['String']['output']>;
  oom: Maybe<Scalars['Boolean']['output']>;
  planFrom: Maybe<Scalars['String']['output']>;
  planTo: Maybe<Scalars['String']['output']>;
  preDeployStatus: Maybe<Scalars['String']['output']>;
  projectFrom: Maybe<Scalars['String']['output']>;
  projectTo: Maybe<Scalars['String']['output']>;
  reason: Maybe<BuildDeployEndReason>;
  reasonCode: Maybe<Scalars['String']['output']>;
  redeployTrigger: Maybe<Scalars['String']['output']>;
  restartReason: Maybe<Scalars['String']['output']>;
  resumedByUser: Maybe<EventUser>;
  runtimeInSeconds: Maybe<Scalars['Int']['output']>;
  sizeGB: Maybe<Scalars['Int']['output']>;
  snapshotCreatedAt: Maybe<Scalars['String']['output']>;
  sourceDatabaseId: Maybe<Scalars['String']['output']>;
  stallReason: Maybe<Scalars['String']['output']>;
  stallReasonTemplate: Maybe<DeployReason>;
  startedAt: Maybe<Scalars['String']['output']>;
  status: Maybe<Scalars['String']['output']>;
  suspendedByUser: Maybe<EventUser>;
  system: Maybe<Scalars['Boolean']['output']>;
  targetCPU: Maybe<Scalars['Int']['output']>;
  targetMemory: Maybe<Scalars['Int']['output']>;
  targetTime: Maybe<Scalars['String']['output']>;
  thresholdPercent: Maybe<Scalars['Float']['output']>;
  toBuildSourceId: Maybe<Scalars['String']['output']>;
  toCount: Maybe<Scalars['Int']['output']>;
  toDiskSize: Maybe<Scalars['Int']['output']>;
  toInstances: Maybe<Scalars['Int']['output']>;
  toReplicas: Maybe<Scalars['Int']['output']>;
  toStatus: Maybe<Scalars['String']['output']>;
  toURI: Maybe<Scalars['String']['output']>;
  toVersion: Maybe<Scalars['String']['output']>;
  trigger: Maybe<DeployTrigger>;
  triggeredByUser: Maybe<Scalars['String']['output']>;
  unhealthy: Maybe<Scalars['String']['output']>;
  usagePercent: Maybe<Scalars['Float']['output']>;
  user: Maybe<EventUser>;
};

export type ServiceInstance = {
  __typename: 'ServiceInstance';
  acceptsShell: Scalars['Boolean']['output'];
  createdAt: Maybe<Scalars['String']['output']>;
  deployId: Maybe<Scalars['String']['output']>;
  id: Maybe<Scalars['String']['output']>;
  status: Maybe<Scalars['String']['output']>;
};

export type ServiceUsage = {
  __typename: 'ServiceUsage';
  deleted: Maybe<Scalars['Boolean']['output']>;
  resourceKind: Maybe<Scalars['String']['output']>;
  rows: Maybe<Array<Maybe<UsageRow>>>;
  serviceId: Maybe<Scalars['String']['output']>;
  serviceName: Maybe<Scalars['String']['output']>;
};

export type Session = {
  __typename: 'Session';
  hasGoogleLogin: Scalars['Boolean']['output'];
};

export type ShellSession = {
  __typename: 'ShellSession';
  expiresAt: Maybe<Scalars['String']['output']>;
  ticket: Maybe<Scalars['String']['output']>;
  url: Maybe<Scalars['String']['output']>;
};

export type SkippedBuildService = {
  __typename: 'SkippedBuildService';
  reason: Maybe<Scalars['String']['output']>;
  serviceId: Maybe<Scalars['String']['output']>;
};

export type SlackAuthorization = {
  __typename: 'SlackAuthorization';
  authorizeUrl: Scalars['String']['output'];
};

export type StaticHeader = {
  __typename: 'StaticHeader';
  id: Scalars['String']['output'];
  name: Maybe<Scalars['String']['output']>;
  path: Maybe<Scalars['String']['output']>;
  value: Maybe<Scalars['String']['output']>;
};

export type StaticHeaderInput = {
  name: Scalars['String']['input'];
  path: Scalars['String']['input'];
  value: Scalars['String']['input'];
};

export type StaticRoute = {
  __typename: 'StaticRoute';
  destination: Maybe<Scalars['String']['output']>;
  id: Scalars['String']['output'];
  priority: Scalars['Int']['output'];
  source: Maybe<Scalars['String']['output']>;
  type: Maybe<Scalars['String']['output']>;
};

export type StaticRouteInput = {
  destination: Scalars['String']['input'];
  source: Scalars['String']['input'];
  type: Scalars['String']['input'];
};

export type SyncBlueprintResult = {
  __typename: 'SyncBlueprintResult';
  blueprint: Maybe<Blueprint>;
  buildSources: Maybe<Array<Maybe<Scalars['String']['output']>>>;
  databases: Maybe<Array<Maybe<Scalars['String']['output']>>>;
  detachedResources: Maybe<Array<Maybe<BlueprintResource>>>;
  envGroups: Maybe<Array<Maybe<Scalars['String']['output']>>>;
  keyValues: Maybe<Array<Maybe<Scalars['String']['output']>>>;
  services: Maybe<Array<Maybe<Service>>>;
};

export type TableSizeInfo = {
  __typename: 'TableSizeInfo';
  name: Maybe<Scalars['String']['output']>;
  schema: Maybe<Scalars['String']['output']>;
  sizeBytes: Maybe<Scalars['Int']['output']>;
  sizePretty: Maybe<Scalars['String']['output']>;
};

export enum ThemeSetting {
  Dark = 'DARK',
  DarkHighContrast = 'DARK_HIGH_CONTRAST',
  Light = 'LIGHT',
  LightHighContrast = 'LIGHT_HIGH_CONTRAST',
  System = 'SYSTEM',
  SystemHighContrast = 'SYSTEM_HIGH_CONTRAST'
}

export enum UndeployableImageFailureCode {
  DoesNotExist = 'does_not_exist',
  ImageTooLarge = 'image_too_large',
  InvalidInputUrl = 'invalid_input_url',
  InvalidRegistryCredential = 'invalid_registry_credential',
  UnsupportedPlatform = 'unsupported_platform'
}

export type UpdateSandboxGroupCredentialInput = {
  domain?: InputMaybe<Scalars['String']['input']>;
  enabled?: InputMaybe<Scalars['Boolean']['input']>;
  injection?: InputMaybe<SandboxGroupCredentialInjectionInput>;
  methods?: InputMaybe<Array<Scalars['String']['input']>>;
  paths?: InputMaybe<Array<Scalars['String']['input']>>;
  value?: InputMaybe<Scalars['String']['input']>;
};

export type UsageCoverage = {
  __typename: 'UsageCoverage';
  degradedSources: Array<Scalars['String']['output']>;
  state: Scalars['String']['output'];
  through: Maybe<Scalars['String']['output']>;
};

export type UsageRow = {
  __typename: 'UsageRow';
  kind: Maybe<Scalars['String']['output']>;
  tier: Maybe<Scalars['String']['output']>;
  total: Maybe<Scalars['Float']['output']>;
  unbilled: Maybe<Scalars['Boolean']['output']>;
};

export type UsageSummary = {
  __typename: 'UsageSummary';
  agentModel: AgentModelUsage;
  billing: Maybe<Billing>;
  buildMinutes: BuildMinutes;
  coverage: UsageCoverage;
  customDomains: Maybe<IncludedCustomDomains>;
  estimatedCost: Maybe<EstimatedCost>;
  freeInstanceHours: FreeInstanceHours;
  includedBandwidth: IncludedBandwidth;
  period: Maybe<Scalars['String']['output']>;
  services: Maybe<Array<Maybe<ServiceUsage>>>;
  workspaceId: Maybe<Scalars['String']['output']>;
};

export type User = {
  __typename: 'User';
  /** The uploaded avatar image, or null when there is none (the client then shows the default). */
  avatarDownload: Maybe<PresignedDownload>;
  id: Scalars['String']['output'];
  logThemeSetting: LogThemeSetting;
  otpEnabled: Scalars['Boolean']['output'];
  themeSetting: ThemeSetting;
};

export type ViewerCapabilities = {
  __typename: 'ViewerCapabilities';
  canCreate: Scalars['Boolean']['output'];
  canManage: Scalars['Boolean']['output'];
  canManageBilling: Scalars['Boolean']['output'];
  canManageKeys: Scalars['Boolean']['output'];
  canOperate: Scalars['Boolean']['output'];
  canView: Scalars['Boolean']['output'];
  canViewActivity: Scalars['Boolean']['output'];
  canViewBilling: Scalars['Boolean']['output'];
  canViewLogs: Scalars['Boolean']['output'];
  canViewSensitive: Scalars['Boolean']['output'];
  fresh: Scalars['Boolean']['output'];
  grants: Array<CapabilityGrant>;
  role: Maybe<Scalars['String']['output']>;
};

export type WebhookDelivery = {
  __typename: 'WebhookDelivery';
  attemptNumber: Maybe<Scalars['Int']['output']>;
  cursor: Maybe<Scalars['String']['output']>;
  eventId: Maybe<Scalars['String']['output']>;
  eventType: Maybe<Scalars['String']['output']>;
  id: Maybe<Scalars['String']['output']>;
  nextAttemptAt: Maybe<Scalars['String']['output']>;
  parentStatus: Maybe<Scalars['String']['output']>;
  requestBody: Maybe<Scalars['String']['output']>;
  responseBody: Maybe<Scalars['String']['output']>;
  sentAt: Maybe<Scalars['String']['output']>;
  serviceId: Maybe<Scalars['String']['output']>;
  serviceName: Maybe<Scalars['String']['output']>;
  status: Maybe<Scalars['String']['output']>;
  statusCode: Maybe<Scalars['Int']['output']>;
  transportError: Maybe<Scalars['String']['output']>;
};

export type WebhookEndpoint = {
  __typename: 'WebhookEndpoint';
  createdAt: Maybe<Scalars['String']['output']>;
  createdBy: Maybe<Scalars['String']['output']>;
  disabledReason: Maybe<Scalars['String']['output']>;
  enabled: Maybe<Scalars['Boolean']['output']>;
  eventTypes: Maybe<Array<Maybe<Scalars['String']['output']>>>;
  id: Maybe<Scalars['String']['output']>;
  latestParentStatus: Maybe<Scalars['String']['output']>;
  latestSentAt: Maybe<Scalars['String']['output']>;
  latestStatus: Maybe<Scalars['String']['output']>;
  name: Maybe<Scalars['String']['output']>;
  ownerId: Maybe<Scalars['String']['output']>;
  secret: Maybe<Scalars['String']['output']>;
  updatedAt: Maybe<Scalars['String']['output']>;
  url: Maybe<Scalars['String']['output']>;
};

export type Workspace = {
  __typename: 'Workspace';
  /** The uploaded avatar image, or null when there is none (the client then shows the default). */
  avatarDownload: Maybe<PresignedDownload>;
  createdAt: Maybe<Scalars['String']['output']>;
  id: Maybe<Scalars['String']['output']>;
  ipAllowList: Array<IpAllowListEntry>;
  name: Maybe<Scalars['String']['output']>;
  organization: Maybe<WorkspaceOrganization>;
  overlappingDeployPolicy: Scalars['String']['output'];
  plan: Maybe<Scalars['String']['output']>;
  primary: Scalars['Boolean']['output'];
  privacy: Maybe<Scalars['String']['output']>;
  requireGoogleLogin: Maybe<Scalars['Boolean']['output']>;
  requireTwoFactor: Maybe<Scalars['Boolean']['output']>;
  role: Maybe<Scalars['String']['output']>;
  slug: Maybe<Scalars['String']['output']>;
};

/** Where a workspace's invoices and billing notices go (w6/m627). email is the owner's account email on Hobby, and on a higher plan until the workspace sets its own; configurable is whether its plan lets it set one (Pro and higher). */
export type WorkspaceBillingEmail = {
  __typename: 'WorkspaceBillingEmail';
  configurable: Scalars['Boolean']['output'];
  email: Scalars['String']['output'];
  workspaceId: Scalars['String']['output'];
};

/** The company name, address and VAT or tax ID a workspace's invoices carry, as Render's Billing page billing info. billTo is the name invoices bill: the company name, else the workspace's name. */
export type WorkspaceBillingInfo = {
  __typename: 'WorkspaceBillingInfo';
  address: Maybe<BillingAddress>;
  billTo: Scalars['String']['output'];
  companyName: Scalars['String']['output'];
  customerReady: Scalars['Boolean']['output'];
  taxId: Maybe<BillingTaxId>;
  workspaceId: Scalars['String']['output'];
};

export type WorkspaceBillingReadiness = {
  __typename: 'WorkspaceBillingReadiness';
  customerReady: Maybe<Scalars['Boolean']['output']>;
  lifecycle: Maybe<BillingLifecycle>;
  mode: Maybe<Scalars['String']['output']>;
  paymentMethodBrand: Maybe<Scalars['String']['output']>;
  paymentMethodLast4: Maybe<Scalars['String']['output']>;
  paymentMethodOnboardingRequired: Maybe<Scalars['Boolean']['output']>;
  paymentMethodReady: Maybe<Scalars['Boolean']['output']>;
  paymentMethodRejection: Maybe<PaymentMethodRejection>;
  paymentMethodRequired: Maybe<Scalars['Boolean']['output']>;
  subscriptionReady: Maybe<Scalars['Boolean']['output']>;
  tax: Maybe<BillingTaxReadiness>;
  workspaceId: Maybe<Scalars['String']['output']>;
};

export type WorkspaceCreationAttempt = {
  __typename: 'WorkspaceCreationAttempt';
  billingEmail: Maybe<Scalars['String']['output']>;
  clientSecret: Maybe<Scalars['String']['output']>;
  id: Maybe<Scalars['String']['output']>;
  name: Maybe<Scalars['String']['output']>;
  paymentRequired: Maybe<Scalars['Boolean']['output']>;
  plan: Maybe<Scalars['String']['output']>;
  publishableKey: Maybe<Scalars['String']['output']>;
  state: Maybe<Scalars['String']['output']>;
};

export type WorkspaceCreationPolicy = {
  __typename: 'WorkspaceCreationPolicy';
  mode: Maybe<Scalars['String']['output']>;
  paymentRequired: Maybe<Scalars['Boolean']['output']>;
  providerAvailable: Maybe<Scalars['Boolean']['output']>;
};

export type WorkspaceInvite = {
  __typename: 'WorkspaceInvite';
  createdAt: Maybe<Scalars['String']['output']>;
  email: Maybe<Scalars['String']['output']>;
  expiresAt: Maybe<Scalars['String']['output']>;
  id: Maybe<Scalars['String']['output']>;
  role: Maybe<Scalars['String']['output']>;
};

export type WorkspaceInvitePreview = {
  __typename: 'WorkspaceInvitePreview';
  alreadyMember: Scalars['Boolean']['output'];
  inviteId: Maybe<Scalars['String']['output']>;
  inviterEmail: Maybe<Scalars['String']['output']>;
  inviterName: Maybe<Scalars['String']['output']>;
  role: Maybe<Scalars['String']['output']>;
  workspaceId: Maybe<Scalars['String']['output']>;
  workspaceName: Maybe<Scalars['String']['output']>;
};

export type WorkspaceInviteResult = {
  __typename: 'WorkspaceInviteResult';
  errors: Array<InviteEmailError>;
  invites: Array<WorkspaceInvite>;
  success: Array<Scalars['String']['output']>;
};

export type WorkspaceMember = {
  __typename: 'WorkspaceMember';
  /** The uploaded avatar image, or null when there is none (the client then shows the default). */
  avatarDownload: Maybe<PresignedDownload>;
  createdAt: Maybe<Scalars['String']['output']>;
  email: Maybe<Scalars['String']['output']>;
  identityResolved: Scalars['Boolean']['output'];
  isOwner: Scalars['Boolean']['output'];
  isSelf: Scalars['Boolean']['output'];
  mfaEnabled: Maybe<Scalars['Boolean']['output']>;
  role: Maybe<Scalars['String']['output']>;
  userId: Maybe<Scalars['String']['output']>;
};

export type WorkspaceOrganization = {
  __typename: 'WorkspaceOrganization';
  allowedLoginMethods: Array<Scalars['String']['output']>;
  id: Scalars['String']['output'];
  name: Scalars['String']['output'];
  primaryWorkspaceId: Scalars['String']['output'];
  requireGoogleLogin: Scalars['Boolean']['output'];
  requireTwoFactor: Scalars['Boolean']['output'];
};

/** One refusal changeWorkspacePlan would give for a plan (w3/m708): Render's plan page names each under Plan selection errors before Select plan. */
export type WorkspacePlanChangeBlocker = {
  __typename: 'WorkspacePlanChangeBlocker';
  items: Array<Scalars['String']['output']>;
  kind: Scalars['String']['output'];
  limit: Maybe<Scalars['Int']['output']>;
};

/** One effect moving a workspace to a lower plan applies (w3/165): listed on the downgrade confirmation before the typed phrase. */
export type WorkspacePlanChangeEffect = {
  __typename: 'WorkspacePlanChangeEffect';
  from: Maybe<Scalars['Int']['output']>;
  items: Array<Scalars['String']['output']>;
  kind: Scalars['String']['output'];
  to: Maybe<Scalars['Int']['output']>;
};

export type WorkspaceSeatUsage = {
  __typename: 'WorkspaceSeatUsage';
  assignableRoles: Maybe<Array<Maybe<Scalars['String']['output']>>>;
  limit: Maybe<Scalars['Int']['output']>;
  used: Maybe<Scalars['Int']['output']>;
};
