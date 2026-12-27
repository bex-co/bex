import { ApolloLink, type ErrorLike } from "@apollo/client";
import { canonicalStringify } from "@apollo/client/utilities";
import { catchError, of, tap, throwError, timeout } from "rxjs";
import {
  WRITE_OUTCOME_UNKNOWN,
  graphQLErrorCode,
  outcomeUnknownMessage,
} from "@/common/lib/graphql-error";
import { dismissOutcomeUnknown } from "@/common/lib/outcome-unknown-toast";
import { UnavailableError } from "@/common/lib/unavailable-error";

/**
 * How long the browser waits for the answer to an operation, retries included.
 * Without it, a network that is connected but passes nothing spins a page for
 * as long as the browser itself waits, which has no end.
 *
 * bex-api ends every GraphQL request itself, with an answer within 30 s
 * (`HTTPWriteTimeout`), so no operation needs a longer limit of its own, and a
 * batch no longer one than its slowest member. This is two of those: one
 * attempt that ran out at bex-api (its 503 at 28 s), the wait before the next,
 * and that one's answer. Production has had exactly that (2026-12-23: answers
 * after 22 to 27 s to reads whose first attempts had ended at 28), and of
 * 127,940 answered browser requests in the week to 2026-12-26 none took over
 * 30 s at the edge.
 */
export const REQUEST_LIMIT_MS = 60_000;

/**
 * How long a query that ran out stands for the same query asked again. A
 * detail page's loader waits for the page's own read, and a page whose loader
 * got no answer reads it itself as it mounts, which is the same wait a second
 * time: two minutes of skeleton. The page mounts well within this; a person who
 * reads the error and tries again comes later.
 */
const SAME_WAIT_MS = 2_000;

/**
 * When a request that failed without an answer had waited for one. The browser
 * gives up by itself on a connection it finds dead: Chrome, over HTTP/2, 40 s
 * after sending a POST that the server then still ran (measured 2026-12-26),
 * and never before the 10 it waits for a ping. A request that was never sent
 * (offline, refused) fails at once.
 */
const BROWSER_GAVE_UP_MS = 10_000;

/** bex-api's own answer to a mutation that ran out of time. */
function outcomeUnknown() {
  return {
    data: null,
    errors: [
      {
        message: outcomeUnknownMessage(),
        extensions: { code: WRITE_OUTCOME_UNKNOWN },
      },
    ],
  };
}

/**
 * Ends an operation that got no answer, with everything below it: the retries
 * and the request itself, which unsubscribing aborts (a batch's once none of
 * its members waits).
 *
 * - A query fails as on any lost connection, so its page offers its own retry
 *   (`UnavailableError`, which the route error page draws as an outage).
 * - A mutation may have been committed, also when the browser gave up on it
 *   first. It ends with the answer bex-api gives when one runs out of time
 *   there, which each surface words as an outcome nobody knows and not as a
 *   failure (`failedWriteKey`, `failureTitle`). A toast that says so goes when
 *   the same change is answered, also where that answer raises none.
 */
export function createTimeLimitLink(): ApolloLink {
  const ranOutAt = new Map<string, number>();
  const unconfirmed = new Set<string | undefined>();
  const failure = () =>
    throwError(() => new UnavailableError("no answer from bex-api"));

  return new ApolloLink((operation, forward) => {
    if (operation.operationType === "mutation") {
      const sentAt = Date.now();
      return forward(operation).pipe(
        catchError((error: ErrorLike) =>
          error.name === "TypeError" &&
          Date.now() - sentAt >= BROWSER_GAVE_UP_MS
            ? of(outcomeUnknown())
            : throwError(() => error),
        ),
        timeout({ first: REQUEST_LIMIT_MS, with: () => of(outcomeUnknown()) }),
        tap(({ errors }) => {
          const unknown = errors?.some(
            (item) => graphQLErrorCode(item) === WRITE_OUTCOME_UNKNOWN,
          );
          if (unknown) unconfirmed.add(operation.operationName);
          else if (unconfirmed.delete(operation.operationName)) {
            dismissOutcomeUnknown();
          }
        }),
      );
    }
    const key =
      operation.operationName + canonicalStringify(operation.variables);
    for (const [ended, at] of ranOutAt) {
      // Either way: the clock may have been set back.
      if (Math.abs(Date.now() - at) >= SAME_WAIT_MS) ranOutAt.delete(ended);
    }
    if (ranOutAt.has(key)) return failure();
    return forward(operation).pipe(
      timeout({
        first: REQUEST_LIMIT_MS,
        with: () => {
          ranOutAt.set(key, Date.now());
          return failure();
        },
      }),
    );
  });
}
