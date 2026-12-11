import { renderHook } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

const mockUseQuery = vi.fn();
vi.mock("@apollo/client/react", () => ({
  useQuery: (...args: unknown[]) => mockUseQuery(...args),
}));

import {
  SERVICES_SHOWN,
  useCustomDomainCountsByService,
  useCustomDomainOwner,
} from "@/features/services/hooks/use-custom-domain-owner";
import { CustomDomainCreateEligibilityReason } from "@/graphql/definitions";

// w4/m967: the section's reads of owner(ownerId) and
// customDomainCountsByService, as Render's Custom Domains section reads them.

function ownerData(
  eligibility: {
    allowed: boolean;
    reason: CustomDomainCreateEligibilityReason | null;
  },
  customDomains: {
    used: number;
    limit: number;
    isUnlimited: boolean;
    monthlyCostUsd: string | null;
  } | null,
) {
  return {
    data: {
      owner: {
        id: "tea-a",
        customDomainCreateEligibility: { ...eligibility, message: null },
        usage: { customDomains },
      },
    },
    refetch: vi.fn(),
  };
}

const allowed = { allowed: true, reason: null };

beforeEach(() => {
  mockUseQuery.mockReset();
});

describe("useCustomDomainOwner", () => {
  it("reads nothing without a workspace", () => {
    mockUseQuery.mockReturnValue({ data: undefined, refetch: vi.fn() });
    const { result } = renderHook(() => useCustomDomainOwner(null));
    expect(mockUseQuery.mock.calls[0][1]).toMatchObject({ skip: true });
    expect(result.current.refusal).toBeNull();
    expect(result.current.limitReached).toBeNull();
    result.current.refetch();
    expect(mockUseQuery.mock.results[0].value.refetch).not.toHaveBeenCalled();
  });

  it("reaches the limit once every included domain is used", () => {
    for (const [used, reached] of [
      [1, false],
      [2, true],
      [3, true],
    ] as const) {
      mockUseQuery.mockReturnValue(
        ownerData(allowed, {
          used,
          limit: 2,
          isUnlimited: false,
          monthlyCostUsd: "0.175",
        }),
      );
      const { result } = renderHook(() => useCustomDomainOwner("tea-a"));
      expect(result.current.limitReached).toEqual(
        reached ? { used, limit: 2, monthlyCostUsd: "0.175" } : null,
      );
    }
  });

  it("never reaches a limit on a plan that includes every domain, or with none", () => {
    mockUseQuery.mockReturnValue(
      ownerData(allowed, {
        used: 40,
        limit: 0,
        isUnlimited: true,
        monthlyCostUsd: null,
      }),
    );
    expect(
      renderHook(() => useCustomDomainOwner("tea-a")).result.current
        .limitReached,
    ).toBeNull();
    mockUseQuery.mockReturnValue(ownerData(allowed, null));
    expect(
      renderHook(() => useCustomDomainOwner("tea-a")).result.current
        .limitReached,
    ).toBeNull();
  });

  it("gives the refusal only when the add is not allowed", () => {
    mockUseQuery.mockReturnValue(
      ownerData(
        {
          allowed: false,
          reason: CustomDomainCreateEligibilityReason.PaymentMethodRequired,
        },
        null,
      ),
    );
    const { result } = renderHook(() => useCustomDomainOwner("tea-a"));
    expect(result.current.refusal).toBe(
      CustomDomainCreateEligibilityReason.PaymentMethodRequired,
    );
    expect(mockUseQuery.mock.calls[0][1]).toMatchObject({
      variables: { ownerId: "tea-a" },
      skip: false,
    });
    result.current.refetch();
    expect(mockUseQuery.mock.results[0].value.refetch).toHaveBeenCalledOnce();
  });
});

describe("useCustomDomainCountsByService", () => {
  const rows = (n: number) =>
    Array.from({ length: n }, (_, i) => ({
      count: n - i,
      service: { id: `srv-${i}`, name: `s${i}`, userFacingTypeSlug: "web" },
    }));

  it("asks for one more than it lists, and says when there are more", () => {
    mockUseQuery.mockReturnValue({
      data: { customDomainCountsByService: rows(SERVICES_SHOWN + 1) },
    });
    const { result } = renderHook(() =>
      useCustomDomainCountsByService("tea-a"),
    );
    expect(mockUseQuery.mock.calls[0][1]).toMatchObject({
      variables: { ownerId: "tea-a", limit: SERVICES_SHOWN + 1 },
    });
    expect(result.current.services).toHaveLength(SERVICES_SHOWN);
    expect(result.current.services[0]).toEqual({
      id: "srv-0",
      name: "s0",
      count: SERVICES_SHOWN + 1,
    });
    expect(result.current.hasMore).toBe(true);
  });

  it("lists every service when there are no more", () => {
    mockUseQuery.mockReturnValue({
      data: { customDomainCountsByService: rows(SERVICES_SHOWN) },
    });
    const { result } = renderHook(() =>
      useCustomDomainCountsByService("tea-a"),
    );
    expect(result.current.services).toHaveLength(SERVICES_SHOWN);
    expect(result.current.hasMore).toBe(false);
  });
});
