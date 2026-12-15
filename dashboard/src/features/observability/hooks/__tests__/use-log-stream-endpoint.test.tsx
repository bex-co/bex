import { beforeEach, describe, expect, it, vi } from "vitest";
import { renderHook } from "@testing-library/react";
import { useHasLogStreamEndpoint } from "@/features/observability/hooks/use-log-stream-endpoint";

// w6/m1100: a log explorer suggests a log stream only once it knows the
// workspace has no default one.
const query: {
  result: { data?: unknown; error?: Error };
  options?: { variables: unknown; skip: boolean };
} = { result: {} };
vi.mock("@apollo/client/react", () => ({
  useQuery: (_document: unknown, options: typeof query.options) => {
    query.options = options;
    return options?.skip ? {} : query.result;
  },
}));
const workspace: { currentWorkspaceId: string | null } = {
  currentWorkspaceId: "tea-1",
};
vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => workspace,
}));

const settings = (endpoint: string) => ({
  data: { logStreamSettings: { ownerId: "tea-1", endpoint } },
});

beforeEach(() => {
  workspace.currentWorkspaceId = "tea-1";
  query.result = {};
});

describe("useHasLogStreamEndpoint", () => {
  it("reads the workspace's logStreamSettings: true with an endpoint, false without", () => {
    query.result = settings("logs.example.com:6514");
    const { result, rerender } = renderHook(() => useHasLogStreamEndpoint());
    expect(result.current).toBe(true);
    expect(query.options).toMatchObject({
      variables: { ownerId: "tea-1" },
      skip: false,
    });

    query.result = settings("");
    rerender();
    expect(result.current).toBe(false);
  });

  it("is unknown while it loads, when the read fails, and with no workspace", () => {
    const { result, rerender } = renderHook(() => useHasLogStreamEndpoint());
    expect(result.current).toBeUndefined();

    query.result = { ...settings(""), error: new Error("forbidden") };
    rerender();
    expect(result.current).toBeUndefined();

    workspace.currentWorkspaceId = null;
    query.result = settings("");
    rerender();
    expect(query.options?.skip).toBe(true);
    expect(result.current).toBeUndefined();
  });
});
