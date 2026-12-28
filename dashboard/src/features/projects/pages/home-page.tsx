import { useEffect, useMemo } from "react";
import { Link, useNavigate, useSearch } from "@tanstack/react-router";
import { RESOURCE_POLL_INTERVAL_MS } from "@/common/lib/polling";
import { Boxes, FolderKanban, Plus } from "lucide-react";
import { ListLoadError } from "@/common/components/list-load-error";
import { RefreshErrorNotice } from "@/common/components/refresh-error-notice";
import { DashboardLayout } from "@/common/components/dashboard-layout";
import { PageFrame, PageHeader } from "@/common/components/page-frame";
import { GettingStartedCard } from "@/features/onboarding/components/getting-started-card";
import { useTranslations } from "@/common/hooks/use-translations";
import { Button } from "@/common/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/common/components/ui/dropdown-menu.tsx";
import { CreateTypeMenuItems } from "@/common/components/dashboard-layout/create-type-menu-items";
import { useServices } from "@/features/services/hooks/use-services";
import {
  useServiceLifecycle,
  type PendingLifecycle,
  type RunServiceAction,
} from "@/features/services/hooks/use-service-lifecycle";
import { useDatabases } from "@/features/databases/hooks/use-databases";
import { computeStats as computeDatabaseStats } from "@/features/databases/lib/status";
import { useKeyValues } from "@/features/keyvalue/hooks/use-key-values";
import { computeStats as computeKeyValueStats } from "@/features/keyvalue/lib/status";
import { useProjects } from "@/features/projects/hooks/use-projects";
import { useSandboxGroups } from "@/features/sandbox-groups/hooks/use-sandbox-groups";
import { useGroupedResources } from "@/features/projects/hooks/use-grouped-resources";
import { ResourceTable } from "@/features/projects/components/resource-table";
import { BulkResourceToolbar } from "@/features/projects/components/bulk-resource-toolbar";
import { useResourceSelection } from "@/features/projects/hooks/use-resource-selection";
import type { ResourceRow } from "@/features/projects/types";
import { NewProjectDialog } from "@/features/projects/components/new-project-dialog";
import { ProjectCard } from "@/features/projects/components/project-card";
import { NewProjectCard } from "@/features/projects/components/new-project-card";
import {
  OverviewEmptySkeleton,
  OverviewPopulatedSkeleton,
} from "@/common/components/route-skeletons";
import {
  rememberOverviewShape,
  useOverviewShape,
} from "@/features/onboarding/hooks/use-overview-shape";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import type {
  CreateDialogKind,
  OverviewSearch,
} from "@/features/projects/lib/overview-route";

/**
 * Workspace home page — mounted at `/`, `/services`, and unrouted paths `/*`
 * (keeping the URL in place, matching Render's root router table, w3/146).
 */
export function HomePage() {
  const { t } = useTranslations();
  const navigate = useNavigate();
  const {
    services,
    loading: servicesLoading,
    error: servicesError,
    stale: servicesStale,
    refetch: refetchServices,
  } = useServices();
  const {
    databases,
    loading: databasesLoading,
    error: databasesError,
    stale: databasesStale,
    refetch: refetchDatabases,
    startPolling: startDatabasePolling,
    stopPolling: stopDatabasePolling,
  } = useDatabases();
  const {
    keyValues,
    loading: keyValuesLoading,
    error: keyValuesError,
    stale: keyValuesStale,
    refetch: refetchKeyValues,
    startPolling: startKeyValuePolling,
    stopPolling: stopKeyValuePolling,
  } = useKeyValues();
  const {
    projects,
    loading: projectsLoading,
    error: projectsError,
    stale: projectsStale,
    refetch: refetchProjects,
  } = useProjects();
  // Render's home page lists the groups in no environment among its ungrouped
  // resources (w22/031). Not one of the page's errors: a bex-api without
  // sandboxes refuses the query, and its groups are none, as on Render. The
  // overview's loader reads them (overviewLoader).
  const { groups: sandboxGroups, loading: sandboxGroupsLoading } =
    useSandboxGroups({ primed: true });
  const { pending, run } = useServiceLifecycle({ refetch: refetchServices });
  // The URL owns which create dialog is open (`?new=…`), so Render's New-menu
  // aliases land directly in the dialog; `replace` keeps open/close out of the
  // back-button history. Read non-strictly because `/`, `/services`, and `/*`
  // all mount this page with their URL kept.
  const search = useSearch({ strict: false }) as OverviewSearch;
  const newProjectOpen = search.new === "project";
  function setCreateDialog(kind: CreateDialogKind, open: boolean) {
    void navigate({
      to: ".",
      search: (open ? { new: kind } : {}) as never,
      replace: true,
    });
  }
  const setNewProjectOpen = (open: boolean) => setCreateDialog("project", open);

  const databaseStats = useMemo(
    () => computeDatabaseStats(databases),
    [databases],
  );
  const keyValueStats = useMemo(
    () => computeKeyValueStats(keyValues),
    [keyValues],
  );

  // Poll fast while a just-created database/key-value is still provisioning,
  // so it converges to Available on its own; fall back to the baseline cadence
  // once settled so the overview keeps reflecting out-of-band changes.
  useEffect(() => {
    startDatabasePolling(
      databaseStats.creating > 0 ? 3000 : RESOURCE_POLL_INTERVAL_MS,
    );
    return () => stopDatabasePolling();
  }, [databaseStats.creating, startDatabasePolling, stopDatabasePolling]);
  useEffect(() => {
    startKeyValuePolling(
      keyValueStats.creating > 0 ? 3000 : RESOURCE_POLL_INTERVAL_MS,
    );
    return () => stopKeyValuePolling();
  }, [keyValueStats.creating, startKeyValuePolling, stopKeyValuePolling]);

  // A list that failed keeps its last rows (`useKeptAnswer`); one with none to
  // keep is unread, and its section says so in place of its rows. Which lists
  // a section needs is Render's rule: any of the three resource lists leaves
  // the ungrouped resources unread (w6/478).
  const projectsFailure = projectsStale ? undefined : projectsError;
  const resourcesFailure =
    (servicesStale ? undefined : servicesError) ??
    (databasesStale ? undefined : databasesError) ??
    (keyValuesStale ? undefined : keyValuesError);

  const { groups, ungrouped } = useGroupedResources({
    projects: projectsFailure ? null : projects,
    services,
    databases,
    keyValues,
    sandboxGroups,
  });

  const loading =
    servicesLoading ||
    databasesLoading ||
    keyValuesLoading ||
    projectsLoading ||
    sandboxGroupsLoading;
  const error = servicesError || databasesError || keyValuesError;
  const stale =
    servicesStale || databasesStale || keyValuesStale || projectsStale;
  // Settles with the last of them, so Try again stays busy until then.
  const retryFailed = () =>
    Promise.allSettled([
      servicesError && refetchServices(),
      databasesError && refetchDatabases(),
      keyValuesError && refetchKeyValues(),
      projectsError && refetchProjects(),
    ]);
  const totalResources = services.length + databases.length + keyValues.length;

  // Only treat loading/error as page-level states while there's nothing to show;
  // a transient poll error or background refetch must not blank an existing
  // list, which a notice covers instead (w39/m1).
  // The sandbox groups' hook is loading only until its first answer, so they
  // hold the preview until then, and never end it alone: a list of groups drawn
  // before the services answer would grow under the reader (w22/031).
  const showSkeleton =
    sandboxGroupsLoading || (loading && totalResources === 0);
  // A failure is drawn once every list has settled, never over one still
  // being read.
  const showProjectsFailure = !loading && projectsFailure !== undefined;
  const showResourcesFailure = !loading && resourcesFailure !== undefined;
  const showError = showProjectsFailure && showResourcesFailure;
  // The project cards count the resources that were read, so they fall short.
  const showCardsShort =
    showResourcesFailure && !showProjectsFailure && groups.length > 0;
  const showEmpty =
    !loading &&
    !projectsFailure &&
    !resourcesFailure &&
    totalResources === 0 &&
    sandboxGroups.length === 0 &&
    projects.length === 0;
  const { currentWorkspaceId } = useWorkspace();
  const shape = useOverviewShape(currentWorkspaceId);
  useEffect(() => {
    // A failed projects read would record zero project cards.
    if (loading || error || projectsError) return;
    rememberOverviewShape(
      currentWorkspaceId,
      showEmpty
        ? { kind: "empty" }
        : {
            kind: "populated",
            projects: groups.length,
            rows: ungrouped.length,
          },
    );
  }, [
    currentWorkspaceId,
    loading,
    error,
    projectsError,
    showEmpty,
    groups.length,
    ungrouped.length,
  ]);

  return (
    <DashboardLayout>
      <PageFrame
        width="wide"
        header={
          <PageHeader
            title={t("projects.overviewTitle")}
            actions={
              <DropdownMenu>
                <DropdownMenuTrigger asChild>
                  <Button size="sm">
                    <Plus className="size-4" />
                    {t("projects.newButton")}
                  </Button>
                </DropdownMenuTrigger>
                <DropdownMenuContent align="end">
                  <CreateTypeMenuItems />
                  <DropdownMenuSeparator />
                  <DropdownMenuItem onSelect={() => setNewProjectOpen(true)}>
                    <FolderKanban />
                    {t("projects.newProjectButton")}
                  </DropdownMenuItem>
                  <DropdownMenuItem asChild>
                    <Link to="/sandbox-group/new">
                      <Boxes />
                      {t("sandboxGroups.createTitle")}
                    </Link>
                  </DropdownMenuItem>
                </DropdownMenuContent>
              </DropdownMenu>
            }
          />
        }
      >
        {(stale || showCardsShort) && !showError && !showSkeleton ? (
          <RefreshErrorNotice
            message={
              showCardsShort ? t("common.someResourcesUnloaded") : undefined
            }
            // A failed section below has its own Try again, which reads every
            // failed list.
            onRetry={
              showProjectsFailure || showResourcesFailure
                ? undefined
                : retryFailed
            }
          />
        ) : null}
        {showError ? (
          <ListLoadError
            title={t("projects.allUnreadTitle")}
            error={projectsFailure}
            onRetry={retryFailed}
          />
        ) : showSkeleton ? (
          shape.kind === "empty" ? (
            <OverviewEmptySkeleton />
          ) : (
            <OverviewPopulatedSkeleton
              projects={shape.projects}
              rows={shape.rows}
            />
          )
        ) : showEmpty ? (
          <>
            <GettingStartedCard />
            <div className="py-8 text-center">
              <p className="font-medium">{t("projects.emptyTitle")}</p>
              <p className="text-sm text-muted-foreground">
                {t("projects.emptyBody")}
              </p>
              <Button asChild size="sm" className="mt-4">
                <Link to="/web/new">
                  <Plus className="size-4" />
                  {t("projects.emptyCreateService")}
                </Link>
              </Button>
            </div>
          </>
        ) : (
          <>
            <section className="space-y-3">
              <h2 className="text-sm font-semibold">
                {t("projects.projectsHeading")}
              </h2>
              {showProjectsFailure ? (
                <ListLoadError
                  card
                  title={t("projects.projectsUnreadTitle")}
                  error={projectsFailure}
                  onRetry={retryFailed}
                />
              ) : (
                <div className="grid grid-cols-1 gap-4 @xl:grid-cols-2 @4xl:grid-cols-3">
                  {groups.map((g) => (
                    <ProjectCard
                      key={g.id}
                      id={g.id}
                      name={g.name}
                      rows={g.rows}
                    />
                  ))}
                  <NewProjectCard onClick={() => setNewProjectOpen(true)} />
                </div>
              )}
            </section>

            {showResourcesFailure ? (
              <section className="space-y-3">
                <h2 className="text-sm font-semibold">
                  {t("projects.ungroupedHeading")}
                </h2>
                <ListLoadError
                  card
                  title={t("projects.ungroupedUnreadTitle")}
                  error={resourcesFailure}
                  onRetry={retryFailed}
                />
              </section>
            ) : ungrouped.length > 0 ? (
              <UngroupedResources
                rows={ungrouped}
                servicePending={pending}
                onRunServiceAction={run}
              />
            ) : null}
          </>
        )}
      </PageFrame>
      <NewProjectDialog
        open={newProjectOpen}
        onOpenChange={setNewProjectOpen}
        onCreated={(id) => {
          void refetchProjects();
          return navigate({
            to: "/project/$projectId",
            params: { projectId: id },
          });
        }}
      />
    </DashboardLayout>
  );
}

/**
 * The workspace's ungrouped resources (Render's "Ungrouped Services"): row
 * checkboxes and the shared selection toolbar, so they move into any
 * environment, or suspend and resume, in bulk as on Render (w4/m550). Its
 * sandbox groups in no environment move with the same Move (w22/031).
 */
function UngroupedResources({
  rows,
  servicePending,
  onRunServiceAction,
}: {
  rows: ResourceRow[];
  servicePending: PendingLifecycle | null;
  onRunServiceAction: RunServiceAction;
}) {
  const { t } = useTranslations();
  const selection = useResourceSelection(rows);
  return (
    <section className="space-y-3">
      <h2 className="text-sm font-semibold">
        {t("projects.ungroupedHeading")}
      </h2>
      <BulkResourceToolbar selection={selection} />
      <ResourceTable
        rows={rows}
        servicePending={servicePending}
        onRunServiceAction={onRunServiceAction}
        selectedKeys={selection.selected}
        onSelectedKeysChange={selection.setSelected}
      />
    </section>
  );
}
