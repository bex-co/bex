import { useEffect, useMemo } from "react";
import {
  createFileRoute,
  Link,
  redirect,
  useNavigate,
} from "@tanstack/react-router";
import {
  translatedTitleHead,
  titleLoaderFetchPolicy,
} from "@/common/lib/document-head";
import { prefetchInParallel } from "@/common/lib/prefetch";
import {
  ServicesDocument,
  ProjectsDocument,
  DatabasesDocument,
  KeyValuesDocument,
} from "@/graphql/definitions";
import { RESOURCE_POLL_INTERVAL_MS } from "@/common/lib/polling";
import { Boxes, FolderKanban, Plus } from "lucide-react";
import { requireAuth } from "@/common/lib/auth/auth";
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
import {
  Alert,
  AlertDescription,
  AlertTitle,
} from "@/common/components/ui/alert.tsx";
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
import { useGroupedResources } from "@/features/projects/hooks/use-grouped-resources";
import { ResourceTable } from "@/features/projects/components/resource-table";
import { BulkResourceToolbar } from "@/features/projects/components/bulk-resource-toolbar";
import { useResourceSelection } from "@/features/projects/hooks/use-resource-selection";
import { useWorkspaceMoveTargets } from "@/features/projects/hooks/use-workspace-move-targets";
import type { ResourceRow } from "@/features/projects/types";
import { NewProjectDialog } from "@/features/projects/components/new-project-dialog";
import { NewSandboxGroupDialog } from "@/features/sandbox-groups/components/new-sandbox-group-dialog";
import { canonicalEnvironmentLinkId } from "@/features/environments/lib/link-id";
import { ProjectCard } from "@/features/projects/components/project-card";
import { NewProjectCard } from "@/features/projects/components/new-project-card";
import {
  OverviewEmptySkeleton,
  OverviewPageSkeleton,
  OverviewPopulatedSkeleton,
} from "@/common/components/route-skeletons";
import {
  rememberOverviewShape,
  useOverviewShape,
} from "@/features/onboarding/hooks/use-overview-shape";
import { useWorkspace } from "@/features/workspaces/context/hooks";

/** The create dialogs the URL's `?new=` can open on the overview. */
type CreateDialogKind = "project" | "sandbox-group";

/**
 * `?new=database` opened a Postgres create dialog here until Postgres got
 * Render's full create page (`/new/database`); a saved or bookmarked link
 * still lands there.
 */
const LEGACY_DATABASE_CREATE = "database";

export const Route = createFileRoute("/")({
  staticData: { chrome: true },
  component: HomePage,
  pendingComponent: OverviewPageSkeleton,
  // No-arg requireAuth: `next` defaults to the requested href, so a `?new=`
  // create-dialog param Render's New-menu aliases land with (w1/m45) survives
  // the SSR login bounce. The legacy `?new=database` goes to the Postgres
  // create page first, which signs in the same way.
  beforeLoad: (ctx) => {
    if (ctx.search.new === LEGACY_DATABASE_CREATE) {
      throw redirect({ to: "/new/database", replace: true });
    }
    requireAuth()(ctx);
  },
  // Prefetch the overview's four resource queries so `defaultPreload: "intent"`
  // warms them on hover and the page renders from cache on mount instead of a
  // skeleton (w9/m68). Keyed on the persisted workspace (the same `ownerId` the
  // hooks resolve to); a workspace just-switched-not-yet-persisted is a cache
  // miss, not a stale read. `cause` = network-only on entry/preload, cache-first
  // on a retained-match re-run (tab/search-param change) so it doesn't refire.
  loader: ({ context, cause }) => {
    const ownerId = context.workspaceId;
    if (ownerId == null) return;
    const fetchPolicy = titleLoaderFetchPolicy(cause);
    return prefetchInParallel([
      () =>
        context.client.query({
          query: ServicesDocument,
          variables: { ownerId },
          fetchPolicy,
          errorPolicy: "all",
        }),
      () =>
        context.client.query({
          query: ProjectsDocument,
          variables: { ownerId },
          fetchPolicy,
          errorPolicy: "all",
        }),
      () =>
        context.client.query({
          query: DatabasesDocument,
          variables: { ownerId },
          fetchPolicy,
          errorPolicy: "all",
        }),
      () =>
        context.client.query({
          query: KeyValuesDocument,
          variables: { ownerId },
          fetchPolicy,
          errorPolicy: "all",
        }),
    ]);
  },
  // `?new=project|sandbox-group` opens the matching create dialog (w1/m45,
  // w22/m311) — the URL owns the dialog state so Render's New-menu URLs
  // (`/new/project`) can alias onto it; `?new=database` is kept only to
  // redirect (above).
  // Optional key, same rationale as workspace.settings' validateSearch.
  // `environmentId` chooses the New Sandbox Group dialog's environment, as
  // Render's `/project/<id>/environment/<envId>/sandbox-group/new` does
  // (w1/m684); it means nothing to any other dialog.
  validateSearch: (
    search: Record<string, unknown>,
  ): {
    new?: CreateDialogKind | typeof LEGACY_DATABASE_CREATE;
    environmentId?: string;
  } => ({
    new:
      search.new === LEGACY_DATABASE_CREATE ||
      search.new === "project" ||
      search.new === "sandbox-group"
        ? search.new
        : undefined,
    environmentId:
      search.new === "sandbox-group" &&
      typeof search.environmentId === "string" &&
      search.environmentId
        ? canonicalEnvironmentLinkId(search.environmentId)
        : undefined,
  }),
  head: ({ match }) => {
    if (match.search.new === "project") {
      return translatedTitleHead("projects.createTitle", match);
    }
    if (match.search.new === "sandbox-group") {
      return translatedTitleHead("sandboxGroups.createTitle", match);
    }
    return translatedTitleHead("projects.overviewTitle", match);
  },
});

export function HomePage() {
  const { t } = useTranslations();
  const navigate = useNavigate();
  const {
    services,
    loading: servicesLoading,
    error: servicesError,
    refetch: refetchServices,
  } = useServices();
  const {
    databases,
    loading: databasesLoading,
    error: databasesError,
    refetch: refetchDatabases,
    startPolling: startDatabasePolling,
    stopPolling: stopDatabasePolling,
  } = useDatabases();
  const {
    keyValues,
    loading: keyValuesLoading,
    error: keyValuesError,
    refetch: refetchKeyValues,
    startPolling: startKeyValuePolling,
    stopPolling: stopKeyValuePolling,
  } = useKeyValues();
  const {
    projects,
    loading: projectsLoading,
    error: projectsError,
    refetch: refetchProjects,
  } = useProjects();
  const { pending, run } = useServiceLifecycle({ refetch: refetchServices });
  // The URL owns which create dialog is open (`?new=…`), so Render's New-menu
  // aliases land directly in the dialog; `replace` keeps open/close out of the
  // back-button history.
  const { new: newParam, environmentId: newEnvironmentId } = Route.useSearch();
  const routeNavigate = Route.useNavigate();
  const newProjectOpen = newParam === "project";
  const newSandboxGroupOpen = newParam === "sandbox-group";
  function setCreateDialog(kind: CreateDialogKind, open: boolean) {
    void routeNavigate({
      search: open ? { new: kind } : {},
      replace: true,
    });
  }
  const setNewProjectOpen = (open: boolean) => setCreateDialog("project", open);
  const setNewSandboxGroupOpen = (open: boolean) =>
    setCreateDialog("sandbox-group", open);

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

  const { groups, ungrouped } = useGroupedResources({
    projects,
    services,
    databases,
    keyValues,
  });

  const loading =
    servicesLoading || databasesLoading || keyValuesLoading || projectsLoading;
  const error = servicesError || databasesError || keyValuesError;
  const totalResources = services.length + databases.length + keyValues.length;

  // Only treat loading/error as page-level states while there's nothing to show;
  // a transient poll error or background refetch must not blank an existing list.
  const showSkeleton = loading && totalResources === 0;
  const showError = !loading && error && totalResources === 0;
  const showEmpty =
    !loading && !error && totalResources === 0 && projects.length === 0;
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

  function refetchAll() {
    void refetchServices();
    void refetchDatabases();
    void refetchKeyValues();
    void refetchProjects();
  }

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
                  <DropdownMenuItem
                    onSelect={() => setNewSandboxGroupOpen(true)}
                  >
                    <Boxes />
                    {t("sandboxGroups.createTitle")}
                  </DropdownMenuItem>
                </DropdownMenuContent>
              </DropdownMenu>
            }
          />
        }
      >
        {showError ? (
          <Alert variant="destructive">
            <AlertTitle>{t("projects.errorTitle")}</AlertTitle>
            <AlertDescription>{t("projects.errorBody")}</AlertDescription>
          </Alert>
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
            </section>

            {ungrouped.length > 0 && (
              <UngroupedResources
                rows={ungrouped}
                servicePending={pending}
                onRunServiceAction={run}
                onDeleted={refetchAll}
              />
            )}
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
      <NewSandboxGroupDialog
        open={newSandboxGroupOpen}
        onOpenChange={setNewSandboxGroupOpen}
        initialEnvironmentId={newEnvironmentId}
      />
    </DashboardLayout>
  );
}

/**
 * The workspace's ungrouped resources (Render's "Ungrouped Services"): row
 * checkboxes and the shared selection toolbar, so they move into any
 * environment, or suspend and resume, in bulk as on Render (w4/m550).
 */
function UngroupedResources({
  rows,
  servicePending,
  onRunServiceAction,
  onDeleted,
}: {
  rows: ResourceRow[];
  servicePending: PendingLifecycle | null;
  onRunServiceAction: RunServiceAction;
  onDeleted: () => void;
}) {
  const { t } = useTranslations();
  const selection = useResourceSelection(rows);
  const moveTargets = useWorkspaceMoveTargets();
  return (
    <section className="space-y-3">
      <h2 className="text-sm font-semibold">
        {t("projects.ungroupedHeading")}
      </h2>
      <BulkResourceToolbar selection={selection} moveTargets={moveTargets} />
      <ResourceTable
        rows={rows}
        servicePending={servicePending}
        onRunServiceAction={onRunServiceAction}
        onDatabaseDeleted={onDeleted}
        onKeyValueDeleted={onDeleted}
        selectedKeys={selection.selected}
        onSelectedKeysChange={selection.setSelected}
      />
    </section>
  );
}
