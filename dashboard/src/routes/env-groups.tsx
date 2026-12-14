import { useRef, useState, type KeyboardEvent } from "react";
import { EnvGroupsTable } from "@/features/env-groups/components/env-groups-table";
import { useIsHydrated } from "@/common/hooks/use-is-hydrated";
import { Link, createFileRoute, redirect } from "@tanstack/react-router";
import {
  EnvGroupsContentSkeleton,
  EnvGroupsListPageSkeleton,
} from "@/common/components/route-skeletons";
import { AlertTriangle, Layers3, Plus, Search, X } from "lucide-react";
import { requireAuth } from "@/common/lib/auth/auth";
import {
  translatedTitleHead,
  titleLoaderFetchPolicy,
} from "@/common/lib/document-head";
import { prefetchInParallel } from "@/common/lib/prefetch";
import {
  EnvGroupsDocument,
  EnvGroupScopeIndexDocument,
} from "@/graphql/definitions";
import { DashboardLayout } from "@/common/components/dashboard-layout";
import { PageFrame, PageHeader } from "@/common/components/page-frame";
import { useTranslations } from "@/common/hooks/use-translations";
import { Button } from "@/common/components/ui/button";
import { Input } from "@/common/components/ui/input";
import { useEnvGroups } from "@/features/env-groups/hooks/use-env-groups";
import { classifySecretStoreError } from "@/features/services/lib/secret-store";
import { useEnvGroupScopeIndex } from "@/features/env-groups/hooks/use-env-group-scope-index";
import { useWorkspace } from "@/features/workspaces/context/hooks";

export const Route = createFileRoute("/env-groups")({
  staticData: { chrome: true },
  component: EnvGroupsPage,
  pendingComponent: EnvGroupsListPageSkeleton,
  beforeLoad: (ctx) => {
    // The dialog this query opened is Render's page now (w1/m684); the page
    // signs in the same way.
    if (ctx.search.new) throw redirect({ to: "/new/env-group", replace: true });
    requireAuth()(ctx);
  },
  // Warm the list + the scope index (the Environment column) so hover-intent
  // navigation skips the post-click skeleton waterfall.
  loader: ({ context, cause }) => {
    const ownerId = context.workspaceId;
    if (ownerId == null) return;
    const fetchPolicy = titleLoaderFetchPolicy(cause);
    return prefetchInParallel([
      () =>
        context.client.query({
          query: EnvGroupsDocument,
          variables: { ownerId },
          fetchPolicy,
          errorPolicy: "all",
        }),
      () =>
        context.client.query({
          query: EnvGroupScopeIndexDocument,
          variables: { ownerId },
          fetchPolicy,
          errorPolicy: "all",
        }),
    ]);
  },
  // `?new=env-group` opened the create dialog (w3/m705); it is read only to
  // redirect a saved link to the page (above).
  validateSearch: (search: Record<string, unknown>): { new?: "env-group" } => ({
    new: search.new === "env-group" ? "env-group" : undefined,
  }),
  head: ({ match }) => translatedTitleHead("envGroups.pageTitle", match),
});

export function EnvGroupsPage() {
  const hydrated = useIsHydrated();
  const { t } = useTranslations();
  const { currentWorkspaceId } = useWorkspace();
  const { groups, loading, error } = useEnvGroups();
  const scope = useEnvGroupScopeIndex();
  const [searchState, setSearchState] = useState({
    workspaceId: currentWorkspaceId,
    value: "",
  });
  const search =
    searchState.workspaceId === currentWorkspaceId ? searchState.value : "";
  const setSearch = (value: string) =>
    setSearchState({ workspaceId: currentWorkspaceId, value });
  const errorKind = classifySecretStoreError(error);
  const initialLoading = loading && groups.length === 0;
  const normalizedSearch = search.trim().toLocaleLowerCase();
  // Match Render's EnvGroupsForUser search keys: name always, plus id when the
  // query looks like an `evg-` resource id so regular name searches do not
  // accidentally match random characters inside ids (w35/m1086).
  const matchById = normalizedSearch.startsWith("evg-");
  const visibleGroups = normalizedSearch
    ? groups.filter(
        (group) =>
          group.name.toLocaleLowerCase().includes(normalizedSearch) ||
          (matchById &&
            group.id.toLocaleLowerCase().includes(normalizedSearch)),
      )
    : groups;

  // Render's `datatableFilter` `keyboardNavigation: true` (w35/m1086):
  // ArrowDown/ArrowUp step through the rendered rows (wrapping around), Enter
  // opens the highlighted row's link (new tab with Cmd/Ctrl), and blur/focus
  // preserves the highlight while the search query is unchanged.
  const tableContainerRef = useRef<HTMLDivElement | null>(null);
  const lastActiveRef = useRef<{
    listKey: string;
    index: number | undefined;
  }>({ listKey: "", index: undefined });
  const listKey = visibleGroups.map((group) => group.id).join(",");
  const [activeState, setActiveState] = useState<{
    listKey: string;
    index: number | undefined;
  }>({ listKey: "", index: undefined });
  const activeIndex =
    activeState.listKey === listKey &&
    activeState.index !== undefined &&
    activeState.index < visibleGroups.length
      ? activeState.index
      : undefined;

  function handleSearchKeyDown(event: KeyboardEvent<HTMLInputElement>) {
    const count = visibleGroups.length;
    if (count === 0) return;
    if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      event.preventDefault();
      const step = event.key === "ArrowDown" ? 1 : -1;
      const next =
        activeIndex === undefined
          ? step > 0
            ? 0
            : count - 1
          : (activeIndex + step + count) % count;
      setActiveState({ listKey, index: next });
      return;
    }
    if (event.key === "Enter" && activeIndex !== undefined) {
      const link = tableContainerRef.current?.querySelector<HTMLAnchorElement>(
        'tbody tr[data-state="selected"] a',
      );
      if (!link) return;
      event.preventDefault();
      event.stopPropagation();
      if (event.metaKey || event.ctrlKey) {
        window.open(link.href, "_blank", "noopener,noreferrer");
      } else {
        link.click();
      }
    }
  }

  return (
    <DashboardLayout>
      <PageFrame
        header={
          <PageHeader
            title={t("envGroups.pageTitle")}
            description={t("envGroups.pageDescription")}
            actions={<NewEnvGroupButton />}
          />
        }
      >
        {errorKind && groups.length === 0 ? (
          <div className="flex flex-col items-center gap-2 py-12 text-center">
            <AlertTriangle className="size-8 text-destructive" />
            <p className="font-medium">{t(`envGroups.${errorKind}Title`)}</p>
            <p className="text-sm text-muted-foreground">
              {t(`envGroups.${errorKind}Body`)}
            </p>
          </div>
        ) : initialLoading ? (
          <EnvGroupsContentSkeleton />
        ) : groups.length === 0 ? (
          <div className="flex flex-col items-center gap-2 py-12 text-center">
            <Layers3 className="size-8 text-muted-foreground" />
            <p className="font-medium">{t("envGroups.emptyTitle")}</p>
            <p className="max-w-md text-sm text-muted-foreground">
              {t("envGroups.emptyBody")}
            </p>
            <NewEnvGroupButton className="mt-2" />
          </div>
        ) : (
          <div className="space-y-4">
            <div className="flex flex-col gap-2 sm:flex-row sm:items-center">
              <div className="relative max-w-md flex-1">
                <Search className="pointer-events-none absolute left-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" />
                <Input
                  value={search}
                  // Uneditable until handlers attach: a query typed into
                  // the server HTML is wiped by hydration (w4/m219).
                  disabled={!hydrated}
                  onChange={(event) => setSearch(event.target.value)}
                  onKeyDown={handleSearchKeyDown}
                  onFocus={() => {
                    if (
                      lastActiveRef.current.listKey === listKey &&
                      lastActiveRef.current.index !== undefined &&
                      lastActiveRef.current.index < visibleGroups.length
                    ) {
                      setActiveState({
                        listKey,
                        index: lastActiveRef.current.index,
                      });
                    }
                  }}
                  onBlur={() => {
                    lastActiveRef.current = { listKey, index: activeIndex };
                    if (activeIndex !== undefined) {
                      setActiveState({ listKey, index: undefined });
                    }
                  }}
                  placeholder={t("envGroups.searchPlaceholder")}
                  aria-label={t("envGroups.searchLabel")}
                  className="pl-9"
                />
              </div>
              {search ? (
                <Button variant="ghost" size="sm" onClick={() => setSearch("")}>
                  <X /> {t("envGroups.resetSearch")}
                </Button>
              ) : null}
            </div>
            {visibleGroups.length === 0 ? (
              <div className="flex flex-col items-center gap-2 py-12 text-center">
                <Search className="size-8 text-muted-foreground" />
                <p className="font-medium">{t("envGroups.noMatchesTitle")}</p>
                <p className="text-sm text-muted-foreground">
                  {t("envGroups.noMatchesBody")}
                </p>
                <Button
                  variant="outline"
                  size="sm"
                  onClick={() => setSearch("")}
                >
                  {t("envGroups.resetSearch")}
                </Button>
              </div>
            ) : (
              <div ref={tableContainerRef} className="rounded-md border">
                <EnvGroupsTable
                  groups={visibleGroups}
                  scope={scope}
                  activeIndex={activeIndex}
                />
              </div>
            )}
          </div>
        )}
      </PageFrame>
    </DashboardLayout>
  );
}

/** Render's New Environment Group, to its page (`/new/env-group`, w1/m684). */
function NewEnvGroupButton({ className }: { className?: string }) {
  const { t } = useTranslations();
  return (
    <Button asChild size="sm" className={className}>
      <Link to="/new/env-group">
        <Plus />
        {t("envGroups.newButton")}
      </Link>
    </Button>
  );
}
