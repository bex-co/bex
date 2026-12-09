import { Fragment, useMemo, useState, type ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { Check, ChevronDown, X } from "lucide-react";
import { Button } from "@/common/components/ui/button";
import {
  Card,
  CardAction,
  CardContent,
  CardHeader,
  CardTitle,
} from "@/common/components/ui/card";
import {
  Command,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
  CommandSeparator,
} from "@/common/components/ui/command";
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/common/components/ui/popover";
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
import { graphQLErrorCodes } from "@/common/lib/graphql-error";
import type { en } from "@/i18n";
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
import {
  useProjectChart,
  type ProjectChartResult,
} from "@/features/metrics/hooks/use-project-metrics";
import { useProjectMetricsResources } from "@/features/metrics/hooks/use-project-metrics-resources";
import {
  VIEW_AGGREGATION_OPTIONS,
  VIEW_REQUEST_GROUPING_OPTIONS,
} from "@/features/logs/lib/view-filters";
import {
  DEFAULT_PROJECT_METRICS_CHOICES,
  KEY_VALUE_TYPE,
  POSTGRES_TYPE,
  PROJECT_METRICS_SECTIONS,
  PROJECT_RESOURCE_TYPES,
  choicesDocument,
  projectChartLines,
  projectMetricsRefusal,
  projectMetricsResolutions,
  projectMetricsSections,
  projectResourceNames,
  sectionResourceTypes,
  viewChoices,
  type ProjectMetricsChoices,
  type ProjectMetricsRefusal,
  type ProjectMetricsScope,
  type ProjectMetricsSection,
  type ProjectResourceType,
} from "@/features/metrics/lib/project-metrics";
import { hasPoints } from "@/features/metrics/lib/series";

/** The sections Render's page draws when it cannot read the project's
 *  resources (its `Ot` on a failed project query). */
const UNKNOWN_PROJECT_SECTIONS: readonly ProjectMetricsSection[] = [
  "application",
  "network",
];

/** Response Times reads p90 only, as Render's page does. */
const RESPONSE_TIME_QUANTILE = 0.9;

type MessageKey = keyof typeof en;

/** Each Resource type's label, as Render's Resource type control and Edit
 *  view name them (project-metrics-config's `C`). */
const RESOURCE_TYPE_LABEL_KEYS: Record<ProjectResourceType, MessageKey> = {
  server: "logs.viewResourceTypeService",
  cron_job: "logs.viewResourceTypeCronJob",
  postgres: "logs.viewResourceTypePostgres",
  redis: "logs.viewResourceTypeKeyValue",
};

/** Render's reasons in place of the charts (its `He`), each a title and a
 *  body, with Back to project. */
const REFUSAL_KEYS: Record<
  ProjectMetricsRefusal,
  { title: MessageKey; body: MessageKey }
> = {
  regions_unavailable: {
    title: "metrics.projectUnavailableTitle",
    body: "metrics.projectRegionsUnavailableBody",
  },
  multiple_regions: {
    title: "metrics.projectUnavailableTitle",
    body: "metrics.projectMultipleRegionsBody",
  },
  unsupported_region: {
    title: "metrics.projectRegionUnavailableTitle",
    body: "metrics.projectUnsupportedRegionBody",
  },
  too_many_resources: {
    title: "metrics.projectUnavailableTitle",
    body: "metrics.projectTooManyResourcesBody",
  },
};

export interface ProjectMetricsViewProps {
  scope: ProjectMetricsScope;
  /** The view's Region picker (w8/427), at the toolbar's end as on Render;
   *  null for a project in one region. */
  regionPicker?: ReactNode;
  /** The project's regions could not be read, so a read over several is
   *  refused for it (Render's `regions_unavailable`). */
  regionsFailed?: boolean;
}

/**
 * A project's Service Metrics page (w3/m508, w2/m853, w2/m854), drawn as
 * Render's (project-observability.md § Service Metrics, once the gate left):
 * a toolbar of the time range, Environment (with two environments or more),
 * Resource type and Region, then Application Metrics (Memory, CPU, Disk
 * Usage, with its Aggregation), Network Metrics (Total Requests with its
 * Group by, Response Times at p90, Outbound Bandwidth), Postgres Metrics
 * (Active Connections, Memory, CPU, Disk Usage) and Key Value Metrics (Active
 * Connections, Memory, CPU). A section shows when the project has a resource
 * of its kind in the region and the Resource type control keeps one of its
 * types. Every chart is one GraphQL `metrics(query:)` as Render's page sends
 * it; its series are named as Render's page names them.
 *
 * The toolbar's choices are the page's own, as Render's are: they open on
 * the view's stored ones, Reset filters returns them to the defaults, and
 * nothing is written to the URL.
 */
export function ProjectMetricsView({
  scope,
  regionPicker,
  regionsFailed = false,
}: ProjectMetricsViewProps) {
  const { t } = useTranslations();
  const [choices, setChoices] = useState<ProjectMetricsChoices>(() =>
    viewChoices(scope.filterDocument),
  );
  const choose = (change: Partial<ProjectMetricsChoices>) =>
    setChoices((current) => ({ ...current, ...change }));
  // One live window for every chart, so their x-axes agree; its tick moves
  // the window, which refetches (no poll timer besides). Another choice is a
  // new selection, read up to the moment it is made (w4/306).
  const window = useLiveRange(
    choices.range,
    [
      choices.environmentId,
      ...choices.resourceTypes,
      choices.aggregation,
      choices.requestGroupBy,
    ].join("|"),
  );
  const { currentWorkspace } = useWorkspace();
  const project = useProjectMetricsResources(scope.project);

  // The project's environments, in its order; a view's environment the
  // project no longer has reads as All, as Render's page reads it.
  const environments = [...project.environmentNames];
  const environmentId = project.environmentNames.has(
    choices.environmentId ?? "",
  )
    ? choices.environmentId
    : undefined;
  const filterDocument = useMemo(
    () =>
      choicesDocument({
        range: choices.range,
        environmentId,
        resourceTypes: choices.resourceTypes,
      }),
    [choices.range, environmentId, choices.resourceTypes],
  );

  const shown = project.failed
    ? UNKNOWN_PROJECT_SECTIONS
    : projectMetricsSections(project.resources, scope.region);
  const sectionTypes = PROJECT_METRICS_SECTIONS.map((section) =>
    sectionResourceTypes(section, shown, choices.resourceTypes),
  );
  const read = (resourceTypes: readonly ProjectResourceType[]) => ({
    project: scope.project,
    region: scope.region,
    environmentId,
    resourceTypes,
    filterDocument,
  });
  const [application, network, postgres, redis] = sectionTypes.map(read);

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
  // Application Metrics' charts read the Aggregation picked: None keeps each
  // instance, Min, Average and Max one series per resource.
  const aggregated = (name: string) =>
    choices.aggregation === "NONE"
      ? app(name)
      : {
          ...app(name),
          aggregationMethod: choices.aggregation,
          aggregateBy: ["RESOURCE"],
        };
  const memory = useProjectChart(application, aggregated("MEMORY"), window, {
    skip,
  });
  const cpu = useProjectChart(application, aggregated("CPU"), window, {
    skip,
  });
  const disk = useProjectChart(application, aggregated("DISK_USAGE"), window, {
    skip,
  });
  const requests = useProjectChart(
    network,
    {
      name: "HTTP_REQUESTS",
      aggregationMethod: "SUM",
      aggregateBy: [choices.requestGroupBy],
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
  const bandwidth = useProjectChart(network, app("BANDWIDTH"), window, {
    skip,
  });
  const pgConnections = useProjectChart(
    postgres,
    app("ACTIVE_CONNECTIONS"),
    window,
    { skip },
  );
  const pgMemory = useProjectChart(postgres, app("MEMORY"), window, { skip });
  const pgCpu = useProjectChart(postgres, app("CPU"), window, { skip });
  const pgDisk = useProjectChart(postgres, app("DISK_USAGE"), window, {
    skip,
  });
  const kvConnections = useProjectChart(
    redis,
    app("ACTIVE_CONNECTIONS"),
    window,
    { skip },
  );
  const kvMemory = useProjectChart(redis, app("MEMORY"), window, { skip });
  const kvCpu = useProjectChart(redis, app("CPU"), window, { skip });

  const rangeBound = useMetricsRetentionBound(project.resources[0]?.id ?? "");
  const visible = PROJECT_METRICS_SECTIONS.filter(
    (_, i) => sectionTypes[i].length > 0,
  );
  const charts: Record<ProjectMetricsSection, ProjectChartResult[]> = {
    application: [memory, cpu, disk],
    network: [requests, latency, bandwidth],
    postgres: [pgConnections, pgMemory, pgCpu, pgDisk],
    redis: [kvConnections, kvMemory, kvCpu],
  };
  const drawn = visible.flatMap((section) => charts[section]);
  const refusal = projectMetricsRefusal(
    drawn.flatMap((result) => graphQLErrorCodes(result.error)),
    scope.region,
    regionsFailed,
  );
  // Every drawn chart answered, none failed, and none has a point: Render's
  // No metrics yet. A chart its plan does not read counts as answered.
  const settled = !project.loading && drawn.every((result) => result.answered);
  const settledEmpty =
    settled &&
    drawn.length > 0 &&
    drawn.every(
      (result) =>
        !result.error &&
        !result.unavailable &&
        !result.throttled &&
        !hasPoints(result.series),
    );
  const fresh = refusal ?? (settledEmpty ? "no_data" : undefined);
  // While the window's tick reads the same choices again, the page keeps the
  // state it last settled on rather than flashing the charts' loading frames
  // over it.
  const selection = JSON.stringify([choices, environmentId, scope.region]);
  const [held, setHeld] = useState<{
    selection: string;
    state: typeof fresh;
  }>();
  if (settled && (held?.selection !== selection || held.state !== fresh)) {
    setHeld({ selection, state: fresh });
  }
  const shownState =
    !settled && held?.selection === selection ? (fresh ?? held.state) : fresh;

  const lineChart = (title: string, result: UseMetricsResult) => (
    <ProjectChart title={title} result={result} names={names} />
  );
  const sections: Record<ProjectMetricsSection, ReactNode> = {
    application: (
      <ProjectSection
        title={t("metrics.applicationTitle")}
        action={
          <ChoiceSelect
            label={t("metrics.aggregateFilter")}
            value={choices.aggregation}
            options={VIEW_AGGREGATION_OPTIONS.map(({ value, labelKey }) => ({
              value,
              label: t(labelKey),
            }))}
            onChange={(aggregation) => choose({ aggregation })}
          />
        }
      >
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
            <ChoiceSelect
              label={t("metrics.groupBy")}
              value={choices.requestGroupBy}
              options={VIEW_REQUEST_GROUPING_OPTIONS.map(
                ({ value, labelKey }) => ({ value, label: t(labelKey) }),
              )}
              onChange={(requestGroupBy) => choose({ requestGroupBy })}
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

  const reset = () => setChoices(DEFAULT_PROJECT_METRICS_CHOICES);
  const backToProject = (
    // A Button-slotted link, so the touch region sizes it.
    <Button asChild variant="outline" size="sm">
      <Link to="/project/$projectId" params={{ projectId: scope.project }}>
        {t("metrics.projectBackToProject")}
      </Link>
    </Button>
  );
  const resetFilters = (
    <Button variant="outline" size="sm" onClick={reset}>
      {t("metrics.projectResetFilters")}
    </Button>
  );

  // A project with nothing to chart in the region draws no toolbar, as
  // Render's page draws none.
  if (!project.loading && shown.length === 0) {
    return (
      <EmptyState
        iconName="ChartNoAxesCombined"
        title={t("metrics.projectNothingToChartTitle")}
        description={t("metrics.projectNothingToChartBody")}
        action={backToProject}
      />
    );
  }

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
  } else if (shownState && shownState !== "no_data") {
    body = (
      <EmptyState
        role="alert"
        iconName="AlertCircle"
        title={t(REFUSAL_KEYS[shownState].title)}
        description={t(REFUSAL_KEYS[shownState].body)}
        action={backToProject}
      />
    );
  } else if (visible.length === 0) {
    body = (
      <EmptyState
        iconName="ChartNoAxesCombined"
        title={t("metrics.projectNoMatchTitle")}
        description={t("metrics.projectNoMatchBody")}
        action={resetFilters}
      />
    );
  } else if (shownState === "no_data") {
    body = (
      <EmptyState
        iconName="ChartNoAxesCombined"
        title={t("metrics.projectNoMetricsTitle")}
        description={t("metrics.projectNoMetricsBody")}
        action={resetFilters}
      />
    );
  } else {
    body = visible.map((section) => (
      <Fragment key={section}>{sections[section]}</Fragment>
    ));
  }

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center gap-3">
        <RangeSelect
          range={choices.range}
          onRangeChange={(range) => choose({ range })}
          bound={rangeBound}
        />
        {environments.length > 1 ? (
          <ChoiceSelect
            label={t("metrics.projectEnvironment")}
            value={environmentId ?? ALL_ENVIRONMENTS}
            options={[
              { value: ALL_ENVIRONMENTS, label: t("metrics.projectFilterAll") },
              ...environments.map(([value, label]) => ({ value, label })),
            ]}
            onChange={(next) =>
              choose({
                environmentId: next === ALL_ENVIRONMENTS ? undefined : next,
              })
            }
            className="w-auto min-w-40"
          />
        ) : null}
        <ResourceTypeSelect
          value={choices.resourceTypes}
          onChange={(resourceTypes) => choose({ resourceTypes })}
        />
        {regionPicker ? <div className="ml-auto">{regionPicker}</div> : null}
      </div>
      {body}
    </div>
  );
}

/** One of the page's sections: its title, and a control beside it
 *  (Application Metrics' Aggregation), over its charts. */
function ProjectSection({
  title,
  action,
  children,
}: {
  title: string;
  action?: ReactNode;
  children: ReactNode;
}) {
  return (
    <Card>
      <CardHeader>
        <CardTitle>{title}</CardTitle>
        {action ? <CardAction>{action}</CardAction> : null}
      </CardHeader>
      <CardContent className="space-y-6">{children}</CardContent>
    </Card>
  );
}

/** A select drawn as Render's: its name, then the value picked. The
 *  toolbar's Environment, Application Metrics' Aggregation and Total
 *  Requests' Group by. */
function ChoiceSelect<T extends string>({
  label,
  value,
  options,
  onChange,
  className = "h-7 min-w-40",
}: {
  label: string;
  value: T;
  options: readonly { value: T; label: string }[];
  onChange: (value: T) => void;
  className?: string;
}) {
  return (
    <Select value={value} onValueChange={(next) => onChange(next as T)}>
      <SelectTrigger size="sm" className={className} aria-label={label}>
        <span className="text-muted-foreground">{label}</span>
        <SelectValue />
      </SelectTrigger>
      <SelectContent>
        {options.map((option) => (
          <SelectItem key={option.value} value={option.value}>
            {option.label}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}

/** The value Environment's select holds for every environment. */
const ALL_ENVIRONMENTS = "all";

/**
 * The toolbar's Resource type, Render's multi-select (its metrics chunk's
 * `Xe`): Services, Cron jobs, Postgres and Key Value, All while none is
 * picked. Its button names the one type picked, or how many. Its menu has a
 * Filter box over the list, and lists Clear filters and the types picked
 * first, then the others the filter matches, or No results; Clear filters
 * picks none and closes it.
 */
function ResourceTypeSelect({
  value,
  onChange,
}: {
  value: readonly ProjectResourceType[];
  onChange: (value: ProjectResourceType[]) => void;
}) {
  const { t } = useTranslations();
  const [open, setOpen] = useState(false);
  const [filter, setFilter] = useState("");
  const label = t("metrics.projectResourceType");
  const typeLabel = (type: ProjectResourceType) =>
    t(RESOURCE_TYPE_LABEL_KEYS[type]);
  const picked =
    value.length === 0
      ? t("metrics.projectFilterAll")
      : value.length === 1
        ? typeLabel(value[0])
        : String(value.length);
  const needle = filter.trim().toLowerCase();
  const others = PROJECT_RESOURCE_TYPES.filter(
    (type) =>
      !value.includes(type) && typeLabel(type).toLowerCase().includes(needle),
  );
  const toggle = (type: ProjectResourceType) =>
    onChange(
      value.includes(type)
        ? value.filter((other) => other !== type)
        : [...value, type],
    );
  const option = (type: ProjectResourceType) => {
    const checked = value.includes(type);
    return (
      <CommandItem
        key={type}
        value={type}
        aria-checked={checked}
        onSelect={() => toggle(type)}
      >
        <Check className={checked ? undefined : "invisible"} />
        {typeLabel(type)}
      </CommandItem>
    );
  };
  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>
        <Button
          variant="outline"
          size="sm"
          className="justify-between gap-2 font-normal"
          aria-label={`${label}: ${picked}`}
        >
          <span className="text-muted-foreground">{label}</span>
          <span className="min-w-0 truncate">{picked}</span>
          <ChevronDown className="opacity-50" />
        </Button>
      </PopoverTrigger>
      <PopoverContent align="start" aria-label={label} className="w-64 p-0">
        <Command shouldFilter={false} label={label}>
          <CommandInput
            value={filter}
            onValueChange={setFilter}
            placeholder={t("metrics.projectResourceTypeFilter")}
          />
          <CommandList label={label}>
            {value.length > 0 ? (
              <>
                <CommandGroup>
                  <CommandItem
                    // Not a type: the menu's own action.
                    value={"\u0000clear"}
                    onSelect={() => {
                      onChange([]);
                      setOpen(false);
                    }}
                  >
                    <X />
                    {t("logs.clearFilters")}
                  </CommandItem>
                  {value.map(option)}
                </CommandGroup>
                <CommandSeparator />
              </>
            ) : null}
            {others.length > 0 ? (
              <CommandGroup>{others.map(option)}</CommandGroup>
            ) : (
              <p className="px-3 py-2 text-center text-sm">
                {t("metrics.projectResourceTypeNoResults")}
              </p>
            )}
          </CommandList>
        </Command>
      </PopoverContent>
    </Popover>
  );
}

/**
 * One chart: its section states and one line per series, named as Render
 * names it in the tooltip, as Render's line charts name theirs (w2/089); Total
 * Requests draws one stacked bar per series and a legend under them, as
 * Render's bar chart does. `notice` stands in for the chart (Response Times'
 * upgrade prompt).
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
      {notice ??
        (bars ? (
          <>
            <SvgBarChart unit={unit} series={lines} />
            <ChartLegend entries={lines} />
          </>
        ) : (
          <SvgLineChart unit={unit} series={lines} />
        ))}
    </MetricSection>
  );
}
