import {
  adaptMetricSeries,
  newestMetricTimestamp,
  type MetricSnapshot,
  type MetricWireSeries,
} from "../metrics/series";
import { isLifecycleSuspended } from "../services/lifecycle";

export type KeyValueConnectionHealth =
  | "available"
  | "creating"
  | "restarting"
  | "unavailable"
  | "suspended"
  | "unknown";

export type KeyValueInsightMetric =
  "disk" | "diskCapacity" | "memory" | "connections";

export type KeyValueMetricFailure = "unavailable" | "error" | null;

/** "stale": what could not be read again still shows its last value. */
export type KeyValueRowFailure = KeyValueMetricFailure | "stale";

export type KeyValueInsightsWire = Partial<
  Record<KeyValueInsightMetric, readonly (MetricWireSeries | null)[] | null>
>;

export type KeyValueInsightSnapshot = {
  disk: MetricSnapshot;
  diskCapacity: MetricSnapshot;
  memory: MetricSnapshot;
  connections: MetricSnapshot;
  /**
   * Newest real scrape sample across the card; null is never treated as now.
   * Not the capacity's: it is a setting, which the server dates at each read.
   */
  latestAt: string | null;
  /** Null when either side is absent/invalid, rather than a fabricated zero. */
  diskUsedPercent: number | null;
};

export function keyValueConnectionHealth(resource: {
  status: string | null | undefined;
  suspended: boolean | string | null | undefined;
}): KeyValueConnectionHealth {
  if (isLifecycleSuspended(resource.suspended)) return "suspended";
  switch (resource.status?.trim().toLowerCase()) {
    case "available":
      return "available";
    case "creating":
      return "creating";
    case "config_restart":
      return "restarting";
    case "unavailable":
      return "unavailable";
    default:
      return "unknown";
  }
}

export function buildKeyValueInsightSnapshot(
  raw: KeyValueInsightsWire | null | undefined,
): KeyValueInsightSnapshot {
  const disk = adaptMetricSeries(raw?.disk);
  const diskCapacity = adaptMetricSeries(raw?.diskCapacity);
  const memory = adaptMetricSeries(raw?.memory);
  const connections = adaptMetricSeries(raw?.connections);
  const used = disk.current;
  const capacity = diskCapacity.current;
  const diskUsedPercent =
    used != null &&
    capacity != null &&
    Number.isFinite(used) &&
    Number.isFinite(capacity) &&
    used >= 0 &&
    capacity > 0
      ? (used / capacity) * 100
      : null;
  return {
    disk,
    diskCapacity,
    memory,
    connections,
    latestAt: newestMetricTimestamp([disk, memory, connections]),
    diskUsedPercent,
  };
}

/**
 * The store is suspended and the window holds no sample of it, so none comes
 * before it is resumed. Each metric must have been answered: one that could not
 * be read may have samples. The capacity does not count, as for `latestAt`.
 */
export function keyValueAwaitsResume(
  suspended: boolean | string | null | undefined,
  raw: KeyValueInsightsWire | null | undefined,
  snapshot: KeyValueInsightSnapshot,
): boolean {
  return (
    isLifecycleSuspended(suspended) &&
    (["disk", "memory", "connections"] as const).every(
      (metric) => raw?.[metric] && snapshot[metric].points.length === 0,
    )
  );
}

/**
 * Classifies an Apollo partial-response failure for one aliased metric.
 * Path-specific sibling failures leave this alias alone. A failure for this
 * alias or the whole transport still degrades cached samples rather than
 * presenting them as current.
 */
export function keyValueMetricFailure(
  error: unknown,
  alias: KeyValueInsightMetric,
): KeyValueMetricFailure {
  if (error == null) return null;
  const errors = nestedGraphQLErrors(error);
  const relevant = errors.filter((item) => {
    const path = errorPath(item);
    return path.length === 0 || path[0] === alias;
  });
  if (errors.length > 0 && relevant.length === 0) return null;
  const messages = (relevant.length ? relevant : [error])
    .map(errorMessage)
    .filter(Boolean);
  return messages.some((message) =>
    message.toLowerCase().includes("metrics source not configured"),
  )
    ? "unavailable"
    : "error";
}

/** The failure of a row that shows one or more metrics. */
export function keyValueRowFailure(
  error: unknown,
  snapshot: KeyValueInsightSnapshot,
  metrics: readonly KeyValueInsightMetric[],
): KeyValueRowFailure {
  const failures = metrics.map((metric) =>
    keyValueMetricFailure(error, metric),
  );
  if (failures.includes("unavailable")) return "unavailable";
  if (!failures.includes("error")) return null;
  return metrics.some(
    (metric, index) => failures[index] && snapshot[metric].current != null,
  )
    ? "stale"
    : "error";
}

function nestedGraphQLErrors(error: unknown): unknown[] {
  if (!error || typeof error !== "object") return [];
  for (const key of ["errors", "graphQLErrors"] as const) {
    const value = (error as Record<string, unknown>)[key];
    if (Array.isArray(value)) return value;
  }
  return [];
}

function errorPath(error: unknown): readonly unknown[] {
  if (!error || typeof error !== "object") return [];
  const path = (error as Record<string, unknown>).path;
  return Array.isArray(path) ? path : [];
}

function errorMessage(error: unknown): string {
  if (error instanceof Error) return error.message;
  if (error && typeof error === "object") {
    const message = (error as Record<string, unknown>).message;
    return typeof message === "string" ? message : "";
  }
  return typeof error === "string" ? error : "";
}
