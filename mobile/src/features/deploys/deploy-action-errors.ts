import type {
  DeployActionError,
  DeployActionErrorCode,
} from "./deploy-action-types";

export type MutationDelivery = "not_sent" | "possibly_sent";

/** Transport adapters use this to say whether a failed request left the device. */
export class DeployMutationFailure extends Error {
  constructor(
    message: string,
    readonly delivery: MutationDelivery,
    readonly cause?: unknown,
  ) {
    super(message);
    this.name = "DeployMutationFailure";
  }
}

type ErrorShape = {
  message?: unknown;
  name?: unknown;
  status?: unknown;
  statusCode?: unknown;
  code?: unknown;
  networkError?: unknown;
  graphQLErrors?: unknown;
};

type SettledOutcome = Pick<
  DeployActionError,
  "delivery" | "refreshRequired" | "retry"
>;

/** A refused send: the server answered, so nothing may have committed. */
const REJECTED_FINAL: SettledOutcome = {
  delivery: "rejected_by_server",
  refreshRequired: false,
  retry: "none",
};

/** A refused send the caller's history may already contradict: refresh first. */
const REJECTED_STALE: SettledOutcome = {
  delivery: "rejected_by_server",
  refreshRequired: true,
  retry: "after_refresh",
};

type CodeRule = {
  code: DeployActionErrorCode;
  statuses?: readonly number[];
  /** Matches status >= this when set (the 5xx family). */
  statusAtLeast?: number;
  /** Lower-cased message fragments. */
  fragments?: readonly string[];
  /** Error names (e.g. the DOM abort). */
  names?: readonly string[];
  /**
   * Fixed outcome for a code the server settled. When absent the send may
   * still be in flight, so the transport's delivery decides the outcome.
   */
  outcome?: SettledOutcome;
};

/**
 * First match wins: the row order is the precedence. A status or message
 * matching several rows takes the earlier code, and the last row is the
 * catch-all for shapes nothing names.
 */
const CODE_RULES: readonly CodeRule[] = [
  {
    code: "forbidden",
    statuses: [401, 403],
    fragments: ["unauthorized", "forbidden"],
    outcome: REJECTED_FINAL,
  },
  {
    code: "conflict",
    statuses: [409],
    fragments: ["conflict", "already terminal"],
    outcome: REJECTED_STALE,
  },
  {
    code: "not_found",
    statuses: [404],
    fragments: ["not found"],
    outcome: REJECTED_STALE,
  },
  {
    code: "invalid_request",
    statuses: [400],
    fragments: ["bad request"],
    outcome: REJECTED_FINAL,
  },
  {
    code: "timeout",
    fragments: ["timeout", "timed out"],
    names: ["AbortError"],
  },
  {
    code: "unavailable",
    statuses: [503, 429],
    statusAtLeast: 500,
  },
  { code: "network" },
];

function matchRule(
  status: number | undefined,
  lower: string,
  name: string,
): CodeRule {
  for (const rule of CODE_RULES) {
    if (
      (status !== undefined && rule.statuses?.includes(status)) ||
      (status !== undefined &&
        rule.statusAtLeast !== undefined &&
        status >= rule.statusAtLeast) ||
      rule.fragments?.some((fragment) => lower.includes(fragment)) ||
      (name !== "" && rule.names?.includes(name))
    ) {
      return rule;
    }
  }
  // Unreachable: the catch-all row matches everything.
  return CODE_RULES[CODE_RULES.length - 1];
}

function inFlightOutcome(delivery: MutationDelivery): SettledOutcome {
  if (delivery === "possibly_sent") {
    return {
      delivery: "possibly_committed",
      refreshRequired: true,
      retry: "after_refresh",
    };
  }
  return { delivery: "not_sent", refreshRequired: false, retry: "safe" };
}

export function mapDeployActionError(error: unknown): DeployActionError {
  const failure = error instanceof DeployMutationFailure ? error : undefined;
  const source = failure?.cause ?? error;
  const delivery: MutationDelivery = failure?.delivery ?? "possibly_sent";
  const message =
    errorMessage(source) || failure?.message || "Deploy action failed.";
  const rule = matchRule(
    errorStatus(source),
    message.toLowerCase(),
    errorName(source),
  );
  return {
    code: rule.code,
    message,
    ...(rule.outcome ?? inFlightOutcome(delivery)),
  };
}

function errorMessage(error: unknown): string {
  if (error instanceof Error) return error.message;
  if (typeof error !== "object" || error === null) return "";
  const shape = error as ErrorShape;
  if (typeof shape.message === "string") return shape.message;
  if (Array.isArray(shape.graphQLErrors)) {
    const messages = shape.graphQLErrors
      .map((entry) => errorMessage(entry))
      .filter(Boolean);
    if (messages.length > 0) return messages.join("; ");
  }
  return errorMessage(shape.networkError);
}

function errorName(error: unknown): string {
  if (typeof error !== "object" || error === null) return "";
  const name = (error as ErrorShape).name;
  return typeof name === "string" ? name : "";
}

function errorStatus(error: unknown): number | undefined {
  if (typeof error !== "object" || error === null) return undefined;
  const shape = error as ErrorShape;
  for (const value of [shape.statusCode, shape.status, shape.code]) {
    if (typeof value === "number") return value;
    if (typeof value === "string" && /^\d{3}$/.test(value))
      return Number(value);
  }
  return errorStatus(shape.networkError);
}
