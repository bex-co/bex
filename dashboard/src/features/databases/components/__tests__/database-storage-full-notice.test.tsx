import { afterEach, describe, expect, it, vi } from "vitest";
import { render, screen } from "@testing-library/react";
import i18n, { ensureLanguage } from "@/i18n/init";
import type {
  DatabaseDetailView,
  DatabaseInstanceTypeView,
} from "@/features/databases/types";
import { PlainLink } from "@/test/mocks/router-link";

vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  Link: PlainLink,
}));

function plan(
  id: string,
  storageGB: number,
  maxStorageGB: number | null,
): DatabaseInstanceTypeView {
  return {
    id,
    name: id,
    cpu: "0.1",
    memory: "256 MB",
    storageGB,
    maxStorageGB,
    supportsDiskAutoscaling: maxStorageGB !== storageGB,
    supportsConnectionPooling: false,
    maxReadReplicas: 0,
    readReplicaMinStorageGB: 0,
    supportsHighAvailability: false,
    monthlyUsd: "",
    storageMonthlyUsdPerGB: "0.30",
  };
}

vi.mock("@/features/databases/hooks/use-database-instance-types", () => ({
  useDatabaseInstanceTypes: () => ({
    instanceTypes: [plan("free", 1, 1), plan("basic-256mb", 1, 16384)],
    loading: false,
    error: undefined,
  }),
}));
// The notice reads no usage; the almost-full warning beside it does.
vi.mock("@/features/databases/hooks/use-database-storage", () => ({
  useDatabaseStorage: () => null,
}));

import { DatabaseStorageFullNotice } from "@/features/databases/components/database-storage-alert";

function db(overrides: Partial<DatabaseDetailView> = {}): DatabaseDetailView {
  return {
    id: "dpg-orders",
    name: "orders",
    status: "suspended",
    plan: "basic-256mb",
    version: "16",
    diskSizeGB: 1,
    createdAt: null,
    public: false,
    suspended: "suspended",
    statusReasonCode: "POSTGRES_STORAGE_FULL",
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

// w6/m730: Render's "Running out of storage" steps at the top of Info.
describe("DatabaseStorageFullNotice", () => {
  afterEach(async () => {
    await i18n.changeLanguage("en");
  });

  it("says why, points at Resume Database and links the Storage control", () => {
    render(<DatabaseStorageFullNotice database={db()} />);
    const alert = screen.getByRole("alert");
    expect(alert).toHaveTextContent("Database suspended: storage full");
    expect(alert).toHaveTextContent(
      "Your database exceeded its storage limit, so it was suspended to prevent data loss. Click Resume Database at the bottom of this page, then increase its storage within 30 minutes, or it will be suspended again.",
    );
    expect(
      screen.getByRole("link", { name: "Resume Database" }),
    ).toHaveAttribute("href", "#danger-zone");
    expect(
      screen.getByRole("link", { name: "increase its storage" }),
    ).toHaveAttribute("href", "/databases/dpg-orders/plan#storage");
  });

  it("sends a Free database, whose storage is fixed, to the plan picker", () => {
    render(<DatabaseStorageFullNotice database={db({ plan: "free" })} />);
    expect(
      screen.getByRole("link", {
        name: "upgrade to a paid plan and increase its storage",
      }),
    ).toHaveAttribute("href", "/databases/dpg-orders/plan");
  });

  it("keeps both links in a language that orders them its own way", async () => {
    await ensureLanguage("ja");
    await i18n.changeLanguage("ja");
    render(<DatabaseStorageFullNotice database={db()} />);
    expect(
      screen.getByRole("link", { name: "データベースを再開" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("link", { name: "ストレージを増やす" }),
    ).toBeInTheDocument();
    expect(screen.getByRole("alert")).toHaveTextContent("30 分以内に");
  });

  // t005: on production a resumed database that crashed full stayed down
  // until its storage grew, and read "Restarting" with no notice.
  it("tells a resumed database still down for want of space to add storage", () => {
    render(
      <DatabaseStorageFullNotice
        database={db({
          status: "unavailable",
          suspended: "not_suspended",
          statusReasonCode: "POSTGRES_STORAGE_FULL_UNAVAILABLE",
        })}
      />,
    );
    const alert = screen.getByRole("alert");
    expect(alert).toHaveTextContent("Database unavailable: storage full");
    expect(alert).toHaveTextContent(
      "Your database ran out of storage and cannot start. To keep it from being suspended, increase its storage.",
    );
    expect(
      screen.getByRole("link", { name: "increase its storage" }),
    ).toHaveAttribute("href", "/databases/dpg-orders/plan#storage");
    expect(
      screen.queryByRole("link", { name: "Resume Database" }),
    ).not.toBeInTheDocument();
  });

  it("shows nothing for a running database or another suspension", () => {
    for (const overrides of [
      { status: "available", suspended: "not_suspended" },
      { statusReasonCode: null },
      { statusReasonCode: "POSTGRES_FREE_EXPIRED" },
      // A suspended database reads the suspension's steps, never these.
      { statusReasonCode: "POSTGRES_STORAGE_FULL_UNAVAILABLE" },
    ] satisfies Partial<DatabaseDetailView>[]) {
      const { container, unmount } = render(
        <DatabaseStorageFullNotice database={db(overrides)} />,
      );
      expect(container).toBeEmptyDOMElement();
      unmount();
    }
  });
});
