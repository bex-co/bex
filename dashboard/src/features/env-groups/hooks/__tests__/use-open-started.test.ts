import { renderHook } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

const router = vi.hoisted(() => ({
  state: { location: { pathname: "/services/srv-1/env" } },
  navigate: vi.fn(),
}));
vi.mock("@tanstack/react-router", () => ({ useRouter: () => router }));

import { useOpenStarted } from "@/features/env-groups/hooks/use-open-started";

const deploy = {
  to: "/services/$serviceId/deploys/$deployId",
  params: { serviceId: "srv-1", deployId: "dep-1" },
} as const;

beforeEach(() => {
  router.state.location.pathname = "/services/srv-1/env";
  router.navigate.mockReset();
});

// Render's captureStartPath and isSamePath around a link (w4/773): what a
// link started opens only while the owner is still on the page they chose it
// from.
describe("useOpenStarted", () => {
  it("opens what the change started from the page it was sent on", () => {
    const { result } = renderHook(() => useOpenStarted());
    const open = result.current();
    open(deploy);
    expect(router.navigate).toHaveBeenCalledWith(deploy);
  });

  it("stays put once the owner has left that page", () => {
    const { result } = renderHook(() => useOpenStarted());
    const open = result.current();
    router.state.location.pathname = "/services/srv-1/logs";
    open(deploy);
    expect(router.navigate).not.toHaveBeenCalled();
  });
});
