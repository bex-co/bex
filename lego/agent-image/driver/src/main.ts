#!/usr/bin/env node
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

import { BootTimer } from "./boot.js";
import { agentEnvironment } from "./credentials.js";
import { runBuild } from "./build.js";
import { driverMode, loadBuildConfig, loadConfig } from "./config.js";
import { waitForAttachments } from "./attachments.js";
import { installSkills, removeSkills } from "./skills.js";
import { useJavaProxyRelay } from "./java-proxy.js";
import { ensureRepo } from "./git-setup.js";
import { sandboxRunsDocker } from "./docker.js";
import { choosePython } from "./python-select.js";
import { describeError } from "./errors.js";
import {
  githubCliEnabled,
  removeGitHubCliConfig,
  startGitHubCliProxy,
  type GitHubCliProxy,
} from "./github-cli.js";
import {
  markEditorReady,
  markTurnFailed,
  runHeadlessTurn,
} from "./session.js";
import { startDriverServer } from "./server.js";
import { UIMessageStreamHub } from "./stream-hub.js";

async function main(): Promise<void> {
  const config = loadConfig();
  // The sandbox's boot, timed by phase: setup ends the clone and the
  // checkout, and the turn the sandbox was started for ends the rest.
  const boot = new BootTimer();
  // Parsed into config; the agent and its tools have no use for the raw value.
  delete process.env.BEX_REPO_ENVIRONMENT;
  // Before the agent's environment is built and any tenant process runs, so
  // every JVM in the sandbox reaches a full-tier session's egress proxy
  // through the relay (w10/038).
  const javaProxy = await useJavaProxyRelay(config);
  const agentEnv = agentEnvironment(config);
  let githubCli: GitHubCliProxy | undefined;
  const hub = new UIMessageStreamHub();
  let terminalized = false;
  let activeAbort: AbortController | undefined;
  let nextTurn = config.turn;
  let initialTurnOwned = false;
  let activeTurn:
    | Promise<Awaited<ReturnType<typeof runHeadlessTurn>>>
    | undefined;
  // Clone and configure the session checkout before a tenant process can run.
  // Live POST /turn calls await the same setup promise.
  const setup = (async () => {
    // gh is a convenience: a socket that fails to start leaves gh failing
    // with its own connection error, never the session.
    if (githubCliEnabled(config))
      githubCli = await startGitHubCliProxy(config).catch((error) => {
        console.error(`gh setup failed: ${describeError(error)}`);
        return undefined;
      });
    else
      await removeGitHubCliConfig(config).catch((error) => {
        console.error(`gh cleanup failed: ${describeError(error)}`);
      });
    if (config.deliver)
      config.setupBaked = (await ensureRepo(config, boot)).setupBaked;
    // The session's Python (w4/m544), from its environment and the branch
    // just checked out, before a setup step or terminal runs Python. A
    // sandbox booted from a snapshot selects again: its branch can differ
    // from the one built. It runs beside the waits below and never rejects.
    const python = choosePython({
      paths: config.pythonPaths,
      cwd: config.cwd,
      env: { ...process.env, ...agentEnv } as Record<string, string>,
    });
    // bex-api copies the session's attachments in while the sandbox starts;
    // the turn must not begin on a partial copy (ADR095 D4).
    if (config.attachments) await waitForAttachments(config.attachments);
    // The workspace's skills arrive the same way (ADR099 D5); linking them
    // before the turn lets each engine's own loader find them.
    // An editor's sandbox gets no copy: it shows the disk as the turn left it.
    if (config.skills) await installSkills(config.skills);
    else if (!config.editor) await removeSkills();
    config.python = await python;
    config.docker = await sandboxRunsDocker();
  })();
  // main awaits setup below; attaching immediately also prevents a fast setup
  // rejection from becoming an unhandled promise while the listener starts.
  void setup.catch(() => undefined);
  // Live prompt turns (ADR047 D9): a POST /turn runs another turn on the same
  // session, keeping the UI-message stream open. The fire-and-forget path below
  // still runs its single headless turn and closes the stream.
  const controlledTurn = (
    prompt: string,
    onPart: (part: Record<string, unknown>, frame?: string) => void,
    closeHub: boolean,
    boot?: BootTimer,
  ) => {
    if (terminalized) throw new Error("agent session is terminalizing");
    const controller = new AbortController();
    const turnNumber = nextTurn;
    nextTurn += 1;
    activeAbort = controller;
    const turn = runHeadlessTurn(config, agentEnv, hub, {
      prompt,
      turn: turnNumber,
      closeHub,
      onPart,
      abortSignal: controller.signal,
      boot,
    });
    activeTurn = turn;
    void turn
      .finally(() => {
        if (activeTurn === turn) activeTurn = undefined;
        if (activeAbort === controller) activeAbort = undefined;
      })
      .catch(() => undefined);
    return turn;
  };
  const runTurn = async (
    prompt: string,
    onPart: (part: Record<string, unknown>, frame?: string) => void,
  ) => {
    await setup;
    try {
      return await controlledTurn(prompt, onPart, false);
    } catch (error) {
      terminalized = true;
      throw error;
    }
  };
  const terminalize = async () => {
    terminalized = true;
    activeAbort?.abort();
    try {
      await activeTurn;
    } catch {
      // Expected when shutdown interrupts an active agent. The turn's finally
      // block reaps the child before this promise settles.
    }
  };
  const listener = await startDriverServer(config, hub, { runTurn });

  const shutdown = async () => {
    try {
      await terminalize();
    } finally {
      await Promise.all([
        listener.close(),
        githubCli?.close(),
        javaProxy?.close(),
      ]);
    }
  };
  const signalShutdown = () =>
    void shutdown().then(
      () => process.exit(0),
      (error) => {
        console.error(describeError(error));
        process.exit(1);
      },
    );
  process.once("SIGTERM", signalShutdown);
  process.once("SIGINT", signalShutdown);
  try {
    // Setup phase: check out the session branch (cloning only when the
    // workspace is still empty) before the agent runs. Setup and the agent
    // reach the same destinations, package registries included (ADR047 D5).
    await setup;
    // An editor's sandbox (ADR054 D8) runs no turn: it says its checkout is
    // ready and stays up for the editor until bex-api closes it.
    if (config.editor) await markEditorReady(config);
    if (!config.prompt || config.editor) return;
    // codex #9: hold the single-flight guard during the initial headless turn so
    // a concurrent POST /turn gets 409 instead of starting a second agent against
    // the same checkout, transcript, credentials, and Git branch.
    listener.setTurnInFlight(true);
    initialTurnOwned = true;
    await controlledTurn(config.prompt, () => undefined, true, boot);
    listener.setTurnInFlight(false);
    if (config.exitAfterTurn) await shutdown();
  } catch (error) {
    // Release the single-flight guard on any error so the server can accept
    // subsequent turns (codex #9).
    listener.setTurnInFlight(false);
    terminalized = true;
    console.error(describeError(error));
    // Setup failures need a persisted verdict. Once a turn owns the failure,
    // runHeadlessTurn has already persisted that single verdict.
    if (!initialTurnOwned) {
      try {
        await markTurnFailed(config, error, boot);
      } catch {
        /* status best-effort; do not mask the original error */
      }
    }
    // Fire-and-forget keeps serving the status file until the Completer observes
    // it. Only a one-shot turn tears down the listener here.
    if (config.exitAfterTurn) {
      await listener.close();
      process.exitCode = 1;
    }
  }
}

// buildMain runs a snapshot build (ADR111 D1): no agent, no model proxy, no
// turns. After the status is written the process stays up, as a finished
// fire-and-forget session does, while bex-api reads the status, pauses the
// sandbox to commit its image and terminates it.
async function buildMain(): Promise<void> {
  const config = loadBuildConfig();
  delete process.env.BEX_REPO_ENVIRONMENT;
  // A setup step's JVMs reach a full-tier build's egress proxy through the
  // relay too (w10/038); the process's exit ends it.
  await useJavaProxyRelay(config);
  const keepAlive = setInterval(() => undefined, 60 * 60_000);
  const abort = new AbortController();
  const stop = () => {
    // Kills a running step's process group before the driver exits.
    abort.abort(new Error("the build was stopped"));
    clearInterval(keepAlive);
    process.exit(0);
  };
  process.once("SIGTERM", stop);
  process.once("SIGINT", stop);
  try {
    const status = await runBuild(config, { abortSignal: abort.signal });
    if (status.state === "failed") console.error(status.error);
  } catch (error) {
    // Only the status write itself fails here.
    console.error(describeError(error));
  }
}

if (driverMode() === "build") await buildMain();
else await main();
