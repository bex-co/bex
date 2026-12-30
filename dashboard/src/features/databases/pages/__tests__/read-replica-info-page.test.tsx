import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { DatabaseInfoPage } from "@/features/databases/pages/database-info-page";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { mockCapabilities } from "@/test/mocks/capabilities";
import type { DatabaseDetailView } from "@/features/databases/types";

// w6/m1158: a read replica's Info, as Render draws a replica's: General,
// Postgres Instance, Connections, its Log Stream section and the delete card
// with Delete Replica and Restart Replica. bex-api deletes a replica by
// dropping it from its Postgres's replica set and restarts it alone.

const { mutate, navigate, run, primary, replica } = vi.hoisted(() => ({
  mutate: vi.fn(),
  navigate: vi.fn(),
  run: vi.fn(),
  primary: { current: null as unknown },
  replica: { current: null as unknown },
}));

vi.mock("@tanstack/react-router", () => ({
  useNavigate: () => navigate,
  useRouter: () => ({ invalidate: vi.fn() }),
}));
vi.mock("@apollo/client/react", () => ({
  useMutation: () => [mutate, { loading: false }],
}));
vi.mock("sonner", () => ({ toast: { success: vi.fn(), error: vi.fn() } }));
vi.mock("@/features/databases/lib/database-pages", () => ({
  useMovedAnchorRedirect: () => {},
}));
vi.mock("@/features/databases/hooks/use-database", () => ({
  useDatabase: () => ({ database: primary.current, loading: false }),
}));
vi.mock("@/features/databases/hooks/use-database-instance-types", () => ({
  useDatabaseInstanceTypes: () => ({
    instanceTypes: [
      {
        id: "basic-1gb",
        name: "Basic 1 GB",
        cpu: "500m",
        memory: "1Gi",
        storageGB: 10,
      },
    ],
  }),
}));
vi.mock("@/features/databases/components/database-metadata-card", () => ({
  DatabaseMetadataCard: ({ primaryName }: { primaryName?: string }) => (
    <div data-testid="general">{primaryName}</div>
  ),
}));
vi.mock("@/features/databases/components/connection-info-panel", () => ({
  ConnectionInfoPanel: ({
    id,
    isPublic,
  }: {
    id: string;
    isPublic: boolean;
  }) => <div data-testid="connections" data-id={id} data-public={isPublic} />,
}));
vi.mock(
  "@/features/observability/components/datastore-log-stream-sections",
  () => ({
    DatastoreLogStreamSections: ({
      id,
      inheritFrom,
    }: {
      id: string;
      inheritFrom?: string;
    }) => <div data-testid="log-stream" data-id={id} data-from={inheritFrom} />,
  }),
);
vi.mock("@/features/databases/lib/database-detail", () => ({
  useDatabaseDetail: () => ({
    database: replica.current,
    refetch: vi.fn(),
    lifecycle: { pending: null, run },
  }),
}));

const BASE: DatabaseDetailView = {
  id: "dpg-shop",
  name: "shop",
  status: "available",
  plan: "basic-1gb",
  version: "18",
  diskSizeGB: 15,
  createdAt: null,
  public: true,
  suspended: "not_suspended",
  databaseName: "shop",
  databaseUser: "shop_user",
  highAvailabilityEnabled: false,
  diskAutoscalingEnabled: false,
  poolerEnabled: false,
  readReplicas: [],
  externalHost: null,
  backupsEnabled: true,
};

const REPLICA: DatabaseDetailView = {
  ...BASE,
  id: "dpg-shop-ro-reports",
  name: "reports",
  primaryPostgresId: "dpg-shop",
};

beforeEach(() => {
  mutate.mockReset().mockResolvedValue({ data: {} });
  navigate.mockReset();
  run.mockReset().mockResolvedValue({ status: "success" });
  replica.current = REPLICA;
  primary.current = {
    ...BASE,
    readReplicas: [
      { name: "reports", connectionInfo: null },
      { name: "analytics", connectionInfo: null },
    ],
  };
  vi.mocked(useCapabilities).mockReturnValue(mockCapabilities());
});

describe("a read replica's Info (w6/m1158)", () => {
  it("draws Render's replica cards for the replica's own id", () => {
    render(<DatabaseInfoPage />);
    expect(screen.getByTestId("general")).toHaveTextContent("shop");
    expect(screen.getByTestId("connections")).toHaveAttribute(
      "data-id",
      "dpg-shop-ro-reports",
    );
    const stream = screen.getByTestId("log-stream");
    expect(stream).toHaveAttribute("data-id", "dpg-shop-ro-reports");
    expect(stream).toHaveAttribute("data-from", "dpg-shop");

    const instance = document.getElementById("postgres-instance")!;
    expect(within(instance).getByText("Postgres Instance")).toBeVisible();
    expect(within(instance).getByText("Compute Plan")).toBeVisible();
    expect(within(instance).getByText("Basic 1 GB")).toBeVisible();
    expect(within(instance).getByText("15 GB Storage")).toBeVisible();
    expect(
      within(instance).getByText(
        "Replicas track their primary database's compute plan. If you want to upgrade a replica, upgrade the primary.",
      ),
    ).toBeVisible();

    // No primary-only cards: Render's replica has no Credential Rotation and
    // no Networking (w6/m1096).
    for (const id of ["credential-rotation", "networking", "sql-console"]) {
      expect(document.getElementById(id)).toBeNull();
    }
    expect(screen.queryByRole("button", { name: /Suspend/ })).toBeNull();
  });

  // bex-api answers the Postgres's `public` on its replica, whose IP rules are
  // the Postgres's. An access change keeps the card mounted (w3-routine/288).
  it("tells the Connections card when its Postgres's external access opens and closes", () => {
    const { rerender } = render(<DatabaseInfoPage />);
    const card = screen.getByTestId("connections");
    for (const isPublic of [false, true]) {
      replica.current = { ...REPLICA, public: isPublic };
      rerender(<DatabaseInfoPage />);
      expect(screen.getByTestId("connections")).toBe(card);
      expect(card).toHaveAttribute("data-public", String(isPublic));
    }
  });

  it("deletes the replica by dropping it from its Postgres's set, then opens the Postgres", async () => {
    const user = userEvent.setup();
    render(<DatabaseInfoPage />);
    await user.click(screen.getByRole("button", { name: "Delete Replica" }));
    const dialog = screen.getByRole("alertdialog", { name: "Delete Replica" });
    const confirm = within(dialog).getByRole("button", {
      name: "Delete Replica",
    });
    expect(confirm).toBeDisabled();
    await user.keyboard("sudo delete database report{Enter}");
    expect(mutate).not.toHaveBeenCalled();

    // Render's command, for a replica too (w6/522).
    await user.keyboard("s");
    await user.click(confirm);
    expect(mutate).toHaveBeenCalledExactlyOnceWith({
      variables: { id: "dpg-shop", readReplicas: [{ name: "analytics" }] },
    });
    expect(navigate).toHaveBeenCalledWith({
      to: "/databases/$databaseId/info",
      params: { databaseId: "dpg-shop" },
      replace: true,
    });
  });

  it("stays on the page when the delete is refused", async () => {
    mutate.mockRejectedValueOnce(new Error("refused"));
    const user = userEvent.setup();
    render(<DatabaseInfoPage />);
    await user.click(screen.getByRole("button", { name: "Delete Replica" }));
    await user.keyboard("sudo delete database reports{Enter}");
    expect(mutate).toHaveBeenCalledOnce();
    expect(navigate).not.toHaveBeenCalled();
  });

  it("holds Delete Replica until its Postgres's replica set is read", () => {
    primary.current = null;
    render(<DatabaseInfoPage />);
    expect(
      screen.getByRole("button", { name: "Delete Replica" }),
    ).toBeDisabled();
  });

  it("restarts the replica alone after a confirmation", async () => {
    const user = userEvent.setup();
    render(<DatabaseInfoPage />);
    await user.click(screen.getByRole("button", { name: "Restart Replica" }));
    const dialog = screen.getByRole("alertdialog");
    expect(
      within(dialog).getByText(
        "Your replica will be unavailable for a few minutes while it restarts.",
      ),
    ).toBeVisible();
    await user.click(
      within(dialog).getByRole("button", { name: "Restart Replica" }),
    );
    expect(run).toHaveBeenCalledWith("restart", REPLICA);
  });

  it("holds both actions for a role that may not take them", () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ canCreate: false, canOperate: false }),
    );
    render(<DatabaseInfoPage />);
    expect(
      screen.getByRole("button", { name: "Delete Replica" }),
    ).toBeDisabled();
    expect(
      screen.getByRole("button", { name: "Restart Replica" }),
    ).toBeDisabled();
  });
});
