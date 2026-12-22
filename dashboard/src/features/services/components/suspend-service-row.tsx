import { Loader2, Pause, Play } from "lucide-react";
import { Button } from "@/common/components/ui/button";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/common/components/ui/tooltip";
import { SECTION_NAVIGATION_TARGET_CLASS } from "@/common/components/section-navigation";
import { useTranslations } from "@/common/hooks/use-translations";
import {
  deriveServiceType,
  SERVICE_TYPE_LABEL,
} from "@/features/services/lib/service-type";
import { platformLocked } from "@/features/services/lib/status";
import { PermissionTooltip } from "@/features/capabilities/components/permission-tooltip";
import { useServerActions } from "@/features/capabilities/hooks/use-resource-actions";
import { projectionReason } from "@/features/capabilities/lib/resource-actions";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import { cn } from "@/common/lib/utils/utils";
import { ResumeServiceButton } from "@/features/services/components/resume-service-button";
import {
  useSuspendServiceDialog,
  type ServiceLifecycleControlProps,
} from "@/features/services/hooks/use-suspend-service-dialog";

/**
 * Render's Suspend <Type>, or while suspended Resume <Type>, the second button
 * of Settings' "Delete or suspend" group (w1/m1200). It carries the `#suspend`
 * anchor the header's suspended notice and the Shell's Resume link use.
 *
 * Suspend is Render's critical-ghost button with the suspend icon, in a tooltip
 * reading "You will not be billed for suspended services." while it is enabled
 * and idle. It opens Render's "Suspend <Type>" dialog
 * (useSuspendServiceDialog). Resume is Render's secondary button, which
 * resumes on the click (ResumeServiceButton). Both follow serverActions
 * (w6/m143). Neither is drawn while a platform hold locks the service, as on
 * Render (platformLocked, w1/294).
 */
export function SuspendServiceRow({
  service,
  pending,
  onRun,
}: ServiceLifecycleControlProps) {
  const { t } = useTranslations();
  const typeLabel = t(SERVICE_TYPE_LABEL[deriveServiceType(service.type)]);
  if (platformLocked(service)) return null;
  return (
    <span
      id="suspend"
      data-slot="suspend-row"
      className={cn("inline-flex", SECTION_NAVIGATION_TARGET_CLASS)}
    >
      {service.suspended ? (
        <ResumeServiceButton
          service={service}
          pending={pending}
          onRun={onRun}
          variant="secondary"
          icon={<Play aria-hidden="true" />}
          label={t("services.resumeServiceType", { type: typeLabel })}
        />
      ) : (
        <SuspendServiceButton
          service={service}
          pending={pending}
          onRun={onRun}
          label={t("services.suspendServiceType", { type: typeLabel })}
        />
      )}
    </span>
  );
}

function SuspendServiceButton({
  service,
  pending,
  onRun,
  label,
}: ServiceLifecycleControlProps & { label: string }) {
  const { t } = useTranslations();
  const { currentWorkspaceId } = useWorkspace();
  const serverActions = useServerActions(service.id, service.suspended);
  const permissionReason = projectionReason(
    serverActions,
    currentWorkspaceId,
    service.id,
    "suspend",
    t,
  );
  const { busy, openDialog, dialog } = useSuspendServiceDialog({
    service,
    pending,
    onRun,
    permissionReason,
  });

  const button = (
    <Button
      variant="ghost"
      className="text-destructive hover:bg-destructive/10 hover:text-destructive"
      onClick={openDialog}
      disabled={busy || !!permissionReason}
    >
      {busy && pending === "suspend" ? (
        <Loader2 className="animate-spin" />
      ) : (
        <Pause aria-hidden="true" />
      )}
      {label}
    </Button>
  );

  return (
    <>
      {permissionReason ? (
        <PermissionTooltip reason={permissionReason}>
          {button}
        </PermissionTooltip>
      ) : busy ? (
        button
      ) : (
        // Render's dark tooltip, shown while the button is enabled and idle.
        <Tooltip>
          <TooltipTrigger asChild>{button}</TooltipTrigger>
          <TooltipContent className="min-w-[200px] text-center">
            {t("services.suspendNotBilled")}
          </TooltipContent>
        </Tooltip>
      )}

      {dialog}
    </>
  );
}
