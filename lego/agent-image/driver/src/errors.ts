/*
 * Copyright 2026.
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

import type { StopReason } from "@agentclientprotocol/sdk/unstable";
import { asRecord } from "./timestamp.js";

// describeError is the driver's ONE way to turn a thrown value into the text
// that reaches a human — the `failed` status file the Completer copies into
// `agent_sessions.failure_reason`, the `error` UI part the dashboard renders in
// the conversation, the POST /turn body, and the process log.
//
// It exists because `String(error)` does not survive a rejected JSON-RPC call.
// The ACP SDK rejects a failed request with the RAW protocol error OBJECT
// (`{code, message, data}`; SDK 2.x wraps the same fields in a RequestError),
// and `data` never reaches `.message` — so the ubiquitous
// `error instanceof Error ? error.message : String(error)` collapsed every
// agent-side failure to the literal string "[object Object]". A live session
// whose model call was refused stored `failure_reason = "[object Object]"` and
// the dashboard dutifully showed it: the one field whose entire job is to say
// what went wrong was the one field that never did.
const maxDescriptionLength = 2000;

// The failure codes a model-provider failure carries. bex-api believes one only
// when the model proxy saw the same upstream failure in the turn (w9/m1195).
export const MODEL_PROVIDER_UNAVAILABLE_CODE =
  "AGENT_SESSION_MODEL_PROVIDER_UNAVAILABLE";
export const MODEL_RATE_LIMITED_CODE = "AGENT_SESSION_MODEL_RATE_LIMITED";

// The way on for a turn that failed for no fault of its task.
export const orNextRun = "or wait for the next run if an automation started it";

// The failure code of a turn that ended on one of its limits. The cause says
// which (w36/040): bex's own bounds (turn-bound.ts), the limit the agent ended
// its prompt on (ACP's stop reasons, in ACP's words), or a limit of the model
// proxy that the agent's calls ran into (modelProxyLimits).
export const TURN_LIMIT_REACHED_CODE = "AGENT_SESSION_TURN_LIMIT_REACHED";

export type TurnLimit =
  | "turn_timeout"
  | "no_progress"
  | "tool_call_timeout"
  | "max_tokens"
  | "max_turn_requests"
  | "model_request_size"
  | "model_concurrency"
  | "session_model_requests"
  | "workspace_model_requests";

export class TurnLimitError extends Error {
  readonly code = TURN_LIMIT_REACHED_CODE;
  readonly limit: TurnLimit;

  // what: which limit ended the turn, as a clause; the way on is appended.
  constructor(
    limit: TurnLimit,
    what: string,
    wayOn = "send a message to continue",
  ) {
    super(`${what}; ${wayOn}, ${orNextRun}.`);
    this.limit = limit;
  }
}

// stopReasonLimit is the limit an answered prompt ended on, undefined when the
// agent finished. The adapter reports these as a normal answer, and the reply
// or the work behind it is cut short.
export function stopReasonLimit(
  stopReason: StopReason,
): TurnLimitError | undefined {
  switch (stopReason) {
    case "max_tokens":
      return new TurnLimitError(
        stopReason,
        "The model's reply reached its output limit and was cut short",
      );
    case "max_turn_requests":
      return new TurnLimitError(
        stopReason,
        "The agent reached its limit of model requests for one turn",
      );
    default:
      return undefined;
  }
}

// The model proxy's limits, by the words an adapter gives up with once the proxy
// refused its calls: the proxy's own (modelproxy.go), or Claude Code's for any
// 413, which name Anthropic's 32 MB and not bex's cap. A failed turn's next
// message starts a new conversation, so it gets past every limit but the two
// that count calls.
const modelProxyLimits: Partial<
  Record<TurnLimit, { said: RegExp; what: string; wayOn?: string }>
> = {
  model_request_size: {
    said: /model request body too large|Request too large \(max \d+ ?MB\)/,
    what: "The conversation grew past the size limit of one model request",
  },
  model_concurrency: {
    said: /too many concurrent model requests from this sandbox/,
    what: "The agent made more model requests at once than one sandbox may",
  },
  session_model_requests: {
    said: /model request budget exhausted for this session/,
    what: "The session reached its limit of model requests",
    wayOn: "start a new session to continue",
  },
  workspace_model_requests: {
    said: /model request budget exhausted for this workspace/,
    what: "The workspace's sessions reached their shared limit of model requests",
    wayOn: "try again later",
  },
};

// modelProxyLimit is the proxy limit a failed prompt ran into, undefined for any
// other failure (w36/043).
export function modelProxyLimit(error: unknown): TurnLimitError | undefined {
  const text = describe(error);
  for (const [limit, { said, what, wayOn }] of Object.entries(
    modelProxyLimits,
  )) {
    if (said.test(text))
      return new TurnLimitError(limit as TurnLimit, what, wayOn);
  }
  return undefined;
}

export interface ModelProviderFailure {
  code: string;
  // `http_503`, or `rate_limited`; absent when the adapter named no status.
  cause?: string;
  // One sentence for the user. It never carries the provider's own text, which
  // can be a whole HTML error page.
  message: string;
}

// SessionFailureError is a failed exchange the adapter reported through its
// typed session-failure extension (acp.ts typedSessionFailure).
export class SessionFailureError extends Error {}

interface ProtocolErrorShape {
  message?: unknown;
  code?: unknown;
  data?: unknown;
}

export function describeError(error: unknown): string {
  return modelProviderFailure(error)?.message ?? bounded(describe(error));
}

// describeRawError is describeError without the model-provider sentence: what
// the adapter said, for the sandbox's own log.
export function describeRawError(error: unknown): string {
  return bounded(describe(error));
}

function bounded(described: string): string {
  return described.length > maxDescriptionLength
    ? `${described.slice(0, maxDescriptionLength)}… (truncated)`
    : described;
}

// The status in the adapters' own words, which precede any provider text:
// "API error 503: …" (Muse), "API Error: 503 …", "API Error: Repeated 529 …"
// and "API Error: Request rejected (429) …" (Claude Code), "unexpected status
// 503 …" and "last status: 429 …" (Codex).
const providerStatus =
  /\b(?:api error:?|status:?)\s+(?:repeated\s+|request rejected\s+\()?([1-5]\d{2})\b/i;
const providerAttempts = /\bafter (\d+) provider attempts\b/i;

// What bex's own model proxy answers before any provider is asked, its limits
// (modelProxyLimits) aside. The text says what to do, so it is reported as it is.
// A modelproxy test checks both patterns against the proxy's text.
const proxyRefusal =
  /model proxy unavailable|AGENT_MODEL_SPEND_CAP_REACHED|BILLING_BALANCE_DUE/;

// modelProviderFailure classifies an error the model provider caused: a 5xx, a
// 429, or a failure the adapter calls retryable without naming a status. Every
// other error, a provider's 4xx included, is undefined and reported as it is.
export function modelProviderFailure(
  error: unknown,
): ModelProviderFailure | undefined {
  const reported = providerReport(error);
  if (!reported) return undefined;
  const text = describe(error);
  if (modelProxyLimit(error) || proxyRefusal.test(text)) return undefined;
  const status = Number(providerStatus.exec(text)?.[1] ?? 0);
  const attempts = Number(providerAttempts.exec(text)?.[1] ?? 0);
  const tried = attempts > 1 ? ` after ${attempts} attempts` : "";
  if (status === 429) {
    return {
      code: MODEL_RATE_LIMITED_CODE,
      cause: "rate_limited",
      message: `The model provider's rate limit was reached (429)${tried}; retry the session in a few minutes, ${orNextRun}.`,
    };
  }
  if (status < 500 && !(status === 0 && reported.retryable)) return undefined;
  return {
    code: MODEL_PROVIDER_UNAVAILABLE_CODE,
    ...(status ? { cause: `http_${status}` } : {}),
    message: `The model provider was unavailable${status ? ` (${status})` : ""}${tried}; retry the session, ${orNextRun}.`,
  };
}

// providerReport is what the adapter says about a failure it blames on the
// provider: Muse's `data.failure`, or a typed session failure, which says so by
// its status alone.
function providerReport(error: unknown): { retryable: boolean } | undefined {
  if (error instanceof SessionFailureError) return { retryable: false };
  const failure = asRecord(asRecord(asRecord(error)?.data)?.failure);
  return failure?.source === "provider"
    ? { retryable: failure.retryable === true }
    : undefined;
}

function describe(error: unknown): string {
  if (error === undefined || error === null) return "unknown error";
  if (typeof error === "string") return error || "unknown error";
  // ACP SDK 2.x rejects with a RequestError — an Error that still carries the
  // JSON-RPC `code` and `data`; `data` is often the only place the cause is.
  if (
    error instanceof Error &&
    typeof (error as ProtocolErrorShape).code !== "number"
  )
    return error.message || error.name || "Error";
  if (typeof error === "object")
    return describeObject(error as ProtocolErrorShape);
  return String(error);
}

// A JSON-RPC error carries its human text in `message`, a numeric `code`, and
// optional structured `data` (the ACP agent puts the underlying failure there —
// e.g. the model provider's own status text). Render all three: the code
// distinguishes a protocol fault from an agent-reported one, and `data` is
// usually the only place the real cause appears.
function describeObject(error: ProtocolErrorShape): string {
  const parts: string[] = [];
  if (typeof error.message === "string" && error.message !== "") {
    parts.push(error.message);
  }
  if (typeof error.code === "number" || typeof error.code === "string") {
    parts.push(`(code ${error.code})`);
  }
  if (error.data !== undefined && error.data !== null) {
    const data =
      typeof error.data === "string" ? error.data : stringify(error.data);
    if (data) parts.push(data);
  }
  if (parts.length > 0) return parts.join(" ");
  // Not a protocol error: fall back to the object's own JSON so the reader gets
  // the fields rather than "[object Object]". A value JSON cannot render at all
  // (circular, throwing getters) still names its shape — a useless-but-honest
  // description beats the useless-and-misleading default coercion.
  const json = stringify(error);
  if (json) return json;
  const keys = Object.keys(error);
  return keys.length > 0
    ? `unserializable error object (keys: ${keys.join(", ")})`
    : "unserializable error object";
}

function stringify(value: unknown): string {
  try {
    const json = JSON.stringify(value);
    return json === undefined || json === "{}" ? "" : json;
  } catch {
    return ""; // circular or non-serializable: the caller falls back
  }
}
