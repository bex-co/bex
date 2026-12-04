import { afterEach, describe, expect, it, vi } from "vitest";
import {
  DatabaseInstanceTypesDocument,
  ProjectsDocument,
} from "@/graphql/definitions";

// The browser client batches simultaneous reads into one POST (w4/m100 t002).
// A read marked `unbatched` goes in a request of its own, so it lands without
// waiting for its batch's slowest member: a create page's plan catalog, which
// the page's loading frame reads from the cache (w1/182).
afterEach(() => {
  vi.unstubAllGlobals();
  vi.resetModules();
});

async function requestsFor(catalogContext?: Record<string, unknown>) {
  const bodies: unknown[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (_url: string, init: RequestInit) => {
      const body = JSON.parse(String(init.body));
      bodies.push(body);
      const answer = (operationName: string) =>
        operationName === "Projects"
          ? { data: { projects: [] } }
          : { data: { databaseInstanceTypes: [] } };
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
  const client = createApolloCsrClient();
  await Promise.all([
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
  ]);
  return bodies.map((body) =>
    (Array.isArray(body) ? body : [body]).map(
      (op: { operationName: string }) => op.operationName,
    ),
  );
}

describe("the browser client's batching", () => {
  it("batches simultaneous reads", async () => {
    expect(await requestsFor()).toEqual([
      ["DatabaseInstanceTypes", "Projects"],
    ]);
  });

  it("sends an unbatched read alone", async () => {
    const requests = await requestsFor({ unbatched: true });
    expect(requests).toHaveLength(2);
    expect(requests).toEqual(
      expect.arrayContaining([["DatabaseInstanceTypes"], ["Projects"]]),
    );
  });
});
