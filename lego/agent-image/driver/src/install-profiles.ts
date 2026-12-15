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

// Executed only by the image build: no packages are installed at driver startup.
// The image's agent-profiles stage installs and checks the profiles; its final
// stage, which takes them as one layer, runs this again with --check to verify
// that layer without installing anything (w22/m1173).
import { execFileSync } from "node:child_process";
import {
  accessSync,
  constants,
  mkdtempSync,
  readFileSync,
  realpathSync,
  rmSync,
  statSync,
} from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import { imageArch, sha256File } from "./fs-util.js";
import { loadAgentProfiles } from "./profiles.js";

const install = !process.argv.includes("--check");
const { profiles } = loadAgentProfiles();
if (install)
  execFileSync(
    "npm",
    [
      "install",
      "--global",
      "--ignore-scripts",
      ...profiles.map((profile) => profile.npmPackage),
    ],
    { stdio: "inherit" },
  );
const root = execFileSync("npm", ["root", "--global"], {
  encoding: "utf8",
}).trim();
for (const profile of profiles) {
  accessSync(profile.executable, constants.X_OK);
  const split = profile.npmPackage.lastIndexOf("@");
  const name = profile.npmPackage.slice(0, split);
  const version = profile.npmPackage.slice(split + 1);
  const installed = JSON.parse(
    readFileSync(path.join(root, name, "package.json"), "utf8"),
  );
  const bins =
    typeof installed.bin === "string"
      ? [installed.bin]
      : (Object.values(installed.bin ?? {}) as string[]);
  if (
    !bins.some(
      (bin) =>
        realpathSync(path.join(root, name, bin)) ===
        realpathSync(profile.executable),
    )
  ) {
    throw new Error(
      `executable ${profile.executable} is not provided by ${name}`,
    );
  }
  if (installed.version !== version)
    throw new Error(`incorrect installed version for ${name}`);
  // A profile's own Node runtime (ADR114 D2) comes from the image's node-24
  // stage: it must be root-owned and meet the adapter's engines floor, which
  // the image's Node does not.
  if (profile.nodeRuntime) {
    assertRootOwned(profile.nodeRuntime, `node runtime for ${profile.id}`);
    const engines = String(installed.engines?.node ?? "").trim();
    const runtime = execFileSync(
      profile.nodeRuntime,
      ["-p", "process.versions.node"],
      { encoding: "utf8" },
    ).trim();
    const floor = /^>=\s*(\d+)\.(\d+)\.(\d+)$/.exec(engines);
    if (!floor || compareVersions(runtime, floor.slice(1).join(".")) < 0)
      throw new Error(
        `node runtime ${runtime} for ${profile.id} does not meet ${name}'s engines ${engines}`,
      );
  }
}
// Native binaries (ADR108 D2) arrive from the image's fetch stage: check the
// installed file is the pinned one, root-owned and not writable by the
// sandbox user, and that it runs and reports the pinned version.
for (const profile of profiles) {
  const native = profile.nativeBinary;
  if (!native) continue;
  const artifact = native.artifacts[imageArch as "amd64" | "arm64"];
  if (!artifact)
    throw new Error(`native binary for ${profile.id} has no ${imageArch} pin`);
  accessSync(native.path, constants.X_OK);
  if ((await sha256File(native.path)) !== artifact.sha256)
    throw new Error(`native binary for ${profile.id} does not match its pin`);
  assertRootOwned(native.path, `native binary for ${profile.id}`);
  // A throwaway HOME keeps whatever the CLI writes on start out of the image.
  const home = mkdtempSync(path.join(tmpdir(), "native-check-"));
  const version = execFileSync(native.path, ["--version"], {
    encoding: "utf8",
    env: { ...process.env, HOME: home },
  });
  rmSync(home, { recursive: true, force: true });
  if (!version.includes(native.version))
    throw new Error(`native binary for ${profile.id} is not ${native.version}`);
}
if (install)
  execFileSync("npm", ["cache", "clean", "--force"], { stdio: "inherit" });

// assertRootOwned refuses a file the sandbox user could replace: one not
// owned by root, or writable by its group or others.
function assertRootOwned(file: string, what: string): void {
  const { uid, mode } = statSync(file);
  if (uid !== 0 || (mode & 0o022) !== 0)
    throw new Error(`${what} must be root-owned`);
}

function compareVersions(a: string, b: string): number {
  const [x, y] = [a, b].map((v) => v.split(".").map(Number));
  for (let i = 0; i < 3; i++) {
    const diff = (x![i] ?? 0) - (y![i] ?? 0);
    if (diff) return diff;
  }
  return 0;
}
