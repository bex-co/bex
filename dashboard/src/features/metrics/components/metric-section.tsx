import { Loader2 } from "lucide-react";
import { MetricUnavailable } from "@/features/metrics/components/metric-unavailable";
import { MetricError } from "@/features/metrics/components/metric-error";
import type { UseMetricsResult } from "@/features/metrics/hooks/use-metrics";
import { CHART_FRAME_STYLE } from "@/features/metrics/lib/chart-frame";
import { EventLaneContext } from "@/features/metrics/components/chart-layout";
import { EventLaneSlot } from "@/features/metrics/components/chart-event-markers";
import { Skeleton } from "@/common/components/ui/skeleton";
import { useTranslations } from "@/common/hooks/use-translations";
import { planFeatureRequired } from "@/common/lib/graphql-error";
import { hasPoints } from "@/features/metrics/lib/series";

interface MetricSectionProps {
  title: string;
  result: UseMetricsResult;
  description?: string;
  /** Rendered beside the title: a control, the latest value, a limit label… */
  headerExtra?: React.ReactNode;
  legend?: React.ReactNode;
  /** Overrides the generic error-card copy for a section that wants a
   *  metric-specific message (e.g. bandwidth's "Couldn't load bandwidth"). */
  errorMessage?: string;
  /**
   * The workspace-plan feature this section's read needs (`latencyMetrics`),
   * with the notice shown when bex-api refuses it on a lower plan (w8/m138).
   */
  planFeature?: { feature: string; message: string };
  /** A service chart's event-marker lane sits above the plot; every frame
   *  standing in for the chart reserves it too (w4/446). */
  eventLane?: boolean;
  /** What the no-log-store state says for this section; defaults to the
   *  host/path filters' wording. */
  storeUnavailableMessage?: string;
  children: React.ReactNode;
}

/**
 * One chart section of a metrics card: the shared title row + the
 * source-unavailable branches, so every section on the page keeps identical
 * header typography and 503 handling. Two honest 503 states: no metrics backend
 * ("source not configured") and — for a host/path-filtered request read — no
 * durable log store ("host/path filters need the log store", w5/m58); the
 * filtered chart is never silently unfiltered. Throttled reads (w4/m100) are a
 * third, transient class — never conflated with METRICS_UNAVAILABLE.
 */
export function MetricSection({
  title,
  result,
  description,
  headerExtra,
  legend,
  errorMessage,
  planFeature,
  eventLane = false,
  storeUnavailableMessage,
  children,
}: MetricSectionProps) {
  const { t } = useTranslations();
  // While the first fetch is in flight (no series yet), show a chart-shaped
  // shimmer at the chart's own responsive ratio — NOT the child chart, which would render
  // the "No data in range" empty state and read as broken data on the busiest
  // detail tab (w9/m63 t002). A refetch over existing data keeps the chart,
  // under the overlay below while a new window or selection is read.
  const loadingEmpty = result.loading && result.series.length === 0;
  // A query that FAILED (not a recognized 503, not still loading) with no series
  // to show gets a distinct error card — before w9/m86 it fell through to the
  // child chart's "No data in range" empty state, indistinguishable from a
  // genuinely empty window (the conflation that hid the w5/m71 bug for months).
  // A refetch error over existing data keeps the chart, mirroring loadingEmpty,
  // and says so (w39/m2).
  const errorEmpty = !!result.error && result.series.length === 0;
  const throttledEmpty = result.throttled && result.series.length === 0;
  const staleNotice =
    result.series.length === 0
      ? null
      : result.throttled
        ? t("metrics.chartStaleThrottled")
        : result.error
          ? t("metrics.refreshStale")
          : null;
  const planRefused =
    !!planFeature && planFeatureRequired(result.error, planFeature.feature);
  const refetching = !!result.refetching && hasPoints(result.series);
  const chart = (
    <div className="relative" aria-busy={refetching}>
      {staleNotice && (
        <p role="status" className="text-muted-foreground mb-2 text-xs">
          {staleNotice}
        </p>
      )}
      {children}
      {/* Render's refresh overlay (w39/001): its page colour at half opacity
          and a spinner. It is hidden from assistive technology, which would
          otherwise hear every chart on every tick, and it lets the pointer
          through, so a hovered point keeps its tooltip. */}
      {refetching && (
        <div
          aria-hidden="true"
          data-slot="chart-refetching"
          className="pointer-events-none absolute inset-0 flex items-center justify-center"
        >
          <div className="bg-card absolute inset-0 opacity-50" />
          <Loader2 className="text-muted-foreground relative size-6 animate-spin" />
        </div>
      )}
    </div>
  );
  const body = planRefused ? (
    <MetricUnavailable message={planFeature.message} />
  ) : result.storeUnavailable ? (
    <MetricUnavailable
      message={storeUnavailableMessage ?? t("metrics.hostPathStoreUnavailable")}
    />
  ) : result.unavailable ? (
    <MetricUnavailable />
  ) : loadingEmpty ? (
    <Skeleton
      role="status"
      className="w-full rounded-md"
      style={CHART_FRAME_STYLE}
      aria-label={t("common.loading")}
    />
  ) : throttledEmpty ? (
    <MetricError message={t("metrics.chartThrottled")} />
  ) : errorEmpty ? (
    <MetricError message={errorMessage} />
  ) : null;
  return (
    <div>
      {/* Wraps rather than squeezes: on a phone a wide headerExtra (a count
          and a Group by select) drops under the title instead of breaking
          "requests" mid-word and clipping the select's value. */}
      <div className="mb-2 flex flex-wrap items-center justify-between gap-x-2 gap-y-1">
        {/* The body's overflow-wrap:anywhere would let a wide headerExtra
            squeeze a one-word title to a letter per line; words stay whole. */}
        <div className="text-sm font-medium text-foreground [overflow-wrap:normal]">
          {title}
        </div>
        {headerExtra}
      </div>
      {description && (
        <p className="mb-2 text-xs text-muted-foreground">{description}</p>
      )}
      <EventLaneContext value={eventLane}>
        {/* A stand-in frame reserves the lane; the chart draws its own. */}
        {eventLane && body && <EventLaneSlot />}
        {body ?? chart}
      </EventLaneContext>
      {/* Reserve the first row even while loading or empty. A longer legend can wrap. */}
      {legend && (
        <div className="flow-root min-h-5">{body ? null : legend}</div>
      )}
    </div>
  );
}
