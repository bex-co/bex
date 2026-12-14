import { useState } from "react";
import { Loader2, MoreHorizontal } from "lucide-react";
import { ConfirmDialog } from "@/common/components/confirm-dialog";
import { Button } from "@/common/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuTrigger,
} from "@/common/components/ui/dropdown-menu";
import { useTranslations } from "@/common/hooks/use-translations";
import type {
  BuildSourceDeployTarget,
  BuildSourceServiceDeployController,
} from "@/features/build-sources/hooks/use-build-source-service-deploy";
import { isActiveBuildStatus } from "@/features/build-sources/lib/build-status";
import {
  deployBlockedMessageKey,
  serviceDeployBlockedReason,
} from "@/features/build-sources/lib/linked-services";
import type { BuildSourceView } from "@/features/build-sources/types";
import { ConfirmGateStatus } from "@/features/capabilities/components/confirm-gate-status";
import { PermissionMenuItem } from "@/features/capabilities/components/permission-menu-item";
import { useDeployActions } from "@/features/capabilities/hooks/use-resource-actions";
import { projectionReason } from "@/features/capabilities/lib/resource-actions";
import { OverrideDeployConfirmDialog } from "@/features/deploys/components/override-deploy-confirm-dialog";
import { SpecificBuildPicker } from "@/features/services/components/specific-build-picker";
import { serviceBaseForType } from "@/features/services/lib/service-base";
import type { ServiceView } from "@/features/services/types";
import { useWorkspace } from "@/features/workspaces/context/hooks";

export interface BuildSourceServiceDeployRowMenuProps {
  buildSource: BuildSourceView;
  serviceId: string;
  serviceName: string;
  service?: ServiceView;
  busy: boolean;
  onDeployLatest: (target: BuildSourceDeployTarget, buildId: string) => void;
  onChooseBuild: (target: BuildSourceDeployTarget) => void;
}

/**
 * Lightweight per-row deploy menu (`ble` in Render's bundle, w35/m1082):
 * renders "Actions for <name>" with "Deploy latest build" and "Deploy a
 * specific build…". Queries `deployActions` lazily only while open, and
 * delegates mutation + confirmation state to `useBuildSourceServiceDeploy`
 * so a Build Source with up to 150 linked services mounts only one mutation
 * pair and zero idle dialogs.
 */
export function BuildSourceServiceDeployRowMenu({
  buildSource,
  serviceId,
  serviceName,
  service,
  busy,
  onDeployLatest,
  onChooseBuild,
}: BuildSourceServiceDeployRowMenuProps) {
  const { t } = useTranslations();
  const { currentWorkspaceId } = useWorkspace();
  const [menuOpen, setMenuOpen] = useState(false);
  const deployActions = useDeployActions(menuOpen ? serviceId : null);

  const permissionReason = menuOpen
    ? projectionReason(deployActions, currentWorkspaceId, serviceId, "deploy", t)
    : undefined;

  const suspendedBlock = service ? serviceDeployBlockedReason(service) : null;
  const suspendedReason = suspendedBlock
    ? t(deployBlockedMessageKey(suspendedBlock, service?.type ?? ""))
    : null;
  const latestBuild = buildSource.latestBuild;
  const noBuildsReason =
    latestBuild === null ? t("buildSources.deployNoBuilds") : null;
  const latestBuildReason =
    latestBuild === null
      ? null
      : isActiveBuildStatus(latestBuild.status)
        ? t("buildSources.deployLatestInProgress")
        : latestBuild.status !== "succeeded"
          ? t("buildSources.deployLatestUnavailable")
          : null;

  const specificDisabledReason =
    permissionReason ?? suspendedReason ?? noBuildsReason;
  const latestDisabledReason = specificDisabledReason ?? latestBuildReason;
  const target: BuildSourceDeployTarget = {
    id: serviceId,
    name: serviceName,
    type: service?.type ?? "web_service",
    suspendedReason,
  };

  return (
    <DropdownMenu open={menuOpen} onOpenChange={setMenuOpen}>
      <DropdownMenuTrigger asChild>
        <Button
          type="button"
          variant="outline"
          size="icon-sm"
          disabled={busy}
          aria-label={t("services.actionsMenu", { name: serviceName })}
        >
          {busy ? (
            <Loader2 className="size-4 animate-spin" aria-hidden="true" />
          ) : (
            <MoreHorizontal className="size-4" aria-hidden="true" />
          )}
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        <PermissionMenuItem
          disabled={busy}
          permissionReason={latestDisabledReason}
          onSelect={() => {
            if (busy || latestDisabledReason || !latestBuild?.id) return;
            onDeployLatest(target, latestBuild.id);
          }}
        >
          {t("services.deployMenuLatestBuild")}
        </PermissionMenuItem>
        <PermissionMenuItem
          disabled={busy}
          permissionReason={specificDisabledReason}
          onSelect={() => {
            if (busy || specificDisabledReason) return;
            onChooseBuild(target);
          }}
        >
          {t("services.deployMenuSpecificBuild")}
        </PermissionMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

/**
 * Tab-level Override confirmation and Specific Build Picker dialogs driven by
 * `useBuildSourceServiceDeploy`, mounted only while open.
 */
export function BuildSourceServiceDeployDialogs({
  buildSourceId,
  controller,
}: {
  buildSourceId: string;
  controller: BuildSourceServiceDeployController;
}) {
  const { override, pickerTarget } = controller;
  return (
    <>
      {override ? (
        <OverrideDeployConfirmDialog
          open
          serviceBase={serviceBaseForType(override.target.type)}
          serviceId={override.target.id}
          deployId={override.deployId}
          onClose={controller.closeOverride}
          onConfirm={controller.confirmOverride}
        />
      ) : null}

      {pickerTarget ? (
        <BuildSourceSpecificBuildDialog
          key={pickerTarget.id}
          buildSourceId={buildSourceId}
          target={pickerTarget}
          busy={controller.busy}
          onClose={controller.closePicker}
          onConfirm={controller.confirmPickerBuild}
        />
      ) : null}
    </>
  );
}

function BuildSourceSpecificBuildDialog({
  buildSourceId,
  target,
  busy,
  onClose,
  onConfirm,
}: {
  buildSourceId: string;
  target: BuildSourceDeployTarget;
  busy: boolean;
  onClose: () => void;
  onConfirm: (buildId: string) => void;
}) {
  const { t } = useTranslations();
  const { currentWorkspaceId } = useWorkspace();
  const [selectedBuildId, setSelectedBuildId] = useState("");
  const deployActions = useDeployActions(target.id);
  const permissionReason = projectionReason(
    deployActions,
    currentWorkspaceId,
    target.id,
    "deploy",
    t,
  );
  const blocked = permissionReason ?? target.suspendedReason ?? undefined;

  return (
    <ConfirmDialog
      open
      onOpenChange={(open) => !open && onClose()}
      title={t("services.deployBuildTitle")}
      description={t("buildSources.deployBuildToServiceBody", {
        name: target.name,
      })}
      cancelLabel={t("services.confirmCancel")}
      confirmLabel={t("services.deployBuildConfirm")}
      destructive={false}
      pending={busy}
      closeOnConfirm={false}
      confirmDisabled={!selectedBuildId || !!blocked}
      onConfirm={() => {
        if (blocked || !selectedBuildId) return;
        onConfirm(selectedBuildId);
      }}
    >
      <SpecificBuildPicker
        buildSourceId={buildSourceId}
        selectedBuildId={selectedBuildId}
        onSelect={setSelectedBuildId}
      />
      <ConfirmGateStatus reason={blocked} />
    </ConfirmDialog>
  );
}
