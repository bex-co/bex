import {
  isCronType,
  isStaticSiteType,
  isWebServiceType,
} from "@/features/services/lib/service-type";
import { runningPlanOf } from "@/features/services/lib/instance-type";

/**
 * The Free compute tier's limits (lego/types/tiers/tiers.yaml: `cpu: 100m`,
 * `memory: 512Mi`, Render's Free 0.1 CPU and 512 MB), which the Free card's
 * greyed charts name beside "Limit" as Render's does from the plan. Pinned to
 * that file by a test.
 */
export const FREE_PLAN_CPU_CORES = 0.1;
export const FREE_PLAN_MEMORY_BYTES = 512 * 1024 ** 2;

/** What a Metrics page's shape is decided from: the service, null until it
 *  loads. */
export type MetricsPageService =
  | { type: string; plan?: string | null; runningPlan?: string | null }
  | null
  | undefined;

/**
 * Whether a service's Metrics page is Render's Free one (w4/m728): its
 * `ServiceMetrics` reads `isFree` (the plan is named Free) and then draws no
 * Application Metrics, Total Requests or Response Times, only Outbound
 * Bandwidth and the greyed Application Metrics card with its upgrade banner.
 * A static site keeps its own page, and a cron job has Render's
 * `CronJobMetrics`, which has no Free branch. The plan is the one the
 * instances run (`runningPlanOf`, w5/m928): their metrics are a Free
 * instance's until the deploy that applies a saved paid plan.
 */
export function showsFreeMetricsCard(service: MetricsPageService): boolean {
  return (
    service != null &&
    runningPlanOf(service) === "free" &&
    !isStaticSiteType(service.type) &&
    !isCronType(service.type)
  );
}

/**
 * Whether a service's Metrics page draws Total Requests and Response Times
 * (w4/766). Render's `ServiceMetrics` reads `HTTP_REQUESTS` and
 * `HTTP_LATENCY` for a web service only, so not for a static site, and never
 * on Free (w4/m728). True while the type is still unknown.
 */
export function showsRequestMetrics(service: MetricsPageService): boolean {
  return (
    service == null ||
    (isWebServiceType(service.type) && !showsFreeMetricsCard(service))
  );
}

/**
 * Render's `hasBandwidthOnly` (w4/766): the page's only chart is Outbound
 * Bandwidth, a Free service's or a static site's, and its range picker then
 * leaves out the three shortest ranges (`BANDWIDTH_ONLY_RANGE_PRESETS`). A
 * cron job's page draws bandwidth alone too, but Render's `CronJobMetrics`
 * keeps the full list.
 */
export function hasBandwidthOnlyMetrics(service: MetricsPageService): boolean {
  return (
    service != null &&
    (isStaticSiteType(service.type) || showsFreeMetricsCard(service))
  );
}

/** Render's "No activity to show" window after a service is created. */
const NEW_SERVICE_MS = 30 * 60 * 1000;

/**
 * Why a service's Metrics charts have no data, when the page can tell, in
 * Render's order (its `ServiceMetrics` `renderEmpty`, read 2026-12-09,
 * w6/m870): a service created under 30 minutes ago has `new`, Render's "No
 * activity to show"; else a manually suspended one (Render's `User`
 * suspender) has `suspended`, "Metrics aren't available for suspended
 * services". Render's `CronJobMetrics` has the first only. Null keeps the
 * default empty state.
 */
export function serviceMetricsEmptyKind(
  service:
    | {
        type: string;
        createdAt?: string | null;
        manuallySuspended?: boolean;
      }
    | null
    | undefined,
  nowMs: number,
): "new" | "suspended" | null {
  if (service == null) return null;
  const createdMs = service.createdAt ? Date.parse(service.createdAt) : NaN;
  if (nowMs - createdMs < NEW_SERVICE_MS) return "new";
  return service.manuallySuspended && !isCronType(service.type)
    ? "suspended"
    : null;
}
