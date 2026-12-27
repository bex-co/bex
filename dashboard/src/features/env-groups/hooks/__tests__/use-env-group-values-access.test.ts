import { renderHook } from "@testing-library/react";
import { expect, it, vi } from "vitest";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { useEnvGroupValuesAccess } from "@/features/env-groups/hooks/use-env-group-values-access";
import { mockCapabilities } from "@/test/mocks/capabilities";
import { ADMIN_ONLY_REASON, ROLE_REASON } from "@/test/mocks/admin-only";

const CHECKING = "Checking whether you can perform this action…";

// Each permission poll checks the group's decision again, so a sentence made
// of the raw reason would change to "Checking…" and back.
it("keeps a group's settled reason while it is checked again, and drops it once access is given", () => {
  const { result, rerender } = renderHook(
    ({ blocked }: { blocked: string | undefined }) =>
      useEnvGroupValuesAccess(blocked),
    { initialProps: { blocked: CHECKING as string | undefined } },
  );
  expect(result.current).toEqual({
    denied: true,
    reason: CHECKING,
    settledReason: undefined,
  });

  rerender({ blocked: ADMIN_ONLY_REASON });
  expect(result.current.settledReason).toBe(ADMIN_ONLY_REASON);
  rerender({ blocked: CHECKING });
  expect(result.current).toEqual({
    denied: true,
    reason: CHECKING,
    settledReason: ADMIN_ONLY_REASON,
  });

  rerender({ blocked: undefined });
  expect(result.current).toEqual({
    denied: false,
    reason: undefined,
    settledReason: undefined,
  });
});

it("gives the role's own reason before the group's", () => {
  vi.mocked(useCapabilities).mockReturnValue(
    mockCapabilities({ role: "VIEWER", canViewSensitive: false }),
  );
  const { result } = renderHook(() => useEnvGroupValuesAccess(ROLE_REASON));
  expect(result.current.settledReason).toBe(
    "Your role can’t reveal secret values. Ask a workspace admin.",
  );
});
