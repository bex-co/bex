import { RESOURCE_STROKE_COLORS } from "@/features/logs/lib/resource-labels";
import {
  VIEW_AGGREGATION_OPTIONS,
  VIEW_FILTER_VERSION,
  VIEW_REQUEST_GROUPING_OPTIONS,
  documentTimeRange,
  isObject,
  stringValues,
  type AppAggregation,
  type RequestGroupBy,
} from "@/features/logs/lib/view-filters";
import type { ChartSeries } from "@/features/metrics/types";
import type { LineSeriesInput } from "@/features/metrics/components/svg-line-chart";
import {
  DEFAULT_RANGE_PRESET,
  isCustomRange,
  parseRangePreset,
  type RangeSelection,
} from "./range";

/**
 * A project's Service Metrics page (w3/m508, w2/m853), as Render's draws it:
 * its ProjectMetrics and project-metrics-config chunks (read 2026-12-08,
 * docs/render-artifacts/project-observability.md § Queries). Which sections a
 * project shows, which resource types each section reads, and how a series is
 * named.
 */

/** The view a page opens: the project, the view's stored filter document and
 *  the region its Region picker names (w8/427). */
export interface ProjectMetricsScope {
  project: string;
  filterDocument: Record<string, unknown>;
  region?: string;
}

/** Render's Resource Type values, in its order: Services (every service, a
 *  static site included), Cron jobs, Postgres and Key Value. */
export const PROJECT_RESOURCE_TYPES = [
  "server",
  "cron_job",
  "postgres",
  "redis",
] as const;
export type ProjectResourceType = (typeof PROJECT_RESOURCE_TYPES)[number];

/** bex's spelling of the same four, which its Edit view writes (w2/088). */
const BEX_RESOURCE_TYPES: Readonly<Record<string, ProjectResourceType>> = {
  SERVICE: "server",
  CRON_JOB: "cron_job",
  POSTGRES: "postgres",
  KEY_VALUE: "redis",
};

/** The page's sections, in Render's order. */
export const PROJECT_METRICS_SECTIONS = [
  "application",
  "network",
  "postgres",
  "redis",
] as const;
export type ProjectMetricsSection = (typeof PROJECT_METRICS_SECTIONS)[number];

/** The resource types each section reads. */
const SECTION_RESOURCE_TYPES: Readonly<
  Record<ProjectMetricsSection, readonly ProjectResourceType[]>
> = {
  application: ["server", "cron_job"],
  network: ["server"],
  postgres: ["postgres"],
  redis: ["redis"],
};

/** One resource of the project, as the page reads it. */
export interface ProjectResource {
  id: string;
  name: string;
  /** A service type (web_service, …, static_site), `postgres` or `key_value`. */
  type: string;
  environmentId: string | null;
  /** The region it reads back; null when the list did not say. */
  region: string | null;
}

export const POSTGRES_TYPE = "postgres";
export const KEY_VALUE_TYPE = "key_value";

const isDatastore = (r: ProjectResource) =>
  r.type === POSTGRES_TYPE || r.type === KEY_VALUE_TYPE;

/**
 * Whether a resource counts in the region the Region picker names: every
 * resource when none is named, and a static site in every region, as bex-api
 * reads a project's static sites (savedsearch.inRegion).
 */
function inRegion(r: ProjectResource, region: string | undefined): boolean {
  return (
    !region || !r.region || r.type === "static_site" || r.region === region
  );
}

/**
 * The sections a project shows in a region (Render's `Ot`): Application for a
 * service other than a static site, or a cron job; Network for a service
 * other than a cron job; Postgres and Key Value for one of their own.
 */
export function projectMetricsSections(
  resources: readonly ProjectResource[],
  region: string | undefined,
): ProjectMetricsSection[] {
  const here = resources.filter((r) => inRegion(r, region));
  const services = here.filter((r) => !isDatastore(r));
  const has: Record<ProjectMetricsSection, boolean> = {
    application: services.some((r) => r.type !== "static_site"),
    network: services.some((r) => r.type !== "cron_job"),
    postgres: here.some((r) => r.type === POSTGRES_TYPE),
    redis: here.some((r) => r.type === KEY_VALUE_TYPE),
  };
  return PROJECT_METRICS_SECTIONS.filter((section) => has[section]);
}

/**
 * What a project's Service Metrics page is showing (Render's page state, its
 * project-metrics-config chunk's `D`): the range, the Environment it narrows
 * to (none: All), the Resource types picked (none: All), Application
 * Metrics' Aggregation and Total Requests' Group by. As on Render, it is the
 * page's own: a view opens on its stored choices and nothing is kept in the
 * URL.
 */
export interface ProjectMetricsChoices {
  range: RangeSelection;
  environmentId: string | undefined;
  resourceTypes: ProjectResourceType[];
  aggregation: AppAggregation;
  requestGroupBy: RequestGroupBy;
}

/** The page's defaults (Render's `D`), which Reset filters returns to: Last
 *  12 hours, every environment and resource type, None and Resource. */
export const DEFAULT_PROJECT_METRICS_CHOICES: ProjectMetricsChoices = {
  range: DEFAULT_RANGE_PRESET,
  environmentId: undefined,
  resourceTypes: [],
  aggregation: "NONE",
  requestGroupBy: "RESOURCE",
};

/** The option a stored value names, if the control offers it. */
const optionOf = <T extends string>(
  options: readonly { value: T }[],
  value: unknown,
): T | undefined => options.find((option) => option.value === value)?.value;

/**
 * The choices a stored view opens on (Render's `pt`): its time range, its
 * Environment filter, its Resource Type filter and its display options, each
 * the page's default where the view sets none or one the page cannot show.
 * Resource Type reads Render's spelling and bex's, which bex's Edit view
 * writes (w2/088); a bex view's `is not one of` keeps the other types.
 */
export function viewChoices(
  filterDocument: Record<string, unknown>,
): ProjectMetricsChoices {
  const filters = (
    Array.isArray(filterDocument["filters"]) ? filterDocument["filters"] : []
  ).filter(isObject);
  const row = (field: string) => filters.find((f) => f["field"] === field);

  const environment = row("ENVIRONMENT");
  const [environmentId] =
    environment?.["operator"] === "IS"
      ? stringValues(environment["values"])
      : [];
  const types = row("RESOURCE_TYPE");
  const named = new Set(
    stringValues(types?.["values"]).map((v) => BEX_RESOURCE_TYPES[v] ?? v),
  );
  const negated = types?.["operator"] === "IS_NOT";
  const resourceTypes = types
    ? PROJECT_RESOURCE_TYPES.filter((t) => named.has(t) !== negated)
    : [];
  const display = isObject(filterDocument["display"])
    ? filterDocument["display"]
    : {};
  const defaults = DEFAULT_PROJECT_METRICS_CHOICES;
  return {
    range:
      parseRangePreset(documentTimeRange(filterDocument)) ?? defaults.range,
    environmentId,
    // Every type picked reads as none picked: All.
    resourceTypes:
      resourceTypes.length < PROJECT_RESOURCE_TYPES.length ? resourceTypes : [],
    aggregation:
      optionOf(VIEW_AGGREGATION_OPTIONS, display["aggregationMethod"]) ??
      defaults.aggregation,
    requestGroupBy:
      optionOf(VIEW_REQUEST_GROUPING_OPTIONS, display["requestGroupBy"]) ??
      defaults.requestGroupBy,
  };
}

/**
 * A stored view's Resource filter, which the page's toolbar cannot narrow:
 * a view bex stored before w2/m854 may name resources, and bex-api still
 * applies that filter when the view reads. The charts carry it so they read
 * the scope the view keeps rather than the whole project.
 */
export interface StoredResourceFilter {
  operator: string;
  values: string[];
}

export function storedResourceFilter(
  filterDocument: Record<string, unknown> | undefined,
): StoredResourceFilter | undefined {
  const filters = (
    Array.isArray(filterDocument?.["filters"]) ? filterDocument["filters"] : []
  ).filter(isObject);
  const row = filters.find((f) => f["field"] === "RESOURCE");
  if (!row || typeof row["operator"] !== "string") return undefined;
  const values = stringValues(row["values"]);
  if (values.length === 0) return undefined;
  return { operator: row["operator"], values };
}

/**
 * The document every chart sends as `filterDocument` (Render's `st`): the one
 * the page would save from its range, Environment and Resource type, with
 * the display defaults, since each chart's own aggregation governs its read.
 * A custom range sends none. A stored Resource filter the toolbar cannot
 * narrow rides along, so the charts read the scope the view keeps.
 */
export function choicesDocument({
  range,
  environmentId,
  resourceTypes,
  resourceFilter,
}: Pick<ProjectMetricsChoices, "range" | "environmentId" | "resourceTypes"> & {
  resourceFilter?: StoredResourceFilter;
}): Record<string, unknown> | undefined {
  if (isCustomRange(range)) return undefined;
  return {
    version: VIEW_FILTER_VERSION,
    timeRange: { relative: range.id },
    filters: [
      ...(environmentId
        ? [{ field: "ENVIRONMENT", operator: "IS", values: [environmentId] }]
        : []),
      ...(resourceFilter
        ? [
            {
              field: "RESOURCE",
              operator: resourceFilter.operator,
              values: resourceFilter.values,
            },
          ]
        : []),
      ...(resourceTypes.length > 0
        ? [{ field: "RESOURCE_TYPE", operator: "IS", values: resourceTypes }]
        : []),
    ],
    display: {
      aggregationMethod: DEFAULT_PROJECT_METRICS_CHOICES.aggregation,
      requestGroupBy: DEFAULT_PROJECT_METRICS_CHOICES.requestGroupBy,
    },
  };
}

/**
 * What a section reads (Render's `E`): its own types among those picked, all
 * of them when none is. A section the project does not show, or whose types
 * are none of those picked, reads nothing and is not drawn.
 */
export function sectionResourceTypes(
  section: ProjectMetricsSection,
  shown: readonly ProjectMetricsSection[],
  picked: readonly ProjectResourceType[],
): ProjectResourceType[] {
  if (!shown.includes(section)) return [];
  const own = SECTION_RESOURCE_TYPES[section];
  return picked.length === 0 ? [...own] : own.filter((t) => picked.includes(t));
}

/**
 * Why the page shows a reason in place of its charts (Render's `Ue`
 * reasons), from the first chart refused with one of Render's codes:
 * `multiple_regions` reads as `unsupported_region` once a region is picked,
 * and as `regions_unavailable` when the project's regions could not be read.
 */
export type ProjectMetricsRefusal =
  | "regions_unavailable"
  | "multiple_regions"
  | "unsupported_region"
  | "too_many_resources";

export function projectMetricsRefusal(
  codes: readonly (string | undefined)[],
  region: string | undefined,
  regionsFailed: boolean,
): ProjectMetricsRefusal | undefined {
  for (const code of codes) {
    if (code === "unsupported_region") return code;
    if (code === "multiple_regions") {
      return region
        ? "unsupported_region"
        : regionsFailed
          ? "regions_unavailable"
          : "multiple_regions";
    }
    if (code === "too_many_resources") return code;
  }
  return undefined;
}

/**
 * Each resource's name as the page draws it (Render's `We`): its own name,
 * with its environment when another environment has a resource of the same
 * name, and its kind when another resource in its environment has it.
 */
export function projectResourceNames(
  resources: readonly ProjectResource[],
  environmentName: (id: string) => string,
  kindLabel: (type: string) => string,
): ReadonlyMap<string, string> {
  const environmentsByName = new Map<string, Set<string>>();
  const countByEnvironmentName = new Map<string, number>();
  const placed = (r: ProjectResource) => `${r.environmentId ?? ""}/${r.name}`;
  for (const r of resources) {
    const environments = environmentsByName.get(r.name) ?? new Set();
    environmentsByName.set(r.name, environments.add(r.environmentId ?? ""));
    countByEnvironmentName.set(
      placed(r),
      (countByEnvironmentName.get(placed(r)) ?? 0) + 1,
    );
  }
  const names = new Map<string, string>();
  for (const r of resources) {
    const parts = [
      (environmentsByName.get(r.name)?.size ?? 0) > 1 && r.environmentId
        ? environmentName(r.environmentId)
        : "",
      (countByEnvironmentName.get(placed(r)) ?? 0) > 1 ? kindLabel(r.type) : "",
    ].filter(Boolean);
    names.set(
      r.id,
      parts.length > 0 ? `${r.name} (${parts.join(", ")})` : r.name,
    );
  }
  return names;
}

/**
 * A series' name (Render's `Ge` and `qe`): its resource's name, and for one
 * instance of it `<name> · <the instance's last "-" segment>`. A resource the
 * page has no name for keeps Render's key, its id (and `-<segment>`); a series
 * with no resource is its instance or its place; a status code is itself.
 */
export function projectSeriesName(
  series: ChartSeries,
  index: number,
  names: ReadonlyMap<string, string>,
): string {
  const code = series.labels["STATUS_CODE"];
  if (code !== undefined) return code;
  const resource = series.labels["RESOURCE"];
  const instance = series.labels["INSTANCE"];
  if (resource === undefined) return instance ?? `series-${index}`;
  if (instance === undefined) return names.get(resource) ?? resource;
  const segment = instance.slice(instance.lastIndexOf("-") + 1);
  const name = names.get(resource);
  return name === undefined ? `${resource}-${segment}` : `${name} · ${segment}`;
}

/** A chart's lines (or stacked bars): one per series, each named and in its
 *  own hue while there are eight or fewer. */
export function projectChartLines(
  series: readonly ChartSeries[],
  names: ReadonlyMap<string, string>,
): LineSeriesInput[] {
  return series.map((s, i) => ({
    points: s.points,
    color: RESOURCE_STROKE_COLORS[i % RESOURCE_STROKE_COLORS.length],
    label: projectSeriesName(s, i, names),
  }));
}

/**
 * The steps Render's page reads a window at (its metrics chunk's `Q` and
 * `$`): the app step, 30 s up to 12 hours, 60 s up to 2 days, 600 s up to 7
 * days and 3600 s beyond; the request step, 240 s up to 12 hours, 1800 s up
 * to 2 days and 86400 s beyond.
 */
export function projectMetricsResolutions(spanSeconds: number): {
  app: number;
  request: number;
} {
  const hours = (n: number) => n * 60 * 60;
  if (spanSeconds <= hours(12)) return { app: 30, request: 240 };
  if (spanSeconds <= hours(48)) return { app: 60, request: 1800 };
  if (spanSeconds <= hours(7 * 24)) return { app: 600, request: 86400 };
  return { app: 3600, request: 86400 };
}
