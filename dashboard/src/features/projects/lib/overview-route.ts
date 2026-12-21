import { redirect } from "@tanstack/react-router";
import { requireAuth } from "@/common/lib/auth/auth";
import {
  titleLoaderFetchPolicy,
  translatedTitleHead,
  type DashboardHeadMatch,
} from "@/common/lib/document-head";
import { prefetchInParallel } from "@/common/lib/prefetch";
import type { RouterContext } from "@/common/types/router-context";
import {
  DatabasesDocument,
  KeyValuesDocument,
  ProjectsDocument,
  SandboxGroupsDocument,
  ServicesDocument,
} from "@/graphql/definitions";

/** The create dialogs the URL's `?new=` can open on the overview. */
export type CreateDialogKind = "project";

/**
 * `?new=database` and `?new=sandbox-group` opened create dialogs here until
 * each got Render's full create page (`/new/database`, `/sandbox-group/new`);
 * saved or bookmarked links still land on those pages.
 */
const LEGACY_DATABASE_CREATE = "database";
const LEGACY_SANDBOX_GROUP_CREATE = "sandbox-group";

export interface OverviewSearch {
  new?:
    | CreateDialogKind
    | typeof LEGACY_DATABASE_CREATE
    | typeof LEGACY_SANDBOX_GROUP_CREATE;
  projectId?: string;
}

/**
 * `?new=project` opens the New Project dialog (w1/m45) — the URL owns the
 * dialog state so Render's `/new/project` can alias onto it; `?new=database`
 * and `?new=sandbox-group` are kept only to redirect (in `overviewBeforeLoad`).
 */
export function validateOverviewSearch(
  search: Record<string, unknown>,
): OverviewSearch {
  return {
    new:
      search.new === LEGACY_DATABASE_CREATE ||
      search.new === LEGACY_SANDBOX_GROUP_CREATE ||
      search.new === "project"
        ? search.new
        : undefined,
    projectId:
      search.new === LEGACY_SANDBOX_GROUP_CREATE &&
      typeof search.projectId === "string" &&
      search.projectId.trim() !== ""
        ? search.projectId.trim()
        : undefined,
  };
}

/**
 * Shared `beforeLoad` for every route that renders the workspace home page:
 * `/`, `/services`, and unrouted paths `/*` (Render parity, w3/146).
 *
 * No-arg `requireAuth`: `next` defaults to the requested href, so a `?new=`
 * create-dialog param Render's New-menu aliases land with (w1/m45) survives
 * the SSR login bounce. Legacy `?new=database` and `?new=sandbox-group` go to
 * their create pages first, which sign in the same way.
 */
export function overviewBeforeLoad(ctx: {
  search: OverviewSearch;
  context: Pick<RouterContext, "session" | "aal2Required">;
  location: { href: string };
}): void {
  if (ctx.search.new === LEGACY_DATABASE_CREATE) {
    throw redirect({ to: "/new/database", replace: true });
  }
  if (ctx.search.new === LEGACY_SANDBOX_GROUP_CREATE) {
    throw redirect({
      to: "/sandbox-group/new",
      search: ctx.search.projectId ? { projectId: ctx.search.projectId } : {},
      replace: true,
    });
  }
  requireAuth()(ctx);
}

/**
 * Prefetch the overview's five resource queries so `defaultPreload: "intent"`
 * warms them on hover and the page renders from cache on mount instead of a
 * skeleton (w9/m68). Keyed on the persisted workspace (the same `ownerId` the
 * hooks resolve to); a workspace just-switched-not-yet-persisted is a cache
 * miss, not a stale read. `cause` = network-only on entry/preload, cache-first
 * on a retained-match re-run (tab/search-param change) so it doesn't refire.
 */
export function overviewLoader({
  context,
  cause,
}: {
  context: Pick<RouterContext, "client" | "workspaceId">;
  cause: Parameters<typeof titleLoaderFetchPolicy>[0];
}) {
  const ownerId = context.workspaceId;
  if (ownerId == null) return;
  const fetchPolicy = titleLoaderFetchPolicy(cause);
  return prefetchInParallel([
    () =>
      context.client.query({
        query: ServicesDocument,
        variables: { ownerId },
        fetchPolicy,
        errorPolicy: "none",
      }),
    () =>
      context.client.query({
        query: ProjectsDocument,
        variables: { ownerId },
        fetchPolicy,
        errorPolicy: "none",
      }),
    () =>
      context.client.query({
        query: DatabasesDocument,
        variables: { ownerId },
        fetchPolicy,
        errorPolicy: "none",
      }),
    () =>
      context.client.query({
        query: KeyValuesDocument,
        variables: { ownerId },
        fetchPolicy,
        errorPolicy: "none",
      }),
    // The sandbox groups in no environment are ungrouped rows (w22/031).
    () =>
      context.client.query({
        query: SandboxGroupsDocument,
        variables: { ownerId },
        fetchPolicy,
        errorPolicy: "none",
      }),
  ]);
}

export function overviewHead({
  match,
}: {
  match: DashboardHeadMatch & { search: OverviewSearch };
}) {
  if (match.search.new === "project") {
    return translatedTitleHead("projects.createTitle", match);
  }
  return translatedTitleHead("projects.overviewTitle", match);
}
