import { afterEach, describe, it, expect, vi } from "vitest";
import { render, screen } from "@testing-library/react";
import i18n, { ensureLanguage } from "@/i18n/init";
import type { DatabaseDetailView } from "@/features/databases/types";

// The card reaches Apollo only through the instance-type catalog; the name row
// and the version control own their own hooks and their own tests, so both are
// stubbed at the module boundary (the pattern the route test uses).
vi.mock("@/features/databases/hooks/use-database-instance-types", () => ({
  useDatabaseInstanceTypes: () => ({
    instanceTypes: [
      {
        id: "basic-1gb",
        name: "Basic 1 GB",
        cpu: "0.5",
        memory: "1 GB",
        storageGB: 16,
      },
    ],
    loading: false,
    error: undefined,
  }),
}));
vi.mock("@/features/databases/components/database-name-row", () => ({
  DatabaseNameRow: ({ database }: { database: { name: string } }) => (
    <div data-testid="name-row">{database.name}</div>
  ),
}));
vi.mock("@/features/databases/components/database-upgrade-notices", () => ({
  DatabaseVersionValue: () => <div data-testid="version-control" />,
}));
// The read-replica field owns its mutation and its own tests
// (database-read-replicas.test.tsx).
vi.mock("@/features/databases/components/database-read-replicas", () => ({
  DatabaseReadReplicas: () => <div data-testid="read-replicas" />,
  DatabasePrimaryField: ({ id, name }: { id: string; name?: string }) => (
    <div data-testid="primary">{`${name}:${id}`}</div>
  ),
}));
// So does the Connection Pool switch (database-connection-pool-field.test.tsx).
vi.mock(
  "@/features/databases/components/database-connection-pool-field",
  () => ({
    DatabaseConnectionPoolField: () => <div data-testid="connection-pool" />,
  }),
);
// And the Datadog API Key switch (database-datadog.test.tsx).
vi.mock("@/features/databases/components/database-datadog", () => ({
  DatabaseDatadogField: () => <div data-testid="datadog" />,
}));

import { DatabaseMetadataCard } from "@/features/databases/components/database-metadata-card";

function db(overrides: Partial<DatabaseDetailView> = {}): DatabaseDetailView {
  return {
    id: "dpg-orders",
    name: "orders",
    status: "available",
    plan: "basic-1gb",
    version: "16",
    diskSizeGB: 16,
    createdAt: null,
    public: false,
    suspended: "not_suspended",
    databaseName: "orders",
    databaseUser: "orders_user",
    highAvailabilityEnabled: false,
    diskAutoscalingEnabled: false,
    poolerEnabled: false,
    readReplicas: [],
    externalHost: null,
    backupsEnabled: false,
    ...overrides,
  };
}

function renderCard(database: DatabaseDetailView) {
  render(
    <DatabaseMetadataCard
      database={database}
      onRenamed={vi.fn()}
      onChanged={vi.fn()}
    />,
  );
}

describe("DatabaseMetadataCard", () => {
  // w6/m1158: a read replica's General is Render's for a replica: Primary in
  // place of Read Replicas, no Datadog API Key, its plan on the Postgres
  // Instance card, and its Name edited as a primary's is (w6/m1160).
  it("draws a read replica's General with its Primary", () => {
    render(
      <DatabaseMetadataCard
        database={db({
          id: "dpg-orders-ro-reports",
          name: "reports",
          primaryPostgresId: "dpg-orders",
        })}
        primaryName="orders"
        onRenamed={vi.fn()}
        onChanged={vi.fn()}
      />,
    );
    expect(screen.getByTestId("primary")).toHaveTextContent(
      "orders:dpg-orders",
    );
    expect(screen.getByTestId("name-row")).toHaveTextContent("reports");
    expect(screen.getAllByText("reports")).toHaveLength(1);
    expect(screen.getByTestId("connection-pool")).toBeInTheDocument();
    for (const absent of ["read-replicas", "datadog"]) {
      expect(screen.queryByTestId(absent)).not.toBeInTheDocument();
    }
    expect(screen.queryByText("Basic 1 GB")).not.toBeInTheDocument();
    expect(screen.queryByText("High availability")).not.toBeInTheDocument();
  });

  // w4/610: the User fact names the login to connect as, which a credential
  // rotation moves off the create-time owner.
  it("names the current default login as the User, and the owner before a rotation", () => {
    const { unmount } = render(
      <DatabaseMetadataCard
        database={db({ defaultUser: "orders_user2" })}
        onRenamed={vi.fn()}
        onChanged={vi.fn()}
      />,
    );
    expect(screen.getByText("orders_user2")).toBeInTheDocument();
    expect(screen.queryByText("orders_user")).not.toBeInTheDocument();
    unmount();

    renderCard(db({ defaultUser: "orders_user" }));
    expect(screen.getByText("orders_user")).toBeInTheDocument();
  });

  // w4/m170: "Unavailable" is never a dead end — the reason sits beside it.
  it("shows why an unavailable database is unavailable, and nothing otherwise", () => {
    renderCard(
      db({
        status: "unavailable",
        statusReason:
          "The database cluster rejected its configuration, so the latest change could not be applied.",
      }),
    );
    expect(screen.getByText(/rejected its configuration/)).toBeInTheDocument();
  });

  // w3-routine/235: beside a two-line status the label shrank, and the body's
  // `overflow-wrap: anywhere` broke it to "Stat / us". The label keeps its
  // one-line width; the value column takes the rest and wraps the reason.
  it("keeps the Status label whole beside a status reason", () => {
    renderCard(
      db({
        status: "unavailable",
        statusReason:
          "The database cluster rejected its configuration, so the latest change could not be applied.",
      }),
    );
    const label = screen.getByText("Status", { selector: "dt" });
    expect(label).toHaveClass("shrink-0");
    const value = label.nextElementSibling!;
    expect(value.tagName).toBe("DD");
    expect(value).toHaveClass("min-w-0");
    expect(value).toHaveTextContent(/rejected its configuration/);
  });

  // w5/079: the reason is translated by its code; bex-api's sentence is the
  // fallback for a code this dashboard does not know.
  describe("unavailable reason by code", () => {
    afterEach(async () => {
      await i18n.changeLanguage("en");
    });

    it("translates a known code", async () => {
      await i18n.changeLanguage("zh");
      renderCard(
        db({
          status: "unavailable",
          statusReason: "The connection pooler could not be provisioned.",
          statusReasonCode: "PoolerFailed",
        }),
      );
      expect(screen.getByText("无法预配连接池。")).toBeInTheDocument();
      expect(screen.queryByText(/connection pooler/)).not.toBeInTheDocument();
    });

    it("names the allocated size a storage shrink was refused at", () => {
      renderCard(
        db({
          status: "unavailable",
          diskSizeGB: 20,
          statusReason:
            "Postgres storage is grow-only: requested 10 GB is below the allocated 20 GB",
          statusReasonCode: "StorageShrinkRejected",
        }),
      );
      expect(
        screen.getByText(
          "Postgres storage only grows: the disk can't go below its allocated 20 GB.",
        ),
      ).toBeInTheDocument();
    });

    // The list query refreshes a cached database's status without its reason,
    // so one that recovered can still hold the old one (w5/m129).
    it("shows no reason beside a healthy database's status, even a stale one", () => {
      renderCard(
        db({
          status: "available",
          statusReason: "The connection pooler could not be provisioned.",
          statusReasonCode: "PoolerFailed",
        }),
      );
      expect(screen.queryByText(/connection pooler/)).not.toBeInTheDocument();
    });

    it("falls back to bex-api's sentence for an unknown code", async () => {
      await i18n.changeLanguage("zh");
      renderCard(
        db({
          status: "unavailable",
          statusReason: "The database failed to reconcile (SomethingNew).",
          statusReasonCode: "SomethingNew",
        }),
      );
      expect(
        screen.getByText("The database failed to reconcile (SomethingNew)."),
      ).toBeInTheDocument();
    });
  });

  // w6/m730: a database bex suspended because its storage was full says why
  // beside its status; an owner's suspension names no reason.
  it("names the full-storage reason beside a suspended database's status", () => {
    const { unmount } = render(
      <DatabaseMetadataCard
        database={db({
          status: "suspended",
          suspended: "suspended",
          statusReasonCode: "POSTGRES_STORAGE_FULL",
          statusReason: "This database exceeded its storage limit …",
        })}
        onRenamed={vi.fn()}
        onChanged={vi.fn()}
      />,
    );
    expect(
      screen.getByText(
        "This database exceeded its storage limit, so it was suspended to prevent data loss. Resume it, then increase its storage within 30 minutes, or it will be suspended again.",
      ),
    ).toBeInTheDocument();
    unmount();
    renderCard(db({ status: "suspended", suspended: "suspended" }));
    expect(screen.queryByText(/storage limit/)).not.toBeInTheDocument();
  });

  // w6/m730 t005: a resumed database still down for want of space says why
  // beside Unavailable.
  it("names the full-storage reason beside an unavailable database's status", () => {
    renderCard(
      db({
        status: "unavailable",
        suspended: "not_suspended",
        statusReasonCode: "POSTGRES_STORAGE_FULL_UNAVAILABLE",
        statusReason: "This database ran out of storage …",
      }),
    );
    expect(screen.getByText("Unavailable")).toBeInTheDocument();
    expect(
      screen.getByText(
        "This database ran out of storage and cannot start. Increase its storage, or it will be suspended to prevent data loss.",
      ),
    ).toBeInTheDocument();
  });

  // w6/m731: a failed recovery reads Recovery Failed with its reason; one
  // still restoring reads Recovery In Progress with none.
  it("names a failed recovery's reason beside Recovery Failed", () => {
    const { unmount } = render(
      <DatabaseMetadataCard
        database={db({
          status: "recovery_failed",
          statusReasonCode: "RecoveryFailed",
          statusReason: "Restoring the source database's backup failed …",
        })}
        onRenamed={vi.fn()}
        onChanged={vi.fn()}
      />,
    );
    expect(screen.getByText("Recovery Failed")).toBeInTheDocument();
    expect(
      screen.getByText(
        "Restoring the source database's backup failed, so this database never became available. Delete it and start a new recovery.",
      ),
    ).toBeInTheDocument();
    unmount();
    renderCard(db({ status: "recovery_in_progress" }));
    expect(screen.getByText("Recovery In Progress")).toBeInTheDocument();
    expect(screen.queryByText(/backup failed/)).not.toBeInTheDocument();
  });

  it("reads the suspended status, not a stale ready label (w1/m159)", () => {
    // deriveStatus prefers the suspended flag; with w5/061 the wire status is
    // also "suspended", so either input must keep this row aligned with the badge.
    renderCard(db({ suspended: "suspended" }));

    expect(screen.getByText("Suspended")).toBeInTheDocument();
    expect(screen.queryByText("available")).not.toBeInTheDocument();
  });

  it("reads the plan's display name, not its id (w1/m159)", () => {
    renderCard(db());

    expect(screen.getByText("Basic 1 GB")).toBeInTheDocument();
    expect(screen.queryByText("basic-1gb")).not.toBeInTheDocument();
  });

  it("keeps a running instance's status readable", () => {
    renderCard(db());

    expect(screen.getByText("Available")).toBeInTheDocument();
  });

  // w3/116, w6/m1096, w6/m1098: Render's card is titled General and ends
  // with Read Replicas, …, Datadog API Key and then Connection Pool, so this
  // one ends with the read replicas, the Datadog API Key switch and then the
  // Connection Pool switch, inside the card and after the facts grid.
  it("is titled General and ends with the read replicas, Datadog, then the connection pool", () => {
    renderCard(db());
    const replicas = screen.getByTestId("read-replicas");
    const datadog = screen.getByTestId("datadog");
    const pool = screen.getByTestId("connection-pool");
    const card = replicas.closest('[data-slot="card"]');
    expect(card!.querySelector('[data-slot="card-title"]')).toHaveTextContent(
      /^General$/,
    );
    expect(card).toContainElement(pool);
    const facts = card!.querySelector("dl")!;
    expect(
      facts.compareDocumentPosition(replicas) &
        Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    expect(
      replicas.compareDocumentPosition(datadog) &
        Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    expect(
      datadog.compareDocumentPosition(pool) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    expect(facts.contains(replicas)).toBe(false);
  });

  // w10/m1021: where Render's card has Region, the card names the data center
  // the API answers (ADR128), in the dashboard language for an id it knows
  // and as the API names it otherwise; no row when the API answers none.
  describe("data center", () => {
    afterEach(async () => {
      await i18n.changeLanguage("en");
    });

    /** The value beside the card's "Data center" label (`label` in `ja`). */
    function dataCenterValue(label = "Data center") {
      return screen.getByText(label, { selector: "dt" }).nextElementSibling;
    }

    it("names fsn1 in English", () => {
      renderCard(
        db({ dataCenter: { id: "fsn1", name: "Falkenstein, Germany" } }),
      );
      expect(dataCenterValue()).toHaveTextContent("Falkenstein, Germany");
      expect(screen.queryByText("Region")).not.toBeInTheDocument();
    });

    it("names fsn1 in Japanese, not as the API's English name", async () => {
      await ensureLanguage("ja");
      await i18n.changeLanguage("ja");
      renderCard(
        db({ dataCenter: { id: "fsn1", name: "Falkenstein, Germany" } }),
      );
      expect(dataCenterValue("データセンター")).toHaveTextContent(
        "ファルケンシュタイン（ドイツ）",
      );
      expect(
        screen.queryByText("Falkenstein, Germany"),
      ).not.toBeInTheDocument();
    });

    it("shows the API's name for a data center it does not know", () => {
      renderCard(db({ dataCenter: { id: "xyz9", name: "Elsewhere, Mars" } }));
      expect(dataCenterValue()).toHaveTextContent("Elsewhere, Mars");
      expect(
        screen.queryByText("Falkenstein, Germany"),
      ).not.toBeInTheDocument();
    });

    it("omits the row when the API answers none", () => {
      renderCard(db({ dataCenter: null }));
      expect(screen.queryByText("Data center")).not.toBeInTheDocument();
    });
  });
});
