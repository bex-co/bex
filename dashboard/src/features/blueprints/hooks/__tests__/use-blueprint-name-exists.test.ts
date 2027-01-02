import { act, renderHook } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { BlueprintNameExistsDocument } from "@/graphql/definitions";
import {
  BLUEPRINT_NAME_CHECK_DEBOUNCE_MS,
  useBlueprintNameExists,
  type UseBlueprintNameExistsOptions,
} from "../use-blueprint-name-exists";

const run = vi.fn();
const lazy = vi.fn();
vi.mock("@apollo/client/react", () => ({
  useLazyQuery: (...args: unknown[]) => lazy(...args),
}));

beforeEach(() => {
  vi.useFakeTimers();
  run.mockReset();
  run.mockResolvedValue({ data: { blueprintNameExists: false } });
  lazy.mockReset();
  lazy.mockReturnValue([run, { loading: false }]);
});

afterEach(() => {
  vi.useRealTimers();
});

function baseOptions(
  overrides: Partial<UseBlueprintNameExistsOptions> = {},
): UseBlueprintNameExistsOptions {
  return {
    blueprintId: "exs-1",
    ownerId: "tea-1",
    currentName: "hello-go",
    draft: "hello-go",
    session: 1,
    ...overrides,
  };
}

describe("useBlueprintNameExists", () => {
  it("queries blueprintNameExists with no-cache and marks a taken name", async () => {
    run.mockResolvedValueOnce({ data: { blueprintNameExists: true } });

    const { result, rerender } = renderHook(
      (props: UseBlueprintNameExistsOptions) => useBlueprintNameExists(props),
      { initialProps: baseOptions({ draft: "hello-go" }) },
    );

    expect(lazy).toHaveBeenCalledWith(BlueprintNameExistsDocument, {
      fetchPolicy: "no-cache",
      notifyOnNetworkStatusChange: true,
    });
    expect(result.current).toMatchObject({ taken: false, checking: false });
    expect(run).not.toHaveBeenCalled();

    rerender(baseOptions({ draft: "taken-bp" }));
    // Save is held during debounce before the request fires.
    expect(result.current).toMatchObject({ taken: false, checking: true });
    expect(run).not.toHaveBeenCalled();

    await act(async () => {
      await vi.advanceTimersByTimeAsync(BLUEPRINT_NAME_CHECK_DEBOUNCE_MS);
    });

    expect(run).toHaveBeenCalledWith({
      variables: {
        name: "taken-bp",
        ownerId: "tea-1",
        blueprintId: "exs-1",
      },
    });
    expect(result.current).toMatchObject({ taken: true, checking: false });
  });

  it("skips the network for blank drafts, closed edit mode, and the Blueprint's own name", async () => {
    const { result, rerender } = renderHook(
      (props: UseBlueprintNameExistsOptions) => useBlueprintNameExists(props),
      { initialProps: baseOptions({ draft: null }) },
    );

    for (const draft of [
      null,
      "",
      "   ",
      "hello-go",
      "HELLO-GO",
      " hello-go ",
    ]) {
      rerender(baseOptions({ draft }));
      await act(async () => {
        await vi.advanceTimersByTimeAsync(BLUEPRINT_NAME_CHECK_DEBOUNCE_MS);
      });
      expect(result.current).toMatchObject({ taken: false, checking: false });
    }
    expect(run).not.toHaveBeenCalled();
  });

  it("ignores stale responses from superseded keystrokes", async () => {
    let resolveFirst!: (value: {
      data: { blueprintNameExists: boolean };
    }) => void;
    run
      .mockImplementationOnce(
        () =>
          new Promise((resolve) => {
            resolveFirst = resolve;
          }),
      )
      .mockResolvedValueOnce({ data: { blueprintNameExists: false } });

    const { result, rerender } = renderHook(
      (props: UseBlueprintNameExistsOptions) => useBlueprintNameExists(props),
      { initialProps: baseOptions({ draft: "taken" }) },
    );

    await act(async () => {
      await vi.advanceTimersByTimeAsync(BLUEPRINT_NAME_CHECK_DEBOUNCE_MS);
    });
    expect(run).toHaveBeenCalledTimes(1);
    expect(result.current.checking).toBe(true);

    // User keeps typing before the first request resolves.
    rerender(baseOptions({ draft: "taken-2" }));
    await act(async () => {
      await vi.advanceTimersByTimeAsync(BLUEPRINT_NAME_CHECK_DEBOUNCE_MS);
    });
    expect(result.current).toMatchObject({ taken: false, checking: false });

    // The earlier taken response arrives late and must not taint "taken-2".
    await act(async () => {
      resolveFirst({ data: { blueprintNameExists: true } });
      await Promise.resolve();
    });
    expect(result.current).toMatchObject({ taken: false, checking: false });
  });

  it("re-checks with no-cache when edit mode re-opens (new session)", async () => {
    run
      .mockResolvedValueOnce({ data: { blueprintNameExists: true } })
      .mockResolvedValueOnce({ data: { blueprintNameExists: false } });

    const { result, rerender } = renderHook(
      (props: UseBlueprintNameExistsOptions) => useBlueprintNameExists(props),
      { initialProps: baseOptions({ draft: "other", session: 1 }) },
    );

    await act(async () => {
      await vi.advanceTimersByTimeAsync(BLUEPRINT_NAME_CHECK_DEBOUNCE_MS);
    });
    expect(result.current).toMatchObject({ taken: true, checking: false });

    // Cancel and re-open edit mode on the same name.
    rerender(baseOptions({ draft: null, session: 1 }));
    rerender(baseOptions({ draft: "other", session: 2 }));
    expect(result.current).toMatchObject({ taken: false, checking: true });

    await act(async () => {
      await vi.advanceTimersByTimeAsync(BLUEPRINT_NAME_CHECK_DEBOUNCE_MS);
    });
    expect(run).toHaveBeenCalledTimes(2);
    expect(result.current).toMatchObject({ taken: false, checking: false });
  });

  it("fails open on query errors so Save can still surface the server response", async () => {
    run.mockRejectedValueOnce(new Error("network down"));

    const { result } = renderHook(() =>
      useBlueprintNameExists(baseOptions({ draft: "candidate" })),
    );

    await act(async () => {
      await vi.advanceTimersByTimeAsync(BLUEPRINT_NAME_CHECK_DEBOUNCE_MS);
    });
    expect(result.current).toMatchObject({ taken: false, checking: false });
  });
});
