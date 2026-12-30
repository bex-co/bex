import { act, render, screen, waitFor, within } from "@testing-library/react";
import { CombinedGraphQLErrors } from "@apollo/client/errors";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { useAdminOnlyActions } from "@/features/capabilities/hooks/use-admin-only-actions";
import { ADMIN_ONLY_REASON, ROLE_REASON } from "@/test/mocks/admin-only";
import {
  billingCapabilities,
  viewerCapabilities,
} from "@/test/mocks/capabilities";
import { UnsavedChangesProvider } from "@/common/providers/unsaved-changes-provider";
import { leaveDisabled, press } from "@/test/press";

vi.mock("@tanstack/react-router", async (importOriginal) => {
  const actual =
    await importOriginal<typeof import("@tanstack/react-router")>();
  const { PlainLink } = await import("@/test/mocks/router-link");
  return { ...actual, Link: PlainLink };
});

const RESTORING_REASON =
  "A snapshot is already being restored to this disk. Wait for that restore to finish.";

const mockUseDisk = vi.fn();
const mockUseDiskSnapshots = vi.fn();
const mockUseDiskSnapshotWarning = vi.fn();
const mockRestoreStatus = vi.fn();
const mockRefetchHealth = vi.fn();
const mockAddDisk = vi.fn();
const mockGrowDisk = vi.fn();
const mockBusy = vi.fn();
const mockDeleteDisk = vi.fn();
const mockRestoreSnapshot = vi.fn();

vi.mock("@/features/services/hooks/use-disks", () => ({
  useDisk: (...args: unknown[]) => mockUseDisk(...args),
  useDiskSnapshots: (...args: unknown[]) => mockUseDiskSnapshots(...args),
  useDiskSnapshotWarning: (...args: unknown[]) =>
    mockUseDiskSnapshotWarning(...args),
  useDiskSnapshotHealth: (...args: unknown[]) => {
    const restore = mockRestoreStatus(...args);
    return {
      warning: mockUseDiskSnapshotWarning(...args),
      restore,
      restoring: ["pending", "running"].includes(restore?.state),
      refetch: mockRefetchHealth,
    };
  },
  useDiskMutations: () => ({
    addDisk: mockAddDisk,
    growDisk: mockGrowDisk,
    deleteDisk: mockDeleteDisk,
    restoreSnapshot: mockRestoreSnapshot,
    addError: null,
    clearAddError: vi.fn(),
    busy: mockBusy(),
  }),
}));

// The usage chart is DiskRecentMetrics — its own suite covers zoom and empty
// states. Here useDatastoreMetrics is stubbed so these tests stay about the
// Disk tab's controls and need no Apollo provider.
const mockUseDatastoreMetrics = vi.fn();
vi.mock("@/features/metrics/hooks/use-datastore-metrics", () => ({
  useDatastoreMetrics: (...args: unknown[]) => mockUseDatastoreMetrics(...args),
}));

import { DiskSection } from "@/features/services/components/disk-section";
import { formatDateTime } from "@/common/lib/format";
import type { ReactNode } from "react";
import {
  Outlet,
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";

/** The dialog's buttons are router links, so the Free tab renders in one. */
function renderInRouter(ui: ReactNode) {
  const router = createRouter({
    routeTree: createRootRoute({ component: () => ui }),
    history: createMemoryHistory({ initialEntries: ["/services/srv-1/disk"] }),
    context: { client: {} as never, session: null },
  });
  return render(<RouterProvider router={router} />);
}

/** Mounts DiskSection under the real UnsavedChangesProvider + TanStack Router. */
function renderWithUnsavedGuard() {
  const root = createRootRoute({
    component: () => (
      <UnsavedChangesProvider>
        <Outlet />
      </UnsavedChangesProvider>
    ),
  });
  const diskRoute = createRoute({
    getParentRoute: () => root,
    path: "/services/$serviceId/disk",
    component: () => (
      <DiskSection serviceId="srv-1" plan="starter" serviceType="web_service" />
    ),
  });
  const eventsRoute = createRoute({
    getParentRoute: () => root,
    path: "/services/$serviceId/events",
    component: () => <h1>Events</h1>,
  });
  const router = createRouter({
    routeTree: root.addChildren([diskRoute, eventsRoute]),
    history: createMemoryHistory({ initialEntries: ["/services/srv-1/disk"] }),
    context: { client: {} as never, session: null },
  });
  const result = render(<RouterProvider router={router} />);
  return { router, ...result };
}

const button = (name: string) => screen.getByRole("button", { name });

const noDisk = {
  disk: null,
  loading: false,
  error: undefined,
  refetch: vi.fn(),
};
const attached = {
  disk: {
    id: "dsk-1",
    name: "data",
    mountPath: "/var/data",
    sizeGB: 10,
    serviceId: "srv-1",
  },
  loading: false,
  error: undefined,
  refetch: vi.fn(),
};
const noSnapshots = {
  snapshots: [],
  loading: false,
  error: undefined,
  refetch: vi.fn(),
};

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(useAdminOnlyActions).mockReturnValue(() => undefined);
  mockUseDisk.mockReturnValue(noDisk);
  mockUseDiskSnapshots.mockReturnValue(noSnapshots);
  mockUseDiskSnapshotWarning.mockReturnValue(null);
  mockRestoreStatus.mockReturnValue(null);
  mockRefetchHealth.mockResolvedValue(undefined);
  mockAddDisk.mockResolvedValue(true);
  mockBusy.mockReturnValue(false);
  mockRestoreSnapshot.mockResolvedValue(true);
  mockUseDatastoreMetrics.mockReturnValue({
    series: [],
    loading: false,
    unavailable: false,
    storeUnavailable: false,
    error: undefined,
    degradedSources: [],
  });
});

describe("DiskSection", () => {
  it("quotes bex's own rate, not Render's", () => {
    render(
      <DiskSection
        serviceId="srv-1"
        plan="starter"
        serviceType="web_service"
      />,
    );
    // The 30%-off rate is the deliberate divergence from the captured Render
    // page; showing $0.25 would be quoting a competitor's price.
    expect(screen.getByText(/\$0\.175\/GB per month/)).toBeInTheDocument();
    expect(screen.queryByText(/\$0\.25/)).not.toBeInTheDocument();
  });

  // w1/m693: Render's Disk tab on Free is its upgrade dialog alone, before
  // any disk is read (service-upgrade-dialog.test.tsx covers the dialog).
  it("opens the upgrade dialog on a free service, with no disk card and no disk read", async () => {
    renderInRouter(
      <DiskSection serviceId="srv-1" plan="free" serviceType="web_service" />,
    );
    expect(
      await screen.findByRole("dialog", { name: "Enable Disk Access" }),
    ).toBeInTheDocument();
    expect(
      screen.getByText(/Disks are not supported for free compute plans\./),
    ).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /add disk/i })).toBeNull();
    expect(mockUseDisk).toHaveBeenCalledWith("srv-1", { skip: true });
  });

  it("keeps a paid service's disk card, and reads its disk", () => {
    render(
      <DiskSection
        serviceId="srv-1"
        plan="starter"
        serviceType="web_service"
      />,
    );
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(screen.getByRole("button", { name: /add disk/i })).toBeEnabled();
    expect(mockUseDisk).toHaveBeenCalledWith("srv-1", { skip: false });
  });

  it("shows Render's five warnings before the form", async () => {
    const user = userEvent.setup();
    render(
      <DiskSection
        serviceId="srv-1"
        plan="starter"
        serviceType="web_service"
      />,
    );
    await user.click(screen.getByRole("button", { name: /add disk/i }));

    for (const warning of [
      /disables zero-downtime deploys/i,
      /can't scale to multiple instances/i,
      /maximum of one disk per service/i,
      /only files under your disk's mount path/i,
      /other services can't access/i,
    ]) {
      expect(screen.getByText(warning)).toBeInTheDocument();
    }
  });

  it("defaults to 10GB and offers Render's 1/5/10/50/100 GB chips", async () => {
    const user = userEvent.setup();
    render(
      <DiskSection
        serviceId="srv-1"
        plan="starter"
        serviceType="web_service"
      />,
    );
    await user.click(screen.getByRole("button", { name: /add disk/i }));

    // Render's own chips, 1 GB included: bex absorbs Hetzner's 10 GB volume
    // minimum and reports and bills the chosen size (.pm/w8/215.md).
    for (const size of [1, 5, 10, 50, 100]) {
      expect(
        screen.getByRole("button", { name: `${size} GB` }),
      ).toBeInTheDocument();
    }
    const size = screen.getByLabelText(/^size$/i);
    expect(size).toHaveValue(10);
    // The free-text box takes Render's 1 GB minimum too.
    expect(size).toHaveAttribute("min", "1");
  });

  it("adds a 1 GB disk", async () => {
    const user = userEvent.setup();
    render(
      <DiskSection
        serviceId="srv-1"
        plan="starter"
        serviceType="web_service"
      />,
    );
    await user.click(screen.getByRole("button", { name: /add disk/i }));
    await user.type(screen.getByLabelText(/mount path/i), "/var/data");
    await user.click(screen.getByRole("button", { name: "1 GB" }));
    expect(screen.getByLabelText(/^size$/i)).toHaveValue(1);
    await user.click(
      screen.getAllByRole("button", { name: /add disk/i }).at(-1)!,
    );

    await waitFor(() =>
      expect(mockAddDisk).toHaveBeenCalledWith({
        mountPath: "/var/data",
        sizeGB: 1,
      }),
    );
  });

  // These are the mistakes a mount path invites; catching them here means the
  // user reads guidance instead of a server rejection.
  it.each([
    ["data", /must be absolute/i],
    ["/", /cannot be the root directory/i],
    ["/etc/secrets", /reserved by the platform/i],
  ])("refuses %s before submitting", async (path, message) => {
    const user = userEvent.setup();
    render(
      <DiskSection
        serviceId="srv-1"
        plan="starter"
        serviceType="web_service"
      />,
    );
    await user.click(screen.getByRole("button", { name: /add disk/i }));
    await user.type(screen.getByLabelText(/mount path/i), path);
    await user.click(
      screen.getAllByRole("button", { name: /add disk/i }).at(-1)!,
    );

    expect(await screen.findByRole("alert")).toHaveTextContent(message);
    expect(mockAddDisk).not.toHaveBeenCalled();
  });

  it("submits a valid disk", async () => {
    const user = userEvent.setup();
    render(
      <DiskSection
        serviceId="srv-1"
        plan="starter"
        serviceType="web_service"
      />,
    );
    await user.click(screen.getByRole("button", { name: /add disk/i }));
    await user.type(screen.getByLabelText(/mount path/i), "/var/data");
    await user.click(screen.getByRole("button", { name: "50 GB" }));
    await user.click(
      screen.getAllByRole("button", { name: /add disk/i }).at(-1)!,
    );

    await waitFor(() =>
      expect(mockAddDisk).toHaveBeenCalledWith({
        mountPath: "/var/data",
        sizeGB: 50,
      }),
    );
  });

  // w4/732: Render's Disk page stops the size at 1000 GB and sends larger
  // sizes to support, and bex-api refuses them too.
  it("stops a new disk at 1 TB and sends a larger size to support", async () => {
    const user = userEvent.setup();
    render(
      <DiskSection
        serviceId="srv-1"
        plan="starter"
        serviceType="web_service"
      />,
    );
    await user.click(screen.getByRole("button", { name: /add disk/i }));
    await user.type(screen.getByLabelText(/mount path/i), "/var/data");
    const size = screen.getByLabelText(/^size$/i);
    expect(size).toHaveAttribute("max", "1000");

    await user.clear(size);
    await user.type(size, "1001");
    expect(screen.getByRole("alert")).toHaveTextContent(
      "For sizes larger than 1 TB, please contact support.",
    );
    expect(
      within(screen.getByRole("alert")).getByRole("link", {
        name: "contact support",
      }),
    ).toHaveAttribute("href", "mailto:support@bex.co");
    expect(size).toHaveAttribute("aria-invalid", "true");
    await user.click(
      screen.getAllByRole("button", { name: /add disk/i }).at(-1)!,
    );
    expect(mockAddDisk).not.toHaveBeenCalled();
    expect(size).toHaveFocus();

    await user.clear(size);
    await user.type(size, "1000");
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    await user.click(
      screen.getAllByRole("button", { name: /add disk/i }).at(-1)!,
    );
    await waitFor(() =>
      expect(mockAddDisk).toHaveBeenCalledWith({
        mountPath: "/var/data",
        sizeGB: 1000,
      }),
    );
  });

  // w3-routine/340: Enter in either field is a press of Add Disk.
  describe("Enter on the Add Disk form", () => {
    const mountPath = () => screen.getByLabelText("Mount path");
    const size = () => screen.getByLabelText("Size");

    async function openForm(path: string, sizeText: string) {
      const user = userEvent.setup();
      const section = () => (
        <DiskSection
          serviceId="srv-1"
          plan="starter"
          serviceType="web_service"
        />
      );
      const { rerender } = render(section());
      await user.click(button("Add Disk"));
      await user.type(mountPath(), path);
      await user.clear(size());
      await user.type(size(), sizeText);
      return { user, rerender: () => rerender(section()) };
    }

    it.each([
      ["Size", size],
      ["Mount path", mountPath],
    ])("adds the disk once from %s", async (_, field) => {
      const { user } = await openForm("/var/data", "20");

      await user.type(field(), "{Enter}");
      expect(mockAddDisk).toHaveBeenCalledExactlyOnceWith({
        mountPath: "/var/data",
        sizeGB: 20,
      });
    });

    it.each(["1.5", "0", "1001"])("sends no size of %s", async (text) => {
      const { user } = await openForm("/var/data", text);

      await user.type(size(), "{Enter}");
      expect(size()).toBeInvalid();
      expect(size()).toHaveAccessibleDescription();
      expect(size()).toHaveFocus();
      expect(mockAddDisk).not.toHaveBeenCalled();
    });

    it("marks a wrong path from Size", async () => {
      const { user } = await openForm("/etc", "20");

      await user.type(size(), "{Enter}");
      expect(mountPath()).toBeInvalid();
      expect(mountPath()).toHaveAccessibleDescription(/reserved/i);
      expect(mockAddDisk).not.toHaveBeenCalled();
    });

    it("only sets the size from a preset, and only closes from Cancel", async () => {
      const { user } = await openForm("/var/data", "20");
      // A browser's Enter presses the form's first submit button, which
      // user-event does not look for.
      const submits = screen
        .getAllByRole<HTMLButtonElement>("button")
        .filter((b) => b.form && b.type === "submit");
      expect(submits).toEqual([button("Add Disk")]);

      await press(user, button("50 GB"));
      expect(size()).toHaveValue(50);
      await press(user, button("Cancel"));
      expect(screen.queryByLabelText("Size")).toBeNull();
      expect(mockAddDisk).not.toHaveBeenCalled();
    });

    it.each([
      ["a save is on its way", () => mockBusy.mockReturnValue(true)],
      [
        "the role may not add one",
        () =>
          vi
            .mocked(useAdminOnlyActions)
            .mockReturnValue(() => ADMIN_ONLY_REASON),
      ],
    ])("adds nothing while %s", async (_, turnOff) => {
      const { user, rerender } = await openForm("/var/data", "20");
      turnOff();
      rerender();
      expect(button("Add Disk")).toBeDisabled();

      await user.type(size(), "{Enter}");
      await user.type(mountPath(), "{Enter}");
      expect(mockAddDisk).not.toHaveBeenCalled();
    });
  });

  it("stops a grow at 1 TB and sends a larger size to support", async () => {
    const user = userEvent.setup();
    mockUseDisk.mockReturnValue(attached);
    render(
      <DiskSection
        serviceId="srv-1"
        plan="starter"
        serviceType="web_service"
      />,
    );
    await user.click(screen.getByRole("button", { name: /edit/i }));
    const size = screen.getByLabelText(/^size$/i);
    expect(size).toHaveAttribute("max", "1000");

    await user.clear(size);
    await user.type(size, "1001");
    expect(screen.getByRole("alert")).toHaveTextContent(
      "For sizes larger than 1 TB, please contact support.",
    );
    expect(
      within(screen.getByRole("alert")).getByRole("link", {
        name: "contact support",
      }),
    ).toHaveAttribute("href", "mailto:support@bex.co");
    expect(
      screen.getByRole("button", { name: /increase size/i }),
    ).toBeDisabled();

    await user.clear(size);
    await user.type(size, "1000");
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: /increase size/i }));
    expect(mockGrowDisk).toHaveBeenCalledWith("dsk-1", 1000);
  });

  // Render's edit form checks the size as you type and names what is wrong
  // under the field (w3-routine/325).
  describe("the size typed", () => {
    async function editSize(text: string) {
      const user = userEvent.setup();
      mockUseDisk.mockReturnValue(attached);
      mockGrowDisk.mockResolvedValue(true);
      const section = () => (
        <DiskSection
          serviceId="srv-1"
          plan="starter"
          serviceType="web_service"
        />
      );
      const { rerender } = render(section());
      await user.click(screen.getByRole("button", { name: /edit/i }));
      const size = screen.getByLabelText(/^size$/i);
      await user.clear(size);
      if (text) await user.type(size, text);
      return { user, size, rerender: () => rerender(section()) };
    }

    it.each([
      ["1.5", "Must be an integer."],
      ["", "Must be an integer."],
      ["0", "Size must be at least 10 GB."],
      ["2", "Size must be at least 10 GB."],
      ["1001", "For sizes larger than 1 TB, please contact support."],
    ])("refuses %j with its reason, by Enter too", async (text, reason) => {
      const { user, size } = await editSize(text);

      expect(size).toHaveValue(text === "" ? null : Number(text));
      expect(size).toBeInvalid();
      expect(size).toHaveAccessibleDescription(reason);
      expect(screen.getByRole("alert")).toHaveTextContent(reason);
      expect(
        screen.getByRole("button", { name: /increase size/i }),
      ).toBeDisabled();

      await user.type(size, "{Enter}");
      expect(mockGrowDisk).not.toHaveBeenCalled();
      expect(size).toBeEnabled();
    });

    it("says nothing about the current size, and sends nothing", async () => {
      const { user, size } = await editSize("10");

      expect(size).toBeValid();
      expect(size).not.toHaveAccessibleDescription();
      expect(screen.queryByRole("alert")).not.toBeInTheDocument();
      expect(
        screen.getByRole("button", { name: /increase size/i }),
      ).toBeDisabled();

      await user.type(size, "{Enter}");
      expect(mockGrowDisk).not.toHaveBeenCalled();
    });

    it.each([
      ["the button", false],
      ["Enter", true],
    ])("grows the disk once from %s", async (_, byEnter) => {
      const { user, size } = await editSize("11");
      expect(size).toBeValid();
      expect(screen.queryByRole("alert")).not.toBeInTheDocument();

      if (byEnter) await user.type(size, "{Enter}");
      else
        await user.click(
          screen.getByRole("button", { name: /increase size/i }),
        );

      expect(mockGrowDisk).toHaveBeenCalledExactlyOnceWith("dsk-1", 11);
      await waitFor(() => expect(size).toBeDisabled());
    });

    it("sends no second write while the first is on its way", async () => {
      const { user, size, rerender } = await editSize("11");
      mockBusy.mockReturnValue(true);
      rerender();

      await user.keyboard("2{Enter}");
      expect(mockGrowDisk).not.toHaveBeenCalled();
      // The keyboard stays in the field, which keeps the size being saved.
      expect(size).toHaveFocus();
      expect(size).toHaveValue(11);
    });
  });

  // A disk support raised past 1 TB cannot be grown from the page, as on
  // Render, and the page says where to go instead.
  it("sends a disk already past 1 TB to support instead of offering a grow", async () => {
    const user = userEvent.setup();
    mockUseDisk.mockReturnValue({
      ...attached,
      disk: { ...attached.disk, sizeGB: 1500 },
    });
    render(
      <DiskSection
        serviceId="srv-1"
        plan="starter"
        serviceType="web_service"
      />,
    );
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: /edit/i }));
    expect(screen.getByRole("alert")).toHaveTextContent(
      "For sizes larger than 1 TB, please contact support.",
    );
    expect(
      within(screen.getByRole("alert")).getByRole("link", {
        name: "contact support",
      }),
    ).toHaveAttribute("href", "mailto:support@bex.co");
    expect(
      screen.getByRole("button", { name: /increase size/i }),
    ).toBeDisabled();
  });

  // Render keeps the size field inert until you press Edit, so a page opened to
  // read cannot be nudged into an irreversible grow (live capture 2026-08-24:
  // its size input ships `disabled`, with an Edit button beside it).
  it("keeps the size field locked until Edit is pressed", async () => {
    const user = userEvent.setup();
    mockUseDisk.mockReturnValue(attached);
    render(
      <DiskSection
        serviceId="srv-1"
        plan="starter"
        serviceType="web_service"
      />,
    );

    const size = screen.getByLabelText(/^size$/i);
    expect(size).toBeDisabled();
    expect(
      screen.queryByRole("button", { name: /increase size/i }),
    ).not.toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: /edit/i }));
    expect(size).toBeEnabled();
  });

  it("cannot express a shrink on an attached disk", async () => {
    const user = userEvent.setup();
    mockUseDisk.mockReturnValue(attached);
    render(
      <DiskSection
        serviceId="srv-1"
        plan="starter"
        serviceType="web_service"
      />,
    );

    await user.click(screen.getByRole("button", { name: /edit/i }));

    // The control's floor is the current size: shrinking is refused by the API,
    // the store and the CRD, so the UI must not even offer it.
    const size = screen.getByLabelText(/^size$/i);
    expect(size).toHaveAttribute("min", "10");
    // Still at the current size, so there is nothing to apply yet.
    expect(
      screen.getByRole("button", { name: /increase size/i }),
    ).toBeDisabled();
  });

  // The mount path is baked into the running pod's volume mount — changing it
  // is a detach and re-attach, not an edit — so it is never writable here.
  it("shows the mount path as a read-only field", () => {
    mockUseDisk.mockReturnValue(attached);
    render(
      <DiskSection
        serviceId="srv-1"
        plan="starter"
        serviceType="web_service"
      />,
    );

    const mountPath = screen.getByDisplayValue("/var/data");
    expect(mountPath).toHaveAttribute("readonly");
  });

  // Render's order: Recent Metrics, Disk Configuration, Snapshots, Delete Disk.
  // Delete trails in its own card rather than sitting a mis-click from the size
  // field.
  it("orders the cards the way Render orders them", () => {
    mockUseDisk.mockReturnValue(attached);
    const { container } = render(
      <DiskSection
        serviceId="srv-1"
        plan="starter"
        serviceType="web_service"
      />,
    );

    const titles = [
      ...container.querySelectorAll('[data-slot="card-title"]'),
    ].map((el) => el.textContent?.trim());
    expect(titles).toEqual([
      "Recent Metrics",
      "Disk Configuration",
      "Snapshots",
      "Delete disk",
    ]);
  });

  it("warns that deleting destroys the data", async () => {
    const user = userEvent.setup();
    mockUseDisk.mockReturnValue(attached);
    render(
      <DiskSection
        serviceId="srv-1"
        plan="starter"
        serviceType="web_service"
      />,
    );
    await user.click(screen.getByRole("button", { name: /delete disk/i }));

    expect(
      await screen.findByText(/all data on the disk will be lost/i),
    ).toBeInTheDocument();
    expect(mockDeleteDisk).not.toHaveBeenCalled();

    // Same typed-phrase gate as restore: deleting a disk destroys a volume the
    // tenant is paying for and cannot get back.
    const confirm = screen
      .getAllByRole("button", { name: /delete disk/i })
      .at(-1)!;
    expect(confirm).toBeDisabled();
    await user.type(
      screen.getByLabelText(/type/i),
      "sudo delete disk /var/data",
    );
    await waitFor(() => expect(confirm).toBeEnabled());
    await user.click(confirm);
    await waitFor(() => expect(mockDeleteDisk).toHaveBeenCalledWith("dsk-1"));
  });

  it("carries Render's database-recovery warning, bold data-loss clause, and 24-hour cadence banner on the snapshots card", () => {
    mockUseDisk.mockReturnValue(attached);
    render(
      <DiskSection
        serviceId="srv-1"
        plan="starter"
        serviceType="web_service"
      />,
    );
    expect(
      screen.getByText(/don't restore a disk to recover a database/i),
    ).toBeInTheDocument();

    // Render's 24-hour cadence info banner (docs/render-artifacts/disks.md:30, w35/m827).
    const note = screen.getByRole("note");
    expect(note).toHaveTextContent("Disk snapshots are taken every 24 hours.");

    // Render's bold post-snapshot data-loss warning inside the Snapshots card description.
    const lossWarning = screen.getByText(
      "All changes to your disk that occurred after the selected snapshot will be lost!",
    );
    expect(lossWarning.tagName).toBe("STRONG");
  });

  // w4/447: while snapshots load, the card holds the empty state's own box
  // (same copy, invisible) so Delete disk does not move on arrival.
  it("holds the snapshots empty state's box while loading", () => {
    mockUseDisk.mockReturnValue(attached);
    mockUseDiskSnapshots.mockReturnValue({ ...noSnapshots, loading: true });
    const { container, unmount } = render(
      <DiskSection
        serviceId="srv-1"
        plan="starter"
        serviceType="web_service"
      />,
    );
    const slot = container.querySelector("[data-snapshots-loading]")!;
    const reserved = slot.querySelector(".invisible")!.textContent;
    unmount();

    mockUseDiskSnapshots.mockReturnValue(noSnapshots);
    const ready = render(
      <DiskSection
        serviceId="srv-1"
        plan="starter"
        serviceType="web_service"
      />,
    );
    expect(
      ready.container.querySelector("[data-snapshots-loading]"),
    ).toBeNull();
    const empty = screen.getByText(/no snapshots/i).parentElement!;
    expect(reserved).toBe(empty.textContent);
  });

  it("confirms before restoring, and says what is lost", async () => {
    const user = userEvent.setup();
    mockUseDisk.mockReturnValue(attached);
    mockUseDiskSnapshots.mockReturnValue({
      ...noSnapshots,
      snapshots: [
        {
          createdAt: "2026-08-23T02:00:00Z",
          snapshotKey: "key-1",
          instanceId: "srv-1",
        },
      ],
    });
    render(
      <DiskSection
        serviceId="srv-1"
        plan="starter"
        serviceType="web_service"
      />,
    );

    await user.click(screen.getByRole("button", { name: /^restore$/i }));
    const lossClause = await screen.findByText(
      /everything written after the snapshot is lost/i,
    );
    expect(lossClause).toBeInTheDocument();
    expect(lossClause.tagName).toBe("STRONG");
    expect(mockRestoreSnapshot).not.toHaveBeenCalled();

    // ADR082 D6: a restore is irreversible and, unlike a delete, leaves no
    // vanished resource behind to signal that it happened — so it is gated on
    // the typed phrase, not just an "are you sure".
    const confirm = screen.getByRole("button", { name: /restore disk/i });
    expect(confirm).toBeDisabled();

    await user.type(
      screen.getByLabelText(/type/i),
      "sudo restore disk /var/data",
    );
    await waitFor(() => expect(confirm).toBeEnabled());
    await user.click(confirm);
    await waitFor(() =>
      expect(mockRestoreSnapshot).toHaveBeenCalledWith("dsk-1", "key-1"),
    );
  });

  // A near-miss must not run: the phrase is compared exactly.
  it("refuses a restore when the typed phrase is not exact", async () => {
    const user = userEvent.setup();
    mockUseDisk.mockReturnValue(attached);
    mockUseDiskSnapshots.mockReturnValue({
      ...noSnapshots,
      snapshots: [
        {
          createdAt: "2026-08-23T02:00:00Z",
          snapshotKey: "key-1",
          instanceId: "srv-1",
        },
      ],
    });
    render(
      <DiskSection
        serviceId="srv-1"
        plan="starter"
        serviceType="web_service"
      />,
    );

    await user.click(screen.getByRole("button", { name: /^restore$/i }));
    await user.type(
      screen.getByLabelText(/type/i),
      "sudo restore disk /var/dat",
    );

    expect(
      screen.getByRole("button", { name: /restore disk/i }),
    ).toBeDisabled();
    expect(mockRestoreSnapshot).not.toHaveBeenCalled();
  });

  // The chart must ask for THIS service's disk, not a datastore's. Getting the
  // kind wrong would still render — it would just quietly graph nothing.
  it("graphs the attached disk's usage under Recent Metrics (48h) with Render's note, Disk Usage alone, Size label, and no range picker", () => {
    mockUseDisk.mockReturnValue(attached);
    mockUseDatastoreMetrics.mockImplementation((_kind, _resource, metric) =>
      metric === "disk_capacity"
        ? {
            series: [
              {
                unit: "bytes",
                labels: {},
                points: [
                  {
                    timestamp: "2026-08-23T02:00:00Z",
                    value: 10 * 1024 * 1024 * 1024,
                  },
                ],
              },
            ],
            loading: false,
            unavailable: false,
            storeUnavailable: false,
            error: undefined,
            degradedSources: [],
          }
        : {
            series: [],
            loading: false,
            unavailable: false,
            storeUnavailable: false,
            error: undefined,
            degradedSources: [],
          },
    );
    render(
      <DiskSection
        serviceId="srv-1"
        plan="starter"
        serviceType="web_service"
      />,
    );

    expect(screen.getByText("Recent Metrics")).toBeInTheDocument();
    expect(
      screen.getByText(/Showing metrics for the past 48 hours\./),
    ).toBeInTheDocument();
    const viewAll = screen.getByRole("link", { name: /view all metrics/i });
    expect(viewAll).toHaveAttribute("href", "/services/srv-1/metrics");
    expect(screen.getByText("Disk Usage")).toBeInTheDocument();
    expect(
      screen.queryByRole("combobox", { name: "Time range" }),
    ).not.toBeInTheDocument();
    expect(screen.queryByText("Disk Activity")).not.toBeInTheDocument();
    expect(screen.queryByText("Disk Operations")).not.toBeInTheDocument();

    // Render's Size label ("Size 10 GB") shown once, never duplicated beside a
    // metrics-derived "Capacity 10 GB".
    expect(screen.getByText("Disk Usage").parentElement).toHaveTextContent(
      "Size 10 GB",
    );
    expect(screen.queryByText(/^Capacity /)).not.toBeInTheDocument();

    const diskCall = mockUseDatastoreMetrics.mock.calls.find(
      (c) => c[0] === "service" && c[1] === "srv-1" && c[2] === "disk",
    );
    expect(diskCall).toBeDefined();
    const opts = diskCall![3] as { startTime: string; endTime: string };
    expect(Date.parse(opts.endTime) - Date.parse(opts.startTime)).toBe(
      48 * 60 * 60 * 1000,
    );

    const kinds = mockUseDatastoreMetrics.mock.calls.map((c) => [
      c[0],
      c[1],
      c[2],
    ]);
    expect(kinds).toEqual([
      ["service", "srv-1", "disk"],
      ["service", "srv-1", "disk_capacity"],
    ]);
  });

  // Observability is not billing: the chart appears only once a disk exists,
  // and never stands in for the provisioned size the invoice uses.
  // w9/m621: disk usage is a service metric, which Render's Billing role does
  // not view; the disk itself stays readable. A Viewer sees the chart.
  describe("usage per role (w9/m621)", () => {
    const titles = (container: HTMLElement) =>
      [...container.querySelectorAll('[data-slot="card-title"]')].map((el) =>
        el.textContent?.trim(),
      );

    it("leaves the usage card out for a Billing member, with no metric read", () => {
      vi.mocked(useCapabilities).mockReturnValue(billingCapabilities());
      mockUseDisk.mockReturnValue(attached);
      const { container } = render(
        <DiskSection
          serviceId="srv-1"
          plan="starter"
          serviceType="web_service"
        />,
      );

      expect(titles(container)).toEqual(["Disk Configuration", "Snapshots"]);
      expect(mockUseDatastoreMetrics).not.toHaveBeenCalled();
    });

    it("graphs the usage for a Viewer", () => {
      vi.mocked(useCapabilities).mockReturnValue(viewerCapabilities());
      mockUseDisk.mockReturnValue(attached);
      const { container } = render(
        <DiskSection
          serviceId="srv-1"
          plan="starter"
          serviceType="web_service"
        />,
      );

      expect(titles(container)).toEqual([
        "Recent Metrics",
        "Disk Configuration",
        "Snapshots",
      ]);
      expect(mockUseDatastoreMetrics).toHaveBeenCalled();
    });
  });

  it("shows no usage chart before a disk is attached", () => {
    render(
      <DiskSection
        serviceId="srv-1"
        plan="starter"
        serviceType="web_service"
      />,
    );

    expect(screen.queryByText("Recent Metrics")).not.toBeInTheDocument();
    expect(mockUseDatastoreMetrics).not.toHaveBeenCalled();
  });

  // The API refuses a disk on a cron job outright, so the tab must not offer
  // one — before w1/m86 a paid cron showed an enabled Add Disk that always
  // 400'd.
  it("explains why a cron job cannot have a disk, instead of offering one", () => {
    render(
      <DiskSection serviceId="srv-1" plan="starter" serviceType="cron_job" />,
    );

    expect(
      screen.getByText(/need a long-running instance to mount on/i),
    ).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /add disk/i })).toBeDisabled();
  });

  // Wrong type is reported ahead of the plan, because upgrading cannot fix it.
  it("reports the type problem before the plan problem", () => {
    render(
      <DiskSection serviceId="srv-1" plan="free" serviceType="cron_job" />,
    );

    expect(
      screen.getByText(/need a long-running instance to mount on/i),
    ).toBeInTheDocument();
    expect(screen.queryByText(/paid compute plan/i)).not.toBeInTheDocument();
    // Upgrading cannot add a disk to this type, so no upgrade dialog (w1/m693).
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  // "Not configured" is an operator's job and nothing the tenant can act on.
  // Rendering the raw server message here is what put "internal error" in front
  // of tenants whose services were perfectly healthy (production, 2026-08-24).
  it("says snapshots are not set up, rather than reporting an error", () => {
    mockUseDisk.mockReturnValue(attached);
    mockUseDiskSnapshots.mockReturnValue({
      ...noSnapshots,
      error: new CombinedGraphQLErrors({
        errors: [
          {
            message: "internal error",
            extensions: { code: "DISK_SNAPSHOTS_NOT_CONFIGURED" },
          },
        ],
      } as never),
    });
    render(
      <DiskSection
        serviceId="srv-1"
        plan="starter"
        serviceType="web_service"
      />,
    );

    expect(screen.getByText(/snapshots aren't set up/i)).toBeInTheDocument();
    expect(
      screen.getByText(/ask an operator to enable them/i),
    ).toBeInTheDocument();
    // The sanitized server prose must not reach the tenant.
    expect(screen.queryByText(/internal error/i)).not.toBeInTheDocument();
  });

  // A genuine outage must stay visibly an outage — the calm not-configured copy
  // would be a lie about a store that exists and is failing.
  it("still reports a real snapshot failure as an error", () => {
    mockUseDisk.mockReturnValue(attached);
    mockUseDiskSnapshots.mockReturnValue({
      ...noSnapshots,
      error: new CombinedGraphQLErrors({
        errors: [
          { message: "internal error", extensions: { code: "INTERNAL" } },
        ],
      } as never),
    });
    render(
      <DiskSection
        serviceId="srv-1"
        plan="starter"
        serviceType="web_service"
      />,
    );

    expect(screen.getByText(/snapshots are unavailable/i)).toBeInTheDocument();
    // bex-api redacts an outage's cause; the panel says so in its own words.
    expect(
      screen.getByText(/something went wrong while loading/i),
    ).toBeInTheDocument();
    expect(screen.queryByText(/aren't set up/i)).not.toBeInTheDocument();
  });

  // w6/m152: an empty list cannot tell "not due yet" from "not running".
  describe("snapshot health", () => {
    const due = "2026-10-22T10:00:00Z";
    const snapshot = {
      createdAt: "2026-10-20T02:40:00Z",
      snapshotKey: "key-1",
      instanceId: "srv-1",
    };

    it("says nothing extra while snapshots are on schedule", () => {
      mockUseDisk.mockReturnValue(attached);
      mockUseDiskSnapshotWarning.mockReturnValue(null);
      render(
        <DiskSection
          serviceId="srv-1"
          plan="starter"
          serviceType="web_service"
        />,
      );

      expect(screen.getByText(/no snapshots yet/i)).toBeInTheDocument();
      expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    });

    it("warns when a nightly snapshot is overdue, instead of 'not yet'", () => {
      mockUseDisk.mockReturnValue(attached);
      mockUseDiskSnapshotWarning.mockReturnValue({
        state: "overdue",
        dueBy: due,
      });
      render(
        <DiskSection
          serviceId="srv-1"
          plan="starter"
          serviceType="web_service"
        />,
      );

      const alert = screen.getByRole("alert");
      expect(alert).toHaveTextContent(/no recent snapshot/i);
      expect(alert).toHaveTextContent(formatDateTime(due) ?? "");
      expect(
        within(alert).getByRole("link", { name: "contact support" }),
      ).toHaveAttribute("href", "mailto:support@bex.co");
      expect(screen.queryByText(/no snapshots yet/i)).not.toBeInTheDocument();
      expect(screen.queryByText(/next nightly run/i)).not.toBeInTheDocument();
    });

    it("says why the last snapshot failed, by stage (w6/m154)", () => {
      mockUseDisk.mockReturnValue(attached);
      for (const [stage, copy] of [
        ["read", /couldn't be read/i],
        ["upload", /couldn't be saved to storage/i],
        ["config", /couldn't start correctly/i],
        ["other", /last snapshot attempt failed/i],
      ] as const) {
        mockUseDiskSnapshotWarning.mockReturnValue({ state: "failing", stage });
        const { unmount } = render(
          <DiskSection
            serviceId="srv-1"
            plan="starter"
            serviceType="web_service"
          />,
        );
        const alert = screen.getByRole("alert");
        expect(alert).toHaveTextContent(/last snapshot failed/i);
        expect(alert).toHaveTextContent(copy);
        // Every stage but the storage upload, which the next run retries,
        // says to contact support, as a link (w2/m1124); "config" opens its
        // sentence with it.
        if (stage !== "upload") {
          expect(
            within(alert).getByRole("link", {
              name: stage === "config" ? "Contact support" : "contact support",
            }),
          ).toHaveAttribute("href", "mailto:support@bex.co");
        } else {
          expect(within(alert).queryByRole("link")).toBeNull();
        }
        expect(screen.queryByText(/no snapshots yet/i)).not.toBeInTheDocument();
        unmount();
      }
    });

    it("warns that snapshots aren't running, and keeps existing ones restorable", () => {
      mockUseDisk.mockReturnValue(attached);
      mockUseDiskSnapshots.mockReturnValue({
        ...noSnapshots,
        snapshots: [snapshot],
      });
      mockUseDiskSnapshotWarning.mockReturnValue({ state: "unavailable" });
      render(
        <DiskSection
          serviceId="srv-1"
          plan="starter"
          serviceType="web_service"
        />,
      );

      expect(screen.getByRole("alert")).toHaveTextContent(
        /snapshots aren't running/i,
      );
      expect(
        within(screen.getByRole("alert")).getByRole("link", {
          name: "Contact support",
        }),
      ).toHaveAttribute("href", "mailto:support@bex.co");
      expect(
        screen.getByRole("button", { name: /restore/i }),
      ).toBeInTheDocument();
    });
  });

  // w35/m823: protected-environment Admin gating via serverActions. A Developer
  // in a protected environment sees Add Disk, Delete Disk, and Restore disabled
  // with Render's "This action is limited to admins." tooltip while Edit/Save
  // stays enabled; an Admin sees all four enabled.
  describe("serverActions gating (w35/m823)", () => {
    const snapshot = {
      createdAt: "2026-08-23T02:00:00Z",
      snapshotKey: "key-1",
      instanceId: "srv-1",
    };

    const protectedDeveloperActions = (action: string) =>
      action === "update_disk" ? undefined : ADMIN_ONLY_REASON;

    it("disables Add Disk with the admin-only tooltip for a Developer in a protected environment", async () => {
      vi.mocked(useAdminOnlyActions).mockReturnValue(protectedDeveloperActions);
      const user = userEvent.setup();
      render(
        <DiskSection
          serviceId="srv-1"
          plan="starter"
          serviceType="web_service"
        />,
      );

      expect(useAdminOnlyActions).toHaveBeenCalledWith(
        "service",
        "srv-1",
        expect.any(String),
      );
      const addButton = screen.getByRole("button", { name: /add disk/i });
      expect(addButton).toBeDisabled();
      await user.hover(addButton.parentElement!);
      expect(await screen.findByRole("tooltip")).toHaveTextContent(
        ADMIN_ONLY_REASON,
      );
      await user.click(addButton);
      expect(screen.queryByLabelText(/mount path/i)).toBeNull();
      expect(mockAddDisk).not.toHaveBeenCalled();
    });

    it("disables Delete Disk and Snapshot Restore while keeping Edit enabled for a protected Developer", async () => {
      vi.mocked(useAdminOnlyActions).mockReturnValue(protectedDeveloperActions);
      mockUseDisk.mockReturnValue(attached);
      mockUseDiskSnapshots.mockReturnValue({
        ...noSnapshots,
        snapshots: [snapshot],
      });
      const user = userEvent.setup();
      render(
        <DiskSection
          serviceId="srv-1"
          plan="starter"
          serviceType="web_service"
        />,
      );

      // UpdateDisk stays open to Developers in protected environments.
      expect(screen.getByRole("button", { name: /edit/i })).toBeEnabled();

      // Restore is disabled with the admin-only tooltip and opens no dialog.
      const restoreButton = screen.getByRole("button", { name: /^restore$/i });
      expect(restoreButton).toBeDisabled();
      await user.hover(restoreButton.parentElement!);
      expect(await screen.findByRole("tooltip")).toHaveTextContent(
        ADMIN_ONLY_REASON,
      );
      await user.click(restoreButton);
      expect(screen.queryByRole("alertdialog")).toBeNull();
      expect(mockRestoreSnapshot).not.toHaveBeenCalled();

      // Delete Disk is disabled with the admin-only tooltip and opens no dialog.
      const deleteButton = screen.getByRole("button", { name: /delete disk/i });
      expect(deleteButton).toBeDisabled();
      await user.hover(deleteButton.parentElement!);
      expect(await screen.findByRole("tooltip")).toHaveTextContent(
        ADMIN_ONLY_REASON,
      );
      await user.click(deleteButton);
      expect(screen.queryByRole("alertdialog")).toBeNull();
      expect(mockDeleteDisk).not.toHaveBeenCalled();
    });

    it("disables Edit when update_disk is denied by serverActions", async () => {
      vi.mocked(useAdminOnlyActions).mockReturnValue(() => ROLE_REASON);
      mockUseDisk.mockReturnValue(attached);
      const user = userEvent.setup();
      render(
        <DiskSection
          serviceId="srv-1"
          plan="starter"
          serviceType="web_service"
        />,
      );

      const editButton = screen.getByRole("button", { name: /edit/i });
      expect(editButton).toBeDisabled();
      await user.hover(editButton.parentElement!);
      expect(await screen.findByRole("tooltip")).toHaveTextContent(ROLE_REASON);
    });

    it("keeps Add, Edit, Delete, and Restore enabled for an Admin in a protected environment", () => {
      vi.mocked(useAdminOnlyActions).mockReturnValue(() => undefined);
      const { unmount } = render(
        <DiskSection
          serviceId="srv-1"
          plan="starter"
          serviceType="web_service"
        />,
      );
      expect(screen.getByRole("button", { name: /add disk/i })).toBeEnabled();
      unmount();

      mockUseDisk.mockReturnValue(attached);
      mockUseDiskSnapshots.mockReturnValue({
        ...noSnapshots,
        snapshots: [snapshot],
      });
      render(
        <DiskSection
          serviceId="srv-1"
          plan="starter"
          serviceType="web_service"
        />,
      );
      expect(screen.getByRole("button", { name: /edit/i })).toBeEnabled();
      expect(screen.getByRole("button", { name: /^restore$/i })).toBeEnabled();
      expect(
        screen.getByRole("button", { name: /delete disk/i }),
      ).toBeEnabled();
    });
  });

  // w35/m827 (t002): polled disk.sizeGB updates stay live while clean, active
  // user drafts survive polling without being clobbered, and unsaved size edits
  // register with useUnsavedChangesWarning until saved or canceled.
  describe("live size sync and unsaved-changes guard (w35/m827)", () => {
    it("updates the displayed size and mount path when polling brings out-of-band disk changes while clean", () => {
      mockUseDisk.mockReturnValue(attached);
      const { rerender } = render(
        <DiskSection
          serviceId="srv-1"
          plan="starter"
          serviceType="web_service"
        />,
      );
      expect(screen.getByLabelText(/^size$/i)).toHaveValue(10);
      expect(screen.getByDisplayValue("/var/data")).toBeInTheDocument();

      mockUseDisk.mockReturnValue({
        ...attached,
        disk: { ...attached.disk, sizeGB: 25, mountPath: "/mnt/data" },
      });
      rerender(
        <DiskSection
          serviceId="srv-1"
          plan="starter"
          serviceType="web_service"
        />,
      );
      expect(screen.getByLabelText(/^size$/i)).toHaveValue(25);
      expect(screen.getByDisplayValue("/mnt/data")).toBeInTheDocument();
    });

    it("preserves an active dirty draft across polling updates and resets when disk.id changes", async () => {
      const user = userEvent.setup();
      mockUseDisk.mockReturnValue(attached);
      const { rerender } = render(
        <DiskSection
          serviceId="srv-1"
          plan="starter"
          serviceType="web_service"
        />,
      );

      await user.click(screen.getByRole("button", { name: /edit/i }));
      const size = screen.getByLabelText(/^size$/i);
      await user.clear(size);
      await user.type(size, "40");
      expect(size).toHaveValue(40);

      // Out-of-band resize on the same disk must not clobber the active draft.
      mockUseDisk.mockReturnValue({
        ...attached,
        disk: { ...attached.disk, sizeGB: 15 },
      });
      rerender(
        <DiskSection
          serviceId="srv-1"
          plan="starter"
          serviceType="web_service"
        />,
      );
      expect(screen.getByLabelText(/^size$/i)).toHaveValue(40);
      expect(screen.getByLabelText(/^size$/i)).toHaveAttribute("min", "15");

      // A different disk id resets editing state cleanly to the new disk's size.
      mockUseDisk.mockReturnValue({
        ...attached,
        disk: { ...attached.disk, id: "dsk-2", sizeGB: 50 },
      });
      rerender(
        <DiskSection
          serviceId="srv-1"
          plan="starter"
          serviceType="web_service"
        />,
      );
      expect(screen.getByLabelText(/^size$/i)).toHaveValue(50);
      expect(screen.getByLabelText(/^size$/i)).toBeDisabled();
    });

    it("warns on navigation while size has unsaved edits, focuses the input on Keep editing, and clears on Cancel", async () => {
      const user = userEvent.setup();
      mockUseDisk.mockReturnValue(attached);
      const { router } = renderWithUnsavedGuard();

      await user.click(await screen.findByRole("button", { name: /edit/i }));
      const size = screen.getByLabelText(/^size$/i);
      await user.clear(size);
      await user.type(size, "30");

      await act(async () => {
        router.history.push("/services/srv-1/events");
      });

      const modal = await screen.findByRole("alertdialog");
      expect(
        within(modal).getByRole("heading", {
          name: "Discard unsaved changes?",
        }),
      ).toBeInTheDocument();
      expect(modal.querySelector("strong")).toHaveTextContent("the Size field");

      await user.click(
        within(modal).getByRole("button", { name: "Keep editing" }),
      );
      await waitFor(() =>
        expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument(),
      );
      expect(size).toHaveFocus();

      // Canceling clears the dirty guard so navigating away succeeds immediately.
      await user.click(screen.getByRole("button", { name: /cancel/i }));
      expect(size).toHaveValue(10);
      await act(async () => {
        router.history.push("/services/srv-1/events");
      });
      expect(
        await screen.findByRole("heading", { name: "Events" }),
      ).toBeInTheDocument();
    });

    it("clears the unsaved-changes guard after a successful grow and preserves it when grow fails", async () => {
      const user = userEvent.setup();
      mockUseDisk.mockReturnValue(attached);
      mockGrowDisk.mockResolvedValueOnce(false).mockResolvedValueOnce(true);
      const { router } = renderWithUnsavedGuard();

      await user.click(await screen.findByRole("button", { name: /edit/i }));
      const size = screen.getByLabelText(/^size$/i);
      await user.clear(size);
      await user.type(size, "30");
      await user.click(screen.getByRole("button", { name: /increase size/i }));

      await waitFor(() =>
        expect(mockGrowDisk).toHaveBeenCalledWith("dsk-1", 30),
      );
      // Failed grow keeps the draft and keeps protecting against accidental exit.
      expect(size).toBeEnabled();
      expect(size).toHaveValue(30);
      await act(async () => {
        router.history.push("/services/srv-1/events");
      });
      const modal = await screen.findByRole("alertdialog");
      await user.click(
        within(modal).getByRole("button", { name: "Keep editing" }),
      );
      await waitFor(() =>
        expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument(),
      );

      // Successful grow exits edit mode and clears the guard.
      await user.click(screen.getByRole("button", { name: /increase size/i }));
      await waitFor(() => expect(size).toBeDisabled());

      await act(async () => {
        router.history.push("/services/srv-1/events");
      });
      expect(
        await screen.findByRole("heading", { name: "Events" }),
      ).toBeInTheDocument();
    });
  });

  // w35/m825 t004: Add Disk gating for save-only compute plans (runningPlan),
  // multiple instances (numInstances > 1), and autoscaling.enabled.
  describe("creation eligibility gating (w35/m825)", () => {
    it("disables Add Disk and asks to deploy first when runningPlan is free with a saved paid plan", () => {
      render(
        <DiskSection
          serviceId="srv-1"
          plan="starter"
          runningPlan="free"
          serviceType="web_service"
        />,
      );

      expect(screen.queryByRole("dialog")).toBeNull();
      expect(
        screen.getByText(
          /still running on the Free plan.*Deploy the saved compute plan before adding a disk/i,
        ),
      ).toBeInTheDocument();
      expect(screen.getByRole("button", { name: /add disk/i })).toBeDisabled();
    });

    it("disables Add Disk with pending-downgrade copy when plan is free and runningPlan is paid", () => {
      render(
        <DiskSection
          serviceId="srv-1"
          plan="free"
          runningPlan="starter"
          serviceType="web_service"
        />,
      );

      expect(screen.queryByRole("dialog")).toBeNull();
      expect(
        screen.getByText(
          /downgrade to the Free plan is saved.*Disks require a paid compute plan/i,
        ),
      ).toBeInTheDocument();
      expect(screen.getByRole("button", { name: /add disk/i })).toBeDisabled();
    });

    it("disables Add Disk when numInstances > 1 and explains single-instance requirement", () => {
      render(
        <DiskSection
          serviceId="srv-1"
          plan="starter"
          runningPlan="starter"
          serviceType="web_service"
          numInstances={2}
        />,
      );

      expect(
        screen.getByText(
          /only run a single instance.*Scale down to 1 instance before adding a disk/i,
        ),
      ).toBeInTheDocument();
      expect(screen.getByRole("button", { name: /add disk/i })).toBeDisabled();
    });

    it("disables Add Disk when autoscaling is enabled and explains disabling autoscaling", () => {
      render(
        <DiskSection
          serviceId="srv-1"
          plan="starter"
          runningPlan="starter"
          serviceType="web_service"
          numInstances={1}
          autoscalingEnabled
        />,
      );

      expect(
        screen.getByText(
          /cannot use autoscaling.*Disable autoscaling before adding a disk/i,
        ),
      ).toBeInTheDocument();
      expect(screen.getByRole("button", { name: /add disk/i })).toBeDisabled();
    });

    it("keeps Add Disk enabled for a single-instance, non-autoscaling paid service", () => {
      render(
        <DiskSection
          serviceId="srv-1"
          plan="pro"
          runningPlan="starter"
          serviceType="web_service"
          numInstances={1}
          autoscalingEnabled={false}
        />,
      );

      expect(screen.getByRole("button", { name: /add disk/i })).toBeEnabled();
    });
  });

  // The rows name a disk already attached and a restore in progress, so an
  // answer from before either changed must not hold a control (w27/m1143).
  it("asks for the rows again once the disk, a restore or the scaling changes", () => {
    const section = (scaling = {}) => (
      <DiskSection
        serviceId="srv-1"
        plan="starter"
        serviceType="web_service"
        {...scaling}
      />
    );
    const asked = () => vi.mocked(useAdminOnlyActions).mock.lastCall?.[2];
    const { rerender } = render(section());
    const seen = [asked()];
    const next = (scaling?: object) => {
      rerender(section(scaling));
      seen.push(asked());
    };
    next();
    expect(new Set(seen).size).toBe(1);

    mockUseDisk.mockReturnValue(attached);
    next();
    mockRestoreStatus.mockReturnValue({ state: "running" });
    next();
    mockUseDisk.mockReturnValue(noDisk);
    mockRestoreStatus.mockReturnValue(null);
    next({ numInstances: 2 });
    next({ autoscalingEnabled: true });
    expect(new Set(seen).size).toBe(5);
  });

  // w35/m826: disk snapshot restore lifecycle visibility and concurrent-click
  // protection in SnapshotsCard.
  describe("snapshot restore status banners (w35/m826)", () => {
    const snapshot = {
      createdAt: "2026-12-06T02:00:00Z",
      snapshotKey: "key-1",
      instanceId: "srv-1",
    };

    it.each([
      ["pending", /snapshot restore pending/i],
      ["running", /snapshot restore in progress/i],
    ] as const)(
      "shows an in-progress banner while %s, and Restore says what holds it",
      async (state, title) => {
        vi.mocked(useAdminOnlyActions).mockReturnValue((action) =>
          action === "restore_disk_snapshot" ? RESTORING_REASON : undefined,
        );
        mockUseDisk.mockReturnValue(attached);
        mockUseDiskSnapshots.mockReturnValue({
          ...noSnapshots,
          snapshots: [snapshot],
        });
        mockRestoreStatus.mockReturnValue({
          state,
          reason:
            state === "pending" ? "DiskRestorePending" : "DiskRestoreRunning",
          message: "",
          requestedAt: "2026-12-07T10:00:00Z",
          completedAt: null,
        });

        render(
          <DiskSection
            serviceId="srv-1"
            plan="starter"
            serviceType="web_service"
          />,
        );

        const alert = screen.getByRole("alert");
        expect(alert).toHaveAttribute("data-disk-restore-state", state);
        expect(alert).toHaveTextContent(title);
        expect(alert).toHaveTextContent(
          /service is stopped while the snapshot is restored/i,
        );
        const restore = screen.getByRole("button", { name: /^restore$/i });
        expect(restore).toBeDisabled();
        await userEvent.setup().hover(restore.parentElement!);
        expect(await screen.findByRole("tooltip")).toHaveTextContent(
          RESTORING_REASON,
        );
      },
    );

    it("shows a destructive 0-replica recovery banner on failed restore and keeps Restore enabled for retry", () => {
      mockUseDisk.mockReturnValue(attached);
      mockUseDiskSnapshots.mockReturnValue({
        ...noSnapshots,
        snapshots: [snapshot],
      });
      mockRestoreStatus.mockReturnValue({
        state: "failed",
        reason: "DiskRestoreFailed",
        message: "restore job failed",
        requestedAt: "2026-12-07T10:00:00Z",
        completedAt: "2026-12-07T10:02:00Z",
      });

      render(
        <DiskSection
          serviceId="srv-1"
          plan="starter"
          serviceType="web_service"
        />,
      );

      const alert = screen.getByRole("alert");
      expect(alert).toHaveAttribute("data-disk-restore-state", "failed");
      expect(alert).toHaveTextContent(/snapshot restore failed/i);
      expect(alert).toHaveTextContent(/held at 0 replicas/i);
      expect(screen.getByRole("button", { name: /^restore$/i })).toBeEnabled();
    });

    it("says the service and disk are unchanged when a restore never started", () => {
      mockUseDisk.mockReturnValue(attached);
      mockUseDiskSnapshots.mockReturnValue({
        ...noSnapshots,
        snapshots: [snapshot],
      });
      mockRestoreStatus.mockReturnValue({
        state: "failed",
        reason: "DiskRestoreRefused",
        message: "",
        requestedAt: "2026-12-07T10:00:00Z",
        completedAt: "2026-12-07T10:00:01Z",
      });

      render(
        <DiskSection
          serviceId="srv-1"
          plan="starter"
          serviceType="web_service"
        />,
      );

      const alert = screen.getByRole("alert");
      expect(alert).toHaveTextContent(/snapshot restore failed/i);
      expect(alert).toHaveTextContent(/service and its disk are unchanged/i);
      expect(alert).not.toHaveTextContent(/held at 0 replicas/i);
      expect(screen.getByRole("button", { name: /^restore$/i })).toBeEnabled();
    });

    it("shows a completion banner with timestamp after succeeded restore and keeps Restore enabled", () => {
      const completedAt = "2026-12-07T10:05:00Z";
      mockUseDisk.mockReturnValue(attached);
      mockUseDiskSnapshots.mockReturnValue({
        ...noSnapshots,
        snapshots: [snapshot],
      });
      mockRestoreStatus.mockReturnValue({
        state: "succeeded",
        reason: "DiskRestored",
        message: "",
        requestedAt: "2026-12-07T10:00:00Z",
        completedAt,
      });

      render(
        <DiskSection
          serviceId="srv-1"
          plan="starter"
          serviceType="web_service"
        />,
      );

      const alert = screen.getByRole("alert");
      expect(alert).toHaveAttribute("data-disk-restore-state", "succeeded");
      expect(alert).toHaveTextContent(/snapshot restore completed/i);
      expect(alert).toHaveTextContent(formatDateTime(completedAt) ?? "");
      expect(screen.getByRole("button", { name: /^restore$/i })).toBeEnabled();
    });
  });
});

// Each press replaces the button it was made on, and the next Tab starts from
// the control that follows, not from the top of the page.
describe("DiskSection: where the keyboard goes (w3-routine/327)", () => {
  const renderDisk = () =>
    render(
      <DiskSection
        serviceId="srv-1"
        plan="starter"
        serviceType="web_service"
      />,
    );

  it("Edit goes to Size, Cancel and a finished save back to Edit", async () => {
    const user = userEvent.setup();
    mockUseDisk.mockReturnValue(attached);
    mockGrowDisk.mockResolvedValue(true);
    renderDisk();

    await press(user, button("Edit"));
    expect(screen.getByRole("spinbutton")).toHaveFocus();
    await user.tab();
    expect(button("Cancel")).toHaveFocus();
    await user.keyboard("{Enter}");
    expect(button("Edit")).toHaveFocus();

    await user.keyboard("{Enter}");
    await user.clear(screen.getByRole("spinbutton"));
    await user.type(screen.getByRole("spinbutton"), "30{Enter}");
    expect(mockGrowDisk).toHaveBeenCalledWith("dsk-1", 30);
    expect(button("Edit")).toHaveFocus();
  });

  it("Add Disk goes to Mount path, Cancel back to Add Disk, and an added disk to its Edit", async () => {
    const user = userEvent.setup();
    mockAddDisk.mockImplementation(async () => {
      mockUseDisk.mockReturnValue(attached);
      return true;
    });
    renderDisk();

    await press(user, button("Add Disk"));
    expect(screen.getByLabelText("Mount path")).toHaveFocus();
    await press(user, button("Cancel"));
    expect(button("Add Disk")).toHaveFocus();

    await user.keyboard("{Enter}/var/data");
    await press(user, button("Add Disk"));
    expect(mockAddDisk).toHaveBeenCalled();
    expect(button("Edit")).toHaveFocus();
  });

  it("a deleted disk goes to Add Disk", async () => {
    const user = userEvent.setup();
    mockUseDisk.mockReturnValue(attached);
    mockDeleteDisk.mockImplementation(async () => {
      mockUseDisk.mockReturnValue(noDisk);
      return true;
    });
    renderDisk();

    await press(user, screen.getByRole("button", { name: /delete disk/i }));
    const dialog = within(await screen.findByRole("alertdialog"));
    await user.type(dialog.getByRole("textbox"), "sudo delete disk /var/data");
    await press(user, dialog.getByRole("button", { name: /delete disk/i }));
    await waitFor(() => expect(button("Add Disk")).toHaveFocus());
  });

  it("a refused delete goes back to Delete disk (w3-routine/331)", async () => {
    const user = userEvent.setup();
    mockUseDisk.mockReturnValue(attached);
    let refuse: () => void = () => undefined;
    mockDeleteDisk.mockImplementation(() => {
      mockBusy.mockReturnValue(true);
      return new Promise<boolean>((resolve) => {
        refuse = () => {
          mockBusy.mockReturnValue(false);
          resolve(false);
        };
      });
    });
    const section = () => (
      <DiskSection serviceId="srv-1" plan="starter" serviceType="web_service" />
    );
    const { rerender } = render(section());

    await press(user, button("Delete disk"));
    const dialog = within(await screen.findByRole("alertdialog"));
    await user.type(
      dialog.getByRole("textbox"),
      "sudo delete disk /var/data{Enter}",
    );
    await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull());
    rerender(section());
    leaveDisabled();
    expect(document.body).toHaveFocus();
    await act(async () => refuse());
    rerender(section());
    expect(button("Delete disk")).toHaveFocus();
  });
});
