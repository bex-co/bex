import { shownName } from "@/common/lib/utils/shown-name";
import type { TOptions } from "i18next";
import { getActiveI18n } from "@/i18n/request-scope";
import { LANGUAGE_TAGS, type SupportedLanguage } from "@/i18n/config";
import { isUnauthenticatedError } from "@/common/apollo/auth-error-link";
import {
  isForbiddenError,
  isNotFoundError,
  joinHintWorkspaceId,
} from "@/common/lib/graphql-error";

export { DashboardDocumentTitle } from "./document-title";
export { DashboardHeadContent } from "./head-content";
export { getDashboardOrigin } from "./origin";
export { DASHBOARD_NAME, TITLE_SEPARATOR } from "./constants";

import { DASHBOARD_NAME, TITLE_SEPARATOR } from "./constants";

type MetaTag =
  | { title: string }
  | { charSet: "utf-8" }
  | { name: string; content: string }
  | { property: string; content: string };

export interface DashboardHead {
  meta: MetaTag[];
}

export interface DashboardHeadMatch {
  status?: string;
}

export interface PendingTitleMatch {
  status?: string;
  meta?: unknown;
  _notFound?: unknown;
  _assetEnd?: number;
}

function hasMatchTitle(match: PendingTitleMatch): boolean {
  if (!Array.isArray(match.meta)) return false;
  return match.meta.some(
    (tag) =>
      typeof tag === "object" &&
      tag !== null &&
      "title" in tag &&
      Boolean((tag as { title?: unknown }).title),
  );
}

/**
 * True when the presented match prefix has entered a pending state and no
 * ancestor match in that prefix supplies a document `<title>`.
 *
 * `HeadContent` derives `<title>` strictly from the active prefix's `meta`
 * (matching TanStack Router's `_getAssetMatches` cutoff). When a client
 * navigation enters pending state (`offerPending`), the incoming match has
 * `status: "pending"` and no `meta` yet (its `head()` runs only after loaders
 * finish), so `HeadContent` removes the outgoing `<title>` before the
 * destination commits. Routes with a custom `pendingComponent` (every skeleton
 * and detail layout) never mount `RoutePending`, leaving `document.title === ""`
 * until the destination lands (w3/174). Rendering the pending title centrally
 * alongside `HeadContent` closes that gap for every route, while leaving
 * settled, nested-with-parent-title, error, and not-found matches untouched.
 */
export function needsPendingDocumentTitle(
  matches: readonly PendingTitleMatch[],
): boolean {
  let end = matches.length;
  let hasPending = false;
  for (let index = 0; index < end; index++) {
    const match = matches[index];
    if (hasMatchTitle(match)) return false;
    if (match._assetEnd !== undefined) {
      end = Math.min(end, Math.max(index + 1, match._assetEnd));
      if (match.status === "pending") hasPending = true;
      continue;
    }
    if (match.status !== "success" || match._notFound) {
      if (match.status === "pending") hasPending = true;
      break;
    }
  }
  return hasPending;
}

export type RouteResource<T> =
  | { state: "ready"; resource: T }
  | { state: "not-found" }
  | { state: "forbidden"; joinHintWorkspaceId?: string }
  | { state: "unauthenticated" }
  | { state: "error" };

/** One Render-shaped formatter for every static and resource title. */
export function formatDashboardTitle(
  ...parts: Array<string | null | undefined>
) {
  const prefix = parts
    .map((part) => part?.trim())
    .filter(Boolean)
    .join(TITLE_SEPARATOR);
  return prefix
    ? `${prefix}${TITLE_SEPARATOR}${DASHBOARD_NAME}`
    : DASHBOARD_NAME;
}

export function translatedText(key: string, options?: TOptions): string {
  // Read through the active instance (per-request on the server) so a title
  // resolved during one request's render never reflects a concurrent request's
  // language (w6/m103 Bug B).
  return getActiveI18n().t(key, options);
}

export function translatedTitle(key: string, options?: TOptions): string {
  return formatDashboardTitle(translatedText(key, options));
}

function hasRenderedFallback(
  matchOrMatches?: DashboardHeadMatch | readonly DashboardHeadMatch[],
) {
  const matches = Array.isArray(matchOrMatches)
    ? matchOrMatches
    : matchOrMatches
      ? [matchOrMatches]
      : [];
  return matches.some(
    (match) => match.status === "error" || match.status === "notFound",
  );
}

export function titleHead(
  title: string,
  matchOrMatches?: DashboardHeadMatch | readonly DashboardHeadMatch[],
): DashboardHead {
  if (hasRenderedFallback(matchOrMatches)) return { meta: [] };
  return { meta: [{ title }] };
}

export function translatedTitleHead(
  key: string,
  matchOrMatches?: DashboardHeadMatch | readonly DashboardHeadMatch[],
  options?: TOptions,
): DashboardHead {
  return titleHead(translatedTitle(key, options), matchOrMatches);
}

export interface StateTitleOptions {
  /** Override for `state: "not-found"` (default: `common.notFoundTitle`, "Page not found"). */
  notFoundKey?: string;
  /** Override for `state: "error"` (default: `common.errorTitle`, "Something went wrong"). */
  errorKey?: string;
}

/** State-title options for routes that draw `ResourceStateView`, whose load-error
 *  heading is "An error occurred" (`ResourceLoadFailed`, w3/171). */
export const RESOURCE_STATE_TITLE_OPTIONS: StateTitleOptions = {
  errorKey: "common.resourceLoadFailedTitle",
};

export function stateTitle(
  resource: RouteResource<unknown> | undefined,
  options?: StateTitleOptions,
): string {
  if (!resource) return translatedTitle("common.loading");
  if (resource.state === "not-found") {
    return translatedTitle(options?.notFoundKey ?? "common.notFoundTitle");
  }
  if (resource.state === "forbidden") {
    return translatedTitle("common.accessDeniedTitle");
  }
  if (resource.state === "unauthenticated") {
    return translatedTitle("common.sessionExpiredTitle");
  }
  if (resource.state === "error") {
    return translatedTitle(options?.errorKey ?? "common.errorTitle");
  }
  return formatDashboardTitle();
}

export function routeResourceTitle<T>(
  result: RouteResource<T> | undefined,
  parts: (resource: T) => Array<string | null | undefined>,
  options?: StateTitleOptions,
): string {
  return result?.state === "ready"
    ? formatDashboardTitle(...parts(result.resource))
    : stateTitle(result, options);
}

export interface ResourcePageHeadMatch extends DashboardHeadMatch {
  routeId: string;
  loaderData?: unknown;
}

/**
 * Document title for one page of a resource whose layout route
 * (`layoutRouteId`) loads the resource for the title: the page's own name
 * first, then the resource and its type, e.g. "Recovery ・ orders ・
 * Database ・ bex Dashboard" (w3/m641, w3/m649). That is Render's own title,
 * "orders ・ Database", led by the page's name, the shape a service tab's
 * title has (w4/m249). `labelKey` is the page's sidebar label, so the title,
 * the heading and the open sidebar entry cannot drift apart.
 */
export function resourcePageHead(
  layoutRouteId: string,
  typeKey: string,
  labelKey: string,
  options?: StateTitleOptions,
) {
  return ({ matches }: { matches: readonly ResourcePageHeadMatch[] }) => {
    const layout = matches.find((match) => match.routeId === layoutRouteId);
    return titleHead(
      routeResourceTitle(
        layout?.loaderData as
          RouteResource<{ id?: string | null; name: string }> | undefined,
        (resource) => [
          translatedText(labelKey),
          shownName(resource.name, resource.id),
          translatedText(typeKey),
        ],
        options,
      ),
      matches,
    );
  };
}

/**
 * Document title override for a child resource route (deploy, rollback, build)
 * whose parent layout owns the ready title (w3/171): defers to the parent when
 * the parent itself is not ready (the layout draws the parent's state) or when
 * the child is ready; otherwise titles the tab to match the child's state.
 */
export function childResourceStateHead(
  layoutRouteId: string,
  options?: StateTitleOptions,
) {
  return ({
    loaderData,
    matches,
  }: {
    loaderData?: RouteResource<unknown>;
    matches: readonly ResourcePageHeadMatch[];
  }): DashboardHead => {
    const parent = matches.find((match) => match.routeId === layoutRouteId)
      ?.loaderData as RouteResource<unknown> | undefined;
    if (parent && parent.state !== "ready") return { meta: [] };
    if (!loaderData || loaderData.state === "ready") return { meta: [] };
    return titleHead(stateTitle(loaderData, options), matches);
  };
}

/**
 * Resolve a route resource without throwing away the distinction between a
 * missing row and a failed authenticated query. The serializable result is
 * safe to dehydrate with TanStack Router; Apollo retains the full query in its
 * normalized cache for the page component.
 */
export async function loadRouteResource<TData, TResource>(
  query: () => Promise<{ data?: TData; error?: unknown }>,
  select: (data: TData | undefined) => TResource | null | undefined,
  isNotFound: (error: unknown) => boolean = isNotFoundError,
): Promise<RouteResource<TResource>> {
  try {
    const result = await query();
    const resource = select(result.data);
    if (resource) return { state: "ready", resource };
    return routeResourceFailure(result.error, isNotFound);
  } catch (error) {
    return routeResourceFailure(error, isNotFound);
  }
}

/**
 * Why a route resource's read came back without it. An expired session
 * (bex-api 401) is not a missing row and not an outage — it gets its own
 * state so the title + body read "session expired", not "not found" or
 * "couldn't load" (w3/m80 t002). A refused read is its own too: Render draws
 * Access denied for it (w3/m706), and the page cannot tell it from not found
 * by itself, because Apollo caches the refused read's null without its error.
 */
export function routeResourceFailure(
  error: unknown,
  isNotFound: (error: unknown) => boolean = isNotFoundError,
): Exclude<RouteResource<never>, { state: "ready" }> {
  if (error && isUnauthenticatedError(error))
    return { state: "unauthenticated" };
  if (!error || isNotFound(error)) return { state: "not-found" };
  if (isForbiddenError(error)) {
    const workspaceId = joinHintWorkspaceId(error);
    return workspaceId
      ? { state: "forbidden", joinHintWorkspaceId: workspaceId }
      : { state: "forbidden" };
  }
  return { state: "error" };
}

/**
 * Apollo fetchPolicy for a resource-title loader, chosen by why the router is
 * running it. Entering a route (or hover-preloading it) fetches fresh so the
 * title never shows a stale name. `stay` — the match is merely retained: a
 * child tab navigation, a search-param change, `useLoaderErrorRetry`'s
 * same-location replace — answers from Apollo's normalized cache when it can,
 * so every tab click stops refiring the title query in the background. A
 * cache miss (including the retry path, whose errored query cached nothing)
 * still reaches the network.
 */
export function titleLoaderFetchPolicy(
  cause: "preload" | "enter" | "stay",
): "network-only" | "cache-first" {
  return cause === "stay" ? "cache-first" : "network-only";
}

/**
 * The errorPolicy beside it, for a read of a detail page's own query. Hovering
 * a link preloads the route of the page already on screen: under "all" a
 * GraphQL null from that read would be cached over the page's data, and the
 * page would read it as a missing resource (w39/m1). Entering keeps "all": its
 * cached null spares the page a second refused request.
 */
export function titleLoaderErrorPolicy(
  cause: "preload" | "enter" | "stay",
): "none" | "all" {
  return cause === "preload" ? "none" : "all";
}

export function normalizeDashboardOrigin(
  origin: string | null | undefined,
): string | null {
  if (!origin) return null;
  try {
    const url = new URL(origin);
    if (url.protocol !== "http:" && url.protocol !== "https:") return null;
    return url.origin;
  } catch {
    return null;
  }
}

export function absoluteMetadataUrl(
  origin: string | null | undefined,
  path: `/${string}`,
): string | null {
  const normalized = normalizeDashboardOrigin(origin);
  return normalized ? new URL(path, normalized).toString() : null;
}

/** og:locale is the language's BCP 47 tag with an underscore: en_US, pt_BR. */
const openGraphLocale = (language: SupportedLanguage) =>
  LANGUAGE_TAGS[language].replace("-", "_");

/**
 * Generic installation metadata. Route names deliberately never enter this
 * function: private state changes only the document title, just as it does in
 * Render's authenticated dashboard shell.
 */
export function globalMetadata(
  origin: string | null | undefined,
  language: SupportedLanguage,
): DashboardHead {
  const activeI18n = getActiveI18n();
  const description = activeI18n.t("common.headDescription", { lng: language });
  const imageAlt = activeI18n.t("common.headImageAlt", { lng: language });
  const normalizedOrigin = normalizeDashboardOrigin(origin);
  const image = absoluteMetadataUrl(normalizedOrigin, "/logo.webp");
  const meta: MetaTag[] = [
    { charSet: "utf-8" },
    {
      name: "viewport",
      content: "width=device-width, initial-scale=1, shrink-to-fit=no",
    },
    { name: "description", content: description },
    { property: "og:type", content: "website" },
    { property: "og:title", content: DASHBOARD_NAME },
    { property: "og:description", content: description },
    { property: "og:site_name", content: DASHBOARD_NAME },
    { property: "og:locale", content: openGraphLocale(language) },
    { name: "twitter:card", content: "summary_large_image" },
    { name: "twitter:title", content: DASHBOARD_NAME },
    { name: "twitter:description", content: description },
  ];

  if (normalizedOrigin)
    meta.push({ property: "og:url", content: normalizedOrigin });
  if (image) {
    meta.push(
      { property: "og:image", content: image },
      { property: "og:image:alt", content: imageAlt },
      { name: "twitter:image", content: image },
      { name: "twitter:image:alt", content: imageAlt },
    );
  }

  return { meta };
}
