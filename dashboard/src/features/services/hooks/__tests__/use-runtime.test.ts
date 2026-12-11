import { act, renderHook } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { CombinedGraphQLErrors } from "@apollo/client/errors";
import { ApolloClient, InMemoryCache } from "@apollo/client";
import { MockLink } from "@apollo/client/testing";
import { SetRuntimeDocument } from "@/graphql/definitions";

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

import { useRuntime } from "@/features/services/hooks/use-runtime";

beforeEach(() => {
  mockUseMutation.mockReset();
  toastSuccess.mockReset();
  toastError.mockReset();
});

describe("useRuntime", () => {
  // w33/m973: a switch off docker drops the Dockerfile path and context, and a
  // switch to docker drops the native commands. The cached service must show
  // what bex-api kept, or a switch back would show (and a later save resend)
  // the old values.
  it("publishes the settings the switch dropped into the cached service", async () => {
    const id = "srv-web";
    const cacheKey = `Service:${id}`;
    const cache = new InMemoryCache().restore({
      [cacheKey]: {
        __typename: "Service",
        id,
        runtime: "docker",
        builder: "dockerfile",
        buildCommand: "",
        startCommand: "npm start",
        dockerfilePath: "examples/hello/Dockerfile",
        dockerContext: "examples/hello",
      },
    });
    const variables = { id, runtime: "node" };
    const client = new ApolloClient({
      cache,
      link: new MockLink([
        {
          request: { query: SetRuntimeDocument, variables },
          result: {
            data: {
              setRuntime: {
                __typename: "Service",
                id,
                runtime: "node",
                builder: "native",
                buildCommand: "",
                startCommand: "npm start",
                dockerfilePath: "",
                dockerContext: "",
              },
            },
          },
        },
      ]),
    });
    await client.mutate({ mutation: SetRuntimeDocument, variables });
    expect(cache.extract()[cacheKey]).toMatchObject({
      runtime: "node",
      dockerfilePath: "",
      dockerContext: "",
    });
  });

  it("sends setRuntime with the chosen runtime and reports success", async () => {
    const mutate = vi.fn().mockResolvedValue({});
    mockUseMutation.mockReturnValue([mutate]);
    const { result } = renderHook(() => useRuntime());

    await act(async () => {
      expect(await result.current.setRuntime("srv-web", "python")).toBe(true);
    });

    expect(mutate).toHaveBeenCalledWith({
      variables: { id: "srv-web", runtime: "python" },
    });
    expect(toastSuccess).toHaveBeenCalledWith(
      "Runtime updated. A new deploy has started.",
    );
  });

  // w33/028: a native runtime's commands go with it in one setRuntime.
  it("sends a native runtime's build and start commands in the same mutation", async () => {
    const mutate = vi.fn().mockResolvedValue({});
    mockUseMutation.mockReturnValue([mutate]);
    const { result } = renderHook(() => useRuntime());

    await act(async () => {
      expect(
        await result.current.setRuntime("srv-web", "node", {
          buildCommand: "npm ci",
          startCommand: "npm start",
        }),
      ).toBe(true);
    });

    expect(mutate).toHaveBeenCalledWith({
      variables: {
        id: "srv-web",
        runtime: "node",
        buildCommand: "npm ci",
        startCommand: "npm start",
      },
    });
  });

  it("shows bex-api's refusal as an error instead of a false success", async () => {
    mockUseMutation.mockReturnValue([
      vi.fn().mockRejectedValue(
        new CombinedGraphQLErrors({
          errors: [
            {
              message:
                "bad request: native runtime python requires startCommand",
            },
          ],
        } as never),
      ),
    ]);
    const { result } = renderHook(() => useRuntime());

    await act(async () => {
      expect(await result.current.setRuntime("srv-web", "python")).toBe(false);
    });

    expect(toastSuccess).not.toHaveBeenCalled();
    expect(toastError).toHaveBeenCalledWith(
      "Native runtime python requires startCommand",
    );
  });
});
