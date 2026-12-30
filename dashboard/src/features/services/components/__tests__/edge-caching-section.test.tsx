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
import type { LastPurge } from "@/features/services/lib/edge-cache-state";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { CREATE_REASON, mockCapabilities } from "@/test/mocks/capabilities";

// Stub the mutation + Last purged hooks so component tests don't need an
// Apollo context.
const mockSetCacheProfile = vi.fn().mockResolvedValue(true);
const mockPurgeCache = vi.fn().mockResolvedValue(true);
const mockRefreshLastPurge = vi.fn();
const mockClearSaveError = vi.fn();
let mockSaveErrorKey: string | null = null;
let mockLastPurge: LastPurge = null;
let mockLastPurgeLoading = false;
let mockLastPurgeAsks: [string, boolean][] = [];

vi.mock("@/features/services/hooks/use-edge-cache", () => ({
  useEdgeCache: () => ({
    setCacheProfile: mockSetCacheProfile,
    purgeCache: mockPurgeCache,
    saving: false,
    saveErrorKey: mockSaveErrorKey,
    clearSaveError: mockClearSaveError,
    purging: false,
  }),
  useEdgeCacheLastPurge: (serviceId: string, enabled: boolean) => {
    mockLastPurgeAsks.push([serviceId, enabled]);
    return {
      lastPurge: mockLastPurge,
      loading: mockLastPurgeLoading,
      refresh: mockRefreshLastPurge,
    };
  },
}));

const PAID_CACHING: EdgeCachingSectionProps = {
  serviceId: "web",
  plan: "starter",
  runningPlan: "starter",
  cacheProfile: "origin-controlled",
  savedCacheProfile: "origin-controlled",
};
const PAID_OFF: EdgeCachingSectionProps = {
  ...PAID_CACHING,
  cacheProfile: "no-cache",
  savedCacheProfile: "no-cache",
};

// The paid-only footer's Upgrade is a router link.
async function renderSection(props: EdgeCachingSectionProps) {
  const rootRoute = createRootRoute();
  const indexRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/",
    component: () => <EdgeCachingSection {...props} />,
  });
  const router = createRouter({
    routeTree: rootRoute.addChildren([indexRoute]),
    history: createMemoryHistory({ initialEntries: ["/"] }),
    context: { client: {} as never, session: null },
  });
  const view = render(<RouterProvider router={router} />);
  await screen.findByText("Edge Caching");
  return view;
}

const field = () =>
  screen.getByRole("combobox", { name: "Cacheable File Types" });
const editButton = () =>
  screen.getByRole("button", { name: "Edit Cacheable File Types" });
const purgeButton = () => screen.getByRole("button", { name: "Purge cache" });

async function choose(user: ReturnType<typeof userEvent.setup>, name: string) {
  await user.click(field());
  await user.click(
    screen.getByRole("option", { name: new RegExp(`^${name}`) }),
  );
}

function lastPurgedRow() {
  return document.querySelector<HTMLElement>(
    '[data-slot="edge-cache-last-purged"]',
  );
}

beforeEach(() => {
  mockSetCacheProfile.mockReset().mockResolvedValue(true);
  mockPurgeCache.mockReset().mockResolvedValue(true);
  mockRefreshLastPurge.mockReset();
  mockClearSaveError.mockReset();
  mockSaveErrorKey = null;
  mockLastPurge = null;
  mockLastPurgeLoading = false;
  mockLastPurgeAsks = [];
});

describe("EdgeCachingSection (w1/m1127)", () => {
  it("reads Render's description, field, help and options", async () => {
    const user = userEvent.setup();
    await renderSection(PAID_CACHING);

    expect(screen.getByText("Edge Caching")).toBeInTheDocument();
    expect(
      screen.getByText(
        "Serve static content at the edge to improve performance and reduce service load.",
      ),
    ).toBeInTheDocument();
    expect(
      screen.getByText(/Specify which file types bex is allowed to cache/),
    ).toHaveTextContent(
      "Specify which file types bex is allowed to cache for your service. You can fine-tune this behavior with Cache-Control headers.",
    );
    // The closed field shows the saved option's label only.
    expect(field()).toHaveTextContent(/^Common static files$/);
    expect(field()).toBeDisabled();

    await user.click(editButton());
    await user.click(field());
    const options = screen.getAllByRole("option");
    expect(options.map((o) => o.textContent)).toEqual([
      "NoneDisable edge caching and serve all content directly from your service.",
      "Common static filesOnly cache file types that are usually static, such as images and PDFs. Includes JS and CSS, but not HTML or JSON.",
      "All files (advanced)Cache all of this service's responses unless prevented by a Cache-Control or Set-Cookie header.",
    ]);
  });

  it("reads a missing profile as None and draws no Last purged row", async () => {
    await renderSection({
      serviceId: "web",
      plan: "starter",
      cacheProfile: null,
    });
    expect(field()).toHaveTextContent(/^None$/);
    expect(lastPurgedRow()).toBeNull();
    expect(screen.queryByRole("button", { name: "Purge cache" })).toBeNull();
  });

  it("opens Render's Enable edge caching? when a choice leaves None, and Cancel puts None back", async () => {
    const user = userEvent.setup();
    await renderSection(PAID_OFF);

    await user.click(editButton());
    await choose(user, "Common static files");

    const dialog = screen.getByRole("alertdialog");
    expect(
      within(dialog).getByRole("heading", { name: "Enable edge caching?" }),
    ).toBeInTheDocument();
    expect(dialog).toHaveTextContent(
      "Static assets will be cached at the edge based on your app's Cache-Control headers." +
        "The cache will be purged automatically on redeploy." +
        "Note on Logs and Metrics" +
        "Cached responses will not reach your application server. These requests:",
    );
    expect(
      within(dialog)
        .getAllByRole("listitem")
        .map((item) => item.textContent),
    ).toEqual([
      "Will not appear in service logs or request metrics",
      "Will only be logged if they are cache misses or explicitly bypass the cache (e.g., Cache-Control: no-store)",
      "May cause request volumes in logs or dashboards to appear lower",
    ]);

    await user.click(within(dialog).getByRole("button", { name: "Cancel" }));
    expect(screen.queryByRole("alertdialog")).toBeNull();
    expect(field()).toHaveTextContent(/^None$/);
    expect(screen.getByRole("button", { name: "Save changes" })).toBeDisabled();
    expect(mockSetCacheProfile).not.toHaveBeenCalled();
  });

  it("leaves the question open when Enter chose the option, for a second Enter to answer (w3-routine/333)", async () => {
    const user = userEvent.setup();
    await renderSection(PAID_OFF);
    const chooseWithEnter = async () => {
      await user.keyboard("{Enter}");
      await user.keyboard("{ArrowDown}");
      expect(
        screen.getByRole("option", { name: /^Common static files/ }),
      ).toHaveFocus();
      await user.keyboard("{Enter}");
      return screen.getByRole("alertdialog", { name: "Enable edge caching?" });
    };

    await user.click(editButton());
    let dialog = await chooseWithEnter();
    expect(
      within(dialog).getByRole("button", { name: "Cancel" }),
    ).toHaveFocus();
    await user.keyboard("{Enter}");
    expect(screen.queryByRole("alertdialog")).toBeNull();
    expect(field()).toHaveTextContent(/^None$/);

    expect(field()).toHaveFocus();
    dialog = await chooseWithEnter();
    await user.tab();
    expect(
      within(dialog).getByRole("button", { name: "Confirm" }),
    ).toHaveFocus();
    await user.keyboard("{Enter}");
    expect(screen.queryByRole("alertdialog")).toBeNull();
    expect(field()).toHaveTextContent(/^Common static files$/);
  });

  it("keeps the choice on Confirm, then saves it with Save changes", async () => {
    const user = userEvent.setup();
    await renderSection(PAID_OFF);

    await user.click(editButton());
    await choose(user, "All files");
    await user.click(screen.getByRole("button", { name: "Confirm" }));

    // Confirming saves nothing: Render's Save does.
    expect(mockSetCacheProfile).not.toHaveBeenCalled();
    expect(field()).toHaveTextContent(/^All files \(advanced\)$/);
    await user.click(screen.getByRole("button", { name: "Save changes" }));

    expect(mockSetCacheProfile).toHaveBeenCalledWith(
      "web",
      "origin-controlled-all",
    );
    // An enable is the newest event now, which reads "Never".
    expect(mockRefreshLastPurge).toHaveBeenCalledTimes(1);
  });

  it.each([
    ["Common static files", "All files", "origin-controlled-all"],
    ["Common static files", "None", "no-cache"],
  ])("opens no dialog moving from %s to %s", async (_, to, profile) => {
    const user = userEvent.setup();
    await renderSection(PAID_CACHING);

    await user.click(editButton());
    await choose(user, to);
    expect(screen.queryByRole("alertdialog")).toBeNull();
    await user.click(screen.getByRole("button", { name: "Save changes" }));
    expect(mockSetCacheProfile).toHaveBeenCalledWith("web", profile);
  });

  it("keeps the edit open and refreshes nothing when the save fails", async () => {
    mockSetCacheProfile.mockResolvedValueOnce(false);
    const user = userEvent.setup();
    await renderSection(PAID_CACHING);

    await user.click(editButton());
    await choose(user, "None");
    await user.click(screen.getByRole("button", { name: "Save changes" }));

    expect(mockSetCacheProfile).toHaveBeenCalledWith("web", "no-cache");
    expect(mockRefreshLastPurge).not.toHaveBeenCalled();
    expect(field()).toHaveTextContent(/^None$/);
    expect(screen.getByRole("button", { name: "Save changes" })).toBeEnabled();
  });

  it("reads Render's sentence under the field after a failed save, until the edit closes", async () => {
    mockSaveErrorKey = "services.edgeCachingSaveError";
    const user = userEvent.setup();
    await renderSection(PAID_CACHING);
    // The error belongs to the open edit, not to the saved value.
    expect(screen.queryByRole("alert")).toBeNull();

    await user.click(editButton());
    expect(screen.getByRole("alert")).toHaveTextContent(
      /^Couldn't save the cache profile\. Try again\.$/,
    );
    expect(field()).toBeInvalid();
    // After the row's help (w22/170).
    expect(field()).toHaveAccessibleDescription(
      expect.stringContaining("Couldn't save the cache profile. Try again."),
    );
    expect(mockClearSaveError).not.toHaveBeenCalled();
    await user.click(screen.getByRole("button", { name: "Cancel" }));
    expect(mockClearSaveError).toHaveBeenCalledTimes(1);
    expect(screen.queryByRole("alert")).toBeNull();
  });

  describe("Last purged", () => {
    it("reads Never with Render's tooltip beside Purge cache", async () => {
      const user = userEvent.setup();
      await renderSection(PAID_CACHING);

      const row = lastPurgedRow()!;
      expect(row).toHaveTextContent(/^Last purgedNeverPurge cache$/);
      expect(within(row).getByRole("button", { name: "Purge cache" })).toBe(
        purgeButton(),
      );
      const help =
        "Purging cache instantly invalidates cached files to display the latest content. Ideal after hotfixes or when content is stale.";
      await user.hover(within(row).getByRole("button", { name: help }));
      expect(await screen.findByRole("tooltip")).toHaveTextContent(help);
    });

    it("reads the time and the member after a member's purge", async () => {
      mockLastPurge = {
        timestamp: new Date(Date.now() - 2 * 60_000).toISOString(),
        by: { email: "alice@example.com", avatarURL: null },
      };
      await renderSection(PAID_CACHING);

      const row = lastPurgedRow()!;
      // The avatar (here the default monogram) sits between "by" and the email.
      expect(row).toHaveTextContent(/2 minutes ago by A\s?alice@example\.com/);
      expect(within(row).getByText("alice@example.com")).toHaveAttribute(
        "title",
        "alice@example.com",
      );
      expect(row.querySelector("time")).toHaveAttribute(
        "dateTime",
        mockLastPurge.timestamp,
      );
    });

    it("reads the time alone after a deploy's purge", async () => {
      mockLastPurge = {
        timestamp: new Date(Date.now() - 3 * 3_600_000).toISOString(),
        by: null,
      };
      await renderSection(PAID_CACHING);

      const value = lastPurgedRow()!.querySelector("time")!.parentElement!;
      expect(value).toHaveTextContent(/^3 hours ago$/);
    });

    it.each([
      ["caches", PAID_CACHING, true],
      ["caches nothing", PAID_OFF, false],
    ])(
      "asks for the events only while the service %s",
      async (_, props, asks) => {
        await renderSection(props);
        expect(mockLastPurgeAsks.at(-1)).toEqual(["web", asks]);
      },
    );

    it("holds the row's height with a placeholder while the events load", async () => {
      mockLastPurgeLoading = true;
      await renderSection(PAID_CACHING);
      const row = lastPurgedRow()!;
      expect(row).not.toHaveTextContent("Never");
      expect(
        within(row).getByTestId("last-purged-loading"),
      ).toBeInTheDocument();
    });

    it("follows the profile the service caches by, not an unsaved choice", async () => {
      const user = userEvent.setup();
      await renderSection(PAID_OFF);
      await user.click(editButton());
      await choose(user, "All files");
      await user.click(screen.getByRole("button", { name: "Confirm" }));
      expect(lastPurgedRow()).toBeNull();
    });
  });

  it("opens Render's Purge edge cache?, then purges and rereads Last purged", async () => {
    const user = userEvent.setup();
    await renderSection(PAID_CACHING);

    await user.click(purgeButton());
    expect(mockPurgeCache).not.toHaveBeenCalled();
    const dialog = screen.getByRole("alertdialog");
    expect(
      within(dialog).getByRole("heading", { name: "Purge edge cache?" }),
    ).toBeInTheDocument();
    expect(dialog).toHaveTextContent(
      "This action will remove all cached files from the edge so users receive the latest content. You can't undo this action.",
    );

    await user.click(
      within(dialog).getByRole("button", { name: "Confirm and purge" }),
    );
    expect(mockPurgeCache).toHaveBeenCalledWith("web");
    await vi.waitFor(() =>
      expect(mockRefreshLastPurge).toHaveBeenCalledTimes(1),
    );
  });

  it("purges nothing when the purge dialog is cancelled", async () => {
    const user = userEvent.setup();
    await renderSection(PAID_CACHING);
    await user.click(purgeButton());
    await user.click(screen.getByRole("button", { name: "Cancel" }));
    expect(mockPurgeCache).not.toHaveBeenCalled();
    expect(mockRefreshLastPurge).not.toHaveBeenCalled();
  });

  it("rereads nothing when the purge fails", async () => {
    mockPurgeCache.mockResolvedValueOnce(false);
    const user = userEvent.setup();
    await renderSection(PAID_CACHING);
    await user.click(purgeButton());
    await user.click(screen.getByRole("button", { name: "Confirm and purge" }));
    expect(mockPurgeCache).toHaveBeenCalledWith("web");
    await Promise.resolve();
    expect(mockRefreshLastPurge).not.toHaveBeenCalled();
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
    const body = document.querySelector('[data-paid-only="body"]');
    expect(body).toHaveAttribute("inert");
    expect(body).toHaveAttribute("aria-disabled", "true");
    expect(
      screen.getByRole("combobox", {
        name: "Cacheable File Types",
        hidden: true,
      }),
    ).toBeDisabled();
    expect(
      screen.queryByRole("button", {
        name: "Edit Cacheable File Types",
        hidden: true,
      }),
    ).toBeNull();
    expect(lastPurgedRow()).toBeNull();
  });

  it("draws no paid-only gate on a paid service", async () => {
    await renderSection(PAID_OFF);
    expect(screen.queryByRole("note")).toBeNull();
    expect(document.querySelector("[data-paid-only]")).toBeNull();
    expect(document.querySelector("[inert]")).toBeNull();
  });

  it("locks the field but keeps Purge cache on a caching service saved to Free", async () => {
    const user = userEvent.setup();
    await renderSection({
      serviceId: "web",
      plan: "free",
      runningPlan: "standard",
      cacheProfile: "origin-controlled",
      savedCacheProfile: "no-cache",
    });

    // The running profile shows, and the saved Free plan cannot change it.
    expect(field()).toHaveTextContent(/^Common static files$/);
    expect(
      screen.queryByRole("button", { name: "Edit Cacheable File Types" }),
    ).toBeNull();
    expect(
      screen.getByText(
        "Edge caching remains active until your next deploy applies the Free plan.",
      ),
    ).toBeInTheDocument();

    await user.click(purgeButton());
    await user.click(screen.getByRole("button", { name: "Confirm and purge" }));
    expect(mockPurgeCache).toHaveBeenCalledWith("web");
  });

  it("keeps the saved profile with its pending-deploy note while the service still runs Free", async () => {
    await renderSection({
      serviceId: "web",
      plan: "standard",
      runningPlan: "free",
      cacheProfile: "no-cache",
      savedCacheProfile: "origin-controlled",
    });

    expect(field()).toHaveTextContent(/^Common static files$/);
    expect(editButton()).toBeEnabled();
    expect(
      screen.getByText(
        "Takes effect after your next deploy activates the paid compute plan.",
      ),
    ).toBeInTheDocument();
    // Nothing caches yet, so there is nothing to purge.
    expect(lastPurgedRow()).toBeNull();
  });
});

describe("EdgeCachingSection role gating (w9/m619)", () => {
  afterEach(() => {
    vi.mocked(useCapabilities).mockReturnValue(mockCapabilities());
  });

  it("holds the field for a contributor but keeps the purge", async () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "CONTRIBUTOR", canCreate: false }),
    );
    const user = userEvent.setup();
    await renderSection(PAID_CACHING);

    expect(field()).toBeDisabled();
    expect(
      screen.queryByRole("button", { name: "Edit Cacheable File Types" }),
    ).toBeNull();
    expect(screen.getByText(CREATE_REASON)).toBeInTheDocument();

    await user.click(purgeButton());
    await user.click(screen.getByRole("button", { name: "Confirm and purge" }));
    expect(mockPurgeCache).toHaveBeenCalledWith("web");
  });

  it("leaves the field and the purge to a developer", async () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "DEVELOPER", canManage: false }),
    );
    await renderSection(PAID_CACHING);
    expect(editButton()).toBeEnabled();
    expect(purgeButton()).toBeEnabled();
    expect(screen.queryByText(CREATE_REASON)).toBeNull();
  });

  it("holds the purge, with its reason, for a viewer without can_operate", async () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "VIEWER", canOperate: false, canCreate: false }),
    );
    await renderSection(PAID_CACHING);
    expect(purgeButton()).toBeDisabled();
    expect(
      purgeButton().closest('[data-slot="tooltip-trigger"]'),
    ).not.toBeNull();
  });
});

describe("EdgeCachingCardSkeleton parity", () => {
  const caching: SettingsSkeletonService = {
    type: "web_service",
    plan: "starter",
    runningPlan: "starter",
    cacheProfile: "origin-controlled",
    savedCacheProfile: "origin-controlled",
  };

  it("reserves the field and, while the service caches, the Last purged row", () => {
    const { container } = render(
      <SettingsSectionSkeleton section="edge-caching" service={caching} />,
    );
    expect(container.textContent).toContain(
      "Serve static content at the edge to improve performance and reduce service load.",
    );
    expect(container.textContent).toContain("Cacheable File Types");
    expect(container.textContent).toContain(
      "You can fine-tune this behavior with Cache-Control headers.",
    );
    expect(container.textContent).toContain("Common static files");
    const row = container.querySelector(
      '[data-skeleton-row="edge-cache-last-purged"]',
    );
    expect(row).toHaveTextContent("Last purgedPurge cache");
    expect(
      container.querySelector('[data-skeleton-item="paid-only-footer"]'),
    ).toBeNull();
  });

  it("reserves no Last purged row while caching is off", () => {
    const { container } = render(
      <SettingsSectionSkeleton
        section="edge-caching"
        service={{
          ...caching,
          cacheProfile: "no-cache",
          savedCacheProfile: "no-cache",
        }}
      />,
    );
    expect(container.textContent).toContain("None");
    expect(
      container.querySelector('[data-skeleton-row="edge-cache-last-purged"]'),
    ).toBeNull();
  });

  it("reserves the paid-only footer on a Free service", () => {
    const { container } = render(
      <SettingsSectionSkeleton
        section="edge-caching"
        service={{
          ...caching,
          plan: "free",
          runningPlan: "free",
          cacheProfile: "no-cache",
          savedCacheProfile: "no-cache",
        }}
      />,
    );
    expect(
      container.querySelector('[data-skeleton-item="paid-only-footer"]'),
    ).toHaveTextContent(
      "PaidEdge Caching is only available for paid instances.Upgrade",
    );
  });

  it.each([
    [
      "the pending-stop note for paid-running + saved-Free",
      { plan: "free", runningPlan: "standard", savedCacheProfile: "no-cache" },
      "Edge caching remains active until your next deploy applies the Free plan.",
    ],
    [
      "the pending-activate note for Free-running + saved-paid",
      {
        plan: "standard",
        runningPlan: "free",
        cacheProfile: "no-cache",
        savedCacheProfile: "origin-controlled",
      },
      "Takes effect after your next deploy activates the paid compute plan.",
    ],
  ])("reserves %s", (_, overrides, note) => {
    const { container } = render(
      <SettingsSectionSkeleton
        section="edge-caching"
        service={{ ...caching, ...overrides, undeployedChanges: true }}
      />,
    );
    expect(container.textContent).toContain(note);
  });
});
