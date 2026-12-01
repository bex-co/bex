import { afterEach, describe, expect, it } from "vitest";
import { render, screen } from "@testing-library/react";
import i18n, { ensureLanguage } from "@/i18n/init";
import { SUPPORTED_LANGUAGES } from "@/i18n";
import { DatabaseRecoveryFailedNotice } from "@/features/databases/components/database-recovery-failed-notice";
import type { DatabaseDetailView } from "@/features/databases/types";

function db(overrides: Partial<DatabaseDetailView> = {}): DatabaseDetailView {
  return {
    id: "dpg-copy",
    name: "orders-restored",
    status: "recovery_failed",
    plan: "basic-256mb",
    version: "16",
    diskSizeGB: 1,
    createdAt: null,
    public: false,
    suspended: "not_suspended",
    statusReasonCode: "RecoveryFailed",
    statusReason: "bex-api's English sentence",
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

// w6/m731: a failed point-in-time recovery says why at the top of its Info
// page and points at Delete Database, since it never becomes available.
describe("DatabaseRecoveryFailedNotice", () => {
  afterEach(async () => {
    await i18n.changeLanguage("en");
  });

  it("says why the recovery failed and points at Delete Database", () => {
    render(<DatabaseRecoveryFailedNotice database={db()} />);
    const alert = screen.getByRole("alert");
    expect(alert).toHaveTextContent("Recovery failed");
    expect(alert).toHaveTextContent(
      "Restoring the source database's backup failed, so this database never became available. Delete it and start a new recovery.",
    );
    expect(alert).toHaveTextContent(
      "Delete Database is at the bottom of this page. The source database and its backups are unchanged.",
    );
    expect(
      screen.getByRole("link", { name: "Delete Database" }),
    ).toHaveAttribute("href", "#danger-zone");
  });

  it("names a recovery with no backup store by its own reason", () => {
    render(
      <DatabaseRecoveryFailedNotice
        database={db({ statusReasonCode: "RecoveryUnavailable" })}
      />,
    );
    expect(screen.getByRole("alert")).toHaveTextContent(
      "The database can't be restored: no backup store is configured.",
    );
  });

  it("falls back to bex-api's sentence for a code it does not know", () => {
    render(
      <DatabaseRecoveryFailedNotice
        database={db({ statusReasonCode: "SomethingNew" })}
      />,
    );
    expect(screen.getByRole("alert")).toHaveTextContent(
      "bex-api's English sentence",
    );
  });

  it("keeps the Delete Database link in every language", async () => {
    for (const locale of SUPPORTED_LANGUAGES.filter((l) => l !== "en")) {
      await ensureLanguage(locale);
      await i18n.changeLanguage(locale);
      const { unmount } = render(
        <DatabaseRecoveryFailedNotice database={db()} />,
      );
      const link = screen.getByRole("link", {
        name: i18n.t("databases.dangerDelete"),
      });
      expect(link, locale).toHaveAttribute("href", "#danger-zone");
      expect(screen.getByRole("alert"), locale).not.toHaveTextContent(
        "Recovery failed",
      );
      unmount();
    }
  });

  it("shows nothing for a recovery still restoring, or any other database", () => {
    for (const overrides of [
      { status: "recovery_in_progress", statusReasonCode: null },
      { status: "available", statusReasonCode: null },
      { status: "unavailable", statusReasonCode: "PoolerFailed" },
      { status: "recovery_failed", suspended: "suspended" },
    ] satisfies Partial<DatabaseDetailView>[]) {
      const { container, unmount } = render(
        <DatabaseRecoveryFailedNotice database={db(overrides)} />,
      );
      expect(container).toBeEmptyDOMElement();
      unmount();
    }
  });
});
