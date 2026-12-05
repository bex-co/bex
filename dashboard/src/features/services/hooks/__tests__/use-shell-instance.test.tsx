import { afterEach, describe, expect, it, vi } from "vitest";
import type { ReactNode } from "react";
import { act, renderHook, waitFor } from "@testing-library/react";
import { ApolloClient, InMemoryCache } from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import { MockLink } from "@apollo/client/testing";
import { apolloDefaultOptions } from "@/common/apollo/default-options";
import { ServiceInstancesDocument } from "@/graphql/definitions";
import {
  SHOWN_RELIST_COOLDOWN_MS,
  useShellInstance,
} from "../use-shell-instance";

vi.mock("sonner", () => ({ toast: { info: vi.fn() } }));

const read = (...ids: string[]): MockLink.MockedResponse => ({
  request: { query: ServiceInstancesDocument, variables: { id: "srv-a" } },
  result: {
    data: {
      serviceInstances: ids.map((id) => ({
        __typename: "ServiceInstance" as const,
        id,
        createdAt: "2026-11-30T00:00:00Z",
        acceptsShell: true,
      })),
    },
  },
});

/** The hook over a real Apollo client, with what each render showed: the
 *  instance, "none" (a shell that names none opens) or "waiting". */
function setup(mocks: MockLink.MockedResponse[]) {
  const shown: string[] = [];
  const client = new ApolloClient({
    cache: new InMemoryCache(),
    link: new MockLink(mocks),
    defaultOptions: apolloDefaultOptions,
  });
  const view = renderHook(
    () => {
      const instance = useShellInstance({
        serviceId: "srv-a",
        param: undefined,
        skip: false,
        announce: true,
        onParamChange: () => {},
      });
      const now =
        instance.instances === null ? "waiting" : (instance.selected ?? "none");
      if (shown.at(-1) !== now) shown.push(now);
      return instance;
    },
    {
      wrapper: ({ children }: { children: ReactNode }) => (
        <ApolloProvider client={client}>{children}</ApolloProvider>
      ),
    },
  );
  return { ...view, shown };
}

describe("useShellInstance over a real client (w1/m691)", () => {
  // A deploy replaced the only instance. A shell that named none in between
  // would open, and then be closed for the new instance's.
  it("goes from a gone last instance to the new one with no unnamed shell between", async () => {
    const { result, shown } = setup([read("srv-a-old"), read("srv-a-new")]);
    await waitFor(() => expect(result.current.selected).toBe("srv-a-old"));
    act(() => result.current.drop("srv-a-old"));
    expect(result.current.instances).toBeNull();
    await waitFor(() => expect(result.current.selected).toBe("srv-a-new"));
    expect(shown).toEqual(["waiting", "srv-a-old", "waiting", "srv-a-new"]);
  });

  // The same list again changes no data, so the client reports nothing new.
  it("stops waiting when the new list is the old one", async () => {
    const { result, shown } = setup([read("srv-a-old"), read("srv-a-old")]);
    await waitFor(() => expect(result.current.selected).toBe("srv-a-old"));
    act(() => result.current.drop("srv-a-old"));
    await waitFor(() => expect(result.current.instances).toEqual([]));
    expect(shown).toEqual(["waiting", "srv-a-old", "waiting", "none"]);
  });

  // A deploy replaced every instance: the second is found gone while the
  // first one's read is still out, and that read answers the old list.
  it("waits for a read of its own when two are found gone together", async () => {
    const { result, shown } = setup([
      read("srv-a-one", "srv-a-two"),
      { ...read("srv-a-one", "srv-a-two"), delay: 40 },
      read("srv-a-new"),
    ]);
    await waitFor(() => expect(result.current.selected).toBe("srv-a-one"));
    act(() => result.current.drop("srv-a-one"));
    expect(result.current.selected).toBe("srv-a-two");
    act(() => result.current.drop("srv-a-two"));
    await waitFor(() => expect(result.current.selected).toBe("srv-a-new"));
    expect(shown).toEqual([
      "waiting",
      "srv-a-one",
      "srv-a-two",
      "waiting",
      "srv-a-new",
    ]);
  });

  it("stops waiting when the new list cannot be read", async () => {
    const { result } = setup([
      read("srv-a-old"),
      { ...read(), result: undefined, error: new TypeError("offline") },
    ]);
    await waitFor(() => expect(result.current.selected).toBe("srv-a-old"));
    act(() => result.current.drop("srv-a-old"));
    await waitFor(() => expect(result.current.instances).toEqual([]));
  });
});

// w1/199, docs/render-artifacts/shell-page.md § The list: Render's Shell reads
// its list on load, when the picker opens, after an instance is found gone and
// when the tab is shown again, at most once every 30 seconds. It is not polled.
describe("when useShellInstance reads its list (w1/199)", () => {
  afterEach(() => {
    vi.useRealTimers();
    vi.restoreAllMocks();
  });

  const shown = () =>
    act(async () => {
      document.dispatchEvent(new Event("visibilitychange"));
      await vi.advanceTimersByTimeAsync(10);
    });
  const wait = (ms: number) =>
    act(async () => {
      await vi.advanceTimersByTimeAsync(ms);
    });

  it("reads it again only when the tab is shown, at most once every 30 seconds", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const visibility = vi.spyOn(document, "visibilityState", "get");
    visibility.mockReturnValue("visible");
    // Each read takes the next list: one the page has no reason to make
    // would show the next one early.
    const { result } = setup([
      read("srv-a-one"),
      read("srv-a-one", "srv-a-two"),
      read("srv-a-three"),
    ]);
    await waitFor(() =>
      expect(result.current.instances).toEqual(["srv-a-one"]),
    );

    // Shown again before 30 seconds have passed since the page opened.
    await wait(10_000);
    await shown();
    expect(result.current.instances).toEqual(["srv-a-one"]);

    // A minute on, with no poll in between.
    await wait(60_000);
    expect(result.current.instances).toEqual(["srv-a-one"]);

    // A hidden tab reads nothing.
    visibility.mockReturnValue("hidden");
    await shown();
    expect(result.current.instances).toEqual(["srv-a-one"]);

    visibility.mockReturnValue("visible");
    await shown();
    await waitFor(() =>
      expect(result.current.instances).toEqual(["srv-a-one", "srv-a-two"]),
    );

    // Not again within 30 seconds of that read.
    await wait(SHOWN_RELIST_COOLDOWN_MS - 1_000);
    await shown();
    expect(result.current.instances).toEqual(["srv-a-one", "srv-a-two"]);

    await wait(1_000);
    await shown();
    await waitFor(() =>
      expect(result.current.instances).toEqual(["srv-a-three"]),
    );
  });
});
