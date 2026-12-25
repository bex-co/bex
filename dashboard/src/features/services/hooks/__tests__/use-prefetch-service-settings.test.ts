import { beforeEach, describe, expect, it, vi } from "vitest";
import { renderHook, waitFor } from "@testing-library/react";
import { ServerActionsDocument, ServerDocument } from "@/graphql/definitions";
import { usePrefetchServiceSettings } from "../use-prefetch-service-settings";

const query = vi.fn();
vi.mock("@apollo/client/react", () => ({
  useApolloClient: () => ({ query }),
}));

const asked = () =>
  query.mock.calls.filter(
    ([options]) => options.query === ServerActionsDocument,
  );

beforeEach(() => {
  query.mockReset().mockImplementation(async (options: { query: unknown }) =>
    options.query === ServerDocument
      ? {
          data: {
            server: {
              id: "srv-static",
              ownerId: "tea-owner",
              type: "static_site",
              repo: null,
            },
          },
        }
      : { data: { serverActions: [] } },
  );
});

// A static site's pages ask no serverActions of their own, and the service
// list's rows no longer ask until a menu opens (w22/135): the static site's
// page reads the decisions its Settings frame draws Networking's card from.
describe("usePrefetchServiceSettings (w22/135)", () => {
  it("reads a static site's Settings decisions once while its pages stay open", async () => {
    const { rerender } = renderHook(
      ({ id }: { id: string | null }) => usePrefetchServiceSettings(id),
      { initialProps: { id: "srv-static" } },
    );
    await waitFor(() => expect(asked()).toHaveLength(1));
    expect(asked()[0][0]).toMatchObject({
      variables: { id: "srv-static", ownerId: "tea-owner" },
      fetchPolicy: "cache-first",
    });

    rerender({ id: "srv-static" });
    await Promise.resolve();
    expect(asked()).toHaveLength(1);
  });

  it("asks nothing before the service has loaded", async () => {
    renderHook(() => usePrefetchServiceSettings(null));
    await Promise.resolve();
    expect(query).not.toHaveBeenCalled();
  });
});
