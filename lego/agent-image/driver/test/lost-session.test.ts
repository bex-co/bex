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

// An adapter that no longer has the conversation says so in words of its own,
// and only those let the driver rebuild it (w36/048). The pinned adapters are
// the check on the words: an upgrade that changes them fails here.
import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";
import { chmod, readdir, rm, writeFile } from "node:fs/promises";
import path from "node:path";
import test from "node:test";
import { canRebuildSession, createSessionProvider } from "../src/acp.js";
import { agentEnvironment } from "../src/credentials.js";
import { loadAgentProfiles } from "../src/profiles.js";
import { tempConfig } from "./helpers.js";
import { fakeModel, profileConfig, skipPinned } from "./pinned-agents.js";

const internal = (details: string) => ({
  code: -32603,
  message: "Internal error",
  data: { details },
});

test("no other session/load failure passes for a lost conversation", () => {
  const lost = "no rollout found for thread id prior-session";
  assert.equal(canRebuildSession(internal(lost), "prior-session"), true);
  for (const error of [
    // Answers of the pinned Gemini CLI and Muse Code.
    { code: -32000, message: "Authentication required" },
    {
      code: -32602,
      message:
        "Invalid params: This session requires its explicit muse/provider endpoint and credentials again; no default-provider fallback was attempted",
    },
    {
      code: -32602,
      message:
        "Invalid params: session prior-session belongs to a different workspace",
    },
    // A provider's words that speak of a session too.
    internal("Invalid session token; sign in again"),
    internal("You have no requests left in this session: quota exceeded"),
    internal("model proxy routing failed: session not found"),
    // A lost conversation beside another failure, or another conversation.
    internal(`${lost}: provider authentication failed`),
    internal("no rollout found for thread id another-session"),
    { ...internal(lost), code: -32000 },
    { code: -32002, message: "Resource not found: m", data: { uri: "m" } },
    { code: -32002, message: "Resource not found" },
    new Error(lost),
    undefined,
  ])
    assert.equal(
      canRebuildSession(error, "prior-session"),
      false,
      JSON.stringify(error),
    );
});

// What is done to a conversation saved by an earlier turn, and the end of the
// name of its file. Muse Code's store answers without its native binary, which
// these tests do not download, so no turn of its own runs here.
type Damage = { how: "emptied" | "deleted"; file: (id: string) => string };
const damage: Record<string, Damage[]> = {
  claude: [{ how: "emptied", file: (id) => `/${id}.jsonl` }],
  codex: [
    { how: "emptied", file: (id) => `-${id}.jsonl` },
    { how: "deleted", file: (id) => `-${id}.jsonl` },
  ],
  gemini: [{ how: "emptied", file: (id) => `-${id.slice(0, 8)}.jsonl` }],
  muse: [],
};

test("every profile's answer is held to its adapter", () => {
  assert.deepEqual(
    loadAgentProfiles()
      .profiles.map(({ id }) => id)
      // DeepSeek Harness has no session/load.
      .filter((id) => id !== "deepseek"),
    Object.keys(damage),
  );
});

for (const [profile, cases] of Object.entries(damage)) {
  test(
    `the pinned ${profile} adapter's lost conversation is rebuilt`,
    { skip: skipPinned, timeout: 120_000 },
    async (t) => {
      const { url } = await fakeModel(t);
      const { root, cwd } = await tempConfig();
      const env: Record<string, string> = { HOME: root };
      if (profile === "muse") {
        env.MUSE_CODE_EXECUTABLE = path.join(root, "muse");
        await writeFile(env.MUSE_CODE_EXECUTABLE, "#!/bin/sh\nexit 1\n");
        await chmod(env.MUSE_CODE_EXECUTABLE, 0o755);
      }
      const warnings: string[] = [];
      t.mock.method(console, "warn", (line: string) => warnings.push(line));

      // turn runs one turn, on a stored conversation when it is given one.
      const turn = async (existingSessionId: string) => {
        const config = { ...profileConfig(profile, url), cwd };
        const provider = await createSessionProvider(
          { ...config, existingSessionId },
          { ...agentEnvironment(config, {}), ...env },
          { onUpdate() {}, overlay: "the bex overlay" },
        );
        try {
          const { stopReason } = await provider.prompt("say done");
          assert.equal(stopReason, "end_turn");
          return provider;
        } finally {
          await provider.cleanup();
        }
      };

      if (profile === "muse") {
        await assert.rejects(turn(randomUUID()), /muse serve/);
        assert.equal(warnings.length, 1, "the driver tried a fresh session");
        return;
      }
      assert.equal((await turn(randomUUID())).resume, "load-failed");
      // The same with another conversation in the agent's store.
      assert.equal((await turn(randomUUID())).resume, "load-failed");
      for (const { how, file } of cases) {
        const { sessionId } = await turn("");
        const names = await readdir(root, { recursive: true });
        const saved = names.filter((name) => name.endsWith(file(sessionId)));
        assert.equal(saved.length, 1, `${profile} saves one file: ${saved}`);
        const target = path.join(root, saved[0]!);
        await (how === "emptied" ? writeFile(target, "") : rm(target));
        assert.equal((await turn(sessionId)).resume, "load-failed", how);
      }
      assert.equal(warnings.length, 2 + cases.length);
    },
  );
}
