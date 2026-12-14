import { useCallback, useEffect, useRef, useState } from "react";
import { useApolloClient } from "@apollo/client/react";
import { useNavigate } from "@tanstack/react-router";
import { toast } from "sonner";
import { useTranslations } from "@/common/hooks/use-translations";
import { queryProjection } from "@/features/capabilities/api/query-projection";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { getAccessGeneration } from "@/features/capabilities/lib/access-generation";
import {
  gateAction,
  gateReason,
  resourceDecision,
  toResourceSnapshot,
} from "@/features/capabilities/lib/resource-actions";
import { findInProgressDeployForOverride } from "@/features/deploys/lib/override-deploy";
import { useTriggerDeploy } from "@/features/services/hooks/use-trigger-deploy";
import { serviceBaseForType } from "@/features/services/lib/service-base";
import { useWorkspace } from "@/features/workspaces/context/hooks";

/** Target linked service for a Build Source Services tab deploy action. */
export interface BuildSourceDeployTarget {
  id: string;
  name: string;
  type: string;
  suspendedReason: string | null;
}

export interface PendingOverrideDeploy {
  target: BuildSourceDeployTarget;
  buildId: string;
  deployId: string;
}

export interface BuildSourceServiceDeployController {
  busy: boolean;
  override: PendingOverrideDeploy | null;
  pickerTarget: BuildSourceDeployTarget | null;
  deployLatest: (target: BuildSourceDeployTarget, buildId: string) => void;
  chooseBuild: (target: BuildSourceDeployTarget) => void;
  closeOverride: () => void;
  confirmOverride: () => void;
  closePicker: () => void;
  confirmPickerBuild: (buildId: string) => void;
}

/**
 * Tab-level controller for Render's Build Source Services tab deploy actions
 * (`nue` / `k8` / `Qle`, w35/m1082): runs one shared
 * `triggerDeploy(serviceId, { buildId })`, checks the workspace's Override
 * Overlapping Deploy Policy via `findInProgressDeployForOverride`, and drives
 * `OverrideDeployConfirmDialog` ("Cancel in-progress deploy?") and the
 * `SpecificBuildPicker` dialog.
 */
export function useBuildSourceServiceDeploy(): BuildSourceServiceDeployController {
  const { t } = useTranslations();
  const { currentWorkspaceId } = useWorkspace();
  const capabilities = useCapabilities();
  const client = useApolloClient();
  const navigate = useNavigate();
  const { deploying, trigger } = useTriggerDeploy();
  const [checking, setChecking] = useState(false);
  const inFlight = useRef(false);
  const recheckAbort = useRef<AbortController | null>(null);
  const mounted = useRef(true);
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
      recheckAbort.current?.abort();
    };
  }, []);

  const [storedPicker, setPicker] = useState<{
    target: BuildSourceDeployTarget;
    workspaceId: string | null;
    generation: number;
  } | null>(null);
  const [storedOverride, setOverride] = useState<{
    target: BuildSourceDeployTarget;
    buildId: string;
    deployId: string;
    workspaceId: string | null;
    generation: number;
  } | null>(null);

  const picker =
    storedPicker &&
    storedPicker.workspaceId === currentWorkspaceId &&
    storedPicker.generation === capabilities.generation
      ? storedPicker
      : null;
  const override =
    storedOverride &&
    storedOverride.workspaceId === currentWorkspaceId &&
    storedOverride.generation === capabilities.generation
      ? storedOverride
      : null;
  const busy = checking || deploying;

  // Freshly verify deploy permission immediately before dispatching
  // triggerDeploy, honoring workspace/access-generation changes mid-flight.
  const dispatchDeploy = useCallback(
    async (target: BuildSourceDeployTarget, buildId: string) => {
      if (
        !currentWorkspaceId ||
        !capabilities.loaded ||
        capabilities.stale ||
        capabilities.unavailable
      ) {
        return false;
      }
      const accessGen = getAccessGeneration();
      recheckAbort.current?.abort();
      const ac = new AbortController();
      recheckAbort.current = ac;
      let decision = null;
      try {
        const rows = await queryProjection(
          client,
          "deployActions",
          target.id,
          currentWorkspaceId,
          ac.signal,
        );
        if (
          ac.signal.aborted ||
          !mounted.current ||
          getAccessGeneration() !== accessGen
        ) {
          return false;
        }
        if (rows) {
          decision = resourceDecision(
            toResourceSnapshot(currentWorkspaceId, target.id, rows),
            currentWorkspaceId,
            target.id,
            "deploy",
          );
        }
      } catch {
        if (
          ac.signal.aborted ||
          !mounted.current ||
          getAccessGeneration() !== accessGen
        ) {
          return false;
        }
        decision = null;
      } finally {
        if (recheckAbort.current === ac) recheckAbort.current = null;
      }
      const gate = gateAction(decision, decision ? "ready" : "unavailable");
      if (gate.kind !== "ready") {
        toast.error(gateReason(gate, t));
        return false;
      }
      const base = serviceBaseForType(target.type);
      const deployId = await trigger(target.id, {
        buildId,
        toastOnlyFailure: true,
        onViewDeploys: () => {
          void navigate({
            to: `${base}/$serviceId/deploys`,
            params: { serviceId: target.id },
          });
        },
      });
      if (deployId && mounted.current && getAccessGeneration() === accessGen) {
        toast.success(
          t("buildSources.deployingBuildToast", { name: target.name }),
          {
            action: {
              label: t("buildSources.deployingBuildView"),
              onClick: () =>
                void navigate({
                  to: `${base}/$serviceId/deploys/$deployId`,
                  params: { serviceId: target.id, deployId },
                }),
            },
          },
        );
      }
      return true;
    },
    [
      capabilities.loaded,
      capabilities.stale,
      capabilities.unavailable,
      client,
      currentWorkspaceId,
      navigate,
      t,
      trigger,
    ],
  );

  const runConfirmedDeploy = useCallback(
    async (target: BuildSourceDeployTarget, buildId: string) => {
      if (inFlight.current) return;
      inFlight.current = true;
      setChecking(true);
      try {
        await dispatchDeploy(target, buildId);
      } finally {
        inFlight.current = false;
        if (mounted.current) setChecking(false);
      }
    },
    [dispatchDeploy],
  );

  const confirmOrDeploy = useCallback(
    async (target: BuildSourceDeployTarget, buildId: string) => {
      if (inFlight.current) return;
      inFlight.current = true;
      setChecking(true);
      const accessGen = getAccessGeneration();
      try {
        const inProgressDeployId = await findInProgressDeployForOverride(
          client,
          currentWorkspaceId,
          target.id,
        );
        if (!mounted.current || getAccessGeneration() !== accessGen) return;
        if (inProgressDeployId) {
          setPicker(null);
          setOverride({
            target,
            buildId,
            deployId: inProgressDeployId,
            workspaceId: currentWorkspaceId,
            generation: capabilities.generation,
          });
          return;
        }
        const dispatched = await dispatchDeploy(target, buildId);
        if (dispatched && mounted.current) setPicker(null);
      } finally {
        inFlight.current = false;
        if (mounted.current) setChecking(false);
      }
    },
    [capabilities.generation, client, currentWorkspaceId, dispatchDeploy],
  );

  const deployLatest = useCallback(
    (target: BuildSourceDeployTarget, buildId: string) => {
      void confirmOrDeploy(target, buildId);
    },
    [confirmOrDeploy],
  );

  const chooseBuild = useCallback(
    (target: BuildSourceDeployTarget) => {
      setPicker({
        target,
        workspaceId: currentWorkspaceId,
        generation: capabilities.generation,
      });
    },
    [capabilities.generation, currentWorkspaceId],
  );

  const closeOverride = useCallback(() => setOverride(null), []);

  const confirmOverride = useCallback(() => {
    if (!override) return;
    const { target, buildId } = override;
    setOverride(null);
    void runConfirmedDeploy(target, buildId);
  }, [override, runConfirmedDeploy]);

  const closePicker = useCallback(() => setPicker(null), []);

  const confirmPickerBuild = useCallback(
    (buildId: string) => {
      if (!picker) return;
      void confirmOrDeploy(picker.target, buildId);
    },
    [confirmOrDeploy, picker],
  );

  return {
    busy,
    override: override
      ? {
          target: override.target,
          buildId: override.buildId,
          deployId: override.deployId,
        }
      : null,
    pickerTarget: picker?.target ?? null,
    deployLatest,
    chooseBuild,
    closeOverride,
    confirmOverride,
    closePicker,
    confirmPickerBuild,
  };
}
