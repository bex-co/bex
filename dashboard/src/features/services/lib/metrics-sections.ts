import {
  showsFreeMetricsCard,
  type MetricsPageService,
} from "@/features/metrics/lib/free-plan";
import {
  isCronType,
  isStaticSiteType,
} from "@/features/services/lib/service-type";

type MetricsSectionId =
  | "stream-banner"
  | "metrics-filters"
  | "application-metrics"
  | "network-metrics"
  | "free-application-metrics"
  | "stream-footer"
  | "event-timeline";

/**
 * A cron job's Metrics page: the range picker and Network Metrics → Outbound
 * Bandwidth, between Render's metrics stream banner and footer (w3/103,
 * w6/m1100).
 */
export const CRON_METRICS_SECTIONS = [
  "stream-banner",
  "metrics-filters",
  "network-metrics",
  "stream-footer",
] as const satisfies readonly MetricsSectionId[];

/**
 * A service's Metrics page, top to bottom; its charts, after the filters,
 * share a row with the event timeline, which is open on a page at least
 * `TIMELINE_OPEN_FROM` wide. The page and its loading frame draw this one list
 * (w27/m1141).
 *
 * A static site has no pods: it serves from the object store via the shared
 * static-server (docs/ADR029-static-sites.md), so the Application card's
 * CPU, memory and instance charts would stay empty. Render's static Metrics
 * page is Outbound Bandwidth alone (its request charts are web-only, w4/766),
 * and has no metrics stream banner or footer, which are on a web service's,
 * private service's and worker's page, Free ones included (w6/m1100).
 * Render's Free page (w4/m728) has no CPU, memory or instance reads either:
 * under Outbound Bandwidth stands the greyed Application Metrics card with its
 * upgrade banner. A service not loaded yet has no Application card, so a
 * static site never fires the pod-metrics queries.
 */
export function metricsSections(
  service: MetricsPageService,
): readonly MetricsSectionId[] {
  if (service && isCronType(service.type)) return CRON_METRICS_SECTIONS;
  const pods = service != null && !isStaticSiteType(service.type);
  const free = showsFreeMetricsCard(service);
  return [
    ...(pods ? (["stream-banner"] as const) : []),
    "metrics-filters",
    ...(pods && !free ? (["application-metrics"] as const) : []),
    "network-metrics",
    ...(free ? (["free-application-metrics"] as const) : []),
    ...(pods ? (["stream-footer"] as const) : []),
    "event-timeline",
  ];
}

/** A section in the page's own column; the event timeline is beside it. */
export type MetricsColumnSectionId = Exclude<
  MetricsSectionId,
  "event-timeline"
>;

/** The list as the page lays it out: what stands over the charts, the charts'
 *  column, and whether the event timeline is beside it. */
export function metricsRows(sections: readonly MetricsSectionId[]): {
  above: MetricsColumnSectionId[];
  charts: MetricsColumnSectionId[];
  timeline: boolean;
} {
  const column = sections.filter((id) => id !== "event-timeline");
  const charts = column.indexOf("metrics-filters") + 1;
  return {
    above: column.slice(0, charts),
    charts: column.slice(charts),
    timeline: sections.includes("event-timeline"),
  };
}
