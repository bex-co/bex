import { shownName } from "@/common/lib/utils/shown-name";
import { useState } from "react";
import { useApolloClient } from "@apollo/client/react";
import { Link, useNavigate } from "@tanstack/react-router";
import { ChevronDown } from "lucide-react";
import { Button } from "@/common/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/common/components/ui/dropdown-menu";
import { ConfirmDialog } from "@/common/components/confirm-dialog";
import { useTranslations } from "@/common/hooks/use-translations";
import { useTriggerDeploy } from "@/features/services/hooks/use-trigger-deploy";
import { DeployCommitDialog } from "@/features/services/components/deploy-commit-picker";
import { SpecificBuildPicker } from "@/features/services/components/specific-build-picker";
import { serviceBaseForType } from "@/features/services/lib/service-base";
import { isCron } from "@/features/services/lib/service-type";
import type { ServiceView } from "@/features/services/types";
import { PermissionMenuItem } from "@/features/capabilities/components/permission-menu-item";
import { PermissionTooltip } from "@/features/capabilities/components/permission-tooltip";
import { ConfirmGateStatus } from "@/features/capabilities/components/confirm-gate-status";
import {
  useDeployActions,
  useServerActions,
} from "@/features/capabilities/hooks/use-resource-actions";
import {
  useBoundActionConfirm,
  type ActionConfirmBinding,
} from "@/features/capabilities/hooks/use-bound-action-confirm";
import { OverrideDeployConfirmDialog } from "@/features/deploys/components/override-deploy-confirm-dialog";
import { findInProgressDeployForOverride } from "@/features/deploys/lib/override-deploy";
import { PipelineMinutesReason } from "@/features/usage/components/pipeline-minutes-reason";
import { usePipelineMinutesExceeded } from "@/features/usage/hooks/use-pipeline-minutes-exceeded";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import { projectionReason } from "@/features/capabilities/lib/resource-actions";

export interface ManualDeployButtonProps {
  service: ServiceView;
  /** Whether any action is already in flight for this service. */
  pending: boolean;
  /** Button variant; the Deploys page uses outline beside its controls. */
  variant?: "default" | "outline";
  /** Extra classes for the trigger button (e.g. touch-target sizing). */
  className?: string;
}

type DeployItem = "latest" | "clear" | "commit" | "build";

/**
 * Render's "Manual Deploy" header dropdown: "Deploy latest commit" (or
 * "Deploy latest reference"), "Deploy a specific commit" for a repo-backed service,
 * "Clear build cache & deploy", a divider, then "Restart service".
 *
 * Every item opens a deploy-history row and lands on its page. Restart runs
 * `restartServer`, which keeps the commit or image that is live; a
 * parameter-free `triggerDeploy` would build the branch head (w1/m148). A
 * specific-commit deploy also turns auto-deploy off in the same mutation, as
 * Render's dashboard does, so the next push cannot replace the pin. Every item
 * but Restart follows the deploy decision: Render's role table gives a
 * Contributor "Trigger service deploys", a specific commit or build included
 * (w9/m622).
 *
 * While the workspace's pipeline minutes are spent the whole menu is disabled,
 * Restart included, with Render's notice on hover (its `sFe`, w3/108). A
 * Build-Source-linked service is not wrapped: its items are disabled one by
 * one, all but "Deploy a specific build" and "Manage builds", as Render's `_ye`
 * does (w4/m993).
 *
 * Under the Override policy with a deploy in progress, every deploy item asks
 * first, as Render's `confirmThenDeploy` does, since the new deploy cancels
 * the one running (w4/m993). Restart never asks.
 */
export function ManualDeployButton({
  service,
  pending,
  variant = "default",
  className,
}: ManualDeployButtonProps) {
  const { t } = useTranslations();
  const { currentWorkspaceId } = useWorkspace();
  const deployActions = useDeployActions(service.id);
  const cron = isCron(service);
  // Render offers Restart for a running service that is not a static site.
  const offersRestart =
    !cron && service.type !== "static_site" && !service.suspended;
  // Services without a Restart item skip the serverActions query.
  const serverActions = useServerActions(offersRestart ? service.id : null);
  const actionConfirm = useBoundActionConfirm({ resourceId: service.id });
  const { deploying, trigger, restart } = useTriggerDeploy();
  const client = useApolloClient();
  const navigate = useNavigate();
  const minutesSpent = usePipelineMinutesExceeded();
  const [storedDialog, setDialog] = useState<{
    kind: "restart" | "commit" | "build";
    binding: ActionConfirmBinding;
    buildId: string;
  } | null>(null);
  const [checking, setChecking] = useState(false);
  // The deploy an Override-policy item would cancel, and the item waiting on
  // the answer. Bound to the current workspace and service so a switch closes it.
  const [storedOverride, setOverride] = useState<{
    item: DeployItem;
    deployId: string;
    serviceId: string;
    workspaceId: string | null;
  } | null>(null);
  const override =
    storedOverride &&
    storedOverride.serviceId === service.id &&
    storedOverride.workspaceId === currentWorkspaceId
      ? storedOverride
      : null;
  const dialog =
    storedDialog?.binding === actionConfirm.pending ? storedDialog : null;
  const selectedBuildId = dialog?.kind === "build" ? dialog.buildId : "";
  const base = serviceBaseForType(service.type);
  const busy = checking || deploying || pending;
  const buildSourceBacked = !!service.buildSourceId;
  const repoBacked = !buildSourceBacked && !!service.repo;
  // Render: a specific commit is "Not supported for cron jobs".
  const canDeployCommit = repoBacked && !cron;

  const deployLabel = buildSourceBacked
    ? t("services.deployMenuLatestBuild")
    : repoBacked
      ? t("services.deployMenuLatestCommit")
      : t("services.deployMenuLatestReference");
  // Render's `minutesExceeded && !m` wraps the whole menu; a linked service
  // disables items instead.
  const menuMinutesSpent = minutesSpent && !buildSourceBacked;
  const itemMinutesReason =
    minutesSpent && buildSourceBacked
      ? t("services.deployMenuMinutesUsedUp")
      : null;

  const permissionReason = projectionReason(
    deployActions,
    currentWorkspaceId,
    service.id,
    "deploy",
    t,
  );
  // A routine permission refresh keeps an open dialog (and its typed SHA) but
  // blocks confirm, with the reason shown, until access is fresh (w4/m159).
  const dialogBlocked = actionConfirm.blockedReason ?? permissionReason;
  // Restart answers its own serverActions row, not the deploy decision: a
  // service whose release never went live names no_running_instance there
  // while deploys stay allowed, and one linked to a build source that has not
  // built restarts its live release while deploys wait. The item and its
  // confirm read that row, so the control shows disabled with the reason
  // instead of failing after the click; the recheck before dispatch reads it
  // too.
  const restartBlocked = projectionReason(
    serverActions,
    currentWorkspaceId,
    service.id,
    "restart",
    t,
  );
  const restartDialogBlocked = actionConfirm.blockedReason ?? restartBlocked;

  async function startItem(item: DeployItem) {
    if (busy || permissionReason) return;
    setChecking(true);
    let deployId: string | null;
    try {
      deployId = await findInProgressDeployForOverride(
        client,
        currentWorkspaceId,
        service.id,
      );
    } finally {
      setChecking(false);
    }
    if (deployId) {
      setOverride({
        item,
        deployId,
        serviceId: service.id,
        workspaceId: currentWorkspaceId,
      });
    } else {
      await runItem(item);
    }
  }

  async function runItem(item: DeployItem) {
    if (item === "commit" || item === "build") openDialog(item);
    else
      await handleDeploy(item === "clear" ? { clearCache: true } : undefined);
  }

  function onViewDeploys() {
    void navigate({
      to: `${base}/$serviceId/deploys`,
      params: { serviceId: service.id },
    });
  }

  function openDeploy(deployId: string | null) {
    if (!deployId) return;
    void navigate({
      to: `${base}/$serviceId/deploys/$deployId`,
      params: { serviceId: service.id, deployId },
    });
  }

  function openDialog(kind: "restart" | "commit" | "build") {
    if (busy || (kind === "restart" ? restartBlocked : permissionReason))
      return;
    const binding = actionConfirm.openConfirm(
      kind === "restart" ? "restart" : "deploy",
    );
    if (binding) setDialog({ kind, binding, buildId: "" });
  }

  function closeDialog() {
    actionConfirm.clearConfirm();
    setDialog(null);
  }

  async function runDeploy(
    binding: ActionConfirmBinding | null,
    run: () => Promise<string | null>,
  ) {
    if (busy || !binding) return;
    setChecking(true);
    let dispatched = false;
    try {
      const { ok } = await actionConfirm.recheckBeforeDispatch(binding);
      if (!ok) return;
      dispatched = true;
      const deployId = await run();
      // The mutation already ran; landing on it is presentation, so only a
      // context change (not a routine refresh) suppresses it.
      if (actionConfirm.isIntentCurrent(binding)) openDeploy(deployId);
    } finally {
      // An access lapse mid-check leaves an open same-context dialog for a
      // new click; a refusal has already closed it.
      if (dispatched || dialog?.binding !== binding)
        actionConfirm.clearConfirm();
      setChecking(false);
    }
  }

  async function handleDeploy(opts?: { clearCache?: boolean }) {
    if (busy || permissionReason) return;
    await runDeploy(actionConfirm.openConfirm("deploy"), () =>
      opts?.clearCache
        ? trigger(service.id, { clearCache: "clear", onViewDeploys })
        : trigger(service.id, { onViewDeploys }),
    );
  }

  async function handleRestart() {
    if (restartDialogBlocked || dialog?.kind !== "restart") return;
    await runDeploy(dialog.binding, () => restart(service.id));
  }

  async function handleDeployCommit(sha: string) {
    if (dialogBlocked || !sha || dialog?.kind !== "commit") return;
    const { binding } = dialog;
    // Pinning also turns auto-deploy off, in the same write, so no push can
    // land between the pin and the switch-off (w4/m431).
    await runDeploy(binding, () =>
      trigger(service.id, { commitId: sha, disableAutoDeploy: true }),
    );
  }

  async function handleDeployBuild() {
    if (dialogBlocked || !selectedBuildId || dialog?.kind !== "build") return;
    const { binding } = dialog;
    await runDeploy(binding, () =>
      trigger(service.id, { buildId: selectedBuildId }),
    );
  }

  return (
    <>
      <DropdownMenu>
        <PermissionTooltip
          reason={menuMinutesSpent ? <PipelineMinutesReason /> : null}
        >
          {/* Radix opens the menu on pointerdown and checks the trigger's
              own disabled prop, not the button's, so it is set here and
              reaches the button through the slot. */}
          <DropdownMenuTrigger asChild disabled={busy || menuMinutesSpent}>
            <Button variant={variant} size="sm" className={className}>
              {t("services.eventsManualDeploy")}
              <ChevronDown className="size-3.5" />
            </Button>
          </DropdownMenuTrigger>
        </PermissionTooltip>
        <DropdownMenuContent align="end">
          <PermissionMenuItem
            disabled={busy}
            permissionReason={permissionReason ?? itemMinutesReason}
            onSelect={() => void startItem("latest")}
          >
            {deployLabel}
          </PermissionMenuItem>
          {buildSourceBacked && (
            <PermissionMenuItem
              disabled={busy}
              permissionReason={permissionReason}
              onSelect={() => void startItem("build")}
            >
              {t("services.deployMenuSpecificBuild")}
            </PermissionMenuItem>
          )}
          {canDeployCommit && (
            <PermissionMenuItem
              disabled={busy}
              permissionReason={permissionReason ?? itemMinutesReason}
              onSelect={() => void startItem("commit")}
            >
              {t("services.deployMenuSpecificCommit")}
            </PermissionMenuItem>
          )}
          {/* An image-backed service has no build, so no build cache to
              clear (w4/m141). */}
          {repoBacked && (
            <PermissionMenuItem
              disabled={busy}
              permissionReason={permissionReason ?? itemMinutesReason}
              onSelect={() => void startItem("clear")}
            >
              {t("services.deployMenuClearCache")}
            </PermissionMenuItem>
          )}
          {buildSourceBacked && (
            <>
              <DropdownMenuSeparator />
              <DropdownMenuItem asChild>
                <Link
                  to="/build-sources/$buildSourceId"
                  params={{ buildSourceId: service.buildSourceId ?? "" }}
                >
                  {t("services.deployMenuManageBuilds")}
                </Link>
              </DropdownMenuItem>
            </>
          )}
          {/* Render offers restart only for a running service that is not a
              static site, and it is "Not supported for cron jobs" — there is
              no running instance to restart (w8/040, w4/m993). The API still
              restarts a static site (w32/049). */}
          {offersRestart && (
            <>
              <DropdownMenuSeparator />
              <PermissionMenuItem
                disabled={busy}
                permissionReason={restartBlocked ?? itemMinutesReason}
                onSelect={() => openDialog("restart")}
              >
                {t("services.deployMenuRestart")}
              </PermissionMenuItem>
            </>
          )}
        </DropdownMenuContent>
      </DropdownMenu>

      <OverrideDeployConfirmDialog
        open={override !== null}
        serviceBase={base}
        serviceId={service.id}
        deployId={override?.deployId ?? ""}
        onClose={() => setOverride(null)}
        onConfirm={() => {
          const item = override?.item;
          setOverride(null);
          if (item) void runItem(item);
        }}
      />

      <ConfirmDialog
        open={dialog?.kind === "restart"}
        onOpenChange={(open) => !open && closeDialog()}
        title={t("services.confirmRestartTitle", {
          name: shownName(service.name, service.id),
        })}
        description={t("services.confirmRestartBody", {
          name: shownName(service.name, service.id),
        })}
        cancelLabel={t("services.confirmCancel")}
        confirmLabel={t("services.actionRestart")}
        destructive={false}
        pending={busy}
        closeOnConfirm={false}
        confirmDisabled={!!restartDialogBlocked}
        onConfirm={() => void handleRestart()}
      >
        <ConfirmGateStatus reason={restartDialogBlocked} />
      </ConfirmDialog>

      {/* Mounted only while open: its reads run, and its search and choice
          live, only as long as the dialog does. */}
      {dialog?.kind === "commit" ? (
        <DeployCommitDialog
          serviceId={service.id}
          branch={service.branch || "main"}
          autoDeploy={service.autoDeploy === true}
          pending={busy}
          blockedReason={dialogBlocked}
          onClose={closeDialog}
          onDeploy={(sha) => void handleDeployCommit(sha)}
        />
      ) : null}

      <ConfirmDialog
        open={dialog?.kind === "build"}
        onOpenChange={(open) => !open && closeDialog()}
        title={t("services.deployBuildTitle")}
        description={t("services.deployBuildBody")}
        cancelLabel={t("services.confirmCancel")}
        confirmLabel={t("services.deployBuildConfirm")}
        destructive={false}
        pending={busy}
        closeOnConfirm={false}
        confirmDisabled={!selectedBuildId || !!dialogBlocked}
        onConfirm={() => void handleDeployBuild()}
      >
        {dialog?.kind === "build" && service.buildSourceId ? (
          <SpecificBuildPicker
            buildSourceId={service.buildSourceId}
            selectedBuildId={selectedBuildId}
            onSelect={(buildId) => {
              if (dialog) setDialog({ ...dialog, buildId });
            }}
          />
        ) : null}
        <ConfirmGateStatus reason={dialogBlocked} />
      </ConfirmDialog>
    </>
  );
}
