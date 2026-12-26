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

// submit_pull_request_review (ADR047 D11): a session a `/bex review` comment
// started hands its work back as one review with inline findings on the pull
// request it reviews. It posts {commitSha, body, comments} to the gateway's
// pull-request/review verb on the session's Pod-bound Git proxy path; the
// repository and pull request are fixed server-side from the session record,
// the review never approves or blocks, and a turn posts one. The commit is
// the pull request's head as this sandbox checked it out, or the commit of a
// fork's, which the platform fixes too. No secret is involved.

import { describeError } from "./errors.js";
import { writeJsonAtomic } from "./fs-util.js";
import {
  invalid,
  postPullRequestVerb,
  upstreamError,
  type Refused,
} from "./gateway.js";

export const submitReviewToolName = "submit_pull_request_review";
// The gateway's MaxPullRequestReviewComments: one value on both sides of the
// hop.
const maxReviewComments = 50;

export const submitReviewToolDefinition = {
  name: submitReviewToolName,
  title: "Post the pull request review",
  description:
    "Post your review of the pull request this session reviews: a summary and your findings as inline comments. " +
    "Call it once, when the review is complete; a turn posts one review. " +
    "It comments only: it never approves, requests changes or edits the pull request. " +
    "The repository, pull request and reviewed commit are fixed by the platform, and the bex footer is appended automatically. " +
    "If it answers invalid_request, fix the comment it names or move that finding into body, and call it again. " +
    "Report any other error to the user.",
  inputSchema: {
    type: "object",
    properties: {
      body: {
        type: "string",
        description:
          "The review's summary in Markdown: what you checked and the findings that belong to no single line. Say so plainly when you found no problem.",
      },
      comments: {
        type: "array",
        maxItems: maxReviewComments,
        description:
          "Findings on lines the pull request's diff shows, one comment each.",
        items: {
          type: "object",
          properties: {
            path: {
              type: "string",
              description: "The file, from the repository root.",
            },
            line: {
              type: "integer",
              minimum: 1,
              description:
                "The line the finding is on, or the last line of its range. It must be inside a hunk of the diff.",
            },
            startLine: {
              type: "integer",
              minimum: 1,
              description: "The first line of a range that ends at line.",
            },
            side: {
              type: "string",
              enum: ["RIGHT", "LEFT"],
              description:
                "RIGHT (the default) numbers lines in the new file, LEFT in the old one, for a removed line.",
            },
            body: {
              type: "string",
              description: "What is wrong, when it happens and how to fix it.",
            },
          },
          required: ["path", "line", "body"],
          additionalProperties: false,
        },
      },
    },
    required: ["body"],
    additionalProperties: false,
  },
  annotations: { openWorldHint: true },
};

export interface PostedReview {
  url: string;
  number: number;
}

export type ReviewOutcome = { ok: true; result: PostedReview } | Refused;

// submitReview sends the review as given: the gateway checks every field and
// names the one to fix (bex-api PullRequestReviewContent.Validate).
export async function submitReview(
  args: unknown,
  env: NodeJS.ProcessEnv = process.env,
): Promise<ReviewOutcome> {
  if (!args || typeof args !== "object" || Array.isArray(args)) {
    return invalid("arguments must be an object with body");
  }
  const { body, comments, ...unknown } = args as Record<string, unknown>;
  const [extra] = Object.keys(unknown);
  if (extra) return invalid(`unknown argument ${extra}`);
  if (typeof body !== "string" || !body.trim()) {
    return invalid("body is required");
  }
  if (comments !== undefined && !Array.isArray(comments)) {
    return invalid("comments must be an array");
  }
  const label = "pull-request review endpoint";
  const reply = await postPullRequestVerb(
    env.BEX_PR_REVIEW_ENDPOINT || "",
    label,
    {
      commitSha: env.BEX_REVIEW_COMMIT || "",
      body,
      ...(comments?.length ? { comments } : {}),
    },
  );
  if (!reply.ok) return reply;
  const { url, number } = reply.payload;
  if (typeof url !== "string" || !url || typeof number !== "number") {
    return upstreamError(`${label} returned an unexpected response`);
  }
  try {
    if (env.BEX_REVIEW_RECORD_PATH) {
      await writeJsonAtomic(env.BEX_REVIEW_RECORD_PATH, { url, number });
    }
  } catch (error) {
    // The review is posted either way; the record only spares the agent the
    // driver's reminder.
    process.stderr.write(
      `bex mcp: could not record the review: ${describeError(error)}\n`,
    );
  }
  return { ok: true, result: { url, number } };
}
