import { Fragment, useRef, useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import {
  Boxes,
  Database,
  FolderKanban,
  KeyRound,
  Layers,
  Package,
  UserRound,
  type LucideIcon,
} from "lucide-react";
import { Button } from "@/common/components/ui/button";
import {
  CommandDialog,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
} from "@/common/components/ui/command";
import { DialogDescription, DialogTitle } from "@/common/components/ui/dialog";
import { useTranslations } from "@/common/hooks/use-translations";
import { isTransientReadError } from "@/common/lib/resource-read-state";
import { useAgentsFeatureEnabled } from "@/config/use-growthbook";
import { NAV_GROUPS, visibleNavGroups } from "./dashboard-nav";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import {
  matchesShortcut,
  PAGE_KEYWORDS,
  SEARCH_SHORTCUTS,
} from "./search-shortcuts";
import {
  groupRows,
  KIND_WORD_LIMIT,
  newestDate,
  SEARCH_GROUPS,
  searchResources,
  type SearchGroup,
  type SearchResource,
} from "./search-matching";
import { useRouterNavAvailable } from "./use-router-nav-available";
import { useWorkspaceAdmin } from "@/features/capabilities/hooks/use-workspace-admin";
import { useBlueprints } from "@/features/blueprints/hooks/use-blueprints";
import { useBuildSourcesList } from "@/features/build-sources/hooks/use-build-sources-list";
import { useDatabases } from "@/features/databases/hooks/use-databases";
import { useEnvGroups } from "@/features/env-groups/hooks/use-env-groups";
import { useKeyValues } from "@/features/keyvalue/hooks/use-key-values";
import { useProjects } from "@/features/projects/hooks/use-projects";
import { useServices } from "@/features/services/hooks/use-services";
import { serviceBaseForType } from "@/features/services/lib/service-base";
import {
  deriveServiceType,
  SERVICE_TYPE_ICON,
  SERVICE_TYPE_LABEL,
} from "@/features/services/lib/service-type";
import type { ServiceTypeKey } from "@/features/services/types";
import type { en } from "@/i18n";

/**
 * cmdk-backed dialog body — kept in its own module so the persistent header
 * only pays for it after the user opens search (bundle-conditional).
 */
export function GlobalSearchDialog({
  open,
  onOpenChange,
  returnFocus,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /**
   * Puts focus back where it was before the search opened. Called when the
   * dialog is dismissed, not when a result is chosen: that navigates, and the
   * destination must keep its own focus (w4/291).
   */
  returnFocus?: () => void;
}) {
  const { t } = useTranslations();
  const [search, setSearch] = useState("");
  // Reset on the prop's false→true edge, during render (w4/265): result
  // selection and the parent's Cmd/Ctrl+K toggle close without onOpenChange,
  // and an effect would paint the old query for a frame on reopen.
  const [wasOpen, setWasOpen] = useState(open);
  if (open !== wasOpen) {
    setWasOpen(open);
    if (open) setSearch("");
  }
  // Set by a result's selection so the close that follows is not a dismissal.
  const choseResult = useRef(false);

  return (
    <CommandDialog
      open={open}
      onOpenChange={onOpenChange}
      shouldFilter={false}
      label={t("common.topbarSearch")}
      onCloseAutoFocus={(event) => {
        // The Search button is not this dialog's Radix trigger, so the default
        // restores focus to nothing and leaves it on <body>.
        event.preventDefault();
        if (choseResult.current) {
          choseResult.current = false;
          return;
        }
        returnFocus?.();
      }}
    >
      <DialogTitle className="sr-only">{t("common.topbarSearch")}</DialogTitle>
      <DialogDescription className="sr-only">
        {t("common.topbarSearchDescription")}
      </DialogDescription>
      <CommandInput
        placeholder={t("common.topbarSearchPlaceholder")}
        value={search}
        onValueChange={setSearch}
      />
      <CommandList>
        {open ? (
          <SearchResults
            search={search}
            close={() => {
              choseResult.current = true;
              onOpenChange(false);
            }}
          />
        ) : null}
      </CommandList>
    </CommandDialog>
  );
}

/** The heading each group of resources sits under. */
const GROUP_HEADING: Record<SearchGroup, keyof typeof en> = {
  services: "common.topbarServices",
  projects: "common.navProjects",
  envGroups: "common.navEnvGroups",
  blueprints: "common.navBlueprints",
  buildSources: "common.navBuildSources",
};

/** Render's words that find a service of each kind. */
const SERVICE_KEYWORDS: Record<ServiceTypeKey, readonly string[]> = {
  static: ["static", "static site", "static sites"],
  web: ["web", "web service", "web services"],
  cron: ["cron", "cron job", "cron jobs"],
  worker: ["worker", "background worker", "background workers"],
  private: ["pserv", "private", "private service", "private services"],
  unknown: [],
};

/** Render's words that find everything under Services. */
const ANY_SERVICE_KEYWORDS = ["service", "services"];

/** A resource the palette can list: what finds it, and its row. */
interface PaletteResource extends SearchResource {
  icon: LucideIcon;
  /** The original name a renamed service's row shows. */
  aka?: string;
  open: () => void;
}

function SearchResults({
  search,
  close,
}: {
  search: string;
  close: () => void;
}) {
  const { t, i18n } = useTranslations();
  const trimmed = search.trim();
  const query = trimmed.toLowerCase();
  // Show all holds for the query it was chosen on, as on Render.
  const [shownAll, setShownAll] = useState<{
    query: string;
    groups: readonly SearchGroup[];
  }>({ query, groups: [] });
  const expanded = shownAll.query === query ? shownAll.groups : [];
  const navigate = useNavigate();
  // The palette reads each list once as it opens and never polls: it is
  // open for seconds, and a timer per list would drift into its own round
  // trips beside the page's own polling readers (w36/m1148).
  const {
    services,
    loading: servicesLoading,
    error: servicesError,
  } = useServices({ poll: false });
  const {
    databases,
    loading: databasesLoading,
    error: databasesError,
  } = useDatabases({
    poll: false,
  });
  const {
    keyValues,
    loading: keyValuesLoading,
    error: keyValuesError,
  } = useKeyValues({
    poll: false,
  });
  const {
    projects,
    loading: projectsLoading,
    error: projectsError,
  } = useProjects({ poll: false });
  const {
    groups: envGroups,
    loading: envGroupsLoading,
    error: envGroupsError,
  } = useEnvGroups({
    poll: false,
  });
  // Blueprints are a first-class sidebar resource (w4/147). Webhooks stay out
  // on purpose: an endpoint is named by its URL, a workspace has a handful, and
  // the Webhooks page is one Shortcuts result away.
  const {
    blueprints,
    loading: blueprintsLoading,
    error: blueprintsError,
  } = useBlueprints({
    poll: false,
  });
  const {
    buildSources,
    loading: buildSourcesLoading,
    error: buildSourcesError,
  } = useBuildSourcesList();

  function select(run: () => void) {
    close();
    run();
  }

  // The palette's pages are the sidebar's own destinations behind the same
  // feature gates (w21/031); the sidebar's one Settings entry becomes the
  // palette's two, Workspace and Account.
  const agentsEnabled = useAgentsFeatureEnabled();
  const routerAvailable = useRouterNavAvailable();
  const billingDenied = useCapabilities().denied("can_view_billing");
  const pages = visibleNavGroups(NAV_GROUPS, {
    agentsEnabled,
    routerAvailable,
    billingDenied,
  })
    .flatMap((group) => group.items)
    .flatMap((item) => {
      const page = (
        label: string,
        icon: LucideIcon | undefined,
        to: string,
      ) => ({
        label,
        icon,
        keywords: PAGE_KEYWORDS[to] ?? [],
        run: () => void navigate({ to }),
      });
      if (item.to === "/workspace/settings") {
        return [
          page(t("common.topbarWorkspaceSettings"), item.icon, item.to),
          page(t("common.userMenuSettings"), UserRound, "/settings"),
        ];
      }
      return [page(t(item.labelKey), item.icon, item.to)];
    });
  // Render's search shortcuts to a Settings section or a docs page (w4/711).
  // Like Render's, they answer only a query of three or more characters, so
  // the open palette still lists just the pages. Audit Logs is only on an
  // Admin's Workspace Settings, so only an Admin is offered it.
  const admin = useWorkspaceAdmin() === true;
  const shortcuts = SEARCH_SHORTCUTS.filter(
    (shortcut) => admin || !shortcut.adminOnly,
  ).map((shortcut) => ({
    id: shortcut.id,
    label: t(shortcut.labelKey),
    description: t(shortcut.descriptionKey),
    keywords: shortcut.keywords,
    icon: shortcut.icon,
    run:
      "href" in shortcut
        ? () => void window.open(shortcut.href, "_blank", "noopener,noreferrer")
        : () => void navigate({ to: shortcut.to, hash: shortcut.hash }),
  }));

  const loading =
    servicesLoading ||
    databasesLoading ||
    keyValuesLoading ||
    projectsLoading ||
    envGroupsLoading ||
    blueprintsLoading ||
    buildSourcesLoading;
  // A list that failed may hold the match (w39/m1). One the caller may not
  // read is a settled answer, not a missing one.
  const incomplete = [
    servicesError,
    databasesError,
    keyValuesError,
    projectsError,
    envGroupsError,
    blueprintsError,
    buildSourcesError,
  ].some((error) => error && isTransientReadError(error));

  // Render lists at most eight shortcuts for a query.
  const shownPages = [
    ...pages
      .filter(
        (page) =>
          page.label.toLowerCase().includes(query) ||
          matchesShortcut(query, page.label, page.keywords),
      )
      .map((page) => ({ ...page, id: page.label, description: undefined })),
    ...shortcuts
      .filter((shortcut) =>
        matchesShortcut(query, shortcut.label, shortcut.keywords),
      )
      .map((shortcut) => ({ ...shortcut, id: `shortcut:${shortcut.id}` })),
  ].slice(0, query ? KIND_WORD_LIMIT : undefined);

  // When each member of a project last changed, by its id.
  const changedAt = new Map<string, string | null | undefined>([
    ...services.map((r) => [r.id, r.lastDeployedAt ?? r.updatedAt] as const),
    ...databases.map((r) => [r.id, r.updatedAt] as const),
    ...keyValues.map((r) => [r.id, r.updatedAt] as const),
  ]);
  const resources: PaletteResource[] = [
    ...services.map((service): PaletteResource => {
      // Per-type label + icon from the shared service-type helpers — the same
      // ones the detail header and resource table use — so the palette names a
      // Cron Job / Private Service by its kind (w4/049).
      const typeKey = deriveServiceType(service.type);
      const kind = t(SERVICE_TYPE_LABEL[typeKey]);
      return {
        group: "services",
        type: typeKey === "cron" ? "cronJob" : "server",
        id: service.id,
        name: service.name,
        // What a rename keeps: its host and a Blueprint's `name:` (w4/147).
        otherNames: [service.immutableName, service.slug],
        kindKeywords: [
          ...SERVICE_KEYWORDS[typeKey],
          ...ANY_SERVICE_KEYWORDS,
          t("common.topbarServiceResource").toLowerCase(),
          ...(service.runtime === "image" || service.runtime === "docker"
            ? [service.runtime]
            : []),
        ],
        changedAt: changedAt.get(service.id),
        icon: SERVICE_TYPE_ICON[typeKey],
        kind,
        aka: originalName(service),
        open: () => {
          // Canonical base per type — routing a static_site through
          // /services/<id> costs an extra bounce navigation.
          const serviceId = service.id;
          void (serviceBaseForType(service.type) === "/static"
            ? navigate({ to: "/static/$serviceId", params: { serviceId } })
            : navigate({ to: "/services/$serviceId", params: { serviceId } }));
        },
      };
    }),
    ...databases.map((database): PaletteResource => ({
      group: "services",
      type: "database",
      id: database.id,
      name: database.name,
      kindKeywords: [
        "postgres",
        "postgresql",
        "database",
        "databases",
        ...ANY_SERVICE_KEYWORDS,
      ],
      changedAt: changedAt.get(database.id),
      icon: Database,
      kind: t("databases.resourceType"),
      open: () =>
        void navigate({
          to: "/databases/$databaseId",
          params: { databaseId: database.id },
        }),
    })),
    ...keyValues.map((keyValue): PaletteResource => ({
      group: "services",
      type: "keyValue",
      id: keyValue.id,
      name: keyValue.name,
      kindKeywords: [
        "key value",
        "redis",
        "valkey",
        "database",
        "databases",
        ...ANY_SERVICE_KEYWORDS,
      ],
      changedAt: changedAt.get(keyValue.id),
      icon: KeyRound,
      kind: t("keyvalue.resourceType"),
      open: () =>
        void navigate({
          to: "/keyvalue/$keyValueId",
          params: { keyValueId: keyValue.id },
        }),
    })),
    ...projects.map((project): PaletteResource => ({
      group: "projects",
      type: "projects",
      id: project.id,
      name: project.name,
      kindKeywords: ["project"],
      changedAt: newestDate(
        [
          ...project.serviceIds,
          ...project.databaseIds,
          ...project.keyValueIds,
        ].map((id) => changedAt.get(id)),
      ),
      icon: FolderKanban,
      kind: t("common.topbarProjectResource"),
      open: () =>
        void navigate({
          to: "/project/$projectId",
          params: { projectId: project.id },
        }),
    })),
    ...envGroups.map((group): PaletteResource => ({
      group: "envGroups",
      type: "envGroups",
      id: group.id,
      name: group.name,
      kindKeywords: ["env group", "environment group"],
      changedAt: group.updatedAt,
      icon: Boxes,
      kind: t("envGroups.resourceType"),
      open: () =>
        void navigate({
          to: "/env-groups/$groupId",
          params: { groupId: group.id },
        }),
    })),
    ...blueprints.map((blueprint): PaletteResource => ({
      group: "blueprints",
      type: "blueprints",
      id: blueprint.id,
      name: blueprint.name,
      kindKeywords: ["blueprint"],
      changedAt: blueprint.lastSync,
      icon: Layers,
      kind: t("blueprints.resourceType"),
      open: () =>
        void navigate({
          to: "/blueprints/$blueprintId",
          params: { blueprintId: blueprint.id },
        }),
    })),
    ...buildSources.map((source): PaletteResource => ({
      group: "buildSources",
      type: "buildSources",
      id: source.id,
      name: source.name,
      details: [
        source.git?.repoUrl,
        source.git?.branch,
        source.image?.imageUrl,
      ],
      kindKeywords: [
        "build source",
        "build sources",
        "build reuse",
        "builds source",
        "builds sources",
        "builds reuse",
      ],
      changedAt: source.updatedAt,
      icon: Package,
      kind: t("buildSources.resourceType"),
      open: () =>
        void navigate({
          to: "/build-sources/$buildSourceId",
          params: { buildSourceId: source.id },
        }),
    })),
  ];
  const ranked = searchResources(resources, trimmed);

  // "No matches" is decided here, from settled lists and the computed matches —
  // not by cmdk's Command.Empty, which only counts currently registered items
  // and so declared a definitive empty while lists were still loading (w4/229).
  if (shownPages.length === 0 && ranked.length === 0 && !loading) {
    return (
      <div role="status" className="py-6 text-center text-sm">
        {t(
          incomplete
            ? "common.someResourcesUnloaded"
            : "common.topbarSearchEmpty",
        )}
      </div>
    );
  }

  // shouldFilter={false} means cmdk never prunes an itemless group for us — an
  // unguarded group would float its heading over zero children (w6/046).
  return (
    <>
      {shownPages.length > 0 ? (
        <CommandGroup heading={t("common.topbarShortcuts")}>
          {shownPages.map((page) => (
            <CommandItem
              key={page.id}
              value={page.id}
              onSelect={() => select(page.run)}
            >
              {page.icon ? <page.icon /> : null}
              {page.description ? (
                <ShortcutLabel
                  name={page.label}
                  description={page.description}
                />
              ) : (
                page.label
              )}
            </CommandItem>
          ))}
        </CommandGroup>
      ) : null}
      {SEARCH_GROUPS.map((group) => {
        const { rows, total } = groupRows(
          ranked,
          group,
          expanded.includes(group),
        );
        if (total === 0) return null;
        const heading = t(GROUP_HEADING[group]);
        return (
          <Fragment key={group}>
            <CommandGroup heading={heading}>
              {rows.map((resource) => (
                <CommandItem
                  key={resource.id}
                  value={`${group}:${resource.id}`}
                  onSelect={() => select(resource.open)}
                >
                  <resource.icon />
                  <SearchResultLabel
                    name={resource.name}
                    // A renamed service still answers to its original name, so
                    // show why it matched.
                    aka={resource.aka}
                    kind={resource.kind}
                  />
                </CommandItem>
              ))}
            </CommandGroup>
            {rows.length < total ? (
              <Button
                variant="ghost"
                size="sm"
                className="mx-2 mb-1"
                // cmdk takes these keys from anything inside it: Enter would
                // open the highlighted result instead of pressing the button.
                onKeyDown={(event) => {
                  if (["Enter", "Home", "End"].includes(event.key))
                    event.stopPropagation();
                }}
                onClick={(event) => {
                  // The button goes away: leave focus on the search field.
                  event.currentTarget
                    .closest("[cmdk-root]")
                    ?.querySelector<HTMLElement>("[cmdk-input]")
                    ?.focus();
                  setShownAll({ query, groups: [...expanded, group] });
                }}
              >
                {t("common.topbarSearchShowAll", {
                  total: total.toLocaleString(i18n.language),
                  // Render lower-cases the heading; German nouns keep theirs.
                  kind:
                    i18n.language === "de"
                      ? heading
                      : heading.toLocaleLowerCase(i18n.language),
                })}
              </Button>
            ) : null}
          </Fragment>
        );
      })}
      {/* While any list is on its first read, even beside unrelated cached
          rows: the match may be in the list that hasn't arrived (w4/229).
          Disabled, so cmdk's keyboard selection skips it. */}
      {loading ? (
        <CommandGroup>
          <CommandItem disabled>{t("common.loading")}</CommandItem>
        </CommandGroup>
      ) : null}
      {incomplete ? (
        <p
          role="status"
          className="px-4 py-3 text-center text-xs text-muted-foreground"
        >
          {t("common.someResourcesUnloaded")}
        </p>
      ) : null}
    </>
  );
}

/** The original name to show beside a renamed service, or undefined. */
function originalName(service: {
  name: string;
  immutableName?: string | null;
}): string | undefined {
  const original = service.immutableName ?? "";
  return original && original !== service.name ? original : undefined;
}

/** A shortcut's name, and Render's one-line description of where it leads,
 *  which gives way first on a narrow palette. */
function ShortcutLabel({
  name,
  description,
}: {
  name: string;
  description: string;
}) {
  return (
    <span className="flex min-w-0 flex-1 items-center justify-between gap-3">
      <span className="shrink-0">{name}</span>
      {/* A real space keeps the two apart in the accessible name (w21/018). */}{" "}
      <span
        title={description}
        className="min-w-0 truncate text-xs text-muted-foreground"
      >
        {description}
      </span>
    </span>
  );
}

function SearchResultLabel({
  name,
  aka,
  kind,
}: {
  name: string;
  aka?: string;
  kind: string;
}) {
  return (
    <span className="flex min-w-0 flex-1 items-center justify-between gap-3">
      <span className="truncate">
        {name}
        {aka ? (
          <>
            {/* A real space: a margin alone glues the two names in the
                accessible name (w21/018). */}{" "}
            <span className="ml-1 text-xs text-muted-foreground">{aka}</span>
          </>
        ) : null}
      </span>
      <span className="shrink-0 text-xs text-muted-foreground">{kind}</span>
    </span>
  );
}
