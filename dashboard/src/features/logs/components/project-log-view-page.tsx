import { useCallback } from "react";
import { TriangleAlert } from "lucide-react";
import { PageFrame } from "@/common/components/page-frame";
import { ProjectLogViewPageSkeleton } from "@/common/components/route-skeletons";
import { useTranslations } from "@/common/hooks/use-translations";
import { DEFAULT_LOG_RANGE } from "../lib/log-range";
import {
  projectLogContextHref,
  projectLogFilters,
  projectLogFilterSearch,
  projectLogRange,
  projectLogRangeSearch,
  type ProjectLogSearch,
} from "../lib/project-log-search";
import type { LogLine } from "../types";
import type { ProjectLogViewType } from "../lib/project-log-views";
import { viewLogType } from "../lib/view-filters";
import { type EventSourceFactory } from "../hooks/use-live-logs";
import { ProjectLogViewer } from "./project-log-viewer";
import { ProjectViewFrame, ProjectViewPage } from "./project-view-page";
import {
  LogsDeniedState,
  LogsGate,
} from "@/features/capabilities/components/logs-gate";

/**
 * A project's Application Logs or Request Logs view (w3/m505): Render's
 * `/project/{prj}/observability/logs/{application|request}?savedSearchId=…&r=…`
 * page, the log explorer over every resource the view reads, on Last hour
 * when neither the URL nor the view names a range, as Render's (w3/m537).
 *
 * A link naming a view the project does not have (deleted, or another
 * project's) shows all of the project's logs under Render's inline warning,
 * and a project with no resources Render's one sentence (w2/086).
 *
 * Behind the role's logs gate (w9/145): a Viewer or a Billing member gets the
 * page's title and the role's reason, and neither the view's logs nor its
 * live tail are read.
 */
export function ProjectLogViewPage({
  projectId,
  viewType,
  search,
  onSearchChange,
  createEventSource,
}: {
  projectId: string;
  viewType: ProjectLogViewType;
  search: ProjectLogSearch;
  onSearchChange: (search: ProjectLogSearch) => void;
  createEventSource?: EventSourceFactory;
}) {
  // View in context opens this view around a line (w3/m528). Stable, so the
  // list's memoized rows keep their menu items across renders.
  const { savedSearchId } = search;
  const contextHref = useCallback(
    (line: LogLine) =>
      projectLogContextHref(projectId, viewType, savedSearchId, line),
    [projectId, viewType, savedSearchId],
  );
  return (
    <LogsGate
      fallback={
        <ProjectViewFrame viewType={viewType}>
          <LogsDeniedState />
        </ProjectViewFrame>
      }
    >
      <ProjectViewPage
        projectId={projectId}
        viewType={viewType}
        search={search}
        onSearchChange={onSearchChange}
        skeleton={<ProjectLogViewPageSkeleton />}
        noResources={<NoResourcesWithLogs />}
      >
        {({ viewId, missingView, scope, viewRange, onRangeChange }) => {
          const range = projectLogRange(search, viewRange ?? DEFAULT_LOG_RANGE);
          return (
            <>
              {missingView ? <MissingViewWarning /> : null}
              <ProjectLogViewer
                key={JSON.stringify([projectId, savedSearchId, viewId])}
                scope={scope}
                logType={viewLogType(viewType)}
                range={range}
                onRangeChange={onRangeChange}
                urlFilters={projectLogFilters(search)}
                onFiltersChange={(filters) =>
                  onSearchChange({
                    savedSearchId,
                    ...projectLogRangeSearch(range),
                    ...projectLogFilterSearch(filters, viewType),
                  })
                }
                contextLine={search.contextLine}
                contextHref={contextHref}
                createEventSource={createEventSource}
              />
            </>
          );
        }}
      </ProjectViewPage>
    </LogsGate>
  );
}

/** Render's inline warning over the logs of a view it could not load
 *  (`ProjectLogs-*.js`, read 2026-12-08). */
function MissingViewWarning() {
  const { t } = useTranslations();
  return (
    <p
      role="status"
      className="flex items-start gap-3 rounded-lg border border-amber-500/40 bg-amber-500/10 px-4 py-3 text-sm"
    >
      <TriangleAlert
        aria-hidden="true"
        className="mt-0.5 size-4 shrink-0 text-amber-600 dark:text-amber-400"
      />
      {t("logs.missingViewWarning")}
    </p>
  );
}

/** Render's page for a project with no resources: one sentence, centred,
 *  with no header. */
function NoResourcesWithLogs() {
  const { t } = useTranslations();
  return (
    <PageFrame width="wide">
      <p className="flex min-h-[50vh] items-center justify-center text-center text-sm text-muted-foreground">
        {t("logs.projectNoResources")}
      </p>
    </PageFrame>
  );
}
