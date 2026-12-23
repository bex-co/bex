import { afterEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, render, screen, waitFor } from "@testing-library/react";
import {
  ApolloClient,
  ApolloLink,
  InMemoryCache,
  Observable,
} from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import { InsightsPanel } from "@/features/databases/components/insights-panel";
import { useDatabase } from "@/features/databases/hooks/use-database";
import {
  databaseQueryBlock,
  deriveStatus,
} from "@/features/databases/lib/status";
import {
  CONVERGING_POLL_INTERVAL_MS,
  RESOURCE_POLL_INTERVAL_MS,
} from "@/common/lib/polling";

// w42-routine/005: a database suspended on purpose showed five red lines
// saying it "may still be provisioning". The real hooks run here against a
// server that refuses the live reads as production does: no code, a sentence.

const LIVE_READS: Record<string, unknown> = {
  databaseProcesses: [],
  databaseTopQueries: [],
  databaseSizes: {
    database: { name: "orders", sizeBytes: 1, sizePretty: "7798 kB" },
    tables: [],
    indexes: [],
  },
  databaseTableScans: [],
  databaseParameterOverrides: [],
};

const SUSPENDED = { status: "suspended", suspended: "suspended" };
const RESTARTING = { status: "config_restart", suspended: "not_suspended" };
const AVAILABLE = { status: "available", suspended: "not_suspended" };

function mount(
  initial: { status: string; suspended: string },
  { pagePolls = true, broken = false } = {},
) {
  const server = {
    database: initial,
    /** A running database whose reads fail anyway. */
    broken,
    asked: [] as string[],
  };
  const client = new ApolloClient({
    cache: new InMemoryCache(),
    link: new ApolloLink(
      (operation) =>
        new Observable<ApolloLink.Result>((observer) => {
          const name = operation.operationName ?? "";
          server.asked.push(name);
          const field = name.charAt(0).toLowerCase() + name.slice(1);
          if (field === "database") {
            observer.next({
              data: {
                database: {
                  __typename: "Database",
                  id: "dpg-1",
                  ...server.database,
                },
              },
            });
          } else if (field === "databaseParameterSpec") {
            observer.next({
              data: {
                databaseParameterSpec: [{ name: "work_mem", value: "8MB" }],
              },
            });
          } else if (server.broken || server.database !== AVAILABLE) {
            observer.next({
              data: { [field]: null },
              errors: [{ message: "service unavailable", path: [field] }],
            });
          } else {
            observer.next({ data: { [field]: LIVE_READS[field] } });
          }
          observer.complete();
        }),
    ),
  });
  // What the layout and the Metrics route do with the database.
  function Page() {
    const { database } = useDatabase("dpg-1", { poll: pagePolls });
    return database ? (
      <InsightsPanel
        id={database.id}
        blocked={databaseQueryBlock(deriveStatus(database).key)}
      />
    ) : null;
  }
  const { container } = render(
    <ApolloProvider client={client}>
      <Page />
    </ApolloProvider>,
  );
  const red = () => container.querySelectorAll(".text-destructive").length;
  return { server, red };
}

const liveReads = (asked: string[]) =>
  asked.filter((name) => name !== "Database" && !name.endsWith("Spec"));
const pass = (ms: number) => act(() => vi.advanceTimersByTimeAsync(ms));

afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

describe("InsightsPanel of a database that runs no queries", () => {
  it("says once that it is suspended, asks it nothing, and keeps its declared parameters", async () => {
    const { server, red } = mount(SUSPENDED);

    expect(await screen.findByRole("status")).toHaveTextContent(
      "This database is suspended. Resume it to see its insights.",
    );
    expect(await screen.findByText("work_mem")).toBeInTheDocument();
    expect(red()).toBe(0);
    expect(screen.queryByText(/Unavailable —/)).toBeNull();
    expect(screen.getByRole("button", { name: /refresh/i })).toBeDisabled();
    expect(liveReads(server.asked)).toEqual([]);
  });

  it("says it is restarting after a resume, then loads by itself", async () => {
    vi.useFakeTimers();
    const { server, red } = mount(RESTARTING);
    await pass(1);
    expect(screen.getByRole("status")).toHaveTextContent(
      "This database is restarting. Insights appear once it is Available.",
    );
    expect(red()).toBe(0);

    server.database = AVAILABLE;
    await pass(CONVERGING_POLL_INTERVAL_MS + 10);
    expect(screen.queryByRole("status")).toBeNull();
    expect(screen.getByText("7798 kB")).toBeInTheDocument();
    expect(red()).toBe(0);
  });

  it("learns of a suspension made elsewhere from the refused reads", async () => {
    vi.useFakeTimers();
    // The page's own poll has not come round yet.
    const { server, red } = mount(AVAILABLE, { pagePolls: false });
    await pass(1);
    expect(screen.getByText("7798 kB")).toBeInTheDocument();

    server.database = SUSPENDED;
    await pass(RESOURCE_POLL_INTERVAL_MS + 10);
    expect(screen.getByRole("status")).toHaveTextContent(/is suspended/);
    expect(red()).toBe(0);
  });

  it("still shows the error when a running database's reads fail", async () => {
    const { red } = mount(AVAILABLE, { broken: true });

    await waitFor(() => expect(red()).toBe(5));
    expect(
      screen.getAllByText("Unavailable — this data could not be read."),
    ).toHaveLength(5);
    expect(screen.queryByRole("status")).toBeNull();
  });

  it("keeps the insights it has when a refresh of them fails (w39/m1)", async () => {
    const { server, red } = mount(AVAILABLE);
    await screen.findByText("7798 kB");
    server.broken = true;
    act(() => screen.getByRole("button", { name: /refresh/i }).click());

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Couldn't refresh this page. Showing the last loaded details.",
    );
    expect(screen.getByText("7798 kB")).toBeInTheDocument();
    expect(red()).toBe(0);
  });
});
