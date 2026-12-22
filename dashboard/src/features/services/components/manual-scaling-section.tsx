import { useState } from "react";
import { Loader2 } from "lucide-react";
import { Button } from "@/common/components/ui/button";
import { Card, CardContent } from "@/common/components/ui/card";
import { ManualScalingHeader } from "@/features/services/components/scaling-frames";
import { useTranslations } from "@/common/hooks/use-translations";
import { PermissionTooltip } from "@/features/capabilities/components/permission-tooltip";
import { useCapabilityGate } from "@/features/capabilities/hooks/use-capability-gate";
import { useScaleService } from "@/features/services/hooks/use-scale-service";
import { scalingPlanState } from "@/features/services/lib/autoscaling-lock";
import {
  INSTANCE_MAX,
  INSTANCE_MIN,
  SliderInput,
} from "@/features/services/components/autoscaling-section";

export interface ManualScalingSectionProps {
  serviceId: string;
  /** Current spec.replicas — the parent mounts this card only once loaded. */
  replicas: number;
  /** Saved Render plan spelling (`spec.tier`) — "free" caps at one instance. */
  plan?: string | null;
  /** Running Render plan spelling (`App.RunningTier`), distinct during a save-only plan change. */
  runningPlan?: string | null;
  /** A deploy in flight already carries the saved plan (`undeployedChangesApplying`), so no other deploy is asked for. */
  deployApplying?: boolean;
}

/**
 * Render's "Manual Scaling" card on the Compute page (w7/m43): a fixed
 * instance count via slider + numeric input, saved through the same
 * `scaleService` verb REST/MCP use. The Compute page mounts it only while
 * autoscaling is off (Render's mutual exclusion) and only for service types
 * with a replica concept — supersedes the w5/m16 Settings stepper, whose
 * placement followed a docs-fallback guess the live capture corrected
 * (docs/render-artifacts/manual-scaling.md).
 */
export function ManualScalingSection({
  serviceId,
  replicas,
  plan,
  runningPlan,
  deployApplying,
}: ManualScalingSectionProps) {
  const { t } = useTranslations();
  const { scaleService, busy } = useScaleService();
  const { denied: createDenied, reason: createReason } =
    useCapabilityGate("canCreate");
  // Render offers no free horizontal scaling: both the running and saved plans
  // must be paid to scale past 1 instance (w6/m118, w6/m795).
  const { canScale, pendingPaidDeploy, pendingFreeDeploy } = scalingPlanState(
    plan,
    runningPlan,
  );
  const isFree = !canScale;
  const maxInstances = isFree ? 1 : INSTANCE_MAX;
  // null = no local edit; fall through to the live count (the same null-draft
  // idiom as the autoscaling card), so an external replica change — another
  // tab, REST, the autoscaler — shows through while the form is pristine.
  const [draft, setDraft] = useState<number | null>(null);
  const [numberPending, setNumberPending] = useState(false);

  const value = draft ?? replicas;
  const dirty = draft != null && draft !== replicas;

  async function handleSave() {
    if (draft == null || createDenied) return;
    const accepted = await scaleService(serviceId, draft);
    // Mutation success means the desired count was accepted; Apollo updates the
    // cached spec.replicas selection, while operator/Deployment convergence is
    // still asynchronous. Preserve a rejected draft so the user can retry.
    if (accepted) setDraft(null);
  }

  return (
    <Card>
      <ManualScalingHeader
        isFree={isFree}
        pendingPaidDeploy={pendingPaidDeploy}
        pendingFreeDeploy={pendingFreeDeploy}
        deployApplying={deployApplying}
      />
      <CardContent>
        {/* The count control keeps a control's measure on a wide screen:
            stretched across the card, the slider ran ~1000px and put the
            value a screen-width from its Save. */}
        <div className="max-w-xl space-y-3">
          <p className="text-sm font-medium">
            {t("services.scalingManualInstances")}
          </p>
          {createReason ? (
            <p className="text-muted-foreground text-sm">{createReason}</p>
          ) : null}
          <SliderInput
            id="manual-instances"
            label={t("services.scalingManualInstances")}
            value={value}
            min={INSTANCE_MIN}
            max={maxInstances}
            // Free caps at one instance, so there is nothing to choose: leave
            // the count visible but inert rather than accepting an edit the
            // plan will refuse.
            disabled={busy || isFree || createDenied}
            onChange={setDraft}
            onPendingChange={setNumberPending}
          />
          <PermissionTooltip reason={createReason}>
            <Button
              size="sm"
              disabled={
                !(dirty || numberPending) || busy || isFree || createDenied
              }
              onClick={() => void handleSave()}
            >
              {busy ? (
                <Loader2 className="animate-spin" />
              ) : (
                t("services.scalingSaveChanges")
              )}
            </Button>
          </PermissionTooltip>
        </div>
      </CardContent>
    </Card>
  );
}
