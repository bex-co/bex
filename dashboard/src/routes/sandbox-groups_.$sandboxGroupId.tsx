import { useMemo } from "react";
import {
  Outlet,
  createFileRoute,
  useRouterState,
} from "@tanstack/react-router";
import { requireAuth } from "@/common/lib/auth/auth";
import { DashboardLayout } from "@/common/components/dashboard-layout";
import { PageScroll } from "@/common/components/page-frame";
import {
  ResourceNotFound,
  ResourceStatePage,
  ResourceStateView,
} from "@/common/components/resource-not-found";
import { useResourceNotFoundLinks } from "@/common/hooks/use-resource-state-links";
import { Badge } from "@/common/components/ui/badge";
import { Skeleton } from "@/common/components/ui/skeleton";
import { CopyTooltipButton } from "@/common/components/copy-tooltip-button";
import {
  ReservedBadge,
  ReservedText,
} from "@/common/components/reserved-skeleton";
import { useLoaderErrorRetry } from "@/common/hooks/use-loader-error-retry";
import { useMissingSandboxGroupContext } from "@/common/hooks/use-missing-resource-context";
import { isSandboxGroupNotFoundError } from "@/common/lib/graphql-error";
import {
  resourceJoinHint,
  resourceReadState,
  routeJoinHint,
} from "@/common/lib/resource-read-state";
import { useTranslations } from "@/common/hooks/use-translations";
import {
  loadRouteResource,
  type RouteResource,
  routeResourceTitle,
  titleHead,
  titleLoaderFetchPolicy,
  translatedText,
} from "@/common/lib/document-head";
import { SandboxGroupDocument } from "@/graphql/definitions";
import { useAdoptResourceWorkspace } from "@/features/workspaces/hooks/use-adopt-resource-workspace";
import {
  useCachedSandboxGroup,
  useSandboxGroup,
} from "@/features/sandbox-groups/hooks/use-sandbox-groups";
import {
  sandboxGroupPageHeadingKey,
  sandboxGroupPageLabelKey,
} from "@/features/sandbox-group-pages/lib/nav";
import { SANDBOX_GROUP_STATE_TITLE_OPTIONS } from "@/features/sandbox-group-pages/lib/page-head";
import {
  SandboxGroupDetailProvider,
  type SandboxGroupView,
} from "@/features/sandbox-group-pages/lib/group-detail";
import {
  ImagesPageSkeleton,
  SandboxGroupCredentialsPageSkeleton,
  SandboxGroupSettingsSkeleton,
  SandboxesPageSkeleton,
  SnapshotsPageSkeleton,
} from "@/features/sandbox-group-pages/components/group-page-skeletons";

export const Route = createFileRoute("/sandbox-groups_/$sandboxGroupId")({
  staticData: { chrome: true },
  component: RouteComponent,
  // A dedicated pending frame at 0ms, as a Key Value instance's layout has:
  // the header and the open page's skeleton without the live <Outlet/>.
  pendingComponent: PendingRouteComponent,
  pendingMs: 0,
  codeSplitGroupings: [
    ["component", "pendingComponent"],
    ["errorComponent"],
    ["notFoundComponent"],
  ],
  beforeLoad: requireAuth(),
  // By id alone, as useSandboxGroup reads it (w1/227): a group of another of
  // the caller's workspaces answers with its owner, which the layout selects.
  loader: ({ context, params, cause }) =>
    loadRouteResource(
      () =>
        context.client.query({
          query: SandboxGroupDocument,
          variables: { id: params.sandboxGroupId },
          fetchPolicy: titleLoaderFetchPolicy(cause),
          errorPolicy: "all",
        }),
      (data) => (data?.sandboxGroup?.name?.trim() ? data.sandboxGroup : null),
      isSandboxGroupNotFoundError,
    ),
  // Each page leads this with its own name (sandboxGroupPageHead).
  head: ({ loaderData, match }) =>
    titleHead(
      routeResourceTitle(
        loaderData,
        (group) => [group.name, translatedText("sandboxGroups.resourceType")],
        SANDBOX_GROUP_STATE_TITLE_OPTIONS,
      ),
      match,
    ),
});

function PendingRouteComponent() {
  return <SandboxGroupLayout routePending />;
}

function RouteComponent() {
  const loaderData = Route.useLoaderData();
  useLoaderErrorRetry(loaderData, Route.useParams().sandboxGroupId);
  return (
    <SandboxGroupLayout
      routeState={loaderData?.state}
      routeJoinHintWorkspaceId={routeJoinHint(loaderData)}
    />
  );
}

/**
 * A sandbox group's pages share this layout (w1/m658), as Render's do: the
 * header (name, Default and id), the open page's heading, which is its
 * sidebar entry's label (Credentials draws Render's "Credential Brokering"
 * header itself, with Add rule beside it), and an `<Outlet/>` for the page. The sidebar is DashboardSidebar's
 * SandboxGroupSidebar: Sandboxes (the group's index) and Settings, then
 * Credentials, Snapshots and Images under Manage.
 */
function SandboxGroupLayout({
  routePending = false,
  routeState,
  routeJoinHintWorkspaceId,
}: {
  routePending?: boolean;
  /** The route loader's verdict, which alone can tell a refused read from a
   *  missing one (`resourceReadState`). */
  routeState?: RouteResource<unknown>["state"];
  /** The org workspace id carried by a refused loader read (w3/158). */
  routeJoinHintWorkspaceId?: string | null;
}) {
  const { sandboxGroupId } = Route.useParams();
  const { t } = useTranslations();
  const {
    group: loaded,
    loading,
    error,
    refetch,
  } = useSandboxGroup(sandboxGroupId);
  const adopting = useAdoptResourceWorkspace(
    sandboxGroupId,
    routePending ? null : loaded?.ownerId,
  );
  const group = adopting || routePending ? null : loaded;
  // Memoized, so a layout re-render (a poll, a banner) re-renders only the
  // pages whose detail changed (w36/m1148).
  const detail = useMemo(
    () => (group ? { group, refetch: () => void refetch() } : null),
    [group, refetch],
  );
  // A dead id keeps its URL and draws Render's "Sandbox group not found" (or
  // "deleted" with its cached name); a refused read draws Access denied and
  // any other failure "An error occurred" (w3/m706).
  const readState = routePending
    ? null
    : resourceReadState(
        loaded,
        loading,
        error,
        routeState,
        isSandboxGroupNotFoundError,
      );
  const pathname = useRouterState({ select: (s) => s.location.pathname });
  const pageLabelKey = sandboxGroupPageLabelKey(pathname, sandboxGroupId);
  const pageHeadingKey = sandboxGroupPageHeadingKey(pathname, sandboxGroupId);

  if (readState) {
    return (
      <ResourceStatePage>
        <ResourceStateView
          state={readState}
          id={sandboxGroupId}
          notFound={<SandboxGroupNotFound groupId={sandboxGroupId} />}
          joinHintWorkspaceId={resourceJoinHint(
            error,
            routeJoinHintWorkspaceId,
          )}
        />
      </ResourceStatePage>
    );
  }

  return (
    <DashboardLayout>
      <div
        className="contents"
        data-route-skeleton={!group ? "sandbox-group-detail" : undefined}
      >
        <div
          data-skeleton-region={!group ? "resource-header" : undefined}
          className="flex flex-wrap items-center gap-x-3 gap-y-1 border-b px-4 py-4 sm:px-6"
        >
          {group ? (
            <>
              <div className={HEADER_TITLE_CLASS}>
                <h1 className={HEADER_NAME_CLASS}>{group.name}</h1>
                {group.isDefault ? (
                  <Badge variant="secondary">
                    {t("sandboxGroups.defaultBadge")}
                  </Badge>
                ) : null}
              </div>
              <span className={`text-muted-foreground ${HEADER_ID_CLASS}`}>
                <span className="truncate">{group.id}</span>
                <CopyTooltipButton
                  value={group.id}
                  label={t("sandboxGroups.copyId")}
                  layout="standalone"
                  side="bottom"
                  errorText={t("sandboxGroups.copyError")}
                />
              </span>
            </>
          ) : (
            <SandboxGroupHeaderFrame groupId={sandboxGroupId} />
          )}
        </div>

        <PageScroll data-skeleton-region={!group ? "active-page" : undefined}>
          <div className="mx-auto w-full max-w-6xl space-y-6">
            {pageHeadingKey ? (
              <h2 className="text-lg leading-7 font-semibold tracking-tight">
                {t(pageHeadingKey)}
              </h2>
            ) : null}
            {detail ? (
              <SandboxGroupDetailProvider value={detail}>
                <Outlet />
              </SandboxGroupDetailProvider>
            ) : (
              <SandboxGroupPageSkeleton
                labelKey={pageLabelKey}
                cached={loaded}
              />
            )}
          </div>
        </PageScroll>
      </div>
    </DashboardLayout>
  );
}

/** The header's two items, the name with its Default badge and the id with
 *  its copy button, which the frame lays out in the same boxes. */
const HEADER_TITLE_CLASS = "flex min-w-0 max-w-full items-center gap-2";
const HEADER_NAME_CLASS = "truncate text-xl font-semibold";
const HEADER_ID_CLASS =
  "inline-flex min-w-0 items-center gap-1.5 font-mono text-xs";

/**
 * The header while the layout has no group: the ready header's two items in
 * their own boxes, the id from the URL and the name and Default from the
 * cache, laid out invisibly, so the frame wraps where the ready header does
 * (w1/245). A group the cache has not seen gets a name bar that leaves a
 * Render-length id room beside it at 390 px, as a short name does.
 */
function SandboxGroupHeaderFrame({ groupId }: { groupId: string }) {
  const { t } = useTranslations();
  const cached = useCachedSandboxGroup(groupId);
  return (
    <>
      <div
        data-skeleton-region="resource-title"
        aria-hidden="true"
        className={HEADER_TITLE_CLASS}
      >
        {cached ? (
          <span className={`relative ${HEADER_NAME_CLASS}`}>
            <ReservedText>{cached.name}</ReservedText>
          </span>
        ) : (
          // The h1's text-xl line box is 28px.
          <Skeleton className="h-7 w-32" />
        )}
        {cached?.isDefault ? (
          <ReservedBadge variant="secondary">
            {t("sandboxGroups.defaultBadge")}
          </ReservedBadge>
        ) : null}
      </div>
      <span aria-hidden="true" className={HEADER_ID_CLASS}>
        <span className="relative truncate">
          <ReservedText>{groupId}</ReservedText>
        </span>
        <Skeleton className="size-8 shrink-0 rounded-md" />
      </span>
    </>
  );
}

/**
 * Render's missing sandbox group: "Sandbox group not found", or "Sandbox
 * group deleted" with its name when the cache still holds it, Go to project
 * when its environment sat in one, and Return home.
 */
function SandboxGroupNotFound({ groupId }: { groupId: string }) {
  const { name, projectId } = useMissingSandboxGroupContext(groupId);
  const links = useResourceNotFoundLinks(projectId);
  return (
    <ResourceNotFound
      kind="sandboxGroup"
      id={groupId}
      name={name}
      links={links}
    />
  );
}

/** The open page's own pending frame, while the layout has no group yet:
 *  Credentials sizes its rules, and Settings its Make default, from an
 *  earlier read of the group. */
function SandboxGroupPageSkeleton({
  labelKey,
  cached,
}: {
  labelKey: ReturnType<typeof sandboxGroupPageLabelKey>;
  cached: SandboxGroupView | null;
}) {
  switch (labelKey) {
    case "sandboxGroupPages.navSnapshots":
      return <SnapshotsPageSkeleton />;
    case "sandboxGroupPages.navImages":
      return <ImagesPageSkeleton />;
    case "sandboxGroupPages.navCredentials":
      return <SandboxGroupCredentialsPageSkeleton group={cached} />;
    case "sandboxGroupPages.navSettings":
      return <SandboxGroupSettingsSkeleton group={cached} />;
    default:
      return <SandboxesPageSkeleton />;
  }
}
