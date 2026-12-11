import {
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from "react";
import { Link } from "@tanstack/react-router";
import { ArrowUpCircle, PanelRight, Zap } from "lucide-react";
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
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/common/components/ui/select";
import { Tabs, TabsList, TabsTrigger } from "@/common/components/ui/tabs";
import {
  SvgLineChart,
  ChartLegend,
  type LineSeriesInput,
} from "@/features/metrics/components/svg-line-chart";
import { SvgBarChart } from "@/features/metrics/components/svg-bar-chart";
import { MetricSection } from "@/features/metrics/components/metric-section";
import { DatabaseChartPicker } from "@/features/metrics/components/database-chart-picker";
import { DatastoreNetworkMetricsCard } from "@/features/metrics/components/outbound-bandwidth";
import { RangeSelect } from "@/features/metrics/components/range-select";
import {
  ChartZoomContext,
  useZoomToRange,
} from "@/features/metrics/hooks/use-chart-zoom";
import {
  CHART_FRAME_STYLE,
  LEAD_HUE,
  READ_HUE,
  TOUCH_SEGMENTS_CLASS,
  WRITE_HUE,
  seriesHue,
} from "@/features/metrics/components/chart-layout";
import { useDatastoreMetrics } from "@/features/metrics/hooks/use-datastore-metrics";
import { useDatabaseEvents } from "@/features/metrics/hooks/use-database-events";
import {
  toDatabaseEventMarkers,
  type ChartEventMarker,
} from "@/features/metrics/lib/chart-events";
import {
  ChartEventSelectionContext,
  useSelectedEventMarker,
  type ChartEventSelection,
} from "@/features/metrics/hooks/use-chart-event-selection";
import { useEventTimelineState } from "@/features/metrics/hooks/use-event-timeline-state";
import { EventsPicker } from "@/features/metrics/components/events-picker";
import { EventTimelinePanel } from "@/features/metrics/components/event-timeline-panel";
import { databaseEventDetails } from "@/features/metrics/components/database-event-details";
import {
  DATABASE_EVENT_TYPE_IDS,
  DATABASE_EVENT_TYPES,
  databaseEventTypesFromParam,
  databaseEventTypesToParam,
  databaseEventsInclude,
} from "@/features/metrics/lib/database-event-types";
import type { UseMetricsResult } from "@/features/metrics/hooks/use-metrics";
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
import {
  DATABASE_CHARTS,
  type DatabaseChartId,
} from "@/features/metrics/lib/database-charts";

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
// A replication-lag series' read replica, by name (bex-api's `replica`
// label, w6/m871). Render keys each lag line by it.
const REPLICA_LABEL = "replica";
const replicaHue: SeriesHue = (s, i) =>
  seriesHue(s.labels[REPLICA_LABEL] ?? `series-${i}`);
const slotName = (series: ChartSeries) => series.labels["SLOT_NAME"];
const slotHue: SeriesHue = (series, index) =>
  seriesHue(slotName(series) ?? `series-${index}`);

/** A series Render's page names: its name's translation key and hue. */
interface NamedLine {
  label: string;
  hue: string;
}

/**
 * Render's Memory chart lines (w6/m871): the working set, the resident set
 * and the page cache, each in the hue Render hashes from its English name.
 */
const WORKING_SET: NamedLine = {
  label: "metrics.memoryWorkingSet",
  hue: seriesHue("Working set"),
};
const RSS: NamedLine = {
  label: "metrics.memoryRss",
  hue: seriesHue("Resident set size (RSS)"),
};
const PAGE_CACHE: NamedLine = {
  label: "metrics.memoryPageCache",
  hue: seriesHue("Page cache"),
};

/**
 * Render's Lock-Delayed Queries series (w2/104): the queries a lock delayed
 * and the seconds they waited, stacked in that order and hued by their names.
 */
const QUERIES_DELAYED: NamedLine = {
  label: "metrics.queriesDelayedSeries",
  hue: seriesHue("Queries delayed"),
};
const TOTAL_TIME_DELAYED: NamedLine = {
  label: "metrics.totalTimeDelayedSeries",
  hue: seriesHue("Total time delayed (s)"),
};

/** A two-series graph's read and write hues, or its names' translation keys. */
interface ReadWrite {
  read: string;
  write: string;
}
// Render's database page names the two series by what they measure
// (`getSeriesLabel`, w2/103). Disk Activity and Network Activity: bytes.
const THROUGHPUT_NAMES: ReadWrite = {
  read: "metrics.readThroughput",
  write: "metrics.writeThroughput",
};
// Disk Operations: read and write operations.
const OPERATION_NAMES: ReadWrite = {
  read: "metrics.readOperations",
  write: "metrics.writeOperations",
};
// Render's database page passes read and write fixed hues. Its Key Value page
// passes none, so its Disk Activity hashes the two names, to one hue.
const DATABASE_DIRECTION_HUES: ReadWrite = {
  read: READ_HUE,
  write: WRITE_HUE,
};
const KEY_VALUE_DIRECTION_HUES: ReadWrite = {
  read: seriesHue("Read throughput"),
  write: seriesHue("Write throughput"),
};

/** Maps a ChartSeries list onto the charts' per-instance input shape. */
function toLineSeries(
  series: ChartSeries[],
  hue: SeriesHue,
  label: (s: ChartSeries) => string | undefined = (s) => s.labels["INSTANCE"],
): LineSeriesInput[] {
  return series.map((s, i) => ({
    points: s.points,
    color: hue(s, i),
    label: label(s),
  }));
}

/**
 * A chart of series Render names (Memory, w6/m871; Lock-Delayed Queries,
 * w2/104): each instance's series of each, in the order given, named as Render
 * names them, and by instance too once there is more than one.
 */
function toNamedLines(
  lines: ReadonlyArray<[ChartSeries[], NamedLine]>,
  t: Translate,
): LineSeriesInput[] {
  const instances = new Set(
    lines.flatMap(([series]) => series.map((s) => s.labels["INSTANCE"])),
  );
  return lines.flatMap(([series, { label, hue }]) =>
    series.map((s) => ({
      points: s.points,
      color: hue,
      label:
        instances.size > 1
          ? t("metrics.seriesInstanceLine", {
              instance: s.labels["INSTANCE"] ?? "",
              line: t(label),
            })
          : t(label),
    })),
  );
}

/** A disk series as a share of the disk's capacity, Render's Percentage. */
function toCapacityPercent(
  series: ChartSeries[],
  capacity: number,
): ChartSeries[] {
  return series.map((s) => ({
    ...s,
    unit: "percentage",
    points: s.points.map((p) => ({ ...p, value: (p.value / capacity) * 100 })),
  }));
}

/**
 * A one-series bar chart's bars (Transaction Volume): its series takes the
 * name Render's page gives it, which its legend shows (w2/100). bex draws a
 * series per instance where Render draws one, so several are named by
 * instance.
 */
function toNamedSeries(
  series: ChartSeries[],
  hue: SeriesHue,
  name: string,
): LineSeriesInput[] {
  const bars = toLineSeries(series, hue);
  return bars.length === 1 ? [{ ...bars[0], label: name }] : bars;
}

/**
 * A chart's reads as one, as Render's page merges a chart's queries (w2/104):
 * every series in read order, loading while any read is, and failed or
 * unavailable when any is.
 */
function mergeReads(...reads: UseMetricsResult[]): UseMetricsResult {
  return {
    series: reads.flatMap((r) => r.series),
    loading: reads.some((r) => r.loading),
    unavailable: reads.some((r) => r.unavailable),
    storeUnavailable: reads.some((r) => r.storeUnavailable),
    throttled: reads.some((r) => r.throttled),
    error: reads.find((r) => r.error)?.error,
    degradedSources: reads.flatMap((r) => r.degradedSources),
  };
}

/**
 * The two-series graphs (Network Activity, Disk Activity, Disk Operations,
 * w7/m430): each instance's read series before its write series, named as
 * Render names them ("Read throughput", "Write operations"), and by instance
 * too once there is more than one. Read and write keep their hues on every
 * instance.
 */
function toDirectionSeries(
  series: ChartSeries[],
  t: Translate,
  names: ReadWrite,
  hues: ReadWrite = DATABASE_DIRECTION_HUES,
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
      const line = t(rank(s) ? names.write : names.read);
      return {
        points: s.points,
        color: rank(s) ? hues.write : hues.read,
        label:
          instances.size > 1
            ? t("metrics.seriesInstanceLine", {
                instance: s.labels["INSTANCE"] ?? "",
                line,
              })
            : line,
      };
    });
}

/** A Postgres's read replica, by its id and its name (w6/m871). */
export interface MetricsReadReplica {
  id: string;
  name: string;
}

interface DatastoreMetricsPanelProps {
  kind: DatastoreKind;
  /** The Database or KeyValue typed id (`dpg-…`/`red-…`) — bex-api resolves it as the CR name; never the display name. */
  resource: string;
  /**
   * A Postgres's read replicas (w6/m871). With any, the panel draws Render's
   * Replication Lag chart, one line per replica, and a selector that reads
   * one replica's metrics by its id instead of the Postgres's own. Render
   * shows the chart "only if your database has at least one read replica",
   * so an HA standby alone draws none. Ignored for keyvalue and service.
   */
  readReplicas?: readonly MetricsReadReplica[];
  /** The selected replica's name (URL `replica`); none is the Postgres. */
  replica?: string;
  onReplicaChange?: (replica: string | undefined) => void;
  /**
   * Render's Percentage/Total switch (URL `u`, as on service Metrics):
   * Percentage, Render's default, draws CPU, the Memory lines and Disk Usage
   * as shares of their limits. Ignored for service (its disk tab has none).
   */
  percentage?: boolean;
  onPercentageChange?: (percentage: boolean) => void;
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
  /**
   * A Postgres's events picker, Render's `et` (w37/m1007): the picked type
   * ids, absent while every type is picked. A host that does not persist it
   * keeps the pick in the panel. Ignored for keyvalue and service.
   */
  eventTypes?: string;
  onEventTypesChange?: (eventTypes: string | undefined) => void;
  /**
   * A Postgres's selected event, Render's `event`: its timestamp. A host
   * that does not persist it keeps it in the panel. Ignored for keyvalue and
   * service.
   */
  event?: string;
  onEventChange?: (event: string | undefined) => void;
  /** The Postgres's plan now, which its plan change's details compare. */
  plan?: string | null;
  /** The signed-in viewer's email: their own restart reads "by you". */
  viewerEmail?: string | null;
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
 * Outbound Bandwidth and its month's usage, on the same range (w6/m868), of
 * the selected read replica when there is one (w6/261).
 *
 * kind="service" (w1/m86) renders just the disk sections for the persistent
 * disk attached to a service: a service has no datastore process, so every
 * other chart is already gated off by isDatabase/isKeyValue.
 *
 * The toolbar has Render's preset ladder from the 12-hour default, bounded by
 * how far back the workspace plan keeps metrics (w7/m427), and every read
 * covers the chosen range. A Postgres or Key Value adds Render's
 * Percentage/Total switch, and a Postgres with read replicas a selector
 * reading one replica's metrics, the ones Render shows on its page (w6/m871).
 * Their Custom picker offers Render's Open in logs on the datastore's Logs
 * (w4/818); a service's disk chart has none, as Render's.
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
  readReplicas,
  replica: replicaProp,
  onReplicaChange,
  percentage: percentageProp,
  onPercentageChange,
  diskCapacityLabel,
  connectionLimit,
  inMemory,
  title,
  description,
  defaultRange = DEFAULT_RANGE_PRESET,
  range: rangeProp,
  onRangeChange,
  eventTypes,
  onEventTypesChange,
  event: eventProp,
  onEventChange,
  plan,
  viewerEmail = null,
}: DatastoreMetricsPanelProps) {
  const { t, i18n } = useTranslations();
  const isDatabase = kind === "database";
  const isKeyValue = kind === "keyvalue";
  const isInMemoryKeyValue = isKeyValue && Boolean(inMemory);
  // A service's disk has no datastore process, so no CPU or memory.
  const isDatastore = isDatabase || isKeyValue;
  const replicas = isDatabase ? (readReplicas ?? []) : [];

  const [localRange, setLocalRange] = useState<RangeSelection>(defaultRange);
  const range = rangeProp ?? localRange;
  const setRange = onRangeChange ?? setLocalRange;
  // A drag zooms the range, as on Render's Postgres and Key Value pages
  // (w37/m925). A service's Disk tab zooms its range picker too (w37/005):
  // Render's disk card has none, and its uPlot zooms only its own view.
  const zoom = useZoomToRange(setRange);
  // Percentage first, Render's default on both datastore pages.
  const [localPercentage, setLocalPercentage] = useState(true);
  const percentage = isDatastore && (percentageProp ?? localPercentage);
  const setPercentage = onPercentageChange ?? setLocalPercentage;
  const [localReplica, setLocalReplica] = useState<string>();
  const [hiddenCharts, setHiddenCharts] = useState<DatabaseChartId[]>([]);
  const chartVisible = (id: DatabaseChartId) => !hiddenCharts.includes(id);
  const chartOptions = DATABASE_CHARTS.filter(
    (chart) => chart.id !== "replication-lag" || replicas.length > 0,
  );
  const replicaName = onReplicaChange ? replicaProp : localReplica;
  const setReplica = onReplicaChange ?? setLocalReplica;
  // A name the Postgres no longer has reads the Postgres itself.
  const replica = replicas.find((r) => r.name === replicaName);
  // What the charts read: the Postgres, or its selected read replica.
  const target = replica?.id ?? resource;
  const rangeBound = useMetricsRetentionBound(resource);
  const logsPath = isDatabase
    ? `/databases/${resource}/logs`
    : isKeyValue
      ? `/keyvalue/${resource}/logs`
      : undefined;
  // ONE live window for every read, as on the service Metrics page: its tick
  // refetches by moving start/end, so Apollo's own poll timer stays off. The
  // limit and capacity reads take it too, so a past custom range labels the
  // limit that applied then.
  const live = { ...useLiveRange(range), pollIntervalMs: 0 };
  // A Postgres's events picker (w37/m1007): every type picked as the page
  // opens, the pick mirrored to `et` as Render's page writes it, and a link
  // naming another pick read anew.
  const [pickedTypes, setPickedTypes] = useState(() =>
    databaseEventTypesFromParam(eventTypes),
  );
  const [seenEventTypes, setSeenEventTypes] = useState(eventTypes);
  if (eventTypes !== seenEventTypes) {
    setSeenEventTypes(eventTypes);
    // The URL catching up with the pick leaves it; another `et` replaces it.
    if (eventTypes !== databaseEventTypesToParam(pickedTypes)) {
      setPickedTypes(databaseEventTypesFromParam(eventTypes));
    }
  }
  const pickTypes = (next: readonly string[]) => {
    setPickedTypes(next);
    onEventTypesChange?.(databaseEventTypesToParam(next));
  };
  const { skip: noTypes, include } = useMemo(
    () => databaseEventsInclude(pickedTypes),
    [pickedTypes],
  );
  // A Postgres's events, marked on every chart of its page as Render marks
  // them (w37/m969) and listed in its event timeline (w37/m1007): the
  // database's own, whichever replica the charts read, of the picked types.
  // A Key Value's and a service disk's charts carry none, as on Render.
  const {
    events,
    loading: eventsLoading,
    settled: eventsSettled,
    loadedFrom,
  } = useDatabaseEvents(resource, {
    startTime: live.startTime,
    endTime: live.endTime,
    include,
    skip: !isDatabase || noTypes,
  });
  const markers = useMemo(
    () =>
      isDatabase
        ? toDatabaseEventMarkers(
            events,
            live.startTime,
            live.endTime,
            viewerEmail,
          )
        : undefined,
    [isDatabase, events, live.startTime, live.endTime, viewerEmail],
  );

  // The selected event, Render's `?event=<timestamp>`, as on a service's
  // Metrics (w37/006): a single badge's click or a timeline row selects it, a
  // second click on its badge deselects it, and a link naming one opens the
  // timeline on it. A link naming none of the loaded events loses the key
  // once they have all loaded, as does a pick that no longer reads it.
  const [localEvent, setLocalEvent] = useState<string>();
  const eventParam = onEventChange ? eventProp : localEvent;
  const setEventParam = onEventChange ?? setLocalEvent;
  const selectedMarker = useSelectedEventMarker(
    markers,
    eventParam,
    isDatabase && eventsSettled,
    useCallback(() => setEventParam(undefined), [setEventParam]),
  );
  const {
    measure: measureTimeline,
    open: timelineOpen,
    overlay: timelineOverlay,
    toggle: toggleTimeline,
    openForLink,
    openForSelection,
  } = useEventTimelineState(selectedMarker !== undefined);
  // A selection made on the page opens the timeline itself; one a link made
  // opens it as Render's does once the event loads.
  const selectedOnPage = useRef(false);
  const selectedId = selectedMarker?.id;
  useEffect(() => {
    if (selectedId === undefined) return;
    if (selectedOnPage.current) selectedOnPage.current = false;
    else openForLink();
  }, [selectedId, openForLink]);
  const eventsById = useMemo(
    () => new Map(events.map((e) => [e.id, e])),
    [events],
  );
  const selectEvent = useCallback(
    (marker: ChartEventMarker | undefined) => {
      selectedOnPage.current = marker !== undefined;
      setEventParam(
        (marker && eventsById.get(marker.id)?.timestamp) ?? undefined,
      );
    },
    [eventsById, setEventParam],
  );
  const [hoveredTime, setHoveredTime] = useState<number>();
  const selection = useMemo<ChartEventSelection>(
    () => ({
      selectedTime: selectedMarker?.time,
      hoveredTime,
      onToggle: (marker) => {
        if (marker.id === selectedMarker?.id) {
          selectEvent(undefined);
          return;
        }
        selectEvent(marker);
        openForSelection();
      },
    }),
    [selectedMarker, hoveredTime, selectEvent, openForSelection],
  );
  const databaseChartReadOptions = (
    id: DatabaseChartId,
    inapplicable = false,
  ) => ({
    ...live,
    skip: !isDatabase || inapplicable || !chartVisible(id),
  });
  const databaseGaugeReadOptions = (
    id: DatabaseChartId,
    inapplicable = false,
  ) => ({
    ...databaseChartReadOptions(id, inapplicable),
    // Postgres gauges share the API's 30-second minimum, including the 30m chart window.
    resolutionSeconds: Math.max(live.resolutionSeconds, 30),
  });

  const disk = useDatastoreMetrics(kind, target, "disk", {
    ...live,
    skip: isInMemoryKeyValue,
  });
  const diskCapacity = useDatastoreMetrics(kind, target, "disk_capacity", {
    ...live,
    skip: isInMemoryKeyValue,
  });
  const connections = useDatastoreMetrics(
    kind,
    target,
    "db_connections",
    databaseChartReadOptions("active-connections"),
  );
  // Each read replica's lag, or the selected replica's (w6/m871).
  const lagOptions = databaseChartReadOptions(
    "replication-lag",
    replicas.length === 0,
  );
  const replicationLag = useDatastoreMetrics(
    kind,
    target,
    "replication_lag",
    lagOptions,
  );
  const applyLag = useDatastoreMetrics(
    kind,
    target,
    "replication_apply_lag",
    lagOptions,
  );
  // Key Value only: connected-clients count (w5/011).
  const kvConnections = useDatastoreMetrics(kind, target, "kv_connections", {
    ...live,
    skip: !isKeyValue,
  });
  // CPU and memory (w1/m180): Postgres's own container; a Key Value's memory
  // is its used memory (w5/011), beside its Valkey container's resident set
  // and page cache (w6/m871). Both show their memory limit and reference
  // line, matching Render's Key Value Metrics page (w5/m855; 25 MiB on Free).
  // Percentage reads them as shares of those limits.
  const usage = { ...live, percentage, skip: !isDatastore };
  const cpu = useDatastoreMetrics(kind, target, "cpu", usage);
  const cpuLimit = useDatastoreMetrics(kind, target, "cpu_limit", {
    ...live,
    skip: !isDatastore,
  });
  const memory = useDatastoreMetrics(kind, target, "memory", usage);
  const memoryRss = useDatastoreMetrics(kind, target, "memory_rss", usage);
  const memoryCache = useDatastoreMetrics(kind, target, "memory_cache", usage);
  const memoryLimit = useDatastoreMetrics(kind, target, "memory_limit", {
    ...live,
    skip: !isDatastore,
  });
  // Render's disk and database-activity graphs (w7/m430). A Key Value has
  // Disk Activity only (skipped when in-memory Free, w5/m855); the
  // database-activity graphs are Postgres's.
  const diskActivity = useDatastoreMetrics(kind, target, "disk_activity", {
    ...live,
    skip: isInMemoryKeyValue,
  });
  const diskOperations = useDatastoreMetrics(kind, target, "disk_operations", {
    ...live,
    skip: isKeyValue,
  });
  const networkActivity = useDatastoreMetrics(
    kind,
    target,
    "network_activity",
    { ...live, skip: !isDatabase },
  );
  const transactionVolume = useDatastoreMetrics(
    kind,
    target,
    "transaction_volume",
    databaseChartReadOptions("transaction-volume"),
  );
  // Render's Lock-Delayed Queries reads the count and the seconds waited
  // together (w2/104).
  const lockDelayedQueries = useDatastoreMetrics(
    kind,
    target,
    "lock_delayed_queries",
    databaseChartReadOptions("lock-delayed-queries"),
  );
  const lockDelayedSeconds = useDatastoreMetrics(
    kind,
    target,
    "lock_delayed_seconds",
    databaseChartReadOptions("lock-delayed-queries"),
  );
  const slotLag = useDatastoreMetrics(
    kind,
    target,
    "database_replication_slot_lag",
    databaseGaugeReadOptions("replication-slot-lag", !!replica),
  );
  const slotWal = useDatastoreMetrics(
    kind,
    target,
    "database_replication_slot_retained_wal",
    databaseGaugeReadOptions("replication-slot-retained-wal", !!replica),
  );
  const exhaustionOptions = databaseGaugeReadOptions("transaction-exhaustion");
  const exhaustion = useDatastoreMetrics(
    kind,
    target,
    "database_transaction_exhaustion",
    exhaustionOptions,
  );
  const vacuumLimit = useDatastoreMetrics(
    kind,
    target,
    "database_transaction_exhaustion_limit",
    exhaustionOptions,
  );
  const sizeOptions = databaseGaugeReadOptions("database-size");
  const databaseSize = useDatastoreMetrics(
    kind,
    target,
    "database_size",
    sizeOptions,
  );
  const indexesSize = useDatastoreMetrics(
    kind,
    target,
    "database_indexes_size",
    sizeOptions,
  );

  const diskCapacityValue = latestValue(diskCapacity.series);
  // Disk Usage reads as a share of the disk only once its size is known.
  const diskPercentage = percentage && Boolean(diskCapacityValue);
  // A service's Disk Usage keys each line by its instance on Render.
  const diskSeries = useMemo(
    () =>
      toLineSeries(
        diskPercentage && diskCapacityValue
          ? toCapacityPercent(disk.series, diskCapacityValue)
          : disk.series,
        isDatastore ? placeHue : instanceHue,
      ),
    [disk.series, isDatastore, diskPercentage, diskCapacityValue],
  );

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
    () =>
      toNamedLines(
        [
          [memory.series, WORKING_SET],
          [memoryRss.series, RSS],
          [memoryCache.series, PAGE_CACHE],
        ],
        t,
      ),
    [memory.series, memoryRss.series, memoryCache.series, t],
  );
  const memoryLimitValue = latestValue(memoryLimit.series);
  // Percentage draws each limit as 100%, Render's limit line in that mode.
  const usageUnit = (absolute: string, asShare = percentage) =>
    asShare ? "percentage" : absolute;
  const limitLine = (value: number | null, asShare = percentage) =>
    asShare ? 100 : (value ?? undefined);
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
        THROUGHPUT_NAMES,
        isKeyValue ? KEY_VALUE_DIRECTION_HUES : DATABASE_DIRECTION_HUES,
      ),
    [diskActivity.series, t, isKeyValue],
  );
  const diskOperationSeries = useMemo(
    () => toDirectionSeries(diskOperations.series, t, OPERATION_NAMES),
    [diskOperations.series, t],
  );
  const networkSeries = useMemo(
    () => toDirectionSeries(networkActivity.series, t, THROUGHPUT_NAMES),
    [networkActivity.series, t],
  );
  const transactionSeries = useMemo(
    () =>
      toNamedSeries(
        transactionVolume.series,
        leadHue,
        t("metrics.transactionVolumeTitle"),
      ),
    [transactionVolume.series, t],
  );
  const lockDelayedSeries = useMemo(
    () =>
      toNamedLines(
        [
          [lockDelayedQueries.series, QUERIES_DELAYED],
          [lockDelayedSeconds.series, TOTAL_TIME_DELAYED],
        ],
        t,
      ),
    [lockDelayedQueries.series, lockDelayedSeconds.series, t],
  );

  const lag = {
    ...replicationLag,
    series: [...replicationLag.series, ...applyLag.series],
    loading: replicationLag.loading || applyLag.loading,
    unavailable:
      (replicationLag.unavailable || applyLag.unavailable) &&
      replicationLag.series.length + applyLag.series.length === 0,
    throttled: replicationLag.throttled || applyLag.throttled,
    error: replicationLag.error ?? applyLag.error,
  };
  const replicationLagSeries = useMemo(
    () => [
      ...toLineSeries(replicationLag.series, replicaHue, (s) =>
        t("metrics.replicationReplayLine", {
          replica: s.labels[REPLICA_LABEL],
        }),
      ),
      ...toLineSeries(
        applyLag.series,
        (s, i) => seriesHue(`apply-${s.labels[REPLICA_LABEL] ?? i}`),
        (s) =>
          t("metrics.replicationApplyLine", {
            replica: s.labels[REPLICA_LABEL],
          }),
      ),
    ],
    [replicationLag.series, applyLag.series, t],
  );
  const slotLagSeries = useMemo(
    () => toLineSeries(slotLag.series, slotHue, slotName),
    [slotLag.series],
  );
  const slotWalSeries = useMemo(
    () => toLineSeries(slotWal.series, slotHue, slotName),
    [slotWal.series],
  );
  const databaseSizeSeries = useMemo(() => {
    const sizeName = (series: ChartSeries) => series.labels["DATABASE_NAME"];
    const indexesName = (series: ChartSeries) =>
      t("metrics.databaseIndexesLine", { database: sizeName(series) });
    return [
      ...toLineSeries(
        databaseSize.series,
        (series, index) => seriesHue(sizeName(series) ?? `series-${index}`),
        sizeName,
      ),
      ...toLineSeries(
        indexesSize.series,
        (series) => seriesHue(`${sizeName(series)}:indexes`),
        indexesName,
      ),
    ];
  }, [databaseSize.series, indexesSize.series, t]);
  const { lines: exhaustionSeries, limit: vacuumLimitValue } = useMemo(() => {
    const limit = vacuumLimit.series[0]?.points;
    const fallback =
      !vacuumLimit.loading &&
      !vacuumLimit.error &&
      !vacuumLimit.unavailable &&
      !vacuumLimit.throttled;
    const limitPoints = limit?.length
      ? limit
      : fallback
        ? exhaustion.series[0]?.points.map((point) => ({ ...point, value: 10 }))
        : undefined;
    const lines = toLineSeries(exhaustion.series, leadHue, () =>
      t("metrics.transactionExhaustionTitle"),
    );
    if (limitPoints?.length) {
      lines.push({
        points: limitPoints,
        color: "var(--muted-foreground)",
        label: t("metrics.forcedVacuum"),
        dashed: true,
      });
    }
    return { lines, limit: limitPoints?.at(-1)?.value };
  }, [
    exhaustion.series,
    vacuumLimit.series,
    vacuumLimit.loading,
    vacuumLimit.error,
    vacuumLimit.unavailable,
    vacuumLimit.throttled,
    t,
  ]);
  const emptySlotMessage = t("metrics.noLogicalReplicationSlots");

  const databaseCharts: Record<
    DatabaseChartId,
    {
      result: UseMetricsResult;
      headerExtra?: ReactNode;
      storeUnavailableMessage?: string;
      children: ReactNode;
    }
  > = {
    "active-connections": {
      result: connections,
      headerExtra: connectionLimitLabel,
      children: (
        <SvgLineChart
          markers={markers}
          unit={connections.series[0]?.unit ?? "count"}
          series={connectionSeries}
        />
      ),
    },
    "replication-lag": {
      result: lag,
      children: (
        <>
          <SvgLineChart
            markers={markers}
            unit="seconds"
            series={replicationLagSeries}
          />
          <p className="text-muted-foreground mt-2 text-xs">
            {t("metrics.replicationLagApplyHint")}
          </p>
        </>
      ),
    },
    "replication-slot-lag": {
      result: slotLag,
      children: (
        <SvgLineChart
          markers={markers}
          unit="bytes"
          series={slotLagSeries}
          emptyMessage={emptySlotMessage}
        />
      ),
    },
    "replication-slot-retained-wal": {
      result: slotWal,
      children: (
        <SvgLineChart
          markers={markers}
          unit="bytes"
          series={slotWalSeries}
          emptyMessage={emptySlotMessage}
        />
      ),
    },
    "transaction-exhaustion": {
      result: mergeReads(exhaustion, vacuumLimit),
      headerExtra: (
        <span className="min-h-4 text-xs text-muted-foreground">
          {vacuumLimitValue != null &&
            t("metrics.forcedVacuumValue", {
              value: new Intl.NumberFormat(i18n.language, {
                style: "percent",
                maximumFractionDigits: 2,
              }).format(vacuumLimitValue / 100),
            })}
        </span>
      ),
      children: (
        <SvgLineChart
          markers={markers}
          unit="percentage"
          series={exhaustionSeries}
        />
      ),
    },
    "transaction-volume": {
      result: transactionVolume,
      children: (
        <>
          <SvgBarChart
            markers={markers}
            unit={transactionVolume.series[0]?.unit ?? "count"}
            series={transactionSeries}
          />
          <ChartLegend entries={transactionSeries} />
        </>
      ),
    },
    "lock-delayed-queries": {
      result: mergeReads(lockDelayedQueries, lockDelayedSeconds),
      storeUnavailableMessage: t("metrics.lockDelayedStoreUnavailable"),
      children: (
        <>
          <SvgBarChart
            markers={markers}
            unit="count"
            series={lockDelayedSeries}
          />
          <ChartLegend entries={lockDelayedSeries} />
        </>
      ),
    },
    "database-size": {
      result: mergeReads(databaseSize, indexesSize),
      children: (
        <SvgLineChart
          markers={markers}
          unit="bytes"
          series={databaseSizeSeries}
        />
      ),
    },
  };

  const charts = (
    <>
      {isInMemoryKeyValue ? (
        <InMemoryKeyValueDiskSection resource={resource} />
      ) : (
        <>
          <MetricSection
            eventLane={isDatabase}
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
              markers={markers}
              unit={usageUnit(disk.series[0]?.unit ?? "bytes", diskPercentage)}
              series={diskSeries}
              referenceValue={limitLine(diskCapacityValue, diskPercentage)}
            />
          </MetricSection>

          <MetricSection
            eventLane={isDatabase}
            title={t("metrics.diskActivityTitle")}
            result={diskActivity}
          >
            <SvgLineChart
              markers={markers}
              unit={diskActivity.series[0]?.unit ?? "bytes"}
              series={diskActivitySeries}
            />
          </MetricSection>
        </>
      )}

      {!isKeyValue && (
        <MetricSection
          eventLane={isDatabase}
          title={t("metrics.diskOperationsTitle")}
          result={diskOperations}
        >
          {/* Render draws its per-bucket counts as bars, with a legend
                (w2/096); its line charts have none. */}
          <SvgBarChart
            markers={markers}
            unit={diskOperations.series[0]?.unit ?? "count"}
            series={diskOperationSeries}
          />
          <ChartLegend entries={diskOperationSeries} />
        </MetricSection>
      )}

      {isDatastore && (
        <>
          <MetricSection
            eventLane={isDatabase}
            title={t("metrics.datastoreCpuTitle")}
            result={cpu}
            headerExtra={limitLabel("cpu", cpuLimitValue)}
          >
            <SvgLineChart
              markers={markers}
              unit={usageUnit(cpu.series[0]?.unit ?? "cpu")}
              series={cpuSeries}
              referenceValue={limitLine(cpuLimitValue)}
            />
          </MetricSection>

          <MetricSection
            eventLane={isDatabase}
            title={t("metrics.memoryTitle")}
            result={memory}
            headerExtra={limitLabel("bytes", memoryLimitValue)}
          >
            {/* No legend: Render names each line in the tooltip. */}
            <SvgLineChart
              markers={markers}
              unit={usageUnit(memory.series[0]?.unit ?? "bytes")}
              series={memorySeries}
              referenceValue={limitLine(memoryLimitValue)}
            />
          </MetricSection>
        </>
      )}

      {isDatabase && (
        <>
          <MetricSection
            eventLane
            title={t("metrics.networkActivityTitle")}
            result={networkActivity}
          >
            <SvgLineChart
              markers={markers}
              unit={networkActivity.series[0]?.unit ?? "bytes"}
              series={networkSeries}
            />
          </MetricSection>
          {chartOptions
            .filter((chart) => chartVisible(chart.id))
            .map((chart) => (
              <MetricSection
                eventLane
                key={chart.id}
                title={t(chart.title)}
                description={
                  "description" in chart ? t(chart.description) : undefined
                }
                {...databaseCharts[chart.id]}
              />
            ))}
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
    </>
  );
  const timelineToggleLabel = t(
    timelineOpen ? "metrics.eventTimelineHide" : "metrics.eventTimelineShow",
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
            customLink={
              logsPath
                ? { label: t("metrics.openInLogs"), path: logsPath }
                : undefined
            }
          />
          {replicas.length > 0 ? (
            <Select
              value={replica?.name ?? PRIMARY}
              onValueChange={(v) => setReplica(v === PRIMARY ? undefined : v)}
            >
              <SelectTrigger
                size="sm"
                className="w-auto min-w-40 max-w-72"
                aria-label={t("metrics.replicaSelectLabel")}
              >
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value={PRIMARY}>
                  {t("metrics.replicaPrimary")}
                </SelectItem>
                {replicas.map((r) => (
                  <SelectItem key={r.id} value={r.name}>
                    {t("metrics.replicaOption", { name: r.name })}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          ) : null}
          {isDatastore ? (
            <Tabs
              value={percentage ? "percentage" : "total"}
              onValueChange={(v) => setPercentage(v === "percentage")}
            >
              <TabsList className={TOUCH_SEGMENTS_CLASS}>
                {/* The tabs switch the charts' unit and own no panel (an
                    aria-controls to a missing id is invalid ARIA). */}
                <TabsTrigger value="percentage" aria-controls={undefined}>
                  {t("metrics.filterPercentage")}
                </TabsTrigger>
                <TabsTrigger value="total" aria-controls={undefined}>
                  {t("metrics.filterTotal")}
                </TabsTrigger>
              </TabsList>
            </Tabs>
          ) : null}
          {isDatabase && (
            <DatabaseChartPicker
              charts={chartOptions}
              visible={chartVisible}
              onToggle={(id) =>
                setHiddenCharts((hidden) =>
                  hidden.includes(id)
                    ? hidden.filter((chart) => chart !== id)
                    : [...hidden, id],
                )
              }
            />
          )}
          {isDatabase && (
            // Render's right of the toolbar: the events picker and the
            // event timeline's toggle (w37/m1007).
            <div className="ml-auto flex items-center gap-3 max-sm:gap-2">
              <EventsPicker
                items={DATABASE_EVENT_TYPES}
                picked={pickedTypes}
                onChange={pickTypes}
                groupLabel={(group) => t(`metrics.databaseEventGroup.${group}`)}
              />
              <Button
                size="sm"
                variant={timelineOpen ? "default" : "outline"}
                className="max-lg:min-w-11 pointer-coarse:min-w-11"
                aria-pressed={timelineOpen}
                aria-label={timelineToggleLabel}
                title={timelineToggleLabel}
                onClick={toggleTimeline}
              >
                <PanelRight aria-hidden="true" />
              </Button>
            </div>
          )}
        </div>

        {isDatabase ? (
          // The charts beside Render's event timeline: a panel at their
          // right, or below 768 pixels an overlay at the screen's right.
          <div ref={measureTimeline} className="flex gap-6">
            <div className="min-w-0 flex-1 space-y-6">{charts}</div>
            {timelineOpen && (
              <div
                className={
                  timelineOverlay
                    ? "fixed -top-px right-0 z-50 h-[calc(100vh+2px)] w-full max-w-[calc(100%-2.75rem)]"
                    : "sticky top-4 self-start"
                }
              >
                <EventTimelinePanel
                  markers={markers ?? []}
                  loading={eventsLoading}
                  loadedFrom={loadedFrom}
                  quiet={t(`metrics.eventTimelineQuiet.${range.id}`)}
                  emptyStateEnd={
                    pickedTypes.length === 0 ? (
                      <Button
                        variant="link"
                        size="sm"
                        className="mt-2 h-auto p-0"
                        onClick={() => pickTypes(DATABASE_EVENT_TYPE_IDS)}
                      >
                        {t("metrics.eventTimelineResetFilters")}
                      </Button>
                    ) : undefined
                  }
                  selectedTime={selectedMarker?.time}
                  onSelect={selectEvent}
                  onHover={(marker) => setHoveredTime(marker?.time)}
                  details={(marker) => {
                    const event = eventsById.get(marker.id);
                    return event
                      ? databaseEventDetails(event, {
                          t,
                          viewerEmail,
                          databaseId: resource,
                          plan,
                        })
                      : {};
                  }}
                  overlay={timelineOverlay}
                  onClose={toggleTimeline}
                />
              </div>
            )}
          </div>
        ) : (
          charts
        )}
      </CardContent>
    </Card>
  );
  // Render's Postgres and Key Value Metrics pages carry a Network Metrics
  // card with Outbound Bandwidth (w6/m868), and so does each read replica's,
  // which reads the replica's own egress by its id (w6/261); a service's
  // disk has none.
  return (
    <ChartZoomContext value={zoom}>
      <ChartEventSelectionContext value={isDatabase ? selection : null}>
        {isDatastore ? (
          <div className="space-y-6">
            {panel}
            <DatastoreNetworkMetricsCard
              resource={target}
              window={live}
              markers={markers}
            />
          </div>
        ) : (
          panel
        )}
      </ChartEventSelectionContext>
    </ChartZoomContext>
  );
}

/**
 * The replica selector's value for the Postgres itself: a colon is in no
 * replica's name, which is a DNS label.
 */
const PRIMARY = ":primary";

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
