import { ProjectMetricsViewPageSkeleton } from "@/common/components/route-skeletons";
import { SavedSearchType } from "@/graphql/definitions";
import {
  ActivityDeniedState,
  ActivityGate,
} from "@/features/capabilities/components/activity-gate";
import {
  ProjectViewFrame,
  ProjectViewPage,
} from "@/features/logs/components/project-view-page";
import type { ProjectLogSearch } from "@/features/logs/lib/project-log-search";
import { ProjectMetricsView } from "./project-metrics-view";

/**
 * A project's Service Metrics view (w3/m508), at the address Render's bundle
 * routes it to: `/project/{prj}/observability/metrics?savedSearchId=…`. The
 * page opens on the view's stored choices (w2/m854), and opens on them again
 * once Edit view saves new ones, as Render's page does.
 *
 * Behind the role's service-activity gate (w9/m621): a member who may not
 * view metrics gets the page's title and the role's reason, and neither the
 * view nor its charts are read.
 */
export function ProjectMetricsViewPage({
  projectId,
  search,
  onSearchChange,
}: {
  projectId: string;
  search: ProjectLogSearch;
  onSearchChange: (search: ProjectLogSearch) => void;
}) {
  return (
    <ActivityGate
      fallback={
        <ProjectViewFrame viewType={SavedSearchType.Metrics}>
          <ActivityDeniedState />
        </ProjectViewFrame>
      }
    >
      <ProjectViewPage
        projectId={projectId}
        viewType={SavedSearchType.Metrics}
        search={search}
        onSearchChange={onSearchChange}
        skeleton={<ProjectMetricsViewPageSkeleton />}
        iconName="ChartNoAxesCombined"
      >
        {({ viewId, scope, regionPicker, regionsFailed }) => (
          <ProjectMetricsView
            // A view saved with new choices opens on them.
            key={`${viewId}:${JSON.stringify(scope.filterDocument)}`}
            scope={scope}
            regionPicker={regionPicker}
            regionsFailed={regionsFailed}
          />
        )}
      </ProjectViewPage>
    </ActivityGate>
  );
}
