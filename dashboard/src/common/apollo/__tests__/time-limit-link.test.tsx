import {
  ApolloClient,
  InMemoryCache,
  gql,
  type OperationVariables,
  type TypedDocumentNode,
} from "@apollo/client";
import { ApolloProvider, useQuery } from "@apollo/client/react";
import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
} from "@testing-library/react";
import { toast } from "sonner";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { apolloCacheConfig } from "@/common/apollo/cache";
import { apolloDefaultOptions } from "@/common/apollo/default-options";
import { createApolloCsrClient } from "@/common/apollo/factory.client";
import {
  failureTitle,
  isOutcomeUnknownError,
  mutationErrorMessage,
} from "@/common/lib/graphql-error";
import { PREFETCH_WAIT_MS, prefetchInParallel } from "@/common/lib/prefetch";
import { isUnavailableError } from "@/common/lib/unavailable-error";
import { AppToaster } from "@/common/providers/app-toaster";
import { REQUEST_LIMIT_MS } from "../time-limit-link";

vi.mock("@/common/apollo/auth-redirect", () => ({
  handleUnauthenticated: vi.fn(),
  handleEmailVerificationRequired: vi.fn(),
}));

type Doc<T> = TypedDocumentNode<T, OperationVariables>;

const NAME = gql`
  query Name {
    name
  }
` as Doc<{ name: string }>;
const PLAN = gql`
  query Plan {
    plan
  }
` as Doc<{ plan: string }>;
const RENAME = gql`
  mutation Rename {
    rename
  }
` as Doc<{ rename: string }>;
const RESTART = gql`
  mutation Restart {
    restart
  }
` as Doc<{ restart: string }>;

const UNKNOWN =
  "No answer came back in time. This may still have gone through, so refresh the page to check before you try again.";

/** A request the browser sent, and what the test answers it with. */
interface Sent {
  operations: string[];
  signal: AbortSignal;
  answer: (status: number, ...bodies: unknown[]) => void;
  /** The browser gives up on the request itself. */
  fail: () => void;
}

let sent: Sent[];
let client: ApolloClient;

/** A network that passes nothing: a request ends only when the test answers it, or when it is aborted, as the browser's own then does. */
const silentFetch: typeof fetch = (_url, init) =>
  new Promise((resolve, reject) => {
    const signal = init!.signal!;
    signal.addEventListener("abort", () =>
      reject(new DOMException("aborted", "AbortError")),
    );
    const body = JSON.parse(String(init!.body)) as
      { operationName: string } | { operationName: string }[];
    sent.push({
      operations: [body].flat().map((op) => op.operationName),
      signal,
      fail: () => reject(new TypeError("Failed to fetch")),
      answer: (status, ...bodies) =>
        resolve(
          new Response(
            JSON.stringify(Array.isArray(body) ? bodies : bodies[0]),
            { status, headers: { "content-type": "application/json" } },
          ),
        ),
    });
  });

// The production transport: its batching, its retries and its limit.
beforeEach(() => {
  vi.useFakeTimers();
  vi.spyOn(Math, "random").mockReturnValue(1);
  sent = [];
  vi.stubGlobal("fetch", silentFetch);
  client = new ApolloClient({
    link: createApolloCsrClient().link,
    cache: new InMemoryCache(apolloCacheConfig),
    defaultOptions: apolloDefaultOptions,
  });
});

afterEach(async () => {
  cleanup();
  // The transport is the module's one: leave nothing queued in it.
  client.stop();
  await vi.advanceTimersByTimeAsync(REQUEST_LIMIT_MS);
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  vi.useRealTimers();
});

const pass = (ms: number) => act(() => vi.advanceTimersByTimeAsync(ms));

/** A page as the dashboard's are: a skeleton, the answer, or why there is none and a retry. */
function Page() {
  const { data, loading, error, refetch } = useQuery(NAME, {
    notifyOnNetworkStatusChange: true,
  });
  if (loading) return <p>Loading</p>;
  if (error) {
    return (
      <button onClick={() => void refetch().catch(() => undefined)}>
        {mutationErrorMessage(error, "Couldn't load. Try again")}
      </button>
    );
  }
  return <p>{data?.name}</p>;
}

const open = () =>
  render(
    <ApolloProvider client={client}>
      <Page />
    </ApolloProvider>,
  );

describe("a query that gets no answer", () => {
  it("ends in the page's own retryable error at the limit, sent once, and a retry can still succeed", async () => {
    open();
    await pass(REQUEST_LIMIT_MS - 1);
    expect(screen.getByText("Loading")).toBeInTheDocument();
    await pass(100);

    expect(sent.map((r) => r.operations)).toEqual([["Name"]]);
    expect(sent[0]!.signal.aborted).toBe(true);

    await pass(3_000);
    fireEvent.click(screen.getByText("Couldn't load. Try again"));
    await pass(20);
    expect(screen.getByText("Loading")).toBeInTheDocument();
    sent[1]!.answer(200, { data: { name: "acme" } });
    await pass(0);
    expect(screen.getByText("acme")).toBeInTheDocument();
  });

  it("ends with the rest of its batch", async () => {
    const reads = Promise.allSettled([
      client.query({ query: NAME }),
      client.query({ query: PLAN }),
    ]);
    await pass(REQUEST_LIMIT_MS + 20);
    expect((await reads).map(({ status }) => status)).toEqual([
      "rejected",
      "rejected",
    ]);
    expect(sent.map((r) => r.operations)).toEqual([["Name", "Plan"]]);
    expect(sent[0]!.signal.aborted).toBe(true);
  });

  it("counts its automatic retries within the one limit", async () => {
    const read = client.query({ query: NAME }).catch((err: unknown) => err);
    await pass(20);
    sent[0]!.answer(503, {});
    await pass(700);
    expect(sent).toHaveLength(2);
    await pass(REQUEST_LIMIT_MS - 720);
    // The route error page draws it as an outage, in the reader's language.
    expect(isUnavailableError(await read)).toBe(true);
    await pass(10_000);
    expect(sent).toHaveLength(2);
  });

  it("opens a list on its own skeleton after a while, on the loader's request", async () => {
    let entered = false;
    void prefetchInParallel([() => client.query({ query: NAME })]).then(() => {
      entered = true;
    });
    await pass(PREFETCH_WAIT_MS - 1);
    expect(entered).toBe(false);
    await pass(1);
    expect(entered).toBe(true);

    open();
    expect(screen.getByText("Loading")).toBeInTheDocument();
    await pass(REQUEST_LIMIT_MS - PREFETCH_WAIT_MS + 20);
    expect(screen.getByText("Couldn't load. Try again")).toBeInTheDocument();
    expect(sent.map((r) => r.operations)).toEqual([["Name"]]);
  });

  it("does not wait a second time when a page repeats the read its loader waited for", async () => {
    const loader = client.query({ query: NAME }).catch(() => undefined);
    await pass(REQUEST_LIMIT_MS + 20);
    await loader;
    open();
    await pass(20);
    expect(screen.getByText("Couldn't load. Try again")).toBeInTheDocument();
    expect(sent).toHaveLength(1);

    // Another read of the page is another question.
    void client.query({ query: PLAN }).catch(() => undefined);
    await pass(20);
    expect(sent.map((r) => r.operations)).toEqual([["Name"], ["Plan"]]);
  });
});

describe("a slow answer inside the limit counts", () => {
  it("just before it", async () => {
    open();
    await pass(REQUEST_LIMIT_MS - 100);
    sent[0]!.answer(200, { data: { name: "acme" } });
    await pass(0);
    expect(screen.getByText("acme")).toBeInTheDocument();
  });

  // bex-api ends a request at 28 s, its write timeout is 30 (lego/backend/
  // internal/api/graphql_cost.go), and the retry link waits up to 0.6 between.
  it("on the attempt after one that ran out at bex-api", async () => {
    open();
    await pass(28_000);
    sent[0]!.answer(503, {});
    await pass(620);
    expect(sent).toHaveLength(2);
    await pass(30_000);
    sent[1]!.answer(200, { data: { name: "acme" } });
    await pass(0);
    expect(screen.getByText("acme")).toBeInTheDocument();
  });
});

describe("a mutation that gets no answer", () => {
  it("is sent once, and its message says that it may have gone through", async () => {
    const write = client
      .mutate({ mutation: RENAME })
      .catch((err: unknown) => err);
    await pass(REQUEST_LIMIT_MS + 20);
    const error = await write;

    expect(isOutcomeUnknownError(error)).toBe(true);
    const message = mutationErrorMessage(error, "Couldn't rename it");
    expect(message).toBe(UNKNOWN);
    expect(failureTitle("Couldn't rename it", message)).toBe(
      "Couldn't confirm this change",
    );
    await pass(REQUEST_LIMIT_MS);
    expect(sent.map((r) => r.operations)).toEqual([["Rename"]]);
  });

  it.each([
    ["at once, unsent, is a plain failure", 0, "Couldn't rename it"],
    ["after waiting for an answer may have gone through", 40_000, UNKNOWN],
  ])("that the browser gives up on %s", async (_name, after, message) => {
    const write = client
      .mutate({ mutation: RENAME })
      .catch((err: unknown) => err);
    await pass(20 + after);
    sent[0]!.fail();
    await pass(0);
    expect(mutationErrorMessage(await write, "Couldn't rename it")).toBe(
      message,
    );
    await pass(REQUEST_LIMIT_MS);
    expect(sent).toHaveLength(1);
  });

  it("may be sent again at once by the person", async () => {
    void client.mutate({ mutation: RENAME }).catch(() => undefined);
    await pass(REQUEST_LIMIT_MS + 20);
    const again = client.mutate({ mutation: RENAME });
    await pass(20);
    sent[1]!.answer(200, { data: { rename: "done" } });
    await pass(0);
    expect((await again).data).toEqual({ rename: "done" });
  });

  it("is no longer in doubt once the same change is answered, also where that raises no toast", async () => {
    render(<AppToaster />);
    const write = async (
      mutation: Doc<unknown>,
      answer?: Record<string, unknown>,
    ) => {
      const written = client
        .mutate({ mutation })
        .catch((err: unknown) =>
          toast.error(mutationErrorMessage(err, "Couldn't do it")),
        );
      await pass(20);
      if (answer) sent.at(-1)!.answer(200, answer);
      else await pass(REQUEST_LIMIT_MS);
      await written;
      // sonner takes a toast away in steps, each after a render.
      for (let i = 0; i < 10; i++) await pass(100);
    };

    await write(RENAME);
    expect(screen.getByText(UNKNOWN)).toBeInTheDocument();
    await write(RESTART, { data: { restart: "done" } });
    expect(screen.getByText(UNKNOWN)).toBeInTheDocument();
    await write(RENAME, { data: { rename: "done" } });
    expect(screen.queryByText(UNKNOWN)).toBeNull();
  });
});

describe("no timer is left behind", () => {
  it("by a page that is left", async () => {
    const page = open();
    await pass(20);
    expect(vi.getTimerCount()).toBeGreaterThan(0);
    page.unmount();
    await pass(0);
    expect(sent[0]!.signal.aborted).toBe(true);
    expect(vi.getTimerCount()).toBe(0);
  });

  it("by an answer", async () => {
    open();
    await pass(20);
    sent[0]!.answer(200, { data: { name: "acme" } });
    await pass(0);
    expect(vi.getTimerCount()).toBe(0);
  });
});
