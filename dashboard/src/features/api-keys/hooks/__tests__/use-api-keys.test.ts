import { describe, it, expect, vi, beforeEach } from "vitest";
import { renderHook } from "@testing-library/react";
import { print } from "graphql";
import { AccountApiKeysDocument, ApiKeysDocument } from "@/graphql/definitions";
import { useApiKeys } from "@/features/api-keys/hooks/use-api-keys";

const mockUseQuery = vi.fn();
vi.mock("@apollo/client/react", () => ({
  useQuery: (...args: unknown[]) => mockUseQuery(...args),
}));

let currentWorkspaceId: string | null = "tea-a";
vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => ({
    currentWorkspaceId,
    currentWorkspace: { name: "Workspace A" },
  }),
}));

const key = {
  id: "key-1",
  name: "deploy-agent",
  createdAt: "2026-07-01T00:00:00Z",
  createdBy: "user:minter",
  lastUsedAt: "2026-07-05T00:00:00Z",
  permissions: {
    all: false,
    grants: [{ permission: "services", level: "read" }],
  },
};
const queryState = { loading: false, error: undefined, refetch: vi.fn() };

beforeEach(() => {
  mockUseQuery.mockReset();
  mockUseQuery.mockReturnValue(queryState);
  currentWorkspaceId = "tea-a";
});

describe("useApiKeys", () => {
  it("reads personal keys as soon as settings loads and preserves their owning workspaces", () => {
    currentWorkspaceId = null;
    mockUseQuery.mockImplementation((document) => ({
      ...queryState,
      data:
        document === AccountApiKeysDocument
          ? {
              accountApiKeys: [
                {
                  apiKey: key,
                  workspaceId: "tea-b",
                  workspaceName: "Workspace B",
                },
                {
                  apiKey: { ...key, id: null },
                  workspaceId: "tea-a",
                  workspaceName: "Workspace A",
                },
              ],
            }
          : undefined,
    }));
    const { result } = renderHook(() => useApiKeys());
    expect(mockUseQuery).toHaveBeenCalledWith(
      AccountApiKeysDocument,
      expect.objectContaining({ skip: false }),
    );
    expect(mockUseQuery).toHaveBeenCalledWith(
      ApiKeysDocument,
      expect.objectContaining({ skip: true }),
    );
    expect(result.current.loading).toBe(false);
    expect(result.current.keys).toEqual([
      { ...key, workspaceId: "tea-b", workspaceName: "Workspace B" },
    ]);
    expect(print(AccountApiKeysDocument)).not.toMatch(/\b(secret|key)\b/);
  });

  it("returns an empty list while loading with no data yet", () => {
    mockUseQuery.mockReturnValue({ ...queryState, loading: true });
    const { result } = renderHook(() => useApiKeys());
    expect(result.current.keys).toEqual([]);
    expect(result.current.loading).toBe(true);
  });

  it("waits for a selected workspace before asking for the Admin list", () => {
    currentWorkspaceId = null;
    const { result } = renderHook(() => useApiKeys(true));
    expect(mockUseQuery).toHaveBeenCalledWith(
      ApiKeysDocument,
      expect.objectContaining({
        variables: { ownerId: null, allMembers: true },
        skip: true,
      }),
    );
    expect(result.current.loading).toBe(true);
  });

  it("reads every member's keys only in the selected workspace", () => {
    mockUseQuery.mockImplementation((document) => ({
      ...queryState,
      data: document === ApiKeysDocument ? { apiKeys: [key, null] } : undefined,
    }));
    const { result } = renderHook(() => useApiKeys(true));
    expect(mockUseQuery).toHaveBeenCalledWith(
      AccountApiKeysDocument,
      expect.objectContaining({ skip: true }),
    );
    expect(mockUseQuery).toHaveBeenCalledWith(
      ApiKeysDocument,
      expect.objectContaining({
        variables: { ownerId: "tea-a", allMembers: true },
        skip: false,
      }),
    );
    expect(result.current.keys).toEqual([
      { ...key, workspaceId: "tea-a", workspaceName: "Workspace A" },
    ]);
  });
});
