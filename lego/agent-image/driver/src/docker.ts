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

import { readFile } from "node:fs/promises";

// What dockerd needs that a sandbox may lack (ADR104 D6): the capabilities
// the OpenSandbox server adds to a sandbox on the Docker runtime class.
const netAdmin = 1n << 12n;
const sysAdmin = 1n << 21n;

// sandboxRunsDocker reports whether this sandbox was given Docker's
// capabilities: one started on an earlier configuration, and a driver run
// outside a sandbox, were not. It never throws.
export async function sandboxRunsDocker(
  statusFile = "/proc/self/status",
): Promise<boolean> {
  const status = await readFile(statusFile, "utf8").catch(() => "");
  const bounding = /^CapBnd:\s*([0-9a-f]+)$/m.exec(status)?.[1];
  if (!bounding) return false;
  const needed = netAdmin | sysAdmin;
  return (BigInt(`0x${bounding}`) & needed) === needed;
}
