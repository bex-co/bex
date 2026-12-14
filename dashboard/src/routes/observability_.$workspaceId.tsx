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
import { preserveSuffix } from "@/common/lib/render-alias";
import { ObservabilityPageSkeleton } from "@/common/components/route-skeletons";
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

/**
 * Render's `/observability/:workspaceId` (`WrappedObservability`,
 * docs/render-artifacts/observability-page.md § Placement) switches the
 * signed-in account to the named workspace and then draws the page, so a
 * pasted Render link lands on that workspace's streams (w2/128). bex's page is
 * switcher-driven, so the named id first becomes the switcher's selection —
 * membership-checked against the switcher's own list — and the browser then
 * lands on `/observability`, keeping the query and `#log-streams` /
 * `#metrics-stream`. A foreign or unknown id keeps its URL and draws Access
 * denied with the id, exactly as `/w/<id>/…` does (`routes/w.$.tsx`); it never
 * falls back to the caller's own workspace.
 */
export const Route = createFileRoute("/observability_/$workspaceId")({
  staticData: { chrome: true },
  beforeLoad: requireAuth(),
  loader: async ({
    context,
    params,
  }): Promise<RouteResource<{ id: string }>> => {
    const id = params.workspaceId;
    try {
      const result = await context.client.query({
        query: WorkspacesDocument,
        fetchPolicy: "cache-first",
        errorPolicy: "all",
      });
      if (result.data?.workspaces && !result.error) {
        if (result.data.workspaces.some((w) => w?.id === id)) {
          return { state: "ready", resource: { id } };
        }
        await context.client
          .query({
            query: OrganizationsDocument,
            fetchPolicy: "cache-first",
            errorPolicy: "all",
          })
          .catch(() => undefined);
        return { state: "forbidden", joinHintWorkspaceId: id };
      }
      return result.error
        ? routeResourceFailure(result.error)
        : { state: "error" };
    } catch (error) {
      return routeResourceFailure(error);
    }
  },
  head: ({ loaderData, match }) =>
    titleHead(
      routeResourceTitle(
        loaderData,
        () => [translatedText("observability.pageTitle")],
        RESOURCE_STATE_TITLE_OPTIONS,
      ),
      match,
    ),
  component: ObservabilityWorkspaceAliasPage,
});

function ObservabilityWorkspaceAliasPage() {
  const { workspaceId } = Route.useParams();
  const loaderData = Route.useLoaderData();
  const navigate = useNavigate();
  const { workspaces, loading, currentWorkspaceId, setCurrentWorkspaceId } =
    useWorkspace();
  useLoaderErrorRetry(loaderData, workspaceId);
  const isMember = workspaces.some((w) => w.id === workspaceId);
  const href = useRouterState({ select: (s) => s.location.href });

  useEffect(() => {
    if (loading || !isMember) return;
    if (workspaceId !== currentWorkspaceId) setCurrentWorkspaceId(workspaceId);
    void navigate({
      href: preserveSuffix("/observability", href),
      replace: true,
    });
  }, [
    loading,
    isMember,
    workspaceId,
    currentWorkspaceId,
    setCurrentWorkspaceId,
    href,
    navigate,
  ]);

  if (!isMember) {
    if (loaderData?.state === "unauthenticated") {
      return (
        <ResourceStatePage>
          <ResourceLoadError variant="unauthenticated" />
        </ResourceStatePage>
      );
    }
    if (loaderData?.state === "error") {
      return (
        <ResourceStatePage>
          <ResourceLoadFailed id={workspaceId} />
        </ResourceStatePage>
      );
    }
    if (loaderData?.state === "forbidden" || !loading) {
      return (
        <ResourceStatePage>
          <AccessDenied id={workspaceId} joinHintWorkspaceId={workspaceId} />
        </ResourceStatePage>
      );
    }
  }
  return <ObservabilityPageSkeleton />;
}
