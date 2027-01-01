import {
  Fragment,
  memo,
  useCallback,
  useRef,
  useState,
  type RefObject,
} from "react";
import { UserRound } from "lucide-react";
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
import { useAgentsFeatureEnabled } from "@/config/use-growthbook";
import { NAV_GROUPS, visibleNavGroups } from "./dashboard-nav";
import type { SidebarNavItem } from "./sidebar-nav-groups";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { SearchFilter, type SearchFilterValue } from "./search-filter";
import { RecentSearches } from "./recent-searches";
import {
  focusSearchField,
  keepKeysFromPalette,
  moveThroughRecent,
} from "./search-focus";
import {
  idShortcut,
  matchesShortcut,
  PAGE_KEYWORDS,
  SEARCH_SHORTCUTS,
} from "./search-shortcuts";
import {
  groupRows,
  KIND_WORD_LIMIT,
  SEARCH_GROUPS,
  searchResources,
  type SearchGroup,
} from "./search-matching";
import { ResourceResult, SearchResultItem } from "./search-result-item";
import { useRecentSearches } from "./use-recent-searches";
import { useRouterNavAvailable } from "./use-router-nav-available";
import {
  useSearchResources,
  type PaletteResource,
} from "./use-search-resources";
import { useDocuments } from "@/features/documents/hooks/use-documents";
import { useWorkspaceAdmin } from "@/features/capabilities/hooks/use-workspace-admin";
import type { en } from "@/i18n";

/**
 * cmdk-backed dialog body — kept in its own module so the persistent header
 * only pays for it after the user opens search (bundle-conditional).
 */
export function GlobalSearchDialog({
  open,
  onOpenChange,
  returnFocus,
  initialSearch = "",
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /**
   * Puts focus back where it was before the search opened. Called when the
   * dialog is dismissed, not when a result is chosen: that navigates, and the
   * destination must keep its own focus (w4/291).
   */
  returnFocus?: () => void;
  /** What the first opening searches for, from the page's `?search=`. */
  initialSearch?: string;
}) {
  const { t } = useTranslations();
  const [search, setSearch] = useState(initialSearch);
  const listRef = useRef<HTMLDivElement>(null);
  // Takes cmdk's selection away until it selects a first result again. cmdk
  // scrolls to a new selection before the rows show it, so on a changed query
  // it would scroll to the old one, wherever that row now is. It holds its own
  // selection the rest of the time: given one, it scrolls a row behind the
  // arrow keys too.
  const [unselected, setUnselected] = useState(false);
  const startOver = useCallback(() => {
    setUnselected(true);
    if (listRef.current) listRef.current.scrollTop = 0;
  }, []);
  const changeSearch = useCallback(
    (next: string) => {
      setSearch(next);
      startOver();
    },
    [startOver],
  );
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
  const close = useCallback(() => {
    choseResult.current = true;
    onOpenChange(false);
  }, [onOpenChange]);

  return (
    <CommandDialog
      open={open}
      onOpenChange={onOpenChange}
      shouldFilter={false}
      value={unselected ? "" : undefined}
      onValueChange={() => setUnselected(false)}
      label={t("common.topbarSearch")}
      className="sm:max-w-[min(56rem,calc(100%-2rem))]"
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
        onValueChange={changeSearch}
        onKeyDown={moveThroughRecent}
      />
      {open ? (
        <SearchResults
          search={search}
          onSearch={changeSearch}
          close={close}
          listRef={listRef}
          startOver={startOver}
        />
      ) : (
        <CommandList />
      )}
    </CommandDialog>
  );
}

/** The heading each group of resources sits under. */
const GROUP_HEADING: Record<SearchGroup, keyof typeof en> = {
  services: "common.topbarServices",
  projects: "common.navProjects",
  environments: "environments.heading",
  envGroups: "common.navEnvGroups",
  blueprints: "common.navBlueprints",
  webhooks: "common.navWebhooks",
  sandboxGroups: "common.navSandboxGroups",
  buildSources: "common.navBuildSources",
};

const SearchResults = memo(function SearchResults({
  search,
  onSearch,
  close,
  listRef,
  startOver,
}: {
  search: string;
  onSearch: (search: string) => void;
  close: () => void;
  listRef: RefObject<HTMLDivElement | null>;
  /** Puts the results back at the top, with the first one selected. */
  startOver: () => void;
}) {
  const found = useSearchResources();
  const recent = useRecentSearches();
  const trimmed = search.trim();
  if (trimmed)
    return (
      <Matches
        {...found}
        trimmed={trimmed}
        onOpen={recent.remember}
        close={close}
        listRef={listRef}
        startOver={startOver}
      />
    );

  // While a list is on its way or failed, another resource may share the name.
  const settled = !found.loading() && !found.incomplete;
  return (
    <>
      {/* The list the search field says it controls. */}
      <CommandList className="hidden" />
      <RecentSearches
        recent={recent}
        targetOf={(name) => {
          const named = found.resources.filter((r) => r.name === name);
          return settled && named.length === 1 ? named[0].target : undefined;
        }}
        onOpenHere={close}
        onSearch={onSearch}
      />
    </>
  );
});

/** What a query finds. Unmounted with the query, so its filter goes too. */
function Matches({
  resources,
  loading,
  incomplete,
  trimmed,
  onOpen,
  close,
  listRef,
  startOver,
}: ReturnType<typeof useSearchResources> & {
  /** The query, trimmed and not empty. */
  trimmed: string;
  /** A result of this name opens, in this tab or another. */
  onOpen: (name: string) => void;
  close: () => void;
  listRef: RefObject<HTMLDivElement | null>;
  /** Puts the results back at the top, with the first one selected. */
  startOver: () => void;
}) {
  const { t } = useTranslations();
  const query = trimmed.toLowerCase();
  // Show all holds for the query it was chosen on, as on Render.
  const [shownAll, setShownAll] = useState<{
    query: string;
    groups: readonly SearchGroup[];
  }>({ query, groups: [] });
  const expanded = shownAll.query === query ? shownAll.groups : [];
  const [chosen, setChosen] = useState<SearchFilterValue>("all");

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
        icon: SidebarNavItem["icon"],
        to: string,
      ) => ({
        label,
        icon,
        keywords: PAGE_KEYWORDS[to] ?? [],
        target: { to },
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
  // Like Render's, they answer only a query of three or more characters. Audit
  // Logs is only on an Admin's Workspace Settings, so only an Admin is offered
  // it; the documents only while there are some.
  const admin = useWorkspaceAdmin() === true;
  const { documents } = useDocuments();
  const shortcuts = SEARCH_SHORTCUTS.filter(
    (shortcut) =>
      (admin || !shortcut.adminOnly) &&
      (documents.length > 0 || !shortcut.documentsOnly),
  ).map((shortcut) => ({
    id: shortcut.id,
    label: t(shortcut.labelKey),
    description: t(shortcut.descriptionKey),
    keywords: shortcut.keywords,
    icon: shortcut.icon,
    target:
      "href" in shortcut
        ? { href: shortcut.href }
        : { to: shortcut.to, hash: shortcut.hash },
  }));

  // A pasted sandbox or snapshot id is Render's first shortcut.
  const pasted = idShortcut(trimmed);

  // Render lists at most eight shortcuts for a query.
  const shownPages = [
    ...(pasted
      ? [
          {
            id: "shortcut:id",
            label: trimmed,
            description: t(pasted.descriptionKey),
            icon: pasted.icon,
            target: pasted.target,
          },
        ]
      : []),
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
  ].slice(0, KIND_WORD_LIMIT);

  const ranked = searchResources(resources, trimmed);

  const found = shownPages.length > 0 || ranked.length > 0;
  // A heading still loading may yet have matches, so its tab stays enabled.
  const tabs = [
    { value: "all" as const, label: t("projects.filterAll"), disabled: false },
    {
      value: "shortcuts" as const,
      label: t("common.topbarShortcuts"),
      disabled: shownPages.length === 0,
    },
    ...SEARCH_GROUPS.map((group) => ({
      value: group,
      label: t(GROUP_HEADING[group]),
      disabled: !loading(group) && !ranked.some((r) => r.group === group),
    })),
  ];
  // A chosen kind without matches shows All until it has some, as on Render.
  const filter = tabs.some((tab) => tab.value === chosen && !tab.disabled)
    ? chosen
    : "all";
  const shows = (value: SearchFilterValue) =>
    filter === "all" || filter === value;
  const waiting =
    filter === "all" ? loading() : filter !== "shortcuts" && loading(filter);

  return (
    <SearchFilter
      shown={found}
      value={filter}
      onValueChange={(next) => {
        setChosen(next);
        if (next !== filter) startOver();
      }}
      tabs={tabs}
    >
      <CommandList ref={listRef}>
        {/* "No matches" is decided here, from settled lists and the computed
            matches — not by cmdk's Command.Empty, which only counts currently
            registered items and so declared a definitive empty while lists
            were still loading (w4/229). */}
        {!found && !waiting ? (
          <div role="status" className="py-6 text-center text-sm">
            {t(
              incomplete
                ? "common.someResourcesUnloaded"
                : "common.topbarSearchEmpty",
            )}
          </div>
        ) : (
          // Remounted by a change of filter: cmdk selects a first option only
          // as options mount.
          <Fragment key={filter}>
            {/* shouldFilter={false} means cmdk never prunes an itemless group
                for us — an unguarded group would float its heading over zero
                children (w6/046). */}
            {shownPages.length > 0 && shows("shortcuts") ? (
              <CommandGroup heading={t("common.topbarShortcuts")}>
                {shownPages.map((page) => (
                  <SearchResultItem
                    key={page.id}
                    value={page.id}
                    target={page.target}
                    onOpen={() => onOpen(page.label)}
                    onOpenHere={close}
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
                  </SearchResultItem>
                ))}
              </CommandGroup>
            ) : null}
            {SEARCH_GROUPS.filter(shows).map((group) => (
              <ResourceGroup
                key={group}
                heading={t(GROUP_HEADING[group])}
                {...groupRows(ranked, group, expanded.includes(group))}
                onOpen={onOpen}
                onOpenHere={close}
                onShowAll={() =>
                  setShownAll({ query, groups: [...expanded, group] })
                }
              />
            ))}
            {/* While any list is on its first read, even beside unrelated
                cached rows: the match may be in the list that hasn't arrived
                (w4/229). Disabled, so cmdk's keyboard selection skips it. */}
            {waiting ? (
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
          </Fragment>
        )}
      </CommandList>
    </SearchFilter>
  );
}

/** One heading with its rows, and the button that shows the rest of them. */
function ResourceGroup({
  heading,
  rows,
  total,
  onOpen,
  onOpenHere,
  onShowAll,
}: {
  heading: string;
  rows: readonly PaletteResource[];
  total: number;
  onOpen: (name: string) => void;
  onOpenHere: () => void;
  onShowAll: () => void;
}) {
  const { t, i18n } = useTranslations();
  if (total === 0) return null;
  return (
    <>
      <CommandGroup heading={heading}>
        {rows.map((resource) => (
          <SearchResultItem
            key={resource.id}
            value={`${resource.group}:${resource.id}`}
            target={resource.target}
            onOpen={() => onOpen(resource.name)}
            onOpenHere={onOpenHere}
            className="items-start min-[769px]:items-center"
          >
            <ResourceResult {...resource} />
          </SearchResultItem>
        ))}
      </CommandGroup>
      {rows.length < total ? (
        <Button
          variant="ghost"
          size="sm"
          className="mx-2 mb-1"
          onKeyDown={keepKeysFromPalette}
          onClick={(event) => {
            // The button goes away: leave focus on the search field.
            focusSearchField(event.currentTarget);
            onShowAll();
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
    </>
  );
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
