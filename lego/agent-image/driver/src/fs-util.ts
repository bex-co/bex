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

import { createHash, randomUUID } from "node:crypto";
import { createReadStream } from "node:fs";
import { mkdir, rename, stat, writeFile } from "node:fs/promises";
import path from "node:path";
import { setTimeout as sleep } from "node:timers/promises";

// writeJsonAtomic writes value as one JSON line (mode 0600) through a unique
// temporary file and a rename, so a reader never sees a partial document and
// concurrent writers never share a temporary file.
export async function writeJsonAtomic(
  file: string,
  value: unknown,
): Promise<void> {
  await mkdir(path.dirname(file), { recursive: true });
  const temporary = `${file}.${randomUUID()}.tmp`;
  await writeFile(temporary, `${JSON.stringify(value)}\n`, { mode: 0o600 });
  await rename(temporary, file);
}

// sha256File is a file's SHA-256 in hex, streamed: a native binary or an
// image layer is tens to hundreds of MB.
export async function sha256File(file: string): Promise<string> {
  const hash = createHash("sha256");
  for await (const chunk of createReadStream(file)) hash.update(chunk);
  return hash.digest("hex");
}

// imageArch is this machine's architecture as an OCI image platform names it.
export const imageArch = process.arch === "x64" ? "amd64" : process.arch;

// defaultManifestWaitMs is how long the driver waits for files bex-api copies
// in while the sandbox starts, when a manifest names no wait.
const defaultManifestWaitMs = 7 * 60_000;

// manifestWaitMs is a manifest's waitMs when it is a positive integer.
export function manifestWaitMs(raw: unknown): number {
  return Number.isInteger(raw) && (raw as number) > 0
    ? (raw as number)
    : defaultManifestWaitMs;
}

// copyMarker matches the name of the empty file bex-api puts at the root of
// each copy it makes for this dispatch.
const copyMarker = /^\.bex-delivered-[A-Za-z0-9]+$/;

// manifestMarker is the path of a manifest's marker in the copy at root, ""
// from a bex-api that names none. A name that is not a marker could point
// anywhere, so it is refused.
export function manifestMarker(raw: unknown, root: string): string {
  if (raw === undefined || raw === "") return "";
  if (typeof raw !== "string" || !copyMarker.test(raw)) {
    throw new Error("the copy's marker is malformed");
  }
  return path.posix.join(root, raw);
}

// waitForFiles resolves once every item's file is ready by ready(stat), and
// fails after waitMs naming the items still missing. bex-api's copies land
// whole (the gateway extracts into staging and moves the tree into place), so
// a ready file is a complete one. It is this turn's only once marker is there:
// a sandbox that starts from a kept disk holds an earlier turn's copy, which
// the new one replaces while the driver starts (w9-routine/174).
export async function waitForFiles<T>(
  items: readonly T[],
  options: {
    waitMs: number;
    file: (item: T) => string;
    ready: (info: Awaited<ReturnType<typeof stat>>, item: T) => boolean;
    label: (item: T) => string;
    what: string;
    // The path of the copy's marker; "" to go by the files alone.
    marker?: string;
    intervalMs?: number;
  },
): Promise<void> {
  const deadline = Date.now() + options.waitMs;
  const pending = new Set(items);
  let arrived = !options.marker;
  while (pending.size > 0) {
    arrived ||= await stat(options.marker!).then(
      () => true,
      () => false,
    );
    for (const item of arrived ? [...pending] : []) {
      const info = await stat(options.file(item)).catch(() => undefined);
      if (info?.isFile() && options.ready(info, item)) pending.delete(item);
    }
    if (pending.size === 0) return;
    if (Date.now() >= deadline) {
      throw new Error(
        `${options.what} did not arrive in the sandbox: ${[...pending].map(options.label).join(", ")}`,
      );
    }
    await sleep(options.intervalMs ?? 250);
  }
}

// shellExports is a shell file of POSIX exports, each value single-quoted,
// under one comment line: what the driver writes for the terminals' profile
// script (bex-agent-tools.sh) to read.
export function shellExports(
  comment: string,
  variables: Record<string, string>,
): string {
  const exports = Object.entries(variables).map(
    ([name, value]) => `export ${name}='${value.replaceAll("'", `'\\''`)}'\n`,
  );
  return `# ${comment}\n${exports.join("")}`;
}
