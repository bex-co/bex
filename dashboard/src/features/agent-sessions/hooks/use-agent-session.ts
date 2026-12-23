import { useEffect, useMemo } from "react";
import { useQuery } from "@apollo/client/react";
import { useKeptAnswer } from "@/common/hooks/use-last-answer";
import { AgentSessionDocument } from "@/graphql/definitions";
import { skipPollWhenHidden } from "@/common/lib/polling";
import { toAgentSessionView } from "@/features/agent-sessions/lib/mapper";
import type { AgentSessionView } from "@/features/agent-sessions/types";
import {
  AGENT_SESSION_ACTIVE_POLL_MS,
  AGENT_SESSION_IDLE_POLL_MS,
} from "@/features/agent-sessions/hooks/use-agent-sessions";

export interface UseAgentSessionResult {
  session: AgentSessionView | null;
  loading: boolean;
  error: Error | undefined;
  /** What is shown is older than a refresh that failed (`useKeptAnswer`). */
  stale: boolean;
  /** Re-read the session now (used after a lifecycle mutation converges). */
  refetch: () => Promise<unknown>;
}

/**
 * Reads bex-api's `agentSession(id)` query for the detail page (ADR047 D9).
 * Metadata only — phase/PR/turns; the conversation column is the m43
 * stream, never polled here. Polls at 5s while the session is non-terminal (or
 * not yet loaded) so the header converges on its own, then drops to the baseline once
 * terminal so an out-of-band change (a teammate cancel) still surfaces.
 */
export function useAgentSession(id: string): UseAgentSessionResult {
  const { data, loading, error, stale, refetch, startPolling } = useKeptAnswer(
    useQuery(AgentSessionDocument, {
      variables: { id },
      skip: !id,
      fetchPolicy: "cache-first",
      errorPolicy: "none",
      skipPollAttempt: skipPollWhenHidden,
    }),
  );

  const session = useMemo(
    () => (data?.agentSession ? toAgentSessionView(data.agentSession) : null),
    [data],
  );

  // A sidebar or tree poll can settle the normalized row before this query
  // receives the matching outcome, retry details and cost. Keep the next
  // fast read until the two states agree. A session the answer does not find
  // (deleted, or not the caller's) has nothing converging, so it reads at the
  // baseline rather than every 5s (w36/m1148).
  const active =
    data === undefined ||
    (session !== null &&
      (!session.isTerminal ||
        (session.outcome != null && session.outcome.state !== session.state)));
  useEffect(() => {
    if (!id) return;
    startPolling(
      active ? AGENT_SESSION_ACTIVE_POLL_MS : AGENT_SESSION_IDLE_POLL_MS,
    );
  }, [active, id, startPolling]);

  return { session, loading, error, stale, refetch };
}
