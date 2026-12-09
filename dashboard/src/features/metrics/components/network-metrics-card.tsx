import { useMemo, useState } from "react";
import { AlertTriangle, X } from "lucide-react";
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
import { Input } from "@/common/components/ui/input.tsx";
import { Skeleton } from "@/common/components/ui/skeleton";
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
import { seriesColor } from "@/features/metrics/components/chart-layout";
import {
  useMetrics,
  type UseMetricsOptions,
} from "@/features/metrics/hooks/use-metrics";
import { useMetricsFilterValues } from "@/features/metrics/hooks/use-metrics-filter-values";
import { useMonthToDateBandwidth } from "@/features/metrics/hooks/use-month-to-date-bandwidth";
import { useTranslations } from "@/common/hooks/use-translations";
import { useWorkspace } from "@/features/workspaces/context";
import { proFeaturesPlan } from "@/features/workspaces/types";
import { formatMegabytes } from "@/features/metrics/lib/format";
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
  /** Controlled Status Code filter (URL `s`, w3/161); defaults to local state. */
  statusCode?: string;
  onStatusCodeChange?: (statusCode: string) => void;
  /** Controlled Host filter (URL `h`, w3/161); defaults to local state. */
  host?: string;
  onHostChange?: (host: string) => void;
  /** Controlled Path filter (URL `p`, w3/161); defaults to local state. */
  path?: string;
  onPathChange?: (path: string) => void;
}

const GROUP_BY_ALL = "all";

// Render's Percentile options on Response Times (captured live 2026-07-17,
// w5/m42), plus its "All" overlay (w5/m56): bex-api now serves multi-quantile
// reads, so "All" fetches p50/p90/p99 in one query and overlays them. p50/p90/
// p99 are quantile notation, not English words — no translation needed.
const PERCENTILES = [
  { value: "0.5", label: "p50" },
  { value: "0.75", label: "p75" },
  { value: "0.9", label: "p90" },
  { value: "0.99", label: "p99" },
];
const DEFAULT_QUANTILE = 0.9; // Render defaults to p90
// The percentile "All" overlay reads these three at once (Render's p50/p90/p99).
const PERCENTILE_ALL = "all";
const ALL_QUANTILES = [0.5, 0.9, 0.99];

// Render's Status Code dropdown offers the class presets plus the codes the
// App has actually returned (discovered via metricsFilters). "all" is the
// no-filter sentinel — Radix Select can't represent an empty-string value.
const STATUS_CODE_ALL = "all";
const STATUS_CODE_CLASSES = ["2xx", "4xx", "5xx"];

// Render's Host filter (w5/m58). Discovered from the App's request-log hosts via
// the logs label-values read — the same source the Logs tab uses — so it lists
// only hosts the App actually serves. "all" is the no-filter sentinel. Path has
// no dropdown: `path` is a high-cardinality line field, not a discoverable
// label, so (like the Logs tab) it is a free-text filter, not a fabricated list.
const HOST_ALL = "all";

// bex-api refuses a bandwidth step below one minute (lego/backend metrics
// minBandwidthStep).
const MIN_BANDWIDTH_RESOLUTION_SECONDS = 60;

/**
 * Render's "Network Metrics" card: Total Requests, Response Times, Outbound
 * Bandwidth — Prometheus-backed time-series honoring the range/resolution.
 * The Status Code, Host, and Path filters sit in the card header and the
 * Percentile picker on the Response Times section (Render's placement, captured
 * live 2026-07-17, w5/m42; Host/Path added w5/m58) — all alter only this card,
 * so their state lives here. Status Code / Host / Path apply to requests +
 * latency; bandwidth is deliberately left unfiltered because its composed HTTP,
 * WebSocket, and direct-public sources share no such label. Host/Path are served
 * from the request-log store (Loki) — the only backend with a per-request
 * host/path axis; with no store wired those two sections show an explicit
 * "needs the log store" state (via MetricSection), never a silent unfiltered
 * chart.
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
  statusCode: statusCodeProp,
  onStatusCodeChange,
  host: hostProp,
  onHostChange,
  path: pathProp,
  onPathChange,
}: NetworkMetricsCardProps) {
  const { t } = useTranslations();
  // Render puts Group by on the Total Requests chart itself (not the page
  // toolbar), so its state lives here with the chart (or synced to URL `r`).
  const [localGroupBy, setLocalGroupBy] =
    useState<MetricsRequestGroupBy>(undefined);
  const groupBy = onGroupByChange
    ? groupByProp
    : (groupByProp ?? localGroupBy);
  const setGroupBy = onGroupByChange ?? setLocalGroupBy;
  // Percentile pick as a string so the "All" overlay sentinel shares the state.
  const [localPercentile, setLocalPercentile] = useState<string>(
    String(DEFAULT_QUANTILE),
  );
  const percentile = percentileProp ?? localPercentile;
  const setPercentile = onPercentileChange ?? setLocalPercentile;
  const isAllPercentiles = percentile === PERCENTILE_ALL;
  const [localStatusCode, setLocalStatusCode] = useState(""); // "" = all
  const statusCode = statusCodeProp ?? localStatusCode;
  const setStatusCode = onStatusCodeChange ?? setLocalStatusCode;
  // This card is mounted for every App, so it owns refreshing the shared
  // discovery query (w4/m224); the Application card observes it.
  const discoveredStatusCodes = useMetricsFilterValues(
    resource,
    "STATUS_CODE",
    {
      poll: true,
    },
  );
  // Host: a dropdown discovered from the App's request-log hosts. Path: free
  // text (not discoverable) committed on Enter/blur, cleared with the × button.
  const [localHost, setLocalHost] = useState(""); // "" = all
  const host = hostProp ?? localHost;
  const setHost = onHostChange ?? setLocalHost;
  const discoveredHosts = useLogLabelValues(resource, "host", {
    skip: !servesRequests,
  });
  const [localPath, setLocalPath] = useState(""); // committed value driving the query
  const path = pathProp ?? localPath;
  const setPath = onPathChange ?? setLocalPath;
  const [pathInput, setPathInput] = useState(path);
  const [syncedPath, setSyncedPath] = useState(path);
  if (syncedPath !== path) {
    setSyncedPath(path);
    setPathInput(path);
  }
  const commitPath = (raw: string) => {
    const trimmed = raw.trim();
    if (trimmed !== path) setPath(trimmed);
  };
  const queryOpts = {
    ...window,
    statusCode: statusCode || undefined,
    host: host || undefined,
    path: path || undefined,
  };
  const requests = useMetrics(resource, "http_requests", {
    ...queryOpts,
    groupBy,
    skip: !servesRequests,
  });
  // Hobby has no latency metrics (Render: Pro and higher): one read shows the
  // plan notice, and polling it again would only repeat the refusal.
  const { currentWorkspace } = useWorkspace();
  const latency = useMetrics(resource, "http_latency", {
    ...queryOpts,
    skip: !servesRequests,
    ...(proFeaturesPlan(currentWorkspace?.plan) ? {} : { pollIntervalMs: 0 }),
    ...(isAllPercentiles
      ? { quantiles: ALL_QUANTILES }
      : { quantile: Number(percentile) }),
  });
  // A bandwidth bucket finer than the API's 60s minimum would fall between
  // 15s counter scrapes and read as zero (w4/241), so only this call is
  // coarsened; start/end and the other charts keep the window's resolution.
  const bandwidth = useMetrics(resource, "bandwidth", {
    ...window,
    resolutionSeconds: Math.max(
      MIN_BANDWIDTH_RESOLUTION_SECONDS,
      window.resolutionSeconds ?? MIN_BANDWIDTH_RESOLUTION_SECONDS,
    ),
  });
  const monthToDate = useMonthToDateBandwidth(resource);

  // An exact code or host stays selectable while chosen (including from a
  // deep link before discovery loads), even when a later discovery answer
  // omits it, so a refresh never silently changes the request filter.
  const statusCodeOptions = [
    ...STATUS_CODE_CLASSES,
    ...[...new Set([...discoveredStatusCodes, statusCode])]
      .filter((c) => c !== "" && !STATUS_CODE_CLASSES.includes(c))
      .sort(),
  ];
  const hostOptions = [...new Set([...discoveredHosts, host])]
    .filter((h) => h !== "")
    .sort();

  const requestSeries = useMemo<BarSeriesInput[]>(
    () =>
      requests.series.map((s, i) => ({
        points: s.points,
        color: seriesColor(i, 3), // this chart's base hue is chart-4
        label: groupBy ? groupLabel(s.labels) : undefined,
      })),
    [requests.series, groupBy],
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
    // "All": one line per quantile, named by its `quantile` label (p50/p90/p99).
    if (isAllPercentiles) {
      return latency.series.map((s, i) => ({
        points: s.points,
        color: seriesColor(i),
        label: percentileLabel(s.labels["quantile"]),
      }));
    }
    return [
      { points: latency.series[0]?.points ?? [], color: "var(--chart-5)" },
    ];
  }, [latency.series, isAllPercentiles]);
  const bandwidthSeries = useMemo<LineSeriesInput[]>(
    () => [
      { points: bandwidth.series[0]?.points ?? [], color: "var(--chart-1)" },
    ],
    [bandwidth.series],
  );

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
          // One left-aligned row from the card's content edge; on a phone the
          // two selects share a line and the path field takes the next.
          <div className="flex flex-wrap items-center gap-2">
            <Select
              value={statusCode === "" ? STATUS_CODE_ALL : statusCode}
              onValueChange={(v) =>
                setStatusCode(v === STATUS_CODE_ALL ? "" : v)
              }
            >
              <SelectTrigger
                size="sm"
                className="min-w-36 max-sm:min-w-0 max-sm:flex-1 max-[24rem]:basis-full"
                aria-label={t("metrics.statusCode")}
              >
                <span className="text-muted-foreground">
                  {t("metrics.statusCode")}
                </span>
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value={STATUS_CODE_ALL}>
                  {t("metrics.statusCodeAll")}
                </SelectItem>
                {statusCodeOptions.map((code) => (
                  <SelectItem key={code} value={code}>
                    {code}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
            <Select
              value={host === "" ? HOST_ALL : host}
              onValueChange={(v) => setHost(v === HOST_ALL ? "" : v)}
            >
              <SelectTrigger
                size="sm"
                className="min-w-36 max-w-72 max-sm:min-w-0 max-sm:flex-1 max-[24rem]:basis-full"
                aria-label={t("metrics.host")}
                title={host || undefined}
              >
                <span className="text-muted-foreground">
                  {t("metrics.host")}
                </span>
                {/* The select value is a flex box, whose bare text never takes
                    an ellipsis, so a long host needs its own truncating span. */}
                <SelectValue>
                  {host === "" ? (
                    t("metrics.hostAll")
                  ) : (
                    <span className="truncate">{host}</span>
                  )}
                </SelectValue>
              </SelectTrigger>
              <SelectContent>
                <SelectItem value={HOST_ALL}>{t("metrics.hostAll")}</SelectItem>
                {hostOptions.map((h) => (
                  <SelectItem key={h} value={h}>
                    {h}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
            <div className="relative max-sm:basis-full">
              <Input
                value={pathInput}
                onChange={(e) => setPathInput(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === "Enter") commitPath(pathInput);
                }}
                onBlur={() => commitPath(pathInput)}
                placeholder={t("metrics.pathPlaceholder")}
                aria-label={t("metrics.path")}
                className="h-8 w-40 pr-7 max-sm:w-full"
              />
              {path !== "" && (
                <button
                  type="button"
                  onClick={() => {
                    setPath("");
                    setPathInput("");
                  }}
                  aria-label={t("metrics.pathClear")}
                  className="absolute inset-y-0 right-1 flex items-center text-muted-foreground hover:text-foreground"
                >
                  <X className="h-3.5 w-3.5" />
                </button>
              )}
            </div>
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
                    onValueChange={(v) =>
                      setGroupBy(
                        v === GROUP_BY_ALL
                          ? undefined
                          : (v as MetricsRequestGroupBy),
                      )
                    }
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
                      <SelectItem value="host">
                        {t("metrics.groupByHost")}
                      </SelectItem>
                    </SelectContent>
                  </Select>
                </div>
              }
            >
              <SvgBarChart
                unit={requests.series[0]?.unit ?? "count"}
                series={requestSeries}
                markers={markers}
                markersServiceId={resource}
              />
              <ChartLegend entries={requestSeries} />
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
        <MetricSection
          eventLane
          title={t("metrics.outboundBandwidth")}
          result={bandwidth}
          // A real query error is not "No data in range" — the w1/m50 masking
          // fix, now folded into MetricSection's shared error branch (w9/m86)
          // with bandwidth's own message.
          errorMessage={t("metrics.bandwidthError")}
          headerExtra={
            bandwidth.degradedSources.length > 0 ? (
              <BandwidthDegradedBadge sources={bandwidth.degradedSources} />
            ) : undefined
          }
        >
          <SvgLineChart
            // unit remains "bytes": each point is bytes in that step bucket
            // (increase), not B/s — same unit as "used this month" (w4/m108).
            unit={bandwidth.series[0]?.unit ?? "bytes"}
            series={bandwidthSeries}
            markers={markers}
            markersServiceId={resource}
          />
        </MetricSection>
        {/*
          Month-to-date figure (w4/090): three states, never conflated —
          known value (incl. 0), explicit error when the query failed with no
          value, and a placeholder line while the first result is still
          settling. The chart half above already uses MetricSection's shared
          error branch (w9/m86); this text figure was the one remaining
          nullity-only gate. The placeholder keeps the line's height, as the
          route's frame does, so the Free card under a Free service's Network
          card stays put when the figure lands (w4/m728).
        */}
        {monthToDate.egressBandwidthMB != null ? (
          <p
            className="text-sm text-muted-foreground"
            title={
              monthToDate.degradedSources.length > 0
                ? t("metrics.bandwidthDegradedDetail", {
                    sources: monthToDate.degradedSources.join(", "),
                  })
                : undefined
            }
          >
            {t("metrics.monthToDateBandwidth", {
              amount: formatMegabytes(monthToDate.egressBandwidthMB),
            })}
            {monthToDate.degradedSources.length > 0 ? " *" : null}
          </p>
        ) : monthToDate.error && !monthToDate.loading ? (
          <p className="text-destructive text-sm" role="alert">
            {t("metrics.monthToDateBandwidthError")}
          </p>
        ) : monthToDate.loading ? (
          <Skeleton className="h-5 w-48" />
        ) : null}
      </CardContent>
    </Card>
  );
}

/**
 * The grouped series' display name: its status code, method or host label,
 * which GraphQL names as Render's GraphQL does (w3/080, w3/087).
 */
function groupLabel(labels: Record<string, string>): string {
  return labels["STATUS_CODE"] ?? labels["METHOD"] ?? labels["HOST"] ?? "";
}

/** "0.9" → "p90": an overlaid latency line's name (percentile "All"). */
function percentileLabel(quantile: string | undefined): string {
  const n = Number(quantile);
  return n > 0 ? `p${Math.round(n * 100)}` : "";
}

/**
 * The bandwidth degradation annotation (w1/m50): an egress source's health
 * product failed inside the window, so the chart still renders but may
 * undercount around the gap. Named sources come from bex-api's
 * degraded_sources label (raw tokens: http/websocket/direct).
 */
function BandwidthDegradedBadge({ sources }: { sources: string[] }) {
  const { t } = useTranslations();
  return (
    <span
      className="text-muted-foreground flex items-center gap-1 text-xs"
      title={t("metrics.bandwidthDegradedDetail", {
        sources: sources.join(", "),
      })}
    >
      <AlertTriangle className="h-3.5 w-3.5 text-amber-500" />
      {t("metrics.bandwidthDegraded")}
    </span>
  );
}
