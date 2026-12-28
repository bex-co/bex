import {
  CombinedGraphQLErrors,
  LinkError,
  ServerError,
  ServerParseError,
} from "@apollo/client/errors";
import {
  graphQLErrorCodes,
  isForbiddenError,
  isThrottledError,
} from "@/common/lib/graphql-error";
import { isUnavailableError } from "@/common/lib/unavailable-error";

/**
 * Why a page's list could not be read, in the kinds Render's dashboard has a
 * sentence for (docs/render-artifacts/resource-not-found.md, w6/478).
 */
export type ListReadFailure =
  "forbidden" | "unavailable" | "rate-limited" | "offline" | "unknown";

/** The statuses a gateway answers with while nothing behind it does. */
const GATEWAY_STATUSES = new Set([502, 503, 504]);

/** Whether a gateway answered in bex-api's place. */
export function isGatewayError(error: unknown): boolean {
  return ServerError.is(error) && GATEWAY_STATUSES.has(error.statusCode);
}

/**
 * The kind of a failed list read. Render decides by the HTTP status of the
 * response or of each GraphQL error; bex decides by bex-api's code (w5/m128),
 * and by the status only where a gateway's or the rate limiter's answer never
 * reached GraphQL. A request that ran out of time counts as an outage, on
 * either side of the wire. `offline` is a request that got no answer at all.
 */
export function listReadFailure(error: unknown): ListReadFailure {
  if (isForbiddenError(error)) return "forbidden";
  if (
    isThrottledError(error) ||
    (ServerError.is(error) && error.statusCode === 429)
  ) {
    return "rate-limited";
  }
  if (
    isGatewayError(error) ||
    isUnavailableError(error) ||
    graphQLErrorCodes(error).some(
      (code) => code === "QUERY_TIMEOUT" || code.endsWith("_UNAVAILABLE"),
    )
  ) {
    return "unavailable";
  }
  const answered =
    CombinedGraphQLErrors.is(error) ||
    ServerError.is(error) ||
    ServerParseError.is(error);
  return !answered && LinkError.is(error) ? "offline" : "unknown";
}
