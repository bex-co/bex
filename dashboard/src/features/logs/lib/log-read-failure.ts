import { ServerError } from "@apollo/client/errors";
import {
  hasGraphQLErrorCode,
  isForbiddenError,
  isNotFoundError,
  isThrottledError,
} from "@/common/lib/graphql-error";
import { isLogStoreUnavailable } from "./log-store";

/**
 * Why a log read failed, in Render's explorer's kinds (its dashboard bundle's
 * `Logs-*.js` error state and `errors-*.js` classifier, read 2026-12-10;
 * w4/821). Each has a sentence of its own under the one title; any other
 * failure shows the server's own words.
 */
export type LogReadFailure =
  "timeout" | "unavailable" | "not-found" | "forbidden" | "rate-limited";

/** The gateway statuses Render reads as logs being unavailable. */
const UNAVAILABLE_STATUSES = new Set([502, 503, 504]);

/**
 * The kind of a failed log read, or null for a failure Render names by its
 * message. Render checks the timeout first, then a gateway status on the
 * transport, then the GraphQL error's status; bex decides by bex-api's code
 * (w5/m128), and by the status only where the rate limiter's or a gateway's
 * answer never reached GraphQL.
 */
export function logReadFailure(error: unknown): LogReadFailure | null {
  if (hasGraphQLErrorCode(error, "QUERY_TIMEOUT")) return "timeout";
  if (ServerError.is(error)) {
    if (UNAVAILABLE_STATUSES.has(error.statusCode)) return "unavailable";
    if (error.statusCode === 429) return "rate-limited";
  }
  if (isForbiddenError(error)) return "forbidden";
  if (isNotFoundError(error)) return "not-found";
  if (isThrottledError(error)) return "rate-limited";
  // bex-api's 503s for a log source it cannot read: no pod-log source
  // (`LOGS_UNAVAILABLE`, whose `errorCode` is Render's `logs_unavailable`) and
  // no durable store.
  if (
    hasGraphQLErrorCode(error, "logs_unavailable") ||
    isLogStoreUnavailable(error)
  ) {
    return "unavailable";
  }
  return null;
}
