import { describe, expect, it, vi } from "vitest";
import { ServerActionsDocument, ServerDocument } from "@/graphql/definitions";
import type { RouterContext } from "@/common/types/router-context";
import { prefetchServiceSettings } from "../service-settings-prefetch";

function clientFor(server: unknown, actions?: () => Promise<unknown>) {
  const query = vi.fn(async (options: { query: unknown }) =>
    options.query === ServerDocument
      ? { data: { server } }
      : (actions?.() ?? { data: { serverActions: [] } }),
  );
  return { query, client: { query } as unknown as RouterContext["client"] };
}
const service = (type: string) => ({
  id: "srv-1",
  ownerId: "tea-owner",
  type,
  repo: null,
});

describe("prefetchServiceSettings (w1/302)", () => {
  it.each(["web_service", "static_site"])(
    "reads a %s's decisions in its own workspace",
    async (type) => {
      const { client, query } = clientFor(service(type));
      await prefetchServiceSettings(client, "srv-1");
      expect(query).toHaveBeenLastCalledWith({
        query: ServerActionsDocument,
        variables: { id: "srv-1", ownerId: "tea-owner" },
        fetchPolicy: "cache-first",
        errorPolicy: "none",
      });
    },
  );

  it.each([
    ["a type with neither section", service("background_worker")],
    ["a missing service", null],
  ])("asks nothing more for %s", async (_, server) => {
    const { client, query } = clientFor(server);
    await prefetchServiceSettings(client, "srv-1");
    expect(query).toHaveBeenCalledTimes(1);
  });

  it("never fails the navigation", async () => {
    const { client } = clientFor(service("web_service"), async () => {
      throw new Error("offline");
    });
    await expect(
      prefetchServiceSettings(client, "srv-1"),
    ).resolves.toBeUndefined();
  });
});
