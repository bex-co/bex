import { describe, it, expect, vi, afterEach, beforeEach } from "vitest";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import {
  RouterProvider,
  createRouter,
  createRootRoute,
  createRoute,
  createMemoryHistory,
} from "@tanstack/react-router";
import {
  EdgeCachingSection,
  type EdgeCachingSectionProps,
} from "@/features/services/components/edge-caching-section";
import {
  SettingsSectionSkeleton,
  type SettingsSkeletonService,
} from "@/features/services/components/service-settings-skeleton";
import type { EdgeCacheEventView } from "@/features/services/hooks/use-edge-cache";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { CREATE_REASON, mockCapabilities } from "@/test/mocks/capabilities";

// Stub the mutation + events hooks so component tests don't need an Apollo context.
const mockSetCacheProfile = vi.fn().mockResolvedValue(true);
const mockPurgeCache = vi.fn().mockResolvedValue(true);
const mockRefreshEvents = vi.fn();
let mockEvents: EdgeCacheEventView[] = [];

vi.mock("@/features/services/hooks/use-edge-cache", () => ({
  EDGE_CACHE_RENDER_EVENT_TYPES:
    "EdgeCacheEnabled,EdgeCacheDisabled,EdgeCachePurged",
  useEdgeCache: () => ({
    setCacheProfile: mockSetCacheProfile,
    purgeCache: mockPurgeCache,
    saving: false,
    purging: false,
  }),
  useEdgeCacheEvents: () => ({
    events: mockEvents,
    loading: false,
    refresh: mockRefreshEvents,
  }),
}));

async function renderSection(
  props: EdgeCachingSectionProps,
  viewerEmail?: string,
) {
  const rootRoute = createRootRoute();
  const indexRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/",
    component: () => <EdgeCachingSection {...props} />,
  });
  const router = createRouter({
    routeTree: rootRoute.addChildren([indexRoute]),
    history: createMemoryHistory({ initialEntries: ["/"] }),
    context: {
      client: {} as never,
      // The signed-in viewer, whom an activity row calls "you".
      session: viewerEmail
        ? ({ identity: { traits: { email: viewerEmail } } } as never)
        : null,
    },
  });
  const view = render(<RouterProvider router={router} />);
  await screen.findByText("Edge Caching");
  return view;
}

function radio(name: RegExp) {
  return screen.getByRole("radio", { name });
}

describe("EdgeCachingSection", () => {
  beforeEach(() => {
    mockSetCacheProfile.mockReset().mockResolvedValue(true);
    mockPurgeCache.mockReset().mockResolvedValue(true);
    mockRefreshEvents.mockReset();
    mockEvents = [];
  });

  it("renders the three Render options with the saved profile selected", async () => {
    await renderSection({
      serviceId: "web",
      plan: "starter",
      runningPlan: "starter",
      cacheProfile: "origin-controlled-all",
      savedCacheProfile: "origin-controlled-all",
    });
    expect(screen.getByText("Edge Caching")).toBeInTheDocument();
    expect(screen.getByText("Cacheable file types")).toBeInTheDocument();
    expect(screen.getAllByRole("radio")).toHaveLength(3);
    expect(radio(/^None/)).toHaveAttribute("aria-checked", "false");
    expect(radio(/Common static files/)).toHaveAttribute(
      "aria-checked",
      "false",
    );
    expect(radio(/All files/)).toHaveAttribute("aria-checked", "true");
    // The All-files option warns that dynamic content should opt out.
    expect(radio(/All files/)).toHaveTextContent(/dynamic content/);
    expect(
      screen.getByText("The cache is purged on every successful deploy."),
    ).toBeInTheDocument();
  });

  it("reads a missing profile as None", async () => {
    await renderSection({
      serviceId: "web",
      plan: "starter",
      cacheProfile: null,
    });
    expect(radio(/^None/)).toHaveAttribute("aria-checked", "true");
  });

  it("confirms before enabling caching from None and cancels without calling setCacheProfile", async () => {
    const user = userEvent.setup();
    await renderSection({
      serviceId: "web",
      plan: "starter",
      cacheProfile: "no-cache",
    });
    const save = screen.getByRole("button", { name: "Save edge caching" });
    // Nothing to save until the selection differs from the saved profile.
    expect(save).toBeDisabled();

    await user.click(radio(/Common static files/));
    expect(radio(/Common static files/)).toHaveAttribute(
      "aria-checked",
      "true",
    );
    expect(save).toBeEnabled();
    await user.click(save);

    // Confirmation dialog appears before any mutation runs.
    expect(mockSetCacheProfile).not.toHaveBeenCalled();
    expect(
      screen.getByRole("heading", { name: "Enable edge caching?" }),
    ).toBeInTheDocument();
    expect(
      screen.getByText(/Cache-Control: no-store or private/),
    ).toBeInTheDocument();

    // Cancelling sends no mutation and keeps the draft selected.
    await user.click(screen.getByRole("button", { name: "Cancel" }));
    expect(mockSetCacheProfile).not.toHaveBeenCalled();
    expect(radio(/Common static files/)).toHaveAttribute(
      "aria-checked",
      "true",
    );

    // Confirming calls setCacheProfile and refreshes recent cache events.
    await user.click(save);
    await user.click(screen.getByRole("button", { name: "Confirm and save" }));
    expect(mockSetCacheProfile).toHaveBeenCalledWith(
      "web",
      "origin-controlled",
    );
    expect(mockRefreshEvents).toHaveBeenCalledTimes(1);
  });

  it("confirms before widening caching from Common static files to All files", async () => {
    const user = userEvent.setup();
    await renderSection({
      serviceId: "web",
      plan: "starter",
      cacheProfile: "origin-controlled",
      savedCacheProfile: "origin-controlled",
    });
    await user.click(radio(/All files/));
    await user.click(screen.getByRole("button", { name: "Save edge caching" }));

    expect(mockSetCacheProfile).not.toHaveBeenCalled();
    expect(
      screen.getByRole("heading", { name: "Cache all eligible files?" }),
    ).toBeInTheDocument();
    expect(
      screen.getByText(/dynamic or authenticated routes/i),
    ).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Confirm and save" }));
    expect(mockSetCacheProfile).toHaveBeenCalledWith(
      "web",
      "origin-controlled-all",
    );
    expect(mockRefreshEvents).toHaveBeenCalledTimes(1);
  });

  it("saves immediately without enable confirmation when disabling or narrowing", async () => {
    const user = userEvent.setup();
    const { unmount } = await renderSection({
      serviceId: "web",
      plan: "starter",
      cacheProfile: "origin-controlled-all",
      savedCacheProfile: "origin-controlled-all",
    });

    // Narrowing origin-controlled-all -> origin-controlled needs no warning.
    await user.click(radio(/Common static files/));
    await user.click(screen.getByRole("button", { name: "Save edge caching" }));
    expect(screen.queryByRole("alertdialog")).toBeNull();
    expect(mockSetCacheProfile).toHaveBeenCalledWith(
      "web",
      "origin-controlled",
    );

    unmount();
    mockSetCacheProfile.mockClear();

    // Disabling -> no-cache needs no warning.
    await renderSection({
      serviceId: "web",
      plan: "starter",
      cacheProfile: "origin-controlled",
      savedCacheProfile: "origin-controlled",
    });
    await user.click(radio(/^None/));
    await user.click(screen.getByRole("button", { name: "Save edge caching" }));
    expect(screen.queryByRole("alertdialog")).toBeNull();
    expect(mockSetCacheProfile).toHaveBeenCalledWith("web", "no-cache");
  });

  it("preserves the draft and skips event refresh when setCacheProfile fails", async () => {
    mockSetCacheProfile.mockResolvedValueOnce(false);
    const user = userEvent.setup();
    await renderSection({
      serviceId: "web",
      plan: "starter",
      cacheProfile: "origin-controlled",
      savedCacheProfile: "origin-controlled",
    });

    await user.click(radio(/^None/));
    await user.click(screen.getByRole("button", { name: "Save edge caching" }));

    expect(mockSetCacheProfile).toHaveBeenCalledWith("web", "no-cache");
    expect(mockRefreshEvents).not.toHaveBeenCalled();
    expect(radio(/^None/)).toHaveAttribute("aria-checked", "true");
    expect(
      screen.getByRole("button", { name: "Save edge caching" }),
    ).toBeEnabled();
  });

  it("disables Purge cache while caching is off", async () => {
    await renderSection({
      serviceId: "web",
      plan: "starter",
      cacheProfile: "no-cache",
    });
    expect(screen.getByRole("button", { name: "Purge cache" })).toBeDisabled();
  });

  it("keeps Purge cache tied to the active profile, not the unsaved selection", async () => {
    const user = userEvent.setup();
    await renderSection({
      serviceId: "web",
      plan: "starter",
      cacheProfile: "no-cache",
    });
    await user.click(radio(/All files/));
    expect(screen.getByRole("button", { name: "Purge cache" })).toBeDisabled();
  });

  it("confirms, then purges through purgeServiceCache and refreshes events", async () => {
    const user = userEvent.setup();
    await renderSection({
      serviceId: "web",
      plan: "starter",
      cacheProfile: "origin-controlled",
    });
    const purge = screen.getByRole("button", { name: "Purge cache" });
    expect(purge).toBeEnabled();

    await user.click(purge);
    // The confirmation appears first; nothing is purged yet.
    expect(mockPurgeCache).not.toHaveBeenCalled();
    expect(
      screen.getByRole("heading", { name: "Purge the edge cache?" }),
    ).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Purge cache" }));
    expect(mockPurgeCache).toHaveBeenCalledWith("web");
    expect(mockRefreshEvents).toHaveBeenCalledTimes(1);
  });

  // Render's paid-only section (w1/m1126): the rows dimmed and inert under
  // a footer with the Paid badge, Render's sentence and Upgrade.
  it.each([
    ["on a Free service", "free"],
    ["on a paid service saved to Free with nothing cached", "standard"],
  ])("shows Render's paid-only gate %s", async (_, runningPlan) => {
    await renderSection({
      serviceId: "web",
      plan: "free",
      runningPlan,
      cacheProfile: "no-cache",
      savedCacheProfile: "no-cache",
    });
    const footer = screen.getByRole("note");
    expect(footer).toHaveTextContent(
      "PaidEdge Caching is only available for paid instances.Upgrade",
    );
    expect(
      within(footer).getByRole("link", { name: "Upgrade" }),
    ).toHaveAttribute("href", "/services/web/compute");
    expect(
      screen.queryByText("The cache is purged on every successful deploy."),
    ).toBeNull();
    const body = document.querySelector('[data-paid-only="body"]');
    expect(body).toHaveAttribute("inert");
    expect(body).toHaveAttribute("aria-disabled", "true");
    expect(body).toContainElement(
      screen.getAllByRole("radio", { hidden: true })[0],
    );
    for (const option of screen.getAllByRole("radio", { hidden: true })) {
      expect(option).toBeDisabled();
    }
    expect(
      screen.getByRole("button", { name: "Save edge caching", hidden: true }),
    ).toBeDisabled();
    expect(
      screen.getByRole("button", { name: "Purge cache", hidden: true }),
    ).toBeDisabled();
  });

  it("draws no paid-only gate on a paid service", async () => {
    await renderSection({
      serviceId: "web",
      plan: "starter",
      runningPlan: "starter",
      cacheProfile: "no-cache",
      savedCacheProfile: "no-cache",
    });
    expect(screen.queryByRole("note")).toBeNull();
    expect(screen.queryByRole("link", { name: "Upgrade" })).toBeNull();
    expect(document.querySelector("[data-paid-only]")).toBeNull();
    expect(document.querySelector("[inert]")).toBeNull();
  });

  it("keeps Purge enabled and shows pending-stop notice on a paid-running service with saved Free downgrade", async () => {
    const user = userEvent.setup();
    await renderSection({
      serviceId: "web",
      plan: "free",
      runningPlan: "standard",
      cacheProfile: "origin-controlled",
      savedCacheProfile: "no-cache",
    });

    // Editing is locked on the saved Free plan, and the active running profile is shown.
    expect(radio(/Common static files/)).toHaveAttribute(
      "aria-checked",
      "true",
    );
    for (const option of screen.getAllByRole("radio")) {
      expect(option).toBeDisabled();
    }
    expect(
      screen.getByRole("button", { name: "Save edge caching" }),
    ).toBeDisabled();
    expect(
      screen.getByText(
        "Edge caching remains active until your next deploy applies the Free plan.",
      ),
    ).toBeInTheDocument();

    // Purge stays enabled because the running paid plan still runs the cache.
    const purge = screen.getByRole("button", { name: "Purge cache" });
    expect(purge).toBeEnabled();
    await user.click(purge);
    await user.click(screen.getByRole("button", { name: "Purge cache" }));
    expect(mockPurgeCache).toHaveBeenCalledWith("web");
    expect(mockRefreshEvents).toHaveBeenCalledTimes(1);
  });

  it("keeps the saved profile visible with pending-deploy notice on a Free-running service with saved paid plan", async () => {
    await renderSection({
      serviceId: "web",
      plan: "standard",
      runningPlan: "free",
      cacheProfile: "no-cache",
      savedCacheProfile: "origin-controlled",
    });

    // Shows the saved profile instead of snapping back to "None".
    expect(radio(/Common static files/)).toHaveAttribute(
      "aria-checked",
      "true",
    );
    expect(radio(/^None/)).toHaveAttribute("aria-checked", "false");
    for (const option of screen.getAllByRole("radio")) {
      expect(option).toBeEnabled();
    }
    expect(
      screen.getByText(
        "Takes effect after your next deploy activates the paid compute plan.",
      ),
    ).toBeInTheDocument();
    // Purge stays disabled because the Free-running service is not caching yet.
    expect(screen.getByRole("button", { name: "Purge cache" })).toBeDisabled();
  });

  it("shows compact recent edge-cache activity with a link to filtered Events", async () => {
    mockEvents = [
      {
        id: "evt-1",
        type: "edge_cache_purged",
        timestamp: "2026-12-04T10:00:00Z",
        actorEmail: "alice@example.com",
      },
      {
        id: "evt-2",
        type: "edge_cache_enabled",
        timestamp: "2026-12-04T09:00:00Z",
        actorEmail: null,
      },
      {
        id: "evt-3",
        type: "edge_cache_disabled",
        timestamp: "2026-12-04T08:00:00Z",
        actorEmail: "bob@example.com",
      },
      {
        id: "evt-4",
        type: "edge_cache_enabled",
        timestamp: "2026-12-04T07:00:00Z",
        actorEmail: "carol@example.com",
      },
    ];

    await renderSection({
      serviceId: "web",
      plan: "starter",
      cacheProfile: "origin-controlled",
    });

    expect(screen.getByText("Recent cache activity")).toBeInTheDocument();
    expect(screen.getByText("Edge cache purged")).toBeInTheDocument();
    expect(screen.getByText("by alice@example.com")).toBeInTheDocument();
    expect(screen.getByText("Edge cache enabled")).toBeInTheDocument();
    expect(screen.getByText("Edge cache disabled")).toBeInTheDocument();
    expect(screen.getByText("by bob@example.com")).toBeInTheDocument();
    // Compact strip caps at 3 items.
    expect(screen.queryByText("by carol@example.com")).toBeNull();

    const allEvents = screen.getByRole("link", { name: "View all events" });
    expect(allEvents).toHaveAttribute(
      "href",
      "/services/web/events?et=EdgeCacheEnabled%2CEdgeCacheDisabled%2CEdgeCachePurged",
    );
  });

  // w3-routine/246: the viewer's own change reads "by you", as the Events
  // feed and Cron Runs word it; another member's keeps their email.
  it("words the viewer's own cache activity as by you", async () => {
    mockEvents = [
      {
        id: "evt-mine",
        type: "edge_cache_purged",
        timestamp: "2026-12-04T10:00:00Z",
        actorEmail: "Dev@Example.com",
      },
      {
        id: "evt-theirs",
        type: "edge_cache_enabled",
        timestamp: "2026-12-04T09:00:00Z",
        actorEmail: "alice@example.com",
      },
    ];

    await renderSection(
      { serviceId: "web", plan: "starter", cacheProfile: "origin-controlled" },
      "dev@example.com",
    );

    expect(screen.getByText("by you")).toBeInTheDocument();
    expect(screen.queryByText(/dev@example\.com/i)).toBeNull();
    expect(screen.getByText("by alice@example.com")).toBeInTheDocument();
  });

  it("omits recent-activity chrome cleanly when there are no edge-cache events", async () => {
    mockEvents = [];
    await renderSection({
      serviceId: "web",
      plan: "starter",
      cacheProfile: "origin-controlled",
    });
    expect(screen.queryByText("Recent cache activity")).toBeNull();
    expect(screen.queryByRole("link", { name: "View all events" })).toBeNull();
  });
});

// The cache profile is a service setting (can_create) while a purge is an
// operation a Contributor keeps (can_operate), as Render's role table has it
// (w9/m619).
describe("EdgeCachingSection role gating (w9/m619)", () => {
  beforeEach(() => {
    mockSetCacheProfile.mockReset().mockResolvedValue(true);
    mockPurgeCache.mockReset().mockResolvedValue(true);
    mockRefreshEvents.mockReset();
    mockEvents = [];
  });

  afterEach(() => {
    vi.mocked(useCapabilities).mockReturnValue(mockCapabilities());
  });

  it("holds the profile for a contributor but keeps the purge", async () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "CONTRIBUTOR", canCreate: false }),
    );
    const user = userEvent.setup();
    await renderSection({
      serviceId: "web",
      plan: "starter",
      cacheProfile: "origin-controlled",
    });
    for (const option of screen.getAllByRole("radio")) {
      expect(option).toBeDisabled();
    }
    expect(
      screen.getByRole("button", { name: "Save edge caching" }),
    ).toBeDisabled();
    expect(screen.getByText(CREATE_REASON)).toBeInTheDocument();
    await user.click(radio(/All files/));
    expect(mockSetCacheProfile).not.toHaveBeenCalled();

    const purge = screen.getByRole("button", { name: "Purge cache" });
    expect(purge).toBeEnabled();
    await user.click(purge);
    await user.click(screen.getByRole("button", { name: "Purge cache" }));
    expect(mockPurgeCache).toHaveBeenCalledWith("web");
  });

  it("lets a contributor purge a paid-running service with a saved Free downgrade", async () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "CONTRIBUTOR", canCreate: false }),
    );
    const user = userEvent.setup();
    await renderSection({
      serviceId: "web",
      plan: "free",
      runningPlan: "standard",
      cacheProfile: "origin-controlled",
      savedCacheProfile: "no-cache",
    });
    const purge = screen.getByRole("button", { name: "Purge cache" });
    expect(purge).toBeEnabled();
    await user.click(purge);
    await user.click(screen.getByRole("button", { name: "Purge cache" }));
    expect(mockPurgeCache).toHaveBeenCalledWith("web");
  });

  it("leaves the profile and the purge enabled for a developer", async () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "DEVELOPER", canManage: false }),
    );
    await renderSection({
      serviceId: "web",
      plan: "starter",
      cacheProfile: "origin-controlled",
    });
    for (const option of screen.getAllByRole("radio")) {
      expect(option).toBeEnabled();
    }
    expect(screen.getByRole("button", { name: "Purge cache" })).toBeEnabled();
    expect(screen.queryByText(CREATE_REASON)).toBeNull();
  });

  it("holds the purge for a viewer without can_operate", async () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "VIEWER", canOperate: false, canCreate: false }),
    );
    await renderSection({
      serviceId: "web",
      plan: "starter",
      cacheProfile: "origin-controlled",
    });
    const purge = screen.getByRole("button", { name: "Purge cache" });
    expect(purge).toBeDisabled();
    expect(purge.closest('[data-slot="tooltip-trigger"]')).not.toBeNull();
  });

  it("holds the purge for a viewer on a paid-running service with saved Free downgrade", async () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "VIEWER", canOperate: false, canCreate: false }),
    );
    await renderSection({
      serviceId: "web",
      plan: "free",
      runningPlan: "standard",
      cacheProfile: "origin-controlled",
      savedCacheProfile: "no-cache",
    });
    const purge = screen.getByRole("button", { name: "Purge cache" });
    expect(purge).toBeDisabled();
    expect(purge.closest('[data-slot="tooltip-trigger"]')).not.toBeNull();
  });
});

describe("EdgeCachingCardSkeleton parity", () => {
  const baseService: SettingsSkeletonService = {
    type: "web_service",
    plan: "starter",
    runningPlan: "starter",
    cacheProfile: "origin-controlled",
    savedCacheProfile: "origin-controlled",
  };

  it("reserves the paid-plan card structure and action buttons", () => {
    const { container } = render(
      <SettingsSectionSkeleton section="edge-caching" service={baseService} />,
    );
    expect(container.textContent).toContain("Edge Caching");
    expect(container.textContent).toContain("Cacheable file types");
    expect(container.textContent).toContain(
      "The cache is purged on every successful deploy.",
    );
    expect(container.textContent).toContain("Save edge caching");
    expect(container.textContent).toContain("Purge cache");
    expect(
      container.querySelector('[data-skeleton-item="paid-only-footer"]'),
    ).toBeNull();
  });

  it("reserves the paid-only footer on a Free service", () => {
    const { container } = render(
      <SettingsSectionSkeleton
        section="edge-caching"
        service={{
          ...baseService,
          plan: "free",
          runningPlan: "free",
          cacheProfile: "no-cache",
          savedCacheProfile: "no-cache",
        }}
      />,
    );
    const footer = container.querySelector(
      '[data-skeleton-item="paid-only-footer"]',
    );
    expect(footer).toHaveTextContent(
      "PaidEdge Caching is only available for paid instances.Upgrade",
    );
    expect(container.textContent).not.toContain(
      "The cache is purged on every successful deploy.",
    );
  });

  it("reserves the pending-stop notice for paid-running + saved-Free", () => {
    const { container } = render(
      <SettingsSectionSkeleton
        section="edge-caching"
        service={{
          ...baseService,
          plan: "free",
          runningPlan: "standard",
          cacheProfile: "origin-controlled",
          savedCacheProfile: "no-cache",
        }}
      />,
    );
    expect(container.textContent).toContain(
      "Edge caching remains active until your next deploy applies the Free plan.",
    );
  });

  it("reserves the pending-activate notice for Free-running + saved-paid", () => {
    const { container } = render(
      <SettingsSectionSkeleton
        section="edge-caching"
        service={{
          ...baseService,
          plan: "standard",
          runningPlan: "free",
          cacheProfile: "no-cache",
          savedCacheProfile: "origin-controlled",
        }}
      />,
    );
    expect(container.textContent).toContain(
      "Takes effect after your next deploy activates the paid compute plan.",
    );
  });
});
