import { describe, expect, it } from "vitest";
import type { ReactNode } from "react";
import { act, renderHook, waitFor } from "@testing-library/react";
import { ApolloClient, InMemoryCache } from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import { MockLink } from "@apollo/client/testing";
import { apolloDefaultOptions } from "@/common/apollo/default-options";
import { ServiceInstancesDocument } from "@/graphql/definitions";
import { useServiceInstances } from "../use-service-instances";

const instance = (id: string, acceptsShell = true) => ({
  __typename: "ServiceInstance" as const,
  id,
  createdAt: "2026-11-30T00:00:00Z",
  acceptsShell,
});

type Result = MockLink.MockedResponse["result"];

const read = (id: string, result: Result): MockLink.MockedResponse => ({
  request: { query: ServiceInstancesDocument, variables: { id } },
  result,
});

function setup(
  mocks: MockLink.MockedResponse[],
  initialProps: { id: string; skip?: boolean } = { id: "srv-a" },
) {
  const client = new ApolloClient({
    cache: new InMemoryCache(),
    link: new MockLink(mocks),
    defaultOptions: apolloDefaultOptions,
  });
  return renderHook(
    ({ id, skip }: { id: string; skip?: boolean }) =>
      useServiceInstances(id, { skip }),
    {
      initialProps,
      wrapper: ({ children }: { children: ReactNode }) => (
        <ApolloProvider client={client}>{children}</ApolloProvider>
      ),
    },
  );
}

const ids = (list: { id: string }[]) => list.map(({ id }) => id);

describe("useServiceInstances (w1/m691)", () => {
  it("offers only the instances a shell opens on, in the list's order", async () => {
    const { result } = setup([
      read("srv-a", {
        data: {
          serviceInstances: [
            instance("srv-a-new", false),
            instance("srv-a-up1"),
            instance("srv-a-up2"),
          ],
        },
      }),
    ]);
    expect(result.current.answered).toBe(false);
    await waitFor(() => expect(result.current.answered).toBe(true));
    expect(ids(result.current.instances)).toEqual(["srv-a-up1", "srv-a-up2"]);
    expect(ids(result.current.listed)).toEqual([
      "srv-a-new",
      "srv-a-up1",
      "srv-a-up2",
    ]);
  });

  // A Shell's open session is on one of these: a failed poll must not make
  // them look gone, however it fails and however often.
  it("keeps the last list through reads that fail", async () => {
    const { result } = setup([
      read("srv-a", { data: { serviceInstances: [instance("srv-a-up1")] } }),
      read("srv-a", {
        data: { serviceInstances: null },
        errors: [{ message: "deploys unreadable" }],
      }),
      read("srv-a", {
        data: { serviceInstances: null },
        errors: [{ message: "still unreadable" }],
      }),
      read("srv-a", { data: { serviceInstances: [] } }),
    ]);
    await waitFor(() =>
      expect(ids(result.current.instances)).toEqual(["srv-a-up1"]),
    );
    for (let failed = 0; failed < 2; failed++) {
      await act(async () => {
        await result.current.refetch().catch(() => undefined);
      });
      expect(ids(result.current.instances)).toEqual(["srv-a-up1"]);
      expect(result.current.answered).toBe(true);
    }
    // An answer that there are none is not a failure.
    await act(async () => {
      await result.current.refetch();
    });
    expect(result.current.instances).toEqual([]);
  });

  it("has answered once the first read failed, with no instances", async () => {
    const { result } = setup([
      { ...read("srv-a", undefined), error: new TypeError("Failed to fetch") },
    ]);
    await waitFor(() => expect(result.current.answered).toBe(true));
    expect(result.current.instances).toEqual([]);
  });

  it("never shows one service's instances as another's", async () => {
    const { result, rerender } = setup([
      read("srv-a", { data: { serviceInstances: [instance("srv-a-up1")] } }),
      read("srv-b", { data: { serviceInstances: [instance("srv-b-up1")] } }),
    ]);
    await waitFor(() => expect(result.current.answered).toBe(true));
    rerender({ id: "srv-b" });
    expect(result.current.instances).toEqual([]);
    expect(result.current.answered).toBe(false);
    await waitFor(() =>
      expect(ids(result.current.instances)).toEqual(["srv-b-up1"]),
    );
  });

  // A new array for the same list, as a stubbed or rewritten cache can hand
  // over on every render, is no change.
  it("keeps the same list for another array of the same instances", async () => {
    const { result, rerender } = setup([
      read("srv-a", { data: { serviceInstances: [instance("srv-a-up1")] } }),
      read("srv-a", { data: { serviceInstances: [instance("srv-a-up1")] } }),
      read("srv-a", {
        data: { serviceInstances: [instance("srv-a-up1", false)] },
      }),
    ]);
    await waitFor(() => expect(result.current.answered).toBe(true));
    const { listed, instances } = result.current;
    await act(async () => {
      await result.current.refetch();
    });
    rerender({ id: "srv-a" });
    expect(result.current.listed).toBe(listed);
    expect(result.current.instances).toBe(instances);
    // One that stops accepting a shell is a change.
    await act(async () => {
      await result.current.refetch();
    });
    expect(result.current.instances).toEqual([]);
    expect(ids(result.current.listed)).toEqual(["srv-a-up1"]);
  });

  it("answers nothing while skipped", () => {
    const { result } = setup([], { id: "srv-a", skip: true });
    expect(result.current.answered).toBe(false);
    expect(result.current.instances).toEqual([]);
  });
});
