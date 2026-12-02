import { describe, expect, it, vi } from "vitest";
import { renderHook } from "@testing-library/react";
import { useServiceInstances } from "../use-service-instances";

// Every call answers a new array of the same instances, as a stubbed query
// does. The client never does, so this is not a test over a real one.
vi.mock("@apollo/client/react", () => ({
  useQuery: () => ({
    data: {
      serviceInstances: [
        { id: "srv-a-up1", createdAt: "", acceptsShell: true },
      ],
    },
    loading: false,
    refetch: async () => undefined,
  }),
}));

describe("useServiceInstances over an array that is new on every render", () => {
  it("settles, and keeps the same list", () => {
    const { result, rerender } = renderHook(() => useServiceInstances("srv-a"));
    const { listed } = result.current;
    rerender();
    expect(result.current.listed).toBe(listed);
    expect(result.current.instances.map(({ id }) => id)).toEqual(["srv-a-up1"]);
  });
});
