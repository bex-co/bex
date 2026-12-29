import { ApolloLink } from "@apollo/client";
import { throwError } from "rxjs";
import { dataBoundary } from "./data-boundary";
import type { CapabilityAction } from "@/features/capabilities/capability-policy";

let checkAccess: (action: CapabilityAction) => boolean = () => false;

export function assertCurrentAccess(action: CapabilityAction): void {
  if (!checkAccess(action))
    throw new Error("mobile access is not currently verified");
}

export function installAccessCheck(check: typeof checkAccess): () => void {
  checkAccess = check;
  return () => {
    if (checkAccess === check) checkAccess = () => false;
  };
}

/**
 * The permission bex-api checks for each operation of the app, or null for one
 * with a server scope of its own: bootstrap, invites and the caller's own
 * notifications must work before a workspace grant exists (opt-out included).
 * An operation that is not here is never sent. Never ask for more than bex-api
 * does: a role would lose a screen.
 */
export const OPERATION_ACCESS: Readonly<
  Record<string, CapabilityAction | null>
> = {
  MobileWorkspaces: null,
  MobileWorkspaceAccess: null,
  MobileViewerCapabilities: null,
  MobileReceivedInvites: null,
  MobileWorkspaceInvitePreview: null,
  MobileOrganizationInvitePreview: null,
  MobileAcceptWorkspaceInvite: null,
  MobileAcceptOrganizationInvite: null,
  MobileNotificationDeviceSubscriptions: null,
  MobileRegisterNotificationDeviceSubscription: null,
  MobileUnregisterNotificationDeviceSubscription: null,
  MobileRevokeNotificationDeviceSession: null,
  MobileNotificationInbox: null,
  MobileMarkPushNotificationRead: null,

  MobileResourceStatus: "can_view",
  MobileServiceSupervision: "can_view",
  MobileServerActions: "can_view",
  MobileDeployActions: "can_view",
  MobilePostgresLifecycle: "can_view",
  MobilePostgresPlans: "can_view",
  MobilePostgresSizes: "can_view",
  MobilePostgresTableScans: "can_view",
  MobileDatabaseActions: "can_view",
  MobileKeyValueLifecycle: "can_view",
  MobileKeyValuePlans: "can_view",
  MobileKeyValueActions: "can_view",

  MobileDeployHistory: "can_view_activity",
  MobileServiceEvents: "can_view_activity",
  MobileCronRuns: "can_view_activity",
  MobileMetricSnapshot: "can_view_activity",
  MobilePostgresCapacity: "can_view_activity",
  MobileKeyValueInsights: "can_view_activity",

  MobileUsageGlance: "can_view_billing",

  MobileAgentSessions: "can_operate",
  MobileAgentSession: "can_operate",
  MobileAgentSessionCapabilities: "can_operate",
  MobileCancelAgentSession: "can_operate",
  MobileTriggerDeploy: "can_operate",
  MobileCancelDeploy: "can_operate",
  MobileRollbackService: "can_operate",
  MobileRestartService: "can_operate",
  MobileSuspendService: "can_operate",
  MobileResumeService: "can_operate",
  MobileRunCronJob: "can_operate",
  MobileCancelCronRun: "can_operate",
  MobileRestartPostgres: "can_operate",
  MobileSuspendPostgres: "can_operate",
  MobileResumePostgres: "can_operate",
  MobileSuspendKeyValue: "can_operate",
  MobileResumeKeyValue: "can_operate",

  MobileAgentRepos: "can_create",
  MobileCreateAgentSession: "can_create",
};

export function createAccessLink() {
  return new ApolloLink((operation, forward) => {
    const name = operation.operationName ?? "";
    const action = Object.hasOwn(OPERATION_ACCESS, name)
      ? OPERATION_ACCESS[name]
      : undefined;
    // An operation that waited for a token can outlive its caller, workspace or
    // session, and HttpLink sends one whose signal was aborted before it.
    if (operation.getContext().fetchOptions?.signal?.aborted) {
      return throwError(() =>
        Object.assign(new Error("request canceled"), { name: "AbortError" }),
      );
    }
    if (action === null) return forward(operation);
    if (action === undefined) {
      return throwError(
        () => new Error(`${name || "operation"} is not in OPERATION_ACCESS`),
      );
    }
    if (
      operation.getContext().boundaryGeneration !==
        dataBoundary.getGeneration() ||
      !checkAccess(action)
    ) {
      return throwError(
        () => new Error("mobile access is not currently verified"),
      );
    }
    return forward(operation);
  });
}
