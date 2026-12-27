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

// A snapshot build (ADR111 D1). The driver clones the repository's default
// branch, runs its setup steps, removes its own per-run state and records
// each step's result in the status file. bex-api then commits the sandbox's
// root filesystem as the image sessions boot from. No agent runs.

import { rm } from "node:fs/promises";
import type { BuildConfig } from "./config.js";
import { writeJsonAtomic } from "./fs-util.js";
import { javaProxyPaths } from "./java-proxy.js";
import {
  cloneWithRetry,
  describeGitError,
  git,
  scrubBuildCheckout,
  sessionCloneFilter,
} from "./git-setup.js";
import { choosePython } from "./python-select.js";
import { SecretRedactor } from "./redact.js";
import {
  lastBytes,
  OUTPUT_TAIL_BYTES,
  RepoSetupError,
  runRepoSetup,
  SUCCESS_TAIL_BYTES,
  type SetupStepResult,
} from "./repo-setup.js";

// Devin's per-step limit (ADR111 D5). The whole build's 3 hours are bex-api's
// to enforce: it terminates the builder and records build_timeout.
export const BUILD_STEP_TIMEOUT_MS = 3 * 60 * 60_000;

// ADR111 D2's codes the driver reports. internal_error is a failure of the
// driver itself, outside the clone and the steps.
export type BuildFailureCode =
  | "checkout_failed"
  | "setup_failed"
  | "step_timeout"
  | "internal_error";

export interface BuildStep {
  name: string;
  // null when the step was killed at a limit or never started.
  exitCode: number | null;
  durationMs: number;
  // The redacted tail: 2 KiB for a step that passed, 8 KiB for the failing one.
  output: string;
}

export type BuildStatus =
  | { state: "succeeded"; build: { head: string; steps: BuildStep[] } }
  | {
      state: "failed";
      code: BuildFailureCode;
      error: string;
      build: { steps: BuildStep[] };
    };

export interface BuildOptions {
  // The steps' environment; the driver's own by default, which carries the
  // build's secrets (ADR111 D6).
  env?: Record<string, string>;
  abortSignal?: AbortSignal;
  stepTimeoutMs?: number;
  cloneRetry?: { attempts?: number; delayMs?: number };
}

class BuildFailure extends Error {
  constructor(
    readonly code: BuildFailureCode,
    message: string,
  ) {
    super(message);
  }
}

const repositoryPattern = /^[A-Za-z0-9-]+\/[A-Za-z0-9._-]+$/;

// runBuild runs one build and writes its final status. It never throws for
// the build's own failure, only when the status itself cannot be written.
export async function runBuild(
  config: BuildConfig,
  options: BuildOptions = {},
): Promise<BuildStatus> {
  const redactor = new SecretRedactor(config.secretValues);
  const steps: BuildStep[] = [];
  let status: BuildStatus;
  try {
    await checkout(config, options);
    const env = options.env ?? ({ ...process.env } as Record<string, string>);
    await selectBuildPython(config, env, steps, redactor);
    let last: SetupStepResult | undefined;
    try {
      await runRepoSetup(config.repoEnvironment ?? { setup: [], checks: [] }, {
        cwd: config.cwd,
        // A build publishes no transcript, so its tool calls are unused.
        turn: 0,
        env,
        write: () => undefined,
        heartbeat: () => undefined,
        abortSignal: options.abortSignal,
        stepTimeoutMs: options.stepTimeoutMs ?? BUILD_STEP_TIMEOUT_MS,
        totalTimeoutMs: Number.POSITIVE_INFINITY,
        onStep: (result) => {
          last = result;
          steps.push(recordStep(result, redactor));
        },
      });
    } catch (error) {
      if (!(error instanceof RepoSetupError)) throw error;
      throw new BuildFailure(
        last?.timedOut ? "step_timeout" : "setup_failed",
        error.message,
      );
    }
    const head = await git(config.cwd, ["rev-parse", "HEAD"]);
    await scrubBuildCheckout(config.cwd, config.repository);
    status = { state: "succeeded", build: { head, steps } };
  } catch (error) {
    status = {
      state: "failed",
      code: error instanceof BuildFailure ? error.code : "internal_error",
      error: redactor.redactString(describeGitError(error, config.repoUrl)),
      build: { steps },
    };
  }
  await removeDriverState(config);
  await writeJsonAtomic(config.statusPath, status);
  return status;
}

// selectBuildPython selects the Python the steps run (w4/m544), as a session
// does after its checkout, and records it as the build's first step. A
// refused request fails the build before any step runs.
async function selectBuildPython(
  config: BuildConfig,
  env: Record<string, string>,
  steps: BuildStep[],
  redactor: SecretRedactor,
): Promise<void> {
  const started = Date.now();
  const outcome = await choosePython({
    paths: config.pythonPaths,
    cwd: config.cwd,
    env,
  });
  if (!outcome) return;
  const failed = "error" in outcome;
  const output = "error" in outcome ? outcome.error.message : outcome.narration;
  steps.push(
    recordStep(
      {
        name: "Python",
        exitCode: failed ? 1 : 0,
        durationMs: Date.now() - started,
        output,
        failure: failed ? output : undefined,
        timedOut: false,
      },
      redactor,
    ),
  );
  if (failed) throw new BuildFailure("setup_failed", output);
}

async function checkout(
  config: BuildConfig,
  options: BuildOptions,
): Promise<void> {
  if (!config.repoUrl) {
    throw new BuildFailure(
      "checkout_failed",
      "BEX_AGENT_REPO_URL is required for a build",
    );
  }
  // Checked before the clone: it becomes origin's URL in the image.
  if (!repositoryPattern.test(config.repository)) {
    throw new BuildFailure(
      "checkout_failed",
      "BEX_AGENT_REPOSITORY must name the repository as owner/name",
    );
  }
  try {
    // Sessions fetch any other commit they need by its id. The session
    // clone's filter keeps a clone-only image to its checkout and history
    // (ADR111 D1): a session booted from it fetches a larger file as a
    // session's own clone would.
    await cloneWithRetry(config.cwd, config.repoUrl, {
      flags: ["--single-branch", "--no-tags"],
      filter: sessionCloneFilter,
      ...options.cloneRetry,
    });
  } catch (error) {
    throw new BuildFailure(
      "checkout_failed",
      `could not clone the repository: ${describeGitError(error, config.repoUrl)}`,
    );
  }
}

// recordStep redacts the whole kept output before tailing it, so a value the
// tail would cut cannot leave a fragment.
function recordStep(
  result: SetupStepResult,
  redactor: SecretRedactor,
): BuildStep {
  return {
    name: result.name,
    exitCode: result.exitCode,
    durationMs: result.durationMs,
    output: lastBytes(
      redactor.redactString(result.output),
      result.failure ? OUTPUT_TAIL_BYTES : SUCCESS_TAIL_BYTES,
    ),
  };
}

// removeDriverState deletes the driver's own files so the image carries none
// into a session. A build writes no turn log or pull request record; one left
// by anything else in the sandbox goes too.
async function removeDriverState(config: BuildConfig): Promise<void> {
  for (const file of [
    config.sessionLogPath,
    config.prRecordPath,
    config.resultRecordPath,
    javaProxyPaths(config).shellEnvPath,
  ]) {
    await rm(file, { force: true });
  }
}
