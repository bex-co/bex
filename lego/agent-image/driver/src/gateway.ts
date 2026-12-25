/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

// The Pod-bound gateway verbs the in-sandbox bex MCP tools call (ADR090 PR
// verb, ADR095 share route) answer refusals in one shape; this is their one
// client.

import { describeError } from "./errors.js";

// ToolError is the gateway's typed refusal ({error:{code,message,hint}}), the
// shape every bex MCP tool reports to the agent verbatim.
export interface ToolError {
  code: string;
  message: string;
  hint?: string;
}

export function asToolError(value: unknown): ToolError | undefined {
  if (!value || typeof value !== "object") return undefined;
  const error = (value as Record<string, unknown>).error;
  if (!error || typeof error !== "object") return undefined;
  const { code, message, hint } = error as Record<string, unknown>;
  if (typeof code !== "string" || typeof message !== "string") return undefined;
  return { code, message, ...(typeof hint === "string" ? { hint } : {}) };
}

// ToolCall is what one tools/call gives its handler besides the arguments:
// the signal that ends it, and how to report progress on it.
export interface ToolCall {
  // Aborted when the agent cancels the call or its transport closes.
  signal?: AbortSignal;
  // Reports the seconds the call has run; absent when the agent did not ask.
  progress?: (seconds: number) => void;
}

export type GatewayReply =
  | { ok: true; payload: unknown }
  | { ok: false; error: ToolError };

// postToGateway sends one request to a Pod-bound gateway verb and returns its
// JSON payload, or a typed error: the gateway's own refusal when it sent one,
// otherwise fallbackCode with what went wrong. It never throws.
export async function postToGateway(
  endpoint: string,
  init: { headers: Record<string, string>; body?: string | Uint8Array },
  options: {
    label: string;
    fallbackCode: string;
    timeoutMs: number;
    // POST unless a read-only or cancel verb says otherwise.
    method?: "GET" | "POST" | "DELETE";
    // Ends the request early, besides timeoutMs.
    signal?: AbortSignal;
  },
): Promise<GatewayReply> {
  let response: Response;
  let text: string;
  const timeout = AbortSignal.timeout(options.timeoutMs);
  try {
    response = await fetch(endpoint, {
      method: options.method ?? "POST",
      headers: init.headers,
      ...(init.body === undefined ? {} : { body: init.body }),
      signal: options.signal
        ? AbortSignal.any([timeout, options.signal])
        : timeout,
    });
    text = await response.text();
  } catch (error) {
    return {
      ok: false,
      error: {
        code: options.fallbackCode,
        message: `${options.label} unreachable: ${describeError(error)}`,
      },
    };
  }
  let payload: unknown;
  try {
    payload = text ? JSON.parse(text) : undefined;
  } catch {
    payload = undefined;
  }
  if (!response.ok) {
    return {
      ok: false,
      error: asToolError(payload) ?? {
        code: options.fallbackCode,
        message: `${options.label} returned HTTP ${response.status}`,
      },
    };
  }
  return { ok: true, payload };
}

export interface Refused {
  ok: false;
  error: ToolError;
}

export function invalid(message: string): Refused {
  return { ok: false, error: { code: "invalid_request", message } };
}

export function upstreamError(message: string): Refused {
  return { ok: false, error: { code: "upstream_error", message } };
}

const pullRequestVerbTimeoutMs = 60_000;

// postPullRequestVerb posts body as JSON to one of the pull-request verbs
// beside the Git proxy and returns the JSON object it answers.
export async function postPullRequestVerb(
  endpoint: string,
  label: string,
  body: object,
): Promise<{ ok: true; payload: Record<string, unknown> } | Refused> {
  if (!endpoint) {
    return upstreamError(`this session has no ${label} configured`);
  }
  const reply = await postToGateway(
    endpoint,
    {
      headers: { "content-type": "application/json" },
      body: JSON.stringify(body),
    },
    {
      label,
      fallbackCode: "upstream_error",
      timeoutMs: pullRequestVerbTimeoutMs,
    },
  );
  if (!reply.ok) return reply;
  const payload = reply.payload;
  if (!payload || typeof payload !== "object") {
    return upstreamError(`${label} returned an unexpected response`);
  }
  return { ok: true, payload: payload as Record<string, unknown> };
}
