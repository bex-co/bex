import {
  useEffect,
  useEffectEvent,
  useMemo,
  useState,
  type ReactNode,
} from "react";
import { PageFrame } from "@/common/components/page-frame";
import { useTranslations } from "@/common/hooks/use-translations";
import { SavedSearchType } from "@/graphql/definitions";
import { useProjectViewRegion } from "@/features/projects/hooks/use-project-view-region";
import {
  useSavedSearches,
  type SavedSearch,
} from "@/features/projects/hooks/use-saved-searches";
import type { RangePreset } from "@/features/metrics/lib/range";
import type { LogRange } from "../lib/log-range";
import {
  projectLogRangeSearch,
  viewTimeRange,
  type ProjectLogSearch,
} from "../lib/project-log-search";
import { PROJECT_VIEW_TITLE_KEYS } from "../lib/project-log-views";
import {
  VIEW_FILTER_VERSION,
  type ViewFilterDocument,
} from "../lib/view-filters";
import type { ProjectLogScope } from "../types";
import { ObservabilityViewActions } from "./observability-view-actions";
import { ObservabilityViewHeader } from "./observability-view-header";
import { RegionPicker } from "./region-picker";

/** What a page with no view reads: no filters, so the whole project (all
 *  logs, or the metrics page's default filters). One object, so the body's
 *  identity holds across renders. */
const NO_VIEW_FILTERS: ViewFilterDocument = {
  filters: [],
  version: VIEW_FILTER_VERSION,
};

/** What a view page's body reads: the view's scope (its region included), the
 *  time range the view saves when its Time Range lists it (the range when the
 *  URL names none), the range's writer, the Region picker for its toolbar
 *  (null for a project in one region), whether the project's regions could
 *  not be read, and whether the URL named a view the page could not load
 *  (`missingView`, its scope then the whole project's). */
export interface ProjectViewBody {
  viewId: string;
  missingView: boolean;
  scope: ProjectLogScope;
  viewRange: RangePreset | null;
  onRangeChange: (range: LogRange) => void;
  regionPicker: ReactNode;
  regionsFailed: boolean;
}

/**
 * A project observability view's page (w3/m505; Service Metrics, w3/m508):
 * Render's `/project/{prj}/observability/…?savedSearchId=…&r=…`. The view is
 * found in the project's saved searches by its URL id and type; its name
 * heads the page with its Edit view, Duplicate and Delete (w3/m507), and its
 * `timeRange` is the range when the URL names none. The page holds
 * `skeleton` while the views and the project's regions load and while the
 * view it deletes leaves.
 *
 * A URL naming no view of the project, or one whose views could not be read,
 * opens the project with no filters, headed by the type's name and with no
 * view buttons, as Render's pages do (w2/086): the body is told
 * `missingView`, and says so in its own way (Render's logs page warns
 * inline, its metrics page with a toast). A project with no resource to read
 * shows `noResources` in place of the page when the caller passes one, as
 * Render's logs page does.
 *
 * The view reads one region at a time, as Render's (w8/427): the project's
 * first region (the one holding the most resources) until the Region picker
 * names another.
 *
 * A log view's page keeps its range in the URL's `r`, as Render's
 * `ProjectLogs` does (w2/102): it writes the view's stored range there when
 * the URL names none, and the range Edit view's Done saves, so the page shows
 * the range just saved even when the URL named another, and keeps the one it
 * shows when Done saves none. Service Metrics' range is page state (w2/m854).
 */
export function ProjectViewPage({
  projectId,
  viewType,
  search,
  onSearchChange,
  skeleton,
  noResources,
  children,
}: {
  projectId: string;
  viewType: SavedSearchType;
  search: ProjectLogSearch;
  onSearchChange: (search: ProjectLogSearch) => void;
  skeleton: ReactNode;
  /** Shown in place of the page when the project has no resources. */
  noResources?: ReactNode;
  children: (body: ProjectViewBody) => ReactNode;
}) {
  const { t } = useTranslations();
  const { views, loading } = useSavedSearches(projectId);
  const viewRegion = useProjectViewRegion(projectId);
  // The view this page is deleting: once it leaves the list the page holds
  // its pending state until the next view opens, not the page with no view.
  const [leaving, setLeaving] = useState<string | null>(null);
  const view = views.find(
    (v) => v.id === search.savedSearchId && v.type === viewType,
  );
  // The body's identity: it changes only with the view's own filter document
  // (the cache keeps that object) and its region, not with another view's.
  const region = viewRegion.region;
  const filterDocument = view?.filters ?? NO_VIEW_FILTERS;
  const scope = useMemo(
    () => ({ project: projectId, filterDocument, region }),
    [projectId, filterDocument, region],
  );
  const viewRange = viewTimeRange(filterDocument, viewType);
  const rangeInUrl = viewType !== SavedSearchType.Metrics;
  const writeRange = (range: LogRange) =>
    onSearchChange({ ...search, ...projectLogRangeSearch(range) });
  const writeOpeningRange = useEffectEvent(writeRange);
  // One of the type's preset objects, so the effect runs once per range.
  const openingRange = rangeInUrl && view && !search.r ? viewRange : null;
  useEffect(() => {
    if (openingRange) writeOpeningRange(openingRange);
  }, [openingRange]);
  const writeSavedRange = (saved: SavedSearch) => {
    const range = viewTimeRange(saved.filters, viewType);
    if (range) writeRange(range);
  };

  if (loading || leaving === search.savedSearchId || viewRegion.loading) {
    return skeleton;
  }
  if (noResources && !viewRegion.failed && viewRegion.regions.length === 0) {
    return noResources;
  }

  return (
    <PageFrame
      width="wide"
      header={
        <ObservabilityViewHeader
          name={view?.name ?? t(PROJECT_VIEW_TITLE_KEYS[viewType])}
          actions={
            view && (
              <ObservabilityViewActions
                projectId={projectId}
                region={region}
                view={view}
                onLeaving={setLeaving}
                onSaved={rangeInUrl ? writeSavedRange : undefined}
              />
            )
          }
        />
      }
    >
      {children({
        viewId: view?.id ?? "",
        missingView: !view && !!search.savedSearchId,
        scope,
        viewRange,
        onRangeChange: writeRange,
        // Render draws its picker only while there is a region to switch to.
        regionPicker:
          region && viewRegion.regions.length > 1 ? (
            <RegionPicker
              regions={viewRegion.regions}
              region={region}
              onRegionChange={viewRegion.setRegion}
            />
          ) : null,
        regionsFailed: viewRegion.failed,
      })}
    </PageFrame>
  );
}

/** A view page's frame with no view to name it: titled by its type. */
export function ProjectViewFrame({
  viewType,
  children,
}: {
  viewType: SavedSearchType;
  children: ReactNode;
}) {
  const { t } = useTranslations();
  return (
    <PageFrame
      width="wide"
      header={
        <ObservabilityViewHeader name={t(PROJECT_VIEW_TITLE_KEYS[viewType])} />
      }
    >
      {children}
    </PageFrame>
  );
}
