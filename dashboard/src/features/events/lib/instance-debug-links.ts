import type { LogSearch } from "@/features/logs/lib/log-search";
import {
  instanceParamFor,
  type ServiceMetricsSearch,
} from "@/features/metrics/lib/metrics-search";
import { instanceSuffix } from "@/features/services/lib/shell-instance";

// Render's FailureReasonFragment (`J` in FailureReasonFragment-*.js):
// Logs opens 1 hour before to 1 minute after the failure; Metrics opens
// 1 hour before to 15 minutes after it.
const LOGS_BEFORE_MS = 60 * 60 * 1000;
const LOGS_AFTER_MS = 1 * 60 * 1000;
const METRICS_BEFORE_MS = 60 * 60 * 1000;
const METRICS_AFTER_MS = 15 * 60 * 1000;

/**
 * The instance id an Instance failed row can open its Debug menu for, or null
 * when the event is not a `server_failed`, names no instance, or names the
 * whole service (`instanceId === serviceId`, matching Render's `t !== n.id`).
 */
export function debuggableFailedInstance(
  type: string | null | undefined,
  instanceId: string | null | undefined,
  serviceId: string,
): string | null {
  if (type !== "server_failed") return null;
  const trimmed = instanceId?.trim();
  if (!trimmed || trimmed === serviceId) return null;
  return trimmed;
}

export interface InstanceFailureDebugTargets {
  logsSearch: LogSearch;
  metricsSearch: ServiceMetricsSearch;
  /** The instance as the Shell's URL names it while it runs, else null. */
  shellInstance: string | null;
}

/**
 * The canonical bex search params for an Instance failed event's Debug menu
 * (w3/162): Logs over `[t - 1h, t + 1m]`, Metrics over `[t - 1h, t + 15m]`
 * filtered to `<slug>-<suffix>`, and Shell on that instance while it is still
 * running.
 */
export function instanceFailureDebugTargets({
  serviceId,
  serviceSlug,
  instanceId,
  timestamp,
  runningInstances,
}: {
  serviceId: string;
  serviceSlug?: string | null;
  instanceId: string;
  timestamp?: string | null;
  runningInstances: ReadonlySet<string>;
}): InstanceFailureDebugTargets {
  const at = timestamp ? Date.parse(timestamp) : Number.NaN;
  const hasTime = Number.isFinite(at);

  const logsSearch: LogSearch = hasTime
    ? {
        instance: instanceId,
        range: "custom",
        rangeStart: new Date(at - LOGS_BEFORE_MS).toISOString(),
        rangeEnd: new Date(at + LOGS_AFTER_MS).toISOString(),
      }
    : { instance: instanceId };

  const instanceParam = instanceParamFor(instanceId, serviceId, serviceSlug);
  const metricsSearch: ServiceMetricsSearch = hasTime
    ? {
        i: instanceParam,
        range: "custom",
        rangeStart: new Date(at - METRICS_BEFORE_MS).toISOString(),
        rangeEnd: new Date(at + METRICS_AFTER_MS).toISOString(),
      }
    : { i: instanceParam };

  const shellInstance = runningInstances.has(instanceId)
    ? instanceSuffix(instanceId)
    : null;

  return { logsSearch, metricsSearch, shellInstance };
}
