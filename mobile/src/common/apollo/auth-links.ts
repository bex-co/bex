import { SetContextLink } from "@apollo/client/link/context";
import { ErrorLink } from "@apollo/client/link/error";
import { from, switchMap } from "rxjs";
import { isUnauthorized } from "./error-policy";

export type AuthCredentials = {
  getAccessToken: () => Promise<string>;
  forceRefresh: () => Promise<unknown>;
};

/**
 * Auth header + single 401→refresh→retry links.
 *
 * SetContextLink skips recomputation when an operation already carries
 * `authorization`. After a successful refresh the retry must clear that stale
 * automatic bearer so the next hop picks up the new token.
 *
 * A failed refresh is not a sign-out here: the session manager ends a refused
 * session itself and keeps one whose refresh only lost its connection.
 */
export function createAuthLinks(credentials: AuthCredentials) {
  const authLink = new SetContextLink(async (context) => {
    if (context.headers?.authorization) return context;
    const accessToken = await credentials.getAccessToken();
    return {
      headers: {
        ...context.headers,
        authorization: `Bearer ${accessToken}`,
      },
    };
  });

  const refreshLink = new ErrorLink(({ error, operation, forward }) => {
    if (!isUnauthorized(error) || operation.getContext().authRetried === true) {
      return;
    }
    operation.setContext({ authRetried: true });
    return from(credentials.forceRefresh()).pipe(
      switchMap(() => {
        operation.setContext((previous) => {
          const headers = { ...(previous.headers ?? {}) };
          delete headers.authorization;
          return { headers };
        });
        return forward(operation);
      }),
    );
  });

  return { authLink, refreshLink };
}
