import { useCallback, useLayoutEffect, useMemo, useRef, useState } from "react";
import { useAgentSessionPolling } from "./use-agent-session-polling";
import { useQuery } from "@apollo/client/react";
import { useKeptAnswer } from "@/common/hooks/use-last-answer";
import { AgentSessionsDocument } from "@/graphql/definitions";
import {
  RESOURCE_POLL_INTERVAL_MS,
  skipPollWhenHidden,
} from "@/common/lib/polling";
import { toAgentSessionViews } from "@/features/agent-sessions/lib/mapper";
import {
  agentSessionArchivedQueryValue,
  type AgentSessionPrState,
  type AgentSessionView,
} from "@/features/agent-sessions/types";
import { useWorkspace } from "@/features/workspaces/context/hooks";

/** Fast cadence while any session is still converging (a live transcript moves). */
export const AGENT_SESSION_ACTIVE_POLL_MS = 5_000;
/** Baseline cadence once every session has settled (out-of-band changes only). */
export const AGENT_SESSION_IDLE_POLL_MS = RESOURCE_POLL_INTERVAL_MS;

export interface UseAgentSessionsOptions {
  /**
   * Poll for out-of-band changes (default `true`). Pass `false` on a secondary
   * consumer mounted alongside a polling one: every `useQuery` gets its own
   * timer, and two timers reschedule off their own responses, so they drift
   * apart into separate round trips instead of deduplicating.
   */
  poll?: boolean;
  /**
   * Archive membership (ADR065 D3): omitted/"false" ⇒ the unarchived working
   * set (the backend default), "archived" (UI) ⇒ "true" (backend) archived only,
   * "all" ⇒ both.
   */
  archived?: "false" | "archived" | "all";
  /** Phase filter (repeatable); omitted ⇒ every phase. */
  phases?: string[];
  /** Exact owner/repository filter; omitted ⇒ every repo. */
  repo?: string;
  /** Tag filter (w21/m258 `tag`); omitted ⇒ every session. */
  tag?: string;
  /** Only the sessions the viewer started (w7/m296, Devin's sidebar default). */
  mine?: boolean;
  /** PR-state filter (w9/m386, repeatable): open|merged|closed; omitted ⇒ any. */
  prStates?: AgentSessionPrState[];
  /** Page size; omitted ⇒ the backend default (50, max 200). */
  limit?: number;
}

export interface UseAgentSessionsResult {
  sessions: AgentSessionView[];
  loading: boolean;
  error: Error | undefined;
  /** Re-run the list now (callers refresh after a create/cancel). */
  refetch: () => Promise<unknown>;
  /**
   * Fetch the next keyset page (cursor = the current last session id) and
   * concatenate it (ADR065 D3). Only meaningful on a non-polling consumer —
   * a poll rewrites the base cache entry back to page one.
   */
  loadMore: () => Promise<void>;
  loadingMore: boolean;
  /** False once a page came back shorter than the page size (the end). */
  hasMore: boolean;
}

/** The backend's default page size (agentsessions defaultListLimit). */
export const AGENT_SESSION_PAGE_SIZE = 50;

/** Keep loader, rail and picker reads on the same Apollo field keys. */
export function agentSessionsVariables(
  ownerId: string | null,
  {
    archived,
    phases,
    repo,
    tag,
    mine,
    prStates,
    limit,
  }: UseAgentSessionsOptions = {},
) {
  return {
    ownerId,
    archived: agentSessionArchivedQueryValue(archived),
    phases: phases?.length ? phases : null,
    repo: repo || null,
    tag: tag || null,
    mine: mine || null,
    prStates: prStates?.length ? prStates : null,
    limit: limit ?? AGENT_SESSION_PAGE_SIZE,
  };
}

/**
 * Reads bex-api's `agentSessions(ownerId)` query and maps each Render-shaped
 * `AgentSession` onto a normalized view (ADR047 D9). Metadata only — the live
 * conversation is NOT polled; it rides the same-origin stream endpoint (t002).
 *
 * Polls at 5s while any session is non-terminal so a running transcript's
 * metadata (phase/turns/PR) converges on its own, then falls back to the baseline once
 * every row is terminal. Scoped to the switcher's selected workspace (mirrors
 * `useDatabases`/`useServices`); `skip` until the workspace resolves, which is
 * also the `!authenticated` guard — the workspace context only resolves for a
 * signed-in caller.
 */
export function useAgentSessions(
  options: UseAgentSessionsOptions = {},
): UseAgentSessionsResult {
  const { currentWorkspaceId } = useWorkspace();
  const resolved = currentWorkspaceId != null;
  const variables = agentSessionsVariables(currentWorkspaceId, options);
  const { limit: effectiveLimit } = variables;
  const {
    data,
    loading,
    error,
    refetch,
    startPolling,
    stopPolling,
    fetchMore,
  } = useKeptAnswer(
    useQuery(AgentSessionsDocument, {
      variables,
      skip: !resolved,
      fetchPolicy: "cache-first",
      errorPolicy: "none",
      skipPollAttempt: skipPollWhenHidden,
    }),
  );

  const sessions = useMemo(
    () => toAgentSessionViews(data?.agentSessions),
    [data?.agentSessions],
  );

  // Keyset pagination (ADR065 D3): cursor = the last item's id; a page shorter
  // than the page size is the end. Exhaustion belongs to the request it was
  // found for, so a filter change (or a page landing after one) never marks
  // another list exhausted.
  const requestKey = JSON.stringify(variables);
  const [loadingMore, setLoadingMore] = useState(false);
  const [exhaustedFor, setExhaustedFor] = useState<string | null>(null);
  const exhausted = exhaustedFor === requestKey;

  // Synced at commit so loadMore stays stable yet pages from the rendered list.
  const sessionsRef = useRef(sessions);
  useLayoutEffect(() => {
    sessionsRef.current = sessions;
  }, [sessions]);
  const loadMore = useCallback(async () => {
    const last = sessionsRef.current.at(-1);
    if (!last) return;
    const key = requestKey;
    setLoadingMore(true);
    try {
      const result = await fetchMore({
        variables: { cursor: last.id },
        updateQuery(previous, { fetchMoreResult }) {
          const seen = new Set(previous.agentSessions.map((s) => s.id));
          return {
            ...previous,
            agentSessions: [
              ...previous.agentSessions,
              ...fetchMoreResult.agentSessions.filter((s) => !seen.has(s.id)),
            ],
          };
        },
      });
      if ((result.data?.agentSessions.length ?? 0) < effectiveLimit) {
        setExhaustedFor(key);
      }
    } finally {
      setLoadingMore(false);
    }
  }, [fetchMore, effectiveLimit, requestKey]);

  // Stay warm until the first response. An empty page is settled too.
  const anyActive = data === undefined || sessions.some((s) => !s.isTerminal);
  const interval = anyActive
    ? AGENT_SESSION_ACTIVE_POLL_MS
    : AGENT_SESSION_IDLE_POLL_MS;
  useAgentSessionPolling(
    startPolling,
    stopPolling,
    resolved && options.poll !== false ? interval : 0,
  );

  return {
    sessions,
    loading: !resolved || loading,
    error,
    refetch,
    loadMore,
    loadingMore,
    hasMore: !exhausted && sessions.length >= effectiveLimit,
  };
}
