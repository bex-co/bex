import { Fragment, useMemo, useState, type ReactNode } from "react";
import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from "@/common/components/ui/card";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/common/components/ui/select";
import { Skeleton } from "@/common/components/ui/skeleton";
import { EmptyState } from "@/common/components/empty-state";
import { useTranslations } from "@/common/hooks/use-translations";
import { graphQLErrorExtensions } from "@/common/lib/graphql-error";
import { useWorkspace } from "@/features/workspaces/context";
import { proFeaturesPlan } from "@/features/workspaces/types";
import {
  SERVICE_TYPE_LABEL,
  deriveServiceType,
} from "@/features/services/lib/service-type";
import { MetricSection } from "@/features/metrics/components/metric-section";
import { MetricUnavailable } from "@/features/metrics/components/metric-unavailable";
import { RangeSelect } from "@/features/metrics/components/range-select";
import { SvgBarChart } from "@/features/metrics/components/svg-bar-chart";
import {
  ChartLegend,
  SvgLineChart,
} from "@/features/metrics/components/svg-line-chart";
import { CHART_FRAME_STYLE } from "@/features/metrics/components/chart-layout";
import { useLiveRange } from "@/features/metrics/hooks/use-live-range";
import { useMetricsRetentionBound } from "@/features/metrics/hooks/use-metrics-retention";
import type { UseMetricsResult } from "@/features/metrics/hooks/use-metrics";
import { useProjectChart } from "@/features/metrics/hooks/use-project-metrics";
import { useProjectMetricsResources } from "@/features/metrics/hooks/use-project-metrics-resources";
import type { RangeSelection } from "@/features/metrics/lib/range";
import {
  KEY_VALUE_TYPE,
  POSTGRES_TYPE,
  PROJECT_METRICS_SECTIONS,
  projectChartLines,
  projectMetricsResolutions,
  projectMetricsSections,
  projectResourceNames,
  sectionResourceTypes,
  viewResourceTypes,
  type ProjectMetricsScope,
  type ProjectMetricsSection,
} from "@/features/metrics/lib/project-metrics";

/** Render's refusal of a read past the resources one metrics query reads. */
const TOO_MANY_RESOURCES = "too_many_resources";

/** The sections Render's page draws when it cannot read the project's
 *  resources (its `Ot` on a failed project query). */
const UNKNOWN_PROJECT_SECTIONS: readonly ProjectMetricsSection[] = [
  "application",
  "network",
];

/** Total Requests' Group by: Render's metrics-view `requestGroupBy`. */
type RequestGroupBy = "RESOURCE" | "STATUS_CODE";

/** Response Times reads p90 only, as Render's page does. */
const RESPONSE_TIME_QUANTILE = 0.9;

export interface ProjectMetricsViewProps {
  scope: ProjectMetricsScope;
  range: RangeSelection;
  onRangeChange: (range: RangeSelection) => void;
  /** The view's Region picker (w8/427), at the toolbar's end as on Render;
   *  null for a project in one region. */
  regionPicker?: ReactNode;
}

/**
 * A project's Service Metrics page (w3/m508, w2/m853), drawn as Render's
 * (project-observability.md § Service Metrics, once the gate left): Application
 * Metrics (Memory, CPU, Disk Usage), Network Metrics (Total Requests, Response
 * Times at p90, Outbound Bandwidth), Postgres Metrics (Active Connections,
 * Memory, CPU, Disk Usage) and Key Value Metrics (Active Connections, Memory,
 * CPU). A section shows when the project has a resource of its kind in the
 * region and the view keeps one of its resource types. Every chart is one
 * GraphQL `metrics(query:)` as Render's page sends it; its series are named
 * as Render's page names them.
 */
export function ProjectMetricsView({
  scope,
  range,
  onRangeChange,
  regionPicker,
}: ProjectMetricsViewProps) {
  const { t } = useTranslations();
  // One live window for every chart, so their x-axes agree; its tick moves
  // the window, which refetches (no poll timer besides).
  const window = useLiveRange(range);
  const [requestGroupBy, setRequestGroupBy] =
    useState<RequestGroupBy>("RESOURCE");
  const { currentWorkspace } = useWorkspace();
  const project = useProjectMetricsResources(scope.project);

  const shown = project.failed
    ? UNKNOWN_PROJECT_SECTIONS
    : projectMetricsSections(project.resources, scope.region);
  const kept = useMemo(
    () => viewResourceTypes(scope.filterDocument),
    [scope.filterDocument],
  );
  const sectionTypes = PROJECT_METRICS_SECTIONS.map((section) =>
    sectionResourceTypes(section, shown, kept),
  );
  const [application, network, postgres, redis] = sectionTypes;

  const names = useMemo(
    () =>
      projectResourceNames(
        project.resources,
        (id) => project.environmentNames.get(id) ?? "",
        (type) =>
          t(
            type === POSTGRES_TYPE
              ? "logs.viewResourceTypePostgres"
              : type === KEY_VALUE_TYPE
                ? "logs.viewResourceTypeKeyValue"
                : SERVICE_TYPE_LABEL[deriveServiceType(type)],
          ),
      ),
    [project.resources, project.environmentNames, t],
  );

  // Nothing is read until the sections are known.
  const skip = project.loading;
  const step = projectMetricsResolutions(
    (Date.parse(window.endTime) - Date.parse(window.startTime)) / 1000,
  );
  // Every chart but Total Requests and Response Times reads at the app step,
  // each instance its own series (Render's Aggregation None).
  const app = (name: string) => ({
    name,
    aggregationMethod: "NONE",
    resolution: step.app,
  });
  const memory = useProjectChart(scope, application, app("MEMORY"), window, {
    skip,
  });
  const cpu = useProjectChart(scope, application, app("CPU"), window, {
    skip,
  });
  const disk = useProjectChart(scope, application, app("DISK_USAGE"), window, {
    skip,
  });
  const requests = useProjectChart(
    scope,
    network,
    {
      name: "HTTP_REQUESTS",
      aggregationMethod: "SUM",
      aggregateBy: [requestGroupBy],
      resolution: step.request,
    },
    window,
    { skip },
  );
  // Render's page reads no response times on a plan without them; it shows
  // the upgrade prompt instead. An unknown plan reads, and bex-api's refusal
  // shows the same prompt.
  const latencyAllowed = proFeaturesPlan(currentWorkspace?.plan);
  const latency = useProjectChart(
    scope,
    network,
    {
      name: "HTTP_LATENCY",
      aggregationMethod: "QUANTILE",
      aggregateBy: ["RESOURCE"],
      quantile: RESPONSE_TIME_QUANTILE,
      resolution: step.request,
    },
    window,
    { skip: skip || !latencyAllowed },
  );
  const bandwidth = useProjectChart(scope, network, app("BANDWIDTH"), window, {
    skip,
  });
  const pgConnections = useProjectChart(
    scope,
    postgres,
    app("ACTIVE_CONNECTIONS"),
    window,
    { skip },
  );
  const pgMemory = useProjectChart(scope, postgres, app("MEMORY"), window, {
    skip,
  });
  const pgCpu = useProjectChart(scope, postgres, app("CPU"), window, { skip });
  const pgDisk = useProjectChart(scope, postgres, app("DISK_USAGE"), window, {
    skip,
  });
  const kvConnections = useProjectChart(
    scope,
    redis,
    app("ACTIVE_CONNECTIONS"),
    window,
    { skip },
  );
  const kvMemory = useProjectChart(scope, redis, app("MEMORY"), window, {
    skip,
  });
  const kvCpu = useProjectChart(scope, redis, app("CPU"), window, { skip });

  const rangeBound = useMetricsRetentionBound(project.resources[0]?.id ?? "");
  const tooMany = [
    memory,
    cpu,
    disk,
    requests,
    latency,
    bandwidth,
    pgConnections,
    pgMemory,
    pgCpu,
    pgDisk,
    kvConnections,
    kvMemory,
    kvCpu,
  ]
    .map((result) => graphQLErrorExtensions(result.error, TOO_MANY_RESOURCES))
    .find((extensions) => extensions != null);
  const visible = PROJECT_METRICS_SECTIONS.filter(
    (_, i) => sectionTypes[i].length > 0,
  );

  const lineChart = (title: string, result: UseMetricsResult) => (
    <ProjectChart title={title} result={result} names={names} />
  );
  const sections: Record<ProjectMetricsSection, ReactNode> = {
    application: (
      <ProjectSection title={t("metrics.applicationTitle")}>
        {lineChart(t("metrics.memory"), memory)}
        {lineChart(t("metrics.cpu"), cpu)}
        {lineChart(t("metrics.diskUsageTitle"), disk)}
      </ProjectSection>
    ),
    network: (
      <ProjectSection title={t("metrics.networkTitle")}>
        <ProjectChart
          title={t("metrics.totalRequests")}
          result={requests}
          names={names}
          bars
          headerExtra={
            <GroupBySelect
              value={requestGroupBy}
              onChange={setRequestGroupBy}
            />
          }
        />
        <ProjectChart
          title={t("metrics.responseTimes")}
          result={latency}
          names={names}
          headerExtra={
            <span className="text-xs text-muted-foreground">p90</span>
          }
          planFeature={{
            feature: "latencyMetrics",
            message: t("metrics.latencyPlanRequired"),
          }}
          notice={
            latencyAllowed ? undefined : (
              <MetricUnavailable message={t("metrics.latencyPlanRequired")} />
            )
          }
        />
        {lineChart(t("metrics.outboundBandwidth"), bandwidth)}
      </ProjectSection>
    ),
    postgres: (
      <ProjectSection title={t("metrics.postgresMetricsTitle")}>
        {lineChart(t("metrics.connectionsTitle"), pgConnections)}
        {lineChart(t("metrics.memory"), pgMemory)}
        {lineChart(t("metrics.cpu"), pgCpu)}
        {lineChart(t("metrics.diskUsageTitle"), pgDisk)}
      </ProjectSection>
    ),
    redis: (
      <ProjectSection title={t("metrics.keyValueMetricsTitle")}>
        {lineChart(t("metrics.connectionsTitle"), kvConnections)}
        {lineChart(t("metrics.memory"), kvMemory)}
        {lineChart(t("metrics.cpu"), kvCpu)}
      </ProjectSection>
    ),
  };

  let body: ReactNode;
  if (project.loading) {
    body = (
      <Skeleton
        role="status"
        aria-label={t("common.loading")}
        className="w-full rounded-md"
        style={CHART_FRAME_STYLE}
      />
    );
  } else if (tooMany) {
    body = (
      <EmptyState
        role="alert"
        iconName="AlertCircle"
        title={t("metrics.projectViewTooLargeTitle")}
        description={t("metrics.projectViewTooLargeBody", {
          resources: Number(tooMany["resources"]),
          limit: Number(tooMany["maxResources"]),
        })}
      />
    );
  } else if (visible.length === 0) {
    body = (
      <EmptyState
        iconName="ChartNoAxesCombined"
        title={t("metrics.projectScopeEmptyTitle")}
        description={t("metrics.projectScopeEmptyBody")}
      />
    );
  } else {
    body = visible.map((section) => (
      <Fragment key={section}>{sections[section]}</Fragment>
    ));
  }

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <RangeSelect
          range={range}
          onRangeChange={onRangeChange}
          bound={rangeBound}
        />
        {regionPicker}
      </div>
      {body}
    </div>
  );
}

/** One of the page's sections: its title over its charts. */
function ProjectSection({
  title,
  children,
}: {
  title: string;
  children: ReactNode;
}) {
  return (
    <Card>
      <CardHeader>
        <CardTitle>{title}</CardTitle>
      </CardHeader>
      <CardContent className="space-y-6">{children}</CardContent>
    </Card>
  );
}

/** Total Requests' Group by: Render's Resource and Status code. */
function GroupBySelect({
  value,
  onChange,
}: {
  value: RequestGroupBy;
  onChange: (value: RequestGroupBy) => void;
}) {
  const { t } = useTranslations();
  return (
    <Select
      value={value}
      onValueChange={(next) => onChange(next as RequestGroupBy)}
    >
      <SelectTrigger
        size="sm"
        className="h-7 min-w-40"
        aria-label={t("metrics.groupBy")}
      >
        <span className="text-muted-foreground">{t("metrics.groupBy")}</span>
        <SelectValue />
      </SelectTrigger>
      <SelectContent>
        <SelectItem value="RESOURCE">{t("metrics.groupByResource")}</SelectItem>
        <SelectItem value="STATUS_CODE">
          {t("metrics.groupByStatus")}
        </SelectItem>
      </SelectContent>
    </Select>
  );
}

/**
 * One chart: its section states, one line (or, for Total Requests, one
 * stacked bar) per series, named as Render names it, and their legend.
 * `notice` stands in for the chart (Response Times' upgrade prompt).
 */
function ProjectChart({
  title,
  result,
  names,
  bars = false,
  headerExtra,
  planFeature,
  notice,
}: {
  title: string;
  result: UseMetricsResult;
  names: ReadonlyMap<string, string>;
  bars?: boolean;
  headerExtra?: ReactNode;
  planFeature?: { feature: string; message: string };
  notice?: ReactNode;
}) {
  const lines = useMemo(
    () => projectChartLines(result.series, names),
    [result.series, names],
  );
  const unit = result.series[0]?.unit ?? "";
  return (
    <MetricSection
      title={title}
      result={result}
      headerExtra={headerExtra}
      planFeature={planFeature}
    >
      {notice ?? (
        <>
          {bars ? (
            <SvgBarChart unit={unit} series={lines} />
          ) : (
            <SvgLineChart unit={unit} series={lines} />
          )}
          <ChartLegend entries={lines} />
        </>
      )}
    </MetricSection>
  );
}
