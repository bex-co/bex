import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { DatabaseDetailView } from "@/features/databases/types";

const update = vi.fn();
vi.mock("@/features/databases/hooks/use-update-database-datadog", () => ({
  useUpdateDatabaseDatadog: () => ({ update, busy: false }),
}));
vi.mock("@/features/capabilities/hooks/use-capability-gate", () => ({
  useCapabilityGate: () => ({ denied: false, reason: undefined }),
}));

import { DatabaseDatadog } from "@/features/databases/components/database-datadog";

function db(datadogSite: string | null): DatabaseDetailView {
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
    datadogSite,
  };
}

beforeEach(() => {
  update.mockReset();
  update.mockResolvedValue(true);
});

describe("DatabaseDatadog", () => {
  it("says a database without a key sends nothing, and names the site of one with a key", () => {
    const { unmount } = render(<DatabaseDatadog database={db(null)} />);
    expect(screen.getByText("Not sending metrics to Datadog")).toBeTruthy();
    unmount();
    render(<DatabaseDatadog database={db("EU1")} />);
    expect(screen.getByText("Sending metrics to Datadog (EU1)")).toBeTruthy();
  });

  it("sends the typed key once and never shows a saved one", async () => {
    const user = userEvent.setup();
    render(<DatabaseDatadog database={db(null)} />);
    await user.click(screen.getByRole("button", { name: "Edit" }));
    const key = screen.getByLabelText("Datadog API key") as HTMLInputElement;
    expect(key.type).toBe("password");
    expect(key.value).toBe("");
    // Nothing to save until a key is typed on an unmonitored database.
    expect(
      (screen.getByRole("button", { name: "Save" }) as HTMLButtonElement)
        .disabled,
    ).toBe(true);
    await user.type(key, "dd-secret");
    await user.click(screen.getByRole("button", { name: "Save" }));
    await waitFor(() =>
      expect(update).toHaveBeenCalledWith("dpg-orders", {
        apiKey: "dd-secret",
        site: "US1",
      }),
    );
    await waitFor(() =>
      expect(screen.queryByLabelText("Datadog API key")).toBeNull(),
    );
    expect(screen.queryByDisplayValue("dd-secret")).toBeNull();
  });

  it("removes the monitoring with an empty key", async () => {
    const user = userEvent.setup();
    render(<DatabaseDatadog database={db("US3")} />);
    await user.click(screen.getByRole("button", { name: "Edit" }));
    await user.click(screen.getByRole("button", { name: "Remove" }));
    expect(update).toHaveBeenCalledWith("dpg-orders", { apiKey: "" });
  });
});
