import type { UIMessageChunk } from "ai";
import { afterEach, describe, expect, it, vi } from "vitest";
import { makeFixtureFetch, makeManualStream } from "../mock-stream";
import { createAgentSessionTransport } from "../transport";
import { TranscriptStreamStore } from "../transcript-stream-store";

function createStore(fetch: typeof globalThis.fetch) {
  return new TranscriptStreamStore(
    "as-test",
    createAgentSessionTransport({
      sessionId: "as-test",
      fetch,
      mintTicket: async () => ({ ticket: "fixture" }),
    }),
  );
}

const prompt = (turn: number): UIMessageChunk => ({
  type: "data-user-prompt",
  data: { turn, text: "Again" },
});
const plan = (content: string): UIMessageChunk => ({
  type: "data-acp-plan",
  id: "plan",
  data: { entries: [{ content }] },
});
const call: UIMessageChunk = {
  type: "tool-input-available",
  toolCallId: "file",
  toolName: "share_file",
  input: {},
  dynamic: true,
  providerMetadata: { bex: { at: "2026-08-19T00:00:00.000Z" } },
};
const result: UIMessageChunk = {
  type: "tool-output-available",
  toolCallId: "file",
  output: { attachmentId: "att-fixture" },
  dynamic: true,
  providerMetadata: {
    bex: { at: "2026-08-19T00:00:40.000Z" },
    "bex-transcript": { fullOutput: true },
  },
};

afterEach(() => {
  vi.useRealTimers();
  vi.restoreAllMocks();
});

describe("TranscriptStreamStore", () => {
  it("publishes once per 50 ms and shares settled blocks through 250 deltas", async () => {
    vi.useFakeTimers();
    const manual = makeManualStream();
    const store = createStore(manual.fetch);
    const publish = vi.fn();
    store.subscribe(publish);
    const clone = vi.spyOn(globalThis, "structuredClone");
    const done = store.resumeStream();
    manual.push(prompt(1));
    manual.push(plan("first"));
    manual.push(call);
    manual.push(result);
    manual.push({ type: "text-start", id: "t" });
    await vi.advanceTimersByTimeAsync(49);
    expect(publish).toHaveBeenCalledTimes(1);
    await vi.advanceTimersByTimeAsync(1);
    const initial = store.getSnapshot().blocks;
    const group = initial.get(2);
    if (group?.type !== "activity") throw new Error("missing activity");
    for (let i = 0; i < 50; i++) {
      for (let j = 0; j < 5; j++)
        manual.push({ type: "text-delta", id: "t", delta: "x" });
      await vi.advanceTimersByTimeAsync(50);
      const blocks = store.getSnapshot().blocks;
      for (let n = 0; n < 3; n++) expect(blocks.get(n)).toBe(initial.get(n));
      expect(blocks.get(2)).toMatchObject({
        steps: group.steps,
        sourceTimesMs: group.sourceTimesMs,
      });
      expect(blocks.last()).toMatchObject({ text: "x".repeat(5 * (i + 1)) });
    }
    expect(initial.last()).toMatchObject({ text: "" });
    expect(publish).toHaveBeenCalledTimes(52);
    manual.done();
    await done;
    expect(store.getSnapshot().status).toBe("ready");
    expect(clone).not.toHaveBeenCalled();
  });

  it("replaces whole replays without discarding repeated turns or double-counting timestamps", async () => {
    const transcript: UIMessageChunk[] = [
      prompt(1),
      plan("stale"),
      plan("current"),
      { type: "reasoning-start", id: "r" },
      { type: "reasoning-delta", id: "r", delta: "Checking" },
      { type: "reasoning-end", id: "r" },
      call,
      result,
      prompt(2),
      plan("next"),
      call,
      result,
    ];
    const store = createStore(makeFixtureFetch(transcript, { terminal: true }));
    for (let i = 0; i < 4; i++) {
      await store.resumeStream();
      const { blocks } = store.getSnapshot();
      expect(blocks.toJS()).toMatchObject([
        { type: "user", turn: 1 },
        { type: "plan", entries: [{ content: "current" }] },
        {
          type: "activity",
          steps: [
            { kind: "thought", text: "Checking" },
            { kind: "tool", turn: 1, fullOutput: true },
          ],
          sharedFileIds: ["att-fixture"],
          sourceTimesMs: [
            Date.parse("2026-08-19T00:00:00Z"),
            Date.parse("2026-08-19T00:00:40Z"),
          ],
        },
        { type: "turn-end", turn: 1 },
        { type: "user", turn: 2 },
        { type: "plan", entries: [{ content: "next" }] },
        { type: "activity", steps: [{ kind: "tool", turn: 2 }] },
      ]);
    }
  });

  it("updates interleaved calls without mutating published steps and supersedes transient status", async () => {
    vi.useFakeTimers();
    const manual = makeManualStream();
    const store = createStore(manual.fetch);
    const done = store.resumeStream();
    manual.push(call);
    manual.push({
      type: "data-acp-session-info-update",
      transient: true,
      data: { title: "Retrying" },
    });
    await vi.advanceTimersByTimeAsync(50);
    const initial = store.getSnapshot();
    expect(initial.acpStatus).toBe("Retrying");
    manual.push({ ...call, toolCallId: "next" });
    manual.push(result);
    await vi.advanceTimersByTimeAsync(50);
    expect(store.getSnapshot().acpStatus).toBeUndefined();
    expect(initial.blocks.toJS()[0]).toMatchObject({
      steps: [{ state: "input-available" }],
      sharedFileIds: [],
    });
    expect(store.getSnapshot().blocks.toJS()[0]).toMatchObject({
      steps: [{ state: "output-available" }, { state: "input-available" }],
    });
    manual.done();
    await done;
  });

  // w9/m1195: a turn that failed before the driver wrote sentences stored the
  // provider's whole error page.
  it("leaves a provider's HTML page out of an earlier turn's failure", async () => {
    const error: UIMessageChunk = {
      type: "data-bex-turn-error",
      data: { turn: 1, errorText: "API error 503: <!DOCTYPE html><p>x</p>" },
    };
    const store = createStore(
      makeFixtureFetch([prompt(1), error, prompt(2)], { terminal: true }),
    );
    await store.resumeStream();
    expect(store.getSnapshot().blocks.toJS()).toContainEqual(
      expect.objectContaining({
        type: "turn-error",
        errorText: "API error 503: [HTML page omitted]",
      }),
    );
  });

  it("retains the last readable replay across partial failures until retry succeeds", async () => {
    const fetch = vi
      .fn<typeof globalThis.fetch>()
      .mockImplementationOnce(
        makeFixtureFetch([prompt(1), plan("existing")], { terminal: true }),
      )
      .mockImplementationOnce(
        makeFixtureFetch([prompt(1), { type: "error", errorText: "cut" }], {
          terminal: true,
        }),
      )
      .mockImplementationOnce(
        makeFixtureFetch([prompt(1), plan("updated")], { terminal: true }),
      );
    const store = createStore(fetch);
    await store.resumeStream();
    const previous = store.getSnapshot();
    await store.resumeStream();
    expect(store.getSnapshot().status).toBe("error");
    expect(store.getSnapshot().blocks).toBe(previous.blocks);
    await store.resumeStream();
    expect(store.getSnapshot().error).toBeUndefined();
    expect(store.getSnapshot().blocks.last()).toMatchObject({
      entries: [{ content: "updated" }],
    });
  });
  it("does not roll back an equally long block list when the last reply is cut short", async () => {
    const start: UIMessageChunk = { type: "text-start", id: "tail" };
    const text: UIMessageChunk = {
      type: "text-delta",
      id: "tail",
      delta: "Complete",
    };
    const fetch = vi
      .fn<typeof globalThis.fetch>()
      .mockImplementationOnce(
        makeFixtureFetch([start, text], { terminal: true }),
      )
      .mockImplementationOnce(
        makeFixtureFetch(
          [
            start,
            { ...text, delta: "Com" },
            { type: "error", errorText: "cut" },
          ],
          { terminal: true },
        ),
      );
    const store = createStore(fetch);
    await store.resumeStream();
    await store.resumeStream();
    expect(store.getSnapshot().status).toBe("error");
    expect(store.getSnapshot().blocks.last()).toMatchObject({
      text: "Complete",
    });
  });
});
