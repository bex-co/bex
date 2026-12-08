import { act, renderHook } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import {
  AutoscalingConfigDocument,
  DisableAutoscalingDocument,
  MetricsDocument,
  ServerDocument,
  SetAutoscalingDocument,
  type AutoscalingConfigQuery,
} from "@/graphql/definitions";

const mockUseQuery = vi.fn();
const mockUseMutation = vi.fn();
const mockRefetchQueries = vi.fn();
vi.mock("@apollo/client/react", () => ({
  useApolloClient: () => ({ refetchQueries: mockRefetchQueries }),
  useQuery: (...args: unknown[]) => mockUseQuery(...args),
  useMutation: (...args: unknown[]) => mockUseMutation(...args),
}));

const toastSuccess = vi.fn();
const toastError = vi.fn();
vi.mock("sonner", () => ({
  toast: {
    success: (...args: unknown[]) => toastSuccess(...args),
    error: (...args: unknown[]) => toastError(...args),
  },
}));

import { useAutoscaling } from "@/features/services/hooks/use-autoscaling";

beforeEach(() => {
  mockUseQuery.mockReset().mockReturnValue({ data: undefined, loading: false });
  mockUseMutation.mockReset();
  mockRefetchQueries.mockReset().mockReturnValue(Promise.resolve([]));
  toastSuccess.mockReset();
  toastError.mockReset();
});

function setupMutations() {
  const setMutate = vi.fn().mockResolvedValue({});
  const disableMutate = vi.fn().mockResolvedValue({});
  mockUseMutation.mockImplementation((doc: unknown) => {
    if (doc === SetAutoscalingDocument) return [setMutate];
    if (doc === DisableAutoscalingDocument) return [disableMutate];
    return [vi.fn()];
  });
  return { setMutate, disableMutate };
}

describe("useAutoscaling target metric refresh (w6/232)", () => {
  it("refetches only CPU_TARGET and MEMORY_TARGET metrics for the saved service", async () => {
    const { setMutate } = setupMutations();
    const { result } = renderHook(() => useAutoscaling("srv-web"));

    await act(async () => {
      expect(
        await result.current.save({
          minInstances: 1,
          maxInstances: 4,
          targetCPUPercent: 70,
          targetMemoryPercent: 80,
        }),
      ).toBe(true);
    });

    expect(setMutate).toHaveBeenCalledWith(
      expect.objectContaining({
        refetchQueries: [
          { query: AutoscalingConfigDocument, variables: { id: "srv-web" } },
          { query: ServerDocument, variables: { id: "srv-web" } },
        ],
      }),
    );
    expect(mockRefetchQueries).toHaveBeenCalledTimes(1);
    const call = mockRefetchQueries.mock.calls[0][0] as {
      include: unknown[];
      onQueryUpdated: (q: { variables: unknown }) => boolean;
    };
    expect(call.include).toEqual([MetricsDocument]);

    const queryOf = (name: string, resource: string) => ({
      variables: {
        query: { name, filters: [{ field: "RESOURCE", values: [resource] }] },
      },
    });
    expect(call.onQueryUpdated(queryOf("CPU_TARGET", "srv-web"))).toBe(true);
    expect(call.onQueryUpdated(queryOf("MEMORY_TARGET", "srv-web"))).toBe(true);
    expect(call.onQueryUpdated(queryOf("CPU", "srv-web"))).toBe(false);
    expect(call.onQueryUpdated(queryOf("MEMORY", "srv-web"))).toBe(false);
    expect(call.onQueryUpdated(queryOf("CPU_TARGET", "srv-other"))).toBe(false);
  });

  it("refetches target metrics after disabling autoscaling so target lines clear", async () => {
    const { disableMutate } = setupMutations();
    const { result } = renderHook(() => useAutoscaling("srv-web"));

    await act(async () => {
      expect(await result.current.disable()).toBe(true);
    });

    expect(mockRefetchQueries).toHaveBeenCalledTimes(1);
    expect(mockRefetchQueries.mock.calls[0][0].include).toEqual([
      MetricsDocument,
    ]);
    expect(disableMutate).toHaveBeenCalledWith({
      variables: { id: "srv-web" },
      refetchQueries: [
        { query: AutoscalingConfigDocument, variables: { id: "srv-web" } },
        { query: ServerDocument, variables: { id: "srv-web" } },
      ],
    });
  });
});

it("loads and forwards saved disabled target percentages", async () => {
  const { setMutate } = setupMutations();
  mockUseQuery.mockReturnValue({
    data: { autoscalingConfig: { enabled: true, disabledMemoryPercent: 75 } },
    loading: false,
  });
  const { result } = renderHook(() => useAutoscaling("srv-web"));
  expect(result.current.disabledMemoryPercent).toBe(75);
  expect(result.current.disabledCPUPercent).toBeNull();
  await act(async () => {
    await result.current.save({
      minInstances: 1,
      maxInstances: 3,
      targetMemoryPercent: 75,
      disabledCPUPercent: 80,
    });
  });
  expect(setMutate).toHaveBeenCalledWith(
    expect.objectContaining({
      variables: expect.objectContaining({
        targetMemoryPercent: 75,
        disabledCPUPercent: 80,
      }),
    }),
  );
});

it("uses the polled service policy in place of an independently cached config", () => {
  setupMutations();
  const observedConfig: NonNullable<AutoscalingConfigQuery["autoscalingConfig"]> = {
    __typename: "Autoscaling",
    enabled: true,
    minInstances: 1,
    maxInstances: 3,
    targetCPUPercent: 70,
    targetMemoryPercent: null,
    disabledCPUPercent: null,
    disabledMemoryPercent: 80,
    metricsUnavailable: false,
  };
  mockUseQuery.mockReturnValue({
    data: { autoscalingConfig: { ...observedConfig, enabled: false } },
    loading: false,
  });
  const { result, rerender } = renderHook(
    (cfg: AutoscalingConfigQuery["autoscalingConfig"]) =>
      useAutoscaling("srv-web", { observedConfig: cfg }),
    { initialProps: observedConfig },
  );
  expect(mockUseQuery).toHaveBeenLastCalledWith(AutoscalingConfigDocument, {
    variables: { id: "srv-web" },
    skip: true,
  });
  expect(result.current.enabled).toBe(true);
  expect(result.current.disabledMemoryPercent).toBe(80);

  rerender({ ...observedConfig, enabled: false, disabledMemoryPercent: 75 });
  expect(result.current.enabled).toBe(false);
  expect(result.current.disabledMemoryPercent).toBe(75);
});
