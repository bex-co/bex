import { useEffect, useRef, type ReactNode } from "react";
import { Link, useLocation } from "@tanstack/react-router";
import { ComputePlanSection } from "@/features/services/components/compute-plan-section";
import { AutoscalingSection } from "@/features/services/components/autoscaling-section";
import { ManualScalingSection } from "@/features/services/components/manual-scaling-section";
import {
  DISK_SCALING_LINK_CLASS,
  DiskScalingNoticeFrame,
  ManualScalingSkeleton,
} from "@/features/services/components/scaling-frames";
import { ScalingRecentMetrics } from "@/features/services/components/scaling-recent-metrics";
import { useAutoscaling } from "@/features/services/hooks/use-autoscaling";
import { useCachedServiceType } from "@/features/services/hooks/use-cached-service-type";
import { useServer } from "@/features/services/hooks/use-server";
import { useWorkspace } from "@/features/workspaces/context";
import { useTranslations } from "@/common/hooks/use-translations";
import { ActivityGate } from "@/features/capabilities/components/activity-gate";
import { scalingPlanState } from "@/features/services/lib/autoscaling-lock";
import { supportsScaling } from "@/features/services/lib/service-type";
import {
  deployAppliesSavedPlan,
  runsInstances,
} from "@/features/services/lib/status";
import {
  AUTOSCALING_ANCHOR,
  MANUAL_SCALING_ANCHOR,
} from "@/features/services/lib/compute-page";
import { ServiceComputeSkeleton } from "@/common/components/route-skeletons";

/** Mounted only while the server read is missing; the list cache may know the type. */
function CachedServiceComputeSkeleton({ serviceId }: { serviceId: string }) {
  return (
    <ServiceComputeSkeleton serviceType={useCachedServiceType(serviceId)} />
  );
}

/**
 * A service's Compute page, as Render's dashboard has had since 2026-08-26
 * (w6/m483, docs/render-artifacts/compute-page.md): the Compute section (the
 * compute plan, with Edit), then — for web, private and background worker
 * services — Render's scaling sections as its live Scaling page drew them
 * (w7/m43): Autoscaling ⊕ Manual Scaling (mutually exclusive — the manual
 * section shows exactly while autoscaling is off), then Recent Metrics. A cron
 * job has no Compute page: its URL lands on its Settings' Compute section, the
 * same ComputePlanSection (w3/m554).
 *
 * Gated on the server query: the plan editor seeds its selection from the
 * current plan, and a type-shaped skeleton holds the frame until it resolves.
 * Exported taking `serviceId` as a prop so a routing test can mount it without
 * the file Route's param context.
 */
export function ServiceComputePage({ serviceId }: { serviceId: string }) {
  const { t } = useTranslations();
  // The layout polls this shared Server document for the header and Compute.
  const {
    service,
    loading,
    autoscaling: observedConfig,
  } = useServer(serviceId, {
    poll: false,
  });
  const scalable = service != null && supportsScaling(service);
  const hasDisk = Boolean(service?.hasDisk);
  // One hook instance for the page: the card renders from it and the manual
  // card's exclusion gate reads it, so `saving`/`enabled` can never disagree.
  // It starts with the service read and stops once the type or an attached
  // disk rules scaling out.
  const autoscaling = useAutoscaling(serviceId, {
    skip: service != null && (!scalable || hasDisk),
    observedConfig,
  });
  const { currentWorkspace } = useWorkspace();

  const { canScale } = scalingPlanState(service?.plan, service?.runningPlan);
  const deployApplying = service != null && deployAppliesSavedPlan(service);

  if (!service && loading) {
    return <CachedServiceComputeSkeleton serviceId={serviceId} />;
  }

  return (
    <div className="space-y-6">
      <ComputePlanSection
        serviceId={serviceId}
        currentPlan={service?.plan ?? null}
        runningPlan={service?.runningPlan ?? null}
        deployApplying={deployApplying}
        serviceType={service?.type ?? null}
        instances={service?.replicas ?? 1}
        autoscalingEnabled={autoscaling.enabled}
        preDeployCommand={service?.preDeployCommand ?? null}
        title={t("services.planPickerTitle")}
      />
      {scalable ? (
        <>
          {hasDisk ? (
            // Render replaces both scaling cards with an informative notice on
            // a disk-backed service (docs/render-artifacts/manual-scaling.md,
            // w4/753): the API refuses both autoscaling and >1 instance.
            <AnchoredSectionSlot anchor={MANUAL_SCALING_ANCHOR}>
              <DiskScalingNoticeFrame
                testId="scaling-disk-notice"
                link={
                  <Link
                    to="/services/$serviceId/disk"
                    params={{ serviceId }}
                    className={DISK_SCALING_LINK_CLASS}
                  >
                    {t("services.scalingDiskChangeSettings")}
                  </Link>
                }
              />
            </AnchoredSectionSlot>
          ) : (
            <>
              <AnchoredSectionSlot anchor={AUTOSCALING_ANCHOR}>
                <AutoscalingSection
                  autoscaling={autoscaling}
                  instances={service.replicas ?? 1}
                  runningInstances={service.runningInstances ?? null}
                  plan={service.plan}
                  runningPlan={service.runningPlan}
                  deployApplying={deployApplying}
                  workspacePlan={currentWorkspace?.plan}
                />
              </AnchoredSectionSlot>
              <AnchoredSectionSlot anchor={MANUAL_SCALING_ANCHOR}>
                {/* Reserve the manual card's slot at its own geometry while
                    autoscaling state resolves, so nothing shifts when it
                    settles (w9/m63 t003, w4/688). */}
                {autoscaling.loading ? (
                  <ManualScalingSkeleton
                    plan={service.plan}
                    runningPlan={service.runningPlan}
                    deployApplying={deployApplying}
                  />
                ) : !autoscaling.enabled || !canScale ? (
                  <ManualScalingSection
                    serviceId={serviceId}
                    replicas={service.replicas ?? 1}
                    plan={service.plan}
                    runningPlan={service.runningPlan}
                    deployApplying={deployApplying}
                  />
                ) : null}
              </AnchoredSectionSlot>
            </>
          )}
          {/* Service metrics: left out for a role that may not view
              them (w9/m621). */}
          <ActivityGate fallback={null}>
            <ScalingRecentMetrics
              serviceId={serviceId}
              runsInstances={runsInstances(service)}
            />
          </ActivityGate>
        </>
      ) : null}
    </div>
  );
}

/**
 * A Compute section anchor (`#autoscaling`, `#manual-scaling`). It draws
 * nothing while its section is hidden, and scrolls itself into view once when
 * the URL names it, because the section mounts after the service read the
 * router's own hash scroll ran before.
 */
function AnchoredSectionSlot({
  anchor,
  children,
}: {
  anchor: string;
  children: ReactNode;
}) {
  const ref = useRef<HTMLDivElement>(null);
  const scrolled = useRef(false);
  const named = useLocation({
    select: (location) => location.hash === anchor,
  });
  const shown = children != null;
  useEffect(() => {
    if (shown && named && !scrolled.current) {
      scrolled.current = true;
      ref.current?.scrollIntoView();
    }
  }, [shown, named]);
  if (!shown) return null;
  return (
    <div ref={ref} id={anchor} className="scroll-mt-6">
      {children}
    </div>
  );
}
