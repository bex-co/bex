import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { ReactNode } from "react";
import { act, cleanup, renderHook } from "@testing-library/react";
import { ApolloClient, ApolloLink, InMemoryCache } from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import { Observable } from "rxjs";
import { useGroupSnapshots } from "../use-group-pages";

// w36/m1148: a live range re-anchors its start every minute, and each new
// start is a new question to bex-api. A hidden tab keeps its anchor, and
// showing it asks again only if a minute went by.

beforeEach(() => {
  // Apollo's own timeouts stay real; the range's minute clock is faked.
  vi.useFakeTimers({ toFake: ["setInterval", "clearInterval", "Date"] });
  vi.setSystemTime(new Date("2026-11-26T10:00:30.000Z"));
});
afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  vi.useRealTimers();
});

/** Every `createdAfter` the Snapshots page asks for; none is answered. */
function renderSnapshots() {
  const asked: string[] = [];
  const client = new ApolloClient({
    cache: new InMemoryCache(),
    link: new ApolloLink((operation) => {
      const input = operation.variables.input as { createdAfter: string };
      asked.push(input.createdAfter);
      return new Observable(() => {});
    }),
  });
  const wrapper = ({ children }: { children: ReactNode }) => (
    <ApolloProvider client={client}>{children}</ApolloProvider>
  );
  renderHook(
    () =>
      useGroupSnapshots({ groupId: "grp-a", ownerId: "tea-a", range: "1h" }),
    { wrapper },
  );
  return asked;
}

const settle = () =>
  act(() => new Promise((resolve) => setTimeout(resolve, 0)));

async function advance(ms: number) {
  act(() => vi.advanceTimersByTime(ms));
  await settle();
}

async function setHidden(hidden: boolean) {
  vi.spyOn(document, "hidden", "get").mockReturnValue(hidden);
  vi.spyOn(document, "visibilityState", "get").mockReturnValue(
    hidden ? "hidden" : "visible",
  );
  act(() => {
    document.dispatchEvent(new Event("visibilitychange"));
  });
  await settle();
}

describe("a live range's start in a hidden tab (w36/m1148)", () => {
  it("asks nothing new while hidden and re-anchors once shown", async () => {
    const asked = renderSnapshots();
    await settle();
    expect(asked).toEqual(["2026-11-26T09:00:00.000Z"]);
    await advance(60_000);
    expect(asked.at(-1)).toBe("2026-11-26T09:01:00.000Z");

    await setHidden(true);
    const whileHidden = asked.length;
    await advance(5 * 60_000);
    expect(asked).toHaveLength(whileHidden);

    await setHidden(false);
    expect(asked).toHaveLength(whileHidden + 1);
    expect(asked.at(-1)).toBe("2026-11-26T09:06:00.000Z");
  });

  it("asks nothing new across a brief alt-tab", async () => {
    const asked = renderSnapshots();
    await settle();
    await advance(10_000);
    await setHidden(true);
    await advance(5_000);
    await setHidden(false);
    expect(asked).toEqual(["2026-11-26T09:00:00.000Z"]);
    await advance(45_000);
    expect(asked.at(-1)).toBe("2026-11-26T09:01:00.000Z");
  });
});
