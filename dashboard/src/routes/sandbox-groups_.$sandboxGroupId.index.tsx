import { createFileRoute } from "@tanstack/react-router";
import { SandboxesPageSkeleton } from "@/features/sandbox-group-pages/components/group-page-skeletons";
import { SandboxesPage } from "@/features/sandbox-group-pages/components/sandboxes-page";
import {
  isSandboxDrawerTab,
  type SandboxDrawerTab,
} from "@/features/sandbox-group-pages/lib/drawer-tabs";
import { sandboxGroupPageHead } from "@/features/sandbox-group-pages/lib/page-head";
import {
  SANDBOX_ID,
  warmSandboxDetails,
} from "@/features/sandbox-group-pages/lib/warm-sandbox-details";
import {
  parseDatastoreLogSearch,
  type DatastoreLogSearch,
} from "@/features/logs/lib/datastore-log-search";
import { logRangeToSearch } from "@/features/logs/lib/log-range";

export interface SandboxesSearch extends DatastoreLogSearch {
  /** The sandbox whose drawer is open. */
  sandbox?: string;
  /** The drawer's tab; Events when absent or unknown. */
  tab?: SandboxDrawerTab;
  /** The event the drawer's Events tab focuses, Render's `?event=`, which a
   *  failed snapshot's View in timeline links to (w8-routine/520). */
  event?: string;
}

/** The Logs tab's keys, cleared: a newly opened sandbox starts on its own. */
const NO_LOG_SEARCH: DatastoreLogSearch = parseDatastoreLogSearch({});

/**
 * A sandbox group's index is its Sandboxes list, as Render's
 * `/sandbox-group/<id>` is (w1/m658); `?sandbox=<sbx-…>&tab=<tab>` opens a
 * sandbox's drawer on a tab, as Render's `sandboxes/<id>/<tab>` does, and
 * `&event=<id>` its Events tab on that event; another tab, another sandbox
 * or closing the drawer drops it, as Render's do. The Logs tab keeps its
 * range, search and level in the log keys the datastore Logs pages use,
 * Render's `r`, `l` and `q` read as aliases (w1/m757).
 */
export const Route = createFileRoute("/sandbox-groups_/$sandboxGroupId/")({
  head: sandboxGroupPageHead("sandboxGroupPages.navSandboxes"),
  component: RouteComponent,
  pendingComponent: SandboxesPageSkeleton,
  // A direct load of an open drawer warms its sandbox, so the SSR pass and
  // hydration paint that sandbox, not a running one's frame (w1/m757 t009).
  // In-page changes (a row, a tab, a range) re-run this as `stay` and leave
  // the read to the drawer.
  loader: ({ context, params, location, cause }) => {
    const sandbox = (location.search as { sandbox?: unknown }).sandbox;
    if (cause === "stay") return;
    if (typeof sandbox !== "string" || !SANDBOX_ID.test(sandbox)) return;
    return warmSandboxDetails(context.client, sandbox, params.sandboxGroupId);
  },
  validateSearch: (search: Record<string, unknown>): SandboxesSearch => ({
    ...parseDatastoreLogSearch(search),
    sandbox:
      typeof search.sandbox === "string" && SANDBOX_ID.test(search.sandbox)
        ? search.sandbox
        : undefined,
    tab: isSandboxDrawerTab(search.tab) ? search.tab : undefined,
    event:
      typeof search.event === "string" && search.event !== ""
        ? search.event
        : undefined,
  }),
});

function RouteComponent() {
  const search = Route.useSearch();
  const navigate = Route.useNavigate();
  const tabKey = (tab?: SandboxDrawerTab) => (tab === "events" ? undefined : tab);
  return (
    <SandboxesPage
      openSandboxId={search.sandbox}
      openTab={search.tab ?? "events"}
      openEvent={search.event}
      // Another sandbox starts on its own range; a tab of the open one keeps
      // the Logs tab's.
      onOpen={(sandbox, tab) =>
        void navigate({
          search: (prev) =>
            prev.sandbox === sandbox
              ? { ...prev, tab: tabKey(tab), event: undefined }
              : {
                  ...NO_LOG_SEARCH,
                  sandbox,
                  tab: tabKey(tab),
                  event: undefined,
                },
        })
      }
      onClose={() =>
        void navigate({
          search: {
            ...NO_LOG_SEARCH,
            sandbox: undefined,
            tab: undefined,
            event: undefined,
          },
        })
      }
      logs={{
        search,
        onChange: (patch) =>
          void navigate({ search: (prev) => ({ ...prev, ...patch }), replace: true }),
        // Render's onViewLogs: the Logs tab on the command's run.
        onView: (range) =>
          void navigate({
            search: (prev) => ({
              ...prev,
              ...logRangeToSearch(range),
              contextLine: undefined,
              tab: "logs",
              event: undefined,
            }),
          }),
      }}
    />
  );
}
