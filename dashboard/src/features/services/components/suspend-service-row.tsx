import { useState } from "react";
import { Loader2, Pause, Play } from "lucide-react";
import { ConfirmDialog } from "@/common/components/confirm-dialog";
import { Button } from "@/common/components/ui/button";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/common/components/ui/tooltip";
import { SECTION_NAVIGATION_TARGET_CLASS } from "@/common/components/section-navigation";
import { SudoCommandField } from "@/common/components/sudo-command-field";
import { useTranslations } from "@/common/hooks/use-translations";
import { PLACEHOLDER_SENTINEL } from "@/common/lib/i18n-placeholder";
import {
  deriveServiceType,
  SERVICE_TYPE_LABEL,
  serviceSudoPhrase,
} from "@/features/services/lib/service-type";
import type { ServiceView, LifecycleAction } from "@/features/services/types";
import type { ProtectedActionResult } from "@/features/services/lib/protected-confirmation";
import { PermissionTooltip } from "@/features/capabilities/components/permission-tooltip";
import { ConfirmGateStatus } from "@/features/capabilities/components/confirm-gate-status";
import { useServerActions } from "@/features/capabilities/hooks/use-resource-actions";
import {
  useBoundActionConfirm,
  type ActionConfirmBinding,
} from "@/features/capabilities/hooks/use-bound-action-confirm";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import { projectionReason } from "@/features/capabilities/lib/resource-actions";
import { cn } from "@/common/lib/utils/utils";
import { NamedToast } from "@/features/services/components/named-toast";
import { ResumeServiceButton } from "@/features/services/components/resume-service-button";

export interface SuspendServiceRowProps {
  service: ServiceView;
  pending: LifecycleAction | null;
  onRun: (
    action: LifecycleAction,
    service: ServiceView,
    confirmation?: string,
  ) => Promise<ProtectedActionResult>;
}

/**
 * Render's Suspend <Type>, or while suspended Resume <Type>, the second button
 * of Settings' "Delete or suspend" group (w1/m1200). It carries the `#suspend`
 * anchor the header's suspended notice and the Shell's Resume link use.
 *
 * Suspend is Render's critical-ghost button with the suspend icon, in a tooltip
 * reading "You will not be billed for suspended services." while it is enabled
 * and idle. It opens Render's "Suspend <Type>" dialog, "Please confirm you
 * would like to suspend <name>.", whose confirm waits for the exact "sudo
 * suspend <type words> <name>"; a protected environment's server-issued phrase
 * replaces it in the same dialog when the server asks. Resume is Render's
 * secondary button, which resumes on the click (ResumeServiceButton). Both
 * follow serverActions (w6/m143), and a confirmation is rechecked before it
 * dispatches (w4/m159).
 */
export function SuspendServiceRow({
  service,
  pending,
  onRun,
}: SuspendServiceRowProps) {
  const { t } = useTranslations();
  const typeLabel = t(SERVICE_TYPE_LABEL[deriveServiceType(service.type)]);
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
}: SuspendServiceRowProps & { label: string }) {
  const { t } = useTranslations();
  const { currentWorkspaceId } = useWorkspace();
  const serverActions = useServerActions(service.id, service.suspended);
  const {
    pending: confirmBinding,
    blockedReason,
    openConfirm,
    clearConfirm,
    recheckBeforeDispatch,
    isIntentCurrent,
  } = useBoundActionConfirm({ resourceId: service.id });
  const [typed, setTyped] = useState("");
  // The phrase a protected environment issued for the open confirmation; it
  // replaces Render's own until the dialog closes.
  const [storedRequired, setRequired] = useState<{
    binding: ActionConfirmBinding;
    confirmation: string;
  } | null>(null);
  const requiredConfirmation =
    storedRequired?.binding === confirmBinding
      ? storedRequired.confirmation
      : null;
  const [checking, setChecking] = useState(false);
  const busy = pending !== null || checking;

  const permissionReason = projectionReason(
    serverActions,
    currentWorkspaceId,
    service.id,
    "suspend",
    t,
  );
  // An open confirmation survives a routine permission refresh but cannot
  // dispatch until access is fresh again (w4/m159). Once dispatched, the
  // action's own success re-asks the projection (the state changed), so its
  // new answer says nothing about the call in flight (w4/m578).
  const confirmBlocked = blockedReason ?? (busy ? undefined : permissionReason);
  const expected =
    requiredConfirmation ?? serviceSudoPhrase("suspend", service);

  function closeConfirm() {
    clearConfirm();
    setRequired(null);
    setTyped("");
  }

  async function runSuspend() {
    const binding = confirmBinding;
    if (!binding || busy || binding.action !== "suspend") return;
    if (typed !== expected) return;
    setChecking(true);
    try {
      const { ok } = await recheckBeforeDispatch(binding);
      if (!ok) return;
      const result = requiredConfirmation
        ? await onRun("suspend", service, requiredConfirmation)
        : await onRun("suspend", service);
      // The mutation already ran: follow its result unless the context
      // changed. A protected re-prompt still rechecks before it dispatches.
      if (!isIntentCurrent(binding)) return;
      if (result.status === "confirmation_required") {
        setRequired({ binding, confirmation: result.confirmation });
        setTyped("");
      } else if (result.status === "success" || !requiredConfirmation) {
        closeConfirm();
      }
    } finally {
      setChecking(false);
    }
  }

  const button = (
    <Button
      variant="ghost"
      className="text-destructive hover:bg-destructive/10 hover:text-destructive"
      onClick={() => {
        if (permissionReason) return;
        openConfirm("suspend");
      }}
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

      <ConfirmDialog
        open={confirmBinding?.action === "suspend"}
        onOpenChange={(open) => !open && closeConfirm()}
        title={label}
        description={
          requiredConfirmation ? (
            t("services.protectedConfirmationBody", { name: service.name })
          ) : (
            <NamedToast
              text={t("services.suspendConfirmBody", {
                name: PLACEHOLDER_SENTINEL,
              })}
              name={service.name}
            />
          )
        }
        cancelLabel={t("services.confirmCancel")}
        confirmLabel={label}
        pending={busy}
        closeOnConfirm={false}
        confirmDisabled={!!confirmBlocked || typed !== expected}
        onConfirm={() => void runSuspend()}
      >
        <SudoCommandField
          id="service-suspend-confirm"
          promptKey={
            requiredConfirmation
              ? "services.protectedConfirmationPrompt"
              : "services.suspendConfirmPrompt"
          }
          phrase={expected}
          value={typed}
          onValueChange={setTyped}
          hideLabel
          autoFocus
        />
        <ConfirmGateStatus reason={confirmBlocked} />
      </ConfirmDialog>
    </>
  );
}
