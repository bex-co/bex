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

// Post-turn delivery check (ADR090). The agent owns delivery;
// the driver only observes. Before the provider stops it reads Git state with
// read-only commands, and if work is left undelivered it asks the agent once,
// on the same ACP session, to finish. The facts land in the status file as
// `git` for the Completer, with `undelivered` naming what is still missing. Nothing here commits, pushes or rewrites refs.

import { readFile } from "node:fs/promises";
import type { PullRequestState } from "./config.js";
import {
  describeGitError,
  git,
  hasCommit,
  remoteOid,
  trackedOid,
  type DeliveryBaseline,
} from "./git-setup.js";
import { toolName } from "./mcp-bex.js";
import { submitReviewToolName } from "./submit-review.js";

export interface GitFacts {
  dirty: boolean;
  // Local commits on HEAD that are not on the remote session branch.
  unpushedCommits: number;
  // The remote session branch's head ("" when it does not exist or the
  // probe failed).
  remoteHead: string;
  baseBranch: string;
  // Whether the bex MCP tool recorded a pull request for this session.
  prRecorded: boolean;
  prUrl: string;
  prNumber: number | null;
  // A takeover session's pull request does not have the session branch's
  // pushed head yet: pushing alone does not update it.
  prBehind: boolean;
}

// DeliveryStatus is the status file's `git` object: the facts after the final
// (post-nudge) read plus the plain-language reasons work is still undelivered
// (empty when delivered).
export interface DeliveryStatus extends GitFacts {
  undelivered: string[];
}

export interface DeliveryCheckConfig {
  cwd: string;
  branch: string;
  repoUrl: string;
  baseBranch: string;
  prRecordPath: string;
  existingPrUrl?: string;
  existingPrNumber?: number | null;
  existingPrState?: PullRequestState;
  // The session took over the pull request whose branch is baseBranch.
  prTakeover?: boolean;
  deliveryBaseline?: DeliveryBaseline;
}

// prLacksPushedHead reports whether a taken-over pull request's branch (the
// base branch, whose head is prHead) does not contain the session branch's
// pushed head. Unknown (a failed probe, or a branch that moved to a commit not
// fetched here) reads as not lacking it, so the agent is never nudged on a
// guess.
async function prLacksPushedHead(
  config: DeliveryCheckConfig,
  remoteHead: string,
  prHead: string,
): Promise<boolean> {
  if (!config.prTakeover || !remoteHead || !prHead || prHead === remoteHead)
    return false;
  if (!(await hasCommit(config.cwd, prHead))) return false;
  if (!(await hasCommit(config.cwd, remoteHead))) return false;
  try {
    await git(config.cwd, ["merge-base", "--is-ancestor", remoteHead, prHead]);
    return false;
  } catch {
    return true;
  }
}

// readPrRecord reads what the bex MCP tools recorded this turn: the pull
// request, or the review of one, and the head merge_pull_request merged
// (mergedHead "" unless it merged).
async function readPrRecord(
  recordPath: string,
): Promise<{ url: string; number: number | null; mergedHead: string }> {
  try {
    const record = JSON.parse(await readFile(recordPath, "utf8")) as Record<
      string,
      unknown
    >;
    return {
      url: typeof record.url === "string" ? record.url : "",
      number: typeof record.number === "number" ? record.number : null,
      mergedHead:
        record.merged === true && typeof record.headSha === "string"
          ? record.headSha
          : "",
    };
  } catch {
    return { url: "", number: null, mergedHead: "" };
  }
}

// baseHeads lists the base branch heads this checkout holds: the live one
// when the checkout has it, and its own origin/<base>, which an agent's
// `git fetch` or `git pull` moves and which still names what it fetched after
// the live branch moved on.
async function baseHeads(
  cwd: string,
  baseBranch: string,
  liveHead: string,
): Promise<string[]> {
  if (!baseBranch) return [];
  const [live, tracked] = await Promise.all([
    hasCommit(cwd, liveHead),
    trackedOid(cwd, baseBranch),
  ]);
  return [live ? liveHead : "", tracked].filter(Boolean);
}

async function countCommits(cwd: string, range: string[]): Promise<number> {
  try {
    return Number(await git(cwd, ["rev-list", "--count", ...range])) || 0;
  } catch {
    return 0;
  }
}

export async function readGitFacts(
  config: DeliveryCheckConfig,
): Promise<GitFacts> {
  const cwd = config.cwd;
  const baseline = config.deliveryBaseline;
  const baseBranch = baseline?.baseBranch || config.baseBranch;
  const [dirty, remoteHead, baseHead, recorded] = await Promise.all([
    git(cwd, ["status", "--porcelain"]).then(
      (output) => output !== "",
      (error) => {
        console.warn(
          `delivery check: git status failed: ${describeGitError(error, config.repoUrl)}`,
        );
        return false;
      },
    ),
    remoteOid(cwd, config.repoUrl, config.branch).catch((error) => {
      console.warn(
        `delivery check: remote branch probe failed: ${describeGitError(error, config.repoUrl)}`,
      );
      return "";
    }),
    baseBranch
      ? remoteOid(cwd, config.repoUrl, baseBranch).catch(() => "")
      : "",
    readPrRecord(config.prRecordPath),
  ]);
  // Commits the remote branch does not have yet. Measured against the remote
  // head when it is present locally, then against the head this turn merged
  // (GitHub may have deleted the merged branch, w10/m538), otherwise against
  // the setup-time base.
  let exclude = "";
  if (await hasCommit(cwd, remoteHead)) {
    exclude = remoteHead;
  } else if (
    recorded.mergedHead &&
    (await hasCommit(cwd, recorded.mergedHead))
  ) {
    exclude = recorded.mergedHead;
  } else if (baseline && (await hasCommit(cwd, baseline.baseOid))) {
    exclude = baseline.baseOid;
  }
  // A commit the base branch has is on origin too, so an agent that moved
  // onto a newer base (a pull, or a reset to origin/main) has nothing
  // undelivered in the base's own commits.
  let unpushedCommits = 0;
  if (exclude) {
    const onBase = await baseHeads(cwd, baseBranch, baseHead);
    unpushedCommits = await countCommits(cwd, [
      "HEAD",
      ...[exclude, ...onBase].map((oid) => `^${oid}`),
    ]);
  }
  // This turn's tool result wins; otherwise the PR an earlier turn opened,
  // unless it is merged or closed and the branch moved since this turn
  // started: those pushes need a new pull request (w10/052).
  const earlierCounts =
    (config.existingPrState ?? "open") === "open" ||
    remoteHead === (baseline?.remoteBranchOid ?? "");
  const record = recorded.url
    ? recorded
    : {
        url: (earlierCounts && config.existingPrUrl) || "",
        number: (earlierCounts && config.existingPrNumber) || null,
      };
  return {
    dirty,
    unpushedCommits,
    remoteHead,
    baseBranch,
    prRecorded: record.url !== "",
    prUrl: record.url,
    prNumber: record.number,
    prBehind: await prLacksPushedHead(config, remoteHead, baseHead),
  };
}

// undeliveredFacts lists, in plain words, what is still undelivered; empty
// means nothing needs a nudge.
export function undeliveredFacts(
  facts: GitFacts,
  config: Pick<DeliveryCheckConfig, "branch" | "deliveryBaseline">,
): string[] {
  const reasons: string[] = [];
  if (facts.dirty) reasons.push("the working tree has uncommitted changes");
  if (facts.unpushedCommits > 0) {
    reasons.push(
      `${facts.unpushedCommits} local commit${facts.unpushedCommits === 1 ? " is" : "s are"} not on origin/${config.branch}`,
    );
  }
  const baseOid = config.deliveryBaseline?.baseOid ?? "";
  if (facts.remoteHead && facts.remoteHead !== baseOid && !facts.prRecorded) {
    reasons.push(
      `origin/${config.branch} has pushed commits but no pull request was recorded`,
    );
  }
  if (facts.prBehind) {
    const number = facts.prNumber ? ` #${facts.prNumber}` : "";
    reasons.push(
      `pull request${number} does not have the commits pushed to origin/${config.branch} yet`,
    );
  }
  return reasons;
}

// deliveryStatus is what the session's turn left undelivered in its checkout.
export async function deliveryStatus(
  config: DeliveryCheckConfig,
): Promise<DeliveryStatus> {
  const facts = await readGitFacts(config);
  return { ...facts, undelivered: undeliveredFacts(facts, config) };
}

// reviewStatus is the DeliveryStatus of a session that reviews a pull request
// (ADR047 D11): it can push nothing, so whatever is in its checkout is
// scratch, and all it can leave undelivered is the review the turn owes.
export async function reviewStatus(
  config: {
    reviewPrNumber: number | null;
    reviewRecordPath: string;
    baseBranch: string;
  },
  owed: boolean,
): Promise<DeliveryStatus> {
  const missing =
    owed && (await readPrRecord(config.reviewRecordPath)).url === "";
  return {
    dirty: false,
    unpushedCommits: 0,
    remoteHead: "",
    baseBranch: config.baseBranch,
    prRecorded: false,
    prUrl: "",
    prNumber: null,
    prBehind: false,
    undelivered: missing
      ? [`no review was posted on pull request #${config.reviewPrNumber}`]
      : [],
  };
}

export const reviewNudge =
  `Your review is not posted yet. Call \`${submitReviewToolName}\` with your summary and findings, ` +
  "or explain why not.";

export function deliveryNudge(
  reasons: string[],
  branch: string,
  takeover = false,
): string {
  const deliver = takeover
    ? `bring the pull request up to date with \`${toolName}\``
    : `open or update the pull request with \`${toolName}\``;
  return (
    `Your changes are not fully delivered: ${reasons.join("; ")}. ` +
    `Commit, push with \`git push origin HEAD:${branch}\` and ${deliver}, or explain why not.`
  );
}
