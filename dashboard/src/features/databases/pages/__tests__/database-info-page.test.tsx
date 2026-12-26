import { useState } from "react";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { DatabaseInfoPage } from "@/features/databases/pages/database-info-page";
import type { DatabaseDetailView } from "@/features/databases/types";

const detailState = vi.hoisted(() => ({
  database: null as unknown as DatabaseDetailView,
  refetch: vi.fn(),
}));

vi.mock("@tanstack/react-router", () => ({
  useNavigate: () => vi.fn(),
  useRouter: () => ({ invalidate: vi.fn() }),
}));
vi.mock("@/common/components/deferred-mount", () => ({
  DeferredMount: ({ children }: { children: React.ReactNode }) => (
    <>{children}</>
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
  ConnectionInfoPanel: ({ id }: { id: string }) => {
    const [revealed, setRevealed] = useState(false);
    return (
      <div data-testid="connection-info" data-id={id}>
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
