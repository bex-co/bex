import { createFileRoute, redirect } from "@tanstack/react-router";
import { ProjectMetricsViewPageSkeleton } from "@/common/components/route-skeletons";
import {
  RESOURCE_STATE_TITLE_OPTIONS,
  routeResourceTitle,
  titleHead,
  translatedText,
} from "@/common/lib/document-head";
import {
  defaultSavedSearchId,
  warmProjectView,
} from "@/features/logs/lib/project-log-views";
import {
  parseProjectMetricsSearch,
  type ProjectLogSearch,
} from "@/features/logs/lib/project-log-search";
import { ProjectMetricsViewPage } from "@/features/metrics/components/project-metrics-view-page";
import { SavedSearchType } from "@/graphql/definitions";

/**
 * A project's Service Metrics view (w3/m508), at Render's own address:
 * `/project/{prj}/observability/metrics?savedSearchId=svs-…`. A URL without a
 * view opens the project's first Service Metrics view, as the log views'
 * routes do. The page's range and filters are its own, not the URL's
 * (w2/m854).
 */
export const Route = createFileRoute(
  "/project/$projectId/observability/metrics",
)({
  component: RouteComponent,
  pendingComponent: ProjectMetricsViewPageSkeleton,
  validateSearch: parseProjectMetricsSearch,
  beforeLoad: async ({ context, params, search, cause }) => {
    if (search.savedSearchId) return;
    const first = await defaultSavedSearchId(
      context.client,
      params.projectId,
      SavedSearchType.Metrics,
      cause,
    );
    if (first) {
      throw redirect({
        to: "/project/$projectId/observability/metrics",
        params,
        search: { ...search, savedSearchId: first },
        replace: true,
      });
    }
  },
  loader: async ({ context, params, cause, parentMatchPromise }) => {
    await warmProjectView(
      context.client,
      params.projectId,
      SavedSearchType.Metrics,
      cause,
    );
    return (await parentMatchPromise).loaderData;
  },
  head: ({ loaderData, match }) =>
    titleHead(
      routeResourceTitle(
        loaderData,
        (project) => [
          `${project.name} / ${translatedText("metrics.serviceMetricsTitle")}`,
        ],
        RESOURCE_STATE_TITLE_OPTIONS,
      ),
      match,
    ),
});

function RouteComponent() {
  const { projectId } = Route.useParams();
  const search = Route.useSearch();
  const navigate = Route.useNavigate();
  const write = (next: ProjectLogSearch) => {
    if (
      next.savedSearchId === search.savedSearchId &&
      next.r === search.r &&
      next.rangeStart === search.rangeStart &&
      next.rangeEnd === search.rangeEnd
    ) {
      return;
    }
    // Functional form: its result is committed as is, so a cleared custom
    // bound really leaves the URL (w7/m42).
    void navigate({ search: () => next, replace: true });
  };
  return (
    <ProjectMetricsViewPage
      projectId={projectId}
      search={search}
      onSearchChange={write}
    />
  );
}
