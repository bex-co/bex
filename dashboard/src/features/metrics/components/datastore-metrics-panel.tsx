import { useMemo, useState, type ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { ArrowUpCircle, Zap } from "lucide-react";
import { Badge } from "@/common/components/ui/badge";
import { Button } from "@/common/components/ui/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/common/components/ui/card.tsx";
import { Skeleton } from "@/common/components/ui/skeleton";
import {
  SvgLineChart,
  ChartLegend,
  EmptyChart,
  type LineSeriesInput,
} from "@/features/metrics/components/svg-line-chart";
import { SvgBarChart } from "@/features/metrics/components/svg-bar-chart";
import { MetricSection } from "@/features/metrics/components/metric-section";
import { MetricUnavailable } from "@/features/metrics/components/metric-unavailable";
import { MetricError } from "@/features/metrics/components/metric-error";
import { DatastoreNetworkMetricsCard } from "@/features/metrics/components/outbound-bandwidth";
import { RangeSelect } from "@/features/metrics/components/range-select";
import {
  CHART_FRAME_STYLE,
  LEAD_HUE,
  READ_HUE,
  WRITE_HUE,
  seriesHue,
} from "@/features/metrics/components/chart-layout";
import { useDatastoreMetrics } from "@/features/metrics/hooks/use-datastore-metrics";
import { useLiveRange } from "@/features/metrics/hooks/use-live-range";
import { useMetricsRetentionBound } from "@/features/metrics/hooks/use-metrics-retention";
import { ActivityGate } from "@/features/capabilities/components/activity-gate";
import {
  useTranslations,
  type Translate,
} from "@/common/hooks/use-translations";
import {
  formatDiskCapacity,
  formatMetricValue,
} from "@/features/metrics/lib/format";
import {
  DEFAULT_RANGE_PRESET,
  type RangeSelection,
} from "@/features/metrics/lib/range";
import { latestValue } from "@/features/metrics/lib/series";
import type { ChartSeries, DatastoreKind } from "@/features/metrics/types";

/** A chart's hue for its i-th series. */
type SeriesHue = (s: ChartSeries, i: number) => string;

// The hues Render's database and Key Value pages give each chart (w2/096):
// a fixed hue where the page passes one, else Render's hash of the series'
// key: the name the page gives it, its instance, or its place (`series-<i>`)
// on a chart that keys by neither.
const fixedHue =
  (hue: string): SeriesHue =>
  () =>
    hue;
const leadHue = fixedHue(LEAD_HUE);
const placeHue: SeriesHue = (_s, i) => seriesHue(`series-${i}`);
const instanceHue: SeriesHue = (s, i) =>
  seriesHue(s.labels["INSTANCE"] ?? `series-${i}`);
// Render names the one series of each that bex draws: Memory's working set,
// Lock-Delayed Queries' count.
const memoryHue = fixedHue(seriesHue("Working set"));
const lockDelayedHue = fixedHue(seriesHue("Queries delayed"));

/** A two-series graph's read and write hues. */
interface DirectionHues {
  read: string;
  write: string;
}
// Render's database page passes read and write fixed hues. Its Key Value page
// passes none, so its Disk Activity hashes the two names, to one hue.
const DATABASE_DIRECTION_HUES: DirectionHues = {
  read: READ_HUE,
  write: WRITE_HUE,
};
const KEY_VALUE_DIRECTION_HUES: DirectionHues = {
  read: seriesHue("Read throughput"),
  write: seriesHue("Write throughput"),
};

/** Maps a ChartSeries list onto the charts' per-instance input shape. */
function toLineSeries(
  series: ChartSeries[],
  hue: SeriesHue,
): LineSeriesInput[] {
  return series.map((s, i) => ({
    points: s.points,
    color: hue(s, i),
    label: s.labels["INSTANCE"],
  }));
}

/**
 * The two-series graphs (Network Activity, Disk Activity, Disk Operations,
 * w7/m430): each instance's read series before its write series, named by
 * direction, and by instance too once there is more than one. Read and write
 * keep their hues on every instance.
 */
function toDirectionSeries(
  series: ChartSeries[],
  t: Translate,
  hues: DirectionHues = DATABASE_DIRECTION_HUES,
): LineSeriesInput[] {
  const instances = new Set(series.map((s) => s.labels["INSTANCE"]));
  const rank = (s: ChartSeries) => (s.labels["direction"] === "write" ? 1 : 0);
  return [...series]
    .sort(
      (a, b) =>
        (a.labels["INSTANCE"] ?? "").localeCompare(
          b.labels["INSTANCE"] ?? "",
        ) || rank(a) - rank(b),
    )
    .map((s) => {
      const direction = t(
        rank(s) ? "metrics.directionWrite" : "metrics.directionRead",
      );
      return {
        points: s.points,
        color: rank(s) ? hues.write : hues.read,
        label:
          instances.size > 1
            ? t("metrics.seriesInstanceDirection", {
                instance: s.labels["INSTANCE"] ?? "",
                direction,
              })
            : direction,
      };
    });
}

interface DatastoreMetricsPanelProps {
  kind: DatastoreKind;
  /** The Database or KeyValue typed id (`dpg-…`/`red-…`) — bex-api resolves it as the CR name; never the display name. */
  resource: string;
  /**
   * Gates the replication-lag chart together with `hasReadReplicas`: omitted
   * when a database has neither HA nor read replicas (no standby/replica means
   * CNPG's lag query returns 0, not absence — the chart renders a clear N/A
   * state rather than a fabricated zero). Ignored for keyvalue and service.
   */
  highAvailabilityEnabled?: boolean;
  /**
   * Whether the database has one or more read replicas (`spec.readReplicas`).
   * Enables the Replication Lag chart even when HA is off (w34/011). Ignored
   * for keyvalue and service kinds.
   */
  hasReadReplicas?: boolean;
  /**
   * Authoritative capacity label for the Disk section (e.g. a service disk's
   * provisioned size from GraphQL, w35/m827). Replaces the metrics-derived
   * `Capacity N GB` label and its loading skeleton so capacity is never
   * printed twice side by side; the `disk_capacity` series still supplies the
   * chart's reference line.
   */
  diskCapacityLabel?: ReactNode;
  /**
   * The plan's connection limit, the "Limit" Render's Active Connections
   * chart reads beside its title for Key Value (w6/m459) and Postgres
   * (w6/138). Omitted until the plan catalog says it.
   */
  connectionLimit?: number;
  /**
   * Whether a Key Value instance is an in-memory Free store (w4/m726, no
   * persistent disk). Skips disk queries and shows Render's upgrade link to
   * `/keyvalue/<id>/plan` where the disk chart has no data (w5/m855). Ignored
   * for database and service kinds.
   */
  inMemory?: boolean;
  /**
   * Optional card heading. Omit on datastore Metrics tabs where the parent
   * layout already renders the page's `<h2>Metrics</h2>` (w3-routine/207), or
   * pass an explicit title (such as `"Recent Metrics"` on a service's attached
   * disk tab, kind="service", ADR082) when the panel sits beside sibling cards.
   */
  title?: string;
  description?: ReactNode;
  /**
   * Uncontrolled fallback range when `range` is omitted (e.g. 48h `2d` for the
   * service Disk tab's Recent Metrics card, w35/m827). Defaults to 12h.
   */
  defaultRange?: RangeSelection;
  /**
   * The picked time range, threaded from the host route's URL in the w6/065
   * shape (`range`, `rangeStart`/`rangeEnd`) so it survives a reload and a
   * copied link, as service Metrics does (w4/703). A host that does not
   * persist it (unit tests) falls back to local state.
   */
  range?: RangeSelection;
  onRangeChange?: (range: RangeSelection) => void;
}

/**
 * The managed-datastore sibling of ApplicationMetricsCard/NetworkMetricsCard
 * (w3/m10): disk usage for both Postgres and Key Value, CPU and memory against
 * their limits for both (w1/m180; Key Value memory is its used memory, w5/011),
 * active-connections and replication-lag for Postgres only, and
 * connected-clients for Key Value only, under the title Render gives both,
 * with the plan's connection limit beside it (w6/m459, w6/138).
 *
 * Render's database-activity and disk graphs (w7/m430) sit where Render puts
 * them: Disk Activity under disk usage for all three kinds, Disk Operations for
 * Postgres and a service's disk, and Network Activity, Transaction Volume and
 * Lock-Delayed Queries among Postgres's database activity.
 *
 * Under it, a Postgres or Key Value gets Render's Network Metrics card:
 * Outbound Bandwidth and its month's usage, on the same range (w6/m868).
 *
 * kind="service" (w1/m86) renders just the disk sections for the persistent
 * disk attached to a service: a service has no datastore process, so every
 * other chart is already gated off by isDatabase/isKeyValue.
 *
 * Time is the panel's one control, as it is the service Metrics page's
 * (w7/072): Render's preset ladder from the 12-hour default, bounded by how
 * far back the workspace plan keeps metrics (w7/m427), and every read covers
 * the chosen range.
 *
 * It sits behind the role's service-activity gate (w9/m621).
 */
export function DatastoreMetricsPanel(props: DatastoreMetricsPanelProps) {
  return (
    <ActivityGate>
      <DatastoreMetrics {...props} />
    </ActivityGate>
  );
}

function DatastoreMetrics({
  kind,
  resource,
  highAvailabilityEnabled,
  hasReadReplicas,
  diskCapacityLabel,
  connectionLimit,
  inMemory,
  title,
  description,
  defaultRange = DEFAULT_RANGE_PRESET,
  range: rangeProp,
  onRangeChange,
}: DatastoreMetricsPanelProps) {
  const { t, i18n } = useTranslations();
  const isDatabase = kind === "database";
  const isKeyValue = kind === "keyvalue";
  const isInMemoryKeyValue = isKeyValue && Boolean(inMemory);
  // A service's disk has no datastore process, so no CPU or memory.
  const isDatastore = isDatabase || isKeyValue;
  const replicationLagEnabled = Boolean(
    highAvailabilityEnabled || hasReadReplicas,
  );

  const [localRange, setLocalRange] = useState<RangeSelection>(defaultRange);
  const range = rangeProp ?? localRange;
  const setRange = onRangeChange ?? setLocalRange;
  const rangeBound = useMetricsRetentionBound(resource);
  // ONE live window for every read, as on the service Metrics page: its tick
  // refetches by moving start/end, so Apollo's own poll timer stays off. The
  // limit and capacity reads take it too, so a past custom range labels the
  // limit that applied then.
  const live = { ...useLiveRange(range), pollIntervalMs: 0 };

  const disk = useDatastoreMetrics(kind, resource, "disk", {
    ...live,
    skip: isInMemoryKeyValue,
  });
  const diskCapacity = useDatastoreMetrics(kind, resource, "disk_capacity", {
    ...live,
    skip: isInMemoryKeyValue,
  });
  const connections = useDatastoreMetrics(kind, resource, "db_connections", {
    ...live,
    skip: !isDatabase,
  });
  const replicationLag = useDatastoreMetrics(
    kind,
    resource,
    "replication_lag",
    { ...live, skip: !isDatabase || !replicationLagEnabled },
  );
  // Key Value only: connected-clients count (w5/011).
  const kvConnections = useDatastoreMetrics(kind, resource, "kv_connections", {
    ...live,
    skip: !isKeyValue,
  });
  // CPU and memory (w1/m180): Postgres's own container; a Key Value's memory
  // is its used memory (w5/011). Both show their memory limit and reference
  // line, matching Render's Key Value Metrics page (w5/m855; 25 MiB on Free).
  const cpu = useDatastoreMetrics(kind, resource, "cpu", {
    ...live,
    skip: !isDatastore,
  });
  const cpuLimit = useDatastoreMetrics(kind, resource, "cpu_limit", {
    ...live,
    skip: !isDatastore,
  });
  const memory = useDatastoreMetrics(kind, resource, "memory", {
    ...live,
    skip: !isDatastore,
  });
  const memoryLimit = useDatastoreMetrics(kind, resource, "memory_limit", {
    ...live,
    skip: !isDatastore,
  });
  // Render's disk and database-activity graphs (w7/m430). A Key Value has
  // Disk Activity only (skipped when in-memory Free, w5/m855); the
  // database-activity graphs are Postgres's.
  const diskActivity = useDatastoreMetrics(kind, resource, "disk_activity", {
    ...live,
    skip: isInMemoryKeyValue,
  });
  const diskOperations = useDatastoreMetrics(
    kind,
    resource,
    "disk_operations",
    { ...live, skip: isKeyValue },
  );
  const networkActivity = useDatastoreMetrics(
    kind,
    resource,
    "network_activity",
    { ...live, skip: !isDatabase },
  );
  const transactionVolume = useDatastoreMetrics(
    kind,
    resource,
    "transaction_volume",
    { ...live, skip: !isDatabase },
  );
  const lockDelayedQueries = useDatastoreMetrics(
    kind,
    resource,
    "lock_delayed_queries",
    { ...live, skip: !isDatabase },
  );

  // A service's Disk Usage keys each line by its instance on Render.
  const diskSeries = useMemo(
    () => toLineSeries(disk.series, isDatastore ? placeHue : instanceHue),
    [disk.series, isDatastore],
  );
  const diskCapacityValue = latestValue(diskCapacity.series);

  const connectionSeries = useMemo(
    () => toLineSeries(connections.series, leadHue),
    [connections.series],
  );

  const cpuSeries = useMemo(
    () => toLineSeries(cpu.series, placeHue),
    [cpu.series],
  );
  const cpuLimitValue = latestValue(cpuLimit.series);
  const memorySeries = useMemo(
    () => toLineSeries(memory.series, memoryHue),
    [memory.series],
  );
  const memoryLimitValue = latestValue(memoryLimit.series);
  const limitText = (value: string | null) =>
    value != null ? (
      <span className="text-xs text-muted-foreground">
        {t("metrics.datastoreLimitLabel", { value })}
      </span>
    ) : null;
  const limitLabel = (unit: string, value: number | null) =>
    limitText(value != null ? formatMetricValue(unit, value, t) : null);
  // The whole number, as Render's "Limit 1,000"; the chart's own count format
  // would round it to "1.0K".
  const connectionLimitLabel = limitText(
    connectionLimit
      ? new Intl.NumberFormat(i18n.language).format(connectionLimit)
      : null,
  );

  const kvConnectionSeries = useMemo(
    () => toLineSeries(kvConnections.series, instanceHue),
    [kvConnections.series],
  );

  const diskActivitySeries = useMemo(
    () =>
      toDirectionSeries(
        diskActivity.series,
        t,
        isKeyValue ? KEY_VALUE_DIRECTION_HUES : DATABASE_DIRECTION_HUES,
      ),
    [diskActivity.series, t, isKeyValue],
  );
  const diskOperationSeries = useMemo(
    () => toDirectionSeries(diskOperations.series, t),
    [diskOperations.series, t],
  );
  const networkSeries = useMemo(
    () => toDirectionSeries(networkActivity.series, t),
    [networkActivity.series, t],
  );
  const transactionSeries = useMemo(
    () => toLineSeries(transactionVolume.series, leadHue),
    [transactionVolume.series],
  );
  const lockDelayedSeries = useMemo(
    () => toLineSeries(lockDelayedQueries.series, lockDelayedHue),
    [lockDelayedQueries.series],
  );

  const replicationLagSeries = useMemo(
    () => toLineSeries(replicationLag.series, leadHue),
    [replicationLag.series],
  );

  const panel = (
    <Card>
      <CardHeader>
        {title ? <CardTitle>{title}</CardTitle> : null}
        <CardDescription>
          {description ?? t("metrics.datastoreMetricsDescription")}
        </CardDescription>
      </CardHeader>
      <CardContent className="space-y-6">
        {/* A wrapping row, not the header's action slot: an applied custom
            range widens the trigger and adds its Edit button, which the
            header's fixed column cannot hold at phone width. */}
        <div className="flex flex-wrap items-center gap-3">
          <RangeSelect
            range={range}
            onRangeChange={setRange}
            bound={rangeBound}
          />
        </div>

        {isInMemoryKeyValue ? (
          <InMemoryKeyValueDiskSection resource={resource} />
        ) : (
          <>
            <MetricSection
              title={t("metrics.diskTitle")}
              result={disk}
              headerExtra={
                diskCapacityLabel !== undefined ? (
                  diskCapacityLabel
                ) : (
                  <div className="flex flex-wrap items-center justify-end gap-3">
                    {diskCapacityValue != null ? (
                      <span className="text-xs text-muted-foreground">
                        {t("metrics.diskCapacityLabel", {
                          value: formatDiskCapacity(diskCapacityValue),
                        })}
                      </span>
                    ) : diskCapacity.loading ? (
                      // Hold the label's slot while it loads: beside the Postgres
                      // autoscaling box at phone width it takes a row of its own,
                      // so arriving late would push the chart down.
                      <Skeleton
                        aria-hidden="true"
                        data-testid="disk-capacity-pending"
                        className="h-4 w-24"
                      />
                    ) : null}
                  </div>
                )
              }
            >
              <SvgLineChart
                unit={disk.series[0]?.unit ?? "bytes"}
                series={diskSeries}
                referenceValue={diskCapacityValue ?? undefined}
              />
            </MetricSection>

            <MetricSection
              title={t("metrics.diskActivityTitle")}
              result={diskActivity}
            >
              <SvgLineChart
                unit={diskActivity.series[0]?.unit ?? "bytes"}
                series={diskActivitySeries}
              />
            </MetricSection>
          </>
        )}

        {!isKeyValue && (
          <MetricSection
            title={t("metrics.diskOperationsTitle")}
            result={diskOperations}
          >
            {/* Render draws its per-bucket counts as bars, with a legend
                (w2/096); its line charts have none. */}
            <SvgBarChart
              unit={diskOperations.series[0]?.unit ?? "count"}
              series={diskOperationSeries}
            />
            <ChartLegend entries={diskOperationSeries} />
          </MetricSection>
        )}

        {isDatastore && (
          <>
            <MetricSection
              title={t("metrics.datastoreCpuTitle")}
              result={cpu}
              headerExtra={limitLabel("cpu", cpuLimitValue)}
            >
              <SvgLineChart
                unit={cpu.series[0]?.unit ?? "cpu"}
                series={cpuSeries}
                referenceValue={cpuLimitValue ?? undefined}
              />
            </MetricSection>

            <MetricSection
              title={t("metrics.memoryTitle")}
              result={memory}
              headerExtra={limitLabel("bytes", memoryLimitValue)}
            >
              <SvgLineChart
                unit={memory.series[0]?.unit ?? "bytes"}
                series={memorySeries}
                referenceValue={memoryLimitValue ?? undefined}
              />
            </MetricSection>
          </>
        )}

        {isDatabase && (
          <>
            <MetricSection
              title={t("metrics.connectionsTitle")}
              result={connections}
              headerExtra={connectionLimitLabel}
            >
              <SvgLineChart
                unit={connections.series[0]?.unit ?? "count"}
                series={connectionSeries}
              />
            </MetricSection>

            <MetricSection
              title={t("metrics.networkActivityTitle")}
              result={networkActivity}
            >
              <SvgLineChart
                unit={networkActivity.series[0]?.unit ?? "bytes"}
                series={networkSeries}
              />
            </MetricSection>

            <MetricSection
              title={t("metrics.transactionVolumeTitle")}
              result={transactionVolume}
            >
              <SvgBarChart
                unit={transactionVolume.series[0]?.unit ?? "count"}
                series={transactionSeries}
              />
              <ChartLegend entries={transactionSeries} />
            </MetricSection>

            <div>
              <div className="mb-2 text-sm font-medium text-foreground">
                {t("metrics.replicationLagTitle")}
              </div>
              {!replicationLagEnabled ? (
                <EmptyChart message={t("metrics.replicationLagPendingHA")} />
              ) : replicationLag.unavailable ? (
                <MetricUnavailable />
              ) : replicationLag.error && replicationLag.series.length === 0 ? (
                // This chart renders outside MetricSection, so it needs the same
                // error-vs-empty distinction the shared seam gained (w9/m86).
                <MetricError />
              ) : (
                <SvgLineChart
                  unit={replicationLag.series[0]?.unit ?? "seconds"}
                  series={replicationLagSeries}
                />
              )}
            </div>

            {/* Counted when a wait ends, so its bars are events, not a level. */}
            <MetricSection
              title={t("metrics.lockDelayedQueriesTitle")}
              result={lockDelayedQueries}
              storeUnavailableMessage={t("metrics.lockDelayedStoreUnavailable")}
            >
              <SvgBarChart
                unit={lockDelayedQueries.series[0]?.unit ?? "count"}
                series={lockDelayedSeries}
              />
              <ChartLegend entries={lockDelayedSeries} />
            </MetricSection>
          </>
        )}

        {isKeyValue && (
          <MetricSection
            title={t("metrics.connectionsTitle")}
            result={kvConnections}
            headerExtra={connectionLimitLabel}
          >
            <SvgLineChart
              unit={kvConnections.series[0]?.unit ?? "count"}
              series={kvConnectionSeries}
            />
          </MetricSection>
        )}
      </CardContent>
    </Card>
  );
  // Render's Postgres and Key Value Metrics pages carry a Network Metrics
  // card with Outbound Bandwidth (w6/m868); a service's disk has none.
  return isDatastore ? (
    <div className="space-y-6">
      {panel}
      <DatastoreNetworkMetricsCard resource={resource} window={live} />
    </div>
  ) : (
    panel
  );
}

/**
 * Render's Disk Activity section for an in-memory Free Key Value (w5/m855):
 * dimmed title, empty-chart notice and paywall footer linking to `/plan`.
 */
function InMemoryKeyValueDiskSection({ resource }: { resource: string }) {
  const { t } = useTranslations();
  return (
    <div data-free-metrics="keyvalue-disk" className="space-y-3">
      <div className="text-sm font-medium text-foreground opacity-50">
        {t("metrics.diskActivityTitle")}
      </div>
      <div
        className="flex w-full flex-col items-center justify-center gap-2 rounded-md border border-dashed px-4 text-center text-sm text-muted-foreground"
        style={CHART_FRAME_STYLE}
      >
        <ArrowUpCircle className="size-5 shrink-0" aria-hidden="true" />
        <span>{t("metrics.freeKeyValueNoDisk")}</span>
      </div>
      <div
        role="note"
        className="bg-muted/40 flex flex-wrap items-center gap-x-4 gap-y-3 rounded-md border p-3 text-sm"
      >
        <Badge variant="secondary" className="uppercase">
          <Zap aria-hidden="true" />
          {t("metrics.freeUpgradeBadge")}
        </Badge>
        <p className="min-w-0 flex-1 basis-64">
          {t("metrics.freeKeyValueDiskUpgradeNotice")}
        </p>
        <Button asChild size="sm" className="max-lg:h-11 pointer-coarse:h-11">
          <Link
            to="/keyvalue/$keyValueId/plan"
            params={{ keyValueId: resource }}
          >
            {t("metrics.freeUpgradeAction")}
          </Link>
        </Button>
      </div>
    </div>
  );
}
