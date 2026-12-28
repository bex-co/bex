import type { Translate } from "../../common/vocabulary";
import type { MobileServiceSupervisionQuery } from "../../generated-graphql";
import { isLifecycleSuspended } from "./lifecycle";

type Service = NonNullable<MobileServiceSupervisionQuery["service"]>;

const INSTANCE_TYPES = ["web_service", "private_service", "background_worker"];

/** Whether a service of this type has instances. A static site is served from
 * the object store, and a cron job runs nothing between its runs. */
export function hasInstances(type: string | null | undefined): boolean {
  return INSTANCE_TYPES.includes(type ?? "");
}

/** Whether a service's page shows CPU and memory. Render shows neither for a
 * Free instance, nor does the dashboard (`metricsSections`). */
export function hasInstanceMetrics(
  service: Pick<Service, "type" | "runningPlan"> | undefined,
): boolean {
  return hasInstances(service?.type) && service?.runningPlan !== "free";
}

/** How many instances run now, in the words of the dashboard's header
 * (`instancesFact` in its service-detail-header.tsx): none before a first
 * release is live, and none while suspended or asleep, with the number it
 * returns to. */
export function instancesFact(
  service: Pick<
    Service,
    | "type"
    | "phase"
    | "suspended"
    | "replicas"
    | "runningInstances"
    | "runningPlan"
    | "revision"
  >,
  t: Translate,
): string {
  if (service.replicas == null) return "—";
  if (!service.revision) return "0";
  const n = String(service.replicas);
  if (isLifecycleSuspended(service.suspended))
    return t("service.instancesSuspended", { n });
  if (service.phase?.toLowerCase() === "hibernated") {
    // Only a Free web service wakes by itself.
    return service.type === "web_service" && service.runningPlan === "free"
      ? t("service.instancesSleeping", { n })
      : "0";
  }
  return String(service.runningInstances ?? service.replicas);
}
