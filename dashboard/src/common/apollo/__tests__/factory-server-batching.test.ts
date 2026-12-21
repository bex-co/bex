import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  BillingReadinessDocument,
  DatabaseInstanceTypesDocument,
  ProjectsDocument,
} from "@/graphql/definitions";
import { overviewLoader } from "@/features/projects/lib/overview-route";

// w36/m1147: a server render's reads that start together share one POST, as
// the browser's do (w4/m100 t002): bex-api admits and authenticates each HTTP
// request once, a Kratos whoami and a rate-limit row lock apiece.
const incoming: Record<string, string> = {
  cookie: "ory_kratos_session=abc",
  "user-agent": "Mozilla/5.0 Chrome/131.0.0.0",
  "true-client-ip": "198.51.100.23",
};
vi.mock("@tanstack/react-start/server", () => ({
  getRequestHeader: (name: string) => incoming[name],
}));

import { createApolloSsrClient } from "../factory.server";

interface Post {
  operations: string[];
  headers: Headers;
}

let posts: Post[];

beforeEach(() => {
  posts = [];
  // The DEV-only logging link narrates every operation.
  vi.spyOn(console, "log").mockImplementation(() => {});
  vi.stubGlobal(
    "fetch",
    vi.fn(async (_url: string, init: RequestInit) => {
      const body = JSON.parse(String(init.body));
      const operations = (Array.isArray(body) ? body : [body]).map(
        (op: { operationName: string }) => op.operationName,
      );
      posts.push({ operations, headers: new Headers(init.headers) });
      const answer = { data: null };
      return new Response(
        JSON.stringify(Array.isArray(body) ? body.map(() => answer) : answer),
        { headers: { "content-type": "application/json" } },
      );
    }),
  );
});

afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  vi.useRealTimers();
});

describe("the SSR client's batching", () => {
  it("sends the overview loader's five reads as one POST carrying the browser's headers", async () => {
    await overviewLoader({
      context: { client: createApolloSsrClient(), workspaceId: "tea-1" },
      cause: "enter",
    });
    expect(posts.map((post) => post.operations)).toEqual([
      ["Services", "Projects", "Databases", "KeyValues", "SandboxGroups"],
    ]);
    const [{ headers }] = posts;
    expect(headers.get("cookie")).toBe(incoming.cookie);
    expect(headers.get("user-agent")).toBe(incoming["user-agent"]);
    expect(headers.get("true-client-ip")).toBe(incoming["true-client-ip"]);
  });

  it("sends an unbatched read, a Stripe read and a read with its own signal alone", async () => {
    const client = createApolloSsrClient();
    const variables = { ownerId: "tea-1" };
    await Promise.all([
      client.query({ query: ProjectsDocument, variables }),
      client.query({
        query: DatabaseInstanceTypesDocument,
        context: { unbatched: true },
      }),
      client.query({
        query: BillingReadinessDocument,
        variables: { workspaceId: "tea-1" },
      }),
      client.query({
        query: ProjectsDocument,
        variables: { ownerId: "tea-2" },
        context: { fetchOptions: { signal: new AbortController().signal } },
      }),
    ]);
    expect(posts.map((post) => post.operations)).toHaveLength(4);
    for (const { headers } of posts) {
      expect(headers.get("cookie")).toBe(incoming.cookie);
    }
  });

  it("holds a lone read for the shortest timer, not the browser's 10ms", async () => {
    vi.useFakeTimers();
    const read = createApolloSsrClient().query({
      query: ProjectsDocument,
      variables: { ownerId: "tea-1" },
    });
    await vi.advanceTimersByTimeAsync(1);
    expect(posts.map((post) => post.operations)).toEqual([["Projects"]]);
    await read;
  });
});
