import { RESOURCE_STROKE_COLORS } from "@/features/logs/lib/resource-labels";
import type { ChartSeries } from "@/features/metrics/types";
import type { LineSeriesInput } from "@/features/metrics/components/svg-line-chart";

/**
 * A project's Service Metrics page (w3/m508, w2/m853), as Render's draws it:
 * its ProjectMetrics and project-metrics-config chunks (read 2026-12-08,
 * docs/render-artifacts/project-observability.md § Queries). Which sections a
 * project shows, which resource types each section reads, and how a series is
 * named.
 */

/** The view a chart reads: the project, the view's filter document and the
 *  region its Region picker names (w8/427). */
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
 * The resource types a view keeps: every one unless its filter document has
 * a Resource Type filter, in Render's spelling or bex's. Its first such
 * filter is the one, as bex-api's savedsearch.Document.Values reads it.
 */
export function viewResourceTypes(
  filterDocument: Record<string, unknown>,
): ProjectResourceType[] {
  const filters = Array.isArray(filterDocument["filters"])
    ? (filterDocument["filters"] as unknown[])
    : [];
  const row = filters.find(
    (f): f is { operator?: unknown; values?: unknown } =>
      typeof f === "object" &&
      f !== null &&
      (f as { field?: unknown }).field === "RESOURCE_TYPE",
  );
  if (!row) return [...PROJECT_RESOURCE_TYPES];
  const named = new Set(
    (Array.isArray(row.values) ? row.values : []).map((v) =>
      typeof v === "string" ? (BEX_RESOURCE_TYPES[v] ?? v) : v,
    ),
  );
  const negated = row.operator === "IS_NOT";
  return PROJECT_RESOURCE_TYPES.filter((t) => named.has(t) !== negated);
}

/**
 * What a section reads (Render's `E`): its own types the view keeps. A
 * section the project does not show, or whose types the view keeps none of,
 * reads nothing and is not drawn.
 */
export function sectionResourceTypes(
  section: ProjectMetricsSection,
  shown: readonly ProjectMetricsSection[],
  kept: readonly ProjectResourceType[],
): ProjectResourceType[] {
  if (!shown.includes(section)) return [];
  return SECTION_RESOURCE_TYPES[section].filter((t) => kept.includes(t));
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
