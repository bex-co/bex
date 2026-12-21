import { createFileRoute } from "@tanstack/react-router";
import { AgentsPageSkeleton } from "@/common/components/detail-skeletons";
import { requireAuth } from "@/common/lib/auth/auth";
import { requireAgentsFeature } from "@/common/lib/growthbook/require-agents-feature";
import {
  translatedTitleHead,
  titleLoaderFetchPolicy,
} from "@/common/lib/document-head";
import { prefetchInParallel } from "@/common/lib/prefetch";
import {
  agentSessionsPageMode,
  mentionEditorChunk,
} from "@/features/agent-sessions/lib/client-chunks";
import { AgentSessionsDocument } from "@/graphql/definitions";
import { agentSessionsVariables } from "@/features/agent-sessions/hooks/use-agent-sessions";
import { sidebarSessionsVariables } from "@/features/agent-sessions/hooks/use-sidebar-sessions";
import { AgentSessionsPageContent } from "@/features/agent-sessions/pages/agent-sessions-page";
import {
  parseAgentSessionArchivedFilter,
  parseAgentSessionPhase,
  parseAgentSessionPrState,
  type AgentSessionListSearch,
} from "@/features/agent-sessions/types";

export interface AgentsSearch extends AgentSessionListSearch {
  /** Legacy pane selector; accepted so saved `?view=list` URLs keep working. */
  view?: "list";
}

export const Route = createFileRoute("/agents")({
  staticData: { chrome: true },
  component: AgentSessionsPage,
  pendingComponent: AgentSessionsPendingPage,
  beforeLoad: ({ context, location }) => {
    requireAuth()({ context, location });
    return requireAgentsFeature()({ context });
  },
  // Prefetch the requested working set on hover-intent so `/agents` mounts warm
  // (same pattern as `/` and `/blueprints`). Variables match the list hooks'
  // exactly: the rail's page, which the composer shares (w36/m1149), and on
  // the history page its archive/phase/tag/PR-state filters and default page
  // size.
  loaderDeps: ({ search }) => ({
    archived: search.archived,
    phase: search.phase,
    tag: search.tag,
    prState: search.prState,
  }),
  loader: ({ context, cause, deps }) => {
    const composer = agentSessionsPageMode(deps) === "composer";
    if (composer && typeof window !== "undefined") {
      void mentionEditorChunk.preload();
    }
    const ownerId = context.workspaceId;
    if (ownerId == null) return;
    const read =
      (
        variables: ReturnType<typeof agentSessionsVariables>,
        fetchPolicy: "cache-first" | "network-only",
      ) =>
      () =>
        context.client.query({
          query: AgentSessionsDocument,
          variables,
          fetchPolicy,
          errorPolicy: "none",
        });
    return prefetchInParallel([
      // From the cache when it holds the page: the rail stays mounted across
      // `/agents*` and polls it, so a filter change or a step back from a
      // session would only ask for it again.
      read(sidebarSessionsVariables(ownerId), "cache-first"),
      // Only the history page needs its own filtered, paginated request.
      ...(composer
        ? []
        : [
            read(
              agentSessionsVariables(ownerId, {
                archived: deps.archived,
                phases: deps.phase ? [deps.phase] : undefined,
                tag: deps.tag,
                prStates: deps.prState ? [deps.prState] : undefined,
              }),
              titleLoaderFetchPolicy(cause),
            ),
          ]),
    ]);
  },
  // `?view=list` is a compatibility no-op now that creation and history share
  // one page. `?archived=archived|all` widens the default unarchived working set
  // (ADR065 D3 — the sidebar's Archived entry targets `?archived=archived`);
  // legacy `?archived=true` is still accepted for old links and maps to "archived".
  // `?phase=` is still honored if linked; the page no longer offers a dropdown.
  // `?prState=open|merged|closed` is the list's PR-state filter.
  // A rejected value is undefined, not omitted: the router merges this over the
  // raw search, so `?phase=bogus` would otherwise reach the list query (w5/100).
  validateSearch: (search: Record<string, unknown>): AgentsSearch => ({
    view: search.view === "list" ? "list" : undefined,
    archived: parseAgentSessionArchivedFilter(search.archived),
    phase: parseAgentSessionPhase(search.phase),
    tag: typeof search.tag === "string" && search.tag ? search.tag : undefined,
    prState: parseAgentSessionPrState(search.prState),
  }),
  head: ({ match }) => translatedTitleHead("agentSessions.pageTitle", match),
});

/**
 * The `/agents` page (ADR047 D9): a prompt workspace. The unarchived working
 * set lives only in the ONE dashboard rail (`AgentSessionsNavSection`,
 * w5/m64); explicit Archived/All/phase URLs swap the composer for the wider
 * history view. This page renders no sidebar of its own.
 */
function AgentSessionsPage() {
  const { archived, phase, tag, prState } = Route.useSearch();
  return (
    <AgentSessionsPageContent
      archived={archived}
      phase={phase}
      tag={tag}
      prState={prState}
    />
  );
}

function AgentSessionsPendingPage() {
  const search = Route.useSearch();
  return <AgentsPageSkeleton mode={agentSessionsPageMode(search)} />;
}
