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

// A session sandbox's boot, timed by phase (w22/m1172): setup ends the clone
// and the checkout, the turn the sandbox was started for ends the rest, and
// that turn's status carries them for bex-api.

import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import test from "node:test";
import { BootTimer } from "../src/boot.js";
import { ensureRepo } from "../src/git-setup.js";
import { markTurnFailed, runHeadlessTurn } from "../src/session.js";
import { UIMessageStreamHub } from "../src/stream-hub.js";
import { childEnv, seedBareRemote, tempConfig } from "./helpers.js";

// steppingClock reads 0.5 s later on every call.
function steppingClock(): () => number {
  let now = 0;
  return () => (now += 500);
}

async function readStatus(statusPath: string) {
  return JSON.parse(await readFile(statusPath, "utf8"));
}

test("each phase is timed from the end of the one before, and ends once", () => {
  const readings = [2_000, 2_750, 9_000];
  const boot = new BootTimer(() => readings.shift()!);
  boot.end("clone");
  boot.end("checkout");
  boot.end("checkout");
  boot.end("first_model_request");
  assert.deepEqual(boot.phases, {
    clone: 2,
    checkout: 0.75,
    first_model_request: 6.25,
  });
});

test("setup ends the clone and the checkout, and a checkout already there has no clone", async () => {
  const config = await tempConfig({
    deliver: true,
    branch: "bex-agent/ags-test",
    baseBranch: "main",
  });
  config.repoUrl = await seedBareRemote(config.root);
  const fresh = new BootTimer(steppingClock());
  await ensureRepo(config, fresh);
  assert.deepEqual(Object.keys(fresh.phases), ["clone", "checkout"]);
  assert.equal(fresh.source, "clone");

  // A checkout already there is a stopped turn's disk, unless the sandbox
  // booted from a snapshot build's image (ADR111 D12).
  const again = new BootTimer(steppingClock());
  await ensureRepo(config, again);
  assert.deepEqual(again.phases, { checkout: 0.5 });
  assert.equal(again.source, "disk");
  const snapshot = new BootTimer(steppingClock());
  await ensureRepo({ ...config, prebuilt: "arb-1" }, snapshot);
  assert.equal(snapshot.source, "snapshot");
});

test("the turn the sandbox was started for reports its whole boot, and a later turn none", async () => {
  const config = await tempConfig();
  const boot = new BootTimer(steppingClock());
  boot.end("clone");
  boot.end("checkout");
  const result = await runHeadlessTurn(
    config,
    childEnv(config),
    new UIMessageStreamHub(),
    { boot },
  );
  assert.equal(result.state, "succeeded");
  assert.deepEqual((await readStatus(config.statusPath)).boot, {
    clone: 0.5,
    checkout: 0.5,
    setup: 0.5,
    first_model_request: 0.5,
    source: "none",
  });

  await runHeadlessTurn(config, childEnv(config), new UIMessageStreamHub(), {
    turn: 2,
  });
  const later = await readStatus(config.statusPath);
  assert.equal(later.state, "succeeded");
  assert.equal(later.boot, undefined);
});

test("a turn whose agent never gets its prompt reports the phases that ended", async () => {
  const config = await tempConfig({
    repoEnvironment: { setup: [{ name: "deps", run: "exit 7" }], checks: [] },
  });
  const boot = new BootTimer(steppingClock());
  boot.end("checkout");
  await assert.rejects(
    runHeadlessTurn(config, childEnv(config), new UIMessageStreamHub(), {
      boot,
    }),
    /setup step "deps" exited with code 7/,
  );
  const status = await readStatus(config.statusPath);
  assert.equal(status.state, "failed");
  assert.deepEqual(status.boot, { checkout: 0.5, source: "none" });
});

test("a setup that fails before the turn reports the phases that ended", async () => {
  const config = await tempConfig();
  const boot = new BootTimer(steppingClock());
  boot.end("clone");
  await markTurnFailed(
    config,
    new Error("remote base branch main does not exist"),
    boot,
  );
  const status = await readStatus(config.statusPath);
  assert.equal(status.state, "failed");
  assert.deepEqual(status.boot, { clone: 0.5, source: "none" });
});
