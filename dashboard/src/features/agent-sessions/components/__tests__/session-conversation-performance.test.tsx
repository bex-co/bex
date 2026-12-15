import { act, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { setupVirtualGeometry } from "@/test/virtual-geometry";
import { makeManualStream } from "../../lib/mock-stream";
import { createAgentSessionTransport } from "../../lib/transport";
import { SessionConversationImpl } from "../session-conversation-impl";

const renders = vi.hoisted(() => ({
  user: vi.fn(() => []),
  plan: vi.fn(),
  thought: vi.fn(),
  activity: vi.fn(),
  markdown: vi.fn(),
}));
vi.mock("../../hooks/use-agent-session-turn-skills", () => ({
  useAgentSessionTurnSkills: () => new Map(),
}));
vi.mock("../../hooks/use-agent-session-turn-origins", () => ({
  useAgentSessionTurnOrigins: renders.user,
}));
vi.mock("../activity-group", async (original) => {
  const { ActivityGroup } =
    await original<typeof import("../activity-group")>();
  return {
    ActivityGroup: (props: React.ComponentProps<typeof ActivityGroup>) => {
      renders.activity();
      return <ActivityGroup {...props} />;
    },
  };
});
vi.mock("../reasoning-block", async (original) => {
  const { ReasoningBlock } =
    await original<typeof import("../reasoning-block")>();
  return {
    ReasoningBlock: (props: React.ComponentProps<typeof ReasoningBlock>) => {
      renders.thought(props.streaming);
      return <ReasoningBlock {...props} />;
    },
  };
});
vi.mock("@/common/components/ai-elements/task", async (original) => {
  const task =
    await original<typeof import("@/common/components/ai-elements/task")>();
  return {
    ...task,
    Task: (props: React.ComponentProps<typeof task.Task>) => {
      renders.plan();
      return <task.Task {...props} />;
    },
  };
});
vi.mock("@/common/components/markdown-renderer", async (original) => {
  const { MarkdownRenderer } =
    await original<typeof import("@/common/components/markdown-renderer")>();
  return {
    MarkdownRenderer: (
      props: React.ComponentProps<typeof MarkdownRenderer>,
    ) => {
      renders.markdown(props.content);
      return <MarkdownRenderer {...props} />;
    },
  };
});

function mount() {
  const stream = makeManualStream();
  const transport = createAgentSessionTransport({
    sessionId: "as-transcript",
    mintTicket: async () => ({ ticket: "fixture" }),
    fetch: stream.fetch,
  });
  render(
    <SessionConversationImpl
      sessionId="as-transcript"
      isTerminal={false}
      transport={transport}
    />,
  );
  stream.push({ type: "start", messageId: "durable-example" });
  // Five visible parts per turn plus the turn boundaries.
  for (let turn = 1; turn <= 200; turn++) {
    stream.push({
      type: "data-user-prompt",
      data: { turn, text: "Request " + turn },
    });
    stream.push({ type: "reasoning-start", id: "r" });
    stream.push({ type: "reasoning-delta", id: "r", delta: "Thought " + turn });
    stream.push({ type: "reasoning-end", id: "r" });
    stream.push({ type: "text-start", id: "text" });
    stream.push({ type: "text-delta", id: "text", delta: "Answer " + turn });
    stream.push({ type: "text-end", id: "text" });
    stream.push({
      type: "tool-input-available",
      toolCallId: "read",
      toolName: "Read file",
      input: { file_path: "README.md" },
    });
    stream.push({
      type: "tool-output-available",
      toolCallId: "read",
      output: "done",
    });
    stream.push({
      type: "data-acp-plan",
      data: { entries: [{ content: "Entry " + turn, status: "completed" }] },
    });
  }
  stream.push({ type: "text-start", id: "tail" });
  stream.push({ type: "text-delta", id: "tail", delta: "Live" });
  return stream;
}

afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  vi.clearAllMocks();
});

describe("virtual transcript", () => {
  setupVirtualGeometry({
    rowHeight: (row) =>
      row.querySelector('[aria-expanded="true"]') ? 130 : 24,
  });

  it("bounds a 1,000-part replay and renders only the tail through 50 published deltas", async () => {
    vi.useFakeTimers();
    const clone = vi.spyOn(globalThis, "structuredClone");
    const stream = mount();
    await act(() => vi.advanceTimersByTimeAsync(60));
    const log = screen.getByRole("log");
    const rows = () => log.querySelectorAll("[data-index]");
    expect(rows().length).toBeLessThanOrEqual(42);
    // jsdom does not emit scroll events when scrollTop changes.
    Object.defineProperty(log, "scrollHeight", { value: 100000 });
    fireEvent.scroll(log, { target: { scrollTop: 100000 } });
    expect(screen.getByText("Live")).toBeInTheDocument();
    expect(screen.getByText("Request 200")).toBeInTheDocument();
    expect(rows().length).toBeLessThanOrEqual(42);
    for (const spy of Object.values(renders)) expect(spy).toHaveBeenCalled();
    expect(renders.thought.mock.calls.every(([streaming]) => !streaming)).toBe(
      true,
    );
    for (const spy of Object.values(renders)) spy.mockClear();
    for (let n = 0; n < 50; n++) {
      stream.push({ type: "text-delta", id: "tail", delta: "!" });
      await act(() => vi.advanceTimersByTimeAsync(50));
    }
    expect(screen.getByText("Live" + "!".repeat(50))).toBeInTheDocument();
    expect(renders.user).not.toHaveBeenCalled();
    expect(renders.thought).not.toHaveBeenCalled();
    expect(renders.plan).not.toHaveBeenCalled();
    expect(renders.activity).not.toHaveBeenCalled();
    expect(renders.markdown.mock.calls).toEqual(
      Array.from({ length: 50 }, (_, n) => ["Live" + "!".repeat(n + 1)]),
    );
    // hast-util-sanitize clones the parser's one-field root metadata.
    // No message, part or list may pass through structuredClone.
    for (const [value] of clone.mock.calls)
      expect(value).toEqual({ quirksMode: false });
    await act(async () => stream.done());
  });

  it("remeasures activity, reasoning and plan disclosures without moving the reader", async () => {
    const observers = new Map<Element, ResizeObserverCallback>();
    vi.stubGlobal(
      "ResizeObserver",
      class {
        constructor(private callback: ResizeObserverCallback) {}
        observe(el: Element) {
          observers.set(el, this.callback);
        }
        unobserve(el: Element) {
          observers.delete(el);
        }
        disconnect() {}
      },
    );
    const stream = mount();
    await screen.findByText("Request 1");
    const log = screen.getByRole("log");
    Object.defineProperty(log, "scrollHeight", { value: 10000 });
    fireEvent.scroll(log, { target: { scrollTop: 0 } });
    const visible = () => log.querySelectorAll("[data-index]").length;
    for (const index of [1, 3, 4]) {
      const row = log.querySelector<HTMLElement>(`[data-index="${index}"]`)!;
      const trigger = row.querySelector("button")!;
      const before = visible();
      const expanded = trigger.getAttribute("aria-expanded") === "true";
      const resize = () => {
        fireEvent.click(trigger);
        act(() =>
          observers.get(row)!(
            [{ target: row } as unknown as ResizeObserverEntry],
            {} as ResizeObserver,
          ),
        );
      };
      resize();
      if (expanded) expect(visible()).toBeGreaterThan(before);
      else expect(visible()).toBeLessThan(before);
      expect(log.scrollTop).toBe(0);
      resize();
      expect(visible()).toBe(before);
    }
    await act(async () => stream.done());
  });
});
