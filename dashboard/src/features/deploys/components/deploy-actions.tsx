import { useCallback, useState } from "react";
import { useMutation } from "@apollo/client/react";
import { Link, useRouter } from "@tanstack/react-router";
import { RotateCcw } from "lucide-react";
import { toast } from "sonner";
import { CancelDeployDocument } from "@/graphql/definitions";
import { Button } from "@/common/components/ui/button";
import { ConfirmDialog } from "@/common/components/confirm-dialog";
import { DEPLOY_REFETCH_QUERIES } from "@/common/lib/fetch-policy";
import { useTranslations } from "@/common/hooks/use-translations";
import { mutationErrorMessage } from "@/common/lib/graphql-error";
import { useServiceBase } from "@/features/services/lib/service-base";
import { deployStatusActions } from "@/features/deploys/lib/deploy-status";
import { ROLLBACK_CONTROL_CLASS } from "@/features/deploys/components/deploy-page-layout";
import { PermissionTooltip } from "@/features/capabilities/components/permission-tooltip";
import { ConfirmGateStatus } from "@/features/capabilities/components/confirm-gate-status";
import {
  useDeployActions,
  type ResourceActionsState,
} from "@/features/capabilities/hooks/use-resource-actions";
import { getAccessGeneration } from "@/features/capabilities/lib/access-generation";
import { useBoundActionConfirm } from "@/features/capabilities/hooks/use-bound-action-confirm";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import {
  decisionForSelectedRollback,
  gateAction,
  gateReason,
  resourceDecision,
  type ResourceActionDecision,
  type ResourceActionId,
} from "@/features/capabilities/lib/resource-actions";

export interface DeployActionsProps {
  serviceId: string;
  deployId: string;
  status: string;
  /**
   * The selected deploy's commit, when the caller has it: its short sha names
   * the row's controls for a screen reader (w4/m141).
   */
  commitId?: string | null;
  /**
   * The selected deploy's trigger (`create`, `api`, `deploy_hook`, …). It is
   * used for exactly one thing: a `create` deploy is the service's FIRST build,
   * so canceling it leaves nothing serving, and the cancel confirm says so
   * (w4/103). Any other or absent trigger gets the generic body, which states
   * both outcomes: a retry after canceled attempts has nothing live either,
   * and this component cannot see the service's history (w4/334).
   */
  trigger?: string | null;
  /**
   * False when this deploy's build cannot be rolled back to
   * (rollbackBuildAvailable): no longer kept (w8/m156, w41/m5) or built for
   * another runtime (w41/m5), so Rollback is not offered. Absent or true
   * leaves the row to its status.
   */
  buildAvailable?: boolean | null;
  /**
   * False on a service whose dashboard offers no Rollback, a cron job
   * (offersDashboardRollback, w1/157). Absent leaves the row to its status.
   */
  offerRollback?: boolean;
  /**
   * False on a cron job, whose deploy Render cannot cancel (offersDashboardCancel,
   * w4/m994). Absent leaves the row to its status.
   */
  offerCancel?: boolean;
  /**
   * A row that offers neither Cancel nor Rollback but was created before the
   * newest succeeded deploy shows a disabled Rollback, as Render's does
   * (w4/m994).
   */
  rollbackPlaceholder?: boolean;
  onChanged?: () => void;
  /** A list shares its service-wide projection across all deploy rows. */
  projection?: ResourceActionsState;
}

/**
 * Shared Cancel/Rollback controls for Events list and deploy detail.
 * Status eligibility binds the selected deploy; operation permission and
 * shared preconditions come from deployActions. Service-wide
 * no_eligible_rollback_target does not disable an older selected eligible
 * row (w6/m143/t003). Rollback is a link to the deploy's Confirm Rollback
 * page, as on Render (w1/m646, DeployRollback); Cancel confirms in a dialog.
 */
export function DeployActions({
  serviceId,
  deployId,
  status,
  commitId,
  trigger,
  buildAvailable,
  offerRollback = true,
  offerCancel = true,
  rollbackPlaceholder = false,
  onChanged,
  projection,
}: DeployActionsProps) {
  const { t } = useTranslations();
  const router = useRouter();
  const base = useServiceBase();
  const { currentWorkspaceId } = useWorkspace();
  const ownProjection = useDeployActions(projection ? null : serviceId);
  const deployActions = projection ?? ownProjection;
  const { cancel: statusCancel, rollback: statusRollback } =
    deployStatusActions(status, buildAvailable, offerRollback, offerCancel);

  // The selected row's own status outranks the service-wide summary: a
  // rollbackable row stays a target when the latest-20 scan found none
  // (w6/m143/t003), and a cancelable row is open whatever a stale
  // no_active_deploy says. One rule for enabling and for the dispatch
  // recheck, which used the raw summary and silently refused (w4/m141).
  const rowDecision = useCallback(
    (
      action: ResourceActionId,
      decision: ResourceActionDecision | null,
    ): ResourceActionDecision | null => {
      if (action === "rollback" && statusRollback) {
        return decisionForSelectedRollback(decision);
      }
      if (
        action === "cancel_deploy" &&
        statusCancel &&
        decision?.outcome === "allowed" &&
        decision.precondition === "no_active_deploy"
      ) {
        return { ...decision, precondition: "" };
      }
      return decision;
    },
    [statusRollback, statusCancel],
  );
  const {
    pending,
    blockedReason,
    openConfirm,
    clearConfirm,
    recheckBeforeDispatch,
    isResultCurrent,
  } = useBoundActionConfirm({
    resourceId: serviceId,
    deployId,
    adjustDecision: rowDecision,
  });
  const [cancelDeploy, { loading: canceling }] = useMutation(
    CancelDeployDocument,
    { refetchQueries: DEPLOY_REFETCH_QUERIES },
  );
  const [checking, setChecking] = useState(false);
  const busy = checking || canceling;

  function reasonFor(action: "cancel_deploy" | "rollback"): string | undefined {
    if (deployActions.status !== "ready") {
      return gateReason(gateAction(null, deployActions.status), t);
    }
    const decision = rowDecision(
      action,
      resourceDecision(
        deployActions.snapshot,
        currentWorkspaceId,
        serviceId,
        action,
      ),
    );
    return gateReason(gateAction(decision, "ready"), t);
  }

  const cancelReason = statusCancel ? reasonFor("cancel_deploy") : undefined;
  const rollbackReason = statusRollback ? reasonFor("rollback") : undefined;

  const confirm = pending?.action === "cancel_deploy";
  // An open confirmation survives a routine permission refresh but cannot
  // dispatch until access is fresh again (w4/m159).
  const confirmBlocked = blockedReason ?? (confirm ? cancelReason : undefined);

  async function handleConfirm() {
    if (busy || !pending || confirmBlocked) return;
    setChecking(true);
    let dispatched = false;
    try {
      const { ok, binding } = await recheckBeforeDispatch();
      if (!ok || !binding) return;
      dispatched = true;
      const dispatchedAccessGeneration = getAccessGeneration();
      await cancelDeploy({
        variables: {
          serviceId: binding.resourceId,
          deployId: binding.deployId ?? deployId,
        },
      });
      // The mutation already ran; only a context change (not a routine
      // permission refresh) makes its result obsolete. The canceled row
      // loses its Cancel and may unmount this control first (w4/623).
      if (
        !isResultCurrent(
          binding,
          dispatchedAccessGeneration,
          () => router.state.location.pathname,
        )
      )
        return;
      toast.success(t("services.cancelDeploySuccess"));
      onChanged?.();
    } catch (err) {
      toast.error(mutationErrorMessage(err, t("services.cancelDeployError")));
    } finally {
      // An access lapse mid-check keeps the same-context dialog for a new
      // click; a refusal has already closed it.
      if (dispatched) clearConfirm();
      setChecking(false);
    }
  }

  function openCancel() {
    if (cancelReason) return;
    openConfirm("cancel_deploy");
  }

  // Each row's controls name their deploy, so two rows are not two identical
  // "Rollback" buttons to a screen reader (w4/m141, as w4/084 did for revoke).
  const shortSha = (commitId ?? "").trim().slice(0, 7);
  const target = shortSha ? `${shortSha} (${deployId})` : deployId;

  if (!statusCancel && !statusRollback) {
    return rollbackPlaceholder ? (
      <Button
        size="sm"
        variant="link"
        disabled
        aria-label={t("services.eventsRollbackAria", { target })}
        className={ROLLBACK_CONTROL_CLASS}
      >
        <RotateCcw />
        {t("services.eventsRollback")}
      </Button>
    ) : null;
  }

  return (
    <>
      <div className="flex shrink-0 gap-2">
        {statusCancel ? (
          <PermissionTooltip reason={cancelReason}>
            <Button
              size="sm"
              variant="outline"
              disabled={busy || !!cancelReason}
              onClick={openCancel}
              aria-label={t("services.eventsCancelDeployAria", { target })}
            >
              {t("services.eventsCancelDeploy")}
            </Button>
          </PermissionTooltip>
        ) : null}
        {statusRollback ? (
          <PermissionTooltip reason={rollbackReason}>
            {rollbackReason || busy ? (
              <Button
                size="sm"
                variant="link"
                disabled
                aria-label={t("services.eventsRollbackAria", { target })}
                className={ROLLBACK_CONTROL_CLASS}
              >
                <RotateCcw />
                {t("services.eventsRollback")}
              </Button>
            ) : (
              <Button
                asChild
                size="sm"
                variant="link"
                className={ROLLBACK_CONTROL_CLASS}
              >
                <Link
                  to={`${base}/$serviceId/deploys/$deployId/rollback`}
                  params={{ serviceId, deployId }}
                  aria-label={t("services.eventsRollbackAria", { target })}
                >
                  <RotateCcw />
                  {t("services.eventsRollback")}
                </Link>
              </Button>
            )}
          </PermissionTooltip>
        ) : null}
      </div>

      <ConfirmDialog
        open={confirm}
        onOpenChange={(openState) => !openState && clearConfirm()}
        title={t("services.eventsCancelConfirmTitle")}
        description={t(
          trigger === "create"
            ? "services.eventsCancelConfirmBodyFirstDeploy"
            : "services.eventsCancelConfirmBody",
        )}
        cancelLabel={t("services.eventsConfirmCancel")}
        confirmLabel={t("services.eventsConfirmProceed")}
        pending={busy}
        closeOnConfirm={false}
        confirmDisabled={!!confirmBlocked}
        onConfirm={() => void handleConfirm()}
      >
        <ConfirmGateStatus reason={confirmBlocked} />
      </ConfirmDialog>
    </>
  );
}
