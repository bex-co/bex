import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { DatabaseMetadataCard } from "@/features/databases/components/database-metadata-card";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { mockCapabilities } from "@/test/mocks/capabilities";
import { codedGraphQLError } from "@/test/mocks/apollo";
import type { DatabaseDetailView } from "@/features/databases/types";

const mutate = vi.hoisted(() => vi.fn());

// Only the connection-pool toggle writes through Apollo here.
vi.mock("@apollo/client/react", () => ({
  useMutation: () => [mutate, { loading: false }],
}));
vi.mock("@/features/databases/hooks/use-database-instance-types", () => ({
  useDatabaseInstanceTypes: () => ({
    instanceTypes: [
      { id: "free", name: "Free", supportsConnectionPooling: false },
      { id: "basic-1gb", name: "Basic 1 GB", supportsConnectionPooling: true },
    ],
  }),
}));
// The General card's other fields own their hooks and their own tests.
vi.mock("@/features/databases/components/database-name-row", () => ({
  DatabaseNameRow: () => null,
}));
vi.mock("@/features/databases/components/database-upgrade-notices", () => ({
  DatabaseVersionValue: () => null,
}));
vi.mock("@/features/databases/components/database-read-replicas", () => ({
  DatabaseReadReplicas: () => null,
  DatabasePrimaryField: () => null,
}));

beforeEach(() => {
  mutate.mockReset().mockResolvedValue({ data: {} });
  vi.mocked(useCapabilities).mockReturnValue(mockCapabilities());
});

function db(overrides: Partial<DatabaseDetailView> = {}): DatabaseDetailView {
  return {
    id: "dpg-source",
    name: "shop",
    status: "available",
    plan: "basic-1gb",
    version: "18",
    diskSizeGB: 16,
    createdAt: null,
    public: false,
    suspended: "not_suspended",
    databaseName: "shop",
    databaseUser: "shop_user",
    highAvailabilityEnabled: false,
    diskAutoscalingEnabled: false,
    poolerEnabled: false,
    readReplicas: [],
    externalHost: null,
    backupsEnabled: false,
    ...overrides,
  };
}

function renderGeneral(
  overrides: Partial<DatabaseDetailView> = {},
  onChanged = vi.fn(),
) {
  return render(
    <DatabaseMetadataCard
      database={db(overrides)}
      onRenamed={vi.fn()}
      onChanged={onChanged}
    />,
  );
}

const poolSwitch = () =>
  screen.getByRole("switch", { name: "Connection pool" });

// w2/m307, w6/m1096: Render's Info > General > Connection Pool. The switch is
// the General card's, and either direction asks for Render's command first
// (w6/491) and the confirm button says what it does. Unlike Render's, neither restarts the database or fails
// over (w6/m1093): bex only creates or deletes PgBouncer, so neither dialog
// may ask for downtime that never comes.
describe("General's Connection Pool switch", () => {
  it("turns pooling on from the General card after a confirmation", async () => {
    const onChanged = vi.fn();
    const user = userEvent.setup();
    renderGeneral({}, onChanged);
    const card = poolSwitch().closest('[data-slot="card"]') as HTMLElement;
    expect(
      within(card).getByText("General", {
        selector: '[data-slot="card-title"]',
      }),
    ).toBeInTheDocument();
    expect(
      within(card).getByText(
        "Run a connection pool (PgBouncer) alongside your instance. Its pooled connection strings are under Connections.",
      ),
    ).toBeInTheDocument();
    expect(poolSwitch()).not.toBeChecked();
    await user.click(poolSwitch());
    expect(mutate).not.toHaveBeenCalled();

    const dialog = screen.getByRole("alertdialog", {
      name: "Enable connection pool",
    });
    expect(dialog).toHaveTextContent(
      "Direct connections are unaffected, and existing clients keep using them until you switch them to a pooled connection string. The pooled connection strings appear under Connections once PgBouncer is ready.",
    );

    const field = within(dialog).getByLabelText("Sudo Command");
    const confirm = within(dialog).getByRole("button", {
      name: "Enable connection pool",
    });
    await user.type(field, "sudo disable connection pool{Enter}");
    expect(confirm).toBeDisabled();
    await user.click(confirm);
    expect(mutate).not.toHaveBeenCalled();

    await user.clear(field);
    await user.type(field, "sudo enable connection pool{Enter}{Enter}");
    expect(mutate).toHaveBeenCalledExactlyOnceWith({
      variables: { id: "dpg-source", connectionPool: "pgbouncer" },
    });
    expect(onChanged).toHaveBeenCalledOnce();
    expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
  });

  it.each([
    { poolerEnabled: false, highAvailabilityEnabled: false },
    { poolerEnabled: false, highAvailabilityEnabled: true },
    { poolerEnabled: true, highAvailabilityEnabled: false },
    { poolerEnabled: true, highAvailabilityEnabled: true },
  ])(
    "promises no restart, downtime or failover (pooler on: $poolerEnabled, HA: $highAvailabilityEnabled)",
    async (state) => {
      const user = userEvent.setup();
      renderGeneral(state);
      await user.click(poolSwitch());
      const dialog = screen.getByRole("alertdialog");
      expect(dialog).toHaveTextContent("Direct connections are unaffected");
      expect(dialog).not.toHaveTextContent(
        /restart|downtime|fail(s|ing)? ?over|standby/i,
      );
    },
  );

  it("turns pooling off with its own confirmation", async () => {
    const onChanged = vi.fn();
    const user = userEvent.setup();
    renderGeneral({ poolerEnabled: true }, onChanged);
    expect(poolSwitch()).toBeChecked();
    await user.click(poolSwitch());

    const dialog = screen.getByRole("alertdialog", {
      name: "Disable connection pool",
    });
    expect(dialog).toHaveTextContent(
      "The pooled connection strings stop working, so switch any client that uses them to a direct connection string first.",
    );
    const confirm = within(dialog).getByRole("button", {
      name: "Disable connection pool",
    });
    await user.click(confirm);
    expect(mutate).not.toHaveBeenCalled();
    await user.type(
      within(dialog).getByRole("textbox"),
      "sudo disable connection pool",
    );
    await user.click(confirm);
    expect(mutate).toHaveBeenCalledExactlyOnceWith({
      variables: { id: "dpg-source", connectionPool: "none" },
    });
    expect(onChanged).toHaveBeenCalledOnce();
  });

  it("keeps the switch off and disabled on a free plan, and says why", () => {
    renderGeneral({ plan: "free" });
    expect(poolSwitch()).toBeDisabled();
    expect(poolSwitch()).not.toBeChecked();
    expect(
      screen.getByText(/This plan does not support connection pooling/),
    ).toBeVisible();
  });

  // A pooler left on a free plan can still be turned off, as bex-api allows.
  it("lets a pooler left on a free plan be turned off", () => {
    renderGeneral({ plan: "free", poolerEnabled: true });
    expect(poolSwitch()).toBeEnabled();
    expect(
      screen.queryByText(/This plan does not support connection pooling/),
    ).not.toBeInTheDocument();
  });

  // w6/m1158: a replica's switch mirrors its primary's setting, read only,
  // with Render's tooltip.
  it("shows a read replica its primary's setting, disabled, with Render's reason", async () => {
    const user = userEvent.setup();
    renderGeneral({
      id: "dpg-source-ro-reports",
      primaryPostgresId: "dpg-source",
      poolerEnabled: true,
    });
    expect(poolSwitch()).toBeChecked();
    expect(poolSwitch()).toBeDisabled();
    await user.hover(poolSwitch().parentElement!);
    expect(
      (
        await screen.findAllByText(
          "Replicas mirror the primary database's setting. Change the primary to change this replica.",
        )
      ).length,
    ).toBeGreaterThan(0);
  });

  // The pooler is a setting PATCH /v1/postgres changes: can_create, so a
  // Contributor, who keeps can_operate, is held (w9/m619).
  it("disables the switch for a contributor, who cannot change settings", () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "CONTRIBUTOR", canCreate: false }),
    );
    renderGeneral();
    expect(poolSwitch()).toBeDisabled();
  });

  it("keeps the confirmation open and does not refetch when the API refuses", async () => {
    mutate.mockRejectedValueOnce(
      codedGraphQLError("POSTGRES_CONNECTION_POOL_PLAN_UNSUPPORTED"),
    );
    const onChanged = vi.fn();
    const user = userEvent.setup();
    renderGeneral({}, onChanged);
    await user.click(poolSwitch());
    const field = screen.getByLabelText("Sudo Command");
    await user.type(field, "sudo enable connection pool{Enter}");
    expect(mutate).toHaveBeenCalledOnce();
    expect(onChanged).not.toHaveBeenCalled();
    // The command stays for another try, and Cancel empties it.
    expect(
      screen.getByRole("button", { name: "Enable connection pool" }),
    ).toBeEnabled();
    await user.click(screen.getByRole("button", { name: "Cancel" }));
    expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
    await user.click(poolSwitch());
    expect(screen.getByLabelText("Sudo Command")).toHaveValue("");
  });
});
