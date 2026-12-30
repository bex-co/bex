import { useCallback, useMemo, useRef, useState } from "react";
import { Link } from "@tanstack/react-router";
import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from "@/common/components/ui/card.tsx";
import { Tabs, TabsList, TabsTrigger } from "@/common/components/ui/tabs.tsx";
import { ChevronDown } from "lucide-react";
import { ClearFilters } from "@/common/components/clear-filters";
import { Button } from "@/common/components/ui/button";
import { instanceSlugId } from "@/common/lib/instance-slug";
import {
  DropdownMenu,
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuTrigger,
} from "@/common/components/ui/dropdown-menu";
import {
  SvgLineChart,
  EmptyChart,
  type LineSeriesInput,
} from "@/features/metrics/components/svg-line-chart";
import type { ChartInstanceActions } from "@/features/metrics/components/chart-instance-menu";
import { MetricSection } from "@/features/metrics/components/metric-section";
import {
  TOUCH_SEGMENTS_CLASS,
  seriesColor,
  seriesHue,
} from "@/features/metrics/components/chart-layout";
import {
  useMetrics,
  type UseMetricsOptions,
  type UseMetricsResult,
} from "@/features/metrics/hooks/use-metrics";
import { useMetricsFilterValues } from "@/features/metrics/hooks/use-metrics-filter-values";
import { useDatastoreMetrics } from "@/features/metrics/hooks/use-datastore-metrics";
import { useServiceInstances } from "@/features/services/hooks/use-service-instances";
import {
  serviceInstanceLogsHref,
  serviceInstanceShellHref,
} from "@/features/logs/lib/log-search";
import { useCopyToClipboard } from "@/common/hooks/use-copy-to-clipboard";
import { useTranslations } from "@/common/hooks/use-translations";
import { formatMetricValue } from "@/features/metrics/lib/format";
import { hasPoints, latestValue } from "@/features/metrics/lib/series";
import type { ChartEventMarker } from "@/features/metrics/lib/chart-events";
import {
  summarizeLimits,
  type LimitSummary,
} from "@/features/metrics/lib/limit-summary";
import type { AppAggregateMethod } from "@/features/metrics/lib/metrics-search";
import { utilizationEmptyReason } from "@/features/metrics/lib/utilization";
import { MANUAL_SCALING_ANCHOR } from "@/features/services/lib/compute-page";

interface ApplicationMetricsCardProps {
  /** The service id — names the metrics resource and the plan/scaling links. */
  resource: string;
  /** The page's resolved live window (route-owned, shared with the network card). */
  window: UseMetricsOptions;
  /** Service events in the window, marked on every chart (route-derived). */
  markers?: ChartEventMarker[];
  /** The service runs instances now: not suspended or asleep. */
  runsInstances: boolean;
  /** The service has a Scaling page, so Total Instances links to it. */
  scalable: boolean;
  /** The service's Shell can open (`Boolean(service.sshAddress)`), so Memory
   *  and CPU instance charts offer SSH into instance (w4/717). */
  shellEligible?: boolean;
  /**
   * The persistent disk's size in GB, null or omitted without a disk: a
   * service with one draws Disk Usage under Total Instances, as Render's
   * Application card does (w6/m870).
   */
  diskSizeGB?: number | null;
  /** Controlled Percentage/Total mode (URL `u`, w3/161); defaults to local state. */
  percentage?: boolean;
  onPercentageChange?: (percentage: boolean) => void;
  /** Controlled replica aggregation (URL `a`, w3/161); defaults to local state. */
  aggregateMethod?: AppAggregateMethod;
  onAggregateMethodChange?: (method: AppAggregateMethod) => void;
  /** Controlled instance filter (URL `i`, w3/161); defaults to local state. */
  selectedInstances?: string[];
  onSelectedInstancesChange?: (instances: string[]) => void;
}

/**
 * Render's "Application Metrics" card: Memory, CPU, Total Instances, and Disk
 * Usage for a service with a disk (w6/m870), as stepped history charts over
 * the selected range — one line per instance
 * (cAdvisor via Prometheus, or a single current point on the metrics-server
 * fallback; docs/ADR010-observability.md). The Percentage/Total tabs sit in
 * the card header (Render's placement, captured live 2026-07-17, w5/m42) —
 * they alter only this card, so their state lives here, not on the page.
 *
 * Percentage is a server-side read (bex-api `percentage`, w5/m90): each
 * replica normalized by its own trustworthy limit before any MIN/MAX/AVG
 * aggregation — never the old client-side division of every point by one
 * latest aggregate limit, which misreported mixed-limit replicas (0.4 of 0.5
 * read as 40%). Total renders the absolute usage series untouched. The
 * per-instance _limit series feed only the header label and the Total tab's
 * dashed reference line, so mixed limits read as "Limits vary" instead of
 * one max presented as universal.
 */

// Below `lg` (or on a coarse pointer), small inline text links take a 44px
// hit area around their drawn text, as segmented controls grow to 44px
// triggers (TOUCH_SEGMENTS_CLASS).
const TOUCH_LINK_CLASS =
  "max-lg:relative max-lg:after:absolute max-lg:after:-inset-x-1 max-lg:after:-inset-y-3.5 max-lg:after:content-['']";

export function ApplicationMetricsCard({
  resource,
  window,
  markers,
  runsInstances,
  scalable,
  shellEligible = false,
  diskSizeGB = null,
  percentage: percentageProp,
  onPercentageChange,
  aggregateMethod: aggregateMethodProp,
  onAggregateMethodChange,
  selectedInstances: selectedInstancesProp,
  onSelectedInstancesChange,
}: ApplicationMetricsCardProps) {
  const { t } = useTranslations();
  const [localPercentage, setLocalPercentage] = useState(true); // Render defaults to Percentage
  // Raw = per-instance series; MIN/MAX/AVG are backend replica aggregates (w5/m89).
  const [localAggregateMethod, setLocalAggregateMethod] =
    useState<AppAggregateMethod>("");
  const [localSelectedInstances, setLocalSelectedInstances] = useState<
    string[]
  >([]);

  const percentage = percentageProp ?? localPercentage;
  const setPercentage = onPercentageChange ?? setLocalPercentage;
  const aggregateMethod = aggregateMethodProp ?? localAggregateMethod;
  const setAggregateMethod = onAggregateMethodChange ?? setLocalAggregateMethod;
  const selectedInstances = selectedInstancesProp ?? localSelectedInstances;
  const setSelectedInstances =
    onSelectedInstancesChange ?? setLocalSelectedInstances;

  const liveInstances = useMetricsFilterValues(resource, "INSTANCE");
  // Running instances for SSH into instance (w4/717), sharing the Logs tab's
  // eligibility and running-instance rules (ServiceLogsPage, w3/m528).
  const { instances: runningInstances } = useServiceInstances(resource, {
    skip: !shellEligible,
  });
  const runningIds = runningInstances.map((instance) => instance.id).join(" ");
  const { copy: copyInstanceId } = useCopyToClipboard({
    successText: t("metrics.instanceIdCopied"),
    errorText: t("metrics.instanceIdCopyFailed"),
  });
  const resourceOpts: UseMetricsOptions = {
    ...window,
    ...(selectedInstances.length > 0 ? { instances: selectedInstances } : {}),
    ...(aggregateMethod ? { aggregateMethod } : {}),
  };
  // Server-side per-instance percentages (w5/m90) — only fetched while the
  // Percentage tab is active so Total mode does not double the fan-out.
  const cpuPercentage = useMetrics(resource, "cpu", {
    ...resourceOpts,
    percentage: true,
    skip: !percentage,
  });
  const memoryPercentage = useMetrics(resource, "memory", {
    ...resourceOpts,
    percentage: true,
    skip: !percentage,
  });
  // The Percentage tab draws from the percentage reads, so the absolute CPU
  // and memory reads leave once both have answered, the first time only
  // (w22/132). Sent with them, the absolute answers' 30 KB of the burst's
  // 54 KB held the percentage answers about 0.15 s longer from a far browser.
  const percentagesPending =
    percentage && (cpuPercentage.loading || memoryPercentage.loading);
  const [absoluteHeld, setAbsoluteHeld] = useState(percentagesPending);
  if (absoluteHeld && !percentagesPending) setAbsoluteHeld(false);
  // Unfiltered CPU series seeds historical instance choices (terminated pods
  // still in the window). When there is no INSTANCE selection and no aggregate,
  // this is the same query as cpuAbsolute — share it so we don't double-POST
  // the identical Metrics(CPU) document (w4/m100 t002).
  const shareInventoryWithAbsolute =
    selectedInstances.length === 0 && !aggregateMethod;
  const inventory = useMetrics(resource, "cpu", {
    ...window,
    skip: shareInventoryWithAbsolute || absoluteHeld,
  });
  // Absolute usage (Total tab; also the "is there anything to percentize?"
  // witness for the percentage-unavailable state).
  const cpuAbsolute = useMetrics(resource, "cpu", {
    ...resourceOpts,
    skip: absoluteHeld,
  });
  const memoryAbsolute = useMetrics(resource, "memory", {
    ...resourceOpts,
    skip: absoluteHeld,
  });
  // Per-instance limits for truthful headers (w5/m90): no aggregate collapse,
  // so a uniform limit still reads as one value while mixed limits read as
  // "Limits vary". Scoped to the selection, like the usage queries.
  const limitOpts: UseMetricsOptions = {
    ...window,
    ...(selectedInstances.length > 0 ? { instances: selectedInstances } : {}),
  };
  const cpuLimit = useMetrics(resource, "cpu_limit", limitOpts);
  const memoryLimit = useMetrics(resource, "memory_limit", limitOpts);
  // Autoscale target (w3/m10, w1/m20's config): a single current-value point,
  // omitted server-side when autoscaling is disabled — latestValue then
  // naturally resolves to null and the target line/label just don't render.
  const cpuTarget = useMetrics(resource, "cpu_target", window);
  const memoryTarget = useMetrics(resource, "memory_target", window);
  const instances = useMetrics(resource, "instance_count", window);

  // Live discovery ∪ labels already in the window (terminated replicas) ∪
  // retained selections. Retained ids stay offered even when they leave the
  // window or discovery gaps — the selection is explicit state, never pruned
  // into all-instances mode (w5/m91). An empty/error discovery read therefore
  // never removes the active INSTANCE filter.
  const inventoryRead = shareInventoryWithAbsolute ? cpuAbsolute : inventory;
  const inventorySeries = inventoryRead.series;
  // A held inventory read is one still to come.
  const inventoryLoading = absoluteHeld || inventoryRead.loading;
  const availableInstances = useMemo(() => {
    const fromSeries = new Set<string>();
    for (const s of inventorySeries) {
      const id = s.labels["INSTANCE"];
      if (id) fromSeries.add(id);
    }
    return new Set([...liveInstances, ...fromSeries]);
  }, [liveInstances, inventorySeries]);
  const instancesRef = useRef<HTMLButtonElement>(null);
  const instanceChoices = useMemo(
    () =>
      Array.from(new Set([...availableInstances, ...selectedInstances])).sort(),
    [availableInstances, selectedInstances],
  );
  // Retained but currently unavailable: selected yet in neither live discovery
  // nor the window's series (expired historical choice, refresh gap). Rendered
  // with an explicit suffix and a recovery note — never silently dropped.
  const unavailableInstances = useMemo(
    () => selectedInstances.filter((id) => !availableInstances.has(id)),
    [selectedInstances, availableInstances],
  );
  const hasSelection = selectedInstances.length > 0;
  const canFilterInstance = instanceChoices.length > 1 || hasSelection;

  const toggleChartInstance = useCallback(
    (instanceId: string) => {
      setSelectedInstances(
        selectedInstances.includes(instanceId)
          ? selectedInstances.filter((id) => id !== instanceId)
          : [...selectedInstances, instanceId],
      );
    },
    [selectedInstances, setSelectedInstances],
  );

  // Per-instance chart action menu on Memory and CPU (w4/717, matching
  // Render's `metrics-*.js` `actionsData` on Memory and CPU only).
  const instanceActions = useMemo<ChartInstanceActions>(() => {
    const runningSet = new Set(runningIds ? runningIds.split(" ") : []);
    return {
      shell: shellEligible
        ? (instanceId) => ({
            href: serviceInstanceShellHref(resource, instanceId, runningSet),
          })
        : undefined,
      logsHref: (instanceId) => serviceInstanceLogsHref(resource, instanceId),
      isFiltered: (instanceId) => selectedInstances.includes(instanceId),
      onToggleFilter: canFilterInstance ? toggleChartInstance : undefined,
      onCopyId: (instanceId) => void copyInstanceId(instanceId),
      formatLabel: instanceSlugId,
    };
  }, [
    canFilterInstance,
    copyInstanceId,
    resource,
    runningIds,
    selectedInstances,
    shellEligible,
    toggleChartInstance,
  ]);

  // Resource-navigation reset lives with the owner: the route renders this
  // card with key={resource}, so a selection names instances of one service
  // and never crosses into another service's queries (w5/m91). Window
  // changes, polling ticks, and discovery gaps intentionally keep it.

  const instancesSeries = useMemo<LineSeriesInput[]>(
    () => [
      { points: instances.series[0]?.points ?? [], color: "var(--chart-3)" },
    ],
    [instances.series],
  );

  return (
    <Card>
      <CardHeader className="flex-row flex-wrap items-center justify-between gap-3">
        <CardTitle>{t("metrics.applicationTitle")}</CardTitle>
        <div className="flex flex-wrap items-center gap-2">
          {instanceChoices.length > 0 ? (
            <span className="flex items-center gap-2">
              {/* A select-shaped trigger over a checkbox menu: a native
                  multi-select squeezed to one row read as a broken box,
                  its one option pinned to the top edge. */}
              <DropdownMenu>
                <DropdownMenuTrigger asChild>
                  <Button
                    ref={instancesRef}
                    variant="outline"
                    size="sm"
                    className="h-9 max-w-[16rem] min-w-[9rem] justify-between gap-2 font-normal"
                  >
                    <span className="text-muted-foreground">
                      {t("metrics.instanceFilter")}
                    </span>
                    <span className="min-w-0 truncate">
                      {hasSelection
                        ? selectedInstances.map(instanceSlugId).join(", ")
                        : t("metrics.instanceFilterAll")}
                    </span>
                    <ChevronDown className="opacity-50" />
                  </Button>
                </DropdownMenuTrigger>
                <DropdownMenuContent
                  align="start"
                  className="max-h-72 overflow-y-auto"
                >
                  {instanceChoices.map((id) => (
                    <DropdownMenuCheckboxItem
                      key={id}
                      checked={selectedInstances.includes(id)}
                      // A multi-select: the menu stays open between picks.
                      onSelect={(event) => event.preventDefault()}
                      onCheckedChange={(checked) =>
                        setSelectedInstances(
                          checked
                            ? [...selectedInstances, id]
                            : selectedInstances.filter((x) => x !== id),
                        )
                      }
                    >
                      {instanceSlugId(id)}
                      {!availableInstances.has(id)
                        ? t("metrics.instanceUnavailableSuffix")
                        : ""}
                    </DropdownMenuCheckboxItem>
                  ))}
                </DropdownMenuContent>
              </DropdownMenu>
              {hasSelection ? (
                <ClearFilters
                  variant="link"
                  className="h-9 px-2 text-xs font-normal text-muted-foreground underline underline-offset-2 hover:text-foreground"
                  first={() => instancesRef.current}
                  onClear={() => setSelectedInstances([])}
                >
                  {t("metrics.instanceShowAll")}
                </ClearFilters>
              ) : null}
            </span>
          ) : runsInstances && inventoryLoading ? (
            // The instance filter's box while its choices load: on a narrow
            // header it wraps onto its own row, which must not appear late
            // and push every chart down (w4/446).
            <span
              data-instance-filter-slot
              aria-hidden="true"
              className="invisible h-9 min-w-[9rem] rounded-md border max-lg:h-11 pointer-coarse:h-11"
            />
          ) : null}
          <Tabs
            value={aggregateMethod || "raw"}
            onValueChange={(v) =>
              setAggregateMethod(
                v === "raw" ? "" : (v as "MIN" | "MAX" | "AVG"),
              )
            }
          >
            <TabsList
              aria-label={t("metrics.aggregateFilter")}
              className={TOUCH_SEGMENTS_CLASS}
            >
              {/* These tabs and the next switch what the charts draw and
                  own no panel (an aria-controls to a missing id is invalid
                  ARIA). */}
              <TabsTrigger value="raw" aria-controls={undefined}>
                {t("metrics.aggregateRaw")}
              </TabsTrigger>
              <TabsTrigger value="MIN" aria-controls={undefined}>
                {t("metrics.aggregateMin")}
              </TabsTrigger>
              <TabsTrigger value="MAX" aria-controls={undefined}>
                {t("metrics.aggregateMax")}
              </TabsTrigger>
              <TabsTrigger value="AVG" aria-controls={undefined}>
                {t("metrics.aggregateAvg")}
              </TabsTrigger>
            </TabsList>
          </Tabs>
          <Tabs
            value={percentage ? "percentage" : "total"}
            onValueChange={(v) => setPercentage(v === "percentage")}
          >
            <TabsList className={TOUCH_SEGMENTS_CLASS}>
              <TabsTrigger value="percentage" aria-controls={undefined}>
                {t("metrics.filterPercentage")}
              </TabsTrigger>
              <TabsTrigger value="total" aria-controls={undefined}>
                {t("metrics.filterTotal")}
              </TabsTrigger>
            </TabsList>
          </Tabs>
        </div>
      </CardHeader>
      <CardContent className="space-y-6">
        {!inventoryLoading && unavailableInstances.length > 0 ? (
          <p className="text-xs text-muted-foreground">
            {t("metrics.instancesUnavailable", {
              count: unavailableInstances.length,
            })}
          </p>
        ) : null}
        <ResourceSection
          title={t("metrics.memory")}
          serviceId={resource}
          result={percentage ? memoryPercentage : memoryAbsolute}
          absolute={memoryAbsolute}
          limit={summarizeLimits(memoryLimit.series)}
          limitUnit="bytes"
          target={latestValue(memoryTarget.series)}
          percentage={percentage}
          runsInstances={runsInstances}
          markers={markers}
          hasSelection={hasSelection}
          instanceActions={instanceActions}
        />
        <ResourceSection
          title={t("metrics.cpu")}
          serviceId={resource}
          result={percentage ? cpuPercentage : cpuAbsolute}
          absolute={cpuAbsolute}
          limit={summarizeLimits(cpuLimit.series)}
          limitUnit="cpu"
          target={latestValue(cpuTarget.series)}
          percentage={percentage}
          runsInstances={runsInstances}
          markers={markers}
          hasSelection={hasSelection}
          instanceActions={instanceActions}
        />
        <MetricSection
          eventLane
          title={t("metrics.totalInstances")}
          result={instances}
          headerExtra={
            <div className="flex items-baseline gap-2">
              {scalable ? (
                <Link
                  to="/services/$serviceId/compute"
                  params={{ serviceId: resource }}
                  hash={MANUAL_SCALING_ANCHOR}
                  className={`text-xs text-muted-foreground underline underline-offset-2 hover:text-foreground ${TOUCH_LINK_CLASS}`}
                >
                  {t("metrics.manageScaling")}
                </Link>
              ) : null}
              <LatestValue
                result={instances}
                unit="count"
                value={latestValue(instances.series)}
              />
            </div>
          }
        >
          <SvgLineChart
            unit="count"
            series={instancesSeries}
            markers={markers}
            markersServiceId={resource}
          />
        </MetricSection>
        {diskSizeGB != null ? (
          <DiskUsageSection
            serviceId={resource}
            sizeGB={diskSizeGB}
            window={window}
            markers={markers}
          />
        ) : null}
      </CardContent>
    </Card>
  );
}

interface ResourceSectionProps {
  title: string;
  /** Names the header's `Limit` link target (the service's Compute page). */
  serviceId: string;
  /** The series to chart: server percentages in Percentage mode, absolutes in Total. */
  result: UseMetricsResult;
  /** The absolute usage read for the same selection — the witness that tells
   *  "no trustworthy limit" apart from "no usage samples". */
  absolute: UseMetricsResult;
  /** The App's limit across the selected replicas — null when none is configured. */
  limit: LimitSummary;
  limitUnit: string;
  /**
   * The App's configured autoscale-target utilization (0..100), null when
   * autoscaling is disabled/unconfigured (w3/m10, w1/m20). Only meaningful in
   * percentage mode — both target and the %-of-limit chart share the same
   * 0..100 scale, so it overlays as the dashed reference line there (the
   * limit line takes that slot in absolute mode instead).
   */
  target?: number | null;
  percentage: boolean;
  /** The service runs instances now, so an empty limit read means no limit. */
  runsInstances: boolean;
  markers?: ChartEventMarker[];
  /**
   * True when an explicit INSTANCE filter is active. An empty result then says
   * so (localized, w5/m91) instead of the generic unfiltered empty state, and
   * stays distinct from query errors (handled by MetricSection).
   */
  hasSelection?: boolean;
  /** Per-instance actions for Memory/CPU series (w4/717). */
  instanceActions?: ChartInstanceActions;
}

/**
 * One usage chart (memory or cpu): per-instance lines, latest value + limit
 * in the header. In Percentage mode the series arrive already normalized by
 * bex-api (each replica against its own trustworthy limit); samples without
 * a trustworthy denominator are omitted server-side, so an empty percentage
 * chart over non-empty usage honestly says percentages are unavailable
 * instead of faking a flat line. Mixed per-replica limits read as
 * "Limits vary", never as one max presented as universal.
 */
function ResourceSection({
  title,
  serviceId,
  result,
  absolute,
  limit,
  limitUnit,
  target,
  percentage,
  runsInstances,
  markers,
  hasSelection,
  instanceActions,
}: ResourceSectionProps) {
  const { t } = useTranslations();

  const hasTarget = target != null;
  // Percentage mode only: an empty chart says why (utilizationEmptyReason).
  // With no usage either, the chart's own empty and error states answer.
  const emptyReason = percentage
    ? utilizationEmptyReason({
        percentage: hasPoints(result.series),
        usage: hasPoints(absolute.series),
        limit,
        runsInstances,
      })
    : null;
  const emptyMessage =
    emptyReason === "no-limit"
      ? t("metrics.noLimitConfigured")
      : emptyReason === "percentage-unavailable"
        ? t("metrics.percentageUnavailable")
        : null;
  const unit = percentage
    ? "percentage"
    : (result.series[0]?.unit ?? limitUnit);

  const series = useMemo(() => instanceLines(result.series), [result.series]);

  const usageValue = soleLatestValue(series);

  // The Total tab's dashed reference line is only truthful for a uniform
  // limit; mixed limits have no one applicable value, so the line is omitted
  // and the header says so.
  const referenceValue = percentage
    ? hasTarget
      ? target
      : undefined
    : limit.kind === "single"
      ? limit.value
      : undefined;

  return (
    <MetricSection
      eventLane
      title={title}
      result={
        percentage && absolute.loading ? { ...result, loading: true } : result
      }
      headerExtra={
        <div className="flex items-baseline gap-2">
          <span className="text-xs text-muted-foreground">
            {/* Render links "Limit" to the page that sets the plan (the
                Compute page) — with no limit set, the link still leads where
                one is configured (w5/m42). */}
            <Link
              to="/services/$serviceId/compute"
              params={{ serviceId }}
              className={`underline underline-offset-2 hover:text-foreground ${TOUCH_LINK_CLASS}`}
            >
              {t("metrics.limitLink")}
            </Link>
            {limit.kind === "single" && (
              <> {formatMetricValue(limitUnit, limit.value, t)}</>
            )}
            {limit.kind === "vary" && <> {t("metrics.limitsVary")}</>}
          </span>
          {percentage && hasTarget && (
            <span className="text-xs text-muted-foreground">
              {t("metrics.targetLabel", {
                value: formatMetricValue("percentage", target, t),
              })}
            </span>
          )}
          {emptyMessage === null && (
            <LatestValue result={result} unit={unit} value={usageValue} />
          )}
        </div>
      }
    >
      {emptyMessage !== null ? (
        <EmptyChart message={emptyMessage} />
      ) : hasSelection &&
        !hasPoints(series) &&
        !result.loading &&
        !result.error &&
        !result.unavailable &&
        !result.storeUnavailable ? (
        <EmptyChart message={t("metrics.noDataForSelection")} />
      ) : (
        // No legend: Render's line charts name an instance in the tooltip,
        // and the chart itself opens its actions on a click, a tap or Enter
        // (w2/089).
        <SvgLineChart
          unit={unit}
          series={series}
          referenceValue={referenceValue}
          markers={markers}
          markersServiceId={serviceId}
          instanceActions={instanceActions}
        />
      )}
    </MetricSection>
  );
}

/**
 * Render's Disk Usage chart for a service with a persistent disk (w6/m870):
 * the Disk tab's read of the same disk (ADR082 D6), its capacity the
 * reference line, and "Limit" beside the title linking to the Disk tab, with
 * the disk's size, as Render's links it to the service's Disks page.
 */
function DiskUsageSection({
  serviceId,
  sizeGB,
  window,
  markers,
}: {
  serviceId: string;
  sizeGB: number;
  window: UseMetricsOptions;
  markers?: ChartEventMarker[];
}) {
  const { t } = useTranslations();
  const disk = useDatastoreMetrics("service", serviceId, "disk", window);
  const capacity = useDatastoreMetrics(
    "service",
    serviceId,
    "disk_capacity",
    window,
  );
  const series = useMemo(() => instanceLines(disk.series), [disk.series]);
  return (
    <MetricSection
      eventLane
      title={t("metrics.diskUsageTitle")}
      result={disk}
      headerExtra={
        <div className="flex items-baseline gap-2">
          <span className="text-xs text-muted-foreground">
            <Link
              to="/services/$serviceId/disk"
              params={{ serviceId }}
              className={`underline underline-offset-2 hover:text-foreground ${TOUCH_LINK_CLASS}`}
            >
              {t("metrics.limitLink")}
            </Link>{" "}
            {sizeGB} GB
          </span>
          <LatestValue
            result={disk}
            unit="bytes"
            value={soleLatestValue(series)}
          />
        </div>
      }
    >
      <SvgLineChart
        unit={disk.series[0]?.unit ?? "bytes"}
        series={series}
        referenceValue={latestValue(capacity.series) ?? undefined}
        markers={markers}
        markersServiceId={serviceId}
      />
    </MetricSection>
  );
}

/**
 * One line per series, named by its instance. An instance's line takes the hue
 * its id picks, so it keeps it on every chart (w2/089, Render's `cn`); an
 * aggregate has no instance to key by.
 */
function instanceLines(series: UseMetricsResult["series"]): LineSeriesInput[] {
  return series.map((s, i) => {
    const instance = s.labels["INSTANCE"];
    return {
      points: s.points,
      color: instance === undefined ? seriesColor(i) : seriesHue(instance),
      label: instance,
    };
  });
}

/**
 * The header's latest value. Raw lines from several instances have no one
 * "latest" value — the first series is often a retired instance (w4/258) — so
 * it is read only when exactly one series has points: one instance, or an
 * aggregate.
 */
function soleLatestValue(series: LineSeriesInput[]): number | null {
  const withPoints = series.filter((s) => s.points.length > 0);
  return withPoints.length === 1 ? latestValue(withPoints) : null;
}

/** The latest observed value beside a section title ("…" while first loading). */
function LatestValue({
  result,
  unit,
  value,
}: {
  result: UseMetricsResult;
  unit: string;
  value: number | null;
}) {
  const { t } = useTranslations();
  const text =
    result.loading && result.series.length === 0
      ? "…"
      : value != null
        ? formatMetricValue(unit, value, t)
        : null;
  if (text == null) return null;
  return (
    <span className="text-sm font-semibold tabular-nums text-foreground">
      {text}
    </span>
  );
}
