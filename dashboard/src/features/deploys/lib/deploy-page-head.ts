import { childResourceStateHead } from "@/common/lib/document-head";

/**
 * Document title override for a deploy detail or Confirm Rollback route
 * (w3/171): inherits the parent service's title while the service is not ready
 * or the deploy itself is ready; otherwise titles the tab to match the state
 * heading the deploy page draws.
 */
export function deployPageHead(
  layoutRouteId: "/services/$serviceId" | "/static/$serviceId",
) {
  return childResourceStateHead(layoutRouteId, {
    notFoundKey: "common.deployNotFoundTitle",
    errorKey: "deploys.loadErrorTitle",
  });
}
