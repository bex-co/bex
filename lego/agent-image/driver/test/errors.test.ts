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

import assert from "node:assert/strict";
import test from "node:test";

import { RequestError } from "@agentclientprotocol/sdk/unstable";
import {
  describeError,
  describeRawError,
  modelProviderFailure,
  modelProxyLimit,
  SessionFailureError,
} from "../src/errors.js";
import { museFailure } from "./helpers.js";

// The regression this file exists for: the ACP SDK rejects a failed request with
// the raw JSON-RPC error OBJECT, so `String(error)` wrote the literal
// "[object Object]" into the status file, into agent_sessions.failure_reason,
// and onto the dashboard's failure callout.
test("describeError renders a rejected JSON-RPC error, never [object Object]", () => {
  const described = describeError({
    code: -32603,
    message: "Internal error",
    data: { details: "403 model operation is not allowed" },
  });
  assert.ok(!described.includes("[object Object]"), described);
  assert.ok(described.includes("Internal error"), described);
  assert.ok(described.includes("-32603"), described);
  assert.ok(
    described.includes("403 model operation is not allowed"),
    described,
  );
});

test("describeError keeps an Error's message", () => {
  assert.equal(
    describeError(new Error("ACP turn exceeded 1800000ms")),
    "ACP turn exceeded 1800000ms",
  );
  assert.equal(describeError(new RangeError("")), "RangeError");
});

test("describeError falls back to the object's own fields, then to text", () => {
  assert.equal(
    describeError({ reason: "sandbox gone" }),
    '{"reason":"sandbox gone"}',
  );
  assert.equal(describeError("plain failure"), "plain failure");
  assert.equal(describeError(undefined), "unknown error");
  assert.equal(describeError(null), "unknown error");
  assert.equal(describeError(7), "7");
});

test("describeError survives a circular or non-serializable value", () => {
  const circular: Record<string, unknown> = {};
  circular.self = circular;
  assert.equal(
    describeError(circular),
    "unserializable error object (keys: self)",
  );
});

// A hostile or verbose agent must not be able to write an unbounded reason into
// the durable session row through the status file.
test("describeError bounds the description length", () => {
  const described = describeError(new Error("x".repeat(10_000)));
  assert.ok(described.length < 2100, `length ${described.length}`);
  assert.ok(described.endsWith("… (truncated)"), described);
});

test("describeError keeps the code and data of an SDK 2.x RequestError", () => {
  const error = new RequestError(
    -32603,
    "Query closed before response received",
    "provider authentication failed",
  );
  assert.equal(
    describeError(error),
    "Query closed before response received (code -32603) provider authentication failed",
  );
});

test("a provider 5xx with an HTML page becomes one sentence, a code and the status", () => {
  const error = museFailure(
    "API error 503: <!DOCTYPE html><html><body>status 404</body>…[truncated] (after 10 provider attempts)",
  );
  assert.deepEqual(modelProviderFailure(error), {
    code: "AGENT_SESSION_MODEL_PROVIDER_UNAVAILABLE",
    cause: "http_503",
    message:
      "The model provider was unavailable (503) after 10 attempts; retry the session, or wait for the next run if an automation started it.",
  });
  // Every reader of the error gets the sentence; only the sandbox's log keeps
  // the page.
  assert.equal(describeError(error), modelProviderFailure(error)?.message);
  assert.match(describeRawError(error), /<!DOCTYPE html>/);
});

test("a provider 429 carries the rate-limit code", () => {
  const failure = modelProviderFailure(
    museFailure("API error 429: {} (after 1 provider attempts)"),
  );
  assert.equal(failure?.code, "AGENT_SESSION_MODEL_RATE_LIMITED");
  assert.equal(failure?.cause, "rate_limited");
  assert.equal(
    failure?.message,
    "The model provider's rate limit was reached (429); retry the session in a few minutes, or wait for the next run if an automation started it.",
  );
});

test("a retryable provider failure without a status names no cause", () => {
  const failure = modelProviderFailure(museFailure("the stream ended early"));
  assert.equal(failure?.code, "AGENT_SESSION_MODEL_PROVIDER_UNAVAILABLE");
  assert.equal(failure?.cause, undefined);
  assert.doesNotMatch(failure?.message ?? "", /\(/);
});

test("a typed session failure is classified by the status it names", () => {
  for (const [title, code, cause] of [
    ["API Error: 503 <html>", "PROVIDER_UNAVAILABLE", "http_503"],
    [
      "API Error: Repeated 529 Overloaded errors",
      "PROVIDER_UNAVAILABLE",
      "http_529",
    ],
    ["API Error: Request rejected (429) · x", "RATE_LIMITED", "rate_limited"],
    [
      "unexpected status 502 Bad Gateway: <html>",
      "PROVIDER_UNAVAILABLE",
      "http_502",
    ],
    [
      "exceeded retry limit, last status: 429 Too Many Requests",
      "RATE_LIMITED",
      "rate_limited",
    ],
  ] as const) {
    const failure = modelProviderFailure(
      new SessionFailureError(`ACP session failed (service): ${title}`),
    );
    assert.equal(failure?.code, `AGENT_SESSION_MODEL_${code}`, title);
    assert.equal(failure?.cause, cause, title);
    assert.doesNotMatch(failure?.message ?? "<", /</, title);
  }
});

test("any other error is reported as it is", () => {
  for (const error of [
    // Not the provider's: the agent's own text may quote an API error.
    { code: -32603, message: "API error 503: x" },
    new Error("API error 503: x"),
    museFailure("API error 503: x", { source: "host" }),
    // The provider's, but nothing a retry fixes.
    museFailure("API error 400: context too long"),
    museFailure("the model refused", { retryable: false }),
    new SessionFailureError("ACP session failed (connection): it closed"),
    // bex's own refusals, which arrive in the same shape.
    new SessionFailureError("API Error: 429 AGENT_MODEL_SPEND_CAP_REACHED: x"),
    new SessionFailureError(
      "API Error: 503 model proxy unavailable: too many model requests at once",
    ),
  ]) {
    assert.equal(modelProxyLimit(error), undefined);
    assert.equal(modelProviderFailure(error), undefined);
    assert.equal(describeError(error), describeRawError(error));
  }
});

// The words are the pinned adapters' own, each run against a server that
// refuses as the model proxy does (2026-12-24); model-limits.test.ts reruns all
// but Muse Code, whose binary CI does not download.
test("a refusal by the model proxy is the limit it names, in every adapter's words", () => {
  const typed = (words: string) =>
    new SessionFailureError(`ACP session failed (service): ${words}`);
  const codex = (status: string, words: string) =>
    typed(
      `unexpected status ${status}: ${words}, url: http://gateway/v1/responses`,
    );
  const gemini = (code: number, status: string, words: string) => ({
    code,
    message: JSON.stringify({
      error: { message: `${words}\n`, code, status },
    }),
  });
  const muse = (code: number, words: string) =>
    museFailure(`API error ${code}: ${words} (after 10 provider attempts)`);
  const size = "model request body too large";
  const atOnce = "too many concurrent model requests from this sandbox";
  const session = "model request budget exhausted for this session";
  const workspace = "model request budget exhausted for this workspace";
  for (const [limit, sentence, errors] of [
    [
      "model_request_size",
      "The conversation grew past the size limit of one model request; send a message to continue, or wait for the next run if an automation started it.",
      [
        typed(
          "Request too large (max 32MB). Accumulated images and attachments in the conversation pushed the request over the limit. Remove older images or compact the conversation.",
        ),
        codex("413 Payload Too Large", size),
        gemini(413, "Payload Too Large", size),
        muse(413, size),
      ],
    ],
    [
      "model_concurrency",
      "The agent made more model requests at once than one sandbox may; send a message to continue, or wait for the next run if an automation started it.",
      [
        typed(
          `API Error: 503 ${atOnce}. This is a server-side issue, usually temporary — try again in a moment.`,
        ),
        codex("503 Service Unavailable", atOnce),
        gemini(503, "Service Unavailable", atOnce),
        muse(503, atOnce),
      ],
    ],
    [
      "session_model_requests",
      "The session reached its limit of model requests; start a new session to continue, or wait for the next run if an automation started it.",
      [
        typed(`API Error: 400 ${session}`),
        typed(session),
        gemini(400, "Bad Request", session),
        muse(400, session),
      ],
    ],
    [
      "workspace_model_requests",
      "The workspace's sessions reached their shared limit of model requests; try again later, or wait for the next run if an automation started it.",
      [
        typed(`API Error: 400 ${workspace}`),
        typed(workspace),
        gemini(400, "Bad Request", workspace),
        muse(400, workspace),
      ],
    ],
  ] as const) {
    for (const error of errors) {
      const reached = modelProxyLimit(error);
      assert.equal(reached?.limit, limit, describeRawError(error));
      assert.equal(reached?.message, sentence);
      // Never the provider's rate limit or outage.
      assert.equal(modelProviderFailure(error), undefined);
    }
  }
});
