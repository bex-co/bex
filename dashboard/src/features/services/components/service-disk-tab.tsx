import { DiskSection } from "@/features/services/components/disk-section";
import { useServer } from "@/features/services/hooks/use-server";
import { deployAppliesSavedPlan } from "@/features/services/lib/status";

/**
 * The Disk tab: a service's under `/services` and a static site's under
 * `/static` (w4/840), where DiskSection explains that its type has no disk.
 */
export function ServiceDiskTab({ serviceId }: { serviceId: string }) {
  const { service, autoscaling } = useServer(serviceId);
  return (
    // No padding of its own: the detail layout's tab column already pads,
    // and a second inset made Disk the one tab narrower than its siblings.
    <DiskSection
      serviceId={serviceId}
      plan={service?.plan ?? null}
      runningPlan={service?.runningPlan ?? null}
      deployApplying={service != null && deployAppliesSavedPlan(service)}
      serviceType={service?.type ?? null}
      numInstances={service?.replicas ?? 1}
      autoscalingEnabled={autoscaling?.enabled ?? false}
    />
  );
}
