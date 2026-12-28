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

// The claude profile's task list (w3-routine/291). A session's plan is Claude
// Code's task list, which claude-agent-acp reports as ACP plans. Claude Code
// offers the list's tools by itself only on the models it names, none newer
// than the 4.x ones, so the profile sets CLAUDE_CODE_ENABLE_TODO_TOOLS.
import assert from "node:assert/strict";
import test from "node:test";
import { createSessionProvider } from "../src/acp.js";
import { agentEnvironment } from "../src/credentials.js";
import { tempConfig } from "./helpers.js";
import { fakeModel, profileConfig, skipPinned } from "./pinned-agents.js";

test("the claude profile turns Claude Code's task list tools on", () => {
  const config = profileConfig("claude", "http://gateway/model/ns/session");
  assert.equal(agentEnvironment(config, {}).CLAUDE_CODE_ENABLE_TODO_TOOLS, "1");
});

for (const model of ["deepseek-v4.1-flash-1017", "claude-sonnet-5-5"])
  test(
    `the pinned Claude Code offers its task list tools on ${model}`,
    { skip: skipPinned, timeout: 120_000 },
    async (t) => {
      const { url, requests } = await fakeModel(t);
      const { root, cwd } = await tempConfig();
      const config = { ...profileConfig("claude", url), cwd };
      const provider = await createSessionProvider(
        config,
        {
          ...agentEnvironment(config, {}),
          HOME: root,
          ANTHROPIC_MODEL: model,
        },
        { onUpdate() {} },
      );
      t.after(() => provider.cleanup());
      assert.equal((await provider.prompt("say done")).stopReason, "end_turn");

      // Claude Code also checks the server with a bodiless HEAD /api/hello.
      const offered = requests.flatMap((body): string[] => {
        if (!body) return [];
        const { model: asked, tools } = JSON.parse(body);
        return asked === model
          ? (tools ?? []).map((tool: { name: string }) => tool.name)
          : [];
      });
      assert.ok(offered.includes("TaskCreate"), offered.join(" "));
      assert.ok(offered.includes("TaskUpdate"), offered.join(" "));
    },
  );
