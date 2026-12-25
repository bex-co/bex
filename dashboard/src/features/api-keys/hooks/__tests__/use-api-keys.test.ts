import { describe, it, expect, vi, beforeEach } from "vitest";
import { renderHook } from "@testing-library/react";
import { print } from "graphql";
import { AccountApiKeysDocument } from "@/graphql/definitions";
import { useApiKeys } from "@/features/api-keys/hooks/use-api-keys";

const mockUseQuery = vi.fn();
vi.mock("@apollo/client/react", () => ({
  useQuery: (...args: unknown[]) => mockUseQuery(...args),
}));

const key = {
  id: "key-1",
  name: "deploy-agent",
  createdAt: "2026-07-01T00:00:00Z",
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
});

describe("useApiKeys", () => {
  it("reads the caller's own keys and nothing else, and keeps each one's workspace", () => {
    mockUseQuery.mockReturnValue({
      ...queryState,
      data: {
        accountApiKeys: [
          { apiKey: key, workspaceId: "tea-b", workspaceName: "Workspace B" },
          {
            apiKey: { ...key, id: null },
            workspaceId: "tea-a",
            workspaceName: "Workspace A",
          },
        ],
      },
    });
    const { result } = renderHook(() => useApiKeys());
    expect(mockUseQuery.mock.calls.map(([document]) => document)).toEqual([
      AccountApiKeysDocument,
    ]);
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
});
