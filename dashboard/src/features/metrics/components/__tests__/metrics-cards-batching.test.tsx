import { afterEach, describe, expect, it, vi } from "vitest";
import { render, waitFor } from "@testing-library/react";
import { ApolloProvider, useQuery } from "@apollo/client/react";
import { ApplicationMetricsCard } from "../application-metrics-card";
import { NetworkMetricsCard } from "../network-metrics-card";
import { createApolloCsrClient } from "@/common/apollo/factory.client";
import {
  DatabaseInstanceTypesDocument,
  ProjectsDocument,
} from "@/graphql/definitions";

// bex-api runs a batch's members one after another, so a batch answers after
// the sum of its members. Batched, the Network card's log-store reads held the
// CPU and memory charts for seconds (w22/m1176), and the Application card's
// nine reads, batched with the page's own, drew them 1.1 to 1.6 s after the
// page opened (w22/118). So every chart read goes in a request of its own,
// through the browser's real client, as Render's dashboard sends each
// operation, while the page's other reads still batch. Every read that is not
// a metrics chart or one of the page's two stand-in reads is stubbed at its
// hook.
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

const PAGE_ANSWERS: Record<string, unknown> = {
  Projects: { projects: [] },
  DatabaseInstanceTypes: { databaseInstanceTypes: [] },
};

/**
 * Answers every metrics read with no series and each page read with nothing,
 * and keeps what each POST carried: a metrics read by its metric's name, any
 * other read by its operation's.
 */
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
      const answers = operations.map((op) => ({
        data: PAGE_ANSWERS[op.operationName] ?? {
          metrics: { __typename: "MetricsResult", series: [] },
        },
      }));
      return new Response(
        JSON.stringify(Array.isArray(body) ? answers : answers[0]),
        { headers: { "content-type": "application/json" } },
      );
    }),
  );
  return posts;
}

// The Application card's reads in its default Percentage mode: CPU and MEMORY
// twice each, as usage and as a percentage of each instance's limit.
const APPLICATION_READS = [
  "CPU",
  "CPU",
  "MEMORY",
  "MEMORY",
  "CPU_LIMIT",
  "MEMORY_LIMIT",
  "CPU_TARGET",
  "MEMORY_TARGET",
  "INSTANCES",
];
// Outbound Bandwidth reads by traffic type, Render's ENRICHED_BANDWIDTH.
const NETWORK_READS = ["HTTP_REQUESTS", "HTTP_LATENCY", "ENRICHED_BANDWIDTH"];
const CHART_READS = [...APPLICATION_READS, ...NETWORK_READS];
const PAGE_READS = Object.keys(PAGE_ANSWERS);

/** Two reads the page makes beside the cards, which batch with each other. */
function PageReads() {
  useQuery(ProjectsDocument, { variables: { ownerId: "tea-1" } });
  useQuery(DatabaseInstanceTypesDocument);
  return null;
}

describe("the Metrics page's reads", () => {
  it("send every chart read alone, while the page's other reads batch", async () => {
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
        <PageReads />
      </ApolloProvider>,
    );

    const isPageRead = (name: string) => PAGE_READS.includes(name);
    // Each chart read is sent as often as the cards read it, and the page's
    // reads are sent.
    await waitFor(() => {
      const sent = posts.flat();
      for (const name of new Set(CHART_READS)) {
        const count = (names: string[]) =>
          names.filter((n) => n === name).length;
        expect(count(sent)).toBeGreaterThanOrEqual(count(CHART_READS));
      }
      for (const name of PAGE_READS) expect(sent).toContain(name);
    });
    // The page's reads went in one batch, with no chart read in it.
    const pagePosts = posts.filter((post) => post.some(isPageRead));
    expect(pagePosts).toHaveLength(1);
    expect([...pagePosts[0]].sort()).toEqual([...PAGE_READS].sort());
    // Every chart read went alone.
    for (const post of posts.filter((post) => !post.some(isPageRead))) {
      expect(post).toHaveLength(1);
    }
  });
});
