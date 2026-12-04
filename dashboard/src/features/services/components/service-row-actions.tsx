import { useState } from "react";
import { Loader2, MoreHorizontal, Pause, Play } from "lucide-react";
import { Button } from "@/common/components/ui/button.tsx";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/common/components/ui/dropdown-menu.tsx";
import { MoveResourceMenu } from "@/features/projects/components/move-resource-menu";
import { toServiceRow } from "@/features/projects/hooks/use-grouped-resources";
import type { EnvironmentView } from "@/features/environments/hooks/use-environments";
import { ResourceRowNavItems } from "@/features/projects/components/resource-row-nav-items";
import { GenerateBlueprintMenuItem } from "@/features/blueprints/components/generate-blueprint-menu-item";
import { ConfirmDialog } from "@/common/components/confirm-dialog";
import { useTranslations } from "@/common/hooks/use-translations";
import type { en } from "@/i18n";
import type { ServiceView, LifecycleAction } from "@/features/services/types";
import type { ProtectedActionResult } from "@/features/services/lib/protected-confirmation";
import { ProtectedConfirmationDialog } from "@/common/components/protected-confirmation-dialog";
import { isCron, publiclyRoutable } from "@/features/services/lib/service-type";
import { PermissionMenuItem } from "@/features/capabilities/components/permission-menu-item";
import { ConfirmGateStatus } from "@/features/capabilities/components/confirm-gate-status";
import { useServerActions } from "@/features/capabilities/hooks/use-resource-actions";
import {
  useBoundActionConfirm,
  type ActionConfirmBinding,
} from "@/features/capabilities/hooks/use-bound-action-confirm";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import { toast } from "sonner";
import { useStrandedLinkGuard } from "@/features/env-groups/hooks/use-stranded-link-guard";
import { strandedPromptItems } from "@/features/env-groups/lib/stranded";
import {
  StrandedGroupsConfirmDialog,
  type StrandedGroupPromptItem,
} from "@/features/environments/components/stranded-groups-confirm-dialog";
import {
  projectionReason,
  type ResourceActionId,
} from "@/features/capabilities/lib/resource-actions";

type RowLifecycleAction = Extract<LifecycleAction, "suspend" | "resume">;

const ACTION_LABEL: Record<RowLifecycleAction, keyof typeof en> = {
  suspend: "projects.rowActionSuspend",
  resume: "projects.rowActionResume",
};

function rowActionFor(action: ResourceActionId): RowLifecycleAction | null {
  return action === "suspend" || action === "resume" ? action : null;
}

function suspendConfirmBodyKey(service: ServiceView): keyof typeof en {
  if (isCron(service)) return "services.suspendCronDescription";
  if (service.type === "static_site") return "services.confirmSuspendBodyStatic";
  return !publiclyRoutable(service.type)
    ? "services.confirmSuspendBodyNoUrl"
    : "services.confirmSuspendBody";
}

export interface ServiceRowActionsProps {
  service: ServiceView;
  /** The action in flight for this row, or null. Disables the control. */
  pending: LifecycleAction | null;
  onRun: (
    action: LifecycleAction,
    service: ServiceView,
    confirmation?: string,
  ) => Promise<ProtectedActionResult>;
}

/**
 * Render's service table row menu (`yxe`, w3/m721): Metrics and Settings,
 * divider, Move (omitted on Blueprint Resources) and Generate Blueprint,
 * divider, then Suspend or Resume.
 */
export function ServiceRowActions({
  service,
  pending,
  onRun,
}: ServiceRowActionsProps) {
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

  // w4/m238: a Move takes the service out of its environment, which can
  // strand a linked group scoped to it. The menu reports the intent here (it
  // unmounts on selection); this host owns the confirmation.
  const strandedGuard = useStrandedLinkGuard();
  const [strandedPrompt, setStrandedPrompt] = useState<{
    items: StrandedGroupPromptItem[];
    proceed: () => void;
  } | null>(null);
  function handleMoveRequested(
    destination: EnvironmentView | null,
    proceed: () => void,
  ) {
    if (!strandedGuard.ready) {
      toast.error(t("environments.strandedScopeUnknown"));
      return;
    }
    const stranded = strandedGuard.strandedFor(
      [service.id],
      destination?.id ?? null,
    );
    if (stranded.length === 0) {
      proceed();
      return;
    }
    setStrandedPrompt({
      items: strandedPromptItems(stranded, strandedGuard.scopeNameFor),
      proceed,
    });
  }

  const lifecycleAction: RowLifecycleAction = service.suspended
    ? "resume"
    : "suspend";
  const boundAction = confirmBinding ? rowActionFor(confirmBinding.action) : null;
  const suspendConfirmOpen = !protectedConfirm && boundAction === "suspend";

  function reasonFor(action: RowLifecycleAction): string | undefined {
    return projectionReason(
      serverActions,
      currentWorkspaceId,
      service.id,
      action,
      t,
    );
  }

  // An open confirmation survives a routine permission refresh but cannot
  // dispatch until access is fresh again (w4/m159). Once dispatched, the
  // action's own success re-asks the projection (the state changed), so its
  // new answer ("suspended") says nothing about the call in flight (w4/m578).
  const confirmBlocked =
    blockedReason ??
    (suspendConfirmOpen && !busy ? reasonFor("suspend") : undefined);

  function handleSelect(action: RowLifecycleAction) {
    if (busy || reasonFor(action)) return;
    if (action === "suspend") {
      openConfirm("suspend");
    } else {
      void runAction(openConfirm("resume"));
    }
  }

  function closeConfirm() {
    clearConfirm();
    setProtectedConfirm(null);
  }

  async function runAction(
    binding: ActionConfirmBinding | null,
    confirmation?: string,
  ) {
    const action = binding ? rowActionFor(binding.action) : null;
    if (!binding || !action || busy) return;
    setChecking(true);
    try {
      const { ok } = await recheckBeforeDispatch(binding);
      if (!ok) return;
      const result = confirmation
        ? await onRun(action, service, confirmation)
        : await onRun(action, service);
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

  const lifecycleReason = reasonFor(lifecycleAction);

  return (
    <>
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <Button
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
            onMoveRequested={handleMoveRequested}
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
            disabled={busy}
            permissionReason={lifecycleReason}
            variant={lifecycleAction === "suspend" ? "destructive" : "default"}
            onSelect={() => handleSelect(lifecycleAction)}
          >
            {lifecycleAction === "suspend" ? <Pause /> : <Play />}
            {t(ACTION_LABEL[lifecycleAction])}
          </PermissionMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>

      <StrandedGroupsConfirmDialog
        open={strandedPrompt != null}
        onOpenChange={(next) => {
          if (!next) setStrandedPrompt(null);
        }}
        items={strandedPrompt?.items ?? []}
        onConfirm={() => {
          const proceed = strandedPrompt?.proceed;
          setStrandedPrompt(null);
          proceed?.();
        }}
      />

      <ConfirmDialog
        open={suspendConfirmOpen}
        onOpenChange={(open) => !open && closeConfirm()}
        title={t("services.confirmSuspendTitle", { name: service.name })}
        description={t(suspendConfirmBodyKey(service), { name: service.name })}
        cancelLabel={t("services.confirmCancel")}
        confirmLabel={t("projects.rowActionSuspend")}
        pending={busy}
        closeOnConfirm={false}
        confirmDisabled={!!confirmBlocked}
        onConfirm={() => {
          void runAction(confirmBinding);
        }}
      >
        <ConfirmGateStatus reason={confirmBlocked} />
      </ConfirmDialog>

      <ProtectedConfirmationDialog
        key={
          protectedConfirm ? `open:${protectedConfirm.confirmation}` : "closed"
        }
        open={protectedConfirm !== null}
        resourceName={service.name}
        requiredConfirmation={protectedConfirm?.confirmation ?? ""}
        actionLabel={
          protectedConfirm && boundAction ? t(ACTION_LABEL[boundAction]) : ""
        }
        busy={busy}
        confirmDisabled={!!blockedReason}
        onOpenChange={(open) => !open && closeConfirm()}
        onConfirm={(confirmation) =>
          protectedConfirm
            ? runAction(protectedConfirm.binding, confirmation)
            : Promise.resolve()
        }
      >
        <ConfirmGateStatus reason={blockedReason} />
      </ProtectedConfirmationDialog>
    </>
  );
}
