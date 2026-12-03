import { ApolloClient, ApolloLink, InMemoryCache } from "@apollo/client";
import { Observable } from "rxjs";

/** How the fixture's bex-api answers one sandbox's suspendSandbox. */
type Refusal =
  /** A refusal with bex-api's own message. */
  | { message: string; code: string }
  /** The request never arrives: no message of bex-api's to show. */
  | "network";

/**
 * A client over a bex-api that records every operation it is sent and
 * accepts suspendSandbox, except for the sandboxes in `refusals`. The pages
 * run the real `useSuspendSandboxes` against it, so a test reads which
 * mutations left the page, and how a refusal comes back through Apollo.
 */
export function suspendApi() {
  const sent: Array<{ name: string; variables: Record<string, unknown> }> = [];
  const refusals = new Map<string, Refusal>();
  const link = new ApolloLink(
    (operation) =>
      new Observable((observer) => {
        sent.push({
          name: operation.operationName ?? "",
          variables: operation.variables,
        });
        const refusal = refusals.get(String(operation.variables["id"]));
        if (refusal === "network") {
          observer.error(new TypeError("Failed to fetch"));
          return;
        }
        observer.next(
          refusal
            ? {
                errors: [
                  {
                    message: refusal.message,
                    extensions: { code: refusal.code },
                  },
                ],
              }
            : { data: { suspendSandbox: true } },
        );
        observer.complete();
      }),
  );
  const client = new ApolloClient({ link, cache: new InMemoryCache() });
  return { client, sent, refusals };
}
