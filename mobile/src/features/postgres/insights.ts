import { CombinedGraphQLErrors } from "@apollo/client/errors";
import {
  errorCodeOf,
  isUnavailableItemError,
} from "../../common/apollo/error-code";
import { isLifecycleSuspended } from "../services/lifecycle";

export const POSTGRES_INSIGHT_STALE_AFTER_MS = 65_000;

export type PostgresInsightFailure = "source-unavailable" | "transport-error";

/** The database runs no queries now, by request or because it is starting. */
export type PostgresInsightBlock = "suspended" | "starting";

export type PostgresInsightState =
  | "loading"
  | "empty"
  | "current"
  | "stale"
  | "degraded"
  | PostgresInsightBlock
  | PostgresInsightFailure;

/**
 * Why the server would refuse to query this database now, from its status. A
 * failed database is not blocked: that is an error.
 */
export function postgresInsightBlock(database: {
  status: string | null | undefined;
  suspended: boolean | string | null | undefined;
}): PostgresInsightBlock | null {
  if (isLifecycleSuspended(database.suspended)) return "suspended";
  switch (database.status) {
    case "creating":
    case "recovery_in_progress":
    case "upgrading":
    case "config_restart":
      return "starting";
    default:
      return null;
  }
}

/**
 * The same, from the server's refusal of one read, which can arrive before the
 * page reads the new status. It carries no error code, so this reads the
 * sentences of requireQueryable (the backend's postgres/insights.go).
 */
export function postgresInsightRefusal(
  error: unknown,
): PostgresInsightBlock | null {
  if (!CombinedGraphQLErrors.is(error)) return null;
  for (const { message } of error.errors) {
    if (message.includes("database is suspended;")) return "suspended";
    if (/database is .+; run SQL once it is available/.test(message))
      return "starting";
  }
  return null;
}

/**
 * The server's answer on this database, not an outage: what it showed before is
 * no longer so.
 */
export function isPostgresInsightAnswer(error: unknown): boolean {
  return (
    isUnavailableItemError(error) || postgresInsightRefusal(error) !== null
  );
}

/**
 * A failure alone is the state only where there is nothing to show. `stale`:
 * the data is older than the read that failed. That is no news of a blocked
 * database, and no longer proof that a running one responds. Data without it
 * is the part that the same read did return.
 */
export function postgresInsightState(input: {
  hasData: boolean;
  stale?: boolean;
  failure: PostgresInsightFailure | null;
  block?: PostgresInsightBlock | null;
  observedAt: number | null;
  now?: number;
  staleAfterMs?: number;
}): PostgresInsightState {
  if (input.failure) {
    if (!input.hasData) return input.failure;
    return input.block ?? (input.stale ? "stale" : "degraded");
  }
  if (input.block) return input.block;
  if (
    !input.hasData ||
    input.observedAt == null ||
    !Number.isFinite(input.observedAt)
  ) {
    return "loading";
  }
  const now = input.now ?? Date.now();
  const staleAfterMs = input.staleAfterMs ?? POSTGRES_INSIGHT_STALE_AFTER_MS;
  return now - input.observedAt >= staleAfterMs ? "stale" : "current";
}

/**
 * Keeps the stable backend absence signal distinct from network failures. While
 * the database is blocked, the server's own answer is that refusal and no
 * failure; a request that never reached the server still is one.
 */
export function postgresInsightFailure(
  error: unknown,
  block: PostgresInsightBlock | null = null,
): PostgresInsightFailure | null {
  if (!error) return null;
  if (block && CombinedGraphQLErrors.is(error)) return null;
  const messages = new Set<string>();
  const codes = new Set<string>();
  const seen = new Set<unknown>();
  const visit = (value: unknown) => {
    if (!value || typeof value !== "object" || seen.has(value)) return;
    seen.add(value);
    const record = value as Record<string, unknown>;
    if (typeof record.message === "string") {
      messages.add(record.message.trim().toLowerCase());
    }
    const code = errorCodeOf(record);
    if (code !== null) codes.add(code.trim().toUpperCase());
    for (const nested of [
      record.cause,
      record.networkError,
      record.graphQLErrors,
      record.errors,
      record.extensions,
    ]) {
      if (Array.isArray(nested)) nested.forEach(visit);
      else visit(nested);
    }
  };
  visit(error);
  if (
    codes.has("METRICS_UNAVAILABLE") ||
    [...messages].some((message) =>
      message.startsWith("metrics source not configured"),
    )
  ) {
    return "source-unavailable";
  }
  return "transport-error";
}

export function isPostgresInsightFailure(
  state: PostgresInsightState,
): state is PostgresInsightFailure {
  return state === "source-unavailable" || state === "transport-error";
}

export function isPostgresInsightBlock(
  state: PostgresInsightState,
): state is PostgresInsightBlock {
  return state === "suspended" || state === "starting";
}

export function mergePostgresInsightState(
  left: PostgresInsightState,
  right: PostgresInsightState,
): PostgresInsightState {
  if (isPostgresInsightFailure(left) && isPostgresInsightFailure(right)) {
    return left === "transport-error" || right === "transport-error"
      ? "transport-error"
      : "source-unavailable";
  }
  if (isPostgresInsightFailure(left) || isPostgresInsightFailure(right)) {
    const other = isPostgresInsightFailure(left) ? right : left;
    return other === "loading"
      ? isPostgresInsightFailure(left)
        ? left
        : right
      : "degraded";
  }
  if (isPostgresInsightBlock(left)) return left;
  if (isPostgresInsightBlock(right)) return right;
  if (left === "degraded" || right === "degraded") return "degraded";
  if (left === "empty" || right === "empty") {
    return left === "current" || right === "current" ? "degraded" : "empty";
  }
  if (left === "stale" || right === "stale") return "stale";
  if (left === "current" || right === "current") return "current";
  return "loading";
}

export type PostgresTableSizeRow = {
  schema?: string | null;
  name?: string | null;
  sizePretty?: string | null;
};

export type PostgresTableScanRow = {
  schema?: string | null;
  name?: string | null;
  seqScans?: number | null;
  indexScans?: number | null;
  deadRows?: number | null;
};

export type PostgresTableInsight = {
  key: string;
  label: string;
  sizePretty: string | null;
  seqScans: number | null;
  indexScans: number | null;
  deadRows: number | null;
};

/**
 * Joins the existing read-only table-size and scan snapshots without adding a
 * new backend surface. Scan-heavy tables sort first; size-only tables fill the
 * remaining compact slots. Missing values stay absent rather than becoming a
 * misleading zero, except for counters the backend explicitly returned.
 */
export function compactPostgresTableInsights(
  sizes: readonly (PostgresTableSizeRow | null)[] | null | undefined,
  scans: readonly (PostgresTableScanRow | null)[] | null | undefined,
  limit = 3,
): PostgresTableInsight[] {
  const byKey = new Map<string, PostgresTableInsight>();
  for (const row of sizes ?? []) {
    const identity = tableIdentity(row);
    if (!identity) continue;
    byKey.set(identity.key, {
      key: identity.key,
      label: identity.label,
      sizePretty: row?.sizePretty?.trim() || null,
      seqScans: null,
      indexScans: null,
      deadRows: null,
    });
  }
  for (const row of scans ?? []) {
    const identity = tableIdentity(row);
    if (!identity) continue;
    const current = byKey.get(identity.key);
    byKey.set(identity.key, {
      key: identity.key,
      label: identity.label,
      sizePretty: current?.sizePretty ?? null,
      seqScans: finiteCounter(row?.seqScans),
      indexScans: finiteCounter(row?.indexScans),
      deadRows: finiteCounter(row?.deadRows),
    });
  }
  return [...byKey.values()]
    .sort(
      (left, right) =>
        (right.seqScans ?? -1) - (left.seqScans ?? -1) ||
        (right.deadRows ?? -1) - (left.deadRows ?? -1) ||
        left.label.localeCompare(right.label),
    )
    .slice(0, Math.max(0, limit));
}

function tableIdentity(
  row: {
    schema?: string | null;
    name?: string | null;
  } | null,
): { key: string; label: string } | null {
  const name = row?.name?.trim();
  if (!name) return null;
  const schema = row?.schema?.trim();
  const label = schema ? `${schema}.${name}` : name;
  return { key: label, label };
}

function finiteCounter(value: number | null | undefined): number | null {
  return typeof value === "number" && Number.isFinite(value) && value >= 0
    ? value
    : null;
}
