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

import { appendTail, killProcessTree } from "./proc.js";
import {
  spawn,
  type ChildProcess,
  type ChildProcessByStdio,
} from "node:child_process";
import { mkdir, readFile, rm } from "node:fs/promises";
import { homedir } from "node:os";
import path from "node:path";
import { setTimeout as sleep } from "node:timers/promises";
import { Readable, Writable } from "node:stream";
import { fileURLToPath } from "node:url";
// The unstable v1 entrypoint: the driver reads prompt `usage` and binds Codex
// through `providers/set`, both outside the stable v1 schema (whose parsers
// would strip them). It still speaks ACP v1 on the wire.
import {
  client,
  methods,
  ndJsonStream,
  PROTOCOL_VERSION,
  type McpServerStdio,
  type NewSessionRequest,
  type ContentBlock,
  type PromptResponse,
  type RequestPermissionRequest,
  type RequestPermissionResponse,
  type SessionUpdate,
} from "@agentclientprotocol/sdk/unstable";
import type { AgentDriverConfig } from "./config.js";
import { describeError, SessionFailureError } from "./errors.js";
import { writeJsonAtomic } from "./fs-util.js";
import { bexServerName } from "./mcp-bex.js";
import { gatewayWaitSeconds } from "./spawn-session.js";

const maximumConnectTimeoutMs = 60_000;
// How long a request rejected by connection close waits for the child's exit
// diagnosis (exit code + stderr tail) before surfacing the bare close.
const exitDiagnosisGraceMs = 1_000;
const openAIBaseURLEnv = "OPENAI_BASE_URL";

// codex-acp 1.4 exposes provider failures through its typed session-failure
// extension when the client opts in. Without this capability it renders a
// failed model exchange as ordinary assistant text and returns end_turn, which
// can turn a blocked/direct provider request into a false-green no-op session.
const typedSessionFailureCapabilities = {
  jetbrains: {
    air: { version: 1, capabilities: ["sessionFailure"] },
  },
};

type ACPChildProcess = ChildProcessByStdio<Writable, Readable, Readable>;

// OverlayChannel is how the bex platform overlay (overlay.ts) reached the
// agent: the ACP systemPrompt append field, Codex developer_instructions via
// CODEX_CONFIG, or (for any other adapter) a first-prompt preamble that the
// turn runner prepends and never publishes to the stream.
export type OverlayChannel =
  | "system-prompt"
  | "developer-instructions"
  | "preamble"
  | "none";

// SessionProvider is the driver's handle on one ACP turn: it owns the agent
// child process + JSON-RPC connection, and exposes exactly the verbs the turn
// runner needs. Replaces the old fake-LanguageModel provider — the driver now
// speaks ACP directly through the official SDK.
export interface SessionProvider {
  sessionId: string;
  resume: "new" | "loaded" | "unsupported" | "load-failed";
  overlayChannel: OverlayChannel;
  // imagePrompts: the agent accepts ACP image blocks (promptCapabilities.image).
  imagePrompts: boolean;
  prompt(text: string, attachments?: ContentBlock[]): Promise<PromptResponse>;
  cancel(): Promise<void>;
  cleanup(): Promise<void>;
}

export interface CreateSessionOptions {
  // onUpdate receives every ACP session/update for mapping into UI-message
  // chunks. It runs on the connection's read path, so it must not throw.
  onUpdate: (update: SessionUpdate) => void;
  // abortSignal, when aborted (turn timeout), SIGKILLs the child even if we are
  // still mid-connect — so a hung `initialize` cannot leak the process.
  abortSignal?: AbortSignal;
  // overlay is the rendered bex platform overlay; empty sends none.
  overlay?: string;
}

// bexMcpServerScript is the compiled `bex` MCP server next to this module
// (dist/mcp-bex.js in the image; the .ts source under the test loader).
export function bexMcpServerScript(): string {
  const here = fileURLToPath(import.meta.url);
  return path.join(path.dirname(here), `mcp-bex${path.extname(here)}`);
}

// Every engine ends an MCP tool call after a time of its own, and an ACP
// mcpServers entry has no field for it (w36/041, read from the pinned
// adapters and measured against them):
//   - codex (300 s), muse (300 s) and deepseek (60 s) read it from their own
//     configuration only, so they get the `bex` server there, with the
//     driver's own bound on a tool call as its timeout (codexConfigEnv,
//     writeMuseSettings, writeDeepSeekPatch), and none over ACP.
//   - claude allows 28 hours, and 30 minutes without progress, which the
//     child wait reports (mcp-bex.ts).
//   - gemini allows 600 s, and nothing the driver passes changes that.
const selfConfiguredProfiles = new Set(["codex", "muse", "deepseek"]);
const acpToolCallSeconds: Record<string, number> = {
  claude: Infinity,
  gemini: 600,
};
// A wait ends this long before whatever would end its tool call.
const waitMarginSeconds = 30;

// childWaitSeconds is the longest one wait_child_sessions call may last: under
// the engine's limit and under the driver's (turn-bound.ts), which fails the
// turn. An engine whose limit is unknown gets one gateway wait.
export function childWaitSeconds(
  config: Partial<Pick<AgentDriverConfig, "profile" | "toolCallTimeoutMs">>,
): number {
  const { profile = "", toolCallTimeoutMs = 0 } = config;
  const engine = selfConfiguredProfiles.has(profile)
    ? Infinity
    : (acpToolCallSeconds[profile] ?? 0);
  return Math.max(
    gatewayWaitSeconds,
    Math.floor(Math.min(engine, toolCallTimeoutMs / 1000)) - waitMarginSeconds,
  );
}

// bexMcpServers registers the `bex` stdio MCP server when the session has at
// least one of its endpoints: open_or_update_draft_pr, reply_on_pull_request,
// mark_pull_request_ready and merge_pull_request for repo sessions (the
// Pod-bound Git proxy path plus /pull-request, /pull-request/comment,
// /pull-request/ready and /pull-request/merge) and share_file when the
// deployment stores attachments (the Pod-bound share URL, ADR095 D6) and
// submit_result when the turn carries an outputSchema (the Pod-bound result
// URL, ADR094 D5) and spawn_session, get_child_session and the coordinator
// tools when the session can still start children (the Pod-bound spawn URL,
// ADR102 D9). The gateway authenticates the source Pod, so no secret is
// passed. A session that reviews a pull request (ADR047 D11) gets
// submit_pull_request_review (/pull-request/review) in place of the four
// pull-request tools, which the platform refuses it.
export function bexMcpServers(config: BexServerConfig): McpServerStdio[] {
  const env: Array<{ name: string; value: string }> = [];
  if (config.deliver && config.repoUrl) {
    const pullRequest = `${config.repoUrl.replace(/\/+$/, "")}/pull-request`;
    if (config.reviewPrNumber) {
      env.push(
        { name: "BEX_PR_REVIEW_ENDPOINT", value: `${pullRequest}/review` },
        {
          name: "BEX_REVIEW_COMMIT",
          value: config.reviewCommit || config.deliveryBaseline?.baseOid || "",
        },
        {
          name: "BEX_REVIEW_RECORD_PATH",
          value: config.reviewRecordPath ?? "",
        },
      );
    } else {
      env.push(
        { name: "BEX_PR_ENDPOINT", value: pullRequest },
        { name: "BEX_PR_RECORD_PATH", value: config.prRecordPath },
        { name: "BEX_PR_COMMENT_ENDPOINT", value: `${pullRequest}/comment` },
        { name: "BEX_PR_READY_ENDPOINT", value: `${pullRequest}/ready` },
        { name: "BEX_PR_MERGE_ENDPOINT", value: `${pullRequest}/merge` },
      );
    }
  }
  if (config.shareUrl) {
    env.push({ name: "BEX_SHARE_ENDPOINT", value: config.shareUrl });
  }
  if (config.resultUrl && config.outputSchema) {
    env.push(
      { name: "BEX_RESULT_ENDPOINT", value: config.resultUrl },
      { name: "BEX_RESULT_SCHEMA", value: config.outputSchema },
      { name: "BEX_RESULT_RECORD_PATH", value: config.resultRecordPath ?? "" },
    );
  }
  if (config.spawnUrl) {
    env.push(
      { name: "BEX_SPAWN_ENDPOINT", value: config.spawnUrl },
      {
        name: "BEX_SPAWN_WAIT_SECONDS",
        value: String(childWaitSeconds(config)),
      },
    );
  }
  if (env.length === 0) return [];
  return [
    {
      name: "bex",
      command: process.execPath,
      args: [bexMcpServerScript()],
      env,
    },
  ];
}

type BexServerConfig = Pick<
  AgentDriverConfig,
  "deliver" | "repoUrl" | "prRecordPath" | "shareUrl"
> &
  Partial<
    Pick<
      AgentDriverConfig,
      | "resultUrl"
      | "outputSchema"
      | "resultRecordPath"
      | "spawnUrl"
      | "profile"
      | "toolCallTimeoutMs"
      | "reviewPrNumber"
      | "reviewCommit"
      | "reviewRecordPath"
      | "deliveryBaseline"
    >
  >;

// engineMcpServer is the same `bex` registration in the shape an engine's own
// configuration takes, or undefined when the session has no tool for it.
function engineMcpServer(config: BexServerConfig) {
  const [server] = bexMcpServers(config);
  if (!server) return undefined;
  const { command, args, env } = server;
  return {
    command,
    args,
    env: Object.fromEntries(env.map(({ name, value }) => [name, value])),
  };
}

// claudeSessionMeta disables Claude Code's built-in commit/PR workflow
// instructions (their "only commit when asked" and `gh pr create` steps
// contradict the overlay) and its commit/PR attribution text (bex appends its
// own footer server-side). Field names verified against claude-agent-acp
// 0.94.0 (`_meta.claudeCode.options` spread into the SDK options) and
// claude-agent-sdk 0.3.303 `Settings.includeGitInstructions` / `attribution`.
function claudeSessionMeta(): Record<string, unknown> {
  return {
    claudeCode: {
      options: {
        settings: {
          includeGitInstructions: false,
          attribution: { commit: "", pr: "" },
        },
        env: { CLAUDE_CODE_DISABLE_GIT_INSTRUCTIONS: "1" },
      },
    },
  };
}

// codexConfigEnv carries the overlay as Codex `developer_instructions`, and the
// `bex` MCP server with its tool timeout. codex-acp 1.4.0 merges the
// CODEX_CONFIG JSON object into the thread config of every thread/start and
// thread/resume; both are Codex ConfigToml keys. A pre-existing CODEX_CONFIG
// object is preserved.
function codexConfigEnv(
  config: AgentDriverConfig,
  overlay: string,
  inherited: string | undefined,
): Record<string, string> {
  let base: Record<string, unknown> = {};
  try {
    base = asRecord(JSON.parse(inherited || "{}"));
  } catch {
    // An unparsable inherited value would break the adapter anyway.
  }
  const bex = engineMcpServer(config);
  return {
    CODEX_CONFIG: JSON.stringify({
      ...base,
      ...(overlay ? { developer_instructions: overlay } : {}),
      mcp_servers: {
        ...asRecord(base.mcp_servers),
        ...(bex && {
          [bexServerName(config.profile)]: {
            ...bex,
            tool_timeout_sec: Math.ceil(config.toolCallTimeoutMs / 1000),
          },
        }),
      },
    }),
  };
}

// overlayRejection names an invalid_params reply to a lifecycle request that
// carried the overlay: the turn fails rather than silently continuing without
// the platform contract.
function overlayRejection(error: unknown, sentOverlay: boolean): unknown {
  if (
    !sentOverlay ||
    !error ||
    typeof error !== "object" ||
    !("code" in error) ||
    error.code !== -32602
  ) {
    return error;
  }
  return new Error(
    `ACP agent rejected the bex platform overlay (systemPrompt invalid_params): ${describeError(error)}`,
  );
}

function typedSessionFailure(value: { _meta?: unknown }): Error | undefined {
  const meta = value._meta;
  if (!meta || typeof meta !== "object" || Array.isArray(meta)) return;
  const jetbrains = (meta as Record<string, unknown>).jetbrains;
  if (!jetbrains || typeof jetbrains !== "object" || Array.isArray(jetbrains))
    return;
  const air = (jetbrains as Record<string, unknown>).air;
  if (!air || typeof air !== "object" || Array.isArray(air)) return;
  const failure = (air as Record<string, unknown>).sessionFailure;
  if (!failure || typeof failure !== "object" || Array.isArray(failure)) return;
  const record = failure as Record<string, unknown>;
  if (record.severity !== "error") return;
  const category =
    typeof record.category === "string" ? ` (${record.category})` : "";
  const title =
    typeof record.title === "string" && record.title.trim()
      ? record.title.trim()
      : "provider exchange failed";
  const details =
    typeof record.details === "string" && record.details.trim()
      ? `: ${record.details.trim().slice(0, 2_048)}`
      : "";
  return new SessionFailureError(
    `ACP session failed${category}: ${title}${details}`,
  );
}

function withTimeout<T>(
  promise: Promise<T>,
  ms: number,
  message: string,
): Promise<T> {
  let timer: NodeJS.Timeout | undefined;
  const timeout = new Promise<never>((_, reject) => {
    timer = setTimeout(() => reject(new Error(message)), ms);
    timer.unref();
  });
  return Promise.race([promise, timeout]).finally(() => clearTimeout(timer));
}

// autoApprove selects a permission option for a headless run. The sandbox is the
// security boundary (ADR047 D5 egress + fs confinement), so the driver grants
// the requested action rather than blocking a fire-and-forget turn on a prompt.
function autoApprove(
  request: RequestPermissionRequest,
): RequestPermissionResponse {
  const option =
    request.options.find((candidate) => candidate.kind === "allow_always") ??
    request.options.find((candidate) => candidate.kind === "allow_once") ??
    request.options.find((candidate) => candidate.kind.startsWith("allow")) ??
    request.options[0];
  if (!option) return { outcome: { outcome: "cancelled" } };
  return { outcome: { outcome: "selected", optionId: option.optionId } };
}

class SessionStateUnavailable extends Error {}

// canRebuildSession is true only for an adapter's own answer that it no longer
// has this conversation, whose file is gone or unreadable. Each answer is
// matched whole, with the session id where the adapter names it. Any other
// failure, such as a sign-in, routing, quota or provider error, fails the turn:
// a rebuilt session would run paid work again under a fault it did not fix.
// lost-session.test.ts holds these to the pinned adapters (w36/048). DeepSeek
// Harness has no session/load.
export function canRebuildSession(error: unknown, sessionId: string): boolean {
  const { code, message, data } = asRecord(error);
  const { uri, details } = asRecord(data);
  switch (code) {
    case -32002: // Claude Code: the missing resource is the session itself.
      return uri === sessionId;
    case -32602: // Muse Code, whose missing provider credentials have it too.
      return (
        message ===
        `Invalid params: session ${sessionId} not found in the muse session store`
      );
    case -32603: // Codex and Gemini CLI, whose other failures have it too.
      return typeof details === "string" && saysSessionLost(details, sessionId);
    default:
      return false;
  }
}

function saysSessionLost(details: string, sessionId: string): boolean {
  const codexFile = `-${sessionId}.jsonl`;
  return (
    details === `no rollout found for thread id ${sessionId}` ||
    (details.startsWith("failed to resolve rollout path `") &&
      details.endsWith(`${codexFile}\`: file does not exist`)) ||
    (details.startsWith("failed to read thread: ") &&
      details.endsWith(`${codexFile} is empty`)) ||
    details === "No previous sessions found for this project." ||
    details.startsWith(
      `Invalid session identifier "${sessionId}".\n  Searched for sessions in `,
    )
  );
}

export async function createSessionProvider(
  config: AgentDriverConfig,
  agentEnv: Record<string, string>,
  options: CreateSessionOptions,
): Promise<SessionProvider> {
  try {
    return await createSessionAttempt(config, agentEnv, options);
  } catch (error) {
    if (!(error instanceof SessionStateUnavailable)) throw error;
    options.abortSignal?.throwIfAborted();
    console.warn(
      `ACP session/load unavailable; rebuilding continuity in a fresh process: ${error.message}`,
    );
    // The failed attempt has reaped its process. No recursion: a failure of
    // initialization, routing, or session/new in the replacement stays fatal.
    const provider = await createSessionAttempt(
      { ...config, existingSessionId: "" },
      agentEnv,
      options,
    );
    provider.resume = "load-failed";
    return provider;
  }
}

// The withdrawn approval mode (.pm/DO_NOT_DO.md #APPROVAL-MODE) once
// wrote codex exec-policy prompt rules here, and a session's .codex directory
// persists across turns: remove any such file before codex starts, so a
// session created while it existed never keeps pausing for a person.
export const staleCodexRulesFile = "bex-approval.rules";

export async function removeStaleCodexRules(
  env: Record<string, string | undefined>,
): Promise<void> {
  const home = env.CODEX_HOME || path.join(env.HOME || homedir(), ".codex");
  await rm(path.join(home, "rules", staleCodexRulesFile), { force: true });
}

function asRecord(value: unknown): Record<string, unknown> {
  return value && typeof value === "object" && !Array.isArray(value)
    ? (value as Record<string, unknown>)
    : {};
}

// writeMuseSettings writes Muse Code's user settings, which the adapter
// merges into every session host's settings: the profile's model (ADR108 D4)
// and Muse's Workflow tool turned off (ADR108 D8). A Muse workflow only runs
// in the background and reports by waking the agent after its turn has ended,
// which the pinned adapter never carries to an ACP client, so the turn the
// driver waits on would end with the work undone. The `bex` MCP server is
// written there too, required to start as the adapter makes a server it gets
// over ACP, with its tool timeout. Other keys a previous turn left there are
// kept; an unreadable file is replaced.
export async function writeMuseSettings(
  env: Record<string, string | undefined>,
  config: Pick<AgentDriverConfig, "model" | "toolCallTimeoutMs"> &
    BexServerConfig,
): Promise<void> {
  const { model } = config;
  const configHome =
    env.XDG_CONFIG_HOME || path.join(env.HOME || homedir(), ".config");
  const file = path.join(configHome, "muse", "settings.json");
  let settings: Record<string, unknown> = {};
  try {
    settings = asRecord(JSON.parse(await readFile(file, "utf8")));
  } catch {
    // Absent or unreadable: start from an empty document.
  }
  const bex = engineMcpServer(config);
  await writeJsonAtomic(file, {
    ...settings,
    schema_version: 1,
    ...(model ? { model } : {}),
    run: { ...asRecord(settings.run), workflow_trigger_mode: "off" },
    mcpServers: {
      ...asRecord(settings.mcpServers),
      // Without a tool this turn, an earlier turn's entry goes.
      bex: bex && {
        type: "stdio",
        ...bex,
        mode: "required",
        tool_timeout_sec: Math.ceil(config.toolCallTimeoutMs / 1000),
      },
    },
  });
}

// writeDeepSeekPatch pins DeepSeek Harness (ADR114 D3) to model on pi-ai's
// OpenRouter route at the gateway model proxy (baseUrl), reading the
// placeholder from credentialEnv, through a `--patch` overlay dsh applies
// after its profile layer. It also turns off the web tools (search needs
// DeepSeek's own API) and DeepSeek's session-log upload. It is rewritten on
// every start, since the proxy URL is the sandbox's. It returns the overlay
// and an empty launch directory: dsh loads its launch directory's .env, and a
// repository's .env must neither change the agent's environment nor stop it.
// The directory is emptied on every start, since ~/.dsh outlives a turn and
// the agent could write a .env into it.
export async function writeDeepSeekPatch(
  env: Record<string, string | undefined>,
  config: Pick<
    AgentDriverConfig,
    "model" | "modelBaseUrl" | "credentialEnvName" | "cwd" | "toolCallTimeoutMs"
  > &
    BexServerConfig,
): Promise<{ patch: string; cwd: string }> {
  const { model, modelBaseUrl: baseUrl, credentialEnvName } = config;
  const home = env.DSH_HOME || path.join(env.HOME || homedir(), ".dsh");
  const patch = path.join(home, "bex-acp.patch.yml");
  const cwd = path.join(home, "bex-launch");
  await rm(cwd, { recursive: true, force: true });
  await mkdir(cwd, { recursive: true });
  const bex = engineMcpServer(config);
  // JSON is YAML: dsh reads the overlay with its YAML loader.
  await writeJsonAtomic(patch, [
    {
      id: "llm-pi-ai",
      config: {
        providers: {
          openrouter: {
            apiKeyEnv: credentialEnvName,
            baseURL: baseUrl,
            api: "openai-completions",
            reasoning: "high",
            models: [{ id: model }],
          },
        },
      },
    },
    { id: "acp", config: { provider: "openrouter", model } },
    ...(bex
      ? [
          {
            insert: [
              {
                id: "mcp-bex",
                name: "@deepseek-ai/dsh-mcp-client",
                config: {
                  transport: "stdio",
                  serverName: "bex",
                  ...bex,
                  cwd: config.cwd,
                  failOnStartupError: true,
                  toolCallTimeoutMs: config.toolCallTimeoutMs,
                },
              },
            ],
          },
        ]
      : []),
    { id: "tool-web", disabled: true },
    { id: "session-log-deepseek", config: { enabled: false } },
  ]);
  return { patch, cwd };
}

// adapterLaunch writes the settings the profile's adapter reads its model
// from (ADR108 D4 and D8, ADR114 D3) and returns how to start the adapter:
// under the profile's own Node runtime when it names one (ADR114 D2).
async function adapterLaunch(
  config: AgentDriverConfig,
  env: Record<string, string | undefined>,
): Promise<{ command: string; args: string[]; cwd: string }> {
  const args = [...config.args];
  let cwd = config.cwd;
  if (config.model && config.profile === "deepseek") {
    const launch = await writeDeepSeekPatch(env, config);
    args.push("--patch", launch.patch);
    cwd = launch.cwd;
  } else if (config.profile === "muse") {
    await writeMuseSettings(env, config);
  }
  return config.nodeRuntime
    ? { command: config.nodeRuntime, args: [config.command, ...args], cwd }
    : { command: config.command, args, cwd };
}

async function createSessionAttempt(
  config: AgentDriverConfig,
  agentEnv: Record<string, string>,
  options: CreateSessionOptions,
): Promise<SessionProvider> {
  options.abortSignal?.throwIfAborted();
  const overlay = options.overlay ?? "";
  // Codex has no ACP systemPrompt capability in the pinned adapter; its
  // channel is decided before spawn because CODEX_CONFIG is read at startup.
  const codexOverlay = overlay !== "" && config.profile === "codex";
  const childEnv = { ...process.env, ...agentEnv };
  if (config.profile === "codex") await removeStaleCodexRules(childEnv);
  const launch = await adapterLaunch(config, childEnv);
  const spawnEnv =
    config.profile === "codex"
      ? {
          ...childEnv,
          ...codexConfigEnv(config, overlay, childEnv.CODEX_CONFIG),
        }
      : childEnv;
  const child: ACPChildProcess = spawn(launch.command, launch.args, {
    cwd: launch.cwd,
    env: spawnEnv,
    stdio: ["pipe", "pipe", "pipe"],
    // ACP adapters may launch their provider CLI as a child. A distinct Unix
    // process group lets cleanup terminate the whole tree so descendants cannot
    // retain the model placeholder or keep stdio open after the adapter dies.
    detached: process.platform !== "win32",
  });
  const maxStderrBytes = 64 << 10;
  let stderr: Buffer = Buffer.alloc(0);
  child.stderr.on("data", (chunk: Buffer) => {
    stderr = appendTail(stderr, chunk, maxStderrBytes);
  });

  // Install one terminal signal before constructing the protocol stream and
  // race every ACP operation against it. The SDK's write path can log an EPIPE
  // without rejecting the pending JSON-RPC request; the old lifecycle promise
  // did not watch stdio, and only prompt raced child exit. Either case could
  // leave status at `running` until the four-hour turn deadline.
  let terminalSettled = false;
  let rejectTerminal!: (error: Error) => void;
  const terminal = new Promise<never>((_, reject) => {
    rejectTerminal = reject;
  });
  terminal.catch(() => {}); // cleanup also closes stdio after a successful turn

  const failTerminal = (error: Error) => {
    if (terminalSettled) return;
    terminalSettled = true;
    rejectTerminal(error);
  };
  const exitError = (code: number | null, signal: NodeJS.Signals | null) => {
    const detail = stderr.toString().trim();
    return new Error(
      `ACP agent exited (code=${code}, signal=${signal})${detail ? `: ${detail}` : ""}`,
    );
  };
  const onExit = (code: number | null, signal: NodeJS.Signals | null) =>
    failTerminal(exitError(code, signal));
  const onStreamError = (stream: "stdin" | "stdout", error: Error) => {
    const failure = new Error(`ACP agent ${stream} failed: ${error.message}`);
    failTerminal(failure);
    return failure;
  };

  child.once("exit", onExit);
  child.once("error", failTerminal);
  child.stdin.once("error", (error) => onStreamError("stdin", error));
  child.stdout.once("error", (error) => onStreamError("stdout", error));
  // Cover an exit observed between spawn() and listener installation.
  if (child.exitCode !== null || child.signalCode !== null) {
    onExit(child.exitCode, child.signalCode);
  }

  const stopped = new Promise<void>((resolve) => {
    if (child.exitCode !== null || child.signalCode !== null) resolve();
    else child.once("close", () => resolve());
  });
  const killTree = () => killProcessTree(child as ChildProcess);
  let cleanupPromise: Promise<void> | undefined;
  const cleanup = () => {
    cleanupPromise ??= (async () => {
      options.abortSignal?.removeEventListener("abort", onAbort);
      killTree();
      await stopped;
    })();
    return cleanupPromise;
  };
  const onAbort = () => {
    const reason = options.abortSignal?.reason;
    failTerminal(
      reason instanceof Error ? reason : new Error("ACP session aborted"),
    );
    void cleanup();
  };
  // Guarantee the child dies on turn timeout even if we never returned from
  // connect below (a hung initialize).
  options.abortSignal?.addEventListener("abort", onAbort, { once: true });
  if (options.abortSignal?.aborted) onAbort();

  const app = client({ name: "bex-agent-driver" })
    .onNotification(methods.client.session.update, ({ params }) => {
      // Native load replays the old conversation to ACP clients. bex already
      // owns that history; mapping it here would charge it to the new turn.
      if (loadingSession) return;
      if (promptInFlight) {
        promptFailure ??= typedSessionFailure(params.update);
      }
      options.onUpdate(params.update);
    })
    .onRequest(methods.client.session.requestPermission, ({ params }) =>
      autoApprove(params),
    );

  // Writable.toWeb logs some pipe-write failures without propagating them to
  // the ChildProcess stream's `error` event. Own each write callback so an
  // EPIPE rejects the shared terminal signal even when the ACP SDK leaves its
  // JSON-RPC request pending.
  const protocolInput = new WritableStream<Uint8Array>({
    write(chunk) {
      return new Promise<void>((resolve, reject) => {
        try {
          child.stdin.write(chunk, (error) => {
            if (error) {
              reject(onStreamError("stdin", error));
              return;
            }
            resolve();
          });
        } catch (error) {
          reject(
            onStreamError(
              "stdin",
              error instanceof Error ? error : new Error(String(error)),
            ),
          );
        }
      });
    },
    close() {
      child.stdin.end();
    },
    abort(reason) {
      child.stdin.destroy(reason instanceof Error ? reason : undefined);
    },
  });
  const stream = ndJsonStream(
    protocolInput,
    Readable.toWeb(child.stdout) as ReadableStream<Uint8Array>,
  );
  const connection = app.connect(stream);
  const agent = connection.agent;
  // SDK 2.x rejects in-flight requests ("ACP connection closed") the moment the
  // agent's stdout ends, usually just before the child's `exit` event carries
  // the actual cause. Prefer that diagnosis when it arrives promptly: if
  // `terminal` rejects within the grace window, its error replaces the SDK's.
  const raceTerminal = <T>(operation: Promise<T>): Promise<T> =>
    Promise.race([operation, terminal]).catch(async (error: unknown) => {
      if (!connection.signal.aborted) throw error;
      await Promise.race([
        terminal,
        sleep(exitDiagnosisGraceMs, undefined, { ref: false }),
      ]);
      throw error;
    });
  let loadingSession = false;
  let promptInFlight = false;
  let promptFailure: Error | undefined;

  const connectTimeoutMs = Math.min(
    config.turnTimeoutMs,
    maximumConnectTimeoutMs,
  );
  const setupCall = <T>(
    operation: Promise<T>,
    phase:
      | "connect"
      | "provider routing"
      | "session load"
      | "session create"
      | "session config",
  ) =>
    withTimeout(
      raceTerminal(operation),
      connectTimeoutMs,
      `ACP ${phase} timed out after ${connectTimeoutMs}ms`,
    );
  try {
    const initialize = await setupCall(
      agent.request(methods.agent.initialize, {
        protocolVersion: PROTOCOL_VERSION,
        clientCapabilities: {
          fs: { readTextFile: false, writeTextFile: false },
          terminal: false,
          _meta: typedSessionFailureCapabilities,
        },
        clientInfo: { name: "bex-agent-driver", version: "0.1.0" },
      }),
      "connect",
    );

    // OPENAI_BASE_URL is not sufficient for codex-acp: its app-server can keep
    // the built-in OpenAI provider and fall back to api.openai.com. Bind the
    // pinned adapter's OpenAI slot explicitly before the session is created.
    // The Authorization value is only the session-bound proxy placeholder; the
    // gateway replaces it with the real BYO credential on its upstream hop.
    if (
      config.modelBaseUrl &&
      config.modelBaseUrlEnvName === openAIBaseURLEnv
    ) {
      const placeholder = agentEnv[config.credentialEnvName];
      if (!placeholder) {
        throw new Error("Codex model proxy routing requires a placeholder");
      }
      await setupCall(
        agent.request(methods.agent.providers.set, {
          providerId: "openai",
          apiType: "openai",
          baseUrl: config.modelBaseUrl,
          headers: { Authorization: `Bearer ${placeholder}` },
        }),
        "provider routing",
      );
    }

    // Overlay channel: the ACP systemPrompt append field when advertised
    // (claude-agent-acp >= 0.92), re-sent on every lifecycle call per the RFD;
    // Codex developer_instructions (decided at spawn); otherwise a first-prompt
    // preamble the turn runner adds.
    let overlayChannel: OverlayChannel = "none";
    if (overlay) {
      if (codexOverlay) overlayChannel = "developer-instructions";
      else if (initialize.agentCapabilities?.sessionCapabilities?.systemPrompt)
        overlayChannel = "system-prompt";
      else overlayChannel = "preamble";
    }
    const sentOverlay = overlayChannel === "system-prompt";
    const lifecycleParams: NewSessionRequest = {
      cwd: config.cwd,
      mcpServers: selfConfiguredProfiles.has(config.profile)
        ? []
        : bexMcpServers(config),
      ...(sentOverlay
        ? {
            systemPrompt: {
              mode: "append",
              content: [{ type: "text", text: overlay }],
            },
          }
        : {}),
      ...(config.profile === "claude" ? { _meta: claudeSessionMeta() } : {}),
    };

    let sessionId: string;
    let resume: SessionProvider["resume"] = "new";
    const loadSupported = initialize.agentCapabilities?.loadSession === true;
    if (config.existingSessionId && loadSupported) {
      loadingSession = true;
      try {
        await setupCall(
          agent.request(methods.agent.session.load, {
            sessionId: config.existingSessionId,
            ...lifecycleParams,
          }),
          "session load",
        );
      } catch (error) {
        options.abortSignal?.throwIfAborted();
        const rejected = overlayRejection(error, sentOverlay);
        if (rejected !== error) throw rejected;
        if (!canRebuildSession(error, config.existingSessionId)) throw error;
        throw new SessionStateUnavailable(describeError(error));
      }
      loadingSession = false;
      sessionId = config.existingSessionId;
      resume = "loaded";
    } else {
      if (config.existingSessionId) resume = "unsupported";
      const created = await setupCall(
        agent.request(methods.agent.session.new, lifecycleParams),
        "session create",
      ).catch((error: unknown): never => {
        throw overlayRejection(error, sentOverlay);
      });
      sessionId = created.sessionId;
    }
    // The profile's session config (ADR108 D3: Muse's own sandbox off and its
    // approvals settled natively) applies to a created and a loaded session
    // alike; a refused option fails setup instead of running under the
    // adapter's defaults.
    for (const [configId, value] of Object.entries(config.sessionConfig)) {
      await setupCall(
        agent.request(methods.agent.session.setConfigOption, {
          sessionId,
          configId,
          value,
        }),
        "session config",
      );
    }

    return {
      sessionId,
      resume,
      overlayChannel,
      imagePrompts:
        initialize.agentCapabilities?.promptCapabilities?.image === true,
      async prompt(text: string, attachments: ContentBlock[] = []) {
        promptFailure = undefined;
        promptInFlight = true;
        try {
          const response = await raceTerminal(
            agent.request(methods.agent.session.prompt, {
              sessionId,
              prompt: [{ type: "text", text }, ...attachments],
            }),
          );
          const failure = promptFailure ?? typedSessionFailure(response);
          if (failure) throw failure;
          return response;
        } finally {
          promptInFlight = false;
        }
      },
      cancel() {
        return agent
          .notify(methods.agent.session.cancel, { sessionId })
          .catch(() => {});
      },
      cleanup,
    };
  } catch (error) {
    await cleanup();
    throw error;
  }
}
