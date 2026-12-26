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

import {
  parseAttachmentManifest,
  type AttachmentManifest,
} from "./attachments.js";
import path from "node:path";
import { describeError } from "./errors.js";
import { loadAgentProfiles, lookupAgentProfile } from "./profiles.js";
import { isDeepStrictEqual } from "node:util";
import { secretValuesFromEnv } from "./redact.js";
import { parseRepoEnvironment, type RepoEnvironment } from "./repo-setup.js";
import { parseSkillManifest, type SkillManifest } from "./skills.js";
import {
  imagePythonPaths,
  type PythonOutcome,
  type PythonPaths,
} from "./python-select.js";

export interface AgentDriverConfig {
  // Files the user attached to the session (ADR095): what setup waits for and
  // the turn presents to the agent. Undefined when none.
  attachments?: AttachmentManifest;
  // The workspace's skills (ADR099): what setup waits for, links into the
  // engines' skills folders and lists in the overlay. Undefined when none.
  skills?: SkillManifest;
  // The session repository's environment (ADR109): setup steps run before
  // the first turn in this sandbox, checks named in the overlay.
  repoEnvironment?: RepoEnvironment;
  // BEX_REPO_PREBUILT: the snapshot build this sandbox booted from (ADR111
  // D4), "" for the plain agent image.
  prebuilt: string;
  // ensureRepo's verdict that the image's checkout was there, so its setup
  // steps already ran and are not rerun.
  setupBaked?: boolean;
  // Where the session's Python is selected (w4/m544); undefined selects none
  // (a test's driver outside the agent image).
  pythonPaths?: PythonPaths;
  // The session's Python, selected after checkout; the first turn in this
  // sandbox shows it as a setup step, or fails setup with its refusal.
  python?: PythonOutcome;
  // Whether the sandbox can run Docker (w9-routine/m1116); the overlay says so.
  docker?: boolean;
  command: string;
  args: string[];
  // Release-profile id (agent-profiles.json): selects the overlay channel for
  // adapters without the ACP systemPrompt capability (Codex reads
  // developer_instructions from CODEX_CONFIG).
  profile: string;
  // The profile's release-locked model, "" when it keeps its adapter default
  // (ADR108 D4).
  model: string;
  // ACP session config options set after session/new and session/load
  // (ADR108 D3).
  sessionConfig: Record<string, string>;
  // The Node.js binary that runs command, "" for the adapter's own shebang
  // (ADR114 D2).
  nodeRuntime: string;
  cwd: string;
  prompt: string;
  // Repo session (ADR090): the bound bex-agent/* branch the agent pushes, the
  // Pod-bound Git proxy URL the setup phase clones, the PR base branch, and the
  // repo-session toggle (setup clone + post-turn delivery check + PR tool).
  // The driver itself never commits or pushes.
  branch: string;
  repoUrl: string;
  baseBranch: string;
  // owner/name of the bound repository (display only, for the overlay).
  repository: string;
  // Whether the session's gh binding chain lets it use gh (w10/m524,
  // w10/m561): BEX_AGENT_GITHUB_CLI=0 turns it off, and absent means on.
  githubCli: boolean;
  // Which binding turned gh off (BEX_AGENT_GITHUB_CLI_LEVEL), for the
  // overlay; an absent or unknown level reads as the workspace's.
  githubCliLevel: GitHubCliLevel;
  // Captured from the control-plane Git proxy during setup, before any tenant
  // agent process runs. The delivery check compares the remote head to baseOid.
  deliveryBaseline?: {
    baseBranch: string;
    baseOid: string;
    remoteBranchOid: string;
  };
  deliver: boolean;
  gitName: string;
  gitEmail: string;
  existingSessionId: string;
  persistSession: boolean;
  // Continuity priming material for a fresh agent generation (ADR047 D3
  // ladder, w5/m84). bex-api injects at most one: contextJson is the prior
  // conversation extract (rung 2), originalTask the session task to re-deliver
  // when the agent never ran before (rung 3). Both are ignored when ACP
  // session/load succeeds (rung 1).
  contextJson: string;
  originalTask: string;
  // Where this turn's checkout comes from when the turn before it left work
  // undelivered (ADR047 D12, w10/m491): restored from that turn's kept disk,
  // or a fresh clone that lost it. A sentence from bex-api, put before the
  // dispatching turn's prompt whatever the rung; "" when there is none.
  checkoutNote?: string;
  listenHost: string;
  listenPort: number;
  sessionLogPath: string;
  statusPath: string;
  // Driver-owned file (outside the repo) where the bex MCP server records the
  // last successful open_or_update_draft_pr result.
  prRecordPath: string;
  // The session's Pod-bound share URL (ADR095 D6) the bex MCP server's
  // share_file posts to; empty when the deployment has no attachments store.
  shareUrl: string;
  // The session's Pod-bound spawn URL (ADR102 D9) the bex MCP server's
  // spawn_session, get_child_session and the coordinator tools
  // (wait/message/cancel_child_session) call; empty when the session cannot
  // spawn (depth limit, older bex-api). It carries no credential.
  spawnUrl: string;
  // Structured output (ADR094 D5): the session's Pod-bound result URL, the
  // turn's JSON Schema text and whether the turn must end with a final result.
  // Empty when the turn is free-form (no submit_result tool, no reminder).
  resultUrl: string;
  outputSchema: string;
  outputRequired: boolean;
  // Driver-owned file where the bex MCP server records whether a final result
  // was accepted, which drives the one reminder.
  resultRecordPath: string;
  // The PR earlier turns of this session opened (empty on turn 1), so a
  // re-dispatched sandbox updates it rather than describing only its own turn.
  existingPrUrl: string;
  existingPrNumber: number | null;
  // Its state as bex-api last read it from GitHub (BEX_AGENT_PR_STATE,
  // w10/052): once it is merged or closed, the PR tool opens a new pull
  // request for new pushes instead of updating it.
  existingPrState: PullRequestState;
  // The session took over that pull request from the person who opened it:
  // its branch started from the pull request's branch (BEX_AGENT_BASE_BRANCH),
  // which the PR tool fast-forwards to the pushed session branch.
  prTakeover: boolean;
  // The pull request a `/bex review` comment started the session to review
  // (ADR047 D11), null for every other session. Its branch started from the
  // pull request's branch, and it may change nothing on GitHub but the one
  // review a turn its bex MCP tool posts; the platform refuses the rest.
  reviewPrNumber: number | null;
  // Set when that pull request comes from a fork: the one commit under review.
  // It is a stranger's code, so the checkout stays on the branch the pull
  // request merges into (BEX_AGENT_BASE_BRANCH), whose instructions, settings
  // and hooks are the repository's own, and the commit is only fetched.
  reviewCommit: string;
  // Driver-owned file where the bex MCP server records the posted review.
  reviewRecordPath: string;
  exitAfterTurn: boolean;
  // The sandbox is one bex-api started for a person's editor (ADR054 D8): it
  // checks out the workspace, reports "ready" and runs no turn.
  editor: boolean;
  // The turn's hard wall-clock ceiling, at most the sandbox's 24h lifetime.
  turnTimeoutMs: number;
  // How long the turn may make no progress, and how long one tool call may
  // pause that clock; both at most the ceiling. See turn-bound.ts.
  turnIdleTimeoutMs: number;
  toolCallTimeoutMs: number;
  credentialEnvName: string;
  // Only the session-bound model-proxy placeholder (ADR062); never a real key.
  modelCredential: string;
  sessionID: string;
  /** Control-plane turn number stamped into every durable log record. */
  turn: number;
  grantPublicKey: string;
  agentEnv: Record<string, string>;
  // ADR062 model proxy (mandatory): the provider base URL points at the
  // gateway (per-agent env name + composed URL), and the credential env holds
  // only the placeholder the gateway swaps for the real key upstream.
  modelBaseUrl: string;
  modelBaseUrlEnvName: string;
  // The workspace's agent network tier (BEX_AGENT_NETWORK_TIER: registries,
  // custom or full), only for the overlay's wording. "" when absent or
  // unknown (an older bex-api); the network itself is enforced outside.
  networkTier: string;
  // Session secrets (ADR098): name → value of each env var bex-api named in
  // BEX_AGENT_SECRET_NAMES. Used only to scrub published parts; the agent
  // reads the values from its own inherited env.
  secretValues: Map<string, string>;
}

// modelProxyPlaceholder mirrors agentsession.ModelKeyPlaceholder (Go). The
// placeholder is useless off-pod: the proxy authenticates the source Pod.
export function modelProxyPlaceholder(sessionID: string): string {
  return `bex-model-proxy-placeholder-${sessionID}`;
}

// outputContract reads the turn's structured-output env. The schema is checked
// here so a malformed one fails the turn at start rather than at the first
// submit_result; a turn without a schema or a result URL gets neither field
// (the agent cannot submit without the URL, so the tool is not offered).
function outputContract(env: NodeJS.ProcessEnv): {
  resultUrl: string;
  outputSchema: string;
  outputRequired: boolean;
} {
  const schema = env.BEX_AGENT_OUTPUT_SCHEMA || "";
  const url = env.BEX_AGENT_RESULT_URL || "";
  if (!schema || !url) {
    return { resultUrl: "", outputSchema: "", outputRequired: false };
  }
  if (Buffer.byteLength(schema, "utf8") > 64 * 1024) {
    throw new Error("BEX_AGENT_OUTPUT_SCHEMA exceeds 64 KiB");
  }
  let parsed: unknown;
  try {
    parsed = JSON.parse(schema);
  } catch (error) {
    throw new Error(
      `BEX_AGENT_OUTPUT_SCHEMA must be a JSON object: ${describeError(error)}`,
    );
  }
  if (!parsed || typeof parsed !== "object" || Array.isArray(parsed)) {
    throw new Error("BEX_AGENT_OUTPUT_SCHEMA must be a JSON object");
  }
  return {
    resultUrl: url,
    outputSchema: schema,
    outputRequired: env.BEX_AGENT_OUTPUT_REQUIRED !== "0",
  };
}

const envNamePattern = /^[A-Z_][A-Z0-9_]*$/;

function jsonArray(value: string | undefined, name: string): string[] {
  if (!value) return [];
  let parsed: unknown;
  try {
    parsed = JSON.parse(value);
  } catch (error) {
    throw new Error(`${name} must be a JSON array: ${describeError(error)}`);
  }
  if (
    !Array.isArray(parsed) ||
    parsed.some((item) => typeof item !== "string")
  ) {
    throw new Error(`${name} must be a JSON array of strings`);
  }
  return parsed;
}

function jsonObject(
  value: string | undefined,
  name: string,
): Record<string, string> {
  if (!value) return {};
  let parsed: unknown;
  try {
    parsed = JSON.parse(value);
  } catch (error) {
    throw new Error(`${name} must be a JSON object: ${describeError(error)}`);
  }
  if (
    parsed === null ||
    Array.isArray(parsed) ||
    typeof parsed !== "object" ||
    Object.values(parsed).some((item) => typeof item !== "string")
  ) {
    throw new Error(`${name} must be a JSON object with string values`);
  }
  return parsed as Record<string, string>;
}

function positivePort(value: string | undefined): number {
  const port = Number(value || 8787);
  if (!Number.isInteger(port) || port < 1 || port > 65535) {
    throw new Error("BEX_AGENT_LISTEN_PORT must be an integer from 1 to 65535");
  }
  return port;
}

// bex-api always injects the turn bounds. These fallbacks are the safety net
// for a directly-launched driver: 30m for the ceiling and the idle bound, 2h
// for one tool call, each capped at the ceiling.
const defaultTurnBoundMs = 30 * 60 * 1000;
const defaultToolCallMs = 2 * 60 * 60 * 1000;

// maxTurnTimeoutMs caps the ceiling at the agent sandbox's lifetime, a copy of
// sandbox.DefaultLifetime (lego/backend/internal/sandbox/lifetime.go): a turn
// bounded past it would be cut by its sandbox's end first. It also keeps every
// bound far below setTimeout's 2^31-1 ms limit.
export const maxTurnTimeoutMs = 24 * 60 * 60 * 1000;

function positiveMilliseconds(
  value: string | undefined,
  name: string,
  fallback = defaultTurnBoundMs,
): number {
  const milliseconds = Number(value || fallback);
  if (!Number.isInteger(milliseconds) || milliseconds < 1) {
    throw new Error(`${name} must be a positive integer`);
  }
  return milliseconds;
}

// turnBounds reads the ceiling and the two bounds under it.
function turnBounds(env: NodeJS.ProcessEnv): {
  turnTimeoutMs: number;
  turnIdleTimeoutMs: number;
  toolCallTimeoutMs: number;
} {
  const turnTimeoutMs = Math.min(
    positiveMilliseconds(
      env.BEX_AGENT_TURN_TIMEOUT_MS,
      "BEX_AGENT_TURN_TIMEOUT_MS",
    ),
    maxTurnTimeoutMs,
  );
  return {
    turnTimeoutMs,
    turnIdleTimeoutMs: Math.min(
      positiveMilliseconds(
        env.BEX_AGENT_TURN_IDLE_TIMEOUT_MS,
        "BEX_AGENT_TURN_IDLE_TIMEOUT_MS",
      ),
      turnTimeoutMs,
    ),
    toolCallTimeoutMs: Math.min(
      positiveMilliseconds(
        env.BEX_AGENT_TOOL_CALL_TIMEOUT_MS,
        "BEX_AGENT_TOOL_CALL_TIMEOUT_MS",
        defaultToolCallMs,
      ),
      turnTimeoutMs,
    ),
  };
}

function optionalNonNegativeInt(
  value: string | undefined,
  name: string,
): number {
  if (!value) return 0;
  const n = Number(value);
  if (!Number.isInteger(n) || n < 0) {
    throw new Error(`${name} must be a non-negative integer`);
  }
  return n;
}

const networkTiers = new Set(["registries", "custom", "full"]);

// GitHubCliLevel is the binding that turned a session's gh off (w10/m561):
// the workspace's GitHub CLI setting, its automations default, the
// automation that started the session, or the session itself.
const githubCliLevels = [
  "workspace",
  "automations-default",
  "automation",
  "session",
] as const;
export type GitHubCliLevel = (typeof githubCliLevels)[number];

// githubCliLevel reads BEX_AGENT_GITHUB_CLI_LEVEL: an absent or unknown
// value is the workspace's, the words an older bex-api's off always meant.
export function githubCliLevel(value: string | undefined): GitHubCliLevel {
  return githubCliLevels.find((level) => level === value) ?? "workspace";
}

// PullRequestState is a recorded pull request's state, Devin's pr_state
// (w10/052).
const pullRequestStates = ["open", "merged", "closed"] as const;
export type PullRequestState = (typeof pullRequestStates)[number];

// pullRequestState reads BEX_AGENT_PR_STATE: an absent, unread or unknown
// state is open, which an older bex-api's recorded pull request always meant.
export function pullRequestState(value: string | undefined): PullRequestState {
  return pullRequestStates.find((state) => state === value) ?? "open";
}

function networkTier(value: string | undefined): string {
  return value && networkTiers.has(value) ? value : "";
}

// model proxy routing is release-locked in agent-profiles.json (w5/m77).

// BEX_AGENT_MODE selects what the driver runs: a session's agent turns (the
// default), or a snapshot build of the repository's setup steps (ADR111 D1).
export type DriverMode = "session" | "build";

export function driverMode(env: NodeJS.ProcessEnv = process.env): DriverMode {
  const mode = env.BEX_AGENT_MODE || "session";
  if (mode !== "session" && mode !== "build") {
    throw new Error("BEX_AGENT_MODE must be session or build");
  }
  return mode;
}

type DriverPaths = Pick<
  AgentDriverConfig,
  | "cwd"
  | "sessionLogPath"
  | "statusPath"
  | "prRecordPath"
  | "resultRecordPath"
  | "reviewRecordPath"
  | "pythonPaths"
>;

function driverPaths(env: NodeJS.ProcessEnv): DriverPaths {
  const statusPath =
    env.BEX_AGENT_STATUS_FILE || "/var/run/bex-agent/status.json";
  return {
    cwd: path.resolve(env.BEX_AGENT_CWD || "/workspace"),
    sessionLogPath:
      env.BEX_AGENT_SESSION_LOG || "/var/log/bex-agent/session.jsonl",
    statusPath,
    prRecordPath: path.join(path.dirname(statusPath), "pull-request.json"),
    resultRecordPath: path.join(path.dirname(statusPath), "result.json"),
    reviewRecordPath: path.join(path.dirname(statusPath), "review.json"),
    pythonPaths: imagePythonPaths,
  };
}

// BuildConfig is a snapshot build's configuration (ADR111 D1). A build runs
// no agent, so it takes no prompt, model proxy or agent profile. The driver's
// own files are removed before the image is committed.
export interface BuildConfig extends DriverPaths {
  // A Git proxy URL for a read-only clone of the default branch.
  repoUrl: string;
  // owner/name, which becomes origin's URL in the committed image.
  repository: string;
  repoEnvironment?: RepoEnvironment;
  // The build's secrets (ADR111 D6), scrubbed from every recorded output.
  secretValues: Map<string, string>;
}

// loadBuildConfig never throws: whatever is missing fails the build through
// its status file, which bex-api reads.
export function loadBuildConfig(
  env: NodeJS.ProcessEnv = process.env,
): BuildConfig {
  return {
    ...driverPaths(env),
    repoUrl: env.BEX_AGENT_REPO_URL || "",
    repository: env.BEX_AGENT_REPOSITORY || "",
    repoEnvironment: parseRepoEnvironment(env.BEX_REPO_ENVIRONMENT),
    secretValues: secretValuesFromEnv(env),
  };
}

export function loadConfig(
  env: NodeJS.ProcessEnv = process.env,
): AgentDriverConfig {
  const modelCredential = env.BEX_AGENT_MODEL_API_KEY || "";

  const manifest = loadAgentProfiles();
  const profile = env.BEX_AGENT_PROFILE
    ? lookupAgentProfile(env.BEX_AGENT_PROFILE, manifest)
    : env.BEX_AGENT_COMMAND
      ? manifest.profiles.find(
          (item) => item.executable === env.BEX_AGENT_COMMAND,
        )
      : lookupAgentProfile("claude", manifest);
  if (
    !profile ||
    (env.BEX_AGENT_COMMAND && env.BEX_AGENT_COMMAND !== profile.executable)
  ) {
    throw new Error(
      "BEX_AGENT_COMMAND must be an installed agent adapter path",
    );
  }

  const command = profile.executable;

  // ADR062 model proxy (mandatory): route the selected adapter's provider SDK
  // at the gateway and land the placeholder in the var that adapter reads.
  // There is no direct-to-vendor mode: a missing proxy URL or anything other
  // than the exact session-bound placeholder refuses to start.
  const modelProxyUrl = env.BEX_AGENT_MODEL_PROXY_URL || "";
  if (!modelProxyUrl) {
    throw new Error(
      "BEX_AGENT_MODEL_PROXY_URL is required: the driver only runs behind the bex model proxy",
    );
  }
  const sessionID = env.BEX_AGENT_SESSION_ID || "";
  if (!sessionID) throw new Error("BEX_AGENT_SESSION_ID is required");
  if (modelCredential !== modelProxyPlaceholder(sessionID)) {
    throw new Error(
      "BEX_AGENT_MODEL_API_KEY must be the session's model-proxy placeholder",
    );
  }
  const route = profile.modelProxy;
  const modelBaseUrlEnvName = route.baseUrlEnv;
  const modelBaseUrl = modelProxyUrl.replace(/\/+$/, "") + route.baseUrlSuffix;
  const credentialEnvName = route.credentialEnv;
  if (!envNamePattern.test(credentialEnvName)) {
    throw new Error("model proxy credential environment name is invalid");
  }
  if (env.BEX_AGENT_DELIVER === "1" && !(env.BEX_AGENT_BRANCH || "")) {
    throw new Error("BEX_AGENT_DELIVER=1 requires BEX_AGENT_BRANCH");
  }
  const agentEnv = env.BEX_AGENT_ENV_JSON
    ? jsonObject(env.BEX_AGENT_ENV_JSON, "BEX_AGENT_ENV_JSON")
    : { ...profile.env };
  if (
    Object.hasOwn(agentEnv, "BEX_AGENT_MODEL_API_KEY") ||
    Object.hasOwn(agentEnv, credentialEnvName) ||
    Object.hasOwn(agentEnv, modelBaseUrlEnvName)
  ) {
    throw new Error(
      "model credentials must use BEX_AGENT_MODEL_API_KEY, not BEX_AGENT_ENV_JSON",
    );
  }

  const args = env.BEX_AGENT_ARGS
    ? jsonArray(env.BEX_AGENT_ARGS, "BEX_AGENT_ARGS")
    : [...profile.args];
  if (
    !isDeepStrictEqual(args, profile.args) ||
    !isDeepStrictEqual(agentEnv, profile.env)
  ) {
    throw new Error(
      "BEX_AGENT_ARGS and BEX_AGENT_ENV_JSON must match the selected release profile",
    );
  }
  return {
    command,
    args,
    profile: profile.id,
    model: profile.model ?? "",
    sessionConfig: { ...profile.sessionConfig },
    nodeRuntime: profile.nodeRuntime ?? "",
    ...driverPaths(env),
    prompt: env.BEX_AGENT_PROMPT || "",
    branch: env.BEX_AGENT_BRANCH || "",
    repoUrl: env.BEX_AGENT_REPO_URL || "",
    baseBranch: env.BEX_AGENT_BASE_BRANCH || "",
    repository: env.BEX_AGENT_REPOSITORY || "",
    githubCli: env.BEX_AGENT_GITHUB_CLI !== "0",
    githubCliLevel: githubCliLevel(env.BEX_AGENT_GITHUB_CLI_LEVEL),
    deliver: env.BEX_AGENT_DELIVER === "1",
    gitName: env.BEX_AGENT_GIT_NAME || "bex agent",
    gitEmail: env.BEX_AGENT_GIT_EMAIL || "agent@bex.co",
    existingSessionId: env.BEX_AGENT_EXISTING_SESSION_ID || "",
    persistSession: env.BEX_AGENT_PERSIST_SESSION !== "0",
    contextJson: env.BEX_AGENT_CONTEXT_JSON || "",
    originalTask: env.BEX_AGENT_ORIGINAL_TASK || "",
    checkoutNote: env.BEX_AGENT_CHECKOUT_NOTE || "",
    listenHost: env.BEX_AGENT_LISTEN_HOST || "0.0.0.0",
    listenPort: positivePort(env.BEX_AGENT_LISTEN_PORT),
    shareUrl: env.BEX_AGENT_SHARE_URL || "",
    spawnUrl: env.BEX_AGENT_SPAWN_URL || "",
    ...outputContract(env),
    existingPrUrl: env.BEX_AGENT_PR_URL || "",
    existingPrNumber:
      optionalNonNegativeInt(env.BEX_AGENT_PR_NUMBER, "BEX_AGENT_PR_NUMBER") ||
      null,
    existingPrState: pullRequestState(env.BEX_AGENT_PR_STATE),
    prTakeover:
      env.BEX_AGENT_PR_TAKEOVER === "1" && Boolean(env.BEX_AGENT_PR_URL),
    reviewPrNumber:
      optionalNonNegativeInt(
        env.BEX_AGENT_REVIEW_PR_NUMBER,
        "BEX_AGENT_REVIEW_PR_NUMBER",
      ) || null,
    reviewCommit: env.BEX_AGENT_REVIEW_COMMIT || "",
    exitAfterTurn: env.BEX_AGENT_EXIT_AFTER_TURN === "1",
    editor: env.BEX_AGENT_EDITOR === "1",
    ...turnBounds(env),
    credentialEnvName,
    modelCredential,
    sessionID,
    turn: Math.max(1, Number.parseInt(env.BEX_AGENT_TURN || "1", 10) || 1),
    grantPublicKey: env.BEX_AGENT_GRANT_PUBLIC_KEY || "",
    agentEnv,
    modelBaseUrl,
    modelBaseUrlEnvName,
    networkTier: networkTier(env.BEX_AGENT_NETWORK_TIER),
    attachments: parseAttachmentManifest(env.BEX_AGENT_ATTACHMENTS),
    skills: parseSkillManifest(env.BEX_AGENT_SKILLS),
    repoEnvironment: parseRepoEnvironment(env.BEX_REPO_ENVIRONMENT),
    prebuilt: env.BEX_REPO_PREBUILT || "",
    secretValues: secretValuesFromEnv(env),
  };
}
