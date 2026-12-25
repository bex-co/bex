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
import { mkdtemp, rm, writeFile } from "node:fs/promises";
import os from "node:os";
import path from "node:path";
import test from "node:test";
import { sandboxRunsDocker } from "../src/docker.js";

test("a sandbox runs Docker only with both of its capabilities", async (t) => {
  const dir = await mkdtemp(path.join(os.tmpdir(), "bex-docker-"));
  t.after(() => rm(dir, { recursive: true, force: true }));
  const file = path.join(dir, "status");
  for (const [bounding, want] of [
    ["00000000a82435fb", true], // the Docker class's sandbox container
    ["00000000a80425fb", false], // containerd's defaults
    ["00000000a82425fb", false], // SYS_ADMIN alone
    ["00000000a80435fb", false], // NET_ADMIN alone
  ] as const) {
    await writeFile(file, `Name:\tnode\nCapBnd:\t${bounding}\nCapAmb:\t0\n`);
    assert.equal(await sandboxRunsDocker(file), want, bounding);
  }
  assert.equal(await sandboxRunsDocker(path.join(dir, "missing")), false);
});
