import { useMemo, useState } from "react";
import { X } from "lucide-react";
import { RefreshErrorNotice } from "@/common/components/refresh-error-notice";
import { PageScroll } from "@/common/components/page-frame";
import {
  Outlet,
  createFileRoute,
  useRouterState,
} from "@tanstack/react-router";
import { requireAuth } from "@/common/lib/auth/auth";
import { DashboardLayout } from "@/common/components/dashboard-layout";
import {
  ResourceStatePage,
  ResourceStateView,
} from "@/common/components/resource-not-found";
import { useLoaderErrorRetry } from "@/common/hooks/use-loader-error-retry";
import {
  resourceJoinHint,
  resourceReadState,
  routeJoinHint,
} from "@/common/lib/resource-read-state";
import { useTranslations } from "@/common/hooks/use-translations";
import {
  Alert,
  AlertDescription,
  AlertTitle,
} from "@/common/components/ui/alert";
import { Button } from "@/common/components/ui/button";
import {
  BLUEPRINT_HEADER_ROW,
  BlueprintHeaderSkeleton,
  BlueprintResourcesSkeleton,
  BlueprintSettingsSkeleton,
  BlueprintSyncPageSkeleton,
  BlueprintSyncsSkeleton,
} from "@/common/components/route-skeletons";
import { BlueprintStatusBadge } from "@/features/blueprints/components/blueprint-status-badge";
import { BlueprintResourceSuffix } from "@/features/blueprints/components/blueprint-resource-suffix";
import { BlueprintManualSync } from "@/features/blueprints/components/blueprint-manual-sync";
import {
  blueprintPageLabelKey,
  isBlueprintSyncPage,
} from "@/features/blueprints/components/blueprint-nav";
import { BlueprintDetailProvider } from "@/features/blueprints/lib/blueprint-detail";
import { canonicalBlueprintLinkId } from "@/features/blueprints/lib/link-id";
import { blueprintResourceTables } from "@/features/blueprints/lib/resource-tables";
import type { BlueprintView } from "@/features/blueprints/types";
import { useBlueprint } from "@/features/blueprints/hooks/use-blueprint";
import { useAdoptResourceWorkspace } from "@/features/workspaces/hooks/use-adopt-resource-workspace";
import { BlueprintDocument } from "@/graphql/definitions";
import {
  loadRouteResource,
  RESOURCE_STATE_TITLE_OPTIONS,
  type RouteResource,
  routeResourceTitle,
  titleHead,
  titleLoaderErrorPolicy,
  titleLoaderFetchPolicy,
  translatedText,
} from "@/common/lib/document-head";
import { failureTitle } from "@/common/lib/graphql-error";

export const Route = createFileRoute("/blueprints/$blueprintId")({
  staticData: { chrome: true },
  component: RouteComponent,
  // A dedicated pending frame at 0ms: the layout's chrome and the open page's
  // skeleton without the live <Outlet/>, so the title-loader wait shows the
  // real frame instead of the router-level blank that used to flash white,
  // and never a second live copy of the page (as the datastore layouts do).
  pendingComponent: PendingRouteComponent,
  pendingMs: 0,
  // The pending frame is drawn with the layout: keep it in the layout's chunk
  // instead of the default reference-file placement (vite.config.ts).
  codeSplitGroupings: [
    ["component", "pendingComponent"],
    ["errorComponent"],
    ["notFoundComponent"],
  ],
  beforeLoad: requireAuth(),
  loader: ({ context, params, cause }) =>
    loadRouteResource(
      () =>
        context.client.query({
          query: BlueprintDocument,
          variables: {
            id: canonicalBlueprintLinkId(params.blueprintId),
          },
          fetchPolicy: titleLoaderFetchPolicy(cause),
          errorPolicy: titleLoaderErrorPolicy(cause),
        }),
      (data) => (data?.blueprint?.name?.trim() ? data.blueprint : null),
    ),
  // Each page leads this with its own name (blueprintPageHead).
  head: ({ loaderData, match }) =>
    titleHead(
      routeResourceTitle(
        loaderData,
        (blueprint) => [
          blueprint.name,
          translatedText("blueprints.resourceType"),
        ],
        RESOURCE_STATE_TITLE_OPTIONS,
      ),
      match,
    ),
});

function PendingRouteComponent() {
  return <BlueprintDetailLayout routePending />;
}

function RouteComponent() {
  // A roll-window loader failure re-runs once (w1/m52) so the title recovers.
  const loaderData = Route.useLoaderData();
  useLoaderErrorRetry(loaderData, Route.useParams().blueprintId);
  return (
    <BlueprintDetailLayout
      routeState={loaderData?.state}
      routeJoinHintWorkspaceId={routeJoinHint(loaderData)}
    />
  );
}

/**
 * A Blueprint's pages share this layout (w3/m677), as Render's do: the header
 * (the name with bex's resource suffix and status, and Render's one action,
 * Manual sync), Render's dismissible Sync Error banner when Manual sync could
 * not plan (w3/m678), the open page's heading, which is its sidebar entry's
 * label (a sync's page and Settings head themselves), and an `<Outlet/>` for
 * Resources, Syncs, a sync or Settings. The sidebar is DashboardSidebar's BlueprintSidebar. The
 * layout reads the Blueprint once and hands it to its pages through
 * BlueprintDetailProvider.
 */
function BlueprintDetailLayout({
  routePending = false,
  routeState,
  routeJoinHintWorkspaceId,
}: {
  /**
   * Rendered as the route's pendingComponent while its title loader runs:
   * the same chrome with the page's skeleton, never the live `<Outlet/>`.
   */
  routePending?: boolean;
  /** The route loader's verdict, which alone can tell a refused read from a
   *  missing one (`resourceReadState`). */
  routeState?: RouteResource<unknown>["state"];
  /** The org workspace id carried by a refused loader read (w3/158). */
  routeJoinHintWorkspaceId?: string | null;
}) {
  const { blueprintId: linkId } = Route.useParams();
  // A bookmarked /blueprints/blp-… still opens: the pages address the
  // Blueprint by the exs- id the API returns (w2/m269).
  const blueprintId = canonicalBlueprintLinkId(linkId);
  const { t } = useTranslations();
  const {
    blueprint: loaded,
    loading,
    error,
    stale,
    refetch,
  } = useBlueprint(blueprintId);
  // Judge the pages' controls in the Blueprint's own workspace (w4/641, as
  // w6/091 for services): until it is the selection, the skeleton stays up so
  // no Manual sync or Disconnect paints for the wrong workspace first.
  const adopting = useAdoptResourceWorkspace(
    blueprintId,
    routePending ? null : loaded?.ownerId,
  );
  const blueprint = adopting || routePending ? null : loaded;
  // Memoized, so a layout re-render (a poll, a banner) re-renders only the
  // pages whose detail changed (w36/m1148).
  const detail = useMemo(
    () => (blueprint ? { blueprint, linkId } : null),
    [blueprint, linkId],
  );

  // A dead id keeps its URL and draws Render's Page not found; a refused read
  // draws Access denied and any other failure "An error occurred", so an
  // outage never masquerades as a deleted Blueprint (w3/m706).
  const readState = routePending
    ? null
    : resourceReadState(loaded, loading, error, routeState);
  const pathname = useRouterState({ select: (s) => s.location.pathname });
  const pageLabelKey = blueprintPageLabelKey(pathname, linkId);
  const syncPage = isBlueprintSyncPage(pathname, linkId);
  // A sync's page heads itself with the sync, and Settings with Render's
  // Settings card (w3/m679).
  const headsItself = syncPage || pageLabelKey === "blueprints.navSettings";
  // Manual sync's refusal (the server's reason, mutationErrorMessage), kept
  // with the Blueprint it is about: another Blueprint's pages reuse this
  // layout without remounting it.
  const [planRefusal, setPlanRefusal] = useState<{
    blueprintId: string;
    reason: string;
  } | null>(null);

  if (readState) {
    return (
      <ResourceStatePage>
        <ResourceStateView
          state={readState}
          id={linkId}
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
        data-route-skeleton={!blueprint ? "blueprint-detail" : undefined}
      >
        {blueprint ? (
          // The frame's row (BlueprintHeaderSkeleton), whatever the name.
          <div className={BLUEPRINT_HEADER_ROW}>
            <div className="flex min-w-0 max-w-full items-center gap-2">
              <h1 className="truncate text-xl font-semibold">
                {blueprint.name}
              </h1>
              <BlueprintResourceSuffix suffix={blueprint.resourceSuffix} />
              <BlueprintStatusBadge status={blueprint.status} />
            </div>
            {/* BlueprintHeaderSkeleton reserves this container's box. */}
            <div className="flex shrink-0 items-center gap-2">
              <BlueprintManualSync
                blueprintId={blueprint.id}
                linkId={linkId}
                onError={(reason) =>
                  setPlanRefusal(
                    reason ? { blueprintId: blueprint.id, reason } : null,
                  )
                }
              />
            </div>
          </div>
        ) : (
          <BlueprintHeaderSkeleton />
        )}
        {blueprint && planRefusal?.blueprintId === blueprint.id ? (
          <div className="px-4 pt-4 sm:px-6">
            <Alert
              variant="destructive"
              className="mx-auto max-w-5xl pr-12"
              data-testid="blueprint-sync-error"
            >
              <AlertTitle>
                {failureTitle(
                  t("blueprints.syncErrorBannerTitle"),
                  planRefusal.reason,
                )}
              </AlertTitle>
              <AlertDescription>{planRefusal.reason}</AlertDescription>
              <Button
                variant="ghost"
                size="icon"
                className="absolute top-2 right-2 size-8"
                aria-label={t("blueprints.syncErrorBannerDismiss")}
                onClick={() => setPlanRefusal(null)}
              >
                <X aria-hidden="true" />
              </Button>
            </Alert>
          </div>
        ) : null}

        <PageScroll
          data-skeleton-region={!blueprint ? "active-page" : undefined}
        >
          <div className="mx-auto w-full max-w-5xl space-y-6">
            {stale && !routePending ? (
              <RefreshErrorNotice onRetry={refetch} />
            ) : null}
            {pageLabelKey && !headsItself ? (
              // Every page opens with its name, the sidebar's label for it.
              <h2 className="text-lg leading-7 font-semibold tracking-tight">
                {t(pageLabelKey)}
              </h2>
            ) : null}
            {detail ? (
              <BlueprintDetailProvider value={detail}>
                <Outlet />
              </BlueprintDetailProvider>
            ) : (
              <BlueprintPageSkeleton
                labelKey={pageLabelKey}
                syncPage={syncPage}
                loaded={loaded}
              />
            )}
          </div>
        </PageScroll>
      </div>
    </DashboardLayout>
  );
}

/**
 * The open page's own pending frame, the one its route shows on a page
 * switch, while the layout has no Blueprint yet.
 */
function BlueprintPageSkeleton({
  labelKey,
  syncPage,
  loaded,
}: {
  labelKey: ReturnType<typeof blueprintPageLabelKey>;
  syncPage: boolean;
  /** The Blueprint already read, while its workspace is adopted or the
   *  title loader runs: Resources' frame draws its tables (w3/m680). */
  loaded: BlueprintView | null;
}) {
  if (syncPage) return <BlueprintSyncPageSkeleton />;
  switch (labelKey) {
    case "blueprints.navSyncs":
      return <BlueprintSyncsSkeleton />;
    case "blueprints.navSettings":
      return <BlueprintSettingsSkeleton />;
    default:
      return (
        <BlueprintResourcesSkeleton
          tables={
            loaded ? blueprintResourceTables(loaded.resources) : undefined
          }
        />
      );
  }
}
