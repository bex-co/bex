import { useMemo } from "react";
import { useCachedAgentSessionTurns } from "@/features/agent-sessions/hooks/use-agent-session-turn-meta";

// The conversation owns the network read even when a prompt remounts.
export function useAgentSessionTurnSkills(
  sessionId: string,
  turn: number | null,
) {
  const turns = useCachedAgentSessionTurns(turn === null ? "" : sessionId);

  return useMemo(() => new Map(turns?.map((t) => [t.turn, t.skills])), [turns]);
}
