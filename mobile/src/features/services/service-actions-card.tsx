import { forwardRef, useEffect, useImperativeHandle, useRef } from "react";
import { useMutation } from "@apollo/client/react";
import { DashboardCard } from "@/components/dashboard-card";
import {
  SafeActionPanel,
  defineSafeAction,
  mobileLifecycleResult,
  type MobileActionOption,
  type MobileActionRunResult,
} from "@/components/safe-action";
import { formatTimestamp } from "@/common/format-util";
import { useTranslations } from "@/common/hooks/use-translations";
import { useHeldAccess } from "@/features/capabilities/use-held-access";
import {
  MobileCancelDeployDocument,
  MobileRestartServiceDocument,
  MobileResumeServiceDocument,
  MobileRollbackServiceDocument,
  MobileSuspendServiceDocument,
  MobileTriggerDeployDocument,
} from "@/generated-graphql";
import {
  DeployActionController,
  isCancelableDeployStatus,
  isRollbackTarget,
  type DeployAction,
  type DeployActionError,
  type DeployServerGate,
  type DeployTarget,
} from "@/features/deploys/deploy-actions";
import {
  executableSnapshot,
  useDeployActions,
  useServerActions,
} from "@/features/capabilities/api/use-resource-actions";
import {
  blockedReasonKey,
  presentAction,
  resourceDecision,
  shownDecision,
  type ResourceActionId,
} from "@/features/capabilities/resource-actions";
import { useWorkspace } from "@/features/workspaces/workspace-provider";
import {
  ServiceLifecycleController,
  type ServiceLifecycleAction,
  type ServiceLifecycleDecision,
  type ServiceLifecycleResource,
} from "./lifecycle";

const triggerDeploy = defineSafeAction("trigger-deploy", "service");
const cancelDeploy = defineSafeAction("cancel-deploy", "deploy");
const rollbackService = defineSafeAction("rollback-service", "deploy");
const restartService = defineSafeAction("restart-service", "service");
const suspendService = defineSafeAction("suspend-service", "service");
const resumeService = defineSafeAction("resume-service", "service");

export type MobileDeployActionTarget = {
  id: string;
  status: string;
  rollbackOf?: string | null;
  buildAvailable?: boolean | null;
  runtimeChanged?: boolean | null;
  settingsAvailable?: boolean | null;
  /** What tells it from the others: when it was made and what it runs. */
  time: string | null;
  version: string | null;
};

export type ServiceActionsCardHandle = { refresh: () => Promise<void> };

export const ServiceActionsCard = forwardRef<
  ServiceActionsCardHandle,
  {
    service: ServiceLifecycleResource;
    autoDeploy: boolean;
    deploys: MobileDeployActionTarget[];
    refreshService: () => Promise<ServiceLifecycleResource | null>;
    refreshDeploys: () => Promise<MobileDeployActionTarget[]>;
  }
>(function ServiceActionsCard(
  { service, autoDeploy, deploys, refreshService, refreshDeploys },
  ref,
) {
  const { t, language } = useTranslations();
  const { selected } = useWorkspace();
  const workspaceId = selected?.id ?? null;
  const canOperate = useHeldAccess("can_operate").open;
  // Authoritative per-resource decisions (ADR087 projections), re-read when
  // the service or its latest deploy on the page changes. Both must be
  // ready for this exact service before any option renders — denied actions
  // are absent, permitted-but-blocked actions stay visible with their reason,
  // and anything else fails closed to no options.
  const evidence = [
    service.suspended,
    service.phase,
    deploys[0]?.id,
    deploys[0]?.status,
  ];
  const serverState = useServerActions(service.id, ...evidence);
  const deployState = useDeployActions(service.id, ...evidence);
  const serverSnapshot =
    serverState.status === "ready" ? serverState.snapshot : null;
  const deploySnapshot =
    deployState.status === "ready" ? deployState.snapshot : null;
  const ready = serverSnapshot !== null && deploySnapshot !== null;
  const decide = (action: ResourceActionId) =>
    ready
      ? shownDecision(serverSnapshot, workspaceId, service.id, action)
      : null;
  const decideDeploy = (action: ResourceActionId) =>
    ready
      ? shownDecision(deploySnapshot, workspaceId, service.id, action)
      : null;
  const blockedCopy = (action: ResourceActionId) => {
    const decision =
      action === "deploy" || action === "cancel_deploy" || action === "rollback"
        ? decideDeploy(action)
        : decide(action);
    const presentation = presentAction(decision);
    return presentation.kind === "blocked"
      ? t(blockedReasonKey(presentation.precondition, action))
      : undefined;
  };
  const serviceRef = useRef(service);
  const deploysRef = useRef(deploys);
  const refreshServiceRef = useRef(refreshService);
  const refreshDeploysRef = useRef(refreshDeploys);
  const serverGate = executableSnapshot(serverState);
  const deployGate = executableSnapshot(deployState);
  const checking = !serverGate || !deployGate;
  const serverSnapshotRef = useRef(serverGate);
  const deploySnapshotRef = useRef(deployGate);
  const workspaceIdRef = useRef(workspaceId);
  serviceRef.current = service;
  deploysRef.current = deploys;
  refreshServiceRef.current = refreshService;
  refreshDeploysRef.current = refreshDeploys;
  serverSnapshotRef.current = serverGate;
  deploySnapshotRef.current = deployGate;
  workspaceIdRef.current = workspaceId;

  const [suspend] = useMutation(MobileSuspendServiceDocument);
  const [resume] = useMutation(MobileResumeServiceDocument);
  const [restart] = useMutation(MobileRestartServiceDocument);
  const [trigger] = useMutation(MobileTriggerDeployDocument);
  const [cancel] = useMutation(MobileCancelDeployDocument);
  const [rollback] = useMutation(MobileRollbackServiceDocument);
  const mutationsRef = useRef({
    suspend,
    resume,
    restart,
    trigger,
    cancel,
    rollback,
  });
  mutationsRef.current = {
    suspend,
    resume,
    restart,
    trigger,
    cancel,
    rollback,
  };

  const lifecycleRef = useRef<ServiceLifecycleController | null>(null);
  if (!lifecycleRef.current) {
    lifecycleRef.current = new ServiceLifecycleController({
      mutate: {
        suspend: async (id, confirmation) => {
          await mutationsRef.current.suspend({
            variables: { id, confirm: confirmation },
          });
        },
        resume: async (id) => {
          await mutationsRef.current.resume({ variables: { id } });
        },
        restart: async (id) => {
          await mutationsRef.current.restart({
            variables: { serviceId: id },
          });
        },
      },
      refresh: (id) =>
        refreshServiceRef
          .current()
          .then((next) => (next?.id === id ? next : null)),
    });
  }

  const deployControllerRef = useRef<DeployActionController | null>(null);
  if (!deployControllerRef.current) {
    deployControllerRef.current = new DeployActionController({
      trigger: async (serviceId) => {
        const result = await mutationsRef.current.trigger({
          variables: { serviceId },
        });
        return { deploy: result.data?.triggerDeploy ?? null };
      },
      cancel: async (serviceId, deployId) => {
        const result = await mutationsRef.current.cancel({
          variables: { serviceId, deployId },
        });
        return { deploy: result.data?.cancelDeploy ?? null };
      },
      rollback: async (serviceId, deployId) => {
        const result = await mutationsRef.current.rollback({
          variables: { serviceId, deployId },
        });
        return { deploy: result.data?.rollbackService ?? null };
      },
    });
  }

  useEffect(() => {
    const deployController = deployControllerRef.current;
    return () => deployController?.clear();
  }, [service.id]);

  async function refreshDecisions() {
    await Promise.all([serverState.refresh(), deployState.refresh()]);
  }
  useImperativeHandle(ref, () => ({ refresh: refreshDecisions }));

  // Once shown, the card stays while the page is open: the result of an
  // action is on it, and a re-read that fails must not take that away.
  const shown = useRef(false);
  const unavailable =
    serverState.status === "unavailable" ||
    deployState.status === "unavailable";
  if (canOperate && (ready || unavailable)) shown.current = true;

  // ADR087 detail matrix: lifecycle, deploy, cancel and rollback require
  // confirmed can_operate (a rollback since w9/m622, Render's "Trigger
  // rollbacks"), each also probed server-side per action. On confirmed
  // absence the whole Actions card is absent — never an empty card, never a
  // control that 403s on tap. Presentation eligibility comes from the server
  // projections; deploy history only SELECTS the concrete cancel/rollback
  // target row.
  if (!canOperate || !shown.current) return null;

  const options: MobileActionOption[] = [];
  const lifecycleActions = [
    { action: "restart", definition: restartService },
    { action: "suspend", definition: suspendService },
    { action: "resume", definition: resumeService },
  ] as const;
  for (const { action, definition } of lifecycleActions) {
    // Render does not offer it for a static site, although the server allows it.
    if (action === "restart" && service.type === "static_site") continue;
    // Denied, unavailable, or missing rows are absent, never disabled.
    if (presentAction(decide(action)).kind === "hidden") continue;
    const blocked = blockedCopy(action);
    options.push({
      key: `service:${action}`,
      definition,
      target: { kind: "service", id: service.id, label: service.name },
      label: t(`safeActions.actions.${action}Service`),
      disabledReason: blocked,
      checking,
      run: async (serverConfirmation, _retryIdentity, accepted) => {
        const outcome = await runServiceLifecycle(
          lifecycleRef.current!,
          action,
          serviceRef.current,
          serverConfirmation,
          lifecycleGateFor(action),
          accepted,
        );
        // Eligibility may have changed (suspend/resume flips every sibling
        // precondition); recheck both projections alongside the data refresh
        // the controller already performs.
        void refreshDecisions();
        return outcome;
      },
    });
  }

  const triggerDecision = decideDeploy("deploy");
  if (presentAction(triggerDecision).kind !== "hidden") {
    options.unshift({
      key: "deploy:trigger",
      definition: triggerDeploy,
      target: { kind: "service", id: service.id, label: service.name },
      label: t("safeActions.actions.triggerDeploy"),
      disabledReason: blockedCopy("deploy"),
      checking,
      run: (_serverConfirmation, retryIdentity, accepted) =>
        runDeployAction(
          deployControllerRef.current!,
          "trigger",
          serviceRef.current,
          undefined,
          retryIdentity!,
          deploysRef.current,
          refreshDeploysRef.current,
          refreshDecisions,
          deployGateFor("trigger"),
          accepted,
        ),
    });
  }

  const cancelDecision = decideDeploy("cancel_deploy");
  const cancelTarget = deploys.find(
    (deploy) => deploy.id && isCancelableDeployStatus(deploy.status),
  );
  // Cancel needs a concrete open row to name; the server answers only whether
  // one exists. Blocked-without-target (no_active_deploy) stays absent — the
  // terminal history itself is the explanation.
  if (
    cancelDecision !== null &&
    presentAction(cancelDecision).kind === "ready" &&
    cancelTarget
  ) {
    options.push(
      deployOption(
        cancelDeploy,
        "cancel",
        cancelTarget,
        t("safeActions.actions.cancelDeploy"),
        refreshDecisions,
      ),
    );
  }
  const rollbackDecision = decideDeploy("rollback");
  const rollbackTarget = deploys.find(
    (deploy) => deploy.id && isRollbackTarget(deploy),
  );
  if (presentAction(rollbackDecision).kind !== "hidden") {
    if (rollbackTarget) {
      options.push({
        ...deployOption(
          rollbackService,
          "rollback",
          rollbackTarget,
          t("safeActions.actions.rollbackDeploy"),
          refreshDecisions,
        ),
        disabledReason: blockedCopy("rollback"),
        warning: autoDeploy ? t("safeActions.autoDeployOff") : undefined,
      });
    }
  }

  // Confirm-time reads: the run closures below execute when the user confirms,
  // not when the option rendered, so they re-read the CURRENT projection
  // snapshot. A flipped outcome or precondition fails in the controller
  // instead of silently reusing the earlier confirmation.
  function lifecycleGateFor(
    action: ServiceLifecycleAction,
  ): ServiceLifecycleDecision | null {
    const snapshot = serverSnapshotRef.current;
    if (!snapshot) return null;
    const decision = resourceDecision(
      snapshot,
      workspaceIdRef.current,
      serviceRef.current.id,
      action,
    );
    return decision
      ? { outcome: decision.outcome, precondition: decision.precondition }
      : null;
  }

  function deployGateFor(action: "trigger" | "cancel" | "rollback") {
    const snapshot = deploySnapshotRef.current;
    if (!snapshot) return null;
    const decision = resourceDecision(
      snapshot,
      workspaceIdRef.current,
      serviceRef.current.id,
      action === "trigger"
        ? "deploy"
        : action === "cancel"
          ? "cancel_deploy"
          : "rollback",
    );
    return decision
      ? { outcome: decision.outcome, precondition: decision.precondition }
      : null;
  }

  function deployOption(
    definition: typeof cancelDeploy | typeof rollbackService,
    action: "cancel" | "rollback",
    target: MobileDeployActionTarget,
    label: string,
    refresh: () => Promise<void>,
  ): MobileActionOption {
    return {
      key: `deploy:${action}:${target.id}`,
      definition,
      target: {
        kind: "deploy",
        id: target.id,
        label: service.name,
        details: [
          action === "rollback"
            ? t("activity.rollbackTo", { deploy: target.id })
            : target.id,
          target.version,
          target.time === null ? null : formatTimestamp(target.time, language),
        ].filter((line) => line !== null),
      },
      label,
      checking,
      run: (_serverConfirmation, retryIdentity, accepted) =>
        runDeployAction(
          deployControllerRef.current!,
          action,
          serviceRef.current,
          target,
          retryIdentity!,
          deploysRef.current,
          refreshDeploysRef.current,
          refresh,
          deployGateFor(action),
          accepted,
        ),
    };
  }

  return (
    <DashboardCard title={t("safeActions.cardTitle")}>
      <SafeActionPanel
        key={service.id}
        options={options}
        emptyMessage={
          ready ? undefined : t("resourceActions.blocked.unavailable")
        }
      />
    </DashboardCard>
  );
});

async function runServiceLifecycle(
  controller: ServiceLifecycleController,
  action: ServiceLifecycleAction,
  resource: ServiceLifecycleResource,
  serverConfirmation: string | undefined,
  decision: ServiceLifecycleDecision | null,
  onAccepted?: () => void,
): Promise<MobileActionRunResult> {
  const result = await controller.run({
    action,
    resource,
    confirmed: true,
    serverConfirmation,
    decision,
    onAccepted,
  });
  return mobileLifecycleResult(result);
}

async function runDeployAction(
  controller: DeployActionController,
  action: DeployAction,
  service: ServiceLifecycleResource,
  target: DeployTarget | undefined,
  requestId: string,
  before: MobileDeployActionTarget[],
  refresh: () => Promise<MobileDeployActionTarget[]>,
  refreshEligibility: () => Promise<void>,
  server: DeployServerGate,
  onAccepted?: () => void,
): Promise<MobileActionRunResult> {
  const request =
    action === "trigger"
      ? {
          action,
          requestId,
          serviceId: service.id,
          server,
        }
      : {
          action,
          requestId,
          serviceId: service.id,
          server,
          target: target!,
        };
  const result = await controller.execute(request);
  if (result.outcome === "accepted") onAccepted?.();
  const after = await refresh().catch(() => []);
  // A successful or ambiguous action re-resolves every precondition (a new
  // deploy flips cancel/rollback; a suspension flips trigger/rollback).
  void refreshEligibility();
  if (result.outcome === "accepted") {
    const observed = after.find((deploy) => deploy.id === result.deployId);
    if (observed) controller.markConverged(requestId, observed.status);
    return { status: "success" };
  }
  if (
    result.outcome === "unknown" &&
    deployOutcomeObserved(action, target, before, after)
  ) {
    return { status: "success" };
  }
  if (result.outcome === "unknown") return { status: "timeout" };
  return deployErrorResult(result.error);
}

function deployOutcomeObserved(
  action: DeployAction,
  target: DeployTarget | undefined,
  before: MobileDeployActionTarget[],
  after: MobileDeployActionTarget[],
): boolean {
  if (action === "cancel") {
    return after.some(
      (deploy) => deploy.id === target?.id && deploy.status === "canceled",
    );
  }
  if (action === "rollback") {
    return after.some((deploy) => deploy.rollbackOf === target?.id);
  }
  const beforeIds = new Set(before.map((deploy) => deploy.id));
  return after.some((deploy) => !beforeIds.has(deploy.id));
}

function deployErrorResult(error: DeployActionError): MobileActionRunResult {
  const statusCode =
    error.code === "conflict" || error.code === "not_found"
      ? 409
      : error.code === "forbidden"
        ? 403
        : undefined;
  return {
    status: "error",
    error: Object.assign(new Error(error.message), {
      code: error.code,
      statusCode,
      cause: error.cause,
    }),
  };
}
