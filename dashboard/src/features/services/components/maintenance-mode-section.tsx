import { useState } from "react";
import {
  Card,
  CardHeader,
  CardTitle,
  CardDescription,
} from "@/common/components/ui/card";
import { Switch } from "@/common/components/ui/switch";
import { Label } from "@/common/components/ui/label";
import { ConfirmDialog } from "@/common/components/confirm-dialog";
import { SudoCommandField } from "@/common/components/sudo-command-field";
import { useTranslations } from "@/common/hooks/use-translations";
import { sudoCommandMatches } from "@/common/lib/sudo-command";
import { useMaintenanceMode } from "@/features/services/hooks/use-maintenance-mode";
import { EditableFieldRow } from "@/features/services/components/editable-field-row";
import {
  PaidOnlyCardContent,
  PaidOnlyFooter,
} from "@/features/services/components/paid-only-section";
import type { MaintenanceModeView } from "@/features/services/types";
import { PermissionTooltip } from "@/features/capabilities/components/permission-tooltip";
import { useCapabilityGate } from "@/features/capabilities/hooks/use-capability-gate";
import { useServerActions } from "@/features/capabilities/hooks/use-resource-actions";
import { projectionReason } from "@/features/capabilities/lib/resource-actions";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import { runningPlanOf } from "@/features/services/lib/instance-type";
import { serviceSudoPhrase } from "@/features/services/lib/service-type";
import { maintenanceModeEligible } from "@/features/services/lib/settings-sections";

export interface MaintenanceModeSectionProps {
  serviceId: string;
  /** The name as stored: the typed command is made of it. */
  serviceName: string;
  /** Render exposes maintenance mode only on paid web-service plans. */
  plan?: string | null;
  /** The plan the instances run (GraphQL `runningPlan`), which must be paid
   *  too, as maintenance mode takes effect at once (w5/m928). */
  runningPlan?: string | null;
  /** A deploy in flight already carries the saved plan (`deployAppliesSavedPlan`), so no other deploy is asked for. */
  deployApplying?: boolean;
  /** Current spec.maintenanceMode; null while the detail query is still loading. */
  maintenanceMode: MaintenanceModeView | null;
}

/**
 * Settings section for w1/m37's Maintenance Mode: a toggle that takes the
 * service offline behind an interstitial page without suspending it, plus an
 * optional custom-page URL. Either direction asks for Render's `sudo
 * maintenance web service <name>` first (w6/491). web_service only; the
 * Settings page gates rendering by type. The switch, in both directions,
 * follows the service's toggle_maintenance_mode decision, so in a protected
 * environment a Developer reads Render's "This action is limited to admins."
 * instead of a 403 after confirming (w4/725). The page URL toggles nothing;
 * like every service setting it is can_create, so a Contributor reads the
 * role's reason under it (w9/m619). On a Free plan it is Render's paid-only
 * section: both rows dimmed and inert under "Maintenance mode is only
 * available for paid instances." and Upgrade (w1/m1126). A paid plan saved on
 * a service whose instances still run Free holds the switch off, with the
 * deploy as the way out, until that deploy applies it (w5/m928).
 */
export function MaintenanceModeSection({
  serviceId,
  serviceName,
  plan,
  runningPlan,
  deployApplying = false,
  maintenanceMode,
}: MaintenanceModeSectionProps) {
  const { t } = useTranslations();
  const { setMaintenanceMode, busy } = useMaintenanceMode();
  const { currentWorkspaceId } = useWorkspace();
  const serverActions = useServerActions(serviceId);
  const { denied: createDenied, reason: createReason } =
    useCapabilityGate("canCreate");
  const enabled = maintenanceMode?.enabled ?? false;
  const eligible = maintenanceModeEligible(plan);
  // A paid plan saved on Free-running instances (w6/m609) turns it on only
  // after the deploy that applies it, as bex-api refuses before then
  // (w5/m928); turning it off stays open.
  const awaitsPaidDeploy =
    eligible && !enabled && runningPlanOf({ plan, runningPlan }) === "free";
  // The paid-only footer already explains a free service's disabled switch,
  // and the pending-plan line one held for its deploy. That is the state the
  // row's paid_plan_required names, whose shared copy is the shell's, so the
  // projection's reason is read only outside both.
  const toggleReason =
    eligible && !awaitsPaidDeploy
      ? projectionReason(
          serverActions,
          currentWorkspaceId,
          serviceId,
          "toggle_maintenance_mode",
          t,
        )
      : undefined;
  // A check still running disables the switch; only a settled refusal replaces
  // the hint, so the line does not flicker.
  const refusal =
    serverActions.status === "checking" ? undefined : toggleReason;
  const current = maintenanceMode?.uri ?? "";
  const [confirmOpen, setConfirmOpen] = useState(false);
  // What the confirmation turns the mode to, kept while the dialog fades out.
  const [target, setTarget] = useState(false);
  const [typed, setTyped] = useState("");
  const phrase = serviceSudoPhrase("maintenance", {
    type: "web_service",
    name: serviceName,
  });
  const confirmTitle = t(
    target
      ? "services.maintenanceModeEnableAction"
      : "services.maintenanceModeDisableAction",
  );

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t("services.maintenanceModeTitle")}</CardTitle>
        <CardDescription>
          {t("services.maintenanceModeDescription")}
        </CardDescription>
      </CardHeader>
      <PaidOnlyCardContent gated={!eligible} className="space-y-4">
        <div className="flex items-center justify-between gap-4">
          <div>
            <Label htmlFor="maintenance-mode-switch" className="text-sm">
              {enabled
                ? t("services.maintenanceModeEnabled")
                : t("services.maintenanceModeDisabled")}
            </Label>
            <p className="text-muted-foreground mt-1 text-sm">
              {awaitsPaidDeploy
                ? t(
                    deployApplying
                      ? "services.maintenanceModeApplyingPaidPlan"
                      : "services.maintenanceModePendingPaidPlan",
                  )
                : (refusal ?? t("services.maintenanceModeSwitchHint"))}
            </p>
          </div>
          <PermissionTooltip reason={toggleReason}>
            <Switch
              id="maintenance-mode-switch"
              checked={enabled}
              disabled={busy || !eligible || awaitsPaidDeploy || !!toggleReason}
              onCheckedChange={(checked) => {
                setTarget(checked);
                setConfirmOpen(true);
              }}
              aria-label={t("services.maintenanceModeToggleLabel")}
            />
          </PermissionTooltip>
        </div>

        <EditableFieldRow
          label={t("services.maintenanceModeUriLabel")}
          hint={t("services.maintenanceModeUriHint")}
          value={current}
          editLabel={t("services.maintenanceModeUriEdit")}
          placeholder={t("services.maintenanceModeUriPlaceholder")}
          mono
          busy={busy}
          // The paid-only footer already explains the paid-plan requirement,
          // so the disabled URL field needs no duplicate reason; a role that
          // cannot change settings reads its own.
          disabled={!eligible || createDenied}
          disabledReason={eligible ? createReason : undefined}
          // Changing the URL re-applies with the current on/off state; the URL
          // edit never itself flips maintenance mode.
          onSave={(value) =>
            setMaintenanceMode(serviceId, enabled, value, "uri")
          }
        />
      </PaidOnlyCardContent>
      {eligible ? null : (
        <PaidOnlyFooter
          serviceId={serviceId}
          message={t("services.maintenanceModePaidOnly")}
        />
      )}

      <ConfirmDialog
        open={confirmOpen}
        onOpenChange={(open) => {
          setConfirmOpen(open);
          if (!open) setTyped("");
        }}
        title={confirmTitle}
        description={t(
          target
            ? "services.maintenanceModeEnableBody"
            : "services.maintenanceModeDisableBody",
        )}
        cancelLabel={t("services.confirmCancel")}
        confirmLabel={confirmTitle}
        confirmDisabled={!sudoCommandMatches(typed, phrase)}
        onConfirm={() => void setMaintenanceMode(serviceId, target, current)}
      >
        <SudoCommandField
          id="maintenance-mode-confirm"
          promptKey="services.suspendConfirmPrompt"
          phrase={phrase}
          value={typed}
          onValueChange={setTyped}
          hideLabel
        />
      </ConfirmDialog>
    </Card>
  );
}
