import { renderHook } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { useQuery } from "@apollo/client/react";
import { RESOURCE_POLL_INTERVAL_MS } from "@/common/lib/polling";
import { useBlueprints } from "../use-blueprints";

vi.mock("@apollo/client/react", () => ({
  useQuery: vi.fn(),
}));

vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => ({ currentWorkspaceId: "tea-1" }),
}));

beforeEach(() => {
  vi.mocked(useQuery).mockReset();
  vi.mocked(useQuery).mockReturnValue({
    data: { blueprints: [] },
    loading: false,
    error: undefined,
    refetch: vi.fn(),
  } as never);
});

describe("useBlueprints", () => {
  it("reads cache-first and polls by default", () => {
    renderHook(() => useBlueprints());

    expect(vi.mocked(useQuery).mock.calls[0][1]).toMatchObject({
      variables: { ownerId: "tea-1" },
      fetchPolicy: "cache-first",
      pollInterval: RESOURCE_POLL_INTERVAL_MS,
    });
  });

  it("disables polling when poll: false is passed for secondary consumers", () => {
    renderHook(() => useBlueprints({ poll: false }));

    expect(vi.mocked(useQuery).mock.calls[0][1]).toMatchObject({
      variables: { ownerId: "tea-1" },
      fetchPolicy: "cache-first",
      pollInterval: 0,
    });
  });
});
