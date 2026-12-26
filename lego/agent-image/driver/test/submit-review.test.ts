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
import { mkdtemp, readFile } from "node:fs/promises";
import { createServer } from "node:http";
import type { AddressInfo } from "node:net";
import { tmpdir } from "node:os";
import path from "node:path";
import test, { type TestContext } from "node:test";
import { bexMcpServers } from "../src/acp.js";
import { reviewStatus } from "../src/delivery-check.js";
import { availableTools, handleMessage } from "../src/mcp-bex.js";
import { submitReview } from "../src/submit-review.js";

const verb = "/git/bnM/c2lk/cmVwbw/YnJhbmNo/pull-request/review";
const posted = {
  url: "https://github.com/acme/widgets/pull/7#pullrequestreview-1",
  number: 7,
};

// reviewSession is what a session that reviews pull request 7 hands its bex
// MCP server, with a gateway that answers its review verb.
async function reviewSession(
  t: TestContext,
  answer: { status: number; body: unknown },
) {
  const requests: { url?: string; body: any }[] = [];
  const http = createServer(async (request, response) => {
    const chunks: Buffer[] = [];
    for await (const chunk of request) chunks.push(chunk as Buffer);
    requests.push({
      url: request.url,
      body: JSON.parse(Buffer.concat(chunks).toString("utf8")),
    });
    response.writeHead(answer.status, { "content-type": "application/json" });
    response.end(JSON.stringify(answer.body));
  });
  await new Promise<void>((resolve) => http.listen(0, "127.0.0.1", resolve));
  t.after(() => new Promise<void>((resolve) => http.close(() => resolve())));
  const origin = `http://127.0.0.1:${(http.address() as AddressInfo).port}`;
  const dir = await mkdtemp(path.join(tmpdir(), "bex-review-"));
  const [server] = bexMcpServers({
    deliver: true,
    repoUrl: `${origin}${verb.replace("/pull-request/review", "/")}`,
    prRecordPath: path.join(dir, "pull-request.json"),
    reviewRecordPath: path.join(dir, "review.json"),
    reviewPrNumber: 7,
    deliveryBaseline: { baseOid: "c".repeat(40) } as never,
    shareUrl: "",
  });
  const env: NodeJS.ProcessEnv = Object.fromEntries(
    server.env.map(({ name, value }) => [name, value]),
  );
  return { requests, env, record: path.join(dir, "review.json") };
}

// owed is what a turn that owes its review still has to post.
async function owed(record: string): Promise<string[]> {
  const status = await reviewStatus(
    { reviewPrNumber: 7, reviewRecordPath: record, baseBranch: "" },
    true,
  );
  return status.undelivered;
}

test("a review session posts its review on the checked-out commit and records it", async (t) => {
  const { requests, env, record } = await reviewSession(t, {
    status: 200,
    body: posted,
  });
  // In place of every tool that opens, comments on or merges a pull request.
  assert.deepEqual(
    availableTools(env).map((tool) => tool.name),
    ["submit_pull_request_review"],
  );
  assert.equal((await owed(record)).length, 1);
  const comments = [{ path: "a.go", line: 3, body: "nil user panics" }];
  const reply = await handleMessage(
    {
      jsonrpc: "2.0",
      id: 1,
      method: "tools/call",
      params: {
        name: "submit_pull_request_review",
        arguments: { body: "One bug.", comments },
      },
    },
    env,
  );
  const result = (reply as { result: any }).result;
  assert.equal(result.isError, false);
  assert.deepEqual(result.structuredContent, posted);
  assert.deepEqual(requests, [
    {
      url: verb,
      body: { commitSha: "c".repeat(40), body: "One bug.", comments },
    },
  ]);
  assert.deepEqual(JSON.parse(await readFile(record, "utf8")), posted);
  assert.deepEqual(await owed(record), []);
});

test("a fork's review names the fetched commit, not the checked-out one", () => {
  const [server] = bexMcpServers({
    deliver: true,
    repoUrl: "http://gw/git/x",
    prRecordPath: "/run/pr.json",
    reviewPrNumber: 7,
    reviewCommit: "d".repeat(40),
    deliveryBaseline: { baseOid: "c".repeat(40) } as never,
    shareUrl: "",
  });
  assert.equal(
    server.env.find(({ name }) => name === "BEX_REVIEW_COMMIT")?.value,
    "d".repeat(40),
  );
});

test("a refused review reaches the agent as the gateway said it and is not recorded", async (t) => {
  const refusal = {
    code: "invalid_request",
    message: "GitHub said: Line could not be resolved",
    hint: "Fix the comment the message names.",
  };
  const { requests, env, record } = await reviewSession(t, {
    status: 422,
    body: { error: refusal },
  });
  const outcome = await submitReview({ body: "One bug." }, env);
  assert.ok(!outcome.ok);
  assert.equal(outcome.error.code, refusal.code);
  assert.match(JSON.stringify(outcome.error), /Line could not be resolved/);
  assert.equal((await owed(record)).length, 1);
  // Without a summary, or with an argument that names another pull request,
  // nothing is sent.
  for (const args of [
    undefined,
    {},
    { body: " " },
    { body: "b", number: 8 },
    { body: "b", event: "APPROVE" },
    { body: "b", comments: "x" },
  ]) {
    const refused = await submitReview(args, env);
    assert.equal(!refused.ok && refused.error.code, "invalid_request");
  }
  assert.equal(requests.length, 1);
});
