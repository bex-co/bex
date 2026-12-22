import { useRef, useState } from "react";
import { Loader2, MoreHorizontal, Pause, Play } from "lucide-react";
import { Button } from "@/common/components/ui/button.tsx";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/common/components/ui/dropdown-menu.tsx";
import { MoveResourceMenu } from "@/features/projects/components/move-resource-menu";
import { useResourceMoveController } from "@/features/projects/hooks/use-resource-move-controller";
import { toServiceRow } from "@/features/projects/hooks/use-grouped-resources";
import { ResourceRowNavItems } from "@/features/projects/components/resource-row-nav-items";
import { GenerateBlueprintMenuItem } from "@/features/blueprints/components/generate-blueprint-menu-item";
import { useTranslations } from "@/common/hooks/use-translations";
import type { en } from "@/i18n";
import type { LifecycleAction } from "@/features/services/types";
import { ProtectedConfirmationDialog } from "@/common/components/protected-confirmation-dialog";
import { platformLocked, userSuspended } from "@/features/services/lib/status";
import {
  useSuspendServiceDialog,
  type ServiceLifecycleControlProps,
} from "@/features/services/hooks/use-suspend-service-dialog";
import { PermissionMenuItem } from "@/features/capabilities/components/permission-menu-item";
import { ConfirmGateStatus } from "@/features/capabilities/components/confirm-gate-status";
import { useServerActions } from "@/features/capabilities/hooks/use-resource-actions";
import {
  useBoundActionConfirm,
  type ActionConfirmBinding,
} from "@/features/capabilities/hooks/use-bound-action-confirm";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import { projectionReason } from "@/features/capabilities/lib/resource-actions";

type RowLifecycleAction = Extract<LifecycleAction, "suspend" | "resume">;

const ACTION_LABEL: Record<RowLifecycleAction, keyof typeof en> = {
  suspend: "projects.rowActionSuspend",
  resume: "projects.rowActionResume",
};

/**
 * Render's service table row menu (`yxe`, w3/m721): Metrics and Settings,
 * divider, Move (omitted on Blueprint Resources) and Generate Blueprint,
 * divider, then Suspend or Resume.
 *
 * The last item is Resume only when a user holds the suspension, and Suspend
 * otherwise, a service only the platform suspended included: a Suspend there
 * adds the user's hold beside the platform's. A billing hold with no crash
 * loop beside it disables either, with no reason given, as Render's does
 * (w5/206). The header notice's Resume still resumes a crash loop.
 *
 * Suspend opens Settings' "Suspend <Type>" dialog with its sudo phrase, and
 * Resume resumes on the click, as Render's row does (w1/292).
 */
export function ServiceRowActions({
  service,
  pending,
  onRun,
}: ServiceLifecycleControlProps) {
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
  const [menuOpen, setMenuOpen] = useState(false);
  const menuTrigger = useRef<HTMLButtonElement>(null);
  const move = useResourceMoveController({
    onClosePanel: () => setMenuOpen(false),
  });
  const [checking, setChecking] = useState(false);

  const lifecycleAction: RowLifecycleAction = userSuspended(service)
    ? "resume"
    : "suspend";
  const locked = platformLocked(service);
  const reasonFor = (action: RowLifecycleAction) =>
    projectionReason(serverActions, currentWorkspaceId, service.id, action, t);
  const lifecycleReason = reasonFor(lifecycleAction);
  const suspend = useSuspendServiceDialog({
    service,
    pending,
    onRun,
    // Not lifecycleReason: an open Suspend dialog outlives the item turning
    // into Resume when someone else suspends the service.
    permissionReason: reasonFor("suspend"),
    returnFocusRef: menuTrigger,
  });
  const busy = suspend.busy || checking || move.busy;

  function handleSelect() {
    if (busy || locked || lifecycleReason) return;
    if (lifecycleAction === "suspend") {
      suspend.openDialog();
    } else {
      void runResume(openConfirm("resume"));
    }
  }

  function closeConfirm() {
    clearConfirm();
    setProtectedConfirm(null);
  }

  async function runResume(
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
        closeConfirm();
      }
    } finally {
      setChecking(false);
    }
  }

  return (
    <>
      <DropdownMenu open={menuOpen} onOpenChange={setMenuOpen}>
        <DropdownMenuTrigger asChild>
          <Button
            ref={menuTrigger}
            variant="ghost"
            size="icon-sm"
            disabled={busy}
            aria-label={t("services.actionsMenu", { name: service.name })}
          >
            {busy ? <Loader2 className="animate-spin" /> : <MoreHorizontal />}
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end">
          <ResourceRowNavItems
            target={{
              kind: "service",
              id: service.id,
              serviceType: service.type,
            }}
            disabled={busy}
          />
          <MoveResourceMenu
            row={toServiceRow(service)}
            disabled={busy}
            controller={move}
          />
          <GenerateBlueprintMenuItem
            disabled={busy}
            handed={{
              resources: [
                { kind: "service", id: service.id, name: service.name },
              ],
              source: "table row menu",
            }}
          />
          <DropdownMenuSeparator />
          <PermissionMenuItem
            disabled={busy || locked}
            permissionReason={lifecycleReason}
            variant={lifecycleAction === "suspend" ? "destructive" : "default"}
            onSelect={handleSelect}
          >
            {lifecycleAction === "suspend" ? <Pause /> : <Play />}
            {t(ACTION_LABEL[lifecycleAction])}
          </PermissionMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>

      {suspend.dialog}

      <ProtectedConfirmationDialog
        key={
          protectedConfirm ? `open:${protectedConfirm.confirmation}` : "closed"
        }
        open={protectedConfirm !== null}
        resourceName={service.name}
        requiredConfirmation={protectedConfirm?.confirmation ?? ""}
        actionLabel={t(ACTION_LABEL.resume)}
        busy={busy}
        confirmDisabled={!!blockedReason}
        onOpenChange={(open) => !open && closeConfirm()}
        onConfirm={(confirmation) =>
          protectedConfirm
            ? runResume(protectedConfirm.binding, confirmation)
            : Promise.resolve()
        }
      >
        <ConfirmGateStatus reason={blockedReason} />
      </ProtectedConfirmationDialog>

      {move.modals}
    </>
  );
}
