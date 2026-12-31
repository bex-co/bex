import { Suspense, useState, type ReactNode } from "react";
import { Link, useParams, useRouterState } from "@tanstack/react-router";
import {
  Activity,
  Bell,
  Bot,
  Box,
  CalendarClock,
  Network,
  Boxes,
  Building2,
  Check,
  ChevronDown,
  CreditCard,
  Database,
  FolderKanban,
  Globe2,
  KeyRound,
  Layers,
  List,
  LockKeyhole,
  Package,
  Plus,
  Rocket,
  Settings,
  Shield,
  UserRound,
  Webhook,
  type LucideIcon,
} from "lucide-react";
import { shownName } from "@/common/lib/utils/shown-name";
import { Button } from "@/common/components/ui/button";
import { cn } from "@/common/lib/utils/utils";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/common/components/ui/dropdown-menu";
import { useTranslations } from "@/common/hooks/use-translations";
import { createPreloadable } from "@/common/lib/preloadable";
import type { en } from "@/i18n";
import { useEnvironments } from "@/features/environments/hooks/use-environments";
import { ENVIRONMENT_SETTINGS_ROUTE_ID } from "@/features/environments/lib/settings";
import { useProjects } from "@/features/projects/hooks/use-projects";
import { useProject } from "@/features/projects/hooks/use-project";
import { useServer } from "@/features/services/hooks/use-server";
import {
  useCachedServiceName,
  useCachedServiceType,
} from "@/features/services/hooks/use-cached-service-type";
import {
  SERVICE_TYPE_ICON,
  deriveServiceType,
} from "@/features/services/lib/service-type";
import { useDatabase } from "@/features/databases/hooks/use-database";
import { useKeyValue } from "@/features/keyvalue/hooks/use-key-value";
import { useEnvGroup } from "@/features/env-groups/hooks/use-env-groups";
import { useBuildSource } from "@/features/build-sources/hooks/use-build-source";
import { useBlueprint } from "@/features/blueprints/hooks/use-blueprint";
import { useBlueprints } from "@/features/blueprints/hooks/use-blueprints";
import { useCachedBlueprints } from "@/features/blueprints/hooks/use-cached-blueprints";
import {
  useCachedSandboxGroup,
  useSandboxGroup,
} from "@/features/sandbox-groups/hooks/use-sandbox-groups";
import { useWebhook } from "@/features/webhooks/hooks/use-webhook";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { useRecentDeployIds } from "@/features/deploys/hooks/use-recent-deploy-ids";
import type { ServiceBase } from "@/features/services/lib/service-base";
import { canonicalBlueprintLinkId } from "@/features/blueprints/lib/link-id";
import {
  CREATE_TYPE_ITEMS,
  currentCreateType,
  type CreateTypeItem,
} from "@/common/components/dashboard-layout/create-type-items";
import { useEnvGroupScopeIndex } from "@/features/env-groups/hooks/use-env-group-scope-index";
import { Skeleton } from "@/common/components/ui/skeleton";
import {
  splitEnvironmentPath,
  type EnvironmentScope,
} from "@/features/environments/lib/environment-path";
import { isEnvironmentCreatePath } from "@/features/environments/lib/environment-create-paths";
import { inEnvironment } from "@/features/environments/lib/link-id";
import { environmentCreateLink } from "@/features/environments/lib/environment-create-links";
import { workspaceAliasLandingPath } from "@/common/lib/render-alias";
import { PAGE_CRUMBS, type PageCrumbKind } from "./contextual-rails";
import { isCatchAllRouteMatch } from "./nav-active";
import {
  BreadcrumbSeparator,
  CrumbMenu,
  CrumbName,
  SwitcherErrorItem,
  SwitcherLoadingItem,
  SwitcherRow,
} from "./switcher-items";
import type { SwitcherResource } from "./switcher-rows";

type DashboardParams = {
  agentSessionId?: string;
  serviceId?: string;
  deployId?: string;
  projectId?: string;
  environmentId?: string;
  databaseId?: string;
  keyValueId?: string;
  groupId?: string;
  buildSourceId?: string;
  blueprintId?: string;
  sandboxGroupId?: string;
  webhookId?: string;
};

/**
 * How the crumbs give way when the trail does not fit, as on Render: from the
 * left, each down to its icon and arrow before the next gives up a pixel,
 * which is what the distance between the factors does. `CrumbMenu` has the
 * open page's, and the last crumb's.
 */
const FIRST_CRUMB = "shrink-[1e20]";
const SECOND_CRUMB = "shrink-[1e15]";
const RESOURCE_CRUMB = "shrink-[1e10]";

const TRAIL_CLASS =
  "flex min-w-0 flex-1 items-center self-stretch overflow-x-auto overflow-y-hidden px-3 scrollbar-none sm:px-4";

/**
 * The trail of a page under something: a resource, a section or a create
 * menu. Below `lg` the bar has no room for it, so it takes a row of its own
 * under the bar, as Render's does on a small screen (w3-routine/346). That is
 * CSS alone, so the server draws the row and no page moves once it loads.
 */
function Trail({ children }: { children: ReactNode }) {
  const { t } = useTranslations();
  return (
    <nav
      aria-label={t("common.topbarBreadcrumbs")}
      className={cn(
        TRAIL_CLASS,
        "gap-0.5 max-lg:order-last max-lg:h-12 max-lg:w-full max-lg:flex-none max-lg:border-t",
        // The crumbs' touch targets are as tall as the row.
        "max-lg:*:relative max-lg:*:after:absolute max-lg:*:after:inset-x-0 max-lg:*:after:-inset-y-2 max-lg:*:after:content-['']",
      )}
    >
      {children}
    </nav>
  );
}

/** The crumb of the open page of a resource, and the menu of its pages. */
function OpenPage({ kind, id }: { kind: PageCrumbKind; id: string }) {
  const Crumb = PAGE_CRUMBS[kind].Component;
  return (
    <Suspense fallback={null}>
      <Crumb id={id} />
    </Suspense>
  );
}

/** Contextual hierarchy shown on the left of every dashboard topbar. */
export function DashboardBreadcrumbs() {
  // The location the page on screen rendered, not one still navigating: the
  // trail changes together with the body, never ahead of it.
  const pathname = useRouterState({
    select: (state) => (state.resolvedLocation ?? state.location).pathname,
  });
  const params = useParams({ strict: false }) as DashboardParams;
  const onEnvironmentSettings = useRouterState({
    select: (state) =>
      state.matches.some(
        (match) => match.routeId === ENVIRONMENT_SETTINGS_ROUTE_ID,
      ),
  });
  const onCatchAll = useRouterState({
    select: (state) => isCatchAllRouteMatch(state.matches),
  });
  if (onCatchAll) {
    // routes/$.tsx renders HomePage (Overview) while keeping the URL intact
    // (w3/146); normalize to "/" so unrouted subpaths under section prefixes
    // show the Projects breadcrumb instead of a false section label
    // (w3-routine/218).
    return <PageBreadcrumb pathname="/" params={{}} />;
  }
  const createType = currentCreateType(pathname);
  if (createType) {
    return (
      <CreateTypeBreadcrumbs
        current={createType}
        scope={splitEnvironmentPath(pathname).scope}
      />
    );
  }
  if (params.serviceId) {
    return (
      <ServiceBreadcrumbs
        serviceId={params.serviceId}
        deployId={params.deployId}
      />
    );
  }
  if (params.projectId) {
    // An environment's settings page adds the environment, as Render's
    // Project › Environment trail does (w1/m683), and so do its create pages,
    // New Environment Group naming itself after it (w1/m684); the project
    // page at an environment's URL keeps the project alone, as Render's does.
    const onEnvironmentCreate = isEnvironmentCreatePath(pathname);
    const environmentId =
      onEnvironmentSettings || onEnvironmentCreate
        ? params.environmentId
        : undefined;
    return (
      <ProjectBreadcrumbs
        projectId={params.projectId}
        environmentId={environmentId}
        creating={onEnvironmentCreate}
        leafKey={
          onEnvironmentCreate &&
          splitEnvironmentPath(pathname).path === "/new/env-group"
            ? "envGroups.newButton"
            : onEnvironmentCreate &&
                splitEnvironmentPath(pathname).path === "/sandbox-group/new"
              ? "sandboxGroups.createTitle"
              : undefined
        }
      />
    );
  }
  if (params.databaseId) {
    return <DatabaseBreadcrumbs id={params.databaseId} />;
  }
  if (params.keyValueId) {
    return <KeyValueBreadcrumbs id={params.keyValueId} />;
  }
  if (params.groupId) {
    return <EnvGroupBreadcrumbs id={params.groupId} />;
  }
  if (params.buildSourceId) {
    return <BuildSourceBreadcrumbs id={params.buildSourceId} />;
  }
  if (params.blueprintId) {
    return <BlueprintBreadcrumbs id={params.blueprintId} />;
  }
  if (params.sandboxGroupId) {
    return <SandboxGroupBreadcrumbs id={params.sandboxGroupId} />;
  }
  if (params.webhookId) {
    return <WebhookBreadcrumbs id={params.webhookId} />;
  }
  return <PageBreadcrumb pathname={pathname} params={params} />;
}

/**
 * Whether a crumb's switcher is wanted: its list is read once the crumb is
 * hovered, focused or opened, so the page's load makes no request for it
 * (w1/165, w36/m1149). Keyed by the crumb's resource, so a crumb that stays
 * mounted for another one waits for that one's own intent.
 */
function useSwitcherIntent(key: string) {
  const [wantedFor, setWantedFor] = useState<string | null>(null);
  const want = () => setWantedFor(key);
  return {
    wanted: wantedFor === key,
    want,
    triggerProps: { onPointerEnter: want, onFocus: want },
  };
}

const switcherRows = createPreloadable(() => import("./switcher-rows"));
type SwitcherRows = NonNullable<ReturnType<typeof switcherRows.read>>;

/** Opening the menu asks again, and reports. */
function prefetchSwitcherRows() {
  switcherRows.preload().catch(() => {});
}

/**
 * A crumb that opens a menu of what the customer can switch to (w3-routine/337,
 * w3-routine/342). The rows and the lists they read are a chunk of their own,
 * fetched once the crumb is hovered or focused; the lists are read as the menu
 * opens, so the page's load makes no request for them.
 */
function SwitcherMenu({
  title,
  name,
  icon,
  rows,
  children,
}: {
  /** The menu's heading. */
  title: string;
  name: string;
  /** Null for a crumb without one, `undefined` while its type is unknown. */
  icon: LucideIcon | null | undefined;
  /** Null while what they depend on is unread. */
  rows: ((chunk: SwitcherRows) => ReactNode) | null;
  /** What follows the rows. */
  children?: ReactNode;
}) {
  const [chunk, setChunk] = useState<SwitcherRows | null>(switcherRows.read);
  const [failed, setFailed] = useState(false);

  function loadRows() {
    setFailed(false);
    switcherRows.preload().then(setChunk, () => setFailed(true));
  }

  return (
    <CrumbMenu
      title={title}
      name={name}
      icon={icon}
      className={RESOURCE_CRUMB}
      onOpenChange={(open) => {
        if (open) loadRows();
      }}
      triggerProps={{
        onPointerEnter: prefetchSwitcherRows,
        onFocus: prefetchSwitcherRows,
      }}
    >
      {failed ? (
        <SwitcherErrorItem />
      ) : chunk && rows ? (
        rows(chunk)
      ) : (
        <SwitcherLoadingItem />
      )}
      {children}
    </CrumbMenu>
  );
}

/** A service's, Postgres's or Key Value's crumb, Render's "Switch Service"
 *  menu: what shares its environment. */
function ResourceMenu({
  id,
  name,
  icon,
  current,
  placement,
}: {
  id: string;
  name: string;
  icon: LucideIcon | null | undefined;
  current: SwitcherResource;
  placement: Placement;
}) {
  const { t } = useTranslations();
  return (
    <SwitcherMenu
      title={t("common.topbarSwitchService")}
      name={name}
      icon={icon}
      rows={
        placement
          ? ({ ResourceRows }) => (
              <ResourceRows
                currentId={id}
                name={name}
                current={current}
                environmentId={placement.environmentId}
              />
            )
          : null
      }
    >
      <DropdownMenuSeparator />
      <DropdownMenuItem asChild>
        <Link to="/">
          <FolderKanban aria-hidden="true" />
          {t("common.topbarAllResources")}
        </Link>
      </DropdownMenuItem>
    </SwitcherMenu>
  );
}

function ServiceBreadcrumbs({
  serviceId,
  deployId,
}: {
  serviceId: string;
  /** A deploy's page or its Confirm Rollback page adds the deploy (w1/165). */
  deployId?: string;
}) {
  const { t } = useTranslations();
  const { service, loading } = useServer(serviceId, { poll: false });
  // While the read loads, the cached name the sidebar and the header's frame
  // show, not the id (w3/119), and the cached type's icon.
  const pending = loading && service === null;
  const cachedName = useCachedServiceName(serviceId);
  const cachedType = useCachedServiceType(serviceId);
  const name = shownName(
    service?.name ?? (pending ? cachedName : null),
    serviceId,
  );
  const type = service?.type ?? (pending ? cachedType : "");
  const placement = placementOf(service, loading);
  const { projectId, environmentId, projects, environments } =
    usePlacementLists(placement);

  return (
    <Trail>
      {placement === undefined ? (
        <PendingCrumb />
      ) : projectId ? (
        <ProjectMenu currentId={projectId} projects={projects} />
      ) : (
        <BreadcrumbLink
          to="/"
          icon={FolderKanban}
          label={t("common.navProjects")}
        />
      )}
      <BreadcrumbSeparator />
      {projectId && environmentId ? (
        <>
          <EnvironmentMenu
            projectId={projectId}
            currentId={environmentId}
            environments={environments}
          />
          <BreadcrumbSeparator />
        </>
      ) : null}
      <ResourceMenu
        id={service?.id ?? serviceId}
        name={name}
        icon={
          type === null ? undefined : SERVICE_TYPE_ICON[deriveServiceType(type)]
        }
        current={{ service }}
        placement={placement}
      />
      <OpenPage kind="service" id={serviceId} />
      {deployId ? (
        <>
          <BreadcrumbSeparator />
          <DeployMenu serviceId={serviceId} deployId={deployId} />
        </>
      ) : null}
    </Trail>
  );
}

/**
 * A deploy's crumb, Render's "Switch Deploy" menu (w1/165): the service's
 * recent deploys, the open one checked, each entry opening its deploy page,
 * and All deploys at the foot. The crumb itself is drawn from the URL alone,
 * so the route's loading frame and its ready page carry the same trail. The
 * list is the Deploys list's own first page (`useRecentDeployIds`), read once
 * the crumb is hovered, focused or opened: the page's load makes no request
 * for it.
 */
function DeployMenu({
  serviceId,
  deployId,
}: {
  serviceId: string;
  deployId: string;
}) {
  const { t } = useTranslations();
  // The route tree the page renders under, from the same matches the params
  // come from: a static site's deploys live under /static.
  const base: ServiceBase = useRouterState({
    select: (state) =>
      state.matches.some((match) =>
        match.routeId.startsWith("/static/$serviceId"),
      )
        ? "/static"
        : "/services",
  });
  // A Billing member views no deploys (w9/m621): bex-api would only refuse
  // the read, so the menu offers the list page alone.
  const activityDenied = useCapabilities().denied("can_view_activity");
  const switcher = useSwitcherIntent(serviceId);
  const { deployIds, loading, error, retry } = useRecentDeployIds(serviceId, {
    skip: !switcher.wanted || activityDenied,
  });

  return (
    <CrumbMenu
      title={t("common.topbarSwitchDeploy")}
      name={deployId}
      label={t("common.topbarDeploySwitcher", { id: deployId })}
      icon={Rocket}
      onOpenChange={(open) => {
        if (!open) return;
        switcher.want();
        if (error) retry();
      }}
      triggerProps={switcher.triggerProps}
    >
      {loading ? (
        <SwitcherLoadingItem />
      ) : error ? (
        <DropdownMenuItem disabled>
          {t("common.topbarDeploysLoadError")}
        </DropdownMenuItem>
      ) : (
        deployIds.map((id) => (
          <SwitcherRow
            key={id}
            icon={Rocket}
            name={id}
            selected={id === deployId}
            link={(props) => (
              <Link
                to={`${base}/$serviceId/deploys/$deployId`}
                params={{ serviceId, deployId: id }}
                {...props}
              />
            )}
          />
        ))
      )}
      <DropdownMenuSeparator />
      <DropdownMenuItem asChild>
        <Link
          to={`${base}/$serviceId/deploys`}
          params={{ serviceId }}
          // Not the current page: the router would mark the list current
          // under every deploy's path.
          activeOptions={{ exact: true }}
        >
          <List aria-hidden="true" />
          {t("common.topbarAllDeploys")}
        </Link>
      </DropdownMenuItem>
    </CrumbMenu>
  );
}

/**
 * A create page's trail, Render's "New Web Service ▾": the page's own heading
 * is the menu that switches to another resource type ("Choose a service
 * type", live capture 2026-11-21). A switch between service types keeps the
 * page mounted (one layout route) and the form's draft: it replaces the
 * history entry and keeps the Project/Environment context.
 */
function CreateTypeBreadcrumbs({
  current,
  scope,
}: {
  current: CreateTypeItem;
  /** The environment an environment's create URL names (w1/m684): the trail
   *  starts at its project and environment, and a switch stays in it. */
  scope: EnvironmentScope | null;
}) {
  const { t } = useTranslations();
  const CurrentIcon = current.icon;
  return (
    <Trail>
      {scope ? (
        <ProjectTrail
          projectId={scope.projectId}
          environmentId={scope.environmentId}
        />
      ) : (
        <BreadcrumbLink
          to="/"
          icon={FolderKanban}
          label={t("common.navProjects")}
        />
      )}
      <BreadcrumbSeparator />
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <Button
            variant="ghost"
            size="sm"
            className="min-w-0 max-w-64 shrink gap-1.5 px-2 font-medium"
            aria-label={t("common.createTypeSwitcher", {
              type: t(current.titleKey),
            })}
          >
            <CurrentIcon className="shrink-0" />
            <span className="truncate">{t(current.titleKey)}</span>
            <ChevronDown className="shrink-0" />
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="start" className="w-60">
          {CREATE_TYPE_ITEMS.map((item) => {
            const { icon: Icon } = item;
            const selected = item.id === current.id;
            const keepDraft = item.service && current.service;
            const content = (
              <>
                <Icon />
                {t(item.labelKey)}
                {selected ? (
                  <Check aria-hidden className="ml-auto text-primary" />
                ) : null}
              </>
            );
            const linkProps = {
              replace: keepDraft,
              "aria-current": selected ? ("page" as const) : undefined,
              className: cn("min-h-9", selected && "font-medium"),
            };
            return (
              <DropdownMenuItem key={item.id} asChild>
                {scope ? (
                  <Link
                    {...environmentCreateLink(item.id, scope)}
                    {...linkProps}
                  >
                    {content}
                  </Link>
                ) : (
                  <Link
                    to={item.to}
                    search={(prev: {
                      projectId?: string;
                      environmentId?: string;
                    }) =>
                      keepDraft
                        ? {
                            projectId: prev.projectId,
                            environmentId: prev.environmentId,
                          }
                        : {}
                    }
                    {...linkProps}
                  >
                    {content}
                  </Link>
                )}
              </DropdownMenuItem>
            );
          })}
        </DropdownMenuContent>
      </DropdownMenu>
    </Trail>
  );
}

// A datastore's name comes from the page's own detail hook, with polling off:
// the page polls that query and this leaf follows the cache, instead of a
// second timer drifting beside it (as ServiceBreadcrumbs does with useServer).
function DatabaseBreadcrumbs({ id }: { id: string }) {
  const { t } = useTranslations();
  const { database, loading } = useDatabase(id, { poll: false });
  return (
    <DatastoreBreadcrumbs
      id={database?.id ?? id}
      name={shownName(database?.name, id)}
      current={{ database }}
      placement={placementOf(database, loading)}
      icon={Database}
      typeLabel={t("databases.resourceType")}
    >
      <OpenPage kind="database" id={id} />
    </DatastoreBreadcrumbs>
  );
}

function KeyValueBreadcrumbs({ id }: { id: string }) {
  const { t } = useTranslations();
  const { keyValue, loading } = useKeyValue(id, { poll: false });
  return (
    <DatastoreBreadcrumbs
      id={keyValue?.id ?? id}
      name={shownName(keyValue?.name, id)}
      current={{ keyValue }}
      placement={placementOf(keyValue, loading)}
      icon={KeyRound}
      typeLabel={t("keyvalue.resourceType")}
    >
      <OpenPage kind="keyValue" id={id} />
    </DatastoreBreadcrumbs>
  );
}

/**
 * Where a service, Postgres or Key Value sits, as its own detail read says:
 * `undefined` while that read is pending, null ids for a resource in no
 * project. The `Projects` and `Environments` lists only name these ids and
 * offer the switchers: a list read before the resource was created does not
 * hold it, and the trail must not wait for one to refresh (w3-routine/234).
 */
type Placement =
  { projectId: string | null; environmentId: string | null } | undefined;

function placementOf(
  resource: { projectId?: string | null; environmentId?: string | null } | null,
  loading: boolean,
): Placement {
  if (resource) {
    return {
      projectId: resource.projectId ?? null,
      environmentId: resource.environmentId ?? null,
    };
  }
  // A read that settled with nothing (a deleted id) places it nowhere.
  return loading ? undefined : { projectId: null, environmentId: null };
}

/**
 * The placement's ids, and the lists that name them and fill the switchers.
 * A resource known to sit in no project reads no projects: no crumb names
 * one. While its own read is pending the list is read beside it, so a
 * project's name is not held behind that read.
 */
function usePlacementLists(placement: Placement) {
  const projectId = placement?.projectId ?? null;
  const environmentId = projectId ? (placement?.environmentId ?? null) : null;
  const { projects } = useProjects({
    poll: false,
    enabled: placement === undefined || projectId !== null,
  });
  const { environments } = useEnvironments(environmentId ? projectId : null, {
    poll: false,
  });
  return { projectId, environmentId, projects, environments };
}

/** The crumb that will name a resource's project once its read settles. */
function PendingCrumb() {
  return (
    <span className="flex items-center px-2">
      <CrumbName name={undefined} />
    </span>
  );
}

/**
 * Project › Environment › name for a Postgres or Key Value page, the same
 * trail (and switchers) a service gets. A store in no project keeps its type
 * crumb, but the leaf is its name either way, not the raw id (w4/144).
 */
function DatastoreBreadcrumbs({
  id,
  name,
  current,
  placement,
  icon: Icon,
  typeLabel,
  children,
}: {
  id: string;
  name: string;
  current: SwitcherResource;
  placement: Placement;
  icon: LucideIcon;
  typeLabel: string;
  /** The open page's crumb. */
  children: ReactNode;
}) {
  const { projectId, environmentId, projects, environments } =
    usePlacementLists(placement);
  const ungrouped = placement !== undefined && !projectId;

  return (
    <Trail>
      {placement === undefined ? (
        <PendingCrumb />
      ) : projectId ? (
        <ProjectMenu currentId={projectId} projects={projects} />
      ) : (
        <span
          className={cn(
            "flex min-w-8 items-center gap-1.5 px-2 text-sm font-medium",
            FIRST_CRUMB,
          )}
        >
          <Icon className="size-4 shrink-0 text-muted-foreground" />
          <CrumbName name={typeLabel} />
        </span>
      )}
      <BreadcrumbSeparator />
      {projectId && environmentId ? (
        <>
          <EnvironmentMenu
            projectId={projectId}
            currentId={environmentId}
            environments={environments}
          />
          <BreadcrumbSeparator />
        </>
      ) : null}
      <ResourceMenu
        id={id}
        name={name}
        // The type's crumb before it has the icon.
        icon={ungrouped ? null : Icon}
        current={current}
        placement={placement}
      />
      {children}
    </Trail>
  );
}

/** Where an environment group or sandbox group sits, and what its project and
 *  environment crumbs list; null for one in no environment, and until the
 *  authorized environment index has it. */
function useGroupPlacement(environmentId: string | null | undefined) {
  const { byId, projects, environments } = useEnvGroupScopeIndex();
  const environment = environmentId ? byId.get(environmentId) : undefined;
  const project =
    environment && projects.find((item) => item.id === environment.projectId);
  return environment && project
    ? {
        project,
        projects,
        environment,
        environments: environments.filter(
          (item) => item.projectId === project.id,
        ),
      }
    : null;
}

/** The project and environment crumbs before a group's own. */
function GroupPlacementCrumbs({
  project,
  projects,
  environment,
  environments,
}: NonNullable<ReturnType<typeof useGroupPlacement>>) {
  return (
    <>
      <ProjectMenu currentId={project.id} projects={projects} />
      <BreadcrumbSeparator />
      <EnvironmentMenu
        projectId={project.id}
        currentId={environment.id}
        environments={environments}
      />
      <BreadcrumbSeparator />
    </>
  );
}

/**
 * Project › Environment › name for an environment-scoped group, with the same
 * switchers a service gets; Environment Groups › name for a workspace group
 * (w4/212: the leaf was the raw evg- id, hidden on mobile, with no project).
 * The name opens the groups beside it (w3-routine/342).
 * The project comes only from the authorized environment index: while that is
 * unresolved no project is painted, and the leaf waits on the group's own
 * name rather than showing its id.
 */
function EnvGroupBreadcrumbs({ id }: { id: string }) {
  const { t } = useTranslations();
  const { group } = useEnvGroup(id, { poll: false });
  const placement = useGroupPlacement(group?.environmentId);

  return (
    <Trail>
      {placement ? (
        <GroupPlacementCrumbs {...placement} />
      ) : (
        <>
          <BreadcrumbLink
            to="/env-groups"
            icon={Boxes}
            label={t("common.navEnvGroups")}
          />
          <BreadcrumbSeparator />
        </>
      )}
      {group ? (
        <SwitcherMenu
          title={t("common.topbarSwitchEnvGroup")}
          name={group.name}
          // The Environment Groups crumb before it has the icon.
          icon={placement ? Layers : null}
          rows={({ EnvGroupRows }) => <EnvGroupRows current={group} />}
        />
      ) : (
        <span className="flex min-w-0 items-center gap-1.5 px-2 text-sm font-medium">
          <Skeleton className="h-4 w-24" />
        </span>
      )}
    </Trail>
  );
}

function BuildSourceBreadcrumbs({ id }: { id: string }) {
  const { t } = useTranslations();
  // The Build Source's layout loader reads it on every entry.
  const { buildSource } = useBuildSource(id, { primed: true });
  return (
    <Trail>
      <BreadcrumbLink
        to="/build-sources"
        icon={Package}
        label={t("common.navBuildSources")}
      />
      <BreadcrumbSeparator />
      <span
        className={cn(
          "max-w-48 min-w-12 truncate px-2 text-sm font-medium",
          RESOURCE_CRUMB,
        )}
      >
        {buildSource?.name ?? id}
      </span>
      <OpenPage kind="buildSource" id={id} />
    </Trail>
  );
}

/**
 * Blueprints › name ▾ on a Blueprint's pages, as Render's breadcrumb reads
 * (w3/m677, w3/135): the name opens a menu of the workspace's Blueprints
 * (read from `useBlueprints`, cache-first and with no second poll), the open
 * one checked and each entry opening its Resources page. The list is read
 * once the crumb is hovered, focused or opened (w36/m1149); until then the
 * crumb names itself from what the cache already holds of it.
 */
function BlueprintBreadcrumbs({ id }: { id: string }) {
  const { t } = useTranslations();
  const requestedId = canonicalBlueprintLinkId(id);
  const { blueprint, loading } = useBlueprint(requestedId, {
    poll: false,
  });
  const switcher = useSwitcherIntent(requestedId);
  // The list's read, once wanted, lands in the cache the crumb reads.
  useBlueprints({ poll: false, enabled: switcher.wanted });
  const blueprints = useCachedBlueprints();
  const currentId = blueprint
    ? canonicalBlueprintLinkId(blueprint.id)
    : requestedId;
  const current =
    blueprint ??
    blueprints.find(
      (item) => canonicalBlueprintLinkId(item.id) === currentId,
    ) ??
    null;
  const items =
    current &&
    !blueprints.some((item) => canonicalBlueprintLinkId(item.id) === currentId)
      ? [current, ...blueprints]
      : blueprints;

  return (
    <Trail>
      <BreadcrumbLink
        to="/blueprints"
        icon={Layers}
        label={t("common.navBlueprints")}
      />
      {current ? (
        <>
          <BreadcrumbSeparator />
          <CrumbMenu
            title={t("common.topbarSwitchBlueprint")}
            name={current.name}
            label={t("common.topbarBlueprintSwitcher", { name: current.name })}
            // The Blueprints crumb before it has the icon.
            icon={null}
            className={RESOURCE_CRUMB}
            onOpenChange={(open) => {
              if (open) switcher.want();
            }}
            triggerProps={switcher.triggerProps}
          >
            {items.map((item) => {
              const selected = canonicalBlueprintLinkId(item.id) === currentId;
              return (
                <SwitcherRow
                  key={item.id}
                  icon={Layers}
                  name={selected ? current.name : item.name}
                  selected={selected}
                  link={(props) => (
                    <Link
                      to="/blueprints/$blueprintId"
                      params={{ blueprintId: item.id }}
                      {...props}
                    />
                  )}
                />
              );
            })}
          </CrumbMenu>
          <OpenPage kind="blueprint" id={id} />
        </>
      ) : loading ? (
        <>
          <BreadcrumbSeparator />
          <span className="flex min-w-0 items-center gap-1.5 px-2 text-sm font-medium">
            <Skeleton className="h-4 w-24" />
          </span>
        </>
      ) : null}
    </Trail>
  );
}

/**
 * Project › Environment › name for an environment-scoped sandbox group, with
 * the same switchers a service or environment group gets; Sandbox Groups › name
 * for a workspace-scoped group (w3-routine/209). While loading, read the cached
 * group name or reserve a fixed-width bar — never flash the raw sbg- id. Once
 * settled without a group (not-found, forbidden, or error), keep the clickable
 * Sandbox Groups link without an infinite skeleton. The name opens what is in
 * no environment and every sandbox group, wherever this one is, as Render's
 * does (w3-routine/342).
 */
function SandboxGroupBreadcrumbs({ id }: { id: string }) {
  const { t } = useTranslations();
  const { group, loading } = useSandboxGroup(id);
  const cached = useCachedSandboxGroup(id);
  const placement = useGroupPlacement(group?.environmentId);
  const pending = loading && group === null;
  const name = group?.name?.trim() || (pending ? cached?.name : null) || null;

  return (
    <Trail>
      {placement ? (
        <GroupPlacementCrumbs {...placement} />
      ) : (
        <>
          <BreadcrumbLink
            to="/sandbox-groups"
            icon={Box}
            label={t("common.navSandboxGroups")}
          />
          {name || pending ? <BreadcrumbSeparator /> : null}
        </>
      )}
      {name ? (
        <SwitcherMenu
          title={t("common.topbarSwitchSandboxGroup")}
          name={name}
          icon={Boxes}
          rows={({ ResourceRows }) => (
            <ResourceRows
              currentId={group?.id ?? id}
              name={name}
              current={{ sandboxGroup: group }}
              environmentId={null}
            />
          )}
        />
      ) : pending ? (
        <span className="flex min-w-0 items-center gap-1.5 px-2 text-sm font-medium">
          <Skeleton className="h-4 w-24" />
        </span>
      ) : null}
      {name ? <OpenPage kind="sandboxGroup" id={id} /> : null}
    </Trail>
  );
}

/**
 * Webhooks › name on `/webhook/$webhookId` and its tabs (w3-routine/213).
 * Reads the cached detail query without starting a second poll alongside
 * `webhook.$webhookId.tsx`; shows a fixed-width skeleton while pending so the
 * raw `whk-` id never flashes, and drops the skeleton once settled empty
 * (not-found, forbidden, or error) while keeping the clickable Webhooks link.
 * The name opens the workspace's webhooks (w3-routine/342).
 */
function WebhookBreadcrumbs({ id }: { id: string }) {
  const { t } = useTranslations();
  const { endpoint, loading } = useWebhook(id, { poll: false });
  const pending = loading && endpoint === null;
  const name = endpoint?.name.trim() || endpoint?.url.trim() || null;

  return (
    <Trail>
      <BreadcrumbLink
        to="/webhooks"
        icon={Webhook}
        label={t("common.navWebhooks")}
      />
      {endpoint && name ? (
        <>
          <BreadcrumbSeparator />
          <SwitcherMenu
            title={t("common.topbarSwitchWebhook")}
            name={name}
            // The Webhooks crumb before it has the icon.
            icon={null}
            rows={({ WebhookRows }) => (
              <WebhookRows current={endpoint} name={name} />
            )}
          />
          <OpenPage kind="webhook" id={id} />
        </>
      ) : pending ? (
        <>
          <BreadcrumbSeparator />
          <span className="flex min-w-0 items-center gap-1.5 px-2 text-sm font-medium">
            <Skeleton className="h-4 w-24" />
          </span>
        </>
      ) : null}
    </Trail>
  );
}

function ProjectBreadcrumbs({
  projectId,
  environmentId,
  creating,
  leafKey,
}: {
  projectId: string;
  environmentId?: string;
  /** Whether it is one of an environment's create pages, not a project's own. */
  creating: boolean;
  /** The page's own name after the environment ("New Environment Group"). */
  leafKey?: keyof typeof en;
}) {
  const { t } = useTranslations();
  return (
    <Trail>
      <ProjectTrail projectId={projectId} environmentId={environmentId} />
      {creating ? null : <OpenPage kind="project" id={projectId} />}
      {leafKey ? (
        <>
          <BreadcrumbSeparator />
          <span className="max-w-56 truncate px-2 text-sm font-medium">
            {t(leafKey)}
          </span>
        </>
      ) : null}
    </Trail>
  );
}

/** A project's crumb with its switcher, then its environment's when one is
 *  named. The project's name comes from the workspace's `Projects` list, or
 *  before that arrives from the project's own read: on a direct load the
 *  project route's loader has made it, and the list only follows in the
 *  browser (w1/188). The crumb makes no read of its own. */
function ProjectTrail({
  projectId,
  environmentId,
}: {
  projectId: string;
  environmentId?: string;
}) {
  const { projects } = useProjects({ poll: false });
  const { project } = useProject(projectId, { cacheOnly: true });
  const { environments } = useEnvironments(environmentId ? projectId : null, {
    poll: false,
  });
  return (
    <>
      <ProjectMenu
        currentId={projectId}
        projects={projects}
        name={project?.name}
      />
      {environmentId ? (
        <>
          <BreadcrumbSeparator />
          <EnvironmentMenu
            projectId={projectId}
            currentId={environmentId}
            environments={environments}
          />
        </>
      ) : null}
    </>
  );
}

function ProjectMenu({
  currentId,
  projects,
  name,
}: {
  currentId: string;
  projects: ReturnType<typeof useProjects>["projects"];
  /** The project's name while `projects` does not list it yet. */
  name?: string;
}) {
  const { t } = useTranslations();
  const label =
    projects.find((project) => project.id === currentId)?.name || name;
  const byName = [...projects].sort((a, b) => a.name.localeCompare(b.name));
  return (
    <CrumbMenu
      title={t("common.topbarSwitchProject")}
      name={label}
      icon={FolderKanban}
      className={FIRST_CRUMB}
    >
      {byName.map((project) => (
        <SwitcherRow
          key={project.id}
          icon={FolderKanban}
          name={project.name}
          selected={project.id === currentId}
          link={(props) => (
            <Link
              to="/project/$projectId"
              params={{ projectId: project.id }}
              {...props}
            />
          )}
        />
      ))}
      <DropdownMenuSeparator />
      <DropdownMenuItem asChild>
        <Link to="/">
          <FolderKanban />
          {t("common.navProjects")}
        </Link>
      </DropdownMenuItem>
      <DropdownMenuItem asChild>
        <Link to="/" search={{ new: "project" }}>
          <Plus />
          {t("projects.createTitle")}
        </Link>
      </DropdownMenuItem>
    </CrumbMenu>
  );
}

function EnvironmentMenu({
  projectId,
  currentId,
  environments,
}: {
  projectId: string;
  currentId: string;
  environments: ReturnType<typeof useEnvironments>["environments"];
}) {
  const { t } = useTranslations();
  // A saved link may still spell the environment's id `env-…`.
  const current = environments.find((environment) =>
    inEnvironment(currentId, environment.id),
  );
  return (
    <CrumbMenu
      title={t("common.topbarSwitchEnvironment")}
      name={current?.name}
      icon={current?.protectedStatus === "protected" ? LockKeyhole : Boxes}
      className={cn("max-w-40", SECOND_CRUMB)}
    >
      {environments.map((environment) => (
        <SwitcherRow
          key={environment.id}
          icon={Boxes}
          name={environment.name}
          selected={environment === current}
          link={(props) => (
            <Link
              to="/project/$projectId/environment/$environmentId"
              params={{ projectId, environmentId: environment.id }}
              {...props}
            />
          )}
        />
      ))}
    </CrumbMenu>
  );
}

function BreadcrumbLink({
  to,
  icon: Icon,
  label,
}: {
  to: "/" | NonNullable<PageDefinition["parent"]>["to"];
  icon: LucideIcon;
  label: string;
}) {
  return (
    <Button
      variant="ghost"
      size="sm"
      className={cn("min-w-9 gap-1.5 px-2", FIRST_CRUMB)}
      asChild
    >
      {/* Named outright: only its icon may show (w4/254). exact avoids marking
          this ancestor link current on prefix-matched child routes
          (w3-routine/206). */}
      <Link to={to} aria-label={label} activeOptions={{ exact: true }}>
        <Icon className="shrink-0" />
        <CrumbName name={label} />
      </Link>
    </Button>
  );
}

type PageDefinition = {
  match: (pathname: string) => boolean;
  labelKey: keyof typeof en;
  icon: LucideIcon;
  /** The section a create or detail page sits under ("Blueprints › New …", "Billing › Invoice"). */
  parent?: {
    to:
      | "/automations"
      | "/billing"
      | "/blueprints"
      | "/build-sources"
      | "/env-groups"
      | "/sandbox-groups"
      | "/webhooks";
    labelKey: keyof typeof en;
    icon: LucideIcon;
  };
};

const PAGE_DEFINITIONS: PageDefinition[] = [
  {
    // Render's `/services` home alias (`routes/services.index.tsx`, w3/146)
    // renders Overview with the same topbar chrome as `/` (w3-routine/226).
    match: (path) =>
      path === "/" || path === "/services" || path === "/services/",
    labelKey: "common.navProjects",
    icon: FolderKanban,
  },
  {
    // Render's `/new` service-type chooser (w3/154): initial breadcrumb "New Service".
    match: (path) => path === "/new" || path === "/new/",
    labelKey: "services.createTitle",
    icon: Plus,
  },
  {
    match: (path) =>
      path.startsWith("/new/workspace") ||
      // Render's older URL for the same page (w1/244).
      path.startsWith("/new/team") ||
      /^\/organization\/[^/]+\/new\/workspace$/.test(path),
    labelKey: "workspaces.newTitle",
    icon: Plus,
  },
  {
    match: (path) => path === "/blueprint/new",
    labelKey: "blueprints.createTitle",
    icon: Plus,
    parent: {
      to: "/blueprints",
      labelKey: "common.navBlueprints",
      icon: Layers,
    },
  },
  {
    // Render's topbar names the page Generate Blueprint opens "Create
    // Blueprint" (w3/m681).
    match: (path) => path === "/blueprint/generate",
    labelKey: "blueprints.generateBreadcrumb",
    icon: Plus,
    parent: {
      to: "/blueprints",
      labelKey: "common.navBlueprints",
      icon: Layers,
    },
  },
  {
    match: (path) => path.startsWith("/blueprints"),
    labelKey: "common.navBlueprints",
    icon: Layers,
  },
  {
    // Render's New Environment Group page, under Environment Groups (w1/m684).
    match: (path) => path === "/new/env-group",
    labelKey: "envGroups.newButton",
    icon: Plus,
    parent: {
      to: "/env-groups",
      labelKey: "common.navEnvGroups",
      icon: Boxes,
    },
  },
  {
    match: (path) => path.startsWith("/env-groups"),
    labelKey: "common.navEnvGroups",
    icon: Boxes,
  },
  {
    match: (path) => path === "/build-sources/new",
    labelKey: "buildSources.createTitle",
    icon: Plus,
    parent: {
      to: "/build-sources",
      labelKey: "common.navBuildSources",
      icon: Package,
    },
  },
  {
    match: (path) => path.startsWith("/build-sources"),
    labelKey: "common.navBuildSources",
    icon: Package,
  },
  {
    match: (path) => path === "/sandbox-group/new",
    labelKey: "sandboxGroups.createTitle",
    icon: Plus,
    parent: {
      to: "/sandbox-groups",
      labelKey: "common.navSandboxGroups",
      icon: Box,
    },
  },
  {
    match: (path) => path.startsWith("/sandboxes/"),
    labelKey: "sandboxGroupPages.navSandboxes",
    icon: Box,
    parent: {
      to: "/sandbox-groups",
      labelKey: "common.navSandboxGroups",
      icon: Box,
    },
  },
  {
    match: (path) => path.startsWith("/sandbox-snapshots/"),
    labelKey: "sandboxGroupPages.navSnapshots",
    icon: Box,
    parent: {
      to: "/sandbox-groups",
      labelKey: "common.navSandboxGroups",
      icon: Box,
    },
  },
  {
    match: (path) => path.startsWith("/sandbox-groups"),
    labelKey: "common.navSandboxGroups",
    icon: Box,
  },
  {
    match: (path) => path === "/webhooks/new",
    labelKey: "webhooks.newTitle",
    icon: Plus,
    parent: {
      to: "/webhooks",
      labelKey: "common.navWebhooks",
      icon: Webhook,
    },
  },
  {
    match: (path) => path.startsWith("/webhook") || path === "/webhooks",
    labelKey: "common.navWebhooks",
    icon: Webhook,
  },
  {
    match: (path) => path === "/router",
    labelKey: "common.navRouter",
    icon: Network,
  },
  {
    match: (path) => path.startsWith("/agents"),
    labelKey: "common.navAgents",
    icon: Bot,
  },
  {
    match: (path) => path === "/automations/new",
    labelKey: "agentAutomations.createTitle",
    icon: Plus,
    parent: {
      to: "/automations",
      labelKey: "common.navAutomations",
      icon: CalendarClock,
    },
  },
  {
    match: (path) => path.startsWith("/automations"),
    labelKey: "common.navAutomations",
    icon: CalendarClock,
  },
  {
    match: (path) => path.startsWith("/observability"),
    labelKey: "common.navObservability",
    icon: Activity,
  },
  {
    match: (path) => path.startsWith("/notifications"),
    labelKey: "common.navNotifications",
    icon: Bell,
  },
  {
    match: (path) => path.startsWith("/network-access"),
    labelKey: "common.navNetworkAccess",
    icon: Shield,
  },
  {
    match: (path) => path.startsWith("/i/"),
    labelKey: "usage.invoicePageTitle",
    icon: CreditCard,
    parent: {
      to: "/billing",
      labelKey: "common.navUsage",
      icon: CreditCard,
    },
  },
  {
    match: (path) => path.startsWith("/usage/"),
    labelKey: "usage.usagePageTitle",
    icon: CreditCard,
    parent: {
      to: "/billing",
      labelKey: "common.navUsage",
      icon: CreditCard,
    },
  },
  {
    match: (path) => path.startsWith("/pending-invoice/"),
    labelKey: "usage.pendingInvoicePageTitle",
    icon: CreditCard,
    parent: {
      to: "/billing",
      labelKey: "common.navUsage",
      icon: CreditCard,
    },
  },
  {
    match: (path) =>
      path === "/billing/update-plan" ||
      path === "/billing/update-plan-preview" ||
      path === "/billing/update-plan-confirm",
    labelKey: "workspaces.updatePlanPageTitle",
    icon: CreditCard,
    parent: {
      to: "/billing",
      labelKey: "common.navUsage",
      icon: CreditCard,
    },
  },
  {
    match: (path) => path.startsWith("/billing"),
    labelKey: "common.navUsage",
    icon: CreditCard,
  },
  {
    match: (path) => /^\/org\/[^/]+\/workspaces/.test(path),
    labelKey: "organizations.workspacesTitle",
    icon: Building2,
  },
  {
    match: (path) => /^\/org\/[^/]+\/members/.test(path),
    labelKey: "organizations.membersTitle",
    icon: Building2,
  },
  {
    match: (path) => /^\/org\/[^/]+\/settings/.test(path),
    labelKey: "organizations.settingsTitle",
    icon: Building2,
  },
  {
    match: (path) => path.startsWith("/workspace/settings"),
    labelKey: "common.topbarWorkspaceSettings",
    icon: Settings,
  },
  {
    match: (path) => path.startsWith("/settings"),
    labelKey: "common.userMenuSettings",
    icon: UserRound,
  },
  {
    match: (path) => path.startsWith("/databases"),
    labelKey: "databases.resourceType",
    icon: Database,
  },
  {
    match: (path) => path.startsWith("/keyvalue"),
    labelKey: "keyvalue.resourceType",
    icon: KeyRound,
  },
];

/** Detail routes whose breadcrumb trails their resource id (the leaf, in order). */
const DETAIL_ID_PARAMS = ["agentSessionId"] as const satisfies ReadonlyArray<
  keyof DashboardParams
>;

function PageBreadcrumb({
  pathname,
  params,
}: {
  pathname: string;
  params: DashboardParams;
}) {
  const { t } = useTranslations();
  const effectivePathname = workspaceAliasLandingPath(pathname) ?? pathname;
  const definition: Omit<PageDefinition, "match"> = PAGE_DEFINITIONS.find(
    (page) => page.match(effectivePathname),
  ) ?? { labelKey: "common.appName", icon: Globe2 };
  const detailId = DETAIL_ID_PARAMS.map((key) => params[key]).find(Boolean);
  const Icon = definition.icon;

  if (definition.parent) {
    return (
      <Trail>
        <BreadcrumbLink
          to={definition.parent.to}
          icon={definition.parent.icon}
          label={t(definition.parent.labelKey)}
        />
        <BreadcrumbSeparator />
        <span className="max-w-56 truncate px-2 text-sm font-medium">
          {t(definition.labelKey)}
        </span>
      </Trail>
    );
  }
  return (
    <nav
      aria-label={t("common.topbarBreadcrumbs")}
      className={cn(TRAIL_CLASS, "gap-1.5 pl-5 text-sm font-medium sm:pl-6")}
    >
      <Icon className="size-4 shrink-0 text-muted-foreground" />
      <span className="max-w-48 truncate">{t(definition.labelKey)}</span>
      {detailId ? (
        <>
          <BreadcrumbSeparator />
          <span className="hidden max-w-40 truncate text-muted-foreground sm:inline">
            {detailId}
          </span>
        </>
      ) : null}
    </nav>
  );
}
