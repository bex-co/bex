import type { ApolloLink } from "@apollo/client";

// The server resolves a batch serially. An external request to Stripe or
// GitHub must not hold the rest of the page behind its network latency.
const EXTERNAL_API_READS = new Set([
  "BillingReadiness",
  "WorkspaceBillingInfo",
  "Repos",
]);

/**
 * Whether an operation goes in an HTTP request of its own instead of its
 * batch, in the browser and on the server alike. A batch uses its first
 * operation's signal for every member, so an independent cancellation lease
 * must never share that request (or its retry). A read whose answer is wanted
 * before its batch's slowest member also goes alone (`unbatched`): a create
 * page's plan catalog or Git connection, which the page's loading frame draws
 * from while the environments load (w1/182, w1/189), or a Metrics page's
 * request, latency and bandwidth chart (useMetrics, w22/m1176). So does a read
 * that waits on Stripe or GitHub (w22/m1090).
 */
export function bypassesBatch(operation: ApolloLink.Operation): boolean {
  const context = operation.getContext();
  return (
    !!context.fetchOptions?.signal ||
    context.unbatched === true ||
    EXTERNAL_API_READS.has(operation.operationName ?? "")
  );
}
