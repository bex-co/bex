import type { UIMessageChunk } from "ai";
import { asRecord } from "./acp-parts";

type Chunk = Record<string, unknown>;
type Kind = Exclude<UIMessageChunk["type"], `data-${string}`>;

function strings(chunk: Chunk, ...keys: string[]) {
  return keys.every((key) => typeof chunk[key] === "string");
}

function optional(value: unknown, type: "string" | "boolean") {
  return value === undefined || typeof value === type;
}

function metadata({ providerMetadata: value }: Chunk) {
  if (value === undefined) return true;
  const providers = asRecord(value);
  return providers !== null && Object.values(providers).every(asRecord);
}

function tool(chunk: Chunk) {
  return (
    strings(chunk, "toolCallId") &&
    metadata(chunk) &&
    (chunk.toolMetadata === undefined ||
      asRecord(chunk.toolMetadata) !== null) &&
    optional(chunk.dynamic, "boolean") &&
    optional(chunk.providerExecuted, "boolean")
  );
}

function input(chunk: Chunk) {
  return (
    tool(chunk) && strings(chunk, "toolName") && optional(chunk.title, "string")
  );
}

const boundary = (chunk: Chunk) => strings(chunk, "id") && metadata(chunk);
const delta = (chunk: Chunk) => boundary(chunk) && strings(chunk, "delta");
const finishReasons = new Set([
  "stop",
  "length",
  "content-filter",
  "tool-calls",
  "error",
  "interrupted",
  "other",
]);

function stringValues(value: unknown) {
  const record = asRecord(value);
  return (
    record !== null &&
    Object.values(record).every((entry) => typeof entry === "string")
  );
}

// A steering message's parts: text, or a file the provider may reference.
function steeringPart(value: unknown) {
  const part = asRecord(value);
  if (!part) return false;
  if (part.type === "text") return strings(part, "text") && metadata(part);
  return (
    part.type === "file" &&
    strings(part, "mediaType", "url") &&
    optional(part.filename, "string") &&
    (part.providerReference === undefined ||
      stringValues(part.providerReference)) &&
    metadata(part)
  );
}

// UI-message-stream v1 uses loose objects. Preserve extension fields (the
// driver stamps timestamps) and arbitrary data, input and output payloads.
// Keep this exhaustive against the SDK type and compare with its schema in tests.
const valid: Record<Kind, (chunk: Chunk) => boolean> = {
  "text-start": boundary,
  "text-delta": delta,
  "text-end": boundary,
  "reasoning-start": boundary,
  "reasoning-delta": delta,
  "reasoning-end": boundary,
  custom: (c) => strings(c, "kind") && metadata(c),
  error: (c) => strings(c, "errorText"),
  "tool-input-start": input,
  "tool-input-delta": (c) => strings(c, "toolCallId", "inputTextDelta"),
  "tool-input-available": (c) => input(c) && "input" in c,
  "tool-input-error": (c) =>
    input(c) && "input" in c && strings(c, "errorText"),
  "tool-approval-request": (c) =>
    strings(c, "toolCallId", "approvalId") &&
    optional(c.reason, "string") &&
    optional(c.isAutomatic, "boolean") &&
    optional(c.signature, "string"),
  "tool-approval-response": (c) =>
    strings(c, "approvalId") &&
    typeof c.approved === "boolean" &&
    optional(c.reason, "string") &&
    optional(c.providerExecuted, "boolean") &&
    metadata(c),
  "tool-output-available": (c) =>
    tool(c) && "output" in c && optional(c.preliminary, "boolean"),
  "tool-output-error": (c) => tool(c) && strings(c, "errorText"),
  "tool-output-denied": (c) => strings(c, "toolCallId"),
  "source-url": (c) =>
    strings(c, "sourceId", "url") && optional(c.title, "string") && metadata(c),
  "source-document": (c) =>
    strings(c, "sourceId", "mediaType", "title") &&
    optional(c.filename, "string") &&
    metadata(c),
  file: (c) => strings(c, "url", "mediaType") && metadata(c),
  "reasoning-file": (c) => strings(c, "url", "mediaType") && metadata(c),
  "steering-message": (c) =>
    strings(c, "id") && Array.isArray(c.parts) && c.parts.every(steeringPart),
  "start-step": () => true,
  "finish-step": () => true,
  "reset-step": () => true,
  start: (c) => optional(c.messageId, "string"),
  finish: (c) =>
    c.finishReason === undefined ||
    (typeof c.finishReason === "string" && finishReasons.has(c.finishReason)),
  abort: (c) => optional(c.reason, "string"),
  "message-metadata": (c) => "messageMetadata" in c,
};

function isChunk(value: unknown): value is UIMessageChunk {
  const chunk = asRecord(value);
  if (!chunk || typeof chunk.type !== "string") return false;
  if (chunk.type.startsWith("data-")) {
    return (
      "data" in chunk &&
      optional(chunk.id, "string") &&
      optional(chunk.transient, "boolean")
    );
  }
  return Object.hasOwn(valid, chunk.type) && valid[chunk.type as Kind](chunk);
}

// Keep the SDK's JSON property checks on nested payloads too.
function readProperty(key: string, value: unknown) {
  if (
    key === "__proto__" ||
    (key === "constructor" &&
      value !== null &&
      typeof value === "object" &&
      Object.hasOwn(value, "prototype"))
  ) {
    throw new SyntaxError("Object contains forbidden prototype property");
  }
  return value;
}

export function parseTranscriptChunk(text: string): UIMessageChunk {
  // Avoid visiting every property of a large tool result on the common path.
  // An escaped key needs the same check as its literal spelling.
  const value: unknown = /__proto__|constructor|\\u/.test(text)
    ? JSON.parse(text, readProperty)
    : JSON.parse(text);
  if (!isChunk(value)) throw new TypeError("Invalid UI message chunk");
  return value;
}
