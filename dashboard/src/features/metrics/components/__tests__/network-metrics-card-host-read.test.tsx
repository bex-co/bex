import { afterEach, describe, expect, it, vi } from "vitest";
import {
  act,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { ApolloProvider } from "@apollo/client/react";
import { NetworkMetricsCard } from "../network-metrics-card";
import { createApolloCsrClient } from "@/common/apollo/factory.client";
import { useLogLabelValues } from "@/features/logs/hooks/use-log-label-values";

// w22/m1131: the store samples a host from request lines, about a second a
// read, and bex-api answers a batch only once its slowest member is done. The
// card's Host menu therefore reads its hosts in a request of their own, through
// the browser's real client, even when the page's other reads go out at the
// same moment. Every other read the card makes is stubbed at its hook, so the
// only reads sent are the Host menu's and the page's.
vi.mock("@/features/metrics/hooks/use-metrics", () => ({
  useMetrics: () => ({
    series: [],
    loading: false,
    unavailable: false,
    storeUnavailable: false,
    throttled: false,
    error: undefined,
    degradedSources: [],
  }),
}));
vi.mock("@/features/metrics/hooks/use-month-to-date-bandwidth", () => ({
  useMonthToDateBandwidth: () => ({
    figures: null,
    degradedSources: [],
    loading: false,
    error: undefined,
  }),
}));
vi.mock("@/features/metrics/hooks/use-metrics-filter-values", () => ({
  useMetricsFilterValues: () => [],
}));
vi.mock("@/features/metrics/hooks/use-metrics-path-suggestions", () => ({
  useMetricsPathSuggestions: () => [],
}));
vi.mock("@/features/workspaces/context", () => ({
  useWorkspace: () => ({ currentWorkspace: null }),
}));
vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  Link: (await import("@/test/mocks/router-link")).PlainLink,
}));

afterEach(() => {
  vi.unstubAllGlobals();
});

const WINDOW = {
  startTime: "2026-07-06T09:00:00Z",
  endTime: "2026-07-06T10:00:00Z",
  resolutionSeconds: 30,
  pollIntervalMs: 0,
};

const HOSTS = ["web.onbex.co", "www.example.com"];

interface Operation {
  operationName: string;
  variables: { label?: string };
}

/** Answers every label read, and keeps the labels each POST carried. */
function stubFetch() {
  const posts: string[][] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (_url: string, init: RequestInit) => {
      const body = JSON.parse(String(init.body)) as Operation | Operation[];
      const operations = Array.isArray(body) ? body : [body];
      posts.push(operations.map((op) => op.variables.label ?? ""));
      const answers = operations.map((op) => ({
        data: { logLabelValues: op.variables.label === "host" ? HOSTS : [] },
      }));
      return new Response(
        JSON.stringify(Array.isArray(body) ? answers : answers[0]),
        { headers: { "content-type": "application/json" } },
      );
    }),
  );
  return posts;
}

/** Two reads the page makes beside the card, which batch with each other. */
function PageReads() {
  useLogLabelValues("srv-1", "level");
  useLogLabelValues("srv-1", "method");
  return null;
}

describe("the Network card's host read", () => {
  it("goes in a request of its own when the page's reads go out with it", async () => {
    const posts = stubFetch();
    const client = createApolloCsrClient();
    const page = (withReads: boolean) => (
      <ApolloProvider client={client}>
        <NetworkMetricsCard resource="srv-1" window={WINDOW} />
        {withReads ? <PageReads /> : null}
      </ApolloProvider>
    );
    const view = render(page(false));
    // Nothing is read while the menu is closed.
    await act(async () => {
      await new Promise((resolve) => setTimeout(resolve, 30));
    });
    expect(posts).toEqual([]);

    // The menu opens in the same moment the page's reads go out.
    act(() => {
      fireEvent.click(screen.getByRole("button", { name: "Host: All" }));
      view.rerender(page(true));
    });

    const menu = await screen.findByRole("listbox", { name: "Host" });
    await waitFor(() =>
      expect(
        within(menu)
          .queryAllByRole("option")
          .map((option) => option.textContent),
      ).toEqual(HOSTS),
    );
    expect(posts).toHaveLength(2);
    expect(posts).toEqual(
      expect.arrayContaining([["host"], ["level", "method"]]),
    );
  });
});
