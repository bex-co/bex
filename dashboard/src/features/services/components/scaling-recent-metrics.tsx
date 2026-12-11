import { useMemo, useState } from "react";
import { Link } from "@tanstack/react-router";
import { ZoomOut } from "lucide-react";
import { Button } from "@/common/components/ui/button";
import { Card, CardContent } from "@/common/components/ui/card";
import { formatTimeWindow } from "@/common/lib/format";
import { ScalingRecentMetricsHeader } from "@/features/services/components/scaling-frames";
import { Skeleton } from "@/common/components/ui/skeleton";
import { useTranslations } from "@/common/hooks/use-translations";
import { MetricSection } from "@/features/metrics/components/metric-section";
import {
  SvgLineChart,
  EmptyChart,
  type LineSeriesInput,
} from "@/features/metrics/components/svg-line-chart";
import {
  useMetrics,
  type UseMetricsResult,
} from "@/features/metrics/hooks/use-metrics";
import { useLiveRange } from "@/features/metrics/hooks/use-live-range";
import {
  ChartZoomContext,
  useZoomToRange,
} from "@/features/metrics/hooks/use-chart-zoom";
import {
  summarizeLimits,
  type LimitSummary,
} from "@/features/metrics/lib/limit-summary";
import { formatMetricValue } from "@/features/metrics/lib/format";
import { hasPoints, latestValue } from "@/features/metrics/lib/series";
import { utilizationEmptyReason } from "@/features/metrics/lib/utilization";
import type { ChartPoint, ChartSeries } from "@/features/metrics/types";
import {
  isCustomRange,
  RECENT_METRICS_RANGE_PRESET,
  type RangeSelection,
} from "@/features/metrics/lib/range";

/**
 * Render's "Recent Metrics" section on the Compute page (w7/m43): average
 * CPU/memory utilization across all instances plus total instances over the
 * past 48 hours — the data behind an instance-count or autoscaling-target
 * choice, without leaving the page. Reuses the metrics feature's query hook
 * and chart primitives; "View all metrics" links to the full Metrics tab.
 *
 * A drag across a chart zooms the card, as Render's (w37/005): the range is
 * the card's own, not the URL's (Render's `Bt("2d")`), its note names the
 * zoomed window, and "Reset zoom" shows while zoomed and returns to 48 hours.
 */
export function ScalingRecentMetrics({
  serviceId,
  runsInstances,
}: {
  serviceId: string;
  /** The service runs instances now: not suspended or asleep. */
  runsInstances: boolean;
}) {
  const { t, i18n } = useTranslations();
  const [range, setRange] = useState<RangeSelection>(
    RECENT_METRICS_RANGE_PRESET,
  );
  const zoom = useZoomToRange(setRange);
  const zoomed = isCustomRange(range);
  // Only a drag sets a custom range, so this never renders on the server.
  const zoomedWindow = zoomed
    ? formatTimeWindow(range.startTime, range.endTime, i18n.language, "minute")
    : null;
  const emptyMessage = zoomedWindow
    ? t("metrics.chartEmptyRange.custom", { range: zoomedWindow })
    : t("services.scalingMetricsEmpty");
  // pollIntervalMs: 0 — the live-range tick is the one refresh schedule;
  // the default baseline poll would be a second, redundant one re-sending the
  // same frozen bounds (the Metrics tab encodes the same decision).
  const window = { ...useLiveRange(range), pollIntervalMs: 0 };

  // Utilization is read as server-side per-instance percentages (w5/m90),
  // whose points keep each pod's own limit history. The absolute and
  // current-limit reads only say why a chart is empty (utilizationEmptyReason):
  // the percentage read alone cannot tell no usage from a lost limit history.
  const memory = useMetrics(serviceId, "memory", window);
  const memoryPercentage = useMetrics(serviceId, "memory", {
    ...window,
    percentage: true,
  });
  // Only whether a limit exists is read, and only while instances run.
  const memoryLimit = useMetrics(serviceId, "memory_limit", {
    ...window,
    skip: !runsInstances,
  });
  const cpu = useMetrics(serviceId, "cpu", window);
  const cpuPercentage = useMetrics(serviceId, "cpu", {
    ...window,
    percentage: true,
  });
  const cpuLimit = useMetrics(serviceId, "cpu_limit", {
    ...window,
    skip: !runsInstances,
  });
  // Autoscale targets (w3/m10, w6/232): a single current-value point, omitted
  // server-side when autoscaling or that criterion is disabled — latestValue
  // resolves to null and the target line/label stay hidden.
  const memoryTarget = useMetrics(serviceId, "memory_target", window);
  const cpuTarget = useMetrics(serviceId, "cpu_target", window);
  const instances = useMetrics(serviceId, "instance_count", window);

  const instancePoints = instances.series[0]?.points ?? [];

  return (
    <Card>
      <ScalingRecentMetricsHeader
        viewAll={
          <Link
            to="/services/$serviceId/metrics"
            params={{ serviceId }}
            className="underline underline-offset-2 hover:text-foreground"
          >
            {t("services.scalingMetricsViewAll")}
          </Link>
        }
        zoomedWindow={zoomedWindow}
        action={
          zoomed ? (
            <Button
              variant="ghost"
              size="sm"
              onClick={() => setRange(RECENT_METRICS_RANGE_PRESET)}
            >
              {t("metrics.resetZoom")}
              <ZoomOut aria-hidden="true" />
            </Button>
          ) : null
        }
      />
      <CardContent className="space-y-6">
        <ChartZoomContext value={zoom}>
          <AvgUtilizationSection
            title={t("services.scalingMetricsMemory")}
            usage={memory}
            percentage={memoryPercentage}
            limit={summarizeLimits(memoryLimit.series)}
            target={latestValue(memoryTarget.series)}
            runsInstances={runsInstances}
            emptyMessage={emptyMessage}
          />
          <AvgUtilizationSection
            title={t("services.scalingMetricsCPU")}
            usage={cpu}
            percentage={cpuPercentage}
            limit={summarizeLimits(cpuLimit.series)}
            target={latestValue(cpuTarget.series)}
            runsInstances={runsInstances}
            emptyMessage={emptyMessage}
          />
          <MetricSection title={t("metrics.totalInstances")} result={instances}>
            {instances.loading && instances.series.length === 0 ? (
              <Skeleton className="h-40 w-full" />
            ) : instancePoints.length === 0 ? (
              <EmptyChart message={emptyMessage} />
            ) : (
              <SvgLineChart
                unit="count"
                series={[{ points: instancePoints, color: "var(--chart-3)" }]}
              />
            )}
          </MetricSection>
        </ChartZoomContext>
      </CardContent>
    </Card>
  );
}

// Averages the per-instance series into one point list, bucketed by
// timestamp — Render's "Across all instances" line. Timestamps within one
// query response share a format, so lexicographic order is chronological.
function averageAcrossInstances(series: ChartSeries[]): ChartPoint[] {
  if (series.length <= 1) return series[0]?.points ?? [];
  const buckets = new Map<string, { sum: number; n: number }>();
  for (const s of series) {
    for (const p of s.points) {
      const entry = buckets.get(p.timestamp) ?? { sum: 0, n: 0 };
      entry.sum += p.value;
      entry.n += 1;
      buckets.set(p.timestamp, entry);
    }
  }
  return [...buckets.entries()]
    .sort(([a], [b]) => a.localeCompare(b))
    .map(([timestamp, { sum, n }]) => ({ timestamp, value: sum / n }));
}

/**
 * One averaged utilization chart (memory or cpu): the server's per-instance
 * percentage series averaged into a single line. With no line, it says why,
 * as the Metrics tab does (utilizationEmptyReason): no usage captured, no
 * limit configured, or percentages unavailable.
 */
function AvgUtilizationSection({
  title,
  usage,
  percentage,
  limit,
  target,
  runsInstances,
  emptyMessage,
}: {
  title: string;
  usage: UseMetricsResult;
  percentage: UseMetricsResult;
  limit: LimitSummary;
  target: number | null;
  runsInstances: boolean;
  /** No usage in the card's window: the past 48 hours, or the zoom's. */
  emptyMessage: string;
}) {
  const { t } = useTranslations();
  const hasTarget = target != null;
  const reason = utilizationEmptyReason({
    percentage: hasPoints(percentage.series),
    usage: hasPoints(usage.series),
    limit,
    runsInstances,
  });

  const series = useMemo<LineSeriesInput[]>(
    () => [
      {
        points: averageAcrossInstances(percentage.series),
        color: "var(--chart-1)",
      },
    ],
    [percentage.series],
  );

  const loading =
    (usage.loading && usage.series.length === 0) ||
    (percentage.loading && percentage.series.length === 0);

  return (
    <MetricSection
      title={title}
      result={percentage}
      headerExtra={
        <div className="flex items-baseline gap-2">
          <span className="text-xs text-muted-foreground">
            {t("services.scalingMetricsAcross")}
          </span>
          {hasTarget && (
            <span className="text-xs text-muted-foreground">
              {t("metrics.targetLabel", {
                value: formatMetricValue("percentage", target, t),
              })}
            </span>
          )}
        </div>
      }
    >
      {loading ? (
        <Skeleton className="h-40 w-full" />
      ) : reason === null ? (
        <SvgLineChart
          unit="percentage"
          series={series}
          referenceValue={target ?? undefined}
        />
      ) : reason === "no-usage" ? (
        <EmptyChart message={emptyMessage} />
      ) : reason === "no-limit" ? (
        <EmptyChart message={t("metrics.noLimitConfigured")} />
      ) : (
        <EmptyChart message={t("metrics.percentageUnavailable")} />
      )}
    </MetricSection>
  );
}
