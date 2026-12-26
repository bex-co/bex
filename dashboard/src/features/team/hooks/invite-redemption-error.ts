import { CombinedGraphQLErrors, ServerError } from "@apollo/client/errors";
import {
  graphQLErrorCodes,
  isOutcomeUnknownError,
} from "@/common/lib/graphql-error";

export type InviteRedemptionFailure =
  | "already-accepted"
  | "expired"
  | "plan-limit"
  | "email-mismatch"
  | "terminal"
  | "ambiguous";

const TERMINAL_CODES = new Set([
  "INVITE_INVALID",
  "UNAUTHENTICATED",
  "FORBIDDEN",
]);

/**
 * Classify only stable machine-readable outcomes as terminal. Unknown GraphQL,
 * transport, rate-limit, and service failures retain the capability because
 * the client cannot know whether the mutation committed.
 */
export function classifyInviteRedemptionError(
  error: unknown,
): InviteRedemptionFailure {
  if (CombinedGraphQLErrors.is(error)) {
    const codes = graphQLErrorCodes(error);
    if (codes.includes("INVITE_ALREADY_ACCEPTED")) return "already-accepted";
    if (codes.includes("INVITE_EXPIRED")) return "expired";
    if (codes.includes("INVITE_PLAN_LIMIT")) return "plan-limit";
    // Sent to another email (w10/m1104): the person must switch accounts.
    if (codes.includes("INVITE_EMAIL_MISMATCH")) return "email-mismatch";
    if (codes.some((code) => TERMINAL_CODES.has(code))) return "terminal";
    return "ambiguous";
  }

  if (ServerError.is(error)) {
    // These raw HTTP statuses prove refusal before GraphQL mutation execution:
    // malformed HTTP/GraphQL request, unauthenticated, or forbidden. A 404 can
    // come from a transient router/upstream miss, and an unstructured 409 does
    // not prove the invite mutation did not commit; both remain ambiguous until
    // the server supplies a stable GraphQL invite code.
    return [400, 401, 403].includes(error.statusCode)
      ? "terminal"
      : "ambiguous";
  }

  return "ambiguous";
}

/** What Join's failure shows in Render's invite dialog (w10/m1104): its email
 * mismatch sentence, bex's plan-limit explanation, that they may have joined
 * when no answer came in time, or Render's catch-all "We’re sorry. We weren’t
 * able to add you…". */
export function joinErrorOf(
  error: unknown,
): "email-mismatch" | "failed" | string {
  if (isOutcomeUnknownError(error)) return "common.outcomeUnknown";
  switch (classifyInviteRedemptionError(error)) {
    case "email-mismatch":
      return "email-mismatch";
    case "plan-limit":
      return "invites.planLimit";
    default:
      return "failed";
  }
}
