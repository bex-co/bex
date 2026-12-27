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
import { spawnSync } from "node:child_process";
import { mkdir, mkdtemp, readFile, rm, writeFile } from "node:fs/promises";
import os from "node:os";
import path from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";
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

// w9-routine/176: a session's user has no sudo to write /etc/docker with, so
// the daemon's wrapper takes a registry mirror from the user's own file, the
// one Docker reads for a daemon without root. The helper that starts the
// wrapper again as root is a stand-in here that prints what it was given.
test("dockerd takes registry mirrors, and nothing else, from the user's own file", async (t) => {
  const home = await mkdtemp(path.join(os.tmpdir(), "bex-dockerd-"));
  t.after(() => rm(home, { recursive: true, force: true }));
  const bin = path.join(home, "bin");
  const helper = path.join(bin, "bex-dockerd-root");
  const wrapper = path.join(home, "bex-dockerd");
  const file = path.join(home, ".config/docker/daemon.json");
  const system = path.join(home, "etc-daemon.json");
  await mkdir(bin);
  await mkdir(path.dirname(file), { recursive: true });
  const program = { mode: 0o755 };
  await writeFile(path.join(bin, "id"), "#!/bin/sh\necho 10001\n", program);
  await writeFile(path.join(bin, "dockerd"), "#!/bin/sh\n", program);
  await writeFile(
    helper,
    '#!/bin/sh\n[ $# = 0 ] || printf "%s\\n" "$@"\n',
    program,
  );
  const source = await readFile(
    path.join(
      path.dirname(fileURLToPath(import.meta.url)),
      "../../docker/dockerd",
    ),
    "utf8",
  );
  await writeFile(
    wrapper,
    source
      .replace("/usr/local/libexec/bex-dockerd-root", helper)
      .replace("config=/etc/docker/daemon.json", `config=${system}`),
    program,
  );
  const start = (...args: string[]) => {
    const { status, stdout, stderr } = spawnSync(wrapper, args, {
      encoding: "utf8",
      env: { HOME: home, PATH: `${bin}:${process.env.PATH}` },
    });
    return { status, stderr, args: stdout.split("\n").slice(0, -1) };
  };
  const mirrors = ["https://mirror.example", "http://second.example:5000/hub"];
  const flags = mirrors.map((mirror) => `--registry-mirror=${mirror}`);

  assert.deepEqual(start("--debug").args, ["--debug"], "no file");

  await writeFile(file, JSON.stringify({ "registry-mirrors": mirrors }));
  assert.deepEqual(start("--debug"), {
    status: 0,
    stderr: "",
    args: ["--debug", ...flags],
  });
  // The option is a list: a mirror given twice over would add to the caller's.
  for (const own of [
    ["--registry-mirror", "https://a.example"],
    ["--registry-mirror=https://a.example"],
  ]) {
    assert.deepEqual(start(...own).args, own);
  }
  // dockerd refuses an option given both as a flag and in its own file.
  await writeFile(system, '{"registry-mirrors": []}');
  assert.deepEqual(start().args, []);
  await writeFile(system, '{"group": "bex"}');
  assert.deepEqual(start().args, flags);

  await writeFile(
    file,
    JSON.stringify({ "data-root": "/workspace", "registry-mirrors": mirrors }),
  );
  const other = start();
  assert.deepEqual(other.args, flags);
  assert.match(other.stderr, /^dockerd: ignored data-root in /);

  for (const broken of [
    "{",
    '{"registry-mirrors": "https://mirror.example"}',
  ]) {
    await writeFile(file, broken);
    const refused = start();
    assert.equal(refused.status, 1, broken);
    assert.deepEqual(refused.args, []);
    assert.match(
      refused.stderr,
      /daemon\.json has no list of registry-mirrors/,
    );
  }
});
