import { RefreshErrorNotice } from "@/common/components/refresh-error-notice";
import { PageScroll } from "@/common/components/page-frame";
import type { ApolloClient } from "@apollo/client";
import { useMemo, useState } from "react";
import { createFileRoute, Link } from "@tanstack/react-router";
import { ArrowLeft } from "lucide-react";
import { requireAuth } from "@/common/lib/auth/auth";
import { requireAgentsFeature } from "@/common/lib/growthbook/require-agents-feature";
import { useLoaderErrorRetry } from "@/common/hooks/use-loader-error-retry";
import {
  loadRouteResource,
  routeResourceTitle,
  titleHead,
  titleLoaderErrorPolicy,
  titleLoaderFetchPolicy,
  translatedText,
} from "@/common/lib/document-head";
import { DashboardLayout } from "@/common/components/dashboard-layout";
import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from "@/common/components/ui/card";
import { Skeleton } from "@/common/components/ui/skeleton";
import { useTranslations } from "@/common/hooks/use-translations";
import { mutationErrorMessage } from "@/common/lib/graphql-error";
import { useAgentSession } from "@/features/agent-sessions/hooks/use-agent-session";
import { useAgentSessionTree } from "@/features/agent-sessions/hooks/use-agent-session-tree";
import { AgentsPanel } from "@/features/agent-sessions/components/agents-panel";
import {
  descendantsOf,
  sessionTreeId,
  directChildren,
  showAgentsPanel,
} from "@/features/agent-sessions/lib/lineage";
import {
  agentSessionDisplayName,
  agentSessionNameSource,
} from "@/features/agent-sessions/lib/mapper";
import { SessionChatColumn } from "@/features/agent-sessions/components/session-chat-column";
import { ConversationSkeleton } from "@/features/agent-sessions/components/conversation-skeleton";
import { SteeringComposerSkeleton } from "@/features/agent-sessions/components/steering-composer-skeleton";
import type { ConversationChatHandle } from "@/features/agent-sessions/components/session-conversation";
import {
  parseAgentSessionArchivedFilter,
  parseAgentSessionPhase,
  type AgentSessionArchivedFilter,
  type AgentSessionPhase,
} from "@/features/agent-sessions/types";
import { conversationChunk } from "@/features/agent-sessions/lib/client-chunks";

/**
 * Warms a workspace's agent capabilities from the loader. The warmer and the
 * session's document load on demand, so neither sits in the client entry
 * chunk the route's loader belongs to (w36/m1146); a chunk that fails to load
 * leaves the read to the page's own query, as a failed read does.
 */
function warmCapabilities(
  client: Pick<ApolloClient, "query">,
  ownerId: string,
): Promise<void> {
  return import("@/features/agent-sessions/hooks/use-agent-session-capabilities")
    .then(({ warmAgentSessionCapabilities }) =>
      warmAgentSessionCapabilities(client, ownerId),
    )
    .catch(() => undefined);
}

interface AgentSessionDetailSearch {
  fromArchived?: AgentSessionArchivedFilter;
  fromPhase?: AgentSessionPhase;
}

// The agent-session detail page (ADR047 § D9), restructured into ONE full-page
// Devin-style chat (w3/m44): a left sessions sidebar + a chat column whose whole
// main pane is the scrollable conversation, with the header on top and the
// state-routed composer docked at the bottom. The conversation IS the page
// (w5/m65) — there is no side panel or inline PR card, and a session's draft
// PR (when the agent opened one) is the header's `#N` badge.
// Metadata (header/PR/failure) comes from phase-aware GraphQL polling and the
// conversation rides the m43 stream — the two degrade independently.
export const Route = createFileRoute("/agents_/$agentSessionId")({
  staticData: { chrome: true },
  component: AgentSessionDetailPage,
  // A DEDICATED pending component (layout shell + skeleton, NO conversation
  // column) — the frame still shows during the blocking title load with no white
  // flash, but the `useChat` stream column must NOT mount during pending: reusing
  // the full page as its own pendingComponent mounted the column twice (pending +
  // real), firing two resume stream GETs and doubling the transcript (w3/m44).
  pendingComponent: AgentSessionDetailPending,
  pendingMs: 0,
  beforeLoad: ({ context, location }) => {
    requireAuth()({ context, location });
    return requireAgentsFeature()({ context });
  },
  validateSearch: (
    search: Record<string, unknown>,
  ): AgentSessionDetailSearch => ({
    fromArchived: parseAgentSessionArchivedFilter(search.fromArchived),
    fromPhase: parseAgentSessionPhase(search.fromPhase),
  }),
  // Title loader, the shape every other detail route uses: the tab used to read
  // the constant "Session" for every session at once, so two open sessions were
  // indistinguishable in the tab strip (w1/m90 t004). The select keeps only the
  // bounded name fields — the query still reads the whole session into Apollo's
  // cache, but the router's own dehydrated payload has no business carrying a
  // second copy of a prompt that runs to 100k chars.
  loader: async ({ context, params, cause }) => {
    if (typeof window !== "undefined") void conversationChunk.preload();
    let failed = false;
    let ownerId: string | null = null;
    // The header offers its Terminal once its workspace's capabilities say
    // this deployment serves one (ADR054 D10). Warmed here, the read is in the
    // cache the SSR pass and hydration render from, so the button paints with
    // Files and Connect instead of arriving between them when a client query
    // answers (w10/059). A session is usually the selected workspace's, so
    // that read starts beside the session's; another workspace's session
    // warms its own owner's once the session names it.
    const selected = context.workspaceId;
    const warming = selected
      ? [warmCapabilities(context.client, selected)]
      : [];
    const result = await loadRouteResource(
      async () => {
        const { AgentSessionDocument } =
          await import("@/graphql/documents/AgentSessionDocument");
        const answer = await context.client.query({
          query: AgentSessionDocument,
          variables: { id: params.agentSessionId },
          fetchPolicy: titleLoaderFetchPolicy(cause),
          errorPolicy: titleLoaderErrorPolicy(cause),
        });
        failed = answer.error != null;
        ownerId = answer.data?.agentSession?.ownerId ?? null;
        return answer;
      },
      (data) =>
        data?.agentSession?.id
          ? agentSessionNameSource(data.agentSession)
          : null,
    );
    if (ownerId && ownerId !== selected) {
      warming.push(warmCapabilities(context.client, ownerId));
    }
    await Promise.all(warming);
    // A refused read (an unknown or foreign id answers FORBIDDEN) leaves a null
    // session in Apollo's cache without its error, so a cache-served re-run
    // read "no error" and titled the tab "Page not found" while the body said
    // it couldn't load. Only an answer that said NOT_FOUND is not found here
    // (w4/523), and a refusal titles the tab as the body reads it: an error,
    // not the resource pages' Access denied (w3/m706).
    return result.state === "forbidden" ||
      (result.state === "not-found" && !failed)
      ? { state: "error" as const }
      : result;
  },
  head: ({ loaderData, match }) =>
    titleHead(
      routeResourceTitle(loaderData, (session) => [
        agentSessionDisplayName(
          session,
          translatedText("agentSessions.untitled"),
        ).text,
        translatedText("agentSessions.detailTitle"),
      ]),
      match,
    ),
});

function AgentSessionDetailPage() {
  const { t } = useTranslations();
  const { agentSessionId } = Route.useParams();
  const { fromArchived, fromPhase } = Route.useSearch();
  const { session, loading, error, stale, refetch } =
    useAgentSession(agentSessionId);
  // A dehydrated title-loader failure (bex-api rolling during SSR) otherwise
  // pins the tab on "Couldn't load" until a manual reload — same self-heal every
  // other loader-bearing detail route mounts.
  useLoaderErrorRetry(Route.useLoaderData(), agentSessionId);
  const tree = useAgentSessionTree(sessionTreeId(session));
  const children = useMemo(
    () => directChildren(tree.sessions, agentSessionId),
    [tree.sessions, agentSessionId],
  );
  const descendants = useMemo(
    () => descendantsOf(tree.sessions, agentSessionId),
    [tree.sessions, agentSessionId],
  );
  const [chat, setChat] = useState<ConversationChatHandle | null>(null);

  return (
    <DashboardLayout>
      <div className="flex min-h-0 flex-1">
        <div className="flex min-w-0 flex-1 flex-col">
          {loading && !session ? <DetailSkeleton /> : null}
          {/* No session and nothing in flight is a failed read even without
              an error: the cache keeps a refused read's null session but not
              its error, and the content area stayed empty until the next
              poll, ~5 s later (w4/523). */}
          {!loading && !session ? (
            <LoadErrorState
              message={
                error
                  ? mutationErrorMessage(error, t("common.loadErrorRetry"))
                  : t("common.loadErrorRetry")
              }
            />
          ) : null}
          {stale ? (
            <RefreshErrorNotice className="m-3 shrink-0" onRetry={refetch} />
          ) : null}
          {session ? (
            <SessionChatColumn
              childSessions={children}
              agentsPanel={
                showAgentsPanel(session, descendants) ? (
                  <AgentsPanel
                    descendants={descendants}
                    parentSessionId={session.parentSessionId}
                    loading={tree.loading}
                  />
                ) : null
              }
              session={session}
              chat={chat}
              onChatStateChange={setChat}
              onChanged={() => refetch()}
              backSearch={{ archived: fromArchived, phase: fromPhase }}
            />
          ) : null}
        </div>
      </div>
    </DashboardLayout>
  );
}

// The pending frame: layout shell (the rail comes from DashboardLayout) +
// skeleton, but deliberately NO SessionConversation (no useChat/stream mount)
// so navigating in doesn't fire a duplicate resume stream fetch before the
// real page mounts (w3/m44).
function AgentSessionDetailPending() {
  return (
    <DashboardLayout>
      <div className="flex min-w-0 min-h-0 flex-1 flex-col">
        <DetailSkeleton />
      </div>
    </DashboardLayout>
  );
}

function DetailSkeleton() {
  return (
    <div
      aria-hidden="true"
      className="flex min-h-0 flex-1 flex-col"
      data-route-skeleton="agent-session-detail"
      data-testid="agent-session-detail-skeleton"
    >
      {/* Keep this frame aligned with SessionDetailHeader's spacing: compact
          two-line metadata at the left, actions at the right, and the
          mobile-only back control. */}
      <div
        data-skeleton-region="session-header"
        className="bg-background/95 supports-backdrop-filter:bg-background/60 flex shrink-0 items-center gap-3 border-b px-4 py-2 backdrop-blur"
      >
        <Skeleton className="size-9 shrink-0 rounded-md lg:hidden" />
        <div className="min-w-0 flex-1">
          {/* The phase chip is a 22px Badge (border + py-0.5 + a 16px text-xs
              line) and the meta row a 16px text-xs line: the bars sit in
              boxes of those heights so the header doesn't shift on load. */}
          <div className="flex items-center gap-2">
            <Skeleton className="h-[1.375rem] w-20 rounded-md" />
            <Skeleton className="h-4 w-40 max-w-[45vw]" />
          </div>
          <div className="mt-0.5 flex h-4 items-center gap-3">
            <Skeleton className="h-3 w-24" />
            <Skeleton className="h-3 w-16" />
            <Skeleton className="h-3 w-12" />
            {/* The session's model (w10/m516) */}
            <Skeleton className="h-3 w-24" />
            {/* Its sandbox template and size (w10/m519) */}
            <Skeleton className="h-3 w-40" />
            {/* SessionModelCost (ADR091 D6) */}
            <Skeleton className="h-3 w-14" />
          </div>
        </div>
        <Skeleton className="h-8 w-20 shrink-0 rounded-md" />
      </div>

      {/* The same ConversationSkeleton every transient state between here and
          the real transcript reuses (session-conversation.tsx,
          session-chat-column.tsx, session-conversation-impl.tsx). */}
      <div
        data-skeleton-region="conversation"
        className="min-h-0 flex-1 overflow-hidden"
      >
        <div className="mx-auto w-full max-w-3xl px-4 py-3">
          <ConversationSkeleton />
        </div>
      </div>

      <SteeringComposerSkeleton />
    </div>
  );
}

function LoadErrorState({ message }: { message: string }) {
  const { t } = useTranslations();
  return (
    <PageScroll>
      <div className="mx-auto w-full max-w-3xl space-y-4">
        <Link
          to="/agents"
          className="text-muted-foreground hover:text-foreground inline-flex items-center gap-1.5 text-sm"
        >
          <ArrowLeft className="size-4" />
          {t("agentSessions.backToList")}
        </Link>
        <Card>
          <CardHeader>
            <CardTitle className="text-base">
              {t("agentSessions.detailErrorTitle")}
            </CardTitle>
          </CardHeader>
          <CardContent>
            <p className="text-muted-foreground text-sm">{message}</p>
          </CardContent>
        </Card>
      </div>
    </PageScroll>
  );
}
