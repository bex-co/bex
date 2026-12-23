import { useEffect, useMemo, useRef } from "react";
import { useApolloClient, useQuery } from "@apollo/client/react";
import { useKeptAnswer } from "@/common/hooks/use-last-answer";
import {
  AgentSessionDocument,
  AgentSessionQueueDocument,
} from "@/graphql/definitions";
import { useAgentSessionPolling } from "@/features/agent-sessions/hooks/use-agent-session-polling";
import { skipPollWhenHidden } from "@/common/lib/polling";
import { toQueuedMessageViews } from "@/features/agent-sessions/lib/mapper";
import type {
  AgentSessionView,
  QueuedMessageView,
} from "@/features/agent-sessions/types";
import { AGENT_SESSION_ACTIVE_POLL_MS } from "@/features/agent-sessions/hooks/use-agent-sessions";

const NO_MESSAGES: QueuedMessageView[] = [];

/** A session that can hold messages: not archived, not canceled (which clears them). */
export function canHoldQueue(
  session: Pick<AgentSessionView, "phase" | "isArchived">,
): boolean {
  return (
    !session.isArchived &&
    session.phase !== "canceling" &&
    session.phase !== "canceled"
  );
}

/**
 * Live detail polls include the queue. Read that normalized field locally
 * so mutation patches are visible immediately. Only a settled session with
 * messages still waiting needs a faster, independent queue poll (ADR047 D12).
 */
export function useAgentSessionQueue(
  session: AgentSessionView,
): QueuedMessageView[] {
  const queueable = canHoldQueue(session);
  const { data, startPolling, stopPolling } = useKeptAnswer(
    useQuery(AgentSessionQueueDocument, {
      variables: { id: session.id },
      skip: !queueable,
      fetchPolicy:
        !session.isTerminal || session.pendingMessages > 0
          ? "cache-first"
          : "cache-only",
      errorPolicy: "none",
      skipPollAttempt: skipPollWhenHidden,
    }),
  );

  const wire = data?.agentSession?.queuedMessages;
  const messages = useMemo(() => toQueuedMessageViews(wire), [wire]);

  const busy =
    session.isTerminal && (session.pendingMessages > 0 || messages.length > 0);
  useAgentSessionPolling(
    startPolling,
    stopPolling,
    queueable && busy ? AGENT_SESSION_ACTIVE_POLL_MS : 0,
  );

  // A settled session is read at the slow baseline, but this queue is read
  // every few seconds while a message waits. A message leaving the queue then
  // means the dispatcher started its turn: read the session now, or the page
  // says "Completed" with no Stop turn for up to 25 s into that turn (seen on
  // the w22/m403 live check).
  const client = useApolloClient();
  const waiting = messages.length;
  const lastWaiting = useRef({ id: session.id, waiting });
  useEffect(() => {
    const left =
      lastWaiting.current.id === session.id &&
      waiting < lastWaiting.current.waiting;
    lastWaiting.current = { id: session.id, waiting };
    if (!left || !queueable || !session.isTerminal) return;
    void client
      .query({
        query: AgentSessionDocument,
        variables: { id: session.id },
        fetchPolicy: "network-only",
      })
      .catch(() => undefined);
  }, [waiting, queueable, session.id, session.isTerminal, client]);

  return queueable ? messages : NO_MESSAGES;
}
