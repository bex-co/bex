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

// A session sandbox's boot, timed by phase (w22/m1172): from the driver's
// start to the agent being handed the dispatching turn's prompt, which it
// sends as its first model request. The dispatching turn's status carries the
// phases that ended (`boot`), and bex-api exports them as
// bex_agent_session_boot_seconds{phase}.
//
// The phases follow one another, each timed from the end of the one before,
// so together they cover the whole boot, and a phase that does not happen
// leaves its time to the next one:
//
//   clone                the driver starting, then the first clone
//   checkout             the delivery baseline, the session branch and its Git config
//   setup                the session's Python, attachments and skills, and the
//                        repository's setup steps
//   first_model_request  the agent starting, until it is handed the prompt
//
// A checkout that is already there (a snapshot build's image, a stopped
// turn's disk) has no clone, so its checkout includes the driver starting;
// a session with no repository has neither, so its setup does.
//
// The report's `source` says where the checkout came from, and bex-api
// labels every phase with it (ADR111 D12):
//
//   clone     the driver cloned the repository
//   snapshot  the sandbox booted from a snapshot build's image
//   disk      the checkout was already there otherwise (a stopped turn's disk)
//   none      the session has no repository

export type BootPhase = "clone" | "checkout" | "setup" | "first_model_request";

export type BootSource = "clone" | "snapshot" | "disk" | "none";

export class BootTimer {
  readonly phases: Partial<Record<BootPhase, number>> = {};
  source: BootSource = "none";
  private last = 0;

  // now is in milliseconds; the default counts from the process's start.
  constructor(private readonly now: () => number = () => performance.now()) {}

  // end records that phase ended now, in seconds to the millisecond. A phase
  // ends once: a later call keeps the first time.
  end(phase: BootPhase): void {
    if (this.phases[phase] !== undefined) return;
    const now = this.now();
    this.phases[phase] = Math.max(0, Math.round(now - this.last)) / 1000;
    this.last = now;
  }
}

// BootReport is a status's `boot`: the phases that ended and the checkout's
// source.
export type BootReport = Partial<Record<BootPhase, number>> & {
  source: BootSource;
};
