import { beforeAll, beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";

const add = vi.fn();
const remove = vi.fn();
vi.mock("@/features/databases/hooks/use-update-database-datadog", () => ({
  useUpdateDatabaseDatadog: () => ({ add, remove, busy: false }),
}));
const gate = vi.hoisted(() => ({
  denied: false,
  reason: undefined as string | undefined,
}));
vi.mock("@/features/capabilities/hooks/use-capability-gate", () => ({
  useCapabilityGate: () => gate,
}));

import { DatabaseDatadogField } from "@/features/databases/components/database-datadog";

beforeAll(() => {
  // Radix Select's pointer handling, which jsdom lacks.
  Element.prototype.hasPointerCapture ??= () => false;
  Element.prototype.releasePointerCapture ??= () => {};
  Element.prototype.scrollIntoView ??= () => {};
});

const onChanged = vi.fn();

function renderField(hasDatadogAPIKey: boolean) {
  return render(
    <DatabaseDatadogField
      database={{ id: "dpg-orders", hasDatadogAPIKey }}
      onChanged={onChanged}
    />,
  );
}

const toggle = () => screen.getByRole("switch", { name: "Datadog API Key" });

beforeEach(() => {
  add.mockReset();
  add.mockResolvedValue(null);
  remove.mockReset();
  remove.mockResolvedValue(true);
  onChanged.mockReset();
  gate.denied = false;
  gate.reason = undefined;
});

// w6/m1098: Render's Info › General › Datadog API Key.
describe("DatabaseDatadogField", () => {
  it("reads Configured or Not configured from hasDatadogAPIKey", () => {
    const { unmount } = renderField(false);
    expect(toggle()).not.toBeChecked();
    expect(toggle()).toHaveAccessibleDescription("Not configured");
    unmount();
    renderField(true);
    expect(toggle()).toBeChecked();
    expect(toggle()).toHaveAccessibleDescription("Configured");
  });

  it("is disabled for a member who cannot change the database", () => {
    gate.denied = true;
    gate.reason = "Only Admins and Developers can change this database.";
    renderField(false);
    expect(toggle()).toBeDisabled();
  });

  it("opens Render's Add Datadog API Key and requires a key", async () => {
    const user = userEvent.setup();
    renderField(false);
    await user.click(toggle());

    const dialog = screen.getByRole("dialog", { name: "Add Datadog API Key" });
    expect(dialog).toHaveTextContent(
      "Enabling the Datadog integration will provide you with more metrics related to the Postgres instances host and disk.",
    );
    expect(
      within(dialog).getByRole("link", { name: "Read the docs" }),
    ).toHaveAttribute("href", "https://bex.co/docs/platform/postgres-datadog");
    expect(dialog).toHaveTextContent(
      "Enabling Datadog requires a restart of your Postgres instance and will result in some brief downtime. Replicas will also be restarted.",
    );
    expect(
      within(dialog).getByRole("combobox", { name: "Datadog Region" }),
    ).toHaveTextContent("US1 (default)");

    await user.click(
      within(dialog).getByRole("button", { name: "Enable Datadog" }),
    );
    expect(
      within(dialog).getByText("An API key is required"),
    ).toBeInTheDocument();

    await user.click(within(dialog).getByLabelText("Datadog API Key"));
    await user.paste("k".repeat(101));
    await user.click(
      within(dialog).getByRole("button", { name: "Enable Datadog" }),
    );
    // Render's words: yup's max message, naming its form field (w6/322).
    expect(
      within(dialog).getByText("datadogAPIKey must be at most 100 characters"),
    ).toBeInTheDocument();
    expect(add).not.toHaveBeenCalled();
  });

  it("sends the key and the chosen region, closes and re-reads the page", async () => {
    const user = userEvent.setup();
    renderField(false);
    await user.click(toggle());
    const dialog = screen.getByRole("dialog", { name: "Add Datadog API Key" });

    await user.type(within(dialog).getByLabelText("Datadog API Key"), "dd-key");
    await user.click(
      within(dialog).getByRole("combobox", { name: "Datadog Region" }),
    );
    expect(
      screen.getAllByRole("option").map((option) => option.textContent),
    ).toEqual(["US1 (default)", "US3", "US5", "EU"]);
    await user.click(screen.getByRole("option", { name: "EU" }));
    await user.click(
      within(dialog).getByRole("button", { name: "Enable Datadog" }),
    );

    expect(add).toHaveBeenCalledWith("dpg-orders", "dd-key", "EU1");
    await waitFor(() =>
      expect(
        screen.queryByRole("dialog", { name: "Add Datadog API Key" }),
      ).toBeNull(),
    );
    expect(onChanged).toHaveBeenCalledTimes(1);
  });

  it.each([
    [
      "invalid Datadog API key",
      "https://docs.datadoghq.com/api/latest/authentication/",
    ],
    [
      "datadogSite must be one of US1, US3, US5, EU1",
      "https://bex.co/docs/platform/postgres-datadog#errors",
    ],
  ])(
    "keeps the refusal %s in the dialog, linked to %s",
    async (refusal, docs) => {
      add.mockResolvedValue(refusal);
      const user = userEvent.setup();
      renderField(false);
      await user.click(toggle());
      const dialog = screen.getByRole("dialog", {
        name: "Add Datadog API Key",
      });
      await user.type(within(dialog).getByLabelText("Datadog API Key"), "nope");
      await user.click(
        within(dialog).getByRole("button", { name: "Enable Datadog" }),
      );

      expect(add).toHaveBeenCalledWith("dpg-orders", "nope", "US1");
      expect(
        await within(dialog).findByRole("link", { name: refusal }),
      ).toHaveAttribute("href", docs);
      expect(within(dialog).getByText("Error:")).toBeInTheDocument();
      expect(onChanged).not.toHaveBeenCalled();
    },
  );

  it("removes the key only after Render's typed phrase", async () => {
    const user = userEvent.setup();
    renderField(true);
    await user.click(toggle());

    const confirm = screen.getByRole("alertdialog", {
      name: "Remove Datadog API key",
    });
    expect(confirm).toHaveTextContent(
      "Removing the Datadog API key will restart the database.",
    );
    expect(within(confirm).getByText("restart the database").tagName).toBe(
      "STRONG",
    );
    const remove_ = within(confirm).getByRole("button", {
      name: "Remove Datadog API key",
    });
    expect(remove_).toBeDisabled();
    await user.type(
      within(confirm).getByLabelText("Sudo Command"),
      "sudo delete datadog",
    );
    expect(remove_).toBeDisabled();
    await user.type(within(confirm).getByLabelText("Sudo Command"), " key");
    await user.click(remove_);

    expect(remove).toHaveBeenCalledWith("dpg-orders");
    await waitFor(() => expect(onChanged).toHaveBeenCalledTimes(1));
    expect(screen.queryByRole("alertdialog")).toBeNull();
  });
});
