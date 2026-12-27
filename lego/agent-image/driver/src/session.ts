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

import { RepoSetupError, runRepoSetup } from "./repo-setup.js";
import { pythonStep } from "./python-select.js";
import { readFile, rm, stat } from "node:fs/promises";
import { createUIMessageStream } from "ai";
import { createSessionProvider, type SessionProvider } from "./acp.js";
import { createUpdateMapper } from "./acp-map.js";
import { resolveContinuity, type ContinuityRung } from "./continuity.js";
import {
  deliveryNudge,
  deliveryStatus,
  reviewNudge,
  reviewStatus,
  type DeliveryStatus,
} from "./delivery-check.js";
import { stampSourceTimestamp } from "./timestamp.js";
import {
  interruptPath,
  interruptPollMs,
  TurnInterrupted,
  watchInterrupt,
} from "./interrupt.js";
import {
  describeError,
  describeRawError,
  modelProviderFailure,
  modelProxyLimit,
  stopReasonLimit,
  TurnLimitError,
} from "./errors.js";
import { writeJsonAtomic } from "./fs-util.js";
import { CheckoutError } from "./git-setup.js";
import type { AgentDriverConfig } from "./config.js";
import { attachmentBlocks } from "./attachments.js";
import { withSkillInvocations } from "./skills.js";
import { platformOverlay } from "./overlay.js";
import { readResultRecord, resultReminder } from "./submit-result.js";
import type { UIMessageStreamHub, UIMessagePart } from "./stream-hub.js";
import { TurnLogSink } from "./turn-log.js";
import { TurnBound } from "./turn-bound.js";
import { activityIntervalMs, watchActivity } from "./activity.js";
import { SecretRedactor } from "./redact.js";
import type { BootReport, BootTimer } from "./boot.js";

interface RunTurnOptions {
  prompt?: string;
  turn?: number;
  closeHub?: boolean;
  onPart?: (part: UIMessagePart, frame?: string) => void;
  abortSignal?: AbortSignal;
  // How often the interrupt sentinel is polled; tests shorten it.
  interruptPollMs?: number;
  // How often the agent's commands' CPU time is sampled; tests shorten it.
  activityIntervalMs?: number;
  // The sandbox's boot (boot.ts), given to the turn the sandbox was started
  // for: the turn ends its setup and first_model_request phases, and its
  // status carries them for bex-api.
  boot?: BootTimer;
}

interface StatusRecord {
  // "ready" is an editor's sandbox once its checkout is (ADR054 D8): it runs
  // no turn.
  state: "running" | "succeeded" | "interrupted" | "failed" | "ready";
  [key: string]: unknown;
}

// How long an interrupted turn waits for the agent's last streamed parts to
// land in the log, and how long an interrupted or failed turn waits for the
// facts about its checkout. Both are best effort: neither may hold the turn's
// verdict up.
const interruptDrainMs = 3_000;
const endFactsMs = 15_000;

// checkoutFacts reads the facts about a repository session's checkout for a
// turn that did not end on its own (a stop, a failure): bex-api keeps the
// sandbox's disk for the next message when they show undelivered work (ADR047
// D12). Bounded and best effort: a read that fails or runs out of time
// records none, and bex-api then reads the checkout itself.
async function checkoutFacts(
  config: AgentDriverConfig,
): Promise<DeliveryStatus | undefined> {
  if (!config.deliver) return undefined;
  if (config.reviewPrNumber) return reviewStatus(config, false);
  return within(deliveryStatus(config), endFactsMs).catch(() => undefined);
}

const maxSessionLogBytes = 16 << 20;

// modelRefusedMessage is the failure of a turn the model declined (ACP stop
// reason `refusal`). The adapter streams the provider's explanation, when it
// has one, into the conversation before the turn ends.
export const modelRefusedMessage =
  "The model declined this request, so the turn stopped. Rephrase it, or run it in a new session on another model.";

// The repository's setup runs once per sandbox: one driver process, one
// config, so later live turns in the same sandbox skip it. So does the step
// that shows the session's Python.
const repoSetupDone = new WeakSet<AgentDriverConfig>();
const pythonShown = new WeakSet<AgentDriverConfig>();

export interface TurnResult extends StatusRecord {
  // "interrupted" is a turn a person stopped (ADR047 D12): the driver and its
  // later turns carry on, so it settles like a success, not a failure.
  state: "succeeded" | "interrupted";
  sessionId: string | null;
  resume: SessionProvider["resume"];
  usage: unknown;
  git?: DeliveryStatus;
  // Structured output (ADR094 D5), only on a turn that carries a schema:
  // whether a final result was accepted and whether the one reminder was sent.
  // Informational: bex-api decides from the result it stored itself.
  output?: { final: boolean; reminded: boolean };
}

async function writeStatus(
  filename: string,
  status: StatusRecord,
): Promise<void> {
  await writeJsonAtomic(filename, status);
}

// within resolves with work's value, or with undefined once ms has passed.
async function within<T>(work: Promise<T>, ms: number): Promise<T | undefined> {
  let timer: NodeJS.Timeout | undefined;
  try {
    return await Promise.race([
      work,
      new Promise<undefined>((resolve) => {
        timer = setTimeout(resolve, ms, undefined);
      }),
    ]);
  } finally {
    clearTimeout(timer);
  }
}

function cleanupFailure(original: unknown, cleanup: unknown): Error {
  return new Error(
    `${describeError(original)}; agent cleanup failed: ${describeError(cleanup)}`,
  );
}

// markTurnFailed records a fatal failure that happened BEFORE runHeadlessTurn
// owns the turn (for example the setup clone). Turn failures persist their own
// verdict below without returning through main.ts for a second write.
export async function markTurnFailed(
  config: AgentDriverConfig,
  error: unknown,
  boot?: BootTimer,
): Promise<void> {
  await writeStatus(config.statusPath, {
    state: "failed",
    error: new SecretRedactor(config.secretValues).redactString(
      describeError(error),
    ),
    ...(error instanceof CheckoutError ? { code: error.code } : {}),
    ...statusBoot(boot),
  });
}

// statusBoot is a status's `boot`: the phases of the sandbox's boot that
// ended and where its checkout came from (boot.ts), on the turn the sandbox
// was started for only.
function statusBoot(boot: BootTimer | undefined): { boot?: BootReport } {
  return boot ? { boot: { ...boot.phases, source: boot.source } } : {};
}

// markEditorReady records that an editor's sandbox (BEX_AGENT_EDITOR, ADR054
// D8) has its workspace checked out: bex-api then offers it to the person's
// editor. It runs no turn, so this is its only status.
export async function markEditorReady(
  config: Pick<AgentDriverConfig, "statusPath">,
): Promise<void> {
  await writeStatus(config.statusPath, { state: "ready" });
}

// A driver restarted inside the same sandbox (its rootfs intact) finds the
// previous turn's status file still carrying the agent's ACP session id, next
// to the agent's own on-disk session state (ADR047 D3). A fresh sandbox has
// neither, so it adopts nothing and the turn primes from the transcript.
// Adopt that id as existingSessionId when the environment supplies none, so
// the provider can attempt session/load; acp.ts still gates the attempt on
// the agent advertising loadSession, and a missing, corrupt, or
// non-succeeded status file adopts nothing — the turn starts a fresh session.
// Returns the provenance of the session id: "env", "rootfs", or "".
export async function adoptPersistedSession(
  config: AgentDriverConfig,
): Promise<"env" | "rootfs" | ""> {
  if (config.existingSessionId) return "env";
  let persisted: { state?: string; sessionId?: string } | undefined;
  try {
    persisted = JSON.parse(await readFile(config.statusPath, "utf8"));
  } catch {
    return "";
  }
  if (
    persisted?.state === "succeeded" &&
    typeof persisted.sessionId === "string" &&
    persisted.sessionId !== ""
  ) {
    config.existingSessionId = persisted.sessionId;
    return "rootfs";
  }
  return "";
}

// runHeadlessTurn runs one agent turn. options let a live turn (ADR047 D9)
// reuse the identical timeout/delivery-check machinery:
//   - prompt   overrides config.prompt (the steering prompt on a POST /turn)
//   - closeHub false keeps the UI-message stream open so the session accepts
//     further turns and later attachers (a fire-and-forget turn closes it so
//     GET /stream watchers receive [DONE])
//   - onPart mirrors each published part to an extra sink (the POST /turn
//     response) in addition to the hub's fan-out to attached GET clients
//
// The turn speaks ACP directly (acp.ts) and maps every session/update into typed
// UI-message chunks (acp-map.ts), written into one createUIMessageStream.
//
// The turn ends when the agent ends it (ADR090). For a repo session the driver
// then reads Git state; if work is left undelivered it sends exactly one
// follow-up prompt on the same ACP session, re-reads the facts and records
// them, with what is still undelivered, as `git` in the status file. The
// driver never commits or pushes.
export async function runHeadlessTurn(
  config: AgentDriverConfig,
  agentEnv: Record<string, string>,
  hub: UIMessageStreamHub,
  options: RunTurnOptions = {},
): Promise<TurnResult> {
  const prompt = options.prompt ?? config.prompt;
  const closeHub = options.closeHub ?? true;
  const onPart = options.onPart;
  const turn = options.turn ?? config.turn;
  const boot = options.boot;
  // Secret values are scrubbed before the choke point and from the failure
  // verdict (ADR098 D6), so no subscriber or status reader ever sees one.
  const redactor = new SecretRedactor(config.secretValues);
  let logBytes = 0;
  try {
    logBytes = (await stat(config.sessionLogPath)).size;
  } catch {
    // A new session has no log yet.
  }
  const turnLog = new TurnLogSink(
    config.sessionLogPath,
    logBytes,
    maxSessionLogBytes,
    turn,
  );
  // One publication choke point: the hub history, attached GET /stream
  // clients, the POST /turn mirror (the gateway's durable transcript tee) and
  // the turn log all carry the same timestamped part.
  const publish = (part: UIMessagePart): UIMessagePart => {
    const stamped = stampSourceTimestamp(
      part as Record<string, unknown>,
    ) as UIMessagePart;
    const frame = hub.publish(stamped);
    if (onPart) onPart(stamped, frame);
    return stamped;
  };
  // Read the prior turn's persisted identity BEFORE the running-state write
  // below replaces the status file.
  const resumedFrom = await adoptPersistedSession(config);

  let provider: SessionProvider | undefined;
  let providerStopped = false;
  const stopProvider = async (): Promise<void> => {
    if (providerStopped || !provider) return;
    providerStopped = true;
    let stopError: unknown;
    try {
      await provider.cancel();
    } catch (error) {
      stopError = error;
    }
    try {
      await provider.cleanup();
    } catch (error) {
      if (stopError === undefined) stopError = error;
    }
    if (stopError !== undefined) throw stopError;
  };
  let promptResponse:
    | Awaited<ReturnType<SessionProvider["prompt"]>>
    | undefined;
  let delivery: DeliveryStatus | undefined;
  let output: { final: boolean; reminded: boolean } | undefined;
  const turnAbort = new AbortController();
  let rejectDeadline!: (error: Error) => void;
  const deadline = new Promise<never>((_, reject) => {
    rejectDeadline = reject;
  });
  // Setup I/O may still be pending when an external abort or deadline arrives.
  void deadline.catch(() => undefined);
  const abortFromOutside = () => {
    const error = new Error("agent turn terminated");
    turnAbort.abort(error);
    rejectDeadline(error);
  };
  options.abortSignal?.addEventListener("abort", abortFromOutside, {
    once: true,
  });
  if (options.abortSignal?.aborted) abortFromOutside();
  // The turn fails once it stops making progress (the idle bound, paused for
  // at most toolCallMs while a tool call runs) or at the hard ceiling,
  // whichever comes first.
  const bound = new TurnBound({
    idleMs: config.turnIdleTimeoutMs,
    toolCallMs: config.toolCallTimeoutMs,
    ceilingMs: config.turnTimeoutMs,
    onExpire: (error) => {
      turnAbort.abort(error);
      rejectDeadline(error);
    },
  });
  // A command the agent waits on with no tool call open is progress while
  // it uses the CPU (w10/016).
  const stopWatchingActivity = watchActivity({
    root: process.pid,
    intervalMs: options.activityIntervalMs ?? activityIntervalMs,
    onActive: () => bound.activity(),
  });
  // A person stopping the turn (ADR047 D12) aborts it like an outside abort,
  // but with a reason of its own, so the verdict below is not a failure.
  const stopWatchingInterrupt = watchInterrupt(
    interruptPath(config),
    turn,
    () => {
      const error = new TurnInterrupted();
      turnAbort.abort(error);
      rejectDeadline(error);
    },
    options.interruptPollMs ?? interruptPollMs,
  );
  let executing: Promise<void> | undefined;
  // settleInterrupted ends a turn a person stopped. The agent is stopped, its
  // streamed parts are left in the log, and the checkout's facts are recorded
  // so the delivery note names what the agent left undelivered. The driver
  // never commits or pushes, here as at the end of any turn: only what the
  // agent already pushed stays on the branch.
  const settleInterrupted = async (): Promise<TurnResult> => {
    try {
      await stopProvider();
    } catch {
      // The agent's process tree is killed whether or not it said so.
    }
    if (executing) {
      await within(
        executing.then(
          () => undefined,
          () => undefined,
        ),
        interruptDrainMs,
      );
    }
    try {
      await turnLog.close();
    } catch (logError) {
      console.warn(`turn log flush failed: ${describeError(logError)}`);
    }
    const git = await checkoutFacts(config);
    const status: StatusRecord = {
      state: "interrupted",
      sessionId: provider?.sessionId ?? null,
      ...(provider ? { resume: provider.resume } : {}),
      ...(git ? { git } : {}),
      ...statusBoot(boot),
    };
    await writeStatus(config.statusPath, status);
    return { ...status, usage: promptResponse?.usage ?? {} } as TurnResult;
  };
  try {
    if (!prompt)
      throw new Error("BEX_AGENT_PROMPT is required for a headless turn");
    await turnLog.open();
    // A result recorded by an earlier run in this rootfs is not this turn's.
    if (config.outputSchema) await rm(config.resultRecordPath, { force: true });
    if (config.reviewPrNumber)
      await rm(config.reviewRecordPath, { force: true });
    await writeStatus(config.statusPath, { state: "running" });
    // createUIMessageStream's onError swallows an execute() throw into an error
    // chunk, so the consume loop below would otherwise resolve normally on an
    // agent crash. Capture the error and re-raise it after the stream drains.
    let turnError: unknown;
    let continuityRung: ContinuityRung = "none";
    const overlay = platformOverlay(config);
    const execute = async () => {
      const mapper = createUpdateMapper();
      const stream = createUIMessageStream({
        execute: async ({ writer }) => {
          // The first prompt that ended on a limit. The reminders below still
          // go out, so the work so far is delivered, but the turn is not a
          // success: what it set out to do was cut short (w36/040).
          let cutShort: TurnLimitError | undefined;
          // Every prompt is progress when sent and when answered.
          const sendPrompt = async (
            ...args: Parameters<SessionProvider["prompt"]>
          ): ReturnType<SessionProvider["prompt"]> => {
            bound.progress();
            boot?.end("first_model_request");
            try {
              const response = await provider!.prompt(...args);
              // The model's own safety check declined: the reply is empty or
              // cut short, so the turn is not a success, and no reminder is
              // sent to the model that refused.
              if (response.stopReason === "refusal") {
                throw new Error(modelRefusedMessage);
              }
              cutShort ??= stopReasonLimit(response.stopReason);
              return response;
            } catch (error) {
              const limit = modelProxyLimit(error);
              if (!limit) throw error;
              // The adapter's words can blame the provider or name a limit
              // that is not bex's; only the sandbox's log keeps them.
              console.error(
                `model call refused: ${redactor.redactString(describeRawError(error))}`,
              );
              throw limit;
            } finally {
              bound.promptSettled();
            }
          };
          try {
            writer.write({ type: "start" });
            // The session's Python (w4/m544), selected after checkout, is the
            // first step: a refused request fails setup before any step runs.
            if (config.python && !pythonShown.has(config)) {
              pythonStep(config.python, turn, (chunk) => writer.write(chunk));
              pythonShown.add(config);
            }
            // The repository's setup steps (ADR109) run once per sandbox,
            // before the agent, through this stream so their output is
            // redacted and recorded like any tool call. A sandbox booted from
            // a snapshot build's image already has them (ADR111 D4).
            if (
              config.repoEnvironment?.setup.length &&
              !config.setupBaked &&
              !repoSetupDone.has(config)
            ) {
              await runRepoSetup(config.repoEnvironment, {
                cwd: config.cwd,
                turn,
                // The agent's own process environment (acp.ts), so steps see
                // PATH, HOME and the session's secrets.
                env: { ...process.env, ...agentEnv } as Record<string, string>,
                write: (chunk) => writer.write(chunk),
                heartbeat: () => bound.progress(),
                abortSignal: turnAbort.signal,
              });
              repoSetupDone.add(config);
            }
            boot?.end("setup");
            provider = await createSessionProvider(config, agentEnv, {
              onUpdate: (update) => {
                bound.update(update);
                for (const chunk of mapper.map(update)) writer.write(chunk);
              },
              abortSignal: turnAbort.signal,
              overlay,
            });
            // Continuity ladder (ADR047 D3, w5/m84): the rung depends on
            // whether session/load actually happened, known only now. The
            // annotation is a durable (non-transient) part so replay shows the
            // same restored-vs-rebuilt hint the live stream carried; the
            // preamble (and a preamble-channel overlay) rides only the ACP
            // prompt, never the stream, so history is never double-rendered.
            // An invoked skill rides the dispatching turn's prompt only
            // (ADR099 D4); a later live turn names its own.
            // The checkout note is the dispatching turn's: a later live
            // turn's agent already has it in context.
            const continuity = resolveContinuity(
              turn === config.turn ? config : { ...config, checkoutNote: "" },
              provider.resume,
              turn === config.turn
                ? withSkillInvocations(prompt, config.skills)
                : prompt,
              provider.overlayChannel === "preamble" ? overlay : "",
            );
            continuityRung = continuity.rung;
            if (continuity.rung !== "none") {
              writer.write({
                type: "data-bex-continuity",
                data: { rung: continuity.rung },
              });
            }
            // Attachments ride the dispatching turn only: later live turns
            // reach a sandbox whose agent already has them in context.
            promptResponse = await sendPrompt(
              continuity.prompt,
              turn === config.turn
                ? await attachmentBlocks(
                    config.attachments,
                    provider.imagePrompts,
                  )
                : [],
            );
            if (config.outputSchema && config.resultUrl) {
              // Exactly one reminder when a required result is still missing,
              // inside the same turn and before the delivery check so that
              // check reads the final tree. bex-api fails the turn
              // STRUCTURED_OUTPUT_MISSING if it is still missing afterwards.
              let final = (await readResultRecord(config.resultRecordPath))
                .final;
              const reminded = config.outputRequired && !final;
              if (reminded) {
                for (const chunk of mapper.flush()) writer.write(chunk);
                promptResponse = await sendPrompt(resultReminder());
                final = (await readResultRecord(config.resultRecordPath)).final;
              }
              output = { final, reminded };
            }
            if (config.deliver) {
              // Delivery check before the provider stops, so the one nudge
              // continues the same ACP session with the agent's full context.
              // A review's first turn owes the review; a later message may
              // only ask about it.
              const check = () =>
                config.reviewPrNumber
                  ? reviewStatus(config, turn === 1)
                  : deliveryStatus(config);
              delivery = await check();
              if (delivery.undelivered.length > 0) {
                for (const chunk of mapper.flush()) writer.write(chunk);
                promptResponse = await sendPrompt(
                  config.reviewPrNumber
                    ? reviewNudge
                    : deliveryNudge(
                        delivery.undelivered,
                        config.branch,
                        config.prTakeover,
                      ),
                );
                delivery = await check();
              }
            }
            for (const chunk of mapper.flush()) writer.write(chunk);
            if (cutShort) throw cutShort;
            writer.write({ type: "finish" });
          } catch (error) {
            turnError = error;
            throw error; // also surfaces an error chunk to attached clients
          }
        },
        onError: (error) => describeError(error),
      });
      for await (const chunk of stream) {
        for (const part of redactor.apply(chunk as Record<string, unknown>)) {
          const published = publish(part as UIMessagePart);
          await turnLog.appendPart(published);
        }
      }
      for (const part of redactor.flush()) {
        await turnLog.appendPart(publish(part as UIMessagePart));
      }
      if (turnError) throw turnError;
    };
    executing = execute();
    await Promise.race([executing, deadline]);
    // A stop that arrives after the agent finished changes nothing.
    stopWatchingInterrupt();
    if (closeHub) hub.close();

    // The agent must be dead before the terminal verdict is written, so
    // same-sandbox code cannot keep changing the facts after they were read.
    await stopProvider();
    if (turnAbort.signal.aborted) throw turnAbort.signal.reason;
    await turnLog.close();

    const status: StatusRecord = {
      state: "succeeded",
      sessionId: provider!.sessionId,
      resume: provider!.resume,
      ...(continuityRung !== "none" ? { continuity: continuityRung } : {}),
      ...(resumedFrom ? { resumedFrom } : {}),
      ...(delivery ? { git: delivery } : {}),
      ...(output ? { output } : {}),
      ...statusBoot(boot),
    };
    await writeStatus(config.statusPath, status);
    return { ...status, usage: promptResponse?.usage ?? {} } as TurnResult;
  } catch (error) {
    if (closeHub) hub.close();
    if (turnAbort.signal.reason instanceof TurnInterrupted) {
      return await settleInterrupted();
    }
    let terminalError = error;
    try {
      await stopProvider();
    } catch (cleanupError) {
      terminalError = cleanupFailure(terminalError, cleanupError);
    }
    try {
      await turnLog.close();
    } catch (logError) {
      if (logError !== error) {
        terminalError = new Error(
          `${describeError(terminalError)}; turn log flush failed: ${describeError(logError)}`,
        );
      }
    }
    // The agent is stopped, so the facts are final: what the failed turn
    // left undelivered in its checkout, which bex-api keeps for the next
    // message when there is any (ADR047 D12, w10/m491).
    const git = await checkoutFacts(config);
    const providerFailure = modelProviderFailure(error);
    if (providerFailure) {
      // The sentence replaces the provider's own text everywhere a user reads
      // the failure; the sandbox's log keeps that text.
      console.error(
        `model provider failure: ${redactor.redactString(describeRawError(error))}`,
      );
    }
    await writeStatus(config.statusPath, {
      state: "failed",
      error: redactor.redactString(describeError(terminalError)),
      ...(error instanceof RepoSetupError ? { code: error.code } : {}),
      ...(error instanceof TurnLimitError
        ? { code: error.code, cause: error.limit }
        : {}),
      ...(providerFailure
        ? { code: providerFailure.code, cause: providerFailure.cause }
        : {}),
      ...(git ? { git } : {}),
      ...statusBoot(boot),
    });
    throw terminalError;
  } finally {
    stopWatchingInterrupt();
    stopWatchingActivity();
    bound.stop();
    options.abortSignal?.removeEventListener("abort", abortFromOutside);
    // Idempotent safety net for errors thrown before the success/catch path
    // could stop the ACP child. Never replace the persisted failure verdict.
    try {
      await stopProvider();
    } catch {
      // The catch path already recorded a bounded failure when one was visible.
    }
  }
}
