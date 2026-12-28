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
import { readFileSync } from "node:fs";
import test from "node:test";
import { loadAgentProfiles, validateAgentProfiles } from "../src/profiles.js";
import { loadConfig } from "../src/config.js";
import { agentEnvironment } from "../src/credentials.js";

const cases = JSON.parse(
  readFileSync(
    new URL(
      "../../../backend/internal/agentsession/profiles-invalid-cases.json",
      import.meta.url,
    ),
    "utf8",
  ),
) as { name: string; path: (string | number)[]; value: unknown }[];
for (const fixture of cases) {
  test(`release profile rejects ${fixture.name}`, () => {
    const manifest = structuredClone(loadAgentProfiles());
    let cursor: any = manifest;
    for (const key of fixture.path.slice(0, -1)) cursor = cursor[key];
    cursor[fixture.path.at(-1)!] = fixture.value;
    assert.throws(() => validateAgentProfiles(manifest));
  });
}
for (const key of ["id", "executable"] as const) {
  test(`release profile rejects duplicate ${key}`, () => {
    const manifest = structuredClone(loadAgentProfiles());
    manifest.profiles[1][key] = manifest.profiles[0][key];
    assert.throws(() => validateAgentProfiles(manifest));
  });
}
const hosted = {
  BEX_AGENT_MODEL_PROXY_URL: "http://gateway/model/ns/session",
  BEX_AGENT_SESSION_ID: "session",
  BEX_AGENT_MODEL_API_KEY: "bex-model-proxy-placeholder-session",
};

test("driver resolves profile facts from its own release alone", () => {
  for (const profile of loadAgentProfiles().profiles) {
    const config = loadConfig({ ...hosted, BEX_AGENT_PROFILE: profile.id });
    assert.equal(config.profile, profile.id);
    assert.equal(config.command, profile.executable);
    assert.deepEqual(config.args, profile.args);
    assert.deepEqual(config.agentEnv, profile.env);
    assert.equal(config.credentialEnvName, profile.modelProxy.credentialEnv);
    assert.equal(config.modelBaseUrlEnvName, profile.modelProxy.baseUrlEnv);
    assert.equal(
      config.modelBaseUrl,
      "http://gateway/model/ns/session" + profile.modelProxy.baseUrlSuffix,
    );
    // Before w3-routine/291 bex-api sent its own release's arguments and
    // environment, and a deploy runs it against the next agent image for a
    // minute or more: what it sends neither ends the session nor applies.
    for (const childEnv of [
      '{"CLAUDE_CODE_EAGER_FLUSH":"1"}',
      '{"NODE_OPTIONS":"--require=/workspace/evil.js"}',
    ])
      assert.deepEqual(
        loadConfig({
          ...hosted,
          BEX_AGENT_PROFILE: profile.id,
          BEX_AGENT_ARGS: '["--arbitrary"]',
          BEX_AGENT_ENV_JSON: childEnv,
        }),
        config,
      );
  }
  for (const env of [
    { BEX_AGENT_PROFILE: "unknown" },
    { BEX_AGENT_PROFILE: "codex", BEX_AGENT_COMMAND: "/usr/local/bin/gemini" },
  ])
    assert.throws(() => loadConfig({ ...hosted, ...env }));
});

// w10/032: a full-tier session's JVM proxy properties go in front of
// JAVA_TOOL_OPTIONS for the agent's own process, keep a value already there
// after them, are never added twice, and other tiers get no JAVA_TOOL_OPTIONS.
test("the agent's JVMs get a full-tier session's proxy before their own options", () => {
  const config = loadConfig({ ...hosted, BEX_AGENT_PROFILE: "claude" });
  const proxy =
    "-Dhttps.proxyHost=gw -Dhttps.proxyPort=8085 -Djdk.http.auth.tunneling.disabledSchemes=";
  const childOptions = (env: NodeJS.ProcessEnv) =>
    agentEnvironment(config, env).JAVA_TOOL_OPTIONS;
  assert.equal(childOptions({ BEX_AGENT_JAVA_PROXY_OPTIONS: proxy }), proxy);
  assert.equal(
    childOptions({
      BEX_AGENT_JAVA_PROXY_OPTIONS: proxy,
      JAVA_TOOL_OPTIONS: "-Xmx2g",
    }),
    `${proxy} -Xmx2g`,
  );
  assert.equal(
    childOptions({
      BEX_AGENT_JAVA_PROXY_OPTIONS: proxy,
      JAVA_TOOL_OPTIONS: `${proxy} -Xmx2g`,
    }),
    undefined,
  );
  assert.equal(childOptions({}), undefined);
  assert.equal(childOptions({ JAVA_TOOL_OPTIONS: "-Xmx2g" }), undefined);
});

// claude-agent-acp 0.94.0 pins claude-agent-sdk 0.3.303 (Claude Code 2.1.303).
// Its native transcript writer batches unless this flag makes the result await
// flush; the driver terminates the process immediately after that result boundary.
test("Claude native transcript flush stays enabled in the child environment", () => {
  const config = loadConfig({ ...hosted, BEX_AGENT_PROFILE: "claude" });
  assert.equal(agentEnvironment(config, {}).CLAUDE_CODE_EAGER_FLUSH, "1");
});
