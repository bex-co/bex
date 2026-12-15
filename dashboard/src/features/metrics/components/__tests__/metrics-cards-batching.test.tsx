import { afterEach, describe, expect, it, vi } from "vitest";
import { render, waitFor } from "@testing-library/react";
import { ApolloProvider } from "@apollo/client/react";
import { ApplicationMetricsCard } from "../application-metrics-card";
import { NetworkMetricsCard } from "../network-metrics-card";
import { createApolloCsrClient } from "@/common/apollo/factory.client";

// w22/m1176: bex-api answers a batch only once its slowest member is done, and
// the Network card's Requests and Response Times count the access log in the
// log store, seconds on a busy service over a long range. So the Network card's
// reads each go in a request of their own, through the browser's real client,
// and the Application card's CPU, memory and instance reads stay in one batch.
// Every read that is not a metrics chart is stubbed at its hook.
vi.mock("@/features/metrics/hooks/use-metrics-filter-values", () => ({
  useMetricsFilterValues: () => [],
}));
vi.mock("@/features/metrics/hooks/use-metrics-path-suggestions", () => ({
  useMetricsPathSuggestions: () => [],
}));
vi.mock("@/features/metrics/hooks/use-month-to-date-bandwidth", () => ({
  useMonthToDateBandwidth: () => ({
    figures: null,
    degradedSources: [],
    loading: false,
    error: undefined,
  }),
}));
vi.mock("@/features/metrics/hooks/use-datastore-metrics", () => ({
  useDatastoreMetrics: () => ({
    series: [],
    loading: false,
    unavailable: false,
    error: undefined,
  }),
}));
vi.mock("@/features/services/hooks/use-service-instances", () => ({
  useServiceInstances: () => ({
    instances: [],
    listed: [],
    answered: true,
    refetch: vi.fn(),
  }),
}));
vi.mock("@/features/workspaces/context", () => ({
  useWorkspace: () => ({ currentWorkspace: { plan: "pro" } }),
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

interface Operation {
  operationName: string;
  variables: { query?: { name?: string } };
}

/** Answers every metrics read with no series, and keeps each POST's metrics. */
function stubFetch() {
  const posts: string[][] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (_url: string, init: RequestInit) => {
      const body = JSON.parse(String(init.body)) as Operation | Operation[];
      const operations = Array.isArray(body) ? body : [body];
      posts.push(
        operations.map((op) => op.variables.query?.name ?? op.operationName),
      );
      const answers = operations.map(() => ({
        data: { metrics: { __typename: "MetricsResult", series: [] } },
      }));
      return new Response(
        JSON.stringify(Array.isArray(body) ? answers : answers[0]),
        { headers: { "content-type": "application/json" } },
      );
    }),
  );
  return posts;
}

// Outbound Bandwidth reads by traffic type, Render's ENRICHED_BANDWIDTH.
const NETWORK_READS = [
  "HTTP_REQUESTS",
  "HTTP_LATENCY",
  "ENRICHED_BANDWIDTH",
  "BANDWIDTH",
];

describe("the Metrics page's reads", () => {
  it("send each Network card chart alone and batch the Application card's", async () => {
    const posts = stubFetch();
    render(
      <ApolloProvider client={createApolloCsrClient()}>
        <ApplicationMetricsCard
          resource="srv-1"
          window={WINDOW}
          runsInstances
          scalable
        />
        <NetworkMetricsCard resource="srv-1" window={WINDOW} />
      </ApolloProvider>,
    );

    await waitFor(() => {
      const sent = posts.flat();
      for (const name of [
        "HTTP_REQUESTS",
        "HTTP_LATENCY",
        "ENRICHED_BANDWIDTH",
        "CPU",
        "MEMORY",
      ]) {
        expect(sent).toContain(name);
      }
    });
    for (const post of posts) {
      if (post.some((name) => NETWORK_READS.includes(name))) {
        expect(post).toHaveLength(1);
      }
    }
    expect(
      posts.some(
        (post) =>
          post.length > 1 && post.includes("CPU") && post.includes("MEMORY"),
      ),
    ).toBe(true);
  });
});
