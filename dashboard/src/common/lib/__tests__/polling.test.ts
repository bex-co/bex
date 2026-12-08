import { describe, it, expect, afterEach, vi } from "vitest";
import { act, renderHook } from "@testing-library/react";
import {
  CONVERGING_POLL_INTERVAL_MS,
  FAST_POLL_WINDOW_MS,
  RESOURCE_POLL_INTERVAL_MS,
  skipPollWhenHidden,
  useConvergingPoll,
} from "@/common/lib/polling";
import { PRIMED_FETCH_POLICY } from "@/common/lib/fetch-policy";

// The two shared primitives w9/m62 leans on across the metrics/deploy/usage
// hooks (visibility-gated polling) and the primed list/detail hooks
// (cache-first mount). Guarding them here catches a regression once, centrally.

describe("skipPollWhenHidden", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("skips the poll tick while the document is hidden", () => {
    vi.spyOn(document, "hidden", "get").mockReturnValue(true);
    expect(skipPollWhenHidden()).toBe(true);
  });

  it("allows the poll tick while the document is visible", () => {
    vi.spyOn(document, "hidden", "get").mockReturnValue(false);
    expect(skipPollWhenHidden()).toBe(false);
  });
});

describe("PRIMED_FETCH_POLICY", () => {
  it("reads the warm (SSR/prefetch-primed) cache without a mount refetch", () => {
    // cache-first is what makes a primed navigation render from cache with no
    // duplicate network request; a regression to cache-and-network would refire
    // on mount and throw the prefetch away.
    expect(PRIMED_FETCH_POLICY).toBe("cache-first");
  });
});

it("bounds a fast poll keyed to a desired count and renews it for a different count", () => {
  vi.useFakeTimers();
  const start = vi.fn();
  const stop = vi.fn();
  const { rerender, unmount } = renderHook(
    ({ target }) => useConvergingPoll(start, stop, false, true, target),
    { initialProps: { target: "app:2" } },
  );
  try {
    expect(start).toHaveBeenLastCalledWith(CONVERGING_POLL_INTERVAL_MS);
    act(() => vi.advanceTimersByTime(FAST_POLL_WINDOW_MS));
    expect(start).toHaveBeenLastCalledWith(RESOURCE_POLL_INTERVAL_MS);

    rerender({ target: "app:3" });
    expect(start).toHaveBeenLastCalledWith(CONVERGING_POLL_INTERVAL_MS);
  } finally {
    unmount();
    vi.useRealTimers();
  }
});
