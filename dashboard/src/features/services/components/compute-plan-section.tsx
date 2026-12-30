import { useId, useRef, useState, type RefObject } from "react";
import { Pencil } from "lucide-react";
import { Button } from "@/common/components/ui/button";
import { SkeletonText } from "@/common/components/ui/skeleton";
import { useFocusNext } from "@/common/hooks/use-focus-next";
import { useTranslations } from "@/common/hooks/use-translations";
import { PermissionTooltip } from "@/features/capabilities/components/permission-tooltip";
import { useCapabilityGate } from "@/features/capabilities/hooks/use-capability-gate";
import { InstanceTypePicker } from "@/features/services/components/instance-type-picker";
import {
  ComputePlanRowFrame,
  ComputePlanSectionFrame,
} from "@/features/services/components/compute-plan-frames";
import { ComputePlanSummary } from "@/features/services/components/instance-type-row";
import { useInstanceTypes } from "@/features/services/hooks/use-instance-types";
import { legacyFreeNotice } from "@/features/services/lib/instance-type";
import { isStaticSiteType } from "@/features/services/lib/service-type";

export interface ComputePlanSectionProps {
  serviceId: string;
  /** The App's saved plan (Render spelling); null while the service is unknown. */
  currentPlan: string | null;
  /** The App's currently running plan (`App.RunningTier`), distinct while a save-only plan waits for deploy. */
  runningPlan?: string | null;
  /** A deploy in flight already carries the saved plan (`deployAppliesSavedPlan`), so no other deploy is asked for. */
  deployApplying?: boolean;
  /** The service's type — a paid-only type is never offered Free. */
  serviceType: string | null;
  /** Current manual instance count; > 1 without autoscaling adds Additional instances to the review (w3/132). */
  instances?: number;
  /** Autoscaling is on; Render's review shows the Compute plan line alone. */
  autoscalingEnabled?: boolean;
  /** The service's pre-deploy command, which a move to Free clears (w4/762). */
  preDeployCommand?: string | null;
  /** Card heading override; defaults to "Compute" (Cron Job Settings keeps the default, while the Compute tab passes "Compute plan" under the layout's Compute heading, w3-routine/208). */
  title?: string;
}

/**
 * The Compute page's first section (w6/m483): "Under Compute, click Edit …
 * Select a new compute plan and click Save" (render.com/docs/compute-plans,
 * docs/render-artifacts/compute-page.md). It shows the current plan with an
 * Edit button; Edit opens the plan cards in place, and Cancel or a saved
 * change closes them again. A change that starts a deploy opens it, as on Render
 * (w7/m1098). The legacy-Free notice for a paid-only service
 * stays above both states, since it is about the current plan. A static site
 * runs no instance and has no plan to edit (w4/840).
 */
export function ComputePlanSection({
  serviceId,
  currentPlan,
  runningPlan = null,
  deployApplying = false,
  serviceType,
  instances = 1,
  autoscalingEnabled = false,
  preDeployCommand = null,
  title,
}: ComputePlanSectionProps) {
  const { t } = useTranslations();
  const [editing, setEditing] = useState(false);
  const editRef = useRef<HTMLButtonElement>(null);
  const focusNext = useFocusNext();
  const noticeId = useId();
  const hasNotice = legacyFreeNotice(serviceType, currentPlan) !== null;

  return (
    <ComputePlanSectionFrame
      serviceType={serviceType}
      currentPlan={currentPlan}
      noticeId={noticeId}
      title={title}
    >
      {serviceType !== null && isStaticSiteType(serviceType) ? (
        // bex-api refuses a static site a plan (w4/840): its Compute page
        // says so, with no Edit to open a chooser whose save would fail.
        <ComputePlanRowFrame
          summary={
            <p className="text-sm text-muted-foreground">
              {t("services.computeStaticSiteNoPlan")}
            </p>
          }
          action={null}
        />
      ) : editing ? (
        <InstanceTypePicker
          serviceId={serviceId}
          currentPlan={currentPlan}
          serviceType={serviceType}
          instances={instances}
          autoscalingEnabled={autoscalingEnabled}
          preDeployCommand={preDeployCommand}
          onDone={() => {
            setEditing(false);
            focusNext(() => editRef.current);
          }}
          focusOnOpen
          describedBy={hasNotice ? noticeId : undefined}
        />
      ) : (
        <CurrentComputePlan
          editRef={editRef}
          plan={currentPlan}
          onEdit={() => setEditing(true)}
        />
      )}
      {runningPlan && currentPlan && runningPlan !== currentPlan ? (
        <PendingComputePlan
          runningPlan={runningPlan}
          savedPlan={currentPlan}
          deployApplying={deployApplying}
        />
      ) : null}
    </ComputePlanSectionFrame>
  );
}

/**
 * The plan the service runs and when the saved one replaces it. The plan list
 * names both, so bars stand in for the line until the list answers; a raw plan
 * id shows only for a plan the list does not have.
 */
function PendingComputePlan({
  runningPlan,
  savedPlan,
  deployApplying,
}: {
  runningPlan: string;
  savedPlan: string;
  deployApplying: boolean;
}) {
  const { t } = useTranslations();
  const { byID, loading } = useInstanceTypes();
  const running = byID(runningPlan);
  const saved = byID(savedPlan);
  const text = t(
    deployApplying
      ? "services.computePlanApplyingDeploy"
      : "services.computePlanPendingDeploy",
    {
      runningPlan: running?.name ?? runningPlan,
      savedPlan: saved?.name ?? savedPlan,
    },
  );
  return (
    <p
      data-testid="compute-plan-pending-deploy"
      className="text-sm text-muted-foreground"
    >
      {loading && !(running && saved) ? (
        <SkeletonText>{text}</SkeletonText>
      ) : (
        text
      )}
    </p>
  );
}

/** The collapsed section: the plan row and its Edit button, Render's layout. */
function CurrentComputePlan({
  editRef,
  plan,
  onEdit,
}: {
  editRef: RefObject<HTMLButtonElement | null>;
  plan: string | null;
  onEdit: () => void;
}) {
  const { t } = useTranslations();
  const { denied, reason } = useCapabilityGate("canCreate");
  return (
    <ComputePlanRowFrame
      summary={<ComputePlanSummary plan={plan} />}
      action={
        <PermissionTooltip reason={reason}>
          <Button
            ref={editRef}
            variant="outline"
            size="sm"
            disabled={denied}
            onClick={onEdit}
          >
            <Pencil />
            {t("services.computePlanEdit")}
          </Button>
        </PermissionTooltip>
      }
    />
  );
}
