import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { ReactNode } from "react";
import { act, render, screen } from "@testing-library/react";
import { leaveDisabled } from "@/test/press";
import { BlueprintSyncsPage } from "@/features/blueprints/pages/blueprint-syncs-page";
import type { UseBlueprintSyncsResult } from "@/features/blueprints/hooks/use-blueprint-syncs";

vi.mock("@tanstack/react-router", () => ({
  Link: ({ to, children }: { to: string; children: ReactNode }) => (
    <a href={to}>{children}</a>
  ),
}));

vi.mock("@/features/blueprints/lib/blueprint-detail", () => ({
  useBlueprintDetail: () => ({
    blueprint: {
      id: "exs-1",
      name: "app",
      repo: "https://github.com/bex-co/app",
      branch: "main",
      path: "render.yaml",
    },
    linkId: "exs-1",
  }),
}));

const syncsHookState = vi.hoisted(() => ({
  value: {} as UseBlueprintSyncsResult,
}));

vi.mock("@/features/blueprints/hooks/use-blueprint-syncs", () => ({
  useBlueprintSyncs: () => syncsHookState.value,
}));

let observerCallback: IntersectionObserverCallback | null = null;
const observeMock = vi.fn();
const disconnectMock = vi.fn();
const originalIntersectionObserver = globalThis.IntersectionObserver;

class MockIntersectionObserver implements IntersectionObserver {
  readonly root = null;
  readonly rootMargin = "250px";
  readonly thresholds = [0];
  constructor(cb: IntersectionObserverCallback) {
    observerCallback = cb;
  }
  observe = observeMock;
  unobserve = vi.fn();
  disconnect = disconnectMock;
  takeRecords = () => [];
}

const sampleSync = {
  id: "exe-1",
  commitId: "abcdef1234567890",
  commitMessage: "Update render.yaml",
  state: "success",
  startedAt: "2026-11-29T10:00:00Z",
  completedAt: "2026-11-29T10:01:00Z",
  errorMessage: null,
  note: null,
};

describe("BlueprintSyncsPage scroll pagination (w3/m719)", () => {
  beforeEach(() => {
    observerCallback = null;
    observeMock.mockReset();
    disconnectMock.mockReset();
    globalThis.IntersectionObserver = MockIntersectionObserver;
  });

  afterEach(() => {
    globalThis.IntersectionObserver = originalIntersectionObserver;
  });

  it("triggers loadMore when the scroll sentinel enters the viewport while hasMore is true", () => {
    const loadMore = vi.fn();
    syncsHookState.value = {
      syncs: [sampleSync],
      loading: false,
      loadingMore: false,
      loadMoreError: false,
      error: undefined,
      hasMore: true,
      loadMore,
    };

    render(<BlueprintSyncsPage />);

    const sentinel = screen.getByTestId("blueprint-syncs-sentinel");
    expect(observeMock).toHaveBeenCalledWith(sentinel);
    expect(observerCallback).not.toBeNull();

    observerCallback?.(
      [{ isIntersecting: true } as IntersectionObserverEntry],
      {} as IntersectionObserver,
    );
    expect(loadMore).toHaveBeenCalledTimes(1);
  });

  it("does not observe or auto-trigger while loadingMore is true and shows loading status", () => {
    const loadMore = vi.fn();
    syncsHookState.value = {
      syncs: [sampleSync],
      loading: false,
      loadingMore: true,
      loadMoreError: false,
      error: undefined,
      hasMore: true,
      loadMore,
    };

    render(<BlueprintSyncsPage />);

    expect(observeMock).not.toHaveBeenCalled();
    expect(screen.getByRole("status")).toHaveTextContent("Loading older syncs");
  });

  // w3-routine/343: the button is on the screen once it has the focus, which
  // starts the read by itself and turns it off.
  it("takes the keyboard to the first sync that came after Load more", () => {
    const show = (over: Partial<UseBlueprintSyncsResult>) => {
      syncsHookState.value = {
        syncs: [sampleSync],
        loading: false,
        loadingMore: false,
        loadMoreError: false,
        error: undefined,
        hasMore: true,
        loadMore: vi.fn(),
        ...over,
      };
      return <BlueprintSyncsPage />;
    };
    const { rerender } = render(show({}));
    act(() => screen.getByRole("button").focus());
    rerender(show({ loadingMore: true }));
    leaveDisabled();
    rerender(
      show({
        syncs: [sampleSync, { ...sampleSync, id: "exe-2" }],
        hasMore: false,
      }),
    );
    expect(screen.getAllByRole("listitem")[1]).toContainElement(
      document.activeElement as HTMLElement,
    );
  });

  it("omits the sentinel when hasMore is false", () => {
    syncsHookState.value = {
      syncs: [sampleSync],
      loading: false,
      loadingMore: false,
      loadMoreError: false,
      error: undefined,
      hasMore: false,
      loadMore: vi.fn(),
    };

    render(<BlueprintSyncsPage />);

    expect(screen.queryByTestId("blueprint-syncs-sentinel")).toBeNull();
    expect(observeMock).not.toHaveBeenCalled();
  });
});
