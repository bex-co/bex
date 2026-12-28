import { useFreshness } from "@/common/hooks/freshness";
import { newestMetricTimestamp, type MetricSnapshot } from "./series";

/** Two and a half of the queries' 120-second steps. What runs has a sample at
 * each one, and Outbound network has one even when nothing was sent. At a read
 * the newest sample is a whole number of steps old: a limit on one of them
 * would let the value come and go with each read. */
const STALE_AFTER_MS = 2.5 * 120_000;

/**
 * A metric's newest value while it is current, and otherwise when its last
 * sample was. `kept`: the values are those before a read that failed. They stay,
 * under the notice of that read.
 */
export function useCurrentMetric(
  snapshot: Pick<MetricSnapshot, "current" | "points">,
  kept: boolean,
): { current: number | null; lastSampleAt: string | null } {
  const newestAt = newestMetricTimestamp([snapshot]);
  const freshness = useFreshness(newestAt ? Date.parse(newestAt) : null, {
    staleAfterMs: STALE_AFTER_MS,
  });
  return !kept && freshness.status === "stale"
    ? { current: null, lastSampleAt: newestAt }
    : { current: snapshot.current, lastSampleAt: null };
}
