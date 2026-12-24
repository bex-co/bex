// How an automation's run outcomes and pauses are shown, and which actions a
// viewer may take (ADR101 D4, D9). Pure so the list, the detail page and the
// tests share one decision.

import {
  parseFailureCause,
  SANDBOX_CAPACITY,
  sandboxStartFailureCause,
  turnLimitCause,
} from "@/features/agent-sessions/lib/mapper";
import type {
  SandboxStartFailureCause,
  TurnLimitCause,
} from "@/features/agent-sessions/types";

export type OutcomeBadgeVariant =
  "success" | "secondary" | "outline" | "destructive";

export interface OutcomeDisplay {
  labelKey: string;
  variant: OutcomeBadgeVariant;
}

/** ADR101 D3/D7: claimed, started, skipped_overlap, failed_create, denied. */
const OUTCOMES: Record<string, OutcomeDisplay> = {
  started: { labelKey: "agentAutomations.outcome.started", variant: "success" },
  claimed: {
    labelKey: "agentAutomations.outcome.claimed",
    variant: "secondary",
  },
  skipped_overlap: {
    labelKey: "agentAutomations.outcome.skipped_overlap",
    variant: "outline",
  },
  failed_create: {
    labelKey: "agentAutomations.outcome.failed_create",
    variant: "destructive",
  },
  denied: {
    labelKey: "agentAutomations.outcome.denied",
    variant: "destructive",
  },
};

/** An outcome the dashboard does not know renders as itself, never as a blank. */
export function outcomeDisplay(outcome: string): OutcomeDisplay & {
  known: boolean;
} {
  const known = OUTCOMES[outcome];
  return known
    ? { ...known, known: true }
    : {
        labelKey: "agentAutomations.outcome.unknown",
        variant: "outline",
        known: false,
      };
}

/**
 * Where a started run's session stands when that, not the run's outcome, is
 * the news (ADR047 § w10/m497): it waits for a sandbox machine, so the run is
 * queued, not dropped; or its sandbox did not start for a cause on bex's side
 * (`SANDBOX_START_FAILED`), which is not a broken template (`failed_create`);
 * or its turn ended on a limit (w36/040), so its work is cut short.
 */
export type RunSessionStatus =
  | { kind: "waiting" }
  | { kind: "did_not_start"; cause: SandboxStartFailureCause }
  | { kind: "limit_reached"; cause: TurnLimitCause };

export function runSessionStatus(run: {
  outcome: string;
  session?: {
    state: string;
    waitingFor?: string | null;
    failureReasonCode?: string | null;
    failureCause?: string | null;
  } | null;
}): RunSessionStatus | null {
  const session = run.session;
  if (run.outcome !== "started" || !session) return null;
  if (session.state === "working" && session.waitingFor === SANDBOX_CAPACITY) {
    return { kind: "waiting" };
  }
  if (session.state !== "failed") return null;
  // The session page's own rules; a failed state is the failed phase.
  const view = {
    phase: "failed",
    failureReasonCode: session.failureReasonCode ?? null,
    failureCause: parseFailureCause(session.failureCause),
  } as const;
  const startCause = sandboxStartFailureCause(view);
  if (startCause) return { kind: "did_not_start", cause: startCause };
  const limit = turnLimitCause(view);
  return limit ? { kind: "limit_reached", cause: limit } : null;
}

/** The platform's pause reasons (ADR101 D3, D4): badge text and detail explanation. */
const PAUSED_REASONS = {
  repeated_failures: {
    badge: "agentAutomations.paused.repeated_failures",
    explain: "agentAutomations.pausedExplain.repeated_failures",
  },
  creator_lost_access: {
    badge: "agentAutomations.paused.creator_lost_access",
    explain: "agentAutomations.pausedExplain.creator_lost_access",
  },
  template_invalid: {
    badge: "agentAutomations.paused.template_invalid",
    explain: "agentAutomations.pausedExplain.template_invalid",
  },
  app_disconnected: {
    badge: "agentAutomations.paused.app_disconnected",
    explain: "agentAutomations.pausedExplain.app_disconnected",
  },
} as const;

const UNKNOWN_PAUSE = {
  badge: "agentAutomations.paused.unknown",
  explain: "agentAutomations.pausedExplain.unknown",
} as const;

function pauseCopy(reason: string | null | undefined) {
  if (!reason) return null;
  return (
    (
      PAUSED_REASONS as Record<
        string,
        (typeof PAUSED_REASONS)[keyof typeof PAUSED_REASONS]
      >
    )[reason] ?? UNKNOWN_PAUSE
  );
}

/** The locale key for a pause reason's badge; a manual pause has none. */
export function pausedReasonKey(
  reason: string | null | undefined,
): string | null {
  return pauseCopy(reason)?.badge ?? null;
}

/** The sentence explaining a platform pause on the detail page. */
export function pausedExplainKey(
  reason: string | null | undefined,
): string | null {
  return pauseCopy(reason)?.explain ?? null;
}

export type AutomationStatus = "active" | "paused" | "ended";

/** Active, paused (by a person or by the platform), or finished with no next fire. */
export function automationStatus(a: {
  enabled: boolean;
  pausedReason?: string | null;
  nextFireAt?: string | null;
}): AutomationStatus {
  if (!a.enabled || a.pausedReason) return "paused";
  return a.nextFireAt ? "active" : "ended";
}

/**
 * The email setting (w9/m343): which run outcomes email the creator, in the
 * form's order. A platform pause emails the creator whatever it says.
 */
export const EMAIL_NOTIFICATIONS = [
  "always",
  "on_failure",
  "on_success",
  "never",
] as const;

export type EmailNotification = (typeof EMAIL_NOTIFICATIONS)[number];

/** A create's setting unless the person picks another, as on the server. */
export const DEFAULT_EMAIL_NOTIFICATION: EmailNotification = "on_failure";

const EMAIL_NOTIFICATION_KEYS: Record<EmailNotification, string> = {
  always: "agentAutomations.emailNotifications.always",
  on_failure: "agentAutomations.emailNotifications.on_failure",
  on_success: "agentAutomations.emailNotifications.on_success",
  never: "agentAutomations.emailNotifications.never",
};

export function isEmailNotification(value: string): value is EmailNotification {
  return Object.hasOwn(EMAIL_NOTIFICATION_KEYS, value);
}

/** The setting in words; a value this dashboard does not know shows as itself. */
export function emailNotificationLabel(
  value: string,
  t: (key: string) => string,
): string {
  return isEmailNotification(value) ? t(EMAIL_NOTIFICATION_KEYS[value]) : value;
}

export interface ViewerRole {
  /** Fail-closed: true only on an affirmative, fresh capability answer. */
  canCreate: boolean;
  canManage: boolean;
  /** True when the viewer's workspace identity is the automation's creator. */
  isCreator: boolean;
}

export interface AutomationActions {
  /** Only the creator changes what runs. */
  edit: boolean;
  /** Pause, resume and Run now: the creator or an admin. */
  operate: boolean;
  /** Delete: the creator or an admin. */
  remove: boolean;
  /** Only an admin takes an automation over, and not their own. */
  takeOver: boolean;
}

/** Nothing allowed: the pending state, before the viewer's role is known. */
export const NO_ACTIONS: AutomationActions = {
  edit: false,
  operate: false,
  remove: false,
  takeOver: false,
};

export function automationActions(viewer: ViewerRole): AutomationActions {
  const creator = viewer.isCreator && viewer.canCreate;
  const operate = creator || viewer.canManage;
  return {
    edit: creator,
    operate,
    remove: operate,
    takeOver: viewer.canManage && !viewer.isCreator,
  };
}

/** Whether the pause/resume control currently pauses or resumes. */
export function pauseToggleKind(a: {
  enabled: boolean;
  pausedReason?: string | null;
}): "pause" | "resume" {
  return a.enabled && !a.pausedReason ? "pause" : "resume";
}
