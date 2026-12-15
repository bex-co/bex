import { useCachedAgentSessionTurns } from "@/features/agent-sessions/hooks/use-agent-session-turn-meta";

/** The latest turn's structured-output state (ADR094 D5). */
export interface AgentSessionTurnResult {
  turn: number;
  /** JSON text of the last valid result the agent saved, final or not. */
  result: string;
  /** The agent declared the result final (it becomes `outcome.result`). */
  final: boolean;
}

/** The current draft or final value from the conversation's shared read. */
export function useAgentSessionTurnResult(
  id: string,
): AgentSessionTurnResult | null {
  const turns = useCachedAgentSessionTurns(id);
  const latest = turns?.at(-1);
  if (!latest || latest.result == null) return null;
  return {
    turn: latest.turn,
    result: latest.result,
    final: latest.resultFinal,
  };
}
