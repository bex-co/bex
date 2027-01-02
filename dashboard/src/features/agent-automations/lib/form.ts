// The automation form's pure machinery (ADR101 D9): the draft values, the
// client checks that mirror the server's shape rules, the API input, and the
// mapping of the server's named errors onto the field they concern.

import { CombinedGraphQLErrors } from "@apollo/client/errors";
import {
  graphQLErrorCode,
  mutationErrorMessage,
} from "@/common/lib/graphql-error";
import type {
  AgentAutomationInput,
  AgentAutomationTemplateInput,
} from "@/graphql/definitions";
import { SKILL_NAME_PATTERN } from "@/features/agent-environment/lib/skills";
import {
  AGENT_OPTIONS,
  type AgentOption,
} from "@/features/agent-sessions/lib/composer";
import {
  composerSkillsInput,
  composerSkillsValid,
  type ComposerSkill,
} from "@/features/agent-sessions/lib/composer-skills";
import {
  AgentSessionError,
  toAgentSessionError,
} from "@/features/agent-sessions/lib/errors";
import { AGENT_SESSION_REPO_NOT_CONNECTED } from "@/features/agent-sessions/lib/mapper";
import { parseSpendLimit } from "@/features/agent-sessions/lib/spend-limit";
import {
  githubCliBinding,
  githubCliChoice,
  type GithubCliChoice,
} from "@/features/agent-sessions/lib/github-cli";
import {
  DEFAULT_EMAIL_NOTIFICATION,
  isEmailNotification,
  type EmailNotification,
} from "@/features/agent-automations/lib/display";
import {
  defaultScheduleDraft,
  draftToScheduleInput,
  scheduleProblems,
  scheduleToDraft,
  type ScheduleDraft,
  type ScheduleProblems,
} from "@/features/agent-automations/lib/schedule";
import type { AgentAutomationFieldsFragment } from "@/graphql/definitions";

export const MAX_NAME_LENGTH = 64;

export interface AutomationFormValues {
  name: string;
  task: string;
  repo: string;
  agent: AgentOption;
  /**
   * The model each run uses (w10/m516): one of the agent's catalog models, a
   * free-form id on the workspace's own key, or "" for the agent's default.
   */
  model: string;
  /**
   * The sandbox template each run uses (w10/m519): one of the workspace's
   * templates, or "" for the workspace default in force when it fires.
   */
  template: string;
  /**
   * The gh binding of each run's session (w10/m561): inherit follows the
   * workspace's automations default, on or off binds it.
   */
  githubCli: GithubCliChoice;
  /** Typed as-is; blank means no ceiling, which the platform model needs. */
  spendLimit: string;
  secretNames: string[];
  skills: ComposerSkill[];
  schedule: ScheduleDraft;
  /** Which run outcomes email the creator (w9/m343). */
  emailNotifications: EmailNotification;
  /**
   * Whether a run-end email quotes the session's final agent response
   * (ADR101 D7, Devin's include_final_response); off by default.
   */
  includeFinalResponse: boolean;
  /**
   * Template fields the form does not edit but must not drop on an update
   * (the template is replaced whole): branch, title, tags, output contract,
   * egress.
   */
  carried: Omit<
    AgentAutomationTemplateInput,
    "task" | "repo" | "agentConfig" | "maxSpendUSD" | "secretNames" | "skills"
  >;
}

export function emptyFormValues(timezone?: string): AutomationFormValues {
  return {
    name: "",
    task: "",
    repo: "",
    agent: "claude",
    model: "",
    template: "",
    githubCli: "inherit",
    spendLimit: "",
    secretNames: [],
    skills: [],
    schedule: defaultScheduleDraft(timezone),
    emailNotifications: DEFAULT_EMAIL_NOTIFICATION,
    includeFinalResponse: false,
    carried: {},
  };
}

function isAgentOption(value: string): value is AgentOption {
  return (AGENT_OPTIONS as readonly string[]).includes(value);
}

/** The edit form's starting values for a stored automation. */
export function valuesFromAutomation(
  automation: AgentAutomationFieldsFragment,
): AutomationFormValues {
  const tpl = automation.template;
  const schedule = automation.triggers[0]?.schedule;
  return {
    name: automation.name,
    task: tpl.task,
    repo: tpl.repo ?? "",
    agent: isAgentOption(tpl.agentConfig.agent)
      ? tpl.agentConfig.agent
      : "claude",
    model: tpl.agentConfig.model ?? "",
    template: tpl.agentConfig.template ?? "",
    githubCli: githubCliChoice(tpl.agentConfig.githubCli),
    spendLimit: tpl.maxSpendUSD != null ? String(tpl.maxSpendUSD) : "",
    secretNames: tpl.secretNames ?? [],
    skills: (tpl.skills ?? []).map((s) => ({
      name: s.name,
      ...(s.arguments ? { arguments: s.arguments } : {}),
    })),
    schedule: schedule ? scheduleToDraft(schedule) : defaultScheduleDraft(),
    emailNotifications: isEmailNotification(automation.notifications.email)
      ? automation.notifications.email
      : DEFAULT_EMAIL_NOTIFICATION,
    includeFinalResponse: automation.notifications.includeFinalResponse,
    carried: {
      branch: tpl.branch ?? undefined,
      title: tpl.title ?? undefined,
      tags: tpl.tags ?? undefined,
      egressAllowlist: tpl.egressAllowlist ?? undefined,
      outputSchema: tpl.outputSchema ?? undefined,
      outputRequired: tpl.outputRequired ?? undefined,
    },
  };
}

export type FormField =
  | "name"
  | "task"
  | "repo"
  | "model"
  | "template"
  | "githubCli"
  | "spendLimit"
  | "emailNotifications"
  | "skills"
  | "schedule";

export interface FormProblems {
  fields: Partial<Record<FormField, string>>;
  schedule: ScheduleProblems;
}

/** The first problem's field in on-screen order, for focus; null when valid. */
export function hasProblems(p: FormProblems): boolean {
  return Object.keys(p.fields).length > 0 || Object.keys(p.schedule).length > 0;
}

/** A spend limit that is missing or wrong where the platform model needs one. */
const SPEND_LIMIT_REQUIRED = "agentAutomations.problem.spendLimitRequired";

/**
 * Client-side checks, as locale keys. The server stays the authority.
 * `platform` says that the chosen agent is known to run on the platform model,
 * which needs a spend limit.
 */
export function validateForm(
  values: AutomationFormValues,
  {
    platform = false,
    now = Date.now(),
  }: { platform?: boolean; now?: number } = {},
): FormProblems {
  const fields: FormProblems["fields"] = {};
  const name = values.name.trim();
  if (name === "") fields.name = "agentAutomations.problem.nameRequired";
  else if (name.length > MAX_NAME_LENGTH || !SKILL_NAME_PATTERN.test(name)) {
    fields.name = "agentAutomations.problem.nameInvalid";
  }
  if (values.task.trim() === "") {
    fields.task = "agentAutomations.problem.taskRequired";
  }
  const spend = parseSpendLimit(values.spendLimit);
  if (platform && (!spend.ok || spend.value == null)) {
    fields.spendLimit = SPEND_LIMIT_REQUIRED;
  } else if (!spend.ok) {
    fields.spendLimit = "agentAutomations.problem.spendLimit";
  }
  if (!composerSkillsValid(values.skills)) {
    fields.skills = "agentAutomations.problem.skills";
  }
  return { fields, schedule: scheduleProblems(values.schedule, now) };
}

/** The create/update input for valid values. */
export function toAutomationInput(
  values: AutomationFormValues,
  options: { ifVersion?: number } = {},
): AgentAutomationInput {
  const spend = parseSpendLimit(values.spendLimit);
  const model = values.model.trim();
  const githubCli = githubCliBinding(values.githubCli);
  const template: AgentAutomationTemplateInput = {
    ...values.carried,
    task: values.task.trim(),
    repo: values.repo.trim() || null,
    agentConfig: {
      agent: values.agent,
      ...(model ? { model } : {}),
      ...(values.template ? { template: values.template } : {}),
      ...(githubCli !== undefined ? { githubCli } : {}),
    },
    maxSpendUSD: spend.ok ? spend.value : null,
    secretNames: [...values.secretNames].sort(),
    skills: composerSkillsInput(values.skills),
  };
  // outputSchema travels as JSON text; the stored value is already text.
  return {
    name: values.name.trim(),
    triggers: [
      { type: "schedule", schedule: draftToScheduleInput(values.schedule) },
    ],
    template,
    notifications: {
      email: values.emailNotifications,
      includeFinalResponse: values.includeFinalResponse,
    },
    ...(options.ifVersion != null ? { ifVersion: options.ifVersion } : {}),
  };
}

/** Where a server refusal is shown. */
export type ErrorTarget = FormField | "general";

export interface MappedError {
  target: ErrorTarget;
  /** A schedule sub-field the refusal named, when it did. */
  scheduleField?: keyof ScheduleProblems;
  /** The server's own message, shown next to the field. */
  message: string;
  /**
   * The form's own copy for a refusal it words itself (the gh binding's,
   * w10/m561, an unconnected repository's, w9-routine/175, a spend limit's and
   * a taken name's, w3-routine/390, a schedule's and a model's,
   * w3-routine/403), shown instead of `message`.
   */
  messageKey?: string;
  /** The params `messageKey` interpolates. */
  messageParams?: Record<string, string | number>;
  code: string | null;
}

const SCHEDULE_FIELDS: Record<string, keyof ScheduleProblems> = {
  frequency: "frequency",
  minute: "minute",
  at: "at",
  weekdays: "weekdays",
  runAt: "runAt",
  cron: "cron",
  timezone: "timezone",
  endsAt: "endsOn",
};

/** An offending input field name from the server mapped to the form's field. */
function targetForField(
  field: string,
): Pick<MappedError, "target" | "scheduleField"> {
  const bare = field.replace(/^triggers(\[\d+\])?\.?(schedule\.)?/, "");
  if (field.startsWith("triggers") && bare === "")
    return { target: "schedule" };
  const sub = SCHEDULE_FIELDS[bare];
  if (sub) return { target: "schedule", scheduleField: sub };
  // notifications.*: every notification refusal shows on the email setting
  // (w9/m343); the final response switch beside it has no error line.
  if (field === "notifications" || field.startsWith("notifications.")) {
    return { target: "emailNotifications" };
  }
  switch (field) {
    case "name":
      return { target: "name" };
    case "template.maxSpendUSD":
    case "maxSpendUSD":
      return { target: "spendLimit" };
    case "template.repo":
    case "repo":
      return { target: "repo" };
    case "template.task":
    case "task":
    case "agentConfig.task":
      return { target: "task" };
    case "template.skills":
    case "skills":
      return { target: "skills" };
    case "template.agentConfig.model":
    case "agentConfig.model":
      return { target: "model" };
    case "template.agentConfig.template":
    case "agentConfig.template":
      return { target: "template" };
    case "template.agentConfig.githubCli":
    case "agentConfig.githubCli":
      return { target: "githubCli" };
    default:
      return { target: "general" };
  }
}

const CODE_TARGETS: Record<string, ErrorTarget> = {
  AGENT_AUTOMATION_SCHEDULE_INVALID: "schedule",
  AGENT_AUTOMATION_SCHEDULE_PAST: "schedule",
  AGENT_SESSION_SPEND_LIMIT_INVALID: "spendLimit",
};

/**
 * The refusals the form words itself, in another page's words where one has
 * them already. A code that covers several problems is followed by the
 * refusal's reason or, when it gives none, by the field it names.
 */
const OWN_COPY: Record<
  string,
  Pick<MappedError, "target" | "scheduleField" | "messageKey">
> = {
  "AGENT_AUTOMATION_SCHEDULE_INVALID cron": {
    target: "schedule",
    scheduleField: "cron",
    messageKey: "agentAutomations.problem.cronInvalid",
  },
  "AGENT_AUTOMATION_SCHEDULE_INVALID timezone": {
    target: "schedule",
    scheduleField: "timezone",
    messageKey: "agentAutomations.problem.timezone",
  },
  // Every field is valid and no run is to come. The server names `cron` for
  // both, whatever the frequency.
  "AGENT_AUTOMATION_SCHEDULE_INVALID never_fires": {
    target: "schedule",
    scheduleField: "cron",
    messageKey: "services.cronScheduleNeverFires",
  },
  "AGENT_AUTOMATION_SCHEDULE_INVALID ends_before_first_fire": {
    target: "schedule",
    scheduleField: "endsOn",
    messageKey: "agentAutomations.problem.endsOnTooEarly",
  },
  AGENT_AUTOMATION_SCHEDULE_TOO_FREQUENT: {
    target: "schedule",
    scheduleField: "cron",
    messageKey: "agentAutomations.problem.cronTooFrequent",
  },
  "AGENT_AUTOMATION_SCHEDULE_PAST runAt": {
    target: "schedule",
    scheduleField: "runAt",
    messageKey: "agentAutomations.problem.runAtPast",
  },
  "AGENT_AUTOMATION_SCHEDULE_PAST endsAt": {
    target: "schedule",
    scheduleField: "endsOn",
    messageKey: "agentAutomations.problem.endsOnPast",
  },
  "AGENT_SESSION_INPUT_INVALID agentConfig.model": {
    target: "model",
    messageKey: "agentEnvironment.modelInvalid",
  },
  AGENT_SESSION_MODEL_NOT_OFFERED: {
    target: "model",
    messageKey: "agentSessions.errors.AGENT_SESSION_MODEL_NOT_OFFERED",
  },
  AGENT_SESSION_MODEL_PINNED: {
    target: "model",
    messageKey: "agentSessions.errors.AGENT_SESSION_MODEL_PINNED",
  },
  // A gh binding refused as on (w10/m561): a creator who is not a workspace
  // admin, or else the workspace's mandatory off.
  "AGENT_AUTOMATION_GITHUB_CLI_LOCKED admin_required": {
    target: "githubCli",
    messageKey: "agentAutomations.problem.githubCliAdminRequired",
  },
  AGENT_AUTOMATION_GITHUB_CLI_LOCKED: {
    target: "githubCli",
    messageKey: "agentAutomations.problem.githubCliMandatory",
  },
  AGENT_AUTOMATION_SPEND_LIMIT_REQUIRED: {
    target: "spendLimit",
    messageKey: SPEND_LIMIT_REQUIRED,
  },
  // A limit on a workspace that runs on its own model key.
  AGENT_SESSION_SPEND_LIMIT_UNAVAILABLE: {
    target: "spendLimit",
    messageKey: "agentSessions.errors.AGENT_SESSION_SPEND_LIMIT_UNAVAILABLE",
  },
  [AGENT_SESSION_REPO_NOT_CONNECTED]: {
    target: "repo",
    messageKey: "agentSessions.errors.AGENT_SESSION_REPO_NOT_CONNECTED",
  },
};

/**
 * Maps a refused create/update onto the field it concerns: the `field`
 * extension the server names wins, the error code decides otherwise, and
 * anything else is a general message above the form. The message is the
 * server's own wording; a transport failure falls back to `fallback`. A
 * refused egress allowlist entry is worded as a session's is, named from the
 * template `sent` carried at the refusal's `index`: the server repeats no
 * value (w22/m1215).
 */
export function mapAutomationError(
  err: unknown,
  fallback: string,
  sent?: AgentAutomationInput,
): MappedError {
  const message = mutationErrorMessage(err, fallback);
  if (CombinedGraphQLErrors.is(err)) {
    const first = err.errors[0];
    const code = graphQLErrorCode(first);
    const field = first?.extensions?.["field"];
    if (code === "AGENT_SESSION_EGRESS_ALLOWLIST_INVALID") {
      const refusal = toAgentSessionError(err, {
        egressAllowlist: sent?.template?.egressAllowlist ?? undefined,
      });
      if (refusal instanceof AgentSessionError) {
        const { entry, reason } = refusal.params;
        return {
          target: "general",
          message,
          messageKey: refusal.messageKey,
          messageParams: {
            reason: reason ?? "",
            ...(entry === undefined ? {} : { entry }),
          },
          code,
        };
      }
    }
    const cause = String(first?.extensions?.["reason"] ?? field);
    const own = code
      ? (OWN_COPY[`${code} ${cause}`] ?? OWN_COPY[code])
      : undefined;
    if (own) {
      return {
        ...own,
        message,
        ...(own.target === "model"
          ? {
              messageParams: {
                // The server does not repeat a model it does not know.
                model: sent?.template?.agentConfig.model ?? "",
                pinnedModel: String(first?.extensions?.["pinnedModel"] ?? ""),
              },
            }
          : {}),
        code,
      };
    }
    // A stale version shares the code. It is not the name's fault, and stays a
    // general message.
    if (code === "AGENT_AUTOMATION_CONFLICT" && /\bname\b/i.test(message)) {
      return {
        target: "name",
        message,
        messageKey: "agentAutomations.problem.nameTaken",
        code,
      };
    }
    if (typeof field === "string") {
      const mapped = targetForField(field);
      if (mapped.target !== "general") return { ...mapped, message, code };
    }
    if (code && CODE_TARGETS[code]) {
      return { target: CODE_TARGETS[code], message, code };
    }
    return { target: "general", message, code };
  }
  return { target: "general", message, code: null };
}
