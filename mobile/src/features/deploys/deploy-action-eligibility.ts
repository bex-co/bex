import { validServiceDeepLink } from "../navigation/deep-link";
import type {
  DeployActionError,
  DeployActionRequest,
} from "./deploy-action-types";

// Target SELECTORS, not eligibility: the deployActions projection answers
// whether a cancelable/rollbackable row exists for the service, while deploy
// history names the concrete row to act on. These sets stay client-side only
// to pick that row — they never gate whether the verb may run.
const cancelableStatuses = new Set([
  "created",
  "queued",
  "build_in_progress",
  "pre_deploy_in_progress",
  "update_in_progress",
]);

const deployIDPattern = /^dep-[a-z0-9-]+$/;
const requestIDPattern = /^[A-Za-z0-9._~-]{1,128}$/;

export function isCancelableDeployStatus(status: string): boolean {
  return cancelableStatuses.has(status);
}

/**
 * A rollback target is a PREVIOUS deploy whose build can still be rolled back
 * to. The server refuses the live one ("already live — nothing to roll back
 * to"), one whose build is no longer kept (`buildAvailable` false: gone from
 * the registry, or a Free web service's build 7 days old), one built for a
 * runtime other than the service's current one (`runtimeChanged`, w41/m5) and
 * one whose settings are no longer stored (`settingsAvailable` false,
 * w34-routine/653), so none of them may be picked (dashboard parity).
 */
export function isRollbackTarget(deploy: {
  status: string;
  buildAvailable?: boolean | null;
  runtimeChanged?: boolean | null;
  settingsAvailable?: boolean | null;
}): boolean {
  return (
    deploy.status === "deactivated" &&
    deploy.buildAvailable !== false &&
    deploy.runtimeChanged !== true &&
    deploy.settingsAvailable !== false
  );
}

export type DeployActionEligibility =
  { allowed: true } | { allowed: false; error: DeployActionError };

export function deployActionEligibility(
  request: DeployActionRequest,
): DeployActionEligibility {
  if (!requestIDPattern.test(request.requestId)) {
    return denied("The deploy confirmation identifier is invalid.");
  }
  if (!validServiceDeepLink(request.serviceId)) {
    return denied("The service identifier is invalid.");
  }
  if (
    request.action !== "trigger" &&
    !deployIDPattern.test(request.target.id)
  ) {
    return denied("The deploy identifier is invalid.");
  }
  // Eligibility itself is the server's per-service decision, captured at
  // confirmation time: suspension, open-deploy, rollback-target, and billing
  // preconditions all live in the projection (and are rechecked by the verb
  // at dispatch). A missing or unanswerable decision fails closed.
  const server = request.server;
  if (!server) {
    return unavailable("Deploy eligibility is currently unavailable.");
  }
  if (server.outcome === "denied") {
    return {
      allowed: false,
      error: {
        code: "forbidden",
        message: "The deploy action is not permitted.",
        delivery: "not_sent",
        refreshRequired: false,
        retry: "none",
      },
    };
  }
  if (server.outcome !== "allowed") {
    return unavailable("Deploy eligibility is currently unavailable.");
  }
  if (server.precondition !== "") {
    return denied(blockedMessage(server.precondition), "conflict");
  }
  return { allowed: true };
}

function blockedMessage(precondition: string): string {
  switch (precondition) {
    case "suspended":
      return "The service is suspended.";
    case "no_active_deploy":
      return "There is no active deploy.";
    case "no_eligible_rollback_target":
      return "There is no eligible rollback target.";
    case "billing_blocked":
      return "Billing enforcement blocks this action.";
    case "build_source_not_built":
      return "The service's build source has not built yet.";
    default:
      return "The deploy action is currently unavailable.";
  }
}

function unavailable(message: string): DeployActionEligibility {
  return {
    allowed: false,
    error: {
      code: "unavailable",
      message,
      delivery: "not_sent",
      refreshRequired: true,
      retry: "after_refresh",
    },
  };
}

function denied(
  message: string,
  code: DeployActionError["code"] = "invalid_request",
): DeployActionEligibility {
  return {
    allowed: false,
    error: {
      code,
      message,
      delivery: "not_sent",
      refreshRequired: code === "conflict",
      retry: code === "conflict" ? "after_refresh" : "none",
    },
  };
}
