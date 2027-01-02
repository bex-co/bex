import {
  afterEach,
  beforeAll,
  beforeEach,
  describe,
  expect,
  it,
  vi,
} from "vitest";
import { act, fireEvent, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { RecoveryPanel } from "@/features/databases/components/recovery-panel";
import { formatDateTime } from "@/common/lib/format";
import i18n from "@/i18n/init";
import { toLocalInput } from "@/features/databases/lib/restore-time";
import type {
  BackupItem,
  ExportItem,
  RecoveryInfo,
} from "@/features/databases/hooks/use-recovery";
import {
  EXPORT_MAX_STORAGE_USED_BYTES,
  type DatabaseStorageUsage,
} from "@/features/databases/lib/storage";

const navigate = vi.fn();
vi.mock("@tanstack/react-router", () => ({
  useNavigate: () => navigate,
}));

// Radix Select needs these in jsdom.
beforeAll(() => {
  Element.prototype.hasPointerCapture ??= () => false;
  Element.prototype.releasePointerCapture ??= () => {};
  Element.prototype.scrollIntoView ??= () => {};
});

// Customize Recovery's reads (w6/m732): the source's plan and placement, the
// Postgres catalog, and the workspace's projects and environments.
const customize: {
  source: {
    id: string;
    plan: string;
    projectId: string | null;
    environmentId: string | null;
    datadogSite?: string | null;
  } | null;
  projects: { id: string; name: string }[];
  environments: {
    id: string;
    projectId: string;
    name: string;
    protectedStatus: string;
    networkIsolationEnabled?: boolean;
  }[];
} = { source: null, projects: [], environments: [] };

vi.mock("@apollo/client/react", () => ({
  useQuery: () => ({
    data: customize.source ? { database: customize.source } : undefined,
    loading: false,
    error: undefined,
    refetch: vi.fn(async () => undefined),
  }),
}));

const plan = (id: string, name: string, monthlyUsd: string) => ({
  id,
  name,
  cpu: "1",
  memory: "2Gi",
  storageGB: 10,
  maxStorageGB: 16384,
  supportsDiskAutoscaling: true,
  supportsConnectionPooling: true,
  maxReadReplicas: 5,
  readReplicaMinStorageGB: 10,
  supportsHighAvailability: true,
  monthlyUsd,
  storageMonthlyUsdPerGB: "0.21",
});

vi.mock("@/features/databases/hooks/use-database-instance-types", () => ({
  useDatabaseInstanceTypes: () => ({
    instanceTypes: [
      plan("free", "Free", "0.00"),
      plan("basic-256mb", "Basic 256MB", "4.20"),
      plan("basic-1gb", "Basic 1GB", "13.30"),
      plan("1c-2g", "1c-2g", "28.00"),
      plan("pro-4gb", "Pro 4GB", "38.50"),
    ],
    loading: false,
    error: undefined,
    retry: vi.fn(),
    retrying: false,
  }),
}));

vi.mock("@/features/projects/hooks/use-projects", () => ({
  useProjects: () => ({
    projects: customize.projects,
    loading: false,
    error: undefined,
    refetch: vi.fn(),
  }),
}));

vi.mock("@/features/environments/hooks/use-environments", () => ({
  useEnvironments: (projectId: string | null) => ({
    environments: customize.environments.filter(
      (e) => e.projectId === projectId,
    ),
    loading: false,
    error: undefined,
    refetch: vi.fn(),
  }),
}));

// The reader is a Developer.
vi.mock("@/features/capabilities/hooks/use-capabilities", () => ({
  useCapabilities: () => ({ loaded: true, canCreate: true, canManage: false }),
}));

const createExport = vi.fn();
const downloadExport = vi.fn();
const recover = vi.fn();

function windowInfo(): RecoveryInfo {
  return {
    enabled: true,
    earliestRecoveryTime: "2026-07-13T12:00:00Z",
    latestRecoveryTime: "2026-07-14T12:00:00Z",
    backups: [] as BackupItem[],
    retention: null,
    recoveryPlans: ["basic-1gb", "1c-2g", "pro-4gb"],
  };
}

const state: {
  exports: ExportItem[];
  exportInProgress: boolean;
  info: RecoveryInfo;
  error: Error | undefined;
  downloadingExportId: string | null;
  loading: boolean;
  storageUsage: DatabaseStorageUsage | null;
} = {
  exports: [],
  exportInProgress: false,
  info: windowInfo(),
  error: undefined,
  downloadingExportId: null,
  loading: false,
  storageUsage: null,
};

vi.mock("@/features/databases/hooks/use-database-storage", () => ({
  useDatabaseStorage: () => state.storageUsage,
}));

vi.mock("@/features/databases/hooks/use-recovery", () => ({
  useRecovery: () => ({
    info: state.info,
    exports: state.exports,
    exportInProgress: state.exportInProgress,
    loading: state.loading,
    error: state.error,
    exporting: false,
    recovering: false,
    createExport,
    downloadExport,
    downloadingExportId: state.downloadingExportId,
    recover,
  }),
}));

beforeEach(() => {
  customize.source = {
    id: "dpg-source",
    plan: "basic-1gb",
    projectId: "prj-shop",
    environmentId: "evm-production",
  };
  customize.projects = [
    { id: "prj-shop", name: "Shop" },
    { id: "prj-tools", name: "Tools" },
  ];
  customize.environments = [
    {
      id: "evm-production",
      projectId: "prj-shop",
      name: "Production",
      protectedStatus: "unprotected",
    },
    {
      id: "evm-staging",
      projectId: "prj-shop",
      name: "Staging",
      protectedStatus: "unprotected",
    },
    {
      id: "evm-locked",
      projectId: "prj-tools",
      name: "Locked",
      protectedStatus: "protected",
    },
    {
      id: "evm-dev",
      projectId: "prj-tools",
      name: "Dev",
      protectedStatus: "unprotected",
    },
  ];
  state.exports = [];
  state.exportInProgress = false;
  state.info = windowInfo();
  state.error = undefined;
  state.downloadingExportId = null;
  state.loading = false;
  state.storageUsage = null;
  createExport.mockReset();
  downloadExport.mockReset();
  recover.mockReset();
  navigate.mockReset();
});

describe("RecoveryPanel restore window", () => {
  it("omits a duplicate CardTitle so the database layout's h2 stays the sole Recovery heading", () => {
    const { container } = render(<RecoveryPanel id="db" status="available" />);
    expect(container.querySelector('[data-slot="card-title"]')).toBeNull();
    expect(
      screen.queryByRole("heading", { level: 2, name: "Recovery" }),
    ).toBeNull();
    expect(
      screen.getByText(/Point-in-time recovery and backups/i),
    ).toBeInTheDocument();
  });

  it("names the earliest point and how late a restore can go, never the last base backup as the latest point (w3-routine/263)", () => {
    // bex-api's latestRecoveryTime is the last base backup's end, hours old
    // between backups, while a restore replays the WAL archived after it.
    render(<RecoveryPanel id="db" status="available" />);

    expect(
      screen.getByText(formatDateTime("2026-07-13T12:00:00Z")!),
    ).toBeInTheDocument();
    expect(
      screen.getByText(
        "You can restore to any time from then until ten minutes ago.",
      ),
    ).toBeInTheDocument();
    expect(screen.queryByText(/latest restore point/i)).not.toBeInTheDocument();
    expect(
      screen.queryByText(formatDateTime("2026-07-14T12:00:00Z")!),
    ).not.toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "Restore to new instance" }),
    ).toBeEnabled();
  });

  // w3-routine/306: on a phone the value was cut before its time.
  it("wraps the earliest point instead of cutting it", () => {
    render(<RecoveryPanel id="db" status="available" />);
    expect(
      screen.getByText(formatDateTime("2026-07-13T12:00:00Z")!).closest("dd"),
    ).not.toHaveClass("truncate");
  });

  // The first backup's end is the earliest point, and a target must be ten
  // minutes old, so for ten minutes the range is empty (w3-routine/275).
  describe("after the first backup", () => {
    const FIRST_BACKUP = "2026-12-23T10:39:45Z";
    const MINUTE_MS = 60 * 1000;

    function renderAtAge(minutes: number) {
      vi.useFakeTimers({ now: Date.parse(FIRST_BACKUP) + minutes * MINUTE_MS });
      state.info = {
        ...windowInfo(),
        earliestRecoveryTime: FIRST_BACKUP,
        latestRecoveryTime: FIRST_BACKUP,
      };
      render(<RecoveryPanel id="db" status="available" />);
    }

    afterEach(() => {
      vi.useRealTimers();
    });

    it("names no range for ten minutes, then names it on a page left open", () => {
      renderAtAge(2);
      expect(
        screen.getByText(formatDateTime(FIRST_BACKUP)!),
      ).toBeInTheDocument();
      expect(
        screen.queryByText(/until ten minutes ago/),
      ).not.toBeInTheDocument();
      // An empty point in time restores the latest state, which needs no range.
      expect(
        screen.getByRole("button", { name: "Restore to new instance" }),
      ).toBeEnabled();

      act(() => vi.advanceTimersByTime(7 * MINUTE_MS));
      expect(
        screen.queryByText(/until ten minutes ago/),
      ).not.toBeInTheDocument();

      act(() => vi.advanceTimersByTime(2 * MINUTE_MS));
      expect(screen.getByText(/until ten minutes ago/)).toBeInTheDocument();
    });

    it("names the range at once on a page opened later", () => {
      renderAtAge(11);
      expect(screen.getByText(/until ten minutes ago/)).toBeInTheDocument();
    });
  });

  it("claims no restore range and disables restore until a window is established", async () => {
    // bex-api omits both bounds until the PITR window is open (w6/m117).
    state.info = {
      enabled: true,
      earliestRecoveryTime: null,
      latestRecoveryTime: null,
      backups: [],
      retention: null,
      recoveryPlans: [],
    };
    render(<RecoveryPanel id="db" status="available" />);

    expect(screen.getByText("Not established yet")).toBeInTheDocument();
    expect(screen.queryByText(/until ten minutes ago/)).not.toBeInTheDocument();
    expect(screen.queryByText(/latest restore point/i)).not.toBeInTheDocument();
    const restore = screen.getByRole("button", {
      name: "Restore to new instance",
    });
    expect(restore).toBeDisabled();
    expect(restore).toHaveAttribute(
      "title",
      "Restore becomes available once the first recoverability point is established.",
    );
    expect(
      screen.getByText(
        "Restore becomes available once the first recoverability point is established.",
      ),
    ).toBeInTheDocument();
    await userEvent.setup().click(restore);
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  });

  it("distinguishes an unreadable recovery source from a plan without backups", () => {
    state.info = {
      enabled: false,
      earliestRecoveryTime: null,
      latestRecoveryTime: null,
      backups: [],
      retention: null,
      recoveryPlans: [],
    };
    state.error = new Error("forbidden");

    render(<RecoveryPanel id="db" status="available" />);

    expect(screen.getByRole("alert")).toHaveTextContent(
      "Could not read recovery information. Please try again.",
    );
    expect(
      screen.queryByText(/Backups aren't enabled for this plan/),
    ).not.toBeInTheDocument();
  });

  // A paid plan whose backup storage failed has no backups either, but its
  // plan is not why: production's BackupStoreUnavailable (w6/305).
  it("blames the backup storage, not the plan, when the store could not be set up", () => {
    state.info = {
      enabled: false,
      earliestRecoveryTime: null,
      latestRecoveryTime: null,
      backups: [],
      retention: null,
      recoveryPlans: [],
    };

    const { rerender } = render(
      <RecoveryPanel
        id="db"
        status="available"
        statusReasonCode="BackupStoreUnavailable"
      />,
    );

    expect(
      screen.getByText(
        "Backups are unavailable because this database's backup storage could not be set up, so recovery isn't available right now.",
      ),
    ).toBeInTheDocument();
    expect(
      screen.queryByText(/Backups aren't enabled for this plan/),
    ).not.toBeInTheDocument();

    rerender(
      <RecoveryPanel id="db" status="available" statusReasonCode={null} />,
    );
    expect(
      screen.getByText(/Backups aren't enabled for this plan/),
    ).toBeInTheDocument();
    expect(
      screen.queryByText(/backup storage could not be set up/),
    ).not.toBeInTheDocument();
  });

  // Render's `/d/<id>/recovery/new/database` lands on Recovery with
  // `?restore=true` (w3/148): opens the dialog automatically once the window
  // is established, with a valid upper bound, and notifies on close.
  it("opens the restore dialog on arrival when initialRestoreOpen is set", async () => {
    const openedAt = Date.parse("2026-07-14T12:00:00Z");
    const now = vi.spyOn(Date, "now").mockReturnValue(openedAt);
    const onRestoreClose = vi.fn();
    try {
      const user = userEvent.setup();
      render(
        <RecoveryPanel
          id="dpg-source"
          status="available"
          initialRestoreOpen
          onRestoreClose={onRestoreClose}
        />,
      );
      expect(screen.getByRole("dialog")).toBeInTheDocument();
      expect(screen.getByLabelText(/Point in time/)).toHaveAttribute(
        "max",
        toLocalInput(openedAt - 10 * 60 * 1000),
      );
      await user.click(screen.getByRole("button", { name: "Cancel" }));
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
      expect(onRestoreClose).toHaveBeenCalledTimes(1);
    } finally {
      now.mockRestore();
    }
  });

  it("does not open the restore dialog on arrival when no recovery window exists", () => {
    state.info = {
      enabled: true,
      earliestRecoveryTime: null,
      latestRecoveryTime: null,
      backups: [],
      retention: null,
      recoveryPlans: [],
    };
    render(
      <RecoveryPanel id="dpg-source" status="available" initialRestoreOpen />,
    );
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    expect(
      screen.getByText(
        "Restore becomes available once the first recoverability point is established.",
      ),
    ).toBeInTheDocument();
  });
});

// w7/m453: the picker offers exactly the window bex-api allows: from the
// plan-floored earliest point to ten minutes before the dialog opened, and the
// panel says how far back the workspace plan restores.
describe("RecoveryPanel plan window", () => {
  const hobby = {
    plan: "hobby",
    days: 3,
    upgradePlan: "pro",
    upgradeDays: 7,
  };

  it("bounds the picker at the floored start and ten minutes before it opened", async () => {
    const openedAt = Date.parse("2026-11-16T12:00:00Z");
    const now = vi.spyOn(Date, "now").mockReturnValue(openedAt);
    try {
      state.info = {
        ...windowInfo(),
        earliestRecoveryTime: "2026-11-13T12:00:00Z",
        latestRecoveryTime: "2026-11-16T03:00:00Z",
        retention: hobby,
      };
      render(<RecoveryPanel id="dpg-source" status="available" />);
      await userEvent
        .setup()
        .click(screen.getByRole("button", { name: "Restore to new instance" }));
      const time = screen.getByLabelText(/Point in time/);
      expect(time).toHaveAttribute(
        "min",
        toLocalInput(Date.parse("2026-11-13T12:00:00Z")),
      );
      expect(time).toHaveAttribute(
        "max",
        toLocalInput(openedAt - 10 * 60 * 1000),
      );
      // Five minutes ago is inside Render's ten-minute refusal.
      fireEvent.change(time, {
        target: { value: toLocalInput(openedAt - 5 * 60 * 1000) },
      });
      expect(screen.getByRole("alert")).toHaveTextContent("ten minutes ago");
    } finally {
      now.mockRestore();
    }
  });

  it("names Hobby's three days and Pro's seven", () => {
    state.info = { ...windowInfo(), retention: hobby };
    render(<RecoveryPanel id="dpg-source" status="available" />);
    expect(
      screen.getByText(
        "Hobby workspaces can restore to any point in the past 3 days. Pro keeps 7 days.",
      ),
    ).toBeInTheDocument();
  });

  it("names Pro's seven days with no upgrade on the longest window", () => {
    state.info = {
      ...windowInfo(),
      retention: { plan: "pro", days: 7, upgradePlan: null, upgradeDays: null },
    };
    render(<RecoveryPanel id="dpg-source" status="available" />);
    expect(
      screen.getByText(
        "Pro workspaces can restore to any point in the past 7 days.",
      ),
    ).toBeInTheDocument();
    expect(screen.queryByText(/keeps/)).not.toBeInTheDocument();
  });

  it("says nothing about a plan where none applies", () => {
    render(<RecoveryPanel id="dpg-source" status="available" />);
    expect(
      screen.queryByText(/can restore to any point/),
    ).not.toBeInTheDocument();
  });

  it("holds the ready state's regions, the retention line included, while it loads", () => {
    state.loading = true;
    state.info = {
      enabled: false,
      earliestRecoveryTime: null,
      latestRecoveryTime: null,
      backups: [],
      retention: null,
      recoveryPlans: [],
    };
    const { rerender } = render(
      <RecoveryPanel id="dpg-source" status="available" />,
    );
    expect(screen.getByTestId("recovery-skeleton")).toBeInTheDocument();
    expect(
      screen.getByTestId("recovery-skeleton-retention"),
    ).toBeInTheDocument();
    expect(screen.getByTestId("recovery-skeleton")).toHaveTextContent(
      "You can restore to any time from then until ten minutes ago.",
    );
    // A database without backups resolves to one line, and so loads as one.
    rerender(
      <RecoveryPanel
        id="dpg-source"
        status="available"
        backupsEnabled={false}
      />,
    );
    expect(
      screen.queryByTestId("recovery-skeleton-retention"),
    ).not.toBeInTheDocument();
  });

  it("lays out the scope line naming the panel's database while it loads (w3/121)", () => {
    state.loading = true;
    state.info = {
      enabled: false,
      earliestRecoveryTime: null,
      latestRecoveryTime: null,
      backups: [],
      retention: null,
      recoveryPlans: [],
    };
    const { rerender } = render(
      <RecoveryPanel
        id="dpg-source"
        status="available"
        databaseName="orders"
      />,
    );
    const skeleton = () => screen.getByTestId("recovery-skeleton");
    expect(skeleton()).toHaveTextContent(
      "An export contains the database orders only.",
    );
    rerender(<RecoveryPanel id="dpg-source" status="available" />);
    expect(skeleton()).not.toHaveTextContent("An export contains");
  });
});

describe("RecoveryPanel backups", () => {
  it("keeps a backup's age and status on one line, so its id gives way on a phone (w3/121)", () => {
    state.info = {
      ...windowInfo(),
      backups: [
        {
          id: "dpg-source-backup-20261125093000",
          status: "completed",
          createdAt: "2026-07-14T11:25:00Z",
        },
      ],
    };
    render(<RecoveryPanel id="dpg-source" status="available" />);
    const id = screen.getByText("dpg-source-backup-20261125093000");
    expect(id).toHaveClass("truncate");
    // At 390 the age shrank to one character per line ("3", "5", "m"), and
    // the row's height followed the age's length; the loading row could not.
    const status = screen.getByText("Completed");
    expect(status.parentElement).toHaveClass("shrink-0");
    expect(status.parentElement?.querySelector("time")).not.toBeNull();
  });

  // bex-api answers one of four words (postgres.backupStatus).
  it.each([
    { lng: "en", labels: ["Pending", "Running", "Completed", "Failed"] },
    { lng: "zh", labels: ["等待中", "进行中", "已完成", "失败"] },
  ])(
    "names each backup's state in the page's language, $lng (w3-routine/295)",
    async ({ lng, labels }) => {
      const statuses = ["pending", "running", "completed", "failed", "paused"];
      state.info = {
        ...windowInfo(),
        backups: statuses.map((status) => ({
          id: `backup-${status}`,
          status,
          createdAt: "2026-07-14T11:25:00Z",
        })),
      };
      await i18n.changeLanguage(lng);
      try {
        render(<RecoveryPanel id="dpg-source" status="available" />);
        const badges = statuses.map(
          (status) =>
            screen
              .getByText(`backup-${status}`)
              .closest("li")
              ?.querySelector('[data-slot="badge"]')?.textContent,
        );
        // A state this build does not know is shown as bex-api words it.
        expect(badges).toEqual([...labels, "paused"]);
      } finally {
        await act(() => i18n.changeLanguage("en"));
      }
    },
  );
});

describe("RecoveryPanel logical exports", () => {
  it("renders an available export with a Download button and a failed reason honestly", async () => {
    state.exports = [
      {
        id: "exp-available",
        status: "available",
        createdAt: "2026-07-14T11:00:00Z",
        expiresAt: "2026-07-21T11:00:00Z",
        filename: "2026-07-14T11_00Z.dir.tar.gz",
        failureReason: null,
      },
      {
        id: "exp-failed",
        status: "failed",
        createdAt: "2026-07-14T10:00:00Z",
        expiresAt: "2026-07-21T10:00:00Z",
        filename: "2026-07-14T10_00Z.dir.tar.gz",
        failureReason: "S3 credentials were rejected",
      },
    ];

    render(<RecoveryPanel id="db" status="available" />);

    // The list holds no URL: pressing Download is what asks for one, and what
    // bex-api records as a download (w21/105). A link with an href would have
    // been minted by every poll.
    expect(screen.queryByRole("link", { name: "Download" })).toBeNull();
    const download = screen.getAllByRole("button", { name: "Download" })[0]!;
    expect(download).toBeEnabled();
    expect(downloadExport).not.toHaveBeenCalled();
    await userEvent.setup().click(download);
    expect(downloadExport).toHaveBeenCalledTimes(1);
    expect(downloadExport).toHaveBeenCalledWith(
      expect.objectContaining({ id: "exp-available" }),
    );
    // The failed export's Download stays disabled and says why.
    expect(
      screen.getAllByRole("button", { name: "Download" })[1],
    ).toBeDisabled();
    expect(screen.getByText("Available")).toBeInTheDocument();
    expect(screen.getByText("Failed")).toBeInTheDocument();
    expect(
      screen.getByText("Export failed: S3 credentials were rejected"),
    ).toBeInTheDocument();
  });

  it("disables the Download that is fetching its link", () => {
    state.downloadingExportId = "exp-available";
    state.exports = [
      {
        id: "exp-available",
        status: "available",
        createdAt: "2026-07-14T11:00:00Z",
        expiresAt: "2026-07-21T11:00:00Z",
        filename: "2026-07-14T11_00Z.dir.tar.gz",
        failureReason: null,
      },
    ];

    render(<RecoveryPanel id="db" status="available" />);

    expect(screen.getByRole("button", { name: "Download" })).toBeDisabled();
  });

  it("disables creating and downloading while another export is running", async () => {
    state.exportInProgress = true;
    state.exports = [
      {
        id: "exp-running",
        status: "running",
        createdAt: "2026-07-14T11:00:00Z",
        expiresAt: "2026-07-21T11:00:00Z",
        filename: "2026-07-14T11_00Z.dir.tar.gz",
        failureReason: null,
      },
    ];

    const user = userEvent.setup();
    render(<RecoveryPanel id="db" status="available" />);

    const createButton = screen.getByRole("button", { name: "Create export" });
    expect(createButton).toBeDisabled();
    await user.hover(createButton.parentElement!);
    expect(await screen.findByRole("tooltip")).toHaveTextContent(
      "An export is already in progress.",
    );
    expect(screen.getByRole("button", { name: "Download" })).toBeDisabled();
    expect(
      screen.getByText("The export is still being prepared."),
    ).toBeInTheDocument();
  });

  // w3-routine/307: Render offers an export only while the database is
  // available. bex-api's refusal is English and names the database's id.
  it.each([
    {
      status: "suspended",
      reason: "This database is suspended. Resume it to create an export.",
    },
    {
      status: "creating",
      reason:
        "The database has to be available before you can create an export.",
    },
    {
      status: "unavailable",
      reason:
        "The database has to be available before you can create an export.",
    },
  ] as const)(
    "disables Create export with its reason while the database is $status, until it is available",
    async ({ status, reason }) => {
      const user = userEvent.setup();
      const { rerender } = render(<RecoveryPanel id="db" status={status} />);

      const button = screen.getByRole("button", { name: "Create export" });
      expect(button).toBeDisabled();
      await user.hover(button.parentElement!);
      expect(await screen.findByRole("tooltip")).toHaveTextContent(reason);
      await user.click(button);
      expect(createExport).not.toHaveBeenCalled();
      // A restore reads the backups, not the running database.
      expect(
        screen.getByRole("button", { name: "Restore to new instance" }),
      ).toBeEnabled();

      rerender(<RecoveryPanel id="db" status="available" />);
      const enabled = screen.getByRole("button", { name: "Create export" });
      expect(enabled).toBeEnabled();
      await user.click(enabled);
      expect(createExport).toHaveBeenCalledTimes(1);
    },
  );

  it("opens the recovered database by its returned immutable id", async () => {
    recover.mockResolvedValue("dpg-recovered-id");
    const user = userEvent.setup();
    render(<RecoveryPanel id="dpg-source" status="available" />);

    await user.click(
      screen.getByRole("button", { name: "Restore to new instance" }),
    );
    await user.type(screen.getByLabelText("New database name"), "recovered");
    await user.click(screen.getByRole("button", { name: "Start recovery" }));

    expect(recover).toHaveBeenCalledWith({
      name: "recovered",
      targetTime: undefined,
    });
    expect(navigate).toHaveBeenCalledWith({
      to: "/databases/$databaseId",
      params: { databaseId: "dpg-recovered-id" },
    });
  });

  // w21/020: the picked wall time is the viewer's, not UTC.
  it("sends the instant the picked local time denotes and bounds the field", async () => {
    recover.mockResolvedValue("dpg-recovered-id");
    const user = userEvent.setup();
    render(<RecoveryPanel id="dpg-source" status="available" />);

    await user.click(
      screen.getByRole("button", { name: "Restore to new instance" }),
    );
    await user.type(screen.getByLabelText("New database name"), "recovered");
    const time = screen.getByLabelText(/Point in time/);
    expect(time).toHaveAttribute(
      "min",
      toLocalInput(Date.parse("2026-07-13T12:00:00Z")),
    );
    expect(time).toHaveAttribute("max");
    expect(screen.getByText(/local time zone/)).toBeInTheDocument();

    fireEvent.change(time, {
      target: { value: toLocalInput(Date.parse("2026-07-13T18:30:00Z")) },
    });
    await user.click(screen.getByRole("button", { name: "Start recovery" }));
    expect(recover).toHaveBeenCalledWith({
      name: "recovered",
      targetTime: "2026-07-13T18:30:00Z",
    });
  });

  it("disables Restore for a time outside the recovery window", async () => {
    const user = userEvent.setup();
    render(<RecoveryPanel id="dpg-source" status="available" />);

    await user.click(
      screen.getByRole("button", { name: "Restore to new instance" }),
    );
    await user.type(screen.getByLabelText("New database name"), "recovered");
    fireEvent.change(screen.getByLabelText(/Point in time/), {
      target: { value: "2026-06-01T12:00" },
    });
    expect(
      screen.getByRole("button", { name: "Start recovery" }),
    ).toBeDisabled();
    expect(screen.getByRole("alert")).toHaveTextContent(
      "earliest restore point",
    );
    expect(screen.getByLabelText(/Point in time/)).toHaveAccessibleDescription(
      /^Leave empty to restore the latest .+ earliest restore point/,
    );
  });

  it("keeps the recovery dialog in place when recovery fails", async () => {
    recover.mockResolvedValue(null);
    const user = userEvent.setup();
    render(<RecoveryPanel id="dpg-source" status="available" />);

    await user.click(
      screen.getByRole("button", { name: "Restore to new instance" }),
    );
    await user.type(screen.getByLabelText("New database name"), "recovered");
    await user.click(screen.getByRole("button", { name: "Start recovery" }));

    expect(navigate).not.toHaveBeenCalled();
    expect(screen.getByRole("dialog")).toBeInTheDocument();
    expect(screen.getByLabelText("New database name")).toHaveValue("recovered");
  });

  // w8/258: a user can create more databases in an instance (w8/m155), and a
  // logical export dumps the primary one only. The panel says which.
  it("names the one database an export contains", () => {
    const { rerender } = render(
      <RecoveryPanel id="db" status="available" databaseName="shop" />,
    );
    expect(
      screen.getByText(
        "An export contains the database shop only. Other databases created in this instance are not included.",
      ),
    ).toBeInTheDocument();
    rerender(<RecoveryPanel id="db" status="available" />);
    expect(screen.queryByText(/An export contains the database/)).toBeNull();
  });

  // w3/130: Render's Recovery page disables Create export once storageUsed
  // passes 1 TiB (1099511627776 bytes) with Render's exact tooltip sentence.
  it("disables Create export with Render's reason when disk used exceeds 1 TiB", async () => {
    state.storageUsage = {
      storageUsedPercent: 75,
      storageUsed: String(EXPORT_MAX_STORAGE_USED_BYTES + 1),
      storageTotal: String(2 * EXPORT_MAX_STORAGE_USED_BYTES),
    };
    const user = userEvent.setup();
    render(<RecoveryPanel id="db" status="available" />);

    const button = screen.getByRole("button", { name: "Create export" });
    expect(button).toBeDisabled();
    await user.hover(button.parentElement!);
    expect(await screen.findByRole("tooltip")).toHaveTextContent(
      "Exports are disabled for databases exceeding 1TB disk used.",
    );
    await user.click(button);
    expect(createExport).not.toHaveBeenCalled();
  });

  it.each([
    ["unknown usage (null)", null],
    [
      "null storageUsed",
      {
        storageUsedPercent: null,
        storageUsed: null,
        storageTotal: String(2 * EXPORT_MAX_STORAGE_USED_BYTES),
      },
    ],
    [
      "usage below 1 TiB",
      {
        storageUsedPercent: 50,
        storageUsed: String(512 * 1024 ** 3),
        storageTotal: String(EXPORT_MAX_STORAGE_USED_BYTES),
      },
    ],
    [
      "usage equal to 1 TiB",
      {
        storageUsedPercent: 50,
        storageUsed: String(EXPORT_MAX_STORAGE_USED_BYTES),
        storageTotal: String(2 * EXPORT_MAX_STORAGE_USED_BYTES),
      },
    ],
  ])(
    "leaves Create export enabled with %s",
    async (_label, usage: DatabaseStorageUsage | null) => {
      state.storageUsage = usage;
      const user = userEvent.setup();
      render(<RecoveryPanel id="db" status="available" />);

      const button = screen.getByRole("button", { name: "Create export" });
      expect(button).toBeEnabled();
      await user.click(button);
      expect(createExport).toHaveBeenCalledTimes(1);
    },
  );
});

// w6/m732: Render's restore asks Copy Existing Settings. Yes restores with the
// source's plan and environment; No opens Customize Recovery, which offers
// only the source's plan and higher tiers (bex-api's recoveryPlans) and the
// workspace's environments, and restores with the choice.
describe("RecoveryPanel Copy Existing Settings", () => {
  async function openRestore() {
    const user = userEvent.setup();
    render(<RecoveryPanel id="dpg-source" status="available" />);
    await user.click(
      screen.getByRole("button", { name: "Restore to new instance" }),
    );
    await user.type(screen.getByLabelText("New database name"), "recovered");
    return user;
  }

  it("restores with the source's settings on Yes, the default", async () => {
    recover.mockResolvedValue("dpg-recovered-id");
    const user = await openRestore();

    expect(screen.getByRole("radio", { name: /^Yes/ })).toBeChecked();
    expect(
      screen.getByText(
        "The IP allow list is always copied from this database.",
      ),
    ).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Start recovery" }));

    expect(recover).toHaveBeenCalledWith({
      name: "recovered",
      targetTime: undefined,
    });
  });

  // w3-routine/344: Enter is a press of the step's own button.
  it.each(["New database name", "Point in time (optional)"])(
    "restores once by Enter in %s",
    async (field) => {
      recover.mockResolvedValue(null);
      const user = await openRestore();
      await user.type(screen.getByLabelText(field), "{Enter}");
      expect(recover).toHaveBeenCalledExactlyOnceWith({
        name: "recovered",
        targetTime: undefined,
      });
    },
  );

  it("opens Customize Recovery by Enter on No, and nothing without a name", async () => {
    const user = await openRestore();
    await user.click(screen.getByRole("radio", { name: /^No/ }));
    const name = screen.getByLabelText("New database name");
    await user.clear(name);
    await user.type(name, "{Enter}");
    expect(name).toBeInTheDocument();
    await user.type(name, "recovered{Enter}");
    expect(
      screen.getByRole("heading", { name: "Customize recovery" }),
    ).toBeInTheDocument();
    expect(recover).not.toHaveBeenCalled();
  });

  it("opens Customize Recovery on No, offering no plan below the source's", async () => {
    const user = await openRestore();

    await user.click(screen.getByRole("radio", { name: /^No/ }));
    expect(
      screen.queryByRole("button", { name: "Start recovery" }),
    ).not.toBeInTheDocument();
    await user.click(
      screen.getByRole("button", { name: "Customize recovery" }),
    );

    expect(
      screen.getByRole("heading", { name: "Customize recovery" }),
    ).toBeInTheDocument();
    const plans = screen.getByRole("radiogroup", { name: "Plan" });
    expect(
      within(plans)
        .getAllByRole("radio")
        .map((row) => row.textContent),
    ).toEqual([
      expect.stringContaining("Basic 1GB"),
      expect.stringContaining("1c-2g"),
      expect.stringContaining("Pro 4GB"),
    ]);
    expect(
      within(plans).getByRole("radio", { name: /Basic 1GB/ }),
    ).toHaveAttribute("aria-checked", "true");
    expect(screen.getByRole("combobox", { name: "Project" })).toHaveTextContent(
      "Shop",
    );
    expect(
      screen.getByRole("combobox", { name: "Environment" }),
    ).toHaveTextContent("Production");
  });

  it("restores with a higher plan and another project's environment", async () => {
    recover.mockResolvedValue("dpg-recovered-id");
    const user = await openRestore();
    await user.click(screen.getByRole("radio", { name: /^No/ }));
    await user.click(
      screen.getByRole("button", { name: "Customize recovery" }),
    );

    await user.click(screen.getByRole("radio", { name: /Pro 4GB/ }));
    await user.click(screen.getByRole("combobox", { name: "Project" }));
    await user.click(screen.getByRole("option", { name: "Tools" }));
    // Another project asks for one of its environments before it restores.
    const start = screen.getByRole("button", { name: "Start recovery" });
    expect(start).toBeDisabled();
    await user.click(screen.getByRole("combobox", { name: "Environment" }));
    expect(screen.getByRole("option", { name: /Locked/ })).toHaveAttribute(
      "aria-disabled",
      "true",
    );
    await user.click(screen.getByRole("option", { name: "Dev" }));
    await user.click(start);

    expect(recover).toHaveBeenCalledWith({
      name: "recovered",
      targetTime: undefined,
      plan: "pro-4gb",
      environmentId: "evm-dev",
    });
    expect(navigate).toHaveBeenCalledWith({
      to: "/databases/$databaseId",
      params: { databaseId: "dpg-recovered-id" },
    });
  });

  it("keeps a source outside any project there when no environment exists", async () => {
    recover.mockResolvedValue("dpg-recovered-id");
    customize.source = {
      id: "dpg-source",
      plan: "1c-2g",
      projectId: null,
      environmentId: null,
    };
    customize.projects = [];
    customize.environments = [];
    const user = await openRestore();
    await user.click(screen.getByRole("radio", { name: /^No/ }));
    await user.click(
      screen.getByRole("button", { name: "Customize recovery" }),
    );

    expect(screen.getByRole("combobox", { name: "Project" })).toHaveTextContent(
      "No project",
    );
    expect(
      screen.getByRole("combobox", { name: "Environment" }),
    ).toBeDisabled();
    const plans = screen.getByRole("radiogroup", { name: "Plan" });
    expect(within(plans).getByRole("radio", { name: /1c-2g/ })).toHaveAttribute(
      "aria-checked",
      "true",
    );
    await user.click(screen.getByRole("button", { name: "Start recovery" }));

    expect(recover).toHaveBeenCalledWith({
      name: "recovered",
      targetTime: undefined,
      plan: "1c-2g",
    });
  });

  // w3-routine/344
  it("restores once by Enter in the Datadog key", async () => {
    recover.mockResolvedValue(null);
    const user = await openRestore();
    await user.click(screen.getByRole("radio", { name: /^No/ }));
    await user.click(
      screen.getByRole("button", { name: "Customize recovery" }),
    );
    await user.type(screen.getByLabelText("Datadog API Key"), "dd-new{Enter}");
    expect(recover).toHaveBeenCalledExactlyOnceWith(
      expect.objectContaining({ datadogApiKey: "dd-new" }),
    );
  });

  // w6/m1098: Render's recovery form takes its create form's Datadog API Key
  // and Datadog Region. A key goes with the region, which starts at the
  // source's; Yes, and No with the key left empty, send neither, so the copy
  // keeps the source's (the tests above).
  it("restores with a new Datadog key and region", async () => {
    recover.mockResolvedValue("dpg-recovered-id");
    customize.source = { ...customize.source!, datadogSite: "EU1" };
    const user = await openRestore();
    await user.click(screen.getByRole("radio", { name: /^No/ }));
    await user.click(
      screen.getByRole("button", { name: "Customize recovery" }),
    );

    const region = screen.getByRole("combobox", { name: "Datadog Region" });
    expect(region).toHaveTextContent("EU");
    expect(
      screen.getByText(
        "Leave empty to copy this database's Datadog API key and region.",
      ),
    ).toBeInTheDocument();
    await user.type(screen.getByLabelText("Datadog API Key"), "dd-new");
    await user.click(region);
    await user.click(screen.getByRole("option", { name: "US3" }));
    await user.click(screen.getByRole("button", { name: "Start recovery" }));

    expect(recover).toHaveBeenCalledWith({
      name: "recovered",
      targetTime: undefined,
      plan: "basic-1gb",
      datadogApiKey: "dd-new",
      datadogSite: "US3",
    });
  });

  it("goes back to the first step with the name kept", async () => {
    const user = await openRestore();
    await user.click(screen.getByRole("radio", { name: /^No/ }));
    await user.click(
      screen.getByRole("button", { name: "Customize recovery" }),
    );
    await user.click(screen.getByRole("button", { name: "Back" }));

    expect(screen.getByLabelText("New database name")).toHaveValue("recovered");
    expect(screen.getByRole("radio", { name: /^No/ })).toBeChecked();
    expect(recover).not.toHaveBeenCalled();
  });

  // w5/m1057 t004: keeping the source's own environment omits environmentId so
  // users without projects.move can still customize the recovery plan within
  // the same environment, while selecting a different environment sends it.
  it("omits environmentId when the source's environment is unchanged", async () => {
    recover.mockResolvedValue("dpg-recovered-id");
    const user = await openRestore();
    await user.click(screen.getByRole("radio", { name: /^No/ }));
    await user.click(
      screen.getByRole("button", { name: "Customize recovery" }),
    );

    await user.click(screen.getByRole("radio", { name: /Pro 4GB/ }));
    await user.click(screen.getByRole("button", { name: "Start recovery" }));

    expect(recover).toHaveBeenCalledWith({
      name: "recovered",
      targetTime: undefined,
      plan: "pro-4gb",
    });
    const callArg = recover.mock.calls[0]?.[0] as Record<string, unknown>;
    expect("environmentId" in callArg).toBe(false);
  });

  it("omits environmentId when switching environments and returning to the source's", async () => {
    recover.mockResolvedValue("dpg-recovered-id");
    const user = await openRestore();
    await user.click(screen.getByRole("radio", { name: /^No/ }));
    await user.click(
      screen.getByRole("button", { name: "Customize recovery" }),
    );

    await user.click(screen.getByRole("combobox", { name: "Environment" }));
    await user.click(screen.getByRole("option", { name: "Staging" }));
    await user.click(screen.getByRole("combobox", { name: "Environment" }));
    await user.click(screen.getByRole("option", { name: "Production" }));
    await user.click(screen.getByRole("button", { name: "Start recovery" }));

    expect(recover).toHaveBeenCalledWith({
      name: "recovered",
      targetTime: undefined,
      plan: "basic-1gb",
    });
    const callArg = recover.mock.calls[0]?.[0] as Record<string, unknown>;
    expect("environmentId" in callArg).toBe(false);
  });

  it("sends environmentId when choosing a different environment in the same project", async () => {
    recover.mockResolvedValue("dpg-recovered-id");
    const user = await openRestore();
    await user.click(screen.getByRole("radio", { name: /^No/ }));
    await user.click(
      screen.getByRole("button", { name: "Customize recovery" }),
    );

    await user.click(screen.getByRole("combobox", { name: "Environment" }));
    await user.click(screen.getByRole("option", { name: "Staging" }));
    await user.click(screen.getByRole("button", { name: "Start recovery" }));

    expect(recover).toHaveBeenCalledWith({
      name: "recovered",
      targetTime: undefined,
      plan: "basic-1gb",
      environmentId: "evm-staging",
    });
  });

  // w6/512: bex-api asks an Admin for a protected environment alone, so a
  // Developer recovers out of an isolated one, and into another isolated one.
  it("offers a Developer every environment that is not protected", async () => {
    recover.mockResolvedValue("dpg-recovered-id");
    customize.environments = [
      ["evm-production", "Production", "unprotected", true],
      ["evm-staging", "Staging", "unprotected", false],
      ["evm-canary", "Canary", "unprotected", true],
      ["evm-locked", "Locked", "protected", false],
      ["evm-vault", "Vault", "protected", true],
    ].map(([id, name, protectedStatus, isolated]) => ({
      id: String(id),
      projectId: "prj-shop",
      name: String(name),
      protectedStatus: String(protectedStatus),
      networkIsolationEnabled: isolated === true,
    }));
    const user = await openRestore();
    await user.click(screen.getByRole("radio", { name: /^No/ }));
    await user.click(
      screen.getByRole("button", { name: "Customize recovery" }),
    );

    await user.click(screen.getByRole("combobox", { name: "Environment" }));
    expect(
      screen
        .getAllByRole("option")
        .filter((option) => option.getAttribute("aria-disabled") !== "true")
        .map((option) => option.textContent),
    ).toEqual(["Production", "Staging", "Canary"]);
    await user.click(screen.getByRole("option", { name: "Canary" }));
    await user.click(screen.getByRole("button", { name: "Start recovery" }));

    expect(recover).toHaveBeenCalledWith({
      name: "recovered",
      targetTime: undefined,
      plan: "basic-1gb",
      environmentId: "evm-canary",
    });
  });

  it("sends environmentId when moving an ungrouped source into a project environment", async () => {
    recover.mockResolvedValue("dpg-recovered-id");
    customize.source = {
      id: "dpg-source",
      plan: "basic-1gb",
      projectId: null,
      environmentId: null,
    };
    const user = await openRestore();
    await user.click(screen.getByRole("radio", { name: /^No/ }));
    await user.click(
      screen.getByRole("button", { name: "Customize recovery" }),
    );

    await user.click(screen.getByRole("combobox", { name: "Project" }));
    await user.click(screen.getByRole("option", { name: "Shop" }));
    await user.click(screen.getByRole("combobox", { name: "Environment" }));
    await user.click(screen.getByRole("option", { name: "Production" }));
    await user.click(screen.getByRole("button", { name: "Start recovery" }));

    expect(recover).toHaveBeenCalledWith({
      name: "recovered",
      targetTime: undefined,
      plan: "basic-1gb",
      environmentId: "evm-production",
    });
  });
});
