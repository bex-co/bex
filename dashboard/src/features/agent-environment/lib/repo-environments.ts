// Repository environments for agent sessions (ADR109): the client mirror of
// the server's shape rules and limits (ADR109 D3), so a bad name, a duplicate
// or an oversized command is caught while typing. The server stays the
// authority.

import { ownValue } from "@/common/lib/own-value";
import { utf8ByteLength } from "@/common/lib/utils/encode";
import {
  graphQLErrorCodes,
  graphQLErrorExtensions,
  isForbiddenError,
  failedWriteKey,
} from "@/common/lib/graphql-error";
import type { RepoEnvironmentBuildView } from "@/features/agent-environment/lib/repo-environment-builds";

/**
 * The settings card's element id: the session page's setup-failure callout
 * links to /workspace/settings#repository-environments.
 */
export const REPO_ENVIRONMENTS_ANCHOR = "repository-environments";

/** Repositories with an environment per workspace (maxRepoEnvironments). */
export const MAX_REPO_ENVIRONMENTS = 50;

/** ADR109 D3: a step or check name, unique within its list. */
export const STEP_NAME_PATTERN = /^[A-Za-z0-9][A-Za-z0-9 ._-]{0,63}$/;

/** The two ordered lists an environment holds. */
export type RepoStepKind = "setup" | "checks";

/**
 * The encoded total both lists may reach, as bex-api counts it
 * (maxRepoEnvironmentBytes, ADR109 D3): the setup JSON plus the checks JSON.
 * The card mirrors it so Save is held before the server refuses, as it
 * mirrors the per-list caps.
 */
export const MAX_REPO_ENVIRONMENT_BYTES = 64 * 1024;

/** Per list: how many entries, and how long each command may be in bytes. */
export const REPO_STEP_LIMITS: Record<
  RepoStepKind,
  { maxSteps: number; maxRunBytes: number }
> = {
  setup: { maxSteps: 10, maxRunBytes: 8 * 1024 },
  checks: { maxSteps: 10, maxRunBytes: 2 * 1024 },
};

/** A setup step or check: a name and a shell command run from the repository root. */
export interface RepoStep {
  name: string;
  run: string;
}

/** What an environment write sends: both ordered lists, whole. */
export interface RepoEnvironmentInput {
  setup: RepoStep[];
  checks: RepoStep[];
}

/**
 * A repository's environment as every read shows it. The list also carries
 * each repository a session or automation used in the last 7 days that has no
 * environment (ADR111 D12): no steps, no updatedAt, and a clone-only snapshot.
 */
export interface RepoEnvironmentView extends RepoEnvironmentInput {
  /** owner/name, lowercased by the server. */
  repo: string;
  /** The SHA-256 of the setup steps, of [] with none (ADR111 D7, D12). */
  version: string;
  /** The newest build (ADR111 D10); null for a repository that never built. */
  latestBuild: RepoEnvironmentBuildView | null;
  /** When the environment was last saved; null for a repository with none. */
  updatedAt: string | null;
}

/**
 * Whether the repository has a saved environment, rather than being listed
 * only because sessions use it (ADR111 D12): only a saved one can be deleted.
 */
export function hasEnvironment(
  environment: Pick<RepoEnvironmentView, "updatedAt">,
): boolean {
  return environment.updatedAt != null;
}

/** The locale keys of what is wrong with one row's name and command. */
export interface RepoStepProblems {
  name: string | null;
  run: string | null;
}

/** A row with neither a name nor a command: the card drops it rather than refuse it. */
function isBlankStep(step: RepoStep): boolean {
  return step.name.trim() === "" && step.run.trim() === "";
}

/**
 * What is wrong with each row of one list, as the server would judge the
 * trimmed values the card sends. A blank row has no problem (it is not sent).
 * A repeated name is flagged on its second and later rows, so the first stays
 * the one to keep.
 */
export function repoStepProblems(
  kind: RepoStepKind,
  steps: readonly RepoStep[],
): RepoStepProblems[] {
  const seen = new Set<string>();
  return steps.map((step) => {
    if (isBlankStep(step)) return { name: null, run: null };
    const name = step.name.trim();
    const run = step.run.trim();
    let nameProblem: string | null = null;
    if (name === "") nameProblem = "agentEnvironment.repoEnvs.nameRequired";
    else if (!STEP_NAME_PATTERN.test(name))
      nameProblem = "agentEnvironment.repoEnvs.nameInvalid";
    else if (seen.has(name))
      nameProblem = "agentEnvironment.repoEnvs.nameDuplicate";
    seen.add(name);
    let runProblem: string | null = null;
    if (run === "") runProblem = "agentEnvironment.repoEnvs.runRequired";
    else if (
      run.includes("\0") ||
      utf8ByteLength(run) > REPO_STEP_LIMITS[kind].maxRunBytes
    ) {
      runProblem =
        kind === "setup"
          ? "agentEnvironment.repoEnvs.setupRunTooLong"
          : "agentEnvironment.repoEnvs.checkRunTooLong";
    }
    return { name: nameProblem, run: runProblem };
  });
}

/**
 * The encoded bytes bex-api counts against MAX_REPO_ENVIRONMENT_BYTES:
 * len(json.Marshal(setup)) + len(json.Marshal(checks)).
 *
 * Go's encoding/json escapes `<`, `>` and `&` as six-byte \u00XX sequences
 * where JSON keeps one byte, so those add five bytes each on top of the JSON
 * text's UTF-8 length; every other escape matches JSON.stringify byte for
 * byte. A lone surrogate is the one exception the other way: JSON carries it
 * as a 6-byte escape while the transport decodes it to U+FFFD (3 bytes)
 * before bex-api counts, so the estimate stays an upper bound — the card
 * never calls valid what the server refuses.
 */
export function repoEnvironmentBytes(
  setup: readonly RepoStep[],
  checks: readonly RepoStep[],
): number {
  const count = (steps: readonly RepoStep[]) => {
    const text = JSON.stringify(steps.map(({ name, run }) => ({ name, run })));
    let html = 0;
    for (const ch of text) {
      if (ch === "<" || ch === ">" || ch === "&") html += 5;
    }
    return utf8ByteLength(text) + html;
  };
  return count(setup) + count(checks);
}

/**
 * What is wrong with the environment as a whole, or null: the per-list caps,
 * the encoded total, and that an environment holds at least one setup step
 * or check (an empty one is deleted instead).
 */
export function repoEnvironmentProblem(
  setup: readonly RepoStep[],
  checks: readonly RepoStep[],
): string | null {
  if (setup.length > REPO_STEP_LIMITS.setup.maxSteps)
    return "agentEnvironment.repoEnvs.setupTooMany";
  if (checks.length > REPO_STEP_LIMITS.checks.maxSteps)
    return "agentEnvironment.repoEnvs.checksTooMany";
  if (repoEnvironmentBytes(setup, checks) > MAX_REPO_ENVIRONMENT_BYTES)
    return "agentEnvironment.repoEnvs.environmentTooLarge";
  if (setup.length === 0 && checks.length === 0)
    return "agentEnvironment.repoEnvs.environmentEmpty";
  return null;
}

/** The rows as the card sends them: in order, blank rows dropped, names and commands trimmed. */
export function trimRepoSteps(steps: readonly RepoStep[]): RepoStep[] {
  return steps
    .filter((step) => !isBlankStep(step))
    .map((step) => ({ name: step.name.trim(), run: step.run.trim() }));
}

/** AGENT_REPO_ENVIRONMENT_INVALID's `field` names the part it refused. */
const INVALID_FIELD_KEYS: Record<string, string> = {
  repo: "agentEnvironment.repoEnvs.repoInvalid",
  setup: "agentEnvironment.repoEnvs.setupRefused",
  checks: "agentEnvironment.repoEnvs.checksRefused",
  environment: "agentEnvironment.repoEnvs.environmentTooLarge",
};

const REPO_ENVIRONMENT_ERROR_KEYS: Record<string, string> = {
  AGENT_REPO_ENVIRONMENT_LIMIT_EXCEEDED:
    "agentEnvironment.repoEnvs.limitExceeded",
  AGENT_REPO_ENVIRONMENT_NOT_FOUND: "agentEnvironment.repoEnvs.notFound",
  AGENT_REPO_ENVIRONMENTS_UNAVAILABLE: "agentEnvironment.repoEnvs.unavailable",
};

/** The locale key for a refused environment write, by the server's stable code. */
export function repoEnvironmentErrorKey(err: unknown): string {
  const invalid = graphQLErrorExtensions(err, "AGENT_REPO_ENVIRONMENT_INVALID");
  if (invalid) {
    const field = invalid["field"];
    return (
      (typeof field === "string"
        ? ownValue(INVALID_FIELD_KEYS, field)
        : undefined) ?? "agentEnvironment.repoEnvs.invalid"
    );
  }
  for (const code of graphQLErrorCodes(err)) {
    const key = ownValue(REPO_ENVIRONMENT_ERROR_KEYS, code);
    if (key) return key;
  }
  return isForbiddenError(err)
    ? "agentEnvironment.repoEnvs.forbidden"
    : failedWriteKey(err, "agentEnvironment.repoEnvs.saveFailed");
}
