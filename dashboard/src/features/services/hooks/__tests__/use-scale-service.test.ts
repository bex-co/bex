import { act, renderHook } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { ApolloClient, InMemoryCache } from "@apollo/client";
import { MockLink } from "@apollo/client/testing";
import { ScaleServiceDocument } from "@/graphql/definitions";

const mockUseMutation = vi.fn();
vi.mock("@apollo/client/react", () => ({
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

import { useScaleService } from "@/features/services/hooks/use-scale-service";
import enServices from "@/features/services/locales/en";
import zhServices from "@/features/services/locales/zh";

beforeEach(() => {
  mockUseMutation.mockReset();
  toastSuccess.mockReset();
  toastError.mockReset();
});

describe("useScaleService", () => {
  it("publishes the returned running count into the shared Service cache", async () => {
    const id = "srv-web";
    const cacheKey = `Service:${id}`;
    const cache = new InMemoryCache().restore({
      [cacheKey]: { __typename: "Service", replicas: 1, runningInstances: 1 },
    });
    const variables = { id, numInstances: 4 };
    const client = new ApolloClient({
      cache,
      link: new MockLink([
        {
          request: { query: ScaleServiceDocument, variables },
          result: {
            data: {
              scaleService: {
                __typename: "Service",
                id,
                replicas: 4,
                runningInstances: 2,
              },
            },
          },
        },
      ]),
    });
    await client.mutate({ mutation: ScaleServiceDocument, variables });
    expect(cache.extract()[cacheKey]).toMatchObject({
      replicas: 4,
      runningInstances: 2,
    });
  });

  it("keeps English and Chinese acknowledgements in asynchronous tense", () => {
    expect(enServices["services.scaleSuccess_one"].message).toBe(
      "Scaling to {count} instance…",
    );
    expect(enServices["services.scaleSuccess_other"].message).toBe(
      "Scaling to {count} instances…",
    );
    expect(zhServices["services.scaleSuccess_other"].message).toBe(
      "正在缩放至 {count} 个实例…",
    );
  });

  it("acknowledges accepted intent without claiming convergence", async () => {
    const mutate = vi.fn().mockResolvedValue({});
    mockUseMutation.mockReturnValue([mutate, { loading: false }]);
    const { result } = renderHook(() => useScaleService());

    await act(async () => {
      expect(await result.current.scaleService("srv-web", 2)).toBe(true);
    });

    expect(mutate).toHaveBeenCalledWith({
      variables: { id: "srv-web", numInstances: 2 },
    });
    expect(toastSuccess).toHaveBeenCalledWith("Scaling to 2 instances…");
    expect(toastSuccess).not.toHaveBeenCalledWith(
      expect.stringMatching(/^Scaled/),
    );
    expect(toastError).not.toHaveBeenCalled();
  });

  it("preserves the mutation rejection as an error and returns false", async () => {
    mockUseMutation.mockReturnValue([
      vi.fn().mockRejectedValue(new Error("forbidden")),
      { loading: false },
    ]);
    const { result } = renderHook(() => useScaleService());

    await act(async () => {
      expect(await result.current.scaleService("srv-web", 2)).toBe(false);
    });

    expect(toastError).toHaveBeenCalledWith("Failed to update instance count.");
    expect(toastSuccess).not.toHaveBeenCalled();
  });
});
