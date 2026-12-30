import { useMemo, useRef, useState } from "react";
import { RotateCcw } from "lucide-react";
import { ClearFilters } from "@/common/components/clear-filters";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/common/components/ui/card.tsx";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/common/components/ui/select.tsx";
import { useLogLabelValues } from "@/features/logs/hooks/use-log-label-values";
import {
  SvgBarChart,
  type BarSeriesInput,
} from "@/features/metrics/components/svg-bar-chart";
import {
  SvgLineChart,
  ChartLegend,
  type LineSeriesInput,
} from "@/features/metrics/components/svg-line-chart";
import { MetricSection } from "@/features/metrics/components/metric-section";
import {
  percentileHue,
  seriesHue,
  statusCodeHue,
} from "@/features/metrics/components/chart-layout";
import {
  useMetrics,
  type UseMetricsOptions,
} from "@/features/metrics/hooks/use-metrics";
import { useMetricsFilterValues } from "@/features/metrics/hooks/use-metrics-filter-values";
import { NETWORK_FILTER_CLASS } from "@/features/metrics/lib/network-filters";
import { useMetricsPathSuggestions } from "@/features/metrics/hooks/use-metrics-path-suggestions";
import { MetricsMultiSelect } from "@/features/metrics/components/metrics-multi-select";
import { ProPlanLock } from "@/features/metrics/components/pro-plan-lock";
import { formatStatusCode } from "@/features/metrics/lib/status-code";
import { OutboundBandwidth } from "@/features/metrics/components/outbound-bandwidth";
import { firstControl } from "@/common/hooks/use-focus-next";
import { useTranslations } from "@/common/hooks/use-translations";
import { useWorkspace } from "@/features/workspaces/context";
import { proFeaturesPlan } from "@/features/workspaces/types";
import type { MetricsRequestGroupBy } from "@/features/metrics/lib/metrics-search";
import type { ChartEventMarker } from "@/features/metrics/lib/chart-events";

interface NetworkMetricsCardProps {
  resource: string;
  /** The page's resolved live window (route-owned, shared with the app card). */
  window: UseMetricsOptions;
  /** Service events in the window, marked on every chart (route-derived). */
  markers?: ChartEventMarker[];
  /**
   * Whether the page draws request charts (`showsRequestMetrics`). A worker,
   * cron job, private service or static site gets none, so it is offered
   * only Outbound Bandwidth, as Render shows request metrics for web services
   * only (w4/613, w4/766). A Free web service gets none either (w4/m728).
   */
  servesRequests?: boolean;
  /** Controlled Total Requests Group by (URL `r`, w3/161); defaults to local state. */
  groupBy?: MetricsRequestGroupBy;
  onGroupByChange?: (groupBy: MetricsRequestGroupBy) => void;
  /** Controlled Response Times Percentile (URL `l`, w3/161); defaults to local state. */
  percentile?: string;
  onPercentileChange?: (percentile: string) => void;
  /**
   * Controlled Status Code, Host and Path filters (URL `s`, `h`, `p`, w3/161),
   * several values each (w6/m870); each defaults to local state.
   */
  statusCodes?: readonly string[];
  onStatusCodesChange?: (statusCodes: string[]) => void;
  hosts?: readonly string[];
  onHostsChange?: (hosts: string[]) => void;
  paths?: readonly string[];
  onPathsChange?: (paths: string[]) => void;
}

const GROUP_BY_ALL = "all";

// Render's Percentile options on Response Times (captured live 2026-07-17,
// w5/m42), plus its "All" overlay (w5/m56): bex-api serves multi-quantile
// reads, so "All" fetches every option in one query and overlays them. p50/
// p75/p90/p99 are quantile notation, not English words — no translation needed.
const PERCENTILES = [
  { value: "0.5", label: "p50" },
  { value: "0.75", label: "p75" },
  { value: "0.9", label: "p90" },
  { value: "0.99", label: "p99" },
];
const DEFAULT_QUANTILE = 0.9; // Render defaults to p90
// The percentile "All" overlay reads every option at once, as Render's reads
// p99, p90, p75 and p50 (`metrics-*.js`, re-read 2026-12-09, w2/101).
const PERCENTILE_ALL = "all";
const ALL_QUANTILES = PERCENTILES.map((p) => Number(p.value));

// The Host and Path values a plan below Pro reads: none (w37/m924).
const NO_VALUES: string[] = [];

// The Status Code filter offers the class presets plus the codes the App has
// actually returned (discovered via metricsFilters).
const STATUS_CODE_CLASSES = ["2xx", "4xx", "5xx"];

/**
 * Render's "Network Metrics" card: Total Requests, Response Times, Outbound
 * Bandwidth — Prometheus-backed time-series honoring the range/resolution.
 * The Status Code, Host, and Path filters sit in the card header and the
 * Percentile picker on the Response Times section (Render's placement, captured
 * live 2026-07-17, w5/m42; Host/Path added w5/m58) — all alter only this card,
 * so their state lives here. Each filter is Render's multi-select, its values
 * ORed, with a Reset beside them (w6/m870). Status Code / Host / Path apply to
 * requests + latency; bandwidth is deliberately left unfiltered because its
 * composed HTTP, WebSocket, and direct-public sources share no such label.
 * Host/Path are served from the request-log store (Loki) — the only backend
 * with a per-request host/path axis; with no store wired those two sections
 * show an explicit "needs the log store" state (via MetricSection), never a
 * silent unfiltered chart.
 */
export function NetworkMetricsCard({
  resource,
  window,
  markers,
  servesRequests = true,
  groupBy: groupByProp,
  onGroupByChange,
  percentile: percentileProp,
  onPercentileChange,
  statusCodes: statusCodesProp,
  onStatusCodesChange,
  hosts: hostsProp,
  onHostsChange,
  paths: pathsProp,
  onPathsChange,
}: NetworkMetricsCardProps) {
  const { t } = useTranslations();
  // Host, Path and Group by Host are Pro and higher, as on Render (w37/m924):
  // below Pro they are disabled, and a link or saved view that carries them
  // reads without them, as Render's page drops `h`, `p` and `r=host` from
  // its filters below Pro. Latency is Pro and higher too (w8/m138). An
  // unknown plan reads, and bex-api's refusal says why.
  const { currentWorkspace } = useWorkspace();
  const proPlan = proFeaturesPlan(currentWorkspace?.plan);
  // Render puts Group by on the Total Requests chart itself (not the page
  // toolbar), so its state lives here with the chart (or synced to URL `r`).
  const [localGroupBy, setLocalGroupBy] =
    useState<MetricsRequestGroupBy>(undefined);
  const pickedGroupBy = onGroupByChange
    ? groupByProp
    : (groupByProp ?? localGroupBy);
  const groupBy =
    pickedGroupBy === "host" && !proPlan ? undefined : pickedGroupBy;
  const setGroupBy = onGroupByChange ?? setLocalGroupBy;
  // Percentile pick as a string so the "All" overlay sentinel shares the state.
  const [localPercentile, setLocalPercentile] = useState<string>(
    String(DEFAULT_QUANTILE),
  );
  const percentile = percentileProp ?? localPercentile;
  const setPercentile = onPercentileChange ?? setLocalPercentile;
  const isAllPercentiles = percentile === PERCENTILE_ALL;
  const [localStatusCodes, setLocalStatusCodes] = useState<string[]>([]);
  const statusCodes = statusCodesProp ?? localStatusCodes;
  const setStatusCodes = onStatusCodesChange ?? setLocalStatusCodes;
  // This card is mounted for every App, so it owns refreshing the shared
  // discovery query (w4/m224); the Application card observes it.
  const discoveredStatusCodes = useMetricsFilterValues(
    resource,
    "STATUS_CODE",
    {
      poll: true,
    },
  );
  // Host: discovered from the App's request-log hosts via the logs
  // label-values read, the source the Logs tab uses, so it lists only hosts
  // the App actually serves (w5/m58). Read each time its menu opens, alone,
  // as the Logs tab reads them while a host is typed: the store samples them
  // from request lines, about a second a read, which a poll made every open
  // page pay and every read batched with it wait for (w22/m1131).
  const [localHosts, setLocalHosts] = useState<string[]>([]);
  const hosts = proPlan ? (hostsProp ?? localHosts) : NO_VALUES;
  const setHosts = onHostsChange ?? setLocalHosts;
  const [hostMenuOpen, setHostMenuOpen] = useState(false);
  const discoveredHosts = useLogLabelValues(resource, "host", {
    skip: !servesRequests || !proPlan || !hostMenuOpen,
    onDemand: true,
  });
  // Path: Render's picker lists the paths picked this visit as its recent
  // searches, under the App's recent paths matching the box, read once the
  // menu first opens (w6/m870).
  const [localPaths, setLocalPaths] = useState<string[]>([]);
  const paths = proPlan ? (pathsProp ?? localPaths) : NO_VALUES;
  const setPaths = onPathsChange ?? setLocalPaths;
  const [recentPaths, setRecentPaths] = useState<readonly string[]>(paths);
  const unlistedPaths = paths.filter((p) => !recentPaths.includes(p));
  if (unlistedPaths.length > 0) {
    setRecentPaths([...recentPaths, ...unlistedPaths]);
  }
  const [pathSearch, setPathSearch] = useState("");
  const [pathMenuOpened, setPathMenuOpened] = useState(false);
  const pathSuggestions = useMetricsPathSuggestions(resource, pathSearch, {
    skip: !servesRequests || !pathMenuOpened,
  });
  const filterRequestSeries = (value: string) => {
    if (groupBy === "status" && !statusCodes.includes(value)) {
      setStatusCodes([...statusCodes, value]);
    }
    if (groupBy === "host" && !hosts.includes(value)) {
      setHosts([...hosts, value]);
    }
  };
  const requestSeriesFilter =
    groupBy === "status" || groupBy === "host"
      ? filterRequestSeries
      : undefined;
  const filtered =
    statusCodes.length > 0 || hosts.length > 0 || paths.length > 0;
  const filters = useRef<HTMLDivElement>(null);
  const resetFilters = () => {
    setStatusCodes([]);
    setHosts([]);
    setPaths([]);
  };
  const queryOpts = { ...window, statusCodes, hosts, paths };
  const requests = useMetrics(resource, "http_requests", {
    ...queryOpts,
    groupBy,
    skip: !servesRequests,
  });
  // Hobby has no latency metrics (Render: Pro and higher): one read shows the
  // plan notice, and polling it again would only repeat the refusal.
  const latency = useMetrics(resource, "http_latency", {
    ...queryOpts,
    skip: !servesRequests,
    ...(proPlan ? {} : { pollIntervalMs: 0 }),
    ...(isAllPercentiles
      ? { quantiles: ALL_QUANTILES }
      : { quantile: Number(percentile) }),
  });

  // A picked code or host is listed with the picked ones whether or not
  // discovery still returns it, so a refresh never silently changes the
  // request filter (w4/m224).
  const statusCodeOptions = [
    ...STATUS_CODE_CLASSES,
    ...discoveredStatusCodes
      .filter((c) => !STATUS_CODE_CLASSES.includes(c))
      .sort(),
  ];
  const hostOptions = [...discoveredHosts].sort();

  const requestSeries = useMemo<BarSeriesInput[]>(
    () =>
      byStatusCodeDescending(requests.series, groupBy).map((s, i) => {
        const code = s.labels["STATUS_CODE"];
        const group = groupBy ? groupLabel(s.labels) : "";
        // Render colors a status code by its class, and any other bar by
        // its hash of the group's value, or of its place when ungrouped.
        // A bar with no group is "Total requests" in its tooltip and
        // legend (w2/100). A status code reads bare in the legend and with
        // its reason phrase in the tooltip (w2/103).
        return {
          points: s.points,
          color: statusCodeHue(code) ?? seriesHue(group || `series-${i}`),
          label: group || t("metrics.totalRequestsSeries"),
          legendLabel: groupBy ? code : undefined,
          filterValue:
            groupBy === "status"
              ? code
              : groupBy === "host"
                ? s.labels["HOST"]
                : undefined,
        };
      }),
    [requests.series, groupBy, t],
  );
  // Window aggregate for the section title ("7,266 requests"). Points are
  // per-bucket request counts (w4/m108 t001: increase / count_over_time), so
  // summing them is the correct total — not a rate scaled by step. Math.round
  // absorbs Prometheus increase()'s fractional extrapolation on partial buckets.
  const requestCount = useMemo(
    () =>
      Math.round(
        requests.series.reduce(
          (sum, s) => s.points.reduce((acc, p) => acc + p.value, sum),
          0,
        ),
      ),
    [requests.series],
  );
  const latencySeries = useMemo<LineSeriesInput[]>(() => {
    // "All": one line per quantile, named by its `quantile` label (p50 … p99).
    // A percentile takes Render's hue for it in either mode (w2/096).
    const hue = (quantile: string | undefined) =>
      percentileHue(Number(quantile)) ?? seriesHue(percentileLabel(quantile));
    if (isAllPercentiles) {
      return latency.series.map((s) => ({
        points: s.points,
        color: hue(s.labels["quantile"]),
        label: percentileLabel(s.labels["quantile"]),
      }));
    }
    return [
      { points: latency.series[0]?.points ?? [], color: hue(percentile) },
    ];
  }, [latency.series, isAllPercentiles, percentile]);

  return (
    <Card>
      <CardHeader className="flex-row items-start justify-between gap-2">
        <div className="space-y-1.5">
          <CardTitle>{t("metrics.networkTitle")}</CardTitle>
          {/* Render subtitles the card only when it has request charts
              (its `ServiceMetrics`, w4/m728). */}
          {servesRequests && (
            <CardDescription>{t("metrics.networkDescription")}</CardDescription>
          )}
        </div>
        {servesRequests && (
          // One left-aligned row from the card's content edge, wrapping on a
          // phone. Render's Reset shows while any filter is set.
          <div ref={filters} className="flex flex-wrap items-center gap-2">
            <MetricsMultiSelect
              mono
              label={t("metrics.statusCode")}
              value={statusCodes}
              onChange={setStatusCodes}
              options={statusCodeOptions}
              allLabel={t("metrics.statusCodeAll")}
              filterPlaceholder={t("metrics.statusCodeSearch")}
              caption={t("metrics.statusCodeMostCommon")}
              emptyText={t("metrics.filterNoResults")}
              formatOption={formatStatusCode}
              className={NETWORK_FILTER_CLASS}
            />
            {/* Render's hint sits above each locked filter. */}
            <ProPlanLock
              locked={!proPlan}
              side="top"
              className={NETWORK_FILTER_CLASS}
            >
              {(describedBy) => (
                <MetricsMultiSelect
                  mono
                  disabled={!proPlan}
                  describedBy={describedBy}
                  label={t("metrics.host")}
                  value={hosts}
                  onChange={setHosts}
                  options={hostOptions}
                  allLabel={t("metrics.hostAll")}
                  filterPlaceholder={t("metrics.hostSearch")}
                  emptyText={t("metrics.filterNoResults")}
                  onOpenChange={setHostMenuOpen}
                  className={proPlan ? NETWORK_FILTER_CLASS : "w-full"}
                />
              )}
            </ProPlanLock>
            <ProPlanLock
              locked={!proPlan}
              side="top"
              className={NETWORK_FILTER_CLASS}
            >
              {(describedBy) => (
                <MetricsMultiSelect
                  mono
                  allowCustom
                  disabled={!proPlan}
                  describedBy={describedBy}
                  label={t("metrics.path")}
                  value={paths}
                  onChange={setPaths}
                  options={recentPaths}
                  suggestions={pathSuggestions}
                  allLabel={t("metrics.pathAll")}
                  // Render's own example pattern, not a sentence.
                  filterPlaceholder="/api/*"
                  emptyText={t("metrics.pathNoRecent")}
                  onSearch={setPathSearch}
                  onOpenChange={(open) => {
                    if (open) setPathMenuOpened(true);
                  }}
                  className={proPlan ? NETWORK_FILTER_CLASS : "w-full"}
                />
              )}
            </ProPlanLock>
            {filtered && (
              <ClearFilters
                variant="ghost"
                first={() => firstControl(filters.current)}
                onClear={resetFilters}
              >
                {t("metrics.filtersReset")}
                <RotateCcw />
              </ClearFilters>
            )}
          </div>
        )}
      </CardHeader>
      <CardContent className="space-y-6">
        {servesRequests && (
          <>
            <MetricSection
              eventLane
              title={t("metrics.totalRequests")}
              result={requests}
              planFeature={{
                feature: "requestFilters",
                message: t("metrics.requestFiltersPlanRequired"),
              }}
              headerExtra={
                <div className="flex flex-wrap items-center gap-2">
                  {requestCount > 0 && (
                    <span className="text-xs whitespace-nowrap text-muted-foreground">
                      {t("metrics.requestsCount", {
                        // `count` (numeric) drives the native `_one`/`_other`
                        // plural pick; `formatted` is what the message renders
                        // ("7,266 requests").
                        count: requestCount,
                        formatted: requestCount.toLocaleString(),
                      })}
                    </span>
                  )}
                  <Select
                    value={groupBy ?? GROUP_BY_ALL}
                    onValueChange={(v) => {
                      setGroupBy(
                        v === GROUP_BY_ALL
                          ? undefined
                          : (v as MetricsRequestGroupBy),
                      );
                    }}
                  >
                    <SelectTrigger
                      size="sm"
                      className="h-7 min-w-40"
                      aria-label={t("metrics.groupBy")}
                    >
                      <span className="text-muted-foreground">
                        {t("metrics.groupBy")}
                      </span>
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      <SelectItem value={GROUP_BY_ALL}>
                        {t("metrics.groupByAllRequests")}
                      </SelectItem>
                      <SelectItem value="status">
                        {t("metrics.groupByStatus")}
                      </SelectItem>
                      <SelectItem value="method">
                        {t("metrics.groupByMethod")}
                      </SelectItem>
                      <ProPlanLock locked={!proPlan} side="right">
                        {(describedBy) => (
                          <SelectItem
                            value="host"
                            disabled={!proPlan}
                            aria-describedby={describedBy}
                          >
                            {t("metrics.groupByHost")}
                          </SelectItem>
                        )}
                      </ProPlanLock>
                    </SelectContent>
                  </Select>
                </div>
              }
            >
              <TotalRequestsChart
                // A new grouping starts with no hovered series.
                key={groupBy ?? GROUP_BY_ALL}
                unit={requests.series[0]?.unit ?? "count"}
                series={requestSeries}
                markers={markers}
                markersServiceId={resource}
                onFilterSeries={requestSeriesFilter}
              />
            </MetricSection>
            <MetricSection
              eventLane
              title={t("metrics.responseTimes")}
              result={latency}
              planFeature={{
                feature: "latencyMetrics",
                message: t("metrics.latencyPlanRequired"),
              }}
              headerExtra={
                <Select value={percentile} onValueChange={setPercentile}>
                  <SelectTrigger
                    size="sm"
                    className="h-7 min-w-36"
                    aria-label={t("metrics.percentile")}
                  >
                    <span className="text-muted-foreground">
                      {t("metrics.percentile")}
                    </span>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    {PERCENTILES.map((q) => (
                      <SelectItem key={q.value} value={q.value}>
                        {q.label}
                      </SelectItem>
                    ))}
                    <SelectItem value={PERCENTILE_ALL}>
                      {t("metrics.percentileAll")}
                    </SelectItem>
                  </SelectContent>
                </Select>
              }
            >
              {/* All's percentiles are named in the tooltip, as Render's line
                  charts name a series (w2/089). */}
              <SvgLineChart
                unit={latency.series[0]?.unit ?? "seconds"}
                series={latencySeries}
                markers={markers}
                markersServiceId={resource}
              />
            </MetricSection>
          </>
        )}
        <OutboundBandwidth
          eventLane
          resource={resource}
          window={window}
          markers={markers}
          markersServiceId={resource}
        />
      </CardContent>
    </Card>
  );
}

/**
 * The Total Requests bars and their legend, which dims every series but the
 * hovered bar's. The hovered series is held here, not in the card, so a
 * hover re-renders the bars and the legend and leaves the card's filters
 * and its other charts alone.
 */
function TotalRequestsChart({
  unit,
  series,
  markers,
  markersServiceId,
  onFilterSeries,
}: {
  unit: string;
  series: BarSeriesInput[];
  markers?: ChartEventMarker[];
  markersServiceId: string;
  onFilterSeries?: (value: string) => void;
}) {
  const [active, setActive] = useState<string>();
  return (
    <>
      <SvgBarChart
        unit={unit}
        series={series}
        markers={markers}
        markersServiceId={markersServiceId}
        onFilterSeries={onFilterSeries}
        onActiveSeriesChange={setActive}
      />
      <ChartLegend
        entries={series}
        activeFilterValue={onFilterSeries ? active : undefined}
        onFilterSeries={onFilterSeries}
      />
    </>
  );
}

/**
 * Total Requests grouped by status code stacks the highest code at the bottom,
 * as Render's service page orders its series by code, descending, before
 * charting them (w2/103). Any other grouping keeps bex-api's order.
 */
function byStatusCodeDescending<T extends { labels: Record<string, string> }>(
  series: T[],
  groupBy: MetricsRequestGroupBy,
): T[] {
  if (groupBy !== "status") return series;
  const code = (s: T) => s.labels["STATUS_CODE"] ?? "";
  return [...series].sort((a, b) => code(b).localeCompare(code(a)));
}

/**
 * The grouped series' tooltip name: its status code, method or host label,
 * which GraphQL names as Render's GraphQL does (w3/080, w3/087). A status
 * code reads with its reason phrase, as Render's tooltip names it (w6/m870);
 * its legend entry reads the bare code (w2/103).
 */
function groupLabel(labels: Record<string, string>): string {
  const code = labels["STATUS_CODE"];
  if (code !== undefined) return formatStatusCode(code);
  return labels["METHOD"] ?? labels["HOST"] ?? "";
}

/** "0.9" → "p90": an overlaid latency line's name (percentile "All"). */
function percentileLabel(quantile: string | undefined): string {
  const n = Number(quantile);
  return n > 0 ? `p${Math.round(n * 100)}` : "";
}
