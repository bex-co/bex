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

// What the tests that run a pinned adapter itself share: where the adapters
// are, and a model server that answers each of them "done".
// scripts/agent-driver-tests.sh installs the adapters and runs every test, in
// CI and in the ship gate.
import { createServer } from "node:http";
import type { AddressInfo } from "node:net";
import path from "node:path";
import { loadConfig, type AgentDriverConfig } from "../src/config.js";

const bin = process.env.BEX_TEST_AGENT_BIN;

// pinned is the options of a test that runs adapters. Only one that hangs
// meets the limit: Gemini CLI's backoff alone takes over half a minute, and
// the slowest test over a minute on a machine as busy as a ship gate's.
export const pinned = {
  skip: !bin && "BEX_TEST_AGENT_BIN is unset",
  timeout: 300_000,
};

// An adapter inherits this process's environment. In a shell inside Claude
// Code that holds settings of the session around it, which make the pinned
// Claude Code do other than in CI and in a sandbox (w6/489).
for (const name of Object.keys(process.env))
  if (name.startsWith("CLAUDE")) delete process.env[name];

// profileConfig is the profile's own config, as a sandbox's environment gives it.
export function profileConfig(
  profile: string,
  modelProxy: string,
): AgentDriverConfig {
  const config = loadConfig({
    BEX_AGENT_PROFILE: profile,
    BEX_AGENT_MODEL_PROXY_URL: modelProxy,
    BEX_AGENT_SESSION_ID: "session",
    BEX_AGENT_MODEL_API_KEY: "bex-model-proxy-placeholder-session",
  });
  return bin
    ? { ...config, command: path.join(bin, path.basename(config.command)) }
    : config;
}

type Event = { type: string } & Record<string, unknown>;

// messagesEvents is "done" from the Anthropic Messages API (Claude Code).
function messagesEvents(): Event[] {
  const usage = { input_tokens: 1, output_tokens: 1 };
  return [
    {
      type: "message_start",
      message: {
        id: "msg_1",
        type: "message",
        role: "assistant",
        model: "claude",
        content: [],
        stop_reason: null,
        stop_sequence: null,
        usage,
      },
    },
    {
      type: "content_block_start",
      index: 0,
      content_block: { type: "text", text: "" },
    },
    {
      type: "content_block_delta",
      index: 0,
      delta: { type: "text_delta", text: "done" },
    },
    { type: "content_block_stop", index: 0 },
    {
      type: "message_delta",
      delta: { stop_reason: "end_turn", stop_sequence: null },
      usage,
    },
    { type: "message_stop" },
  ];
}

// responsesEvents is "done" from the OpenAI Responses API (Codex).
function responsesEvents(): Event[] {
  const item = {
    type: "message",
    id: "msg_1",
    role: "assistant",
    status: "completed",
    content: [{ type: "output_text", text: "done", annotations: [] }],
  };
  const usage = { input_tokens: 1, output_tokens: 1, total_tokens: 2 };
  return [
    { type: "response.created", response: { id: "resp_1" } },
    { type: "response.output_item.done", output_index: 0, item },
    {
      type: "response.completed",
      response: { id: "resp_1", output: [item], usage },
    },
  ];
}

// geminiReply is Gemini CLI's answer. The CLI first asks, without a stream,
// which model to use, as JSON.
function geminiReply(stream: boolean): string {
  const text = stream ? "done" : '{"reasoning":"-","model_choice":"flash"}';
  const reply = JSON.stringify({
    candidates: [
      { content: { role: "model", parts: [{ text }] }, finishReason: "STOP" },
    ],
  });
  return stream ? `data: ${reply}\n\n` : reply;
}

function answer(url: string): string {
  if (url.includes(":generateContent")) return geminiReply(false);
  if (url.includes(":streamGenerateContent")) return geminiReply(true);
  const events = url.includes("/responses")
    ? responsesEvents()
    : url.includes("/messages")
      ? messagesEvents()
      : [];
  return events
    .map((e) => `event: ${e.type}\ndata: ${JSON.stringify(e)}\n\n`)
    .join("");
}

// Refusal is an answer of the model proxy's own, as http.Error writes it.
export interface Refusal {
  status: number;
  text: string;
}

// fakeModel answers "done", or refuses the first `times` requests. Claude Code
// also checks its connection with HEAD /api/hello, which is no model call: it
// is answered, and neither kept nor refused.
export async function fakeModel(
  t: { after(cleanup: () => void): void },
  refusal?: Refusal,
  times = Infinity,
): Promise<{ url: string; requests: string[] }> {
  const requests: string[] = [];
  const server = createServer((request, response) => {
    if (request.method === "HEAD") {
      response.end();
      return;
    }
    let body = "";
    request.on("data", (chunk) => (body += chunk));
    request.on("end", () => {
      requests.push(body);
      if (refusal && requests.length <= times) {
        response.statusCode = refusal.status;
        response.setHeader("content-type", "text/plain; charset=utf-8");
        response.end(`${refusal.text}\n`);
        return;
      }
      const text = answer(request.url ?? "");
      response.setHeader(
        "content-type",
        text.startsWith("{") ? "application/json" : "text/event-stream",
      );
      response.end(text);
    });
  });
  await new Promise<void>((resolve) => server.listen(0, "127.0.0.1", resolve));
  t.after(() => {
    server.closeAllConnections();
    server.close();
  });
  return {
    url: `http://127.0.0.1:${(server.address() as AddressInfo).port}`,
    requests,
  };
}
