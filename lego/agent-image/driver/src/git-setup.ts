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

// Setup-phase Git for a repo session (ADR090). Before the agent runs, the
// driver clones the session repository through the Pod-bound gateway proxy
// when the workspace is empty,
// checks out the bound bex-agent/* branch and writes repo-local identity and
// push defaults. After that the agent owns Git: it commits, pushes and opens
// its PR itself. The driver only reads Git state afterwards
// (delivery-check.ts); it never commits or pushes.

import { execFile } from "node:child_process";
import { promisify } from "node:util";
import { readdir, rm } from "node:fs/promises";
import type { BootTimer } from "./boot.js";
import { describeError, orNextRun } from "./errors.js";
import { withGitAuthRetry } from "./git-auth-retry.js";

const run = promisify(execFile);

export interface RepoSetupConfig {
  cwd: string;
  branch: string;
  baseBranch: string;
  repoUrl: string;
  gitName: string;
  gitEmail: string;
  deliveryBaseline?: DeliveryBaseline;
  // The snapshot build this sandbox booted from (ADR111 D4), "" or unset for
  // the plain agent image.
  prebuilt?: string;
  // The commit of a fork's pull request the session reviews, "" or unset for
  // every other session.
  reviewCommit?: string;
}

export interface EnsureRepoResult {
  baseline: DeliveryBaseline;
  // The checkout came from a snapshot build's image, where the setup steps
  // already ran.
  setupBaked: boolean;
}

export interface DeliveryBaseline {
  baseBranch: string;
  baseOid: string;
  remoteBranchOid: string;
}

// The failure code of a turn whose repository could not be checked out. bex-api
// replaces it when the workspace no longer reaches the repository
// (agentsessions/repo_access.go).
export const CLONE_FAILED_CODE = "AGENT_SESSION_CLONE_FAILED";

export class CheckoutError extends Error {
  readonly code = CLONE_FAILED_CODE;
}

// GitError is a failed git() call. Its message carries neither the command
// line, which names the session's Git proxy, nor git's output, which can:
// describeGitError says what a person may read of that.
export class GitError extends Error {
  readonly stderr: string;

  constructor(args: string[], failure: unknown) {
    const { code, signal, stderr } = failure as {
      code?: unknown;
      signal?: unknown;
      stderr?: unknown;
    };
    super(`git ${args[0]} failed (${signal ?? code ?? "no exit code"})`);
    this.stderr = typeof stderr === "string" ? stderr : "";
  }
}

// describeGitError is describeError with git's own words for a GitError: its
// last remote, error and fatal lines, with every URL and the host of repoUrl,
// the session's Git proxy, left out.
export function describeGitError(error: unknown, repoUrl: string): string {
  if (!(error instanceof GitError)) return describeError(error);
  const said = error.stderr
    .split(/[\r\n]+/)
    .filter((line) => /^(remote|error|fatal): *\S/.test(line))
    .slice(-3)
    .map((line) => line.trim())
    .join("; ")
    .replace(/https?:\/\/[^\s']+/g, "the repository");
  const host = URL.canParse(repoUrl) ? new URL(repoUrl).hostname : "";
  return describeError(
    (host ? said.replaceAll(host, "the Git proxy") : said) || error.message,
  );
}

// git runs the driver's own setup-phase and read-only Git calls. The settings
// below keep them predictable: no hooks, fsmonitor helper, external diff,
// terminal prompt, or system and global configuration. They prevent accidents
// and are no boundary: the workspace and its repository-local configuration
// are the tenant's, and that configuration (a filter, a credential helper, an
// include) can still run a command, as the sandbox's own user with the
// driver's environment, which every program in the sandbox has anyway. The
// calls run in the C locale, because describeGitError and filterRefused read
// git's messages in English. The agent's own Git is deliberately not hardened:
// repo hooks run for it as they would for a developer.
export async function git(cwd: string, args: string[]): Promise<string> {
  const hardenedArgs = [
    "-c",
    "core.hooksPath=/dev/null",
    "-c",
    "core.fsmonitor=false",
    "-c",
    "diff.external=",
    "-c",
    "core.attributesFile=/dev/null",
    ...args,
  ];
  try {
    const { stdout } = await run("git", hardenedArgs, {
      cwd,
      maxBuffer: 32 * 1024 * 1024,
      env: {
        ...process.env,
        LC_ALL: "C",
        GIT_CONFIG_NOSYSTEM: "1",
        GIT_CONFIG_GLOBAL: "/dev/null",
        GIT_TERMINAL_PROMPT: "0",
      },
    });
    return stdout.trim();
  } catch (error) {
    throw new GitError(args, error);
  }
}

async function isGitRepo(cwd: string): Promise<boolean> {
  try {
    await git(cwd, ["rev-parse", "--is-inside-work-tree"]);
    return true;
  } catch {
    return false;
  }
}

async function currentBranch(cwd: string): Promise<string> {
  try {
    return await git(cwd, ["symbolic-ref", "--quiet", "--short", "HEAD"]);
  } catch {
    return ""; // a detached HEAD
  }
}

async function validBranch(cwd: string, branch: string): Promise<void> {
  if (!branch || branch.startsWith("-")) throw new Error("invalid Git branch");
  await git(cwd, ["check-ref-format", "--branch", branch]);
}

const objectIDPattern = /^[0-9a-f]{40,64}$/;

// remoteOid reads a branch head from the session Git proxy, once: the
// post-turn delivery check's probe.
export async function remoteOid(
  cwd: string,
  repoUrl: string,
  branch: string,
): Promise<string> {
  const output = await git(cwd, [
    "ls-remote",
    "--refs",
    repoUrl,
    `refs/heads/${branch}`,
  ]);
  if (!output) return "";
  return objectID(output.split(/\s+/, 1)[0]);
}

function objectID(oid: string): string {
  if (!objectIDPattern.test(oid))
    throw new Error("Git remote returned an invalid object ID");
  return oid;
}

// hasCommit reports whether oid names a commit present in the local object
// database. It never fetches: asked about a commit it lacks, git in a
// partial clone would fetch it from origin, with all of its history, before
// answering.
export async function hasCommit(cwd: string, oid: string): Promise<boolean> {
  if (!objectIDPattern.test(oid)) return false;
  try {
    const listed = await git(cwd, [
      "rev-list",
      "--no-walk",
      "--missing=allow-any",
      oid,
    ]);
    return listed === oid;
  } catch {
    return false;
  }
}

// trackedOid is the commit this checkout's origin/<branch> names, "" when it
// has none.
export async function trackedOid(cwd: string, branch: string): Promise<string> {
  return git(cwd, [
    "rev-parse",
    "--verify",
    "--quiet",
    `refs/remotes/origin/${branch}^{commit}`,
  ]).catch(() => "");
}

// trackOid makes this checkout's origin/<branch> name oid, a commit it has.
async function trackOid(
  cwd: string,
  branch: string,
  oid: string,
): Promise<void> {
  await git(cwd, ["update-ref", `refs/remotes/origin/${branch}`, oid]);
}

// gitRemote retries ls-remote/fetch against the session git proxy. A pre-cloned
// workspace skips cloneWithRetry (the tree is already a repo) and would otherwise
// fail closed on the first 403 of the sandbox-id mint race.
async function gitRemote(cwd: string, args: string[]): Promise<string> {
  return withGitAuthRetry(() => git(cwd, args));
}

function missingBase(baseBranch: string): Error {
  return new Error(`remote base branch ${baseBranch} does not exist`);
}

// clonedBaseline reads the delivery baseline from the refs a fresh clone
// just fetched: origin's branches as of seconds ago, so it makes no request
// of its own, where each one is a credential mint on the proxy.
async function clonedBaseline(
  config: RepoSetupConfig,
): Promise<DeliveryBaseline> {
  const { cwd } = config;
  let baseBranch = config.baseBranch;
  if (!baseBranch) {
    // The clone points refs/remotes/origin/HEAD at origin's default branch.
    const head = await git(cwd, [
      "symbolic-ref",
      "--quiet",
      "refs/remotes/origin/HEAD",
    ]).catch(() => "");
    baseBranch = head.match(/^refs\/remotes\/origin\/(.+)$/)?.[1] || "main";
  }
  const [, baseOid, remoteBranchOid] = await Promise.all([
    validBranch(cwd, baseBranch),
    trackedOid(cwd, baseBranch),
    trackedOid(cwd, config.branch),
  ]);
  if (!baseOid) throw missingBase(baseBranch);
  return { baseBranch, baseOid, remoteBranchOid };
}

// remoteBaseline reads the delivery baseline for a checkout that was already
// there (a snapshot build's image, a stopped turn's disk, a restarted
// driver), whose refs are as old as the checkout: one ls-remote reads the
// base branch (from origin's HEAD when none is named) and the session
// branch, and one fetch brings in the commits the checkout lacks.
async function remoteBaseline(
  config: RepoSetupConfig,
): Promise<DeliveryBaseline> {
  const { cwd, repoUrl, branch } = config;
  if (config.baseBranch) await validBranch(cwd, config.baseBranch);
  const branchRef = `refs/heads/${branch}`;
  const listed = await gitRemote(cwd, [
    "ls-remote",
    ...(config.baseBranch
      ? [repoUrl, `refs/heads/${config.baseBranch}`]
      : ["--symref", repoUrl, "HEAD"]),
    branchRef,
  ]);
  const oids = new Map<string, string>();
  let headBranch = "";
  for (const line of listed.split("\n")) {
    const [left, name] = line.split("\t");
    const symref = left?.match(/^ref: refs\/heads\/(.+)$/);
    if (symref && name === "HEAD") headBranch = symref[1];
    else if (name) oids.set(name, objectID(left));
  }
  const baseBranch = config.baseBranch || headBranch || "main";
  if (!config.baseBranch) await validBranch(cwd, baseBranch);
  // origin's HEAD, when it names the default branch, has its commit.
  const baseOid = config.baseBranch
    ? oids.get(`refs/heads/${baseBranch}`)
    : headBranch && oids.get("HEAD");
  if (!baseOid) throw missingBase(baseBranch);
  const remoteBranchOid = oids.get(branchRef) ?? "";
  const lacking = async (oids: string[]) => {
    const present = await Promise.all(oids.map((oid) => hasCommit(cwd, oid)));
    return oids.filter((_, i) => !present[i]);
  };
  const missing = await lacking([
    ...new Set([baseOid, remoteBranchOid].filter(Boolean)),
  ]);
  if (missing.length > 0) {
    // From origin, which setup just pointed at repoUrl, so that a partial
    // clone's own filter applies.
    await gitRemote(cwd, ["fetch", "--no-tags", "origin", ...missing]);
    const [still] = await lacking(missing);
    if (still) throw new Error(`Git remote did not provide commit ${still}`);
  }
  return { baseBranch, baseOid, remoteBranchOid };
}

// The first clone fetches every commit and tree and every file under 1 MiB
// in the repository's history, and leaves larger files on origin: the
// checkout downloads those of the commit it checks out, and git fetches any
// other one when something first reads it. Unlike a shallow clone it keeps
// every commit, so the merge base with the base branch is there for the pull
// request.
//
// Not blob:none: history commands (`git log --stat`, `git show --stat`,
// `git log -S`, rename detection) then fetch one commit's files at a time, two
// credential mints a fetch, which took a production turn from 24 Git
// credential mints to 275. Not blob:limit=100k either: this repository's board
// files, locales and largest sources are 100 KiB to 1 MiB and change in about
// half of its commits (ADR047 § w22/m1172).
export const sessionCloneFilter = "blob:limit=1m";

// filterRefused reports a clone that failed because the remote does not serve
// the filter: upload-pack answers `filter '<spec>' not supported`, or that
// filtering was not negotiated. A remote that never advertised filtering is
// not one: git warns and clones in full by itself.
function filterRefused(error: unknown): boolean {
  return (
    error instanceof GitError &&
    /\bfilter\b[^\n]*\bnot supported\b|filtering capability not negotiated/i.test(
      error.stderr,
    )
  );
}

// cloneWithRetry clones the session repo, retrying a transient authorization
// failure from the gateway credential broker. bex-api's dispatch records the
// session's sandbox_id AFTER the sandbox is already running (agentsessions
// Service.dispatch order: CreateAgentSessionSandbox -> EnterAgentSessionPhase ->
// RecordAgentSessionDispatch), so the driver's first clone can race ahead of that
// write and the broker's live-sandbox mint check answers 403 ("remote: forbidden")
// until the id is persisted a few seconds later. Retrying with backoff turns that
// startup race into a brief delay instead of a failed session; each retry cleans
// any partial clone so `git clone .` sees an empty directory.
//
// With a filter, a remote that refuses it gets a full clone in the same
// attempt, and so does every retry after it.
export async function cloneWithRetry(
  cwd: string,
  repoUrl: string,
  {
    flags = [],
    filter = "",
    ...retry
  }: {
    flags?: string[];
    filter?: string;
    attempts?: number;
    delayMs?: number;
  } = {},
): Promise<void> {
  let filtered = filter !== "";
  const clone = () =>
    git(cwd, [
      "clone",
      ...(filtered ? [`--filter=${filter}`] : []),
      ...flags,
      repoUrl,
      ".",
    ]);
  await withGitAuthRetry(
    async () => {
      try {
        await clone();
      } catch (error) {
        if (!filtered || !filterRefused(error)) throw error;
        console.warn(
          `the Git remote refused --filter=${filter}; cloning in full`,
        );
        filtered = false;
        await cleanDirectory(cwd);
        await clone();
      }
    },
    { ...retry, onRetry: () => cleanDirectory(cwd) },
  );
}

// cleanDirectory empties a directory (removing a failed clone's partial state)
// without removing the directory itself, so the next `git clone .` sees it empty.
async function cleanDirectory(cwd: string): Promise<void> {
  const entries = await readdir(cwd);
  await Promise.all(
    entries.map((entry) =>
      rm(`${cwd}/${entry}`, { recursive: true, force: true }),
    ),
  );
}

// ensureRepo makes the workspace a checkout of the session branch. A pre-cloned
// workspace is left alone; an empty one is cloned and switched to the branch
// (created from the default when it does not exist remotely). The remote is the
// Pod-bound gateway smart-HTTP proxy; no GitHub credential enters this process
// or .git/config. Repo-local identity, push.default=current and the branch
// upstream make a plain `git commit` + `git push` by the agent land on the
// bound branch. boot, when given, times the clone and the checkout and
// records where the checkout came from (boot.ts). Every failure is a
// CheckoutError, and a git command's is worded for the user.
export async function ensureRepo(
  config: RepoSetupConfig,
  boot?: BootTimer,
): Promise<EnsureRepoResult> {
  try {
    return await checkOutRepo(config, boot);
  } catch (error) {
    throw new CheckoutError(
      error instanceof GitError
        ? `bex could not clone this session's repository (${describeGitError(error, config.repoUrl)}); retry the session, ${orNextRun}.`
        : describeError(error),
    );
  }
}

async function checkOutRepo(
  config: RepoSetupConfig,
  boot?: BootTimer,
): Promise<EnsureRepoResult> {
  if (!config.repoUrl) {
    throw new Error("BEX_AGENT_REPO_URL is required for delivery");
  }
  const existing = await isGitRepo(config.cwd);
  if (boot)
    boot.source = !existing ? "clone" : config.prebuilt ? "snapshot" : "disk";
  if (!existing) {
    await cloneWithRetry(config.cwd, config.repoUrl, {
      filter: sessionCloneFilter,
    });
    boot?.end("clone");
  }
  // A snapshot build's image (ADR111 D4) holds the default branch as the
  // build left it. The session starts from the latest code instead, as
  // Devin's do: the session branch where it already exists, else the base.
  // A checkout already on the session branch is this session's own work (a
  // driver restarted in the same sandbox) and is kept, as below.
  const fromImage =
    existing &&
    Boolean(config.prebuilt) &&
    (await currentBranch(config.cwd)) !== config.branch;
  // A pre-cloned workspace is tenant-controlled state. Reset origin to
  // the control-plane supplied proxy before reading any remote identity.
  if (existing) {
    await git(config.cwd, ["remote", "set-url", "origin", config.repoUrl]);
    // The checkout came out of an image (a snapshot build's, a stopped
    // turn's disk): its files kept their contents and mtimes but have new
    // inodes and change times, which Git's default stat check takes for a
    // change to every file. The forced checkout below would rewrite them
    // all (about 16 s of a snapshot boot on a 40,000-file repository under
    // gVisor, w22/m1216) and the agent's first `git status` reread them.
    // `minimal` compares the whole-second mtime and the size only; the
    // agent's Git keeps it.
    await git(config.cwd, ["config", "--local", "core.checkStat", "minimal"]);
  }
  await validBranch(config.cwd, config.branch);
  const baseline = existing
    ? await remoteBaseline(config)
    : await clonedBaseline(config);
  if (existing && !fromImage) {
    // Preserve existing commits and working-tree edits, but put them on the
    // session ref; the agent delivers them on its next turn.
    await git(config.cwd, ["checkout", "-B", config.branch]);
  } else {
    // --force: changes the build's setup steps made to tracked files belong
    // to the old commit. Untracked and ignored files (installed
    // dependencies) stay.
    await git(config.cwd, [
      "checkout",
      ...(fromImage ? ["--force"] : []),
      "-B",
      config.branch,
      baseline.remoteBranchOid || baseline.baseOid,
    ]);
  }
  if (fromImage) {
    // The image's origin/<base> is the build's; the agent compares against it.
    await trackOid(config.cwd, baseline.baseBranch, baseline.baseOid);
  }
  // A build clones the base branch alone. Without origin/<session branch> the
  // upstream reads as gone, and the commits the session pushed as unpushed
  // (bex-api's agentCheckoutScript). A disk that has the ref keeps it: moved
  // to a commit the agent never saw, it would let `git push
  // --force-with-lease` overwrite that commit.
  if (
    baseline.remoteBranchOid &&
    (fromImage || !(await trackedOid(config.cwd, config.branch)))
  ) {
    await trackOid(config.cwd, config.branch, baseline.remoteBranchOid);
  }
  if (config.reviewCommit) await fetchReviewCommit(config);
  await configureAgentGit(config);
  config.deliveryBaseline = baseline;
  boot?.end("checkout");
  return { baseline, setupBaked: existing && Boolean(config.prebuilt) };
}

// fetchReviewCommit brings the commit of a fork's pull request into the
// repository without checking any of it out: GitHub serves the commits of a
// pull request from the repository it was opened on. It asks for exactly the
// commit bex-api checked, never the pull request's branch or ref, which its
// author can move meanwhile, and a session that cannot have that commit does
// not run. The clone just used the same proxy, so a refusal here is GitHub's
// answer and is not worth gitRemote's half minute.
async function fetchReviewCommit(config: RepoSetupConfig): Promise<void> {
  const commit = objectID(config.reviewCommit ?? "");
  await withGitAuthRetry(
    () =>
      git(config.cwd, [
        "fetch",
        "--no-tags",
        "--no-recurse-submodules",
        "origin",
        commit,
      ]),
    { attempts: 3, delayMs: 1000 },
  );
  if (!(await hasCommit(config.cwd, commit)))
    throw new Error(`Git remote did not provide commit ${commit}`);
}

async function configureAgentGit(config: RepoSetupConfig): Promise<void> {
  const settings: [string, string][] = [
    ["user.name", config.gitName],
    ["user.email", config.gitEmail],
    ["push.default", "current"],
    [`branch.${config.branch}.remote`, "origin"],
    [`branch.${config.branch}.merge`, `refs/heads/${config.branch}`],
  ];
  for (const [key, value] of settings) {
    await git(config.cwd, ["config", "--local", key, value]);
  }
}

// scrubBuildCheckout removes per-run Git state from a snapshot build's
// checkout before its image is committed (ADR111 D1): any credential helper
// or extra auth header, and the build's Pod-bound proxy as origin, which
// becomes the repository's public GitHub URL. A session's ensureRepo resets
// origin to its own proxy again. Everything else the setup steps wrote stays.
// The build cloned one branch to keep the image small; origin fetches every
// branch again, as a session's own clone does.
export async function scrubBuildCheckout(
  cwd: string,
  repository: string,
): Promise<void> {
  const keys = (await git(cwd, ["config", "--local", "--name-only", "--list"]))
    .split("\n")
    .filter((key) => /^credential\.|^http\..*extraheader$/i.test(key));
  for (const key of new Set(keys)) {
    await git(cwd, ["config", "--local", "--unset-all", key]);
  }
  await git(cwd, [
    "remote",
    "set-url",
    "origin",
    `https://github.com/${repository}.git`,
  ]);
  await git(cwd, [
    "config",
    "--local",
    "remote.origin.fetch",
    "+refs/heads/*:refs/remotes/origin/*",
  ]);
}
