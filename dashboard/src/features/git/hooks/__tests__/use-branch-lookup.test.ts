import { renderHook } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

const query = vi.hoisted(() => vi.fn());
const workspace = vi.hoisted(() => ({ id: "tea-1" as string | null }));
vi.mock("@apollo/client/react", () => ({
  useApolloClient: () => ({ query }),
}));
vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => ({ currentWorkspaceId: workspace.id }),
}));

import {
  GitRepoBranchesNamedDocument,
  GitRepoRefBranchesDocument,
  RepoBranchesDocument,
} from "@/graphql/definitions";
import { useBranchLookup } from "@/features/git/hooks/use-branch-lookup";

const REPO = "https://github.com/acme/app";

beforeEach(() => {
  query.mockReset();
  workspace.id = "tea-1";
});

// The reads behind Render's gitRepoBranchesNamed and gitRepoRefBranches
// (w2/m863).
describe("checkBranch", () => {
  it("asks for the typed name and Render's spellings, and answers the repository's", async () => {
    query.mockResolvedValue({ data: { repoBranchesNamed: ["main"] } });
    const { result } = renderHook(() => useBranchLookup());
    await expect(result.current.checkBranch(REPO, " Main ")).resolves.toEqual({
      status: "found",
      name: "main",
    });
    expect(query).toHaveBeenCalledWith(
      expect.objectContaining({
        query: GitRepoBranchesNamedDocument,
        variables: {
          repo: REPO,
          names: ["Main", "main", "MAIN"],
          ownerId: "tea-1",
        },
        fetchPolicy: "no-cache",
      }),
    );
  });

  it("tells a missing branch, an unreadable repository and a failed read apart", async () => {
    const { result } = renderHook(() => useBranchLookup());
    query
      .mockResolvedValueOnce({ data: { repoBranchesNamed: [] } })
      .mockResolvedValueOnce({ data: { repoBranches: ["main"] } });
    await expect(result.current.checkBranch(REPO, "nope")).resolves.toEqual({
      status: "missing",
    });
    query.mockResolvedValueOnce({ data: { repoBranchesNamed: null } });
    await expect(result.current.checkBranch(REPO, "nope")).resolves.toEqual({
      status: "unchecked",
    });
    query.mockRejectedValueOnce(new Error("GITHUB_UNAVAILABLE"));
    await expect(result.current.checkBranch(REPO, "nope")).resolves.toEqual({
      status: "failed",
    });
  });

  // Render searches the repository's branches beside the spellings, so a
  // name that differs from a branch in another way of case still finds it.
  it("reads the branch list when the spellings miss, and keeps their answer when it cannot", async () => {
    const { result } = renderHook(() => useBranchLookup());
    query
      .mockResolvedValueOnce({ data: { repoBranchesNamed: [] } })
      .mockResolvedValueOnce({ data: { repoBranches: ["main", "Feature-x"] } });
    await expect(
      result.current.checkBranch(REPO, "feature-X"),
    ).resolves.toEqual({ status: "found", name: "Feature-x" });
    expect(query).toHaveBeenLastCalledWith(
      expect.objectContaining({
        query: RepoBranchesDocument,
        variables: { repo: REPO, ownerId: "tea-1" },
      }),
    );

    query
      .mockResolvedValueOnce({ data: { repoBranchesNamed: [] } })
      .mockRejectedValueOnce(new Error("GITHUB_INVENTORY_LIMIT"));
    await expect(
      result.current.checkBranch(REPO, "feature-X"),
    ).resolves.toEqual({ status: "missing" });

    // A spelling the repository has asks nothing more.
    query.mockClear();
    query.mockResolvedValueOnce({ data: { repoBranchesNamed: ["main"] } });
    await result.current.checkBranch(REPO, "Main");
    expect(query).toHaveBeenCalledTimes(1);
  });

  it("answers from a branch list the form holds before asking", async () => {
    const { result } = renderHook(() => useBranchLookup());
    await expect(
      result.current.checkBranch(REPO, "RELEASE", ["main", "release"]),
    ).resolves.toEqual({ status: "found", name: "release" });
    expect(query).not.toHaveBeenCalled();
  });

  it("asks nothing without a repository, a name or a workspace", async () => {
    const { result, rerender } = renderHook(() => useBranchLookup());
    await expect(result.current.checkBranch("", "dev")).resolves.toEqual({
      status: "unchecked",
    });
    await expect(result.current.checkBranch(REPO, " ")).resolves.toEqual({
      status: "unchecked",
    });
    workspace.id = null;
    rerender();
    await expect(result.current.checkBranch(REPO, "dev")).resolves.toEqual({
      status: "unchecked",
    });
    expect(query).not.toHaveBeenCalled();
  });
});

describe("refBranch", () => {
  it("asks which starts of the ref are branches, and takes the longest", async () => {
    query.mockResolvedValue({
      data: { refBranches: ["feature", "feature/x"] },
    });
    const { result } = renderHook(() => useBranchLookup());
    await expect(result.current.refBranch(REPO, "feature/x/dir")).resolves.toBe(
      "feature/x",
    );
    expect(query).toHaveBeenCalledWith(
      expect.objectContaining({
        query: GitRepoRefBranchesDocument,
        variables: {
          repo: REPO,
          refBranchNames: ["feature", "feature/x", "feature/x/dir"],
          ownerId: "tea-1",
        },
      }),
    );
  });

  it("answers empty when no start is a branch, and null when the repository cannot be read or the read fails", async () => {
    const { result } = renderHook(() => useBranchLookup());
    query.mockResolvedValueOnce({ data: { refBranches: [] } });
    await expect(result.current.refBranch(REPO, "a/b")).resolves.toBe("");
    query.mockResolvedValueOnce({ data: { refBranches: null } });
    await expect(result.current.refBranch(REPO, "a/b")).resolves.toBeNull();
    query.mockRejectedValueOnce(new Error("boom"));
    await expect(result.current.refBranch(REPO, "a/b")).resolves.toBeNull();
  });
});
