import { useEffect } from "react";
import {
  createFileRoute,
  useNavigate,
  useRouterState,
} from "@tanstack/react-router";
import { requireAuth } from "@/common/lib/auth/auth";
import { useLoaderErrorRetry } from "@/common/hooks/use-loader-error-retry";
import {
  RESOURCE_STATE_TITLE_OPTIONS,
  routeResourceFailure,
  routeResourceTitle,
  titleHead,
  translatedText,
  type RouteResource,
} from "@/common/lib/document-head";
import {
  preserveSuffix,
  redirectPreservingSuffix,
  splatParts,
  workspaceAliasLanding,
} from "@/common/lib/render-alias";
import { WorkspaceAliasSkeleton } from "@/common/components/route-skeletons";
import {
  AccessDenied,
  ResourceLoadFailed,
  ResourceStatePage,
} from "@/common/components/resource-not-found";
import { ResourceLoadError } from "@/common/components/resource-load-error";
import {
  OrganizationsDocument,
  WorkspacesDocument,
} from "@/graphql/definitions";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import {
  UpdatePlanConfirmPageSkeleton,
  UpdatePlanPageSkeleton,
} from "@/features/workspaces/components/update-plan-skeletons";
import {
  AFTER_PLAN_UPDATE_BILLING,
  validateUpdatePlanSearch,
} from "@/features/workspaces/lib/update-plan";

/**
 * Render's workspace-scoped URL scheme (w1/m45, live capture 2026-07-16 —
 * docs/render-artifacts/dashboard-routes.md § Workspace/user/create scheme):
 * `/w/settings` (id-less; Render canonicalizes it to the current workspace)
 * and `/w/{tea-id}/…` (settings, billing). bex's workspace pages are
 * switcher-driven, so a NAMED tea-id must first become the switcher's
 * selection — a bare redirect would silently show a DIFFERENT workspace
 * whenever the switcher points elsewhere, the confused-deputy shape the
 * backend's resolver refuses. The selection is membership-checked against the
 * switcher's own list (which only ever contains memberships): a foreign or
 * unknown id keeps its URL and draws Access denied with the id (w3/m706),
 * never a silent fallback to the caller's own workspace.
 *
 * The loader checks membership on the server (w3/171), so a foreign workspace
 * URL renders Access denied and its `<title>` directly on SSR instead of
 * painting the destination skeleton first.
 */
export const Route = createFileRoute("/w/$")({
  staticData: { chrome: true },
  beforeLoad: (args) => {
    // No-arg requireAuth: `next` is the requested href, so after login the
    // browser comes back through the alias and the named workspace still gets
    // selected.
    requireAuth()(args);
    const parts = splatParts(args.params._splat);
    // Id-less forms need no selection change — pure redirects.
    if (parts.length === 0 || parts[0] === "settings") {
      redirectPreservingSuffix("/workspace/settings", args.location);
    }
  },
  loader: async ({
    context,
    params,
  }): Promise<RouteResource<{ id: string }>> => {
    const [teaId] = splatParts(params._splat);
    if (!teaId) return { state: "not-found" };
    try {
      const result = await context.client.query({
        query: WorkspacesDocument,
        fetchPolicy: "cache-first",
        errorPolicy: "all",
      });
      if (result.data?.workspaces && !result.error) {
        if (result.data.workspaces.some((w) => w?.id === teaId)) {
          return { state: "ready", resource: { id: teaId } };
        }
        // Best-effort warm of the caller's organizations so AccessDenied can
        // draw Render's org join prompt on the first SSR frame too.
        await context.client
          .query({
            query: OrganizationsDocument,
            fetchPolicy: "cache-first",
            errorPolicy: "all",
          })
          .catch(() => undefined);
        return { state: "forbidden", joinHintWorkspaceId: teaId };
      }
      return result.error
        ? routeResourceFailure(result.error)
        : { state: "error" };
    } catch (error) {
      return routeResourceFailure(error);
    }
  },
  head: ({ loaderData, params, match }) => {
    const [, sub, page] = splatParts(params._splat);
    const planPage = planPageFor(sub, page);
    const landing = workspaceAliasLanding(sub);
    const readyKey = planPage
      ? "workspaces.updatePlanPageTitle"
      : landing === "/billing"
        ? "usage.pageTitle"
        : landing === "/"
          ? "projects.overviewTitle"
          : "workspaces.switcherSettings";
    return titleHead(
      routeResourceTitle(
        loaderData,
        () => [translatedText(readyKey)],
        RESOURCE_STATE_TITLE_OPTIONS,
      ),
      match,
    );
  },
  component: WorkspaceAliasPage,
});

/** Render's plan pages under a workspace's billing (w3/m708). */
const PLAN_PAGES = {
  "update-plan": "/billing/update-plan",
  "update-plan-confirm": "/billing/update-plan-confirm",
  "update-plan-preview": "/billing/update-plan-preview",
} as const;

/** The plan page `/w/<tea-id>/billing/<page>` names, if it names one. */
function planPageFor(
  sub: string | undefined,
  page: string | undefined,
): (typeof PLAN_PAGES)[keyof typeof PLAN_PAGES] | undefined {
  return sub === "billing" &&
    page !== undefined &&
    Object.hasOwn(PLAN_PAGES, page)
    ? PLAN_PAGES[page as keyof typeof PLAN_PAGES]
    : undefined;
}

function WorkspaceAliasPage() {
  const { _splat } = Route.useParams();
  const loaderData = Route.useLoaderData();
  const navigate = useNavigate();
  const { workspaces, loading, currentWorkspaceId, setCurrentWorkspaceId } =
    useWorkspace();

  const [teaId, sub, page] = splatParts(_splat);
  useLoaderErrorRetry(loaderData, teaId ?? "");
  const isMember = workspaces.some((w) => w.id === teaId);
  const planPage = planPageFor(sub, page);
  const landing = workspaceAliasLanding(sub);
  const search = useRouterState({ select: (s) => s.location.search });
  const href = useRouterState({ select: (s) => s.location.href });
  const hash = useRouterState({ select: (s) => s.location.hash });

  useEffect(() => {
    if (loading || !isMember) return;
    if (teaId !== currentWorkspaceId) setCurrentWorkspaceId(teaId);
    if (planPage) {
      // The plan page keeps its query and hash, and returns to Billing when it
      // names no `next`, as Render's `/w/<id>/billing/update-plan` does.
      void navigate({
        to: planPage,
        search: validateUpdatePlanSearch(search),
        hash: hash || undefined,
        state: AFTER_PLAN_UPDATE_BILLING,
        replace: true,
      });
      return;
    }
    // Keep the incoming query and hash as `/w/settings` does (w3/147), so
    // `/w/<tea-id>/settings#team-members` and `/w/<tea-id>/billing#free-usage`
    // reach their section after the workspace switch.
    void navigate({
      href: preserveSuffix(landing, href),
      replace: true,
    });
  }, [
    loading,
    isMember,
    teaId,
    landing,
    planPage,
    search,
    href,
    hash,
    currentWorkspaceId,
    setCurrentWorkspaceId,
    navigate,
  ]);

  // A foreign or unknown workspace id draws Access denied in place, as
  // Render's pages do for a workspace the caller is not in (w3/m706) — still
  // never a silent fallback to the caller's own workspace. When the route
  // loader already settled membership on the server (w3/171), draw the state
  // directly on SSR instead of painting the destination skeleton first.
  if (!isMember) {
    if (loaderData?.state === "unauthenticated") {
      return (
        <ResourceStatePage>
          <ResourceLoadError variant="unauthenticated" />
        </ResourceStatePage>
      );
    }
    if (loaderData?.state === "error" && teaId) {
      return (
        <ResourceStatePage>
          <ResourceLoadFailed id={teaId} />
        </ResourceStatePage>
      );
    }
    if (loaderData?.state === "forbidden" || (!loading && !isMember)) {
      return (
        <ResourceStatePage>
          <AccessDenied id={teaId} joinHintWorkspaceId={teaId} />
        </ResourceStatePage>
      );
    }
  }

  // Preserve the exact destination geometry throughout: while membership
  // resolves and while a member selection lands.
  const destination =
    landing === "/billing"
      ? "billing"
      : landing === "/"
        ? "overview"
        : "settings";
  return (
    <WorkspaceAliasSkeleton
      destination={destination}
      page={
        planPage === "/billing/update-plan" ? (
          <UpdatePlanPageSkeleton />
        ) : planPage ? (
          <UpdatePlanConfirmPageSkeleton />
        ) : undefined
      }
    />
  );
}
