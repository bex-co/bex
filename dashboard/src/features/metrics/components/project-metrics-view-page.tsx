import { useEffect } from "react";
import { toast } from "sonner";
import { ProjectMetricsViewPageSkeleton } from "@/common/components/route-skeletons";
import { useTranslations } from "@/common/hooks/use-translations";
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
 * once Edit view saves new ones, as Render's page does. A link naming a view
 * the project does not have opens the page on its default filters with
 * Render's info toast (w2/086).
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
      >
        {({ viewId, missingView, scope, regionPicker, regionsFailed }) => (
          <>
            {missingView && search.savedSearchId ? (
              <MissingViewToast savedSearchId={search.savedSearchId} />
            ) : null}
            <ProjectMetricsView
              // A view saved with new choices opens on them.
              key={`${viewId}:${JSON.stringify(scope.filterDocument)}`}
              scope={scope}
              regionPicker={regionPicker}
              regionsFailed={regionsFailed}
            />
          </>
        )}
      </ProjectViewPage>
    </ActivityGate>
  );
}

/** Render's info toast when the page could not load the linked view
 *  (`ProjectMetrics-*.js`, read 2026-12-08): once per link, the toast's id
 *  keeping a remount from showing it twice. */
function MissingViewToast({ savedSearchId }: { savedSearchId: string }) {
  const { t } = useTranslations();
  const message = t("metrics.missingViewToast");
  useEffect(() => {
    toast.info(message, { id: `missing-view:${savedSearchId}` });
  }, [message, savedSearchId]);
  return null;
}
