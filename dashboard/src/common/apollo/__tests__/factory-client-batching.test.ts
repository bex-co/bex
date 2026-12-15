import { afterEach, describe, expect, it, vi } from "vitest";
import {
  ReposDocument,
  AgentEnvironmentDocument,
  AgentSessionCapabilitiesDocument,
  AgentSessionsDocument,
  BillingReadinessDocument,
  DatabaseInstanceTypesDocument,
  ProjectsDocument,
  WorkspaceBillingInfoDocument,
} from "@/graphql/definitions";

// The browser client batches simultaneous reads into one POST (w4/m100 t002).
// A read marked `unbatched` goes in a request of its own, so it lands without
// waiting for its batch's slowest member: a create page's plan catalog, which
// the page's loading frame reads from the cache (w1/182). A read that waits on
// Stripe always goes alone, so it never holds a page's chrome or content
// (w22/m1090).
afterEach(() => {
  vi.unstubAllGlobals();
  vi.resetModules();
});

const answers: Record<string, unknown> = {
  Repos: { repos: [] },
  AgentSessionCapabilities: { agentSessionCapabilities: null },
  AgentEnvironment: { agentEnvironment: null },
  AgentSessions: { agentSessions: [] },
  Projects: { projects: [] },
  DatabaseInstanceTypes: { databaseInstanceTypes: [] },
  BillingReadiness: { workspaceBillingReadiness: null },
  WorkspaceBillingInfo: { workspaceBillingInfo: null },
};

type Client = Awaited<
  ReturnType<typeof import("../factory.client").createApolloCsrClient>
>;

/** The operation names of each POST the reads sent, in order. */
async function requestsFor(reads: (client: Client) => Promise<unknown>[]) {
  const bodies: unknown[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (_url: string, init: RequestInit) => {
      const body = JSON.parse(String(init.body));
      bodies.push(body);
      const answer = (operationName: string) => ({
        data: answers[operationName],
      });
      return new Response(
        JSON.stringify(
          Array.isArray(body)
            ? body.map((op) => answer(op.operationName))
            : answer(body.operationName),
        ),
        { headers: { "content-type": "application/json" } },
      );
    }),
  );
  const { createApolloCsrClient } = await import("../factory.client");
  await Promise.all(reads(createApolloCsrClient()));
  return bodies.map((body) =>
    (Array.isArray(body) ? body : [body]).map(
      (op: { operationName: string }) => op.operationName,
    ),
  );
}

function pageReads(catalogContext?: Record<string, unknown>) {
  return (client: Client) => [
    client.query({
      query: DatabaseInstanceTypesDocument,
      fetchPolicy: "network-only",
      context: catalogContext,
    }),
    client.query({
      query: ProjectsDocument,
      variables: { ownerId: "tea-1" },
      fetchPolicy: "network-only",
    }),
  ];
}

describe("the browser client's batching", () => {
  it("batches simultaneous reads", async () => {
    expect(await requestsFor(pageReads())).toEqual([
      ["DatabaseInstanceTypes", "Projects"],
    ]);
  });

  it("sends an unbatched read alone", async () => {
    const requests = await requestsFor(pageReads({ unbatched: true }));
    expect(requests).toHaveLength(2);
    expect(requests).toEqual(
      expect.arrayContaining([["DatabaseInstanceTypes"], ["Projects"]]),
    );
  });

  it("keeps GitHub repo inventory out of the composer and sidebar batch", async () => {
    const variables = { ownerId: "tea-1" };
    const requests = await requestsFor((client) => [
      client.query({ query: ReposDocument, variables }),
      client.query({ query: AgentSessionCapabilitiesDocument, variables }),
      client.query({ query: AgentEnvironmentDocument, variables }),
      client.query({ query: AgentSessionsDocument, variables }),
    ]);
    expect(requests).toHaveLength(2);
    expect(requests).toEqual(
      expect.arrayContaining([
        ["Repos"],
        ["AgentSessionCapabilities", "AgentEnvironment", "AgentSessions"],
      ]),
    );
  });

  it("sends each Stripe read alone, unasked, while the page's reads still batch", async () => {
    const requests = await requestsFor((client) => [
      client.query({
        query: BillingReadinessDocument,
        variables: { workspaceId: "tea-1" },
        fetchPolicy: "network-only",
      }),
      ...pageReads()(client),
      client.query({
        query: WorkspaceBillingInfoDocument,
        variables: { workspaceId: "tea-1" },
        fetchPolicy: "network-only",
      }),
    ]);
    expect(requests).toHaveLength(3);
    expect(requests).toEqual(
      expect.arrayContaining([
        ["BillingReadiness"],
        ["WorkspaceBillingInfo"],
        ["DatabaseInstanceTypes", "Projects"],
      ]),
    );
  });
});
