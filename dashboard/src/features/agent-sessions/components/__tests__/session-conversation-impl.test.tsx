import { describe, expect, it, vi } from "vitest";
import { render, screen, waitFor, act } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { SessionConversationImpl } from "@/features/agent-sessions/components/session-conversation-impl";
import type { ConversationChatHandle } from "@/features/agent-sessions/components/session-conversation-impl";
import type { ConversationState } from "@/features/agent-sessions/lib/conversation-state";
import { createAgentSessionTransport } from "@/features/agent-sessions/lib/transport";
import {
  makeFixtureFetch,
  makeLiveStreams,
  makeManualStream,
  RUNNING_TRANSCRIPT_HEAD,
  TERMINAL_TRANSCRIPT,
  TIMESTAMPED_ACTIVITY,
  TIMESTAMPED_REASONING,
} from "@/features/agent-sessions/lib/mock-stream";
import type { UIMessageChunk } from "ai";

// The turn-skill pills read GraphQL (ADR099); these suites replay the stream
// without an Apollo client and cover no skills.
vi.mock(
  "@/features/agent-sessions/hooks/use-agent-session-turn-skills",
  () => ({
    useAgentSessionTurnSkills: () => new Map(),
  }),
);

// Steer origins read the detail page's GraphQL session (w9/m344). One suite
// below has PR feedback start turn 2 of "as-steered"; every other session and
// turn has none.
const STEERED_COMMENT_URL =
  "https://github.com/acme/widgets/pull/7#issuecomment-22";
const STEERED_RUN_URL = "https://github.com/acme/widgets/actions/runs/33";
vi.mock(
  "@/features/agent-sessions/hooks/use-agent-session-turn-origins",
  () => ({
    useAgentSessionTurnOrigins: (sessionId: string, turn: number | null) =>
      sessionId === "as-steered" && turn === 2
        ? [
            { kind: "pr_comment", author: "bob", url: STEERED_COMMENT_URL },
            { kind: "ci_failure", author: null, url: STEERED_RUN_URL },
          ]
        : [],
  }),
);

const mintTicket = async () => ({ ticket: "fixture-ticket" });

describe("SessionConversationImpl", () => {
  it("renders a terminal session's grouped transcript and settles on [DONE]", async () => {
    const transport = createAgentSessionTransport({
      sessionId: "as-term",
      mintTicket,
      fetch: makeFixtureFetch(TERMINAL_TRANSCRIPT, { terminal: true }),
    });

    render(
      <SessionConversationImpl
        sessionId="as-term"
        isTerminal
        transport={transport}
      />,
    );

    // The plan checklist renders its entries inline (not folded, not collapsed).
    await waitFor(() =>
      expect(screen.getByText("Edit the result file")).toBeInTheDocument(),
    );
    expect(screen.getByText("Run the tests")).toBeInTheDocument();

    // The tool + diff + terminal parts (one ACP call, shared toolCallId) fold
    // into ONE activity group whose collapsed summary counts the call once, as
    // an edit (no derived duration on a one-frame replay). The reasoning right
    // before the call joins that group rather than standing alone. The tool
    // name, the thought and the terminal output stay hidden until the group is
    // expanded.
    expect(
      screen.getByText("Edited 1 file · Thought 1 time"),
    ).toBeInTheDocument();
    expect(screen.queryByText("Thought")).not.toBeInTheDocument();
    expect(
      screen.queryByText(/The task asks me to edit the file/),
    ).not.toBeInTheDocument();
    expect(screen.queryByText("acp_agent")).not.toBeInTheDocument();

    // The final assistant text (markdown) renders.
    expect(screen.getByText(/Task committed\./)).toBeInTheDocument();

    // A terminal session settles: the footer appears once [DONE] lands and the
    // chat is ready.
    await waitFor(() =>
      expect(screen.getByText("Session ended.")).toBeInTheDocument(),
    );

    // Expanding the activity group reveals each step (a vertical timeline): the
    // thought, still collapsed, then the tool call and the folded diff.
    await userEvent.click(screen.getByText("Edited 1 file · Thought 1 time"));
    expect(screen.getByText("acp_agent")).toBeInTheDocument();
    expect(screen.getByText(/committed by the agent/)).toBeInTheDocument();
    expect(
      screen.queryByText(/The task asks me to edit the file/),
    ).not.toBeInTheDocument();

    // Expanding the thought reveals its content.
    await userEvent.click(screen.getByText("Thought"));
    expect(
      screen.getByText(/The task asks me to edit the file/),
    ).toBeInTheDocument();
  });

  it("renders the continuity annotation as an honest system line (w5/m84)", async () => {
    const transcript = [
      { type: "start", messageId: "asm-continuity" },
      {
        type: "data-user-prompt",
        data: { turn: 1, text: "fix the translation", complete: true },
      },
      { type: "text-start", id: "t1" },
      { type: "text-delta", id: "t1", delta: "done" },
      { type: "text-end", id: "t1" },
      {
        type: "data-user-prompt",
        data: { turn: 2, text: "try again", complete: true },
      },
      // A fresh sandbox generation primed from the durable transcript (ladder
      // rung 2) announces itself; the reader must not assume the agent
      // literally remembers.
      { type: "data-bex-continuity", data: { rung: "transcript-reprime" } },
      // A rung this build doesn't know must render NOTHING — a wrong fidelity
      // claim is worse than silence.
      { type: "data-bex-continuity", data: { rung: "future-unknown-rung" } },
      { type: "text-start", id: "t2" },
      { type: "text-delta", id: "t2", delta: "continuing in context" },
      { type: "text-end", id: "t2" },
      { type: "finish" },
    ] as UIMessageChunk[];
    const transport = createAgentSessionTransport({
      sessionId: "as-continuity",
      mintTicket,
      fetch: makeFixtureFetch(transcript, { terminal: true }),
    });

    render(
      <SessionConversationImpl
        sessionId="as-continuity"
        isTerminal
        transport={transport}
      />,
    );

    expect(
      await screen.findByText(
        "Agent restarted — context rebuilt from the session history.",
      ),
    ).toBeInTheDocument();
    expect(screen.getByText("continuing in context")).toBeInTheDocument();
    // The unknown rung rendered nothing: no other continuity line exists.
    expect(
      screen.queryByText("Agent resumed with its restored conversation state."),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByText(
        "Agent restarted — the original task was re-delivered.",
      ),
    ).not.toBeInTheDocument();
  });

  it("says above a PR-steered turn what steered it, and nothing above the task (w9/m344)", async () => {
    const transcript = [
      { type: "start", messageId: "asm-steered" },
      {
        type: "data-user-prompt",
        data: { turn: 1, text: "fix the flaky test", complete: true },
      },
      { type: "text-start", id: "t1" },
      { type: "text-delta", id: "t1", delta: "pushed a fix" },
      { type: "text-end", id: "t1" },
      {
        type: "data-user-prompt",
        data: { turn: 2, text: "address the PR feedback", complete: true },
      },
      { type: "text-start", id: "t2" },
      { type: "text-delta", id: "t2", delta: "addressed" },
      { type: "text-end", id: "t2" },
      { type: "finish" },
    ] as UIMessageChunk[];
    const transport = createAgentSessionTransport({
      sessionId: "as-steered",
      mintTicket,
      fetch: makeFixtureFetch(transcript, { terminal: true }),
    });

    render(
      <SessionConversationImpl
        sessionId="as-steered"
        isTerminal
        transport={transport}
      />,
    );

    const steered = await screen.findByText("address the PR feedback");
    // One annotation, for turn 2 only: the original task (turn 1) has none.
    const [origins, ...others] = screen.getAllByRole("list", {
      name: "What steered this turn",
    });
    expect(others).toHaveLength(0);
    expect(
      screen.getByText("fix the flaky test").compareDocumentPosition(origins) &
        Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    expect(
      origins.compareDocumentPosition(steered) &
        Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    expect(
      screen.getByRole("link", { name: "Steered by a PR comment from @bob" }),
    ).toHaveAttribute("href", STEERED_COMMENT_URL);
    expect(
      screen.getByRole("link", { name: "Steered by a failed CI run" }),
    ).toHaveAttribute("href", STEERED_RUN_URL);
  });

  it("replays a historical failure through the real SDK and renders later native continuity and answer", async () => {
    const onChatStateChange = vi.fn();
    const transcript: UIMessageChunk[] = [
      { type: "start", messageId: "asm-recovered" },
      {
        type: "data-user-prompt",
        data: {
          turn: 4,
          text: "failed attempt",
          settled: true,
          complete: true,
        },
      },
      {
        type: "data-bex-turn-error",
        data: { turn: 4, errorText: "session/load: Query closed [REDACTED]" },
      },
      {
        type: "data-user-prompt",
        data: {
          turn: 5,
          text: "resume successfully",
          settled: true,
          complete: true,
        },
      },
      { type: "data-bex-continuity", data: { rung: "session-load" } },
      { type: "text-start", id: "recovered" },
      { type: "text-delta", id: "recovered", delta: "MARIGOLD742/37" },
      { type: "text-end", id: "recovered" },
      { type: "finish" },
    ];
    render(
      <SessionConversationImpl
        sessionId="as-recovered"
        isTerminal
        onChatStateChange={onChatStateChange}
        transport={createAgentSessionTransport({
          sessionId: "as-recovered",
          mintTicket,
          fetch: makeFixtureFetch(transcript, { terminal: true }),
        })}
      />,
    );

    expect(await screen.findByText("MARIGOLD742/37")).toBeInTheDocument();
    const failure = screen.getByText(
      "Turn 4 failed: session/load: Query closed [REDACTED]",
    );
    const hint = screen.getByText(
      "Agent resumed with its restored conversation state.",
    );
    expect(
      failure.compareDocumentPosition(hint) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    expect(
      screen.queryByText("Some assistant output could not be preserved"),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByText("The conversation stream is unavailable right now."),
    ).not.toBeInTheDocument();
    await waitFor(() =>
      expect(screen.getByText("Session ended.")).toBeInTheDocument(),
    );
    expect(onChatStateChange.mock.lastCall?.[0]).not.toBeNull();
  });

  it("keeps current raw errors fatal in the SDK stream", async () => {
    const onChatStateChange = vi.fn();
    const transcript: UIMessageChunk[] = [
      { type: "start", messageId: "asm-current-error" },
      { type: "error", errorText: "current turn failed" },
      { type: "text-start", id: "unreachable" },
      { type: "text-delta", id: "unreachable", delta: "must not render" },
      { type: "text-end", id: "unreachable" },
      { type: "finish" },
    ];
    render(
      <SessionConversationImpl
        sessionId="as-current-error"
        isTerminal
        onChatStateChange={onChatStateChange}
        transport={createAgentSessionTransport({
          sessionId: "as-current-error",
          mintTicket,
          fetch: makeFixtureFetch(transcript, { terminal: true }),
        })}
      />,
    );
    await waitFor(() => {
      expect(
        onChatStateChange.mock.calls.some(([handle]) => handle !== null),
      ).toBe(true);
      expect(onChatStateChange.mock.lastCall?.[0]).toBeNull();
    });
    expect(screen.queryByText("must not render")).not.toBeInTheDocument();
    expect(screen.queryByText("Session ended.")).not.toBeInTheDocument();
  });

  it("renders durable user prompts in turn order after refresh", async () => {
    const transcript = [
      { type: "start", messageId: "asm-durable" },
      {
        type: "data-user-prompt",
        data: { turn: 1, text: "initial durable prompt", complete: true },
      },
      { type: "text-start", id: "t1" },
      { type: "text-delta", id: "t1", delta: "first answer" },
      { type: "text-end", id: "t1" },
      {
        type: "data-user-prompt",
        data: {
          turn: 2,
          text: "follow-up survives refresh",
          complete: false,
          truncated: true,
          reason: "quota",
        },
      },
      { type: "text-start", id: "t2" },
      { type: "text-delta", id: "t2", delta: "second answer" },
      { type: "text-end", id: "t2" },
      { type: "finish" },
    ] as UIMessageChunk[];
    const transport = createAgentSessionTransport({
      sessionId: "as-durable-prompts",
      mintTicket,
      fetch: makeFixtureFetch(transcript, { terminal: true }),
    });

    render(
      <SessionConversationImpl
        sessionId="as-durable-prompts"
        isTerminal
        transport={transport}
      />,
    );

    expect(
      await screen.findByText("initial durable prompt"),
    ).toBeInTheDocument();
    expect(screen.getByText("first answer")).toBeInTheDocument();
    expect(screen.getByText("follow-up survives refresh")).toBeInTheDocument();
    expect(screen.getByText("second answer")).toBeInTheDocument();
    expect(
      screen.getByText(/Some assistant output could not be preserved: quota/),
    ).toBeInTheDocument();
  });

  it("appends parts incrementally as a running session live-tails", async () => {
    const manual = makeManualStream();
    const transport = createAgentSessionTransport({
      sessionId: "as-run",
      mintTicket,
      fetch: manual.fetch,
    });

    render(
      <SessionConversationImpl
        sessionId="as-run"
        isTerminal={false}
        transport={transport}
      />,
    );

    // Push the opening slice (start + plan + first reasoning chunk).
    await act(async () => {
      for (const chunk of RUNNING_TRANSCRIPT_HEAD) manual.push(chunk);
    });
    await waitFor(() =>
      expect(screen.getByText("Edit the result file")).toBeInTheDocument(),
    );
    // The final answer has not streamed yet.
    expect(screen.queryByText(/Task committed\./)).not.toBeInTheDocument();
    // Not terminal → no "Session ended." note.
    expect(screen.queryByText("Session ended.")).not.toBeInTheDocument();

    // Live-tail the remaining chunks; the text answer appends without a reload.
    const rest = TERMINAL_TRANSCRIPT.slice(RUNNING_TRANSCRIPT_HEAD.length);
    await act(async () => {
      for (const chunk of rest) manual.push(chunk as UIMessageChunk);
      manual.done();
    });
    await waitFor(() =>
      expect(screen.getByText(/Task committed\./)).toBeInTheDocument(),
    );
  });

  it("ends the stream each re-attach replaces, and the last one when the column leaves (w6/171)", async () => {
    // A closed session started from Connect: the page attaches while it reads
    // `resuming`, re-attaches when the sandbox binds and again when the start
    // settles. The gateway counts every open stream against the person's five
    // sessions until the client hangs up, so only the newest may stay open.
    const streams = makeLiveStreams();
    const transport = createAgentSessionTransport({
      sessionId: "as-started",
      mintTicket,
      fetch: streams.fetch,
    });
    const column = (sandboxId: string, settled: boolean) => (
      <SessionConversationImpl
        sessionId="as-started"
        isTerminal={settled}
        phase={settled ? "completed" : "resuming"}
        attachSignal={`3:${sandboxId}:${settled}`}
        transport={transport}
      />
    );
    const open = () => streams.opened.map((s) => !s.signal.aborted);

    const { rerender, unmount } = render(column("", false));
    await waitFor(() => expect(open()).toEqual([true]));
    await act(async () => {
      for (const chunk of RUNNING_TRANSCRIPT_HEAD)
        streams.opened[0].push(chunk);
    });
    await waitFor(() =>
      expect(screen.getByText("Edit the result file")).toBeInTheDocument(),
    );

    rerender(column("sbx-1", false));
    await waitFor(() => expect(open()).toEqual([false, true]));

    rerender(column("sbx-1", true));
    await waitFor(() => expect(open()).toEqual([false, false, true]));
    // Ending a replaced stream keeps the transcript it delivered.
    expect(screen.getByText("Edit the result file")).toBeInTheDocument();

    unmount();
    expect(open()).toEqual([false, false, false]);
  });

  // `[DONE]` ends a stream only once its turn has settled (ADR047 D9,
  // w3/m406). A stream the gateway closed without it was cut first — its
  // sandbox did not serve in time, or its driver connection dropped — and the
  // column attaches again while the session works, so the turn keeps showing
  // live without a reload.
  it("attaches again to a stream cut before its turn settled, and not after [DONE]", async () => {
    const streams = makeLiveStreams();
    const transport = createAgentSessionTransport({
      sessionId: "as-cut",
      mintTicket,
      fetch: streams.fetch,
    });
    render(
      <SessionConversationImpl
        sessionId="as-cut"
        isTerminal={false}
        phase="running"
        attachSignal="2:sbx-1:false"
        transport={transport}
      />,
    );
    await waitFor(() => expect(streams.opened).toHaveLength(1));
    await act(async () => {
      for (const chunk of RUNNING_TRANSCRIPT_HEAD)
        streams.opened[0].push(chunk);
      streams.opened[0].cut();
    });
    await waitFor(() => expect(streams.opened).toHaveLength(2), {
      timeout: 3000,
    });
    await act(async () => {
      for (const chunk of TERMINAL_TRANSCRIPT) streams.opened[1].push(chunk);
      streams.opened[1].done();
    });
    await waitFor(() =>
      expect(screen.getByText(/Task committed\./)).toBeInTheDocument(),
    );
    await act(() => new Promise((resolve) => setTimeout(resolve, 1500)));
    expect(streams.opened).toHaveLength(2);
  });

  it("does not attach again to a cut stream once the session has settled", async () => {
    const streams = makeLiveStreams();
    const transport = createAgentSessionTransport({
      sessionId: "as-cut-done",
      mintTicket,
      fetch: streams.fetch,
    });
    render(
      <SessionConversationImpl
        sessionId="as-cut-done"
        isTerminal
        phase="completed"
        attachSignal="2:sbx-1:true"
        transport={transport}
      />,
    );
    await waitFor(() => expect(streams.opened).toHaveLength(1));
    await act(async () => {
      for (const chunk of TERMINAL_TRANSCRIPT) streams.opened[0].push(chunk);
      streams.opened[0].cut();
    });
    await act(() => new Promise((resolve) => setTimeout(resolve, 1500)));
    expect(streams.opened).toHaveLength(1);
  });

  it("reads as connecting, not as an empty conversation, while a re-attach replaces its stream", async () => {
    // Ending the replaced stream settles the mount replay; until the
    // re-attach's own replay settles, the column is still connecting.
    const streams = makeLiveStreams();
    let releaseSecondMint!: () => void;
    let mints = 0;
    const heldMint = async () => {
      const mint = ++mints;
      if (mint === 2) {
        await new Promise<void>((resolve) => {
          releaseSecondMint = resolve;
        });
      }
      return { ticket: `ticket-${mint}` };
    };
    const transport = createAgentSessionTransport({
      sessionId: "as-empty",
      mintTicket: heldMint,
      fetch: streams.fetch,
    });
    const column = (attachSignal: string) => (
      <SessionConversationImpl
        sessionId="as-empty"
        isTerminal={false}
        phase="running"
        attachSignal={attachSignal}
        transport={transport}
      />
    );

    const { rerender } = render(column("1:sbx-1:false"));
    await waitFor(() => expect(streams.opened).toHaveLength(1));
    rerender(column("2:sbx-1:false"));
    expect(streams.opened[0].signal.aborted).toBe(true);
    // Let the ended stream settle its resume request.
    await act(async () => {
      await new Promise((resolve) => setTimeout(resolve, 100));
    });
    expect(
      screen.getByLabelText("Connecting to the session stream…"),
    ).toBeInTheDocument();
    expect(screen.queryByText("No conversation yet.")).not.toBeInTheDocument();

    await act(async () => releaseSecondMint());
    await waitFor(() => expect(streams.opened).toHaveLength(2));
    await act(async () => streams.opened[1].done());
    await waitFor(() =>
      expect(screen.getByText("No conversation yet.")).toBeInTheDocument(),
    );
  });

  it("folds consecutive tool and diff parts into one activity group", async () => {
    // The driver now emits real dynamic tool parts (true names) and typed
    // `data-acp-diff` parts — no synthetic command collapse. Consecutive tool +
    // diff parts still fold into ONE signal-first summary line (w10/m16 t005).
    const GROUPED: UIMessageChunk[] = [
      { type: "start", messageId: "asm-g" },
      {
        type: "tool-input-start",
        toolCallId: "gt1",
        toolName: "search",
        dynamic: true,
      },
      {
        type: "tool-input-available",
        toolCallId: "gt1",
        toolName: "search",
        input: { q: "x" },
        dynamic: true,
      },
      {
        type: "tool-output-available",
        toolCallId: "gt1",
        output: { hits: 2 },
        dynamic: true,
      },
      {
        type: "data-acp-diff",
        data: {
          path: "main.go",
          oldText: "",
          newText: "package main\n",
          toolCallId: "gt1",
        },
      } as UIMessageChunk,
      {
        type: "tool-input-start",
        toolCallId: "gt2",
        toolName: "read_file",
        dynamic: true,
      },
      {
        type: "tool-input-available",
        toolCallId: "gt2",
        toolName: "read_file",
        input: { path: "main.go" },
        dynamic: true,
      },
      {
        type: "tool-output-available",
        toolCallId: "gt2",
        output: { bytes: 12 },
        dynamic: true,
      },
      { type: "finish" },
    ];

    const transport = createAgentSessionTransport({
      sessionId: "as-group",
      mintTicket,
      fetch: makeFixtureFetch(GROUPED, { terminal: true }),
    });

    render(
      <SessionConversationImpl
        sessionId="as-group"
        isTerminal
        transport={transport}
      />,
    );

    // A single activity group folds the two tools + the diff under one
    // summary line: the search that produced a diff is an edit. Its steps are
    // collapsed until expanded.
    const summary = await screen.findByText("Read 1 file · Edited 1 file");
    expect(summary).toBeInTheDocument();
    expect(screen.getAllByText(/Read 1 file/)).toHaveLength(1);
    expect(screen.queryByText("search")).not.toBeInTheDocument();

    // Expanding reveals every folded step in the one group.
    await userEvent.click(summary);
    expect(screen.getByText("search")).toBeInTheDocument();
    expect(screen.getByText("read_file")).toBeInTheDocument();
    expect(screen.getByText("main.go")).toBeInTheDocument();
  });

  it("collapses ACP plan snapshots to the latest and never spins after settle", async () => {
    // ACP re-sends the whole plan on every update. Two snapshots must render ONE
    // plan checklist showing the LATEST statuses — not a stack of stale snapshots
    // each frozen (and, pre-fix, spinning) at its own in_progress state (ADR051).
    const PLAN_SNAPSHOTS: UIMessageChunk[] = [
      { type: "start", messageId: "asm-p" },
      {
        type: "data-acp-plan",
        data: {
          entries: [
            { content: "Wire the handler", status: "in_progress" },
            { content: "Open a draft PR", status: "pending" },
          ],
        },
      } as UIMessageChunk,
      {
        type: "data-acp-plan",
        data: {
          entries: [
            { content: "Wire the handler", status: "completed" },
            { content: "Open a draft PR", status: "in_progress" },
          ],
        },
      } as UIMessageChunk,
      { type: "finish" },
    ];
    const transport = createAgentSessionTransport({
      sessionId: "as-plan",
      mintTicket,
      fetch: makeFixtureFetch(PLAN_SNAPSHOTS, { terminal: true }),
    });

    const { container } = render(
      <SessionConversationImpl
        sessionId="as-plan"
        isTerminal
        transport={transport}
      />,
    );

    await waitFor(() =>
      expect(screen.getByText("Wire the handler")).toBeInTheDocument(),
    );
    // ONE plan block (one "Plan" trigger, each entry once) — snapshots collapsed.
    expect(screen.getAllByText("Plan")).toHaveLength(1);
    expect(screen.getAllByText("Wire the handler")).toHaveLength(1);
    expect(screen.getAllByText("Open a draft PR")).toHaveLength(1);

    // Settled terminal session: no spinner anywhere (the forever-spin regression).
    await waitFor(() =>
      expect(screen.getByText("Session ended.")).toBeInTheDocument(),
    );
    expect(container.querySelector(".animate-spin")).toBeNull();
  });

  // The icon is hidden from a screen reader and a line through the words says
  // nothing to it (w3-routine/279).
  it("says each plan step's drawn status in words only a screen reader gets", async () => {
    const manual = makeManualStream();
    render(
      <SessionConversationImpl
        sessionId="as-plan-words"
        isTerminal={false}
        transport={createAgentSessionTransport({
          sessionId: "as-plan-words",
          mintTicket,
          fetch: manual.fetch,
        })}
      />,
    );
    await act(async () => {
      manual.push({ type: "start", messageId: "asm-pw" });
      manual.push({
        type: "data-acp-plan",
        data: {
          entries: [
            { content: "Wire the handler", status: "completed" },
            { content: "Run the tests", status: "in_progress" },
            { content: "Open a draft PR", status: "pending" },
            { content: "Tell the team" },
          ],
        },
      } as UIMessageChunk);
    });
    const step = (words: string) => screen.getByText(words).textContent;

    await screen.findByText("Wire the handler");
    expect(step("Wire the handler")).toBe("Done: Wire the handler");
    expect(step("Run the tests")).toBe("Running: Run the tests");
    expect(step("Open a draft PR")).toBe("Pending: Open a draft PR");
    expect(step("Tell the team")).toBe("Pending: Tell the team");
    for (const words of ["Done:", "Running:"]) {
      const hidden = screen.getByText(words);
      expect(hidden).toHaveClass("sr-only");
      // Not anchored in its step, it stretches the page to the transcript's
      // full height. jsdom has no layout to measure that with.
      expect(hidden.parentElement).toHaveClass("relative");
    }

    // The session settles with a step still in_progress: it is drawn as
    // pending, so it must not read as running.
    await act(async () => {
      manual.push({ type: "finish" });
      manual.done();
    });
    await waitFor(() =>
      expect(step("Run the tests")).toBe("Pending: Run the tests"),
    );
    expect(step("Wire the handler")).toBe("Done: Wire the handler");
    expect(screen.queryByText("Running:")).not.toBeInTheDocument();
  });

  it("renders native tool titles and inline commands without trivial ack noise", async () => {
    const TOOL: UIMessageChunk[] = [
      { type: "start", messageId: "asm-e" },
      {
        type: "tool-input-start",
        toolCallId: "e1",
        toolName: "List files",
        dynamic: true,
      },
      {
        type: "tool-input-available",
        toolCallId: "e1",
        toolName: "List files",
        input: { command: "ls -la" },
        dynamic: true,
      },
      {
        type: "tool-output-available",
        toolCallId: "e1",
        output: { ok: true },
        dynamic: true,
      },
      { type: "finish" },
    ];
    const transport = createAgentSessionTransport({
      sessionId: "as-tool",
      mintTicket,
      fetch: makeFixtureFetch(TOOL, { terminal: true }),
    });

    const { container } = render(
      <SessionConversationImpl
        sessionId="as-tool"
        isTerminal
        transport={transport}
      />,
    );

    const summary = await screen.findByText("Ran 1 command");
    await userEvent.click(summary);

    expect(screen.getByText("List files")).toBeInTheDocument();
    // Command lifted inline as a compact code line; trivial {ok:true} ack dropped
    // (no raw JSON output blob).
    expect(screen.getByText("ls -la")).toBeInTheDocument();
    expect(container.textContent).not.toContain('"ok"');
  });

  it("reports stream status via onChatStateChange", async () => {
    const onChatStateChange = vi.fn();
    const transport = createAgentSessionTransport({
      sessionId: "as-handle",
      mintTicket,
      fetch: makeFixtureFetch(TERMINAL_TRANSCRIPT, { terminal: true }),
    });

    render(
      <SessionConversationImpl
        sessionId="as-handle"
        isTerminal
        transport={transport}
        onChatStateChange={onChatStateChange}
      />,
    );

    await waitFor(() => expect(onChatStateChange).toHaveBeenCalled());
    const handle = onChatStateChange.mock.calls.at(
      -1,
    )?.[0] as ConversationChatHandle | null;
    expect(handle).not.toBeNull();
    expect(typeof handle?.status).toBe("string");
  });

  it("shows the skeleton, not the empty-conversation copy, while the resume request is in flight", async () => {
    // The resume GET (ticket mint + fetch) is a real async round trip; `status`
    // stays "ready" for its whole duration and — on a 204 (nothing to resume) —
    // forever after. Before the fix, that "ready" + empty window rendered "No
    // conversation yet." immediately on mount, ahead of the real answer.
    let resolveFetch!: (response: Response) => void;
    const pending = new Promise<Response>((resolve) => {
      resolveFetch = resolve;
    });
    const transport = createAgentSessionTransport({
      sessionId: "as-slow-resume",
      mintTicket,
      fetch: (() => pending) as typeof globalThis.fetch,
    });

    render(
      <SessionConversationImpl
        sessionId="as-slow-resume"
        isTerminal={false}
        transport={transport}
      />,
    );

    // While the resume request is still unresolved: no premature empty state.
    expect(screen.queryByText("No conversation yet.")).not.toBeInTheDocument();

    // Resolve as a 204 — a genuinely empty session with nothing to resume.
    await act(async () => {
      resolveFetch(new Response(null, { status: 204 }));
    });

    // Only now, once the resume attempt has actually settled, is "No
    // conversation yet." the correct (and shown) state.
    await waitFor(() =>
      expect(screen.getByText("No conversation yet.")).toBeInTheDocument(),
    );
  });

  it("reports a session switched in place as connecting until its own replay settles", async () => {
    // A new session id gets a fresh stream store. Until that
    // chat's replay settles it must read as connecting — never as a healthy
    // "live" stream the steering composer could post into.
    const states: ConversationState[] = [];
    const onConversationStateChange = (state: ConversationState) => {
      states.push(state);
    };
    const failingFetch = (async () =>
      new Response("nope", { status: 503 })) as typeof globalThis.fetch;
    const { rerender } = render(
      <SessionConversationImpl
        sessionId="as-before"
        isTerminal={false}
        transport={createAgentSessionTransport({
          sessionId: "as-before",
          mintTicket,
          fetch: failingFetch,
        })}
        onConversationStateChange={onConversationStateChange}
      />,
    );
    await waitFor(() =>
      expect(
        screen.getByText("The conversation stream is unavailable right now."),
      ).toBeInTheDocument(),
    );
    expect(states.at(-1)).toBe("broken");

    let resolveFetch!: (response: Response) => void;
    const pending = new Promise<Response>((resolve) => {
      resolveFetch = resolve;
    });
    states.length = 0;
    rerender(
      <SessionConversationImpl
        sessionId="as-after"
        isTerminal={false}
        transport={createAgentSessionTransport({
          sessionId: "as-after",
          mintTicket,
          fetch: (() => pending) as typeof globalThis.fetch,
        })}
        onConversationStateChange={onConversationStateChange}
      />,
    );
    expect(states).toEqual(["connecting"]);
    expect(
      screen.getByLabelText("Connecting to the session stream…"),
    ).toBeInTheDocument();

    await act(async () => {
      resolveFetch(new Response(null, { status: 204 }));
    });
    await waitFor(() =>
      expect(screen.getByText("No conversation yet.")).toBeInTheDocument(),
    );
    expect(states).toEqual(["connecting", "live"]);
  });

  it("shows the degraded state when the stream errors", async () => {
    const failingFetch = (async () =>
      new Response("nope", { status: 503 })) as typeof globalThis.fetch;
    const transport = createAgentSessionTransport({
      sessionId: "as-err",
      mintTicket,
      fetch: failingFetch,
    });

    const onChatStateChange = vi.fn();
    render(
      <SessionConversationImpl
        sessionId="as-err"
        isTerminal={false}
        transport={transport}
        onChatStateChange={onChatStateChange}
      />,
    );

    await waitFor(() =>
      expect(
        screen.getByText("The conversation stream is unavailable right now."),
      ).toBeInTheDocument(),
    );
    // The steering handle is withheld (null) while the stream is errored.
    await waitFor(() => expect(onChatStateChange).toHaveBeenCalledWith(null));
  });

  it("shows healthy connecting copy, never failure copy, when Creating hits an attach race", async () => {
    const failingFetch = (async () =>
      new Response("not ready", { status: 503 })) as typeof globalThis.fetch;
    const transport = createAgentSessionTransport({
      sessionId: "as-creating-race",
      mintTicket,
      fetch: failingFetch,
    });

    render(
      <SessionConversationImpl
        sessionId="as-creating-race"
        phase="creating"
        isTerminal={false}
        transport={transport}
      />,
    );

    await waitFor(() =>
      expect(
        screen.getByLabelText("Connecting to the session stream…"),
      ).toBeInTheDocument(),
    );
    expect(
      screen.queryByText("The conversation stream is unavailable right now."),
    ).not.toBeInTheDocument();
  });
});

describe("durable source timestamps", () => {
  it("renders the same activity duration on one-frame replay and live tail", async () => {
    const replay = createAgentSessionTransport({
      sessionId: "as-timed-replay",
      mintTicket,
      fetch: makeFixtureFetch(TIMESTAMPED_ACTIVITY, { terminal: true }),
    });
    const { unmount } = render(
      <SessionConversationImpl
        sessionId="as-timed-replay"
        isTerminal
        transport={replay}
      />,
    );
    expect(await screen.findByText("40s")).toBeInTheDocument();
    unmount();

    const manual = makeManualStream();
    const live = createAgentSessionTransport({
      sessionId: "as-timed-live",
      mintTicket,
      fetch: manual.fetch,
    });
    render(
      <SessionConversationImpl
        sessionId="as-timed-live"
        isTerminal={false}
        transport={live}
      />,
    );
    await act(async () => {
      for (const chunk of TIMESTAMPED_ACTIVITY) {
        manual.push(chunk);
      }
      manual.done();
    });
    expect(await screen.findByText("40s")).toBeInTheDocument();
  });

  it("renders Thought for Ns from persisted reasoning timestamps on replay", async () => {
    const transport = createAgentSessionTransport({
      sessionId: "as-timed-rsn",
      mintTicket,
      fetch: makeFixtureFetch(TIMESTAMPED_REASONING, { terminal: true }),
    });
    render(
      <SessionConversationImpl
        sessionId="as-timed-rsn"
        isTerminal
        transport={transport}
      />,
    );
    expect(await screen.findByText("Thought for 12s")).toBeInTheDocument();
  });

  it("shows no duration for mixed and invalid optional timing", async () => {
    const mixed: UIMessageChunk[] = [
      { type: "start", messageId: "asm-mixed" },
      {
        type: "tool-input-start",
        toolCallId: "m1",
        toolName: "search",
        dynamic: true,
      },
      {
        type: "tool-input-available",
        toolCallId: "m1",
        toolName: "search",
        input: { q: "x" },
        dynamic: true,
        at: "not-a-clock",
      } as UIMessageChunk,
      {
        type: "tool-output-available",
        toolCallId: "m1",
        output: { hits: 1 },
        dynamic: true,
      },
      { type: "finish" },
    ];
    const transport = createAgentSessionTransport({
      sessionId: "as-mixed",
      mintTicket,
      fetch: makeFixtureFetch(mixed, { terminal: true }),
    });
    render(
      <SessionConversationImpl
        sessionId="as-mixed"
        isTerminal
        transport={transport}
      />,
    );
    expect(await screen.findByText("Searched 1 time")).toBeInTheDocument();
    expect(screen.queryByText(/^~?\d+(m|s)/)).not.toBeInTheDocument();
  });
});

describe("durable cursor transitions", () => {
  const frame = (chunk: UIMessageChunk, cursor?: string) =>
    (cursor ? "id: " + cursor + "\n" : "") +
    "data: " +
    JSON.stringify(chunk) +
    "\n\n";
  const start = (cursor?: string) => frame({ type: "start" }, cursor);
  const prompt = (turn: number) =>
    frame(
      { type: "data-user-prompt", data: { turn, text: "Prompt " + turn } },
      "t:" + turn,
    );
  const answer = (delta: string, cursor?: string) =>
    frame({ type: "text-start", id: "t" }) +
    frame({ type: "text-delta", id: "t", delta }) +
    frame({ type: "text-end", id: "t" }, cursor);
  const done = "data: [DONE]\n\n";
  const first = start() + prompt(1) + answer("First answer", "p:1:3") + done;

  function replay(...responses: (string | Response)[]) {
    const cursors: (string | null)[] = [];
    const mint = vi.fn(mintTicket);
    const transport = createAgentSessionTransport({
      sessionId: "as-resume",
      mintTicket: mint,
      fetch: async (_, init) => {
        cursors.push(new Headers(init?.headers).get("Last-Event-ID"));
        const next = responses.shift();
        if (next === undefined) throw new Error("Unexpected attach");
        return typeof next === "string" ? new Response(next) : next;
      },
    });
    const column = (
      signal: string,
      settledWarnings?: Map<number, string | null>,
    ) => (
      <SessionConversationImpl
        sessionId="as-resume"
        isTerminal={signal.endsWith(":true")}
        attachSignal={signal}
        paused={signal === "2::false"}
        transport={transport}
        settledWarnings={settledWarnings}
      />
    );
    const { rerender } = render(column("1:box:false"));
    return {
      cursors,
      mint,
      transport,
      transition: (...args: Parameters<typeof column>) =>
        rerender(column(...args)),
    };
  }

  it("skips mint and GET at clean settlement and sandbox release, then appends a steer", async () => {
    const { cursors, mint, transport, transition } = replay(
      first,
      start("p:1:3") + prompt(2) + answer("Second answer", "p:2:1") + done,
      start("p:2:1") + done,
    );
    await screen.findByText("First answer");
    expect(transport.completedCleanly).toBe(true);
    transition("1:box:true", new Map([[1, "quota"]]));
    expect(await screen.findByText(/quota/)).toBeInTheDocument();
    transition("1::true");
    expect(mint).toHaveBeenCalledTimes(1);
    expect(cursors).toEqual([null]);
    transition("2::false");
    expect(screen.getByText("First answer")).toBeInTheDocument();
    expect(mint).toHaveBeenCalledTimes(1);
    transition("2:next:false");
    expect(screen.getByText("First answer")).toBeInTheDocument();
    await screen.findByText("Second answer");
    expect(cursors).toEqual([null, "p:1:3"]);
    transition("2:replacement:false");
    await waitFor(() => expect(cursors).toEqual([null, "p:1:3", "p:2:1"]));
    await waitFor(() => expect(transport.completedCleanly).toBe(true));
    for (const text of [
      "Prompt 1",
      "First answer",
      "Prompt 2",
      "Second answer",
    ])
      expect(screen.getAllByText(text)).toHaveLength(1);
  });

  it.each(["cut", "partial", "error"])(
    "recovers the harvested reply when a %s stream settles",
    async (kind) => {
      const tail =
        kind === "partial"
          ? ": replay-partial\n\n" + done
          : kind === "error"
            ? frame({ type: "error", errorText: "interrupted" })
            : "";
      const { cursors, transition } = replay(
        start() + prompt(1) + answer("Draft") + tail,
        start("t:1") + answer("Harvested reply", "p:1:2") + done,
      );
      await screen.findByText("Draft");
      transition("1:box:true");
      await screen.findByText("Harvested reply");
      expect(cursors).toEqual([null, "t:1"]);
      expect(screen.queryByText("Draft")).toBeNull();
      expect(screen.getAllByText("Prompt 1")).toHaveLength(1);
    },
  );

  it.each(["unmarked", "refused", "older"])(
    "rebuilds a single history when resume is %s",
    async (kind) => {
      const full =
        start() + prompt(1) + answer("Restored reply", "p:1:4") + done;
      const { cursors, transition } = replay(
        first,
        ...(kind === "unmarked"
          ? []
          : [
              kind === "refused"
                ? new Response("invalid", { status: 400 })
                : start("t:1") + done,
            ]),
        full,
      );
      await screen.findByText("First answer");
      transition("1:replacement:false");
      await screen.findByText("Restored reply");
      expect(cursors).toEqual(
        kind === "unmarked" ? [null, "p:1:3"] : [null, "p:1:3", null],
      );
      expect(screen.queryByText("First answer")).toBeNull();
      expect(screen.getAllByText("Prompt 1")).toHaveLength(1);
    },
  );
});
