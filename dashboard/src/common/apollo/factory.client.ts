import {
  ApolloClient,
  ApolloLink,
  HttpLink,
  InMemoryCache,
} from "@apollo/client";
import { BatchHttpLink } from "@apollo/client/link/batch-http";
import { config } from "@/config/config";
import { apolloCacheConfig } from "./cache";
import { apolloDefaultOptions } from "./default-options";
import { createRetryLink } from "./retry-link";
import { createTimeLimitLink } from "./time-limit-link";
import { bypassesBatch } from "./batch-split";
import { createAuthErrorLink } from "./auth-error-link";
import { createTelemetryLink } from "./telemetry-link";
import {
  handleEmailVerificationRequired,
  handleUnauthenticated,
} from "./auth-redirect";
import { reportLoginRefusal } from "@/features/workspaces/lib/workspace-login-block";

let clientInstance: ReturnType<typeof createApolloCsrClientImpl> | null = null;

/**
 * Why BatchHttpLink (not GraphQL aliases) for w4/m100 t002: bex-api admits
 * auth once per HTTP request, and the Metrics page historically fired 23–34
 * concurrent POSTs — colliding with the session whoami in-flight budget. A
 * batch collapses the whole page's simultaneous reads into one (or few) POSTs
 * while keeping each operation's cache key and error identity intact. Aliases
 * would couple every chart into one document so a single shed fails them all.
 * w4/m100/t001 has since raised that budget to 64 per session, and the Metrics
 * charts go alone again (useMetrics, w22/118), as Render's dashboard sends
 * every operation.
 */
function createTerminatingLink() {
  const options: HttpLink.Options = {
    uri: config.apiUrl,
    fetch,
    credentials: "include",
  };
  return ApolloLink.split(
    bypassesBatch,
    new HttpLink(options),
    new BatchHttpLink({
      ...options,
      // Keep under the server's batch cap of 32, so a page's simultaneous
      // reads still go in one HTTP round trip.
      batchMax: 32,
      batchInterval: 10,
    }),
  );
}

/** Create an Apollo client for client-side rendering. */
function createApolloCsrClientImpl() {
  return new ApolloClient({
    link: ApolloLink.from([
      // First, so it counts each mutation's final outcome, after the retry link.
      createTelemetryLink(),
      // Outside the retry link, so it sees the final error after that has had its
      // say (w3/m80 t001): a 401 on an already-mounted page re-checks the
      // session and, if it's gone, redirects to login instead of leaving a
      // dead-end error card. It never retries — a 401 is an answer, not a blip.
      // The same link reports the login requirement refusals
      // (WORKSPACE_2FA_REQUIRED, WORKSPACE_GOOGLE_LOGIN_REQUIRED) of a
      // workspace or an org, which WorkspaceLoginGate and the org pages'
      // shell turn into one dialog.
      createAuthErrorLink(
        () => void handleUnauthenticated(),
        handleEmailVerificationRequired,
        reportLoginRefusal,
      ),
      // Above the retry link, so an operation's retries share its one limit.
      createTimeLimitLink(),
      // Retry transient read failures (w1/m52 t003) so a roll window's 502 or
      // connection reset self-heals instead of stranding an error state.
      createRetryLink(),
      createTerminatingLink(),
    ]),
    cache: new InMemoryCache(apolloCacheConfig),
    defaultOptions: apolloDefaultOptions,
  });
}

export function createApolloCsrClient() {
  if (!clientInstance) {
    clientInstance = createApolloCsrClientImpl();
  }
  return clientInstance;
}
