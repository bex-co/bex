import { useMemo } from "react";
import { AlertTriangle } from "lucide-react";
import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from "@/common/components/ui/card.tsx";
import {
  SvgLineChart,
  type LineSeriesInput,
} from "@/features/metrics/components/svg-line-chart";
import { MetricSection } from "@/features/metrics/components/metric-section";
import { seriesHue } from "@/features/metrics/components/chart-layout";
import {
  useMetrics,
  type UseMetricsOptions,
} from "@/features/metrics/hooks/use-metrics";
import { useMonthToDateBandwidth } from "@/features/metrics/hooks/use-month-to-date-bandwidth";
import {
  MonthToDateUsage,
  MonthToDateUsageSkeleton,
} from "@/features/metrics/components/month-to-date-usage";
import {
  useTranslations,
  type Translate,
} from "@/common/hooks/use-translations";
import { meteringSourceNames } from "@/common/lib/metering-sources";
import type { ChartEventMarker } from "@/features/metrics/lib/chart-events";
import type { ChartSeries } from "@/features/metrics/types";

const SECONDS_PER_HOUR = 3600;

/** A Key Value's markers: none, one array so the chart's memo holds. */
const NO_MARKERS: ChartEventMarker[] = [];

/**
 * Render's traffic types (its `TRAFFIC_SOURCE` values), in the order its
 * Outbound Bandwidth chart sorts its lines, each with the name and the hue
 * the chart's `getSeriesColor` gives it (w6/m868): http `BASE[7]`, nat
 * `BASE[11]` and websocket `BASE[15]`, which are `--series-4`, `--series-8`
 * and `--series-12` (seriesHue's palette starts at `BASE[4]`). bex meters no
 * private link, so privatelink (`BASE[25]`, past that palette) is never drawn.
 */
const TRAFFIC_TYPES = [
  {
    source: "http",
    label: "metrics.trafficSourceHttp",
    hue: "var(--series-4)",
  },
  { source: "nat", label: "metrics.trafficSourceNat", hue: "var(--series-8)" },
  {
    source: "websocket",
    label: "metrics.trafficSourceWebsocket",
    hue: "var(--series-12)",
  },
  {
    source: "privatelink",
    label: "metrics.trafficSourcePrivateLink",
    hue: seriesHue("privatelink"),
  },
] as const;

/**
 * The Outbound Bandwidth chart's lines: the series labelled
 * TRAFFIC_DIRECTION egress, one per traffic type in Render's order, named as
 * Render names them. A type Render has no name for keeps its own value and
 * the hue its key picks.
 */
function trafficTypeSeries(
  series: ChartSeries[],
  t: Translate,
): LineSeriesInput[] {
  const rank = (s: ChartSeries) => {
    const i = TRAFFIC_TYPES.findIndex(
      (type) => type.source === s.labels["TRAFFIC_SOURCE"],
    );
    return i < 0 ? TRAFFIC_TYPES.length : i;
  };
  return series
    .filter((s) => s.labels["TRAFFIC_DIRECTION"] === "egress")
    .sort((a, b) => rank(a) - rank(b))
    .map((s) => {
      const type = TRAFFIC_TYPES[rank(s)];
      const source = s.labels["TRAFFIC_SOURCE"] ?? "";
      return {
        points: s.points,
        color: type?.hue ?? seriesHue(source),
        label: type ? t(type.label) : source,
      };
    });
}

/**
 * Render's Outbound Bandwidth (w6/m868): the chart, one line per traffic type
 * (ENRICHED_BANDWIDTH), and "Usage this month" under it with each type's
 * figure. A service's Network Metrics card and a Postgres's or Key Value's
 * draw the same, as Render's pages share one component.
 */
export function OutboundBandwidth({
  resource,
  window,
  markers,
  markersServiceId,
  eventLane = false,
}: {
  resource: string;
  window: UseMetricsOptions;
  /** Events in the window, marked on the chart: a service's or a Postgres's. */
  markers?: ChartEventMarker[];
  /** The service the badges link into; none for a datastore's. */
  markersServiceId?: string;
  /** The chart's event-marker lane (MetricSection's). */
  eventLane?: boolean;
}) {
  const { t } = useTranslations();
  const bandwidth = useMetrics(resource, "bandwidth", {
    ...window,
    byTrafficType: true,
    resolutionSeconds: SECONDS_PER_HOUR,
  });
  const monthToDate = useMonthToDateBandwidth(resource);
  const series = useMemo(
    () => trafficTypeSeries(bandwidth.series, t),
    [bandwidth.series, t],
  );

  return (
    <>
      <MetricSection
        eventLane={eventLane}
        title={t("metrics.outboundBandwidth")}
        result={bandwidth}
        // A real query error is not "No data in range" — the w1/m50 masking
        // fix, now folded into MetricSection's shared error branch (w9/m86)
        // with bandwidth's own message.
        errorMessage={t("metrics.bandwidthError")}
        headerExtra={
          <BandwidthDegradedBadge sources={bandwidth.degradedSources} />
        }
      >
        {/* Every page's chart keeps its event lane, a Key Value's empty. */}
        <SvgLineChart
          unit={bandwidth.series[0]?.unit ?? "bytes"}
          series={series}
          markers={markers ?? NO_MARKERS}
          markersServiceId={markersServiceId}
          // The selected range, not its hourly samples' span: Last hour
          // holds one sample, which would otherwise be the whole x axis,
          // with every event on it (w3-routine/237).
          domain={[
            Date.parse(window.startTime ?? ""),
            Date.parse(window.endTime ?? ""),
          ]}
        />
        {/* Each type is named in the tooltip, with no legend, as Render's
            line charts name a series (w2/089). */}
        <p className="text-muted-foreground mt-2 text-xs">
          {t("metrics.bandwidthResolution")}
        </p>
      </MetricSection>
      {/*
        Month-to-date figures (w4/090): three states, never conflated — known
        figures (incl. 0), an explicit error when the query failed with none,
        and the box with placeholders while the first result is still
        settling, so nothing under it moves when the figures land (w4/m728).
      */}
      {monthToDate.figures ? (
        <MonthToDateUsage
          figures={monthToDate.figures}
          degradedSources={monthToDate.degradedSources}
        />
      ) : monthToDate.error && !monthToDate.loading ? (
        <p className="text-destructive text-sm" role="alert">
          {t("metrics.monthToDateBandwidthError")}
        </p>
      ) : monthToDate.loading ? (
        <MonthToDateUsageSkeleton />
      ) : null}
    </>
  );
}

/**
 * The bandwidth degradation annotation (w1/m50): an egress source's health
 * product failed inside the window, so the chart still renders but may
 * undercount around the gap. The sources are the ids in bex-api's
 * degraded_sources label; the tooltip names them.
 * Draws nothing while no source is named.
 */
export function BandwidthDegradedBadge({ sources }: { sources: string[] }) {
  const { t } = useTranslations();
  if (sources.length === 0) return null;
  return (
    <span
      className="text-muted-foreground flex items-center gap-1 text-xs"
      title={t("metrics.bandwidthDegradedDetail", {
        sources: meteringSourceNames(sources, t),
      })}
    >
      <AlertTriangle className="h-3.5 w-3.5 text-amber-500" />
      {t("metrics.bandwidthDegraded")}
    </span>
  );
}

/**
 * A Postgres's or Key Value's Network Metrics card, as Render's database and
 * Key Value Metrics pages draw it: Outbound Bandwidth and its month's usage
 * (w6/m868). The datastore panel passes its live window, and a Postgres's
 * events to mark (w37/m969).
 */
export function DatastoreNetworkMetricsCard({
  resource,
  window,
  markers,
}: {
  resource: string;
  window: UseMetricsOptions;
  markers?: ChartEventMarker[];
}) {
  const { t } = useTranslations();
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t("metrics.networkTitle")}</CardTitle>
      </CardHeader>
      <CardContent className="space-y-6">
        <OutboundBandwidth
          eventLane
          resource={resource}
          window={window}
          markers={markers}
        />
      </CardContent>
    </Card>
  );
}
