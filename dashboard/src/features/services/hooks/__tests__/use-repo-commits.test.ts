import { act, renderHook } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { codedGraphQLError, uncodedGraphQLError } from "@/test/mocks/apollo";

const queryState: {
  data: unknown;
  previousData: unknown;
  loading: boolean;
  error: unknown;
  document: unknown;
  options: Record<string, unknown> | null;
  refetch: ReturnType<typeof vi.fn>;
} = {
  data: undefined,
  previousData: undefined,
  loading: false,
  error: undefined,
  document: null,
  options: null,
  refetch: vi.fn(),
};

vi.mock("@apollo/client/react", () => ({
  useQuery: (document: unknown, options: Record<string, unknown>) => {
    queryState.document = document;
    queryState.options = options;
    return {
      data: queryState.data,
      previousData: queryState.previousData,
      loading: queryState.loading,
      error: queryState.error,
      refetch: queryState.refetch,
    };
  },
}));

import {
  ArtifactSourceRepoCommitDocument,
  ArtifactSourceRepoCommitsDocument,
  QueryServerRepoCommitsDocument,
} from "@/graphql/definitions";
import {
  FOCUS_REFETCH_COOLDOWN_MS,
  useCommitLookup,
  useLatestCommits,
  type CommitSource,
} from "@/features/services/hooks/use-repo-commits";

const SERVICE: CommitSource = { kind: "service", id: "srv-1" };
const BUILD_SOURCE: CommitSource = { kind: "buildSource", id: "bds-1" };

const COMMIT = {
  id: "f3284af44e2f00fbfe2b2f10f04ae5243e1e2bdf",
  shortId: "f3284af",
  message: "Fix",
  url: "https://github.com/o/r/commit/f3284af44e2f00fbfe2b2f10f04ae5243e1e2bdf",
};

beforeEach(() => {
  queryState.data = undefined;
  queryState.previousData = undefined;
  queryState.loading = false;
  queryState.error = undefined;
  queryState.document = null;
  queryState.options = null;
  queryState.refetch = vi.fn();
});

afterEach(() => {
  vi.useRealTimers();
});

describe("useLatestCommits", () => {
  it("reads Render's ten latest commits of the branch, keeping a list it holds while it reads", () => {
    queryState.loading = true;
    queryState.previousData = {
      server: { id: "srv-1", repoCommits: [COMMIT] },
    };
    const { result } = renderHook(() => useLatestCommits(SERVICE, "main"));
    expect(queryState.document).toBe(QueryServerRepoCommitsDocument);
    expect(queryState.options).toMatchObject({
      variables: { id: "srv-1", branch: "main", num: 10 },
      fetchPolicy: "cache-and-network",
    });
    expect(result.current.commits).toEqual([COMMIT]);
    expect(result.current.unlistable).toBe(false);
  });

  it("decides by the code that the repository's host cannot be listed", () => {
    queryState.error = codedGraphQLError("REPO_COMMITS_UNLISTABLE");
    const { result } = renderHook(() => useLatestCommits(SERVICE, "main"));
    expect(result.current.unlistable).toBe(true);
    expect(result.current.error).toBeUndefined();
  });

  it("reads again when the tab regains focus, at most every 15 seconds, as Render's picker does", () => {
    vi.useFakeTimers({ now: new Date("2026-12-08T12:00:00Z") });
    renderHook(() => useLatestCommits(SERVICE, "main"));
    const focus = () =>
      act(() => void window.dispatchEvent(new Event("focus")));

    focus();
    expect(queryState.refetch).not.toHaveBeenCalled();
    vi.setSystemTime(Date.now() + FOCUS_REFETCH_COOLDOWN_MS);
    focus();
    expect(queryState.refetch).toHaveBeenCalledOnce();
    vi.setSystemTime(Date.now() + FOCUS_REFETCH_COOLDOWN_MS - 1);
    focus();
    expect(queryState.refetch).toHaveBeenCalledOnce();
  });

  it("reports any other failure as a failed read", () => {
    queryState.error = uncodedGraphQLError(
      "bex can list the commits of a GitHub repository only",
    );
    const { result } = renderHook(() => useLatestCommits(SERVICE, "main"));
    expect(result.current.unlistable).toBe(false);
    expect(result.current.error).toBe(queryState.error);
  });
});

describe("useCommitLookup", () => {
  it("reads nothing for an empty ref", () => {
    renderHook(() => useCommitLookup(SERVICE, ""));
    expect(queryState.options).toMatchObject({ skip: true });
  });

  it("reads afresh, and tells no match apart from no answer yet", () => {
    const { result, rerender } = renderHook(() =>
      useCommitLookup(SERVICE, "f3284af"),
    );
    expect(queryState.options).toMatchObject({
      variables: { id: "srv-1", ref: "f3284af" },
      skip: false,
      fetchPolicy: "no-cache",
    });
    expect(result.current.commit).toBeUndefined();
    queryState.data = { server: { id: "srv-1", repoCommit: null } };
    rerender();
    expect(result.current.commit).toBeNull();
    queryState.data = { server: { id: "srv-1", repoCommit: COMMIT } };
    rerender();
    expect(result.current.commit).toEqual(COMMIT);
  });
});

// w2/m862: a Build Source's Build a specific commit reads its own repository
// through the same hooks, as Render's artifactSourceRepoCommits and
// artifactSourceRepoCommit.
describe("a Build Source's commits", () => {
  it("lists the source's branch", () => {
    queryState.data = {
      buildSource: { id: "bds-1", repoCommits: [COMMIT] },
    };
    const { result } = renderHook(() =>
      useLatestCommits(BUILD_SOURCE, "main"),
    );
    expect(queryState.document).toBe(ArtifactSourceRepoCommitsDocument);
    expect(queryState.options).toMatchObject({
      variables: { id: "bds-1", branch: "main", num: 10 },
    });
    expect(result.current.commits).toEqual([COMMIT]);
  });

  it("looks a commit up in the source's repository", () => {
    queryState.data = { buildSource: { id: "bds-1", repoCommit: COMMIT } };
    const { result } = renderHook(() =>
      useCommitLookup(BUILD_SOURCE, "f3284af"),
    );
    expect(queryState.document).toBe(ArtifactSourceRepoCommitDocument);
    expect(queryState.options).toMatchObject({
      variables: { id: "bds-1", ref: "f3284af" },
    });
    expect(result.current.commit).toEqual(COMMIT);
  });
});
