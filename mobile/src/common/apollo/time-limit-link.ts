import { ApolloLink } from "@apollo/client";
import { throwError, timeout } from "rxjs";
import { REQUEST_LIMIT_MS, RequestTimeoutError } from "../time-limit";

/**
 * Ends an operation that got no answer, with everything below: the wait for a
 * token, the retries and the request itself, which unsubscribing aborts.
 */
export function createTimeLimitLink(): ApolloLink {
  return new ApolloLink((operation, forward) =>
    forward(operation).pipe(
      timeout({
        first: REQUEST_LIMIT_MS,
        with: () => throwError(() => new RequestTimeoutError()),
      }),
    ),
  );
}
