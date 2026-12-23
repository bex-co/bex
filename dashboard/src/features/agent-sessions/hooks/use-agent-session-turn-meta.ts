import { useMemo } from "react";
import { useQuery } from "@apollo/client/react";
import { useKeptAnswer } from "@/common/hooks/use-last-answer";
import { AgentSessionTurnMetaDocument } from "@/graphql/definitions";
import { useRefetchOnChange } from "@/common/hooks/use-refetch-on-change";
import { skipPollWhenHidden } from "@/common/lib/polling";
import { useAgentSessionPolling } from "@/features/agent-sessions/hooks/use-agent-session-polling";
import { AGENT_SESSION_ACTIVE_POLL_MS } from "@/features/agent-sessions/hooks/use-agent-sessions";
import { toInterruptedTurns } from "@/features/agent-sessions/lib/mapper";
import type { InterruptedTurns } from "@/features/agent-sessions/types";

const NO_TURNS: InterruptedTurns = new Map();

/**
 * Owns the transcript's only turn-metadata request and polling timer.
 * Results and skills read this same query from the cache. Refetch on a
 * turn or sandbox transition even if the stream itself can skip reattaching.
 * A stopped turn's disk may still be saving after the session settles.
 */
export function useAgentSessionTurnMeta(
  sessionId: string,
  settleKey: string | undefined,
  live = false,
) {
  const { data, refetch, startPolling, stopPolling } = useKeptAnswer(
    useQuery(AgentSessionTurnMetaDocument, {
      variables: { id: sessionId },
      skip: !sessionId,
      fetchPolicy: "cache-and-network",
      errorPolicy: "none",
      skipPollAttempt: skipPollWhenHidden,
    }),
  );
  useRefetchOnChange(settleKey, refetch, Boolean(sessionId));

  const turns = data?.agentSessionTranscript.turns;
  const interrupted = useMemo(() => {
    const read = toInterruptedTurns(turns);
    return read.size > 0 ? read : NO_TURNS;
  }, [turns]);

  const saving = useMemo(
    () =>
      [...interrupted.values()].some(
        (turn) => turn.retention.state === "saving",
      ),
    [interrupted],
  );
  useAgentSessionPolling(
    startPolling,
    stopPolling,
    sessionId && (live || saving) ? AGENT_SESSION_ACTIVE_POLL_MS : 0,
  );

  // A checkpoint omits the original prompt on subsequent GETs. Settlement
  // can still change that prompt's warning. Null clears an earlier warning.
  const settledWarnings = useMemo(() => {
    const warnings = new Map<number, string | null>();
    for (const turn of turns ?? []) {
      if (
        turn.transcriptTruncated ||
        (turn.completedAt && !turn.transcriptComplete)
      )
        warnings.set(turn.turn, turn.truncationReason);
      else if (turn.completedAt) warnings.set(turn.turn, null);
    }
    return warnings;
  }, [turns]);

  return { interruptedTurns: interrupted, settledWarnings };
}

/** Subscribers can mount per prompt without issuing another request. */
export function useCachedAgentSessionTurns(id: string) {
  const { data } = useQuery(AgentSessionTurnMetaDocument, {
    variables: { id },
    skip: !id,
    fetchPolicy: "cache-only",
  });
  return data?.agentSessionTranscript.turns;
}
