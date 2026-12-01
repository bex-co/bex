import {
  isCronType,
  isStaticSiteType,
} from "@/features/services/lib/service-type";

/**
 * The Free compute tier's limits (lego/types/tiers/tiers.yaml: `cpu: 100m`,
 * `memory: 512Mi`, Render's Free 0.1 CPU and 512 MB), which the Free card's
 * greyed charts name beside "Limit" as Render's does from the plan. Pinned to
 * that file by a test.
 */
export const FREE_PLAN_CPU_CORES = 0.1;
export const FREE_PLAN_MEMORY_BYTES = 512 * 1024 ** 2;

/**
 * Whether a service's Metrics page is Render's Free one (w4/m728): its
 * `ServiceMetrics` reads `isFree` (the plan is named Free) and then draws no
 * Application Metrics, Total Requests or Response Times, only Outbound
 * Bandwidth and the greyed Application Metrics card with its upgrade banner.
 * A static site keeps its own page, and a cron job has Render's
 * `CronJobMetrics`, which has no Free branch.
 */
export function showsFreeMetricsCard(
  service: { type: string; plan?: string | null } | null | undefined,
): boolean {
  return (
    service != null &&
    service.plan === "free" &&
    !isStaticSiteType(service.type) &&
    !isCronType(service.type)
  );
}
