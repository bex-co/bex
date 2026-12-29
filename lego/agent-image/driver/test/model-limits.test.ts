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

// What the pinned adapters do when the model proxy refuses a call over one of
// its limits (w36/043). The proxy chose each status for it: another one makes
// an adapter hide the reason, ask again for minutes, or give up at once. An
// upgrade that changes any of that fails here.
import assert from "node:assert/strict";
import test from "node:test";
import { createSessionProvider } from "../src/acp.js";
import { agentEnvironment } from "../src/credentials.js";
import { modelProxyLimit } from "../src/errors.js";
import { tempConfig } from "./helpers.js";
import {
  fakeModel,
  profileConfig,
  skipPinned,
  type Refusal,
} from "./pinned-agents.js";

// The proxy's answers, which a modelproxy test holds to its code.
const refusals = {
  model_request_size: { status: 413, text: "model request body too large" },
  model_concurrency: {
    status: 503,
    text: "too many concurrent model requests from this sandbox",
  },
  session_model_requests: {
    status: 400,
    text: "model request budget exhausted for this session",
  },
  workspace_model_requests: {
    status: 400,
    text: "model request budget exhausted for this workspace",
  },
} satisfies Record<string, Refusal>;

test("Claude Code's connection check is no model call of the tests' model server", async (t) => {
  const { url, requests } = await fakeModel(t, refusals.model_concurrency, 1);
  const check = await fetch(`${url}/api/hello`, { method: "HEAD" });
  assert.equal(check.status, 200);
  const call = { method: "POST", body: "{}" };
  assert.equal((await fetch(`${url}/v1/messages`, call)).status, 503);
  assert.equal((await fetch(`${url}/v1/messages`, call)).status, 200);
  assert.deepEqual(requests, ["{}", "{}"]);
});

test("the pinned adapters get no setting of a Claude Code session around the tests", async (t) => {
  const name = "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC";
  t.after(() => delete process.env[name]);
  process.env[name] = "1";
  await import("./pinned-agents.js?again");
  assert.equal(process.env[name], undefined);
});

for (const profile of ["claude", "codex", "gemini"]) {
  // prompt runs one prompt of the adapter while the proxy refuses its calls,
  // the first `times` of them or all.
  const prompt = async (
    t: Parameters<typeof fakeModel>[0],
    refusal: Refusal,
    times?: number,
  ) => {
    const { url, requests } = await fakeModel(t, refusal, times);
    const { root, cwd } = await tempConfig();
    const config = { ...profileConfig(profile, url), cwd };
    const provider = await createSessionProvider(
      config,
      { ...agentEnvironment(config, {}), HOME: root },
      { onUpdate() {}, overlay: "the bex overlay" },
    );
    try {
      const { stopReason } = await provider.prompt("say done");
      return { stopReason, calls: requests.length };
    } finally {
      await provider.cleanup();
    }
  };

  for (const limit of [
    "model_request_size",
    "session_model_requests",
    "workspace_model_requests",
  ] as const) {
    test(
      `the pinned ${profile} adapter gives up on ${limit} at once, and the driver names it`,
      // Asking again with backoff takes the adapters over a minute.
      { skip: skipPinned, timeout: 60_000 },
      async (t) => {
        await assert.rejects(prompt(t, refusals[limit]), (error) => {
          assert.equal(modelProxyLimit(error)?.limit, limit);
          return true;
        });
      },
    );
  }

  test(
    `the pinned ${profile} adapter waits for a place among the calls at once`,
    // Gemini CLI's backoff alone takes over half a minute.
    { skip: skipPinned, timeout: 120_000 },
    async (t) => {
      const { stopReason, calls } = await prompt(
        t,
        refusals.model_concurrency,
        3,
      );
      assert.equal(stopReason, "end_turn");
      assert.ok(calls > 3, `${calls} calls`);
    },
  );
}
