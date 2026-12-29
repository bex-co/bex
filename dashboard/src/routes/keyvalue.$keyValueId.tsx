import { useMemo } from "react";
import { shownName } from "@/common/lib/utils/shown-name";
import { RefreshErrorNotice } from "@/common/components/refresh-error-notice";
import { PageScroll } from "@/common/components/page-frame";
import {
  Outlet,
  createFileRoute,
  useRouterState,
} from "@tanstack/react-router";
import { KeyRound } from "lucide-react";
import { requireAuth } from "@/common/lib/auth/auth";
import { DashboardLayout } from "@/common/components/dashboard-layout";
import {
  DatastoreLogsSkeleton,
  KeyValueInfoSkeleton,
  KeyValuePlanSkeleton,
} from "@/common/components/route-skeletons";
import { DatastoreMetricsSkeleton } from "@/features/metrics/components/datastore-metrics-skeleton";
import {
  ResourceStatePage,
  ResourceStateView,
} from "@/common/components/resource-not-found";
import { useLoaderErrorRetry } from "@/common/hooks/use-loader-error-retry";
import { useScrollToHashedCard } from "@/common/hooks/use-scroll-to-hashed-card";
import {
  resourceJoinHint,
  resourceReadState,
  routeJoinHint,
} from "@/common/lib/resource-read-state";
import { useTranslations } from "@/common/hooks/use-translations";
import { useKeyValue } from "@/features/keyvalue/hooks/use-key-value";
import { useAdoptResourceWorkspace } from "@/features/workspaces/hooks/use-adopt-resource-workspace";
import {
  KeyValueHeaderActions,
  KeyValuePlanBadge,
} from "@/features/keyvalue/components/key-value-header";
import { DatastoreHeader } from "@/common/components/datastore-header";
import { isFreeDatastorePlan } from "@/common/lib/datastore-plan";
import {
  isKeyValuePlanPage,
  keyValuePageLabelKey,
} from "@/features/keyvalue/components/key-value-nav";
import { KeyValueDetailProvider } from "@/features/keyvalue/lib/key-value-detail";
import { KEY_VALUE_HASH_ALIASES } from "@/features/keyvalue/lib/key-value-pages";
import { KeyValueDocument } from "@/graphql/definitions";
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

export const Route = createFileRoute("/keyvalue/$keyValueId")({
  staticData: { chrome: true },
  component: RouteComponent,
  // A dedicated pending frame at 0ms: the layout's chrome and the open page's
  // skeleton without the live <Outlet/>, so the title-loader wait shows the
  // real frame instead of the router-level blank that used to flash white,
  // and never a second live copy of the page (as the database layout does).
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
          query: KeyValueDocument,
          variables: { id: params.keyValueId },
          fetchPolicy: titleLoaderFetchPolicy(cause),
          errorPolicy: titleLoaderErrorPolicy(cause),
        }),
      (data) => (data?.keyValue?.name ? data.keyValue : null),
    ),
  // Each page leads this with its own name (keyValuePageHead).
  head: ({ loaderData, match }) =>
    titleHead(
      routeResourceTitle(
        loaderData,
        (keyValue) => [
          shownName(keyValue.name, keyValue.id),
          translatedText("keyvalue.resourceType"),
        ],
        RESOURCE_STATE_TITLE_OPTIONS,
      ),
      match,
    ),
});

function PendingRouteComponent() {
  return <KeyValueDetailLayout routePending />;
}

function RouteComponent() {
  // A roll-window loader failure re-runs once (w1/m52) so the title recovers.
  const loaderData = Route.useLoaderData();
  useLoaderErrorRetry(loaderData, Route.useParams().keyValueId);
  return (
    <KeyValueDetailLayout
      routeState={loaderData?.state}
      routeJoinHintWorkspaceId={routeJoinHint(loaderData)}
    />
  );
}

/**
 * A Key Value instance's pages share this layout (w3/m649), as Render's do:
 * the header (KEY VALUE eyebrow, name, plan badge + Free-plan Upgrade link,
 * View docs and Connect, Service ID row, and no status badge — w3/m675,
 * w3/133), the open page's heading, which is its sidebar entry's label, and
 * an `<Outlet/>` for the page. As on Render, status lives in Info's Details
 * card, and Logs and Metrics draw no header at all (w3/128, matching Postgres
 * w3/117). The sidebar is DashboardSidebar's KeyValueSidebar. The layout
 * reads the instance once and hands it to its pages through
 * KeyValueDetailProvider.
 */
function KeyValueDetailLayout({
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
  const { keyValueId } = Route.useParams();
  const { t } = useTranslations();
  const {
    keyValue: loaded,
    loading,
    error,
    stale,
    refetch,
  } = useKeyValue(keyValueId);
  // Judge the pages' controls in the instance's own workspace (w4/641, as
  // w6/091 for services): until it is the selection, the skeleton stays up so
  // no role-gated control paints for the wrong workspace first.
  const adopting = useAdoptResourceWorkspace(
    keyValueId,
    routePending ? null : loaded?.ownerId,
  );
  const keyValue = adopting || routePending ? null : loaded;
  // Memoized, so a layout re-render (a poll, a banner) re-renders only the
  // pages whose detail changed (w36/m1148).
  const detail = useMemo(
    () => (keyValue ? { keyValue, refetch } : null),
    [keyValue, refetch],
  );

  // A dead id keeps its URL and draws Render's Page not found; a refused read
  // draws Access denied and any other failure "An error occurred", so an
  // outage never masquerades as a deleted instance (w3/m706).
  const readState = routePending
    ? null
    : resourceReadState(loaded, loading, error, routeState);
  const pathname = useRouterState({ select: (s) => s.location.pathname });
  const pageLabelKey = keyValuePageLabelKey(pathname, keyValueId);
  // From the pathname, so the pending frame leaves the header out too.
  const headerHidden = headerHiddenOn(pageLabelKey);
  const PageHeading = headerHidden ? "h1" : "h2";
  useScrollToHashedCard(pathname, keyValue !== null, KEY_VALUE_HASH_ALIASES);

  if (readState) {
    return (
      <ResourceStatePage>
        <ResourceStateView
          state={readState}
          id={keyValueId}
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
        data-route-skeleton={!keyValue ? "keyvalue-detail" : undefined}
      >
        {headerHidden ? null : (
          <DatastoreHeader
            icon={KeyRound}
            typeLabel={t("keyvalue.resourceType")}
            id={keyValueId}
            name={keyValue?.name}
            cachedName={loaded?.name}
            cachedFree={isFreeDatastorePlan(loaded?.plan)}
            plan={keyValue ? <KeyValuePlanBadge keyValue={keyValue} /> : null}
            actions={
              keyValue ? <KeyValueHeaderActions keyValue={keyValue} /> : null
            }
            copyErrorText={t("keyvalue.copyError")}
          />
        )}

        <PageScroll
          data-skeleton-region={!keyValue ? "active-page" : undefined}
        >
          <div className="mx-auto w-full max-w-5xl space-y-6">
            {stale && !routePending ? (
              <RefreshErrorNotice onRetry={refetch} />
            ) : null}
            {pageLabelKey ? (
              // Every page opens with its name, the sidebar's label for it.
              // When the datastore header (which owns the sole h1) is hidden,
              // the page heading promotes to h1 (w3-routine/228).
              <PageHeading className="text-lg leading-7 font-semibold tracking-tight">
                {t(pageLabelKey)}
              </PageHeading>
            ) : null}
            {detail ? (
              <KeyValueDetailProvider value={detail}>
                <Outlet />
              </KeyValueDetailProvider>
            ) : (
              <KeyValuePageSkeleton
                labelKey={pageLabelKey}
                planPage={isKeyValuePlanPage(pathname, keyValueId)}
                inMemoryId={loaded?.inMemory ? keyValueId : undefined}
              />
            )}
          </div>
        </PageScroll>
      </div>
    </DashboardLayout>
  );
}

/**
 * The pages Render draws without the Key Value header (w3/128, matching
 * Postgres w3/117): Logs and Metrics. Render's Key Value layout passes
 * `hideResourceHeader` from the same fluid-layout hook the Postgres layout
 * uses (`index-D5V4ZgbE.js` + `CronJob-*.js`: a path with `/logs`, `/metrics`
 * or `/shell`), and its shared page template then skips the header and the
 * banners under it, giving the log explorer and the charts the page's full
 * height. The sidebar and the breadcrumb still name the instance.
 */
function headerHiddenOn(
  labelKey: ReturnType<typeof keyValuePageLabelKey>,
): boolean {
  return labelKey === "keyvalue.navLogs" || labelKey === "keyvalue.navMetrics";
}

/**
 * The open page's own pending frame, the one its route shows on a page
 * switch, while the layout has no instance yet.
 */
function KeyValuePageSkeleton({
  labelKey,
  planPage,
  inMemoryId,
}: {
  labelKey: ReturnType<typeof keyValuePageLabelKey>;
  /** The full-page `/plan` chooser, which has no sidebar entry (w3/127). */
  planPage: boolean;
  /** The instance's id when the cache says it is an in-memory Free one, whose
   *  Metrics page charts no disk (w27/012). */
  inMemoryId?: string;
}) {
  if (planPage) {
    return <KeyValuePlanSkeleton />;
  }
  switch (labelKey) {
    case "keyvalue.navLogs":
      return <DatastoreLogsSkeleton />;
    case "keyvalue.navMetrics":
      return (
        <DatastoreMetricsSkeleton kind="keyvalue" inMemoryId={inMemoryId} />
      );
    default:
      return <KeyValueInfoSkeleton />;
  }
}
