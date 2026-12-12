import { describe, it, expect, vi, beforeEach } from "vitest";
import { renderHook } from "@testing-library/react";
import { useSelfSubjects } from "../use-self-subjects";

const query = vi.fn();
vi.mock("@apollo/client/react", () => ({
  useQuery: (...args: unknown[]) => query(...args),
}));
vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => ({ currentWorkspaceId: "tea-1" }),
}));

const roster = {
  workspaceMembers: [
    { subject: "kratos-ada", userId: "usr-ada", isSelf: true },
    { subject: "kratos-bob", userId: "usr-bob", isSelf: false },
  ],
};

describe("useSelfSubjects (w9/m1017)", () => {
  beforeEach(() => query.mockReset());

  it("recognizes the caller's own keys by the usr- id a key's createdBy now carries", () => {
    query.mockReturnValue({ data: roster, loading: false });
    const { result } = renderHook(() => useSelfSubjects());
    expect(result.current.subjects.has("usr-ada")).toBe(true);
    expect(result.current.subjects.has("usr-bob")).toBe(false);
    expect(result.current.resolving).toBe(false);
  });

  it("owns nothing until the roster answers", () => {
    query.mockReturnValue({ data: undefined, loading: true });
    const { result } = renderHook(() => useSelfSubjects());
    expect(result.current.subjects.size).toBe(0);
    expect(result.current.resolving).toBe(true);
  });
});
