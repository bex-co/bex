import { useState } from "react";
import { Link, useRouterState } from "@tanstack/react-router";
import {
  ChartNoAxesCombined,
  ChevronLeft,
  FolderKanban,
  Globe,
  Plus,
  ScrollText,
  Settings,
  type LucideIcon,
} from "lucide-react";
import { useTranslations } from "@/common/hooks/use-translations";
import { ENVIRONMENT_SETTINGS_ROUTE_ID } from "@/features/environments/lib/settings";
import {
  Sidebar,
  SidebarContent,
  SidebarGroup,
  SidebarGroupLabel,
  SidebarGroupContent,
  SidebarHeader,
  SidebarMenu,
  SidebarMenuItem,
  SidebarMenuButton,
} from "@/common/components/ui/sidebar.tsx";
import { Skeleton } from "@/common/components/ui/skeleton";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuTrigger,
} from "@/common/components/ui/dropdown-menu";
import { PermissionTooltip } from "@/features/capabilities/components/permission-tooltip";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import {
  EditViewDialog,
  type EditViewTarget,
} from "@/features/logs/components/edit-view-dialog";
import { ProjectViewLink } from "@/features/logs/components/project-view-link";
import { useOpenView } from "@/features/logs/hooks/use-open-view";
import {
  PROJECT_VIEW_TITLE_KEYS,
  PROJECT_VIEW_TYPES,
} from "@/features/logs/lib/project-log-views";
import { freeViewName } from "@/features/logs/lib/view-filters";
import { useProject } from "@/features/projects/hooks/use-project";
import { useSavedSearches } from "@/features/projects/hooks/use-saved-searches";
import { SavedSearchType } from "@/graphql/definitions";
import {
  PageCrumb,
  type PageCrumbProps,
  type ResourcePage,
} from "./page-crumb";
import { useShownPathname } from "./resource-page-nav";
import { SidebarBrand } from "./sidebar-brand";

export interface ProjectSidebarProps {
  projectId: string;
}

/** Which of a project's page groups a path is in; Overview has the rest, an
 *  environment's pages among them. */
function projectPageGroup(projectId: string, pathname: string) {
  const settingsPath = `/project/${projectId}/settings`;
  return {
    onSettings:
      pathname === settingsPath || pathname.startsWith(`${settingsPath}/`),
    onObservability: pathname.startsWith(
      `/project/${projectId}/observability/`,
    ),
  };
}

/** The view a search opens, on a project's observability pages. */
function openViewId(search: Record<string, unknown>): string | undefined {
  const id = search.savedSearchId;
  return typeof id === "string" ? id : undefined;
}

/**
 * The project's pages, which the sidebar and the top bar's last crumb draw:
 * Overview, a page per view it keeps, and Settings.
 */
function useProjectPages({
  projectId,
  pathname,
  savedSearchId,
}: {
  projectId: string;
  pathname: string;
  savedSearchId: string | undefined;
}) {
  const { t } = useTranslations();
  const { onSettings, onObservability } = projectPageGroup(projectId, pathname);
  const { views, loading: viewsLoading } = useSavedSearches(projectId);
  // A Billing member views no metrics (w9/m621), and neither a Viewer nor a
  // Billing member views logs (w9/145): once capabilities confirm the role,
  // the Observability group lists no view of what it may not read.
  const { denied } = useCapabilities();
  const metricsDenied = denied("can_view_activity");
  const logsDenied = denied("can_view_logs");
  const overview: ResourcePage = {
    key: "overview",
    name: t("common.navProjectOverview"),
    icon: FolderKanban,
    open: !onSettings && !onObservability,
    page: { to: "/project/$projectId", params: { projectId } },
    link: (props) => (
      <Link
        to="/project/$projectId"
        params={{ projectId }}
        // The router would mark it current under every page of the project.
        activeOptions={{ exact: true }}
        {...props}
      />
    ),
  };
  const settings: ResourcePage = {
    key: "settings",
    name: t("common.navSettings"),
    icon: Settings,
    open: onSettings,
    link: (props) => (
      <Link
        to="/project/$projectId/settings"
        params={{ projectId }}
        {...props}
      />
    ),
  };
  return {
    overview,
    views: views
      .filter((view) =>
        view.type === SavedSearchType.Metrics ? !metricsDenied : !logsDenied,
      )
      .map((view): ResourcePage => ({
        key: view.id,
        name: view.name,
        icon: viewTypeIcon(view.type),
        open: onObservability && savedSearchId === view.id,
        link: (props) => (
          <ProjectViewLink projectId={projectId} view={view} {...props} />
        ),
      })),
    viewsLoading,
    /** Every view's, listed or not. */
    viewNames: views.map((view) => view.name),
    settings,
  };
}

/** The top bar's last crumb on a project's pages. */
export function ProjectPageCrumb({ id }: PageCrumbProps) {
  const pathname = useShownPathname();
  const savedSearchId = useRouterState({
    select: (state) => openViewId(state.matches.at(-1)?.search ?? {}),
  });
  const { project, loading } = useProject(id);
  const { overview, views, settings } = useProjectPages({
    projectId: id,
    pathname,
    savedSearchId,
  });
  // None for an id the caller cannot see, as in the sidebar.
  return loading || project ? (
    <PageCrumb pages={[overview, ...views, settings]} />
  ) : null;
}

/**
 * Render parity: a project's own pages (`/project/:id`, `/project/:id/settings`)
 * swap the global workspace nav for a contextual one scoped to that project —
 * a back link one level up, the project name, "Overview", and a "Manage"
 * group holding "Settings". The logo + workspace switcher (`SidebarBrand`)
 * stay pinned at the top exactly as on every other page — only the nav below
 * it is contextual. The back link's destination and label follow Render's
 * own behavior: from the settings sub-page it goes back up to the project's
 * Overview ("Project"); from Overview it goes back up to the workspace
 * Overview ("Dashboard").
 *
 * Between Overview and Manage sits Render's OBSERVABILITY group (w3/m505):
 * one link per view the project keeps (its saved searches of type
 * Application Logs, Request Logs and Service Metrics, w3/m508; Render's
 * reference workspace hid Service Metrics on 2026-11-19 while its docs list it
 * among the default views). Below them Render's **+ New View** opens its TYPE
 * menu (w3/m507): picking a type opens the Edit view modal with that type's
 * name, and the view is created on Done, then opened.
 */
export function ProjectSidebar({ projectId }: ProjectSidebarProps) {
  const pathname = useRouterState({ select: (s) => s.location.pathname });
  const { t } = useTranslations();
  const { project, loading } = useProject(projectId);
  // An id the caller can't see gets no nav — the route renders its not-found
  // or access-denied state, and a sidebar of dead links would contradict it
  // (w3/172, matching DatabaseSidebar / ServiceSidebar). While the read loads,
  // keep the nav and draw a skeleton title matching ResourceSidebar so a live
  // project never flashes empty or its raw prj- id.
  const showNav = loading || project !== null;
  const projectName = project?.name ?? (loading ? null : projectId);
  const { onSettings, onObservability } = projectPageGroup(projectId, pathname);
  // An environment's settings page goes back up to its environment, as
  // Render's does, with Overview still the open entry (w1/m683).
  const settingsEnvironmentId = useRouterState({
    select: (s) => {
      const match = s.matches.find(
        (candidate) => candidate.routeId === ENVIRONMENT_SETTINGS_ROUTE_ID,
      );
      const params = match?.params as { environmentId?: string } | undefined;
      return params?.environmentId;
    },
  });

  return (
    <Sidebar collapsible="icon">
      <SidebarHeader>
        <SidebarBrand />
      </SidebarHeader>
      <SidebarContent>
        <div className="flex flex-col gap-2 px-2 pt-2 pb-1 group-data-[collapsible=icon]:hidden">
          {showNav && settingsEnvironmentId ? (
            <Link
              to="/project/$projectId/environment/$environmentId"
              params={{ projectId, environmentId: settingsEnvironmentId }}
              className="relative flex items-center gap-1 text-xs font-medium text-muted-foreground after:absolute after:inset-x-0 after:-inset-y-1 after:content-[''] hover:text-foreground"
            >
              <ChevronLeft className="size-3.5" />
              {t("common.navBackToEnvironment")}
            </Link>
          ) : showNav && (onSettings || onObservability) ? (
            <Link
              to="/project/$projectId"
              params={{ projectId }}
              className="relative flex items-center gap-1 text-xs font-medium text-muted-foreground after:absolute after:inset-x-0 after:-inset-y-1 after:content-[''] hover:text-foreground"
            >
              <ChevronLeft className="size-3.5" />
              {t("common.navBackToProject")}
            </Link>
          ) : (
            <Link
              to="/"
              className="relative flex items-center gap-1 text-xs font-medium text-muted-foreground after:absolute after:inset-x-0 after:-inset-y-1 after:content-[''] hover:text-foreground"
            >
              <ChevronLeft className="size-3.5" />
              {t("common.navBackToDashboard")}
            </Link>
          )}
          {projectName !== null ? (
            <p className="truncate text-sm font-semibold">{projectName}</p>
          ) : (
            <div
              aria-hidden="true"
              data-skeleton-region="resource-sidebar-title"
              className="flex h-5 items-center"
            >
              <Skeleton className="h-4 w-32 max-w-full" />
            </div>
          )}
        </div>
        {showNav ? (
          <ProjectSidebarNav projectId={projectId} pathname={pathname} />
        ) : null}
      </SidebarContent>
    </Sidebar>
  );
}

function ProjectSidebarNav({
  projectId,
  pathname,
}: {
  projectId: string;
  pathname: string;
}) {
  const { t } = useTranslations();
  const savedSearchId = useRouterState({
    select: (state) => openViewId(state.location.search),
  });
  const { overview, views, viewsLoading, viewNames, settings } =
    useProjectPages({ projectId, pathname, savedSearchId });

  return (
    <>
      <SidebarGroup>
        <SidebarGroupContent>
          <SidebarMenu>
            <ProjectPageItem page={overview} />
          </SidebarMenu>
        </SidebarGroupContent>
      </SidebarGroup>
      <SidebarGroup>
        <SidebarGroupLabel>
          {t("common.navObservabilityGroup")}
        </SidebarGroupLabel>
        <SidebarGroupContent>
          <SidebarMenu>
            {viewsLoading
              ? // Render's three default views, reserved while the list
                // loads (fixed widths: the menu skeleton's random one
                // differs between the server and the client).
                ["w-28", "w-24", "w-26"].map((width) => (
                  <SidebarMenuItem key={width}>
                    <div
                      data-sidebar="menu-skeleton"
                      className="flex h-8 items-center gap-2 rounded-md px-2"
                    >
                      <Skeleton className="size-4 rounded-md" />
                      <Skeleton className={`h-4 ${width}`} />
                    </div>
                  </SidebarMenuItem>
                ))
              : views.map((view) => (
                  <ProjectPageItem key={view.key} page={view} />
                ))}
            <NewViewItem projectId={projectId} takenNames={viewNames} />
          </SidebarMenu>
        </SidebarGroupContent>
      </SidebarGroup>
      <SidebarGroup>
        <SidebarGroupLabel>{t("common.navManageGroup")}</SidebarGroupLabel>
        <SidebarGroupContent>
          <SidebarMenu>
            <ProjectPageItem page={settings} />
          </SidebarMenu>
        </SidebarGroupContent>
      </SidebarGroup>
    </>
  );
}

function ProjectPageItem({ page }: { page: ResourcePage }) {
  return (
    <SidebarMenuItem>
      <SidebarMenuButton asChild isActive={page.open} tooltip={page.name}>
        {page.link({
          "aria-current": page.open ? "page" : undefined,
          children: (
            <>
              <page.icon />
              <span>{page.name}</span>
            </>
          ),
        })}
      </SidebarMenuButton>
    </SidebarMenuItem>
  );
}

/**
 * Render's **+ New View** and its TYPE menu (w3/m507). A member who may not
 * edit the project sees it disabled with the reason, as every role-gated
 * control does; bex-api refuses the create too.
 */
function NewViewItem({
  projectId,
  takenNames,
}: {
  projectId: string;
  takenNames: string[];
}) {
  const { t } = useTranslations();
  const capabilities = useCapabilities();
  const openView = useOpenView(projectId);
  const [target, setTarget] = useState<EditViewTarget | null>(null);
  const reasonKey = capabilities.reasonKey("can_create");

  if (!capabilities.canCreate) {
    return (
      <SidebarMenuItem>
        <PermissionTooltip
          reason={reasonKey ? t(reasonKey) : undefined}
          triggerAsChild
        >
          <SidebarMenuButton
            aria-disabled="true"
            className="text-muted-foreground aria-disabled:cursor-not-allowed"
          >
            <Plus />
            <span>{t("logs.newView")}</span>
          </SidebarMenuButton>
        </PermissionTooltip>
      </SidebarMenuItem>
    );
  }
  return (
    <SidebarMenuItem>
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <SidebarMenuButton
            tooltip={t("logs.newView")}
            className="text-muted-foreground"
          >
            <Plus />
            <span>{t("logs.newView")}</span>
          </SidebarMenuButton>
        </DropdownMenuTrigger>
        <DropdownMenuContent side="right" align="start" className="w-48">
          <DropdownMenuLabel className="text-xs tracking-wider text-muted-foreground uppercase">
            {t("logs.newViewTypeHeading")}
          </DropdownMenuLabel>
          {PROJECT_VIEW_TYPES.map((type) => {
            const Icon = viewTypeIcon(type);
            return (
              <DropdownMenuItem
                key={type}
                onSelect={() =>
                  setTarget({
                    kind: "create",
                    type,
                    name: freeViewName(
                      t(PROJECT_VIEW_TITLE_KEYS[type]),
                      takenNames,
                    ),
                  })
                }
              >
                <Icon />
                {t(PROJECT_VIEW_TITLE_KEYS[type])}
              </DropdownMenuItem>
            );
          })}
        </DropdownMenuContent>
      </DropdownMenu>
      <EditViewDialog
        projectId={projectId}
        target={target}
        onOpenChange={(open) => {
          if (!open) setTarget(null);
        }}
        onSaved={(view) => void openView(view)}
      />
    </SidebarMenuItem>
  );
}

function viewTypeIcon(type: SavedSearchType): LucideIcon {
  switch (type) {
    case SavedSearchType.RequestLogs:
      return Globe;
    case SavedSearchType.Metrics:
      return ChartNoAxesCombined;
    default:
      return ScrollText;
  }
}
