import type { UIMessageChunk } from "ai";
import { List, Map } from "immutable";
import type { AgentSessionTransport, TranscriptChunk } from "./transport";
import {
  asRecord,
  str,
  toolPartInfo,
  classifyAcpPart,
  hasFullOutput,
  sourceTimestampsMs,
  type AcpPlanEntry,
} from "./acp-parts";
import {
  sharedFileIdFrom,
  turnAttachmentsFrom,
  type AttachmentView,
} from "./attachments";
import { withoutHtmlPage } from "./failure-text";
import { isToolStepPending, type ActivityStep } from "./activity-steps";

const STREAM_THROTTLE_MS = 50;
// The ACP session-info status title, if this transient data part carries one.
function acpStatusText(data: Record<string, unknown>): string | undefined {
  const jetbrains = asRecord(asRecord(data._meta)?.jetbrains);
  const failure = asRecord(asRecord(jetbrains?.air)?.sessionFailure);
  return str(data.title)?.trim() || str(failure?.title)?.trim() || undefined;
}

// Largest single text/reasoning block handed to the Markdown parser. The gateway
// permits 1 MiB parts, but rich-rendering a block that big builds a huge AST +
// DOM and can freeze the tab (scan finding #9), so an oversized block is clipped
// with a neutral elision marker before it reaches the renderer. Generous enough
// that no real agent message is affected.
const MAX_BLOCK_CHARS = 100_000;

function capText(text: string): string {
  if (text.length <= MAX_BLOCK_CHARS) return text;
  return text.slice(0, MAX_BLOCK_CHARS) + "\n\n[…]";
}

// --- Display-block model ------------------------------------------------------
// A message's parts are folded into an ordered list of blocks: markdown text, a
// collapsible reasoning ("Thought") block, a plan checklist, and activity groups
// that merge every run of consecutive tool + ACP command/terminal/diff parts.
// Reasoning beside a call joins that call's group as a step, so the
// think-act-think-act rhythm of an agent reads as one line between two pieces
// of narration (Devin's activity view folds the same way); only a thought with
// no call beside it stays a block of its own.

export type DisplayBlock =
  | { type: "text"; key: string; text: string }
  | { type: "reasoning"; key: string; text: string; sourceTimesMs: number[] }
  | { type: "plan"; key: string; entries: AcpPlanEntry[] }
  | {
      type: "user";
      key: string;
      /** The durable turn this prompt opened, when the part carries it. */
      turn: number | null;
      text: string;
      incomplete: boolean;
      reason: string;
      attachments: AttachmentView[];
    }
  | {
      type: "activity";
      key: string;
      steps: List<ActivityStep>;
      sourceTimesMs: List<number>;
      // Ids of files the group's share_file calls returned (ADR095 D6),
      // shown after the group so a share never splits a run of tool calls.
      sharedFileIds: string[];
    }
  // The driver's ADR047 D3 continuity annotation: which ladder rung primed a
  // fresh agent generation. Rendered as an honest system line so the UI never
  // implies conversational fidelity the agent doesn't have (w5/m84).
  | { type: "continuity"; key: string; rung: string }
  | { type: "turn-error"; key: string; turn: number; errorText: string }
  // Where a durable turn ends inside a replay that joins several turns: just
  // before the next turn's prompt. The last turn of a row ends with the row.
  | { type: "turn-end"; key: string; turn: number };

type Activity = Extract<DisplayBlock, { type: "activity" }>;
type Position = { index: number; step?: number };
type ToolChunk = Extract<UIMessageChunk, { toolCallId: string }>;

interface TranscriptView {
  blocks: List<DisplayBlock>;
  turn?: number;
  acpStatus?: string;
  started?: boolean;
  plan?: number;
}

// One durable GET is one transcript, including all turns. Keep indices for
// open parts only. List path-copies a bounded number of nodes on indexed
// updates, so a token never copies the prefix, even at a publication boundary.
class Transcript {
  private blocks = List<DisplayBlock>();
  private turn?: number;
  private plan?: number;
  private started = false;
  private acpStatus?: string;
  private calls = Map<string, Position>();
  private open = Map<string, Position>();

  // Keep only the last acknowledged durable prefix. The live splice and
  // trailing partial items can be replaced by their harvested versions.
  fork(): Transcript {
    const copy = new Transcript();
    copy.blocks = this.blocks;
    copy.turn = this.turn;
    copy.plan = this.plan;
    copy.started = this.started;
    copy.calls = this.calls;
    copy.open = this.open;
    return copy;
  }

  snapshot(): TranscriptView {
    return {
      blocks: this.blocks,
      turn: this.turn,
      acpStatus: this.acpStatus,
      plan: this.plan,
      started: this.started,
    };
  }

  // A single activity group can span thousands of checkpoints. Share its
  // earlier steps even when the previous chunk just advanced the cursor.
  private activity(index: number): Activity {
    const block = this.blocks.get(index);
    if (block?.type !== "activity") throw new Error("Missing activity group");
    const next = { ...block };
    this.blocks = this.blocks.set(index, next);
    return next;
  }

  private appendStep(step: ActivityStep, times: number[]): Position {
    if (step.kind !== "thought") this.acpStatus = undefined;
    if (this.blocks.last()?.type !== "activity") {
      // A run of standalone thoughts joins the first call that follows it.
      // Each thought moves at most once.
      const thoughts: Extract<DisplayBlock, { type: "reasoning" }>[] = [];
      let last = this.blocks.last();
      while (last?.type === "reasoning") {
        thoughts.push(last);
        this.blocks = this.blocks.pop();
        last = this.blocks.last();
      }
      thoughts.reverse();
      const group: Activity = {
        type: "activity",
        key: `activity-${this.blocks.size}`,
        steps: List<ActivityStep>(
          thoughts.map(({ text, sourceTimesMs }) => ({
            kind: "thought" as const,
            text,
            sourceTimesMs,
          })),
        ),
        sourceTimesMs: List(
          thoughts.flatMap((thought) => thought.sourceTimesMs),
        ),
        sharedFileIds: [],
      };
      this.blocks = this.blocks.push(group);
    }
    const index = this.blocks.size - 1;
    const group = this.activity(index);
    group.sourceTimesMs = group.sourceTimesMs.push(...times);
    group.steps = group.steps.push(step);
    return { index, step: group.steps.size - 1 };
  }

  private tool(chunk: ToolChunk) {
    const { toolCallId } = chunk;
    const pos = this.calls.get(toolCallId);
    const times = sourceTimestampsMs(chunk);
    if (!pos) {
      if (!("toolName" in chunk)) return;
      const position = this.appendStep(
        {
          kind: "tool",
          turn: this.turn,
          toolCallId,
          ...toolPartInfo(chunk),
        },
        times,
      );
      if (chunk.type !== "tool-input-error")
        this.calls = this.calls.set(toolCallId, position);
      return;
    }
    if (
      pos.step === undefined ||
      chunk.type === "tool-input-delta" ||
      chunk.type === "tool-approval-request" ||
      chunk.type === "tool-input-start"
    )
      return;
    const group = this.activity(pos.index);
    const step = group.steps.get(pos.step);
    if (step?.kind !== "tool") return;
    group.sourceTimesMs = group.sourceTimesMs.push(...times);
    if (chunk.type === "tool-input-available") {
      group.steps = group.steps.set(pos.step, {
        ...step,
        state: "input-available",
        name: chunk.toolName,
        title: chunk.title?.trim() || step.title,
        input: chunk.input,
      });
      return;
    }
    group.steps = group.steps.set(pos.step, {
      ...step,
      state:
        chunk.type === "tool-input-error"
          ? "output-error"
          : chunk.type.slice("tool-".length),
      output: "output" in chunk ? chunk.output : undefined,
      errorText: "errorText" in chunk ? chunk.errorText : undefined,
      fullOutput: hasFullOutput(chunk),
    });
    if (chunk.type === "tool-output-available") {
      if (chunk.preliminary) return;
      const sharedId = sharedFileIdFrom(chunk.output);
      if (sharedId) group.sharedFileIds = [...group.sharedFileIds, sharedId];
    }
    this.calls = this.calls.delete(toolCallId);
  }

  apply(chunk: UIMessageChunk) {
    const index = this.blocks.size;
    const key = `${chunk.type}-${index}`;
    switch (chunk.type) {
      case "start":
        this.started = true;
        return;
      case "error":
        throw new Error(chunk.errorText);
      case "text-start":
        this.open = this.open.set(chunk.id, { index });
        this.blocks = this.blocks.push({ type: "text", key, text: "" });
        return;
      case "reasoning-start": {
        const sourceTimesMs = sourceTimestampsMs(chunk);
        if (this.blocks.last()?.type === "activity") {
          this.open = this.open.set(
            chunk.id,
            this.appendStep(
              { kind: "thought", text: "", sourceTimesMs },
              sourceTimesMs,
            ),
          );
        } else {
          this.open = this.open.set(chunk.id, { index });
          this.blocks = this.blocks.push({
            type: "reasoning",
            key,
            text: "",
            sourceTimesMs,
          });
        }
        return;
      }
      case "text-delta":
      case "reasoning-delta":
      case "text-end":
      case "reasoning-end": {
        const pos = this.open.get(chunk.id);
        if (!pos) throw new Error("Missing transcript part start");
        const delta = "delta" in chunk ? chunk.delta : "";
        if (!("delta" in chunk)) this.open = this.open.delete(chunk.id);
        if (chunk.type === "text-end") return;
        const block = this.blocks.get(pos.index);
        const times =
          chunk.type === "reasoning-end" ? sourceTimestampsMs(chunk) : [];
        if (block?.type === "text" || block?.type === "reasoning") {
          if (!times.length && (!delta || block.text.length > MAX_BLOCK_CHARS))
            return;
          const next = { ...block, text: capText(block.text + delta) };
          if (next.type === "reasoning" && times.length)
            next.sourceTimesMs = times;
          this.blocks = this.blocks.set(pos.index, next);
        } else if (block?.type === "activity" && pos.step !== undefined) {
          const step = block.steps.get(pos.step);
          if (
            step?.kind !== "thought" ||
            (!times.length && (!delta || step.text.length > MAX_BLOCK_CHARS))
          )
            return;
          const group = this.activity(pos.index);
          group.sourceTimesMs = group.sourceTimesMs.push(...times);
          group.steps = group.steps.set(pos.step, {
            ...step,
            text: capText(step.text + delta),
            sourceTimesMs: times.length ? times : step.sourceTimesMs,
          });
        }
        return;
      }
    }
    if ("toolCallId" in chunk) return this.tool(chunk);
    if (!("data" in chunk)) return;
    const data = asRecord(chunk.data) ?? {};
    if (chunk.type === "data-acp-session-info-update") {
      this.acpStatus = acpStatusText(data) ?? this.acpStatus;
      return;
    }
    if (chunk.transient) return;
    if (chunk.type === "data-user-prompt") {
      if (this.turn !== undefined) {
        this.blocks = this.blocks.push({
          type: "turn-end",
          key: `end-${index}`,
          turn: this.turn,
        });
      }
      const turn = Number.isSafeInteger(data.turn)
        ? (data.turn as number)
        : null;
      this.blocks = this.blocks.push({
        type: "user",
        key,
        turn,
        text: capText(str(data.text) ?? ""),
        incomplete:
          data.truncated === true ||
          (data.settled === true && data.complete !== true),
        reason: str(data.reason) ?? "",
        attachments: turnAttachmentsFrom(data.attachments),
      });
      this.turn = turn ?? undefined;
      this.plan = undefined;
      this.acpStatus = undefined;
      this.calls = this.calls.clear();
      this.open = this.open.clear();
      return;
    }
    if (
      chunk.type === "data-bex-turn-error" &&
      typeof data.turn === "number" &&
      Number.isSafeInteger(data.turn) &&
      data.turn > 0 &&
      typeof data.errorText === "string"
    ) {
      this.blocks = this.blocks.push({
        type: "turn-error",
        key,
        turn: data.turn,
        errorText: capText(withoutHtmlPage(data.errorText)),
      });
      return;
    }
    if (chunk.type === "data-bex-continuity") {
      const rung = str(data.rung);
      if (rung && rung !== "none")
        this.blocks = this.blocks.push({ type: "continuity", key, rung });
      return;
    }
    const group = classifyAcpPart(chunk);
    if (!group) return;
    if (group.kind === "plan") {
      this.plan ??= index;
      this.blocks = this.blocks.set(this.plan, {
        type: "plan",
        key: `plan-${this.plan}`,
        entries: group.entries,
      });
      return;
    }
    const toolCallId = str(data.toolCallId) || undefined;
    this.appendStep(
      group.kind === "diff"
        ? { ...group, toolCallId }
        : {
            ...group,
            toolCallId,
            turn: this.turn,
            fullOutput: hasFullOutput(chunk),
          },
      sourceTimestampsMs(chunk),
    );
  }
}

// A replay can reach the same block count at text-start or the first
// tool input, well before it has reproduced the visible reply.
function caughtUp(next: TranscriptView, current: TranscriptView): boolean {
  if (next.blocks.size !== current.blocks.size)
    return next.blocks.size > current.blocks.size;
  const tail = next.blocks.last();
  const prior = current.blocks.last();
  if (
    (tail?.type === "text" || tail?.type === "reasoning") &&
    prior?.type === tail.type
  ) {
    return tail.text.length >= prior.text.length;
  }
  if (prior?.type !== "activity") return true;
  if (tail?.type !== "activity") return false;
  if (prior.steps.size !== tail.steps.size)
    return tail.steps.size > prior.steps.size;
  const before = prior.steps.last();
  const after = tail.steps.last();
  if (!before || !after) return true;
  if (before.kind === "thought" && after.kind === "thought")
    return after.text.length >= before.text.length;
  return !isToolStepPending(after) || isToolStepPending(before);
}

interface StreamSnapshot extends TranscriptView {
  status: "ready" | "streaming" | "error";
  error?: Error;
}

export class TranscriptStreamStore {
  private snapshot: StreamSnapshot = { blocks: List(), status: "ready" };
  private listeners = new Set<() => void>();
  private checkpoint?: { id: string; transcript: Transcript };
  private generation = 0;
  private timer?: ReturnType<typeof setTimeout>;

  constructor(
    private sessionId: string,
    private transport: AgentSessionTransport,
  ) {}

  getSnapshot = () => this.snapshot;

  subscribe = (listener: () => void) => {
    this.listeners.add(listener);
    return () => this.listeners.delete(listener);
  };

  private publish(snapshot: StreamSnapshot) {
    const previous = this.snapshot;
    if (
      previous.blocks === snapshot.blocks &&
      previous.status === snapshot.status &&
      previous.error === snapshot.error &&
      previous.acpStatus === snapshot.acpStatus &&
      previous.started === snapshot.started
    )
      return;
    this.snapshot = snapshot;
    for (const listener of this.listeners) listener();
  }

  close = () => {
    this.generation++;
    clearTimeout(this.timer);
    this.timer = undefined;
    this.transport.close();
  };

  resumeStream = async (): Promise<void> => {
    this.close();
    const generation = this.generation;
    let transcript = new Transcript();
    let resume = this.checkpoint;
    const flush = (status: StreamSnapshot["status"], error?: Error) => {
      if (this.generation !== generation) return;
      clearTimeout(this.timer);
      this.timer = undefined;
      const next = transcript.snapshot();
      // Keep the readable transcript in place until a replacement replay
      // catches up. A failed mint or a short cut must not erase history.
      const view =
        caughtUp(next, this.snapshot) ||
        (status === "ready" &&
          next.blocks.size &&
          !this.transport.endedWithoutDone)
          ? next
          : this.snapshot;
      this.publish({ ...view, status, error });
    };
    this.publish({ ...this.snapshot, status: "streaming", error: undefined });
    let reader: ReadableStreamDefaultReader<TranscriptChunk> | undefined;
    try {
      const stream = await this.transport.reconnectToStream({
        chatId: this.sessionId,
        resumeFrom: resume?.id ?? null,
      });
      if (stream && generation === this.generation) {
        reader = stream.getReader();
        while (true) {
          const { done, value } = await reader.read();
          if (done || generation !== this.generation) break;
          if (resume) {
            // Only the gateway's matching start acknowledges the prefix.
            // Older gateways and rejected cursors replay from the beginning.
            if (value.type === "start" && value.eventID === resume.id) {
              transcript = resume.transcript.fork();
              resume = undefined;
              continue;
            }
            if (value.eventID) throw new Error("Unexpected replay cursor");
            this.checkpoint = undefined;
            resume = undefined;
          }
          transcript.apply(value);
          if (value.eventID)
            this.checkpoint = {
              id: value.eventID,
              transcript: transcript.fork(),
            };
          this.timer ??= setTimeout(
            () => flush("streaming"),
            STREAM_THROTTLE_MS,
          );
        }
      }
      flush("ready");
    } catch (err) {
      if (generation !== this.generation) return;
      if (resume) {
        // Retry a failed incremental request once with a fresh ticket and
        // no cursor. Retain the visible history until it catches up.
        this.checkpoint = undefined;
        await this.resumeStream();
        return;
      }
      flush("error", err instanceof Error ? err : new Error(String(err)));
      await reader?.cancel().catch(() => {});
    } finally {
      reader?.releaseLock();
    }
  };
}
