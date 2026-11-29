import { redirect } from "@tanstack/react-router";
import { requireAuth } from "@/common/lib/auth/auth";
import {
  titleLoaderFetchPolicy,
  translatedTitleHead,
  type DashboardHeadMatch,
} from "@/common/lib/document-head";
import { prefetchInParallel } from "@/common/lib/prefetch";
import type { RouterContext } from "@/common/types/router-context";
import { canonicalEnvironmentLinkId } from "@/features/environments/lib/link-id";
import {
  DatabasesDocument,
  KeyValuesDocument,
  ProjectsDocument,
  ServicesDocument,
} from "@/graphql/definitions";

/** The create dialogs the URL's `?new=` can open on the overview. */
export type CreateDialogKind = "project" | "sandbox-group";

/**
 * `?new=database` opened a Postgres create dialog here until Postgres got
 * Render's full create page (`/new/database`); a saved or bookmarked link
 * still lands there.
 */
const LEGACY_DATABASE_CREATE = "database";

export interface OverviewSearch {
  new?: CreateDialogKind | typeof LEGACY_DATABASE_CREATE;
  projectId?: string;
  environmentId?: string;
}

/**
 * `?new=project|sandbox-group` opens the matching create dialog (w1/m45,
 * w22/m311) — the URL owns the dialog state so Render's New-menu URLs
 * (`/new/project`) can alias onto it; `?new=database` is kept only to
 * redirect (in `overviewBeforeLoad`).
 *
 * `environmentId` chooses the New Sandbox Group dialog's environment, as
 * Render's `/project/<id>/environment/<envId>/sandbox-group/new` does
 * (w1/m684), and `projectId` carries `/project/<id>/sandbox-group/new`
 * (w3/148); neither means anything to any other dialog.
 */
export function validateOverviewSearch(
  search: Record<string, unknown>,
): OverviewSearch {
  return {
    new:
      search.new === LEGACY_DATABASE_CREATE ||
      search.new === "project" ||
      search.new === "sandbox-group"
        ? search.new
        : undefined,
    projectId:
      search.new === "sandbox-group" &&
      typeof search.projectId === "string" &&
      search.projectId.trim() !== ""
        ? search.projectId.trim()
        : undefined,
    environmentId:
      search.new === "sandbox-group" &&
      typeof search.environmentId === "string" &&
      search.environmentId
        ? canonicalEnvironmentLinkId(search.environmentId)
        : undefined,
  };
}

/**
 * Shared `beforeLoad` for every route that renders the workspace home page:
 * `/`, `/services`, and unrouted paths `/*` (Render parity, w3/146).
 *
 * No-arg `requireAuth`: `next` defaults to the requested href, so a `?new=`
 * create-dialog param Render's New-menu aliases land with (w1/m45) survives
 * the SSR login bounce. The legacy `?new=database` goes to the Postgres
 * create page first, which signs in the same way.
 */
export function overviewBeforeLoad(ctx: {
  search: OverviewSearch;
  context: Pick<RouterContext, "session" | "aal2Required">;
  location: { href: string };
}): void {
  if (ctx.search.new === LEGACY_DATABASE_CREATE) {
    throw redirect({ to: "/new/database", replace: true });
  }
  requireAuth()(ctx);
}

/**
 * Prefetch the overview's four resource queries so `defaultPreload: "intent"`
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
        errorPolicy: "all",
      }),
    () =>
      context.client.query({
        query: ProjectsDocument,
        variables: { ownerId },
        fetchPolicy,
        errorPolicy: "all",
      }),
    () =>
      context.client.query({
        query: DatabasesDocument,
        variables: { ownerId },
        fetchPolicy,
        errorPolicy: "all",
      }),
    () =>
      context.client.query({
        query: KeyValuesDocument,
        variables: { ownerId },
        fetchPolicy,
        errorPolicy: "all",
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
  if (match.search.new === "sandbox-group") {
    return translatedTitleHead("sandboxGroups.createTitle", match);
  }
  return translatedTitleHead("projects.overviewTitle", match);
}
