import { describe, it, expect, vi, beforeEach } from "vitest";
import { renderHook } from "@testing-library/react";
import { usePersonalWorkspace } from "../use-personal-workspace";

const query = vi.fn();
vi.mock("@apollo/client/react", () => ({
  useQuery: (...args: unknown[]) => query(...args),
}));
vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => ({ currentWorkspaceId: "tea-1" }),
}));

function roster(
  ...members: { email: string; isSelf: boolean; isOwner: boolean }[]
) {
  return { data: { workspaceMembers: members }, loading: false };
}

// w4/857: Render's list leaves Created by out where the signed-in user is the
// owner; in bex, where the workspace is bound to the viewer (ADR024).
describe("usePersonalWorkspace (w4/857)", () => {
  beforeEach(() => query.mockReset());

  it("is personal when the viewer's own row is the workspace's owner", () => {
    query.mockReturnValue(
      roster(
        { email: "ada@example.com", isSelf: true, isOwner: true },
        { email: "bob@example.com", isSelf: false, isOwner: false },
      ),
    );
    const { result } = renderHook(() => usePersonalWorkspace());
    expect(result.current).toEqual({ personal: true, loading: false });
    expect(query.mock.calls[0][1]).toMatchObject({
      variables: { workspaceId: "tea-1" },
      skip: false,
    });
  });

  it("is not personal to a member when someone else owns it", () => {
    query.mockReturnValue(
      roster(
        { email: "ada@example.com", isSelf: false, isOwner: true },
        { email: "bob@example.com", isSelf: true, isOwner: false },
      ),
    );
    const { result } = renderHook(() => usePersonalWorkspace());
    expect(result.current.personal).toBe(false);
  });

  it("is not personal in a workspace no one is bound to", () => {
    query.mockReturnValue(
      roster({ email: "ada@example.com", isSelf: true, isOwner: false }),
    );
    const { result } = renderHook(() => usePersonalWorkspace());
    expect(result.current.personal).toBe(false);
  });

  it("is not personal to a member who may not read the roster", () => {
    query.mockReturnValue({ data: undefined, loading: false });
    const { result } = renderHook(() => usePersonalWorkspace());
    expect(result.current).toEqual({ personal: false, loading: false });
  });

  it("says it is still loading until the roster answers", () => {
    query.mockReturnValue({ data: undefined, loading: true });
    const { result } = renderHook(() => usePersonalWorkspace());
    expect(result.current).toEqual({ personal: false, loading: true });
  });
});
