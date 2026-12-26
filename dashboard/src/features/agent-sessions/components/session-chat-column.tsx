import { useCallback, useState, type ReactNode } from "react";
import { Hourglass, Loader2 } from "lucide-react";
import { useTranslations } from "@/common/hooks/use-translations";
import { SessionDetailHeader } from "@/features/agent-sessions/components/session-detail-header";
import { DeliveryNoteCallout } from "@/features/agent-sessions/components/delivery-note-callout";
import { StructuredResultCallout } from "@/features/agent-sessions/components/structured-result-callout";
import { SessionSpendNote } from "@/features/agent-sessions/components/session-spend-note";
import { FailureCallout } from "@/features/agent-sessions/components/failure-callout";
import { SteeringComposer } from "@/features/agent-sessions/components/steering-composer";
import { QueuedMessageList } from "@/features/agent-sessions/components/queued-messages";
import { useAgentSessionQueue } from "@/features/agent-sessions/hooks/use-agent-session-queue";
import { SessionConversation } from "@/features/agent-sessions/components/session-conversation";
import type { ConversationChatHandle } from "@/features/agent-sessions/components/session-conversation";
import { ConversationSkeleton } from "@/features/agent-sessions/components/conversation-skeleton";
import { ChildSessionCards } from "@/features/agent-sessions/components/child-session-cards";
import { SandboxWaitStatus } from "@/features/agent-sessions/components/sandbox-wait-status";
import type {
  AgentSessionListSearch,
  AgentSessionView,
} from "@/features/agent-sessions/types";
import {
  deriveConversationState,
  type ConversationState,
} from "@/features/agent-sessions/lib/conversation-state";

export interface SessionChatColumnProps {
  session: AgentSessionView;
  chat: ConversationChatHandle | null;
  onChatStateChange: (handle: ConversationChatHandle | null) => void;
  onChanged: () => void | Promise<unknown>;
  backSearch?: AgentSessionListSearch;
  /** The sessions this one spawned, oldest first (ADR102); cards in the transcript. */
  childSessions?: readonly AgentSessionView[];
  /** The Agents panel, passed only for a session in a lineage. */
  agentsPanel?: ReactNode;
}

/**
 * The agent-session chat column: header (top) + scrollable transcript + docked
 * composer (ADR047 D9, w3/m44). Two w2/m64 behaviors live here:
 *
 * - **Provisioning gate.** The conversation stream needs a sandbox to attach to.
 *   A brand-new session (or one whose sandbox failed to come up) has none yet, so
 *   the attach-ticket verb would 409 NOT_ATTACHABLE — mounting the stream there
 *   would render a spurious error. Until a sandbox id appears (via the header's
 *   phase polling) a placeholder is shown instead: a provisioning spinner while
 *   non-terminal (or, while the sandbox pool is full, how long the turn has
 *   waited for a machine: w10/m497), or just the failure/PR footer once
 *   terminal.
 * - **Optimistic redispatch echo.** The idle→redispatch steer path echoes while
 *   provisioning. It hides as soon as the durable turn count advances; gateway
 *   replay then projects the persisted prompt as a `data-user-prompt` part.
 *   A message sent while a turn runs is queued instead (ADR047 D12): it shows
 *   in the queue list above the composer, never as an echo.
 */
export function SessionChatColumn({
  session,
  chat,
  onChatStateChange,
  onChanged,
  backSearch,
  childSessions,
  agentsPanel,
}: SessionChatColumnProps) {
  const { t } = useTranslations();
  const [opened, setOpened] = useState<{
    sessionId: string;
    state: ConversationState;
  }>();
  const reportState = useCallback(
    (state: ConversationState) => {
      setOpened({ sessionId: session.id, state });
    },
    [session.id],
  );
  const transportState =
    opened?.sessionId === session.id ? opened.state : undefined;
  // The messages waiting behind the running turn (ADR047 D12): listed above the
  // composer, which also needs to know a send would join them.
  const queuedMessages = useAgentSessionQueue(session);

  const provisioningWithoutSandbox =
    !session.sandboxId &&
    !session.isFinished &&
    (session.phase === "creating" ||
      session.phase === "redispatching" ||
      session.phase === "resuming");

  // Visibility is DERIVED, not cleared via an effect: the echo hides once the new
  // turn is recorded (turns advanced past the submit-time count) and the
  // conversation is attachable again, by which point replay carries the durable
  // prompt. It must not key on a live sandbox: an idle session's sandbox closes
  // after 5m (w6/m563) and clears sandboxId, which would bring the echo back as a
  // duplicate of the replayed prompt.
  const [pendingSteer, setPendingSteer] = useState<{
    prompt: string;
    atTurns: number;
  } | null>(null);
  const showPendingSteer =
    pendingSteer !== null &&
    !(session.turns > pendingSteer.atTurns && !provisioningWithoutSandbox);

  // Phase-derived terminus label (finished / error / canceled) — only a
  // terminal session shows it (the impl gates on isTerminal + settled).
  const terminalLabel =
    session.phase === "completed"
      ? t("agentSessions.terminalStatus.completed")
      : session.phase === "failed"
        ? t("agentSessions.terminalStatus.failed")
        : session.phase === "canceled"
          ? t("agentSessions.terminalStatus.canceled")
          : undefined;

  // Inline transcript footer: the optimistic echo (if pending) and the failure
  // callout (with a Retry action, if the session failed) — both read as part of
  // the conversation flow rather than side cards. The draft-PR card that used to
  // close this footer was removed in w5/m65: a PR is now opt-in, and when there
  // is one the header's `#N` badge already links it.
  const footer = (
    <>
      {showPendingSteer ? (
        <OptimisticUserBubble text={pendingSteer.prompt} />
      ) : null}
      <ChildSessionCards childSessions={childSessions ?? []} />
      <StructuredResultCallout session={session} />
      <SessionSpendNote session={session} />
      <FailureCallout session={session} onRetried={onChanged} />
      <DeliveryNoteCallout session={session} />
    </>
  );

  // Attachable = a live sandbox to splice, a finished (terminal)
  // session replaying through an ADR065 D2 replay-only ticket, or one with an
  // established transcript once provisioning has settled. While a non-terminal
  // session is creating, redispatching, or resuming without a sandbox, keep the
  // provisioning fallback so attach-ticket failures never surface as a false
  // "stream unavailable" error (w5/m78 t003).
  const attachable =
    Boolean(session.sandboxId) ||
    session.isFinished ||
    (session.turns >= 2 && !provisioningWithoutSandbox);
  const provisioningStatus =
    attachable || session.isTerminal ? null : (
      <div
        role="status"
        className="text-muted-foreground flex items-center gap-2 text-sm"
      >
        {session.waitingFor ? (
          <>
            <Hourglass aria-hidden className="size-4 shrink-0" />
            <SandboxWaitStatus session={session} />
          </>
        ) : (
          <>
            <Loader2 aria-hidden className="size-4 shrink-0 animate-spin" />
            {t("agentSessions.provisioning")}
          </>
        )}
      </div>
    );
  const conversationState = attachable
    ? (transportState ?? "not-started")
    : deriveConversationState({
        phase: session.phase,
        isTerminal: session.isTerminal,
      });
  // Keep the transcript and its checkpoint through a steer's temporary gap
  // between sandboxes. A first visit still waits for an attachable session.
  const conversation =
    attachable || transportState !== undefined ? (
      <SessionConversation
        // Keyed ONLY on the session id (not turns/sandbox), so the transcript store
        // instance is stable across the session's lifecycle — no remount on a
        // follow-up/sandbox-swap/settle. Those transitions ride `attachSignal`
        // instead, driving an in-place re-attach (see the impl prop).
        key={session.id}
        sessionId={session.id}
        isTerminal={session.isTerminal}
        phase={session.phase}
        attachSignal={`${session.turns}:${session.sandboxId ?? ""}:${session.isTerminal}`}
        onChatStateChange={onChatStateChange}
        onConversationStateChange={reportState}
        paused={!attachable}
        footer={
          <>
            {provisioningStatus}
            {footer}
          </>
        }
        terminalLabel={terminalLabel}
      />
    ) : (
      <ConversationFallback status={provisioningStatus} footer={footer} />
    );

  const main = (
    <>
      <div className="min-h-0 flex-1">{conversation}</div>

      {/* An archived session refuses steer/resume (AGENT_SESSION_ARCHIVED), so
          the composer would be a dead input — the header's Unarchive is the way
          back (ADR065 D1). A review of a fork's pull request takes no message
          while it runs either, and says what to do instead. */}
      {session.isArchived ? null : session.isForkReview ? (
        <p className="text-muted-foreground mx-auto w-full max-w-3xl shrink-0 px-5 py-3 text-xs">
          {t("agentSessions.errors.AGENT_SESSION_FORK_REVIEW")}
        </p>
      ) : (
        <>
          <QueuedMessageList
            session={session}
            messages={queuedMessages}
            onChanged={onChanged}
          />
          <SteeringComposer
            session={session}
            chat={chat}
            conversationState={conversationState}
            queuedCount={queuedMessages.length}
            onSteered={onChanged}
            onOptimisticSteer={(prompt) =>
              setPendingSteer(
                prompt ? { prompt, atTurns: session.turns } : null,
              )
            }
          />
        </>
      )}
    </>
  );

  return (
    <>
      <SessionDetailHeader
        session={session}
        onChanged={onChanged}
        backSearch={backSearch}
      />

      {agentsPanel ? (
        // A lineage session: the panel stacks above the chat below `lg` and
        // takes the right-hand column from `lg` (its own `lg:order-last`).
        <div className="flex min-h-0 flex-1 flex-col lg:flex-row">
          {agentsPanel}
          <div className="flex min-h-0 min-w-0 flex-1 flex-col">{main}</div>
        </div>
      ) : (
        main
      )}
    </>
  );
}

/**
 * A right-aligned user bubble matching the conversation's own user-turn styling,
 * used to optimistically echo a redispatch steer prompt in the transcript footer
 * before the durable transcript records the turn (w2/m64).
 */
function OptimisticUserBubble({ text }: { text: string }) {
  return (
    <div className="flex w-full justify-end pl-8">
      <div className="border-border/70 bg-muted text-foreground dark:bg-muted/80 max-w-[92%] rounded-xl rounded-br-md border px-3 py-1.5 text-sm leading-6 shadow-xs sm:max-w-md">
        {text}
      </div>
    </div>
  );
}

/**
 * The conversation area shown before a sandbox exists (w2/m64): the same
 * scroll-region shell the real column uses, carrying an optional status line
 * (the provisioning spinner) and the transcript footer (the failure callout) so
 * those still render while the stream is not yet attachable.
 */
function ConversationFallback({
  status,
  footer,
}: {
  status: ReactNode;
  footer: ReactNode;
}) {
  return (
    <div className="min-h-0 flex-1 overflow-y-auto">
      <div className="mx-auto w-full max-w-3xl space-y-2.5 px-4 py-3">
        {status && (
          <>
            {status}
            <ConversationSkeleton />
          </>
        )}
        {footer}
      </div>
    </div>
  );
}
