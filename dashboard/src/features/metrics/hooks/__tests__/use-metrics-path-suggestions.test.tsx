import type { ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, renderHook } from "@testing-library/react";
import { ApolloClient, ApolloLink, InMemoryCache } from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import { Observable } from "rxjs";
import { apolloCacheConfig } from "@/common/apollo/cache";
import { apolloDefaultOptions } from "@/common/apollo/default-options";
import {
  pathSuggestionPattern,
  useMetricsPathSuggestions,
} from "../use-metrics-path-suggestions";

/**
 * w6/m870: Render's Path picker asks for `*` when it opens and for the typed
 * text plus `*` 500 ms after typing stops. Real Apollo with the app's
 * defaults; only the network and the clock are faked.
 */
function fakeClient(answer: (pattern: string) => string[] | "error") {
  const asked: { serviceIDs: string[]; paths: string[] }[] = [];
  const link = new ApolloLink(
    (operation) =>
      new Observable((sub) => {
        const { query } = operation.variables as {
          query: { serviceIDs: string[]; paths: string[] };
        };
        asked.push(query);
        const reply = answer(query.paths[0]);
        setTimeout(() => {
          if (reply === "error") {
            sub.next({
              data: null,
              errors: [{ message: "log store unavailable" }],
            });
          } else {
            sub.next({
              data: {
                metricsPathFilterSuggestions: {
                  __typename: "MetricsPathFilterSuggestions",
                  paths: reply,
                },
              },
            });
          }
          sub.complete();
        }, 0);
      }),
  );
  const client = new ApolloClient({
    link,
    cache: new InMemoryCache(apolloCacheConfig),
    defaultOptions: apolloDefaultOptions,
  });
  const wrapper = ({ children }: { children: ReactNode }) => (
    <ApolloProvider client={client}>{children}</ApolloProvider>
  );
  return { wrapper, asked };
}

const tick = (ms: number) => act(() => vi.advanceTimersByTimeAsync(ms));

describe("pathSuggestionPattern", () => {
  it("asks for every path while the box is empty, else the text with a trailing *", () => {
    expect(pathSuggestionPattern("")).toBe("*");
    expect(pathSuggestionPattern("  ")).toBe("*");
    expect(pathSuggestionPattern("/api")).toBe("/api*");
    expect(pathSuggestionPattern(" /api/*/users ")).toBe("/api/*/users");
  });
});

describe("useMetricsPathSuggestions (w6/m870)", () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  it("asks for * first, then the typed pattern once typing stops, keeping the last answer meanwhile", async () => {
    const fake = fakeClient((pattern) =>
      pattern === "*" ? ["/", "/api/users", "/health"] : ["/api/users"],
    );
    const { result, rerender } = renderHook(
      ({ text }) => useMetricsPathSuggestions("srv-web", text),
      { wrapper: fake.wrapper, initialProps: { text: "" } },
    );
    await vi.waitFor(() =>
      expect(result.current).toEqual(["/", "/api/users", "/health"]),
    );
    expect(fake.asked).toEqual([{ serviceIDs: ["srv-web"], paths: ["*"] }]);

    rerender({ text: "/a" });
    rerender({ text: "/api" });
    await tick(400);
    // Not asked yet, and the last answer stays listed.
    expect(fake.asked).toHaveLength(1);
    expect(result.current).toEqual(["/", "/api/users", "/health"]);
    await tick(200);
    expect(fake.asked.at(-1)).toEqual({
      serviceIDs: ["srv-web"],
      paths: ["/api*"],
    });
    expect(fake.asked).toHaveLength(2);
    await vi.waitFor(() => expect(result.current).toEqual(["/api/users"]));
  });

  it("asks nothing while skipped, and answers nothing when the read fails", async () => {
    const fake = fakeClient(() => "error");
    const { result, rerender } = renderHook(
      ({ skip }) => useMetricsPathSuggestions("srv-web", "", { skip }),
      { wrapper: fake.wrapper, initialProps: { skip: true } },
    );
    await tick(10);
    expect(fake.asked).toEqual([]);

    rerender({ skip: false });
    await tick(10);
    expect(fake.asked).toHaveLength(1);
    await tick(10);
    expect(result.current).toEqual([]);
  });
});
