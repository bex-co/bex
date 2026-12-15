import { useEffect, useMemo, useRef } from "react";
import { useQuery } from "@apollo/client/react";
import { AgentSessionTurnSkillsDocument } from "@/graphql/definitions";

// One subscription for the whole column. Refresh for a new durable turn,
// never because scrolling mounted a previously visible prompt again.
export function useAgentSessionTurnSkills(
  sessionId: string,
  turn: number | null,
) {
  const { data, refetch } = useQuery(AgentSessionTurnSkillsDocument, {
    variables: { id: sessionId },
    skip: !sessionId || turn === null,
    fetchPolicy: "cache-and-network",
    errorPolicy: "all",
  });
  const previous = useRef(turn);
  useEffect(() => {
    if (
      previous.current !== null &&
      turn !== null &&
      turn !== previous.current
    ) {
      void refetch();
    }
    previous.current = turn;
  }, [refetch, turn]);

  return useMemo(
    () =>
      new Map(
        data?.agentSessionTranscript.turns.map((t) => [t.turn, t.skills]),
      ),
    [data],
  );
}
