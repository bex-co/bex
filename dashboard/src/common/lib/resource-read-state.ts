import { CombinedGraphQLErrors, ServerError } from "@apollo/client/errors";
import {
  graphQLErrorCode,
  isNotFoundError,
  isForbiddenError,
  joinHintWorkspaceId,
} from "@/common/lib/graphql-error";
import {
  isEmailVerificationRequiredError,
  isUnauthenticatedError,
} from "@/common/apollo/auth-error-link";
import { ownDeleteActive } from "@/common/lib/own-delete";
import type { RouteResource } from "@/common/lib/document-head";

/** The resources whose pages (or `/resource/<id>`, w3/159) draw Render's `ResourceNotFound`. */
export type MissingResourceKind =
  | "service"
  | "cronJob"
  | "database"
  | "keyValue"
  | "envGroup"
  | "sandboxGroup"
  | "sandbox"
  | "sandboxSnapshot"
  | "buildSource"
  | "blueprint"
  | "webhook"
  | "deploy"
  | "build"
  | "resource";

/** Each kind's title, whole per language ("Service deleted", "Build not
 *  found"), so a gendered language agrees with its noun. Kinds without a
 *  deleted variant always draw as not found. */
export const MISSING_TITLE_KEYS = {
  service: ["common.serviceNotFoundTitle", "common.serviceDeletedTitle"],
  cronJob: ["common.cronJobNotFoundTitle", "common.cronJobDeletedTitle"],
  database: ["common.databaseNotFoundTitle", "common.databaseNotFoundTitle"],
  keyValue: ["common.keyValueNotFoundTitle", "common.keyValueNotFoundTitle"],
  envGroup: ["common.envGroupNotFoundTitle", "common.envGroupNotFoundTitle"],
  sandboxGroup: [
    "common.sandboxGroupNotFoundTitle",
    "common.sandboxGroupDeletedTitle",
  ],
  sandbox: ["common.sandboxNotFoundTitle", "common.sandboxNotFoundTitle"],
  sandboxSnapshot: [
    "common.sandboxSnapshotNotFoundTitle",
    "common.sandboxSnapshotNotFoundTitle",
  ],
  buildSource: [
    "common.buildSourceNotFoundTitle",
    "common.buildSourceNotFoundTitle",
  ],
  blueprint: ["common.blueprintNotFoundTitle", "common.blueprintNotFoundTitle"],
  webhook: ["common.webhookNotFoundTitle", "common.webhookNotFoundTitle"],
  deploy: ["common.deployNotFoundTitle", "common.deployNotFoundTitle"],
  build: ["common.buildNotFoundTitle", "common.buildNotFoundTitle"],
  resource: ["common.resourceNotFoundTitle", "common.resourceNotFoundTitle"],
} as const;

/** The translation key for a missing resource kind's not-found heading/title. */
export function missingResourceNotFoundTitleKey(
  kind: MissingResourceKind,
): string {
  return MISSING_TITLE_KEYS[kind][0];
}

/**
 * Has this detail query settled on "there is no such resource"?
 *
 * A dead id is not a silent null. bex-api answers `server(id: "<dead>")` with
 * `data.server = null` AND an `errors` entry saying why (`NOT_FOUND`), so a
 * page that reads a bare `!error` treats every deleted resource as an outage.
 * Both halves are needed: settled-and-empty, and the error — if any — is a
 * not-found one (w6/m44).
 */
export function resourceNotFound(
  resource: unknown,
  loading: boolean,
  error: Error | undefined,
): boolean {
  return !loading && !resource && (!error || isNotFoundError(error));
}

/** The codes of a read that failed without an answer: a fault, a timeout or
 *  throttling. */
const TRANSIENT_CODES: ReadonlySet<string> = new Set([
  "INTERNAL",
  "QUERY_TIMEOUT",
  "rate_limited",
  "RATE_LIMITED",
  "AUTH_OVERLOADED",
]);

/**
 * Whether a failed refresh says nothing about the resource itself, so the
 * answer already on screen still stands (w39/m1): a network failure, a 5xx or
 * proxy status, throttling, a timeout, a backing store that is down, or a
 * GraphQL error with no code. Every other coded answer replaces the page: not
 * found, forbidden, a login requirement, and any code this does not know, so
 * data is never kept past an access refusal.
 */
export function isTransientReadError(error: unknown): boolean {
  if (CombinedGraphQLErrors.is(error)) {
    return error.errors.every((item) => {
      const code = graphQLErrorCode(item);
      return (
        code === null ||
        TRANSIENT_CODES.has(code) ||
        code.endsWith("_UNAVAILABLE")
      );
    });
  }
  return !(
    isUnauthenticatedError(error) ||
    isEmailVerificationRequiredError(error) ||
    (ServerError.is(error) && error.statusCode === 403)
  );
}

/**
 * Which state a settled-empty detail query draws in place of its page, as
 * Render's resource pages decide it (docs/render-artifacts/resource-not-found.md,
 * w3/m706), or null while it loads or once it has the resource:
 *
 * - `"not-found"`: bex-api resolved the id to nothing — the page's own
 *   not-found state ("Service not found", "Page not found", …).
 * - `"forbidden"`: the read was refused (`FORBIDDEN`) — Render's Access denied.
 * - `"unauthenticated"`: the session expired (401) — bex's Sign in state; the
 *   Apollo auth link is already arranging the login redirect (w3/m80).
 * - `"error"`: any other failure — Render's "An error occurred".
 *
 * The four are mutually exclusive, so a page never shows two at once. While a
 * delete this dashboard started is in flight or just done, a not-found read is
 * that delete's own doing: it stays null (the page keeps its frame) and the
 * delete flow owns the toast and the landing (w4/645).
 */
export type ResourceReadState =
  "not-found" | "forbidden" | "unauthenticated" | "error";

export function resourceReadState(
  resource: unknown,
  loading: boolean,
  error: Error | undefined,
  routeState?: RouteResource<unknown>["state"],
  isNotFound: (error: unknown) => boolean = isNotFoundError,
): ResourceReadState | null {
  if (resource) return null;
  // On SSR (or while a cache-and-network hook revalidates after the loader),
  // the route loader's settled non-ready verdict already knows the state, so
  // draw it directly instead of painting a skeleton first (w3/171).
  if (loading) {
    if (!routeState || routeState === "ready") return null;
    return routeState === "not-found" && ownDeleteActive() ? null : routeState;
  }
  // Apollo caches a refused read's null without its error, so a page reading
  // the cache after its route's loader sees "no error". The loader saw the
  // answer: its refusal stands over an errorless empty read.
  if (!error && routeState === "forbidden") return "forbidden";
  if (!error || isNotFound(error)) {
    return ownDeleteActive() ? null : "not-found";
  }
  if (isUnauthenticatedError(error)) return "unauthenticated";
  if (isForbiddenError(error)) return "forbidden";
  return "error";
}

/**
 * The join-hint workspace id carried by a refused route loader verdict, or
 * null when the loader saw no join hint (w3/158).
 */
export function routeJoinHint(
  routeResource?: RouteResource<unknown>,
): string | null {
  return routeResource?.state === "forbidden"
    ? (routeResource.joinHintWorkspaceId ?? null)
    : null;
}

/**
 * The join-hint workspace id for a refused resource read: from the live query
 * error when present, else from the route loader's dehydrated verdict (Apollo
 * caches a refused read's null without its error, w3/158).
 */
export function resourceJoinHint(
  error: Error | undefined,
  routeResourceOrHint?: RouteResource<unknown> | string | null,
): string | null {
  const fromError = joinHintWorkspaceId(error);
  if (fromError) return fromError;
  if (typeof routeResourceOrHint === "string") {
    return routeResourceOrHint || null;
  }
  return routeJoinHint(routeResourceOrHint ?? undefined);
}
