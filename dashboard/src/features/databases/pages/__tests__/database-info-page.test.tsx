import { useState } from "react";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { DatabaseInfoPage } from "@/features/databases/pages/database-info-page";
import type { DatabaseDetailView } from "@/features/databases/types";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { mockCapabilities } from "@/test/mocks/capabilities";

const detailState = vi.hoisted(() => ({
  database: null as unknown as DatabaseDetailView,
  refetch: vi.fn(),
}));

vi.mock("@tanstack/react-router", () => ({
  useNavigate: () => vi.fn(),
  useRouter: () => ({ invalidate: vi.fn() }),
}));
vi.mock("@/common/components/deferred-mount", () => ({
  DeferredMount: ({
    children,
    className,
  }: {
    children: React.ReactNode;
    className?: string;
  }) => (
    <div data-testid="deferred" className={className}>
      {children}
    </div>
  ),
}));
vi.mock("@/features/databases/lib/database-detail", () => ({
  useDatabaseDetail: () => ({
    database: detailState.database,
    refetch: detailState.refetch,
    lifecycle: { pending: null, run: vi.fn() },
  }),
}));
vi.mock("@/features/databases/lib/database-pages", () => ({
  useMovedAnchorRedirect: () => {},
}));
vi.mock("@/features/databases/components/database-metadata-card", () => ({
  DatabaseMetadataCard: ({ database }: { database: DatabaseDetailView }) => (
    <div data-testid="meta-user">
      {database.defaultUser ?? database.databaseUser}
    </div>
  ),
}));
vi.mock("@/features/databases/components/connection-info-panel", () => ({
  // Stateful stand-in: local revealed state must reset when the page remounts
  // ConnectionInfoPanel on a defaultUser rotation (w5/m1056).
  ConnectionInfoPanel: ({
    id,
    isPublic,
  }: {
    id: string;
    isPublic: boolean;
  }) => {
    const [revealed, setRevealed] = useState(false);
    return (
      <div data-testid="connection-info" data-id={id} data-public={isPublic}>
        {revealed ? (
          <span>revealed-secret</span>
        ) : (
          <button type="button" onClick={() => setRevealed(true)}>
            Reveal
          </button>
        )}
      </div>
    );
  },
}));
vi.mock("@/features/databases/components/database-credentials-card", () => ({
  DatabaseCredentialsCard: ({ onChanged }: { onChanged: () => void }) => (
    <button type="button" onClick={onChanged}>
      Rotate
    </button>
  ),
}));
vi.mock("@/features/databases/components/database-networking-card", () => ({
  DatabaseNetworkingCard: () => null,
}));
vi.mock(
  "@/features/observability/components/datastore-log-stream-sections",
  () => ({ DatastoreLogStreamSections: () => null }),
);
vi.mock("@/features/databases/components/sql-console", () => ({
  SQLConsole: () => <div data-testid="sql-console" />,
}));
vi.mock("@/features/databases/components/database-danger-actions", () => ({
  DatabaseDangerActions: () => <div data-testid="danger-actions" />,
}));

function makeDB(
  overrides: Partial<DatabaseDetailView> = {},
): DatabaseDetailView {
  return {
    id: "dpg-rot",
    name: "orders",
    status: "available",
    plan: "basic-1gb",
    version: "18",
    diskSizeGB: 10,
    createdAt: "2026-12-01T00:00:00Z",
    public: true,
    suspended: "not_suspended",
    databaseName: "orders",
    databaseUser: "orders_user",
    defaultUser: "orders_user",
    highAvailabilityEnabled: false,
    diskAutoscalingEnabled: false,
    poolerEnabled: false,
    readReplicas: [],
    externalHost: "dpg-rot.db.bex.co",
    backupsEnabled: true,
    ...overrides,
  };
}

beforeEach(() => {
  vi.mocked(useCapabilities).mockReturnValue(mockCapabilities());
  detailState.refetch.mockReset();
  detailState.database = makeDB();
});

// w5/m1056: rotating credentials updates database.defaultUser, which must
// remount ConnectionInfoPanel so stale pre-rotation credentials cannot be
// copied and a fresh Reveal is required, while a rename keeps revealed state.
describe("DatabaseInfoPage credential rotation remount", () => {
  it("remounts ConnectionInfoPanel when defaultUser changes and keeps it on rename", async () => {
    const user = userEvent.setup();
    const { rerender } = render(<DatabaseInfoPage />);

    expect(screen.getByTestId("meta-user")).toHaveTextContent("orders_user");
    await user.click(screen.getByRole("button", { name: "Reveal" }));
    expect(screen.getByText("revealed-secret")).toBeInTheDocument();

    // A rotation in Credential Rotation re-reads the page's database.
    await user.click(await screen.findByRole("button", { name: "Rotate" }));
    expect(detailState.refetch).toHaveBeenCalledOnce();

    // Renaming the database preserves the revealed snapshot.
    detailState.database = makeDB({ name: "orders-renamed" });
    rerender(<DatabaseInfoPage />);
    expect(screen.getByText("revealed-secret")).toBeInTheDocument();

    // Rotating the default credential refreshes metadata and remounts
    // ConnectionInfoPanel so a fresh Reveal is required.
    detailState.database = makeDB({
      name: "orders-renamed",
      defaultUser: "orders_user_rot2",
    });
    rerender(<DatabaseInfoPage />);
    expect(screen.getByTestId("meta-user")).toHaveTextContent(
      "orders_user_rot2",
    );
    expect(screen.queryByText("revealed-secret")).not.toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Reveal" })).toBeInTheDocument();
  });
});

// w3-routine/288: the card itself says external traffic is not allowed while
// no IP rule admits any, so an access change keeps it revealed.
describe("DatabaseInfoPage access changes", () => {
  it("tells a revealed Connections card when external access opens and closes", async () => {
    const user = userEvent.setup();
    detailState.database = makeDB({ public: false });
    const { rerender } = render(<DatabaseInfoPage />);
    const card = () => screen.getByTestId("connection-info");
    expect(card()).toHaveAttribute("data-public", "false");
    await user.click(screen.getByRole("button", { name: "Reveal" }));

    for (const isPublic of [true, false]) {
      detailState.database = makeDB({ public: isPublic });
      rerender(<DatabaseInfoPage />);
      expect(card()).toHaveAttribute("data-public", String(isPublic));
      expect(screen.getByText("revealed-secret")).toBeInTheDocument();
    }
  });
});

// w6/448: a card that cannot be used is a title, or a title and one line, so a
// slot kept at the full card's height would leave a gap until it mounts.
describe("DatabaseInfoPage reserves for the credentials and Networking cards", () => {
  const FULL = [
    "[--credentials-reserve:379px] sm:[--credentials-reserve:359px] min-[65.375rem]:[--credentials-reserve:222px]",
    "[--networking-reserve:890px] sm:[--networking-reserve:588px]",
  ];
  const reserves = () =>
    screen
      .getAllByTestId("deferred")
      .slice(0, 2)
      .map((slot) => slot.className);

  it("reserves the full cards for a member who may use them", () => {
    render(<DatabaseInfoPage />);
    expect(reserves()).toEqual(FULL);
  });

  it("reserves the notice while the database is suspended, and the rules in full", () => {
    detailState.database = makeDB({ suspended: "suspended" });
    render(<DatabaseInfoPage />);
    expect(reserves()).toEqual(["[--credentials-reserve:124px]", FULL[1]]);
  });

  it("reserves two locked cards for a Viewer", () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "VIEWER", canCreate: false }),
    );
    render(<DatabaseInfoPage />);
    expect(reserves()).toEqual([
      "[--credentials-reserve:62px]",
      "[--networking-reserve:62px]",
    ]);
  });
});
