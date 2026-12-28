import {
  memo,
  useLayoutEffect,
  useSyncExternalStore,
  useEffect,
  useEffectEvent,
  useMemo,
  useRef,
  useState,
  type ComponentProps,
  type ReactNode,
} from "react";
import { useVirtualizer } from "@tanstack/react-virtual";
import { useQuery } from "@apollo/client/react";
import { AlertCircle, ChevronDown, Loader2, User } from "lucide-react";
import {
  createAgentSessionTransport,
  type AgentSessionTransport,
  type MintedTicket,
} from "@/features/agent-sessions/lib/transport";
import { useTranslations } from "@/common/hooks/use-translations";
import { ConversationSkeleton } from "@/features/agent-sessions/components/conversation-skeleton";
import { MarkdownRenderer } from "@/common/components/markdown-renderer";
import { TurnAttachments } from "@/features/agent-sessions/components/turn-attachments";
import { TurnSkills } from "@/features/agent-sessions/components/turn-skills";
import { TurnOrigins } from "@/features/agent-sessions/components/turn-origins";
import { TurnInterruptedNote } from "@/features/agent-sessions/components/turn-interrupted-note";
import { useAgentSessionTurnSkills } from "@/features/agent-sessions/hooks/use-agent-session-turn-skills";
import { useAgentSessionTurnOrigins } from "@/features/agent-sessions/hooks/use-agent-session-turn-origins";
import { AgentAttachmentDocument } from "@/graphql/definitions";
import { type AttachmentView } from "@/features/agent-sessions/lib/attachments";
import { ActivityGroup } from "@/features/agent-sessions/components/activity-group";
import { ReasoningBlock } from "@/features/agent-sessions/components/reasoning-block";
import {
  isThoughtStep,
  stepLabel,
} from "@/features/agent-sessions/lib/activity-steps";
import { TypingIndicator } from "@/features/agent-sessions/components/typing-indicator";
import type { AcpPlanEntry } from "@/features/agent-sessions/lib/acp-parts";
import {
  TranscriptStreamStore,
  type DisplayBlock,
} from "@/features/agent-sessions/lib/transcript-stream-store";
import {
  deriveConversationState,
  type ConversationState,
} from "@/features/agent-sessions/lib/conversation-state";
import type {
  AgentSessionPhase,
  InterruptedTurns,
  TurnEndView,
} from "@/features/agent-sessions/types";
import {
  Task,
  TaskTrigger,
  TaskContent,
  TaskItem,
  type TaskItemStatus,
} from "@/common/components/ai-elements/task";

// The transcript reports connection state only. Steering and queueing go
// through steerAgentSession (ADR047 D12).
export interface ConversationChatHandle {
  status: string;
}

export interface SessionConversationImplProps {
  sessionId: string;
  /** Terminal sessions show replay-only; running sessions live-tail after replay. */
  isTerminal: boolean;
  /** Lifecycle phase paired with transport status for honest copy. */
  phase?: AgentSessionPhase;
  /**
   * The wrapper refreshes turn metadata on every change of this
   * `turns:sandboxId:isTerminal` signal. The stream can stay settled if
   * the same turn already received [DONE] before polling saw it finish.
   */
  attachSignal?: string;
  /** Preserve the applied transcript while a new sandbox is provisioning. */
  paused?: boolean;
  /**
   * Mints a fresh 90s attach ticket per connection (t001's attach verb). The
   * app path passes this; the transport is built from it here so the whole
   * `ai`/transport surface stays inside this dynamically-imported module.
   */
  mintTicket?: () => Promise<MintedTicket>;
  /**
   * A prebuilt transport — the injectable seam the unit tests drive. The
   * column owns its stream either way: it closes the transport on unmount.
   */
  transport?: AgentSessionTransport;
  /** Withdrawn on error or unmount. */
  onChatStateChange?: (handle: ConversationChatHandle | null) => void;
  onConversationStateChange?: (state: ConversationState) => void;
  /**
   * Rendered inside the scroll region after the transcript (before the terminal
   * status line) — the detail page passes the inline draft-PR card + failure
   * callout here so they read as part of the conversation flow (t005).
   */
  footer?: ReactNode;
  /**
   * Phase-derived terminus label shown (with a settled dot) once a terminal
   * session has replayed and settled. Defaults to the generic "Session ended."
   * note when unset (the injectable unit tests take the default).
   */
  terminalLabel?: string;
  /**
   * The durable turns a person stopped with Stop turn (ADR047 D12), each marked
   * "interrupted" where it ends, with what became of its unpushed work. Read
   * by the wrapper from GraphQL: an interrupted turn settles as a completed
   * one, so the stream cannot say.
   */
  interruptedTurns?: InterruptedTurns;
  settledWarnings?: ReadonlyMap<number, string | null>;
}

const NO_INTERRUPTED_TURNS: InterruptedTurns = new Map();

// How many cut streams in a row the column attaches again to (see `cuts`).
const MAX_CUTS = 8;

// Only a settle or an idle sandbox release can be redundant. A new turn
// or a newly bound sandbox always needs a fresh ticket.
function sameCompletedTurn(previous?: string, next?: string) {
  if (!previous || !next || next === previous) return false;
  const [turn, sandbox, terminal] = previous.split(":");
  const [nextTurn, nextSandbox, nextTerminal] = next.split(":");
  return (
    turn === nextTurn &&
    (nextSandbox === sandbox || nextSandbox === "") &&
    (nextTerminal === "true" || nextTerminal === terminal)
  );
}

export function SessionConversationImpl({
  sessionId,
  isTerminal,
  phase,
  attachSignal,
  paused = false,
  mintTicket,
  transport: injectedTransport,
  onChatStateChange,
  onConversationStateChange,
  footer,
  terminalLabel,
  interruptedTurns = NO_INTERRUPTED_TURNS,
  settledWarnings,
}: SessionConversationImplProps) {
  const { t } = useTranslations();
  const transport = useMemo(() => {
    if (injectedTransport) return injectedTransport;
    if (!mintTicket) {
      throw new Error(
        "SessionConversationImpl requires mintTicket or transport",
      );
    }
    return createAgentSessionTransport({ sessionId, mintTicket });
    // Pin the minter to its session. Parent renders must not trigger a replay.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [injectedTransport, sessionId]);
  const store = useMemo(
    () => new TranscriptStreamStore(sessionId, transport),
    [sessionId, transport],
  );
  const { resumeStream } = store;
  const { blocks, status, error, turn, acpStatus, plan, started } =
    useSyncExternalStore(store.subscribe, store.getSnapshot);
  useEffect(() => store.close, [store]);

  // A fresh attach target reads as connecting even before its effect runs.
  const [settled, setSettled] = useState<{
    store: TranscriptStreamStore;
    attachSignal?: string;
  }>();
  const resuming =
    settled?.store !== store || settled.attachSignal !== attachSignal;
  // A stream the gateway closed without `[DONE]` was cut before its turn
  // settled (ADR047 D9, w3/m406): while the session works, attach again,
  // backing off from 1s to 15s, at most MAX_CUTS times in a row. `cuts` counts
  // them since the last stream that ended otherwise; a new attach target starts
  // again at 0.
  const [retry, setRetry] = useState(0);
  const [cuts, setCuts] = useState(0);
  const countCut = useEffectEvent(() => {
    const cut = transport.endedWithoutDone && !isTerminal;
    setCuts((n) => (cut ? n + 1 : 0));
  });
  const lastTarget = useRef<{ store: TranscriptStreamStore; signal?: string }>(
    undefined,
  );
  useEffect(() => {
    setCuts(0);
    if (paused) {
      lastTarget.current = undefined;
      store.close();
      return;
    }
    const previous = lastTarget.current;
    lastTarget.current = { store, signal: attachSignal };
    if (
      previous?.store === store &&
      transport.completedCleanly &&
      store.getSnapshot().status === "ready" &&
      sameCompletedTurn(previous.signal, attachSignal)
    ) {
      setSettled({ store, attachSignal });
      return;
    }
    let active = true;
    const resume = () => {
      if (!active) return;
      void resumeStream().then(() => {
        if (!active) return;
        setSettled({ store, attachSignal });
        countCut();
      });
    };
    // StrictMode replays the mount effect before the next microtask. Only
    // the surviving effect should consume the single-use attach ticket.
    // Replacements must still cancel the old stream synchronously.
    if (previous?.store === store) resume();
    else queueMicrotask(resume);
    return () => {
      active = false;
    };
  }, [attachSignal, paused, resumeStream, store, retry, transport]);

  useEffect(() => {
    if (paused || cuts === 0 || cuts > MAX_CUTS || isTerminal) return;
    let active = true;
    const timer = setTimeout(
      () => {
        void resumeStream().then(() => {
          if (active) countCut();
        });
      },
      Math.min(1000 * 2 ** (cuts - 1), 15_000),
    );
    return () => {
      active = false;
      clearTimeout(timer);
    };
  }, [cuts, isTerminal, paused, resumeStream]);

  useEffect(() => {
    onChatStateChange?.(error ? null : { status });
  }, [onChatStateChange, status, error]);
  useEffect(() => () => onChatStateChange?.(null), [onChatStateChange]);

  const isLoading = !paused && status === "streaming";
  const empty = blocks.size === 0 && !(started && isLoading && !isTerminal);
  const skills = useAgentSessionTurnSkills(sessionId, turn ?? null);
  const conversationState = deriveConversationState({
    phase,
    isTerminal,
    transportStatus: status,
    hasMessages: !empty,
    resuming,
    transportError: Boolean(error),
  });
  useEffect(() => {
    onConversationStateChange?.(conversationState);
  }, [conversationState, onConversationStateChange]);
  const messagesContainerRef = useRef<HTMLDivElement>(null);
  const [shouldAutoScroll, setShouldAutoScroll] = useState(true);
  const items =
    turn !== undefined && interruptedTurns.has(turn)
      ? blocks.push({ type: "turn-end", key: `end-${blocks.size}`, turn })
      : blocks;
  const count = items.size;
  const virtualizer = useVirtualizer({
    count,
    getScrollElement: () => messagesContainerRef.current,
    estimateSize: () => 72,
    overscan: 10,
  });
  const rows = virtualizer.getVirtualItems();
  const height = virtualizer.getTotalSize();
  // Before layout (including a zero-height jsdom viewport), bound the initial
  // render too. In a browser ResizeObserver takes over at the first measure.
  const indices = rows.length
    ? rows.map((row) => row.index)
    : Array.from({ length: Math.min(count, 80) }, (_, i) => i);
  const handleScroll = () => {
    const el = messagesContainerRef.current;
    if (el)
      setShouldAutoScroll(
        el.scrollHeight - el.scrollTop - el.clientHeight < 12,
      );
  };
  useLayoutEffect(() => {
    const el = messagesContainerRef.current;
    if (el && shouldAutoScroll) el.scrollTop = el.scrollHeight;
  }, [blocks, status, height, shouldAutoScroll, footer]);

  // Surrender to the error state only when there's nothing to show. Once the
  // transcript has loaded, a later error is transient (a re-attach during a
  // redispatch's provisioning window fails to mint before the pod exists) and
  // must not blank the conversation the user is reading.
  if (
    error &&
    empty &&
    (conversationState === "broken" || conversationState === "ended")
  ) {
    const unavailableKey =
      conversationState === "ended"
        ? "agentSessions.conversationUnavailableTerminal"
        : "agentSessions.conversationUnavailable";
    return (
      <div className="text-muted-foreground flex items-center gap-2 p-4 text-sm">
        <AlertCircle aria-hidden className="text-destructive size-4 shrink-0" />
        {t(unavailableKey as never)}
      </div>
    );
  }

  const connecting = empty && conversationState === "connecting";
  const last = blocks.last();
  const lastStep = last?.type === "activity" ? last.steps.last() : undefined;
  const liveStatus =
    !isTerminal && isLoading
      ? (acpStatus ??
        (isThoughtStep(lastStep)
          ? t("agentSessions.activityThinking")
          : lastStep && stepLabel(lastStep)))
      : undefined;
  const showTyping =
    isLoading && started && !isTerminal && !liveStatus && !blocks.size;
  const partial = !paused && Boolean(error) && !empty;

  return (
    <div className="relative flex h-full min-h-0 flex-col">
      <div
        ref={messagesContainerRef}
        data-log-viewport
        onScroll={handleScroll}
        onClickCapture={(event) => {
          // Opening details is a request to read here. Keep the trigger in
          // place as its measured row grows, just like scrolling into history.
          if (
            event.target instanceof Element &&
            event.target.closest('[aria-expanded="false"]')
          ) {
            setShouldAutoScroll(false);
            requestAnimationFrame(handleScroll);
          }
        }}
        className="min-h-0 flex-1 overflow-y-auto overscroll-contain [overflow-anchor:none]"
        role="log"
        aria-live="polite"
      >
        <div className="mx-auto w-full max-w-3xl space-y-2.5 px-4 py-3">
          {connecting && (
            <div
              role="status"
              aria-label={t("agentSessions.conversationConnecting")}
            >
              <Loader2
                aria-hidden
                className="text-muted-foreground mb-1 size-4 shrink-0 animate-spin"
              />
              <ConversationSkeleton />
            </div>
          )}
          {empty && !connecting && (
            <p className="text-muted-foreground text-sm">
              {t(
                conversationState === "not-started"
                  ? "agentSessions.conversationNotStarted"
                  : conversationState === "ended"
                    ? "agentSessions.conversationEndedEmpty"
                    : "agentSessions.conversationEmpty",
              )}
            </p>
          )}

          {!empty && (
            <div
              className="min-w-0 text-sm leading-6"
              style={{
                paddingTop: rows[0]?.start,
                paddingBottom: rows.length
                  ? Math.max(0, height - rows[rows.length - 1].end)
                  : 0,
              }}
            >
              {indices.map((index) => {
                const block = items.get(index);
                if (!block) return null;
                const streaming =
                  isLoading &&
                  index === (block.type === "plan" ? plan : blocks.size - 1);
                return (
                  <div
                    className="flow-root"
                    key={block.key}
                    data-index={index}
                    ref={virtualizer.measureElement}
                  >
                    <TranscriptBlock
                      warning={
                        block.type === "user" && block.turn !== null
                          ? settledWarnings?.get(block.turn)
                          : undefined
                      }
                      skills={
                        block.type === "user" && block.turn !== null
                          ? skills.get(block.turn)
                          : undefined
                      }
                      sessionId={sessionId}
                      block={block}
                      streaming={streaming}
                      interrupted={
                        block.type === "activity" && isTerminal && !isLoading
                      }
                      end={
                        block.type === "turn-end"
                          ? interruptedTurns.get(block.turn)
                          : undefined
                      }
                    />
                  </div>
                );
              })}
            </div>
          )}

          {liveStatus && (
            <div
              role="status"
              aria-label={t("agentSessions.liveStatus")}
              className="text-muted-foreground flex min-w-0 items-center gap-2 text-xs"
            >
              <Loader2 aria-hidden className="size-3.5 shrink-0 animate-spin" />
              <span className="min-w-0 truncate">{liveStatus}</span>
            </div>
          )}

          {partial && (
            // The stream failed after part of the transcript rendered: say so
            // instead of silently truncating (w10/m16 t001).
            <div
              role="alert"
              className="text-muted-foreground flex items-center gap-2 text-xs"
            >
              <AlertCircle
                aria-hidden
                className="text-destructive size-3.5 shrink-0"
              />
              <span>{t("agentSessions.conversationPartial")}</span>
              <button
                type="button"
                onClick={() => {
                  setRetry((n) => n + 1);
                }}
                className="text-foreground underline underline-offset-2"
              >
                {t("agentSessions.retry")}
              </button>
            </div>
          )}

          {showTyping && (
            // Agent turns carry no avatar (Devin drops it) — the typing
            // indicator sits at the prose column's left edge.
            <div className="text-muted-foreground">
              <TypingIndicator />
            </div>
          )}

          {footer}

          {isTerminal && status === "ready" && !empty && (
            <TerminalStatusLine
              label={terminalLabel ?? t("agentSessions.conversationEnded")}
            />
          )}
        </div>
      </div>

      {!shouldAutoScroll && !empty && (
        <button
          type="button"
          onClick={() => {
            setShouldAutoScroll(true);
          }}
          aria-label={t("agentSessions.scrollToBottom")}
          className="border-border bg-background/95 hover:bg-muted absolute bottom-4 left-1/2 z-10 flex size-8 -translate-x-1/2 items-center justify-center rounded-full border shadow-md backdrop-blur transition-colors"
        >
          <ChevronDown className="size-4" />
        </button>
      )}
    </div>
  );
}

// The Devin-style transcript terminus: a settled dot + a phase-derived label
// ("Agent finished" / "…ended with an error" / "…was canceled") that ends
// a settled transcript, rendered inline at the foot of the scroll region.
function TerminalStatusLine({ label }: { label: string }) {
  return (
    <div className="text-muted-foreground flex items-center gap-2 pt-2 text-xs">
      <span
        aria-hidden
        className="bg-muted-foreground/50 size-2 shrink-0 rounded-full"
      />
      {label}
    </div>
  );
}

// Files the agent shared (ADR095 D6). Each card is drawn from the stored
// attachment, never from the tool output: a tool result contributes only an
// id, and only an output of this very session is shown, so an agent cannot
// dress up a card with a name, type or size of its choosing.
const SharedFiles = memo(function SharedFiles({
  sessionId,
  ids,
}: {
  sessionId: string;
  ids: string[];
}) {
  return (
    <div data-block="shared-files" className="min-w-0">
      {ids.map((id) => (
        <SharedFile key={id} sessionId={sessionId} id={id} />
      ))}
    </div>
  );
});

function SharedFile({ sessionId, id }: { sessionId: string; id: string }) {
  const { t } = useTranslations();
  const { data } = useQuery(AgentAttachmentDocument, {
    variables: { id },
    fetchPolicy: "cache-first",
    errorPolicy: "all",
  });
  const row = data?.agentAttachment;
  if (!row || row.direction !== "output" || row.sessionId !== sessionId) {
    return null;
  }
  return (
    <>
      <p className="text-muted-foreground text-xs">
        {t("agentSessions.sharedFileLabel")}
      </p>
      <TurnAttachments
        items={[
          {
            id: row.id,
            name: row.name,
            mediaType: row.mediaType,
            size: row.size,
          },
        ]}
        align="start"
      />
    </>
  );
}

// The user's own avatar — Devin keeps an avatar on the right-aligned USER
// bubble, but drops it entirely for the agent's plain-prose turns.
function UserAvatar() {
  return (
    <div className="shrink-0">
      <div className="border-border/60 bg-muted flex size-8 items-center justify-center rounded-full border shadow-xs">
        <User className="text-muted-foreground size-4" />
      </div>
    </div>
  );
}

// This boundary receives only the block that changed and the status flags
// that affect its display. A new interrupted-turn map cannot invalidate it.
const TranscriptBlock = memo(function TranscriptBlock({
  sessionId,
  block,
  warning,
  skills,
  streaming,
  interrupted,
  end,
}: {
  sessionId: string;
  block: DisplayBlock;
  warning?: string | null;
  skills?: ComponentProps<typeof TurnSkills>["skills"];
  streaming: boolean;
  interrupted: boolean;
  end?: TurnEndView;
}) {
  if (block.type === "user") {
    return (
      <DurableUserTurn
        skills={skills}
        sessionId={sessionId}
        turn={block.turn}
        text={block.text}
        incomplete={warning === undefined ? block.incomplete : warning !== null}
        reason={warning ?? block.reason}
        attachments={block.attachments}
      />
    );
  }
  if (block.type === "text") {
    return (
      <div data-block="text" className="min-w-0">
        <MarkdownRenderer content={block.text} streaming={streaming} />
      </div>
    );
  }
  if (block.type === "reasoning") {
    return (
      <ReasoningBlock
        data-block="reasoning"
        className="my-1.5"
        text={block.text}
        streaming={streaming}
        sourceTimesMs={block.sourceTimesMs}
      />
    );
  }
  if (block.type === "plan") {
    return <PlanBlock entries={block.entries} settled={!streaming} />;
  }
  if (block.type === "turn-error") {
    return <TurnErrorNote turn={block.turn} errorText={block.errorText} />;
  }
  if (block.type === "continuity") {
    return <ContinuityNote rung={block.rung} />;
  }
  if (block.type === "turn-end") {
    return end ? (
      <TurnInterruptedNote
        turn={block.turn}
        retention={end.retention}
        interrupted={end.interrupted}
      />
    ) : null;
  }
  return (
    <>
      <ActivityGroup
        sessionId={sessionId}
        steps={block.steps.toArray()}
        sourceTimesMs={block.sourceTimesMs.toArray()}
        interrupted={interrupted}
        live={streaming}
      />
      {block.sharedFileIds.length > 0 ? (
        <SharedFiles sessionId={sessionId} ids={block.sharedFileIds} />
      ) : null}
    </>
  );
});

// ContinuityNote renders the driver's fresh-generation priming annotation as a
// muted system line (the TerminalStatusLine shell, so transcript system lines
// read as one system): restored state (rung 1), transcript-rebuilt context
// (rung 2), or a re-delivered task (rung 3). Honest by design — the reader
// should know whether the agent truly remembers or was re-briefed; an unknown
// rung renders nothing rather than a wrong claim (w5/m84).
const CONTINUITY_MESSAGES: Record<string, string> = {
  "session-load": "agentSessions.continuitySessionLoad",
  "transcript-reprime": "agentSessions.continuityReprime",
  "task-redelivery": "agentSessions.continuityTaskRedelivery",
};

const ContinuityNote = memo(function ContinuityNote({
  rung,
}: {
  rung: string;
}) {
  const { t } = useTranslations();
  const key = CONTINUITY_MESSAGES[rung];
  if (!key) return null;
  return <TerminalStatusLine label={t(key)} />;
});

const TurnErrorNote = memo(function TurnErrorNote({
  turn,
  errorText,
}: {
  turn: number;
  errorText: string;
}) {
  const { t } = useTranslations();
  return (
    <div className="text-destructive flex items-start gap-2 pt-2 text-xs">
      <AlertCircle aria-hidden className="mt-0.5 size-3 shrink-0" />
      <p className="min-w-0 whitespace-pre-wrap wrap-anywhere">
        {t("agentSessions.turnError", { turn })}
        {errorText ? `: ${errorText}` : ""}
      </p>
    </div>
  );
});

const DurableUserTurn = memo(function DurableUserTurn({
  sessionId,
  turn,
  text,
  incomplete,
  reason,
  attachments,
  skills,
}: {
  sessionId: string;
  turn: number | null;
  text: string;
  incomplete: boolean;
  reason: string;
  attachments: AttachmentView[];
  skills?: ComponentProps<typeof TurnSkills>["skills"];
}) {
  const { t } = useTranslations();
  const origins = useAgentSessionTurnOrigins(sessionId, turn);
  return (
    <div className="my-2">
      {/* Why PR feedback started this turn, over the whole row so the avatar
          stays level with its bubble. */}
      <TurnOrigins origins={origins} />
      <div className="flex w-full justify-end gap-2 pl-8">
        <div className="max-w-[92%] sm:max-w-md">
          <div className="border-border/70 bg-muted text-foreground rounded-xl rounded-br-md border px-3 py-1.5 shadow-xs dark:bg-muted/80">
            <MarkdownRenderer content={text} />
          </div>
          <TurnAttachments items={attachments} />
          {skills && <TurnSkills skills={skills} />}
          {incomplete ? (
            <p className="text-muted-foreground mt-1 text-right text-xs">
              {t("agentSessions.conversationIncomplete")}
              {reason ? `: ${reason}` : ""}
            </p>
          ) : null}
        </div>
        <UserAvatar />
      </div>
    </div>
  );
});

// What a screen reader hears before a step: the status drawn, not the agent's.
const PLAN_STEP_STATUS_LABELS: Record<TaskItemStatus, string> = {
  completed: "agentSessions.planStepDone",
  in_progress: "agentSessions.planStepRunning",
  pending: "agentSessions.planStepPending",
};

// The agent's plan, rendered with the vendored AI Elements `Task` checklist.
// Once the session has settled, a trailing `in_progress` entry drops to a
// neutral (pending) icon instead of a live loader — ACP agents routinely end a
// turn with the last step still in_progress, and the platform (not the agent)
// opens the PR, so the stream never flips it to completed (ADR051 glue #1).
const PlanBlock = memo(function PlanBlock({
  entries,
  settled,
}: {
  entries: AcpPlanEntry[];
  settled: boolean;
}) {
  const { t } = useTranslations();
  return (
    <Task defaultOpen className="my-1.5">
      <TaskTrigger title={t("agentSessions.groupPlan")} />
      <TaskContent>
        {entries.map((entry, i) => {
          const status = planItemStatus(entry.status, settled);
          return (
            <TaskItem
              key={i}
              status={status}
              statusLabel={t(PLAN_STEP_STATUS_LABELS[status])}
            >
              {entry.content}
            </TaskItem>
          );
        })}
      </TaskContent>
    </Task>
  );
});

function planItemStatus(
  status: string | undefined,
  settled: boolean,
): TaskItemStatus {
  if (status === "completed") return "completed";
  if (status === "in_progress" && !settled) return "in_progress";
  return "pending";
}
