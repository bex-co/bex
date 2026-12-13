import { useCallback, useMemo, useState } from "react";
import { Link } from "@tanstack/react-router";
import { Card, CardContent } from "@/common/components/ui/card";
import { useTranslations } from "@/common/hooks/use-translations";
import { ScalingRecentMetricsHeader } from "@/features/services/components/scaling-frames";
import { MetricSection } from "@/features/metrics/components/metric-section";
import {
  SvgLineChart,
  type LineSeriesInput,
} from "@/features/metrics/components/svg-line-chart";
import {
  ChartEmptyContext,
  seriesHue,
} from "@/features/metrics/components/chart-layout";
import { ChartZoomContext } from "@/features/metrics/hooks/use-chart-zoom";
import { useDatastoreMetrics } from "@/features/metrics/hooks/use-datastore-metrics";
import { useLiveRange } from "@/features/metrics/hooks/use-live-range";
import { RECENT_METRICS_RANGE_PRESET } from "@/features/metrics/lib/range";
import { latestValue } from "@/features/metrics/lib/series";

/**
 * Render's "Recent Metrics" card on a service's Disk tab (w37/018,
 * docs/render-artifacts/disks.md): one Disk Usage chart over the card's own
 * 48 hours (`2d`), with no range picker and no range in the Disk URL.
 *
 * Render's Disk card (`Ave` in `index-*.js`, read 2026-12-10 and 2026-12-13)
 * passes its chart no `onSelectRange`: a drag zooms only uPlot's own view
 * without touching the query window or URL, double-clicking resets the view,
 * and "Reset zoom" never shows. `viewDomain` + `onDoubleClick` reproduce that.
 */
export function DiskRecentMetrics({
  serviceId,
  sizeGB,
}: {
  serviceId: string;
  sizeGB: number;
}) {
  const { t } = useTranslations();
  const [viewDomain, setViewDomain] = useState<
    readonly [number, number] | null
  >(null);
  const zoomView = useCallback((aMs: number, bMs: number) => {
    const start = Math.min(aMs, bMs);
    const end = Math.max(aMs, bMs);
    if (Number.isFinite(start) && Number.isFinite(end) && end > start) {
      setViewDomain([start, end]);
    }
  }, []);
  const resetView = useCallback(() => setViewDomain(null), []);

  // Fixed 48-hour live window: pollIntervalMs: 0 lets useLiveRange drive the
  // refresh schedule alone, matching ScalingRecentMetrics.
  const window = {
    ...useLiveRange(RECENT_METRICS_RANGE_PRESET),
    pollIntervalMs: 0,
  };
  const disk = useDatastoreMetrics("service", serviceId, "disk", window);
  const diskCapacity = useDatastoreMetrics(
    "service",
    serviceId,
    "disk_capacity",
    window,
  );

  // Render keys each Disk Usage line by its INSTANCE label.
  const diskSeries = useMemo<LineSeriesInput[]>(
    () =>
      disk.series.map((s, i) => ({
        points: s.points,
        color: seriesHue(s.labels["INSTANCE"] ?? `series-${i}`),
        label: s.labels["INSTANCE"],
      })),
    [disk.series],
  );
  const emptyState = useMemo(
    () => ({ title: t("services.scalingMetricsEmpty"), showClock: true }),
    [t],
  );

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
      />
      <CardContent>
        <ChartEmptyContext value={emptyState}>
          <ChartZoomContext value={zoomView}>
            <MetricSection
              title={t("metrics.diskUsageTitle")}
              result={disk}
              headerExtra={
                <span className="text-xs text-muted-foreground">
                  {t("services.diskSizeLabel")}{" "}
                  <span className="text-foreground">
                    {sizeGB} {t("services.diskSizeUnit")}
                  </span>
                </span>
              }
            >
              <SvgLineChart
                unit={disk.series[0]?.unit ?? "bytes"}
                series={diskSeries}
                referenceValue={latestValue(diskCapacity.series) ?? undefined}
                viewDomain={viewDomain ?? undefined}
                onDoubleClick={resetView}
              />
            </MetricSection>
          </ChartZoomContext>
        </ChartEmptyContext>
      </CardContent>
    </Card>
  );
}
