// Pure, render-free lifecycle helpers for cloud coding-agent sessions
// (ADR047 / w11/m6). The backend owns the phase vocabulary (agentsessions
// models.go); this mirrors it as display metadata + supervision predicates so
// the phone never invents a phase and cancel eligibility stays consistent with
// the server's terminal states. Kept pure so a unit test can assert it.

export interface SessionPhaseView {
  labelKey: string;
  /** The theme's color for the phase, wherever the app shows it. */
  color: "primary" | "success" | "error" | "mutedForeground";
  terminal: boolean;
  cancelable: boolean;
}

// The eight server phases (agentsessions/models.go). Since w10/m15 an idle
// session's sandbox closes after its idle grace (5m since w6/m563) and the session stays completed/failed. Only non-terminal, non-canceling phases are
// cancelable — a completed/failed/canceled session cannot be canceled again,
// matching the server's idempotent Cancel.
const PHASES: Record<string, SessionPhaseView> = {
  creating: {
    labelKey: "agentSessions.phase.creating",
    color: "primary",
    terminal: false,
    cancelable: true,
  },
  running: {
    labelKey: "agentSessions.phase.running",
    color: "primary",
    terminal: false,
    cancelable: true,
  },
  resuming: {
    labelKey: "agentSessions.phase.resuming",
    color: "primary",
    terminal: false,
    cancelable: true,
  },
  redispatching: {
    labelKey: "agentSessions.phase.redispatching",
    color: "primary",
    terminal: false,
    cancelable: true,
  },
  completed: {
    labelKey: "agentSessions.phase.completed",
    color: "success",
    terminal: true,
    cancelable: false,
  },
  failed: {
    labelKey: "agentSessions.phase.failed",
    color: "error",
    terminal: true,
    cancelable: false,
  },
  canceling: {
    labelKey: "agentSessions.phase.canceling",
    color: "mutedForeground",
    terminal: false,
    cancelable: false,
  },
  canceled: {
    labelKey: "agentSessions.phase.canceled",
    color: "mutedForeground",
    terminal: true,
    cancelable: false,
  },
};

const UNKNOWN: SessionPhaseView = {
  labelKey: "agentSessions.phase.unknown",
  color: "mutedForeground",
  terminal: false,
  cancelable: false,
};

export function sessionPhaseView(
  phase: string | null | undefined,
): SessionPhaseView {
  if (!phase) return UNKNOWN;
  return PHASES[phase] ?? UNKNOWN;
}

export function isTerminalPhase(phase: string | null | undefined): boolean {
  return sessionPhaseView(phase).terminal;
}

export function isCancelablePhase(phase: string | null | undefined): boolean {
  return sessionPhaseView(phase).cancelable;
}

export interface SessionOrderable {
  phase?: string | null;
  updatedAt?: string | null;
  createdAt?: string | null;
}

// Supervision ordering: active sessions first (they need attention now), then
// most-recently-updated. A missing timestamp sorts last within its group so a
// malformed row never jumps the list.
export function orderSessions<T extends SessionOrderable>(sessions: T[]): T[] {
  const rank = (s: T): number => (isTerminalPhase(s.phase) ? 1 : 0);
  const millis = (iso: string | null | undefined): number => {
    if (!iso) return -Infinity;
    const t = Date.parse(iso);
    return Number.isNaN(t) ? -Infinity : t;
  };
  return [...sessions].sort((a, b) => {
    const byActive = rank(a) - rank(b);
    if (byActive !== 0) return byActive;
    return (
      millis(b.updatedAt ?? b.createdAt) - millis(a.updatedAt ?? a.createdAt)
    );
  });
}
