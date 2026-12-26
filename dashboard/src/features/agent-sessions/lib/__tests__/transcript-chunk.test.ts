import { uiMessageChunkSchema } from "ai";
import { describe, expect, it } from "vitest";
import {
  TERMINAL_TRANSCRIPT,
  TIMESTAMPED_ACTIVITY,
  TIMESTAMPED_REASONING,
} from "../mock-stream";
import { parseTranscriptChunk } from "../transcript-chunk";

describe("UI-message-stream v1", () => {
  it("matches the SDK on driver transcripts, extensions and malformed chunks", async () => {
    const schema = uiMessageChunkSchema();
    const examples = [
      ...TERMINAL_TRANSCRIPT,
      ...TIMESTAMPED_ACTIVITY,
      ...TIMESTAMPED_REASONING,
      ...[null, [1], "status", 4, { newKey: true }].map((data) => ({
        type: "data-acp-extra",
        data,
        transient: true,
      })),
      { type: "data-acp-diff" },
      { type: "data-user-prompt", data: {}, id: 1 },
      { type: "tool-output-available", toolCallId: "tool" },
      {
        type: "tool-input-available",
        toolCallId: "tool",
        toolName: "read",
        input: null,
      },
      {
        type: "tool-input-available",
        toolCallId: "tool",
        toolName: "read",
        input: {},
        title: 1,
      },
      { type: "reasoning-delta", id: "r", delta: 1 },
      { type: "custom", kind: "bex.note", providerMetadata: { bex: {} } },
      { type: "custom", kind: 1 },
      {
        type: "tool-approval-request",
        approvalId: "a",
        toolCallId: "tool",
        approvalDescriptor: { scope: "write" },
        reason: "edits a file",
        isAutomatic: false,
      },
      {
        type: "tool-approval-request",
        approvalId: "a",
        toolCallId: "tool",
        isAutomatic: "no",
      },
      { type: "tool-approval-response", approvalId: "a", approved: true },
      {
        type: "tool-approval-response",
        approvalId: "a",
        approved: false,
        reason: "denied",
        providerExecuted: true,
      },
      { type: "tool-approval-response", approvalId: "a", approved: "yes" },
      { type: "reasoning-file", url: "data:,", mediaType: "text/plain" },
      { type: "reasoning-file", url: "data:," },
      { type: "reset-step" },
      { type: "text-start", id: "t", providerMetadata: { bex: "bad" } },
      { type: "text-delta", id: "t", delta: "a", at: "2026-12-14T00:00:00Z" },
      { type: "message-metadata" },
      { type: "error", errorText: "cut" },
      {
        type: "steering-message",
        id: "s",
        parts: [
          { type: "text", text: "also check the logs", at: "x" },
          {
            type: "file",
            mediaType: "text/plain",
            url: "data:,",
            filename: "notes.txt",
            providerReference: { bex: "f1" },
            providerMetadata: { bex: {} },
          },
        ],
      },
      { type: "steering-message", id: "s", parts: [] },
      { type: "steering-message", id: "s" },
      { type: "steering-message", id: "s", parts: [{ type: "text" }] },
      {
        type: "steering-message",
        id: "s",
        parts: [
          {
            type: "file",
            mediaType: "text/plain",
            url: "data:,",
            providerReference: { bex: 1 },
          },
        ],
      },
      {
        type: "steering-message",
        id: "s",
        parts: [{ type: "image", url: "data:," }],
      },
      { type: "finish", finishReason: "interrupted" },
      { type: "finish", finishReason: "bad" },
      { type: "toString" },
      null,
      [],
    ];
    for (const value of examples) {
      const text = JSON.stringify(value);
      const expected = await schema.validate!(JSON.parse(text));
      if (expected.success)
        expect(parseTranscriptChunk(text)).toEqual(expected.value);
      else expect(() => parseTranscriptChunk(text)).toThrow();
    }
  });

  it("rejects invalid JSON and forbidden keys even inside data payloads", () => {
    for (const text of [
      "{",
      '{"type":"data-acp-info","data":{"__proto__":{}}}',
      '{"type":"data-acp-info","data":[{"constructor":{"prototype":{}}}]}',
    ]) {
      expect(() => parseTranscriptChunk(text)).toThrow(SyntaxError);
    }
  });
});
