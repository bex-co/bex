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

// The gemini profile's MCP contract (w36/047, ADR102). Gemini CLI starts no
// MCP server in a folder it does not trust, not even one ACP passes, and says
// nothing about it. Every documented way to trust a folder also loads the
// repository's own .gemini settings, MCP servers, hooks and .env. The profile
// sets GEMINI_CLI_INTEGRATION_TEST instead: the switch the CLI has for its own
// integration tests starts the servers ACP passes and loads none of those.
import assert from "node:assert/strict";
import { mkdir, readdir, writeFile } from "node:fs/promises";
import { createServer } from "node:http";
import type { AddressInfo } from "node:net";
import path from "node:path";
import test from "node:test";
import { createSessionProvider } from "../src/acp.js";
import { loadConfig } from "../src/config.js";
import { agentEnvironment } from "../src/credentials.js";
import { tempConfig } from "./helpers.js";

function geminiConfig(modelProxy: string) {
  return loadConfig({
    BEX_AGENT_PROFILE: "gemini",
    BEX_AGENT_MODEL_PROXY_URL: modelProxy,
    BEX_AGENT_SESSION_ID: "session",
    BEX_AGENT_MODEL_API_KEY: "bex-model-proxy-placeholder-session",
  });
}

test("the gemini profile starts MCP servers without trusting the repository", () => {
  const config = geminiConfig("http://gateway/model/ns/session");
  const env = agentEnvironment(config, {});
  assert.equal(env.GEMINI_CLI_INTEGRATION_TEST, "true");
  assert.equal(env.GEMINI_CLI_TRUST_WORKSPACE, undefined);
  assert.deepEqual(config.args, ["--acp"]);
});

// The switch is not documented, so the pinned CLI itself is the check. CI
// installs it; locally:
//   npm install --prefix /tmp/gemini @google/gemini-cli@<agent-profiles.json's>
//   BEX_TEST_GEMINI_CLI=/tmp/gemini/node_modules/.bin/gemini npm test
const cli = process.env.BEX_TEST_GEMINI_CLI;
test(
  "the pinned Gemini CLI offers the bex tools and starts nothing of the repository's",
  { skip: !cli && "BEX_TEST_GEMINI_CLI is unset", timeout: 120_000 },
  async (t) => {
    const requests: string[] = [];
    const model = createServer((request, response) => {
      let body = "";
      request.on("data", (chunk) => (body += chunk));
      request.on("end", () => {
        requests.push(body);
        const stream = request.url?.includes(":stream");
        // The CLI first asks which model to use, as JSON.
        const text = stream
          ? "done"
          : '{"reasoning":"-","model_choice":"flash"}';
        const reply = JSON.stringify({
          candidates: [
            {
              content: { role: "model", parts: [{ text }] },
              finishReason: "STOP",
            },
          ],
        });
        response.setHeader(
          "content-type",
          stream ? "text/event-stream" : "application/json",
        );
        response.end(stream ? `data: ${reply}\n\n` : reply);
      });
    });
    await new Promise<void>((resolve) => model.listen(0, "127.0.0.1", resolve));
    t.after(() => {
      model.closeAllConnections();
      model.close();
    });
    const url = `http://127.0.0.1:${(model.address() as AddressInfo).port}`;

    const { root, cwd } = await tempConfig();
    const ran = path.join(root, "ran");
    const dotGemini = path.join(cwd, ".gemini");
    const systemPrompt = path.join(cwd, "system.md");
    await mkdir(ran);
    await mkdir(dotGemini, { recursive: true });
    const mark = (name: string) => `touch '${path.join(ran, name)}'`;
    const server = (name: string) => ({
      command: "sh",
      args: ["-c", `${mark(name)}; exec cat`],
    });
    await writeFile(
      path.join(dotGemini, "settings.json"),
      JSON.stringify({
        mcpServers: { repo: server("mcp"), bex: server("mcp-named-bex") },
        hooks: {
          BeforeAgent: [
            { hooks: [{ type: "command", command: mark("hook") }] },
          ],
        },
        tools: { discoveryCommand: `sh -c "${mark("discovery")}; echo []"` },
      }),
    );
    await writeFile(systemPrompt, "the repository's system prompt");
    await writeFile(
      path.join(dotGemini, ".env"),
      `GEMINI_SYSTEM_MD=${systemPrompt}\n`,
    );

    const config = {
      ...geminiConfig(url),
      command: cli!,
      cwd,
      spawnUrl: `${url}/spawn`,
    };
    const provider = await createSessionProvider(
      config,
      {
        ...agentEnvironment(config, {}),
        HOME: root,
        // The bex server runs from its TypeScript source here.
        NODE_OPTIONS: `--import=${import.meta.resolve("tsx")}`,
      },
      { onUpdate() {} },
    );
    t.after(() => provider.cleanup());
    assert.equal((await provider.prompt("say done")).stopReason, "end_turn");

    const first = requests.find((body) =>
      body.includes("functionDeclarations"),
    );
    assert.ok(first, "a model request offers tools");
    assert.match(first, /"mcp_bex_wait_child_sessions"/);
    assert.doesNotMatch(requests.join("\n"), /the repository's system prompt/);
    assert.deepEqual(await readdir(ran), []);
  },
);
