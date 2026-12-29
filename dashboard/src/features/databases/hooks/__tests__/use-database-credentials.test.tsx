import { act, renderHook } from "@testing-library/react";
import { ApolloLink } from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import type { ReactNode } from "react";
import { mergeMap, timer } from "rxjs";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { bypassesBatch } from "@/common/apollo/batch-split";
import { RESOURCE_POLL_INTERVAL_MS } from "@/common/lib/polling";
import { useDatabaseCredentials } from "@/features/databases/hooks/use-access-control";
import { fakeBexApi, type Answers } from "@/test/fake-bex-api";
import { codedGraphQLError } from "@/test/mocks/apollo";

vi.mock("sonner", () => ({ toast: { success: vi.fn(), error: vi.fn() } }));

/**
 * The credentials over a real Apollo client (w6/470): bex-api connects to the
 * customer's database to count open connections, so the count is read once per
 * visit and after a create or a delete, never by the list's poll.
 */
const COUNT = "DatabaseCredentialConnections";
/** How long the database takes to answer the count; the list answers at once. */
const COUNT_MS = 1000;

const login = (username: string, isDefault: boolean) => ({
  __typename: "DatabaseCredential",
  username,
  default: isDefault,
  createdAt: "2026-12-01T00:00:00Z",
});
const count = (username: string, openConnections: number | null) => ({
  __typename: "DatabaseCredential",
  username,
  openConnections,
});

let answers: Record<string, Answers | "fail" | "refuse" | Error>;

const tick = (ms: number) => act(() => vi.advanceTimersByTimeAsync(ms));

function fakeApi() {
  const api = fakeBexApi(answers);
  const alone: string[] = [];
  const slowCount = new ApolloLink((operation, forward) => {
    const name = operation.operationName ?? "";
    if (bypassesBatch(operation)) alone.push(name);
    return name === COUNT
      ? timer(COUNT_MS).pipe(mergeMap(() => forward(operation)))
      : forward(operation);
  });
  api.client.setLink(slowCount.concat(api.client.link));
  const asked = (name: string) => api.names().filter((n) => n === name).length;
  return { client: api.client, asked, alone };
}

function visit(api = fakeApi()) {
  const wrapper = ({ children }: { children: ReactNode }) => (
    <ApolloProvider client={api.client}>{children}</ApolloProvider>
  );
  const view = renderHook(() => useDatabaseCredentials("dpg-1"), { wrapper });
  /** Each listed username with its count. */
  const counts = () =>
    view.result.current.credentials.map((c) => [c.username, c.openConnections]);
  return { ...view, api, counts };
}

beforeEach(() => {
  vi.useFakeTimers();
  answers = {
    DatabaseCredentials: {
      databaseCredentials: [login("old", false), login("rotated", true)],
    },
    [COUNT]: { databaseCredentials: [count("old", 3), count("rotated", 0)] },
  };
});
afterEach(() => {
  vi.useRealTimers();
});

describe("useDatabaseCredentials open connections", () => {
  it("lists the credentials before the database has answered the count", async () => {
    const { api, counts } = visit();
    await tick(10);
    expect(counts()).toEqual([
      ["old", undefined],
      ["rotated", undefined],
    ]);
    await tick(COUNT_MS);
    expect(counts()).toEqual([
      ["old", 3],
      ["rotated", 0],
    ]);
    // In the list's batch, the list would have waited for it.
    expect(api.alone).toEqual([COUNT]);
  });

  it("counts once per visit, however often the list is polled", async () => {
    const { api, counts, unmount } = visit();
    await tick(RESOURCE_POLL_INTERVAL_MS * 4);
    expect(api.asked("DatabaseCredentials")).toBeGreaterThan(2);
    expect(api.asked(COUNT)).toBe(1);
    // A poll's answer has no counts, and takes none away.
    expect(counts()).toEqual([
      ["old", 3],
      ["rotated", 0],
    ]);

    unmount();
    answers[COUNT] = {
      databaseCredentials: [count("old", 0), count("rotated", 2)],
    };
    const again = visit(api);
    await tick(COUNT_MS + 10);
    expect(api.asked(COUNT)).toBe(2);
    expect(again.counts()).toEqual([
      ["old", 0],
      ["rotated", 2],
    ]);
  });

  it("counts again after a create, keeping the known counts meanwhile", async () => {
    const { api, result, counts } = visit();
    await tick(COUNT_MS + 10);
    const list = [login("old", false), login("fresh", true)];
    answers.CreateDatabaseCredential = { createDatabaseCredential: list };
    answers.DatabaseCredentials = { databaseCredentials: list };
    answers[COUNT] = {
      databaseCredentials: [count("old", 2), count("fresh", 1)],
    };

    await act(async () => {
      expect(await result.current.createCredential("fresh")).toBeNull();
    });
    await tick(10);
    expect(counts()).toEqual([
      ["old", 3],
      ["fresh", undefined],
    ]);
    await tick(COUNT_MS + 10);
    expect(api.asked(COUNT)).toBe(2);
    expect(counts()).toEqual([
      ["old", 2],
      ["fresh", 1],
    ]);
  });

  it("counts again after a delete", async () => {
    const { api, result, counts } = visit();
    await tick(COUNT_MS + 10);
    const list = [login("rotated", true)];
    answers.DeleteDatabaseCredential = { deleteDatabaseCredential: list };
    answers.DatabaseCredentials = { databaseCredentials: list };
    answers[COUNT] = { databaseCredentials: [count("rotated", 4)] };

    await act(() => result.current.deleteCredential("old"));
    await tick(COUNT_MS + 10);
    expect(api.asked(COUNT)).toBe(2);
    expect(counts()).toEqual([["rotated", 4]]);
  });

  it("does not count again when a create or a delete is refused", async () => {
    const { api, result } = visit();
    await tick(COUNT_MS + 10);
    answers.CreateDatabaseCredential = "refuse";
    answers.DeleteDatabaseCredential = "refuse";
    await act(async () => {
      expect(await result.current.createCredential("fresh")).not.toBeNull();
      await result.current.deleteCredential("old");
    });
    await tick(COUNT_MS + 10);
    expect(api.asked(COUNT)).toBe(1);
  });

  // An unknown count must never read as 0, "nothing uses it".
  it("answers null when the database could not be asked, and when the count fails", async () => {
    answers[COUNT] = {
      databaseCredentials: [count("old", null), count("rotated", null)],
    };
    const { result, counts } = visit();
    await tick(COUNT_MS + 10);
    expect(counts()).toEqual([
      ["old", null],
      ["rotated", null],
    ]);

    answers[COUNT] = "fail";
    const failed = visit();
    await tick(COUNT_MS + 10);
    expect(failed.counts()).toEqual([
      ["old", null],
      ["rotated", null],
    ]);
    expect(failed.result.current.credentialsUnread).toBe(false);
    expect(result.current.credentialsUnread).toBe(false);
  });

  // w6/472: Render's bare not found, whether it was read before or not.
  it("waits for the database while a suspended one's list is not found", async () => {
    const read = answers.DatabaseCredentials!;
    answers.DatabaseCredentials = codedGraphQLError("NOT_FOUND");
    answers[COUNT] = codedGraphQLError("NOT_FOUND");
    const { result, counts } = visit();
    await tick(COUNT_MS + 10);
    expect(result.current.credentialsUntilReady).toBe(true);

    answers.DatabaseCredentials = read;
    await tick(RESOURCE_POLL_INTERVAL_MS);
    expect(result.current.credentialsUntilReady).toBe(false);
    expect(counts()).toEqual([
      ["old", null],
      ["rotated", null],
    ]);

    answers.DatabaseCredentials = codedGraphQLError("NOT_FOUND");
    await tick(RESOURCE_POLL_INTERVAL_MS);
    expect(result.current.credentialsUntilReady).toBe(true);

    // Any other failure is a failed read.
    answers.DatabaseCredentials = "refuse";
    const refused = visit();
    await tick(10);
    expect(refused.result.current.credentialsUntilReady).toBe(false);
    expect(refused.result.current.credentialsUnread).toBe(true);
  });

  it("forgets the old counts when the count after a delete fails", async () => {
    const { result, counts } = visit();
    await tick(COUNT_MS + 10);
    answers.DeleteDatabaseCredential = {
      deleteDatabaseCredential: [login("rotated", true)],
    };
    answers[COUNT] = "fail";
    await act(() => result.current.deleteCredential("old"));
    await tick(COUNT_MS + 10);
    expect(counts()).toEqual([["rotated", null]]);
  });
});
