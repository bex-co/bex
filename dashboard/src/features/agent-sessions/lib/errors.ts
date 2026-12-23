// Typed error mapping for agent-session operations. bex-api reports coded
// availability, validation, and conflict errors (backend/internal/agentsessions,
// internal/sessionegress) carrying machine-readable params. Mapping keys off
// the stable code (`graphQLErrorCode`), never a message substring, so backend
// copy changes have no effect on which UI branch fires.

import { CombinedGraphQLErrors, ServerError } from "@apollo/client/errors";
import {
  graphQLErrorCode,
  mutationErrorMessage,
  refusedEntry,
} from "@/common/lib/graphql-error";

/** Structured params carried on a coded agent-session error's extensions. */
export interface AgentSessionErrorParams {
  /** Egress-allowlist rejection reason (AGENT_SESSION_EGRESS_ALLOWLIST_INVALID). */
  reason?: string;
  /** The refused allowlist entry's position in the list the request sent. */
  index?: number;
  /**
   * The refused allowlist entry, read from the list the request sent at
   * `index`: the server repeats no value it refused (ADR006, w22/m1215).
   */
  entry?: string;
  /** The offending input field, when the backend named one. */
  field?: string;
  /** The session's current phase, on a conflict (NOT_STEERABLE/TURN_IN_FLIGHT). */
  phase?: string;
  [key: string]: unknown;
}

/**
 * Codes whose copy depends on a param: each names the message variant
 * (`agentSessions.errors.<CODE>_<variant>`) its params select, or null for the
 * plain message. The trust-tier session limit (ADR091 D10.1) names its cause:
 * a new workspace, or one held back by a failed or disputed payment. A
 * refused gh binding (w10/m561) names why: an on under the workspace's
 * mandatory off, or a caller who is not a workspace admin (w10/044).
 */
const MESSAGE_VARIANTS: Record<
  string,
  (params: AgentSessionErrorParams) => string | null
> = {
  AGENT_SESSION_TRUST_LIMIT: (params) =>
    params.locked === true ? "locked" : null,
  AGENT_SESSION_GITHUB_CLI_LOCKED: (params) =>
    params.reason === "admin_required" ? "adminRequired" : null,
  AGENT_SESSION_EGRESS_ALLOWLIST_INVALID: (params) =>
    params.entry === undefined ? "unnamed" : null,
};

/**
 * A coded `AGENT_SESSION_*` failure. Carries the stable `code`, an i18n-ready
 * `messageKey` (`agentSessions.errors.<CODE>`) the caller resolves through
 * `t()`, the server's human message as the fallback, and the structured
 * `params` (egress errors carry `{reason, index}`, and `entry` when the list
 * the request sent has it).
 */
export class AgentSessionError extends Error {
  readonly code: string;
  readonly messageKey: string;
  readonly params: AgentSessionErrorParams;

  constructor(code: string, message: string, params: AgentSessionErrorParams) {
    super(message);
    this.name = "AgentSessionError";
    this.code = code;
    const variant = MESSAGE_VARIANTS[code]?.(params);
    this.messageKey = `agentSessions.errors.${code}${variant ? `_${variant}` : ""}`;
    this.params = params;
  }
}

/**
 * Resolves a typed agent-session error into a display string via `t()`: the
 * availability copy for a configuration/dependency/storage refusal, the coded
 * `agentSessions.errors.*` message (with params + server fallback) for any other
 * coded error, else an uncoded server refusal, else generic copy — never a
 * transport failure's raw text ("Failed to fetch"). Callers own only the sink
 * (toast vs inline state); this keeps the error→copy mapping in one place.
 * Note: a caller that needs to branch on the *kind* (e.g. the create composer
 * anchoring a coded error to a form field) still inspects the typed error itself.
 */
export function agentSessionErrorMessage(
  err: unknown,
  t: (key: string, params?: Record<string, string | number>) => string,
): string {
  const availabilityCopy = agentSessionAvailabilityCopy(err);
  if (availabilityCopy) return t(availabilityCopy.bodyKey);
  if (err instanceof AgentSessionError) {
    return t(err.messageKey, { ...err.params, defaultValue: err.message });
  }
  return mutationErrorMessage(err, t("common.errorDefaultMessage"));
}

export interface AgentSessionAvailabilityCopy {
  titleKey: string;
  bodyKey: string;
  destructive: boolean;
}

const AVAILABILITY_COPY: Record<string, AgentSessionAvailabilityCopy> = {
  AGENT_SESSION_NOT_CONFIGURED: {
    titleKey: "agentSessions.unavailableTitle",
    bodyKey: "agentSessions.unavailableBody",
    destructive: false,
  },
  AGENT_SESSION_DEPENDENCY_UNAVAILABLE: {
    titleKey: "agentSessions.dependencyUnavailableTitle",
    bodyKey: "agentSessions.dependencyUnavailableBody",
    destructive: true,
  },
};

/** The single code→title/body mapping used by create and generic error sinks. */
export function agentSessionAvailabilityCopy(
  err: unknown,
): AgentSessionAvailabilityCopy | null {
  return err instanceof AgentSessionError
    ? (AVAILABILITY_COPY[err.code] ?? null)
    : null;
}

// The codes this file types: the session's own, and a queued message's
// (`AGENT_QUEUED_MESSAGE_*`, ADR047 D12: not found, already dispatched, owned
// attachments), which share the same `agentSessions.errors.*` messages.
const AGENT_SESSION_CODE = /^AGENT_(SESSION|QUEUED_MESSAGE)_/;

/**
 * Pulls the flattened extension params (minus `code`) off one GraphQL error.
 * A refused egress entry is the one `sent` holds at the refusal's `index`;
 * an `entry` the server sent is never shown.
 */
function extensionParams(
  extensions: Record<string, unknown> | undefined,
  sent: SentLists,
): AgentSessionErrorParams {
  const out: AgentSessionErrorParams = {};
  if (!extensions) return out;
  for (const [key, value] of Object.entries(extensions)) {
    if (key === "code" || key === "entry") continue;
    out[key] = value;
  }
  const entry = refusedEntry(sent.egressAllowlist, out.index);
  if (entry !== undefined) out.entry = entry;
  return out;
}

/** The lists a request sent, which a refusal names entries of by index. */
export interface SentLists {
  egressAllowlist?: readonly string[];
}

/**
 * Normalizes an Apollo operation rejection into a typed agent-session error:
 * coded GraphQL failures preserve their `AGENT_SESSION_*` or
 * `AGENT_QUEUED_MESSAGE_*` code (an
 * unconfigured platform is AGENT_SESSION_NOT_CONFIGURED), and a cause-less
 * transport 503 becomes dependency-unavailable. Other failures, wording that
 * merely says "not configured" included, stay unchanged (w5/m130). `sent`
 * is what the request sent, so a refused egress entry is named from it.
 */
export function toAgentSessionError(
  err: unknown,
  sent: SentLists = {},
): unknown {
  // A raw non-GraphQL 503 carries no cause code. Treat it as retryable rather
  // than claiming the platform was never configured — only the explicit code
  // is allowed to produce operator-directed copy.
  if (ServerError.is(err) && err.statusCode === 503) {
    return new AgentSessionError(
      "AGENT_SESSION_DEPENDENCY_UNAVAILABLE",
      "agent session dependencies are temporarily unavailable",
      {},
    );
  }
  if (CombinedGraphQLErrors.is(err)) {
    for (const item of err.errors) {
      const code = graphQLErrorCode(item);
      if (code !== null && AGENT_SESSION_CODE.test(code)) {
        return new AgentSessionError(
          code,
          item.message,
          extensionParams(item.extensions as Record<string, unknown>, sent),
        );
      }
    }
  }
  return err;
}
