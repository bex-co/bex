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

import assert from "node:assert/strict";
import { readFile, writeFile } from "node:fs/promises";
import path from "node:path";
import test from "node:test";
import { readGitFacts, undeliveredFacts } from "../src/delivery-check.js";
import { ensureRepo, hasCommit } from "../src/git-setup.js";
import { modelRefusedMessage, runHeadlessTurn } from "../src/session.js";
import { UIMessageStreamHub } from "../src/stream-hub.js";
import {
  childEnv,
  git,
  httpRemote,
  promptsSent,
  pushToRemote,
  seedBareRemote,
  tempConfig,
  type TestConfig,
} from "./helpers.js";

const branch = "bex-agent/ags-test";

// repoSession builds a hermetic origin plus a workspace set up exactly as the
// driver's setup phase does, then returns a repo-session config.
async function repoSession(mode: string): Promise<{
  config: TestConfig;
  remote: string;
  baseOid: string;
  promptsLog: string;
}> {
  const config = await tempConfig({
    deliver: true,
    branch,
    baseBranch: "main",
    turnTimeoutMs: 20_000,
  });
  const remote = await seedBareRemote(config.root);
  config.repoUrl = remote;
  await ensureRepo(config);
  const promptsLog = path.join(config.root, "prompts.log");
  config.agentEnv = {
    ACP_FIXTURE_DELIVERY_REPO: config.cwd,
    ACP_FIXTURE_DELIVERY: mode,
    ACP_FIXTURE_PROMPTS_LOG: promptsLog,
  };
  return {
    config,
    remote,
    baseOid: git(remote, ["rev-parse", "main"]),
    promptsLog,
  };
}

function remoteBranch(remote: string): string {
  try {
    return git(remote, ["rev-parse", "--verify", "-q", `refs/heads/${branch}`]);
  } catch {
    return "";
  }
}

test("an agent that commits, pushes and opens its PR gets no nudge", async () => {
  const { config, remote, promptsLog } = await repoSession("deliver");
  const result = await runHeadlessTurn(
    config,
    childEnv(config),
    new UIMessageStreamHub(),
  );
  assert.equal((await promptsSent(promptsLog)).length, 1);
  const head = remoteBranch(remote);
  assert.match(head, /^[0-9a-f]{40}$/);
  const expected = {
    dirty: false,
    unpushedCommits: 0,
    remoteHead: head,
    baseBranch: "main",
    prRecorded: true,
    prUrl: "https://github.com/acme/widgets/pull/7",
    prNumber: 7,
    prBehind: false,
    undelivered: [],
  };
  assert.deepEqual(result.git, expected);
  const status = JSON.parse(await readFile(config.statusPath, "utf8"));
  assert.equal(status.state, "succeeded");
  assert.deepEqual(status.git, expected);
  for (const removed of ["delivery", "evidence", "scrubbedFiles"]) {
    assert.equal(status[removed], undefined);
  }
  // The commit is the agent's, under the repo-local identity from setup.
  assert.equal(
    git(remote, ["log", "-1", "--format=%an|%s", head]),
    "bex agent|fixture: agent-authored change",
  );
});

test("a dirty tree gets exactly one nudge on the same session", async () => {
  const { config, remote, promptsLog } =
    await repoSession("dirty-then-deliver");
  const hub = new UIMessageStreamHub();
  const result = await runHeadlessTurn(config, childEnv(config), hub);
  const sent = await promptsSent(promptsLog);
  assert.equal(sent.length, 2);
  assert.match(
    sent[1],
    /^Your changes are not fully delivered: the working tree has uncommitted changes\. Commit, push with `git push origin HEAD:bex-agent\/ags-test` and open or update the pull request with `open_or_update_draft_pr`, or explain why not\.$/,
  );
  // The overlay preamble rode only the first prompt.
  assert.match(sent[0], /bex platform context/);
  assert.doesNotMatch(sent[1], /bex platform context/);
  // The nudge reply streams as part of the same turn; the nudge text does not.
  const history = JSON.stringify(hub.history);
  assert.match(history, /Follow-up handled/);
  assert.doesNotMatch(history, /not fully delivered/);
  assert.equal(result.git?.dirty, false);
  assert.equal(result.git?.prRecorded, true);
  assert.equal(result.git?.remoteHead, remoteBranch(remote));
  // The reasons reflect the post-nudge read, not the first one.
  assert.deepEqual(result.git?.undelivered, []);
});

// ACP ends a declined prompt with the stop reason `refusal`, not an error. The
// turn is a failure that says so, its undelivered work is still recorded for
// the next message, and the model that declined gets no reminder.
test("a turn the model refuses fails by name, with no nudge", async () => {
  const { config, promptsLog } = await repoSession("dirty-then-deliver");
  config.agentEnv.ACP_FIXTURE_STOP_REASON = "refusal";
  await assert.rejects(
    runHeadlessTurn(config, childEnv(config), new UIMessageStreamHub()),
    { message: modelRefusedMessage },
  );
  assert.equal((await promptsSent(promptsLog)).length, 1);
  const status = JSON.parse(await readFile(config.statusPath, "utf8"));
  assert.equal(status.state, "failed");
  assert.equal(status.error, modelRefusedMessage);
  assert.equal(status.git.dirty, true);
});

// ACP answers a prompt cut short at the model's output limit, or at the agent's
// limit of model requests, as it answers a finished one. The nudge still goes
// out, so the work so far is delivered, but the turn is not a success.
for (const [limit, sentence] of [
  ["max_tokens", /^The model's reply reached its output limit/],
  ["max_turn_requests", /^The agent reached its limit of model requests/],
] as const) {
  test(`a turn cut short at ${limit} delivers its work and fails by that name`, async () => {
    const { config, remote, promptsLog } =
      await repoSession("dirty-then-deliver");
    config.agentEnv.ACP_FIXTURE_STOP_REASON = limit;
    await assert.rejects(
      runHeadlessTurn(config, childEnv(config), new UIMessageStreamHub()),
      { message: sentence },
    );
    assert.equal((await promptsSent(promptsLog)).length, 2, "one nudge");
    const status = JSON.parse(await readFile(config.statusPath, "utf8"));
    assert.equal(status.state, "failed");
    assert.match(status.error, sentence);
    assert.equal(status.code, "AGENT_SESSION_TURN_LIMIT_REACHED");
    assert.equal(status.cause, limit);
    assert.equal(status.git.dirty, false);
    assert.equal(status.git.remoteHead, remoteBranch(remote));
  });
}

test("an agent that ignores the nudge ends succeeded with git.dirty and no driver commit", async () => {
  const { config, remote, baseOid, promptsLog } = await repoSession("dirty");
  const result = await runHeadlessTurn(
    config,
    childEnv(config),
    new UIMessageStreamHub(),
  );
  assert.equal(result.state, "succeeded");
  assert.equal((await promptsSent(promptsLog)).length, 2, "exactly one nudge");
  assert.deepEqual(result.git, {
    dirty: true,
    unpushedCommits: 0,
    remoteHead: "",
    baseBranch: "main",
    prRecorded: false,
    prUrl: "",
    prNumber: null,
    prBehind: false,
    undelivered: ["the working tree has uncommitted changes"],
  });
  const status = JSON.parse(await readFile(config.statusPath, "utf8"));
  assert.deepEqual(status.git.undelivered, [
    "the working tree has uncommitted changes",
  ]);
  // The driver never committed or pushed on the agent's behalf.
  assert.equal(git(config.cwd, ["rev-parse", "HEAD"]), baseOid);
  assert.equal(remoteBranch(remote), "");
  assert.match(git(config.cwd, ["status", "--porcelain"]), /left-dirty\.txt/);
});

test("pushed commits without a recorded PR are named in the nudge", async () => {
  const { config, promptsLog } = await repoSession("push-no-pr");
  const result = await runHeadlessTurn(
    config,
    childEnv(config),
    new UIMessageStreamHub(),
  );
  const sent = await promptsSent(promptsLog);
  assert.equal(sent.length, 2);
  assert.match(
    sent[1],
    /origin\/bex-agent\/ags-test has pushed commits but no pull request was recorded/,
  );
  assert.equal(result.git?.unpushedCommits, 0);
  assert.equal(result.git?.prRecorded, false);
});

test("unpushed local commits are counted against the remote branch", async () => {
  const { config, promptsLog } = await repoSession("none");
  config.agentEnv = {
    ...config.agentEnv,
    ACP_FIXTURE_COMMIT_REPO: config.cwd,
  };
  const result = await runHeadlessTurn(
    config,
    childEnv(config),
    new UIMessageStreamHub(),
  );
  const sent = await promptsSent(promptsLog);
  assert.match(sent[1], /1 local commit is not on origin\/bex-agent\/ags-test/);
  assert.equal(result.git?.unpushedCommits, 1);
});

// advanceMain lands one commit on the remote's main from the seed clone and
// returns the new head.
function advanceMain(root: string, remote: string, name: string): string {
  const seed = path.join(root, "seed");
  git(seed, ["pull", "--ff-only", remote, "main"]);
  git(seed, ["commit", "--allow-empty", "-m", name]);
  git(seed, ["push", remote, "main"]);
  return git(remote, ["rev-parse", "main"]);
}

test("commits the base branch gained are on origin, not undelivered", async () => {
  const { config, remote } = await repoSession("none");
  advanceMain(config.root, remote, "main 1");
  advanceMain(config.root, remote, "main 2");
  // The agent moves onto the newer base and leaves it there: the checkout
  // holds exactly origin/main, two commits past the session's base.
  git(config.cwd, ["fetch", "origin", "main"]);
  git(config.cwd, ["reset", "--hard", "origin/main"]);
  let facts = await readGitFacts(config);
  assert.equal(facts.unpushedCommits, 0);
  assert.deepEqual(undeliveredFacts(facts, config), []);

  // Its own commit on top is still undelivered.
  git(config.cwd, ["commit", "--allow-empty", "-m", "agent fix"]);
  assert.equal((await readGitFacts(config)).unpushedCommits, 1);

  // main moves on after the agent's last fetch: the checkout's origin/main
  // still names the base commits it already has.
  const head = advanceMain(config.root, remote, "main 3");
  assert.equal((await readGitFacts(config)).unpushedCommits, 1);

  // With no origin/main to go by, the live head counts once the checkout
  // has it.
  git(config.cwd, ["fetch", remote, head]);
  git(config.cwd, ["update-ref", "-d", "refs/remotes/origin/main"]);
  facts = await readGitFacts(config);
  assert.equal(facts.unpushedCommits, 1);
  assert.deepEqual(undeliveredFacts(facts, config), [
    "1 local commit is not on origin/bex-agent/ags-test",
  ]);
});

test("a steering turn's pushed commits count as delivered when an earlier turn opened the PR", async () => {
  const { config, promptsLog } = await repoSession("push-no-pr");
  config.existingPrUrl = "https://github.com/acme/widgets/pull/7";
  config.existingPrNumber = 7;
  const result = await runHeadlessTurn(
    config,
    childEnv(config),
    new UIMessageStreamHub(),
  );
  assert.equal((await promptsSent(promptsLog)).length, 1);
  assert.equal(result.git?.prRecorded, true);
  assert.equal(result.git?.prUrl, "https://github.com/acme/widgets/pull/7");
  assert.equal(result.git?.prNumber, 7);
});

// w10/052: once the pull request an earlier turn opened is merged or closed,
// the PR tool opens a new one for new pushes, so it no longer stands in for
// them; a turn that pushed nothing still counts it.
test("an earlier turn's merged or closed pull request does not cover this turn's pushes", async () => {
  for (const state of ["merged", "closed"] as const) {
    const { config } = await repoSession("none");
    await writeFile(path.join(config.cwd, "earlier.txt"), "earlier\n");
    git(config.cwd, ["add", "earlier.txt"]);
    git(config.cwd, ["commit", "-m", "an earlier turn's change"]);
    git(config.cwd, ["push", "origin", `HEAD:${branch}`]);
    // This turn's setup finds the branch the earlier turn left on GitHub.
    await ensureRepo(config);
    config.existingPrUrl = "https://github.com/acme/widgets/pull/7";
    config.existingPrNumber = 7;
    config.existingPrState = state;
    let facts = await readGitFacts(config);
    assert.equal(facts.prRecorded, true, state);
    assert.equal(facts.prNumber, 7, state);
    assert.deepEqual(undeliveredFacts(facts, config), [], state);

    await writeFile(path.join(config.cwd, "later.txt"), "later\n");
    git(config.cwd, ["add", "later.txt"]);
    git(config.cwd, ["commit", "-m", "this turn's change"]);
    git(config.cwd, ["push", "origin", `HEAD:${branch}`]);
    facts = await readGitFacts(config);
    assert.equal(facts.prRecorded, false, state);
    assert.equal(facts.prNumber, null, state);
    assert.deepEqual(
      undeliveredFacts(facts, config),
      [
        "origin/bex-agent/ags-test has pushed commits but no pull request was recorded",
      ],
      state,
    );
    // An open one takes them.
    config.existingPrState = "open";
    assert.equal((await readGitFacts(config)).prRecorded, true, state);
  }
});

test("a takeover that pushed but did not bring its pull request up to date is nudged", async () => {
  // The session branch started from the pull request's branch (here main);
  // pushing it alone leaves the pull request without the commits.
  const { config, remote, promptsLog } = await repoSession("push-no-pr");
  config.existingPrUrl = "https://github.com/acme/widgets/pull/7";
  config.existingPrNumber = 7;
  config.prTakeover = true;
  const result = await runHeadlessTurn(
    config,
    childEnv(config),
    new UIMessageStreamHub(),
  );
  const sent = await promptsSent(promptsLog);
  assert.equal(sent.length, 2);
  assert.match(
    sent[1],
    /pull request #7 does not have the commits pushed to origin\/bex-agent\/ags-test yet\. Commit, push with `git push origin HEAD:bex-agent\/ags-test` and bring the pull request up to date with `open_or_update_draft_pr`, or explain why not\.$/,
  );
  assert.equal(result.git?.prBehind, true);
  // Once the pull request's branch has the pushed head, nothing is missing.
  git(remote, ["update-ref", "refs/heads/main", remoteBranch(remote)]);
  const facts = await readGitFacts(config);
  assert.equal(facts.prBehind, false);
  assert.deepEqual(undeliveredFacts(facts, config), []);
});

// ADR047 D11: a session that reviews a pull request can push nothing, so its
// scratch edits are not undelivered work; its review is, on its first turn.
test("a review session owes its review and nothing else, with one nudge", async () => {
  const reviewNumber = 7;
  for (const [mode, prompts, undelivered] of [
    ["first", 1, []],
    ["on-reminder", 2, []],
    ["never", 2, ["no review was posted on pull request #7"]],
  ] as const) {
    const { config, remote, promptsLog } = await repoSession("dirty");
    config.reviewPrNumber = reviewNumber;
    config.agentEnv.ACP_FIXTURE_REVIEW = mode;
    // A record an earlier turn left is not this turn's review.
    await writeFile(config.reviewRecordPath, '{"url":"stale","number":7}');
    const result = await runHeadlessTurn(
      config,
      childEnv(config),
      new UIMessageStreamHub(),
    );
    const sent = await promptsSent(promptsLog);
    assert.equal(sent.length, prompts, mode);
    if (prompts === 2)
      assert.equal(
        sent[1],
        "Your review is not posted yet. Call `submit_pull_request_review` with your summary and findings, or explain why not.",
      );
    assert.deepEqual(result.git?.undelivered, undelivered, mode);
    assert.equal(result.git?.dirty, false);
    assert.equal(remoteBranch(remote), "", "nothing was pushed");
  }
  // A later message may only ask about a finding: no review is owed.
  const { config, promptsLog } = await repoSession("dirty");
  config.reviewPrNumber = reviewNumber;
  config.turn = 2;
  const later = await runHeadlessTurn(
    config,
    childEnv(config),
    new UIMessageStreamHub(),
  );
  assert.equal((await promptsSent(promptsLog)).length, 1);
  assert.deepEqual(later.git?.undelivered, []);
});

// w10/m538: GitHub may delete a branch once its pull request merges. The
// merged work is delivered, so counting it against the setup-time base
// would ask the agent to push it again.
test("work merged by merge_pull_request counts as delivered after GitHub deletes the branch", async () => {
  const { config, remote } = await repoSession("none");
  await writeFile(path.join(config.cwd, "merged.txt"), "merged\n");
  git(config.cwd, ["add", "merged.txt"]);
  git(config.cwd, ["commit", "-m", "merged change"]);
  git(config.cwd, ["push", "origin", `HEAD:${branch}`]);
  const head = git(config.cwd, ["rev-parse", "HEAD"]);
  git(remote, ["update-ref", "-d", `refs/heads/${branch}`]);
  await writeFile(
    config.prRecordPath,
    JSON.stringify({
      url: "https://github.com/acme/widgets/pull/7",
      number: 7,
      headSha: head,
    }),
  );
  const unmerged = await readGitFacts(config);
  assert.equal(
    unmerged.unpushedCommits,
    1,
    "without the merge record the commit reads as unpushed",
  );

  await writeFile(
    config.prRecordPath,
    JSON.stringify({
      url: "https://github.com/acme/widgets/pull/7",
      number: 7,
      headSha: head,
      merged: true,
      mergeSha: "f".repeat(40),
    }),
  );
  const facts = await readGitFacts(config);
  assert.equal(facts.remoteHead, "");
  assert.equal(facts.unpushedCommits, 0);
  assert.deepEqual(undeliveredFacts(facts, config), []);

  // A commit made after the merge is still undelivered.
  await writeFile(path.join(config.cwd, "later.txt"), "later\n");
  git(config.cwd, ["add", "later.txt"]);
  git(config.cwd, ["commit", "-m", "after the merge"]);
  assert.equal((await readGitFacts(config)).unpushedCommits, 1);
});

// w22/m1172: the session's checkout is a partial clone, where git would
// fetch a commit it lacks, with all of its history, to answer whether it has
// it. A base branch that moved during the turn is the common case.
test("the delivery check of a partial clone reads origin's heads and fetches nothing", async (t) => {
  const { root, remote, server, cwd, repoUrl } = await httpRemote(t);
  const config = await tempConfig({
    deliver: true,
    branch,
    baseBranch: "main",
  });
  config.cwd = cwd;
  config.repoUrl = repoUrl;
  await ensureRepo(config);
  await writeFile(path.join(cwd, "fix.txt"), "the agent's fix\n");
  git(cwd, ["add", "fix.txt"]);
  git(cwd, ["commit", "-q", "-m", "agent fix"]);
  const moved = await pushToRemote(root, remote, "main", {
    "other.txt": "a change during the turn\n",
  });
  server.requests.length = 0;
  const facts = await readGitFacts(config);
  assert.equal(facts.unpushedCommits, 1);
  // One ls-remote for the session branch and one for the base.
  assert.equal(server.connections(), 2, server.requests.join(", "));
  assert.equal(await hasCommit(cwd, moved), false);
});
