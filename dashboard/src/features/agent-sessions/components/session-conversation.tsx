import { useCallback, useEffect, useRef, type ReactNode } from "react";
import { conversationChunk } from "@/features/agent-sessions/lib/client-chunks";
import { useTranslations } from "@/common/hooks/use-translations";
import { ConversationSkeleton } from "@/features/agent-sessions/components/conversation-skeleton";
import { useAgentSessionMutations } from "@/features/agent-sessions/hooks/use-agent-session-mutations";
import { useAgentSessionTurnMeta } from "@/features/agent-sessions/hooks/use-agent-session-turn-meta";
import type { MintedTicket } from "@/features/agent-sessions/lib/transport";
import type { ConversationChatHandle } from "@/features/agent-sessions/components/session-conversation-impl";
import type { ConversationState } from "@/features/agent-sessions/lib/conversation-state";
import type { AgentSessionPhase } from "@/features/agent-sessions/types";

export type { ConversationChatHandle };

// The stream transport stays in the client chunk. A hover can warm the code
// without minting a short-lived ticket for a conversation nobody has opened.

export interface SessionConversationProps {
  sessionId: string;
  isTerminal: boolean;
  phase: AgentSessionPhase;
  /** "Attach target changed" signal — re-attaches in place; see the impl prop. */
  attachSignal?: string;
  paused?: boolean;
  /** Report stream health to the detail page. */
  onChatStateChange?: (handle: ConversationChatHandle | null) => void;
  onConversationStateChange?: (state: ConversationState) => void;
  /** Inline transcript footer (draft-PR card + failure callout) — see impl. */
  footer?: ReactNode;
  /** Phase-derived terminal status label rendered once the transcript settles. */
  terminalLabel?: string;
}

export function SessionConversation({
  sessionId,
  isTerminal,
  phase,
  attachSignal,
  paused,
  onChatStateChange,
  onConversationStateChange,
  footer,
  terminalLabel,
}: SessionConversationProps) {
  const { t } = useTranslations();
  const { attach } = useAgentSessionMutations();
  // The turns Stop turn ended (ADR047 D12), marked in the transcript. Read here,
  // beside the other Apollo hooks, so the stream-only impl stays GraphQL-free.
  const { interruptedTurns, settledWarnings } = useAgentSessionTurnMeta(
    sessionId,
    attachSignal,
    !isTerminal,
  );
  const mint = useCallback(async (): Promise<MintedTicket> => {
    const minted = await attach(sessionId);
    if (!minted.ticket)
      throw new Error("attachAgentSession returned no ticket");
    return { ticket: minted.ticket, streamUrl: minted.streamUrl };
  }, [attach, sessionId]);

  // A cold mount starts the first attach alongside the module request. Keep
  // the promise local to this instance, including during StrictMode replay.
  const initial = useRef<{
    sessionId: string;
    signal?: string;
    started: number;
    ticket: Promise<MintedTicket>;
  } | null>(null);
  useEffect(() => {
    if (paused) {
      initial.current = null;
      return;
    }
    if (conversationChunk.ready()) return;
    if (
      initial.current?.sessionId === sessionId &&
      initial.current.signal === attachSignal
    )
      return;
    const ticket = mint();
    // A rejection can arrive before the chunk or after unmount. The first
    // connect still receives the original rejection for its normal error UI.
    void ticket.catch(() => undefined);
    initial.current = {
      sessionId,
      signal: attachSignal,
      started: Date.now(),
      ticket,
    };
  }, [paused, sessionId, attachSignal, mint]);

  const mintTicket = useCallback(() => {
    const first = initial.current;
    initial.current = null;
    // Leave room for the first GET within the 90-second ticket lifetime.
    if (
      first &&
      first.sessionId === sessionId &&
      first.signal === attachSignal &&
      Date.now() - first.started < 80_000
    ) {
      return first.ticket;
    }
    return mint();
  }, [mint, sessionId, attachSignal]);

  return (
    <conversationChunk.Component
      fallback={
        <div
          role="status"
          aria-label={t("agentSessions.conversationLoading")}
          className="min-h-0 flex-1 overflow-y-auto"
        >
          <div className="mx-auto w-full max-w-3xl px-4 py-3">
            <ConversationSkeleton />
          </div>
        </div>
      }
      sessionId={sessionId}
      isTerminal={isTerminal}
      phase={phase}
      attachSignal={attachSignal}
      paused={paused}
      mintTicket={mintTicket}
      onChatStateChange={onChatStateChange}
      onConversationStateChange={onConversationStateChange}
      footer={footer}
      terminalLabel={terminalLabel}
      interruptedTurns={interruptedTurns}
      settledWarnings={settledWarnings}
    />
  );
}
