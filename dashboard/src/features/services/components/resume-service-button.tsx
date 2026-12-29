import { shownName } from "@/common/lib/utils/shown-name";
import { useState, type ComponentProps, type ReactNode } from "react";
import { Loader2 } from "lucide-react";
import { Button } from "@/common/components/ui/button";
import { useTranslations } from "@/common/hooks/use-translations";
import { ProtectedConfirmationDialog } from "@/common/components/protected-confirmation-dialog";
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

export interface ResumeServiceButtonProps {
  service: ServiceView;
  pending: LifecycleAction | null;
  onRun: (
    action: LifecycleAction,
    service: ServiceView,
    confirmation?: string,
  ) => Promise<ProtectedActionResult>;
  size?: "default" | "sm";
  variant?: ComponentProps<typeof Button>["variant"];
  /** The button's words: Resume by default, "Resume service" in a cron job's
   *  suspension notice (w3/m555), Render's "Resume <Type>" in Settings
   *  (w1/m1200). */
  label?: string;
  /** An icon before the words, as Settings' Resume <Type> has (w1/m1200). */
  icon?: ReactNode;
  className?: string;
}

/**
 * Resume Service, gated by the service's `resume` action decision (w6/m143)
 * and rechecked before dispatch (w4/m159). It resumes on the click, with no
 * dialog, as Render's does; a protected environment answers with the phrase
 * to retry with. Shared by Settings' "Delete or suspend" group (Render's
 * Resume <Type>, w1/m1200), the service header, which offers it while the
 * service is suspended (w4/643), and a suspended cron job's notice, which
 * offers it as Render's inline link (w3/m555).
 */
export function ResumeServiceButton({
  service,
  pending,
  onRun,
  size,
  variant,
  label,
  icon,
  className,
}: ResumeServiceButtonProps) {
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
  const [storedProtectedConfirm, setProtectedConfirm] = useState<{
    binding: ActionConfirmBinding;
    confirmation: string;
  } | null>(null);
  const protectedConfirm =
    storedProtectedConfirm?.binding === confirmBinding
      ? storedProtectedConfirm
      : null;
  const [checking, setChecking] = useState(false);
  const busy = pending !== null || checking;

  const permissionReason = projectionReason(
    serverActions,
    currentWorkspaceId,
    service.id,
    "resume",
    t,
  );

  function close() {
    clearConfirm();
    setProtectedConfirm(null);
  }

  async function run(
    binding: ActionConfirmBinding | null,
    confirmation?: string,
  ) {
    if (!binding || busy || binding.action !== "resume") return;
    setChecking(true);
    try {
      const { ok } = await recheckBeforeDispatch(binding);
      if (!ok) return;
      const result = confirmation
        ? await onRun("resume", service, confirmation)
        : await onRun("resume", service);
      // The mutation already ran: follow its result unless the context
      // changed. A protected re-prompt still rechecks before it dispatches.
      if (!isIntentCurrent(binding)) return;
      if (result.status === "confirmation_required") {
        setProtectedConfirm({ binding, confirmation: result.confirmation });
      } else if (result.status === "success" || !confirmation) {
        close();
      }
    } finally {
      setChecking(false);
    }
  }

  return (
    <>
      <PermissionTooltip reason={permissionReason}>
        <Button
          size={size}
          variant={variant}
          className={className}
          onClick={() => {
            if (busy || permissionReason) return;
            void run(openConfirm("resume"));
          }}
          disabled={busy || !!permissionReason}
        >
          {busy && pending === "resume" ? (
            <Loader2 className="animate-spin" />
          ) : (
            icon
          )}
          {label ?? t("services.actionResume")}
        </Button>
      </PermissionTooltip>
      <ProtectedConfirmationDialog
        key={
          protectedConfirm ? `open:${protectedConfirm.confirmation}` : "closed"
        }
        open={protectedConfirm !== null}
        resourceName={shownName(service.name, service.id)}
        requiredConfirmation={protectedConfirm?.confirmation ?? ""}
        actionLabel={t("services.actionResume")}
        busy={busy}
        confirmDisabled={!!blockedReason}
        onOpenChange={(open) => !open && close()}
        onConfirm={(confirmation) =>
          protectedConfirm
            ? run(protectedConfirm.binding, confirmation)
            : Promise.resolve()
        }
      >
        <ConfirmGateStatus reason={blockedReason} />
      </ProtectedConfirmationDialog>
    </>
  );
}
